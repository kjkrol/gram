package traffic

import (
	"cmp"
	"slices"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/navigation/internal/bodies"
	"github.com/kjkrol/gram/plugins/world"
)

// Standing gives the rings of what stands for good a body on layers spanning band may meet
// within box, a ring's sides from each A round to its B (collision.Plugin.Standing).
type Standing func(layers world.Layers, band collision.Band, box geom.AABB,
	each func(sides []collide.FieldWall) bool)

const (
	// how many places of a way are led round what stands: those a lookahead reaches
	roundAhead = 3
	// how far off a ring a body's middle keeps, and how far off it is led, in halves of the
	// body: its box does not turn with a side, and a lookahead cuts a corner
	roundTight = 1.2
	roundClear = 2.2
	// a corner is pushed out no further than this many times the sides are
	roundMitre = 2
	// the corners a ring is led round by at the most (collision.OutlineCorners)
	roundCorners = collision.OutlineCorners
)

// rounds are the rings gathered round a way, a walk's scratch: each as it stands, pushed out
// to where a body's middle may not come, and to where it is led
type rounds struct {
	standing Standing
	take     func(sides []collide.FieldWall) bool

	tightBy, clearBy float32
	raw, tight, led  []geom.Vec
	from             []int32
	bent             []geom.Vec
	one              [1]geom.Vec

	// the flights of steps of the rooms the unit led walks on, on its level, led round as what
	// stands: it steps onto one by its ends alone, as its route leads it up or down
	flights banded
	on      cell.Level
	// the cell of the flight it goes up or down next, not led round, where it does
	climb  cell.ID
	climbs bool
	// the room each flight's ring of the scratch lies in, by the ring's number: a way round one
	// goes by no corner off its room, past a wall the flight lies against
	banded map[int]cell.ID
	grid   grid.Grid

	// the rooms hung on a lattice, each house of them led round as what stands but those the
	// unit led stands in; and their scratch, the rooms met bound once
	roomed grid.Roomed
	skip   []int
	met    []cell.ID
	meet   func(c cell.ID)
	seen   []int
	hull   []geom.Vec
	convex []geom.Vec
	sides  []collide.FieldWall
	// the house the unit's walk goes into, led round up to the walk's place gateAt before the
	// way in and nothing of it past that, -1 for none, and whether the unit stands by the way in;
	// the house of the goal's room, which no goal is kept out of, -1 for none
	gate, gateAt int
	fronts       bool
	aim          int
	// round a walk (walked), the rings of the scratch round houses from housed on to housedTo,
	// the house walked into's from gated on to gatedTo, those led round by nothing from off on
	// to offTo; and whether the unit stands on the way to the house's way in (exit)
	walked           bool
	housed, housedTo int
	gated, gatedTo   int
	off, offTo       int
	exited           bool
}

// WithStanding has the units led round what stands for good by its outline.
func (s *System) WithStanding(standing Standing) *System {
	s.rounds.standing = standing
	s.rounds.take = s.rounds.ring
	return s
}

