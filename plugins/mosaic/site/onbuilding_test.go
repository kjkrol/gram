package site_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// stood is the height of the ground laid under the one building stood on a street's ground
func stood(t *testing.T, on *site.On) float32 {
	t.Helper()
	for _, p := range on.Plazas {
		if p.Building >= 0 {
			return p.Heights[0]
		}
	}
	t.Fatal("no ground laid under the building")
	return 0
}

func TestABuildingFrontingAStreetStandsAsHighAsItsWalk(t *testing.T) {
	n := networkOf(t, line{"residential", map[string]string{"sidewalk": "right"},
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}})
	on := site.OnGround(n, sloping, nil)
	bed := on.Beds[0]
	paved := slices.IndexFunc(bed.Bands, func(b site.Band) bool { return b.Kind == site.Pavement })
	if paved < 0 || bed.Bands[paved].From < 0 {
		t.Fatalf("the street's bands %v, want a pavement on its left", bed.Bands)
	}
	sec := bed.Sections[len(bed.Sections)/2]
	// the pavement's outer edge and the way out past the street's left
	edge, out := sec.At[paved+1], sec.Out[1]
	door := geom.NewVec(edge.X+out.X*1.5, edge.Y+out.Y*1.5)
	on.Stand([]mapfile.Footprint{{
		Mid:  geom.NewVec(door.X+out.X*4, door.Y+out.Y*4),
		Size: geom.NewVec(10, 8),
		Door: door,
		Wide: 1.2,
	}}, sloping)
	walk := sec.Height + bed.Bands[paved].Lift
	if got := stood(t, on) + mapfile.FloorOver; math.Abs(float64(got-walk)) > 0.02 {
		t.Errorf("the floor at %.2f, the street's walk before its door at %.2f", got, walk)
	}
}

func TestABuildingFrontingNoStreetStandsOnTheHighestGroundUnderIt(t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}})
	on := site.OnGround(n, sloping, nil)
	on.Stand([]mapfile.Footprint{{Mid: geom.NewVec(150, 300), Size: geom.NewVec(10, 8)}},
		sloping)
	highest := sloping(geom.NewVec(155, 304))
	if got := stood(t, on) + mapfile.FloorOver; math.Abs(float64(got-highest)) > 1e-3 {
		t.Errorf("the floor at %.2f, the highest ground under the building at %.2f", got,
			highest)
	}
}
