package traffic

import (
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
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
