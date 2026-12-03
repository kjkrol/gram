package grids

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"io"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// PassageWidth is how long the stretch of edge c shares with its i-th neighbour is: 0 where the
// two meet at a point.
func (m *Mosaic) PassageWidth(c cell.ID, i int) float32 { return m.Width(c, i) }

// Through keeps to a strip's line where a cell has one: in c along it to the place within the
// stretch's feet abreast of to, across onto the neighbour's line within its own feet, along it
// abreast of to, then to; a cell of no line is crossed straight, through the stretch the two
// share.
func (m *Mosaic) Through(c cell.ID, from geom.Vec, i int, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	w := walk{dst: dst, from: len(dst), last: from}
	at, ok := m.nearAt(c, i)
	if !ok {
		if line := m.line(c); len(line) >= 2 {
			w.along(line, nearest(line, from, 0, f32.Inf(1)), nearest(line, to, 0, f32.Inf(1)))
		}
		return w.end(to)
	}
	out := from
	if line := m.line(c); len(line) >= 2 {
		feet := m.feet[at]
		x := nearest(line, to, feet[0], feet[1])
		w.along(line, nearest(line, from, 0, f32.Inf(1)), x)
		out = x.at
	}
	n := cell.ID(m.nears[at])
	line := m.line(n)
	if j := m.back[at]; len(line) >= 2 && j != noBack {
		feet := m.feet[m.near[n]+uint32(j)]
		y := nearest(line, out, feet[0], feet[1])
		if x, led := w.cross(out, y.at, m.stretchOf(c, at)); led {
			y = nearest(line, x, feet[0], feet[1])
		}
		w.along(line, y, nearest(line, to, 0, f32.Inf(1)))
	} else {
		w.cross(out, to, m.stretchOf(c, at))
	}
	return w.end(to)
}

// Into keeps to a strip's line where a cell has one only till the stretch to the neighbour
// lies beside the walker or the straight way to it keeps within c: from the place of c's line
// nearest from along it to the stretch's feet where they lie ahead or behind, then across onto
// the neighbour's line within its own feet, the walk in there; a cell of no line is crossed
// straight, by its middle where the straight way leaves it and the ways by the middle do not,
// one is entered at the place of the stretch the walk crosses, the ground's own under a road a
// little past it.
func (m *Mosaic) Into(c cell.ID, from geom.Vec, i int, dst []geom.Vec) []geom.Vec {
	w := walk{dst: dst, from: len(dst), last: from}
	at, ok := m.nearAt(c, i)
	if !ok {
		return dst
	}
	n, s := cell.ID(m.nears[at]), m.stretchOf(c, at)
	next, feet := m.line(n), [2]float32{}
	j := m.back[at]
	onto := len(next) >= 2 && j != noBack
	if onto {
		feet = m.feet[m.near[n]+uint32(j)]
	}
	out, line := from, m.line(c)
	// a line is kept to only where the way across leaves the cell: one bending within a body's
	// turn (a verge's end round a kerb) is circled by a walker following it
	if len(line) >= 2 {
		own := m.feet[at]
		a := nearest(line, from, 0, f32.Inf(1))
		if (a.s < own[0]-besideSlack || a.s > own[1]+besideSlack) &&
			!m.clear(c, from, s.via(from, m.toward(next, from, feet, onto))) {
			x := nearest(line, from, own[0], own[1])
			w.along(line, a, x)
			out = x.at
		}
	}
	if len(line) < 2 && !m.clear(c, out, s.via(out, m.toward(next, out, feet, onto))) {
		// by the middle where both ways to it and on keep within the cell, else straight
		if mid := m.middles[c]; m.clear(c, out, mid) &&
			m.clear(c, mid, s.via(mid, m.toward(next, mid, feet, onto))) {
			out = mid
			w.put(out)
		}
	}
	if onto {
		y := nearest(next, out, feet[0], feet[1])
		if x, led := w.cross(out, y.at, s); led {
			y = nearest(next, x, feet[0], feet[1])
		}
		return w.end(inward(next, y, s))
	}
	if m.over[c] && !m.over[n] {
		// off a road's cell onto the ground's own under it, whose edge the road's cell holds:
		// along its line abreast of the stretch first, then across, so a walker grazes the edge
		// nowhere short of the stretch, where a bank may stand
		x := s.via(out, out)
		if len(line) >= 2 {
			w.along(line, nearest(line, out, 0, f32.Inf(1)), nearest(line, x, 0, f32.Inf(1)))
		}
		return w.end(m.past(c, x, s))
	}
	return w.end(s.via(out, out))
}