// ring takes a ring's sides into the scratch
func (r *rounds) ring(sides []collide.FieldWall) bool {
	n := len(sides)
	if n > roundCorners {
		// a house of many rooms and leaves, its corners in a line among them too where float32
		// rounds them, is led round by fewer corners holding it all: left out, it was walked into
		r.hull = r.hull[:0]
		for _, w := range sides {
			r.hull = append(r.hull, w.A)
		}
		r.convex = fewer(hullOf(r.convex[:0], r.hull))
		sides = r.sidesOf(r.convex)
		n = len(sides)
	}
	if n < 3 || n > roundCorners {
		return true
	}
	var area float32
	for _, w := range sides {
		area += w.A.X*w.B.Y - w.A.Y*w.B.X
	}
	turn := float32(1)
	if area < 0 {
		turn = -1
	}
	out := func(w collide.FieldWall) geom.Vec {
		dx, dy := w.B.X-w.A.X, w.B.Y-w.A.Y
		l := f32.Hypot(dx, dy)
		if l == 0 {
			return geom.Vec{}
		}
		return geom.NewVec(turn*dy/l, -turn*dx/l)
	}
	r.from = append(r.from, int32(len(r.raw)))
	for k, w := range sides {
		a, b := out(sides[(k+n-1)%n]), out(w)
		m := geom.NewVec(a.X+b.X, a.Y+b.Y)
		if d := 1 + a.X*b.X + a.Y*b.Y; d*roundMitre > 1 {
			m = geom.NewVec(m.X/d, m.Y/d)
		} else if l := f32.Hypot(m.X, m.Y); l > 0 {
			m = geom.NewVec(m.X/l*roundMitre, m.Y/l*roundMitre)
		} else {
			m = b
		}
		r.raw = append(r.raw, w.A)
		r.tight = append(r.tight, geom.NewVec(w.A.X+m.X*r.tightBy, w.A.Y+m.Y*r.tightBy))
		r.led = append(r.led, geom.NewVec(w.A.X+m.X*r.clearBy, w.A.Y+m.Y*r.clearBy))
	}
	return true
}

// gather takes the rings a body m may meet between lo and hi into the scratch and reports
// whether there are any
func (r *rounds) gather(m *bodies.Member, lo, hi geom.Vec) bool {
	box := m.Pos.AABB
	half := max(box.BottomRight.X-box.TopLeft.X, box.BottomRight.Y-box.TopLeft.Y) / 2
	r.tightBy, r.clearBy = half*roundTight, half*roundClear
	r.raw, r.tight, r.led, r.from = r.raw[:0], r.tight[:0], r.led[:0], r.from[:0]
	r.gated, r.gatedTo, r.off, r.offTo, r.housed, r.housedTo = 0, 0, 0, 0, 0, 0
	by := r.clearBy * roundMitre
	// what stands as far off as the box reaches stands on ground as much higher or lower at the
	// most: a way round is chosen the same from wherever on a slope the unit is
	band := collision.BandOf(&m.Z)
	band.Bottom -= max(hi.X-lo.X, hi.Y-lo.Y) + by
	band.Top += max(hi.X-lo.X, hi.Y-lo.Y) + by
	near := geom.NewAABB(geom.NewVec(lo.X-by, lo.Y-by), geom.NewVec(hi.X+by, hi.Y+by))
	if r.standing != nil {
		r.standing(0, band, near, r.take)
	}
	if r.roomed != nil {
		r.houses(near)
	}
	clear(r.banded)
	if r.flights != nil {
		if r.banded == nil {
			r.banded = map[int]cell.ID{}
		}
		r.grid.CellsUnder(near, func(c cell.ID) {
			if r.climbs && c == r.climb {
				return
			}
			r.flights.Bands(c, r.on, func(corners []geom.Vec) {
				r.hull = append(r.hull[:0], corners...)
				r.convex = hullOf(r.convex[:0], r.hull)
				if n := len(r.from); r.ring(r.sidesOf(r.convex)) && len(r.from) > n {
					r.banded[n] = c
				}
			})
		})
	}
	return len(r.from) > 0
}

// banded is where the board tells the bands of the flights of steps of a room's floor
// (board.BoardRead's), by assertion
type banded interface {
	Bands(c cell.ID, l cell.Level, each func(corners []geom.Vec))
}

// houses takes into the scratch the ring round each house of rooms hung whose rooms meet box,
// but those skipped: the hull of its rooms' outlines
func (r *rounds) houses(box geom.AABB) {
	rd := r.roomed
	r.met, r.seen, r.housed = r.met[:0], r.seen[:0], len(r.from)
	rd.CellsUnder(box, r.meet)
	for _, c := range r.met {
		h, _ := rd.House(c)
		if slices.Contains(r.seen, h) || slices.Contains(r.skip, h) {
			continue
		}
		r.seen = append(r.seen, h)
		first := len(r.from)
		r.take(r.sidesOf(r.houseHull(c, h)))
		if r.walked && h == r.gate {
			r.gated, r.gatedTo = first, len(r.from)
		}
	}
	r.housedTo = len(r.from)
}

