package site_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// jointed are two roads of two cross-sections end to end at (200, 100), the second bending
// off a little, and their two beds in that order
func jointed(t *testing.T) [2]site.Bed {
	t.Helper()
	n := networkOf(t,
		line{"residential", map[string]string{"sidewalk": "right", "lanes": "1"},
			[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"residential", nil,
			[]geom.Vec{geom.NewVec(200, 100), geom.NewVec(300, 108)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Beds) != 2 {
		t.Fatalf("%d beds of two roads end to end", len(on.Beds))
	}
	beds := [2]site.Bed{on.Beds[0], on.Beds[1]}
	if n.Stretches[beds[0].Stretch].Path[0].X > 150 {
		beds[0], beds[1] = beds[1], beds[0]
	}
	if len(beds[0].Bands) == len(beds[1].Bands) {
		t.Fatalf("both beds of %d bands, want two cross-sections", len(beds[0].Bands))
	}
	return beds
}

// endAt is a bed's section at the end nearer a place, and the one at its other end
func endAt(b site.Bed, at geom.Vec) (near, far site.Section) {
	first, last := b.Sections[0], b.Sections[len(b.Sections)-1]
	d := func(s site.Section) float64 {
		return math.Hypot(float64(s.At[0].X-at.X), float64(s.At[0].Y-at.Y))
	}
	if d(first) < d(last) {
		return first, last
	}
	return last, first
}

func TestTwoRoadsOfTwoCrossSectionsMeetEdgeToEdgeOnOneLine(t *testing.T) {
	beds := jointed(t)
	joint := geom.NewVec(200, 100)
	var ends [2][]geom.Vec
	for k, b := range beds {
		near, _ := endAt(b, joint)
		ends[k] = slices.Clone(near.At)
		if b.Capped[0] && b.Capped[1] {
			t.Errorf("bed %d capped at both ends %v, want none where it runs on", k, b.Capped)
		}
	}
	// each edge of the one of fewer bands on an edge of the other, whose second lane's edge
	// alone ends within the first's one
	on := func(p geom.Vec, of []geom.Vec) bool {
		for _, q := range of {
			if math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) < 0.02 {
				return true
			}
		}
		return false
	}
	few := 0
	if len(ends[1]) < len(ends[0]) {
		few = 1
	}
	for _, p := range ends[few] {
		if !on(p, ends[1-few]) {
			t.Errorf("an edge of bed %d ends at %v, off every edge of the other %v", few, p,
				ends[1-few])
		}
	}
	for _, k := range []int{0, len(ends[1-few]) - 1} {
		if p := ends[1-few][k]; !on(p, ends[few]) {
			t.Errorf("the outer edge of bed %d ends at %v, off every edge of the other %v",
				1-few, p, ends[few])
		}
	}
	// on one line through the joint, across the way halfway between the two roads'
	a, b := ends[0][0], ends[0][len(ends[0])-1]
	for _, p := range slices.Concat(ends[0], ends[1]) {
		cross := (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X)
		if math.Abs(float64(cross)) > 0.05 {
			t.Errorf("the end at %v stands off the line from %v to %v", p, a, b)
		}
	}
}

func TestABandTheOtherRoadLacksRunsOutToNothingAtTheJoint(t *testing.T) {
	beds := jointed(t)
	joint := geom.NewVec(200, 100)
	wide := func(s site.Section, k int) float64 {
		return math.Hypot(float64(s.At[k+1].X-s.At[k].X), float64(s.At[k+1].Y-s.At[k].Y))
	}
	gone := 0
	for _, b := range beds {
		near, far := endAt(b, joint)
		for k := range b.Bands {
			if wide(far, k) > 0.5 && wide(near, k) < 0.01 {
				gone++
			}
		}
		// far from the joint a bed stands as its own cross-section lays it
		total := float64(b.Bands[len(b.Bands)-1].To - b.Bands[0].From)
		if w := math.Hypot(float64(far.At[len(far.At)-1].X-far.At[0].X),
			float64(far.At[len(far.At)-1].Y-far.At[0].Y)); math.Abs(w-total) > 0.02 {
			t.Errorf("a bed %v m wide at its far end, its cross-section %v", w, total)
		}
	}
	if gone == 0 {
		t.Error("no band runs out to nothing at the joint, the one road without a pavement" +
			" the other has")
	}
}

func TestABedsBandsAreLedToAJointSmoothly(t *testing.T) {
	for _, b := range jointed(t) {
		for i := 1; i < len(b.Sections); i++ {
			p, q := b.Sections[i-1], b.Sections[i]
			along := math.Hypot(float64(q.At[0].X-p.At[0].X), float64(q.At[0].Y-p.At[0].Y))
			for k := range b.Bands {
				wp := math.Hypot(float64(p.At[k+1].X-p.At[k].X), float64(p.At[k+1].Y-p.At[k].Y))
				wq := math.Hypot(float64(q.At[k+1].X-q.At[k].X), float64(q.At[k+1].Y-q.At[k].Y))
				if d := math.Abs(wq - wp); d > 0.6*along+0.05 {
					t.Errorf("band %d of bed %d changes %v m wide over %v m along", k, b.Stretch, d,
						along)
				}
			}
		}
	}
}

func TestNoKerbIsLaidAcrossTheFootOfABridgeAForkLeaves(t *testing.T) {
	// a bridge from the west over a road to its foot at x 100, a road going on eastward and
	// another leaving it there a little southward
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(50, 0), geom.NewVec(50, 200)}},
		line{"residential", bridge, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(100, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"service", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 115)}})
	on := site.OnGround(n, sloping, nil)
	var north, south bool
	for _, b := range on.Beds {
		if b.Junction < 0 {
			continue
		}
		var last geom.Vec
		for i, s := range b.Sections {
			kerb := s.At[len(s.At)-1]
			if math.Abs(float64(kerb.X-100)) > 0.3 {
				continue
			}
			north, south = north || kerb.Y <= 97.4, south || kerb.Y >= 102.6
			if i > 0 && math.Abs(float64(last.X-100)) <= 0.3 &&
				math.Abs(float64(kerb.Y-last.Y)) > 3 {
				t.Fatalf("a corner's kerb from %v to %v, across the bridge's foot", last, kerb)
			}
			last = kerb
		}
	}
	if !north || !south {
		t.Errorf("the corner's kerb reaches the bridge's edges: north %v, south %v, want both",
			north, south)
	}
}

