package mosaic

import (
	"math"
	"runtime"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
)

// A bank past a road's edge, metres: how much it rises or falls a metre out, how far out it
// runs at the least and at the most before a wall stands in its place, how finely its foot is
// looked for, and how far out of its edge a wall's foot stands.
const (
	bankSlope float32 = 1.0 / 1.5
	bankLeast float32 = 0.4
	bankMost  float32 = 16
	bankStep  float32 = 0.25
	wallOut   float32 = 0.1
	// how far past its foot a bank falling to the ground runs on under it, how far short of
	// a bank's foot the ground is cut away, the two lying over one another between, and how far
	// over the ground a wall up to it stands
	bankUnder float32 = 0.3
	bankLap   float32 = 0.12
	wallOver  float32 = 0.05
	// how far past its foot a bank rising to the ground runs on, a lip over it; how far a
	// bank's foot amid two of its sections may lie off the line between theirs, along the
	// ground and in height, before the bank is told there too, and how many times over
	bankOver     float32 = 0.05
	footNear     float32 = 0.03
	footHigh     float32 = 0.02
	footHalvings         = 4
	// how far past a core its roads are laid, so a mesh's band holds them whole
	onReach float32 = meshBand + bankMost + 8
	// the side of the squares the roads' ground is found by
	onSide float32 = 16
)

// laidOn marks the tag of a surface's triangle of the roads on the ground: its corners shade by
// the roads' own faces, a bank's by the banks', never by the ground's beside them
const laidOn plane.Origin = 1 << 60

// laidFar marks the tag of a bank's triangle told from afar, at the strategic scale: shaded
// nearly as level ground
const laidFar plane.Origin = 1 << 59

// BandsRules is the version of the rules a level's roads laid as bands are baked by: a level
// baked by another is baked anew.
const BandsRules = 11

// onMesh is the triangles of the roads on the ground and the ground they take: each convex
// piece of the plane the ground's own is cut out of
type onMesh struct {
	offMesh
	taken []taken
	// banking counts the banks being laid: what is taken meanwhile lies under a bank
	banking int
}

// A road's lines, metres: how wide one is and how far over its carriageway it lies, how long
// a dash is and from one dash's start to the next's, how far in from the carriageway's edge
// an edge line runs, and the narrowest carriageway that has edge lines.
const (
	paintWide  float32 = 0.15
	paintOver  float32 = 0.02
	paintDash          = 3.0
	paintEvery         = 9.0
	paintIn    float32 = 0.3
	paintEdged float32 = 5.5
)

// paintLines paints the lines on a bed's lanes, each piece of one handed to line with the ways
// across it at its start and its end: one unbroken along the middle of an even number of
// lanes, a dashed one between two others, and one unbroken inside either edge of a carriageway
// wide enough; a track has none. A crossing has its stripes across the carriageway in their
// place, each handed to band.
func paintLines(b *site.Bed, line func(a, b, c, d corner3, x, y geom.Vec),
	band func(k Kind, a, b, c, d corner3)) {
	c0, c1 := b.Carriageway()
	if c0 < 0 || len(b.Sections) < 2 {
		return
	}
	lanes := c1 - c0 + 1
	// each section's way across and how far along the bed it stands, by its lanes' middle
	n := len(b.Sections)
	across, along := make([]geom.Vec, n), make([]float64, n)
	var wide float32
	for i := range b.Sections {
		at := b.Sections[i].At
		d := at[c1+1].Sub(at[c0])
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			return
		}
		across[i], wide = mul(d, 1/l), max(wide, l)
		if i > 0 {
			prev := b.Sections[i-1].At
			along[i] = along[i-1] + dist64(mul(prev[c0].Add(prev[c1+1]), 0.5),
				mul(at[c0].Add(at[c1+1]), 0.5))
		}
	}
	// a line along the edge j of the bands, so far in from it, dashed or not
	lined := func(j int, in float32, dashed bool) {
		at := func(i int, t float32) (geom.Vec, geom.Vec, float32) {
			a, c := &b.Sections[i-1], &b.Sections[i]
			p := a.At[j].Add(mul(across[i-1], in))
			q := c.At[j].Add(mul(across[i], in))
			x := mul(across[i-1], 1-t).Add(mul(across[i], t))
			return p.Add(mul(q.Sub(p), t)), x, a.Height + (c.Height-a.Height)*t + paintOver
		}
		piece := func(i int, t0, t1 float32) {
			p, x, hp := at(i, t0)
			q, y, hq := at(i, t1)
			line(cornerAt(p.Sub(mul(x, paintWide/2)), hp),
				cornerAt(q.Sub(mul(y, paintWide/2)), hq), cornerAt(q.Add(mul(y, paintWide/2)), hq),
				cornerAt(p.Add(mul(x, paintWide/2)), hp), x, y)
		}
		for i := 1; i < n; i++ {
			s0, s1 := along[i-1], along[i]
			if _, striped := b.Zebra(i); s1 <= s0 || striped {
				continue
			}
			if !dashed {
				piece(i, 0, 1)
				continue
			}
			for k := math.Floor(s0 / paintEvery); k*paintEvery < s1; k++ {
				from, to := max(k*paintEvery, s0), min(k*paintEvery+paintDash, s1)
				if to > from {
					piece(i, float32((from-s0)/(s1-s0)), float32((to-s0)/(s1-s0)))
				}
			}
		}
	}
	for j := c0 + 1; j <= c1; j++ {
		lined(j, 0, lanes%2 != 0 || j != c0+lanes/2)
	}
	if wide >= paintEdged {
		lined(c0, paintIn, false)
		lined(c1+1, -paintIn, false)
	}
	for _, z := range b.Zebras {
		stripes := b.Stripes(z)
		for i := z.From + 1; i <= z.To; i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			ha, hc := a.Height+paintOver, c.Height+paintOver
			for _, s := range stripes {
				band(Crossing, cornerAt(a.At[c0].Add(mul(across[i-1], s[0])), ha),
					cornerAt(c.At[c0].Add(mul(across[i], s[0])), hc),
					cornerAt(c.At[c0].Add(mul(across[i], s[1])), hc),
					cornerAt(a.At[c0].Add(mul(across[i-1], s[1])), ha))
			}
		}
	}
}

// taken is a convex piece of the plane the roads take, the way round that turns left, and the
// order its edges cut the ground in, edge k from its k-th corner: a bed's cuts across it first,
// so what is left of the ground beside one stretch of it never reaches along the next
type taken struct {
	ring  []geom.Vec
	order []int
	// bank says the piece lies under a bank, not under a surface one drives or walks
	bank bool
}

