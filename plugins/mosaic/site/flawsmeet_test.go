package site_test

import (
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// told counts the flaws whose rule says a phrase
func told(flaws []roads.Flaw, phrase string) int {
	n := 0
	for _, f := range flaws {
		if strings.Contains(f.What, phrase) {
			n++
		}
	}
	return n
}

// worst is the most a flaw of the rule saying a phrase is told by
func worst(flaws []roads.Flaw, phrase string) float32 {
	var by float32
	for _, f := range flaws {
		if strings.Contains(f.What, phrase) {
			by = max(by, f.By)
		}
	}
	return by
}

func level(geom.Vec) float32 { return 10 }

func TestABedTurnedOverInABendIsFolded(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	bed := site.Bed{Stretch: -1, Junction: -1, Footway: 0,
		Bands: []site.Band{{Kind: site.Footway, From: -2, To: 2}}}
	for _, s := range [][2]geom.Vec{
		{at(100, 98), at(100, 102)},
		{at(110, 98), at(110, 102)},
		// its right edge runs back 2 m as its left runs on
		{at(108, 98), at(114, 102)},
		{at(116, 98), at(124, 102)},
	} {
		bed.Sections = append(bed.Sections, site.Section{At: s[:], Height: 10,
			Out: [2]geom.Vec{at(0, -1), at(0, 1)}})
	}
	on := site.On{Beds: []site.Bed{bed}}
	if flaws := on.Flaws(&roads.Network{}, nil); told(flaws, "turns back on itself") != 1 {
		t.Fatalf("a bed whose edge runs back: %v", flaws)
	}
}

func TestARoadTurningBackInABendTighterThanItIsWideLiesOnItselfNowhere(t *testing.T) {
	n := networkOf(t, line{"residential", nil, []geom.Vec{
		geom.NewVec(100, 100),
		geom.NewVec(160, 100),
		geom.NewVec(161, 101),
		geom.NewVec(160, 102),
		geom.NewVec(100, 106),
	}})
	if flaws := site.OnGround(n, level, nil).Flaws(n, nil); len(flaws) != 0 {
		t.Fatalf("a road 13 m wide turning back within 2 m: %v", flaws)
	}
	wide := networkOf(t, line{"residential", nil, []geom.Vec{
		geom.NewVec(100, 100),
		geom.NewVec(160, 100),
		geom.NewVec(190, 130),
		geom.NewVec(160, 160),
		geom.NewVec(100, 160),
	}})
	if flaws := site.OnGround(wide, level, nil).Flaws(wide, nil); len(flaws) != 0 {
		t.Fatalf("a road turning back round a bend 30 m wide: %v", flaws)
	}
}

func TestABedLyingOnItselfPastItsStartIsAFlaw(t *testing.T) {
	// a ring 4 m wide round a place 20 m off, a turn and a quarter of it
	bed := site.Bed{Stretch: -1, Junction: -1, Footway: 0,
		Bands: []site.Band{{Kind: site.Footway, From: -2, To: 2}}}
	for k := range 21 {
		sin, cos := math.Sincos(float64(k) * math.Pi / 8)
		at := func(r float64) geom.Vec {
			return geom.NewVec(float32(200+r*cos), float32(200+r*sin))
		}
		bed.Sections = append(bed.Sections, site.Section{At: []geom.Vec{at(18), at(22)},
			Height: 10, Out: [2]geom.Vec{geom.NewVec(0, -1), geom.NewVec(0, 1)}})
	}
	on := site.On{Beds: []site.Bed{bed}}
	flaws := on.Flaws(&roads.Network{}, nil)
	if told(flaws, "lies on itself") == 0 || told(flaws, "turns back") != 0 {
		t.Fatalf("a bed running on over its own start: %v", flaws)
	}
}

func TestTwoRoadsSideBySideNearerThanTheyAreWideMeetAtTwoHeightsWhereTheGroundClimbs(
	t *testing.T) {
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 104), geom.NewVec(200, 104)}})
	// the one laid later is cut to the other's edge: a pavement stands its kerb over the
	// other's carriageway and no more
	flaws := site.OnGround(n, level, nil).Flaws(n, nil)
	if step := worst(flaws, "two heights"); told(flaws, "lies on itself") != 0 || step > 0.13 {
		t.Fatalf("two roads side by side on level ground stand %.2f m apart: %v", step, flaws)
	}
	tilted := site.OnGround(n, func(at geom.Vec) float32 { return 0.1 * at.Y }, nil)
	if step := worst(tilted.Flaws(n, nil), "two heights"); step < 0.3 {
		t.Fatalf("two roads side by side on ground climbing 0.4 m from one to the other stand "+
			"%.2f m apart", step)
	}
	apart := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 120), geom.NewVec(200, 120)}})
	if flaws := site.OnGround(apart, sloping, nil).Flaws(apart, nil); len(flaws) != 0 {
		t.Fatalf("two roads 20 m apart: %v", flaws)
	}
}

func TestAVergesEdgeIsEasedToAnotherRoadsGroundPastIt(t *testing.T) {
	// a service road, a lane between verges 6 m wide, and a pedestrian street 7 m wide, 6.6 m
	// apart on ground climbing 0.66 m from the one to the other
	n := networkOf(t,
		line{"service", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"pedestrian", nil, []geom.Vec{geom.NewVec(100, 106.6), geom.NewVec(200, 106.6)}})
	on := site.OnGround(n, func(at geom.Vec) float32 { return 0.1 * at.Y }, nil)
	if flaws := on.Flaws(n, nil); len(flaws) != 0 {
		t.Fatalf("two roads whose verges meet edge to edge: %v", flaws)
	}
}

func TestRoadsMeetingAtAJunctionAreNoFlaw(t *testing.T) {
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 100), geom.NewVec(300, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 100), geom.NewVec(230, 180)}})
	if flaws := site.OnGround(n, sloping, nil).Flaws(n, nil); len(flaws) != 0 {
		t.Fatalf("three roads meeting at a junction: %v", flaws)
	}
}
