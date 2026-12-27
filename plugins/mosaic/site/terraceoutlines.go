package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// trisOf indexes the bands' triangles, nil where there are none
func trisOf(bands []terraceTri) *tGrid {
	if len(bands) == 0 {
		return nil
	}
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	for _, t := range bands {
		a, b := boxOf(t.at[:])
		lo, hi = xy{min(lo.x, a.x), min(lo.y, a.y)}, xy{max(hi.x, b.x), max(hi.y, b.y)}
	}
	return newTGrid(lo, hi, 8, len(bands), func(i int) (xy, xy) {
		return boxOf(bands[i].at[:])
	})
}

// outlinesOf are the platforms: their plots, planes, outlines in runs and the steps along them
func outlinesOf(plots []terracePlot, of []int, planes []terracePlane, segs []tSeg,
	bands []terraceTri, tris *tGrid, g func(geom.Vec) float32, rule terraceRule) []terrace {
	inBand := func(p xy) bool {
		in := false
		if tris != nil {
			tris.each(p, p, func(i int32) {
				t := &bands[i]
				a, b, c := t.at[0], t.at[1], t.at[2]
				d := b.sub(a).cross(c.sub(a))
				if d == 0 {
					return
				}
				u, v := p.sub(a).cross(c.sub(a))/d, b.sub(a).cross(p.sub(a))/d
				in = in || u > 1e-6 && v > 1e-6 && u+v < 1-1e-6
			})
		}
		return in
	}
	num := map[int]int{}
	var out []terrace
	for i, p := range of {
		if p < 0 {
			continue
		}
		k, ok := num[p]
		if !ok {
			k = len(out)
			num[p] = k
			out = append(out, terrace{})
		}
		out[k].plots = append(out[k].plots, i)
		plots[i].platform = k
	}
	for i := range plots {
		if of[i] < 0 {
			plots[i].platform = -1
		}
	}
	for p, k := range num {
		out[k].plane = planes[p]
	}
	// a platform whose edges' loops do not close is left out, its ground the open ground's
	left := map[int32]int{}
	side := func(l int32) int32 {
		if l < 0 {
			return l
		}
		if k := int32(num[of[l]]); of[l] >= 0 && left[k] == 0 {
			return k
		}
		return labelOpen
	}
	for {
		chains := chainsOf(segs, side, rule.straight, rule.stretch, inBand)
		// a platform whose outline crosses itself has its edges as they were, till none does
		for {
			by := ringsOf(out, chains, bands, tris, g)
			changed := false
			for k := range out {
				if !slices.ContainsFunc(out[k].rings, crossesItself) {
					continue
				}
				for _, c := range by[k] {
					if ch := &chains[c]; len(ch.path) != len(ch.raw) {
						ch.path, changed = ch.raw, true
					}
				}
			}
			if !changed {
				break
			}
		}
		more := false
		for k := range out {
			if out[k].open > 0 && left[int32(k)] == 0 {
				left[int32(k)], more = out[k].open, true
			}
		}
		if !more {
			for k, n := range left {
				out[k].rings, out[k].runs, out[k].open = nil, nil, n
			}
			return out
		}
	}
}