// flat adds a triangle of a surface, none where two of its corners are one
func (m *onMesh) flat(k Kind, a, b, c corner3) {
	if a == b || b == c || a == c {
		return
	}
	m.tri(k, nil, a, b, c)
}

// band adds the four corners' two triangles, a b c d round them
func (m *onMesh) band(k Kind, a, b, c, d corner3) {
	m.flat(k, a, b, c)
	m.flat(k, a, c, d)
}

// face adds the face up a step along the edge from a to b, from low to high over them, its
// way up to the edge's right where right
func (m *onMesh) face(k Kind, a, b geom.Vec, low, high [2]float32, right bool) {
	if a == b || low == high {
		return
	}
	d := b.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	up := [3]float32{d.Y / l, -d.X / l, 0}
	if !right {
		up = [3]float32{-up[0], -up[1], 0}
	}
	m.quad(k, &up, cornerAt(a, low[0]), cornerAt(b, low[1]), cornerAt(b, high[1]),
		cornerAt(a, high[0]))
}

// span notes the piece of the plane between two of a bed's sections, from the feet a and b of
// the one on to c and d of the next, a and d its right: the cuts across the bed first
func (m *onMesh) span(a, b, c, d geom.Vec) {
	before := len(m.taken)
	m.take(a, d, c, b)
	if len(m.taken) != before+1 || len(m.taken[before].ring) != 4 {
		return
	}
	// whichever way round it was kept, the edges from a to b and from c to d are the cuts
	t := &m.taken[before]
	var across, along []int
	for k, p := range t.ring {
		q := t.ring[(k+1)%4]
		if p == a && q == b || p == b && q == a || p == c && q == d || p == d && q == c {
			across = append(across, k)
		} else {
			along = append(along, k)
		}
	}
	t.order = append(across, along...)
}

// take notes a convex piece of the plane as the roads' own, the way round that turns left
func (m *onMesh) take(ring ...geom.Vec) {
	ring = slices.Clone(ring)
	for i := len(ring) - 1; i > 0; i-- {
		if ring[i] == ring[i-1] {
			ring = slices.Delete(ring, i, i+1)
		}
	}
	if n := len(ring); n > 1 && ring[0] == ring[n-1] {
		ring = ring[:n-1]
	}
	if len(ring) < 3 {
		return
	}
	var area float64
	for i := range ring {
		q := ring[(i+1)%len(ring)]
		area += float64(ring[i].X-ring[0].X)*float64(q.Y-ring[0].Y) -
			float64(q.X-ring[0].X)*float64(ring[i].Y-ring[0].Y)
	}
	if area < 0 {
		slices.Reverse(ring)
	}
	if !convex(ring) {
		// a quad folded on itself is taken as its two triangles
		for q := 2; q < len(ring); q++ {
			m.take(ring[0], ring[q-1], ring[q])
		}
		return
	}
	order := make([]int, len(ring))
	for k := range order {
		order[k] = k
	}
	m.taken = append(m.taken, taken{ring, order, m.banking > 0})
}

// convex reports whether a ring turning left turns left at every corner
func convex(ring []geom.Vec) bool {
	n := len(ring)
	for i := range ring {
		a, b, c := ring[i], ring[(i+1)%n], ring[(i+2)%n]
		if float64(b.X-a.X)*float64(c.Y-b.Y)-float64(b.Y-a.Y)*float64(c.X-b.X) < -1e-6 {
			return false
		}
	}
	return true
}

// footOf is a bank from a road's edge at rim, z high, on its way out to the ground: the
// corner it is drawn out to and the place the ground is cut away up to. A bank falling to the
// ground runs on under it past its foot, one rising ends on it, and the ground is cut bankLap
// short of the foot either way, so the two lie over one another and no gap shows between; a
// wall where the bank meets no ground within bankMost
func footOf(under func(geom.Vec) (float32, bool), rim, out geom.Vec, z float32) (corner3,
	geom.Vec) {
	at := func(t float32) geom.Vec { return rim.Add(mul(out, t)) }
	h0, ok := under(rim)
	if !ok {
		return cornerAt(at(bankLeast), z-bankSlope*bankLeast), rim
	}
	rise := bankSlope
	if h0 < z {
		rise = -bankSlope
	}
	// how far the ground lies over the bank t out, turned so it starts over nothing
	over := func(t float32) (float32, bool) {
		h, ok := under(at(t))
		d := h - (z + rise*t)
		if rise < 0 {
			d = -d
		}
		return d, ok
	}
	foot, found := float32(0), false
	last := float32(0)
	for t := bankLeast; t <= bankMost; t += bankStep {
		d, ok := over(t)
		if !ok {
			break
		}
		if d <= 0 {
			lo, hi := last, t
			for range 12 {
				mid := (lo + hi) / 2
				if d, ok := over(mid); ok && d > 0 {
					lo = mid
				} else {
					hi = mid
				}
			}
			foot, found = hi, true
			break
		}
		last = t
	}
	switch {
	case found && rise < 0:
		t := foot + bankUnder
		return cornerAt(at(t), z+rise*t), at(max(foot-bankLap, 0))
	case found:
		t := foot + bankOver
		return cornerAt(at(t), z+rise*t), at(max(foot-bankLap, 0))
	}
	// a wall: its foot under the ground it stands on, or its top a little over the ground it
	// holds back
	h, ok := under(at(wallOut))
	if !ok {
		h = h0
	}
	if rise < 0 {
		return cornerAt(at(wallOut), h-bankUnder), rim
	}
	return cornerAt(at(wallOut), h+wallOver), rim
}

