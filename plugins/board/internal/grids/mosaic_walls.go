package grids

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

const (
	// wallClear is how far off a walled cell's walls a walk round it keeps, world units: half the
	// diagonal of a walker a metre wide, whose box does not turn with a wall, and what its turn
	// round a corner cuts
	wallClear = 1
	// wallSlack is how deep within a walled cell's outline a way may run and not be through it
	wallSlack = 0.05
	// wallsMost is how many walled cells one leg is led round at the most, a row of houses wall
	// to wall, and wallRounds how many times those in the way of the way round are sought
	wallsMost  = 8
	wallRounds = 6
)

// wall is a walled cell as a walk goes round it: its outline's corners where it turns, the
// cell on their left, and each moved wallClear out of it
type wall struct {
	corners []geom.Vec
	round   []geom.Vec
	box     geom.AABB
}

// wallsOf lists the walled cells, convex each, by the squares of the index their boxes grown by
// wallClear meet
func (m *tiling) wallsOf(all []*mapfile.Cell) {
	m.walled = make([]bool, len(all))
	for _, c := range all {
		if !c.Walled || len(c.Rings) == 0 {
			continue
		}
		if w, ok := wallOf(c.Rings[0]); ok {
			m.walls = append(m.walls, w)
			m.walled[c.ID] = true
		}
	}
	if len(m.walls) == 0 {
		m.walled = nil
		return
	}
	m.wallAt = make([]uint32, m.cols*m.rows+1)
	each := func(put func(i, w int)) {
		for w := range m.walls {
			x0, y0, x1, y1 := m.squaresOf(m.walls[w].box)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					put(y*m.cols+x, w)
				}
			}
		}
	}
	each(func(i, _ int) { m.wallAt[i+1]++ })
	for i := 1; i < len(m.wallAt); i++ {
		m.wallAt[i] += m.wallAt[i-1]
	}
	m.wallIn = make([]uint32, m.wallAt[len(m.wallAt)-1])
	fill := append([]uint32(nil), m.wallAt[:len(m.wallAt)-1]...)
	each(func(i, w int) {
		m.wallIn[fill[i]] = uint32(w)
		fill[i]++
	})
}

func wallOf(ring []mapfile.Corner) (wall, bool) {
	var w wall
	n := len(ring)
	twice := float32(0)
	for i, c := range ring {
		a, b := ring[(i+n-1)%n].At, ring[(i+1)%n].At
		twice += c.At.X*b.Y - b.X*c.At.Y
		in, out := c.At.Sub(a), b.Sub(c.At)
		if f32.Abs(in.X*out.Y-in.Y*out.X) > 1e-3*f32.Hypot(in.X, in.Y)*f32.Hypot(out.X, out.Y) {
			w.corners = append(w.corners, c.At)
		}
	}
	if len(w.corners) < 3 {
		return wall{}, false
	}
	if twice < 0 {
		for i, j := 0, len(w.corners)-1; i < j; i, j = i+1, j-1 {
			w.corners[i], w.corners[j] = w.corners[j], w.corners[i]
		}
	}
	n = len(w.corners)
	lo, hi := w.corners[0], w.corners[0]
	for i, c := range w.corners {
		out := outOf(w.corners[(i+n-1)%n], c).Add(outOf(c, w.corners[(i+1)%n]))
		r := geom.NewVec(c.X+out.X*wallClear, c.Y+out.Y*wallClear)
		w.round = append(w.round, r)
		lo = geom.NewVec(min(lo.X, r.X), min(lo.Y, r.Y))
		hi = geom.NewVec(max(hi.X, r.X), max(hi.Y, r.Y))
	}
	w.box = geom.NewAABB(lo, hi)
	return w, true
}

// outOf is the way out of a wall across its edge from a to b, the wall on the edge's left
func outOf(a, b geom.Vec) geom.Vec {
	d := b.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 {
		return geom.Vec{}
	}
	return geom.NewVec(d.Y/l, -d.X/l)
}

// deep is how far within the wall's outline p lies, under zero outside it, and the edge it
// lies nearest within
func (w *wall) deep(p geom.Vec) (float32, int) {
	least, at := f32.Inf(1), 0
	n := len(w.corners)
	for i, a := range w.corners {
		out := outOf(a, w.corners[(i+1)%n])
		if d := (a.X-p.X)*out.X + (a.Y-p.Y)*out.Y; d < least {
			least, at = d, i
		}
	}
	return least, at
}

