package mosaic

import (
	"container/heap"
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// freePiece is a convex piece of a ground cell no building stands on: its outline turning left,
// the stretches of edge it shares with the cell's other pieces, and the stretches of the cell's
// own outline it lies along, each the way the piece's outline runs
type freePiece struct {
	ring    []geom.Vec
	portals []freePortal
	rims    [][2]geom.Vec
}

// freePortal is the stretch of edge a piece shares with another of its cell's, by that one's
// number, its ends the way the piece's outline runs, and how long it is, metres
type freePortal struct {
	to    int
	ends  [2]geom.Vec
	width float32
}

// How near, metres, two edges lie to run along one another, the least, square metres, a piece
// covers to be one, how far a building's outline is taken out past its walls, so two walls
// touching or overlapping leave no slit between them, and how near the ends of two stretches of
// the free ground's edge lie to meet; a place lies on an edge only as near as rounding: a wall
// taken as lying on another a millimetre off, at a slant of a hundredth, ends ten centimetres
// from where the other crosses it. A corner nearer the line between its neighbours than freeFlat
// is dropped: a step between the fronts of a terrace's houses no walker notices, which left as
// it is leaves a piece as thin as the step along the house.
const (
	freeFlat          = 0.1
	freeOn            = 1e-9
	freeNear          = 0.001
	freeLeast float64 = 0.001
	freeSlack         = 0.02
	freeMeet          = 0.01
)

// freeOf are the convex pieces of a cell's outline no building's outline stands on, the
// buildings' convex rings either way round: the free ground's parts cut into triangles, two
// pieces made one wherever together they are convex, the thinnest first; raw is how many
// triangles there were
func freeOf(outline []geom.Vec, buildings [][]geom.Vec) (pieces []freePiece, raw int,
	err error) {
	o := outline[0]
	cell := freeRing(outline, o)
	if len(cell) < 3 {
		return nil, 0, nil
	}
	parts, broken := freeGround(freeXYs(cell), freeBlocks(buildings, o, cell))
	if broken > 0 {
		return nil, 0, fmt.Errorf("mosaic: %d stretches of the free ground's edge at %v meet none",
			broken, o)
	}
	var rings [][]geom.Vec
	for _, part := range parts {
		tris, ok := freeTriangles(part)
		if !ok {
			return nil, 0, fmt.Errorf("mosaic: a part of the free ground at %v has no ear left", o)
		}
		for _, t := range tris {
			rings = append(rings, []geom.Vec{t[0].vec(), t[1].vec(), t[2].vec()})
		}
	}
	raw = len(rings)
	rings = freeMerged(rings)
	pieces = make([]freePiece, len(rings))
	boxes := make([][2]geom.Vec, len(rings))
	for i, ring := range rings {
		boxes[i][0], boxes[i][1] = bounds(ring)
	}
	back := func(p geom.Vec) geom.Vec { return geom.NewVec(p.X+o.X, p.Y+o.Y) }
	for i, ring := range rings {
		for j := i + 1; j < len(rings); j++ {
			if !freeTouching(boxes[i], boxes[j]) {
				continue
			}
			ends, long := freeShared(ring, rings[j], -1)
			if long <= freeNear {
				continue
			}
			pieces[i].portals = append(pieces[i].portals, freePortal{to: j,
				ends: [2]geom.Vec{back(ends[0]), back(ends[1])}, width: float32(long)})
			pieces[j].portals = append(pieces[j].portals, freePortal{to: i,
				ends: [2]geom.Vec{back(ends[1]), back(ends[0])}, width: float32(long)})
		}
		for k, p := range ring {
			q := ring[(k+1)%len(ring)]
			for m, r := range cell {
				s := cell[(m+1)%len(cell)]
				if a, b, ok := freeAlong(p, q, r, s, 1); ok {
					pieces[i].rims = append(pieces[i].rims, [2]geom.Vec{back(a), back(b)})
				}
			}
		}
		pieces[i].ring = make([]geom.Vec, len(ring))
		for k, p := range ring {
			pieces[i].ring[k] = back(p)
		}
	}
	return pieces, raw, nil
}

// freeXY is a place from a cell's first corner, metres
type freeXY struct{ x, y float64 }

func (a freeXY) sub(b freeXY) freeXY { return freeXY{a.x - b.x, a.y - b.y} }

func (a freeXY) vec() geom.Vec { return geom.NewVec(float32(a.x), float32(a.y)) }

func freeCross(a, b freeXY) float64 { return a.x*b.y - a.y*b.x }

func freeDot(a, b freeXY) float64 { return a.x*b.x + a.y*b.y }

func freeTurn(o, a, b freeXY) float64 { return freeCross(a.sub(o), b.sub(o)) }

func freeXYs(ring []geom.Vec) []freeXY {
	out := make([]freeXY, len(ring))
	for i, p := range ring {
		out[i] = freeXY{float64(p.X), float64(p.Y)}
	}
	return out
}

func freeArea(ring []freeXY) float64 {
	var a float64
	for k, p := range ring {
		a += freeCross(p, ring[(k+1)%len(ring)])
	}
	return a / 2
}

func freeBox(ring []freeXY) [2]freeXY {
	b := [2]freeXY{ring[0], ring[0]}
	for _, p := range ring {
		b[0] = freeXY{min(b[0].x, p.x), min(b[0].y, p.y)}
		b[1] = freeXY{max(b[1].x, p.x), max(b[1].y, p.y)}
	}
	return b
}

func freeBoxesMeet(a, b [2]freeXY) bool {
	return a[1].x+freeNear >= b[0].x && b[1].x+freeNear >= a[0].x &&
		a[1].y+freeNear >= b[0].y && b[1].y+freeNear >= a[0].y
}

// freePart is a part of a cell's free ground in one piece: its outline turning left and its
// holes the other way
type freePart struct {
	outer []freeXY
	holes [][]freeXY
}

// freeBlocks are the outlines of the buildings reaching a cell, from o: each its hull turning
// left taken out by freeSlack
func freeBlocks(buildings [][]geom.Vec, o geom.Vec, cell []geom.Vec) [][]freeXY {
	box := freeBox(freeXYs(cell))
	var out [][]freeXY
	for _, b := range buildings {
		ring := freeRing(b, o)
		if len(ring) < 3 {
			continue
		}
		h := hullOf(ring)
		if len(h) < 3 {
			continue
		}
		g := freeGrown(freeXYs(h), freeSlack)
		if freeBoxesMeet(freeBox(g), box) {
			out = append(out, g)
		}
	}
	return out
}

// freeGrown is a convex ring turning left with each edge moved out by d
func freeGrown(ring []freeXY, d float64) []freeXY {
	n := len(ring)
	out := make([]freeXY, n)
	for i := range ring {
		a, b, c := ring[(i+n-1)%n], ring[i], ring[(i+1)%n]
		u, v := b.sub(a), c.sub(b)
		lu, lv := math.Hypot(u.x, u.y), math.Hypot(v.x, v.y)
		p := freeXY{a.x + u.y/lu*d, a.y - u.x/lu*d}
		q := freeXY{b.x + v.y/lv*d, b.y - v.x/lv*d}
		t := freeCross(q.sub(p), v) / freeCross(u, v)
		out[i] = freeXY{p.x + u.x*t, p.y + u.y*t}
	}
	return out
}

// freeGround are the parts of a cell's ground no building stands on, and how many stretches of
// their edges met no other, joined end to end
func freeGround(cell []freeXY, blocks [][]freeXY) (parts []freePart, broken int) {
	if len(blocks) == 0 {
		return []freePart{{outer: cell}}, 0
	}
	edges := freeEdges(cell, blocks)
	loops, broken := freeChained(edges)
	var outers []freePart
	var holes [][]freeXY
	for _, loop := range loops {
		loop = freeSimplified(loop)
		if len(loop) < 3 {
			continue
		}
		switch a := freeArea(loop); {
		case a >= freeLeast:
			outers = append(outers, freePart{outer: loop})
		case a <= -freeLeast:
			holes = append(holes, loop)
		}
	}
	for _, h := range holes {
		best, least := -1, math.Inf(1)
		for i, o := range outers {
			if a := freeArea(o.outer); a < least && freeInside(o.outer, h[0]) {
				best, least = i, a
			}
		}
		if best < 0 {
			broken++
			continue
		}
		outers[best].holes = append(outers[best].holes, h)
	}
	return outers, broken
}

// freeEdges are the stretches of the free ground's edge, the ground on their left: the edges
// of the cell and of the buildings less the stretches another covers
func freeEdges(cell []freeXY, blocks [][]freeXY) [][2]freeXY {
	all := append([][]freeXY{cell}, blocks...)
	boxes := make([][2]freeXY, len(all))
	for i, ring := range all {
		boxes[i] = freeBox(ring)
	}
	var edges [][2]freeXY
	var ts []float64
	for i, ring := range all {
		for k, p := range ring {
			q := ring[(k+1)%len(ring)]
			d := q.sub(p)
			l := math.Hypot(d.x, d.y)
			if l < freeNear {
				continue
			}
			ts = append(ts[:0], 0, 1)
			on := freeBox([]freeXY{p, q})
			for j, other := range all {
				if j == i || !freeBoxesMeet(on, boxes[j]) {
					continue
				}
				for m, r := range other {
					ts = freeCuts(ts, p, q, r, other[(m+1)%len(other)])
				}
			}
			slices.Sort(ts)
			at := func(t float64) freeXY { return freeXY{p.x + d.x*t, p.y + d.y*t} }
			for c := 1; c < len(ts); c++ {
				t0, t1 := ts[c-1], ts[c]
				if (t1-t0)*l < freeNear || !freeKept(all, boxes, i, d, at((t0+t1)/2)) {
					continue
				}
				a, b := at(t0), at(t1)
				if i > 0 {
					a, b = b, a
				}
				edges = append(edges, [2]freeXY{a, b})
			}
		}
	}
	return edges
}

// freeCuts appends to ts where along the edge from p to q, 0 at p and 1 at q, the edge from r
// to s crosses it or meets it
func freeCuts(ts []float64, p, q, r, s freeXY) []float64 {
	d := q.sub(p)
	l := math.Hypot(d.x, d.y)
	sr, ss := freeCross(d, r.sub(p))/l, freeCross(d, s.sub(p))/l
	along := func(v freeXY) {
		if t := freeDot(v.sub(p), d) / (l * l); t > 0 && t < 1 {
			ts = append(ts, t)
		}
	}
	nearR, nearS := math.Abs(sr) <= freeOn, math.Abs(ss) <= freeOn
	switch {
	case nearR || nearS:
		if nearR {
			along(r)
		}
		if nearS {
			along(s)
		}
	case (sr > 0) != (ss > 0):
		u := sr / (sr - ss)
		along(freeXY{r.x + (s.x-r.x)*u, r.y + (s.y-r.y)*u})
	}
	return ts
}

// freeKept reports whether the free ground's edge runs through a place m of the i-th ring's
// edge running the way d: the cell's where no building stands over it, a building's within the
// cell where no other's does; of two walls one over the other the lower ring's is kept where the
// two stand on one side, neither where they stand either side
func freeKept(all [][]freeXY, boxes [][2]freeXY, i int, d, m freeXY) bool {
	for j, ring := range all {
		if j == i {
			continue
		}
		if !freeBoxesMeet([2]freeXY{m, m}, boxes[j]) {
			if j == 0 {
				return false
			}
			continue
		}
		where, f := freeWhere(ring, m)
		if j == 0 {
			if where <= 0 {
				return false
			}
			continue
		}
		if where > 0 {
			return false
		}
		if where == 0 {
			same := freeDot(d, ring[(f+1)%len(ring)].sub(ring[f])) > 0
			if i == 0 && same || i > 0 && (!same || j < i) {
				return false
			}
		}
	}
	return true
}

// freeWhere tells a place within a ring 1, outside -1 and on its edge 0, with the edge it lies on
func freeWhere(ring []freeXY, m freeXY) (int, int) {
	best, f := math.Inf(1), -1
	for k, a := range ring {
		b := ring[(k+1)%len(ring)]
		d := b.sub(a)
		t := max(0, min(1, freeDot(m.sub(a), d)/freeDot(d, d)))
		if dist := math.Hypot(a.x+d.x*t-m.x, a.y+d.y*t-m.y); dist < best {
			best, f = dist, k
		}
	}
	if best <= freeOn {
		return 0, f
	}
	if freeInside(ring, m) {
		return 1, f
	}
	return -1, f
}

func freeInside(ring []freeXY, p freeXY) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

// freeChained are the stretches of edge joined end to end into rings, at a place where several
// go on the one turning most to the left, and how many came to an end meeting none
func freeChained(edges [][2]freeXY) (loops [][]freeXY, broken int) {
	key := func(p freeXY) [2]int64 {
		return [2]int64{int64(math.Floor(p.x / freeMeet)), int64(math.Floor(p.y / freeMeet))}
	}
	starts := map[[2]int64][]int{}
	for i, e := range edges {
		starts[key(e[0])] = append(starts[key(e[0])], i)
	}
	used := make([]bool, len(edges))
	for first := range edges {
		if used[first] {
			continue
		}
		used[first] = true
		loop := []freeXY{edges[first][0]}
		for cur := first; ; {
			end := edges[cur][1]
			back := edges[cur][0].sub(end)
			next, turn := -1, math.Inf(1)
			k := key(end)
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for _, c := range starts[[2]int64{k[0] + dx, k[1] + dy}] {
						if used[c] && c != first {
							continue
						}
						if s := edges[c][0].sub(end); math.Hypot(s.x, s.y) > freeMeet {
							continue
						}
						dc := edges[c][1].sub(edges[c][0])
						cw := math.Atan2(back.y, back.x) - math.Atan2(dc.y, dc.x)
						for cw <= 0 {
							cw += 2 * math.Pi
						}
						if cw < turn {
							next, turn = c, cw
						}
					}
				}
			}
			if next < 0 {
				broken++
				break
			}
			if next == first {
				loops = append(loops, loop)
				break
			}
			used[next] = true
			loop = append(loop, edges[next][0])
			cur = next
		}
	}
	return loops, broken
}