// enterPast is how far past the stretch a walk off a road's cell onto the ground's own ends,
// metres: a walker standing on the stretch is on the road
const enterPast = 0.3

// inward is y, a place of line, moved along it enterPast into its cell where it lies on the
// stretch s the cell is entered by: a line beginning at its cell's edge, a road's at a bridge's
// head, is walked onto past the edge, so whoever enters stands in the cell
func inward(line []geom.Vec, y onLine, s stretch) geom.Vec {
	near := f32.Inf(1)
	for k := range s.pieces() {
		a, b := s.piece(k)
		near = min(near, offPiece(y.at, a, b))
	}
	if near >= enterPast {
		return y.at
	}
	long := float32(0)
	for k := 0; k+1 < len(line); k++ {
		long += apart(line[k], line[k+1])
	}
	t := min(y.s+enterPast, long)
	if y.s > long/2 {
		t = max(y.s-enterPast, 0)
	}
	return nearest(line, y.at, t, t).at
}

// past is a place of the stretch s of c's outline moved enterPast off it, out of c
func (m *Mosaic) past(c cell.ID, x geom.Vec, s stretch) geom.Vec {
	// the stretch's piece x lies on, the nearest
	best, way := f32.Inf(1), geom.Vec{}
	for k := range s.pieces() {
		a, b := s.piece(k)
		ab := b.Sub(a)
		l := f32.Hypot(ab.X, ab.Y)
		if l == 0 {
			continue
		}
		if d := offPiece(x, a, b); d < best {
			best, way = d, geom.NewVec(ab.X/l, ab.Y/l)
		}
	}
	if best == f32.Inf(1) {
		return x
	}
	out := geom.NewVec(-way.Y*enterPast, way.X*enterPast)
	if m.within(c, geom.NewVec(x.X+out.X/8, x.Y+out.Y/8)) {
		out = geom.NewVec(-out.X, -out.Y)
	}
	return geom.NewVec(x.X+out.X, x.Y+out.Y)
}

// within reports whether p lies inside c's outline, its rings crossed by a ray towards +x
func (m *Mosaic) within(c cell.ID, p geom.Vec) bool {
	in := false
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		ring := m.corners[first:end]
		first = end
		for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
			a, b := ring[i], ring[j]
			if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
				in = !in
			}
		}
	}
	return in
}

// toward is where on next's line within feet a walk from p goes, onto it, else p
func (m *Mosaic) toward(next []geom.Vec, p geom.Vec, feet [2]float32, onto bool) geom.Vec {
	if !onto {
		return p
	}
	return nearest(next, p, feet[0], feet[1]).at
}

// clear reports whether the way from p to q, a place of c's outline, keeps within c, crossing
// none of its rings short of q
func (m *Mosaic) clear(c cell.ID, p, q geom.Vec) bool {
	pq := q.Sub(p)
	l := f32.Hypot(pq.X, pq.Y)
	if l <= clearSlack {
		return true
	}
	lo, hi := clearSlack/l, 1-clearSlack/l
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		ring := m.corners[first:end]
		first = end
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			ab, ap := b.Sub(a), a.Sub(p)
			den := pq.X*ab.Y - pq.Y*ab.X
			if den == 0 {
				continue
			}
			t, u := (ap.X*ab.Y-ap.Y*ab.X)/den, (ap.X*pq.Y-ap.Y*pq.X)/den
			if t > lo && t < hi && u >= 0 && u <= 1 {
				return false
			}
		}
	}
	return true
}