// bars reports whether the way from p to q runs through the wall, or nearer it than wallClear
// and than either of its ends stands: a way from a place by a wall may leave by it
func (w *wall) bars(p, q geom.Vec) bool {
	if w.cuts(p, q) {
		return true
	}
	// an end within comes in by its door
	if in, _ := w.deep(p); in > 0 {
		return false
	}
	if in, _ := w.deep(q); in > 0 {
		return false
	}
	least := min(wallClear, w.off(p), w.off(q)) - wallSlack
	for _, c := range w.corners {
		if offWay(c, p, q) < least {
			return true
		}
	}
	return false
}

// off is how far off the wall p lies, outside it
func (w *wall) off(p geom.Vec) float32 {
	near := f32.Inf(1)
	n := len(w.corners)
	for i, a := range w.corners {
		near = min(near, offWay(p, a, w.corners[(i+1)%n]))
	}
	return near
}

// offWay is how far off the way from a to b the place c lies
func offWay(c, a, b geom.Vec) float32 {
	ab := b.Sub(a)
	t := float32(0)
	if l := ab.X*ab.X + ab.Y*ab.Y; l > 0 {
		t = min(max(((c.X-a.X)*ab.X+(c.Y-a.Y)*ab.Y)/l, 0), 1)
	}
	return apart(c, geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t))
}

// cuts reports whether the way from p to q runs through the wall: within it deeper than
// wallSlack somewhere, and neither end within it, where one comes in by its door
func (w *wall) cuts(p, q geom.Vec) bool {
	t0, t1 := float32(0), float32(1)
	n := len(w.corners)
	for i, a := range w.corners {
		out := outOf(a, w.corners[(i+1)%n])
		dp := (a.X-p.X)*out.X + (a.Y-p.Y)*out.Y - wallSlack
		dq := (a.X-q.X)*out.X + (a.Y-q.Y)*out.Y - wallSlack
		switch {
		case dp <= 0 && dq <= 0:
			return false
		case dp <= 0:
			t0 = max(t0, dp/(dp-dq))
		case dq <= 0:
			t1 = min(t1, dp/(dp-dq))
		}
	}
	return t0 < t1 && t0 > 0 && t1 < 1
}

// wallsBy calls fn with every walled cell whose box the way from p to q may meet, one more
// than once where its box meets several squares
func (m *tiling) wallsBy(p, q geom.Vec, fn func(w uint32)) {
	lo := geom.NewVec(min(p.X, q.X), min(p.Y, q.Y))
	hi := geom.NewVec(max(p.X, q.X), max(p.Y, q.Y))
	x0, y0, x1, y1 := m.squaresOf(geom.NewAABB(lo, hi))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			i := y*m.cols + x
			for _, w := range m.wallIn[m.wallAt[i]:m.wallAt[i+1]] {
				b := m.walls[w].box
				if b.TopLeft.X <= hi.X && b.BottomRight.X >= lo.X && b.TopLeft.Y <= hi.Y &&
					b.BottomRight.Y >= lo.Y {
					fn(w)
				}
			}
		}
	}
}

// round appends to dst the places the way from p to q goes by to pass through no walled cell:
// round each in its way by its corners, the shorter way, and where q lies on one's outline, at
// its door, by the place wallClear before it, so the door is come to squarely
func (m *tiling) round(p, q geom.Vec, dst []geom.Vec) []geom.Vec {
	if len(m.walls) == 0 {
		return dst
	}
	before, at := q, false
	m.wallsBy(q, q, func(i uint32) {
		w := &m.walls[i]
		d, e := w.deep(q)
		if in, _ := w.deep(p); at || f32.Abs(d) > wallSlack || in > wallSlack {
			return
		}
		out := outOf(w.corners[e], w.corners[(e+1)%len(w.corners)])
		before, at = geom.NewVec(q.X+out.X*wallClear, q.Y+out.Y*wallClear), true
	})
	dst = m.skirt(p, before, dst)
	if at && apart(p, before) > wallSlack {
		dst = append(dst, before)
	}
	return dst
}

