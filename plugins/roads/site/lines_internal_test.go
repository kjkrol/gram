package site

import "testing"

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