// bed adds a bed's surfaces, the faces up its kerbs and its banks out to the ground, and
// takes the ground under them
func (m *onMesh) bed(b *site.Bed, under func(geom.Vec) (float32, bool)) {
	bands, n := b.Bands, len(b.Sections)
	if n < 2 {
		return
	}
	last := len(bands)
	// how far over the carriageway a band stands at a section, and the bed's two edges
	liftOf := func(i, j int) float32 {
		if ls := b.Sections[i].Lifts; j < len(ls) {
			return ls[j]
		}
		return bands[j].Lift
	}
	edge := func(i, e int) float32 {
		if last == 0 {
			return 0
		}
		return liftOf(i, (last-1)*e)
	}
	top := func(i, j int, lift float32) corner3 {
		sec := &b.Sections[i]
		return cornerAt(sec.At[j], sec.Height+sec.Tilt(j)+lift)
	}
	// the banks' outer corners and where the ground is cut away up to, a section's right and
	// left
	feet := make([][2]corner3, n)
	cuts := make([][2]geom.Vec, n)
	for i := range b.Sections {
		sec := &b.Sections[i]
		for e, j := range [2]int{0, last} {
			feet[i][e], cuts[i][e] = top(i, j, edge(i, e)), sec.At[j]
			if b.Banked[e] {
				feet[i][e], cuts[i][e] = footOf(under, sec.At[j], sec.Out[e],
					sec.Height+sec.Tilt(j)+edge(i, e))
			}
		}
	}
	// a flight's steps stand in its way's place where a step is seen, its ramp from farther off
	steps := -1
	if m.lined {
		steps = slices.IndexFunc(bands, func(band site.Band) bool {
			return band.Kind == site.Steps
		})
	}
	for i := 1; i < n; i++ {
		a, c := &b.Sections[i-1], &b.Sections[i]
		for j, band := range bands {
			if j == steps {
				continue
			}
			kind := shownAs(band.Kind)
			if b.Walked(i, j) {
				kind = Pavement
			}
			la, lc := liftOf(i-1, j), liftOf(i, j)
			m.band(kind, top(i-1, j, la), top(i, j, lc), top(i, j+1, lc), top(i-1, j+1, la))
			if j+1 == last || j+1 == steps {
				continue
			}
			// a kerb between two bands is of the pavement's stone, whatever stands behind it
			na, nc := liftOf(i-1, j+1), liftOf(i, j+1)
			if na != la || nc != lc {
				ha, hc := a.Height+a.Tilt(j+1), c.Height+c.Tilt(j+1)
				m.face(Pavement, a.At[j+1], c.At[j+1],
					[2]float32{ha + min(la, na), hc + min(lc, nc)},
					[2]float32{ha + max(la, na), hc + max(lc, nc)}, na+nc > la+lc)
			}
		}
		for e, j := range [2]int{0, last} {
			if b.Banked[e] {
				m.bank(under,
					bankEnd{top(i-1, j, edge(i-1, e)), a.Out[e], feet[i-1][e], cuts[i-1][e]},
					bankEnd{top(i, j, edge(i, e)), c.Out[e], feet[i][e], cuts[i][e]})
			} else if b.Kerbs[e] > 0 && last > 0 {
				// the edge stands over what it is joined to by its own lift there
				la, lc := a.Height+a.Tilt(j), c.Height+c.Tilt(j)
				m.face(Pavement, a.At[j], c.At[j], [2]float32{la, lc},
					[2]float32{la + edge(i-1, e), lc + edge(i, e)}, e == 0)
			}
		}
		if straight(a.At) && straight(c.At) {
			m.span(a.At[0], a.At[last], c.At[last], c.At[0])
			continue
		}
		for j := range bands {
			m.take(a.At[j], c.At[j], c.At[j+1], a.At[j+1])
		}
	}
	if steps >= 0 {
		m.treads(b, steps)
	}
	if m.lined && b.Junction < 0 {
		paintLines(b, m.line, m.band)
	}
	for e, i := range [2]int{0, n - 1} {
		if !b.Capped[e] && !b.Faced[e] {
			continue
		}
		// the way out past the end: off the section next to it
		sec, next := &b.Sections[i], &b.Sections[1]
		if e == 1 {
			next = &b.Sections[n-2]
		}
		mid := len(sec.At) / 2
		d := sec.At[mid].Sub(next.At[mid])
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		out := mul(d, 1/l)
		if b.Faced[e] {
			for side, j := range [2]int{0, last} {
				if b.Banked[side] {
					m.wing(under, top(i, j, edge(i, side)), feet[i][side], out)
				}
			}
			continue
		}
		ends := make([]bankEnd, 0, last+1)
		// every edge of the section at the higher of the bands it parts, each with a foot
		for j := 0; j <= last; j++ {
			lift := float32(0)
			if j > 0 {
				lift = liftOf(i, j-1)
			}
			if j < last {
				lift = max(lift, liftOf(i, j))
			}
			rim := top(i, j, lift)
			foot, cut := footOf(under, sec.At[j], out, rim[2])
			ends = append(ends, bankEnd{rim, out, foot, cut})
		}
		for j := 1; j < len(ends); j++ {
			m.bank(under, ends[j-1], ends[j])
		}
		// the corners between the end's bank and the sides'
		m.banking++
		for side, j := range [2]int{0, last} {
			if !b.Banked[side] {
				continue
			}
			m.flat(Roadside, ends[j].rim, feet[i][side], ends[j].foot)
			m.take(sec.At[j], cuts[i][side], ends[j].cut)
		}
		m.banking--
	}
}

// treads adds a flight's steps in the place of its band w: each tread and riser, and the faces
// between a tread's edges and the bed's ramp beside it
func (m *onMesh) treads(b *site.Bed, w int) {
	ts, ramp := b.Treads()
	lift := func(i, j int) float32 {
		if ls := ts[i].Lifts; j < len(ls) {
			return ls[j]
		}
		return b.Bands[j].Lift
	}
	for i := 1; i < len(ts); i++ {
		a, c := &ts[i-1], &ts[i]
		top := func(s *site.Section, i, j int) corner3 {
			return cornerAt(s.At[j], s.Height+s.Tilt(j)+lift(i, w))
		}
		m.band(Steps, top(a, i-1, w), top(c, i, w), top(c, i, w+1), top(a, i-1, w+1))
		if a.At[w] == c.At[w] {
			continue
		}
		// beside a tread stands the band next to the way, the way's own ramp where none is
		for e, beside := range [2]int{w - 1, w + 1} {
			if beside < 0 || beside >= len(b.Bands) {
				beside = w
			}
			ha, hc := top(a, i-1, w+e)[2], top(c, i, w+e)[2]
			ra := ramp[i-1] + a.Tilt(w+e) + lift(i-1, beside)
			rc := ramp[i] + c.Tilt(w+e) + lift(i, beside)
			m.face(Pavement, a.At[w+e], c.At[w+e], [2]float32{min(ha, ra), min(hc, rc)},
				[2]float32{max(ha, ra), max(hc, rc)}, (ra+rc > ha+hc) == (e == 1))
		}
	}
}

