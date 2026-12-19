package pathfind

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/uid"
)

// stairwell is a board of open land with a house in one cell: two floors, 4 and 8 up, each 0.3
// thick, the first come onto from the ground by a flight, the second from the first, so the
// house's floors are reached by its flights alone
type stairwell struct {
	g       grid.Lattice
	terrain *cell.TerrainMap
	house   cell.ID
	// the floors a flight leads onto, a bit a storey; how wide each is
	flights uint8
	width   float32
}

func newStairwell(cols, rows uint32, house cell.ID, flights uint8) stairwell {
	g := grid.DefaultGrids{}.Square(cols, rows, 10)
	return stairwell{g: g, terrain: openTerrain(), house: house, flights: flights, width: 2}
}

// the flights are 6 long, each climbing 4
const (
	flightRun  = 6.0
	flightRise = 4.0
)

func (s stairwell) Storeys(c cell.ID, dst *[cell.Storeys]Storey) (made, sunk uint8) {
	if c != s.house {
		return 0, 0
	}
	dst[0] = Storey{Top: 4, Bound: 3.7, Carries: cell.Land}
	dst[1] = Storey{Top: 8, Bound: 7.7, Carries: cell.Land}
	return 0b11, 0
}

func (s stairwell) Ground(geom.Vec) float32 { return 0 }

func (s stairwell) Over(p geom.Vec) (float32, bool) {
	if c, ok := s.g.CellAt(p); ok && c == s.house {
		return 3.7, true
	}
	return 0, false
}

func (s stairwell) KindAt(c cell.ID, level cell.Level) cell.Kind {
	if c == s.house && level != cell.OnGround {
		return cell.Kind{Pace: 1, Allows: cell.Land, Graded: true}
	}
	return s.terrain.Kind(c)
}

func (s stairwell) Stairs() bool { return s.flights != 0 }

func (s stairwell) Flights(c cell.ID) uint8 {
	if c != s.house {
		return 0
	}
	return s.flights
}

func (s stairwell) Flight(_ cell.ID, k uint8) (length, climb, rise, width float32,
	under cell.Level) {
	if k > 0 {
		under = cell.OnDeck + cell.Level(k-1)
	}
	return flightRun, flightRun, flightRise, s.width, under
}

func (s stairwell) Climb(c cell.ID, k cell.Kind, level cell.Level, d cell.Domain,
	slope float64) float64 {
	k.Graded = false
	return cell.PaceOf(cell.DefaultHiking, cell.Step{From: c, To: c, Level: level, Kind: k,
		Domain: d, Slope: slope})
}

func (s stairwell) finder() *Finder {
	return New(s.g, s.terrain, hillsOver(s.g), &cell.MultipleOccupancy{}).WithLevels(s)
}

var _ Stairs = stairwell{}

// the levels each step of a route lies on, as the Finder tells them
func levelsOf(f *Finder, n int) []uint8 {
	lo, hi := f.Levels()
	out := make([]uint8, n)
	for k := range out {
		out[k] = uint8(lo>>k&1 | hi>>k&1<<1)
	}
	return out
}

var stairClimber = Body{Step: 0.5, Height: 2}

// costOf is what the route of n steps f found last from from, on level on, costs body, step by
// step as leveledFrom prices each
func costOf(t *testing.T, f *Finder, body Body, from cell.ID, on uint8, steps []cell.ID) float64 {
	t.Helper()
	f.body, f.entity, f.blocked = body, 0, nil
	f.goal, f.end = offGrid, Either
	f.begin(cell.Land)
	levels := levelsOf(f, len(steps))
	sum, at := 0.0, node{from, on}
	for k, c := range steps {
		next, priced := node{c, levels[k]}, false
		for _, st := range f.leveledFrom(at, at, nil) {
			if st.To == next {
				sum, priced = sum+st.Cost, true
				break
			}
		}
		if !priced {
			t.Fatalf("the step %v->%v of the route from %v is refused", at, next, from)
		}
		at = next
	}
	return sum
}

