package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// terraceBankMost is the highest a bank stands over the ground or sinks under it at a
// platform's edge, metres: the rest of a higher step a wall; and bankSquare the side of the
// squares a bank's edges are found by
const (
	terraceBankMost = 4.0
	bankSquare      = 8.0
)

// bankApart is how long a stretch of a platform's edge is at the most between the places its
// bank and its wall are told at, and a plot's paving's edges where a bank reaches them, as far
// apart as the ground's points along the edge stand; bankFootLeast how near its edge a bank's
// foot is at the least to have a row of the ground's points of its own, metres
const (
	bankApart     = 2.0
	bankFootLeast = 0.5
)

// terraceBanks is the open ground beside the platforms banked to their edges: each stretch of a
// platform's edge facing the open ground with the step from the ground to its top at either end,
// each edge of a road's bands with none, and no point of the ground lying farther from an edge's
// step than the slope allows for its distance
type terraceBanks struct {
	edges []bankEdge
	by    map[[2]int32][]int32
	slope float64
}

// bankEdge is a stretch of a platform's edge with the open ground on its right, or of a road's,
// and how far its top stands over the ground at either end, within terraceBankMost
type bankEdge struct {
	a, b   xy
	sa, sb float64
}

// banksOf are the banks of a state's platforms no steeper than slope beside their edges facing
// the open ground where no apron lies, over the ground g, which keeps its own height along the
// edges of the roads' bands; nil where slope is zero
func banksOf(st *terraceState, aprons apronsAt, bands []terraceTri, g func(geom.Vec) float32,
	slope float64) *terraceBanks {
	if slope <= 0 {
		return nil
	}
	b := &terraceBanks{by: map[[2]int32][]int32{}, slope: slope}
	step := func(p xy, pl terracePlane) float64 {
		s := pl.height(p) - float64(g(p.vec()))
		return max(-terraceBankMost, min(terraceBankMost, s))
	}
	for k := range st.platforms {
		p := &st.platforms[k]
		if len(p.rings) == 0 {
			continue
		}
		for _, rs := range p.runs {
			for _, r := range rs {
				if r.side != acrossOpen {
					continue
				}
				path := pieces(r.path, bankApart)
				for q := 1; q < len(path); q++ {
					a, c := xyOf(path[q-1]), xyOf(path[q])
					d := c.sub(a)
					if d.len() == 0 {
						continue
					}
					past := a.add(c).mul(0.5).add(d.unit().left().mul(-2 * apronProbe))
					if _, ok := aprons.at(past.vec()); ok {
						continue
					}
					b.add(bankEdge{a, c, step(a, p.plane), step(c, p.plane)}, nil)
				}
			}
		}
	}
	banked := make(map[[2]int32]bool, len(b.by))
	for sq := range b.by {
		banked[sq] = true
	}
	for _, e := range rimsOf(bands) {
		b.add(bankEdge{a: e[0], b: e[1]}, banked)
	}
	b.order()
	return b
}

// order has every square's edges stand the one whose step lies farthest from the ground first,
// so the nearest binds the ground last
func (b *terraceBanks) order() {
	far := func(i int32) float64 {
		return max(math.Abs(b.edges[i].sa), math.Abs(b.edges[i].sb))
	}
	for _, is := range b.by {
		slices.SortFunc(is, func(i, j int32) int {
			return cmp.Or(cmp.Compare(far(j), far(i)), cmp.Compare(i, j))
		})
	}
}

// rimsOf are the edges of the bands' triangles no two of them share: the roads' edges
func rimsOf(bands []terraceTri) [][2]xy {
	type end [2]int64
	type edge [2]end
	at := func(p xy) end {
		return end{int64(math.Round(p.x * 1000)), int64(math.Round(p.y * 1000))}
	}
	count := map[edge]int{}
	key := func(a, c xy) edge {
		p, q := at(a), at(c)
		if p[0] > q[0] || p[0] == q[0] && p[1] > q[1] {
			p, q = q, p
		}
		return edge{p, q}
	}
	for i := range bands {
		t := &bands[i]
		for k := range 3 {
			count[key(t.at[k], t.at[(k+1)%3])]++
		}
	}
	var out [][2]xy
	for i := range bands {
		t := &bands[i]
		for k := range 3 {
			if a, c := t.at[k], t.at[(k+1)%3]; count[key(a, c)] == 1 {
				out = append(out, [2]xy{a, c})
			}
		}
	}
	return out
}