// ringsOf lays the platforms' outlines and runs out of the edges, and gives the edges each
// platform's are made of
func ringsOf(out []terrace, chains []tChain, bands []terraceTri, tris *tGrid,
	g func(geom.Vec) float32) [][]int {
	type link struct {
		chain int
		path  []xy
		other int32
	}
	by := make([][]link, len(out))
	for i, c := range chains {
		if c.l >= 0 {
			by[c.l] = append(by[c.l], link{i, c.path, c.r})
		}
		if c.r >= 0 {
			back := slices.Clone(c.path)
			reverse(back)
			by[c.r] = append(by[c.r], link{i, back, c.l})
		}
	}
	whose := make([][]int, len(out))
	for k := range out {
		t := &out[k]
		t.rings, t.runs, t.open = nil, nil, 0
		links := make([]tLink, len(by[k]))
		for i, l := range by[k] {
			n := len(l.path)
			links[i] = tLink{l.path[0], l.path[n-1], l.path[1].sub(l.path[0]),
				l.path[n-1].sub(l.path[n-2])}
			whose[k] = append(whose[k], l.chain)
		}
		for _, loop := range joinedLoops(links, loopsOf(links)) {
			if !closes(links, loop) {
				t.open++
				continue
			}
			var runs []terraceRun
			var ring []geom.Vec
			for q, i := range loop {
				if j := loop[(q+len(loop)-1)%len(loop)]; links[j].to != links[i].from {
					// a gap of a corner's rounding between two edges, stepped over
					gap := terraceRun{other: -1, side: acrossOpen}
					for _, p := range [2]xy{links[j].to, links[i].from} {
						gap.path = append(gap.path, p.vec())
						z := float64(g(p.vec())) - t.plane.height(p)
						gap.steps = append(gap.steps, float32(z))
					}
					ring = append(ring, gap.path[0])
					runs = append(runs, gap)
				}
				l := by[k][i]
				run := terraceRun{other: -1, side: acrossOpen}
				switch {
				case l.other >= 0:
					run.side, run.other = acrossPlatform, int(l.other)
				case l.other == labelBand:
					run.side = acrossBand
				}
				for _, p := range l.path {
					at := p.vec()
					run.path = append(run.path, at)
					var z float64
					switch run.side {
					case acrossPlatform:
						z = out[run.other].plane.height(p)
					case acrossBand:
						z = bandHeight(bands, tris, p, g)
					default:
						z = float64(g(at))
					}
					run.steps = append(run.steps, float32(z-t.plane.height(p)))
				}
				ring = append(ring, run.path[:len(run.path)-1]...)
				runs = append(runs, run)
			}
			t.rings = append(t.rings, ring)
			t.runs = append(t.runs, runs)
		}
	}
	return whose
}

// closes reports whether a loop of links runs on from each to the next and round to its first,
// over gaps of a corner's rounding at the most
func closes(links []tLink, loop []int) bool {
	for q, i := range loop {
		d := links[loop[(q+1)%len(loop)]].from.sub(links[i].to)
		if d.dot(d) > terraceJoin*terraceJoin {
			return false
		}
	}
	return true
}

// joinedLoops are loops of links with those that do not close joined end to start where the
// one ends within terraceJoin of where the other starts, nearest first
func joinedLoops(links []tLink, loops [][]int) [][]int {
	var done, open [][]int
	for _, l := range loops {
		if links[l[len(l)-1]].to == links[l[0]].from {
			done = append(done, l)
		} else {
			open = append(open, l)
		}
	}
	for len(open) > 0 {
		p := open[0]
		end := links[p[len(p)-1]].to
		best, at := terraceJoin*terraceJoin, -1
		for q, o := range open {
			if d := links[o[0]].from.sub(end); d.dot(d) <= best {
				best, at = d.dot(d), q
			}
		}
		switch {
		case at < 0:
			done = append(done, p)
			open = open[1:]
		case at == 0:
			done = append(done, p)
			open = open[1:]
		default:
			open[0] = append(p, open[at]...)
			open = append(open[:at], open[at+1:]...)
		}
	}
	return done
}

// crossesItself reports whether a ring crosses itself
func crossesItself(ring []geom.Vec) bool {
	r := xys(ring)
	n := len(r)
	for i := range n {
		for j := i + 2; j < n; j++ {
			if (i == 0 && j == n-1) || !crosses(r[i], r[(i+1)%n], r[j], r[(j+1)%n]) {
				continue
			}
			return true
		}
	}
	return false
}

// tChain is an edge between what lies on its left and what on its right, platforms by their
// numbers, from a corner where that changes or several edges meet to the next, simplified
type tChain struct {
	path, raw []xy
	l, r      int32
}

