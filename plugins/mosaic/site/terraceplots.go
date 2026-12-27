package site

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
)

// gapsOf are the pieces closing the gaps narrower than terraceGap between the bands' edges
// facing each other across the open ground: each the piece between the stretches of two such
// edges nearer the other than that
func gapsOf(banded []tPiece, lo, hi xy) []tPiece {
	edges := boundaryOf(banded, lo, hi)
	if len(edges) == 0 {
		return nil
	}
	grow := xy{terraceGap, terraceGap}
	boxes := make([][2]xy, len(edges))
	for i, e := range edges {
		a, b := boxOf([]xy{e.a, e.b})
		boxes[i] = [2]xy{a.sub(grow), b.add(grow)}
	}
	gr := newTGrid(lo, hi, 2, len(edges), func(i int) (xy, xy) {
		return boxes[i][0], boxes[i][1]
	})
	stamp := make([]int32, len(edges))
	for i := range stamp {
		stamp[i] = -1
	}
	var out []tPiece
	for i, e := range edges {
		de := e.b.sub(e.a).unit()
		em := e.a.add(e.b).mul(0.5)
		gr.each(boxes[i][0], boxes[i][1], func(j32 int32) {
			j := int(j32)
			if j <= i || stamp[j] == int32(i) || !boxesMeet(boxes[i], boxes[j]) {
				return
			}
			stamp[j] = int32(i)
			f := edges[j]
			df := f.b.sub(f.a).unit()
			fm := f.a.add(f.b).mul(0.5)
			// the open ground on the left of either, the other across it, the two running back
			// along each other within a sixth of a turn
			if de.dot(df) > -0.5 || de.cross(fm.sub(e.a)) <= 0 || df.cross(em.sub(f.a)) <= 0 {
				return
			}
			t0, t1, ok := nearing(e.a, e.b, f.a, f.b)
			u0, u1, ok2 := nearing(f.a, f.b, e.a, e.b)
			if !ok || !ok2 {
				return
			}
			at := func(a, b xy, t float64) xy { return a.add(b.sub(a).mul(t)) }
			ring := hullXY([]xy{at(e.a, e.b, t0), at(e.a, e.b, t1), at(f.a, f.b, u0),
				at(f.a, f.b, u1)})
			if len(ring) < 3 || thin(ring) {
				return
			}
			p := tPiece{ring: ring, label: labelBand, kind: 1}
			p.lo, p.hi = boxOf(ring)
			out = append(out, p)
		})
	}
	return out
}

// nearing is the stretch of the segment ab nearer the segment cd than terraceGap, by how far
// along ab it begins and ends
func nearing(a, b, c, d xy) (t0, t1 float64, ok bool) {
	dist := func(t float64) float64 { return segDist(a.add(b.sub(a).mul(t)), c, d) }
	lo, hi := 0.0, 1.0
	for range 48 {
		m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if dist(m1) <= dist(m2) {
			hi = m2
		} else {
			lo = m1
		}
	}
	best := (lo + hi) / 2
	if dist(best) > terraceGap {
		return 0, 0, false
	}
	edge := func(from, to float64) float64 {
		// from lies within, to may not
		if dist(to) <= terraceGap {
			return to
		}
		for range 40 {
			m := (from + to) / 2
			if dist(m) <= terraceGap {
				from = m
			} else {
				to = m
			}
		}
		return from
	}
	return edge(best, 0), edge(best, 1), true
}

// hullXY is the convex hull of points turning left
func hullXY(ps []xy) []xy {
	ps = slices.Clone(ps)
	slices.SortFunc(ps, func(a, b xy) int {
		if c := cmp.Compare(a.x, b.x); c != 0 {
			return c
		}
		return cmp.Compare(a.y, b.y)
	})
	chain := func(ps []xy) []xy {
		var h []xy
		for _, p := range ps {
			for len(h) >= 2 && h[len(h)-1].sub(h[len(h)-2]).cross(p.sub(h[len(h)-2])) <= 0 {
				h = h[:len(h)-1]
			}
			h = append(h, p)
		}
		return h[:len(h)-1]
	}
	lower := chain(ps)
	reverse(ps)
	return append(lower, chain(ps)...)
}

