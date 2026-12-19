package traffic

import (
	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
	"github.com/kjkrol/gram/plugins/world"
	"slices"
)

// walkTo appends to dst the places a walk from from, in c, passes on its way to to, in next, as
// the grid tells it: to alone on a lattice, whose walk is that; within c where next is c,
// straight to to where next is none of c's neighbours
func (s *System) walkTo(c cell.ID, from geom.Vec, next cell.ID, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	return s.walkLevels(c, cell.OnGround, from, next, cell.OnGround, to, dst)
}

// walkLevels is walkTo from c's level on into next's level onto, a storey of a map's own cells
// walked along its ways
func (s *System) walkLevels(c cell.ID, on cell.Level, from geom.Vec, next cell.ID,
	onto cell.Level, to geom.Vec, dst []geom.Vec) []geom.Vec {
	if s.lattice != nil {
		return append(dst, to)
	}
	i := -1
	if next != c {
		k, ok := grid.Way(s.grid, c, next)
		if !ok {
			return append(dst, to)
		}
		i = k
	}
	on, onto = s.walkedOn(c, on), s.walkedOn(next, onto)
	switch {
	case s.mapped == nil || on == cell.OnGround && onto == cell.OnGround:
		return s.grid.Through(c, from, i, to, dst)
	case i < 0:
		return s.mapped.StoreyThrough(c, uint8(on), from, to, dst)
	}
	n := len(dst)
	dst = s.mapped.StoreyInto(c, uint8(on), from, i, uint8(onto), dst)
	if len(dst) > n {
		from = dst[len(dst)-1]
	}
	if onto == cell.OnGround {
		return s.grid.Through(next, from, -1, to, dst)
	}
	return s.mapped.StoreyThrough(next, uint8(onto), from, to, dst)
}

// built is what a walk asks the board of what stands on a cell (board.BoardRead's), by assertion
type built interface{ Built(c cell.ID) cell.Built }

// doorwayed is where the board tells a room opens into the room beside it (board.BoardRead's),
// by assertion: a signature changed on one side alone has every doorway walked by its middle
type doorwayed interface {
	Doorway(c cell.ID, l cell.Level, way int) (a, b geom.Vec, ok bool)
}

// toldDoorway is the doorway the board tells the step from c on level on by its i-th link into
// next on onto crosses, from the side of either room: its ends, from c's side; false where
// neither tells one
func (s *System) toldDoorway(c cell.ID, on cell.Level, i int, next cell.ID,
	onto cell.Level) (a, b geom.Vec, ok bool) {
	d, is := s.terrain.(doorwayed)
	if !is {
		return a, b, false
	}
	if a, b, ok = d.Doorway(c, on, i); ok {
		return a, b, true
	}
	if back := s.grid.Back(c, i); back >= 0 {
		if a, b, ok = d.Doorway(next, onto, back); ok {
			return b, a, true
		}
	}
	return a, b, false
}

