package site

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func TestALongPlazasTrianglesAreCutShortAndMeetEdgeToEdge(t *testing.T) {
	// a corner every four metres, as a plaza's outline has them
	quad := []geom.Vec{
		geom.NewVec(0, 0),
		geom.NewVec(200, 0),
		geom.NewVec(200, 52),
		geom.NewVec(0, 32),
	}
	var ring []geom.Vec
	for i, a := range quad {
		d := quad[(i+1)%len(quad)].Sub(a)
		parts := int(xyOf(d).len()/4 + 0.999)
		for q := range parts {
			t := float32(q) / float32(parts)
			ring = append(ring, geom.NewVec(a.X+d.X*t, a.Y+d.Y*t))
		}
	}
	rim := map[[2]geom.Vec]bool{}
	for i, a := range ring {
		rim[[2]geom.Vec{a, ring[(i+1)%len(ring)]}] = true
	}
	tris := finer(cutOf(ring, nil), ring)
	sides := map[[2]geom.Vec]int{}
	var all float64
	for _, tr := range tris {
		all += xyOf(tr[1]).sub(xyOf(tr[0])).cross(xyOf(tr[2]).sub(xyOf(tr[0]))) / 2
		for e := range 3 {
			a, b := tr[e], tr[(e+1)%3]
			sides[[2]geom.Vec{a, b}]++
			if !rim[[2]geom.Vec{a, b}] && xyOf(a).sub(xyOf(b)).len() > plazaEdge {
				t.Fatalf("an edge from %v to %v within the plaza, longer than %g", a, b,
					float64(plazaEdge))
			}
		}
	}
	for side, n := range sides {
		back := sides[[2]geom.Vec{side[1], side[0]}]
		if n != 1 || rim[side] == (back == 1) {
			t.Fatalf("the edge from %v to %v is of %d triangles, %d the other way", side[0],
				side[1], n, back)
		}
	}
	if want := area(xys(ring)); all < want-0.01 || all > want+0.01 {
		t.Fatalf("the triangles cover %g, the plaza %g", all, want)
	}
}