// freeSimplified is a ring without the corners nearer the one before than freeMeet or nearer
// the line between their neighbours than freeFlat where that crosses none of its others
func freeSimplified(ring []freeXY) []freeXY {
	ring = slices.Clone(ring)
	for changed := true; changed && len(ring) >= 3; {
		changed = false
		for i := 0; i < len(ring) && len(ring) >= 3; i++ {
			n := len(ring)
			a, b, c := ring[(i+n-1)%n], ring[i], ring[(i+1)%n]
			ab, ac := b.sub(a), c.sub(a)
			lac := math.Hypot(ac.x, ac.y)
			if math.Hypot(ab.x, ab.y) < freeMeet ||
				lac >= freeMeet && math.Abs(freeCross(ac, ab))/lac < freeFlat &&
					freeDot(ab, ac) > 0 && freeDot(ab, ac) < lac*lac && !freeSwept(ring, i) {
				ring = slices.Delete(ring, i, i+1)
				i--
				changed = true
			}
		}
	}
	return ring
}

// freeSwept reports whether dropping the i-th corner of a ring would sweep its edge over
// another corner: the ring would cross itself
func freeSwept(ring []freeXY, i int) bool {
	n := len(ring)
	a, b, c := ring[(i+n-1)%n], ring[i], ring[(i+1)%n]
	if freeTurn(a, b, c) < 0 {
		a, c = c, a
	}
	for k, v := range ring {
		if k == i || v == a || v == b || v == c {
			continue
		}
		if freeTurn(a, b, v) >= 0 && freeTurn(b, c, v) >= 0 && freeTurn(c, a, v) >= 0 {
			return true
		}
	}
	return false
}