func TestFinder_UpAFlightWithinItsCellToTheFloorAndDownAgain(t *testing.T) {
	s := newStairwell(5, 5, grid.DefaultGrids{}.Square(5, 5, 10).At(2, 2), 0b11)
	f := s.finder()
	at := s.g.At
	var steps [64]cell.ID
	for _, c := range []struct {
		name     string
		from     cell.ID
		feet     float32
		to       cell.ID
		end      Level
		route    []cell.ID
		levels   []uint8
		endsOnTo bool
	}{
		{"from the street up to the first floor", at(1, 2), 0, s.house, On(cell.OnDeck),
			[]cell.ID{s.house, s.house}, []uint8{0, 1}, true},
		{"from the street up to the second floor", at(1, 2), 0, s.house, On(cell.OnDeck + 1),
			[]cell.ID{s.house, s.house, s.house}, []uint8{0, 1, 2}, true},
		{"from the second floor down to the street", s.house, 8, at(3, 2), Either,
			[]cell.ID{s.house, s.house, at(3, 2)}, []uint8{1, 0, 0}, false},
		{"from the first floor down to the house's ground", s.house, 4, s.house,
			On(cell.OnGround), []cell.ID{s.house}, []uint8{0}, true},
	} {
		body := stairClimber
		body.Feet = c.feet
		n, ok := f.Find(uid.UID64(1), cell.Land, body, c.from, c.to, c.end, steps[:])
		if !ok || !slices.Equal(steps[:n], c.route) || !slices.Equal(levelsOf(f, n), c.levels) {
			t.Errorf("%s: %v %v on %v; want %v on %v", c.name, ok, steps[:n], levelsOf(f, n),
				c.route, c.levels)
		}
	}
}

func TestFinder_NoFlightNoWayOntoTheFloorsAndNoBodyItDoesNotTake(t *testing.T) {
	house := grid.DefaultGrids{}.Square(5, 5, 10).At(2, 2)
	var steps [64]cell.ID
	none := newStairwell(5, 5, house, 0)
	if n, ok := none.finder().Find(1, cell.Land, stairClimber, none.g.At(1, 2), house,
		On(cell.OnDeck), steps[:]); ok {
		t.Errorf("with no flight the floor is reached by %v", steps[:n])
	}
	firstOnly := newStairwell(5, 5, house, 0b01)
	if n, ok := firstOnly.finder().Find(1, cell.Land, stairClimber, firstOnly.g.At(1, 2), house,
		On(cell.OnDeck+1), steps[:]); ok {
		t.Errorf("with no flight onto it the second floor is reached by %v", steps[:n])
	}
	s := newStairwell(5, 5, house, 0b11)
	wide := Body{Step: 0.5, Height: 2, Size: geom.NewVec(3, 3)}
	if n, ok := s.finder().Find(1, cell.Land, wide, s.g.At(1, 2), house, On(cell.OnDeck),
		steps[:]); ok {
		t.Errorf("a body 3 wide climbs a flight 2 wide by %v", steps[:n])
	}
	if _, ok := s.finder().Find(1, cell.Land, Body{Step: 0.5, Height: 2,
		Size: geom.NewVec(1, 3)}, s.g.At(1, 2), house, On(cell.OnDeck), steps[:]); !ok {
		t.Error("a body 1 wide and 3 long takes no flight 2 wide")
	}
}

// up the flight a step costs its length over the share Tobler leaves at its slope, and down it
// its length over the share at the fall
func TestFinder_AFlightIsPricedAsASlopeAsSteep(t *testing.T) {
	s := newStairwell(5, 5, grid.DefaultGrids{}.Square(5, 5, 10).At(2, 2), 0b11)
	f := s.finder()
	f.body, f.entity, f.blocked = stairClimber, 0, nil
	f.goal, f.end = offGrid, Either
	f.begin(cell.Land)
	flat := cell.Kind{Pace: 1, Allows: cell.Land}
	for _, c := range []struct {
		name     string
		from, to uint8
		slope    float64
	}{
		{"up", ground, deck, flightRise / flightRun},
		{"down", deck, ground, -flightRise / flightRun},
		{"up again", deck, deck + 1, flightRise / flightRun},
	} {
		want := flightRun / s.Climb(s.house, flat, cell.Level(c.to), cell.Land, c.slope)
		var got float64
		for _, st := range f.leveledFrom(node{s.house, c.from}, node{s.house, c.from}, nil) {
			if st.To == (node{s.house, c.to}) {
				got = st.Cost
			}
		}
		if math.Abs(got-want) > 1e-6*want || got <= flightRun {
			t.Errorf("%s the flight costs %v, want %v", c.name, got, want)
		}
	}
}