// meeting has c among the rooms met where it is a room walled round
func (r *rounds) meeting(c cell.ID) {
	if r.roomed.Walled(c) {
		r.met = append(r.met, c)
	}
}

// holds reports whether p lies within the outline of a house of rooms hung, not one skipped,
// that meets the box p is the middle of, reach across
func (r *rounds) holds(p geom.Vec, reach float32) bool {
	rd := r.roomed
	r.met, r.seen = r.met[:0], r.seen[:0]
	rd.CellsUnder(geom.NewAABB(geom.NewVec(p.X-reach/2, p.Y-reach/2),
		geom.NewVec(p.X+reach/2, p.Y+reach/2)), r.meet)
	for _, c := range r.met {
		h, _ := rd.House(c)
		if slices.Contains(r.seen, h) || slices.Contains(r.skip, h) {
			continue
		}
		r.seen = append(r.seen, h)
		if within(p, r.houseHull(c, h)) {
			return true
		}
	}
	return false
}

// houseHull is the outline of the house h the room hung at c is of: round its rooms, its porch
// and, before its door onto the lattice, a leaf as wide as the door swung open out of it
func (r *rounds) houseHull(c cell.ID, h int) []geom.Vec {
	rd := r.roomed
	r.hull = r.hull[:0]
	anchor, _ := rd.Anchor(c)
	for k := 0; ; k++ {
		room, ok := rd.Anchored(anchor, k)
		if !ok {
			break
		}
		if of, _ := rd.House(room); of != h {
			continue
		}
		rd.Rings(room, func(ring []geom.Vec) { r.hull = append(r.hull, ring...) })
		if !rd.Walled(room) {
			continue
		}
		mid := rd.CellCenter(room)
		for i := range rd.Degree(room) {
			if n, ok := rd.Toward(room, i); !ok || rd.Hung(n) {
				continue
			}
			a, b := rd.Portal(room, i)
			out := geom.NewVec(b.Y-a.Y, a.X-b.X)
			if m := geom.NewVec((a.X+b.X)/2-mid.X, (a.Y+b.Y)/2-mid.Y); out.X*m.X+out.Y*m.Y < 0 {
				out = geom.NewVec(-out.X, -out.Y)
			}
			r.hull = append(r.hull, a.Add(out), b.Add(out))
		}
	}
	r.convex = hullOf(r.convex[:0], r.hull)
	return r.convex
}

// sidesOf is the sides of ring round from each corner to the next, in the scratch
func (r *rounds) sidesOf(ring []geom.Vec) []collide.FieldWall {
	r.sides = r.sides[:0]
	for i, a := range ring {
		r.sides = append(r.sides, collide.FieldWall{A: a, B: ring[(i+1)%len(ring)]})
	}
	return r.sides
}

// rounded reports whether ring k is led round: none of the scratch's from off on to offTo is
func (r *rounds) rounded(k int) bool { return k < r.off || k >= r.offTo }

