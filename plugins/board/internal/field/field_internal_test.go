package field

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/terrain"
	"github.com/kjkrol/gram/plugins/world"
)

func TestField_TheCoverFollowsEveryChangeOfACell(t *testing.T) {
	grid := grid.DefaultGrids{}.Square(8, 1, 10)
	cells := terrain.New(grid)
	f := newField(grid, cells, func(cell.ID) float32 { return 0 })
	cells.SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	veiled := cell.Kind{Pace: 1, Allows: cell.Land, Veil: 0.5, Veils: cell.Land}
	c3 := grid.At(3, 0)
	c6 := grid.At(6, 0)
	cells.Set(c3, veiled)
	walk := func() (stretches [][2]float32) {
		f.Walk(
			geom.NewVec(0, 5),
			geom.NewVec(1, 0),
			80,
			world.Layers(cell.Land),
			func(near, far, _, _, tau float32) bool {
				stretches = append(stretches, [2]float32{near, far})
				return true
			},
		)
		return stretches
	}
	if got := walk(); len(got) != 1 || got[0] != [2]float32{30, 40} {
		t.Fatalf("walked through %v, want the veiled cell from 30 to 40", got)
	}
	cells.Set(c6, veiled)
	if got := walk(); len(got) != 2 || got[1] != [2]float32{60, 70} {
		t.Errorf("walked through %v after a second one, want it from 60 to 70 too", got)
	}
}

// a field kept by the cells as they change, as a board keeps its own
func newField(g grid.Lattice, cells *terrain.Cells, altitude func(cell.ID) float32) *Field {
	f := New(g, cells.Read(), altitude)
	cells.Notify(f.Veil, f.Veils)
	return f
}

var water = cell.Kind{Name: cell.Named("water"), Pace: 1, Allows: cell.Water}

func TestGround_OverhangIsTheAreaOverGroundThatDoesNotTakeTheEntity(t *testing.T) {
	const size = 32
	grid := grid.DefaultGrids{}.Square(4, 4, size)
	cellAt := func(x, y uint32) cell.ID { c := grid.At(x, y); return c }
	cells := terrain.New(grid)
	f := newField(grid, cells, func(cell.ID) float32 { return 0 })
	cells.SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	cells.Set(cellAt(2, 1), water)
	edge := float32(2 * size)
	box := geom.NewAABBAt(geom.NewVec(edge-6, size+2), 10, 10) // 4 of its 10 across over the water
	for _, c := range []struct {
		layers world.Layers
		want   float32
		// no layers: every plane
	}{{world.Layers(cell.Land), 40}, {world.Layers(cell.Water), 60}, {world.Layers(cell.Land |
		cell.Water), 0}, {0, 0}} {
		if got := f.Overhang(c.layers, box); f32.Abs(got-c.want) > f32.Eps(c.want) {
			t.Errorf("layers %v: overhang %v, want %v", c.layers, got, c.want)
		}
	}
	if got := f.Overhang(world.Layers(cell.Land), geom.NewAABBAt(geom.NewVec(-5, -5), 10,
		10)); got != 0 {
		t.Errorf("off the board the overhang is %v, want none", got)
	}
}

func TestField_VersionAndChangesAreTheCells(t *testing.T) {
	grid := grid.DefaultGrids{}.Square(8, 1, 10)
	cells := terrain.New(grid)
	f := newField(grid, cells, func(cell.ID) float32 { return 0 })
	cells.SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	same := func() {
		t.Helper()
		if f.Version() != cells.Version() || f.Changes() != cells.Changes() {
			t.Fatalf("the field counts %d and %d, the cells %d and %d",
				f.Version(), f.Changes(), cells.Version(), cells.Changes())
		}
	}
	same()
	version, changes := f.Version(), f.Changes()
	cells.Set(grid.At(3, 0), cell.Kind{Pace: 1, Allows: cell.Land, Veil: 0.5, Veils: cell.Land})
	same()
	if f.Version() == version && f.Changes() == changes {
		t.Error("a cell set moved neither count")
	}
}
