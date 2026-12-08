package site_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// a ground rising a metre in ten to the east and one in twenty to the south
func sloping(at geom.Vec) float32 { return 0.1*at.X + 0.05*at.Y }

func networkOf(t *testing.T, lines ...line) *roads.Network {
	t.Helper()
	var fs []mapfile.Feature
	for _, l := range lines {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestARoadOnTheGroundIsABedLevelAcrossAtTheGroundsHeightAlongItsLine(t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Beds) != 1 || len(on.Hubs) != 0 {
		t.Fatalf("%d beds and %d hubs of one road", len(on.Beds), len(on.Hubs))
	}
	b := on.Beds[0]
	if b.Capped != [2]bool{true, true} || b.Banked != [2]bool{true, true} {
		t.Fatalf("a road ending loose at both ends: capped %v, banked %v", b.Capped, b.Banked)
	}
	// the verge, the pavement and the lanes either side of the line: 1.5, 2 and 3 m
	edges := []float32{-6.5, -5, -3, 0, 3, 5, 6.5}
	if len(b.Bands) != len(edges)-1 {
		t.Fatalf("%d bands across", len(b.Bands))
	}
	if len(b.Sections) < 400/8 {
		t.Fatalf("%d sections along 400 m", len(b.Sections))
	}
	for _, s := range b.Sections {
		for j, at := range s.At {
			if math.Abs(float64(at.X-s.At[0].X)) > 0.005 ||
				math.Abs(float64(at.Y-100-edges[j])) > 0.005 {
				t.Fatalf("edge %d of the section at %v stands at %v", j, s.At[0], at)
			}
		}
		if want := sloping(s.At[3]); math.Abs(float64(s.Height-want)) > 0.01 {
			t.Fatalf("the section at %v stands %g high, the ground on its line %g", s.At[3],
				s.Height, want)
		}
	}
}

func TestAJunctionOnTheGroundMeetsItsArmsBedsWithNoStep(t *testing.T) {
	mid := geom.NewVec(300, 300)
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 300), mid}},
		line{"residential", nil, []geom.Vec{mid, geom.NewVec(500, 300)}},
		line{"tertiary", nil, []geom.Vec{mid, geom.NewVec(300, 500)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Hubs) != 1 {
		t.Fatalf("%d hubs of one junction", len(on.Hubs))
	}
	h := &on.Hubs[0]
	near := func(p geom.Vec) float64 {
		best := math.Inf(1)
		for _, q := range h.Outline {
			best = math.Min(best, math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)))
		}
		return best
	}
	arms, corners := 0, 0
	for _, b := range on.Beds {
		last := len(b.Sections[0].At) - 1
		if b.Junction >= 0 {
			corners++
			if b.Banked != [2]bool{true, false} || b.Kerbs[1] <= 0 {
				t.Fatalf("a corner's bed banked %v, its kerb %g", b.Banked, b.Kerbs[1])
			}
			for _, s := range b.Sections {
				if !slices.Contains(h.Outline, s.At[last]) {
					t.Fatalf(
						"a corner's kerb at %v is no corner of the junction's outline",
						s.At[last],
					)
				}
				if got := h.Height(s.At[last]); got != s.Height {
					t.Fatalf("a corner's bed at %v stands %g high, the junction's ground %g",
						s.At[last], s.Height, got)
				}
			}
			continue
		}
		// the end at the junction is the one nearer its middle
		end := b.Sections[0]
		if d := b.Sections[len(b.Sections)-1]; near(d.At[last/2]) < near(end.At[last/2]) {
			end = d
		}
		arms++
		if b.Capped == [2]bool{false, false} {
			t.Fatalf("a bed with one end at a junction capped at neither: %v", b.Capped)
		}
		// its kerbs stand on the outline's corners, and the junction's ground along its end
		// line at its own height
		kerbs := 0
		for _, at := range end.At {
			if near(at) < 0.02 {
				kerbs++
			}
			if got := h.Height(at); near(at) < 0.02 && math.Abs(float64(got-end.Height)) > 1e-3 {
				t.Fatalf("an arm ends %g high at %v, the junction's ground there %g", end.Height,
					at, got)
			}
		}
		if kerbs != 2 {
			t.Fatalf("%d of an arm's edges stand on the junction's outline, its two kerbs wanted",
				kerbs)
		}
	}
	if arms != 3 || corners != 3 {
		t.Fatalf("%d arms' beds and %d corners' of a junction of three arms", arms, corners)
	}
}

// a ground level but for a scarp twenty metres wide the road climbs, twelve metres high
func scarped(at geom.Vec) float32 { return 12 * min(max((at.X-290)/20, 0), 1) }

