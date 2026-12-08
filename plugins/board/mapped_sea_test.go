package board_test

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
)

// TestLay_AWalkerDrownsOnACellTheSeaDrawsMostOf bakes the mosaic's flat testdata, lays its
// cells as a board and stands a walker on a cell of the sea's that rises over zero at a corner
// (the sea's for most of it) and one on the ground's own: the first falls into the sea and
// drowns, the second stands.
func TestLay_AWalkerDrownsOnACellTheSeaDrawsMostOf(t *testing.T) {
	const side = 2048
	dir := t.TempDir()
	err := mosaic.Cut(os.DirFS("../mosaic/testdata/flat"), "level.yaml", dir,
		mosaic.Cutting{Tile: 512})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mosaic.Bake(m, worked.Roads, side, side, dir, "level.yaml",
		mosaic.Baking{}); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	// a cell of the sea's with a corner over zero, and one of the ground's own
	var wet, dry geom.Vec
	for row := range 4 {
		for col := range 4 {
			cs, err := level.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cs {
				risen := false
				for _, r := range c.Rings {
					for _, u := range r {
						risen = risen || u.Height > 0.05
					}
				}
				switch {
				case c.Kind == mosaic.SeaCell && risen && wet == (geom.Vec{}):
					wet = c.Middle
				case c.Kind == mosaic.GroundCell && dry == (geom.Vec{}):
					dry = c.Middle
				}
			}
		}
	}
	if wet == (geom.Vec{}) || dry == (geom.Vec{}) {
		t.Fatalf("no cell of the sea's rising over zero (%v) or of the ground's own (%v)", wet,
			dry)
	}
	var tables []string
	for k := range site.Kinds {
		tables = append(tables, fmt.Sprintf("%d: lane", k))
	}
	yaml := "geography:\n  board: {" + strings.Join(tables, ", ") +
		fmt.Sprintf(", %d: ground, %d: sea}\n", mosaic.GroundCell, mosaic.SeaCell) +
		fmt.Sprintf("units:\n  - {kind: swimmer, start: [%g, %g]}\n", wet.X, wet.Y) +
		fmt.Sprintf("  - {kind: walker, start: [%g, %g]}\n", dry.X, dry.Y)
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		kinds := brd.Read(0).CellKinds()
		kinds.Define("lane", cell.Kind{Pace: 1, Allows: cell.Land})
		kinds.Define("ground", cell.Kind{Pace: 1, Allows: cell.Land})
		kinds.Define("sea", cell.Kind{Pace: 1, Allows: cell.Water | cell.Air})
		units := board.NewUnits(brd, board.Shape{Size: boardtest.UnitSize},
			func(r unitRow) geom.Vec { return g.CellCenter(r.Start) })
		units.Define("swimmer", unit.Mover{Domain: cell.Land}, steering.Steering{})
		units.Define("walker", unit.Mover{Domain: cell.Land}, steering.Steering{})
		var l *board.Level
		if l, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(yaml)}},
			"board.yaml"); laid == nil {
			laid = board.Spawn[unitRow](l, nil)
		}
		if laid == nil {
			laid = brd.Populate()
		}
		return []act.Rule{act.Branch[unit.Standing]{
			Name: "drown",
			When: cond.Self.If(unit.Fallen()),
			Then: act.Self.Do(world.Despawn{}),
		}}
	}
	bw := boardtest.NewWorldIn(t, g, side, side, func(c *world.Config) {
		c.Entities.MaxCount = 1024
	}, prepare, nil)
	if laid != nil {
		t.Fatal(laid)
	}
	for range 10 {
		bw.Tick()
	}
	units := bw.Snapshot()
	if len(units) != 1 {
		t.Fatalf("%d units stand, want the walker on the ground alone", len(units))
	}
	got := middleOf(units[0])
	if math.Hypot(float64(got.X-dry.X), float64(got.Y-dry.Y)) > 1 {
		t.Errorf("the walker left stands at %v, want the one on the ground's own at %v", got,
			dry)
	}
}
