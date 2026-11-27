package site

import (
	"slices"
	"testing"
)

// TestAPlaceWorkedOutIsKeptAlikeWhereverItLies keeps places half a grain off the grid either
// side of the world's corner and moved across the world by whole grains: each lies where it
// lay, moved.
func TestAPlaceWorkedOutIsKeptAlikeWhereverItLies(t *testing.T) {
	for _, x := range []float64{-1.5 * grain, -0.5 * grain, 0.5 * grain, 2.5 * grain} {
		at := xy{x, -x}.placed()
		for _, by := range []float64{1000, 37544.5, 61000.25} {
			moved := xy{x + by, by - x}.placed()
			if float64(moved.X)-by != float64(at.X) || float64(moved.Y)-by != float64(at.Y) {
				t.Errorf("%g kept at %v, moved by %g at %v", x, at, by, moved)
			}
		}
	}
}

// TestACellOfOneStationRunsAlongTheStretchOfItsPath holds the line of a cell whose rows stand at
// one station alone to the stretch of path they are laid along, through the station, and a
// station standing alone, of no such stretch, to none.
func TestACellOfOneStationRunsAlongTheStretchOfItsPath(t *testing.T) {
	f := frame{at: xy{5, 101}, ends: [2]xy{{0, 101}, {9, 101.2}}}
	want := []xy{{0, 101}, {5, 101}, {9, 101.2}}
	if got := alone(f); !slices.Equal(got, want) {
		t.Errorf("the line %v, want %v", got, want)
	}
	if got := alone(frame{at: xy{5, 101}}); got != nil {
		t.Errorf("a station alone of no stretch has the line %v", got)
	}
}