// clearSlack is how near its ends, world units, the way clear tells of may touch the outline:
// a walker stands on it as it comes in
const clearSlack = 0.05

// line is c's line, none for a cell of no strip or no cell
func (m *Mosaic) line(c cell.ID) []geom.Vec {
	if c >= cell.ID(len(m.kinds)) {
		return nil
	}
	return m.ways[m.way[c]:m.way[c+1]]
}

// runsOf works out how long the walk from c's middle to each of its neighbours' is, once: two
// asking at once both work it out alike
func (m *Mosaic) runsOf(c cell.ID) {
	if m.ran[c].Load() {
		return
	}
	var buf [16]geom.Vec
	from := m.middles[c]
	for i := range int(m.near[c+1] - m.near[c]) {
		at := m.near[c] + uint32(i)
		walk := m.Through(c, from, i, m.middles[m.nears[at]], buf[:0])
		m.runs[at].Store(math.Float32bits(float32(lengthOf(from, walk))))
		m.rises[at].Store(math.Float32bits(m.legs(c, at, walk)))
	}
	m.ran[c].Store(true)
}

// walksMagic opens what WriteWalks writes, its last letter moving with how a walk is worked
// out: walks a file keeps of another reckoning are refused
var walksMagic = [4]byte{'G', 'W', 'K', '1'}

// WriteWalks writes the walk from every cell to each of its neighbours, each worked out where it
// is not yet, for ReadWalks to read in another run over the same cells.
func (m *Mosaic) WriteWalks(w io.Writer) error {
	n := len(m.nears)
	for c := range len(m.kinds) {
		m.runsOf(cell.ID(c))
	}
	b := make([]byte, 0, walksHead+16*n)
	b = append(b, walksMagic[:]...)
	b = binary.LittleEndian.AppendUint64(b, m.walksPrint())
	b = binary.LittleEndian.AppendUint64(b, uint64(n))
	for at := range n {
		b = binary.LittleEndian.AppendUint32(b, m.runs[at].Load())
	}
	for at := range n {
		b = binary.LittleEndian.AppendUint32(b, m.rises[at].Load())
	}
	for at := range n {
		b = binary.LittleEndian.AppendUint64(b, m.stretches[at].Load())
	}
	_, err := w.Write(b)
	return err
}

// ReadWalks reads the walks WriteWalks wrote over the same cells, each then worked out; walks of
// other cells or heights, or worked out otherwise, are refused and none read.
func (m *Mosaic) ReadWalks(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	n := len(m.nears)
	if len(b) != walksHead+16*n || [4]byte(b[:4]) != walksMagic ||
		binary.LittleEndian.Uint64(b[4:]) != m.walksPrint() ||
		binary.LittleEndian.Uint64(b[12:]) != uint64(n) {
		return errors.New("board: the walks are of other cells or worked out otherwise")
	}
	runs, rises, stretches := b[walksHead:], b[walksHead+4*n:], b[walksHead+8*n:]
	for at := range n {
		m.runs[at].Store(binary.LittleEndian.Uint32(runs[4*at:]))
		m.rises[at].Store(binary.LittleEndian.Uint32(rises[4*at:]))
		m.stretches[at].Store(binary.LittleEndian.Uint64(stretches[8*at:]))
	}
	for c := range len(m.kinds) {
		m.stretched[c].Store(true)
		m.ran[c].Store(true)
	}
	return nil
}

// walksHead is how long the head of the walks WriteWalks writes is: the magic, the print of what
// they are worked out from and the count of the neighbours
const walksHead = 4 + 8 + 8

