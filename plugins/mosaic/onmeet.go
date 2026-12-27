package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// How far off the edge of another's ground a ground meeting it at its height is back at its
// own: at the least, a metre of the difference, and at the most; and how near the firmest of
// its owner's grounds at its place a corner stands to go with it, metres.
const (
	flushWide  float32 = 1
	flushRun   float32 = 4
	flushReach         = flushRun * flushSoft
	flushSame  float32 = 0.005
)

// rim is an edge of a road's ground where a firmer of its kinds ends: its ends and how high
// the firmer stands at them, the way out of it, whose, and how firmly the kinds either side
// of it hold
type rim struct {
	a, b     geom.Vec
	za, zb   float32
	out      geom.Vec
	owner    int32
	in, past int
}

// off is how far a place lies off a rim, and how far along it the nearest of it, 0 to 1
func (e *rim) off(at geom.Vec) (far, along float32) {
	d, p := e.b.Sub(e.a), at.Sub(e.a)
	along = min(max((p.X*d.X+p.Y*d.Y)/(d.X*d.X+d.Y*d.Y), 0), 1)
	return f32.Hypot(p.X-d.X*along, p.Y-d.Y*along), along
}

// rims are the roads' rims, found by place
type rims struct {
	of    []rim
	by    map[[2]int32][]int32
	told  []int32
	round int32
}

func rimCell(x, y float32) [2]int32 {
	return [2]int32{int32(math.Floor(float64(x / onSide))),
		int32(math.Floor(float64(y / onSide)))}
}

// rimsOf are the rims of the roads' holdings, spans telling which are each owner's
func rimsOf(holds []holding, spans [][2]int) *rims {
	type side struct {
		hold   int
		za, zb float32
	}
	type edge struct {
		sides [2]side
		done  bool
	}
	// an edge told from its lesser end, the holding left of it the first of its two sides
	keyed := func(h *holding, q int) (k [4]float32, za, zb float32, s int) {
		a, b := h.ring[q], h.ring[(q+1)%3]
		za, zb = h.high[q], h.high[(q+1)%3]
		if b.X < a.X || b.X == a.X && b.Y < a.Y {
			a, b, za, zb, s = b, a, zb, za, 1
		}
		return [4]float32{a.X, a.Y, b.X, b.Y}, za, zb, s
	}
	r := &rims{by: map[[2]int32][]int32{}}
	for o, span := range spans {
		edges := map[[4]float32]*edge{}
		for i := span[0]; i < span[1]; i++ {
			for q := range 3 {
				k, za, zb, s := keyed(&holds[i], q)
				e := edges[k]
				if e == nil {
					e = &edge{}
					edges[k] = e
				}
				if holds[i].hold > e.sides[s].hold {
					e.sides[s] = side{holds[i].hold, za, zb}
				}
			}
		}
		for i := span[0]; i < span[1]; i++ {
			for q := range 3 {
				k, _, _, _ := keyed(&holds[i], q)
				e := edges[k]
				if e.done || e.sides[0].hold == e.sides[1].hold {
					continue
				}
				e.done = true
				in := 0
				if e.sides[1].hold > e.sides[0].hold {
					in = 1
				}
				a, b := geom.NewVec(k[0], k[1]), geom.NewVec(k[2], k[3])
				d := b.Sub(a)
				long := f32.Hypot(d.X, d.Y)
				out := geom.NewVec(-d.Y/long, d.X/long)
				if in == 0 {
					out = mul(out, -1)
				}
				from := rimCell(min(a.X, b.X), min(a.Y, b.Y))
				to := rimCell(max(a.X, b.X), max(a.Y, b.Y))
				for x := from[0]; x <= to[0]; x++ {
					for y := from[1]; y <= to[1]; y++ {
						r.by[[2]int32{x, y}] = append(r.by[[2]int32{x, y}], int32(len(r.of)))
					}
				}
				r.of = append(r.of, rim{a: a, b: b, za: e.sides[in].za, zb: e.sides[in].zb,
					out: out, owner: int32(o), in: e.sides[in].hold, past: e.sides[1-in].hold})
			}
		}
	}
	r.told = make([]int32, len(r.of))
	return r
}

// near adds to into the rims of others than owner o within flushReach of a box
func (r *rims) near(lo, hi geom.Vec, o int, into []int32) []int32 {
	r.round++
	lo = geom.NewVec(lo.X-flushReach, lo.Y-flushReach)
	hi = geom.NewVec(hi.X+flushReach, hi.Y+flushReach)
	from, to := rimCell(lo.X, lo.Y), rimCell(hi.X, hi.Y)
	for x := from[0]; x <= to[0]; x++ {
		for y := from[1]; y <= to[1]; y++ {
			for _, i := range r.by[[2]int32{x, y}] {
				e := &r.of[i]
				if r.told[i] == r.round || int(e.owner) == o {
					continue
				}
				r.told[i] = r.round
				if max(e.a.X, e.b.X) >= lo.X && min(e.a.X, e.b.X) <= hi.X &&
					max(e.a.Y, e.b.Y) >= lo.Y && min(e.a.Y, e.b.Y) <= hi.Y {
					into = append(into, i)
				}
			}
		}
	}
	return into
}

// lift is how much a place of a ground of a hold, z high, is raised to meet the nearest of
// the rims it is cut to: all the difference on the rim, none flushWide off it or flushRun
// times the difference, nothing where [flush] tells the two stand apart
func (r *rims) lift(firm []int32, at geom.Vec, z float32, hold int) float32 {
	best, to, in := flushReach, float32(0), 0
	for _, i := range firm {
		e := &r.of[i]
		if far, along := e.off(at); far < best {
			best, to, in = far, e.za+(e.zb-e.za)*along, e.in
		}
	}
	by := to - z
	if in == 0 || !flush(hold, in, f32.Abs(by)) {
		return 0
	}
	if wide := max(flushWide, flushRun*f32.Abs(by)); best < wide {
		return by * (1 - best/wide)
	}
	return 0
}

// part parts the pieces of a triangle of a ground of a hold where each rim it is cut to is as
// far off as the ground is back at its own height, own the triangle
func (r *rims) part(pieces [][]clearVertex, firm []int32, own *holding,
	hold int) [][]clearVertex {
	for _, i := range firm {
		e := &r.of[i]
		most := float32(-1)
		for _, by := range [2]float32{e.za - own.height(e.a), e.zb - own.height(e.b)} {
			if flush(hold, e.in, f32.Abs(by)) {
				most = max(most, f32.Abs(by))
			}
		}
		if most < flushSame {
			continue
		}
		wide := max(flushWide, flushRun*most)
		a, b := e.a.Add(mul(e.out, wide)), e.b.Add(mul(e.out, wide))
		lo := geom.NewVec(min(e.a.X, e.b.X, a.X, b.X), min(e.a.Y, e.b.Y, a.Y, b.Y))
		hi := geom.NewVec(max(e.a.X, e.b.X, a.X, b.X), max(e.a.Y, e.b.Y, a.Y, b.Y))
		var next [][]clearVertex
		for _, piece := range pieces {
			reach := false
			for _, v := range piece {
				reach = reach || v[0] >= lo.X && v[0] <= hi.X && v[1] >= lo.Y && v[1] <= hi.Y
			}
			left, right := piece, []clearVertex(nil)
			if reach {
				left, right = partedBy(piece, a, b)
			}
			if len(left) < 3 || len(right) < 3 || spread(left) < cutLeast ||
				spread(right) < cutLeast {
				next = append(next, piece)
				continue
			}
			next = append(next, left, right)
		}
		pieces = next
	}
	return pieces
}