func TestAJunctionsGroundStandsAsHighAsTheBridgeLeavingIt(t *testing.T) {
	// the bridge's foot at x 100 on ground that climbs northward and falls away eastward, a
	// fork there: the junction's other arms end some metres off, higher and lower
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(50, 0), geom.NewVec(50, 200)}},
		line{"residential", bridge, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(100, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		line{"service", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 115)}})
	ground := func(at geom.Vec) float32 { return 40 - 0.12*at.X - 0.1*at.Y }
	off := site.OffGround(n, ground)
	on := site.OnGround(n, ground, off)
	if len(on.Hubs) != 1 || len(off.Decks) != 1 {
		t.Fatalf("%d junctions on the ground and %d decks, want one of each", len(on.Hubs),
			len(off.Decks))
	}
	d, h := &off.Decks[0], &on.Hubs[0]
	s := float32(0)
	if first(d, geom.NewVec(100, 100)) == 1 {
		s = d.Length()
	}
	at, left := d.Along(s)
	for _, o := range []float32{-d.Half, 0, d.Half} {
		p := at.Add(geom.NewVec(left.X*o, left.Y*o))
		if deck, hub := d.Height(s, o), h.Height(p); math.Abs(float64(deck-hub)) > 0.01 {
			t.Errorf("%v m across the bridge's foot the deck stands at %v, the junction at %v", o,
				deck, hub)
		}
	}
}
