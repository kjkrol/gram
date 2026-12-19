package traffic

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// a unit standing past the start of its walk is led on from where it stands; a way on another
// level further on, a deck passing nearer than the way to its head, is not
func TestAWalkIsRejoinedShortOfWhereItGoesOntoAnotherLevel(t *testing.T) {
	v := geom.NewVec
	across := []geom.Vec{v(0, 0), v(20, 0), v(24, 0), v(24, -40)}
	got, passed := rejoin(v(5, 0.5), slices.Clone(across), 1, 1)
	if passed != 0 || got[0] != v(5, 0) || len(got) != len(across) {
		t.Errorf("standing past the walk's start, rejoined %v passing %d, want from (5, 0)", got,
			passed)
	}
	// across a field to a road's end 28 m off, then back along a deck passing 24 m off
	decked := []geom.Vec{v(20, 20), v(24, 20), v(24, -20)}
	got, passed = rejoin(v(0, 0), slices.Clone(decked), 1, 1)
	if passed != 0 || got[0] != decked[0] {
		t.Errorf("beside the deck beyond the cell, rejoined %v passing %d, want the walk whole",
			got, passed)
	}
}

// a box keeps square to the world, reaching corner first across a wall turned 45 degrees; a round
// body reaches its radius any way
func TestABodyReachesAcrossAWallAsItsShapeSays(t *testing.T) {
	slant := geom.NewVec(math.Sqrt2/2, math.Sqrt2/2)
	boxed, round := body{size: geom.NewVec(2, 2)}, body{size: geom.NewVec(2, 2), round: true}
	for _, tc := range []struct {
		name string
		b    body
		u    geom.Vec
		want float32
	}{
		{"a box square on", boxed, geom.NewVec(1, 0), 1},
		{"a box aslant", boxed, slant, math.Sqrt2},
		{"round square on", round, geom.NewVec(1, 0), 1},
		{"round aslant", round, slant, 1},
	} {
		if got := tc.b.across(tc.u); f32.Abs(got-tc.want) > 1e-5 {
			t.Errorf("%s: reaches %v, want %v", tc.name, got, tc.want)
		}
	}
}