// doorway is where a walk on a lattice from c on level on into its neighbour next on onto goes
// through the door of a room standing on either, when it crosses one, or from one room standing
// into another of its storey: squarely, from the place before the door clear of its walls by as
// far as the unit at have reaches out, and of a leaf as wide as a door swung open on either
// side, into a room off its walls' inner face where it swings inward, through the middle of the
// doorway the board tells there, else of the edge it opens across, to as far past it; the
// leaf's width, zero of none; false where the step crosses no door or the unit stands that far
// past it
func (s *System) doorway(c cell.ID, on cell.Level, next cell.ID, onto cell.Level,
	have geom.Vec, reach float32) (before, sill, past geom.Vec, wide float32, ok bool) {
	b, isBoard := s.terrain.(built)
	if s.lattice == nil || !isBoard || c == next {
		return before, sill, past, 0, false
	}
	i, ok := grid.Way(s.grid, c, next)
	if !ok || s.lattice.Corner(i) {
		return before, sill, past, 0, false
	}
	from, to := b.Built(c), b.Built(next)
	fa, fb := from.On(on), to.On(onto)
	walls := float32(-1)
	for _, d := range [2]struct {
		room, other cell.Floor
		way         int
	}{{fa, fb, i}, {fb, fa, s.lattice.Opposite(i)}} {
		if d.room.Room() && d.room.Standing && d.room.Width == 0 && d.room.Door.Width > 0 &&
			d.room.Links.Has(d.way) && !(d.other.Room() && d.other.Width == 0) {
			walls, wide = max(walls, d.room.Walls), max(wide, d.room.Door.Width)
		}
	}
	if walls < 0 && on == onto && housed(fa) && housed(fb) && fa.Links.Has(i) &&
		fb.Links.Has(s.lattice.Opposite(i)) {
		walls = max(fa.Walls, fb.Walls)
	}
	if walls < 0 {
		return before, sill, past, 0, false
	}
	m, n := s.unwrap(have, s.grid.CellCenter(c)), s.unwrap(have, s.grid.CellCenter(next))
	u := lengthOne(n.Sub(m))
	sill = geom.NewVec((m.X+n.X)/2, (m.Y+n.Y)/2)
	if a, z, told := s.toldDoorway(c, on, i, next, onto); told {
		a, z = s.unwrap(have, a), s.unwrap(have, z)
		sill = geom.NewVec((a.X+z.X)/2, (a.Y+z.Y)/2)
		if across := lengthOne(geom.NewVec(z.Y-a.Y, a.X-z.X)); across != (geom.Vec{}) {
			if across.X*u.X+across.Y*u.Y < 0 {
				across = geom.NewVec(-across.X, -across.Y)
			}
			u = across
		}
	}
	out, in := walls+reach, walls+reach
	if swung := wide + reach + doorSlack; wide > 0 {
		// a door over steps before it is come to as they lead, square or clear of its leaf
		if (housed(fa) || on == cell.OnGround) && (housed(fb) || onto == cell.OnGround) {
			out, in = max(out, swung), max(in, swung)
		}
		// a leaf swung into a room hangs off its walls' inner face
		if housed(fa) && fa.Inward {
			out = max(out, swung+fa.Walls)
		}
		if housed(fb) && fb.Inward {
			in = max(in, swung+fb.Walls)
		}
		// no further into a room than its middle
		if housed(fa) {
			d := m.Sub(sill)
			out = min(out, max(-(d.X*u.X+d.Y*u.Y), walls+reach))
		}
		if housed(fb) {
			d := n.Sub(sill)
			in = min(in, max(d.X*u.X+d.Y*u.Y, walls+reach))
		}
	}
	if q := have.Sub(sill); q.X*u.X+q.Y*u.Y >= in {
		return before, sill, past, 0, false
	}
	return geom.NewVec(sill.X-u.X*out, sill.Y-u.Y*out), sill,
		geom.NewVec(sill.X+u.X*in, sill.Y+u.Y*in), wide, true
}

// doorOn is the level of c whose room's door leads out by its i-th way, ground for none: the
// level a route left c on, which it keeps of the cell it begins in none
func (s *System) doorOn(c cell.ID, i int) cell.Level {
	b, ok := s.terrain.(built)
	if !ok {
		return cell.OnGround
	}
	bt := b.Built(c)
	for l := cell.OnGround; l < cell.Levels; l++ {
		if f := bt.On(l); housed(f) && f.Door.Width > 0 && f.Links.Has(i) {
			return l
		}
	}
	return cell.OnGround
}

// housed reports whether f is a room standing on its cell whole
func housed(f cell.Floor) bool { return f.Room() && f.Standing && f.Width == 0 }

// throughDoor is the walk route of w at have led squarely through the door of a room its step
// from c into next crosses first, where it crosses one and w stands before it
func (s *System) throughDoor(w *walker, c, next cell.ID, have geom.Vec,
	route []geom.Vec) []geom.Vec {
	on, onto := w.on, cell.OnGround
	if leg := &w.o.Leg; leg.Active {
		on, onto = leg.FromOn, leg.ToOn
	} else if p := &w.o.Path; p.Index < p.Length {
		onto = order.LevelAt(p, p.Index)
	}
	half := max(w.base.Pos.Size.X, w.base.Pos.Size.Y) / 2
	before, sill, past, wide, ok := s.doorway(c, on, next, onto, have, half)
	if !ok {
		return route
	}
	s.sill = s.sill[:0]
	u := past.Sub(before)
	if q := have.Sub(before); q.X*u.X+q.Y*u.Y < 0 {
		s.sill = append(s.sill, before)
	} else if b := sill.Sub(before); wide > 0 && q.X*u.X+q.Y*u.Y < b.X*u.X+b.Y*u.Y {
		// beside the door nearer than before, the unit comes off its wall first, round a leaf
		// swung open there
		if q := have.Sub(sill); f32.Abs(q.X*u.Y-q.Y*u.X)/f32.Hypot(u.X, u.Y) > wide/4 {
			l := f32.Hypot(u.X, u.Y)
			back := (q.X*u.X+q.Y*u.Y)/l + f32.Hypot(b.X, b.Y)
			s.sill = append(s.sill, geom.NewVec(have.X-u.X/l*back, have.Y-u.Y/l*back), before)
		}
	}
	if q := have.Sub(sill); q.X*u.X+q.Y*u.Y < 0 {
		s.sill = append(s.sill, sill)
	}
	s.sill = append(append(s.sill, past), route...)
	return s.sill
}

