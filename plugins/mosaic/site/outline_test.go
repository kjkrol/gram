package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// stray is how far a junction's cells stray from its outline at the most, as the census
// measures it: of the places every quarter of a metre over it and three metres round it, one
// within it in a cell not its middle's, or one past it in its middle's
func stray(n *roads.Network, b *site.Board, p laid, ji int) float64 {
	j := n.Junctions[ji]
	lo, hi := j.Outline[0], j.Outline[0]
	for _, v := range j.Outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	most := 0.0
	for x := lo.X - 3; x <= hi.X+3; x += 0.25 {
		for y := lo.Y - 3; y <= hi.Y+3; y += 0.25 {
			at := geom.NewVec(x, y)
			d, in := depth(j.Outline, at)
			c, _ := cellAt(b, p, at)
			mine := (c.Kind == site.Middle || c.Kind == site.Sector) && c.Junction == ji
			if in != mine {
				most = math.Max(most, d)
			}
		}
	}
	return most
}

// junctionAt is the junction one of whose places lies at a place
func junctionAt(t *testing.T, n *roads.Network, at geom.Vec) int {
	t.Helper()
	for ji, j := range n.Junctions {
		for _, pi := range j.Places {
			if d := n.Places[pi].At.Sub(at); math.Hypot(float64(d.X), float64(d.Y)) < 0.01 {
				if j.Refused != "" {
					t.Fatalf("the junction at %v refused: %s", at, j.Refused)
				}
				return ji
			}
		}
	}
	t.Fatalf("no junction at %v", at)
	return -1
}

func TestAJunctionWhereANarrowRoadGoesOnWideKeepsItsMiddleWithinItsOutline(t *testing.T) {
	// a road of one lane goes on as one of two past a junction; the kerb steps out across the
	// wide arm's mouth, and a corner's rows along the step stand past its end line
	n, b, p := board(t,
		line{"service", nil, []geom.Vec{vec(88.7, 109.9), vec(100, 100)}},
		line{"residential", nil, []geom.Vec{vec(100, 100), vec(114.6, 78.2)}},
		line{"service", nil, []geom.Vec{vec(100, 100), vec(98.6, 118.7)}},
		line{"residential", nil, []geom.Vec{vec(114.6, 78.2), vec(200, 70)}},
		line{"residential", nil, []geom.Vec{vec(114.6, 78.2), vec(120, 0)}},
		line{"service", nil, []geom.Vec{vec(88.7, 109.9), vec(20, 130)}},
		line{"service", nil, []geom.Vec{vec(88.7, 109.9), vec(80, 180)}},
	)
	ji := junctionAt(t, n, vec(100, 100))
	if d := stray(n, b, p, ji); d > 0.25 {
		t.Errorf("the junction's cells stray %.2f m from its outline", d)
	}
}

func TestAJunctionsKerbIsHeldByMirrorsRoundItsCorner(t *testing.T) {
	n, b, p := board(t,
		line{"residential", nil, []geom.Vec{vec(0, 100), vec(100, 100), vec(100, 200)}},
		line{"service", nil, []geom.Vec{vec(100, 100), vec(200, 40)}},
	)
	if d := stray(n, b, p, junctionAt(t, n, vec(100, 100))); d > 0.1 {
		t.Errorf("the junction's cells stray %.2f m from its outline", d)
	}
}

func TestAnEndLineIsHeldOutToItsKerbs(t *testing.T) {
	// the arms' carriageways are one strip each, its row on its line, far from the kerbs
	for _, arm := range []line{
		{"pedestrian", nil, []geom.Vec{vec(100, 100), vec(110, 200)}},
		{"service", map[string]string{"width": "5"}, []geom.Vec{vec(100, 100), vec(80, 200)}},
	} {
		n, b, p := board(t,
			line{"residential", nil, []geom.Vec{vec(0, 100), vec(100, 100), vec(200, 100)}}, arm)
		if d := stray(n, b, p, junctionAt(t, n, vec(100, 100))); d > 0.1 {
			t.Errorf("a %s's junction: its cells stray %.2f m from its outline", arm.highway, d)
		}
	}
}

func TestAKerbsRowFoldingOnATightBendIsLedIn(t *testing.T) {
	n, b, p := board(t,
		line{"service", nil, []geom.Vec{vec(0, 100), vec(100, 100)}},
		line{"residential", map[string]string{"lanes": "3"},
			[]geom.Vec{vec(100, 100), vec(125, 100)}},
		line{"service", nil, []geom.Vec{vec(100, 100), vec(102, 120)}},
		line{"residential", nil, []geom.Vec{vec(125, 100), vec(300, 100)}},
		line{"residential", nil, []geom.Vec{vec(125, 100), vec(125, 0)}},
	)
	if d := stray(n, b, p, junctionAt(t, n, vec(125, 100))); d > 0.1 {
		t.Errorf("the junction's cells stray %.2f m from its outline", d)
	}
}

func TestAJunctionNoRoadLeavesIsHeldOnItsOutline(t *testing.T) {
	// three stubs of pedestrian streets, each the junction's own
	n, b, p := board(t,
		line{"pedestrian", nil, []geom.Vec{vec(100, 100), vec(103, 104)}},
		line{"pedestrian", nil, []geom.Vec{vec(100, 100), vec(95, 101)}},
		line{"pedestrian", nil, []geom.Vec{vec(100, 100), vec(101, 95)}},
	)
	ji := junctionAt(t, n, vec(100, 100))
	if len(n.Junctions[ji].Arms) != 0 {
		t.Fatalf("the junction has %d arms, want none", len(n.Junctions[ji].Arms))
	}
	if d := stray(n, b, p, ji); d > 0.25 {
		t.Errorf("the junction's cells stray %.2f m from its outline", d)
	}
}

func TestNothingOfARoadsLandStandsInAJunctionNotItsOwn(t *testing.T) {
	// a one-way road begins in a junction's ground by one of its arms, running alongside it
	one := map[string]string{"oneway": "yes"}
	n, b, p := board(t,
		line{"service", one, vecs(49.4, 46.5, 50.1, 42.4, 69.9, 7.9, 72.4, 7.2, 77.5, 5.8)},
		line{"service", one, vecs(49.5, 51.1, 68.6, 16.5)},
		line{"service", nil, vecs(49.5, 51.1, 65, 50.4)},
		line{"service", one, vecs(70.9, 60.9, 58.3, 82.6, 52.2, 88.2, 42.3, 86.8, 34.3, 79.2, 49.5,
			51.1)},
	)
	for ji, j := range n.Junctions {
		if j.Level != 0 || len(j.Outline) < 3 {
			continue
		}
		land := 0
		for x := float32(30); x < 80; x += 0.25 {
			for y := float32(30); y < 70; y += 0.25 {
				at := vec(x, y)
				if d, in := depth(j.Outline, at); !in || d < 0.5 {
					continue
				}
				if c, ok := cellAt(b, p, at); ok && c.Junction != ji && c.Kind != site.Lane {
					land++
				}
			}
		}
		if land > 0 {
			t.Errorf("%d places within the junction %d of a road's land", land, ji)
		}
	}
}
