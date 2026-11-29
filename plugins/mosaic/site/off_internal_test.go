package site

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func TestARingWithHolesIsCutIntoTrianglesCoveringItButTheHoles(t *testing.T) {
	v := geom.NewVec
	// a junction's outline round a bend, its islands a square and a triangle
	ring := []geom.Vec{v(0, 0), v(30, 0), v(30, 10), v(20, 10), v(20, 30), v(0, 30)}
	holes := [][]geom.Vec{{v(3, 3), v(3, 7), v(7, 7), v(7, 3)}, {v(5, 20), v(12, 20), v(5, 26)}}
	var sum float64
	for _, tr := range cutOf(ring, holes) {
		a := ringArea(tr[:]) / 2
		if a <= 0 {
			t.Errorf("a triangle %v turns right or covers nothing", tr)
		}
		sum += a
	}
	if want := 30*10 + 20*20 - 16 - 21.0; math.Abs(sum-want) > 1e-6 {
		t.Errorf("the triangles cover %g m², the ring but its holes %g", sum, want)
	}
	if got := cutOf(TurnedLeft(ring)[:3], nil); len(got) != 1 {
		t.Errorf("a triangle is cut into %d", len(got))
	}
}