// fewer is the convex ring round cut to roundCorners corners holding it, in place: the side whose
// neighbours, drawn on, meet adding the least is taken out for the corner they meet at
func fewer(round []geom.Vec) []geom.Vec {
	for len(round) > roundCorners {
		n := len(round)
		best, at, least := -1, geom.Vec{}, f32.Inf(1)
		for i := range n {
			a, b, c, d := round[(i+n-1)%n], round[i], round[(i+1)%n], round[(i+2)%n]
			u, w := b.Sub(a), c.Sub(d)
			den := u.X*w.Y - u.Y*w.X
			if den == 0 {
				continue
			}
			// b + t·u = c + s·w, both drawn on past their ends
			e := c.Sub(b)
			t, s := (e.X*w.Y-e.Y*w.X)/den, (e.X*u.Y-e.Y*u.X)/den
			if t < 0 || s < 0 {
				continue
			}
			q := geom.NewVec(b.X+u.X*t, b.Y+u.Y*t)
			if added := f32.Abs((q.X-b.X)*(c.Y-b.Y)-(q.Y-b.Y)*(c.X-b.X)) / 2; added < least {
				best, at, least = i, q, added
			}
		}
		if best < 0 {
			return round
		}
		round[best] = at
		next := (best + 1) % n
		round = append(round[:next], round[next+1:]...)
	}
	return round
}