// walksPrint is a number of what the walks are worked out from: the cells, the heights at their
// corners among them
func (m *Mosaic) walksPrint() uint64 {
	h := fnv.New64a()
	b := binary.LittleEndian.AppendUint64(make([]byte, 0, 1<<16), m.Geometry())
	for _, v := range m.cornerHeights {
		if len(b)+4 > cap(b) {
			h.Write(b)
			b = b[:0]
		}
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	h.Write(b)
	return h.Sum64()
}

// Rise is how steep the step from from to its neighbour to is where it is steepest: from
// from's middle to the place it crosses the stretch the two share, or on from there to to's,
// each the ground's rise over its walk, negative downhill; 0 for no step.
func (m *Mosaic) Rise(from, to cell.ID) float32 {
	if from >= cell.ID(len(m.kinds)) {
		return 0
	}
	for at := m.near[from]; at < m.near[from+1]; at++ {
		if cell.ID(m.nears[at]) == to {
			m.runsOf(from)
			return math.Float32frombits(m.rises[at].Load())
		}
	}
	return 0
}

// legs is how steep the walk from c's middle through places to its neighbour's at at in nears
// is at its steeper leg: up to where it crosses the stretch the two share, and on from there,
// each the rise between the heights at its ends over its way, the crossing's on each cell's own
// side (a kerb between the two is no leg's)
func (m *Mosaic) legs(c cell.ID, at uint32, places []geom.Vec) float32 {
	n := cell.ID(m.nears[at])
	x, before, after := crossing(m.stretchOf(c, at), m.middles[c], places)
	rise, told := float32(0), false
	for _, leg := range [2]struct{ run, low, high float32 }{
		{before, m.heights[c], m.heightOn(c, x)},
		{after, m.heightOn(n, x), m.heights[n]},
	} {
		if leg.run < legRun {
			continue
		}
		if r := (leg.high - leg.low) / leg.run; !told || f32.Abs(r) > f32.Abs(rise) {
			rise, told = r, true
		}
	}
	if run := before + after; !told && run > 0 {
		rise = (m.heights[n] - m.heights[c]) / run
	}
	return rise
}

// legRun is the shortest leg, world units, a step's slope is told by: a middle by the outline
// leaves a leg too short to tell a slope from a kerb
const legRun = 1

// crossing is where the walk from from through places first meets the stretch s and how far it
// walks before and after; the place of s the straight way to the last place passes by where
// the walk meets it nowhere
func crossing(s stretch, from geom.Vec, places []geom.Vec) (x geom.Vec, before, after float32) {
	p, crossed := from, false
	for _, q := range places {
		l := apart(p, q)
		if !crossed {
			if y, t, ok := s.meet(p, q); ok {
				x, crossed = y, true
				before += l * t
				after += l * (1 - t)
			} else {
				before += l
			}
		} else {
			after += l
		}
		p = q
	}
	if !crossed && len(places) > 0 {
		to := places[len(places)-1]
		x = s.via(from, to)
		before, after = apart(from, x), apart(x, to)
	}
	return x, before, after
}

// meet is the first place the way from p to q meets s at, and how far along the way it lies,
// a share of it; a place within the slack two outlines meet within meets it
func (s stretch) meet(p, q geom.Vec) (geom.Vec, float32, bool) {
	best, at, met := float32(2), geom.Vec{}, false
	pq := q.Sub(p)
	for k := range s.pieces() {
		a, b := s.piece(k)
		if !offBox(p, a, b, pieceSlack) && offPiece(p, a, b) <= cornerSlack {
			return p, 0, true
		}
		ab, ap := b.Sub(a), a.Sub(p)
		if den := pq.X*ab.Y - pq.Y*ab.X; den != 0 {
			t, u := (ap.X*ab.Y-ap.Y*ab.X)/den, (ap.X*pq.Y-ap.Y*pq.X)/den
			if t >= 0 && t <= 1 && u >= 0 && u <= 1 && t < best {
				best, at, met = t, geom.NewVec(p.X+pq.X*t, p.Y+pq.Y*t), true
			}
		}
		if !met && !offBox(q, a, b, pieceSlack) && offPiece(q, a, b) <= cornerSlack {
			best, at, met = 1, q, true
		}
	}
	return at, best, met
}

// heightOn is the ground's height at p on c's side of its outline: along the edge of its rings
// nearest p, between the heights at its corners
func (m *Mosaic) heightOn(c cell.ID, p geom.Vec) float32 {
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	best, height := f32.Inf(1), m.heights[c]
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		for k := first; k < end; k++ {
			j := k + 1
			if j == end {
				j = first
			}
			// an edge whose box lies further off p than the nearest yet is never nearer
			if offBox(p, m.corners[k], m.corners[j], best+heightSlack) {
				continue
			}
			a, ab := m.corners[k], m.corners[j].Sub(m.corners[k])
			t := min(max(footOf(a, ab, p), 0), 1)
			if d := apart(p, geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)); d < best {
				best = d
				height = m.cornerHeights[k] + (m.cornerHeights[j]-m.cornerHeights[k])*t
			}
		}
		first = end
	}
	return height
}

