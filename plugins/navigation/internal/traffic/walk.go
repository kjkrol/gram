package traffic

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
)

// walkTo appends to dst the places a walk from from, in c, passes on its way to to, in next, as
// the grid tells it: to alone on a lattice, whose walk is that; within c where next is c,
// straight to to where next is none of c's neighbours
func (s *System) walkTo(c cell.ID, from geom.Vec, next cell.ID, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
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
	return s.grid.Through(c, from, i, to, dst)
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

// ahead is the way a unit at have, its step from from, is led: to want, its waypoint's place,
// then from each step's place to the next's, the goal's end the last; past is where want lies
// in it. On a lattice it runs straight from have, maxAhead places at the most; on a map's own
// cells it is the walk the grid tells from from's middle, joined where it runs nearest have,
// or from have for a step within from, and as many steps' walks as carry it twice reach past
// the place after want, maxAhead at the most.
func (s *System) ahead(have, want geom.Vec, from cell.ID, p *order.Path, waypoint,
	target cell.ID, end, off geom.Vec, reach float32) (route []geom.Vec, past int) {
	switch {
	case s.lattice != nil:
		s.route = append(s.route[:0], want)
	case from == waypoint:
		s.route = s.walkTo(from, have, waypoint, want, s.route[:0])
	default:
		s.walked = append(s.walked[:0], s.unwrap(have, s.place(from, off)))
		s.walked = s.walkTo(from, s.walked[0], waypoint, want, s.walked)
		at, k := onto(have, s.walked)
		s.route = append(append(s.route[:0], at), s.walked[k+1:]...)
	}
	past = len(s.route) - 1
	if waypoint == target && !order.Through(p, waypoint) {
		return s.route, past
	}
	k := int(p.Index)
	if k < int(p.Length) && p.Steps[k] == waypoint {
		k++
	}
	last, step, beyond := want, waypoint, float32(0)
	for steps := 0; k < int(p.Length); k, steps = k+1, steps+1 {
		if s.lattice != nil && len(s.route) >= maxAhead ||
			s.lattice == nil && (steps >= maxAhead || beyond > 2*reach+aheadSlack) {
			break
		}
		c := s.place(p.Steps[k], off)
		if p.Steps[k] == target && k == int(p.Length)-1 {
			c = end
		}
		c = s.unwrap(last, c)
		if s.lattice != nil { // its walk, c alone, appended in place: a call a step cost the tick
			s.route = append(s.route, c)
			last = c
			continue
		}
		n := len(s.route)
		s.route = s.walkTo(step, last, p.Steps[k], c, s.route)
		for j := max(n, past+2); j < len(s.route); j++ {
			d := s.route[j].Sub(s.route[j-1])
			beyond += f32.Hypot(d.X, d.Y)
		}
		last, step = c, p.Steps[k]
	}
	return s.route, past
}

// onto is where a unit at have joins a way: the place of its legs nearest have, the last of
// them where two lie as near, and the leg it lies on
func onto(have geom.Vec, way []geom.Vec) (geom.Vec, int) {
	best, leg, far := way[len(way)-1], len(way)-2, f32.Inf(1)
	for k := 0; k+1 < len(way); k++ {
		a, b := way[k], way[k+1]
		ab := b.Sub(a)
		t := float32(0)
		if l := ab.X*ab.X + ab.Y*ab.Y; l > 0 {
			t = min(max(((have.X-a.X)*ab.X+(have.Y-a.Y)*ab.Y)/l, 0), 1)
		}
		q := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
		if d := f32.Hypot(have.X-q.X, have.Y-q.Y); d <= far {
			best, leg, far = q, k, d
		}
	}
	return best, max(leg, 0)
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

// beside reports whether a unit standing in c, off its route, walks back onto it: on a map's
// own cells, where a walk the grid tells or a turn on it may cross a third cell, whenever c
// lies beside either end of the step it is on; a lattice's board follows it, its route
// planned anew
func (s *System) beside(c, from, to cell.ID) bool {
	if s.lattice != nil {
		return false
	}
	_, by := grid.Way(s.grid, c, from)
	_, ahead := grid.Way(s.grid, c, to)
	return by || ahead
}
