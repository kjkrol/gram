package main

import (
	"embed"
	"errors"
	"slices"
	"time"

	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/atmosphere"
	"github.com/kjkrol/gram/plugins/atmosphere/calendar"
	"github.com/kjkrol/gram/plugins/atmosphere/climate"
	"github.com/kjkrol/gram/plugins/atmosphere/climate/weather"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

const (
	TPS          = 60
	GridWidth    = 64
	GridHeight   = 40
	CellSize     = 32
	WorldWidth   = GridWidth * CellSize
	WorldHeight  = GridHeight * CellSize
	ScreenWidth  = 1024
	ScreenHeight = 640
	MaxEntCount  = 2048
	// how long the hero's wave lasts, its clip's length
	waveLasts = 1250 * time.Millisecond
	StartZoom = 4
	// an oak's box, the largest, and a sector's side in the space's buckets
	LargestBox    = 64
	SectorBuckets = 4
)

// a cell is 4 m across and every model as big as it was made
var scale = world.Scale{Metres: 4.0 / CellSize}

//go:embed map.yaml
var mapFile embed.FS

type arena struct {
	world      *world.Plugin
	motion     *motion.Plugin
	light      *light.Plugin
	collision  *collision.Plugin
	board      *board.Plugin
	topography *topography.Plugin
	atmosphere *atmosphere.Plugin
	forest     *forest.Plugin
	selection  *selection.Plugin
	driving    *driving.Plugin
	nav        *navigation.Plugin
	cameras    *cameras.Plugin
	players    *players.Plugin

	player *players.Player
}

func main() {
	props := game.Props{
		Title: "gram look models",
		Description: "A meadow whose things are models made in Blender and read from " +
			"glTF files: a hero and villagers, lanterns, a well, a fountain, a cart, crates, " +
			"barrels, a bench, a signpost, rocks, bushes cut out of a picture of leaves, and " +
			"a wood of oaks and pines swaying in the wind. Each stands whole in relief near " +
			"the camera, lit by the sun of a day three minutes long, shaded by the ground and " +
			"the clouds, and is a photograph of itself beyond: its cards once the bodies are " +
			"drawn in on the settings screen (F10), its shadow its own shape near and a patch " +
			"in its outline's shape beyond. The well, the fountain, the crates and the rocks " +
			"stop the hero by their outlines, turned as they stand, and whoever is sent " +
			"past one walks round it. The carts stand on their four wheels as the meadow " +
			"slopes under them, their shafts let down on the grass; one clicked rolls where " +
			"it is sent or driven on WSAD. The hero walks on WSAD turned the way he " +
			"heads, his legs and arms swinging as his file's skeleton says, looks about " +
			"standing and waves on G; the villagers walk their rounds the same; a mill's " +
			"sails go round and a gate swings open and shut on E. The well's stones stand out " +
			"of their joints by a normal map, the fountain's ball of bronze gleams where it " +
			"throws the sun at the eye, and the lanterns, read from a file in parts, shine " +
			"with their flame's picture and light the path from dusk. = and - or the wheel " +
			"zoom, the cursor in a corner turns the camera, V rides the hero.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(LookModelsStage).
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
				// a metre in 20 pixels is the standard scale; the camera drawn all the way
				// out shows one in 10, too near for the sheets, where a tree is a few pixels
				Scales: [lod.Levels - 1]float32{0, 0, 2.5, 1, 0.1, 0},
				Fold:   1,
			},
			Heights: true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Effects(a.defineEffects).
		Rules(a.defineRules).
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
	a.collision = collision.NewPlugin(a.world, a.motion).WithOutlines()
	grid := grid.DefaultGrids{}.Square(GridWidth, GridHeight, CellSize)
	a.board = board.NewPlugin(grid, &cell.SingleOccupancy{}, a.world).
		WithMotion(a.motion, cell.DefaultHiking).
		WithCollision(a.collision)
	a.topography = topography.NewPlugin(a.world, a.board, a.light, topography.Config{})
	a.atmosphere = atmosphere.NewPlugin(a.world, a.light, atmosphere.Config{
		Calendar: calendar.Config{
			DayRealTime: 3 * time.Minute,
			Start:       9 * time.Hour,
			Season:      calendar.Summer,
		},
		Climate: climate.Config{Start: weather.Fair},
	}).Over(a.board)
	a.forest = forest.NewPlugin(a.world, a.board)
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.nav = navigation.NewPlugin(a.board, a.world, a.motion, a.selection, a.driving).
		WithCollision(a.collision)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Cell:        CellSize,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
		Arm:         cameras.Arm{Pitch: 25, Distance: 1.5, Aim: 0.8, Tilts: true, Zooms: true},
	})
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.atmosphere,
		a.topography, a.selection, a.nav, a.driving, a.light)
	a.board.Write().ShowGrid(false)
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	walk := driving.Compass{
		Up: control.KeyW, Down: control.KeyS, Left: control.KeyA, Right: control.KeyD,
		In: camera.Outside,
	}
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
		a.atmosphere.DefaultBindings(),
		a.selection.DefaultBindings(),
		a.nav.DefaultBindings(),
		a.light.DefaultBindings(),
		a.cameras.Bindings(view),
		walk.Bindings(),
		inside.Bindings(),
	)...)
}

