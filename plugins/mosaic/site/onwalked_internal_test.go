package site

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func TestASpanTellsThePlaneItsEdgesLieOnAndNothingFarFromThem(t *testing.T) {
	plane := func(x, y float32) float64 { return 0.03*float64(x) + 0.02*float64(y) }
	w := &span{by: map[[2]int32][]int32{}}
	for _, y := range []float32{0, 6} {
		for x := float32(0); x < 40; x += 4 {
			w.add(geom.NewVec(x, y), geom.NewVec(x+4, y), plane(x, y), plane(x+4, y))
		}
	}
	for _, at := range []xy{{20, 3}, {13, 1}, {26, 5.5}, {20, 0}, {31, 6}} {
		got, share := w.at(at, 0.5)
		want := plane(float32(at.x), float32(at.y))
		if math.Abs(got-want) > 0.005 || share != 1 {
			t.Fatalf("between its edges at %v the span tells %g, share %g: the plane %g", at,
				got, share, want)
		}
	}
	if _, share := w.at(xy{20, 6 + walkedReach}, 0.5); share != 0 {
		t.Fatalf("%g m from its edges a place is the span's by %g", walkedReach, share)
	}
	if _, share := w.at(xy{20, 3}, 0.5+walkedMost+1.2); share != 0 {
		t.Fatalf("a place %g from what its edges tell is the span's by %g", walkedMost+0.6, share)
	}
	mid, half := w.at(xy{20, 6 + (walkedWhole+walkedReach)/2}, 0.5)
	if half <= 0 || half >= 1 || mid < plane(0, 0) || mid > plane(40, 6) {
		t.Fatalf("amid its reach a place is the span's by %g, told %g", half, mid)
	}
}