// lengthOf is how long the way from from through places is
func lengthOf(from geom.Vec, places []geom.Vec) float64 {
	length := 0.0
	for _, p := range places {
		length += math.Hypot(float64(p.X-from.X), float64(p.Y-from.Y))
		from = p
	}
	return length
}

// walk appends the places of a walk to dst past from, none twice in a row
type walk struct {
	dst  []geom.Vec
	from int
	last geom.Vec
}

func (w *walk) put(p geom.Vec) {
	if p != w.last {
		w.dst = append(w.dst, p)
		w.last = p
	}
}

// end puts to last, even where the walk went nowhere, in place of a last place a float's
// rounding off it
func (w *walk) end(to geom.Vec) []geom.Vec {
	switch {
	case len(w.dst) > w.from && apart(w.last, to) <= f32.Eps(max(to.X, to.Y)):
		w.dst[len(w.dst)-1] = to
	case w.last != to || len(w.dst) == w.from:
		w.dst = append(w.dst, to)
	}
	return w.dst
}

// along puts the places of line from a to b, its corners between them in the way walked
func (w *walk) along(line []geom.Vec, a, b onLine) {
	w.put(a.at)
	if a.s <= b.s {
		for k := a.k + 1; k <= b.k; k++ {
			w.put(line[k])
		}
	} else {
		for k := a.k; k > b.k; k-- {
			w.put(line[k])
		}
	}
	w.put(b.at)
}

// besideSlack is how far along a line past a passage's feet a walker still lies beside it and
// goes straight across: a passage's feet may be one place, which a walker never stands at
const besideSlack = 0.25

// passInset is how far within the stretch a walk that would miss it passes by its nearer end
const passInset = 0.25

// stretch is the edge two cells share: from a, on the ring's piece from its corner from, along
// the ring to b, on the piece from its corner to; of no ring, from a straight to b
type stretch struct {
	ring     []geom.Vec
	from, to int
	a, b     geom.Vec
}

// stretchOf is the stretch c shares with its neighbour at at in nears
func (m *Mosaic) stretchOf(c cell.ID, at uint32) stretch {
	m.stretchesOf(c)
	packed, portal := m.stretches[at].Load(), m.portals[at]
	s := [2]uint32{uint32(packed >> 32), uint32(packed)}
	if s[0] == noStretch {
		return stretch{a: portal[0], b: portal[1]}
	}
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		if s[0]&^backwards < end {
			st := stretch{ring: m.corners[first:end], from: int(s[0]&^backwards - first),
				to: int(s[1] - first), a: portal[0], b: portal[1]}
			if s[0]&backwards != 0 {
				st.a, st.b = st.b, st.a
			}
			return st
		}
		first = end
	}
	return stretch{a: portal[0], b: portal[1]}
}