// pieces is a path with each stretch cut into as few equal pieces as are no longer than most
func pieces(path []geom.Vec, most float64) []geom.Vec {
	var out []geom.Vec
	for q, v := range path {
		if q > 0 {
			a, c := xyOf(path[q-1]), xyOf(v)
			n := int(math.Ceil(c.sub(a).len() / most))
			for s := 1; s < n; s++ {
				out = append(out, a.add(c.sub(a).mul(float64(s)/float64(n))).vec())
			}
		}
		out = append(out, v)
	}
	return out
}

// add files an edge in every square within its reach, of only where those are given: as far as
// any step it may meet makes it bind the ground
func (b *terraceBanks) add(e bankEdge, only map[[2]int32]bool) {
	reach := (max(math.Abs(e.sa), math.Abs(e.sb)) + terraceBankMost) / b.slope
	lo, hi := boxOf([]xy{e.a, e.b})
	x0, x1 := int32(math.Floor((lo.x-reach)/bankSquare)), int32(math.Floor((hi.x+reach)/bankSquare))
	y0, y1 := int32(math.Floor((lo.y-reach)/bankSquare)), int32(math.Floor((hi.y+reach)/bankSquare))
	i := int32(-1)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			if only != nil && !only[[2]int32{x, y}] {
				continue
			}
			if i < 0 {
				i = int32(len(b.edges))
				b.edges = append(b.edges, e)
			}
			b.by[[2]int32{x, y}] = append(b.by[[2]int32{x, y}], i)
		}
	}
}

// at is how far the ground at a place off the platforms is raised over its own, negative sunk
// under it: as near its own as no edge's step stands farther from it than the slope allows for
// the distance, and where two edges ask more than the slope allows between them, as the one
// whose step stands nearer the ground asks: the other's is the wall
func (b *terraceBanks) at(p xy) float64 {
	if b == nil {
		return 0
	}
	v := 0.0
	for _, i := range b.by[[2]int32{int32(math.Floor(p.x / bankSquare)),
		int32(math.Floor(p.y / bankSquare))}] {
		e := &b.edges[i]
		ab := e.b.sub(e.a)
		t := 0.0
		if l2 := ab.dot(ab); l2 > 0 {
			t = max(0, min(1, p.sub(e.a).dot(ab)/l2))
		}
		d := p.sub(e.a.add(ab.mul(t))).len()
		s := e.sa + t*(e.sb-e.sa)
		v = max(s-b.slope*d, min(s+b.slope*d, v))
	}
	return v
}

// feet are the places within lo..hi along the banks' edges, apart metres apart or nearer, at
// each edge and where its bank alone would meet the ground
func (b *terraceBanks) feet(lo, hi xy, apart float64) []geom.Vec {
	if b == nil {
		return nil
	}
	var out []geom.Vec
	in := func(p xy) bool { return p.x >= lo.x && p.y >= lo.y && p.x < hi.x && p.y < hi.y }
	seen := map[int32]bool{}
	x0, x1 := int32(math.Floor(lo.x/bankSquare)), int32(math.Floor(hi.x/bankSquare))
	y0, y1 := int32(math.Floor(lo.y/bankSquare)), int32(math.Floor(hi.y/bankSquare))
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, i := range b.by[[2]int32{x, y}] {
				if seen[i] {
					continue
				}
				seen[i] = true
				e := &b.edges[i]
				d := e.b.sub(e.a)
				out0 := d.unit().left().mul(-1)
				n := int(math.Ceil(d.len() / apart))
				for s := range n + 1 {
					t := float64(s) / float64(n)
					at := e.a.add(d.mul(t))
					w := math.Abs(e.sa+t*(e.sb-e.sa)) / b.slope
					if w < bankFootLeast {
						continue
					}
					if foot := at.add(out0.mul(w)); in(foot) {
						out = append(out, foot.vec())
					}
				}
			}
		}
	}
	return out
}

// Bank is how far the ground at a place off the platforms and the aprons is raised over its own
// to bank it to the platforms' edges, metres, negative where it is sunk under it; zero where
// Terrace was told no bank.
func (o *On) Bank(at geom.Vec) float32 { return float32(o.banks.at(xyOf(at))) }

// BankFeet are the places within a box, apart metres apart or nearer along the platforms'
// edges, where a platform's bank meets the ground.
func (o *On) BankFeet(box geom.AABB, apart float32) []geom.Vec {
	return o.banks.feet(xyOf(box.TopLeft), xyOf(box.BottomRight), float64(apart))
}