// wing adds the face a cutting's bank ends on at a tube's mouth: upright across the cutting's
// end from the bank, between the road's edge at rim and its foot, up to the ground standing
// past it, the way on past the end
func (m *onMesh) wing(under func(geom.Vec) (float32, bool), rim, foot corner3, on geom.Vec) {
	across := geom.NewVec(foot[0]-rim[0], foot[1]-rim[1])
	long := f32.Hypot(across.X, across.Y)
	if long == 0 {
		return
	}
	parts := max(1, int(f32.Ceil(long/wingStep)))
	up := [3]float32{-on.X, -on.Y, 0}
	// the bank's height and the ground's past the end, a share of the way from rim to foot
	at := func(k int) (geom.Vec, float32, float32) {
		t := float32(k) / float32(parts)
		p := geom.NewVec(rim[0]+across.X*t, rim[1]+across.Y*t)
		low := rim[2] + (foot[2]-rim[2])*t
		high, ok := under(p.Add(mul(on, wingPast)))
		if !ok {
			high = low
		}
		return p, low, max(high+wallOver, low)
	}
	p0, l0, h0 := at(0)
	for k := 1; k <= parts; k++ {
		p1, l1, h1 := at(k)
		if h0 > l0 || h1 > l1 {
			m.quad(Pavement, &up, cornerAt(p0, l0), cornerAt(p1, l1), cornerAt(p1, h1),
				cornerAt(p0, h0))
		}
		p0, l0, h0 = p1, l1, h1
	}
}

// bankEnd is an end of a stretch of bank: the corner of the road's edge it leaves, the way out,
// the corner it is drawn out to and where the ground is cut away up to
type bankEnd struct {
	rim  corner3
	out  geom.Vec
	foot corner3
	cut  geom.Vec
}

// bank adds the bank past a road's edge from one of its ends to the other, told amid the two
// too wherever the ground does not lie as the line between their feet does, and takes the
// ground under it
func (m *onMesh) bank(under func(geom.Vec) (float32, bool), a, c bankEnd) {
	m.banking++
	defer func() { m.banking-- }()
	ends := []bankEnd{a}
	var amid func(a, c bankEnd, depth int)
	amid = func(a, c bankEnd, depth int) {
		out := a.out.Add(c.out)
		l := f32.Hypot(out.X, out.Y)
		if depth == 0 || l == 0 {
			ends = append(ends, c)
			return
		}
		mid := bankEnd{out: mul(out, 1/l)}
		for q := range 3 {
			mid.rim[q] = (a.rim[q] + c.rim[q]) / 2
		}
		mid.foot, mid.cut = footOf(under, geom.NewVec(mid.rim[0], mid.rim[1]), mid.out, mid.rim[2])
		off := f32.Hypot(mid.foot[0]-(a.foot[0]+c.foot[0])/2, mid.foot[1]-(a.foot[1]+c.foot[1])/2)
		if off <= footNear && f32.Abs(mid.foot[2]-(a.foot[2]+c.foot[2])/2) <= footHigh {
			ends = append(ends, c)
			return
		}
		amid(a, mid, depth-1)
		amid(mid, c, depth-1)
	}
	amid(a, c, footHalvings)
	plan := func(c corner3) geom.Vec { return geom.NewVec(c[0], c[1]) }
	// a fan from each end of the road's edge over the half of the feet nearer it
	half := len(ends) / 2
	for k := 1; k < len(ends); k++ {
		from := a.rim
		if k > half {
			from = c.rim
		}
		m.flat(Roadside, from, ends[k-1].foot, ends[k].foot)
		m.take(plan(from), ends[k-1].cut, ends[k].cut)
	}
	m.flat(Roadside, a.rim, ends[half].foot, c.rim)
	m.take(plan(a.rim), ends[half].cut, plan(c.rim))
}

// A deck on the ground, metres: how far under the deck the ground lies where it lies on it no
// more, how far apart its abutments' sections stand, how far under the deck's surface the
// ground under it is closed, and how far from the deck's ends a road under it finds the
// ground so.
const (
	abutClear float32 = 1.2
	abutApart float32 = 2
	abutUnder float32 = 0.3
	abutIn    float32 = 1
)

// A cutting's end at a tube's mouth, metres: how far apart the face its bank ends on is told
// across it, and how far past the end the ground it stands up to is read.
const (
	wingStep float32 = 1
	wingPast float32 = 0.3
)

// A deck's piers, metres: how far apart they stand along it, how far from an end of it or from
// where the ground comes near under it the first stands, how long one is along the deck, how
// far in from the deck's edges it stands, how far under the ground it goes and how far clear of
// a road's edge under the deck it keeps.
const (
	pierApart float32 = 24
	pierFrom  float32 = 10
	pierLong  float32 = 1.2
	pierIn    float32 = 1
	pierUnder float32 = 0.5
	pierClear float32 = 1.5
)

// piers adds the piers a deck stands on: one every pierApart where the ground lies more than
// abutClear under it and no road of the ground passes under, each from under its slab down
// into the ground
func (m *offMesh) piers(d *site.Deck, on *site.On, under func(geom.Vec) (float32, bool)) {
	if len(d.Bands) == 0 || under == nil {
		return
	}
	long := d.Length()
	from, to := d.Bands[0].From+pierIn, d.Bands[len(d.Bands)-1].To-pierIn
	if to-from < 1 {
		return
	}
	count := int((long - 2*pierFrom) / pierApart)
	for k := 0; k <= count; k++ {
		s := long/2 + (float32(k)-float32(count)/2)*pierApart
		at, way := d.Along(s)
		run := geom.NewVec(way.Y, -way.X)
		top := d.Height(s, 0) - deckFace
		ground, ok := under(at)
		if !ok || top-ground < abutClear || roadUnder(on, at, (to-from)/2+pierClear) {
			continue
		}
		thick := pierLong
		if m.piered != nil {
			thick = m.piered.hi[0] - m.piered.lo[0]
		}
		var corners [4]geom.Vec
		for q, c := range [4][2]float32{{from, -1}, {to, -1}, {to, 1}, {from, 1}} {
			corners[q] = at.Add(mul(way, c[0])).Add(mul(run, c[1]*thick/2))
		}
		if m.piered != nil {
			low := ground
			for _, c := range corners {
				if g, ok := under(c); ok {
					low = min(low, g)
				}
			}
			m.pier(d, s, from, to, low-pierUnder, top)
			continue
		}
		for q := range 4 {
			a, b := corners[q], corners[(q+1)%4]
			e := b.Sub(a)
			l := f32.Hypot(e.X, e.Y)
			up := [3]float32{e.Y / l, -e.X / l, 0}
			ga, _ := under(a)
			gb, _ := under(b)
			low := min(ga, gb, ground) - pierUnder
			m.quad(Pavement, &up, cornerAt(a, top), cornerAt(b, top), cornerAt(b, low),
				cornerAt(a, low))
		}
	}
}