// thin reports whether a convex ring is narrower than its edges are told apart by, a sliver
// that bounds nothing
func thin(ring []xy) bool {
	long := 0.0
	for k, a := range ring {
		long = max(long, ring[(k+1)%len(ring)].sub(a).len())
	}
	return long == 0 || 2*math.Abs(area(ring))/long < 4*terraceProbe
}

// tPiece is a convex piece of the ground turning left and what it belongs to: a building's
// (kind 0), a band's (kind 1), a building's grown by half a gap (kind 2) or the region of a
// sample of a wall (kind 3), in that order of precedence, the first of a kind before the next
type tPiece struct {
	ring   []xy
	lo, hi xy
	label  int32
	kind   int8
}

// tSamples are the places along the buildings' walls, building i's from from[i] to from[i+1],
// and an index of them
type tSamples struct {
	at       []xy
	building []int
	from     []int
	grid     *tGrid
}

// tSide is the square side of the samples' index, metres
const tSide = 2.0

func samplesOf(rects [][]xy) tSamples {
	var s tSamples
	for i, r := range rects {
		s.from = append(s.from, len(s.at))
		for k, a := range r {
			d := r[(k+1)%len(r)].sub(a)
			parts := max(int(math.Ceil(d.len()/terraceApart)), 1)
			for q := range parts {
				s.at = append(s.at, a.add(d.mul(float64(q)/float64(parts))))
				s.building = append(s.building, i)
			}
		}
	}
	s.from = append(s.from, len(s.at))
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	for _, p := range s.at {
		lo, hi = xy{min(lo.x, p.x), min(lo.y, p.y)}, xy{max(hi.x, p.x), max(hi.y, p.y)}
	}
	s.grid = newTGrid(lo, hi, tSide, len(s.at), func(i int) (xy, xy) { return s.at[i], s.at[i] })
	return s
}

// regions works the regions of the samples of some buildings out anew: each the ground nearer
// that sample than any other, as far as its building's reach
func (s *tSamples) regions(rects [][]xy, reaches []float64, reach, redo []int, cells [][]xy) {
	var todo []int
	grown := make(map[int][]xy, len(redo))
	for _, b := range redo {
		grown[b] = roundedOf(rects[b], reaches[reach[b]])
		for si := s.from[b]; si < s.from[b+1]; si++ {
			todo = append(todo, si)
		}
	}
	gr := s.grid
	inParallel(len(todo), func(k int) {
		si := todo[k]
		at, b := s.at[si], s.building[si]
		cell := clipBox(grown[b], at, reaches[reach[b]]+2*terraceApart)
		c0, r0 := gr.cell(at)
		for k := 0; len(cell) > 0; k++ {
			far := 0.0
			for _, v := range cell {
				d := v.sub(at)
				far = max(far, d.dot(d))
			}
			if k > 0 && float64(k-1)*tSide > 2*math.Sqrt(far) {
				break
			}
			ring(c0, r0, k, gr.cols, gr.rows, func(c, r int) {
				for _, j := range gr.bucket(c, r) {
					if d := s.at[j].sub(at); int(j) != si && d.dot(d) >= 1e-12 {
						cell = clipHalf(cell, at, d)
					}
				}
			})
		}
		cells[si] = nil
		if len(cell) >= 3 && !thin(cell) {
			cells[si] = cell
		}
	})
}

// inParallel calls fn for every number below n, on as many threads as there are
func inParallel(n int, fn func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for {
				i := int(next.Add(64)) - 64
				if i >= n {
					return
				}
				for k := i; k < min(i+64, n); k++ {
					fn(k)
				}
			}
		})
	}
	wg.Wait()
}