// walkedOn is the level a walk the grid tells takes c on: a room on a map's walled cell is
// walked as the cell's ground, by its door, and so is any floor of a map's cell but its storeys,
// whose ways the level tells
func (s *System) walkedOn(c cell.ID, on cell.Level) cell.Level {
	if on == cell.OnGround || s.mapped == nil {
		return on
	}
	if _, told := s.mapped.StoreyTop(c, uint8(on)); s.mapped.Walled(c) || !told {
		return cell.OnGround
	}
	return on
}

// doored reports whether a and b are two cells of a map with a wall between them, either
// walled: a walk from one to the other is by a door
func (s *System) doored(a, b cell.ID) bool {
	if a == b {
		return false
	}
	return s.mapped != nil && (s.mapped.Walled(a) || s.mapped.Walled(b)) ||
		s.roomed != nil && (s.roomed.Walled(a) || s.roomed.Walled(b))
}

// walledOff reports whether a wall of a map's walled cell lies between a unit at have in at and
// its goal's place end in target, or either is hung on a lattice: a porch's sides are no way,
// and a unit on its steps going straight at a goal beside them stood pressed against one
func (s *System) walledOff(at cell.ID, have geom.Vec, target cell.ID, end geom.Vec) bool {
	return s.doored(at, target) || s.mapped != nil && s.mapped.Barred(have, end) ||
		s.roomed != nil && at != target && (s.roomed.Hung(at) || s.roomed.Hung(target))
}

// leaves is where a walk from from in c leaves it through the stretch it shares with its i-th
// neighbour, a door's sill: as a map tells it, else the stretch's middle
func (s *System) leaves(c cell.ID, from geom.Vec, i int) geom.Vec {
	if s.mapped != nil {
		return s.mapped.Leaves(c, from, i)
	}
	a, b := s.grid.Portal(c, i)
	return geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
}

// planeFrom is where the last leg of the walk from c's middle, off it by off, to want in next
// begins: a waypoint is passed beyond the plane through it square to that leg, never to the
// straight way between two middles, which a bend crosses long before the place
func (s *System) planeFrom(have geom.Vec, c, next cell.ID, want, off geom.Vec) geom.Vec {
	from := s.unwrap(have, s.place(c, off))
	if s.lattice != nil {
		return from
	}
	s.walked = s.walkTo(c, from, next, want, s.walked[:0])
	if n := len(s.walked); n >= 2 {
		return s.walked[n-2]
	}
	return from
}

// ahead is the way a unit at have is led on a lattice: to want, its waypoint's place, then to
// each step's place, the goal's end the last, maxAhead places at the most; past is where want
// lies in it
func (s *System) ahead(have, want geom.Vec, p *order.Path, waypoint, target cell.ID,
	end, off geom.Vec) (route []geom.Vec, past int) {
	s.route = append(s.route[:0], want)
	if waypoint == target && !order.Through(p, waypoint) {
		return s.route, 0
	}
	k := int(p.Index)
	if k < int(p.Length) && p.Steps[k] == waypoint {
		k++
	}
	last := want
	for ; k < int(p.Length) && len(s.route) < maxAhead; k++ {
		c := s.placeOn(p.Steps[k], order.LevelAt(p, uint16(k)), off)
		if p.Steps[k] == target && k == int(p.Length)-1 {
			c = end
		}
		last = s.unwrap(last, c)
		s.route = append(s.route, last)
	}
	return s.route, 0
}

