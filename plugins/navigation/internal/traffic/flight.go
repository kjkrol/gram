package traffic

import (
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
)

// stairs is what a walk asks the board of its flights of steps (board.BoardRead's), by
// assertion: a signature changed on one side alone leaves every flight walked as no step
type stairs interface {
	Built(c cell.ID) cell.Built
	Stairs() bool
	Stair(c cell.ID, s uint8) (st cell.Stair, under cell.Level, foot, head float32, ok bool)
	OnStair(p geom.Vec, feet, reach float32) (c cell.ID, s uint8, along, height float32, ok bool)
}

// flightStep reports whether w's route takes it next up or down a flight of steps of the cell
// it is in, and walks it there: from where it stands to the flight's near end along its line,
// along it and off its far end, the walk over once it stands off the flight on the level its
// route takes it onto
func (s *System) flightStep(w *walker, d time.Duration) bool {
	p := &w.o.Path
	if w.o.Leg.Active || p.Index >= p.Length || p.Steps[p.Index] != w.at.Cell {
		return false
	}
	have := w.base.Pos.Center()
	route, ok := s.flightWalk(w, have, w.at.Cell, order.LevelAt(p, p.Index))
	if !ok {
		return false
	}
	st, o := w.st, w.o
	// at the pace the flight leaves it: looking as far ahead as at a run it cuts a turn's
	// inside corner into the rail
	reach := lookaheadReach(st, float32(d.Seconds())) * w.m.Share
	w.at.Next = w.at.Cell
	o.Way = wayOf(have, route, reach)
	s.keep.Watch(w.m, o, w.at.Cell, s.walkedTo(have, route, route[len(route)-1]), d)
	if w.far {
		s.driveFar(w, have, route, reach, st.MaxSpeed)
	} else {
		// within its cell, its room's: led round nothing standing, the house it stands in last
		s.driveAlong(w.m, st, w.base.Vel.Dir, have, route, reach, st.MaxSpeed)
	}
	return true
}

// flightEnds passes the steps of w's route at either end of a flight of steps within the cell it
// stands in: the one before the flight as it stands in that cell on that step's level nearer the
// flight's near end than the cell's middle is and a body's length within its edges,
// its leg into the cell let go, so it walks onto the flight from where it stands, not by way of
// the middle, which a flight along a wall turns it back from, nor across the jamb of the door it
// came in by; and the one a flight leads onto, off the ground, as it stands on that deck off the
// flight and has walked off it as offFlight leads it, so it goes on from there and not back
// along a band to the middle
func (s *System) flightEnds(w *walker) {
	p, leg := &w.o.Path, &w.o.Leg
	i, c := int(p.Index), w.actual
	board, ok := s.terrain.(stairs)
	if !ok || !board.Stairs() || i >= int(p.Length) || p.Steps[i] != c ||
		order.LevelAt(p, p.Index) != w.on {
		return
	}
	have := w.base.Pos.Center()
	oc, _, _, _, flying := board.OnStair(s.from(have, w.off), w.m.Z.Altitude, w.m.Z.Reach())
	flying = flying && oc == c
	switch {
	// not on a flight already: in a stair hall the next flight's end lies where this one ends,
	// and on a flight the room under takes the feet till a step under the floor over it
	case i+1 < int(p.Length) && p.Steps[i+1] == c && order.LevelAt(p, p.Index+1) != w.on &&
		(!leg.Active || leg.To == c) && !flying:
		end, ok := s.flightEnd(board, c, w.on, order.LevelAt(p, p.Index+1), have)
		m := s.unwrap(have, s.placeOn(c, w.on, geom.Vec{}))
		if !ok || f32.Hypot(have.X-end.X, have.Y-end.Y) >= f32.Hypot(m.X-end.X, m.Y-end.Y) {
			return
		}
		body := max(w.base.Pos.Size.X, w.base.Pos.Size.Y)
		if mid := s.unwrap(have, s.grid.CellCenter(c)); f32.Hypot(have.X-mid.X,
			have.Y-mid.Y) > s.grid.CellSpan()/2-body {
			return
		}
		if leg.Active {
			s.releaseLeg(*leg, w.id)
			s.occupancy.Enter(leg.To, leg.ToOn, w.id, w.domain)
			s.moveTo(w, leg.To)
			*leg = order.Leg{}
		}
	case i > 0 && p.Steps[i-1] == c && order.LevelAt(p, p.Index-1) != w.on &&
		w.on != cell.OnGround && !leg.Active:
		if flying {
			return
		}
		if _, walking := s.leaving(board, w, c, order.LevelAt(p, p.Index-1), have); walking {
			return
		}
	default:
		return
	}
	p.Index++
}

