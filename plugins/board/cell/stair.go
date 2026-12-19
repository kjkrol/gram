package cell

import (
	"errors"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// Stair is the flight of steps a Floor is come onto by from the level of its cell under it
// (Built.Below), on the Floor's entity beside it: a Line of Points from its foot to its head,
// seen from the cell's middle, Width wide, rising evenly along the line's length but on its
// landings, its quarter turns winders where Landings, a bit a point, names none. The zero Stair
// is none.
type Stair struct {
	Line     [StairPoints]geom.Vec
	Width    float32
	Points   uint8
	Landings uint8
}

// StairPoints is how many points a Stair's line has at the most: a straight flight two, one
// turning a quarter three, a half four.
const StairPoints = 4

// Runs reports whether s is a flight at all.
func (s *Stair) Runs() bool { return s.Points >= 2 }

// Check says what keeps s from being a flight one walks: two to StairPoints points, a Width,
// legs of some length turning by quarter turns alone, each long enough for the winders or the
// landings round its ends (half its Width at the foot and the head, the Width between two
// turns, as much between two landings), a landing at a turn alone, and some rise left.
func (s *Stair) Check() error {
	switch {
	case s.Points < 2 || s.Points > StairPoints:
		return errors.New("a flight runs through 2 to 4 points")
	case !(s.Width > 0):
		return errors.New("a flight has a width")
	case s.Landings&^s.turns() != 0:
		return errors.New("a flight's landing lies at a turn of its line alone")
	}
	n := int(s.Points)
	for j := range n - 1 {
		u, l := s.leg(j)
		least := s.Width
		if j == 0 || j == n-2 {
			least /= 2
		}
		if n == 2 {
			least = 0
		}
		if s.landing(j) && s.landing(j+1) {
			if l < least-squareSlack*s.Width {
				return errors.New("a leg of a flight is too short for the landings round its ends")
			}
		} else if !(l > least) {
			return errors.New("a leg of a flight is too short for the winders round its ends")
		}
		if j > 0 {
			if v, _ := s.leg(j - 1); f32.Abs(u.X*v.X+u.Y*v.Y) > squareSlack {
				return errors.New("a flight turns by quarter turns alone")
			}
		}
	}
	if !(s.Climb() > 0) {
		return errors.New("a flight's landings leave it nothing to climb")
	}
	return nil
}

// squareSlack is how far from square two legs of a flight may meet, as the cosine of their
// angle; and how much shorter than its width a leg between two landings may be, a share of it
const squareSlack = 1e-2

// turns are the bits of s's points its line turns at, all but its foot and its head
func (s *Stair) turns() uint8 {
	if s.Points < 3 {
		return 0
	}
	return uint8(1)<<(s.Points-1) - 2
}

// landing reports whether s's line turns on a landing at its point k
func (s *Stair) landing(k int) bool { return s.Landings&(1<<k) != 0 }

// Climb is how long the stretches of s's line that climb run: its Length but the stretches over
// its landings, round each landing's point a Width and the leg between two whole.
func (s *Stair) Climb() float32 {
	if s.Landings == 0 {
		return s.Length()
	}
	var level float32
	for j := range max(int(s.Points)-1, 0) {
		_, l := s.leg(j)
		lo, hi := s.flat(j, l)
		level += hi - lo
	}
	return s.Length() - level
}

// flat is the stretch of s's leg j, l long, that lies level, from lo to hi along it: half a
// Width off each end on a landing, the whole leg between two
func (s *Stair) flat(j int, l float32) (lo, hi float32) {
	half := s.Width / 2
	from, to := s.landing(j), s.landing(j+1)
	switch {
	case from && to:
		return 0, l
	case from:
		return 0, min(half, l)
	case to:
		return max(l-half, 0), l
	}
	return 0, 0
}

// Climbed is how much of s's line up to along climbs: along itself but over its landings, where
// the flight keeps level. A point along is as high over its foot as Climbed of Climb.
func (s *Stair) Climbed(along float32) float32 {
	if s.Landings == 0 {
		return along
	}
	var climbed float32
	for j := range max(int(s.Points)-1, 0) {
		_, l := s.leg(j)
		lo, hi := s.flat(j, l)
		at := min(max(along, 0), l)
		climbed += at - (min(at, hi) - min(at, lo))
		if along <= l {
			break
		}
		along -= l
	}
	return climbed
}

// Landed reports whether along lies on a landing of s's, level.
func (s *Stair) Landed(along float32) bool {
	if s.Landings == 0 {
		return false
	}
	n := int(s.Points)
	for j := range max(n-1, 0) {
		_, l := s.leg(j)
		if along <= l || j == n-2 {
			lo, hi := s.flat(j, l)
			return hi > lo && along >= lo && along <= hi
		}
		along -= l
	}
	return false
}

// Length is how long s's line runs.
func (s *Stair) Length() float32 {
	var l float32
	for j := range max(int(s.Points)-1, 0) {
		_, d := s.leg(j)
		l += d
	}
	return l
}

// Along is how far along s's line q, seen from the cell's middle, lies on the flight: as far as
// its nearest point on a leg, and round a turn as far as its angle round the turn's inner corner
// carries it through the winders; false where q lies off the flight.
func (s *Stair) Along(q geom.Vec) (float32, bool) {
	n := int(s.Points)
	if n < 2 {
		return 0, false
	}
	half := s.Width / 2
	var start float32
	for j := range n - 1 {
		u, l := s.leg(j)
		a := s.Line[j]
		dx, dy := q.X-a.X, q.Y-a.Y
		at, off := dx*u.X+dy*u.Y, dy*u.X-dx*u.Y
		lo, hi := half, l-half
		if j == 0 {
			lo = 0
		}
		if j == n-2 {
			hi = l
		}
		if f32.Abs(off) <= half && at >= lo && at <= hi {
			return start + at, true
		}
		if j > 0 {
			if along, ok := s.winder(j, start, q); ok {
				return along, true
			}
		}
		start += l
	}
	return 0, false
}

// winder is Along within the turn at point k, which lies start along the line: the square the
// legs either side share, its Width a side, swept round its inner corner from the leg coming in
// to the one going out
func (s *Stair) winder(k int, start float32, q geom.Vec) (float32, bool) {
	in, _ := s.leg(k - 1)
	out, _ := s.leg(k)
	half := s.Width / 2
	p := s.Line[k]
	dx, dy := q.X-p.X, q.Y-p.Y
	if f32.Abs(dx*in.X+dy*in.Y) > half || f32.Abs(dx*out.X+dy*out.Y) > half {
		return 0, false
	}
	// from the inner corner, where the winders meet
	vx, vy := dx+(in.X-out.X)*half, dy+(in.Y-out.Y)*half
	turned := f32.Atan2(vx*in.X+vy*in.Y, -(vx*out.X + vy*out.Y))
	return start - half + turned/(math.Pi/2)*s.Width, true
}

// At is the point of s's line along of its length from its foot, seen from the cell's middle;
// its foot short of the line and its head past it.
func (s *Stair) At(along float32) geom.Vec {
	n := int(s.Points)
	if n < 2 {
		return geom.Vec{}
	}
	for j := range n - 1 {
		u, l := s.leg(j)
		if along <= l || j == n-2 {
			along = min(max(along, 0), l)
			a := s.Line[j]
			return geom.NewVec(a.X+u.X*along, a.Y+u.Y*along)
		}
		along -= l
	}
	return s.Line[n-1]
}

// Way is the way s's line runs at along, of length 1: up the flight.
func (s *Stair) Way(along float32) geom.Vec {
	n := int(s.Points)
	for j := range max(n-1, 0) {
		u, l := s.leg(j)
		if along <= l || j == n-2 {
			return u
		}
		along -= l
	}
	return geom.Vec{}
}

// leg is the way s's j-th leg runs, of length 1, and how long it is
func (s *Stair) leg(j int) (geom.Vec, float32) {
	a, b := s.Line[j], s.Line[j+1]
	d := geom.NewVec(b.X-a.X, b.Y-a.Y)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 {
		return geom.Vec{}, 0
	}
	return geom.NewVec(d.X/l, d.Y/l), l
}