// walkInto is the way a unit at have in at on the level stood, its box size across, is led on a
// map's own cells: into each cell of its route in turn as the grid tells it, never by a middle,
// squarely through a wall's door, the goal's end the last; first is where in it the walk into
// the next cell ends. It holds as many steps as carry it twice reach past that place, maxAhead
// at the most; out says it has stepped out of the door it came into at by, off off the wall
// before the door it leaves by.
func (s *System) walkInto(have geom.Vec, at cell.ID, stood cell.Level, p *order.Path,
	target cell.ID, end geom.Vec, reach float32, size body, out, off *bool) (route []geom.Vec,
	first int) {
	s.route = s.route[:0]
	from, c, first, beyond := have, at, -1, float32(0)
	on := cell.OnGround
	switch {
	case p.Index > 0 && p.Steps[p.Index-1] == at:
		on = order.LevelAt(p, p.Index-1)
	case p.Index == 0 && at == p.From:
		// the route keeps no level of the cell it begins in: the unit's own where it stands in it
		if in, ok := s.grid.CellAt(have); ok && in == at {
			on = stood
		}
	}
	// come in by a door, the unit steps out of its jambs' way first
	stepsOut := false
	if p.Index > 0 && p.Steps[p.Index-1] == at && !*out {
		prev, was := p.From, cell.OnGround
		if p.Index > 1 {
			prev, was = p.Steps[p.Index-2], order.LevelAt(p, p.Index-2)
		} else if i, ok := grid.Way(s.grid, prev, at); ok {
			was = s.doorOn(prev, i)
		}
		if s.doored(prev, at) {
			// stepped out once its lookahead reaches the place: sought anew from where it stood,
			// the place lay ever as deep, the walk on cut short of it, and drew it round to it
			if q, ok := s.outOfDoor(prev, was, at, on, have, size); ok &&
				f32.Hypot(q.X-have.X, q.Y-have.Y) > reach {
				s.route = append(s.route, q)
				from, stepsOut = q, true
			} else {
				*out = true
			}
		}
	}
	// going out by a door it stands beside, the unit comes off its wall first
	offWall := false
	if len(s.route) == 0 && !*off {
		next, onto := target, on
		if k := int(p.Index); k < int(p.Length) {
			next, onto = p.Steps[k], order.LevelAt(p, uint16(k))
		}
		if next != at && s.doored(at, next) {
			// as the step out of a door: sought anew from where it stood, it came back
			if q, ok := s.offDoor(at, stood, next, onto, have, size); ok &&
				f32.Hypot(q.X-have.X, q.Y-have.Y) > reach {
				s.route, from, offWall = append(s.route, q), q, true
			} else {
				*off = true
			}
		}
	}
	// the walk is rejoined short of where it goes onto another level than the unit's
	level, upto, leaves := on, 0, false
	door := -1 // the sill of the first door the walk crosses: rejoined no further
	// the place before the way into the first house of rooms hung it goes into, and how wide;
	// the place past the way out of the first it leaves
	gate, gateWide, left := -1, float32(0), -1
	s.rounds.gate, s.rounds.fronts = -1, false
	for k, steps := int(p.Index), 0; steps <= maxAhead; steps++ {
		next, onto := target, on
		if k < int(p.Length) {
			next, onto = p.Steps[k], order.LevelAt(p, uint16(k))
		}
		// the goal's cell ends the walk as the route's last step alone: met on the way, its
		// deck over the goal under it, it is walked into
		final := next == target && k+1 >= int(p.Length)
		n := len(s.route)
		if !leaves && onto != level {
			upto, leaves = n-1, true
		}
		switch {
		case final:
			s.route = s.walkLevels(c, on, from, next, onto, end, s.route)
		case next == c:
			k++
			continue
		default:
			if i, ok := grid.Way(s.grid, c, next); ok {
				if s.mapped != nil && (s.walkedOn(c, on) != cell.OnGround ||
					s.walkedOn(next, onto) != cell.OnGround) {
					s.route = s.mapped.StoreyInto(c, uint8(on), from, i, uint8(onto), s.route)
				} else {
					s.route = s.grid.Into(c, from, i, s.route)
				}
			}
			if len(s.route) == n { // off its route's cells: to the next one's middle
				s.route = append(s.route, s.grid.CellCenter(next))
			}
		}
		doors := door
		if i, ok := grid.Way(s.grid, c, next); door < 0 && ok && s.doored(c, next) {
			sill := s.leaves(c, from, i)
			if j := slices.Index(s.route[n:], sill); j >= 0 {
				door = s.squarely(n, n+j, c, on, next, onto, i, size, s.steering(reach))
			}
		}
		if h, in := s.goesIn(c, next); gate < 0 && in && len(s.route) > n &&
			!slices.Contains(s.rounds.skip, h) {
			// before its door squarely, else where the grid's walk into it begins
			s.rounds.gate, gate = h, n
			if door != doors {
				gate = door - 1
			}
			if i, ok := grid.Way(s.grid, c, next); ok {
				a, z := s.grid.Portal(c, i)
				gateWide = f32.Hypot(z.X-a.X, z.Y-a.Y)
			}
		}
		if left < 0 && s.goesOut(c, next) && len(s.route) > n+2 {
			// past its door squarely, else where the grid's walk out of it ends
			left = n + 2
			if door != doors {
				left = door + 1
			}
		}
		if first < 0 {
			first = len(s.route) - 1
		} else {
			for j := max(n, 1); j < len(s.route); j++ {
				d := s.route[j].Sub(s.route[j-1])
				beyond += f32.Hypot(d.X, d.Y)
			}
		}
		// a place within a house of rooms hung is no place to walk to: the walk goes on past it
		if final || beyond > 2*reach+aheadSlack && !s.withinHouse(s.route[len(s.route)-1]) {
			break
		}
		from, c, on, k = s.route[len(s.route)-1], next, onto, k+1
	}
	if !leaves {
		upto = len(s.route)
	}
	upto = max(upto, first)
	if door >= 0 {
		upto = min(upto, door)
	}
	if offWall {
		// rejoined further on, the walk would lead it across the leaf it comes round
		upto = 1
	}
	if stepsOut {
		// the walk on from where it steps to may lead back past the unit, through its house
		upto = 0
	}
	if left >= 0 {
		// rejoined past the way out of a house, the walk on would lead back through it
		upto = min(upto, left)
	}
	if gate >= 0 && gate+1 < len(s.route) {
		// a body reaching into the way in is in front of it
		reach := gateWide + max(size.size.X, size.size.Y)
		switch q, at := byWayIn(have, s.route[gate], s.route[gate+1], reach); at {
		case inFront:
			// the walk goes on along the way in from beside the unit, led round nothing of it
			s.route[gate], s.rounds.gateAt, s.rounds.fronts = q, -1, true
			return s.route[gate:], max(first-gate, 0)
		case besideIt:
			// off the wall first, round a leaf swung open there, then to the place before it
			if gate == 0 {
				s.route = append(s.route[:1], s.route...)
				gate++
			}
			s.route[gate-1], s.rounds.gateAt, s.rounds.fronts = q, 1, true
			return s.route[gate-1:], max(first-gate+1, 0)
		}
		// rejoined past the place before the way in from aside of it or behind the house, the
		// walk would lead the unit at the way in through the house
		upto = min(upto, gate)
	}
	route, passed := rejoin(have, s.route, max(reach, 1), upto)
	s.rounds.gateAt = max(gate-passed, -1)
	return route, max(first-passed, 0)
}

