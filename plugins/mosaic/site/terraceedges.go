package site

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

func boxesMeet(a, b [2]xy) bool {
	return a[0].x <= b[1].x && b[0].x <= a[1].x && a[0].y <= b[1].y && b[0].y <= a[1].y
}

func boxOf(r []xy) (lo, hi xy) {
	lo, hi = r[0], r[0]
	for _, p := range r[1:] {
		lo, hi = xy{min(lo.x, p.x), min(lo.y, p.y)}, xy{max(hi.x, p.x), max(hi.y, p.y)}
	}
	return lo, hi
}

// tGrid is an index of items by their boxes, squares of a side over an area
type tGrid struct {
	lo         xy
	side       float64
	cols, rows int
	start, ids []int32
}

func newTGrid(lo, hi xy, side float64, n int, box func(int) (xy, xy)) *tGrid {
	g := &tGrid{lo: lo, side: side}
	g.cols = max(int((hi.x-lo.x)/side)+1, 1)
	g.rows = max(int((hi.y-lo.y)/side)+1, 1)
	count := make([]int32, g.cols*g.rows+1)
	span := func(i int) (int, int, int, int) {
		a, b := box(i)
		c0, r0 := g.cell(a)
		c1, r1 := g.cell(b)
		return c0, r0, c1, r1
	}
	for i := range n {
		c0, r0, c1, r1 := span(i)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				count[r*g.cols+c+1]++
			}
		}
	}
	for k := 1; k < len(count); k++ {
		count[k] += count[k-1]
	}
	g.start = slices.Clone(count)
	g.ids = make([]int32, count[len(count)-1])
	for i := range n {
		c0, r0, c1, r1 := span(i)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				k := r*g.cols + c
				g.ids[count[k]] = int32(i)
				count[k]++
			}
		}
	}
	return g
}

func (g *tGrid) cell(p xy) (int, int) {
	c := min(max(int((p.x-g.lo.x)/g.side), 0), g.cols-1)
	r := min(max(int((p.y-g.lo.y)/g.side), 0), g.rows-1)
	return c, r
}

func (g *tGrid) bucket(c, r int) []int32 {
	k := r*g.cols + c
	return g.ids[g.start[k]:g.start[k+1]]
}

// each calls fn for the items of every square a box touches, an item as often as its squares
func (g *tGrid) each(lo, hi xy, fn func(int32)) {
	c0, r0 := g.cell(lo)
	c1, r1 := g.cell(hi)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			for _, i := range g.bucket(c, r) {
				fn(i)
			}
		}
	}
}

// labelAt is what a place belongs to among the pieces
func labelAt(pieces []tPiece, gr *tGrid, q xy) int32 {
	best, kind := labelOpen, int8(4)
	c, r := gr.cell(q)
	for _, i := range gr.bucket(c, r) {
		p := &pieces[i]
		if p.kind < kind && p.holds(q) {
			best, kind = p.label, p.kind
		}
	}
	return best
}

// tSeg is a stretch of the edge between what lies on its left and what on its right
type tSeg struct {
	a, b xy
	l, r int32
}

