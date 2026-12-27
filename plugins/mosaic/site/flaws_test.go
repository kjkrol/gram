package site_test

import (
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// held fails the test for every flaw of a rule every map is to hold
func held(t *testing.T, flaws []roads.Flaw) {
	t.Helper()
	for _, f := range flaws {
		if !f.Open {
			t.Errorf("%s at %v by %.2f", f.What, f.At, f.By)
		}
	}
}

// The roads of a stretch of Funchal, roads/site's testdata/funchal (© OpenStreetMap
// contributors, under the ODbL), and of its cases, laid on a slope levelled as a map's is.
func TestTheRoadsOfAMapLieWithNoFlaw(t *testing.T) {
	dirs := []string{"funchal"}
	cases, err := os.ReadDir("../../roads/site/testdata/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		dirs = append(dirs, "cases/"+c.Name())
	}
	for _, dir := range dirs {
		t.Run(dir, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("../../roads/site/testdata/"+dir), "level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			n, err := roads.NewNetwork(f.Features, roads.TableOf(f))
			if err != nil {
				t.Fatal(err)
			}
			// as a map lays them: on its ground levelled under its squares and estates
			e := site.EstatesOf(n, mapfile.Footprints(f.Features), sloping)
			ground := func(at geom.Vec) float32 { return e.Level(at, sloping(at)) }
			off := site.OffGround(n, ground)
			on := site.OnGround(n, ground, off)
			held(t, on.Flaws(n, off))
		})
	}
}

func TestTwoRoadsEndToEndAtTwoHeightsAreAFlaw(t *testing.T) {
	n := networkOf(t,
		line{"residential", map[string]string{"sidewalk": "right", "lanes": "1"},
			[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"residential", nil,
			[]geom.Vec{geom.NewVec(200, 100), geom.NewVec(300, 108)}})
	on := site.OnGround(n, sloping, nil)
	if flaws := on.Flaws(n, nil); len(flaws) != 0 {
		t.Fatalf("two roads laid end to end: %v", flaws)
	}
	b := &on.Beds[0]
	b.Sections[0].Height++
	b.Sections[len(b.Sections)-1].Height++
	flaws := on.Flaws(n, nil)
	if len(flaws) != 1 || flaws[0].Open || flaws[0].By < 0.9 {
		t.Fatalf("a bed lifted a metre at its ends: %v", flaws)
	}
}

func TestABuildingOnACarriagewayIsAFlaw(t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}})
	on := site.OnGround(n, sloping, nil)
	on.Stand([]mapfile.Footprint{
		{ID: "beside", Mid: geom.NewVec(150, 120), Size: geom.NewVec(10, 8)},
		{ID: "across", Mid: geom.NewVec(160, 101), Size: geom.NewVec(10, 8)},
	}, sloping)
	flaws := on.Flaws(n, nil)
	if len(flaws) != 1 || flaws[0].At != geom.NewVec(160, 101) || flaws[0].By < 10 {
		t.Fatalf("one building beside a road, one across it: %v", flaws)
	}
}

func TestABuildingOnABridgesDeckIsAFlaw(t *testing.T) {
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 300), geom.NewVec(300, 300)}},
		line{"tertiary", map[string]string{"bridge": "yes", "layer": "1"},
			[]geom.Vec{geom.NewVec(200, 240), geom.NewVec(200, 360)}})
	off := site.OffGround(n, sloping)
	on := site.OnGround(n, sloping, off)
	on.Stand([]mapfile.Footprint{
		{ID: "beside", Mid: geom.NewVec(220, 260), Size: geom.NewVec(10, 8)},
		{ID: "under", Mid: geom.NewVec(204, 262), Size: geom.NewVec(6, 6)},
	}, sloping)
	flaws := on.Flaws(n, off)
	if len(flaws) != 1 || flaws[0].At != geom.NewVec(204, 262) || flaws[0].Open {
		t.Fatalf("one building beside a bridge, one under its deck: %v", flaws)
	}
}

