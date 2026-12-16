package model

import (
	"math"
	"testing"
)

// around is how far off the origin the outline's corners lie, the least and the most, and
// whether it goes round from x towards y, bulging everywhere
func around(ring [][2]float32) (least, most float64, convex bool) {
	least, convex = math.Inf(1), true
	for k, p := range ring {
		d := math.Hypot(float64(p[0]), float64(p[1]))
		least, most = min(least, d), max(most, d)
		q, r := ring[(k+1)%len(ring)], ring[(k+2)%len(ring)]
		if (q[0]-p[0])*(r[1]-q[1])-(q[1]-p[1])*(r[0]-q[0]) < -1e-4 {
			convex = false
		}
	}
	return least, most, convex
}

func TestFootprint_AMeshIsHeldByItsOutlineSeenFromAbove(t *testing.T) {
	ball := globe(32, 16).Footprint()
	if len(ball) != FootSides {
		t.Fatalf("a ball's outline has %d corners, want %d", len(ball), FootSides)
	}
	// the corners of the eight-sided shape round a circle of radius 1
	want := 1 / math.Cos(math.Pi/FootSides)
	if least, most, convex := around(ball); !convex || math.Abs(least-want) > 0.01 ||
		math.Abs(most-want) > 0.01 {
		t.Errorf("a ball's corners lie %.3f to %.3f off its middle, bulging %v; want %.3f, "+
			"round from x towards y", least, most, convex, want)
	}
	slab := post(2, 5, 4).Footprint()
	if len(slab) != 4 {
		t.Fatalf("a square post's outline is %v, want its four corners", slab)
	}
	for _, p := range slab {
		x, y := math.Abs(float64(p[0])), math.Abs(float64(p[1]))
		if math.Abs(x-1) > 1e-4 || math.Abs(y-1) > 1e-4 {
			t.Errorf("a corner of a post 2 wide lies at %v", p)
		}
	}
	if _, _, convex := around(slab); !convex {
		t.Errorf("the post's outline %v does not go round from x towards y", slab)
	}
	if got := (Mesh{}).Footprint(); got != nil {
		t.Errorf("a mesh of nothing has the outline %v", got)
	}
}

func TestFootprint_ABodyIsHeldByItsOutlineSeenFromAbove(t *testing.T) {
	tree := Body{Wide: 6, Tall: 10, Parts: []Part{
		{Shape: Cone, From: [3]float32{0, 0, 0}, To: [3]float32{0, 0, 5}, Wide: 1, Tip: 1},
		{Shape: Spheroid, From: [3]float32{1, 0, 4}, To: [3]float32{1, 0, 10}, Wide: 6},
	}}
	ring := tree.Footprint()
	if len(ring) != FootSides {
		t.Fatalf("a tree's outline has %d corners, want %d", len(ring), FootSides)
	}
	want := 3 / math.Cos(math.Pi/FootSides)
	for _, p := range ring {
		if d := math.Hypot(float64(p[0]-1), float64(p[1])); math.Abs(d-want) > 0.01 {
			t.Errorf("a corner lies %.3f off the crown's middle, want %.3f", d, want)
		}
	}
	crate := Body{Wide: 4, Tall: 2, Parts: []Part{
		{Shape: Box, From: [3]float32{0, 0, 0}, To: [3]float32{0, 0, 2}, Wide: 4, Tip: 2},
	}}
	if ring := crate.Footprint(); len(ring) != 4 {
		t.Errorf("a crate's outline is %v, want its four corners", ring)
	}
	if got := (Body{}).Footprint(); got != nil {
		t.Errorf("a body of no parts has the outline %v", got)
	}
}

func TestFootprint_UnderAHeightItHoldsWhatLiesNoHigherAlone(t *testing.T) {
	ball := globe(32, 16)
	// a ball round the origin: under 0.8 below it lies a cap no wider than 0.6 from its axis
	cap := ball.FootprintUnder(-0.8)
	if _, most, convex := around(cap); len(cap) < 3 || !convex ||
		most > 0.6/math.Cos(math.Pi/FootSides)+0.01 {
		t.Errorf("under its lowest fifth a ball's outline is %v, reaching %.3f; want the "+
			"cap's, within 0.65", cap, most)
	}
	if under := ball.FootprintUnder(-2); under != nil {
		t.Errorf("under a height nothing of it reaches the ball's outline is %v", under)
	}
}
