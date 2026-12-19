package main

import (
	"flag"
	"log"
	"time"

	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/gravity"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/roads"
	roadsite "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/underground"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

const (
	TPS          = 60
	WorldSide    = 1536
	ScreenWidth  = 1280
	ScreenHeight = 800
	StartZoom    = 8
	// where the camera starts: over the street's crossing with the avenue
	StartX = 250
	StartY = 1236
	// a sector's side in the space's buckets: 256 m, half the level's tile, as it is baked
	SectorBuckets = 2
	TileSide      = 512
	// how near the points of the ground told from afar stand at the least, metres: a triangle
	// of it about two pixels at the cameras' farthest
	FarApart = 16
)

type arena struct {
	world      *world.Plugin
	motion     *motion.Plugin
	collision  *collision.Plugin
	light      *light.Plugin
	board      *board.Plugin
	gravity    *gravity.Plugin
	topography *topography.Plugin
	roads      *roads.Plugin
	bridges    *bridges.Plugin
	tunnels    *underground.Plugin
	forest     *forest.Plugin
	interiors  *interiors.Plugin
	buildings  *buildings.Plugin
	selection  *selection.Plugin
	driving    *driving.Plugin
	nav        *navigation.Plugin
	cameras    *cameras.Plugin
	tele       *telemetry.Plugin
	players    *players.Plugin

	player *players.Player
	// whether the game began afresh, its camera put over the walkers' start then
	fresh bool
}

func main() {
	baking := flag.Bool("bake", false,
		"bakes the level where the demo reads it, unless it lies there already, and quits")
	flag.Parse()
	if *baking {
		if err := bake(); err != nil {
			log.Fatal(err)
		}
		return
	}
	props := game.Props{
		Title: "gram board streets",
		Description: "Rolling ground laid as a mosaic, a valley and a hill, and six kinds of " +
			"road lying on it as bands of their own, level across and smooth along, each on a " +
			"bank down or up to the ground: a street with pavements, an avenue with a strip of " +
			"green between each kerb and its pavement, a road of two lanes each way that " +
			"crosses the valley on a bridge and the hill in a tunnel, a gravel road along the " +
			"valley under the bridge, an asphalt road with a narrow shoulder over the hill and " +
			"one with none. Two roundabouts, roads meeting slantwise, one leaving another at a " +
			"sharp fork, a road climbing the hill in hairpins and a street lowered to pass " +
			"under a road's bridge. A footway crosses the green, steps climb a slope, a " +
			"street to walk opens onto a square, a car park lies by the street and " +
			"crossings lead over it. Houses stand in a row on the street's pavement, their " +
			"doors opening inward onto it, one more back from it with a path to its door, a " +
			"barn turned in the meadow behind them, a house cut into the hill's slope and a " +
			"shed in a meadow, each as the level's map tells it: a walker sent into a house " +
			"goes in by its door, one crossing the meadow goes round the walls. Across the " +
			"street a cabin and a farmhouse of two storeys stand askew, and a tower on the " +
			"hill's flank up steps before its door, models made in Blender each room of " +
			"which is a cell of the level: " +
			"a walker sent upstairs goes in by the door, through the doorway between two " +
			"rooms and, the camera zoomed in close, a few houses across, or riding him, up " +
			"the stairs, the house opening round the room he stands in; farther out a house " +
			"stands whole, walked into onto its ground floor alone. A wood of " +
			"oaks and pines grows behind the houses. The ground's own cells lie whole under " +
			"the roads (F10 shows the board's grid, and the ground before every door: green " +
			"where a road or a pavement meets it, white where none does, red where " +
			"something bars it). A click selects a walker, a right click sends the " +
			"selected, over the bridge and through the tunnel too; C follows one and V rides " +
			"him, WSAD walking him then. Shift+R takes a road in hand: 1 to 0 or the window " +
			"choose its kind, a click marks its start and another its end, a road met joined, " +
			"then every click a point it bends through, a click on a point taking it back; " +
			"a square and a car park are laid corner by corner, a crossing by one click on " +
			"a road; " +
			"OK or Enter asks whether to build the road laid out, and Build lays it at once, " +
			"its ground baked while it was in hand, the walkers sent finding their ways along " +
			"it from then on, those under way too; a road through the wood fells the trees " +
			"in its way, one through a building is refused, and a track built up to the " +
			"barn's gate turns its mark green. " +
			"Shift+B lays a bridge and Shift+T a tunnel the same way, each from the ground " +
			"to the ground: a bridge over a valley, a tunnel where the hill covers it, walked " +
			"as soon as they stand. " +
			"Shift+X razes what is clicked. F5 saves all of it and F9 brings it back. The " +
			"cursor at an edge scrolls the camera, in a corner turns it, a right drag with " +
			"nobody selected moves the map, = and - draw it in and out; ~ shows the sectors' " +
			"levels.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(StreetsStage).
		World(world.Config{
			Space:    world.SpaceCfg{Width: WorldSide, Height: WorldSide},
			Entities: world.EntitiesCfg{MaxCount: 4096, MinSize: 1, MaxSize: 32},
			Sectors:  world.SectorsCfg{Buckets: SectorBuckets},
			LOD: lod.Ladder{
				// a metre in 40 pixels is the close scale, in 6 the standard one, under 0.6
				// the ground told from afar
				Scales: [lod.Levels - 1]float32{40, 16, 6, 2.5, 0.6, 0},
			},
			Heights: true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Rules(a.defineRules).
		Controls(a.bindKeys).
		Spawn(a.spawn).
		Scenes(a.defineScenes).
		Shows(MainScene, telemetry.SceneName).
		Update(a.update)
	gram.Run(game.New(props, mainStage))
}

func (a *arena) makePlugins(w *world.Plugin) {
	a.world = w
	a.fresh = false
	dir, err := levelDir()
	if err != nil {
		panic(err)
	}
	cells, err := cells(dir)
	if err != nil {
		panic("the level does not lie baked: make level-board-streets bakes it: " + err.Error())
	}
	a.motion = motion.NewPlugin(a.world)
	a.collision = collision.NewPlugin(a.world, a.motion)
	a.light = light.NewPlugin(a.world, light.Config{})
	a.board = board.NewPlugin(cells, &cell.MultipleOccupancy{}, a.world).
		WithMotion(a.motion, cell.DefaultHiking).
		WithCollision(a.collision)
	a.board.Write().ShowGrid(false)
	a.gravity = gravity.NewPlugin(a.world, a.motion, gravity.Config{}).
		WithSurfaces(a.board.Read(0).Footing)
	a.topography = topography.NewPlugin(a.world, a.board, a.light,
		topography.Config{Under: underground.Roof})
	a.roads = roads.NewPlugin(a.world, a.board, roads.Config{
		Kind:   StreetHighway,
		Kinds:  highways,
		Tariff: tariff,
		Baking: bakedBy(),
	}).WithPatcher(a.topography.Write())
	a.bridges = bridges.NewPlugin(a.world, a.board, bridges.Config{})
	a.tunnels = underground.NewPlugin(a.world, a.board, underground.Config{})
	a.forest = forest.NewPlugin(a.world, a.board).WithLight(a.light)
	a.interiors = interiors.NewPlugin(a.world, a.board)
	a.buildings = buildings.NewPlugin(a.world, a.board).
		WithRooms(a.interiors).
		WithCollision(a.collision).
		WithLight(a.light)
	a.world.Write().Outlines().Fits(buildings.Door, roads.Outline)
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.nav = navigation.NewPlugin(a.board, a.world, a.motion, a.selection, a.driving).
		WithCollision(a.collision).
		WithSpacing(navigation.BodySpacing)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Grab:        true,
		Cell:        8,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
		Walls:       a.buildings.Read(0),
		Arm:         cameras.Arm{Pitch: 20, Distance: 4, Aim: 1, Tilts: true, Zooms: true},
	})
	a.tele = telemetry.NewPlugin(a.world).With(a.topography.Read(0).Reporter())
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.selection,
		a.nav, a.driving, a.topography, a.light, a.roads, a.buildings)
	a.light.WithDistant(sun)
}

func (a *arena) defineFigures() {
	a.board.Tiles(tiles()...)
	a.board.Surfaces(surface{})
	a.board.Figures(walker{})
	a.bridges.Figures(bridge{})
	a.tunnels.Figures(tunnel{})
	a.buildings.Figures(homes{})
	a.forest.Figures(wood{})
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	return a.player.Bind(a.players.Defaults()...)
}

// defineRules has no road laid through a building: a wood gives way to one, its trees felled
func (a *arena) defineRules() {
	a.world.Roles().Define(BuilderRole, act.Branch[roads.Estimated]{
		Name: "a building in the way",
		When: cond.Self.If(roads.Over(buildings.Outline)),
		Then: act.Self.Do(roads.Refuse{Why: "a building stands in its way"}),
	})
	a.roads.Plays(a.world.Roles().Named(BuilderRole))
}

// highways are what the road tool lays, keys 1 to 9 and 0 in turn, the last two by the window
var highways = []string{StreetHighway, AvenueHighway, DualHighway, TrackHighway, RoadHighway,
	PlainHighway, WalkHighway, roadsite.AsFootway, roadsite.AsSteps, roadsite.AsSquare,
	roadsite.AsParking, roadsite.AsCrossing}

// tariff prices a road: its metres by how wide its kind runs, five times that on a bridge and
// eight in a tunnel, a square and a car park by the ground they cover, and the earth its bed
// moves; what is razed for a fifth of that
func tariff(e roadsite.Estimate) float32 {
	perMetre := map[string]float32{StreetHighway: 12, AvenueHighway: 16, DualHighway: 20,
		TrackHighway: 3, RoadHighway: 8, PlainHighway: 6, WalkHighway: 6,
		roadsite.AsFootway: 2, roadsite.AsSteps: 4, roadsite.AsCrossing: 5}[e.Highway]
	switch {
	case e.Level > 0:
		perMetre *= 5
	case e.Level < 0:
		perMetre *= 8
	}
	price := e.Length*perMetre + e.Area/2 + (e.Cut+e.Fill)/10
	if e.Razes {
		return price / 5
	}
	return price
}

// bindKeys binds the game's own keys: 1 to 9 and 0 choosing what the road tool lays, the first
// six what a bridge and a tunnel carry too
func (a *arena) bindKeys() error {
	keys := []control.Key{control.Key1, control.Key2, control.Key3, control.Key4, control.Key5,
		control.Key6, control.Key7, control.Key8, control.Key9, control.Key0}
	var bindings []control.Binding
	for i, name := range highways[:len(keys)] {
		bindings = append(bindings, control.Give(control.KeyPress{Key: keys[i]},
			"Lay a "+name, roads.Kind{Name: name}).With(roads.Tool))
		if i >= carried {
			continue
		}
		for _, tool := range []control.Tool{roads.BridgeTool, roads.TunnelTool} {
			bindings = append(bindings, control.Give(control.KeyPress{Key: keys[i]},
				"Lay a "+name, roads.Kind{Name: name}).With(tool))
		}
	}
	return a.player.Bind(bindings...)
}

// carried is how many of the highways, from the first, a bridge and a tunnel carry: the roads
const carried = 6

func (a *arena) spawn() error {
	a.fresh = true
	level, err := a.board.Lay(boardFiles, "board.yaml")
	if err != nil {
		return err
	}
	if err := a.bridges.Write().Spawn(level); err != nil {
		return err
	}
	if err := a.tunnels.Write().Spawn(level); err != nil {
		return err
	}
	if err := a.buildings.Write().Spawn(level); err != nil {
		return err
	}
	if err := board.Spawn[fieldRow](level, nil); err != nil {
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
	a.buildings.RunPlan(ctx, d)
	a.bridges.RunPlan(ctx, d)
	a.tunnels.RunPlan(ctx, d)
	a.world.RunPlan(ctx, d)
	a.light.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.gravity.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.forest.RunPlan(ctx, d)
	a.interiors.RunPlan(ctx, d)
	a.nav.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.roads.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
