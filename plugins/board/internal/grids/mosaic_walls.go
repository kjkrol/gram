package grids

import (
	"slices"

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
	// wallsMost is how many walls one leg is led round at the most, and wallRounds how many times
	// those in the way of the way round are sought; wallRound how many corners of a wall a way
	// round it goes by at the most
	wallsMost  = 8
	wallRounds = 6
	wallRound  = 12
)

// wall is a block of walled cells as a walk goes round it, those joined by sides they share one
// wall: its outline's corners where it turns, the block on their left, and its hull's corners
// each moved wallClear out of it
type wall struct {
	corners []geom.Vec
	round   []geom.Vec
	box     geom.AABB
}

// wallsOf lists the walls of the walled cells, a block of them sharing sides one, by the squares
// of the index their boxes grown by wallClear meet
func (m *tiling) wallsOf(all []*mapfile.Cell) {
	m.walled = make([]bool, len(all))
	var walled []*mapfile.Cell
	for _, c := range all {
		if c.Walled && len(c.Rings) > 0 && len(c.Rings[0]) >= 3 {
			walled = append(walled, c)
		}
	}
	for _, block := range blocksOf(walled) {
		var rings [][]geom.Vec
		if len(block) > 1 {
			if ring, ok := outlineOf(walled, block); ok {
				rings = append(rings, ring)
			}
		}
		if rings == nil {
			// a block whose outline is told by no one ring is gone round cell by cell
			for _, i := range block {
				rings = append(rings, placesOf(walled[i].Rings[0]))
			}
		}
		for _, ring := range rings {
			if w, ok := wallOf(ring); ok {
				m.walls = append(m.walls, w)
			}
		}
		for _, i := range block {
			m.walled[walled[i].ID] = true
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

func placesOf(ring []mapfile.Corner) []geom.Vec {
	out := make([]geom.Vec, len(ring))
	for i, c := range ring {
		out[i] = c.At
	}
	return out
}

func wallOf(ring []geom.Vec) (wall, bool) {
	var w wall
	n := len(ring)
	twice := float32(0)
	for i, c := range ring {
		a, b := ring[(i+n-1)%n], ring[(i+1)%n]
		twice += c.X*b.Y - b.X*c.Y
		in, out := c.Sub(a), b.Sub(c)
		if f32.Abs(in.X*out.Y-in.Y*out.X) > 1e-3*f32.Hypot(in.X, in.Y)*f32.Hypot(out.X, out.Y) {
			w.corners = append(w.corners, c)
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
	for _, i := range hullOf(w.corners) {
		c := w.corners[i]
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
// lies nearest
func (w *wall) deep(p geom.Vec) (float32, int) {
	near, at := f32.Inf(1), 0
	in := false
	n := len(w.corners)
	for i, a := range w.corners {
		b := w.corners[(i+1)%n]
		if d := offWay(p, a, b); d < near {
			near, at = d, i
		}
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	if !in {
		return -near, at
	}
	return near, at
}

// bars reports whether the way from p to q runs through the wall, or passes a corner of it nearer
// than wallClear where neither end stands by that corner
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
	// a corner the way passes nearer than wallClear bars it, but one an end stands by: a way
	// leaves a place by a wall and comes to one, keeping its clearance from every other corner
	for _, c := range w.corners {
		if offWay(c, p, q) < wallClear-wallSlack && apart(c, p) > wallClear &&
			apart(c, q) > wallClear {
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
// wallSlack between two places it crosses the outline at, where neither end is, one within
// coming in by its door
func (w *wall) cuts(p, q geom.Vec) bool {
	var buf [2 * wallRound]float32
	at := buf[:0]
	d := q.Sub(p)
	n := len(w.corners)
	for i, a := range w.corners {
		e := w.corners[(i+1)%n].Sub(a)
		den := d.X*e.Y - d.Y*e.X
		if den == 0 {
			continue
		}
		t := ((a.X-p.X)*e.Y - (a.Y-p.Y)*e.X) / den
		u := ((a.X-p.X)*d.Y - (a.Y-p.Y)*d.X) / den
		if t > 0 && t < 1 && u >= 0 && u < 1 {
			at = append(at, t)
		}
	}
	if len(at) < 2 {
		return false
	}
	slices.Sort(at)
	for k := 1; k < len(at); k++ {
		t := (at[k-1] + at[k]) / 2
		if in, _ := w.deep(geom.NewVec(p.X+d.X*t, p.Y+d.Y*t)); in > wallSlack {
			return true
		}
	}
	return false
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

// outside is p, or where it lies within a walled cell, wallClear out of the wall's edge it lies
// nearest: a road's cell a building stands over is walked round the building, not into it
func (m *tiling) outside(p geom.Vec) geom.Vec {
	if len(m.walls) == 0 {
		return p
	}
	out := p
	m.wallsBy(p, p, func(i uint32) {
		w := &m.walls[i]
		d, e := w.deep(out)
		if d <= wallSlack {
			return
		}
		o := outOf(w.corners[e], w.corners[(e+1)%len(w.corners)])
		out = geom.NewVec(out.X+o.X*(d+wallClear), out.Y+o.Y*(d+wallClear))
	})
	return out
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
		path [2 + wallsMost*wallRound]geom.Vec
	)
	path[0], path[1] = p, q
	n, legs := 0, 1
	for range wallRounds {
		grew := false
		for k := range legs {
			a, b := path[k], path[k+1]
			m.wallsBy(a, b, func(w uint32) {
				// a corner of the way round another wall lying within this one is no door
				inner := k > 0 && deeper(&m.walls[w], a) || k+1 < legs && deeper(&m.walls[w], b)
				if n < wallsMost && !contains(set[:n], w) && (inner || m.walls[w].bars(a, b)) {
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

// deeper reports whether p lies within the wall deeper than wallSlack
func deeper(w *wall, p geom.Vec) bool {
	d, _ := w.deep(p)
	return d > wallSlack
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
func (m *tiling) shortest(p, q geom.Vec, set []uint32,
	path *[2 + wallsMost*wallRound]geom.Vec) int {
	var (
		at   [2 + wallsMost*wallRound]geom.Vec
		far  [2 + wallsMost*wallRound]float32
		from [2 + wallsMost*wallRound]int8
		done [2 + wallsMost*wallRound]bool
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
	var buf [3 + wallsMost*wallRound]geom.Vec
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