// flightEnd is where a walk from the level from of c comes onto its flight of steps to onto, as
// seen from have; false where no flight of c joins the two
func (s *System) flightEnd(board stairs, c cell.ID, from, onto cell.Level,
	have geom.Vec) (geom.Vec, bool) {
	for k := range uint8(cell.Storeys) {
		st, under, _, _, ok := board.Stair(c, k)
		up := cell.OnDeck + cell.Level(k)
		if !ok || !(from == under && onto == up || from == up && onto == under) {
			continue
		}
		end := st.Line[0]
		if from == up {
			end = st.Line[st.Points-1]
		}
		return s.unwrap(have, s.grid.CellCenter(c)).Add(end), true
	}
	return geom.Vec{}, false
}

// flightWalk is the way w at have is led along the flight of steps of c joining the level it
// stands on to onto: off the flight to its near end where it does not stand on it, else from
// where it stands on along it, and off its far end by as far as the flight is wide and w's body
// long; false where no flight of c joins them or w stands on onto off the flight
func (s *System) flightWalk(w *walker, have geom.Vec, c cell.ID,
	onto cell.Level) ([]geom.Vec, bool) {
	board, ok := s.terrain.(stairs)
	if !ok || !board.Stairs() {
		return nil, false
	}
	feet, reach := w.m.Z.Altitude, w.m.Z.Reach()
	oc, os, along, _, on := board.OnStair(s.from(have, w.off), feet, reach)
	// the flight it stands on first: in a stair hall two touch the level a step leads onto
	for n := range uint8(cell.Storeys) {
		k := n
		if on && oc == c {
			k = (os + n) % cell.Storeys
		}
		st, under, _, _, ok := board.Stair(c, k)
		up := cell.OnDeck + cell.Level(k)
		if !ok || onto != up && onto != under {
			continue
		}
		climbing := onto == up
		from := under
		if !climbing {
			from = up
		}
		standing := on && oc == c && os == k
		if !standing && w.on == onto && onto != cell.OnGround {
			if route, walking := s.offFlight(board, w, have, c, &st, climbing); walking {
				return route, true
			}
		}
		if !standing && w.on != from {
			continue
		}
		return s.alongFlight(w, have, c, &st, climbing, standing, along), true
	}
	return nil, false
}

// alongFlight is the walk of w at have along st, a flight of c, up it or down: from along it
// where standing on it, else from its near end, a place before that end on the line first
// unless w comes up to the end along the line already, and one beside that, clear of the
// flight's side, where w stands beside the flight past that end; past the far end the last
func (s *System) alongFlight(w *walker, have geom.Vec, c cell.ID, st *cell.Stair,
	climbing, standing bool, along float32) []geom.Vec {
	m := s.unwrap(have, s.grid.CellCenter(c))
	n := int(st.Points)
	at := func(i int) geom.Vec {
		if !climbing {
			i = n - 1 - i
		}
		return geom.NewVec(m.X+st.Line[i].X, m.Y+st.Line[i].Y)
	}
	half := max(w.base.Pos.Size.X, w.base.Pos.Size.Y) / 2
	margin := st.Width/2 + half
	first, last := at(0), at(n-1)
	in, out := lengthOne(at(1).Sub(first)), lengthOne(last.Sub(at(n-2)))
	s.route = s.route[:0]
	walked := float32(0)
	if standing {
		walked = along
		if !climbing {
			walked = st.Length() - along
		}
	} else if d := have.Sub(first); d.X*in.X+d.Y*in.Y > 0 ||
		f32.Abs(d.X*in.Y-d.Y*in.X) > max(st.Width/2-half, 0) {
		// onto it square from before its foot unless the body lies within its band already:
		// coming on aslant it clips what fences its sides off
		if clear, ok := s.clearOfWalls(c, have, w); ok {
			s.route = append(s.route, clear)
		}
		before := geom.NewVec(first.X-in.X*margin, first.Y-in.Y*margin)
		if beside := d.X*in.Y - d.Y*in.X; d.X*in.X+d.Y*in.Y > 0 &&
			f32.Abs(beside) > st.Width/2 {
			// round what fences the flight's side off, not across its end
			off := f32.Copysign(2*margin-st.Width/2, beside)
			s.route = append(s.route, geom.NewVec(before.X+in.Y*off, before.Y-in.X*off))
		}
		s.route = append(s.route, before)
	}
	run := float32(0)
	for i := range n {
		if i > 0 {
			d := at(i).Sub(at(i - 1))
			run += f32.Hypot(d.X, d.Y)
		}
		if !standing || run > walked {
			s.route = append(s.route, at(i))
		}
	}
	return append(s.route, geom.NewVec(last.X+out.X*margin, last.Y+out.Y*margin))
}