// withinHouse reports whether p lies within the outline of a house of rooms hung on a lattice
// the unit led does not stand in
func (s *System) withinHouse(p geom.Vec) bool {
	return s.roomed != nil && s.rounds.holds(p, s.span)
}

// where a unit stands by a way in, from the place before it to its sill, wide across
const (
	farOff   = iota // no nearer its face than the place before it, or past its sill
	inFront         // nearer, as far aside as the way is wide
	besideIt        // nearer, further aside
)

// byWayIn is where have lies by the way in from before to sill, as wide across as a body in it
// reaches, and the place it is walked on from: where the way runs beside it in front of it, as
// far from its face as before beside it
func byWayIn(have, before, sill geom.Vec, wide float32) (geom.Vec, int) {
	u, d := sill.Sub(before), have.Sub(before)
	l := f32.Hypot(u.X, u.Y)
	if l == 0 {
		return geom.Vec{}, farOff
	}
	u = geom.NewVec(u.X/l, u.Y/l)
	along, aside := d.X*u.X+d.Y*u.Y, f32.Abs(d.X*u.Y-d.Y*u.X)
	switch {
	case along <= 0 || along > l:
		return geom.Vec{}, farOff
	case aside <= wide/2:
		return geom.NewVec(before.X+u.X*along, before.Y+u.Y*along), inFront
	}
	return geom.NewVec(have.X-u.X*along, have.Y-u.Y*along), besideIt
}

// goesOut reports whether a step from c into next goes out of a house of rooms hung on a lattice
// onto it
func (s *System) goesOut(c, next cell.ID) bool {
	return s.roomed != nil && c != next && s.roomed.Hung(c) && !s.roomed.Hung(next)
}

// goesIn reports whether a step from c into next goes from the lattice into a house of rooms
// hung on it, and which
func (s *System) goesIn(c, next cell.ID) (int, bool) {
	if s.roomed == nil || c == next || s.roomed.Hung(c) {
		return -1, false
	}
	return s.roomed.House(next)
}

// squarely leads the walk through the door at the route's place sill, its step from c on into its
// i-th neighbour next on onto, which begins at the route's place from: from as far before it as
// the walls either side are thick and the unit's box, size across, reaches out across them to as
// far past it, the step's places short of that past it left out; through the doorway the board
// tells on the unit's storey where it tells one, the step's places before it left out too, and
// by a place as far again as a unit steering steer ahead cuts a corner, where that lies in c, so
// one coming along the wall turns square to it short of the jamb; the sill's place among the
// route's
func (s *System) squarely(from, sill int, c cell.ID, on cell.Level, next cell.ID,
	onto cell.Level, i int, size body, steer float32) int {
	b, isBoard := s.terrain.(built)
	if !isBoard {
		return sill
	}
	mid, u, nrm, wide, told, ok := s.doorOf(c, on, i, next, onto)
	if !ok {
		return sill
	}
	at, rest := s.route[sill], sill+1
	if told {
		at, sill, rest = mid, from, from
	}
	out, in := s.doorClear(b, c, on, next, onto, at, nrm, size)
	past := geom.NewVec(at.X+nrm.X*in, at.Y+nrm.Y*in)
	before := geom.NewVec(at.X-nrm.X*out, at.Y-nrm.Y*out)
	s.squared = append(s.squared[:0], s.route[rest:]...)
	s.route = s.route[:sill]
	// the step's places before the doorway nearer it than before would lead the walk out and
	// back again
	for len(s.route) > from {
		d := s.route[len(s.route)-1].Sub(at)
		if d.X*nrm.X+d.Y*nrm.Y <= -out || f32.Abs(d.X*u.X+d.Y*u.Y) > wide/2 {
			break
		}
		s.route = s.route[:len(s.route)-1]
	}
	if told {
		far := geom.NewVec(before.X-nrm.X*steer, before.Y-nrm.Y*steer)
		if in, ok := s.grid.CellAt(far); ok && in == c {
			s.route = append(s.route, far)
		}
	}
	s.route = append(s.route, before, at, past)
	door := len(s.route) - 2
	for _, q := range s.squared {
		if d := q.Sub(at); d.X*nrm.X+d.Y*nrm.Y > in {
			s.route = append(s.route, q)
		}
	}
	return door
}

