package traffic

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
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

// walkedOn is the level a walk the grid tells takes c on: a room on a map's walled cell is
// walked as the cell's ground, by its door
func (s *System) walkedOn(c cell.ID, on cell.Level) cell.Level {
	if on != cell.OnGround && s.mapped != nil && s.mapped.Walled(c) {
		return cell.OnGround
	}
	return on
}

// doored reports whether a and b are two cells of a map with a wall between them, either
// walled: a walk from one to the other is by a door
func (s *System) doored(a, b cell.ID) bool {
	return s.mapped != nil && a != b && (s.mapped.Walled(a) || s.mapped.Walled(b))
}

// walledOff reports whether a wall of a map's walled cell lies between a unit at have in at and
// its goal's place end in target
func (s *System) walledOff(at cell.ID, have geom.Vec, target cell.ID, end geom.Vec) bool {
	return s.mapped != nil && (s.doored(at, target) || s.mapped.Barred(have, end))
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
		c := s.place(p.Steps[k], off)
		if p.Steps[k] == target && k == int(p.Length)-1 {
			c = end
		}
		last = s.unwrap(last, c)
		s.route = append(s.route, last)
	}
	return s.route, 0
}

// walkInto is the way a unit at have in at is led on a map's own cells: into each cell of its
// route in turn as the grid tells it, never by a middle, the goal's end the last; first is
// where in it the walk into the next cell ends. It holds as many steps as carry it twice
// reach past that place, maxAhead at the most.
func (s *System) walkInto(have geom.Vec, at cell.ID, p *order.Path, target cell.ID, end geom.Vec,
	reach float32) (route []geom.Vec, first int) {
	s.route = s.route[:0]
	from, c, first, beyond := have, at, -1, float32(0)
	on := cell.OnGround
	if p.Index > 0 && p.Steps[p.Index-1] == at {
		on = order.LevelAt(p, p.Index-1)
	}
	// the walk is rejoined short of where it goes onto another level than the unit's
	level, upto, leaves := on, 0, false
	door := -1 // the sill of the first door the walk crosses: rejoined no further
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
		if i, ok := grid.Way(s.grid, c, next); door < 0 && ok && s.doored(c, next) {
			sill := s.mapped.Leaves(c, from, i)
			if j := slices.Index(s.route[n:], sill); j >= 0 {
				door = n + j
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
		if final || beyond > 2*reach+aheadSlack {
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
	route, passed := rejoin(have, s.route, max(reach, 1), upto)
	return route, max(first-passed, 0)
}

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
	for k := int(p.Index); k < min(int(p.Length), int(p.Index)+maxAhead); k++ {
		level := order.LevelAt(p, uint16(k))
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
