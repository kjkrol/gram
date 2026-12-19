package buildings_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// a small house of a room a storey, 4 by 3 m (testdata/house.glb), a metre 4 units
const smallHouseKind = "small house"

type smallHouse struct{}

var _ buildings.Figure = smallHouse{}

func (smallHouse) Define(p *buildings.Plugin) {
	glb, err := os.ReadFile(filepath.Join(testdata, "house.glb"))
	if err != nil {
		panic(err)
	}
	p.Types().Define(smallHouseKind, buildings.Spec{Mesh: model.Must(glb).Scaled(4)})
}

func TestHung_ThousandsOfHousesStoodAtTheStartHangInOneChangeOfTheLattice(t *testing.T) {
	const side, houses, kept = 50, 2000, 20000
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(side, side, 32), kept)
	var p *buildings.Plugin
	var ecs *goke.ECS
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("town").
		World(world.Config{
			Space:    world.SpaceCfg{Width: side * 32, Height: side * 32},
			Entities: world.EntitiesCfg{MaxCount: 1 << 16, MinSize: 1, MaxSize: 64},
			Heights:  true,
		}).
		Plugins(func(w *world.Plugin) {
			b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
			b.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			topo := topography.NewPlugin(w, b, nil, topography.Config{})
			topo.Write().Relief().SetHeights(flat)
			rooms := interiors.NewPlugin(w, b)
			p = buildings.NewPlugin(w, b).WithRooms(rooms)
			update = func(rc goke.RunCtx, d time.Duration) {
				p.RunPlan(rc, d)
				w.RunPlan(rc, d)
				b.RunPlan(rc, d)
				rooms.RunPlan(rc, d)
				topo.RunPlan(rc, d)
				rc.Sync()
			}
		}).
		Figures(func() { p.Figures(smallHouse{}) }).
		Effects(func(ctx game.Initializer) { ecs = ctx.ECS() }).
		Spawn(func() {
			// turned off whole cells, a house a cell, its rooms hung at the first step
			for k := range houses {
				x, y := float32(k%side)*32+16, float32(k/side)*32+16
				p.Write().Stand(smallHouseKind, buildings.Row{Mid: [2]float32{x, y}, Turn: 30})
			}
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	if err := engine.NewEngine(oneStageGame{stage: st}).Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	r, _ := grid.RoomedOf(g)
	before := r.Hangs()
	ecs.Tick(frame)
	n := 0
	r.EachCell(func(c cell.ID) {
		if r.Walled(c) {
			n++
		}
	})
	if n != houses {
		t.Fatalf("%d rooms hang after the first step, want a house's one each of %d", n, houses)
	}
	if copies := r.Hangs() - before; copies != 1 {
		t.Errorf("the lattice's rooms were copied %d times hanging %d houses, want once", copies,
			houses)
	}
}
