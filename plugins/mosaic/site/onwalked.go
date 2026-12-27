package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
)

// How what is walked and the ground by the roads are laid as one surface, metres: how far
// from a kerb or a square's edge they lie wholly as it tells, how far off they are their own
// again, how far from what it tells a place stands at the most to be wholly its and to be
// its at all, the side of the squares the edges are found by, and how much a slope the
// edges do not tell is held level, square metres.
const (
	walkedWhole  = 3.0
	walkedReach  = 8.0
	walkedOwn    = 1.0
	walkedMost   = 2.0
	walkedSquare = 8.0
	walkedLevel  = 0.01
)

// spanLine is a stretch of an edge and what it tells at either end
type spanLine struct {
	a, b   xy
	va, vb float64
}

// span is a surface spanned between edges: at each as it tells, between them the plane
// nearest what they tell there, the nearer weighing the more, level where they tell no slope
// and never past what any of them tells
type span struct {
	lines []spanLine
	by    map[[2]int32][]int32
}

func spanAt(p xy) [2]int32 {
	return [2]int32{int32(math.Floor(p.x / walkedSquare)), int32(math.Floor(p.y / walkedSquare))}
}

func (w *span) add(a, b geom.Vec, va, vb float64) {
	l := spanLine{xyOf(a), xyOf(b), va, vb}
	if l.b.sub(l.a).len() < 1e-6 {
		return
	}
	i := int32(len(w.lines))
	w.lines = append(w.lines, l)
	lo, hi := spanAt(xy{min(l.a.x, l.b.x), min(l.a.y, l.b.y)}),
		spanAt(xy{max(l.a.x, l.b.x), max(l.a.y, l.b.y)})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			w.by[[2]int32{x, y}] = append(w.by[[2]int32{x, y}], i)
		}
	}
}

// at is what the surface tells at a place, and how much of the place is its: all within
// walkedWhole of an edge telling no farther than walkedOwn from ref there, none walkedReach
// off every edge or walkedMost from what each tells
func (w *span) at(p xy, ref float64) (v, share float64) {
	if w == nil {
		return ref, 0
	}
	smooth := func(u float64) float64 {
		u = max(0, min(1, u))
		return u * u * (3 - 2*u)
	}
	// the sums of the plane's least squares about the place: the weights, and each with
	// what is told
	var s, sx, sy, sxx, sxy, syy, sv, sxv, syv float64
	least, most := math.Inf(1), math.Inf(-1)
	lo, hi := spanAt(xy{p.x - walkedReach, p.y - walkedReach}),
		spanAt(xy{p.x + walkedReach, p.y + walkedReach})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, i := range w.by[[2]int32{x, y}] {
				l := &w.lines[i]
				d := l.b.sub(l.a)
				long := d.len()
				t := max(0, min(1, (p.sub(l.a).x*d.x+p.sub(l.a).y*d.y)/(long*long)))
				q := l.a.add(d.mul(t))
				// a line lies in every square its box does: told in its nearest place's alone
				if spanAt(q) != [2]int32{x, y} {
					continue
				}
				far := p.sub(q).len()
				if far >= walkedReach {
					continue
				}
				told := l.va + t*(l.vb-l.va)
				level := 1 - smooth((math.Abs(told-ref)-walkedOwn)/(walkedMost-walkedOwn))
				if level <= 0 {
					continue
				}
				near := 1 - smooth((far-walkedWhole)/(walkedReach-walkedWhole))
				share = max(share, level*near)
				level *= near * long / 3
				for _, k := range [3]struct {
					at xy
					v  float64
				}{{q, told}, {l.a, l.va}, {l.b, l.vb}} {
					least, most = min(least, k.v), max(most, k.v)
					e := k.at.sub(p)
					off := e.len()
					by := level / (off*off*off + 1e-6)
					s, sx, sy = s+by, sx+by*e.x, sy+by*e.y
					sxx, sxy, syy = sxx+by*e.x*e.x, sxy+by*e.x*e.y, syy+by*e.y*e.y
					sv, sxv, syv = sv+by*k.v, sxv+by*e.x*k.v, syv+by*e.y*k.v
				}
			}
		}
	}
	if s == 0 {
		return ref, 0
	}
	sxx, syy = sxx+walkedLevel*s, syy+walkedLevel*s
	det := s*(sxx*syy-sxy*sxy) - sx*(sx*syy-sxy*sy) + sy*(sx*sxy-sxx*sy)
	if math.Abs(det) < 1e-12*s*sxx*syy {
		return sv / s, share
	}
	// no farther than the edges tell: a plane led on past them all tells what none does
	v = (sv*(sxx*syy-sxy*sxy) - sx*(sxv*syy-sxy*syv) + sy*(sxv*sxy-sxx*syv)) / det
	return max(least, min(most, v)), share
}

// kerbs are the places of a bed's section its carriageway ends at, its right and its left; a
// corner's its kerb alone, the other -1; ok false of a footway's bed
func (b *Bed) kerbs() (right, left int, ok bool) {
	right, left = -1, -1
	for j, band := range b.Bands {
		if within(band.Kind) {
			if right < 0 {
				right = j
			}
			left = j + 1
		}
	}
	if right >= 0 {
		return right, left, true
	}
	if b.Junction >= 0 {
		// a corner's bands run from its outer edge in to the kerb
		return len(b.Bands), -1, true
	}
	return 0, 0, false
}