// roadUnder reports whether a road of the ground passes within reach of a place
func roadUnder(on *site.On, at geom.Vec, reach float32) bool {
	if on == nil {
		return false
	}
	for i := range on.Beds {
		b := &on.Beds[i]
		for _, sec := range b.Sections {
			n := len(sec.At)
			mid := mul(sec.At[0].Add(sec.At[n-1]), 0.5)
			half := f32.Hypot(sec.At[n-1].X-sec.At[0].X, sec.At[n-1].Y-sec.At[0].Y) / 2
			// a section stands for the bed as far as the next: bedApart along
			if f32.Hypot(mid.X-at.X, mid.Y-at.Y) < half+reach+4 {
				return true
			}
		}
	}
	return false
}

// abutments adds the banks a deck lies on the ground by: wherever the ground lies near under
// it, at its ends and amid them, the road's bank runs on under the deck's sides and the ground
// is taken under it, closed across under the deck where the ground falls away from it; a road
// passing under the deck there closes it with its own bank and stands for the deck's sides
func (m *onMesh) abutments(d *site.Deck, under, road func(geom.Vec) (float32, bool)) {
	long := d.Length()
	if len(d.Bands) == 0 || long < 2*abutApart {
		return
	}
	right, left := d.Bands[0], d.Bands[len(d.Bands)-1]
	type section struct {
		ends [2]bankEnd
		at   [2]geom.Vec
		near bool
	}
	count := int(f32.Ceil(long / abutApart))
	secs := make([]section, count+1)
	for i := range secs {
		s := long * float32(i) / float32(count)
		at, way := d.Along(s)
		sec := &secs[i]
		sec.near = true
		for q, band := range [2]site.Band{right, left} {
			off := band.From
			out := mul(way, -1)
			if q == 1 {
				off, out = band.To, way
			}
			rim := at.Add(mul(way, off))
			h := d.Height(s, off) + band.Lift
			ground, ok := under(rim)
			sec.near = sec.near && ok && h-ground < abutClear
			foot, cut := footOf(under, rim, out, h)
			sec.ends[q], sec.at[q] = bankEnd{cornerAt(rim, h), out, foot, cut}, rim
		}
	}
	onRoad := func(at ...geom.Vec) bool {
		for _, p := range at {
			if _, ok := road(p); ok {
				return true
			}
		}
		return false
	}
	// an interval is the deck's on the ground where the ground lies near under an end of it
	taken := func(i int) bool {
		return i >= 0 && i < count && (secs[i].near || secs[i+1].near)
	}
	// closed across under the deck at a section, the way on along it
	closed := func(sec *section, on geom.Vec) {
		if onRoad(sec.at[0], sec.at[1], mul(sec.at[0].Add(sec.at[1]), 0.5)) {
			return
		}
		var ends [2]bankEnd
		for q := range 2 {
			rim := sec.ends[q].rim
			foot, cut := footOf(under, sec.at[q], on, rim[2])
			m.flat(Roadside, rim, sec.ends[q].foot, foot)
			m.take(sec.at[q], sec.ends[q].cut, cut)
			// the bank across leaves from under the deck's slab, not from its surface
			rim[2] -= abutUnder
			ends[q] = bankEnd{rim, on, foot, cut}
		}
		m.bank(under, ends[0], ends[1])
	}
	for i := range count {
		if !taken(i) {
			continue
		}
		last, next := &secs[i], &secs[i+1]
		for q := range 2 {
			// the deck's own ends stand on the road it goes on to, no road passing under
			if !(i > 0 && onRoad(last.at[q]) || i+1 < count && onRoad(next.at[q])) {
				m.bank(under, last.ends[q], next.ends[q])
			}
		}
		m.span(last.at[0], last.at[1], next.at[1], next.at[0])
		on := next.at[0].Sub(last.at[0])
		l := f32.Hypot(on.X, on.Y)
		if l == 0 {
			continue
		}
		on = mul(on, 1/l)
		if i > 0 && !taken(i-1) {
			closed(last, mul(on, -1))
		}
		if i+1 < count && !taken(i+1) {
			closed(next, on)
		}
	}
}

// heldUnder is the ground as a road passing under decks finds it: no higher than abutUnder
// under a deck's surface past abutIn of its ends, so a bank of the road's rises into the
// deck's slab and not through it
func heldUnder(under func(geom.Vec) (float32, bool), decks []*site.Deck,
) func(geom.Vec) (float32, bool) {
	if len(decks) == 0 {
		return under
	}
	return func(at geom.Vec) (float32, bool) {
		h, ok := under(at)
		for _, d := range decks {
			if top, over := d.Over(at, abutIn); ok && over {
				h = min(h, top-abutUnder)
			}
		}
		return h, ok
	}
}

// straight reports whether a section's places lie on one line, its ends'
func straight(at []geom.Vec) bool {
	a, b := at[0], at[len(at)-1]
	d := b.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 {
		return len(at) == 1
	}
	for _, p := range at[1 : len(at)-1] {
		if f32.Abs((p.X-a.X)*d.Y-(p.Y-a.Y)*d.X)/l > 0.005 {
			return false
		}
	}
	return true
}

// ground adds a junction's ground within its outline and its islands over it by their kerb,
// and takes the ground under them
func (m *onMesh) ground(h *site.Hub) {
	at := func(v geom.Vec, lift float32) corner3 { return cornerAt(v, h.Height(v)+lift) }
	for _, tr := range h.Middle {
		m.flat(Middle, at(tr[0], 0), at(tr[1], 0), at(tr[2], 0))
		m.take(tr[0], tr[1], tr[2])
	}
	for _, tr := range h.Isles {
		m.flat(Verge, at(tr[0], h.Kerb), at(tr[1], h.Kerb), at(tr[2], h.Kerb))
		m.take(tr[0], tr[1], tr[2])
	}
	for _, is := range h.Islands {
		ring := site.TurnedLeft(is)
		for i := range ring {
			a, b := ring[i], ring[(i+1)%len(ring)]
			ha, hb := h.Height(a), h.Height(b)
			m.face(Verge, a, b, [2]float32{ha, hb}, [2]float32{ha + h.Kerb, hb + h.Kerb}, true)
		}
	}
}