func TestHierarchy_TheBackwardStepsMirrorTheForwardUpAndDownFlights(t *testing.T) {
	s := newStairwell(24, 24, grid.DefaultGrids{}.Square(24, 24, 10).At(11, 9), 0b11)
	for _, body := range []Body{stairClimber, {Step: 0.5, Height: 2, Size: geom.NewVec(3, 3)}} {
		f := s.finder()
		f.body, f.entity, f.blocked = body, 0, nil
		f.goal, f.end = offGrid, Either
		f.begin(cell.Land)
		forward, backward := edgesOf(f)
		flights := 0
		for e := range forward {
			if e.from.c == e.to.c {
				flights++
			}
		}
		wantFlights := 4
		if body.Size.X > s.width {
			wantFlights = 0
		}
		if flights != wantFlights || !maps.Equal(forward, backward) {
			t.Errorf("a body %v: %d steps up and down the flights, want %d; %d steps forward, "+
				"%d backward, want each seen from both its ends alike", body.Size, flights,
				wantFlights, len(forward), len(backward))
		}
	}
}

func TestField_AFillLeadsUpTheFlightsAsASearchDoes(t *testing.T) {
	house := grid.DefaultGrids{}.Square(24, 24, 10).At(11, 9)
	s := newStairwell(24, 24, house, 0b11)
	f := s.finder()
	var seeds []cell.ID
	s.g.EachCell(func(c cell.ID) { seeds = append(seeds, c) })
	var field Field
	f.FillField(&field, house, On(cell.OnDeck+1), cell.Land, stairClimber, seeds, f32.Inf(1))
	if c, l, ok := field.Next(house, Ground); !ok || c != house || l != Deck {
		t.Errorf("from the house's ground the field leads to %v on %v (%v), want up its flight",
			c, l, ok)
	}
	var walked, found [64]cell.ID
	from := s.g.At(2, 20)
	n, ok := f.Walk(&field, 1, cell.Land, stairClimber, from, house, On(cell.OnDeck+1),
		walked[:])
	wl := levelsOf(f, n)
	m, fok := f.Find(1, cell.Land, stairClimber, from, house, On(cell.OnDeck+1), found[:])
	if !ok || !fok || n < 3 || walked[n-1] != house || walked[n-2] != house ||
		walked[n-3] != house || !slices.Equal(wl[n-3:], []uint8{0, 1, 2}) {
		t.Fatalf("walked %v %v on %v, found %v %v; want both up the house's flights", ok,
			walked[:n], wl, fok, found[:m])
	}
	cost, _ := field.Cost(from, Ground)
	if search := costOf(t, f, stairClimber, from, ground, found[:m]); math.Abs(float64(cost)-
		search) > 1e-3*search {
		t.Errorf("the field costs %v from %v, a search %v", cost, from, search)
	}
}

func TestHierarchy_AClimbGoesUpAFlightAndAClassTooWideIsRefusedIt(t *testing.T) {
	house := grid.DefaultGrids{}.Square(48, 48, 10).At(40, 40)
	s := newStairwell(48, 48, house, 0b11)
	f := s.finder()
	wide := Body{Step: 0.5, Height: 2, Size: geom.NewVec(3, 3)}
	h := builtWhole(t, f, land, 8, stairClimber, wide)
	var climbed, found [64]cell.ID
	from := s.g.At(2, 2)
	n, ok := f.Climb(h, 1, cell.Land, stairClimber, from, house, On(cell.OnDeck+1), climbed[:])
	if !ok || n < 3 || climbed[n-1] != house || !slices.Equal(levelsOf(f, n)[n-3:],
		[]uint8{0, 1, 2}) {
		t.Fatalf("climbed %v %v on %v; want up the house's flights at its end", ok, climbed[:n],
			levelsOf(f, n))
	}
	climb := costOf(t, f, stairClimber, from, ground, climbed[:n])
	m, _ := f.Find(1, cell.Land, stairClimber, from, house, On(cell.OnDeck+1), found[:])
	if search := costOf(t, f, stairClimber, from, ground, found[:m]); climb > 1.1*search {
		t.Errorf("the climb costs %v, the search %v", climb, search)
	}
	if !f.Reaches(h, cell.Land, stairClimber, from, house) {
		t.Error("the hierarchy says the house is out of reach of who climbs")
	}
	if n, ok := f.Climb(h, 1, cell.Land, wide, from, house, On(cell.OnDeck+1),
		climbed[:]); ok {
		t.Errorf("a class too wide for the flights climbed %v", climbed[:n])
	}
}
