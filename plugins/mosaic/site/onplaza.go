package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A plaza, metres but the climb, a rise a metre along: the least ground one covers, how near a
// corner of it the edge it meets lies, how far apart its corners stand along such an edge at
// the most and how near two of them are one, how steep it lies at the most, and how far round
// its outline from a corner on an edge it comes back to its own plane.
const (
	plazaLeast = 4.0
	plazaMeets = 2.0
	plazaApart = 4.0
	plazaNear  = 0.05
	plazaGrade = 0.04
	plazaBlend = 10.0
)

// A car park's bays, metres: how wide one is and how long, how wide the aisle between two rows
// of them, how far in from the car park's edge a bay's line ends, and how long the pieces are
// a line is told in.
const (
	bayWide  = 2.5
	bayLong  = 5.0
	bayAisle = 6.0
	bayIn    = 0.3
	bayPiece = 1.25
)

// Plaza is a square, a car park or the ground under a building as it is drawn: its outline, the
// area on its left, how high it stands at each corner of it, and its ground cut into triangles.
type Plaza struct {
	// Square is the square of the network it is, Park the car park, Building the building of
	// On.Buildings it lies under; -1, what it is not.
	Square, Park, Building int
	Kind                   Kind
	Outline                []geom.Vec
	Heights                []float32
	// Middle is its ground in triangles, Highs how high each stands at its corners.
	Middle [][3]geom.Vec
	Highs  [][3]float32
	// Bays are the lines between a car park's bays, each from end to end.
	Bays [][2]geom.Vec
}

// plazas lays the network's squares and car parks, each corner near an edge of something
// walked on it and as high
func (o *On) plazas(n *roads.Network, g func(xy) float32, r *rims) {
	for q := range n.Squares {
		if p, ok := plazaOf(n.Squares[q].Outline, Square, g, r); ok {
			p.Square, p.Park, p.Building = q, -1, -1
			o.Plazas = append(o.Plazas, p)
		}
	}
	for q := range n.Parks {
		if p, ok := plazaOf(n.Parks[q].Outline, CarPark, g, r); ok {
			p.Square, p.Park, p.Building = -1, q, -1
			p.Bays = baysOf(n.Parks[q].Outline)
			o.Plazas = append(o.Plazas, p)
		}
	}
}

// plaza adds a plaza's outline as edges a footway may end on
func (r *rims) plaza(p *Plaza) {
	for k, a := range p.Outline {
		l := (k + 1) % len(p.Outline)
		r.add(a, p.Outline[l], p.Heights[k], p.Heights[l])
	}
}

// holds reports whether a place lies on the plaza, or within a reach of its outline
func (p *Plaza) holds(at xy, reach float64) bool {
	ring := xys(p.Outline)
	if inside(ring, at) {
		return true
	}
	for i, a := range ring {
		if segDist(at, a, ring[(i+1)%len(ring)]) <= reach {
			return true
		}
	}
	return false
}

// seated draws the beds that run onto a plaza onto its ground: a section on one stands as high
// as it at each of its places, the bed coming to that over plazaBlend, an end off it kept
func (o *On) seated() {
	if len(o.Plazas) == 0 {
		return
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		n, last := len(b.Sections), len(b.Bands)
		w := -1
		for j, band := range b.Bands {
			if within(band.Kind) && (w < 0 || band.To-band.From > b.Bands[w].To-b.Bands[w].From) {
				w = j
			}
		}
		if n < 2 || w < 0 {
			continue
		}
		mid := func(i int) xy {
			s := &b.Sections[i]
			return xyOf(s.At[0]).add(xyOf(s.At[last])).mul(0.5)
		}
		on := make([]*Plaza, n)
		any := false
		for i := range b.Sections {
			for q := range o.Plazas {
				if p := &o.Plazas[q]; p.holds(mid(i), plazaNear) {
					on[i], any = p, true
					break
				}
			}
		}
		if !any {
			continue
		}
		along := make([]float64, n)
		for i := 1; i < n; i++ {
			along[i] = along[i-1] + mid(i).sub(mid(i-1)).len()
		}
		// how far off its own height a section stands: on a plaza as the plaza, beyond by the
		// nearest that is, the less the farther and none at an end
		off := make([]float64, n)
		for i := range b.Sections {
			if on[i] != nil {
				s := &b.Sections[i]
				off[i] = float64(on[i].Height(mid(i).placed()) - s.Height - lifted(b, i, w))
			}
		}
		for i := range b.Sections {
			if on[i] != nil {
				continue
			}
			near := math.Inf(1)
			for j := range b.Sections {
				if d := math.Abs(along[j] - along[i]); on[j] != nil && d < near {
					near = d
					reach := plazaBlend
					for _, e := range [2]int{0, n - 1} {
						if on[e] == nil {
							reach = math.Min(reach, math.Abs(along[e]-along[j]))
						}
					}
					off[i] = 0
					if reach > 0 {
						off[i] = off[j] * math.Max(0, 1-d/reach)
					}
				}
			}
		}
		for i := range b.Sections {
			s := &b.Sections[i]
			s.Height += float32(off[i])
			if on[i] == nil {
				continue
			}
			s.Tilts = make([]float32, len(s.At))
			for j, at := range s.At {
				s.Tilts[j] = on[i].Height(at) - s.Height - lifted(b, i, w)
			}
		}
	}
}

