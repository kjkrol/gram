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
		// line as high as it there
		kerbs := 0
		for j, at := range end.At {
			if near(at) < 0.02 {
				kerbs++
			}
			high := end.Height + end.Tilt(j)
			if got := h.Height(at); near(at) < 0.02 && math.Abs(float64(got-high)) > 1e-3 {
				t.Fatalf("an arm ends %g high at %v, the junction's ground there %g", high, at,
					got)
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

// a street's table with a section for the pavement lines a map draws and one for its steps
var walked = roads.Table{Sections: map[string]mapfile.Section{
	"residential": {Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5},
	"footway":     {Lane: 2, Kerb: 0.12, Verge: 0.5},
	"steps":       {Lane: 2, Kerb: 0.12, Verge: 0.5},
}, Corner: 5}

// footBedOf is the bed of the one footway laid beside a street along y = 100
func footBedOf(t *testing.T, ground func(geom.Vec) float32, tags map[string]string,
	path ...geom.Vec) (*site.On, *site.Bed) {
	t.Helper()
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(),
		{Tags: tags, Shape: mapfile.Line, Path: path}}, walked)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, ground, nil)
	for i := range on.Beds {
		if on.Beds[i].Footway >= 0 {
			return on, &on.Beds[i]
		}
	}
	t.Fatalf("no footway among %d beds; the network walked %+v", len(on.Beds), n.Walked)
	return nil, nil
}

func TestAFootwayLeavingAPavementIsABedLevelWithItThereAndOnTheGroundBeyond(t *testing.T) {
	_, b := footBedOf(t, sloping, map[string]string{"highway": "footway", "footway": "sidewalk"},
		geom.NewVec(300, 106), geom.NewVec(300, 200))
	if b.Capped != [2]bool{false, true} || b.Banked != [2]bool{true, true} {
		t.Fatalf("a footway from a pavement out to nothing: capped %v, banked %v", b.Capped,
			b.Banked)
	}
	first, last := b.Sections[0], b.Sections[len(b.Sections)-1]
	// the pavement's outer edge lies 5 m off the street's line, 12 cm over its lanes; the end
	// lies 10 cm onto it
	for j, at := range first.At {
		if math.Abs(float64(at.Y-104.9)) > 0.01 {
			t.Fatalf("edge %d of the footway's end stands at %v, the pavement's edge at y 105", j,
				at)
		}
	}
	pavement := sloping(geom.NewVec(300, 100)) + 0.12
	for j := range b.Bands {
		if got := first.Height + first.Lifts[j]; math.Abs(float64(got-pavement)) > 0.02 {
			t.Fatalf("band %d of the footway's end stands %g high, the pavement %g", j, got,
				pavement)
		}
	}
	if len(last.Lifts) != 0 {
		t.Fatalf("the footway's loose end keeps lifts of its own: %v", last.Lifts)
	}
	if want := sloping(geom.NewVec(300, 200)); math.Abs(float64(last.Height-want)) > 0.05 {
		t.Fatalf("the footway's loose end stands %g high, the ground %g", last.Height, want)
	}
	for i := 1; i < len(b.Sections); i++ {
		a, c := b.Sections[i-1], b.Sections[i]
		run := math.Hypot(float64(c.At[1].X-a.At[1].X), float64(c.At[1].Y-a.At[1].Y))
		if rise := math.Abs(float64(c.Height - a.Height)); rise > 0.2*run+0.13 {
			t.Fatalf("the footway climbs %g m in %g m from its section %d", rise, run, i-1)
		}
	}
}

func TestAFlightOfStepsIsLevelTreadsWithARiserBetweenEachTwo(t *testing.T) {
	steep := func(at geom.Vec) float32 { return 0.5 * at.Y }
	_, b := footBedOf(t, steep, map[string]string{"highway": "steps"},
		geom.NewVec(300, 106), geom.NewVec(300, 150))
	if !b.Flight() {
		t.Fatalf("a line of steps laid as a bed of %v", b.Bands)
	}
	treads, ramp := b.Treads()
	if len(ramp) != len(treads) {
		t.Fatalf("the ramp told at %d of the %d sections", len(ramp), len(treads))
	}
	// too steep for risers of 16 cm: as many as leave a tread 32 cm deep
	rise := float64(stepsTop(b, b.Sections[len(b.Sections)-1]) - stepsTop(b, b.Sections[0]))
	risers := len(treads)/2 - 1
	if high := rise / float64(risers); high < 0.16 || high > 0.19 {
		t.Fatalf("%d risers of a flight climbing %g m in 45 m, %g m each", risers, rise, high)
	}
	if treads[0].Height != b.Sections[0].Height ||
		treads[len(treads)-1].Height != b.Sections[len(b.Sections)-1].Height {
		t.Fatalf("the flight's landings stand %g and %g high, its ramp's ends %g and %g",
			treads[0].Height, treads[len(treads)-1].Height, b.Sections[0].Height,
			b.Sections[len(b.Sections)-1].Height)
	}
	for k := 0; k+1 < len(treads); k += 2 {
		from, to := treads[k], treads[k+1]
		if math.Abs(float64(stepsTop(b, from)-stepsTop(b, to))) > 1e-5 {
			t.Fatalf("tread %d stands %g high at its riser and %g at the next", k/2,
				stepsTop(b, from), stepsTop(b, to))
		}
		if k+2 == len(treads) {
			break
		}
		next := treads[k+2]
		if !slices.Equal(to.At, next.At) {
			t.Fatalf("the riser past tread %d stands at %v and %v", k/2, to.At, next.At)
		}
		got := float64(stepsTop(b, next) - stepsTop(b, to))
		if math.Abs(got-rise/float64(risers)) > 1e-3 {
			t.Fatalf("the riser past tread %d is %g m high, every riser %g", k/2, got,
				rise/float64(risers))
		}
	}
}