// past is the band of a bed standing at a place of its section on the side away from the
// carriageway, the nearest band where none does
func (b *Bed) past(right, left, j int) int {
	last := len(b.Bands) - 1
	switch {
	case j <= right:
		return max(0, min(j, right-1, last))
	case left >= 0 && j == left:
		return min(left, last)
	case left >= 0 && j > left:
		return min(j-1, last)
	}
	return max(0, min(j, last))
}

// troddenOf is the surface what is walked lies on by the roads, spanned between the beds'
// kerbs' tops and the squares' edges, each telling its height: a carriageway's edge with no
// kerb over it tells nothing of what is walked
func (o *On) troddenOf() *span {
	w := &span{by: map[[2]int32][]int32{}}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		right, left, ok := b.kerbs()
		if !ok || b.Flight() || len(b.Bands) == 0 {
			continue
		}
		kerb := func(i, j int) float32 { return lifted(b, i, b.past(right, left, j)) }
		top := func(i, j int) float64 {
			s := &b.Sections[i]
			return float64(s.Height + s.Tilt(j) + kerb(i, j))
		}
		for i := 1; i < len(b.Sections); i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			for _, j := range [2]int{right, left} {
				if j >= 0 && j < len(a.At) && j < len(c.At) && kerb(i-1, j)+kerb(i, j) > 0 {
					w.add(a.At[j], c.At[j], top(i-1, j), top(i, j))
				}
			}
		}
	}
	o.squared(w, nil)
	return w
}

// squared adds the squares' and the car parks' edges to a surface, each telling its height,
// over the ground where one is told. A building's ground tells nothing: the ground runs to
// its wall as it lies.
func (o *On) squared(w *span, ground func(geom.Vec) float32) {
	for pi := range o.Plazas {
		p := &o.Plazas[pi]
		if p.Kind == Building || len(p.Heights) != len(p.Outline) {
			continue
		}
		told := func(i int) float64 {
			if ground == nil {
				return float64(p.Heights[i])
			}
			return float64(p.Heights[i] - ground(p.Outline[i]))
		}
		for i, a := range p.Outline {
			k := (i + 1) % len(p.Outline)
			w.add(a, p.Outline[k], told(i), told(k))
		}
	}
}

// tiedOf is the surface the ground lies on by the roads, spanned between the beds' outer
// edges and the squares' edges, each telling how far over the ground it stands
func (o *On) tiedOf(ground func(geom.Vec) float32) *span {
	w := &span{by: map[[2]int32][]int32{}}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		last := len(b.Bands)
		if b.Flight() || last == 0 {
			continue
		}
		edge := func(i, j int) float64 {
			s := &b.Sections[i]
			return float64(s.Height + s.Tilt(j) + lifted(b, i, min(j, last-1)) - ground(s.At[j]))
		}
		for i := 1; i < len(b.Sections); i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			if len(a.At) <= last || len(c.At) <= last {
				continue
			}
			for _, j := range [2]int{0, last} {
				// a corner's last place is its kerb
				if j == 0 || b.Junction < 0 {
					w.add(a.At[j], c.At[j], edge(i-1, j), edge(i, j))
				}
			}
		}
	}
	o.squared(w, ground)
	return w
}

// walk lays the footways on the surface the roads' kerbs and the squares' edges span: each
// place of a footway's section within the surface's reach, its way with no kerb of its own
// there. A flight keeps its treads, a section laid flat by a plaza its plane.
func (o *On) walk() {
	w := o.troddenOf()
	if len(w.lines) == 0 {
		return
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if _, _, kerbed := b.kerbs(); kerbed || b.Flight() || len(b.Bands) == 0 {
			continue
		}
		for i := range b.Sections {
			s := &b.Sections[i]
			mid := xyOf(s.At[0]).add(xyOf(s.At[len(s.At)-1])).mul(0.5)
			_, whole := w.at(mid, float64(s.Height))
			s.trodden = whole >= 1 || s.flat >= 1
			if whole *= float64(1 - s.flat); whole == 0 {
				continue
			}
			tilts := make([]float32, len(s.At))
			lifts := make([]float32, len(b.Bands))
			for j := range lifts {
				lifts[j] = lifted(b, i, j) * float32(1-whole)
			}
			for j, at := range s.At {
				own := float64(s.Height + s.Tilt(j))
				z, _ := w.at(xyOf(at), own)
				tilts[j] = s.Tilt(j) + float32(whole*(z-own))
			}
			s.Tilts, s.Lifts = tilts, lifts
		}
	}
}

// Ground is the height of the ground at a place standing h high as it lies by the roads: as
// far over itself as the edge of a road's ground or a square's stands within 3 m of one, its
// own again 8 m off.
func (o *On) Ground(at geom.Vec, h float32) float32 {
	if o == nil || o.tied == nil {
		return h
	}
	over, share := o.tied.at(xyOf(at), 0)
	return h + float32(share*over)
}
