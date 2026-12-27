package mosaic

import (
	"cmp"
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
const BandsRules = 66

// onMesh is the triangles of the roads on the ground and the ground they take: each convex
// piece of the plane the ground's own is cut out of
type onMesh struct {
	offMesh
	taken []taken
	// how high a bank stands at the most, metres, a higher one a wall of the structure at the
	// road's edge; zero, every bank as it is
	bankWall float32
	// banking counts the banks being laid: what is taken meanwhile lies under a bank
	banking int
	// whether a place lies on paved ground, a terrace's top, an apron or a square, or a
	// built-up block's paved ground, nil none asked, and the surface an outer verge along it
	// is paved in
	paved   func(geom.Vec) bool
	pavedAs Kind
	// the edges the ground's own is drawn to: it lay near them
	meets [][2]corner3
	// the lines across the banks the ground is cut to, short of their feet, as high as the banks
	feet [][2]corner3
}

// kerb adds a kerb's face, of the pavement's stone, or a wall's of the structure where it stands
// as high as a low wall
func (m *onMesh) kerb(a, b geom.Vec, low, high [2]float32, right bool) {
	k := Pavement
	if max(high[0]-low[0], high[1]-low[1]) >= kerbWall {
		k = m.structure
	}
	m.face(k, a, b, low, high, right)
}

// kerbWall is how high a kerb's face stands at the least to be a wall, metres
const kerbWall = 0.3

// vergePaved is how far past a bed's edge paved ground is looked for, metres
const vergePaved = 0.3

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
func paintLines(b *site.Bed, over float32, line func(a, b, c, d corner3, x, y geom.Vec)) {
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
	// how high a section stands so far across it from its place j, as it tilts
	high := func(s *site.Section, j int, in float32) float32 {
		k := j + 1
		if in < 0 {
			k = j - 1
		}
		if s.Tilts == nil || k < 0 || k >= len(s.At) {
			return s.Height + s.Tilt(j)
		}
		d := s.At[k].Sub(s.At[j])
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			return s.Height + s.Tilt(j)
		}
		return s.Height + s.Tilt(j) + (s.Tilt(k)-s.Tilt(j))*f32.Abs(in)/l
	}
	// a line along the edge j of the bands, so far in from it, dashed or not
	lined := func(j int, in float32, dashed bool) {
		at := func(i int, t float32) (geom.Vec, geom.Vec, float32) {
			a, c := &b.Sections[i-1], &b.Sections[i]
			p := a.At[j].Add(mul(across[i-1], in))
			q := c.At[j].Add(mul(across[i], in))
			x := mul(across[i-1], 1-t).Add(mul(across[i], t))
			ha, hc := high(a, j, in), high(c, j, in)
			return p.Add(mul(q.Sub(p), t)), x, ha + (hc-ha)*t + over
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
	// a carriageway's width at a section, its stripes spread over it as over the zebra's first
	width := func(i int) float32 {
		d := b.Sections[i].At[c1+1].Sub(b.Sections[i].At[c0])
		return f32.Hypot(d.X, d.Y)
	}
	for _, z := range b.Zebras {
		stripes := b.Stripes(z)
		w0 := width(z.From)
		for i := z.From + 1; i <= z.To; i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			ka, kc := width(i-1)/w0, width(i)/w0
			for _, s := range stripes {
				line(cornerAt(a.At[c0].Add(mul(across[i-1], s[0]*ka)), high(a, c0, s[0]*ka)+over),
					cornerAt(c.At[c0].Add(mul(across[i], s[0]*kc)), high(c, c0, s[0]*kc)+over),
					cornerAt(c.At[c0].Add(mul(across[i], s[1]*kc)), high(c, c0, s[1]*kc)+over),
					cornerAt(a.At[c0].Add(mul(across[i-1], s[1]*ka)), high(a, c0, s[1]*ka)+over),
					across[i-1], across[i])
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
	for _, r := range convexOf(ring) {
		order := make([]int, len(r))
		for k := range order {
			order[k] = k
		}
		m.taken = append(m.taken, taken{r, order, m.banking > 0})
	}
}

// convexOf is a ring as convex pieces of the plane, each the way round that turns left: itself,
// or its triangles where it folds on itself; none of fewer than three corners
func convexOf(ring []geom.Vec) [][]geom.Vec {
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
		return nil
	}
	if turn(ring) < 0 {
		slices.Reverse(ring)
	}
	if convex(ring) {
		return [][]geom.Vec{ring}
	}
	var out [][]geom.Vec
	for q := 2; q < len(ring); q++ {
		out = append(out, convexOf([]geom.Vec{ring[0], ring[q-1], ring[q]})...)
	}
	return out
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
			if b.Walked(i, j) || (band.Kind == site.Footway || band.Kind == site.Verge) &&
				(b.Alongside(i-1) || b.Alongside(i)) {
				kind = Pavement
			}
			// a pedestrian street's verge is its own stone's skirt
			if band.Kind == site.Verge && (j > 0 && bands[j-1].Kind == site.Pedestrian ||
				j+1 < len(bands) && bands[j+1].Kind == site.Pedestrian) {
				kind = Pavement
			}
			// whether the band lies on paved ground anywhere across it
			on := func() bool {
				for _, across := range [3]float32{0.1, 0.5, 0.9} {
					from := a.At[j].Add(mul(a.At[j+1].Sub(a.At[j]), across))
					to := c.At[j].Add(mul(c.At[j+1].Sub(c.At[j]), across))
					for _, along := range [3]float32{0, 0.5, 1} {
						if m.paved(from.Add(mul(to.Sub(from), along))) {
							return true
						}
					}
				}
				return false
			}
			// a footway over paved ground is that ground's: a path to a door is no patch of
			// its own on the pavement before it
			if band.Kind == site.Footway && m.paved != nil && on() {
				kind = m.pavedAs
			}
			if band.Kind == site.Verge && m.paved != nil && (j == 0 || j == last-1) {
				// an outer verge with paved ground past it is paved as an apron is
				e := min(j, 1)
				past := func(sec *site.Section) bool {
					at := sec.At[j+e]
					return m.paved(at.Add(mul(sec.Out[e], vergePaved)))
				}
				// and one lying on paved ground itself
				if past(a) || past(c) || on() {
					kind = m.pavedAs
				}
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
				m.kerb(a.At[j+1], c.At[j+1],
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
				m.kerb(a.At[j], c.At[j], [2]float32{la, lc},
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
		paintLines(b, m.paint, m.line)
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
			// the ground drawn to the corner itself has no bank round it
			if h, ok := under(sec.At[j]); ok && f32.Abs(ends[j].rim[2]-h) <= edgeDrawn {
				continue
			}
			m.flat(Roadside, ends[j].rim, feet[i][side], ends[j].foot)
			m.footed(bankEnd{rim: ends[j].rim, foot: feet[i][side], cut: cuts[i][side]}, ends[j])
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
			m.kerb(a.At[w+e], c.At[w+e], [2]float32{min(ha, ra), min(hc, rc)},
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

// footed has the ground drawn to a bank where it is cut short of the bank's foot, from an end
// of the bank to the next: cut there it stood a lip over a bank rising to it
func (m *onMesh) footed(a, c bankEnd) {
	on := func(e bankEnd) (corner3, bool) {
		whole := f32.Hypot(e.foot[0]-e.rim[0], e.foot[1]-e.rim[1])
		part := f32.Hypot(e.cut.X-e.rim[0], e.cut.Y-e.rim[1])
		if whole == 0 || part <= meetNear {
			return corner3{}, false
		}
		return cornerAt(e.cut, e.rim[2]+(e.foot[2]-e.rim[2])*part/whole), true
	}
	p, okP := on(a)
	q, okQ := on(c)
	if okP && okQ {
		m.feet = append(m.feet, [2]corner3{p, q})
	}
}

// A road's edge and the ground, metres: how far over or under the edge the ground lies at the
// most to be drawn to it, a wall standing at an edge it lies farther off, how high the wall
// stands at the most, a bank past it taking the rest, how far the ground amid two of its ends
// may lie off the line between theirs before the wall is told there too, how many times over,
// and how far within its outline the face under a building's ground stands.
const (
	edgeDrawn    float32 = 0.6
	edgeWallMost float32 = 0.6
	edgeWallNear float32 = 0.03
	edgeHalvings         = 4
	padFaceIn    float32 = 0.04
)

// bank adds what stands past a road's edge from one of its ends to the other and takes the
// ground under it: nothing where the ground lies within edgeDrawn of the edge, drawn to it
// there (met); else a wall of the pavement's stone at the edge, as high as the ground lies off
// it up to edgeWallMost, and a bank past the wall's other edge for the rest
func (m *onMesh) bank(under func(geom.Vec) (float32, bool), a, c bankEnd) {
	m.edged(under, a, c, edgeHalvings)
}

func (m *onMesh) edged(under func(geom.Vec) (float32, bool), a, c bankEnd, depth int) {
	plan := func(c corner3) geom.Vec { return geom.NewVec(c[0], c[1]) }
	ga, okA := under(plan(a.rim))
	gc, okC := under(plan(c.rim))
	if !okA || !okC {
		m.slope(under, a, c)
		return
	}
	da, dc := a.rim[2]-ga, c.rim[2]-gc
	most := max(f32.Abs(da), f32.Abs(dc))
	d := plan(c.rim).Sub(plan(a.rim))
	outRight := d.Y*a.out.X-d.X*a.out.Y > 0
	switch {
	case m.bankWall > 0 && most > m.bankWall:
		// a wall of the structure at the road's edge, the ground meeting its foot or top
		m.face(m.structure, plan(a.rim), plan(c.rim),
			[2]float32{min(a.rim[2], ga), min(c.rim[2], gc)},
			[2]float32{max(a.rim[2], ga), max(c.rim[2], gc)}, outRight == (da+dc > 0))
		return
	case most <= edgeDrawn:
		m.meets = append(m.meets, [2]corner3{a.rim, c.rim})
		return
	}
	// told amid too where the ground crosses the edge between the ends, or lies off the line
	// between its heights at them
	if out := a.out.Add(c.out); depth > 0 && f32.Hypot(out.X, out.Y) > 0 {
		t := float32(0.5)
		crossing := da*dc < 0 && min(f32.Abs(da), f32.Abs(dc)) > edgeWallNear
		if crossing {
			t = da / (da - dc)
		}
		mid := bankEnd{out: mul(out, 1/f32.Hypot(out.X, out.Y))}
		for q := range 3 {
			mid.rim[q] = a.rim[q] + (c.rim[q]-a.rim[q])*t
		}
		gm, ok := under(plan(mid.rim))
		if ok && (crossing || f32.Abs(mid.rim[2]-gm-(da+(dc-da)*t)) > edgeWallNear) {
			mid.foot, mid.cut = footOf(under, plan(mid.rim), mid.out, mid.rim[2])
			m.edged(under, a, mid, depth-1)
			m.edged(under, mid, c, depth-1)
			return
		}
	}
	// the wall, and the bank from its other edge
	wa, wc := a.rim[2], c.rim[2]
	a.rim[2] -= min(max(da, -edgeWallMost), edgeWallMost)
	c.rim[2] -= min(max(dc, -edgeWallMost), edgeWallMost)
	m.face(Pavement, plan(a.rim), plan(c.rim),
		[2]float32{min(wa, a.rim[2]), min(wc, c.rim[2])},
		[2]float32{max(wa, a.rim[2]), max(wc, c.rim[2])}, outRight == (da+dc > 0))
	a.foot, a.cut = footOf(under, plan(a.rim), a.out, a.rim[2])
	c.foot, c.cut = footOf(under, plan(c.rim), c.out, c.rim[2])
	m.slope(under, a, c)
}

// slope adds the bank past a road's edge from one of its ends to the other, told amid the two
// too wherever the ground does not lie as the line between their feet does, and takes the
// ground under it
func (m *onMesh) slope(under func(geom.Vec) (float32, bool), a, c bankEnd) {
	plan := func(c corner3) geom.Vec { return geom.NewVec(c[0], c[1]) }
	m.banking++
	defer func() { m.banking-- }()
	// the feet told between the ends, each with how far along from a to c it stands
	ends := []bankEnd{a}
	along := []float32{0}
	var amid func(a, c bankEnd, ta, tc float32, depth int)
	amid = func(a, c bankEnd, ta, tc float32, depth int) {
		out := a.out.Add(c.out)
		l := f32.Hypot(out.X, out.Y)
		if depth == 0 || l == 0 {
			ends, along = append(ends, c), append(along, tc)
			return
		}
		mid := bankEnd{out: mul(out, 1/l)}
		for q := range 3 {
			mid.rim[q] = (a.rim[q] + c.rim[q]) / 2
		}
		mid.foot, mid.cut = footOf(under, geom.NewVec(mid.rim[0], mid.rim[1]), mid.out, mid.rim[2])
		off := f32.Hypot(mid.foot[0]-(a.foot[0]+c.foot[0])/2, mid.foot[1]-(a.foot[1]+c.foot[1])/2)
		if off <= footNear && f32.Abs(mid.foot[2]-(a.foot[2]+c.foot[2])/2) <= footHigh {
			ends, along = append(ends, c), append(along, tc)
			return
		}
		tm := (ta + tc) / 2
		amid(a, mid, ta, tm, depth-1)
		amid(mid, c, tm, tc, depth-1)
	}
	amid(a, c, 0, 1, footHalvings)
	// a strip from the road's edge to the feet, its edge told where each foot is: no fan of
	// slivers from the edge's two ends
	rimAt := func(t float32) corner3 {
		var r corner3
		for q := range 3 {
			r[q] = a.rim[q] + (c.rim[q]-a.rim[q])*t
		}
		return r
	}
	for k := 1; k < len(ends); k++ {
		r0, r1 := rimAt(along[k-1]), rimAt(along[k])
		m.flat(Roadside, r0, ends[k-1].foot, ends[k].foot)
		m.flat(Roadside, r0, ends[k].foot, r1)
		m.footed(ends[k-1], ends[k])
		// taken as the two triangles it is drawn as: a ring of its four corners was cut
		// otherwise by a whole bake and by a square baked anew
		m.take(plan(r0), ends[k-1].cut, ends[k].cut)
		m.take(plan(r0), ends[k].cut, plan(r1))
	}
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

// span is how far apart the piers of a deck stand: as the game says of its road's highway, else
// pierApart
func (k *baking) span(d *site.Deck) float32 {
	if k.b.Span == nil || k.n == nil || d.Stretch < 0 || d.Stretch >= len(k.n.Stretches) {
		return pierApart
	}
	if apart := k.b.Span(k.n.Stretches[d.Stretch].Highway); apart > 0 {
		return apart
	}
	return pierApart
}

// piers adds the piers a deck stands on: one every apart where the ground lies more than
// abutClear under it and no road of the ground passes under, each from under its slab down
// into the ground
func (m *offMesh) piers(d *site.Deck, on *site.On, under func(geom.Vec) (float32, bool),
	apart float32) {
	if len(d.Bands) == 0 || under == nil {
		return
	}
	long := d.Length()
	from, to := d.Bands[0].From+pierIn, d.Bands[len(d.Bands)-1].To-pierIn
	if to-from < 1 {
		return
	}
	count := int((long - 2*pierFrom) / apart)
	for k := 0; k <= count; k++ {
		s := long/2 + (float32(k)-float32(count)/2)*apart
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
			m.quad(m.structure, &up, cornerAt(a, top), cornerAt(b, top), cornerAt(b, low),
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
		m.slope(under, ends[0], ends[1])
	}
	for i := range count {
		if !taken(i) {
			continue
		}
		last, next := &secs[i], &secs[i+1]
		for q := range 2 {
			// the deck's own ends stand on the road it goes on to, no road passing under
			if !(i > 0 && onRoad(last.at[q]) || i+1 < count && onRoad(next.at[q])) {
				m.slope(under, last.ends[q], next.ends[q])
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
	lay := func(kind Kind, of [][3]geom.Vec) {
		for _, tr := range of {
			m.flat(kind, at(tr[0], 0), at(tr[1], 0), at(tr[2], 0))
			m.take(tr[0], tr[1], tr[2])
		}
	}
	driven := h.Middle
	if len(h.Walked) > 0 {
		driven = h.Driven
		lay(shownAs(h.As), h.Walked)
	}
	lay(Middle, driven)
	for _, tr := range h.Isles {
		if h.Walks(tr[0]) {
			continue
		}
		m.flat(Verge, at(tr[0], h.Kerb), at(tr[1], h.Kerb), at(tr[2], h.Kerb))
		m.take(tr[0], tr[1], tr[2])
	}
	for _, is := range h.Islands {
		if h.Walks(is[0]) {
			continue
		}
		ring := site.TurnedLeft(is)
		for i := range ring {
			a, b := ring[i], ring[(i+1)%len(ring)]
			ha, hb := h.Height(a), h.Height(b)
			m.face(Verge, a, b, [2]float32{ha, hb}, [2]float32{ha + h.Kerb, hb + h.Kerb}, true)
		}
	}
}

// plaza adds a square's or a car park's ground and, banked, the bank round it out to the ground,
// else its edge down to the ground, and takes the ground under them; the ground under a
// building is unbanked, the building's walls standing round it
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
				ha, hc := p.Height(a)+m.paint, p.Height(c)+m.paint
				m.line(cornerAt(a.Sub(side), ha), cornerAt(c.Sub(side), hc),
					cornerAt(c.Add(side), hc), cornerAt(a.Add(side), ha), across, across)
			}
		}
	}
	n := len(p.Outline)
	if !banked {
		// a face of stone under its edge, from where the ground lies up to it and just within
		// it, so nothing is seen through under the walls standing round it and none lies in
		// their own faces
		for i, a := range p.Outline {
			j := (i + 1) % n
			m.footing(under, a, p.Outline[j], p.Heights[i], p.Heights[j], edgeHalvings)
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

// footing adds the face of stone under an edge of a building's ground from a to c, so high at
// them, down to the ground and under it, told amid the two too where the ground falls away
// from the line between its heights at them
func (m *onMesh) footing(under func(geom.Vec) (float32, bool), a, c geom.Vec, za, zc float32,
	depth int) {
	d := c.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	ha, okA := under(a)
	hc, okC := under(c)
	if l == 0 || !okA || !okC {
		return
	}
	mid := a.Add(mul(d, 0.5))
	if hm, ok := under(mid); ok && depth > 0 && l > 2*bankStep &&
		hm < (ha+hc)/2-bankUnder/2 {
		m.footing(under, a, mid, za, (za+zc)/2, depth-1)
		m.footing(under, mid, c, (za+zc)/2, zc, depth-1)
		return
	}
	if ha >= za && hc >= zc {
		return
	}
	in := mul(geom.NewVec(-d.Y, d.X), padFaceIn/l)
	m.face(Pavement, a.Add(in), c.Add(in),
		[2]float32{min(ha-bankUnder, za), min(hc-bankUnder, zc)}, [2]float32{za, zc}, true)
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
	add := onMesh{offMesh: offMesh{lined: lv[0] <= lod.L2, paint: k.paint(),
		structure: k.structure}, bankWall: k.b.BankWall}
	switch {
	case k.m.terraces != nil:
		add.paved, add.pavedAs = k.pavedAt(), cmp.Or(k.b.Terraces.Apron, Pavement)
	case k.paving != nil:
		add.paved, add.pavedAs = k.paving.at, Pavement
	}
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
		p := &on.Plazas[i]
		if !reaching(box, p.Outline...) || p.Kind == site.Building && !k.raised[i] &&
			k.onTerrace(on.Buildings[p.Building]) {
			continue
		}
		// a building's ground has no bank: the building's own walls stand down to the ground
		faced := p.Kind == site.Building
		laid(1, func() { add.plaza(p, held, !faced) })
		by[len(by)-1].faced = faced
	}
	top, face := k.b.Terraces.Top, k.b.Terraces.Face
	apron := cmp.Or(k.b.Terraces.Apron, Pavement)
	for i := range on.Aprons {
		a := &on.Aprons[i]
		if reaching(box, a.Rings[0]...) {
			laid(2, func() { add.apron(a, apron, face) })
		}
	}
	for i := range on.Terraces {
		t := &on.Terraces[i]
		for _, r := range t.Rings {
			if reaching(box, r...) {
				laid(2, func() { add.terrace(t, top, face, k.m.terraces.banked) })
				break
			}
		}
	}
	add.yield(by)
	add.steps(by)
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
	// from afar a tear along an edge is narrower than a pixel, and the ground's triangles run
	// past thousands of corners each
	passes := meetPasses
	if lv[0] >= lod.L4 {
		passes = 0
	}
	s, kinds = met(s, kinds, slices.Concat(add.meets, add.feet), passes)
	tris := s.Triangles()
	// under what stands on the ground lies a floor of its own, of no surface's corners
	floor, floors := floored(on, box)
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
	for _, kind := range floors {
		s.Tags = append(s.Tags, uint64(laidOff)|uint64(kind))
	}
	if kinds != nil {
		kinds = append(slices.Clip(kinds[:tris]), add.kinds...)
		kinds = append(kinds, floors...)
	}
	return s, kinds
}

// onUnder is how far under what stands on the ground its floor lies, metres
const onUnder float32 = 0.25

// floored are the triangles of the floors under what of the roads stands on the ground within
// a box, three corners each, and the kind each is drawn as: under a bed from side to side, as
// its middle band, under a junction's ground and a square's, as they are, under a terrace's and
// an apron's, each onUnder under the lowest of what stands over it there. Where two surfaces
// meet a hair apart the floor shows between them, neither the sky nor another surface.
func floored(on *site.On, box geom.AABB) ([]float32, []Kind) {
	var out []float32
	var kinds []Kind
	tri := func(kind Kind, a, b, c corner3) {
		if a != b && b != c && a != c {
			out = append(out, a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2])
			kinds = append(kinds, kind)
		}
	}
	for i := range on.Beds {
		b := &on.Beds[i]
		last := len(b.Bands)
		kind := Roadside
		if last > 0 {
			kind = shownAs(b.Bands[last/2].Kind)
		}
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
			tri(kind, a0, c0, c1)
			tri(kind, a0, c1, a1)
		}
	}
	for i := range on.Hubs {
		h := &on.Hubs[i]
		if !reaching(box, h.Outline...) {
			continue
		}
		for _, tr := range h.Middle {
			tri(Middle, cornerAt(tr[0], h.Height(tr[0])-onUnder),
				cornerAt(tr[1], h.Height(tr[1])-onUnder),
				cornerAt(tr[2], h.Height(tr[2])-onUnder))
		}
	}
	for i := range on.Plazas {
		p := &on.Plazas[i]
		if !reaching(box, p.Outline...) {
			continue
		}
		// under a building as the stone under its edge
		kind := shownAs(p.Kind)
		if p.Kind == site.Building {
			kind = Pavement
		}
		for q, tr := range p.Middle {
			hs := p.Highs[q]
			tri(kind, cornerAt(tr[0], hs[0]-onUnder), cornerAt(tr[1], hs[1]-onUnder),
				cornerAt(tr[2], hs[2]-onUnder))
		}
	}
	for i := range on.Terraces {
		t := &on.Terraces[i]
		if !reaching(box, t.Rings[0]...) {
			continue
		}
		for _, tr := range t.Middle {
			tri(Roadside, cornerAt(tr[0], t.Height(tr[0])-onUnder),
				cornerAt(tr[1], t.Height(tr[1])-onUnder),
				cornerAt(tr[2], t.Height(tr[2])-onUnder))
		}
	}
	for i := range on.Aprons {
		a := &on.Aprons[i]
		if !reaching(box, a.Rings[0]...) {
			continue
		}
		for q, tr := range a.Middle {
			hs := a.Highs[q]
			tri(Roadside, cornerAt(tr[0], hs[0]-onUnder), cornerAt(tr[1], hs[1]-onUnder),
				cornerAt(tr[2], hs[2]-onUnder))
		}
	}
	return out, kinds
}

// laidBy is what one bed or one junction's ground added to the roads' mesh: its triangles and
// the pieces of the plane it took, from and to, and its rank, a footway's over a road's
type laidBy struct {
	tris, taken [2]int
	rank        int
	// faced says its edges stand faces of their own down to the ground
	faced bool
}

// holding is a triangle of the plane a road's ground lies on, the way round that turns left:
// whose, and how firmly its kind holds its place
type holding struct {
	ring   [3]geom.Vec
	high   [3]float32
	owner  int32
	hold   int
	lo, hi geom.Vec
}

// holdingOf is the holding a triangle of a road's ground is, owner o's: none a painted
// line's, a face's, a sliver's or one of a kind that holds no place
func holdingOf(p []float32, kind Kind, line bool, o int) (h holding, ok bool) {
	hold := holdOf(kind)
	if hold == 0 || line || stepFace(p) {
		return h, false
	}
	h = holding{ring: [3]geom.Vec{geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]),
		geom.NewVec(p[6], p[7])}, high: [3]float32{p[2], p[5], p[8]},
		owner: int32(o), hold: hold}
	wound := (h.ring[1].X-h.ring[0].X)*(h.ring[2].Y-h.ring[0].Y) -
		(h.ring[1].Y-h.ring[0].Y)*(h.ring[2].X-h.ring[0].X)
	if f32.Abs(wound) < 2*cutLeast {
		return h, false
	}
	if wound < 0 {
		h.ring[1], h.ring[2] = h.ring[2], h.ring[1]
		h.high[1], h.high[2] = h.high[2], h.high[1]
	}
	h.lo = geom.NewVec(min(p[0], p[3], p[6]), min(p[1], p[4], p[7]))
	h.hi = geom.NewVec(max(p[0], p[3], p[6]), max(p[1], p[4], p[7]))
	return h, true
}

// height is how high the holding's ground stands at a place of its plane
func (h *holding) height(at geom.Vec) float32 {
	a, b, c := h.ring[0], h.ring[1], h.ring[2]
	d := (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
	u := ((at.X-a.X)*(c.Y-a.Y) - (at.Y-a.Y)*(c.X-a.X)) / d
	v := ((b.X-a.X)*(at.Y-a.Y) - (b.Y-a.Y)*(at.X-a.X)) / d
	return h.high[0] + (h.high[1]-h.high[0])*u + (h.high[2]-h.high[0])*v
}

// How far apart at the most a ground cut to another's edge and that other stand there to meet
// at one height: a verge and whatever it is cut to, two ways walked, two carriageways, metres.
const (
	flushSoft  float32 = 1.5
	flushPaved float32 = 0.5
	flushHard  float32 = kerbWall
)

// flush reports whether a ground of a hold cut to the edge of another's meets it at the
// other's height, standing by apart from it there: a verge whatever it is cut to, a way
// walked another half a metre apart at the most, a carriageway another within a kerb's
// height. A pavement stands its kerb over a carriageway, a square's ground on its own plane.
func flush(hold, over int, by float32) bool {
	switch {
	case hold == 1:
		return by <= flushSoft
	case hold == 2 || hold != over:
		return false
	case hold == 3:
		return by <= flushPaved
	}
	return by <= flushHard
}

// holdOf is how firmly a kind of the roads' own holds its place where another road's ground
// lies on it: what is driven on over what is walked on, that over a square's ground and that
// over a verge; zero what takes no part. site's own table for the flaws it counts is its twin.
func holdOf(k Kind) int {
	switch k {
	case Carriageway, Middle, Crossing, Separator:
		return 4
	case Pavement, Footway, Steps:
		return 3
	case Square, CarPark, Track:
		return 2
	case Verge, Green:
		return 1
	}
	return 0
}

// How far apart along a kerb's face it is asked what lies either side of it, and how far out
// of the face, metres.
const (
	faceApart float32 = 0.25
	faceOut   float32 = 0.03
)

// faceLeft is what is left of a step's face, two of its corners at one place, where joined
// tells the places either side of it need none: its triangles, and whether it is left whole
func faceLeft(tri [3]clearVertex, joined func(a, b geom.Vec) bool) (left [][3]clearVertex,
	whole bool) {
	same := func(a, b int) bool { return tri[a][0] == tri[b][0] && tri[a][1] == tri[b][1] }
	i, j, k := 0, 1, 2
	switch {
	case same(1, 2):
		i, j, k = 1, 2, 0
	case same(0, 2):
		i, j, k = 2, 0, 1
	}
	from := geom.NewVec(tri[i][0], tri[i][1])
	along := geom.NewVec(tri[k][0]-from.X, tri[k][1]-from.Y)
	long := f32.Hypot(along.X, along.Y)
	if long < faceOut {
		return nil, true
	}
	out := geom.NewVec(-along.Y/long*faceOut, along.X/long*faceOut)
	n := int(math.Ceil(float64(long / faceApart)))
	gone := make([]bool, n)
	whole = true
	for q := range gone {
		u := (float32(q) + 0.5) / float32(n)
		at := geom.NewVec(from.X+along.X*u, from.Y+along.Y*u)
		gone[q] = joined(at.Add(out), at.Sub(out))
		whole = whole && !gone[q]
	}
	if whole {
		return nil, true
	}
	at := func(v int, u float32) (c clearVertex) {
		for q := range c {
			c[q] = tri[v][q] + (tri[k][q]-tri[v][q])*u
		}
		return c
	}
	for q := 0; q < n; q++ {
		if gone[q] {
			continue
		}
		first := q
		for q+1 < n && !gone[q+1] {
			q++
		}
		u0, u1 := float32(first)/float32(n), float32(q+1)/float32(n)
		left = append(left, [3]clearVertex{at(i, u0), at(j, u0), at(j, u1)})
		if q+1 < n {
			left = append(left, [3]clearVertex{at(i, u0), at(j, u1), at(i, u1)})
		}
	}
	return left, false
}

// levelled gives a piece whose corners were moved the way up its own plane has
func levelled(piece []clearVertex) {
	var up [3]float32
	o := piece[0]
	for q := 1; q+1 < len(piece); q++ {
		a, b := piece[q], piece[q+1]
		ax, ay, az := a[0]-o[0], a[1]-o[1], a[2]-o[2]
		bx, by, bz := b[0]-o[0], b[1]-o[1], b[2]-o[2]
		up[0] += ay*bz - az*by
		up[1] += az*bx - ax*bz
		up[2] += ax*by - ay*bx
	}
	if up[2] < 0 {
		up = [3]float32{-up[0], -up[1], -up[2]}
	}
	long := f32.Sqrt(up[0]*up[0] + up[1]*up[1] + up[2]*up[2])
	if long == 0 {
		return
	}
	for q := range piece {
		piece[q][3], piece[q][4], piece[q][5] = up[0]/long, up[1]/long, up[2]/long
	}
}

// yield cuts away what of the roads' own gives way to another's surface lying over it: a bank
// under any other's, a verge and a strip of green under one of a higher rank, so a footway
// leaves a road's pavement over its verge and through its bank, and a ground under another
// road's of a firmer kind or of its own laid before it, what is left meeting that ground at
// its height where [flush] says, a kerb's face where its ground is cut either side of it or
// meets another's so, and a painted line as the ground it is painted on; by is told where
// each one's triangles lie after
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
	var holds []holding
	held := map[[2]int32][]int32{}
	spans := make([][2]int, len(by))
	for o, l := range by {
		spans[o] = [2]int{len(holds), len(holds)}
		if l.rank > 1 || l.faced {
			continue
		}
		for t := l.tris[0]; t < l.tris[1]; t++ {
			h, ok := holdingOf(m.pos[9*t:9*t+9], m.kinds[t], m.lines[t], o)
			if !ok {
				continue
			}
			a, b := square(h.lo.X, h.lo.Y), square(h.hi.X, h.hi.Y)
			for x := a[0]; x <= b[0]; x++ {
				for y := a[1]; y <= b[1]; y++ {
					held[[2]int32{x, y}] = append(held[[2]int32{x, y}], int32(len(holds)))
				}
			}
			holds = append(holds, h)
		}
		spans[o][1] = len(holds)
	}
	edges := rimsOf(holds, spans)
	// firm reports whether a ground of a hold an owner laid lies over what owner o laid of
	// another: a firmer kind's, or of two as firm the one laid first, two verges only where
	// of one rank
	firm := func(owner int32, over, o, hold int) bool {
		if int(owner) == o {
			return false
		}
		return over > hold || over == hold && int(owner) < o &&
			(hold > 1 || by[owner].rank == by[o].rank)
	}
	firmer := func(h *holding, o int, hold int) bool { return firm(h.owner, h.hold, o, hold) }
	// top is the holding left at a place once the firmer are cut out of the others, nil at
	// none's
	top := func(at geom.Vec) (best *holding) {
		for _, i := range held[square(at.X, at.Y)] {
			h := &holds[i]
			if ringHolds(h.ring[:], at, cutLeast) &&
				(best == nil || firmer(h, int(best.owner), best.hold)) {
				best = h
			}
		}
		return best
	}
	// joined reports whether a face of what owner o laid has nothing to stand between at a
	// place, a and b either side of it: its owner's ground cut away either side, or left on
	// one and another's meeting it there at one height
	joined := func(a, b geom.Vec, o int) bool {
		g, h := top(a), top(b)
		if g == nil || h == nil {
			return false
		}
		if int(g.owner) == o {
			g, h, a = h, g, b
		}
		if int(h.owner) != o {
			return int(g.owner) != o
		}
		if int(g.owner) == o {
			return false
		}
		by := f32.Abs(g.height(a) - h.height(a))
		return firmer(g, o, h.hold) && flush(h.hold, g.hold, by) ||
			firmer(h, int(g.owner), g.hold) && flush(g.hold, h.hold, by)
	}
	out := offMesh{bridged: m.bridged, lined: m.lined, paint: m.paint}
	keep := func(t int) {
		out.pos = append(out.pos, m.pos[9*t:9*t+9]...)
		out.up = append(out.up, m.up[9*t:9*t+9]...)
		out.kinds, out.under = append(out.kinds, m.kinds[t]), append(out.under, m.under[t])
		out.lines = append(out.lines, m.lines[t])
	}
	put := func(piece []clearVertex, t int, line bool) {
		for q := 2; q < len(piece); q++ {
			for _, v := range [3]clearVertex{piece[0], piece[q-1], piece[q]} {
				out.pos = append(out.pos, v[0], v[1], v[2])
				out.up = append(out.up, v[3], v[4], v[5])
			}
			out.kinds, out.under = append(out.kinds, m.kinds[t]), append(out.under, m.under[t])
			out.lines = append(out.lines, line)
		}
	}
	type topmost struct {
		hold int
		z    float32
	}
	var seen, over, near, lined []int32
	var moved [][2]geom.Vec
	// what is left of the grounds of the owners up to owned, told as a line is first laid on
	// them, filed of the triangles laid
	var left []holding
	leftAt := map[[2]int32][]int32{}
	owned, filed := 0, 0
	var valid [5][]int32
	var told [5]bool
	cut, done := false, 0
	kept := make([][2]int, len(by))
	for o, l := range by {
		for t := done; t < l.tris[0]; t++ {
			keep(t)
		}
		done = l.tris[1]
		kept[o][0] = len(out.kinds)
		// the firmest of the owner's grounds at each of their corners, and how high
		movable := l.rank <= 1 && !l.faced
		tops := map[[2]float32]topmost{}
		for t := l.tris[0]; movable && t < l.tris[1]; t++ {
			p := m.pos[9*t : 9*t+9]
			if hold := holdOf(m.kinds[t]); hold > 0 && !m.lines[t] && !stepFace(p) {
				for v := range 3 {
					if k := [2]float32{p[3*v], p[3*v+1]}; hold > tops[k].hold {
						tops[k] = topmost{hold, p[3*v+2]}
					}
				}
			}
		}
		// touches reports whether the owner's ground lies just past a rim of another's
		touched := map[int32]bool{}
		touches := func(i int32) bool {
			if yes, known := touched[i]; known {
				return yes
			}
			e := &edges.of[i]
			yes := false
			for _, u := range [3]float32{0.25, 0.5, 0.75} {
				at := e.a.Add(mul(e.b.Sub(e.a), u)).Add(mul(e.out, faceOut))
				for _, k := range held[square(at.X, at.Y)] {
					h := &holds[k]
					yes = yes || int(h.owner) == o && ringHolds(h.ring[:], at, cutLeast)
				}
			}
			touched[i] = yes
			return yes
		}
		for t := l.tris[0]; t < l.tris[1]; t++ {
			kind := m.kinds[t]
			banked := kind == Roadside
			soft := ranked && (kind == Verge || kind == Green)
			hold := holdOf(kind)
			gives := movable && hold > 0
			upright := stepFace(m.pos[9*t : 9*t+9])
			whole := upright && !gives || !banked && !soft && !gives
			if whole && !movable {
				keep(t)
				continue
			}
			if m.lines[t] {
				lined = append(lined, int32(t))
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
			near = near[:0]
			if movable {
				near = edges.near(lo, hi, o, near)
			}
			told = [5]bool{}
			// cutTo are the rims near that a ground of a hold of the owner's is cut to, the
			// owner's ground lying just past them
			cutTo := func(hold int) []int32 {
				if !told[hold] {
					told[hold], valid[hold] = true, valid[hold][:0]
					for _, i := range near {
						if e := &edges.of[i]; firm(e.owner, e.in, o, hold) &&
							!firm(e.owner, e.past, o, hold) && touches(i) {
							valid[hold] = append(valid[hold], i)
						}
					}
				}
				return valid[hold]
			}
			// a corner laid goes with the firmest of its owner's grounds there, where it
			// stands on it
			var lifts [3]float32
			raised, tied := false, [3]bool{}
			for v := range 3 {
				top, laid := tops[[2]float32{tri[v][0], tri[v][1]}]
				tied[v] = !laid || top.hold > hold
				if len(near) > 0 && laid && f32.Abs(top.z-tri[v][2]) <= flushSame {
					lifts[v] = edges.lift(cutTo(top.hold), geom.NewVec(tri[v][0], tri[v][1]),
						tri[v][2], top.hold)
					raised = raised || lifts[v] != 0
				}
			}
			if upright || whole {
				if raised {
					cut = true
					for v := range 3 {
						tri[v][2] += lifts[v]
					}
				}
				if upright && gives {
					// a kerb's face goes with what it stands between
					left, all := faceLeft(tri, func(a, b geom.Vec) bool { return joined(a, b, o) })
					if !all {
						cut = true
						for _, piece := range left {
							put(piece[:], t, false)
						}
						continue
					}
				}
				if !raised {
					keep(t)
					continue
				}
				if !upright {
					levelled(tri[:])
				}
				put(tri[:], t, false)
				continue
			}
			seen, over = seen[:0], over[:0]
			a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
			for x := a[0]; x <= b[0]; x++ {
				for y := a[1]; y <= b[1]; y++ {
					for _, i := range at[[2]int32{x, y}] {
						s := &surfaces[i]
						past := int(s.owner) != o && (banked || soft && by[s.owner].rank > l.rank)
						if past && s.hi.X >= lo.X && s.lo.X <= hi.X && s.hi.Y >= lo.Y &&
							s.lo.Y <= hi.Y && !slices.Contains(seen, i) {
							seen = append(seen, i)
						}
					}
					if !gives {
						continue
					}
					for _, i := range held[[2]int32{x, y}] {
						h := &holds[i]
						if firmer(h, o, hold) && h.hi.X >= lo.X && h.lo.X <= hi.X &&
							h.hi.Y >= lo.Y && h.lo.Y <= hi.Y && !slices.Contains(over, i) {
							over = append(over, i)
						}
					}
				}
			}
			var met []int32
			if gives {
				met = cutTo(hold)
			}
			if len(seen) == 0 && len(over) == 0 && len(met) == 0 && !raised {
				keep(t)
				continue
			}
			slices.Sort(seen)
			slices.Sort(over)
			pieces := [][]clearVertex{tri[:]}
			for _, i := range seen {
				pieces = without(pieces, m.taken[surfaces[i].taken])
			}
			for _, i := range over {
				pieces = without(pieces, taken{ring: holds[i].ring[:], order: []int{0, 1, 2}})
			}
			// what is left meets the grounds it is cut to at their height on their rims, back
			// at its own a way off them; along an edge it shares with a firmer of its owner's
			// it goes as that edge's ends do
			own := holding{ring: [3]geom.Vec{geom.NewVec(tri[0][0], tri[0][1]),
				geom.NewVec(tri[1][0], tri[1][1]), geom.NewVec(tri[2][0], tri[2][1])},
				high: [3]float32{tri[0][2], tri[1][2], tri[2][2]}}
			wound := (own.ring[1].X-own.ring[0].X)*(own.ring[2].Y-own.ring[0].Y) -
				(own.ring[1].Y-own.ring[0].Y)*(own.ring[2].X-own.ring[0].X)
			changed := false
			if (len(met) > 0 || raised) && f32.Abs(wound) >= 2*cutLeast {
				cuts := len(pieces)
				pieces = edges.part(pieces, met, &own, hold)
				changed = len(pieces) != cuts
				laid := holding{ring: own.ring, high: lifts}
				for _, piece := range pieces {
					moved := false
					for q := range piece {
						v := &piece[q]
						p := geom.NewVec(v[0], v[1])
						by, free := float32(0), gives
						for c := range 3 {
							d := c + 1
							if d == 3 {
								d = 0
							}
							free = free && p != own.ring[c] && !(tied[c] && tied[d] &&
								offLine(p, own.ring[c], own.ring[d]) < flushSame)
						}
						if free {
							by = edges.lift(met, p, v[2], hold)
						} else if raised {
							by = laid.height(p)
						}
						v[2] += by
						moved = moved || by != 0
					}
					if moved {
						levelled(piece)
						changed = true
					}
				}
			}
			if len(seen) == 0 && len(over) == 0 {
				if !changed {
					keep(t)
					continue
				}
				cut = true
				if gives {
					moved = append(moved, [2]geom.Vec{lo, hi})
				}
				for _, piece := range pieces {
					put(piece, t, false)
				}
				continue
			}
			cut = true
			if gives {
				moved = append(moved, [2]geom.Vec{lo, hi})
			}
			// a triangle a sliver itself is no sliver left of a cut: left out, it was a slit
			// in its surface
			sliver := thin(tri[:])
			for _, piece := range pieces {
				if sliver || !thin(piece) {
					put(piece, t, false)
				}
			}
		}
		// a painted line goes with the ground it is painted on: laid anew on what is left of
		// its owner's where that was cut or moved under it, and on another's as firm that
		// lies there in its place at one height with it
		grounds := len(out.kinds)
		for _, t := range lined {
			p := m.pos[9*t : 9*t+9]
			lo := geom.NewVec(min(p[0], p[3], p[6]), min(p[1], p[4], p[7]))
			hi := geom.NewVec(max(p[0], p[3], p[6]), max(p[1], p[4], p[7]))
			anew := false
			for _, box := range moved {
				anew = anew || box[1].X >= lo.X && box[0].X <= hi.X && box[1].Y >= lo.Y &&
					box[0].Y <= hi.Y
			}
			// the firmest of its owner's grounds as laid at its middle is the one it is on
			mid := geom.NewVec((p[0]+p[3]+p[6])/3, (p[1]+p[4]+p[7])/3)
			on := 0
			for _, i := range held[square(mid.X, mid.Y)] {
				if h := &holds[i]; anew && int(h.owner) == o && h.hold > on &&
					ringHolds(h.ring[:], mid, cutLeast) {
					on = h.hold
				}
			}
			if on == 0 {
				keep(int(t))
				continue
			}
			cut = true
			for ; owned <= o; owned++ {
				end := grounds
				if owned < o {
					end = kept[owned][1]
				}
				for filed = max(filed, kept[owned][0]); filed < end; filed++ {
					h, ok := holdingOf(out.pos[9*filed:9*filed+9], out.kinds[filed],
						out.lines[filed], owned)
					if !ok {
						continue
					}
					a, b := square(h.lo.X, h.lo.Y), square(h.hi.X, h.hi.Y)
					for x := a[0]; x <= b[0]; x++ {
						for y := a[1]; y <= b[1]; y++ {
							leftAt[[2]int32{x, y}] = append(leftAt[[2]int32{x, y}],
								int32(len(left)))
						}
					}
					left = append(left, h)
				}
			}
			var tri [3]clearVertex
			for v := range 3 {
				copy(tri[v][:3], p[3*v:3*v+3])
				copy(tri[v][3:6], m.up[9*int(t)+3*v:9*int(t)+3*v+3])
			}
			seen = seen[:0]
			a, b := square(lo.X, lo.Y), square(hi.X, hi.Y)
			for x := a[0]; x <= b[0]; x++ {
				for y := a[1]; y <= b[1]; y++ {
					for _, i := range leftAt[[2]int32{x, y}] {
						if h := &left[i]; h.hold == on && h.hi.X >= lo.X && h.lo.X <= hi.X &&
							h.hi.Y >= lo.Y && h.lo.Y <= hi.Y && !slices.Contains(seen, i) {
							seen = append(seen, i)
						}
					}
				}
			}
			slices.Sort(seen)
			for _, i := range seen {
				h := &left[i]
				piece := tri[:]
				for c := 0; c < 3 && len(piece) >= 3; c++ {
					piece, _ = partedBy(piece, h.ring[c], h.ring[(c+1)%3])
				}
				if len(piece) < 3 || spread(piece) < cutLeast {
					continue
				}
				piece = slices.Clone(piece)
				apart := float32(0)
				for q := range piece {
					z := h.height(geom.NewVec(piece[q][0], piece[q][1])) + m.paint
					apart = max(apart, f32.Abs(z-piece[q][2]))
					piece[q][2] = z
				}
				if int(h.owner) == o || flush(on, on, apart) {
					put(piece, int(t), true)
				}
			}
		}
		lined, moved = lined[:0], moved[:0]
		kept[o][1] = len(out.kinds)
	}
	if !cut {
		return
	}
	for t := done; t < len(m.kinds); t++ {
		keep(t)
	}
	m.pos, m.up, m.kinds, m.under = out.pos, out.up, out.kinds, out.under
	m.lines = out.lines
	for o := range by {
		by[o].tris = kept[o]
	}
}

// A face down an edge of the roads' own to another's surface past it, metres: how far apart
// along the edge its foot is told at the most, and the side of the squares the roads'
// triangles are found by.
const (
	stepApart float32 = 1
	stepSide  float32 = 4
)

// stepOut is how far out of an edge what lies past it is looked for, metres, nearest first
var stepOut = [...]float32{0.03, 0.1, 0.2, bankLeast}

// steps stands a face down every edge of what by laid where nothing of its own goes on past
// it and another's surface does, lower than the floor under the edge reaches: two roads side
// by side at heights apart, the bank of neither standing between them, gone under the other's
// surface. The face runs on bankUnder under that surface.
func (m *onMesh) steps(by []laidBy) {
	n := len(m.kinds)
	owner := make([]int32, n)
	for t := range owner {
		owner[t] = -1
	}
	for o, l := range by {
		for t := l.tris[0]; t < l.tris[1]; t++ {
			owner[t] = int32(o)
		}
	}
	at := func(t, v int) corner3 {
		p := m.pos[9*t+3*v : 9*t+3*v+3]
		return corner3{p[0], p[1], p[2]}
	}
	square := func(x, y float32) [2]int32 {
		return [2]int32{int32(f32.Floor(x / stepSide)), int32(f32.Floor(y / stepSide))}
	}
	type side [2]corner3
	sideOf := func(p, q corner3) side {
		if q[0] < p[0] || q[0] == p[0] && (q[1] < p[1] || q[1] == p[1] && q[2] < p[2]) {
			return side{q, p}
		}
		return side{p, q}
	}
	edged := func(t int) bool {
		return owner[t] >= 0 && !m.lines[t] && !stepFace(m.pos[9*t:9*t+9])
	}
	faced := func(t int) bool { return by[owner[t]].faced }
	// which of its sides each edge has a triangle on: an edge with one side alone is where
	// what was laid ends, two triangles on one side of it lying over one another
	sides := map[side]uint8{}
	besides := func(t, v int) (side, uint8) {
		p, q, r := at(t, v), at(t, (v+1)%3), at(t, (v+2)%3)
		e := sideOf(p, q)
		cross := (e[1][0]-e[0][0])*(r[1]-e[0][1]) - (e[1][1]-e[0][1])*(r[0]-e[0][0])
		if cross > 0 {
			return e, 1
		}
		return e, 2
	}
	squares := map[[2]int32][]int32{}
	for t := range n {
		if !edged(t) {
			continue
		}
		for v := range 3 {
			e, on := besides(t, v)
			sides[e] |= on
		}
		a, b, c := at(t, 0), at(t, 1), at(t, 2)
		lo, hi := square(min(a[0], b[0], c[0]), min(a[1], b[1], c[1])),
			square(max(a[0], b[0], c[0]), max(a[1], b[1], c[1]))
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				squares[[2]int32{x, y}] = append(squares[[2]int32{x, y}], int32(t))
			}
		}
	}
	// how far under z what lies nearest past p the way out of the edge t is, the highest of
	// it, and whether that is another's lying lower than the floor under the edge reaches
	under := func(t int, p, out geom.Vec, z float32) (float32, bool) {
		for _, d := range stepOut {
			q := p.Add(mul(out, d))
			top, whose := f32.Inf(-1), int32(-1)
			for _, s := range squares[square(q.X, q.Y)] {
				if int(s) == t {
					continue
				}
				if h, ok := heightOn(at(int(s), 0), at(int(s), 1), at(int(s), 2), q); ok &&
					h > top {
					top, whose = h, owner[s]
				}
			}
			if whose >= 0 {
				return top - bankUnder, whose != owner[t] && top < z-onUnder
			}
		}
		return 0, false
	}
	var faces []stepDown
	for t := range n {
		if !edged(t) || faced(t) {
			continue
		}
		for v := range 3 {
			if e, _ := besides(t, v); sides[e] != 3 {
				faces = m.stepsDown(faces, t, e, under)
				// told once
				sides[e] = 3
			}
		}
	}
	for _, f := range faces {
		m.face(Pavement, f.a, f.b, f.low, f.high, f.right)
	}
}

// stepsDown adds to faces those down the edge e of the triangle t where under tells what lies
// past it lower than the floor under it reaches, a piece of the edge at a time
func (m *onMesh) stepsDown(faces []stepDown, t int, e [2]corner3,
	under func(t int, p, out geom.Vec, z float32) (float32, bool)) []stepDown {
	a, b := geom.NewVec(e[0][0], e[0][1]), geom.NewVec(e[1][0], e[1][1])
	d := b.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 {
		return faces
	}
	// the way out: off the triangle's middle
	out := geom.NewVec(d.Y/l, -d.X/l)
	p := m.pos[9*t : 9*t+9]
	in := geom.NewVec((p[0]+p[3]+p[6])/3, (p[1]+p[4]+p[7])/3).Sub(a)
	if in.X*out.X+in.Y*out.Y > 0 {
		out = mul(out, -1)
	}
	pieces := max(int(f32.Ceil(l/stepApart)), 1)
	inset := min(0.05, l/4) / l
	for k := range pieces {
		t0, t1 := float32(k)/float32(pieces), float32(k+1)/float32(pieces)
		z0 := e[0][2] + (e[1][2]-e[0][2])*t0
		z1 := e[0][2] + (e[1][2]-e[0][2])*t1
		low0, ok0 := under(t, a.Add(mul(d, max(t0, inset))), out, z0)
		low1, ok1 := under(t, a.Add(mul(d, min(t1, 1-inset))), out, z1)
		switch {
		case !ok0 && !ok1:
			continue
		case !ok0:
			low0 = low1
		case !ok1:
			low1 = low0
		}
		faces = append(faces, stepDown{a.Add(mul(d, t0)), a.Add(mul(d, t1)),
			[2]float32{low0, low1}, [2]float32{z0, z1}, d.Y*out.X-d.X*out.Y > 0})
	}
	return faces
}

// stepDown is a face steps stands: along the edge from a to b, from low to high over them, its
// way up to the edge's right where right
type stepDown struct {
	a, b      geom.Vec
	low, high [2]float32
	right     bool
}

// heightOn is the height over p of the triangle a b c and whether p lies in it
func heightOn(a, b, c corner3, p geom.Vec) (float32, bool) {
	d := float64(b[1]-c[1])*float64(a[0]-c[0]) + float64(c[0]-b[0])*float64(a[1]-c[1])
	if d == 0 {
		return 0, false
	}
	px, py := float64(p.X-c[0]), float64(p.Y-c[1])
	u := (float64(b[1]-c[1])*px + float64(c[0]-b[0])*py) / d
	v := (float64(c[1]-a[1])*px + float64(a[0]-c[0])*py) / d
	if u < 0 || v < 0 || u+v > 1 {
		return 0, false
	}
	return float32(u*float64(a[2]) + v*float64(b[2]) + (1-u-v)*float64(c[2])), true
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

// ringHolds reports whether a convex ring holds a place, or the place lies within near of it
func ringHolds(ring []geom.Vec, p geom.Vec, near float32) bool {
	in, out := true, true
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		off := (d.X*(p.Y-a.Y) - d.Y*(p.X-a.X)) / l
		in, out = in && off >= -near, out && off <= near
	}
	return in || out
}

// the least of the ground's plane a piece left of a cut covers to count, square metres; and the
// fewest triangles a goroutine cuts
const (
	cutLeast float32 = 0.0005
	cutRun           = 4096
)

// How near an edge a corner lies to be drawn to it, how far off another's edge in plan a corner
// stands on it, how far over or under an edge a corner stands to be put in it and how far at
// the least, metres, and the sides of the squares the edges and the corners are found by.
const (
	meetNear          = 0.05
	meetOn    float32 = 0.002
	meetMost  float32 = edgeDrawn + 0.1
	meetLeast float32 = 0.004
	meetSide          = 8
	meetCell  float32 = 2
	// how many times over the corners are put in the edges they stand on
	meetPasses = 6
)

// met draws a surface's corners lying on the edges the ground is drawn to, each from an end
// to an end, to the edges' heights, and puts each corner then standing off an edge of the
// surface's it lies on in plan into that edge, passes times over at the most: the ground cut
// along a road's edge it lay near meets it, torn nowhere
func met(s lib.Mesh, kinds []Kind, meets [][2]corner3, passes int) (lib.Mesh, []Kind) {
	if len(meets) == 0 {
		return s, kinds
	}
	plan := func(c corner3) geom.Vec { return geom.NewVec(c[0], c[1]) }
	near := geom.NewVec(meetNear, meetNear)
	by := map[[2]int32][]int32{}
	for i, e := range meets {
		box := boxOf([]geom.Vec{plan(e[0]), plan(e[1])})
		box = geom.NewAABB(box.TopLeft.Sub(near), box.BottomRight.Add(near))
		eachSquare(box, meetSide, func(k [2]int32) { by[k] = append(by[k], int32(i)) })
	}
	moved := make([]bool, 3*s.Triangles())
	some := false
	for t := range s.Triangles() {
		if stepFace(s.Positions[9*t : 9*t+9]) {
			continue
		}
		for v := range 3 {
			p := s.Positions[9*t+3*v : 9*t+3*v+3]
			at := geom.NewVec(p[0], p[1])
			least, was := float32(meetNear*meetNear), p[2]
			for _, i := range by[squareBy(at, meetSide)] {
				a, c := meets[i][0], meets[i][1]
				d := plan(c).Sub(plan(a))
				along := float32(0)
				if l := d.X*d.X + d.Y*d.Y; l > 0 {
					along = min(max(((at.X-a[0])*d.X+(at.Y-a[1])*d.Y)/l, 0), 1)
				}
				off := geom.NewVec(a[0]+d.X*along, a[1]+d.Y*along).Sub(at)
				if q := off.X*off.X + off.Y*off.Y; q <= least {
					least = q
					p[2] = a[2] + (c[2]-a[2])*along
				}
			}
			if f32.Abs(p[2]-was) > meetLeast {
				moved[3*t+v], some = true, true
			}
		}
	}
	// a corner put in an edge parts it in two, each of which another may stand on
	for range passes {
		if !some {
			break
		}
		s, kinds, moved, some = fitted(s, kinds, moved)
	}
	return s, kinds
}

// fitted is a surface with every corner standing in plan on an edge of another triangle of
// it, off the edge in height, put in that edge, where the corner or an end of the edge is
// one of those moved: a corner drawn to a height leaves a tear along the edges that pass it
// and those it ends otherwise. It tells the corners moved of the surface it gives and whether
// it put any in.
func fitted(s lib.Mesh, kinds []Kind, moved []bool) (lib.Mesh, []Kind, []bool, bool) {
	tris := s.Triangles()
	normals, colours := len(s.Normals) == len(s.Positions), len(s.Colors) == len(s.Positions)
	reach := geom.NewVec(meetOn, meetOn)
	// every corner by the squares it lies in or within meetOn of, and the squares a moved one
	// lies in
	held := map[[2]int32][]int32{}
	stirred := map[[2]int32]bool{}
	for t := range tris {
		if stepFace(s.Positions[9*t : 9*t+9]) {
			continue
		}
		for v := range 3 {
			at := geom.NewVec(s.Positions[9*t+3*v], s.Positions[9*t+3*v+1])
			eachSquare(geom.NewAABB(at.Sub(reach), at.Add(reach)), meetCell, func(k [2]int32) {
				held[k] = append(held[k], int32(3*t+v))
				stirred[k] = stirred[k] || moved[3*t+v]
			})
		}
	}
	type found struct {
		v     int32
		along float32
		off   float32
	}
	// the squares the piece of an edge before the one in hand lay in, and its own
	var before, now [][2]int32
	// the corners to put in the edge from the corner a to the corner b, in their order along
	standing := func(a, b int, ends bool) []found {
		pa, pb := s.Positions[3*a:3*a+3], s.Positions[3*b:3*b+3]
		d := geom.NewVec(pb[0]-pa[0], pb[1]-pa[1])
		l := f32.Hypot(d.X, d.Y)
		if l <= 4*meetOn {
			return nil
		}
		var out []found
		pieces := int(l/meetCell) + 1
		before, now = before[:0], now[:0]
		for q := range pieces {
			from := geom.NewVec(pa[0]+d.X*float32(q)/float32(pieces),
				pa[1]+d.Y*float32(q)/float32(pieces))
			to := geom.NewVec(pa[0]+d.X*float32(q+1)/float32(pieces),
				pa[1]+d.Y*float32(q+1)/float32(pieces))
			eachSquare(boxOf([]geom.Vec{from, to}), meetCell, func(k [2]int32) {
				now = append(now, k)
				if slices.Contains(before, k) || !ends && !stirred[k] {
					return
				}
				for _, v := range held[k] {
					if !ends && !moved[v] {
						continue
					}
					p := s.Positions[3*v : 3*v+3]
					r := geom.NewVec(p[0]-pa[0], p[1]-pa[1])
					along := (r.X*d.X + r.Y*d.Y) / l
					if along <= 2*meetOn || along >= l-2*meetOn ||
						f32.Abs(r.X*d.Y-r.Y*d.X)/l > meetOn {
						continue
					}
					off := p[2] - (pa[2] + (pb[2]-pa[2])*along/l)
					out = append(out, found{v, along, off})
				}
			})
			before, now = now, before[:0]
		}
		if len(out) == 0 {
			return nil
		}
		slices.SortFunc(out, func(p, q found) int {
			if c := cmp.Compare(p.along, q.along); c != 0 {
				return c
			}
			return cmp.Compare(f32.Abs(p.off), f32.Abs(q.off))
		})
		// one a place, the nearest the edge in height, and none where a corner stands on it
		kept := out[:0]
		for i, f := range out {
			if i > 0 && f.along-out[i-1].along <= 2*meetOn {
				continue
			}
			if a := f32.Abs(f.off); a > meetLeast && a <= meetMost {
				kept = append(kept, f)
			}
		}
		return kept
	}
	type vertex struct {
		at     [3]float32
		up     [3]float32
		colour [3]float32
		moved  bool
	}
	corner := func(v int) vertex {
		out := vertex{at: [3]float32(s.Positions[3*v : 3*v+3]), moved: moved[v]}
		if normals {
			out.up = [3]float32(s.Normals[3*v : 3*v+3])
		}
		if colours {
			out.colour = [3]float32(s.Colors[3*v : 3*v+3])
		}
		return out
	}
	// a corner put in the edge from a to b: its own place and height, shaded as the edge
	amid := func(a, b vertex, f found, l float32) vertex {
		out := vertex{at: [3]float32(s.Positions[3*f.v : 3*f.v+3]), moved: moved[f.v]}
		for q := range 3 {
			out.up[q] = a.up[q] + (b.up[q]-a.up[q])*f.along/l
			out.colour[q] = a.colour[q] + (b.colour[q]-a.colour[q])*f.along/l
		}
		return out
	}
	var pieces [][3]vertex
	var of []int
	for t := range tris {
		if stepFace(s.Positions[9*t : 9*t+9]) {
			continue
		}
		var on [3][]found
		split := false
		for e := range 3 {
			a, b := 3*t+e, 3*t+(e+1)%3
			on[e] = standing(a, b, moved[a] || moved[b])
			split = split || len(on[e]) > 0
		}
		if !split {
			continue
		}
		// from the first edge that takes any, a to b: a fan from c over the corners along it,
		// its first piece fanned again over those from c to a, its last over those from b to c
		e := 0
		for len(on[e]) == 0 {
			e++
		}
		along := func(e int) []vertex {
			a, b := corner(3*t+e%3), corner(3*t+(e+1)%3)
			l := f32.Hypot(b.at[0]-a.at[0], b.at[1]-a.at[1])
			out := []vertex{a}
			for _, f := range on[e%3] {
				out = append(out, amid(a, b, f, l))
			}
			return append(out, b)
		}
		ab, bc, ca := along(e), along(e+1), along(e+2)
		c, last := bc[len(bc)-1], len(ab)-2
		fan := func(side []vertex, apex vertex) {
			for q := 1; q < len(side); q++ {
				pieces = append(pieces, [3]vertex{side[q-1], side[q], apex})
				of = append(of, t)
			}
		}
		fan(ca, ab[1])
		for q := 1; q < last; q++ {
			fan(ab[q:q+2], c)
		}
		fan(bc, ab[last])
	}
	if len(pieces) == 0 {
		return s, kinds, moved, false
	}
	moved = slices.Clip(moved)
	s.Positions = slices.Clip(s.Positions)
	s.Normals, s.Colors, s.Tags = slices.Clip(s.Normals), slices.Clip(s.Colors), slices.Clip(s.Tags)
	kinds = slices.Clip(kinds)
	seen := map[int]bool{}
	for i, piece := range pieces {
		t := of[i]
		at := 9 * t
		if seen[t] {
			at = len(s.Positions)
			s.Positions = append(s.Positions, make([]float32, 9)...)
			moved = append(moved, false, false, false)
			if normals {
				s.Normals = append(s.Normals, make([]float32, 9)...)
			}
			if colours {
				s.Colors = append(s.Colors, make([]float32, 9)...)
			}
			s.Tags = append(s.Tags, s.Tags[t])
			if kinds != nil {
				kinds = append(kinds, kinds[t])
			}
		}
		seen[t] = true
		for v, c := range piece {
			moved[at/3+v] = c.moved
			copy(s.Positions[at+3*v:], c.at[:])
			if normals {
				copy(s.Normals[at+3*v:], c.up[:])
			}
			if colours {
				copy(s.Colors[at+3*v:], c.colour[:])
			}
		}
	}
	return s, kinds, moved, true
}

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
				// a sliver left within what is taken or in the seam of two pieces of it goes:
				// too thin to be cut, it stood on edge over what was laid there
				if len(seen) > 0 && thin(piece) {
					var mid geom.Vec
					for _, v := range piece {
						mid = mid.Add(geom.NewVec(v[0], v[1]))
					}
					mid = mul(mid, 1/float32(len(piece)))
					beside, within := 0, false
					for _, i := range seen {
						if ringHolds(taken[i].ring, mid, yieldThin) {
							beside++
							within = within || ringHolds(taken[i].ring, mid, -yieldThin)
						}
					}
					if within || beside > 1 {
						continue
					}
				}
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

// offLine is how far a place lies off the line between two others, off the nearer where they
// are one
func offLine(p, a, b geom.Vec) float32 {
	d := b.Sub(a)
	long := f32.Hypot(d.X, d.Y)
	if long == 0 {
		return f32.Hypot(p.X-a.X, p.Y-a.Y)
	}
	return f32.Abs(d.X*(p.Y-a.Y)-d.Y*(p.X-a.X)) / long
}