// ring calls fn for the squares of a grid k squares round one, within cols and rows
func ring(c0, r0, k, cols, rows int, fn func(c, r int)) {
	at := func(c, r int) {
		if c >= 0 && r >= 0 && c < cols && r < rows {
			fn(c, r)
		}
	}
	if k == 0 {
		at(c0, r0)
		return
	}
	for c := c0 - k; c <= c0+k; c++ {
		at(c, r0-k)
		at(c, r0+k)
	}
	for r := r0 - k + 1; r < r0+k; r++ {
		at(c0-k, r)
		at(c0+k, r)
	}
}

// roundedOf is a convex ring turning left grown by a reach, its corners rounded in steps of
// no more than a sixteenth of a turn
func roundedOf(r []xy, reach float64) []xy {
	var out []xy
	for k, v := range r {
		in := v.sub(r[(k+len(r)-1)%len(r)]).unit()
		on := r[(k+1)%len(r)].sub(v).unit()
		a0 := math.Atan2(-in.x, in.y)
		turn := math.Atan2(in.cross(on), in.dot(on))
		steps := max(int(math.Ceil(turn/(math.Pi/8))), 1)
		for q := 0; q <= steps; q++ {
			a := a0 + turn*float64(q)/float64(steps)
			out = append(out, v.add(xy{math.Cos(a), math.Sin(a)}.mul(reach)))
		}
	}
	return out
}

// clipBox is a convex ring cut to the square of a half side round a place
func clipBox(ring []xy, at xy, half float64) []xy {
	for _, n := range [4]xy{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		ring = clipHalf(ring, at, n.mul(2*half))
	}
	return ring
}

// clipHalf is a convex ring cut to the side of the bisector of at and at+d nearer at
func clipHalf(ring []xy, at, d xy) []xy {
	lim := d.dot(d) / 2
	off := func(p xy) float64 { return p.sub(at).dot(d) - lim }
	all := true
	for _, p := range ring {
		if off(p) > 0 {
			all = false
			break
		}
	}
	if all {
		return ring
	}
	var out []xy
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		fp, fq := off(p), off(q)
		if fp <= 0 {
			out = append(out, p)
		}
		if (fp < 0 && fq > 0) || (fp > 0 && fq < 0) {
			out = append(out, p.add(q.sub(p).mul(fp/(fp-fq))))
		}
	}
	return out
}

func (p *tPiece) holds(q xy) bool {
	if q.x < p.lo.x || q.y < p.lo.y || q.x > p.hi.x || q.y > p.hi.y {
		return false
	}
	for k, a := range p.ring {
		if p.ring[(k+1)%len(p.ring)].sub(a).cross(q.sub(a)) < 0 {
			return false
		}
	}
	return true
}