// pieces is how many pieces the stretch has, piece its k-th
func (s stretch) pieces() int {
	if s.ring == nil {
		return 1
	}
	if s.from == s.to && s.ahead() {
		return 1
	}
	return (s.to-s.from+len(s.ring))%len(s.ring) + 1
}

// ahead reports whether b lies past a on the one piece both lie on, the way the ring runs
func (s stretch) ahead() bool {
	k := s.ring[s.from]
	return apart(k, s.a) <= apart(k, s.b)
}

func (s stretch) piece(k int) (a, b geom.Vec) {
	n := s.pieces()
	if s.ring == nil || n == 1 {
		return s.a, s.b
	}
	a, b = s.a, s.b
	if k > 0 {
		a = s.ring[(s.from+k)%len(s.ring)]
	}
	if k < n-1 {
		b = s.ring[(s.from+k+1)%len(s.ring)]
	}
	return a, b
}

// noStretch marks a portal whose ends lie on no one ring of its cell's outline: the stretch is
// then told by its chord; backwards marks one walked from its second end
const (
	noStretch = math.MaxUint32
	backwards = 1 << 31
)

// cornerSlack is how far off its cell's outline a portal's end may lie and be on it: the
// slack two outlines meet within
const cornerSlack = 0.02

// stretchesOf finds for every neighbour of c the pieces of c's outline the portal's ends lie
// on, once: two asking at once both find them alike
func (m *Mosaic) stretchesOf(c cell.ID) {
	if m.stretched[c].Load() {
		return
	}
	for at := m.near[c]; at < m.near[c+1]; at++ {
		s := m.endsOf(c, cell.ID(m.nears[at]), m.portals[at], m.widths[at])
		m.stretches[at].Store(uint64(s[0])<<32 | uint64(s[1]))
	}
	m.stretched[c].Store(true)
}

// endsOf is where in m.corners the pieces of c's outline the portal's ends lie on begin, both
// on one ring, the first where the stretch begins the way the outline runs (backwards where
// that is the portal's second end): the way round that lies on n's outline, else the one
// nearer width long; noStretch where they lie on no one ring
func (m *Mosaic) endsOf(c, n cell.ID, portal [2]geom.Vec, width float32) [2]uint32 {
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		ring := m.corners[first:end]
		var on [2]int
		off := [2]float32{f32.Inf(1), f32.Inf(1)}
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			for e := range 2 {
				if offBox(portal[e], a, b, pieceSlack) {
					continue
				}
				if d := offPiece(portal[e], a, b); d < off[e] {
					on[e], off[e] = k, d
				}
			}
		}
		if off[0] <= cornerSlack && off[1] <= cornerSlack {
			there := stretch{ring: ring, from: on[0], to: on[1], a: portal[0], b: portal[1]}
			back := stretch{ring: ring, from: on[1], to: on[0], a: portal[1], b: portal[0]}
			lies, liesBack := m.lies(n, there.probe()), m.lies(n, back.probe())
			if lies == liesBack &&
				f32.Abs(there.length()-width) > f32.Abs(back.length()-width) ||
				liesBack && !lies {
				return [2]uint32{first + uint32(on[1]) | backwards, first + uint32(on[0])}
			}
			return [2]uint32{first + uint32(on[0]), first + uint32(on[1])}
		}
		first = end
	}
	return [2]uint32{noStretch, noStretch}
}

// probe is a place of the stretch past its ends: its middle corner, or its one piece's middle
func (s stretch) probe() geom.Vec {
	n := s.pieces()
	if n > 1 {
		_, b := s.piece((n - 1) / 2)
		return b
	}
	a, b := s.piece(0)
	return geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
}

// lies reports whether p lies on c's outline, within the slack two outlines meet within
func (m *Mosaic) lies(c cell.ID, p geom.Vec) bool {
	if c >= cell.ID(len(m.kinds)) {
		return false
	}
	on := false
	m.Rings(c, func(ring []geom.Vec) {
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			if !on && !offBox(p, a, b, pieceSlack) && offPiece(p, a, b) <= cornerSlack {
				on = true
			}
		}
	})
	return on
}

