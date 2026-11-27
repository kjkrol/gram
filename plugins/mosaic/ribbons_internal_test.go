package mosaic

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// TestARoadToldPlainlyIsWholeBesideAnother lays two roads 16 m apart, axis to axis, their
// stations half a station apart, and draws them at the strategic scale, where they are told
// plainly: every place along either's carriageway, its middle and a metre short of each edge,
// is drawn as a carriageway, the other's banks taking none of it between its stations.
func TestARoadToldPlainlyIsWholeBesideAnother(t *testing.T) {
	a := []geom.Vec{geom.NewVec(100, 500), geom.NewVec(1100, 500)}
	b := []geom.Vec{geom.NewVec(112, 516), geom.NewVec(1112, 516)}
	n, err := roads.NewNetwork([]mapfile.Feature{
		{Tags: map[string]string{"highway": "residential"}, Shape: mapfile.Line, Path: a},
		{Tags: map[string]string{"highway": "residential"}, Shape: mapfile.Line, Path: b},
	}, roads.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3.5, Walk: 2.5, Kerb: 0.15, Verge: 1.5},
	}, Corner: 8})
	if err != nil {
		t.Fatal(err)
	}
	g := newGround(Map{Tile: 4096, Roads: n}, 1200, 1000)
	settled(g)
	area := geom.NewAABB(geom.NewVec(0, 400), geom.NewVec(1200, 620))
	// the roads' banks stand 7.25 m off each other's carriageway, their stations 24 m apart
	g.plane.Show(area, DefaultTolerances[lod.L4])
	updated(g.plane)
	drawn := trianglesOf(g.plane.Surface(area, nil))
	kindAt := func(p geom.Vec) (Kind, bool) {
		for _, tr := range drawn {
			if inTriangle(p, tr.corner(0), tr.corner(1), tr.corner(2)) {
				return tr.kind, true
			}
		}
		return 0, false
	}
	astray := 0
	for _, axis := range []float32{500, 516} {
		for x := float32(150); x <= 1050; x++ {
			for _, off := range []float32{-2.5, 0, 2.5} {
				p := geom.NewVec(x, axis+off)
				if k, ok := kindAt(p); !ok || k != Carriageway {
					astray++
					if astray <= 10 {
						t.Errorf("the place %v is drawn as %v, not a carriageway", p, k)
					}
				}
			}
		}
	}
	if astray > 0 {
		t.Errorf("%d places of the carriageways drawn as another's", astray)
	}
}

// inTriangle reports whether a place lies in a triangle, its edges counted
func inTriangle(p, a, b, c geom.Vec) bool {
	side := func(u, v geom.Vec) float64 {
		return float64(v.X-u.X)*float64(p.Y-u.Y) - float64(v.Y-u.Y)*float64(p.X-u.X)
	}
	d1, d2, d3 := side(a, b), side(b, c), side(c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos) && !math.IsNaN(d1)
}
