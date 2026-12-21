package main

import (
	"embed"
	"errors"
	"slices"
	"time"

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
	GridWidth    = 96
	GridHeight   = 72
	CellSize     = 32
	WorldWidth   = GridWidth * CellSize
	WorldHeight  = GridHeight * CellSize
	ScreenWidth  = 1024
	ScreenHeight = 640
	MaxEntCount  = 1024
	StartZoom    = 4
	// an oak's box, the largest, and a sector's side in the space's buckets
	LargestBox    = 64
	SectorBuckets = 2
)

// a cell is 4 m across and everything on it as big as in life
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
		Title: "gram look fields",
		Description: "A valley in relief at life size, its kinds of ground side by side, each " +
			"textured from photographs in two tiers: a meadow, two ploughed fields on a flat " +
			"stretch and terraces up the south slope ploughed between banks of grass, a sandy " +
			"hollow, a gravel road along the valley's floor, a rock flank in the north-west " +
			"and a wood's floor under oaks and pines in the north-east. From above each ground " +
			"shows its patches as from a plane; round the hero's feet its blades of grass, " +
			"clods, grains and stones as from where he stands. The hero walks on WSAD; V " +
			"rides him, from behind, then through his eyes, then loose again. = and - or the " +
			"wheel zoom, the cursor in a corner turns the camera, R and F tilt it, a day " +
			"lasts three minutes.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(LookFieldsStage).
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
				// pixels a metre over 8: the close scale from 40, L0 from 128 at the feet of a
				// hero ridden; the standard from 16, the camera above at its start showing 32
				Scales: [lod.Levels - 1]float32{16, 5, 2, 0.8, 0.1, 0},
				Fold:   1,
			},
			Heights: true,
		}).
		Plugins(a.makePlugins).
		Figures(a.defineFigures).
		Players(a.definePlayer).
		Effects(a.defineEffects).
		Rules(a.defineRules).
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
	a.atmosphere = atmosphere.NewPlugin(a.world, a.light, atmosphere.Config{
		Calendar: calendar.Config{
			DayRealTime: 3 * time.Minute,
			Start:       10 * time.Hour,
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
	a.board.Tiles(tiles()...)
	a.board.Surfaces(surface{})
	a.forest.Figures(wood{})
	a.board.Figures(hero{})
}

func (a *arena) defineEffects() {
	a.world.Write().Effects().Define(StillEf,
		effect.Spec{effect.Described("Standing still: looking about.")})
}

// standing, the hero looks about; moving, he looks ahead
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

func (a *arena) spawn() error {
	level, err := a.board.Lay(mapFile, "map.yaml")
	if err != nil {
		return err
	}
	a.topography.Write().Seed(level.Heights())
	return errors.Join(
		board.Spawn[woodRow](level, nil),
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