// boundaryOf are the stretches of the pieces' edges where what lies either side differs, each
// once, their ends snapped together
func boundaryOf(pieces []tPiece, lo, hi xy) []tSeg {
	type edge struct {
		a, b xy
		box  [2]xy
	}
	var edges []edge
	for _, p := range pieces {
		for k, a := range p.ring {
			b := p.ring[(k+1)%len(p.ring)]
			if b.sub(a).len() > 1e-9 {
				lo, hi := boxOf([]xy{a, b})
				edges = append(edges, edge{a, b, [2]xy{lo, hi}})
			}
		}
	}
	at := newTGrid(lo, hi, 4, len(pieces), func(i int) (xy, xy) {
		return pieces[i].lo, pieces[i].hi
	})
	eg := newTGrid(lo, hi, 4, len(edges), func(i int) (xy, xy) {
		return edges[i].box[0], edges[i].box[1]
	})
	// a corner as near an edge as a world number's rounding, which a float32 at a few
	// kilometres is, lies on it
	const on, touch = 1e-7, 2 * terraceProbe
	type cut struct {
		t float64
		p xy
	}
	// each edge's stretches between the places others cross or touch it, where what lies on
	// its left differs from what lies on its right
	found := make([][]tSeg, len(edges))
	workers := runtime.GOMAXPROCS(0)
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			stamp := make([]int32, len(edges))
			for i := range stamp {
				stamp[i] = -1
			}
			var cuts []cut
			for {
				from := int(next.Add(256)) - 256
				if from >= len(edges) {
					return
				}
				for i := from; i < min(from+256, len(edges)); i++ {
					e := edges[i]
					d := e.b.sub(e.a)
					l2 := d.dot(d)
					cuts = append(cuts[:0], cut{0, e.a}, cut{1, e.b})
					grown := [2]xy{e.box[0].sub(xy{on, on}), e.box[1].add(xy{on, on})}
					eg.each(e.box[0], e.box[1], func(j32 int32) {
						j := int(j32)
						if j == i || stamp[j] == int32(i) || !boxesMeet(grown, edges[j].box) {
							return
						}
						stamp[j] = int32(i)
						f := edges[j]
						for _, v := range [2]xy{f.a, f.b} {
							t := v.sub(e.a).dot(d) / l2
							c := d.cross(v.sub(e.a))
							if t > on && t < 1-on && c*c < touch*touch*l2 {
								cuts = append(cuts, cut{t, e.a.add(d.mul(t))})
							}
						}
						// the place two edges cross worked out alike from either
						p, q := e, f
						if j < i {
							p, q = f, e
						}
						pd, qd := p.b.sub(p.a), q.b.sub(q.a)
						den := pd.cross(qd)
						if den*den < 1e-24*pd.dot(pd)*qd.dot(qd) {
							return
						}
						s := q.a.sub(p.a).cross(qd) / den
						u := q.a.sub(p.a).cross(pd) / den
						if s <= 0 || s >= 1 || u <= 0 || u >= 1 {
							return
						}
						x := p.a.add(pd.mul(s))
						if t := x.sub(e.a).dot(d) / l2; t > on && t < 1-on {
							cuts = append(cuts, cut{t, x})
						}
					})
					slices.SortFunc(cuts, func(a, b cut) int { return cmp.Compare(a.t, b.t) })
					for k := 1; k < len(cuts); k++ {
						a, b := cuts[k-1].p, cuts[k].p
						ab := b.sub(a)
						if ab.dot(ab) < 1e-12 {
							continue
						}
						m, n := a.add(ab.mul(0.5)), ab.unit().left().mul(terraceProbe)
						l, r := labelAt(pieces, at, m.add(n)), labelAt(pieces, at, m.sub(n))
						if l != r {
							found[i] = append(found[i], tSeg{a, b, l, r})
						}
					}
				}
			}
		})
	}
	wg.Wait()
	// corners within a millimetre of one another, however many in a row, made one: the first
	// of them in the order found
	var points []xy
	index := map[xy]int{}
	for _, list := range found {
		for _, sg := range list {
			for _, p := range [2]xy{sg.a, sg.b} {
				if _, ok := index[p]; !ok {
					index[p] = len(points)
					points = append(points, p)
				}
			}
		}
	}
	parent := make([]int, len(points))
	for i := range parent {
		parent[i] = i
	}
	var root func(int) int
	root = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	cells := map[[2]int64][]int{}
	key := func(p xy) [2]int64 {
		return [2]int64{int64(math.Floor(p.x * 1000)), int64(math.Floor(p.y * 1000))}
	}
	for i, p := range points {
		k := key(p)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, j := range cells[[2]int64{k[0] + dx, k[1] + dy}] {
					if d := points[j].sub(p); d.dot(d) < 1e-6 {
						if a, b := root(i), root(j); a != b {
							parent[max(a, b)] = min(a, b)
						}
					}
				}
			}
		}
		cells[k] = append(cells[k], i)
	}
	snapped := func(p xy) xy { return points[root(index[p])] }
	var corners []xy
	for i := range points {
		if root(i) == i {
			corners = append(corners, points[i])
		}
	}
	var raw []tSeg
	for _, list := range found {
		for _, sg := range list {
			if a, b := snapped(sg.a), snapped(sg.b); a != b {
				raw = append(raw, tSeg{a, b, sg.l, sg.r})
			}
		}
	}
	// a stretch shorter than terraceShort drawn into one corner: the edge of a sliver whose other
	// edge its corners made one, which would leave the sliver's way round open
	numbered := map[xy]int{}
	for i, c := range corners {
		numbered[c] = i
	}
	for i := range parent {
		parent[i] = i
	}
	for _, sg := range raw {
		if d := sg.b.sub(sg.a); d.dot(d) < terraceShort*terraceShort {
			if a, b := root(numbered[sg.a]), root(numbered[sg.b]); a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	kept, short := raw[:0], corners[:0:0]
	for _, sg := range raw {
		sg.a, sg.b = corners[root(numbered[sg.a])], corners[root(numbered[sg.b])]
		if sg.a != sg.b {
			kept = append(kept, sg)
		}
	}
	for i, c := range corners {
		if root(i) == i {
			short = append(short, c)
		}
	}
	return networkOf(kept, short)
}

// terraceShort is the shortest stretch of an edge kept, metres
const terraceShort = 0.005

// terraceSplit is how near a stretch a corner lies to cut it, metres: as near as corners are
// made one
const terraceSplit = 0.001

// networkOf is the edges between what lies either side of stretches whose corners are made one
// already: each stretch cut where another's corner lies within terraceSplit of it, and the
// stretches between two corners told as one, what lies left of them all on its left and what
// right on its right, none where that is the same, the greater of the two on its left
func networkOf(raw []tSeg, corners []xy) []tSeg {
	if len(corners) == 0 {
		return nil
	}
	lo, hi := boxOf(corners)
	cg := newTGrid(lo, hi, 2, len(corners), func(i int) (xy, xy) {
		return corners[i], corners[i]
	})
	type cut struct {
		t float64
		p xy
	}
	type bundle struct {
		a, b xy
		net  []int32
	}
	var keys [][2]xy
	bundles := map[[2]xy]*bundle{}
	add := func(a, b xy, l, r int32) {
		if b.x < a.x || (b.x == a.x && b.y < a.y) {
			a, b, l, r = b, a, r, l
		}
		k := [2]xy{a, b}
		bd, ok := bundles[k]
		if !ok {
			bd = &bundle{a: a, b: b}
			bundles[k] = bd
			keys = append(keys, k)
		}
		// pairs of a label and how many more stretches have it on their left than on their right
		bump := func(label, by int32) {
			for i := 0; i < len(bd.net); i += 2 {
				if bd.net[i] == label {
					bd.net[i+1] += by
					return
				}
			}
			bd.net = append(bd.net, label, by)
		}
		bump(l, 1)
		bump(r, -1)
	}
	var cuts []cut
	for _, sg := range raw {
		d := sg.b.sub(sg.a)
		l2 := d.dot(d)
		cuts = append(cuts[:0], cut{0, sg.a}, cut{1, sg.b})
		box := [2]xy{}
		box[0], box[1] = boxOf([]xy{sg.a, sg.b})
		grow := xy{terraceSplit, terraceSplit}
		cg.each(box[0].sub(grow), box[1].add(grow), func(i int32) {
			v := corners[i]
			if v == sg.a || v == sg.b {
				return
			}
			t := v.sub(sg.a).dot(d) / l2
			c := d.cross(v.sub(sg.a))
			if t > 0 && t < 1 && c*c < terraceSplit*terraceSplit*l2 {
				cuts = append(cuts, cut{t, v})
			}
		})
		slices.SortFunc(cuts, func(a, b cut) int { return cmp.Compare(a.t, b.t) })
		for k := 1; k < len(cuts); k++ {
			if cuts[k-1].p != cuts[k].p {
				add(cuts[k-1].p, cuts[k].p, sg.l, sg.r)
			}
		}
	}
	var segs []tSeg
	for _, k := range keys {
		bd := bundles[k]
		l, r := labelOpen, labelOpen
		left, right := false, false
		for i := 0; i < len(bd.net); i += 2 {
			switch {
			case bd.net[i+1] > 0 && !left:
				l, left = bd.net[i], true
			case bd.net[i+1] < 0 && !right:
				r, right = bd.net[i], true
			}
		}
		if !left || !right || l == r {
			continue
		}
		if l < r {
			segs = append(segs, tSeg{bd.b, bd.a, r, l})
		} else {
			segs = append(segs, tSeg{bd.a, bd.b, l, r})
		}
	}
	return segs
}

// tLink is a path from a corner to a corner with what it bounds on its left: the way it leaves
// the one and the way it comes into the other
type tLink struct {
	from, to xy
	out, in  xy
}

func linksOf(segs [][2]xy) []tLink {
	links := make([]tLink, len(segs))
	for i, s := range segs {
		d := s[1].sub(s[0])
		links[i] = tLink{s[0], s[1], d, d}
	}
	return links
}

// loopsOf chains links into rings, the tightest way round at a corner where several leave
func loopsOf(links []tLink) [][]int {
	out := map[xy][]int{}
	for i, s := range links {
		out[s.from] = append(out[s.from], i)
	}
	used := make([]bool, len(links))
	var loops [][]int
	for i := range links {
		if used[i] {
			continue
		}
		var loop []int
		k := i
		for !used[k] {
			used[k] = true
			loop = append(loop, k)
			back := links[k].in.mul(-1)
			next, best := -1, math.Inf(1)
			for _, j := range out[links[k].to] {
				if used[j] && j != i {
					continue
				}
				w := links[j].out
				cw := -math.Atan2(back.cross(w), back.dot(w))
				if cw <= 1e-12 {
					cw += 2 * math.Pi
				}
				if cw < best {
					next, best = j, cw
				}
			}
			if next < 0 || next == i {
				break
			}
			k = next
		}
		loops = append(loops, loop)
	}
	return loops
}