// outOfDoor is where a unit at have, its box size across, come from c on into next on onto by
// the door between them, steps to first, straight out of the door: as far past it as squarely
// leads it; false where it stands as far already or aside of the door
func (s *System) outOfDoor(c cell.ID, on cell.Level, next cell.ID, onto cell.Level,
	have geom.Vec, size body) (geom.Vec, bool) {
	b, isBoard := s.terrain.(built)
	i, ok := grid.Way(s.grid, c, next)
	if !isBoard || !ok {
		return geom.Vec{}, false
	}
	mid, u, nrm, l, _, ok := s.doorOf(c, on, i, next, onto)
	if !ok {
		return geom.Vec{}, false
	}
	out, clear := s.doorClear(b, c, on, next, onto, mid, nrm, size)
	d := have.Sub(mid)
	in, aside := d.X*nrm.X+d.Y*nrm.Y, d.X*u.X+d.Y*u.Y
	if in >= clear || in < -out || f32.Abs(aside) > l/2+clear {
		return geom.Vec{}, false
	}
	return have.Add(geom.NewVec(nrm.X*(clear-in), nrm.Y*(clear-in))), true
}

// offDoor is where a unit at have, its box size across, about to go from c on into next on onto
// by the door between them, steps to first, straight back off the wall: as far before the door
// as squarely leads it, round a leaf swung open beside it; false where it stands as far already,
// past the sill or within the middle half of the doorway
func (s *System) offDoor(c cell.ID, on cell.Level, next cell.ID, onto cell.Level,
	have geom.Vec, size body) (geom.Vec, bool) {
	b, isBoard := s.terrain.(built)
	i, ok := grid.Way(s.grid, c, next)
	if !isBoard || !ok {
		return geom.Vec{}, false
	}
	mid, u, nrm, l, _, ok := s.doorOf(c, on, i, next, onto)
	if !ok {
		return geom.Vec{}, false
	}
	clear, _ := s.doorClear(b, c, on, next, onto, mid, nrm, size)
	d := have.Sub(mid)
	in, aside := d.X*nrm.X+d.Y*nrm.Y, d.X*u.X+d.Y*u.Y
	if in <= -clear || in >= 0 || f32.Abs(aside) <= l/4 {
		return geom.Vec{}, false
	}
	return have.Sub(geom.NewVec(nrm.X*(clear+in), nrm.Y*(clear+in))), true
}

// doorOf is the door from c on level on into its i-th neighbour next on onto: the middle of its
// sill, the way along it and the way square through it into next, how wide it is and whether
// the board tells it as a doorway on those levels, else the stretch the two share; false where
// it has no width
func (s *System) doorOf(c cell.ID, on cell.Level, i int, next cell.ID,
	onto cell.Level) (mid, along, through geom.Vec, wide float32, told, ok bool) {
	a, z, told := s.toldDoorway(c, on, i, next, onto)
	if !told {
		a, z = s.grid.Portal(c, i)
	}
	run := z.Sub(a)
	if wide = f32.Hypot(run.X, run.Y); wide == 0 {
		return mid, along, through, 0, false, false
	}
	mid = geom.NewVec((a.X+z.X)/2, (a.Y+z.Y)/2)
	along = geom.NewVec(run.X/wide, run.Y/wide)
	through = geom.NewVec(along.Y, -along.X)
	q := s.grid.CellCenter(next).Sub(mid)
	if s.walled(c) && !s.walled(next) {
		// out of a room the way away from its middle: the middle of a lattice's cell its door
		// opens onto may lie in its house
		q = mid.Sub(s.grid.CellCenter(c))
	}
	if q.X*through.X+q.Y*through.Y < 0 {
		through = geom.NewVec(-through.X, -through.Y)
	}
	return mid, along, through, wide, told, true
}

// walled reports whether c is a room's cell walled round, a map's or one hung on a lattice
func (s *System) walled(c cell.ID) bool {
	return s.mapped != nil && s.mapped.Walled(c) || s.roomed != nil && s.roomed.Walled(c)
}

// jambClear is how far either side of the door from c on into next on onto a unit's body, size,
// stands clear of its jambs, the way through it through
func jambClear(b built, c cell.ID, on cell.Level, next cell.ID, onto cell.Level,
	through geom.Vec, size body) float32 {
	from, into := b.Built(c), b.Built(next)
	walls := max(from.On(on).Walls, into.On(onto).Walls)
	return walls + size.across(through) + doorSlack
}