// offBox reports whether p lies further than slack off the box of the piece from a to b, along
// x or along y: then it lies further off the piece too
func offBox(p, a, b geom.Vec, slack float32) bool {
	return p.X+slack < a.X && p.X+slack < b.X || p.X-slack > a.X && p.X-slack > b.X ||
		p.Y+slack < a.Y && p.Y+slack < b.Y || p.Y-slack > a.Y && p.Y-slack > b.Y
}

// pieceSlack is how far off a piece's box, world units, a place is still told how far it lies
// off the piece, and heightSlack how much further off its box than the nearest edge yet an edge
// is: past them a float32's rounding at a map's widest never brings the place within
// cornerSlack or nearer, so the walks are what a place told of every piece makes them
const (
	pieceSlack  = 0.1
	heightSlack = 0.1
)

func offPiece(p, a, b geom.Vec) float32 {
	ab, ap := b.Sub(a), p.Sub(a)
	t := min(max(footOf(a, ab, p), 0), 1)
	return f32.Hypot(ap.X-ab.X*t, ap.Y-ab.Y*t)
}

func (s stretch) length() float32 {
	l := float32(0)
	for k := range s.pieces() {
		a, b := s.piece(k)
		l += apart(a, b)
	}
	return l
}

// cross puts what leads the leg from p to q through the stretch s: nothing where the leg
// crosses it, else the place of it, a little within its ends, that makes the leg the shortest,
// and says it led it so
func (w *walk) cross(p, q geom.Vec, s stretch) (geom.Vec, bool) {
	for k := range s.pieces() {
		if a, b := s.piece(k); meets(p, q, a, b) {
			return geom.Vec{}, false
		}
	}
	x := s.via(p, q)
	w.put(x)
	return x, true
}

// via is the place of the stretch, a little within its ends, the way from p through it to q
// is the shortest by
func (s stretch) via(p, q geom.Vec) geom.Vec {
	n := s.pieces()
	best, far := s.a, f32.Inf(1)
	total := s.length()
	inset := min(passInset, total/2)
	along := float32(0)
	for k := range n {
		a, b := s.piece(k)
		ab := b.Sub(a)
		l := f32.Hypot(ab.X, ab.Y)
		lo, hi := float32(0), float32(0)
		if l > 0 {
			lo, hi = max((inset-along)/l, 0), min((total-inset-along)/l, 1)
		}
		along += l
		if lo > hi || l == 0 && n > 1 {
			continue
		}
		for _, t := range [...]float32{lo, hi, footOf(a, ab, p), footOf(a, ab, q)} {
			t = min(max(t, lo), hi)
			x := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
			if d := apart(p, x) + apart(x, q); d < far {
				best, far = x, d
			}
		}
	}
	return best
}

// footOf is how far along ab from a, a share of it, the place nearest p lies
func footOf(a, ab, p geom.Vec) float32 {
	l := ab.X*ab.X + ab.Y*ab.Y
	if l == 0 {
		return 0
	}
	ap := p.Sub(a)
	return (ap.X*ab.X + ap.Y*ab.Y) / l
}

func apart(a, b geom.Vec) float32 { return f32.Hypot(b.X-a.X, b.Y-a.Y) }

// meets reports whether the segments pq and ab share a point
func meets(p, q, a, b geom.Vec) bool {
	d1, d2 := side(a, b, p), side(a, b, q)
	d3, d4 := side(p, q, a), side(p, q, b)
	if (d1 > 0 && d2 < 0 || d1 < 0 && d2 > 0) && (d3 > 0 && d4 < 0 || d3 < 0 && d4 > 0) {
		return true
	}
	return d1 == 0 && within(a, b, p) || d2 == 0 && within(a, b, q) ||
		d3 == 0 && within(p, q, a) || d4 == 0 && within(p, q, b)
}

