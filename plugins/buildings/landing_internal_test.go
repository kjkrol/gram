package buildings

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
)

// A house on a slope: the ground before its door falls away under the threshold where its steps
// start, so they are laid, while the cell before the door, rising along the wall, lies a hair
// over its floor or under it.
func TestLanding_OnACellAHairOverTheThresholdNoneIsLaidSunkUnderIt(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 4)
	door, _ := g.CellAt(geom.NewVec(14, 14))
	l := layout{door: door, way: 0}
	porch, _ := g.Toward(door, l.way)
	rooms := []house{{floor: 123.575, storey: 1}}
	steps := flight{treads: 1, foot: geom.NewVec(16.5, 14), way: geom.NewVec(1, 0),
		head: geom.NewVec(16, 14)}
	spec := Spec{hung: modelDoor{wide: 0.9}}
	for _, c := range []struct {
		name  string
		level float32
		laid  bool
	}{
		{"a hair over the threshold", 123.596, false},
		{"as high as the threshold", 123.575, false},
		{"under the threshold", 123.3, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			land, ok := spec.landing(l, rooms, g, steps, func(at cell.ID) float32 {
				if at != porch {
					t.Fatalf("the level of %d asked for, want the porch's %d", at, porch)
				}
				return c.level
			})
			if ok != c.laid {
				t.Fatalf("a landing laid %v, want %v", ok, c.laid)
			}
			if ok && (land.Floor.Sunk() || land.Floor.Height <= 0 || land.At != porch) {
				t.Errorf("the landing stands %v over %d, want over the porch %d", land.Floor.Height,
					land.At, porch)
			}
		})
	}
}