// hullOf is dst with the convex hull of pts, sorted in place, round counter-clockwise, no corner
// on a straight side
func hullOf(dst, pts []geom.Vec) []geom.Vec {
	if len(pts) < 3 {
		return append(dst, pts...)
	}
	slices.SortFunc(pts, func(a, b geom.Vec) int {
		if a.X != b.X {
			return cmp.Compare(a.X, b.X)
		}
		return cmp.Compare(a.Y, b.Y)
	})
	cross := func(o, a, b geom.Vec) float32 {
		return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X)
	}
	hull := dst
	for _, p := range pts {
		for len(hull) >= 2 && cross(hull[len(hull)-2], hull[len(hull)-1], p) <= 1e-3 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	for i, lower := len(pts)-2, len(hull)+1; i >= 0; i-- {
		p := pts[i]
		for len(hull) >= lower && cross(hull[len(hull)-2], hull[len(hull)-1], p) <= 1e-3 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	return hull[:len(hull)-1]
}

// of is ring k of pts, the corners of every ring gathered
func (r *rounds) of(pts []geom.Vec, k int) []geom.Vec {
	end := len(pts)
	if k+1 < len(r.from) {
		end = int(r.from[k+1])
	}
	return pts[r.from[k]:end]
}

// held is the ring whose tight outline holds p, -1 for none
func (r *rounds) held(p geom.Vec) int {
	for k := range r.from {
		if r.rounded(k) && within(p, r.of(r.tight, k)) {
			return k
		}
	}
	return -1
}

// round is the way have → route led round what stands for good near its first places: a place
// within a ring, but the way's last, is left out, one within its margin alone come to past the
// margin, and a stretch through one goes by the ring's corners, the shorter way round
func (s *System) round(m *bodies.Member, have geom.Vec, route []geom.Vec) []geom.Vec {
	r := &s.rounds
	if r.standing == nil && r.roomed == nil && r.flights == nil || len(route) == 0 {
		return route
	}
	n := min(len(route), roundAhead)
	if r.walked && r.gate >= 0 {
		n = min(len(route), max(n, r.gateAt+1))
	}
	lo, hi := have, have
	for _, p := range route[:n] {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	if !r.gather(m, lo, hi) {
		return route
	}
	// a way whose first places all lie within what stands is led round up to the first beyond
	if k := r.beyond(route, n); k > n {
		for _, p := range route[n:k] {
			lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
			hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
		}
		n = k
		r.gather(m, lo, hi)
	}
	// a way round a ring is chosen knowing all that stands by it, wherever the unit is
	if at, to, met := r.reach(have, route[:n], lo, hi); met {
		r.gather(m, at, to)
	}
	out, from := r.bent[:0], have
	// the place before the way in lying within the house's outline, beside a porch, is come to
	// from where the way through it leaves the outline
	exit, exits := geom.Vec{}, false
	if r.exited = false; r.gated < r.gatedTo && r.gateAt >= 0 && r.gateAt < n {
		exit, exits = r.exit(have, route, r.gateAt)
	}
	if e, k, ok := r.outOf(have); ok {
		// a unit within a house's outline but in none of its rooms, beside a porch, leaves it
		// the nearest way first
		r.off, r.offTo = k, k+1
		out, from = append(r.pass(have, e, out), e), e
	}
	for i, p := range route[:n] {
		// the way into the house walked into from the place before it on is led round
		// nothing of it, and that place is never left out for lying near it
		if r.off, r.offTo = 0, 0; i >= r.gateAt {
			r.off, r.offTo = r.gated, r.gatedTo
		}
		k := -1
		if i < len(route)-1 {
			k = r.held(p)
		}
		if k >= 0 {
			// left out, a walk's place moving in and out of a margin with the unit turned the way
			// round to and fro
			q, ok := r.edge(k, p)
			if !ok || r.held(q) >= 0 {
				continue
			}
			p = q
		}
		if i == r.gateAt {
			r.off, r.offTo = 0, 0
			if exits {
				out, from = append(r.pass(from, exit, out), exit), exit
			}
			if exits || r.exited {
				r.off, r.offTo = r.gated, r.gatedTo
			}
		}
		out = r.pass(from, p, out)
		out = append(out, p)
		from = p
	}
	r.off, r.offTo = 0, 0
	r.bent = append(out, route[n:]...)
	return r.bent
}

// roundWalk is round of the walk walkInto told last: the house it goes into led round up to the
// place before its way in alone
func (s *System) roundWalk(m *bodies.Member, have geom.Vec, route []geom.Vec) []geom.Vec {
	s.rounds.walked = true
	route = s.round(m, have, route)
	s.rounds.walked = false
	return route
}

// exit is where the way from route's place k+1 through its place k, the place before the way
// into the house walked into, leaves the house's led outline, where its tight one holds k and a
// unit at have stands no nearer that way than it is led off an outline (exited)
func (r *rounds) exit(have geom.Vec, route []geom.Vec, k int) (geom.Vec, bool) {
	if r.gatedTo-r.gated != 1 || k+1 >= len(route) || !within(route[k], r.of(r.tight, r.gated)) {
		return geom.Vec{}, false
	}
	p, d := route[k], route[k].Sub(route[k+1])
	if l := f32.Hypot(d.X, d.Y); l > 0 {
		d = geom.NewVec(d.X/l, d.Y/l)
	} else {
		return geom.Vec{}, false
	}
	if q := have.Sub(p); q.X*d.X+q.Y*d.Y >= 0 && f32.Abs(q.X*d.Y-q.Y*d.X) <= r.clearBy {
		r.exited = true
		return geom.Vec{}, false
	}
	led := r.of(r.led, r.gated)
	far := f32.Inf(-1)
	for i, a := range led {
		b := led[(i+1)%len(led)]
		ex, ey := b.X-a.X, b.Y-a.Y
		den := d.X*ey - d.Y*ex
		if den == 0 {
			continue
		}
		t := ((a.X-p.X)*ey - (a.Y-p.Y)*ex) / den
		u := ((a.X-p.X)*d.Y - (a.Y-p.Y)*d.X) / den
		if t > 0 && u >= 0 && u <= 1 {
			far = max(far, t)
		}
	}
	if f32.IsInf(far, -1) {
		return geom.Vec{}, false
	}
	far += roundExit
	return geom.NewVec(p.X+d.X*far, p.Y+d.Y*far), true
}

// how far past a led outline a way leaving it is come to, world units
const roundExit = 0.05

// outOf is the place nearest have past the led outline of the ring of a house that holds have
// within its own, and that ring; false where none does but the house walked into by a unit at
// its way in or on the way to it
func (r *rounds) outOf(have geom.Vec) (geom.Vec, int, bool) {
	for k := r.housed; k < r.housedTo; k++ {
		if (r.fronts || r.exited) && k >= r.gated && k < r.gatedTo ||
			!within(have, r.of(r.raw, k)) {
			continue
		}
		led := r.of(r.led, k)
		best, at := f32.Inf(1), geom.Vec{}
		for i, a := range led {
			ab := led[(i+1)%len(led)].Sub(a)
			l := ab.X*ab.X + ab.Y*ab.Y
			if l == 0 {
				continue
			}
			ah := have.Sub(a)
			t := min(max((ah.X*ab.X+ah.Y*ab.Y)/l, 0), 1)
			q := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
			if d := f32.Hypot(q.X-have.X, q.Y-have.Y); d < best {
				best, at = d, q
			}
		}
		if f32.IsInf(best, 1) || best == 0 {
			return geom.Vec{}, 0, false
		}
		d := at.Sub(have)
		return at.Add(geom.NewVec(d.X/best*roundExit, d.Y/best*roundExit)), k, true
	}
	return geom.Vec{}, 0, false
}

// edge is the place nearest p, which ring k's tight outline holds, just past that outline; false
// where the ring itself holds p, or it is a flight's
func (r *rounds) edge(k int, p geom.Vec) (geom.Vec, bool) {
	if _, flight := r.banded[k]; flight || within(p, r.of(r.raw, k)) {
		return geom.Vec{}, false
	}
	tight := r.of(r.tight, k)
	best, at := f32.Inf(1), geom.Vec{}
	for i, a := range tight {
		ab := tight[(i+1)%len(tight)].Sub(a)
		l := ab.X*ab.X + ab.Y*ab.Y
		if l == 0 {
			continue
		}
		ap := p.Sub(a)
		t := min(max((ap.X*ab.X+ap.Y*ab.Y)/l, 0), 1)
		q := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
		if d := f32.Hypot(q.X-p.X, q.Y-p.Y); d < best {
			best, at = d, q
		}
	}
	if f32.IsInf(best, 1) || best == 0 {
		return geom.Vec{}, false
	}
	d := at.Sub(p)
	return at.Add(geom.NewVec(d.X/best*roundExit, d.Y/best*roundExit)), true
}

// beyond is how many of route's first places hold the first lying within no ring gathered, or
// the place before the way into the house walked into, where all of its first n do not
func (r *rounds) beyond(route []geom.Vec, n int) int {
	for k, p := range route {
		if k >= n-1 && (r.gated < r.gatedTo && k >= r.gateAt || r.held(p) < 0) {
			return k + 1
		}
		if k < n && r.held(p) < 0 {
			return n
		}
	}
	return len(route)
}

// reach is the box from lo to hi grown to hold the led outlines of the rings the way have →
// route runs through, and whether it runs through any
func (r *rounds) reach(have geom.Vec, route []geom.Vec, lo, hi geom.Vec) (at, to geom.Vec,
	met bool) {
	from := have
	for _, p := range route {
		for k := range r.from {
			if !through(from, p, r.of(r.tight, k)) {
				continue
			}
			met = true
			for _, c := range r.of(r.led, k) {
				lo = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y))
				hi = geom.NewVec(max(hi.X, c.X), max(hi.Y, c.Y))
			}
		}
		from = p
	}
	return lo, hi, met
}