// body is a unit's box as it meets a wall, the circle inscribed in it where round
type body struct {
	size  geom.Vec
	round bool
}

func bodyOf(b *world.Base) body {
	return body{size: b.Pos.Size, round: b.Caps&aabbworld.Round != 0}
}

// across is how far the body reaches from its middle along u, a unit vector: a box does not turn
// with a wall, a circle reaches as far any way
func (b body) across(u geom.Vec) float32 {
	if b.round {
		return min(b.size.X, b.size.Y) / 2
	}
	return (b.size.X*f32.Abs(u.X) + b.size.Y*f32.Abs(u.Y)) / 2
}

// doorClear is how far before and past the door from c on into next on onto, its sill's middle
// mid and the way through it through, a unit's box, size across, is led squarely: clear of its
// jambs, and of a leaf as wide as a house's door swung open on either side, into a room off its
// walls' inner face where it swings inward, no further into a room than its middle
func (s *System) doorClear(b built, c cell.ID, on cell.Level, next cell.ID, onto cell.Level,
	mid, through geom.Vec, size body) (before, past float32) {
	clear := jambClear(b, c, on, next, onto, through, size)
	from, into := b.Built(c), b.Built(next)
	fa, fb := from.On(on), into.On(onto)
	wide := max(leaf(fa, fb), leaf(fb, fa))
	if wide == 0 {
		return clear, clear
	}
	reach := wide + size.across(through) + doorSlack
	before, past = clear, clear
	// a door over steps before it is come to as they lead, square or clear of its leaf
	if (housed(fa) || on == cell.OnGround) && (housed(fb) || onto == cell.OnGround) {
		before, past = max(clear, reach), max(clear, reach)
	}
	// a leaf swung into a room hangs off its walls' inner face
	if housed(fa) && fa.Inward {
		before = max(before, reach+fa.Walls)
	}
	if housed(fb) && fb.Inward {
		past = max(past, reach+fb.Walls)
	}
	if housed(fa) {
		d := s.grid.CellCenter(c).Sub(mid)
		before = min(before, max(-(d.X*through.X+d.Y*through.Y), clear))
	}
	if housed(fb) {
		d := s.grid.CellCenter(next).Sub(mid)
		past = min(past, max(d.X*through.X+d.Y*through.Y, clear))
	}
	return before, past
}

// leaf is how wide the leaf in the door out of room into other is: a house's room whose door
// leads out of it, other no room of its own; zero of none
func leaf(room, other cell.Floor) float32 {
	if !housed(room) || housed(other) {
		return 0
	}
	return room.Door.Width
}

// how much farther past a door's jambs than a unit's box reaches its walk leads it squarely,
// world units
const doorSlack = 0.05

// rejoin is route from the place of it nearest have on, and how many of its places that
// passes: a walk the grid tells begins on a line by the unit, which the unit may stand past,
// and is looked along no further than near past that place nor past its place upto, where it
// goes onto another level: a bridge's deck further on may pass nearer than the way to its head
func rejoin(have geom.Vec, route []geom.Vec, near float32, upto int) ([]geom.Vec, int) {
	if len(route) < 2 {
		return route, 0
	}
	d := route[0].Sub(have)
	best := f32.Hypot(d.X, d.Y)
	limit, along, at, q := best+near, float32(0), -1, geom.Vec{}
	for k := 0; k+1 < len(route) && k < upto && along <= limit; k++ {
		a, ab := route[k], route[k+1].Sub(route[k])
		l := f32.Hypot(ab.X, ab.Y)
		if l == 0 {
			continue
		}
		ah := have.Sub(a)
		t := min(max((ah.X*ab.X+ah.Y*ab.Y)/(l*l), 0), 1)
		p := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
		if e := f32.Hypot(have.X-p.X, have.Y-p.Y); e < best {
			best, at, q = e, k, p
		}
		along += l
	}
	if at < 0 {
		return route, 0
	}
	route[at] = q
	return route[at:], at
}

// walkFrom is the cell w's walk on begins in: its step's, which a unit beside the step, in a
// third cell its walk or turn crossed, walks back onto, else the one it stands in
func (s *System) walkFrom(w *walker) cell.ID {
	if p := &w.o.Path; p.Length > 0 {
		return order.At(p)
	}
	return w.actual
}

