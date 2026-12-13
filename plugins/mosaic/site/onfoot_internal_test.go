package site

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func TestAFootwaysEndOnAnEdgeThatBendsIsDrawnOnPastItsCorner(t *testing.T) {
	// an edge turning at (100, 101), half a metre past the line between the end's places
	corner := geom.NewVec(100, 101)
	edge := func() *rims {
		r := &rims{by: map[[2]int32][]rim{}}
		r.add(geom.NewVec(98, 100), corner, 0, 0)
		r.add(corner, geom.NewVec(102, 100), 0, 0)
		return r
	}
	end := func() Section {
		return Section{At: []geom.Vec{geom.NewVec(101, 100.5), geom.NewVec(99, 100.5)}}
	}
	sec := end()
	pastCorners(&sec, xy{0, 1}, edge())
	for j, at := range sec.At {
		if math.Abs(float64(at.Y)-(101+footPast)) > 0.01 || at.X != end().At[j].X {
			t.Fatalf("place %d of the end stands at %v, the edge's corner at %v", j, at, corner)
		}
	}
	// the corner behind the end: drawn on no farther than onto what it meets
	sec = end()
	pastCorners(&sec, xy{0, -1}, edge())
	for j, at := range sec.At {
		if math.Abs(float64(at.Y)-(100.5-footPast)) > 0.01 {
			t.Fatalf("place %d of an end the corner lies behind stands at %v", j, at)
		}
	}
}
