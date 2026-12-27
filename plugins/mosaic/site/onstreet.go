package site

import (
	"math"
	"slices"
)

// A footway along a street, metres but the turn: how far its edge lies from the street's to be
// part of its cross-section at the most, the least cosine between their ways, and how far along
// the footway its own heights come back where it leaves the street.
const (
	streetJoin  = 3.0
	streetAlong = 0.866 // cos 30°
	streetBlend = 5.0
)

// streetEdge is a stretch of a carriageway's bed's edge: how high its surface stands at either
// end, and how high a kerb stands over it there
type streetEdge struct {
	a, b   xy
	za, zb float64
	kerb   float64
}

// streets are the edges of the carriageways' beds, found by squares of rimSquare
type streets struct {
	by map[[2]int32][]streetEdge
}

// Alongside reports whether a footway's section is a part of a street's cross-section or lies
// on the surface the kerbs and the squares span, its way drawn as the pavement.
func (b *Bed) Alongside(i int) bool {
	return i < len(b.alongside) && b.alongside[i] >= 0 || b.Sections[i].trodden
}

// streetsOf are the walking edges of the beds of the network's stretches and junctions'
// corners: either side's pavement's outer edge where it has one, else its carriageway's, a
// kerb over it there
func (o *On) streetsOf() *streets {
	s := &streets{by: map[[2]int32][]streetEdge{}}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Footway >= 0 || len(b.Bands) == 0 {
			continue
		}
		for side := range 2 {
			j, band, kerb, ok := walkingEdge(b, side)
			if !ok {
				continue
			}
			for i := 1; i < len(b.Sections); i++ {
				p, q := &b.Sections[i-1], &b.Sections[i]
				e := streetEdge{a: xyOf(p.At[j]), b: xyOf(q.At[j]),
					za:   float64(p.Height + p.Tilt(j) + lifted(b, i-1, band)),
					zb:   float64(q.Height + q.Tilt(j) + lifted(b, i, band)),
					kerb: kerb}
				s.put(e)
			}
		}
	}
	return s
}

func (s *streets) put(e streetEdge) {
	lo, hi := boxOf([]xy{e.a, e.b})
	x0, x1 := int32(math.Floor(lo.x/rimSquare)), int32(math.Floor(hi.x/rimSquare))
	y0, y1 := int32(math.Floor(lo.y/rimSquare)), int32(math.Floor(hi.y/rimSquare))
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			s.by[[2]int32{x, y}] = append(s.by[[2]int32{x, y}], e)
		}
	}
}

// walkingEdge is where a street's walk ends on a side, 0 its right, 1 its left: the edge's
// number among its sections' places, the band within it and how high a kerb stands over that
// band there; its pavement's outer edge, none, else its carriageway's, the lane's kerb. A
// junction's corner runs from its outer edge, its right, in to the kerb its left lies on.
func walkingEdge(b *Bed, side int) (edge, band int, kerb float64, ok bool) {
	if b.Junction >= 0 {
		if side == 1 {
			return 0, 0, 0, false
		}
		for j := range b.Bands {
			if b.Bands[j].Kind == Pavement {
				return j, j, 0, true
			}
		}
		last := len(b.Bands)
		return last, last - 1, terraceKerb, true
	}
	c0, c1 := b.Carriageway()
	if c0 < 0 {
		return 0, 0, 0, false
	}
	if side == 0 {
		for j := 0; j < c0; j++ {
			if b.Bands[j].Kind == Pavement {
				return j, j, 0, true
			}
		}
		return c0, c0, kerbOf(b, c0), true
	}
	for j := len(b.Bands) - 1; j > c1; j-- {
		if b.Bands[j].Kind == Pavement {
			return j + 1, j, 0, true
		}
	}
	return c1 + 1, c1, kerbOf(b, c1), true
}

// besideFootways has a street's bands past its walking edge give way at each section where a
// footway along it is a part of its cross-section: no verge of its own toward it
func (o *On) besideFootways() {
	walks := &streets{by: map[[2]int32][]streetEdge{}}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Footway < 0 || b.alongside == nil {
			continue
		}
		w := walkOf(b.Bands)
		for i, side := range b.alongside {
			if side >= 0 && i < len(b.Sections) {
				p := xyOf(b.Sections[i].At[w+side])
				walks.put(streetEdge{a: p, b: p})
			}
		}
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Footway >= 0 || len(b.Bands) == 0 {
			continue
		}
		for side := range 2 {
			j, _, _, ok := walkingEdge(b, side)
			if !ok {
				continue
			}
			for i := range b.Sections {
				at := b.Sections[i].At
				outer := at[0]
				if side == 1 {
					outer = at[len(at)-1]
				}
				if !walks.near(xyOf(at[j]), streetJoin+xyOf(outer).sub(xyOf(at[j])).len()) {
					continue
				}
				if side == 0 {
					for k := 0; k < j; k++ {
						at[k] = at[j]
					}
				} else {
					for k := j + 1; k < len(at); k++ {
						at[k] = at[j]
					}
				}
			}
		}
	}
}