// catchUp moves w's route on past the cells of it w has walked into, on a map's own cells,
// letting the step in flight go: a waypoint is passed as the unit enters its cell on its level,
// a cell cut through on the way with it; the ground under a bridge is not its deck, but at a
// head as high as the ground the route takes the unit onto the storey its feet stand on
func (s *System) catchUp(w *walker) {
	p, leg := &w.o.Path, &w.o.Leg
	// a step to another level of the cell held is passed off its flight of steps alone: on one
	// the room under takes the feet till a step under the floor over it, and in a stair hall the
	// next flight down begins where this one ends
	flying := false
	if board, ok := s.terrain.(stairs); ok && board.Stairs() {
		c, _, _, _, on := board.OnStair(s.from(w.base.Pos.Center(), w.off), w.m.Z.Altitude,
			w.m.Z.Reach())
		flying = on && c == w.at.Cell
	}
	for k := int(p.Index); k < min(int(p.Length), int(p.Index)+maxAhead); k++ {
		level := order.LevelAt(p, uint16(k))
		if flying && p.Steps[k] == w.at.Cell {
			continue
		}
		switch {
		case p.Steps[k] == w.actual && level == w.on:
		case p.Steps[k] == w.stoodAt && level == w.stood:
			if !leg.Active && w.actual == w.at.Cell {
				s.occupancy.Leave(w.at.Cell, w.id)
				s.occupancy.Enter(w.stoodAt, w.stood, w.id, w.domain)
			}
			w.actual, w.on = w.stoodAt, w.stood
		default:
			continue
		}
		switch {
		case leg.Active:
			s.releaseLeg(*leg, w.id)
			*leg = order.Leg{}
			s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
		case w.actual != w.at.Cell:
			s.occupancy.Leave(w.at.Cell, w.id)
			s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
		}
		s.moveTo(w, w.actual)
		p.Index = uint16(k + 1)
		return
	}
}

// onRoute reports whether w stands in a cell of its route ahead, on a map's own cells: one it
// walks into or cuts through is passed as it does
func (s *System) onRoute(w *walker) bool {
	p := &w.o.Path
	if s.lattice != nil {
		return false
	}
	for k := int(p.Index); k < min(int(p.Length), int(p.Index)+maxAhead); k++ {
		if p.Steps[k] == w.actual {
			return true
		}
	}
	return false
}

// walkedTo is a place as far from have as the walk along route to want is long, the headway a
// stall is told by: the place a walk on a map's own cells leads into its next cell moves with
// the unit
func (s *System) walkedTo(have geom.Vec, route []geom.Vec, want geom.Vec) geom.Vec {
	length, at := float32(0), have
	for _, p := range route {
		length += f32.Hypot(p.X-at.X, p.Y-at.Y)
		if at = p; p == want {
			break
		}
	}
	return geom.NewVec(have.X+length, have.Y)
}

// how far past twice its reach a walk is looked along, world units
const aheadSlack = 1

// wayOf is the way a unit at have is led along route: towards the place reach along it, a
// metre at the least, of length 1
func wayOf(have geom.Vec, route []geom.Vec, reach float32) geom.Vec {
	d := lookahead(have, route, max(reach, 1)).Sub(have)
	if l := f32.Hypot(d.X, d.Y); l > 0 {
		return geom.NewVec(d.X/l, d.Y/l)
	}
	return geom.Vec{}
}

// wayAlong is the way the walk from have, in at, to want, in next, leads a unit reach ahead
func (s *System) wayAlong(have geom.Vec, at, next cell.ID, want geom.Vec, reach float32) geom.Vec {
	s.walked = s.walkTo(at, have, next, want, s.walked[:0])
	return wayOf(have, s.walked, reach)
}

// heading is the way a unit steers to its goal: straight on a lattice, along its walk, way,
// as far off as the goal on a map's own cells
func (s *System) heading(straight, way geom.Vec) geom.Vec {
	if s.lattice != nil || way == (geom.Vec{}) {
		return straight
	}
	l := f32.Hypot(straight.X, straight.Y)
	return geom.NewVec(way.X*l, way.Y*l)
}

// beside reports whether a unit standing at have in c, off its route, walks back onto it: on a
// map's own cells, where a walk the grid tells or a turn on it may cross a third cell, whenever
// c lies beside either end of the step it is on, or over the cell the step crosses, a road's
// over the ground's; a lattice's board follows it, its route planned anew
func (s *System) beside(c cell.ID, have geom.Vec, from, to cell.ID) bool {
	if s.lattice != nil {
		return false
	}
	_, by := grid.Way(s.grid, c, from)
	_, ahead := grid.Way(s.grid, c, to)
	if by || ahead || s.mapped == nil || !s.mapped.Overlaid() || s.mapped.Walled(from) {
		return by || ahead
	}
	over := false
	s.grid.CellsUnder(geom.NewAABB(have, have), func(under cell.ID) {
		over = over || under == from
	})
	return over
}

// steering is how far along its walk a unit is aimed at the reach its turn gives: at least a
// metre on a map's own cells, whose walk begins at the place of a line under the unit, which a
// unit standing still would be aimed at for good
func (s *System) steering(reach float32) float32 {
	if s.lattice != nil {
		return reach
	}
	return max(reach, 1)
}