// side is which side of ab p lies on, twice the area of the triangle they make
func side(a, b, p geom.Vec) float64 {
	return float64(b.X-a.X)*float64(p.Y-a.Y) - float64(b.Y-a.Y)*float64(p.X-a.X)
}

// within reports whether p, on the line through a and b, lies between them
func within(a, b, p geom.Vec) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y &&
		p.Y <= max(a.Y, b.Y)
}

// onLine is a place of a line: on its k-th piece, s along it from its start
type onLine struct {
	k  int
	s  float32
	at geom.Vec
}

// nearest is the place of line from lo to hi along it nearest p, feet past the line's end at its
// end: a map measures its lines in float64, a foot at the end a hair past the sum in float32
func nearest(line []geom.Vec, p geom.Vec, lo, hi float32) onLine {
	best, far := onLine{}, f32.Inf(1)
	s := float32(0)
	for k := 0; k+1 < len(line); k++ {
		a, b := line[k], line[k+1]
		ab := b.Sub(a)
		l := f32.Hypot(ab.X, ab.Y)
		if k+2 == len(line) {
			lo, hi = min(lo, s+l), min(hi, s+l)
		}
		if s > hi || s+l < lo {
			s += l
			continue
		}
		t := float32(0)
		if l > 0 {
			ap := p.Sub(a)
			t = (ap.X*ab.X + ap.Y*ab.Y) / (l * l)
			t = min(max(t, (lo-s)/l, 0), (hi-s)/l, 1)
		}
		q := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
		if t == 1 && k+2 < len(line) {
			q = b
		}
		if d := apart(p, q); d < far {
			best, far = onLine{k: k, s: s + l*t, at: q}, d
		}
		s += l
	}
	if far == f32.Inf(1) && len(line) >= 2 && lo > s-hi {
		return onLine{k: len(line) - 2, s: s, at: line[len(line)-1]}
	}
	if far == f32.Inf(1) {
		return onLine{at: line[0]}
	}
	return best
}

// Across is how long a walk across c is from the place at in it to where it goes out: the
// stretch c shares with its out-th neighbour, at the place Leaves tells, or the place to where
// out is -1; straight where the way keeps within c, else by its middle.
func (m *Mosaic) Across(c cell.ID, at geom.Vec, out int, to geom.Vec) float32 {
	if c >= cell.ID(len(m.kinds)) {
		return 0
	}
	if out >= 0 {
		a, b := m.Portal(c, out)
		if q := nearestOnPiece(at, a, b); m.clear(c, at, q) {
			return f32.Hypot(q.X-at.X, q.Y-at.Y)
		}
		to = nearestOnPiece(m.middles[c], a, b)
	} else if m.clear(c, at, to) {
		return f32.Hypot(to.X-at.X, to.Y-at.Y)
	}
	mid := m.middles[c]
	return f32.Hypot(mid.X-at.X, mid.Y-at.Y) + f32.Hypot(to.X-mid.X, to.Y-mid.Y)
}

// Leaves is the place of the stretch c shares with its out-th neighbour a walk from the place
// at in c leaves it by: the nearest, or the nearest c's middle where the straight way to that
// leaves c.
func (m *Mosaic) Leaves(c cell.ID, at geom.Vec, out int) geom.Vec {
	a, b := m.Portal(c, out)
	if q := nearestOnPiece(at, a, b); m.clear(c, at, q) {
		return q
	}
	return nearestOnPiece(m.middles[c], a, b)
}

// nearestOnPiece is the place of the piece from a to b nearest p
func nearestOnPiece(p, a, b geom.Vec) geom.Vec {
	d := b.Sub(a)
	l := d.X*d.X + d.Y*d.Y
	if l == 0 {
		return a
	}
	t := min(max(((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/l, 0), 1)
	return geom.NewVec(a.X+d.X*t, a.Y+d.Y*t)
}
