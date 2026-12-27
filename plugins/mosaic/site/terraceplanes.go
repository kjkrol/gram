package site

import (
	"container/heap"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// tMoments are the sums a plane is fitted by, about an origin, each height weighed
type tMoments struct {
	o                              xy
	n, x, y, z, xx, xy, yy, xz, yz float64
}

func (m *tMoments) add(p xy, z, w float64) {
	if m.n == 0 {
		m.o = p
	}
	q := p.sub(m.o)
	m.n += w
	m.x, m.y, m.z = m.x+w*q.x, m.y+w*q.y, m.z+w*z
	m.xx, m.xy, m.yy = m.xx+w*q.x*q.x, m.xy+w*q.x*q.y, m.yy+w*q.y*q.y
	m.xz, m.yz = m.xz+w*q.x*z, m.yz+w*q.y*z
}

func (m tMoments) plus(o tMoments) tMoments {
	if m.n == 0 {
		return o
	}
	if o.n == 0 {
		return m
	}
	// o's sums moved to m's origin
	d := o.o.sub(m.o)
	x, y := o.x+d.x*o.n, o.y+d.y*o.n
	m.xx += o.xx + 2*d.x*o.x + d.x*d.x*o.n
	m.yy += o.yy + 2*d.y*o.y + d.y*d.y*o.n
	m.xy += o.xy + d.x*o.y + d.y*o.x + d.x*d.y*o.n
	m.xz += o.xz + d.x*o.z
	m.yz += o.yz + d.y*o.z
	m.x, m.y, m.z, m.n = m.x+x, m.y+y, m.z+o.z, m.n+o.n
	return m
}

// momentsOver are the sums of the ground's heights over rings, the outer turning left and the
// holes right, at places as dense as the rings are small, each weighing the area it stands for
func momentsOver(rings [][]xy, g func(geom.Vec) float32) tMoments {
	var m tMoments
	total := 0.0
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	for _, r := range rings {
		total += area(r)
		a, b := boxOf(r)
		lo, hi = xy{min(lo.x, a.x), min(lo.y, a.y)}, xy{max(hi.x, b.x), max(hi.y, b.y)}
	}
	if len(rings) == 0 || total <= 0 {
		return m
	}
	m.o = lo
	step := min(max(math.Sqrt(total)/12, 0.5), 2)
	count := 0
	for y := lo.y + step/2; y < hi.y; y += step {
		for x := lo.x + step/2; x < hi.x; x += step {
			p := xy{x, y}
			in := false
			for _, r := range rings {
				if inside(r, p) {
					in = !in
				}
			}
			if in {
				m.add(p, float64(g(p.vec())), step*step)
				count++
			}
		}
	}
	if count < 3 {
		for _, r := range rings {
			for _, p := range r {
				m.add(p, float64(g(p.vec())), total/float64(len(r)))
			}
		}
	}
	return m
}

// fitOf is the plane of least squares through the sums no steeper than a slope: where the
// best is steeper, the best of those as steep as that; level where they lie along a line
func fitOf(m tMoments, slope float64) terracePlane {
	if m.n == 0 {
		return terracePlane{}
	}
	mx, my, mz := m.x/m.n, m.y/m.n, m.z/m.n
	sxx, syy, sxy := m.xx-m.n*mx*mx, m.yy-m.n*my*my, m.xy-m.n*mx*my
	sxz, syz := m.xz-m.n*mx*mz, m.yz-m.n*my*mz
	a, b := 0.0, 0.0
	if det := sxx*syy - sxy*sxy; det > 1e-9*(sxx*syy+1e-12) {
		a, b = (sxz*syy-syz*sxy)/det, (syz*sxx-sxz*sxy)/det
	}
	if math.Hypot(a, b) > slope {
		c := slope
		// how much worse a plane as steep as the cap fits, downhill the other way from θ
		worse := func(t float64) float64 {
			co, si := math.Cos(t), math.Sin(t)
			return c*c*(co*co*sxx+2*co*si*sxy+si*si*syy) - 2*c*(co*sxz+si*syz)
		}
		const steps = 256
		best, bt := math.Inf(1), 0.0
		for k := range steps {
			t := 2 * math.Pi * float64(k) / steps
			if w := worse(t); w < best {
				best, bt = w, t
			}
		}
		lo, hi := bt-2*math.Pi/steps, bt+2*math.Pi/steps
		for range 40 {
			m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
			if worse(m1) <= worse(m2) {
				hi = m2
			} else {
				lo = m1
			}
		}
		t := (lo + hi) / 2
		a, b = c*math.Cos(t), c*math.Sin(t)
	}
	at := m.o.add(xy{mx, my})
	return terracePlane{at: at.vec(), z: float32(mz), dx: float32(a), dy: float32(b)}
}

// a pair of platforms that may share one, and how far their planes part from the one over both
type tPair struct {
	a, b       int
	cost       float64
	vera, verb int
}

type tPairs []tPair

func (h tPairs) Len() int { return len(h) }
func (h tPairs) Less(i, j int) bool {
	if h[i].cost != h[j].cost {
		return h[i].cost < h[j].cost
	}
	return h[i].a < h[j].a || (h[i].a == h[j].a && h[i].b < h[j].b)
}
func (h tPairs) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *tPairs) Push(x any)   { *h = append(*h, x.(tPair)) }
func (h *tPairs) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// platformsOf has neighbouring plots share a platform where one plane fits both, the best fit
// first: each plot's platform as the number of one of its plots, and the planes by those
func platformsOf(plots []terracePlot, sums []tMoments, segs []tSeg,
	rule terraceRule) ([]int, []terracePlane) {
	n := len(plots)
	moments := slices.Clone(sums)
	planes := make([]terracePlane, n)
	members := make([][]int, n)
	shared := make([]map[int][]xy, n)
	ver := make([]int, n)
	alive := make([]bool, n)
	for i, p := range plots {
		planes[i] = p.own
		members[i] = []int{i}
		shared[i] = map[int][]xy{}
		alive[i] = len(p.rings) > 0
	}
	for _, s := range segs {
		if s.l >= 0 && s.r >= 0 {
			a, b := int(s.l), int(s.r)
			shared[a][b] = append(shared[a][b], s.a, s.b)
			shared[b][a] = append(shared[b][a], s.a, s.b)
		}
	}
	corners := func(i int) []xy {
		var out []xy
		for _, r := range plots[i].rings {
			out = append(out, xys(r)...)
		}
		return out
	}
	cost := func(a, b int) (float64, terracePlane) {
		worst := 0.0
		for _, p := range shared[a][b] {
			worst = max(worst, math.Abs(planes[a].height(p)-planes[b].height(p)))
		}
		if worst > rule.fit {
			return worst, terracePlane{}
		}
		both := fitOf(moments[a].plus(moments[b]), rule.slope)
		for _, k := range slices.Concat(members[a], members[b]) {
			for _, p := range corners(k) {
				worst = max(worst, math.Abs(both.height(p)-plots[k].own.height(p)))
			}
		}
		return worst, both
	}
	h := &tPairs{}
	for a := range n {
		for b := range shared[a] {
			if a < b && alive[a] && alive[b] {
				if c, _ := cost(a, b); c <= rule.fit {
					heap.Push(h, tPair{a, b, c, 0, 0})
				}
			}
		}
	}
	for h.Len() > 0 {
		p := heap.Pop(h).(tPair)
		if !alive[p.a] || !alive[p.b] {
			continue
		}
		c, both := cost(p.a, p.b)
		if c > rule.fit {
			continue
		}
		if p.vera != ver[p.a] || p.verb != ver[p.b] {
			heap.Push(h, tPair{p.a, p.b, c, ver[p.a], ver[p.b]})
			continue
		}
		a, b := p.a, p.b
		alive[b] = false
		moments[a] = moments[a].plus(moments[b])
		planes[a] = both
		members[a] = append(members[a], members[b]...)
		delete(shared[a], b)
		for o, pts := range shared[b] {
			if o == a {
				continue
			}
			shared[a][o] = append(shared[a][o], pts...)
			shared[o][a] = append(shared[o][a], pts...)
			delete(shared[o], b)
		}
		shared[b] = nil
		ver[a]++
		for o := range shared[a] {
			if c, _ := cost(a, o); c <= rule.fit {
				x, y := a, o
				if x > y {
					x, y = y, x
				}
				heap.Push(h, tPair{x, y, c, ver[x], ver[y]})
			}
		}
	}
	of := make([]int, n)
	for i := range of {
		of[i] = -1
	}
	for a := range n {
		if alive[a] {
			for _, k := range members[a] {
				of[k] = a
			}
		}
	}
	return of, planes
}
