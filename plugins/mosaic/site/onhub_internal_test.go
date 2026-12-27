package site

import (
	"math"
	"testing"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// a street 6 wide along x through a junction 10 long, a pedestrian street 4 wide ending in it
// from the side y grows to, its mouth 3 deep
var teeOutline = []xy{{10, 6}, {7, 6}, {7, 9}, {3, 9}, {3, 6}, {0, 6}, {0, 0}, {10, 0}}

func teeCorners() ([]roads.Corner, [][]xy) {
	of := []roads.Corner{{From: 0, To: 1}, {From: 1, To: 2}, {From: 2, To: 0}}
	corners := [][]xy{
		{{10, 6}, {7, 6}, {7, 9}},
		{{3, 9}, {3, 6}, {0, 6}},
		{{0, 0}, {10, 0}},
	}
	return of, corners
}

func TestPartOf_AStreetThroughKeepsItsCarriagewayAndThePedestrianStreetsMouthIsCutOff(
	t *testing.T) {
	of, corners := teeCorners()
	driven, mouths := partOf(of, corners, []bool{true, false, true}, teeOutline)
	if got := math.Abs(ringArea(vecs(driven))) / 2; math.Abs(got-60) > 1e-6 {
		t.Errorf("the carriageway %v takes %v, want the street's 60", driven, got)
	}
	if len(mouths) != 1 {
		t.Fatalf("%d mouths, want the pedestrian street's one", len(mouths))
	}
	if got := math.Abs(ringArea(vecs(mouths[0]))) / 2; math.Abs(got-12) > 1e-6 {
		t.Errorf("the mouth %v takes %v, want 12", mouths[0], got)
	}
}

func TestPartOf_FewerThanTwoArmsWithLanesLeaveNoCarriageway(t *testing.T) {
	of, corners := teeCorners()
	for _, lanes := range [][]bool{{false, false, false}, {true, false, false}} {
		if driven, _ := partOf(of, corners, lanes, teeOutline); len(driven) >= 3 {
			t.Errorf("arms with lanes %v: a carriageway %v, want none", lanes, driven)
		}
	}
}

func TestPartOf_ArmsWithLanesAloneKeepTheWholeOutline(t *testing.T) {
	of, corners := teeCorners()
	driven, mouths := partOf(of, corners, []bool{true, true, true}, teeOutline)
	if got := math.Abs(ringArea(vecs(driven))) / 2; math.Abs(got-72) > 1e-6 || len(mouths) != 0 {
		t.Errorf("the carriageway takes %v beside %d mouths, want the whole 72 and none", got,
			len(mouths))
	}
}

func TestPartOf_RoundABendTheCarriagewayKeepsItsOuterCornerAndTheMouthLiesPastIt(t *testing.T) {
	// a street 4 wide from the side y falls to turning to the side x grows to, a pedestrian
	// street 4 wide going on the way the first came
	of := []roads.Corner{{From: 0, To: 1}, {From: 1, To: 2}, {From: 2, To: 0}}
	corners := [][]xy{
		{{8, 6}, {4, 6}, {4, 9}},
		{{0, 9}, {0, 0}},
		{{4, 0}, {4, 2}, {8, 2}},
	}
	outline := []xy{{8, 6}, {4, 6}, {4, 9}, {0, 9}, {0, 0}, {4, 0}, {4, 2}, {8, 2}}
	driven, mouths := partOf(of, corners, []bool{true, false, true}, outline)
	if got := math.Abs(ringArea(vecs(driven))) / 2; math.Abs(got-40) > 1e-6 {
		t.Errorf("the carriageway %v takes %v, want the bend's 40", driven, got)
	}
	if len(mouths) != 1 {
		t.Fatalf("%d mouths, want the pedestrian street's one", len(mouths))
	}
	if got := math.Abs(ringArea(vecs(mouths[0]))) / 2; math.Abs(got-12) > 1e-6 {
		t.Errorf("the mouth %v takes %v, want 12", mouths[0], got)
	}
}
