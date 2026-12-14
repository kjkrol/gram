package main

import (
	"embed"
	"math"
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/roads"
	roadsite "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

// The world is in metres: a hex six from its middle to a corner, the board 485 by 327.
const (
	TPS        = 60
	GridWidth  = 46
	GridHeight = 36
	HexSize    = 6
	StartZoom  = 2.4
)

var (
	// every other row lies half a hex east
	WorldWidth   = uint32(math.Ceil(HexSize*math.Sqrt(3)*(GridWidth-0.5) + 2*HexSize))
	WorldHeight  = uint32(math.Ceil(HexSize * (1.5*(GridHeight-1) + 2)))
	ScreenWidth  = int(float32(WorldWidth) * StartZoom)
	ScreenHeight = int(float32(WorldHeight) * StartZoom)
)

//go:embed map.yaml roads.yaml
var files embed.FS

type arena struct {
	world     *world.Plugin
	motion    *motion.Plugin
	collision *collision.Plugin
	board     *board.Plugin
	roads     *roads.Plugin
	selection *selection.Plugin
	driving   *driving.Plugin
	nav       *navigation.Plugin
	cameras   *cameras.Plugin
	players   *players.Plugin

	player *players.Player
}

func main() {
	props := game.Props{
		Title: "gram board streets hex",
		Description: "A flat board of hexes seen from above, its roads a network of lines " +
			"of their own drawn as bands over the tiles: a street with pavements, a road " +
			"with verges and a track, a crossing, a roundabout and bends; a footway, a " +
			"street to walk, a square, a car park and a zebra beside them. The cells a road " +
			"runs through are walked at a road's pace. A click selects a walker, a right " +
			"click sends the selected. Shift+R takes a road in hand: 1 to 8 or the window " +
			"choose its kind, a click marks its start and another its end, a road met " +
			"joined, then every click a point it bends through; a square and a car park are " +
			"laid corner by corner, a crossing by one click on a road; OK or Enter asks " +
			"whether to build it. Shift+X razes what is clicked. The grid shows the cells " +
			"under the roads (F10 hides it).",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(StreetsStage).
		World(world.Config{
			Space:    world.SpaceCfg{Width: WorldWidth, Height: WorldHeight},
			Entities: world.EntitiesCfg{MaxCount: 64, MinSize: walkerSize, MaxSize: walkerSize},
			Heights:  true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Controls(a.bindKeys).
		Spawn(a.spawn).
		Scenes(a.defineScenes).
		Shows(MainScene, telemetry.SceneName).
		Update(a.update)
	gram.Run(game.New(props, mainStage))
}

func (a *arena) makePlugins(w *world.Plugin) {
	a.world = w
	a.motion = motion.NewPlugin(a.world)
	a.collision = collision.NewPlugin(a.world, a.motion)
	a.board = board.NewPlugin(grid.DefaultGrids{}.Hex(GridWidth, GridHeight, HexSize),
		&cell.MultipleOccupancy{}, a.world).
		WithMotion(a.motion, cell.DefaultHiking).
		WithCollision(a.collision)
	table, lines, err := roads.Lines(files, "roads.yaml")
	if err != nil {
		panic(err)
	}
	a.roads = roads.NewPlugin(a.world, a.board, roads.Config{
		Kind:   StreetHighway,
		Kinds:  highways,
		Table:  table,
		Roads:  lines,
		Cells:  roadCells,
		Tariff: tariff,
	})
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.nav = navigation.NewPlugin(a.board, a.world, a.motion, a.selection, a.driving).
		WithCollision(a.collision)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{Grab: true})
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.selection,
		a.nav, a.driving, a.roads)
}

// highways are what the road tool lays, keys 1 to 8 in turn; roadCells the kind of cell each
// section of the roads' file is walked as
var (
	highways = []string{StreetHighway, RoadHighway, TrackHighway, WalkHighway,
		roadsite.AsFootway, roadsite.AsSquare, roadsite.AsParking, roadsite.AsCrossing}
	roadCells = map[string]string{
		StreetHighway:       LaneCell,
		RoadHighway:         LaneCell,
		TrackHighway:        TrackCell,
		WalkHighway:         PavedCell,
		roadsite.AsFootway:  PavedCell,
		roadsite.AsParking:  LaneCell,
		roadsite.AsCrossing: PavedCell,
	}
)

// tariff prices a road: its metres by its kind, a square and a car park by the ground they
// cover; what is razed for a fifth of that
func tariff(e roadsite.Estimate) float32 {
	perMetre := map[string]float32{StreetHighway: 12, RoadHighway: 8, TrackHighway: 3,
		WalkHighway: 6, roadsite.AsFootway: 2, roadsite.AsCrossing: 5}
	price := e.Length*perMetre[e.Highway] + e.Area/2
	if e.Razes {
		return price / 5
	}
	return price
}

func (a *arena) defineFigures() {
	a.board.Tiles(tiles()...)
	a.board.Surfaces(surface{})
	a.board.Figures(walker{})
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	return a.player.Bind(a.players.Defaults()...)
}

// bindKeys binds the game's own keys: 1 to 8 choosing what the road tool lays
func (a *arena) bindKeys() error {
	keys := []control.Key{control.Key1, control.Key2, control.Key3, control.Key4, control.Key5,
		control.Key6, control.Key7, control.Key8}
	var bindings []control.Binding
	for i, name := range highways {
		bindings = append(bindings, control.Give(control.KeyPress{Key: keys[i]},
			"Lay a "+name, roads.Kind{Name: name}).With(roads.Tool))
	}
	return a.player.Bind(bindings...)
}

func (a *arena) spawn() error {
	level, err := a.board.Lay(files, "map.yaml")
	if err != nil {
		return err
	}
	return board.Spawn[unitRow](level, board.Sides{
		PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
	})
}

func (a *arena) defineScenes() []game.Scene {
	main := &mainScene{arena: a}
	return []game.Scene{ui.NewScene(MainScene, main.screen()).
		Input(a.players.Handle).
		Issue(a.players.IssueAs(a.player))}
}

func (a *arena) update(ctx goke.RunCtx, d time.Duration) {
	a.world.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.nav.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.roads.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