// plaza adds a square's or a car park's ground and, banked, the bank round it out to the ground,
// else its edge down to the ground, and takes the ground under them; the ground under a model of
// rooms is unbanked, its footing standing round it
func (m *onMesh) plaza(p *site.Plaza, under func(geom.Vec) (float32, bool), banked bool) {
	kind := shownAs(p.Kind)
	for i, tr := range p.Middle {
		hs := p.Highs[i]
		m.flat(kind, cornerAt(tr[0], hs[0]), cornerAt(tr[1], hs[1]), cornerAt(tr[2], hs[2]))
		m.take(tr[0], tr[1], tr[2])
	}
	if m.lined {
		for _, line := range p.Bays {
			d := line[1].Sub(line[0])
			l := f32.Hypot(d.X, d.Y)
			if l == 0 {
				continue
			}
			across := mul(geom.NewVec(-d.Y, d.X), 1/l)
			side := mul(across, paintWide/2)
			at := site.BayPieces(line)
			for q := 1; q < len(at); q++ {
				a, c := at[q-1], at[q]
				ha, hc := p.Height(a)+paintOver, p.Height(c)+paintOver
				m.line(cornerAt(a.Sub(side), ha), cornerAt(c.Sub(side), hc),
					cornerAt(c.Add(side), hc), cornerAt(a.Add(side), ha), across, across)
			}
		}
	}
	n := len(p.Outline)
	if !banked {
		// the ground's own edge round it, from where the ground lies up to it, so nothing is
		// seen through under the footing standing round it
		for i, a := range p.Outline {
			c, j := p.Outline[(i+1)%n], (i+1)%n
			d := c.Sub(a)
			steps := max(int(f32.Hypot(d.X, d.Y)/bankStep+0.999), 1)
			for q := range steps {
				t0, t1 := float32(q)/float32(steps), float32(q+1)/float32(steps)
				e0, e1 := a.Add(mul(d, t0)), a.Add(mul(d, t1))
				z0 := p.Heights[i] + (p.Heights[j]-p.Heights[i])*t0
				z1 := p.Heights[i] + (p.Heights[j]-p.Heights[i])*t1
				h0, ok0 := under(e0)
				h1, ok1 := under(e1)
				if ok0 && ok1 {
					m.face(Ground, e0, e1, [2]float32{min(h0, z0), min(h1, z1)},
						[2]float32{z0, z1}, true)
				}
			}
		}
		return
	}
	// the way out at a corner: between its two edges' ways out, the plaza on their left
	out := func(a, b geom.Vec) geom.Vec {
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			return geom.Vec{}
		}
		return geom.NewVec(d.Y/l, -d.X/l)
	}
	ends := make([]bankEnd, n)
	for i, at := range p.Outline {
		way := out(p.Outline[(i+n-1)%n], at).Add(out(at, p.Outline[(i+1)%n]))
		l := f32.Hypot(way.X, way.Y)
		if l < 0.1 {
			way, l = out(at, p.Outline[(i+1)%n]), 1
		}
		way = mul(way, 1/l)
		rim := cornerAt(at, p.Heights[i])
		foot, cut := footOf(under, at, way, rim[2])
		ends[i] = bankEnd{rim, way, foot, cut}
	}
	for i := range ends {
		m.bank(under, ends[i], ends[(i+1)%n])
	}
}

// reaching reports whether any of some places lies in a box
func reaching(box geom.AABB, at ...geom.Vec) bool {
	for _, p := range at {
		if p.X >= box.TopLeft.X && p.X <= box.BottomRight.X && p.Y >= box.TopLeft.Y &&
			p.Y <= box.BottomRight.Y {
			return true
		}
	}
	return false
}

// onGround is a surface with the map's roads on the ground over a core laid in: their beds
// and their junctions' grounds in the ground's place, each bank out to the ground as the
// surface tells it, the ground's own cut away under them; and its triangles' kinds, where
// given, with theirs
func (k *baking) onGround(s lib.Mesh, kinds []Kind, core geom.AABB,
	lv [2]lod.Level) (lib.Mesh, []Kind) {
	on := k.m.on
	if on == nil {
		return s, kinds
	}
	box := grown(core, onReach)
	add := onMesh{offMesh: offMesh{lined: lv[0] <= lod.L2}}
	var decks []*site.Deck
	if o := k.m.off; o != nil {
		for i := range o.Decks {
			if d := &o.Decks[i]; !d.Tube && boxReaches(d.Path, box) {
				decks = append(decks, d)
			}
		}
	}
	under := surfaceOver(s, grown(box, bankMost))
	held := heldUnder(under, decks)
	var by []laidBy
	laid := func(rank int, lay func()) {
		l := laidBy{tris: [2]int{len(add.kinds)}, taken: [2]int{len(add.taken)}, rank: rank}
		lay()
		l.tris[1], l.taken[1] = len(add.kinds), len(add.taken)
		by = append(by, l)
	}
	for i := range on.Beds {
		b := &on.Beds[i]
		in := false
		for q := range b.Sections {
			in = in || reaching(box, b.Sections[q].At...)
		}
		if !in {
			continue
		}
		rank := 0
		if b.Footway >= 0 {
			rank = 1
		}
		laid(rank, func() { add.bed(b, held) })
	}
	for i := range on.Hubs {
		if h := &on.Hubs[i]; reaching(box, h.Outline...) {
			laid(0, func() { add.ground(h) })
		}
	}
	for i := range on.Plazas {
		if p := &on.Plazas[i]; reaching(box, p.Outline...) {
			laid(1, func() { add.plaza(p, held, !k.raised[i]) })
		}
	}
	add.yield(by)
	// a deck told plainly stands clear of the ground on its own: its abutments where it is
	// drawn whole alone, on the ground as the roads under it leave it
	if len(decks) > 0 && lv[0] < lod.L4 {
		road := surfaceOver(lib.Mesh{Positions: add.pos}, grown(box, bankMost))
		left := func(at geom.Vec) (float32, bool) {
			if h, ok := road(at); ok {
				return h, true
			}
			return under(at)
		}
		for _, d := range decks {
			add.abutments(d, left, road)
		}
	}
	if len(add.kinds) == 0 && len(add.taken) == 0 {
		return s, kinds
	}
	s, kinds = cutAway(s, kinds, add.taken)
	tris := s.Triangles()
	// under what stands on the ground lies a floor of its own, of no surface's corners
	floor := floored(on, box)
	if len(s.Colors) == len(s.Positions) {
		s.Colors = append(slices.Clip(s.Colors), make([]float32, len(add.pos)+len(floor))...)
	}
	s.Positions = append(append(slices.Clip(s.Positions), add.pos...), floor...)
	s.Normals = append(slices.Clip(s.Normals), add.up...)
	for range len(floor) / 3 {
		s.Normals = append(s.Normals, 0, 0, 1)
	}
	s.Tags = slices.Clip(s.Tags)
	for i, kind := range add.kinds {
		tag := uint64(laidOn) | uint64(kind)
		if kind == Roadside && lv[0] >= lod.L4 {
			tag |= uint64(laidFar)
		}
		if add.lines[i] {
			tag |= uint64(laidLine)
		}
		s.Tags = append(s.Tags, tag)
	}
	for range len(floor) / 9 {
		s.Tags = append(s.Tags, uint64(laidOff)|uint64(Roadside))
	}
	if kinds != nil {
		kinds = append(slices.Clip(kinds[:tris]), add.kinds...)
		kinds = append(kinds, slices.Repeat([]Kind{Roadside}, len(floor)/9)...)
	}
	return s, kinds
}

