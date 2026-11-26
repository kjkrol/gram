package field_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/world"
)

type fieldStage struct {
	load bool // entered from the quicksave
	grid grid.Lattice

	world     *world.Plugin
	motion    *motion.Plugin
	collision *collision.Plugin
	board     *board.Plugin
	stack     game.Scenes
}

func (g *fieldStage) Name() string { return "stage" }

func (g *fieldStage) Init(ctx game.Initializer) error {
	g.world = ctx.UseWorld(world.Config{
		Space: world.SpaceCfg{Width: 6 * boardtest.CellSize, Height: 16 * boardtest.CellSize},
		Entities: world.EntitiesCfg{
			MaxCount: 8,
			MinSize:  boardtest.UnitSize,
			MaxSize:  boardtest.UnitSize,
		},
		Heights: true,
	})
	g.motion = motion.NewPlugin(g.world)
	if err := ctx.Use(g.motion); err != nil {
		return err
	}
	g.collision = collision.NewPlugin(g.world, g.motion)
	if err := ctx.Use(g.collision); err != nil {
		return err
	}
	g.board = board.NewPlugin(g.grid, &cell.MultipleOccupancy{}, g.world).
		WithMotion(g.motion, cell.DefaultHiking).
		WithCollision(g.collision)
	g.board.Read(0).CellKinds().Define("grass", cell.Kind{Pace: 1, Allows: cell.Land})
	g.board.Read(0).CellKinds().Define("wall", cell.Kind{Pace: 1, Solid: true})
	if err := ctx.Use(g.board); err != nil {
		return err
	}
	return nil
}

func (g *fieldStage) Loaded() error { return nil }

func (g *fieldStage) Spawn() error {
	var cells []cell.Entry
	for y := uint32(1); y <= 14; y++ {
		c := g.grid.At(3, y)
		cells = append(cells, cell.Entry{Kind: "wall", Cell: c})
	}
	g.board.Write().Seed(board.Layout{Default: "grass", Cells: cells})
	return nil
}

func (g *fieldStage) Update(ctx goke.RunCtx, d time.Duration) {
	g.world.RunPlan(ctx, d)
	g.motion.RunPlan(ctx, d)
	g.collision.RunPlan(ctx, d)
	g.board.RunPlan(ctx, d)
	ctx.Sync()
}

func (g *fieldStage) Stack() game.Scenes {
	if g.stack == nil {
		g.stack, _ = game.NewStack()
	}
	return g.stack
}

func (g *fieldStage) solidCells() int {
	n := 0
	all := geom.NewAABBAt(geom.NewVec(0, 0), 6*boardtest.CellSize, 16*boardtest.CellSize)
	g.board.Read(0).Cover().(collision.Field).Solid(
		world.Layers(cell.Land),
		collision.Everywhere,
		all,
		func(collision.FieldBox) bool { n++; return true },
	)
	return n
}

func TestField_ALoadedBoardIsSolidWhereItWasSavedWithNoEntityForIt(t *testing.T) {
	t.Chdir(t.TempDir())
	grid := grid.DefaultGrids{}.Square(6, 16, boardtest.CellSize)

	fresh := &fieldStage{grid: grid}
	eng := engine.NewEngine(boardtest.OneStageGame{Stage: fresh, GameProps: game.Props{}})
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if got := fresh.solidCells(); got != 14 {
		t.Fatalf("fresh board is solid in %d cells, want the 14 of the wall", got)
	}
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded := &fieldStage{grid: grid, load: true}
	eng2 := engine.NewEngine(boardtest.OneStageGame{Stage: loaded, GameProps: game.Props{}})
	if err := eng2.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := eng2.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	for range 3 {
		if err := eng2.Update(); err != nil {
			t.Fatalf("Update: %v", err)
		}
	}
	if got := loaded.solidCells(); got != 14 {
		t.Errorf("loaded board is solid in %d cells, want the 14 of the wall", got)
	}
	if got := loaded.world.Res.Telemetry.Count; got != 0 {
		t.Errorf("telemetry counts %d entities, want none: the wall is cells", got)
	}
}