// clearOfWalls is where w at have in c, a map's walled cell, steps to first where its body
// reaches nearer an edge of c than its walls, so it turns no further by the jambs of the door it
// came in by: as far in, square to that edge; false where it stands clear
func (s *System) clearOfWalls(c cell.ID, have geom.Vec, w *walker) (geom.Vec, bool) {
	board, ok := s.terrain.(stairs)
	var walled interface {
		Walled(c cell.ID) bool
		Rings(c cell.ID, fn func(ring []geom.Vec))
	}
	switch {
	case s.mapped != nil:
		walled = s.mapped
	case s.roomed != nil:
		walled = s.roomed
	}
	if walled == nil || !ok || !walled.Walled(c) {
		return geom.Vec{}, false
	}
	b := board.Built(c)
	walls, size := b.On(w.on).Walls+wallSlack, bodyOf(w.base)
	short, inward := float32(0), geom.Vec{}
	walled.Rings(c, func(ring []geom.Vec) {
		twice := float32(0)
		for i, p := range ring {
			q := ring[(i+1)%len(ring)]
			twice += p.X*q.Y - q.X*p.Y
		}
		for i, a := range ring {
			ab := ring[(i+1)%len(ring)].Sub(a)
			l := f32.Hypot(ab.X, ab.Y)
			if l == 0 {
				continue
			}
			u := geom.NewVec(ab.X/l, ab.Y/l)
			if t := (have.X-a.X)*u.X + (have.Y-a.Y)*u.Y; t < 0 || t > l {
				continue
			}
			n := geom.NewVec(-u.Y, u.X)
			if twice < 0 {
				n = geom.NewVec(-n.X, -n.Y)
			}
			reach := walls + size.across(n)
			off := (have.X-a.X)*n.X + (have.Y-a.Y)*n.Y
			if off >= 0 && reach-off > short {
				short, inward = reach-off, n
			}
		}
	})
	if short <= 0 {
		return geom.Vec{}, false
	}
	return have.Add(geom.NewVec(inward.X*short, inward.Y*short)), true
}

// how much farther off a walled cell's walls than its body reaches a walk onto a flight steps
// first, world units
const wallSlack = 0.05

// lengthOne is v of length 1, none where it has none
func lengthOne(v geom.Vec) geom.Vec {
	l := f32.Hypot(v.X, v.Y)
	if l == 0 {
		return geom.Vec{}
	}
	return geom.NewVec(v.X/l, v.Y/l)
}

// leaving is offFlight of w, come off the flight of steps of c from the level from onto the
// level it stands on
func (s *System) leaving(board stairs, w *walker, c cell.ID, from cell.Level,
	have geom.Vec) ([]geom.Vec, bool) {
	for k := range uint8(cell.Storeys) {
		st, under, _, _, ok := board.Stair(c, k)
		up := cell.OnDeck + cell.Level(k)
		if !ok || !(from == under && w.on == up || from == up && w.on == under) {
			continue
		}
		return s.offFlight(board, w, have, c, &st, w.on == up)
	}
	return nil, false
}

// offFlight is the walk of w at have, off the far end of st, a flight of c it walked up or down,
// before it goes on: aside, past that end by as far as alongFlight leads it and beside it clear
// of what fences the flight's sides, toward the step its route leads on to, else where one
// stands on its level of the cell, its middle unless flights cover that, where that lies to the
// side; and on to that place where the floor is the whole cell's, a room's, whose way on is the
// lattice's by the middle; false once it is walked
func (s *System) offFlight(board stairs, w *walker, have geom.Vec, c cell.ID, st *cell.Stair,
	climbing bool) ([]geom.Vec, bool) {
	m := s.unwrap(have, s.grid.CellCenter(c))
	at := s.unwrap(have, s.placeOn(c, w.on, geom.Vec{}))
	n := int(st.Points)
	end, back := st.Line[n-1], st.Line[n-2]
	if !climbing {
		end, back = st.Line[0], st.Line[1]
	}
	out := lengthOne(end.Sub(back))
	body := max(w.base.Pos.Size.X, w.base.Pos.Size.Y)
	margin := st.Width/2 + body/2
	past := m.Add(end).Add(geom.NewVec(out.X*margin, out.Y*margin))
	b := board.Built(c)
	room := b.On(w.on).Width <= 0
	next := at
	p := &w.o.Path
	if i := int(p.Index) + 1; !room && i < int(p.Length) {
		next = s.unwrap(have, s.grid.CellCenter(p.Steps[i]))
	}
	s.route = s.route[:0]
	if q := have.Sub(m.Add(end)); at != m && q.X*out.X+q.Y*out.Y < margin-body/2 {
		// straight off its end before it turns for where one stands off the flights: turning
		// at once it clips what fences them off where the next one begins
		s.route = append(s.route, past)
	}
	d := next.Sub(past)
	if beside := d.X*out.Y - d.Y*out.X; f32.Abs(beside) > st.Width/2+margin {
		off := f32.Copysign(st.Width/2+body, beside)
		// clear of the flight's side once it stands nearly as far aside
		if q := have.Sub(past); (q.X*out.Y-q.Y*out.X)/off < 1-body/2/f32.Abs(off) {
			s.route = append(s.route, geom.NewVec(past.X+out.Y*off, past.Y-out.X*off))
		}
	}
	if room {
		if len(s.route) == 0 && f32.Hypot(have.X-at.X, have.Y-at.Y) <= body/2 {
			return nil, false
		}
		s.route = append(s.route, at)
	}
	return s.route, len(s.route) > 0
}