// onUnder is how far under what stands on the ground its floor lies, metres
const onUnder float32 = 0.25

// floored are the triangles of the floors under what of the roads stands on the ground within
// a box, three corners each: under a bed from side to side, under a junction's ground and a
// square's, each onUnder under the lowest of what stands over it there. Where two surfaces
// meet a hair apart the floor shows between them, not the sky.
func floored(on *site.On, box geom.AABB) []float32 {
	var out []float32
	tri := func(a, b, c corner3) {
		if a != b && b != c && a != c {
			out = append(out, a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2])
		}
	}
	for i := range on.Beds {
		b := &on.Beds[i]
		last := len(b.Bands)
		// a section's two sides under the lowest of its bands
		side := func(q int) (corner3, corner3) {
			sec := &b.Sections[q]
			low := float32(math.Inf(1))
			for j := 0; j <= last; j++ {
				for _, band := range [2]int{max(j-1, 0), min(j, last-1)} {
					lift := float32(0)
					if last > 0 {
						lift = min(b.Bands[band].Lift, 0)
						if band < len(sec.Lifts) {
							lift = min(sec.Lifts[band], 0)
						}
					}
					low = min(low, sec.Height+sec.Tilt(j)+lift)
				}
			}
			return cornerAt(sec.At[0], low-onUnder), cornerAt(sec.At[last], low-onUnder)
		}
		for q := 1; q < len(b.Sections); q++ {
			if !reaching(box, b.Sections[q-1].At...) && !reaching(box, b.Sections[q].At...) {
				continue
			}
			a0, a1 := side(q - 1)
			c0, c1 := side(q)
			tri(a0, c0, c1)
			tri(a0, c1, a1)
		}
	}
	for i := range on.Hubs {
		h := &on.Hubs[i]
		if !reaching(box, h.Outline...) {
			continue
		}
		for _, tr := range h.Middle {
			tri(cornerAt(tr[0], h.Height(tr[0])-onUnder), cornerAt(tr[1], h.Height(tr[1])-onUnder),
				cornerAt(tr[2], h.Height(tr[2])-onUnder))
		}
	}
	for i := range on.Plazas {
		p := &on.Plazas[i]
		if !reaching(box, p.Outline...) {
			continue
		}
		for q, tr := range p.Middle {
			hs := p.Highs[q]
			tri(cornerAt(tr[0], hs[0]-onUnder), cornerAt(tr[1], hs[1]-onUnder),
				cornerAt(tr[2], hs[2]-onUnder))
		}
	}
	return out
}

// laidBy is what one bed or one junction's ground added to the roads' mesh: its triangles and
// the pieces of the plane it took, from and to, and its rank, a footway's over a road's
type laidBy struct {
	tris, taken [2]int
	rank        int
}

// yield cuts away what of the roads' own gives way to another's surface lying over it: a bank
// under any other's, a verge and a strip of green under one of a higher rank, so a footway
// leaves a road's pavement over its verge and through its bank
func (m *onMesh) yield(by []laidBy) {
	square := func(x, y float32) [2]int32 {
		return [2]int32{int32(math.Floor(float64(x / onSide))),
			int32(math.Floor(float64(y / onSide)))}
	}
	type surface struct {
		taken, owner int32
		lo, hi       geom.Vec
	}
	var surfaces []surface
	at := map[[2]int32][]int32{}
	ranked := false
	for o, l := range by {
		ranked = ranked || l.rank != by[0].rank
		for k := l.taken[0]; k < l.taken[1]; k++ {
			if m.taken[k].bank {
				continue
			}
			ring := m.taken[k].ring
			lo, hi := ring[0], ring[0]
			for _, p := range ring {
				lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
				hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
			}
			a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
			for x := a[0]; x <= b[0]; x++ {
				for y := a[1]; y <= b[1]; y++ {
					at[[2]int32{x, y}] = append(at[[2]int32{x, y}], int32(len(surfaces)))
				}
			}
			surfaces = append(surfaces, surface{int32(k), int32(o), lo, hi})
		}
	}
	out := offMesh{bridged: m.bridged, lined: m.lined}
	keep := func(t int) {
		out.pos = append(out.pos, m.pos[9*t:9*t+9]...)
		out.up = append(out.up, m.up[9*t:9*t+9]...)
		out.kinds, out.under = append(out.kinds, m.kinds[t]), append(out.under, m.under[t])
		out.lines = append(out.lines, m.lines[t])
	}
	var seen []int32
	cut, done := false, 0
	for o, l := range by {
		for t := done; t < l.tris[0]; t++ {
			keep(t)
		}
		done = l.tris[1]
		for t := l.tris[0]; t < l.tris[1]; t++ {
			kind := m.kinds[t]
			banked := kind == Roadside
			if !banked && !(ranked && (kind == Verge || kind == Green)) ||
				stepFace(m.pos[9*t:9*t+9]) {
				keep(t)
				continue
			}
			var tri [3]clearVertex
			for v := range 3 {
				copy(tri[v][:3], m.pos[9*t+3*v:9*t+3*v+3])
				copy(tri[v][3:6], m.up[9*t+3*v:9*t+3*v+3])
			}
			lo := geom.NewVec(min(tri[0][0], tri[1][0], tri[2][0]),
				min(tri[0][1], tri[1][1], tri[2][1]))
			hi := geom.NewVec(max(tri[0][0], tri[1][0], tri[2][0]),
				max(tri[0][1], tri[1][1], tri[2][1]))
			seen = seen[:0]
			a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
			for x := a[0]; x <= b[0]; x++ {
				for y := a[1]; y <= b[1]; y++ {
					for _, i := range at[[2]int32{x, y}] {
						s := &surfaces[i]
						over := int(s.owner) != o && (banked || by[s.owner].rank > l.rank)
						if over && s.hi.X >= lo.X && s.lo.X <= hi.X && s.hi.Y >= lo.Y &&
							s.lo.Y <= hi.Y && !slices.Contains(seen, i) {
							seen = append(seen, i)
						}
					}
				}
			}
			if len(seen) == 0 {
				keep(t)
				continue
			}
			slices.Sort(seen)
			pieces := [][]clearVertex{tri[:]}
			for _, i := range seen {
				pieces = without(pieces, m.taken[surfaces[i].taken])
			}
			cut = true
			for _, piece := range pieces {
				if thin(piece) {
					continue
				}
				for q := 2; q < len(piece); q++ {
					for _, v := range [3]clearVertex{piece[0], piece[q-1], piece[q]} {
						out.pos = append(out.pos, v[0], v[1], v[2])
						out.up = append(out.up, v[3], v[4], v[5])
					}
					out.kinds, out.under = append(out.kinds, kind), append(out.under, m.under[t])
					out.lines = append(out.lines, false)
				}
			}
		}
	}
	if !cut {
		return
	}
	for t := done; t < len(m.kinds); t++ {
		keep(t)
	}
	m.pos, m.up, m.kinds, m.under = out.pos, out.up, out.kinds, out.under
	m.lines = out.lines
}