// freeTriangles are the triangles of a part of the free ground, turning left: its holes joined
// to its outline by a bridge each, then an ear cut off at a time; ok false where what is left
// has no ear
func freeTriangles(part freePart) (tris [][3]freeXY, ok bool) {
	ring := freeBridged(part.outer, part.holes)
	n := len(ring)
	prev, next := make([]int, n), make([]int, n)
	for i := range ring {
		prev[i], next[i] = (i+n-1)%n, (i+1)%n
	}
	var out [][3]freeXY
	cut := func(b int) {
		next[prev[b]], prev[next[b]] = next[b], prev[b]
		n--
	}
	i, stalled := 0, 0
	for n > 3 && stalled <= n {
		a, c := prev[i], next[i]
		pa, pb, pc := ring[a], ring[i], ring[c]
		t := freeTurn(pa, pb, pc)
		if math.Abs(t) < 1e-9 {
			cut(i)
			i, stalled = c, 0
			continue
		}
		if t < 0 {
			i, stalled = c, stalled+1
			continue
		}
		ear := true
		for v := next[c]; v != a; v = next[v] {
			if freeInEar(pa, pb, pc, ring[v], ring[prev[v]], ring[next[v]]) {
				ear = false
				break
			}
		}
		if !ear {
			i, stalled = c, stalled+1
			continue
		}
		out = append(out, [3]freeXY{pa, pb, pc})
		cut(i)
		i, stalled = c, 0
	}
	if n > 3 {
		return out, false
	}
	if t := [3]freeXY{ring[prev[i]], ring[i], ring[next[i]]}; freeTurn(t[0], t[1], t[2]) > 1e-9 {
		out = append(out, t)
	}
	return out, true
}