// skirt appends the places of the shortest way from p to q round the walled cells in it
func (m *tiling) skirt(p, q geom.Vec, dst []geom.Vec) []geom.Vec {
	var (
		set  [wallsMost]uint32
		path [2 + wallsMost*4]geom.Vec
	)
	path[0], path[1] = p, q
	n, legs := 0, 1
	for range wallRounds {
		grew := false
		for k := range legs {
			a, b := path[k], path[k+1]
			m.wallsBy(a, b, func(w uint32) {
				if n < wallsMost && !contains(set[:n], w) && m.walls[w].bars(a, b) {
					set[n] = w
					n++
					grew = true
				}
			})
		}
		if !grew {
			break
		}
		if legs = m.shortest(p, q, set[:n], &path); legs == 0 {
			return dst
		}
	}
	return append(dst, path[1:legs]...)
}

func contains(set []uint32, w uint32) bool {
	for _, s := range set {
		if s == w {
			return true
		}
	}
	return false
}

// shortest lays in path the shortest way from p to q by the rounded corners of the walled
// cells of set that runs through none of them, and says how many legs it has: none where the
// corners lead no way
func (m *tiling) shortest(p, q geom.Vec, set []uint32, path *[2 + wallsMost*4]geom.Vec) int {
	var (
		at   [2 + wallsMost*4]geom.Vec
		far  [2 + wallsMost*4]float32
		from [2 + wallsMost*4]int8
		done [2 + wallsMost*4]bool
	)
	at[0], at[1] = p, q
	n := 2
	for _, s := range set {
		for _, r := range m.walls[s].round {
			within := false
			for _, o := range set {
				d, _ := m.walls[o].deep(r)
				within = within || d > wallSlack
			}
			if !within && n < len(at) {
				at[n] = r
				n++
			}
		}
	}
	for i := range n {
		far[i], from[i] = f32.Inf(1), -1
	}
	far[0] = 0
	for {
		best := -1
		for i := range n {
			if !done[i] && far[i] < f32.Inf(1) && (best < 0 || far[i] < far[best]) {
				best = i
			}
		}
		if best < 0 {
			return 0
		}
		if best == 1 {
			break
		}
		done[best] = true
		for i := range n {
			d := far[best] + apart(at[best], at[i])
			if done[i] || d >= far[i] {
				continue
			}
			barred := false
			for _, s := range set {
				barred = barred || m.walls[s].bars(at[best], at[i])
			}
			if !barred {
				far[i], from[i] = d, int8(best)
			}
		}
	}
	legs := 0
	for i := int8(1); i != 0; i = from[i] {
		legs++
	}
	for i, k := int8(1), legs; ; i, k = from[i], k-1 {
		path[k] = at[i]
		if i == 0 {
			break
		}
	}
	return legs
}

// span is how long the way from p to q is, round the walled cells in it
func (m *tiling) span(p, q geom.Vec) float32 {
	if len(m.walls) == 0 {
		return apart(p, q)
	}
	var buf [3 + wallsMost*4]geom.Vec
	long := float32(0)
	for _, x := range m.round(p, q, buf[:0]) {
		long += apart(p, x)
		p = x
	}
	return long + apart(p, q)
}

func (m *tiling) Walled(c cell.ID) bool { return int(c) < len(m.walled) && m.walled[c] }

func (m *tiling) Barred(p, q geom.Vec) bool {
	if len(m.walls) == 0 {
		return false
	}
	barred := false
	m.wallsBy(p, q, func(w uint32) { barred = barred || m.walls[w].bars(p, q) })
	return barred
}

// door is how the stretch c shares with its i-th neighbour is crossed where either is walled,
// by a door: squarely across its middle, from the place wallClear before it to the one as far
// past it
func (m *tiling) door(c cell.ID, i int) (before, sill, past geom.Vec, ok bool) {
	if m.walled == nil || i < 0 || i >= m.Degree(c) {
		return before, sill, past, false
	}
	n := cell.ID(m.nears[m.near[c]+uint32(i)])
	if !m.walled[c] && !m.walled[n] {
		return before, sill, past, false
	}
	a, b := m.Portal(c, i)
	sill = geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
	on := outOf(a, b)
	// out of c: away from its middle where it is the walled one, into the other's else
	to, sign := m.middles[c], float32(-1)
	if !m.walled[c] {
		to, sign = m.middles[n], 1
	}
	if ((to.X-sill.X)*on.X+(to.Y-sill.Y)*on.Y)*sign < 0 {
		on = geom.NewVec(-on.X, -on.Y)
	}
	before = geom.NewVec(sill.X-on.X*wallClear, sill.Y-on.Y*wallClear)
	past = geom.NewVec(sill.X+on.X*wallClear, sill.Y+on.Y*wallClear)
	return before, sill, past, true
}
