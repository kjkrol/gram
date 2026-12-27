package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// lies is how high a bed's section lies at one of its places, on the band on its outer side
func lies(b *site.Bed, s *site.Section, j int) float32 {
	band := min(j, len(b.Bands)-1)
	lift := b.Bands[band].Lift
	if band < len(s.Lifts) {
		lift = s.Lifts[band]
	}
	return s.Height + s.Tilt(j) + lift
}

func TestTheGroundByAStreetLiesAsHighAsItsEdgeAndItsOwnAgainFarOff(t *testing.T) {
	// the ground falls across the street, which lies level across: its edges stand off it
	slant := func(at geom.Vec) float32 { return 0.05 * at.Y }
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature()}, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, slant, nil)
	on.Stand(nil, slant)
	seen := 0
	for i := range on.Beds {
		b := &on.Beds[i]
		for q := range b.Sections {
			s := &b.Sections[q]
			last := len(s.At) - 1
			if s.At[0].X < 200 || s.At[0].X > 400 {
				continue
			}
			for _, j := range [2]int{0, last} {
				at := s.At[j]
				edge, own := lies(b, s, j), slant(at)
				if math.Abs(float64(edge-own)) < 0.2 {
					t.Fatalf("the street's edge at %v stands %g, the ground %g: no test", at,
						edge, own)
				}
				if got := on.Ground(at, own); math.Abs(float64(got-edge)) > 0.01 {
					t.Fatalf("the ground at the street's edge %v lies %g high, the edge %g, "+
						"the ground itself %g", at, got, edge, own)
				}
				out := at.Sub(s.At[last-j])
				out = geom.NewVec(0, out.Y/float32(math.Abs(float64(out.Y))))
				near := geom.NewVec(at.X, at.Y+2*out.Y)
				if got, by := on.Ground(near, slant(near)), edge-own; math.Abs(
					float64(got-slant(near)-by)) > 0.03 {
					t.Fatalf("2 m past the edge the ground lies %g over itself, the edge %g",
						got-slant(near), by)
				}
				far := geom.NewVec(at.X, at.Y+9*out.Y)
				if got := on.Ground(far, slant(far)); got != slant(far) {
					t.Fatalf("9 m past the edge the ground lies %g high, itself %g", got,
						slant(far))
				}
				seen++
			}
		}
	}
	if seen == 0 {
		t.Fatal("no section of the street seen")
	}
}

func TestAFootwayLeavingAStreetsPavementLiesOnOneSurfaceWithIt(t *testing.T) {
	level := func(geom.Vec) float32 { return 5 }
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	table := plazaTable
	table.Sections = map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3, Walk: 1.5, Kerb: 0.12},
		"footway":     {Lane: 2, Kerb: 0.12, Verge: 0.5},
	}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(),
		walkLine(300, 104.5, 300, 160)}, table)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, level, nil)
	kerb := float32(5 + 0.12)
	near, far := 0, 0
	for i := range on.Beds {
		b := &on.Beds[i]
		if b.Footway < 0 {
			continue
		}
		for q := range b.Sections {
			s := &b.Sections[q]
			// the way's own band amid its two verges
			way, verge := lies(b, s, 1), lies(b, s, 0)
			if math.Abs(float64(way-kerb)) > 0.01 {
				t.Fatalf("the footway's way stands %g at %v: the pavement it leaves %g", way,
					s.At[1], kerb)
			}
			switch y := s.At[0].Y; {
			case y < 105.5:
				near++
				if kerb-verge > 0.01 {
					t.Fatalf("by the pavement the footway's verge stands %g at %v, its way "+
						"%g", verge, s.At[0], way)
				}
			case y > 115:
				far++
				if verge != 5 {
					t.Fatalf("far from the street the footway's verge stands %g", verge)
				}
			}
		}
	}
	if near == 0 || far == 0 {
		t.Fatalf("%d sections of the footway by the street, %d far off", near, far)
	}
}
