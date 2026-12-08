package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// TestACrowdedStripIsCutIntoRunsAlongItsRoad lays a kilometre of road whose verge meets a row
// of the ground's own points every 3 m past it: each of its cells of 400 m would have some 130
// neighbours, and is cut amid its stations into runs of at most 32, every point of the board
// standing where it stands with no ground beside it.
func TestACrowdedStripIsCutIntoRunsAlongItsRoad(t *testing.T) {
	road := line{"residential", nil, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(1000, 100)}}
	n, err := roads.NewNetwork([]mapfile.Feature{road.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	ground := func(area geom.AABB) []plane.Point {
		var out []plane.Point
		for x := float32(-30); x <= 1030; x += 3 {
			for _, y := range []float32{80, 120} {
				at := geom.NewVec(x, y)
				if at.X >= area.TopLeft.X && at.X < area.BottomRight.X &&
					at.Y >= area.TopLeft.Y && at.Y < area.BottomRight.Y {
					out = append(out, plane.Point{At: at, Keep: float32(math.Inf(1))})
				}
			}
		}
		return out
	}
	alone := site.Lay(n, site.Config{})
	crowded := site.Lay(n, site.Config{Terrain: ground})
	if r := crowded.Report; r.Over32 != 0 || r.Most > 32 || r.Crowded == 0 {
		t.Errorf("%d cells cut, %d of more than 32 neighbours, the most %d", r.Crowded, r.Over32,
			r.Most)
	}
	verges := map[site.Kind]int{}
	for _, c := range crowded.Cells {
		verges[c.Kind]++
	}
	if verges[site.Verge] <= 6 || verges[site.Lane] != 6 || verges[site.Pavement] != 6 {
		t.Errorf("the road's cells %v, want its verges cut and no other strip", verges)
	}
	if len(alone.Points) != len(crowded.Points) {
		t.Fatalf("%d points with the ground beside, %d without", len(crowded.Points),
			len(alone.Points))
	}
	for i, p := range crowded.Points {
		if q := alone.Points[i]; p.At != q.At || p.Kind != q.Kind {
			t.Fatalf("a %v's point at %v with the ground beside, a %v's at %v without", p.Kind,
				p.At, q.Kind, q.At)
		}
	}
}
