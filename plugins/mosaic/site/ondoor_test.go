package site_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// approached stands a building far metres off a street's pavement over ground rising away
// from the street as rise tells, a footway leading from the pavement to its door: what lies on
// the ground, the footway's beds and how high the street's walk stands
func approached(t *testing.T, far float32, rise func(float32) float32) (*site.On, []*site.Bed,
	float32) {
	t.Helper()
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}}
	network := func(more ...mapfile.Feature) *roads.Network {
		n, err := roads.NewNetwork(append([]mapfile.Feature{street.feature()}, more...), walked)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	flat := site.OnGround(network(), func(geom.Vec) float32 { return 0 }, nil)
	bed := flat.Beds[0]
	paved := -1
	for j, b := range bed.Bands {
		if b.Kind == site.Pavement {
			paved = j
		}
	}
	if paved < 0 {
		t.Fatalf("the street's bands %v, want a pavement", bed.Bands)
	}
	sec := bed.Sections[len(bed.Sections)/2]
	edge, out := sec.At[paved+1], sec.Out[1]
	long := float32(math.Hypot(float64(out.X), float64(out.Y)))
	out = geom.NewVec(out.X/long, out.Y/long)
	off := func(d float32) geom.Vec { return geom.NewVec(edge.X+out.X*d, edge.Y+out.Y*d) }
	ground := func(at geom.Vec) float32 {
		d := (at.X-edge.X)*out.X + (at.Y-edge.Y)*out.Y
		return rise(max(d, 0))
	}
	n := network(mapfile.Feature{
		Tags:  map[string]string{"highway": "footway", "footway": "sidewalk"},
		Shape: mapfile.Line,
		Path:  []geom.Vec{off(far), off(-0.3)},
	})
	on := site.OnGround(n, ground, nil)
	on.Stand([]mapfile.Footprint{{
		Mid:  off(far + 4),
		Size: geom.NewVec(10, 8),
		Door: off(far),
		Wide: 1.2,
	}}, ground)
	var beds []*site.Bed
	for i := range on.Beds {
		if on.Beds[i].Footway >= 0 {
			beds = append(beds, &on.Beds[i])
		}
	}
	for _, f := range on.Flaws(n, nil) {
		if strings.Contains(f.What, "sill") {
			t.Errorf("%s by %.2f", f.What, f.By)
		}
	}
	for i := range on.Beds {
		if b := &on.Beds[i]; b.Stretch >= 0 {
			sec := &b.Sections[len(b.Sections)/2]
			return on, beds, sec.Height + sec.Tilt(paved+1) + b.Bands[paved].Lift
		}
	}
	t.Fatal("no bed of the street")
	return nil, nil, 0
}

// trodden is how high a footway's bed is walked at a section
func trodden(b *site.Bed, i int) float32 {
	w := slices.IndexFunc(b.Bands, func(b site.Band) bool {
		return b.Kind == site.Footway || b.Kind == site.Steps
	})
	s := &b.Sections[i]
	if w < len(s.Lifts) {
		return s.Height + s.Lifts[w]
	}
	return s.Height + b.Bands[w].Lift
}

func TestAPathToADoorEndsLevelWithTheFloor(t *testing.T) {
	on, beds, _ := approached(t, 10, func(d float32) float32 { return 0.03 * d })
	if len(beds) != 1 || beds[0].Flight() {
		t.Fatalf("%d beds of the footway to the door, want one path", len(beds))
	}
	floor := stood(t, on) + mapfile.FloorOver
	if got := trodden(beds[0], 0); math.Abs(float64(got-floor)) > 0.02 {
		t.Errorf("the path ends at %.2f before the door, the floor at %.2f", got, floor)
	}
}

func TestAFlightOfStepsClimbsToADoorOverASlopeAndTheFloorComesWithinItsReach(t *testing.T) {
	rise := func(d float32) float32 { return 0.6 * max(d-6, 0) }
	on, beds, walk := approached(t, 12, rise)
	floor := stood(t, on) + mapfile.FloorOver
	if highest := rise(20); floor >= highest-1 || floor < highest-3.01 {
		t.Errorf("the floor at %.2f, the highest ground under the building at %.2f: want it "+
			"brought down towards the street by 3 m at the most", floor, highest)
	}
	var flight, path *site.Bed
	for _, b := range beds {
		if b.Flight() {
			flight = b
		} else {
			path = b
		}
	}
	if flight == nil {
		t.Fatalf("no flight of steps among the %d beds of the footway to the door", len(beds))
	}
	last := len(flight.Sections) - 1
	if got := trodden(flight, 0); math.Abs(float64(got-floor)) > 0.02 {
		t.Errorf("the flight ends at %.2f before the door, the floor at %.2f", got, floor)
	}
	foot := trodden(flight, last)
	if path != nil {
		if got := trodden(path, 0); math.Abs(float64(got-foot)) > 0.02 {
			t.Errorf("the flight's foot at %.2f, the path's end under it at %.2f", foot, got)
		}
		foot = trodden(path, len(path.Sections)-1)
	}
	if math.Abs(float64(foot-walk)) > 0.05 {
		t.Errorf("the approach leaves the street at %.2f, its walk at %.2f", foot, walk)
	}
	a, c := flight.Sections[0].At[0], flight.Sections[last].At[0]
	long := math.Hypot(float64(c.X-a.X), float64(c.Y-a.Y))
	if pitch := float64(floor-trodden(flight, last)) / (long - 2.2); pitch > 0.75 {
		t.Errorf("the flight climbs %.2f a metre past its landings, want 0.75 at the most", pitch)
	}
}

func TestAFlightComesDownToThePathLaidFromTheStreetAndStandsLevelAcross(t *testing.T) {
	// a bank before the door, so the flight is short and its foot nearer the sill than the street
	on, beds, _ := approached(t, 14, func(d float32) float32 {
		return min(0.2*max(d-1, 0)+0.5*max(d-9.5, 0), 3)
	})
	floor := stood(t, on) + mapfile.FloorOver
	var flight, path *site.Bed
	for _, b := range beds {
		if b.Flight() {
			flight = b
		} else {
			path = b
		}
	}
	if flight == nil || path == nil {
		t.Fatalf("%d beds of the footway to the door, want a flight and a path", len(beds))
	}
	last := len(flight.Sections) - 1
	if got := trodden(flight, 0); math.Abs(float64(got-floor)) > 0.02 {
		t.Errorf("the flight ends at %.2f before the door, the floor at %.2f", got, floor)
	}
	foot, end := trodden(flight, last), trodden(path, 0)
	if math.Abs(float64(foot-end)) > 0.02 {
		t.Errorf("the flight's foot at %.2f, the path's end under it at %.2f", foot, end)
	}
	for i := range flight.Sections {
		for j := range flight.Sections[i].At {
			if tilt := flight.Sections[i].Tilt(j); math.Abs(float64(tilt)) > 0.01 {
				t.Errorf("the flight's section %d stands %.2f off its height at its edge %d, "+
					"want it level across", i, tilt, j)
			}
		}
	}
}

func TestAFootwayThatWouldClimbACliffToADoorIsNotLaid(t *testing.T) {
	rise := func(d float32) float32 { return 3 * d }
	on, beds, _ := approached(t, 6, rise)
	if len(beds) != 0 {
		t.Errorf("%d beds of the footway to a door up a cliff, want none", len(beds))
	}
	if floor, highest := stood(t, on)+mapfile.FloorOver, rise(14); math.Abs(
		float64(floor-highest)) > 0.05 {
		t.Errorf("the floor at %.2f, the highest ground under the building at %.2f", floor,
			highest)
	}
}