// freeInEar reports whether a corner of what is left of a ring stops the ear a b c turning
// left: it lies within the ear or on its edge, or, standing where a corner of the ear stands
// (a bridge's two ends), an edge from it to the corner before or after runs into the ear
func freeInEar(a, b, c, v, before, after freeXY) bool {
	within := func(x, y, z freeXY) bool {
		return freeTurn(x, y, before) > 0 && freeTurn(z, x, before) > 0 ||
			freeTurn(x, y, after) > 0 && freeTurn(z, x, after) > 0
	}
	switch v {
	case a:
		return within(a, b, c)
	case b:
		return within(b, c, a)
	case c:
		return within(c, a, b)
	}
	return freeTurn(a, b, v) >= 0 && freeTurn(b, c, v) >= 0 && freeTurn(c, a, v) >= 0
}

// freeBridged is an outline with its holes joined to it, each by a bridge from its corner
// farthest along x to a corner of the outline it sees, those reaching farthest first
func freeBridged(outer []freeXY, holes [][]freeXY) []freeXY {
	ring := slices.Clone(outer)
	far := func(h []freeXY) int {
		m := 0
		for k, p := range h {
			if p.x > h[m].x {
				m = k
			}
		}
		return m
	}
	holes = slices.Clone(holes)
	slices.SortFunc(holes, func(a, b []freeXY) int {
		if x, y := a[far(a)].x, b[far(b)].x; x > y {
			return -1
		} else if x < y {
			return 1
		}
		return 0
	})
	for _, h := range holes {
		mi := far(h)
		m := h[mi]
		hit, best := math.Inf(1), -1
		for k, a := range ring {
			b := ring[(k+1)%len(ring)]
			if (a.y > m.y) == (b.y > m.y) {
				continue
			}
			if x := a.x + (m.y-a.y)*(b.x-a.x)/(b.y-a.y); x >= m.x && x < hit {
				hit, best = x, k
			}
		}
		if best < 0 {
			continue
		}
		if b := (best + 1) % len(ring); ring[b].x > ring[best].x {
			best = b
		}
		i, p := freeXY{hit, m.y}, ring[best]
		angle := func(v freeXY) float64 { return math.Atan2(math.Abs(v.y-m.y), v.x-m.x) }
		least, near := angle(p), math.Hypot(p.x-m.x, p.y-m.y)
		for k, v := range ring {
			if v == p || v.x < m.x {
				continue
			}
			s1, s2, s3 := freeTurn(m, i, v), freeTurn(i, p, v), freeTurn(p, m, v)
			if (s1 < 0 || s2 < 0 || s3 < 0) && (s1 > 0 || s2 > 0 || s3 > 0) {
				continue
			}
			a, d := angle(v), math.Hypot(v.x-m.x, v.y-m.y)
			if a < least || a == least && d < near {
				best, least, near = k, a, d
			}
		}
		// a place a bridge already reaches stands in the ring more than once: the bridge leaves
		// from the one whose corner opens towards the hole
		for k, v := range ring {
			if v != ring[best] {
				continue
			}
			u, w := ring[(k+len(ring)-1)%len(ring)], ring[(k+1)%len(ring)]
			left, right := freeTurn(u, v, m) > 0, freeTurn(v, w, m) > 0
			if freeTurn(u, v, w) >= 0 && left && right || freeTurn(u, v, w) < 0 && (left || right) {
				best = k
				break
			}
		}
		joined := make([]freeXY, 0, len(ring)+len(h)+2)
		joined = append(joined, ring[:best+1]...)
		joined = append(joined, h[mi:]...)
		joined = append(joined, h[:mi+1]...)
		joined = append(joined, ring[best:]...)
		ring = joined
	}
	return ring
}