// straight is the way from have to want, or as far towards the first place of the way round
// what stands between them
func (s *System) straight(m *bodies.Member, have, want geom.Vec) geom.Vec {
	way := geom.NewVec(want.X-have.X, want.Y-have.Y)
	s.rounds.one[0] = want
	bent := s.round(m, have, s.rounds.one[:])
	if len(bent) < 2 {
		return way
	}
	to := geom.NewVec(bent[0].X-have.X, bent[0].Y-have.Y)
	l := f32.Hypot(to.X, to.Y)
	if l == 0 {
		return way
	}
	dist := f32.Hypot(way.X, way.Y)
	return geom.NewVec(to.X/l*dist, to.Y/l*dist)
}

// ledRound reports whether the way from have straight to end is led round what stands: a
// flight's band between a unit and its goal in a room
func (s *System) ledRound(m *bodies.Member, have, end geom.Vec) bool {
	s.rounds.one[0] = end
	return len(s.round(m, have, s.rounds.one[:])) > 1
}

// clearOf is a goal's place end, or, with what stands for good over it, where a unit at have
// coming straight at it meets the ring it is led round by: nobody arrives within one
func (s *System) clearOf(m *bodies.Member, have, end geom.Vec) geom.Vec {
	r := &s.rounds
	if r.standing == nil {
		return end
	}
	skipped := len(r.skip)
	if r.aim >= 0 {
		r.skip = append(r.skip, r.aim)
	}
	met := r.gather(m, end, end)
	r.skip = r.skip[:skipped]
	if !met {
		return end
	}
	k := r.held(end)
	if k < 0 {
		return end
	}
	led := r.of(r.led, k)
	if within(have, led) {
		return have
	}
	dx, dy := end.X-have.X, end.Y-have.Y
	first := float32(1)
	for i, a := range led {
		b := led[(i+1)%len(led)]
		ex, ey := b.X-a.X, b.Y-a.Y
		d := dx*ey - dy*ex
		if d == 0 {
			continue
		}
		t := ((a.X-have.X)*ey - (a.Y-have.Y)*ex) / d
		u := ((a.X-have.X)*dy - (a.Y-have.Y)*dx) / d
		if t >= 0 && t < first && u >= 0 && u <= 1 {
			first = t
		}
	}
	return geom.NewVec(have.X+dx*first, have.Y+dy*first)
}