// plazaCorner is a corner of a plaza's outline: where, how high, and whether on an edge met
type plazaCorner struct {
	at  xy
	z   float64
	met bool
}

// plazaOf is an outline turning left as a plaza: a plane over the ground under it, no steeper
// than plazaGrade, its corners by an edge of something walked on that edge and as high
func plazaOf(outline []geom.Vec, kind Kind, g func(xy) float32, r *rims) (Plaza, bool) {
	ring := xys(outline)
	if len(ring) < 3 || math.Abs(area(ring))/2 < plazaLeast {
		return Plaza{}, false
	}
	on := func(p xy) plazaCorner {
		if e, _, ok := r.near(p, plazaMeets); ok {
			at, z := e.by(p)
			return plazaCorner{at, z, true}
		}
		return plazaCorner{p, float64(g(p)), false}
	}
	var cs []plazaCorner
	put := func(c plazaCorner) {
		if len(cs) == 0 || c.at.sub(cs[len(cs)-1].at).len() > plazaNear {
			cs = append(cs, c)
		}
	}
	for i, p := range ring {
		a, b := on(p), on(ring[(i+1)%len(ring)])
		put(a)
		// a corner every few metres of an edge: on what the edge meets where both its ends
		// do, and its bank out to the ground told as often
		d := b.at.sub(a.at)
		parts := int(math.Ceil(d.len() / plazaApart))
		for q := 1; q < parts; q++ {
			at := a.at.add(d.mul(float64(q) / float64(parts)))
			if c := on(at); c.met && a.met && b.met {
				put(c)
			} else {
				put(plazaCorner{at, float64(g(at)), false})
			}
		}
	}
	if n := len(cs); n > 1 && cs[0].at.sub(cs[n-1].at).len() <= plazaNear {
		cs = cs[:n-1]
	}
	if len(cs) < 3 {
		return Plaza{}, false
	}
	plane := plazaPlane(cs)
	// a corner not on an edge lies on the plane, drawn off it by the nearest that is
	n := len(cs)
	high := make([]float64, n)
	for i, c := range cs {
		high[i] = c.z
		if c.met {
			continue
		}
		high[i] = plane(c.at)
		for way := -1; way <= 1; way += 2 {
			far := 0.0
			for k, j := 1, i; k < n && far < plazaBlend; k++ {
				next := ((j+way)%n + n) % n
				far += cs[next].at.sub(cs[j].at).len()
				j = next
				if cs[j].met && far < plazaBlend {
					off := (cs[j].z - plane(cs[j].at)) * (1 - far/plazaBlend)
					if math.Abs(off) > math.Abs(high[i]-plane(c.at)) {
						high[i] = plane(c.at) + off
					}
					break
				}
			}
		}
	}
	p := Plaza{Kind: kind}
	at := map[geom.Vec]float32{}
	for i, c := range cs {
		v := c.at.placed()
		p.Outline, p.Heights = append(p.Outline, v), append(p.Heights, float32(high[i]))
		at[v] = float32(high[i])
	}
	p.Middle = fanOf(p.Outline, nil)
	if len(p.Middle) == 0 {
		return Plaza{}, false
	}
	for _, tr := range p.Middle {
		var hs [3]float32
		for q, v := range tr {
			h, ok := at[v]
			if !ok {
				h = float32(plane(xyOf(v)))
			}
			hs[q] = h
		}
		p.Highs = append(p.Highs, hs)
	}
	return p, true
}