// stepsTop is how high a flight's steps stand at a section of it
func stepsTop(b *site.Bed, s site.Section) float32 {
	w := slices.IndexFunc(b.Bands, func(band site.Band) bool { return band.Kind == site.Steps })
	if w < len(s.Lifts) {
		return s.Height + s.Lifts[w]
	}
	return s.Height + b.Bands[w].Lift
}

func TestAFlightsStepsAreAlikeWhateverTheGroundDoesUnderIt(t *testing.T) {
	// steep at its foot and its head, gentle between, as a slope between two roads' banks,
	// under a metre off the line between them
	banked := func(at geom.Vec) float32 {
		y := at.Y - 106
		return 0.2*y + 0.7*float32(math.Sin(float64(y)/44*2*math.Pi))
	}
	_, b := footBedOf(t, banked, map[string]string{"highway": "steps"},
		geom.NewVec(300, 106), geom.NewVec(300, 150))
	treads, _ := b.Treads()
	if len(treads) < 8 {
		t.Fatalf("%d sections of the flight's treads", len(treads))
	}
	riser := stepsTop(b, treads[2]) - stepsTop(b, treads[1])
	var deep float32
	for k := 2; k+3 < len(treads); k += 2 {
		got := stepsTop(b, treads[k+2]) - stepsTop(b, treads[k+1])
		if math.Abs(float64(got-riser)) > 1e-3 {
			t.Fatalf("the riser past tread %d is %g m high, the first %g", k/2, got, riser)
		}
		// an end is laid onto the edge it meets: its treads are told past it
		at := treads[k].At[0].Y
		if at < 112 || at > 144 {
			continue
		}
		got = treads[k+1].At[0].Y - at
		if deep == 0 {
			deep = got
		}
		if math.Abs(float64(got-deep)) > 2e-3 {
			t.Fatalf("tread %d is %g m deep, the first past the end %g", k/2, got, deep)
		}
	}
	if riser < 0.1 || riser > 0.24 || deep < 0.25 {
		t.Fatalf("a riser %g m high and a tread %g m deep", riser, deep)
	}
}

func TestAFootwaysEndStandsAsHighAsTheEdgeItMeetsAtEachPlaceItsWayAloneThere(t *testing.T) {
	climbing := func(at geom.Vec) float32 { return 0.06 * at.X }
	_, b := footBedOf(t, climbing, map[string]string{"highway": "footway", "footway": "sidewalk"},
		geom.NewVec(300, 106), geom.NewVec(300, 200))
	first := &b.Sections[0]
	for j, at := range first.At {
		// the pavement stands 12 cm over the street's lanes, which climb as the ground does
		want := climbing(at) + 0.12
		if got := first.Height + first.Tilt(j) + first.Lifts[min(j, len(b.Bands)-1)]; math.Abs(
			float64(got-want)) > 0.02 {
			t.Fatalf("place %d of the footway's end, at %v, stands %g high, the pavement %g", j,
				at, got, want)
		}
	}
	if first.Tilt(0) == first.Tilt(len(first.At)-1) {
		t.Fatalf("the footway's end lies level across on a street that climbs: %v", first.Tilts)
	}
	if first.At[0] != first.At[1] || first.At[2] != first.At[3] {
		t.Fatalf("the footway's end is wider than its way: %v", first.At)
	}
	// as far as its way alone lies it climbs across as the edge does, no step down its side
	alone := 0
	for i := 1; i < len(b.Sections) && b.Sections[i].At[0] == b.Sections[i].At[1]; i++ {
		sec := &b.Sections[i]
		for j, at := range sec.At {
			want := climbing(at) + 0.12
			if got := sec.Height + sec.Tilt(j); math.Abs(float64(got-want)) > 0.02 {
				t.Fatalf("place %d of the footway's way alone, at %v, stands %g high, the "+
					"pavement's edge %g", j, at, got, want)
			}
		}
		alone++
	}
	if alone == 0 {
		t.Fatal("no section of the footway's way alone past its end")
	}
	last := &b.Sections[len(b.Sections)-1]
	if last.Tilts != nil || last.At[0] == last.At[1] {
		t.Fatalf("the footway's loose end tilts %v over places %v", last.Tilts, last.At)
	}
}

func TestAJunctionOnTheGroundLiesOnOnePlane(t *testing.T) {
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 200), geom.NewVec(200, 200)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 200), geom.NewVec(300, 200)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 200), geom.NewVec(210, 320)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Hubs) != 1 {
		t.Fatalf("%d junctions on the ground, one wanted", len(on.Hubs))
	}
	h := &on.Hubs[0]
	for i, a := range h.Outline {
		for _, b := range h.Outline[i+1:] {
			mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
			want := (h.Height(a) + h.Height(b)) / 2
			if got := h.Height(mid); math.Abs(float64(got-want)) > 1e-3 {
				t.Fatalf("halfway from %v to %v the junction stands %g high, %g on a plane",
					a, b, got, want)
			}
		}
	}
}