func TestADoorFrontingNothingWalkedIsAFlawNotYetHeld(t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}})
	on := site.OnGround(n, sloping, nil)
	on.Stand([]mapfile.Footprint{
		{ID: "to the road", Mid: geom.NewVec(130, 110), Size: geom.NewVec(10, 8),
			Door: geom.NewVec(130, 106), Wide: 1},
		{ID: "away from it", Mid: geom.NewVec(170, 110), Size: geom.NewVec(10, 8),
			Door: geom.NewVec(170, 114), Wide: 1},
		{ID: "no door", Mid: geom.NewVec(150, 130), Size: geom.NewVec(10, 8)},
	}, sloping)
	flaws := on.Flaws(n, nil)
	if len(flaws) != 1 || flaws[0].At != geom.NewVec(170, 114) || !flaws[0].Open ||
		flaws[0].By < 8 {
		t.Fatalf("a door to the road, one away from it and a building with none: %v", flaws)
	}
}

// ruled counts the flaws of a rule, and whether it is one every map holds
func ruled(flaws []roads.Flaw, what string) (int, bool) {
	count, held := 0, false
	for _, f := range flaws {
		if f.What == what {
			count++
			held = !f.Open
		}
	}
	return count, held
}

func TestWhatStandsOffTheSquareItIsByIsAFlaw(t *testing.T) {
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	walk := line{"pedestrian", nil, []geom.Vec{geom.NewVec(270, 125), geom.NewVec(270, 145),
		geom.NewVec(270, 260)}}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(), walk.feature(),
		{Tags: map[string]string{"highway": "pedestrian"}, Shape: mapfile.Area,
			Path: ring(250, 105, 290, 145)}}, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	const (
		edge   = "a road by a square stands off the square's ground"
		under  = "a building by a square stands under the square's ground"
		over   = "a building by a square stands over the square's ground"
		climbs = "a road comes to a square steeper than a road climbs"
	)
	laid := func() *site.On {
		on := site.OnGround(n, gentle, nil)
		on.Stand([]mapfile.Footprint{{
			Mid:  geom.NewVec(280, 150),
			Size: geom.NewVec(10, 8),
			Door: geom.NewVec(280, 146),
			Wide: 1.2,
		}}, gentle)
		return on
	}
	for _, what := range []string{edge, under, over, climbs} {
		if count, _ := ruled(laid().Flaws(n, nil), what); count != 0 {
			t.Fatalf("%d times %s as the square is laid", count, what)
		}
	}
	// the walk's bed: on the square to y = 145, on its own beyond
	walked := func(on *site.On) *site.Bed {
		for i := range on.Beds {
			b := &on.Beds[i]
			if at := b.Sections[0].At[0]; b.Footway < 0 && at.X > 260 && at.X < 280 && at.Y > 110 {
				return b
			}
		}
		t.Fatal("no bed of the walk")
		return nil
	}
	on := laid()
	for i := range walked(on).Sections {
		if s := &walked(on).Sections[i]; s.At[0].Y < 144 {
			s.Height += 0.5
		}
	}
	if count, held := ruled(on.Flaws(n, nil), edge); count != 1 || !held {
		t.Fatalf("a road half a metre over the square it runs on: %d times, held %v", count, held)
	}
	on = laid()
	for i := range walked(on).Sections {
		if s := &walked(on).Sections[i]; s.At[0].Y > 150 {
			s.Height += 3
		}
	}
	if count, held := ruled(on.Flaws(n, nil), climbs); count != 1 || held {
		t.Fatalf("a road three metres up as it leaves the square: %d times, held %v", count, held)
	}
	for what, by := range map[string]float32{under: -1, over: 1.5} {
		on = laid()
		for i := range on.Plazas {
			if p := &on.Plazas[i]; p.Building >= 0 {
				for k := range p.Heights {
					p.Heights[k] += by
				}
			}
		}
		if count, held := ruled(on.Flaws(n, nil), what); count != 1 || !held {
			t.Fatalf("a building's ground moved %g m by a square: %d times %s, held %v", by,
				count, what, held)
		}
	}
}