// plazaPlane is the plane nearest a plaza's corners, those on an edge weighing more, no steeper
// than plazaGrade
func plazaPlane(cs []plazaCorner) func(xy) float64 {
	var mid xy
	var mean, sum float64
	weigh := func(c plazaCorner) float64 {
		if c.met {
			return 4
		}
		return 1
	}
	for _, c := range cs {
		w := weigh(c)
		mid, mean, sum = mid.add(c.at.mul(w)), mean+c.z*w, sum+w
	}
	mid, mean = mid.mul(1/sum), mean/sum
	var xx, xy2, yy, xz, yz float64
	for _, c := range cs {
		w, d, z := weigh(c), c.at.sub(mid), c.z-mean
		xx, xy2, yy = xx+w*d.x*d.x, xy2+w*d.x*d.y, yy+w*d.y*d.y
		xz, yz = xz+w*d.x*z, yz+w*d.y*z
	}
	var a, b float64
	if det := xx*yy - xy2*xy2; math.Abs(det) > 1e-9 {
		a, b = (xz*yy-yz*xy2)/det, (yz*xx-xz*xy2)/det
	}
	if steep := math.Hypot(a, b); steep > plazaGrade {
		a, b = a*plazaGrade/steep, b*plazaGrade/steep
	}
	return func(p xy) float64 {
		d := p.sub(mid)
		return mean + a*d.x + b*d.y
	}
}

// Height is how high the plaza stands at a place of it: as its triangle there does, as its
// nearest corner where the place lies in none.
func (p *Plaza) Height(at geom.Vec) float32 {
	q := xyOf(at)
	for i, tr := range p.Middle {
		a, b, c := xyOf(tr[0]), xyOf(tr[1]), xyOf(tr[2])
		d := b.sub(a).cross(c.sub(a))
		if d == 0 {
			continue
		}
		u, v := q.sub(a).cross(c.sub(a))/d, b.sub(a).cross(q.sub(a))/d
		if u >= -1e-6 && v >= -1e-6 && u+v <= 1+1e-6 {
			hs := p.Highs[i]
			return hs[0] + float32(u)*(hs[1]-hs[0]) + float32(v)*(hs[2]-hs[0])
		}
	}
	best, near := float32(0), math.Inf(1)
	for i, v := range p.Outline {
		if d := xyOf(v).sub(q).len(); d < near {
			best, near = p.Heights[i], d
		}
	}
	return best
}

// baysOf are the lines between the bays of a car park: rows along its longest edge, two back
// to back and an aisle between each two pairs, a line wherever both its ends lie on it
func baysOf(outline []geom.Vec) [][2]geom.Vec {
	ring := xys(outline)
	var along xy
	long := 0.0
	for i, a := range ring {
		if d := ring[(i+1)%len(ring)].sub(a); d.len() > long {
			along, long = d.mul(1/d.len()), d.len()
		}
	}
	if long == 0 {
		return nil
	}
	across := xy{-along.y, along.x}
	// the car park's reach along its rows and across them, from its first corner
	o := ring[0]
	var u0, u1, v0, v1 float64
	for _, p := range ring {
		d := p.sub(o)
		u, v := d.dot(along), d.dot(across)
		u0, u1, v0, v1 = math.Min(u0, u), math.Max(u1, u), math.Min(v0, v), math.Max(v1, v)
	}
	on := func(p xy) bool {
		if !inside(ring, p) {
			return false
		}
		for i, a := range ring {
			if segDist(p, a, ring[(i+1)%len(ring)]) < bayIn {
				return false
			}
		}
		return true
	}
	at := func(u, v float64) xy { return o.add(along.mul(u)).add(across.mul(v)) }
	var out [][2]geom.Vec
	// a row of bays against each edge across, pairs back to back between, an aisle each side
	pair := 2*bayLong + bayAisle
	rows := math.Floor((v1 - v0 - 2*bayIn + bayAisle) / pair)
	spare := (v1 - v0 - rows*pair + bayAisle) / 2
	for r := 0.0; r < rows; r++ {
		v := v0 + spare + r*pair
		for _, row := range [2]float64{v, v + bayLong} {
			lines := math.Floor((u1 - u0 - 2*bayIn) / bayWide)
			from := u0 + (u1-u0-lines*bayWide)/2
			for k := 0.0; k <= lines; k++ {
				a, b := at(from+k*bayWide, row), at(from+k*bayWide, row+bayLong)
				if on(a) && on(b) {
					out = append(out, [2]geom.Vec{a.placed(), b.placed()})
				}
			}
		}
	}
	return out
}

// BayPieces are a bay line's places from end to end, near enough for the line to lie on the
// ground between each two.
func BayPieces(line [2]geom.Vec) []geom.Vec {
	a, b := xyOf(line[0]), xyOf(line[1])
	parts := max(1, int(math.Ceil(b.sub(a).len()/bayPiece)))
	out := make([]geom.Vec, parts+1)
	for q := range out {
		out[q] = a.add(b.sub(a).mul(float64(q) / float64(parts))).placed()
	}
	return out
}
