package main

import (
	"flag"
	"log"
	"slices"
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/gravity"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/players"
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
	bridges    *bridges.Plugin
	tunnels    *underground.Plugin
	interiors  *interiors.Plugin
	selection  *selection.Plugin
	driving    *driving.Plugin
	cameras    *cameras.Plugin
	tele       *telemetry.Plugin
	players    *players.Plugin

	player *players.Player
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
			"one with none. The ground's own cells lie whole under the roads (F10 shows the " +
			"board's grid). A hero walks them on WSAD, over the bridge and through the tunnel; " +
			"V rides him, behind and then inside. The cursor in a corner turns the camera, = " +
			"and - draw it in and out; ~ shows the sectors' levels.",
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
		Spawn(a.spawn).
		Scenes(a.defineScenes).
		Shows(MainScene, telemetry.SceneName).
		Update(a.update)
	gram.Run(game.New(props, mainStage))
}

func (a *arena) makePlugins(w *world.Plugin) {
	a.world = w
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
	a.topography = topography.NewPlugin(a.world, a.board, a.light, topography.Config{})
	a.bridges = bridges.NewPlugin(a.world, a.board, bridges.Config{})
	a.tunnels = underground.NewPlugin(a.world, a.board, underground.Config{})
	a.interiors = interiors.NewPlugin(a.world, a.board)
	a.selection = selection.NewPlugin(a.world)
	a.driving = driving.NewPlugin(a.world, a.motion, a.selection).WithGround(a.board)
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Cell:        8,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
		Arm:         cameras.Arm{Pitch: 20, Distance: 4, Aim: 1, Tilts: true, Zooms: true},
	})
	a.tele = telemetry.NewPlugin(a.world).With(a.topography.Read(0).Reporter())
	a.players = players.NewPlugin(a.world, a.collision, a.cameras, a.board, a.topography,
		a.selection, a.driving, a.light)
	a.light.WithDistant(sun)
}

func (a *arena) defineFigures() {
	a.board.Tiles(tiles()...)
	a.board.Surfaces(surface{})
	a.board.Figures(hero{})
	a.bridges.Figures(bridge{})
	a.tunnels.Figures(tunnel{})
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

func (a *arena) spawn() error {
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
	return board.Spawn[heroRow](level, board.Sides{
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
	a.bridges.RunPlan(ctx, d)
	a.tunnels.RunPlan(ctx, d)
	a.world.RunPlan(ctx, d)
	a.light.RunPlan(ctx, d)
	a.motion.RunPlan(ctx, d)
	a.collision.RunPlan(ctx, d)
	a.gravity.RunPlan(ctx, d)
	a.board.RunPlan(ctx, d)
	a.interiors.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.driving.RunPlan(ctx, d)
	a.selection.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