func (a *arena) defineFigures() {
	a.board.Tiles(grass{}, path{})
	a.board.Surfaces(surface{})
	a.forest.Figures(wood{})
	a.board.Figures(hero{}, villager{}, cart{}, lantern{}, gate{},
		prop{kind: MillKind, turns: TurnClip, stops: true},
		prop{kind: WellKind, stops: true},
		prop{kind: FountainKind, stops: true},
		prop{kind: CrateKind, stops: true},
		prop{kind: BarrelKind, stops: true},
		prop{kind: BenchKind},
		prop{kind: SignKind, stops: true},
		prop{kind: RockKind, stops: true},
		prop{kind: BushKind})
}

// what the hero and the villagers share: standing still, and the hero's wave
func (a *arena) defineEffects() {
	fx := a.world.Write().Effects()
	fx.Define(StillEf, effect.Spec{effect.Described("Standing still: looking about.")})
	fx.Define(WavingEf, effect.Spec{
		effect.Described("Waving: an arm raised for a moment."),
		effect.Lasts(waveLasts),
	})
}

// standing, a walker looks about; moving, he looks ahead
func (a *arena) defineRules() {
	fx := a.world.Write().Effects()
	a.world.Roles().Define(WalkerRole,
		act.Branch[motion.Moving]{
			Name: "stands still",
			When: cond.Self.If(motion.Still()).
				And(cond.Self.If(cond.Not(fx.Named(StillEf)))),
			Then: act.Self.Put(fx.Named(StillEf)),
		},
		act.Branch[motion.Moving]{
			Name: "moves on",
			When: cond.Self.If(cond.Not(motion.Still())),
			Then: act.Self.Take(fx.Named(StillEf)),
		},
	)
}

func (a *arena) defineCommands() {
	a.world.Commands().Define(WaveCmd,
		ceremony.Put(a.world.Write().Effects().Named(WavingEf)).On(ceremony.Named(HeroName)))
	a.world.Commands().Define(SwingGateCmd,
		ceremony.Toggle(a.world.Write().Effects().Named(GateAjarEf)).
			On(ceremony.Group(GateGroup)))
}

func (a *arena) bindKeys() error {
	return a.player.Bind(
		control.Give(control.KeyPress{Key: control.KeyG}, "Wave",
			a.world.Commands().Named(WaveCmd)),
		control.Give(control.KeyPress{Key: control.KeyE}, "Swing the gate: open, or shut",
			a.world.Commands().Named(SwingGateCmd)),
	)
}

func (a *arena) spawn() error {
	level, err := a.board.Lay(mapFile, "map.yaml")
	if err != nil {
		return err
	}
	a.topography.Write().Seed(level.Heights())
	return errors.Join(
		board.Spawn[woodRow](level, nil),
		board.Spawn[propRow](level, nil),
		board.Spawn[gateRow](level, nil),
		board.Spawn[lanternRow](level, nil),
		board.Spawn[heroRow](level, board.Sides{
			PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
		}),
		board.Spawn[cartRow](level, board.Sides{
			PlayerSide: {players.Give{To: a.player.ID}, selection.Allow{}},
		}),
		board.Spawn[villagerRow](level, board.Sides{VillageSide: {}}),
	)
}

func (a *arena) defineScenes() []game.Scene {
	main := &mainScene{arena: a}
	return []game.Scene{ui.NewScene(MainScene, main.screen()).
		Input(a.players.Handle).
		Issue(a.players.IssueAs(a.player))}
}

func (a *arena) update(ctx goke.RunCtx, d time.Duration) {
	a.world.RunPlan(ctx, d)
	a.light.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.forest.RunPlan(ctx, d)
	a.nav.RunPlan(ctx, d)
	a.atmosphere.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