// freeRing is a ring from o, its repeated corners dropped, turning left
func freeRing(ring []geom.Vec, o geom.Vec) []geom.Vec {
	out := make([]geom.Vec, 0, len(ring))
	for _, p := range ring {
		p = geom.NewVec(p.X-o.X, p.Y-o.Y)
		if len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	if len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	if area2(out) < 0 {
		slices.Reverse(out)
	}
	return out
}

func freeTouching(a, b [2]geom.Vec) bool {
	return a[1].X+freeNear >= b[0].X && b[1].X+freeNear >= a[0].X &&
		a[1].Y+freeNear >= b[0].Y && b[1].Y+freeNear >= a[0].Y
}

// freeAlong is the stretch of the edge from p to q the edge from r to s lies along, running the
// same way where way is 1 and against it where -1
func freeAlong(p, q, r, s geom.Vec, way float64) (a, b geom.Vec, ok bool) {
	dx, dy := float64(q.X-p.X), float64(q.Y-p.Y)
	l := math.Hypot(dx, dy)
	if l <= freeNear {
		return a, b, false
	}
	dx, dy = dx/l, dy/l
	off := func(v geom.Vec) (float64, float64) {
		x, y := float64(v.X-p.X), float64(v.Y-p.Y)
		return x*dx + y*dy, x*dy - y*dx
	}
	tr, nr := off(r)
	ts, ns := off(s)
	if math.Abs(nr) > freeNear || math.Abs(ns) > freeNear || (ts-tr)*way <= 0 {
		return a, b, false
	}
	t0, t1 := max(min(tr, ts), 0), min(max(tr, ts), l)
	if t1-t0 <= freeNear {
		return a, b, false
	}
	at := func(t float64) geom.Vec {
		return geom.NewVec(p.X+float32(dx*t), p.Y+float32(dy*t))
	}
	return at(t0), at(t1), true
}

// freeShared is the stretch of edge two convex rings share, its ends the way a's runs, and how long
// it is all told; way -1 for two rings turning alike
func freeShared(a, b []geom.Vec, way float64) (ends [2]geom.Vec, long float64) {
	var all []geom.Vec
	for k, p := range a {
		q := a[(k+1)%len(a)]
		for m, r := range b {
			if u, v, ok := freeAlong(p, q, r, b[(m+1)%len(b)], way); ok {
				long += dist64(u, v)
				all = append(all, u, v)
			}
		}
	}
	if len(all) == 0 {
		return ends, 0
	}
	ends = [2]geom.Vec{all[0], all[1]}
	for _, u := range all {
		for _, v := range all {
			if dist64(u, v) > dist64(ends[0], ends[1]) {
				ends = [2]geom.Vec{u, v}
			}
		}
	}
	// the way a's outline runs along it: the first found's
	if d := all[1].Sub(all[0]); float64(d.X)*float64(ends[1].X-ends[0].X)+
		float64(d.Y)*float64(ends[1].Y-ends[0].Y) < 0 {
		ends[0], ends[1] = ends[1], ends[0]
	}
	return ends, long
}

// freeMerged makes two convex rings one wherever together they are convex, the thinner of
// the two the thinnest first, then those sharing the longest stretch: a sliver a triangulation
// leaves along a wall goes into the piece beside it before that piece goes into another
func freeMerged(rings [][]geom.Vec) [][]geom.Vec {
	alive := make([]bool, len(rings))
	areas := make([]float64, len(rings))
	across := make([]float64, len(rings))
	boxes := make([][2]geom.Vec, len(rings))
	for i, ring := range rings {
		alive[i], areas[i], across[i] = true, area2(ring), freeAcross(ring)
		boxes[i][0], boxes[i][1] = bounds(ring)
	}
	q := &freeShares{}
	pair := func(i, j int) {
		if _, long := freeShared(rings[i], rings[j], -1); long > freeNear {
			heap.Push(q, freeShare{i, j, min(across[i], across[j]), long})
		}
	}
	near := func(i int) {
		for j := range rings {
			if j != i && alive[j] && freeTouching(boxes[i], boxes[j]) {
				pair(i, j)
			}
		}
	}
	for i := range rings {
		for j := i + 1; j < len(rings); j++ {
			if freeTouching(boxes[i], boxes[j]) {
				pair(i, j)
			}
		}
	}
	for q.Len() > 0 {
		s := heap.Pop(q).(freeShare)
		if !alive[s.i] || !alive[s.j] {
			continue
		}
		h := hullOf(append(slices.Clone(rings[s.i]), rings[s.j]...))
		whole := areas[s.i] + areas[s.j]
		if area2(h)-whole > freeLeast+1e-6*whole {
			continue
		}
		alive[s.i], alive[s.j] = false, false
		k := len(rings)
		rings = append(rings, h)
		alive = append(alive, true)
		areas = append(areas, whole)
		across = append(across, freeAcross(h))
		lo, hi := bounds(h)
		boxes = append(boxes, [2]geom.Vec{lo, hi})
		near(k)
	}
	var out [][]geom.Vec
	for i, ring := range rings {
		if alive[i] {
			out = append(out, ring)
		}
	}
	return out
}

// freeShare is two rings sharing a stretch of edge so long, the thinner so many metres across
type freeShare struct {
	i, j       int
	thin, long float64
}

// freeShares are the pairs of rings to make one, the thinnest on top
type freeShares []freeShare

func (s freeShares) Len() int { return len(s) }

func (s freeShares) Less(i, j int) bool {
	if s[i].thin != s[j].thin {
		return s[i].thin < s[j].thin
	}
	return s[i].long > s[j].long
}

func (s freeShares) Swap(i, j int) { s[i], s[j] = s[j], s[i] }
func (s *freeShares) Push(x any)   { *s = append(*s, x.(freeShare)) }
func (s *freeShares) Pop() any {
	old := *s
	x := old[len(old)-1]
	*s = old[:len(old)-1]
	return x
}

// freeAcross is how wide a convex ring is at its narrowest, metres
func freeAcross(ring []geom.Vec) float64 {
	least := math.Inf(1)
	for k, p := range ring {
		q := ring[(k+1)%len(ring)]
		l := dist64(p, q)
		if l < freeNear {
			continue
		}
		var far float64
		for _, v := range ring {
			far = max(far, math.Abs(float64(q.X-p.X)*float64(v.Y-p.Y)-
				float64(q.Y-p.Y)*float64(v.X-p.X))/l)
		}
		least = min(least, far)
	}
	return least
}

// hullOf is the convex hull of places turning left, no corner on a straight edge
func hullOf(pts []geom.Vec) []geom.Vec {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b geom.Vec) int {
		if a.X != b.X {
			if a.X < b.X {
				return -1
			}
			return 1
		}
		if a.Y < b.Y {
			return -1
		}
		if a.Y > b.Y {
			return 1
		}
		return 0
	})
	ps = slices.Compact(ps)
	if len(ps) < 3 {
		return ps
	}
	turn := func(o, a, b geom.Vec) float64 {
		return float64(a.X-o.X)*float64(b.Y-o.Y) - float64(a.Y-o.Y)*float64(b.X-o.X)
	}
	h := make([]geom.Vec, 0, 2*len(ps))
	for _, p := range ps {
		for len(h) >= 2 && turn(h[len(h)-2], h[len(h)-1], p) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, p)
	}
	for i, t := len(ps)-2, len(h)+1; i >= 0; i-- {
		p := ps[i]
		for len(h) >= t && turn(h[len(h)-2], h[len(h)-1], p) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, p)
	}
	return h[:len(h)-1]
}
