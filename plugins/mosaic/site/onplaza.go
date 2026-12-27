package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A plaza, metres but the climb, a rise a metre along: the least ground one covers, how near a
// corner of it the edge it meets lies and a bed's section to stand on it, how far apart its
// corners stand along such an edge at the most and how near two of them are one, how steep
// it lies at the most, how far beyond a bed comes to its ground, and how near two plazas lie
// to be one ground.
const (
	plazaLeast = 4.0
	plazaMeets = 2.0
	plazaApart = 4.0
	plazaNear  = 0.05
	plazaGrade = 0.03
	plazaBlend = 10.0
	plazaJoins = 6.0
	// how many times a bed's bend onto a plaza is handed on to the bed it runs on into
	plazaRounds = 4
	// how much a bed's bend onto a plaza may add to its climb
	plazaBends = 0.04
	// the longest an edge of a plaza's triangles within it is
	plazaEdge = 8.0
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
	// the plane a square or a car park lies on, all of it, nil under a building, and the box
	// round its outline
	plane  *estatePlane
	lo, hi xy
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

// plazas lays the network's squares and car parks, each on one plane no steeper than
// plazaGrade, the nearest the ground under its corners; those that are one ground lie on one
// plane, their corners by an edge of something walked on that edge
func (o *On) plazas(n *roads.Network, ground func(geom.Vec) float32, r *rims) {
	g := func(at xy) float32 { return ground(at.vec()) }
	type laid struct {
		cs           []plazaCorner
		kind         Kind
		square, park int
	}
	var all []laid
	var rings [][]xy
	lay := func(outline []geom.Vec, kind Kind, square, park int) {
		if cs := plazaCorners(outline, g, r); cs != nil {
			all, rings = append(all, laid{cs, kind, square, park}), append(rings, xys(outline))
		}
	}
	for q := range n.Squares {
		lay(n.Squares[q].Outline, Square, q, -1)
	}
	for q := range n.Parks {
		lay(n.Parks[q].Outline, CarPark, -1, q)
	}
	zones := zonesOf(rings, len(rings))
	spots := make([][]spot, len(all))
	for i := range all {
		for _, c := range all[i].cs {
			spots[zones[i]] = append(spots[zones[i]], spot{c.at.x, c.at.y, c.z})
		}
	}
	planes := make([]*estatePlane, len(all))
	for i := range all {
		a, z := &all[i], zones[i]
		if planes[z] == nil {
			pl := planeBy(spots[z], plazaGrade)
			planes[z] = &pl
		}
		p, ok := plazaOn(a.cs, a.kind, planes[z])
		if !ok {
			continue
		}
		p.Square, p.Park, p.Building = a.square, a.park, -1
		if a.park >= 0 {
			p.Bays = baysOf(n.Parks[a.park].Outline)
		}
		o.Plazas = append(o.Plazas, p)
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

// nearest is how far off the plaza a place lies, nothing on it, and the place of its outline
// nearest, the place itself on it
func (p *Plaza) nearest(at xy) (float64, xy) {
	ring := xys(p.Outline)
	if inside(ring, at) {
		return 0, at
	}
	far, best := math.Inf(1), at
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		ab := b.sub(a)
		t := 0.0
		if l := ab.dot(ab); l > 0 {
			t = math.Max(0, math.Min(1, at.sub(a).dot(ab)/l))
		}
		if q := a.add(ab.mul(t)); at.sub(q).len() < far {
			far, best = at.sub(q).len(), q
		}
	}
	return far, best
}

// by is the square or the car park nearest a place within a reach of its outline, on it
// first, and how far off; nil, none
func (o *On) by(at xy, reach float64) (*Plaza, float64) {
	var best *Plaza
	for q := range o.Plazas {
		p := &o.Plazas[q]
		if p.plane == nil || at.x < p.lo.x-reach || at.x > p.hi.x+reach ||
			at.y < p.lo.y-reach || at.y > p.hi.y+reach {
			continue
		}
		if far, _ := p.nearest(at); far <= reach && (best == nil || far < reach) {
			best, reach = p, far
		}
	}
	return best, reach
}

// seat is the square or the car park a bed's section stands on: the nearest any place of it
// lies on or within plazaMeets of; nil, none
func (o *On) seat(b *Bed, i int) *Plaza {
	s := &b.Sections[i]
	var on *Plaza
	near := plazaMeets
	mid := xyOf(s.At[0]).add(xyOf(s.At[len(s.At)-1])).mul(0.5)
	for _, at := range append([]geom.Vec{mid.placed()}, s.At...) {
		if p, far := o.by(xyOf(at), near); p != nil {
			on, near = p, far
		}
	}
	return on
}

// laid is how high the ground of a plaza's stands at a place by it: on the plaza and at its
// edge as its plane, the ground's own from plazaMeets off it, between them from the one to
// the other
func (o *On) laid(at xy, ground func(geom.Vec) float32) float64 {
	z := float64(ground(at.vec()))
	p, far := o.by(at, plazaMeets)
	if p == nil {
		return z
	}
	u := 1 - far/plazaMeets
	return z + (p.plane.at(at)-z)*u*u*(3-2*u)
}

// seated bends the beds onto the plazas: a section any place of which lies on one or within
// plazaMeets of it has its carriageway stand at each of its places as the plaza's ground
// does there, its pavement its kerb over that; the bend dies away along the bed, over
// plazaBlend or as far as it takes to add no more than plazaBends to the bed's climb, into
// the bed it runs on into end to end too, and is none at an end by a road going on to
// another level or at a junction laid on a plane; a bed still steeper than a bed climbs is
// held within that of what stands
func (o *On) seated(n *roads.Network, ground func(geom.Vec) float32, off *Off,
	planes map[int]hubPlane) {
	if len(o.Plazas) == 0 {
		return
	}
	mid := func(s *Section) xy { return xyOf(s.At[0]).add(xyOf(s.At[len(s.At)-1])).mul(0.5) }
	// how far over where it stands each place of a section, and last its middle, is to
	// stand; told of a section on a plaza and of an end kept, worked out of the others
	type bent struct {
		by    [][]float32
		told  []bool
		along []float64
		any   bool
	}
	bents := make([]bent, len(o.Beds))
	for bi := range o.Beds {
		b := &o.Beds[bi]
		w := -1
		for j, band := range b.Bands {
			if within(band.Kind) && (w < 0 || band.To-band.From > b.Bands[w].To-b.Bands[w].From) {
				w = j
			}
		}
		if len(b.Sections) < 2 || w < 0 {
			continue
		}
		l := bent{by: make([][]float32, len(b.Sections)), told: make([]bool, len(b.Sections)),
			along: make([]float64, len(b.Sections))}
		for i := range b.Sections {
			s := &b.Sections[i]
			places := len(s.At)
			l.by[i] = make([]float32, places+1)
			if i > 0 {
				l.along[i] = l.along[i-1] + mid(s).sub(mid(&b.Sections[i-1])).len()
			}
			if o.seat(b, i) == nil {
				continue
			}
			lift := lifted(b, i, w)
			for j, at := range s.At {
				l.by[i][j] = float32(o.laid(xyOf(at), ground)) - (s.Height + s.Tilt(j) + lift)
			}
			l.by[i][places] = float32(o.laid(mid(s), ground)) - (s.Height + lift)
			l.told[i], l.any = true, true
		}
		bents[bi] = l
	}
	// the beds ending at each place two roads meet end to end at; an end is kept but there,
	// at a junction and where its road ends, and with a road going on to another level
	type end struct{ bed, sec int }
	joints := map[int][]end{}
	for bi := range o.Beds {
		b, l := &o.Beds[bi], &bents[bi]
		if l.by == nil {
			continue
		}
		for e, sec := range [2]int{0, len(b.Sections) - 1} {
			moves := false
			if b.Stretch >= 0 && b.Footway < 0 && b.Junction < 0 {
				pi := n.Stretches[b.Stretch].Places[e]
				p := &n.Places[pi]
				if p.Level == 0 && len(deckEndsOf(n, off, pi)) == 0 &&
					xyOf(p.At).sub(mid(&b.Sections[sec])).len() <= bedApart {
					_, planed := planes[p.Junction]
					moves = p.Junction >= 0 && !planed || p.Junction < 0 && len(p.Ends) <= 2
					if p.Junction < 0 && len(p.Ends) == 2 {
						joints[pi] = append(joints[pi], end{bi, sec})
					}
				}
			}
			if !moves {
				l.told[sec] = true
			}
		}
	}
	smooth := func(u float64) float32 {
		u = max(0, min(1, u))
		return float32(u * u * (3 - 2*u))
	}
	high := func(e end) float32 {
		by := bents[e.bed].by[e.sec]
		return o.Beds[e.bed].Sections[e.sec].Height + by[len(by)-1]
	}
	stand := func(e end, z float32) {
		l := &bents[e.bed]
		by := l.by[e.sec]
		d := z - high(e)
		for j := range by {
			by[j] += d
		}
		l.told[e.sec], l.any = true, true
	}
	for range plazaRounds {
		for bi := range o.Beds {
			b, l := &o.Beds[bi], &bents[bi]
			if !l.any {
				continue
			}
			last := len(b.Sections) - 1
			reach := func(k int) float64 {
				var most float32
				for _, d := range l.by[k] {
					most = max(most, float32(math.Abs(float64(d))))
				}
				return max(plazaBlend, 1.5*float64(most)/plazaBends)
			}
			for a := -1; a < last; {
				c := a + 1
				for c <= last && !l.told[c] {
					c++
				}
				from, to := a >= 0, c <= last
				var ra, rc float64
				if from {
					ra = reach(a)
				}
				if to {
					rc = reach(c)
				}
				for i := a + 1; i < c; i++ {
					by := l.by[i]
					clear(by)
					if from && to && l.along[c]-l.along[a] <= max(ra, rc) {
						u := smooth((l.along[i] - l.along[a]) / (l.along[c] - l.along[a]))
						for j := range by {
							by[j] = l.by[a][j] + (l.by[c][j]-l.by[a][j])*u
						}
						continue
					}
					if from {
						u := 1 - smooth((l.along[i]-l.along[a])/ra)
						for j := range by {
							by[j] += l.by[a][j] * u
						}
					}
					if to {
						u := 1 - smooth((l.along[c]-l.along[i])/rc)
						for j := range by {
							by[j] += l.by[c][j] * u
						}
					}
				}
				// between two that stand farther apart in height than a bed climbs, straight
				// from the one to the other; else within a bed's climb of both
				for i := a + 1; i < c; i++ {
					z := high(end{bi, i})
					lo, hi := float32(math.Inf(-1)), float32(math.Inf(1))
					if from {
						most := float32(bedGrade * (l.along[i] - l.along[a]))
						lo, hi = high(end{bi, a})-most, high(end{bi, a})+most
					}
					if to {
						most := float32(bedGrade * (l.along[c] - l.along[i]))
						lo, hi = max(lo, high(end{bi, c})-most), min(hi, high(end{bi, c})+most)
					}
					if lo > hi {
						u := float32((l.along[i] - l.along[a]) / (l.along[c] - l.along[a]))
						lo = high(end{bi, a}) + u*(high(end{bi, c})-high(end{bi, a}))
						hi = lo
					}
					if d := max(lo, min(hi, z)) - z; d != 0 {
						for j := range l.by[i] {
							l.by[i][j] += d
						}
					}
				}
				a = c
			}
		}
		// two beds end to end stand as one there: the one bent leads, two bent meet halfway
		for _, es := range joints {
			if len(es) != 2 {
				continue
			}
			bent := func(e end) bool {
				by := bents[e.bed].by[e.sec]
				return bents[e.bed].any && math.Abs(float64(by[len(by)-1])) > plazaNear/10
			}
			switch a, c := bent(es[0]), bent(es[1]); {
			case a && c:
				z := (high(es[0]) + high(es[1])) / 2
				stand(es[0], z)
				stand(es[1], z)
			case a:
				stand(es[1], high(es[0]))
			case c:
				stand(es[0], high(es[1]))
			}
		}
	}
	for bi := range o.Beds {
		b, l := &o.Beds[bi], &bents[bi]
		if !l.any {
			continue
		}
		for i := range b.Sections {
			s, by := &b.Sections[i], l.by[i]
			at := by[len(by)-1]
			tilted := s.Tilts != nil
			for _, d := range by {
				tilted = tilted || math.Abs(float64(d-at)) > plazaNear/10
			}
			if tilted {
				tilts := make([]float32, len(s.At))
				for j := range tilts {
					tilts[j] = s.Tilt(j) + by[j] - at
				}
				s.Tilts = tilts
			}
			s.Height += at
		}
	}
}

// How far from a plaza what is driven and walked lies on its plane with no kerb, how far past
// that it comes back to its own, how far off the plane a bed stands there at the most to be
// of its level, and how far off it one moved onto it stands at the most, metres.
const (
	plazaFlat  = 8.0
	plazaFades = 4.0
	plazaOwn   = 0.5
	plazaSnaps = 0.15
)

// flat lays what of the beds lies by a plaza flat as the plaza's plane, their bands with no
// kerb between them: a section within plazaFlat of a plaza whose plane the ground lies on
// there, less so over plazaFades past that, on the plane across and, standing within
// plazaSnaps of it, along. A flight keeps its treads, a section at a junction and a
// corner's how they stand but for their kerbs, an end with a road going on to another level
// all.
func (o *On) flat(n *roads.Network, ground func(geom.Vec) float32, off *Off) {
	if len(o.Plazas) == 0 {
		return
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Flight() || len(b.Bands) == 0 || len(b.Sections) == 0 {
			continue
		}
		var kept, joined [2]bool
		if b.Stretch >= 0 && b.Footway < 0 && b.Junction < 0 {
			for e, pi := range n.Stretches[b.Stretch].Places {
				p := &n.Places[pi]
				kept[e] = p.Level != 0 || len(deckEndsOf(n, off, pi)) > 0
				joined[e] = p.Junction >= 0
			}
		}
		for i := range b.Sections {
			s := &b.Sections[i]
			last := len(s.At) - 1
			e := i / max(len(b.Sections)-1, 1)
			end := i == 0 || i == len(b.Sections)-1
			if end && kept[e] || last < 1 {
				continue
			}
			mid := xyOf(s.At[0]).add(xyOf(s.At[last])).mul(0.5)
			places := [3]xy{mid, xyOf(s.At[0]), xyOf(s.At[last])}
			var on *Plaza
			near := plazaFlat + plazaFades
			for _, at := range places {
				if p, far := o.by(at, near); p != nil {
					on, near = p, far
				}
			}
			if on == nil {
				continue
			}
			middle := on.plane.at(mid)
			level := math.Abs(middle-float64(s.Height)) <= plazaOwn
			for _, at := range places {
				by := float64(ground(at.vec())) - on.plane.at(at)
				level = level && math.Abs(by) <= plazaNear
			}
			if !level {
				continue
			}
			u := max(0, min(1, (near-plazaFlat)/plazaFades))
			f := 1 - u*u*(3-2*u)
			lifts := make([]float32, len(b.Bands))
			for j := range lifts {
				lifts[j] = lifted(b, i, j) * float32(1-f)
			}
			s.Lifts, s.flat = lifts, float32(f)
			if b.Junction >= 0 || end && joined[e] {
				continue
			}
			tilts := make([]float32, len(s.At))
			for j, at := range s.At {
				tilts[j] = float32((1-f)*float64(s.Tilt(j)) + f*(on.plane.at(xyOf(at))-middle))
			}
			s.Tilts = tilts
			// the nearer the plane a road stands the more wholly it is moved onto it: none of
			// one plazaSnaps off, which is leaving the plaza's ground; a footway wholly
			d := middle - float64(s.Height)
			near = 1
			if b.Footway < 0 {
				near = max(0, min(1, (plazaSnaps-math.Abs(d))/(plazaSnaps-plazaNear)))
			}
			s.Height += float32(f * d * near)
		}
	}
}

// plazaCorner is a corner of a plaza's outline: where, how high the ground stands there, and
// whether on an edge met
type plazaCorner struct {
	at  xy
	z   float64
	met bool
}

// plazaCorners are the corners of an outline turning left as a plaza's: each by an edge of
// something walked on that edge, one every few metres of an edge; nil for an outline of too
// little ground
func plazaCorners(outline []geom.Vec, g func(xy) float32, r *rims) []plazaCorner {
	ring := xys(outline)
	if len(ring) < 3 || math.Abs(area(ring))/2 < plazaLeast {
		return nil
	}
	on := func(p xy) plazaCorner {
		if e, _, ok := r.near(p, plazaMeets); ok {
			at, _ := e.by(p)
			return plazaCorner{at, float64(g(at)), true}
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
		return nil
	}
	return cs
}

// plazaOn is a plaza of corners lying on a plane, all of it
func plazaOn(cs []plazaCorner, kind Kind, plane *estatePlane) (Plaza, bool) {
	p := Plaza{Kind: kind, plane: plane}
	for _, c := range cs {
		v := c.at.placed()
		p.Outline, p.Heights = append(p.Outline, v), append(p.Heights, float32(plane.at(xyOf(v))))
	}
	p.lo, p.hi = boxOf(xys(p.Outline))
	p.Middle = finer(fanOf(p.Outline, nil), p.Outline)
	if len(p.Middle) == 0 {
		return Plaza{}, false
	}
	for _, tr := range p.Middle {
		var hs [3]float32
		for q, v := range tr {
			hs[q] = float32(plane.at(xyOf(v)))
		}
		p.Highs = append(p.Highs, hs)
	}
	return p, true
}

// finer are a ring's triangles with every edge longer than plazaEdge that is no edge of the
// ring cut in half, till none is: a long ear across a plaza would lie as its three corners do,
// whatever stands between them.
func finer(tris [][3]geom.Vec, ring []geom.Vec) [][3]geom.Vec {
	rim := map[[2]geom.Vec]bool{}
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		rim[[2]geom.Vec{a, b}], rim[[2]geom.Vec{b, a}] = true, true
	}
	long := func(a, b geom.Vec) bool {
		return !rim[[2]geom.Vec{a, b}] && xyOf(a).sub(xyOf(b)).len() > plazaEdge
	}
	half := func(a, b geom.Vec) geom.Vec { return geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2) }
	for range 12 {
		out := make([][3]geom.Vec, 0, len(tris))
		for _, t := range tris {
			cut := [3]bool{long(t[0], t[1]), long(t[1], t[2]), long(t[2], t[0])}
			k := 0
			for _, c := range cut {
				if c {
					k++
				}
			}
			// turned so that an edge alone in being cut, or in being whole, is its first
			e := 0
			for q := range 3 {
				if (k == 1) == cut[q] {
					e = q
				}
			}
			a, b, c := t[e], t[(e+1)%3], t[(e+2)%3]
			switch k {
			case 0:
				out = append(out, t)
			case 1:
				m := half(a, b)
				out = append(out, [3]geom.Vec{a, m, c}, [3]geom.Vec{m, b, c})
			case 2:
				m, n := half(b, c), half(c, a)
				out = append(out, [3]geom.Vec{a, b, m}, [3]geom.Vec{a, m, n},
					[3]geom.Vec{n, m, c})
			default:
				l, m, n := half(a, b), half(b, c), half(c, a)
				out = append(out, [3]geom.Vec{a, l, n}, [3]geom.Vec{l, b, m},
					[3]geom.Vec{n, m, c}, [3]geom.Vec{l, m, n})
			}
		}
		if len(out) == len(tris) {
			break
		}
		tris = out
	}
	return tris
}

// Height is how high the plaza stands at a place: a square and a car park as its plane does,
// the ground under a building as its triangle there, its nearest corner where none.
func (p *Plaza) Height(at geom.Vec) float32 {
	q := xyOf(at)
	if p.plane != nil {
		return float32(p.plane.at(q))
	}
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
