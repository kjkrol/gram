package site

import (
	"math"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// How a bed's bands are led to a joint's: as far along as jointAlong times the farthest an
// edge moves across, no shorter than jointLeast and no longer than jointMost, within
// jointShare of the bed's length: metres but the two shares.
const (
	jointLeast = 4.0
	jointMost  = 24.0
	jointAlong = 8.0
	jointShare = 0.45
)

// joint is a bed's end where it runs on into a bed of another cross-section: where the line
// the two meet on stands, the bed's left along it, the bed's edges and its bands' lifts on that
// line, and how far along the bed they are led to them
type joint struct {
	mid, left xy
	edges     []float64
	lifts     []float64
	lead      float64
}

// jointSide is a bed's cross-section told the way through a joint, from the right: its bands'
// kinds, their edges and their lifts
type jointSide struct {
	kinds []Kind
	edges []float64
	lifts []float64
}

// jointAcross is a bed's bands and edges told so, turned about where the bed runs against
// the way through
func jointAcross(bands []Band, edges []float64, against bool) jointSide {
	n := len(bands)
	c := jointSide{kinds: make([]Kind, n), edges: make([]float64, n+1), lifts: make([]float64, n)}
	for k := range n {
		j := k
		if against {
			j = n - 1 - k
		}
		c.kinds[k], c.lifts[k] = bands[j].Kind, float64(bands[j].Lift)
	}
	for k := range n + 1 {
		c.edges[k] = edges[k]
		if against {
			c.edges[k] = -edges[n-k]
		}
	}
	return c
}

// driven are the first and the last of a cross-section's bands between its kerbs, false with none
func (c jointSide) driven() (first, last int, ok bool) {
	first = -1
	for k, kind := range c.kinds {
		if within(kind) {
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	return first, last, first >= 0
}

// met are two crossings' edges and lifts on the line they meet on: the carriageway's kerbs
// halfway between the two's, what lies between them keeping its share, and past a kerb the
// bands of a kind both have as wide and as high as halfway between the two's, one the other
// lacks running out to nothing; false where either has no carriageway
func met(a, b jointSide) (ea, eb, la, lb []float64, ok bool) {
	fa, ta, oka := a.driven()
	fb, tb, okb := b.driven()
	if !oka || !okb {
		return nil, nil, nil, nil, false
	}
	ea, eb = make([]float64, len(a.edges)), make([]float64, len(b.edges))
	la, lb = append([]float64(nil), a.lifts...), append([]float64(nil), b.lifts...)
	kerbs := [2]float64{(a.edges[fa] + b.edges[fb]) / 2, (a.edges[ta+1] + b.edges[tb+1]) / 2}
	share := func(c jointSide, f, t int, out []float64) {
		w := c.edges[t+1] - c.edges[f]
		for k := f; k <= t+1; k++ {
			out[k] = kerbs[0] + (c.edges[k]-c.edges[f])/w*(kerbs[1]-kerbs[0])
		}
	}
	share(a, fa, ta, ea)
	share(b, fb, tb, eb)
	outward := func(c jointSide, f, t, side int) []int {
		var out []int
		if side == 0 {
			for k := f - 1; k >= 0; k-- {
				out = append(out, k)
			}
			return out
		}
		for k := t + 1; k < len(c.kinds); k++ {
			out = append(out, k)
		}
		return out
	}
	for side := range 2 {
		ia, ib := outward(a, fa, ta, side), outward(b, fb, tb, side)
		wa, wb := make([]float64, len(ia)), make([]float64, len(ib))
		for p, q := range paired(a.kinds, ia, b.kinds, ib) {
			if q < 0 {
				continue
			}
			ka, kb := ia[p], ib[q]
			w := (a.edges[ka+1] - a.edges[ka] + b.edges[kb+1] - b.edges[kb]) / 2
			wa[p], wb[q] = w, w
			lift := (a.lifts[ka] + b.lifts[kb]) / 2
			la[ka], lb[kb] = lift, lift
		}
		lay := func(is []int, ws, out []float64) {
			at := kerbs[side]
			for p, k := range is {
				if side == 0 {
					at -= ws[p]
					out[k] = at
				} else {
					at += ws[p]
					out[k+1] = at
				}
			}
		}
		lay(ia, wa, ea)
		lay(ib, wb, eb)
	}
	return ea, eb, la, lb, true
}

// paired says for each of the bands ia of a the band of ib of b it goes on into, -1 none: the
// most bands of one kind in one order
func paired(ka []Kind, ia []int, kb []Kind, ib []int) []int {
	n, m := len(ia), len(ib)
	most := make([][]int, n+1)
	for i := range most {
		most[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			most[i][j] = max(most[i+1][j], most[i][j+1])
			if ka[ia[i]] == kb[ib[j]] {
				most[i][j] = max(most[i][j], most[i+1][j+1]+1)
			}
		}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case ka[ia[i]] == kb[ib[j]] && most[i][j] == most[i+1][j+1]+1:
			out[i] = j
			i, j = i+1, j+1
		case most[i+1][j] >= most[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// bedLine is a stretch of the ground as a bed is laid of it: its line between its end lines,
// its bands and their edges; false for one off the ground, within a junction or with nothing
// left between its end lines
func bedLine(n *roads.Network, si int) (*line, []Band, []float64, bool) {
	s := &n.Stretches[si]
	if s.Level != 0 || s.Inner >= 0 {
		return nil, nil, nil, false
	}
	laid := s.Laid()
	if len(laid) < 2 {
		return nil, nil, nil, false
	}
	l := lineOf(xys(laid))
	bands, edges := bandsOf(s.Across)
	if l.total < bedLeast || len(l.pts) < 2 || len(bands) == 0 {
		return nil, nil, nil, false
	}
	return l, bands, edges, true
}

// jointOf is the joint at an end of a stretch, 0 its first: false where the stretch runs on
// into no bed of another stretch there
func jointOf(n *roads.Network, si, e int) (joint, bool) {
	p := &n.Places[n.Stretches[si].Places[e]]
	if p.Kind != roads.Joint || p.Level != 0 || len(p.Ends) != 2 {
		return joint{}, false
	}
	oi, oFirst := -1, false
	for _, x := range p.Ends {
		if x.Stretch != si {
			oi, oFirst = x.Stretch, x.First
		}
	}
	if oi < 0 {
		return joint{}, false
	}
	// told from the stretch of the lower number, so both ends meeting there are told alike
	is, firsts := [2]int{si, oi}, [2]bool{e == 0, oFirst}
	if oi < si {
		is, firsts = [2]int{oi, si}, [2]bool{oFirst, e == 0}
	}
	var (
		at, out [2]xy
		cs      [2]jointSide
		edges   [2][]float64
		bands   [2][]Band
	)
	for k := range 2 {
		l, b, es, ok := bedLine(n, is[k])
		if !ok {
			return joint{}, false
		}
		// the end's place and the way out of the road through it
		if firsts[k] {
			at[k], out[k] = l.frame(0)
			out[k] = out[k].mul(-1)
		} else {
			at[k], out[k] = l.frame(l.total)
		}
		bands[k], edges[k] = b, es
	}
	through := out[0].sub(out[1])
	if through.len() < 0.5 {
		return joint{}, false
	}
	through = through.unit()
	// the first runs the way through where it ends there, the second where it begins there
	against := [2]bool{firsts[0], !firsts[1]}
	for k := range 2 {
		cs[k] = jointAcross(bands[k], edges[k], against[k])
	}
	ea, eb, la, lb, ok := met(cs[0], cs[1])
	if !ok {
		return joint{}, false
	}
	moved, half := 0.0, 0.0
	for k, es := range [2][]float64{ea, eb} {
		for q, x := range es {
			moved = max(moved, math.Abs(x-cs[k].edges[q]))
			half = max(half, math.Abs(x))
		}
	}
	// how far an end line turned onto the one both meet on moves its farthest edge along
	cos := max(-1, min(1, through.dot(out[0])))
	turned := half * math.Sqrt(max(0, 1-cos*cos)) / max(cos, 0.1)
	own := 0
	if is[1] == si {
		own = 1
	}
	j := joint{mid: at[0].add(at[1]).mul(0.5), left: through.left()}
	if against[own] {
		j.left = j.left.mul(-1)
	}
	if m := max(moved, turned); m > 0.005 {
		j.lead = max(jointLeast, min(jointMost, jointAlong*m))
	}
	es, ls := ea, la
	if own == 1 {
		es, ls = eb, lb
	}
	count := len(ls)
	j.edges, j.lifts = make([]float64, count+1), make([]float64, count)
	for k := range count + 1 {
		j.edges[k] = es[k]
		if against[own] {
			j.edges[k] = -es[count-k]
		}
	}
	for k := range count {
		j.lifts[k] = ls[k]
		if against[own] {
			j.lifts[k] = ls[count-1-k]
		}
	}
	return j, true
}

// led is how far a section stands from its own cross-section toward a joint's, 1 on the
// joint's line and 0 as far along from it as the joint leads or farther
func (j *joint) led(d float64) float64 {
	if d <= 0 {
		return 1
	}
	if d >= j.lead {
		return 0
	}
	x := d / j.lead
	return 1 - x*x*(3-2*x)
}

// kerbed are a joint's edges told from the middle of its carriageway, and half the
// carriageway's width
func (j *joint) kerbed(bands []Band) ([]float64, float64) {
	lo, hi := 0, len(bands)
	for k, band := range bands {
		if within(band.Kind) {
			hi = k + 1
		}
	}
	for k := len(bands) - 1; k >= 0; k-- {
		if within(bands[k].Kind) {
			lo = k
		}
	}
	mid := (j.edges[lo] + j.edges[hi]) / 2
	out := make([]float64, len(j.edges))
	for k, e := range j.edges {
		out[k] = e - mid
	}
	return out, (j.edges[hi] - j.edges[lo]) / 2
}