// climb is the steepest a bed climbs between two of its sections, by its sections' middles
func climb(b site.Bed) float64 {
	steepest := 0.0
	for k := 1; k < len(b.Sections); k++ {
		p, q := b.Sections[k-1], b.Sections[k]
		a, c := p.At[len(p.At)/2], q.At[len(q.At)/2]
		run := math.Hypot(float64(c.X-a.X), float64(c.Y-a.Y))
		steepest = max(steepest, math.Abs(float64(q.Height-p.Height))/run)
	}
	return steepest
}

func TestARoadOverSteeperGroundClimbsNoSteeperThanARoadMayOverItAndUnderItByHalves(
	t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}})
	b := site.OnGround(n, scarped, nil).Beds[0]
	if got := climb(b); got > 0.125 {
		t.Fatalf("the bed climbs %.3f at the steepest over a scarp of a road's 0.12", got)
	}
	first, last := b.Sections[0], b.Sections[len(b.Sections)-1]
	if first.Height != 0 || last.Height != 12 {
		t.Fatalf("the bed's ends stand %g and %g high on a ground 0 and 12", first.Height,
			last.Height)
	}
	over, under := float32(0), float32(0)
	for _, s := range b.Sections {
		// the ground as a road reads it, evened round the place
		d := s.Height - scarped(s.At[3])
		over, under = max(over, d), max(under, -d)
	}
	if over < 1 || under < 1 || math.Abs(float64(over-under)) > 0.5 {
		t.Fatalf("the bed stands %g over the ground at the most and %g under it", over, under)
	}
}

func TestARoadUnderABridgeIsLoweredUnderItClimbingBackNoSteeperThanARoadMay(t *testing.T) {
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 300), geom.NewVec(700, 300)}},
		line{"tertiary", nil, []geom.Vec{geom.NewVec(400, 100), geom.NewVec(400, 260)}},
		line{"tertiary", bridge, []geom.Vec{geom.NewVec(400, 260), geom.NewVec(400, 340)}},
		line{"tertiary", nil, []geom.Vec{geom.NewVec(400, 340), geom.NewVec(400, 500)}})
	// a ground rising a metre in twelve the way the lowered road runs
	rising := func(at geom.Vec) float32 { return at.X / 12 }
	off := site.OffGround(n, rising)
	if len(off.Cuts) != 1 || off.Cuts[0].Depth < 4 {
		t.Fatalf("the road under the bridge cut %v", off.Cuts)
	}
	cut := off.Cuts[0]
	var b site.Bed
	for _, bed := range site.OnGround(n, rising, off).Beds {
		if bed.Stretch == cut.Stretch {
			b = bed
		}
	}
	if got := climb(b); got > 0.13 {
		t.Fatalf("the lowered bed climbs %.3f at the steepest, a road's 0.12", got)
	}
	lowest := float32(math.Inf(1))
	for _, s := range b.Sections {
		mid := s.At[len(s.At)/2]
		d := s.Height - rising(mid)
		if math.Abs(float64(mid.X-cut.At.X)) <= float64(cut.Under)/2 && d > -cut.Depth+0.01 {
			t.Fatalf("under the bridge at %v the bed lies %g under the ground, the cut %g deep",
				mid, -d, cut.Depth)
		}
		lowest = min(lowest, d)
	}
	if lowest < -cut.Depth-0.05 {
		t.Fatalf("the bed lies %g under the ground at the most, the cut %g deep", -lowest,
			cut.Depth)
	}
	first, last := b.Sections[0], b.Sections[len(b.Sections)-1]
	for _, s := range []site.Section{first, last} {
		mid := s.At[len(s.At)/2]
		if math.Abs(float64(s.Height-rising(mid))) > 0.01 {
			t.Fatalf("the bed's end at %v stands %g high on a ground %g", mid, s.Height,
				rising(mid))
		}
	}
}

func TestAWideRoadRunningOnIntoANarrowOneKeepsItsKerbWithNoStep(t *testing.T) {
	mid := geom.NewVec(400, 300)
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 300), mid}},
		line{"residential", nil, []geom.Vec{mid, geom.NewVec(700, 300)}},
		// a narrow road leaving the wide one a little off its line
		line{"service", nil, []geom.Vec{mid, geom.NewVec(700, 250)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Hubs) != 1 {
		t.Fatalf("%d hubs of one fork", len(on.Hubs))
	}
	ring := on.Hubs[0].Outline
	turn := func(k int) float64 {
		a, b, c := ring[(k+len(ring)-1)%len(ring)], ring[k], ring[(k+1)%len(ring)]
		ux, uy := float64(b.X-a.X), float64(b.Y-a.Y)
		vx, vy := float64(c.X-b.X), float64(c.Y-b.Y)
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	for k := range ring {
		a, b := ring[k], ring[(k+1)%len(ring)]
		in, out := turn(k), turn((k+1)%len(ring))
		if math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)) > 0.25 && in*out < 0 &&
			math.Abs(in) > math.Pi/4 && math.Abs(out) > math.Pi/4 {
			t.Fatalf("the fork's outline steps across from %v to %v", a, b)
		}
	}
}