// plotsOf are the buildings' plots: each one's rings of the ground labelled its own but the
// pieces holding none of the building, which are the open ground's, their stretches across to
// such a piece told so; with the sums each plot's plane is fitted by, the relief over it and its
// frontage on a band, and how high the plane steps to the relief along its edge off the bands at
// most, whatever plot lies past it
func plotsOf(segs []tSeg, rects [][]xy, bands []terraceTri, tris *tGrid, slope float64,
	g func(geom.Vec) float32) ([]terracePlot, []tMoments, []float64) {
	type side struct {
		seg  int
		left bool
	}
	n := len(rects)
	by := make([][]side, n)
	for i, s := range segs {
		if s.l >= 0 {
			by[s.l] = append(by[s.l], side{i, true})
		}
		if s.r >= 0 {
			by[s.r] = append(by[s.r], side{i, false})
		}
	}
	plots := make([]terracePlot, n)
	moments := make([]tMoments, n)
	open := make([]float64, n)
	rings := make([][][]xy, n)
	kept := make([][]side, n)
	dropped := make([][]side, n)
	inParallel(n, func(h int) {
		list := by[h]
		dir := make([][2]xy, len(list))
		for k, sd := range list {
			s := segs[sd.seg]
			if sd.left {
				dir[k] = [2]xy{s.a, s.b}
			} else {
				dir[k] = [2]xy{s.b, s.a}
			}
		}
		loops := loopsOf(linksOf(dir))
		all := make([][]xy, len(loops))
		for k, loop := range loops {
			for _, j := range loop {
				all[k] = append(all[k], dir[j][0])
			}
		}
		// the places a ring holding the building holds: its middle, else a corner of it
		r := rects[h]
		mid := xy{}
		for _, p := range r {
			mid = mid.add(p.mul(1 / float64(len(r))))
		}
		probes := []xy{mid}
		for _, p := range r {
			probes = append(probes, p.add(mid.sub(p).mul(0.1)))
		}
		keep := make([]bool, len(loops))
		for k, ring := range all {
			if area(ring) <= 0 {
				continue
			}
			for _, p := range probes {
				if inside(ring, p) {
					keep[k] = true
					break
				}
			}
		}
		// a ring touching a kept one at a corner is a piece of it
		at := map[xy]bool{}
		for k, ring := range all {
			if keep[k] {
				for _, p := range ring {
					at[p] = true
				}
			}
		}
		for grew := true; grew; {
			grew = false
			for k, ring := range all {
				if keep[k] || area(ring) <= 0 || !slices.ContainsFunc(ring, func(p xy) bool {
					return at[p]
				}) {
					continue
				}
				keep[k], grew = true, true
				for _, p := range ring {
					at[p] = true
				}
			}
		}
		for k, ring := range all {
			if a := area(ring); a >= 0 || a > -terraceSpeck {
				continue
			}
			for o := range all {
				if keep[o] && area(all[o]) > 0 && inside(all[o], ring[0]) {
					keep[k] = true
					break
				}
			}
		}
		for k, loop := range loops {
			to := &dropped[h]
			if keep[k] {
				to = &kept[h]
				rings[h] = append(rings[h], all[k])
			} else if a := area(all[k]); a < 0 && a > -terraceSpeck {
				// a speck of a hole is the plot's, its edge none
				continue
			}
			for _, j := range loop {
				*to = append(*to, list[j])
			}
		}
	})
	for h := range n {
		for _, sd := range dropped[h] {
			if sd.left {
				segs[sd.seg].l = labelOpen
			} else {
				segs[sd.seg].r = labelOpen
			}
		}
	}
	inParallel(n, func(h int) {
		m := momentsOver(rings[h], g)
		for _, sd := range kept[h] {
			s := segs[sd.seg]
			other := s.r
			if !sd.left {
				other = s.l
			}
			if other != labelBand {
				continue
			}
			d := s.b.sub(s.a)
			long := d.len()
			parts := max(int(math.Ceil(long/terraceApart)), 1)
			for q := range parts {
				p := s.a.add(d.mul((float64(q) + 0.5) / float64(parts)))
				m.add(p, bandHeight(bands, tris, p, g), terraceFront*long/float64(parts))
			}
		}
		own := fitOf(m, slope)
		for _, sd := range kept[h] {
			s := segs[sd.seg]
			other := s.r
			if !sd.left {
				other = s.l
			}
			if other == labelBand {
				continue
			}
			for _, p := range [2]xy{s.a, s.b} {
				open[h] = max(open[h], math.Abs(float64(g(p.vec()))-own.height(p)))
			}
		}
		p := terracePlot{own: own, platform: h}
		for _, r := range rings[h] {
			p.rings = append(p.rings, vecsOf(r))
		}
		plots[h], moments[h] = p, m
	})
	return plots, moments, open
}

func vecsOf(r []xy) []geom.Vec {
	out := make([]geom.Vec, len(r))
	for i, p := range r {
		out[i] = p.vec()
	}
	return out
}
