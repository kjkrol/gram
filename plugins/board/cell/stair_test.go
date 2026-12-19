package cell_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// stairOf is a flight through points, width wide
func stairOf(width float32, points ...geom.Vec) cell.Stair {
	s := cell.Stair{Width: width, Points: uint8(len(points))}
	copy(s.Line[:], points)
	return s
}

var (
	straight = stairOf(2, geom.NewVec(-6, 6), geom.NewVec(-6, -6))
	quarter  = stairOf(2, geom.NewVec(-6, 6), geom.NewVec(-6, -6), geom.NewVec(6, -6))
	half     = stairOf(2, geom.NewVec(-6, 6), geom.NewVec(-6, -6), geom.NewVec(-3, -6),
		geom.NewVec(-3, 6))
)

func TestStair_AStraightFlightRunsAlongItsLineAsWideAsItIs(t *testing.T) {
	if l := straight.Length(); l != 12 {
		t.Fatalf("the flight runs %v long, want 12", l)
	}
	for _, c := range []struct {
		at    geom.Vec
		along float32
		on    bool
	}{
		{geom.NewVec(-6, 6), 0, true},
		{geom.NewVec(-5.5, 0), 6, true},
		{geom.NewVec(-6.9, -6), 12, true},
		{geom.NewVec(-4.9, 0), 0, false},
		{geom.NewVec(-6, 6.1), 0, false},
		{geom.NewVec(-6, -6.1), 0, false},
	} {
		along, on := straight.Along(c.at)
		if on != c.on || on && f32.Abs(along-c.along) > 1e-5 {
			t.Errorf("at %v the flight is %v along, on it %v; want %v, %v", c.at, along, on,
				c.along, c.on)
		}
	}
}

// walked across a turn's winders from the leg coming in to the one going out, a point goes on
// along the line with no step back and no landing: each a little further than the one before
func TestStair_RoundATurnItsWindersCarryOnAlongTheLineWithNoLanding(t *testing.T) {
	for name, s := range map[string]cell.Stair{"quarter": quarter, "half": half} {
		length := s.Length()
		last := float32(-1)
		for k := range 241 {
			want := length * float32(k) / 240
			q := s.At(want)
			along, on := s.Along(q)
			if !on {
				t.Fatalf("%s: the line's point %v, %v along, lies off the flight", name, q, want)
			}
			if along <= last {
				t.Errorf("%s: at %v the flight is %v along, the point before %v", name, q,
					along, last)
			}
			last = along
		}
		if last != length {
			t.Errorf("%s: at the head the flight is %v along, want its length %v", name, last,
				length)
		}
	}
	// the outer corner of the turn is a winder of its own, halfway round
	if along, on := quarter.Along(geom.NewVec(-6.9, -6.9)); !on || f32.Abs(along-12) > 0.2 {
		t.Errorf("at the turn's outer corner the flight is %v along (%v), want about 12", along, on)
	}
	// across the turn from the leg coming in to the one going out
	in, _ := quarter.Along(geom.NewVec(-6.5, -5))
	out, _ := quarter.Along(geom.NewVec(-5, -6.5))
	if !(in < 12 && out > 12) {
		t.Errorf("by the turn the flight is %v along on the leg in and %v on the leg out, want "+
			"either side of 12", in, out)
	}
}

func TestStair_CheckRefusesWhatNoOneWalks(t *testing.T) {
	for name, s := range map[string]cell.Stair{
		"one point":      stairOf(2, geom.NewVec(0, 0)),
		"no width":       stairOf(0, geom.NewVec(0, 0), geom.NewVec(0, 4)),
		"a slant turn":   stairOf(2, geom.NewVec(0, 0), geom.NewVec(0, 4), geom.NewVec(4, 8)),
		"a short leg in": stairOf(2, geom.NewVec(0, 3.5), geom.NewVec(0, 4), geom.NewVec(4, 4)),
		"a short middle": stairOf(2, geom.NewVec(0, 0), geom.NewVec(0, 4), geom.NewVec(1, 4),
			geom.NewVec(1, 0)),
	} {
		if s.Check() == nil {
			t.Errorf("%s: a flight passes the check", name)
		}
	}
	for name, s := range map[string]cell.Stair{"straight": straight, "quarter": quarter,
		"half": half} {
		if err := s.Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if (&cell.Stair{}).Runs() {
		t.Error("the zero Stair runs")
	}
}

func TestBuilt_BelowAStoreyIsTheStoreyBeforeItWhereItMakesALevelElseTheGround(t *testing.T) {
	var b cell.Built
	b.Floor = cell.Floor{Allows: cell.Land, Height: 3, Clear: 3, Standing: true}
	b.More[0] = cell.Floor{Allows: cell.Land, Height: 6, Clear: 3, Standing: true, Storey: 1}
	b.More[1] = cell.Floor{Allows: cell.Land, Height: 9, Clear: 3, Standing: true, Storey: 2}
	for s, want := range []cell.Level{cell.OnGround, cell.OnDeck, cell.OnDeck + 1} {
		if got := b.Below(uint8(s)); got != want {
			t.Errorf("under storey %d lies %v, want %v", s, got, want)
		}
	}
	b.More[0] = cell.Floor{}
	if got := b.Below(2); got != cell.OnGround {
		t.Errorf("under storey 2 with none before it lies %v, want the ground", got)
	}
}

func TestStair_TwoFlightsOverALandingClimbEvenlyAndKeepLevelRoundItsTurns(t *testing.T) {
	// up -y, a landing of two turns 2 across and back +y: 10 a flight, 4 level round the turns
	s := stairOf(2, geom.NewVec(-3, 6), geom.NewVec(-3, -6), geom.NewVec(-1, -6),
		geom.NewVec(-1, 6))
	s.Landings = 1<<1 | 1<<2
	if err := s.Check(); err != nil {
		t.Fatalf("a flight of two over a landing as wide as it is refused: %v", err)
	}
	if l, c := s.Length(), s.Climb(); l != 26 || c != 22 {
		t.Fatalf("the flight runs %v and climbs %v of it, want 26 and 22", l, c)
	}
	for _, c := range []struct {
		along, climbed float32
		landed         bool
	}{{0, 0, false}, {5, 5, false}, {11, 11, true}, {13, 11, true}, {14, 11, true},
		{15, 11, true}, {16, 12, false}, {26, 22, false}} {
		if got := s.Climbed(c.along); f32.Abs(got-c.climbed) > 1e-4 {
			t.Errorf("at %v along it climbed %v, want %v", c.along, got, c.climbed)
		}
		if got := s.Landed(c.along); got != c.landed {
			t.Errorf("at %v along it is on a landing %v, want %v", c.along, got, c.landed)
		}
	}
	if q, ok := s.Along(geom.NewVec(-2, -6)); !ok || !s.Landed(q) {
		t.Errorf("the landing's middle lies %v along (%v), want on the landing", q, ok)
	}
	plain := s
	plain.Landings = 0
	if err := plain.Check(); err == nil {
		t.Errorf("a half turn by winders round a leg no longer than its width is taken")
	}
	foot := s
	foot.Landings = 1
	if err := foot.Check(); err == nil {
		t.Errorf("a landing at the flight's foot is taken")
	}
	if c := straight.Climbed(7); c != 7 || straight.Climb() != straight.Length() {
		t.Errorf("a flight of no landing climbs %v by 7 along, %v of %v; want its line",
			c, straight.Climb(), straight.Length())
	}
}
