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

// TestALineTurningBackIsCutAtItsEndAndThinnedWithin holds a line folding back and forth over a
// metre at its start (Funchal's pavement 262) and once amid it: cut at its start, without one
// place amid it, it turns back nowhere.
func TestALineTurningBackIsCutAtItsEndAndThinnedWithin(t *testing.T) {
	way := []xy{{285.3, 255.8}, {284.3, 254.9}, {285.5, 255.4}, {286.5, 253.8}, {286.5, 254.8},
		{290, 258}, {300, 265}, {310, 272}, {309.5, 271.2}, {320, 279}, {330, 286}}
	got := unfolded(way)
	if foldAt(lineOf(got)) >= 0 {
		t.Errorf("the line %v still turns back", got)
	}
	if got[len(got)-1] != way[len(way)-1] || got[0].sub(way[0]).len() > foldEnd ||
		len(got) != len(way)-3 {
		t.Errorf("the line %v, from %v", got, way)
	}
}

// TestASeparatorsLineRunsOnceAmidItsKerbs holds a separator's pieces of line laid along its two
// kerbs, 3 m apart, the other way round, to one amid the two, a piece going on past its end
// kept to be joined there.
func TestASeparatorsLineRunsOnceAmidItsKerbs(t *testing.T) {
	along := []xy{{0, 0}, {4, 0}, {8, 0}, {12, 0}}
	across := []xy{{12, 3}, {8, 3}, {4, 3}, {1, 3}}
	on := []xy{{12, 0}, {16, 0}, {20, 0}}
	got := amid([][]xy{on, across, along})
	want := [][]xy{{{0, 1.5}, {4, 1.5}, {8, 1.5}, {12, 1.5}}, on}
	if len(got) != len(want) || !slices.Equal(got[0], want[0]) || !slices.Equal(got[1], want[1]) {
		t.Errorf("the pieces %v, want %v", got, want)
	}
}

// TestASeparatorsLineOutAndBackRunsOnceAmidItsWays holds the line of a separator laid out to its
// tip along one kerb and back along the other (the island's separator 143326) to one amid the
// two, half as long and turning back nowhere, and a line bent at a right angle to itself.
func TestASeparatorsLineOutAndBackRunsOnceAmidItsWays(t *testing.T) {
	way := []xy{{43997.09, 31212.066}, {43988.254, 31208.773}, {43985.918, 31207.547},
		{43985.484, 31206.36}, {43983.8, 31205.285}, {43983.06, 31206.227}, {43983.5, 31206.953},
		{43984.36, 31206.664}, {43990.113, 31209.633}, {43997.785, 31212.102},
		{43999.426, 31214.52}}
	got := halved(way)
	if l, half := lineOf(got).total, lineOf(way).total/2; l > half+1 || l < half-3 {
		t.Errorf("the line %v, %.2f m long, want about %.2f", got, l, half)
	}
	for i := range got {
		for j := i + 1; j < len(got); j++ {
			if lineOf(got[i:j+1]).total >= 6 && got[i].sub(got[j]).len() <= 1 {
				t.Errorf("the line %v turns back between %v and %v", got, got[i], got[j])
			}
		}
	}
	bent := []xy{{0, 0}, {5, 0}, {10, 0}, {10, 5}, {10, 10}}
	if got := halved(bent); !slices.Equal(got, bent) {
		t.Errorf("a bent line made %v", got)
	}
}