// chainsOf are the edges between what the stretches bound as side tells it, each simplified
// once for both its sides, and kept as it was where simplified it would cross another
func chainsOf(segs []tSeg, side func(int32) int32, straight, stretch float64,
	inBand func(xy) bool) []tChain {
	type pseg struct {
		a, b xy
		l, r int32
	}
	var ps []pseg
	inc := map[xy][]int{}
	for _, s := range segs {
		l, r := side(s.l), side(s.r)
		if l == r {
			continue
		}
		k := len(ps)
		ps = append(ps, pseg{s.a, s.b, l, r})
		inc[s.a] = append(inc[s.a], k)
		inc[s.b] = append(inc[s.b], k)
	}
	// where a walk from v along k leads, and what it has on its left and right
	along := func(k int, v xy) (xy, int32, int32) {
		if p := ps[k]; p.a == v {
			return p.b, p.l, p.r
		}
		return ps[k].a, ps[k].r, ps[k].l
	}
	node := func(v xy) bool {
		ks := inc[v]
		if len(ks) != 2 {
			return true
		}
		_, l1, r1 := along(ks[0], v)
		_, l2, r2 := along(ks[1], v)
		return l1 != r2 || r1 != l2
	}
	used := make([]bool, len(ps))
	walk := func(v xy, k int) tChain {
		c := tChain{path: []xy{v}}
		_, c.l, c.r = along(k, v)
		for {
			used[k] = true
			v, _, _ = along(k, v)
			c.path = append(c.path, v)
			if node(v) {
				return c
			}
			nk := inc[v][0]
			if nk == k {
				nk = inc[v][1]
			}
			if used[nk] {
				return c
			}
			k = nk
		}
	}
	var nodes []xy
	for v := range inc {
		if node(v) {
			nodes = append(nodes, v)
		}
	}
	slices.SortFunc(nodes, func(a, b xy) int {
		if c := cmp.Compare(a.x, b.x); c != 0 {
			return c
		}
		return cmp.Compare(a.y, b.y)
	})
	var chains []tChain
	for _, v := range nodes {
		for _, k := range inc[v] {
			if !used[k] {
				chains = append(chains, walk(v, k))
			}
		}
	}
	for k := range ps {
		if !used[k] {
			chains = append(chains, walk(ps[k].a, k))
		}
	}
	for i := range chains {
		c := &chains[i]
		c.raw = c.path
		c.path = simplified(c.raw, nil)
		if straight <= terraceFlat || c.l == labelBand || c.r == labelBand {
			continue
		}
		// straightened where no stretch of it then runs onto a road's band
		s := lengthened(simplifiedBy(c.raw, nil, straight), stretch)
		onto := false
		for k := 1; k < len(s) && !onto; k++ {
			for _, f := range [...]float64{0.25, 0.5, 0.75} {
				onto = onto || inBand(s[k-1].add(s[k].sub(s[k-1]).mul(f)))
			}
		}
		if !onto {
			c.path = s
		}
	}
	// a simplified edge crossing another, or itself, is kept as it was, till none does
	for {
		var segs [][2]xy
		var whose []int
		lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
		for i, c := range chains {
			for k := 1; k < len(c.path); k++ {
				segs = append(segs, [2]xy{c.path[k-1], c.path[k]})
				whose = append(whose, i)
			}
			a, b := boxOf(c.path)
			lo, hi = xy{min(lo.x, a.x), min(lo.y, a.y)}, xy{max(hi.x, b.x), max(hi.y, b.y)}
		}
		if len(segs) == 0 {
			return chains
		}
		gr := newTGrid(lo, hi, 4, len(segs), func(i int) (xy, xy) {
			return boxOf(segs[i][:])
		})
		bad := map[int]bool{}
		for i, sg := range segs {
			a, b := boxOf(sg[:])
			gr.each(a, b, func(j32 int32) {
				j := int(j32)
				if j <= i || (whose[i] == whose[j] && j == i+1) || bad[whose[i]] && bad[whose[j]] {
					return
				}
				if crosses(sg[0], sg[1], segs[j][0], segs[j][1]) {
					for _, w := range [2]int{whose[i], whose[j]} {
						if len(chains[w].path) != len(chains[w].raw) {
							bad[w] = true
						}
					}
				}
			})
		}
		if len(bad) == 0 {
			return chains
		}
		for w := range bad {
			chains[w].path = chains[w].raw
		}
	}
}

// crosses reports whether two segments cross each other inside both
func crosses(a, b, c, d xy) bool {
	o := func(p, q, r xy) float64 { return q.sub(p).cross(r.sub(p)) }
	return o(a, b, c)*o(a, b, d) < 0 && o(c, d, a)*o(c, d, b) < 0
}

// simplified is a path its corners within terraceFlat of the line between their neighbours
// dropped, its ends and its fixed corners kept, the same either way along it
func simplified(path []xy, fixed map[xy]bool) []xy {
	return simplifiedBy(path, fixed, terraceFlat)
}