// pass appends to dst the corners the stretch from a to b goes by round the rings it runs
// through, a ring after another
func (r *rounds) pass(a, b geom.Vec, dst []geom.Vec) []geom.Vec {
	for range len(r.from) {
		k := r.across(a, b)
		if k < 0 {
			return dst
		}
		n := len(dst)
		dst = r.detour(k, a, b, dst)
		if len(dst) == n {
			return dst
		}
		a = dst[len(dst)-1]
	}
	return dst
}

// across is the ring the stretch from a to b runs through first, -1 for none
func (r *rounds) across(a, b geom.Vec) int {
	first, nearest := -1, f32.Inf(1)
	for k := range r.from {
		if !r.rounded(k) {
			continue
		}
		ring := r.of(r.tight, k)
		if within(a, ring) {
			ring = r.of(r.raw, k)
		}
		if !through(a, b, ring) {
			continue
		}
		mid := r.of(r.raw, k)[0]
		if d := f32.Hypot(mid.X-a.X, mid.Y-a.Y); d < nearest {
			first, nearest = k, d
		}
	}
	return first
}

// detour appends to dst the corners of ring k's led outline on the shortest way from a to b
// that runs through no ring gathered, or through ring k alone where the others leave none, by
// none of its corners within another and out of a through none where there is such a way;
// nothing where there is none
func (r *rounds) detour(k int, a, b geom.Vec, dst []geom.Vec) []geom.Vec {
	if n := len(dst); len(r.from) > 1 {
		if dst = r.way(k, a, b, false, true, dst); len(dst) > n {
			return dst
		}
		// a way by a corner within another ring, or out of a through one, runs into it: two
		// houses nearer each other than a body is wide left a unit pressed between them for good
		if dst = r.way(k, a, b, true, true, dst); len(dst) > n {
			return dst
		}
	}
	return r.way(k, a, b, true, false, dst)
}

// barred reports whether the stretch from u to v runs through a ring gathered, ring k alone
// where alone; an end of the way within a ring's tight outline is left and come to past the
// ring itself
func (r *rounds) barred(k int, u, v geom.Vec, ends, alone bool) bool {
	for j := range r.from {
		if alone && j != k || !r.rounded(j) {
			continue
		}
		ring := r.of(r.tight, j)
		if ends && (within(u, ring) || within(v, ring)) {
			ring = r.of(r.raw, j)
		}
		if through(u, v, ring) {
			return true
		}
	}
	return false
}

