package main

import (
	"flag"
	"log"
	"slices"
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/players"
	"github.com/kjkrol/gram/plugins/roads"
	"github.com/kjkrol/gram/plugins/telemetry"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

const (
	TPS          = 60
	WorldSide    = 8192
	ScreenWidth  = 1280
	ScreenHeight = 800
	StartZoom    = 0.8
	// a sector's side in the space's buckets: 256 m, half the level's tile, as it is baked
	SectorBuckets = 2
	TileSide      = 512
	// how near the points of the ground told from afar stand at the least, metres: a triangle
	// of it about two pixels at the cameras' farthest
	FarApart = 16
)

type arena struct {
	world      *world.Plugin
	light      *light.Plugin
	board      *board.Plugin
	topography *topography.Plugin
	roads      *roads.Plugin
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
		Title: "gram look ground",
		Description: "Hills and roads over eight kilometres of a ground laid as a mosaic, " +
			"baked ahead into its level's tiles (make level-look-ground) and read tile by " +
			"tile as the camera moves: from far off, the camera all the way out (- and the " +
			"wheel), the roads are ribbons as on a map and the hills a few large faces; " +
			"drawn in (=) the ground under the camera comes finer sector by sector, the " +
			"roads get their lanes, their kerbs standing over them, pavements and verges, a " +
			"crossing and the forks their rounded corners. Shift+R lays a road by its ends " +
			"and the points it bends through (1 a residential one, 2 a secondary, 3 a " +
			"primary), Shift+X razes one, and the road built is a ribbon from far off as " +
			"the level's own are, the main roads seen from farthest off, the lesser gone " +
			"sooner. The cursor in a corner turns the " +
			"camera, at an edge scrolls it; ~ shows the sectors' levels and how many of the " +
			"ground's meshes are read, F10 the board's grid, the outlines of its cells " +
			"drawn on the ground closely.",
		ScreenWidth: ScreenWidth, ScreenHeight: ScreenHeight, Resizable: true,
		TargetTPS: TPS,
	}
	a := &arena{}
	mainStage := stage.New(LookGroundStage).
		World(world.Config{
			Space:    world.SpaceCfg{Width: WorldSide, Height: WorldSide},
			Entities: world.EntitiesCfg{MaxCount: 4096, MinSize: 1, MaxSize: 16},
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
		Controls(a.bindKeys).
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
		panic("the level does not lie baked: make level-look-ground bakes it: " + err.Error())
	}
	a.light = light.NewPlugin(a.world, light.Config{})
	a.board = board.NewPlugin(cells, &cell.SingleOccupancy{}, a.world)
	a.topography = topography.NewPlugin(a.world, a.board, a.light, topography.Config{})
	a.roads = roads.NewPlugin(a.world, a.board, roads.Config{
		Kind:   ResidentialHighway,
		Kinds:  highways,
		Baking: bakedBy(),
	}).WithPatcher(a.topography.Write())
	a.cameras = cameras.NewPlugin(a.world, cameras.Config{
		Turn:        true,
		Tilt:        true,
		Perspective: true,
		Cell:        8,
		HeightUnit:  1,
		Cage:        a.topography.Read(0),
	})
	a.tele = telemetry.NewPlugin(a.world).With(a.topography.Read(0).Reporter())
	a.players = players.NewPlugin(a.world, a.cameras, a.board, a.topography, a.light, a.roads)
	a.light.WithDistant(sun)
}

func (a *arena) defineFigures() {
	a.board.Tiles(tiles()...)
	a.board.Surfaces(surface{})
}

func (a *arena) definePlayer() error {
	a.player = a.players.Local("player")
	view := cameras.Keys{
		Wheel:       true,
		ZoomIn:      control.KeyEqual,
		ZoomOut:     control.KeyMinus,
		CornersTurn: true,
	}
	return a.player.Bind(slices.Concat(
		a.players.DefaultBindings(),
		a.world.DefaultBindings(),
		a.light.DefaultBindings(),
		a.roads.DefaultBindings(),
		a.cameras.Bindings(view),
	)...)
}

// highways are what the road tool lays, keys 1 to 3 in turn
var highways = []string{ResidentialHighway, SecondaryHighway, PrimaryHighway}

func (a *arena) bindKeys() error {
	keys := []control.Key{control.Key1, control.Key2, control.Key3}
	var bindings []control.Binding
	for i, name := range highways {
		bindings = append(bindings, control.Give(control.KeyPress{Key: keys[i]},
			"Lay a "+name, roads.Kind{Name: name}).With(roads.Tool))
	}
	return a.player.Bind(bindings...)
}

func (a *arena) spawn() error {
	_, err := a.board.Lay(boardFiles, "board.yaml")
	return err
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
	a.board.RunPlan(ctx, d)
	a.topography.RunPlan(ctx, d)
	a.roads.RunPlan(ctx, d)
	a.cameras.RunPlan(ctx, d)
	a.players.RunPlan(ctx, d)
	ctx.Sync()
}
