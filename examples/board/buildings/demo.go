package main

import (
	"embed"
	"errors"
	"slices"
	"time"

	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

const (
	TPS          = 60
	GridWidth    = 32
	GridHeight   = 20
	CellSize     = 32
	WorldWidth   = GridWidth * CellSize
	WorldHeight  = GridHeight * CellSize
	ScreenWidth  = 1024
	ScreenHeight = 640
	MaxEntCount  = 64
	StartZoom    = 4
	// a building's box at the most, a turned hall's, and a sector's side in the space's buckets
	LargestBox    = 72
	SectorBuckets = 1
)

// a cell is 8 m across and everything on it as big as in life
var scale = world.Scale{Metres: 8.0 / CellSize}

// the middle of the lot the game's own cottage stands on, world units
var lastLot = [2]float32{26.5 * CellSize, 12.5 * CellSize}

//go:embed map.yaml
var mapFile embed.FS

type arena struct {
	world      *world.Plugin
	motion     *motion.Plugin
	light      *light.Plugin
	collision  *collision.Plugin
	board      *board.Plugin
	topography *topography.Plugin
	buildings  *buildings.Plugin
	interiors  *interiors.Plugin
	selection  *selection.Plugin
	driving    *driving.Plugin
	cameras    *cameras.Plugin
	players    *players.Plugin

	player *players.Player

	// derived each tick of the world's effects: the street's halves lying by their outlines
	street []*stretch
}

func main() {
	props := game.Props{
		Title: "gram board buildings",
		Description: "A village street on a slope under a sun circling in a minute and a half: " +
			"cottages under hipped roofs, a street's houses under gabled ones, a hall under a " +
			"flat one with a room on it, a chapel with its tower, each as long, as wide and as " +
			"high as its line of the map says, turned as it says, and one stood by the game's " +
			"own code. The hero walks on WSAD, the camera over it (= and - or the wheel " +
			"zoom, the cursor in a corner turns), and in by a house's door onto its level " +
			"floor, dug into the slope uphill: the house gives way over the room it stands " +
			"in, the sun falls in by the windows and the door, and the room's lamp burns " +
			"from dusk. V rides the hero, behind him and in him: the camera stays out of the " +
			"walls, and in a house it sees the room from inside or, behind him, through the " +
			"house opened round him. Near, the buildings stand whole, their windows lit as " +
			"the sun goes down and their shadows swinging round; zoomed out to the whole " +
			"village they are bodies alone, and no longer entities. A house whose door a " +
			"street lies before, within its front yard, burns its lamp by day too: 1 shuts " +
			"the street's west half and opens it again, 2 its east half, and the houses " +
			"along it go dark and light up.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{street: stretches()}
	mainStage := stage.New(BoardBuildingsStage).
		World(world.Config{
			Space: world.SpaceCfg{Width: WorldWidth, Height: WorldHeight},
			Entities: world.EntitiesCfg{
				MaxCount: MaxEntCount,
				MinSize:  1,
				MaxSize:  LargestBox,
			},
			Scale:   scale,
			Sectors: world.SectorsCfg{Buckets: SectorBuckets},
			LOD: lod.Ladder{
				// whole from a metre of 14 pixels, bodies alone under 12: the camera drawn all
				// the way out shows a metre in 10
				Scales: [lod.Levels - 1]float32{0, 0, 3.4, 3, 0.1, 0},
				Fold:   1,
			},
			Heights: true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Effects(a.defineEffects).
		Commands(a.defineCommands).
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
	a.light = light.NewPlugin(a.world, light.Config{})
	a.collision = collision.NewPlugin(a.world, a.motion)
	grid := grid.DefaultGrids{}.Square(GridWidth, GridHeight, CellSize)
	a.board = board.NewPlugin(grid, &cell.SingleOccupancy{}, a.world).
		WithMotion(a.motion, cell.DefaultHiking).
		WithCollision(a.collision)
	a.topography = topography.NewPlugin(a.world, a.board, a.light, topography.Config{})
	a.interiors = interiors.NewPlugin(a.world, a.board)
	a.buildings = buildings.NewPlugin(a.world, a.board).WithRooms(a.interiors)
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Cell:        CellSize,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
		Walls:       a.buildings.Read(0),
		Arm:         cameras.Arm{Pitch: 25, Distance: 1.5, Aim: 0.8, Tilts: true, Zooms: true},
	})
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.topography,
		a.buildings, a.selection, a.driving, a.light)
	a.board.Write().ShowGrid(false)
	outlines := a.world.Write().Outlines()
	outlines.Kind(StreetOutline)
	outlines.Fits(buildings.Door, StreetOutline)
	a.world.Write().ShowSockets(true)
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	walk := driving.Compass{
		Up: control.KeyW, Down: control.KeyS, Left: control.KeyA, Right: control.KeyD,
		In: camera.Outside,
	}
	// the views' keys, V riding the hero among them, the keys walking him in place of those
	// scrolling the camera
	view := cameras.Keys{
		Wheel:       true,
		ZoomIn:      control.KeyEqual,
		ZoomOut:     control.KeyMinus,
		CornersTurn: true,
	}
	inside := driving.Shooter{
		Ahead: control.KeyW, Back: control.KeyS, Left: control.KeyA, Right: control.KeyD,
		In: camera.Inside,
	}
	return a.player.Bind(slices.Concat(
		a.players.DefaultBindings(),
		a.world.DefaultBindings(),
		a.collision.DefaultBindings(),
		a.board.DefaultBindings(),
		a.topography.DefaultBindings(),
		a.selection.DefaultBindings(),
		a.light.DefaultBindings(),
		a.cameras.Bindings(view),
		walk.Bindings(),
		inside.Bindings(),
	)...)
}

// a house by a street burns its lamp by day too; the world under WestShutEf or EastShutEf has
// that half of its street lie nowhere
func (a *arena) defineEffects() {
	fx := a.world.Write().Effects()
	fx.Define(ByStreetEf, effect.Spec{
		effect.Alter(func(s *light.Shelter) { s.ByDay = true }),
	})
	fx.Define(WestShutEf, effect.Spec{})
	fx.Define(EastShutEf, effect.Spec{})
}

func (a *arena) defineCommands() {
	for cmd, ef := range map[string]string{WestShutCmd: WestShutEf, EastShutCmd: EastShutEf} {
		a.world.Commands().Define(cmd, ceremony.Toggle(a.effect(ef)).On(ceremony.World))
	}
}

// bindKeys binds the game's own keys: 1 and 2 shutting and opening a half of the street
func (a *arena) bindKeys() error {
	return a.player.Bind(
		control.Give(control.KeyPress{Key: control.Key1},
			"Shut the street's west half, or open it", a.world.Commands().Named(WestShutCmd)),
		control.Give(control.KeyPress{Key: control.Key2},
			"Shut the street's east half, or open it", a.world.Commands().Named(EastShutCmd)),
	)
}

func (a *arena) defineFigures() {
	a.board.Tiles(grass{}, street{}, built{})
	a.board.Surfaces(surface{})
	a.board.Figures(village{}, hero{})
	a.buildings.Figures(homes{})
}

func (a *arena) spawn() error {
	level, err := a.board.Lay(mapFile, "map.yaml")
	if err != nil {
		return err
	}
	a.topography.Write().Seed(level.Heights())
	if err := a.buildings.Write().Spawn(level); err != nil {
		return err
	}
	// one more stood by the game's own code, as a line of the map does
	a.buildings.Write().Stand(CottageKind, buildings.Row{
		Mid:    lastLot,
		Size:   [2]float32{scale.Units(7), scale.Units(5.5)},
		Turn:   200,
		Floors: 2,
	})
	return errors.Join(
		board.Spawn[villageRow](level, nil),
		board.Spawn[heroRow](level, board.Sides{
			PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
		}),
	)
}

func (a *arena) defineScenes() []game.Scene {
	main := &mainScene{arena: a}
	return []game.Scene{ui.NewScene(MainScene, main.screen()).
		Input(a.players.Handle).
		Issue(a.players.IssueAs(a.player))}
}

func (a *arena) update(ctx goke.RunCtx, d time.Duration) {
	a.pave()
	a.buildings.RunPlan(ctx, d)
	a.world.RunPlan(ctx, d)
	a.light.WithDistant(sunAt(a.world.Read(0).Clock().Time())) // the game's own sun, of the moment
	a.light.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.interiors.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