func (r *rounds) way(k int, a, b geom.Vec, alone, apart bool, dst []geom.Vec) []geom.Vec {
	led := r.of(r.led, k)
	n := len(led)
	var (
		at   [roundCorners + 2]geom.Vec
		cost [roundCorners + 2]float32
		prev [roundCorners + 2]int8
		done [roundCorners + 2]bool
	)
	at[0] = a
	copy(at[1:], led)
	at[n+1] = b
	for i := range cost[:n+2] {
		cost[i], prev[i] = f32.Inf(1), -1
	}
	// a corner within another ring is no place to go by; one of a flight's past its room's
	// walls is drawn in as far as the room holds it, none where it holds not even the tight one
	for i := 1; i <= n && apart; i++ {
		done[i] = r.held(at[i]) >= 0
	}
	if c, ok := r.banded[k]; ok {
		tight := r.of(r.tight, k)
		for i := 1; i <= n; i++ {
			p, in := r.inRoom(c, tight[i-1], at[i])
			at[i], done[i] = p, done[i] || !in
		}
	}
	cost[0] = 0
	for {
		u := -1
		for i := range n + 2 {
			if !done[i] && cost[i] < f32.Inf(1) && (u < 0 || cost[i] < cost[u]) {
				u = i
			}
		}
		if u < 0 || u == n+1 {
			break
		}
		done[u] = true
		// apart, a way leaves a through no ring: a unit pressed against one went into it
		lone := alone && (u > 0 || !apart)
		for v := 1; v < n+2; v++ {
			if done[v] || r.barred(k, at[u], at[v], u == 0 || v == n+1, lone) {
				continue
			}
			if c := cost[u] + f32.Hypot(at[v].X-at[u].X, at[v].Y-at[u].Y); c < cost[v] {
				cost[v], prev[v] = c, int8(u)
			}
		}
	}
	if prev[n+1] < 0 {
		return dst
	}
	from := len(dst)
	for v := prev[n+1]; v > 0; v = prev[v] {
		dst = append(dst, at[v])
	}
	for i, j := from, len(dst)-1; i < j; i, j = i+1, j-1 {
		dst[i], dst[j] = dst[j], dst[i]
	}
	return dst
}

// inRoom is the place on the way from q, a ring's tight corner, to p, its led one, farthest on
// that lies in c: p where c holds it; false where c holds not q
func (r *rounds) inRoom(c cell.ID, q, p geom.Vec) (geom.Vec, bool) {
	if in, _ := r.grid.CellAt(p); in == c {
		return p, true
	}
	if in, _ := r.grid.CellAt(q); in != c {
		return p, false
	}
	lo, hi := float32(0), float32(1)
	for range roomHalvings {
		t := (lo + hi) / 2
		if in, _ := r.grid.CellAt(geom.NewVec(q.X+(p.X-q.X)*t, q.Y+(p.Y-q.Y)*t)); in == c {
			lo = t
		} else {
			hi = t
		}
	}
	return geom.NewVec(q.X+(p.X-q.X)*lo, q.Y+(p.Y-q.Y)*lo), true
}

// how many times the way from a flight's tight corner to its led one is halved to find how far
// on the room holds it
const roomHalvings = 6

// within reports whether p lies inside ring
func within(p geom.Vec, ring []geom.Vec) bool {
	in := false
	n := len(ring)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// through reports whether the stretch from a to b runs inside ring: across a side of it, or
// with its middle within
func through(a, b geom.Vec, ring []geom.Vec) bool {
	side := func(p, q, r geom.Vec) float32 {
		return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X)
	}
	n := len(ring)
	for i := range n {
		c, d := ring[i], ring[(i+1)%n]
		if side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0 {
			return true
		}
	}
	return within(geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2), ring)
}