// near reports whether a place of a walk lies within a reach of a place
func (s *streets) near(p xy, reach float64) bool {
	x0, y0 := int32(math.Floor(p.x/rimSquare)), int32(math.Floor(p.y/rimSquare))
	k := int32(math.Ceil(reach / rimSquare))
	for x := x0 - k; x <= x0+k; x++ {
		for y := y0 - k; y <= y0+k; y++ {
			for _, e := range s.by[[2]int32{x, y}] {
				if e.a.sub(p).len() <= reach {
					return true
				}
			}
		}
	}
	return false
}

// along is the height a walk beside a street stands at, its edge at a place going a way: the
// street's edge nearest within streetJoin running along it, any way where way is zero, its
// surface and its kerb there and how far it lies; false where none is
func (s *streets) along(p, way xy) (float64, float64, bool) {
	if s == nil {
		return 0, 0, false
	}
	best, z := streetJoin, 0.0
	found := false
	x0, y0 := int32(math.Floor(p.x/rimSquare)), int32(math.Floor(p.y/rimSquare))
	for x := x0 - 1; x <= x0+1; x++ {
		for y := y0 - 1; y <= y0+1; y++ {
			for _, e := range s.by[[2]int32{x, y}] {
				ab := e.b.sub(e.a)
				l := ab.len()
				if l == 0 || way != (xy{}) && math.Abs(ab.dot(way))/l < streetAlong {
					continue
				}
				d := segDist(p, e.a, e.b)
				if d >= best {
					continue
				}
				t := math.Max(0, math.Min(1, p.sub(e.a).dot(ab)/(l*l)))
				best, z, found = d, e.za+(e.zb-e.za)*t+e.kerb, true
			}
		}
	}
	return z, best, found
}

// alongStreet has a footway's heights at its stations take the street's it runs beside, its walk as
// high as the street's edge with its kerb, its own heights coming back over streetBlend along
// it where it leaves the street; and says at each station which side of it the street lies on,
// 0 its right, 1 its left, -1 none, and how far from its walk the street's edge lies
func alongStreet(l *line, along, heights, edges []float64, w int, lift float64,
	s *streets, keep func(i int) bool) (sides []int, gaps []float64) {
	n := len(along)
	delta := make([]float64, n)
	on := make([]bool, n)
	sides, gaps = make([]int, n), make([]float64, n)
	for i, a := range along {
		sides[i] = -1
		if !keep(i) {
			continue
		}
		at, dir := l.frame(a)
		for side, edge := range [2]float64{edges[w], edges[w+1]} {
			if z, d, ok := s.along(at.add(dir.left().mul(edge)), dir); ok {
				delta[i], on[i], sides[i], gaps[i] = z-lift-heights[i], true, side, d
				break
			}
		}
	}
	held := slices.Clone(on)
	for i, a := range along {
		if on[i] || !keep(i) {
			continue
		}
		// still within reach of a street, whichever way it turns: no step away from it yet
		at, dir := l.frame(a)
		for _, edge := range [2]float64{edges[w], edges[w+1]} {
			if z, _, ok := s.along(at.add(dir.left().mul(edge)), xy{}); ok {
				delta[i], held[i] = z-lift-heights[i], true
				break
			}
		}
	}
	for i := range n {
		if held[i] || !keep(i) {
			continue
		}
		// the nearest station along the street, its difference fading over streetBlend
		near, d := -1, streetBlend
		for k := range n {
			if held[k] && math.Abs(along[k]-along[i]) < d {
				near, d = k, math.Abs(along[k]-along[i])
			}
		}
		if near >= 0 {
			delta[i] = delta[near] * (1 - d/streetBlend)
		}
	}
	for i := range heights {
		heights[i] += delta[i]
	}
	return sides, gaps
}

// beside is the height of the street's walk nearest a place within reach of it, its kerb with
// it, and how far it lies; false where none does
func (s *streets) beside(p xy, reach float64) (float64, float64, bool) {
	best, z := reach, 0.0
	found := false
	x0, y0 := int32(math.Floor(p.x/rimSquare)), int32(math.Floor(p.y/rimSquare))
	k := int32(math.Ceil(reach / rimSquare))
	for x := x0 - k; x <= x0+k; x++ {
		for y := y0 - k; y <= y0+k; y++ {
			for _, e := range s.by[[2]int32{x, y}] {
				ab := e.b.sub(e.a)
				l := ab.len()
				d := segDist(p, e.a, e.b)
				if l == 0 || d >= best {
					continue
				}
				t := math.Max(0, math.Min(1, p.sub(e.a).dot(ab)/(l*l)))
				best, z, found = d, e.za+(e.zb-e.za)*t+e.kerb, true
			}
		}
	}
	return z, best, found
}