// lengthened is a path with the corners dropped that end a stretch shorter than least, its own
// ends kept: of the two ends of the shortest stretch, the one lying nearer the line between its
// neighbours, till none is shorter
func lengthened(path []xy, least float64) []xy {
	p := slices.Clone(path)
	for least > 0 && len(p) > 2 {
		short, at := least, -1
		for k := 1; k < len(p); k++ {
			if l := p[k].sub(p[k-1]).len(); l < short {
				short, at = l, k
			}
		}
		if at < 0 {
			break
		}
		// the corner of the two dropped is an inner one, the nearer its neighbours' line
		drop := -1
		for _, k := range [...]int{at - 1, at} {
			if k <= 0 || k >= len(p)-1 {
				continue
			}
			if drop < 0 || segDist(p[k], p[k-1], p[k+1]) < segDist(p[drop], p[drop-1], p[drop+1]) {
				drop = k
			}
		}
		if drop < 0 {
			break
		}
		p = slices.Delete(p, drop, drop+1)
	}
	return p
}

// simplifiedBy is simplified with corners within tol dropped
func simplifiedBy(path []xy, fixed map[xy]bool, tol float64) []xy {
	if len(path) < 3 {
		return slices.Clone(path)
	}
	p := slices.Clone(path)
	turned := p[len(p)-1].x < p[0].x || (p[len(p)-1].x == p[0].x && p[len(p)-1].y < p[0].y)
	if turned {
		reverse(p)
	}
	keep := make([]bool, len(p))
	keep[0], keep[len(p)-1] = true, true
	var cut func(i, j int)
	cut = func(i, j int) {
		far, at := tol, -1
		for k := i + 1; k < j; k++ {
			if d := segDist(p[k], p[i], p[j]); d > far {
				far, at = d, k
			}
		}
		if at >= 0 {
			keep[at] = true
			cut(i, at)
			cut(at, j)
		}
	}
	if p[0] == p[len(p)-1] {
		// a closed path: cut at its corner farthest from its start first
		far, at := 0.0, len(p)/2
		for k := 1; k < len(p)-1; k++ {
			if d := p[k].sub(p[0]).len(); d > far {
				far, at = d, k
			}
		}
		keep[at] = true
	}
	from := 0
	for k := 1; k < len(p); k++ {
		if keep[k] || fixed[p[k]] {
			keep[k] = true
			cut(from, k)
			from = k
		}
	}
	var out []xy
	for k, q := range p {
		if keep[k] {
			out = append(out, q)
		}
	}
	if turned {
		reverse(out)
	}
	return out
}

// bandHeight is how high the bands lie at a place: as the nearest of their triangles within a
// metre does where it is nearest the place, the ground's height where none is
func bandHeight(bands []terraceTri, gr *tGrid, p xy, g func(geom.Vec) float32) float64 {
	z, _ := bandAt(bands, gr, p, g)
	return z
}

// bandAt is how high the bands lie at a place and how high a kerb stands over them there: as
// the nearest of their triangles within a metre does where it is nearest the place, the
// ground's height and none where none is
func bandAt(bands []terraceTri, gr *tGrid, p xy, g func(geom.Vec) float32) (z, kerb float64) {
	return bandNear(bands, gr, p, p, g)
}

// bandNear is the height and the kerb at p of the band lying nearest to near
func bandNear(bands []terraceTri, gr *tGrid, p, near xy,
	g func(geom.Vec) float32) (z, kerb float64) {
	z = float64(g(p.vec()))
	if gr == nil {
		return z, 0
	}
	best, at := 1.0, int32(-1)
	gr.each(near.sub(xy{1, 1}), near.add(xy{1, 1}), func(i int32) {
		t := &bands[i]
		a, b, c := t.at[0], t.at[1], t.at[2]
		d := b.sub(a).cross(c.sub(a))
		if d == 0 {
			return
		}
		u, v := near.sub(a).cross(c.sub(a))/d, b.sub(a).cross(near.sub(a))/d
		far := 0.0
		if u < 0 || v < 0 || u+v > 1 {
			far = edgeDist(t.at[:], near)
		}
		if far < best {
			best, at = far, i
		}
	})
	if at < 0 {
		return z, 0
	}
	t := &bands[at]
	a, b, c := t.at[0], t.at[1], t.at[2]
	d := b.sub(a).cross(c.sub(a))
	u, v := max(p.sub(a).cross(c.sub(a))/d, 0), max(b.sub(a).cross(p.sub(a))/d, 0)
	if u+v > 1 {
		u, v = u/(u+v), v/(u+v)
	}
	z = t.z[0] + u*(t.z[1]-t.z[0]) + v*(t.z[2]-t.z[0])
	kerb = t.kerb[0] + u*(t.kerb[1]-t.kerb[0]) + v*(t.kerb[2]-t.kerb[0])
	return z, kerb
}