// yieldThin is how wide, metres, what is left of a bank or a verge cut is at the least: a
// narrower sliver's corners would weld one to the next and draw its neighbours' after them
const yieldThin float32 = 0.02

// thin reports whether a piece left of a cut is a sliver: narrower than yieldThin all along
func thin(piece []clearVertex) bool {
	var long float32
	for i, v := range piece {
		w := piece[(i+1)%len(piece)]
		long = max(long, f32.Hypot(w[0]-v[0], w[1]-v[1]))
	}
	return spread(piece) < yieldThin*long
}

// the least of the ground's plane a piece left of a cut covers to count, square metres; and the
// fewest triangles a goroutine cuts
const (
	cutLeast float32 = 0.0005
	cutRun           = 4096
)

// cutAway is a surface with the ground's own cut away within convex pieces of the plane, each
// turning left, and its triangles' kinds, where given
func cutAway(s lib.Mesh, kinds []Kind, taken []taken) (lib.Mesh, []Kind) {
	if len(taken) == 0 {
		return s, kinds
	}
	square := func(x, y float32) [2]int32 {
		return [2]int32{int32(math.Floor(float64(x / onSide))),
			int32(math.Floor(float64(y / onSide)))}
	}
	type bounds struct{ lo, hi geom.Vec }
	boxes := make([]bounds, len(taken))
	by := map[[2]int32][]int32{}
	for i, piece := range taken {
		ring := piece.ring
		lo, hi := ring[0], ring[0]
		for _, p := range ring {
			lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
			hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
		}
		boxes[i] = bounds{lo, hi}
		a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
		for x := a[0]; x <= b[0]; x++ {
			for y := a[1]; y <= b[1]; y++ {
				by[[2]int32{x, y}] = append(by[[2]int32{x, y}], int32(i))
			}
		}
	}
	normals, colours := len(s.Normals) == len(s.Positions), len(s.Colors) == len(s.Positions)
	// the triangles cut a run at a time, each run on a goroutine of its own, put together in turn
	runs := max(1, min(runtime.GOMAXPROCS(0), s.Triangles()/cutRun))
	cut := make([]lib.Mesh, runs)
	cutKinds := make([][]Kind, runs)
	_ = inTurn(runs, func(r int) error {
		t0, t1 := s.Triangles()*r/runs, s.Triangles()*(r+1)/runs
		out := lib.Mesh{}
		var kept []Kind
		var seen []int32
		for t := t0; t < t1; t++ {
			var tri [3]clearVertex
			for v := range 3 {
				copy(tri[v][:3], s.Positions[9*t+3*v:9*t+3*v+3])
				if normals {
					copy(tri[v][3:6], s.Normals[9*t+3*v:9*t+3*v+3])
				}
				if colours {
					copy(tri[v][6:9], s.Colors[9*t+3*v:9*t+3*v+3])
				}
			}
			pieces := [][]clearVertex{tri[:]}
			if !stepFace(s.Positions[9*t : 9*t+9]) {
				lo := geom.NewVec(min(tri[0][0], tri[1][0], tri[2][0]),
					min(tri[0][1], tri[1][1], tri[2][1]))
				hi := geom.NewVec(max(tri[0][0], tri[1][0], tri[2][0]),
					max(tri[0][1], tri[1][1], tri[2][1]))
				seen = seen[:0]
				a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
				for x := a[0]; x <= b[0]; x++ {
					for y := a[1]; y <= b[1]; y++ {
						for _, i := range by[[2]int32{x, y}] {
							r := boxes[i]
							if r.hi.X >= lo.X && r.lo.X <= hi.X && r.hi.Y >= lo.Y &&
								r.lo.Y <= hi.Y && !slices.Contains(seen, i) {
								seen = append(seen, i)
							}
						}
					}
				}
				slices.Sort(seen)
				for _, i := range seen {
					pieces = without(pieces, taken[i])
				}
			}
			for _, piece := range pieces {
				for q := 2; q < len(piece); q++ {
					for _, v := range [3]clearVertex{piece[0], piece[q-1], piece[q]} {
						out.Positions = append(out.Positions, v[0], v[1], v[2])
						if normals {
							out.Normals = append(out.Normals, v[3], v[4], v[5])
						}
						if colours {
							out.Colors = append(out.Colors, v[6], v[7], v[8])
						}
					}
					out.Tags = append(out.Tags, s.Tags[t])
					if kinds != nil {
						kept = append(kept, kinds[t])
					}
				}
			}
		}
		cut[r], cutKinds[r] = out, kept
		return nil
	})
	out := lib.Mesh{}
	var kept []Kind
	for r := range runs {
		out.Positions = append(out.Positions, cut[r].Positions...)
		out.Normals = append(out.Normals, cut[r].Normals...)
		out.Colors = append(out.Colors, cut[r].Colors...)
		out.Tags = append(out.Tags, cut[r].Tags...)
		kept = append(kept, cutKinds[r]...)
	}
	if kinds == nil {
		kept = nil
	}
	return out, kept
}

// without is what is left of convex pieces once a convex piece of the plane is cut out of them
func without(pieces [][]clearVertex, t taken) [][]clearVertex {
	ring := t.ring
	var out [][]clearVertex
	for _, piece := range pieces {
		within := piece
		var outside [][]clearVertex
		for _, q := range t.order {
			var past []clearVertex
			within, past = partedBy(within, ring[q], ring[(q+1)%len(ring)])
			if len(past) >= 3 {
				outside = append(outside, past)
			}
			if len(within) < 3 {
				break
			}
		}
		if len(within) < 3 || spread(within) < cutLeast {
			out = append(out, piece)
			continue
		}
		// every piece left stays, however small: a sliver dropped is a hole, and a gap in the
		// corners a neighbour's edge is mended by
		out = append(out, outside...)
	}
	return out
}
