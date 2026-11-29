package mosaic

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// Water is how a level's open streams and channels are drawn, metres: a stream's water Stream
// wide in the middle of its bed, as wide wall to wall as the map tells, else Bed; the bed's
// bottom the lowest ground within Across of its line, never rising downstream, at most Cut
// under the ground at the line, its walls no taller than Bank where no road's strip holds them,
// the land rising past them as a bank, between its water and its walls the cover Stone (0, the
// cell's own); a channel's water as wide as the map tells, else Channel, on the ground.
type Water struct {
	Stream, Bed, Channel float32
	Cut, Across, Bank    float32
	Stone                uint8
}

// DefaultWater is a summer's water: a stream 1.5 m wide in a bed 6 m wide cut 5 m at the most
// into the ground, its lowest within 24 m either side, its walls 1.5 m tall at the most; a
// channel 0.6 m wide.
var DefaultWater = Water{Stream: 1.5, Bed: 6, Channel: 0.6, Cut: 5, Across: 24, Bank: 1.5}

func (w Water) filled() Water {
	d := DefaultWater
	return Water{Stream: cmp.Or(w.Stream, d.Stream), Bed: cmp.Or(w.Bed, d.Bed),
		Channel: cmp.Or(w.Channel, d.Channel), Cut: cmp.Or(w.Cut, d.Cut),
		Across: cmp.Or(w.Across, d.Across), Bank: cmp.Or(w.Bank, d.Bank), Stone: w.Stone}
}

const (
	// how far apart along a line its bed is worked out, metres, and how far across it the
	// lowest ground is looked for between
	bedApart  float32 = 2
	bedAcross float32 = 4
	// how far a station's bed may stray from the bed worked out between two stations, metres
	bedRise float32 = 1.5
	// how far past its rows a line's corridor reaches, metres: no point of the picture's own
	// stands in it, the bank rising across it from the water's height to the ground's, and
	// stations stand near enough for no point past it to reach the water
	bedClear float32 = 10.5
	// how sharply a line turns at a station for the samples either side of it to stand too,
	// radians, and how far within the cells of its water a sample between two lies at the
	// least, a share of half the water's width: a bend turns its water's rows aside, not narrower
	bedTurn         = math.Pi / 8
	bedHeld float32 = 0.1
	// how much nearer a station's rows than a game's point in a corridor the water's edge lies
	// at the least, metres, or a station stands across from the point
	bedSafe float32 = 0.5
	// how much wider than its water a stream's dry floor is either side at the least, and how
	// far past the rows holding the water's edges a road's strip lies at the least, metres
	bedFloor float32 = 0.5
	bedGuard float32 = 1.5
	// how far from a road's strip a picture's point of a bed stands at the least, metres, and
	// the land's own beside it keeps it: nearer, its cell reaches past the strip's edge
	bedRoom float32 = 3
	// how far a stream's walls stand from its line at the most, and how far from its ends a
	// line runs into another's bed, metres
	bedWidest float32 = 15
	bedJoin   float32 = 20
	// how far up and down its line from a station a stream's water and floor stand, and how
	// far over the bed its samples tell, past bedRise, a face of its walls begins at the most,
	// metres
	bedColumn float32 = 0.25
	bedLow    float32 = 0.1
	// how far either side of a game's point in a bed the picture's points round it stand,
	// metres: the post it stands as is no wider
	bedShield float32 = 0.05
	// the side of the squares the beds' stretches are filed by, metres
	bedBucket float32 = 32
)

// beds are the beds of a level's open streams and channels, worked out once for the whole
// level: each line's samples along it and the stations its rows stand at, filed by square, and
// how tall a stream's walls stand where no road's strip holds them (Water.Bank)
type beds struct {
	lines   []bedLine
	squares map[[2]int32][]bedStretch
	bank    float32
}

// bedLine is a stream's or a channel's line: its samples every bedApart metres downstream
// and the stations among them, by sample
type bedLine struct {
	kind     mapfile.Kind
	samples  []bedSample
	stations []int32
}

// bedSample is a place along a line: the way across it to the left, half the water's width
// and half the bed's (a channel's none), the water's height and the ground's at the line;
// whether the bed follows the ground there, cut as deep as it may be, and whether it gives way
// to a bed worked out before or to the shore
type bedSample struct {
	at, across    geom.Vec
	water, wall   float32
	bed, ground   float32
	follows, gone bool
}

// bedStretch is a stretch between two stations of a line, as far round it as its corridor
// reaches
type bedStretch struct {
	line, from, to int32
	reach          float32
}

// newBeds works out the beds of the features' open streams and channels over the ground m
// tells: the streams first, the longest first, a line giving way where its rows would stand
// among another's laid before it, and a line downstream of another going on from that one's
// bed
func newBeds(m Map, all []mapfile.Feature, w Water) *beds {
	w = w.filled()
	var lines []mapfile.Feature
	for _, f := range all {
		if k := f.Kind(); (k == mapfile.Stream || k == mapfile.Channel) && !underground(f.Tags) &&
			len(f.Path) > 1 {
			lines = append(lines, f)
		}
	}
	length := func(f mapfile.Feature) float64 {
		l := 0.0
		for i := 1; i < len(f.Path); i++ {
			d := f.Path[i].Sub(f.Path[i-1])
			l += math.Hypot(float64(d.X), float64(d.Y))
		}
		return l
	}
	slices.SortStableFunc(lines, func(a, b mapfile.Feature) int {
		if a.Kind() != b.Kind() {
			return cmp.Compare(a.Kind(), b.Kind())
		}
		return cmp.Or(cmp.Compare(length(b), length(a)), cmp.Compare(a.ID, b.ID))
	})
	// a line beginning where another ends goes on from that one's bed
	ending := map[geom.Vec][]int{}
	for i, f := range lines {
		ending[f.Path[len(f.Path)-1]] = append(ending[f.Path[len(f.Path)-1]], i)
	}
	b := &beds{lines: make([]bedLine, len(lines)), squares: map[[2]int32][]bedStretch{},
		bank: w.Bank}
	done := make([]bool, len(lines))
	var level func(i int) float32
	busy := make([]bool, len(lines))
	level = func(i int) float32 {
		if !done[i] {
			busy[i] = true
			from := float32(math.Inf(1))
			for _, j := range ending[lines[i].Path[0]] {
				if !busy[j] && lines[j].Kind() == lines[i].Kind() {
					from = min(from, level(j))
				}
			}
			b.lines[i] = bedOf(m, lines[i], w, from)
			done[i], busy[i] = true, false
		}
		s := b.lines[i].samples
		if len(s) == 0 {
			return float32(math.Inf(1))
		}
		return s[len(s)-1].bed
	}
	for i := range lines {
		level(i)
	}
	starting := map[geom.Vec][]int{}
	for i, f := range lines {
		starting[f.Path[0]] = append(starting[f.Path[0]], i)
	}
	for i := range b.lines {
		l := &b.lines[i]
		// the line it goes on from and those going on from it are one stream with it
		one := map[int32]bool{}
		for _, j := range ending[lines[i].Path[0]] {
			one[int32(j)] = true
		}
		for _, j := range starting[lines[i].Path[len(lines[i].Path)-1]] {
			one[int32(j)] = true
		}
		// a line runs into another's bed at its ends alone: one crossing another goes on
		ends := int(bedJoin / bedApart)
		for k := range l.samples {
			s := &l.samples[k]
			s.gone = m.coast != nil && !s.ashore(m.coast) ||
				(k < ends || k >= len(l.samples)-ends) && b.near(s, one)
		}
		l.stations = stationsOf(l.samples)
		b.file(int32(i))
	}
	return b
}

// ashore reports whether a sample's rows, its water's, its edges' and a stream's walls', all
// stand on the land clear of a shore's pairs: a bed goes on to the coastline, its cells meeting
// the sea's there
func (s *bedSample) ashore(c *coast) bool {
	for _, o := range [...]float32{0, s.edge(), -s.edge(), s.reach(), -s.reach()} {
		if !ashore(c, geom.NewVec(s.at.X+s.across.X*o, s.at.Y+s.across.Y*o)) {
			return false
		}
	}
	return true
}

// ashore reports whether a bed's point may stand at a place: on the land clear of a shore's
// pairs, nil no coast; nearer the line its cell would reach out over the sea between them
func ashore(c *coast, at geom.Vec) bool {
	return c == nil || c.land(at) && !c.near(at, shoreApart)
}

// edge is how far across its line the rows holding the water's edges stand, the water's width
func (s *bedSample) edge() float32 { return 2 * s.water }

// reach is how far across its line a sample's outer rows stand: past a stream's walls, as far
// as the rows holding the water's edges lie within them
func (s *bedSample) reach() float32 {
	if s.wall > 0 {
		return 2*s.wall - s.edge()
	}
	return s.edge()
}

// clear is how far across its line a sample's corridor reaches
func (s *bedSample) clear() float32 { return s.reach() + bedClear }

// apartMost is how far apart a line's stations may stand for no point past its corridor to
// reach its outer edge between two, a stream's wall or a channel's water's: the edge's place
// midway lies nearer the rows holding it
func (s *bedSample) apartMost() float32 {
	h, in := float64(s.water), 0.0
	if s.wall > 0 {
		h, in = float64(s.wall), float64(s.edge())
	}
	r := float64(s.clear()) - h
	return float32(2*math.Sqrt(r*r-(h-in)*(h-in))) - 2
}

// near reports whether a sample lies within the bed, or a channel's water, of a line filed
// before it, but one of one stream with its own: a line meeting another runs into its bed
func (b *beds) near(s *bedSample, one map[int32]bool) bool {
	found := false
	b.each(s.at, 0, func(st bedStretch) bool {
		if one[st.line] {
			return true
		}
		l := b.lines[st.line]
		u, v := l.samples[st.from], l.samples[st.to]
		found = apart(s.at, u.at, v.at) < max(u.wall, v.wall, u.water, v.water)
		return !found
	})
	return found
}

// bedOf works out a line's bed: its samples downstream, from a bed no higher than from
func bedOf(m Map, f mapfile.Feature, w Water, from float32) bedLine {
	l := bedLine{kind: f.Kind()}
	// the map's width is a channel's water's, a stream's bed's wall to wall
	water, wall := w.Stream, w.Bed
	tagged := widthOf(f.Tags["width"])
	if l.kind == mapfile.Channel {
		water, wall = cmp.Or(tagged, w.Channel), 0
	} else if tagged > 0 {
		wall = tagged
	}
	if wall > 0 {
		wall = min(max(wall/2, water+bedFloor), bedWidest)
	}
	var at []geom.Vec
	for i := 1; i < len(f.Path); i++ {
		a, b := f.Path[i-1], f.Path[i]
		d := b.Sub(a)
		n := max(int(math.Ceil(math.Hypot(float64(d.X), float64(d.Y))/float64(bedApart))), 1)
		for s := range n {
			t := float32(s) / float32(n)
			at = append(at, geom.NewVec(a.X+d.X*t, a.Y+d.Y*t))
		}
	}
	at = append(at, f.Path[len(f.Path)-1])
	least := float32(math.Inf(-1))
	if m.coast != nil {
		least = m.coast.least
	}
	bed := from
	for k, p := range at {
		way := at[min(k+1, len(at)-1)].Sub(at[max(k-1, 0)])
		long := float32(math.Hypot(float64(way.X), float64(way.Y)))
		if long == 0 {
			continue
		}
		across := geom.NewVec(-way.Y/long, way.X/long)
		s := bedSample{at: p, across: across, water: water / 2, wall: wall,
			ground: m.Ground(p)}
		if l.kind == mapfile.Channel {
			s.bed = s.ground
			l.samples = append(l.samples, s)
			continue
		}
		low := s.ground
		for o := -w.Across; o <= w.Across; o += bedAcross {
			low = min(low, m.Ground(geom.NewVec(p.X+across.X*o, p.Y+across.Y*o)))
		}
		bed = min(bed, low)
		if bed < s.ground-w.Cut {
			bed, s.follows = s.ground-w.Cut, true
		}
		bed = max(bed, least)
		s.bed = bed
		l.samples = append(l.samples, s)
	}
	return l
}

// stationsOf are the samples a line's rows stand at: its ends, where it begins or ends giving
// way, and as many between as keep its rows within a quarter of its water's width of it (a
// line bending more between two lets the rows across its inner side reach its middle), each
// sample between two held by their water (held) and its bed within bedRise of the bed worked
// out, no farther apart than its corridor lets them (apartMost), and those either side of a
// sharp turn
func stationsOf(s []bedSample) []int32 {
	if len(s) == 0 {
		return nil
	}
	keep := make([]bool, len(s))
	keep[0], keep[len(s)-1] = true, true
	for k := 1; k < len(s); k++ {
		if s[k].gone != s[k-1].gone {
			keep[k-1], keep[k] = true, true
		}
	}
	type span struct{ a, b int }
	split := func() {
		var todo []span
		last := 0
		for k := 1; k < len(s); k++ {
			if keep[k] {
				todo = append(todo, span{last, k})
				last = k
			}
		}
		for len(todo) > 0 {
			sp := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if sp.b-sp.a < 2 {
				continue
			}
			a, b := s[sp.a], s[sp.b]
			worst, at := float32(0), -1
			for k := sp.a + 1; k < sp.b; k++ {
				f := float32(k-sp.a) / float32(sp.b-sp.a)
				bad := max(apart(s[k].at, a.at, b.at)/(a.edge()/4),
					f32.Abs(s[k].bed-(a.bed+(b.bed-a.bed)*f))/bedRise,
					2-held(s, sp.a, sp.b, k)/(s[k].water*bedHeld))
				if bad > worst {
					worst, at = bad, k
				}
			}
			d := b.at.Sub(a.at)
			if worst <= 1 && f32.Hypot(d.X, d.Y) <= a.apartMost() {
				continue
			}
			if worst <= 1 {
				at = (sp.a + sp.b) / 2
			}
			keep[at] = true
			todo = append(todo, span{sp.a, at}, span{at, sp.b})
		}
	}
	kept := func() []int32 {
		var out []int32
		for k, kept := range keep {
			if kept {
				out = append(out, int32(k))
			}
		}
		return out
	}
	split()
	// a sharp turn's rows hold its water only with the samples either side of it standing too,
	// and the stretches either side of those held by their water too
	out := kept()
	for j := 1; j+1 < len(out); j++ {
		a, b, c := s[out[j-1]].at, s[out[j]].at, s[out[j+1]].at
		u, v := b.Sub(a), c.Sub(b)
		dot := float64(u.X)*float64(v.X) + float64(u.Y)*float64(v.Y)
		l := math.Hypot(float64(u.X), float64(u.Y)) * math.Hypot(float64(v.X), float64(v.Y))
		if l > 0 && dot < l*math.Cos(bedTurn) {
			keep[out[j]-1], keep[out[j]+1] = true, true
		}
	}
	split()
	return kept()
}

// held is how far a sample between two stations lies within the cells of their water from
// those of the rows holding its edges, as lay puts them: a line bending at a station turns its
// rows off the stretch, the edge's on its inner side toward the stretch's middle
func held(s []bedSample, a, b, k int) float32 {
	var water [4]geom.Vec
	var edges [8]geom.Vec
	nw, ne := 0, 0
	for _, j := range [...]int{a, b} {
		t := s[j]
		ahead := geom.NewVec(t.across.Y, -t.across.X)
		for c := range 2 {
			o := bedColumn * float32(2*c-1)
			if t.wall == 0 {
				if c > 0 {
					break
				}
				o = 0
			}
			w := geom.NewVec(t.at.X+ahead.X*o, t.at.Y+ahead.Y*o)
			water[nw] = w
			nw++
			for _, side := range [...]float32{1, -1} {
				edges[ne] = geom.NewVec(w.X+t.across.X*side*t.edge(),
					w.Y+t.across.Y*side*t.edge())
				ne++
			}
		}
	}
	p := s[k].at
	sq := func(v geom.Vec) float32 { d := p.Sub(v); return d.X*d.X + d.Y*d.Y }
	near := water[0]
	for _, w := range water[1:nw] {
		if sq(w) < sq(near) {
			near = w
		}
	}
	depth := f32.Inf(1)
	for _, e := range edges[:ne] {
		d := e.Sub(near)
		depth = min(depth, (sq(e)-sq(near))/(2*f32.Hypot(d.X, d.Y)))
	}
	return depth
}

// file files a line's stretches between its stations that do not give way by the squares
// round them
func (b *beds) file(i int32) {
	l := &b.lines[i]
	for k := 1; k < len(l.stations); k++ {
		from, to := l.stations[k-1], l.stations[k]
		if l.samples[from].gone && l.samples[to].gone {
			continue
		}
		st := bedStretch{line: i, from: from, to: to,
			reach: max(l.samples[from].clear(), l.samples[to].clear())}
		u, v := l.samples[from].at, l.samples[to].at
		r := st.reach
		x0, y0 := int32((min(u.X, v.X)-r)/bedBucket), int32((min(u.Y, v.Y)-r)/bedBucket)
		x1, y1 := int32((max(u.X, v.X)+r)/bedBucket), int32((max(u.Y, v.Y)+r)/bedBucket)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				b.squares[[2]int32{x, y}] = append(b.squares[[2]int32{x, y}], st)
			}
		}
	}
}

// each calls fn for the stretches filed in the squares within r of a place, until it is false
func (b *beds) each(at geom.Vec, r float32, fn func(bedStretch) bool) {
	x0, y0 := int32((at.X-r)/bedBucket), int32((at.Y-r)/bedBucket)
	x1, y1 := int32((at.X+r)/bedBucket), int32((at.Y+r)/bedBucket)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for _, st := range b.squares[[2]int32{x, y}] {
				if !fn(st) {
					return
				}
			}
		}
	}
}

// along is where on a stretch of a line a place lies nearest: the sample there and how far off
// the stretch the place lies
func (b *beds) along(st bedStretch, at geom.Vec) (bedSample, float32) {
	s, off, _ := b.sampleAt(st, at)
	return s, off
}

// sampleAt is along with the sample's number in its line
func (b *beds) sampleAt(st bedStretch, at geom.Vec) (bedSample, float32, int32) {
	l := b.lines[st.line]
	u, v := l.samples[st.from], l.samples[st.to]
	d, q := v.at.Sub(u.at), at.Sub(u.at)
	f := float32(0)
	if n := d.X*d.X + d.Y*d.Y; n > 0 {
		f = min(max((q.X*d.X+q.Y*d.Y)/n, 0), 1)
	}
	k := min(int(st.from)+int(math.Round(float64(f)*float64(st.to-st.from))), int(st.to))
	return l.samples[k], apart(at, u.at, v.at), int32(k)
}

// clears reports whether a picture's own point of the ground gives way to a bed: it stands
// within the corridor of one
func (b *beds) clears(at geom.Vec) bool {
	found := false
	b.each(at, 0, func(st bedStretch) bool {
		s, off := b.along(st, at)
		found = !s.gone && off < s.clear()
		return !found
	})
	return found
}

// banked is the height a point of the land standing at a place in a stream's corridor is laid
// at, h its own: no higher than its bank rising from the walls' crown, b.bank over the bed, to
// the ground at the corridor's edge, but on a side held by a road's strip (held)
func (b *beds) banked(at geom.Vec, h float32, ground func(geom.Vec) float32,
	held func(s bedSample, side float32) bool) float32 {
	b.each(at, 0, func(st bedStretch) bool {
		// a place past a stretch's end lies across from the next, not from this one
		l := &b.lines[st.line]
		u, v := l.samples[st.from].at, l.samples[st.to].at
		if d, q := v.Sub(u), at.Sub(u); q.X*d.X+q.Y*d.Y < 0 ||
			q.X*d.X+q.Y*d.Y > d.X*d.X+d.Y*d.Y {
			return true
		}
		s, off := b.along(st, at)
		if s.gone || s.wall == 0 || off >= s.clear() {
			return true
		}
		side := float32(1)
		if d := at.Sub(s.at); d.X*s.across.X+d.Y*s.across.Y < 0 {
			side = -1
		}
		if held(s, side) {
			return true
		}
		crown, c := s.bed+b.bank, s.clear()
		land := ground(geom.NewVec(s.at.X+s.across.X*side*c, s.at.Y+s.across.Y*side*c))
		f := min(max((off-s.reach())/(c-s.reach()), 0), 1)
		h = min(h, max(crown+(land-crown)*f, s.bed))
		return true
	})
	return h
}

// wayAt is the way a line of a kind runs at a place, a unit downstream in the level's plane:
// that of the nearest of its stretches reaching the place, false none
func (b *beds) wayAt(at geom.Vec, kind mapfile.Kind) (geom.Vec, bool) {
	var way geom.Vec
	off := float32(math.Inf(1))
	b.each(at, 0, func(st bedStretch) bool {
		if b.lines[st.line].kind != kind {
			return true
		}
		if s, o := b.along(st, at); o < off && o < s.clear() {
			off, way = o, geom.NewVec(s.across.Y, -s.across.X)
		}
		return true
	})
	return way, off < float32(math.Inf(1))
}

// lean has the corners of a triangle of a running water's kind, in a mesh's words told from
// origin and base in steps of step, tell in their way up the way the water runs at each
// (mapfile.GroundVertex): a corner no line of its kind reaches keeps its own
func (b *beds) lean(tr *packed, origin geom.Vec, base int32, step float32) {
	if b == nil {
		return
	}
	var kind mapfile.Kind
	switch Kind(tr[0][0] >> 24) {
	case Stream:
		kind = mapfile.Stream
	case Channel:
		kind = mapfile.Channel
	default:
		return
	}
	for v := range tr {
		x, y := int32(tr[v][0]<<8)>>8, int32(tr[v][1]<<8)>>8
		at := geom.NewVec(origin.X+float32(float64(x)*mapfile.PlaceUnit),
			origin.Y+float32(float64(y)*mapfile.PlaceUnit))
		way, ok := b.wayAt(at, kind)
		if !ok {
			continue
		}
		// the way up's bits as PackVertex tells them, of a vertex at the origin and base
		up, _ := mapfile.PackVertex(mapfile.GroundVertex{At: origin,
			Height: float32(base) * step, Up: [3]float32{way.X / 2, way.Y / 2, 1}}, origin,
			base, step)
		tr[v][2] = tr[v][2]&0xffff | up[2]&0xffff0000
	}
}

// dryBed is the kind of the origin a stream's dry floor is laid under, no surface: its
// triangles are drawn as the cover Water.Stone names (stoned)
const dryBed = Kinds

// bedStep is the Step of a stream's bed's own points, its water's and its floor's: the corners
// round them are the bed's alone and its walls the faces up to the land's, which reads none of
// its heights; one neither the board's (0, 1) nor the sea's
const bedStep = 3

// stoned is the surfaces a surface's triangles are drawn as, kinds nil those they were laid
// as, a stream's dry floor's and its walls' faces the cover Water.Stone names
func (k *baking) stoned(s lib.Mesh, kinds []Kind) []Kind {
	if k.beds == nil || k.b.Water.Stone == 0 {
		return kinds
	}
	if kinds == nil {
		kinds = make([]Kind, s.Triangles())
		for t := range kinds {
			kinds[t] = kindOf(s.Tags[t])
		}
	}
	for t, kind := range kinds {
		p := s.Positions[9*t : 9*t+9]
		if kind == dryBed || bare(kind) && stepFace(p) && k.beds.walls(p) {
			kinds[t] = surfaceOf(CoverCell + k.b.Water.Stone - 1)
		}
	}
	return kinds
}

// bare reports whether a surface is the land's or a stream's, which its walls' faces are
// drawn over in stone, not a road's strip's or the sea's, whose own faces keep theirs
func bare(k Kind) bool {
	switch k {
	case Ground, Verge, Roadside, Separator, Green, Stream:
		return true
	}
	return k >= Kinds
}

// walls reports whether a step's face stands in a stream's bed, between its walls' rows and
// down to its floor, which lies within bedRise of the bed its samples tell
func (b *beds) walls(p []float32) bool {
	at := geom.NewVec((p[0]+p[3]+p[6])/3, (p[1]+p[4]+p[7])/3)
	low := min(p[2], p[5], p[8])
	found := false
	b.each(at, 0, func(st bedStretch) bool {
		if b.lines[st.line].kind == mapfile.Stream {
			s, o := b.along(st, at)
			found = s.wall > 0 && o <= s.reach()+bedGuard && low <= s.bed+bedRise+bedLow
		}
		return !found
	})
	return found
}

// open reports whether a stream's bed may lie over a cell of the board's of a kind: the land
// beside a road and a car park, which a town lays over a stream's stony bed, never a road's own
// strips
func open(k site.Kind) bool {
	switch k {
	case site.Verge, site.Island, site.Bank, site.Separator, site.Islet, site.Green,
		site.CarPark:
		return true
	}
	return false
}

// bedKind is the surface the land of a bed is drawn as where a place lies in a game's cell:
// the board's cell's own kind, or the ground's, which takes its cell's cover; false where the
// place lies in a road's own strip or in no cell
func (k *baking) bedKind(p *plane.Plane, groups map[uid.UID64]plane.Group,
	at geom.Vec) (Kind, bool) {
	id, ok := p.CellAt(at)
	if !ok {
		return 0, false
	}
	gr := groups[id]
	if gr == 0 {
		return Ground, true
	}
	kind := site.Kind(k.board.Cells[gr-1].Kind)
	return shownAs(kind), open(kind)
}

// inland reports whether a place lies on the land clear of a shore, where the land's own
// points stand: nearer the coastline its cells would reach out over the sea between its pairs
func (k *baking) inland(at geom.Vec) bool {
	c := k.m.coast
	return c == nil || c.land(at) && !c.near(at, shoreMost/2)
}

// bedCount is what windows laid of the beds within their cores: the stations and points, the
// breaks where a road's strip lies over a line, and the game's points in a bed standing as posts
type bedCount struct {
	stations, points, breaks, posts int
}

func (c bedCount) add(o bedCount) bedCount {
	return bedCount{c.stations + o.stations, c.points + o.points, c.breaks + o.breaks,
		c.posts + o.posts}
}

// lay puts the rows of the beds lying within laid on a window's plane, the points of the
// picture alone, and counts what of them lies in its core: the water on the line and a row
// either side holding its edges, all at the water's height, a stream's a step of their own
// (bedStep) its walls stand round, the bank rising past them to the ground's own points; a line
// breaks where its rows would lie in a road's strip, ending as near it as its samples let; a
// game's point in a corridor has a station across from it, and in a bed stands as a post
// shielded by four with stations either side
func (k *baking) lay(g *ground, groups map[uid.UID64]plane.Group, laid,
	core geom.AABB) bedCount {
	var count bedCount
	g.serial++
	origins := map[Kind]plane.Origin{}
	originAt := func(kind Kind) plane.Origin {
		o, ok := origins[kind]
		if !ok {
			o = originOf(g.serial, kind)
			origins[kind] = o
		}
		return o
	}
	by := map[plane.Origin][]plane.Point{}
	inf := float32(math.Inf(1))
	put := func(kind Kind, pt plane.Point) {
		// in a sector of the board, which keeps its standard mesh, at the standard scale alone
		pt.Keep, pt.Drawn = inf, true
		if k.boarded[[2]int32{int32(pt.At.X / k.b.Sector), int32(pt.At.Y / k.b.Sector)}] {
			pt.Keep = fullUpTo
		}
		o := originAt(kind)
		by[o] = append(by[o], pt)
		if inSquare(pt.At, core) {
			count.points++
		}
	}
	rows := func(l *bedLine, s bedSample, lo, hi float32) ([]plane.Point, []Kind, bool) {
		water := Stream
		if l.kind == mapfile.Channel {
			water = Channel
		}
		off := func(o float32) geom.Vec {
			return geom.NewVec(s.at.X+s.across.X*o, s.at.Y+s.across.Y*o)
		}
		// the line clear bedRoom either side too, where a line ending closes its bed a metre on
		ahead := geom.NewVec(s.across.Y, -s.across.X)
		for _, d := range [...]float32{0, 1, -1, 2, -2, bedRoom, -bedRoom} {
			at := geom.NewVec(s.at.X+ahead.X*d, s.at.Y+ahead.Y*d)
			if _, ok := k.bedKind(g.plane, groups, at); !ok {
				return nil, nil, false
			}
		}
		edges := [2]Kind{}
		for i, side := range [...]float32{1, -1} {
			kind, ok := k.bedKind(g.plane, groups, off(side*s.edge()))
			if _, clear := k.bedKind(g.plane, groups, off(side*(s.edge()+bedGuard))); !ok ||
				!clear {
				return nil, nil, false
			}
			if s.wall > 0 && k.b.Water.Stone > 0 {
				kind = dryBed
			}
			edges[i] = kind
		}
		// a stream's water and floor a step of its own, in two columns bedColumn either side
		// of the station at the bed's heights there, so its water lies level across it
		type column struct {
			at     geom.Vec
			height float32
		}
		cols := []column{{s.at, s.bed}}
		step := uint32(0)
		if s.wall > 0 {
			step = bedStep
			cols = []column{
				{geom.NewVec(s.at.X-ahead.X*bedColumn, s.at.Y-ahead.Y*bedColumn), lo},
				{geom.NewVec(s.at.X+ahead.X*bedColumn, s.at.Y+ahead.Y*bedColumn), hi},
			}
		}
		var pts []plane.Point
		var kinds []Kind
		for _, c := range cols {
			pts, kinds = append(pts, plane.Point{At: c.at, Height: c.height, Step: step}),
				append(kinds, water)
			for i, side := range [...]float32{1, -1} {
				at := geom.NewVec(c.at.X+s.across.X*side*s.edge(),
					c.at.Y+s.across.Y*side*s.edge())
				pts = append(pts, plane.Point{At: at, Height: c.height, Step: step})
				kinds = append(kinds, edges[i])
			}
		}
		// a stream's walls, as far as the land beside a road lets them, bedRoom short of a
		// road's strip, whose own edge holds the bed where it lies nearer; a side with no strip
		// within the corridor a bank's height over the bed at the most
		for _, side := range [...]float32{1, -1} {
			if s.wall == 0 {
				break
			}
			road := s.clear()
			for d := s.edge() + bedGuard; d < road; d += bedGuard / 2 {
				if _, ok := k.bedKind(g.plane, groups, off(side*d)); !ok {
					road = d
				}
			}
			d := min(s.reach(), road-bedRoom)
			if d < s.edge()+bedGuard/2 {
				continue
			}
			at := off(side * d)
			kind, ok := k.bedKind(g.plane, groups, at)
			if !ok || !k.inland(at) {
				continue
			}
			h := max(k.m.Ground(at), s.bed)
			if road < s.clear() {
				pts, kinds = append(pts, plane.Point{At: at, Height: h}), append(kinds, kind)
				continue
			}
			pts = append(pts, plane.Point{At: at, Height: min(h, s.bed+k.beds.bank)})
			kinds = append(kinds, kind)
			// the land at the corridor's edge, which the bank rises to from the crown, or the
			// ground's own nearest it short of a board's cell there, whose own points hold the
			// land: a point of the bank's drawn as the board's would reach out over the ground
			for e := s.clear(); e > d+bedGuard; e -= bedGuard / 2 {
				at = off(side * e)
				if kind, ok := k.bedKind(g.plane, groups, at); ok && kind == Ground {
					if k.inland(at) {
						pts = append(pts, plane.Point{At: at, Height: k.m.Ground(at)})
						kinds = append(kinds, kind)
					}
					break
				}
			}
		}
		return pts, kinds, true
	}
	// a station across from a game's point in a corridor nearer the water's edge than the
	// stations either side of it are, whose cell would take the water's line
	extra := map[int32][]int32{}
	for i := range g.parts {
		if p := &g.parts[i]; p.laid {
			for _, at := range p.posts {
				if !inSquare(at, laid) {
					continue
				}
				var near bedStretch
				line, n := int32(-1), int32(0)
				off := float32(math.Inf(1))
				k.beds.each(at, 0, func(st bedStretch) bool {
					if _, o, m := k.beds.sampleAt(st, at); o < off {
						near, line, n, off = st, st.line, m, o
					}
					return true
				})
				if line < 0 {
					continue
				}
				// the outer edge the rows hold, a stream's wall or a channel's water's, and the
				// row within it nearest
				sm := k.beds.lines[line].samples[n]
				h, in := sm.water, float32(0)
				if sm.wall > 0 {
					h, in = sm.wall, sm.edge()
				}
				along := bedApart * float32(min(n-near.from, near.to-n))
				if off-h > float32(math.Hypot(float64(along), float64(h-in)))+bedSafe {
					continue
				}
				extra[line] = append(extra[line], n)
				// a post shielded in a stream's bed, with the samples either side of it too:
				// a shield's cells reach as far up and down the bed as its rows lie apart
				if last := int32(len(k.beds.lines[line].samples)) - 1; sm.wall > 0 &&
					off < max(sm.wall, sm.edge()) {
					extra[line] = append(extra[line], max(n-1, 0), min(n+1, last))
				}
			}
		}
	}
	for i := range k.beds.lines {
		l := &k.beds.lines[i]
		stations := l.stations
		if more := extra[int32(i)]; len(more) > 0 {
			stations = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(stations),
				more...))))
		}
		// the bed's heights bedColumn up and down the line from a station, on the way to the
		// stations either side of it
		beside := func(n int32) (float32, float32) {
			s := l.samples[n]
			toward := func(m int32) float32 {
				d := l.samples[m].at.Sub(s.at)
				long := float32(math.Hypot(float64(d.X), float64(d.Y)))
				return s.bed + (l.samples[m].bed-s.bed)*min(bedColumn/max(long, bedColumn), 1)
			}
			lo, hi := s.bed, s.bed
			i, found := slices.BinarySearch(stations, n)
			if i > 0 {
				lo = toward(stations[i-1])
			}
			if found {
				i++
			}
			if i < len(stations) {
				hi = toward(stations[i])
			}
			return lo, hi
		}
		clear := func(n int32) bool {
			s := l.samples[n]
			if s.gone || !inSquare(s.at, laid) {
				return false
			}
			_, _, ok := rows(l, s, s.bed, s.bed)
			return ok
		}
		station := func(n int32) {
			lo, hi := beside(n)
			pts, kinds, _ := rows(l, l.samples[n], lo, hi)
			for j, pt := range pts {
				put(kinds[j], pt)
			}
			if inSquare(l.samples[n].at, core) {
				count.stations++
			}
		}
		// a line ends with a row closing its bed a metre past its last station laid
		end := func(n int32, toward int32) {
			s := l.samples[n]
			d := l.samples[toward].at.Sub(s.at)
			long := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if long == 0 {
				return
			}
			at := geom.NewVec(s.at.X+d.X/long, s.at.Y+d.Y/long)
			for _, o := range [...]float32{0, 1, -1, 2, -2} {
				p := geom.NewVec(at.X+s.across.X*o*s.edge(), at.Y+s.across.Y*o*s.edge())
				if kind, ok := k.bedKind(g.plane, groups, p); ok && ashore(k.m.coast, p) {
					put(kind, plane.Point{At: p, Height: max(k.m.Ground(p), s.bed)})
				}
			}
		}
		was := false
		for j, n := range stations {
			now := clear(n)
			if j > 0 && now != was {
				prev := stations[j-1]
				if was {
					last := prev
					for m := prev + 1; m < n && clear(m); m++ {
						last = m
					}
					if last != prev {
						station(last)
					}
					if !l.samples[n].gone {
						end(last, n)
					}
				} else {
					first := n
					for m := n - 1; m > prev && clear(m); m-- {
						first = m
					}
					if first != n {
						station(first)
					}
					if !l.samples[prev].gone {
						end(first, prev)
					}
				}
				if !l.samples[n].gone && !l.samples[prev].gone && !was &&
					inSquare(l.samples[n].at, core) {
					count.breaks++
				}
			}
			if now {
				station(n)
			}
			was = now
		}
	}
	for i := range g.parts {
		p := &g.parts[i]
		if !p.laid {
			continue
		}
		for _, at := range p.posts {
			if !inSquare(at, laid) {
				continue
			}
			k.shield(g, groups, at, put)
			if inSquare(at, core) {
				count.posts++
			}
		}
	}
	for _, o := range slices.Sorted(maps.Keys(by)) {
		g.plane.Put(o, by[o]...)
	}
	return count
}

// shield puts four of the picture's points round a game's point within a bed laid ashore, a
// stream's between its walls, at the water's height and in its step, so the point's cell there is
// a post no wider than they lie apart
func (k *baking) shield(g *ground, groups map[uid.UID64]plane.Group, at geom.Vec,
	put func(Kind, plane.Point)) {
	var near bedSample
	var line *bedLine
	off := float32(math.Inf(1))
	k.beds.each(at, 0, func(st bedStretch) bool {
		if s, o := k.beds.along(st, at); o < off {
			near, line, off = s, &k.beds.lines[st.line], o
		}
		return true
	})
	// a point past the bed's end by the shore or out at sea stands as its own: four of a floor's
	// round it there would reach out over the sea
	if line == nil || off >= max(near.wall, near.edge()) || near.gone ||
		!ashore(k.m.coast, at) {
		return
	}
	// a road's strip near: the shield's own cells would reach into it
	for _, d := range [...]geom.Vec{{}, {X: bedRoom}, {X: -bedRoom}, {Y: bedRoom},
		{Y: -bedRoom}} {
		if _, ok := k.bedKind(g.plane, groups, at.Add(d)); !ok {
			return
		}
	}
	for _, d := range [...]geom.Vec{{X: bedShield}, {X: -bedShield}, {Y: bedShield},
		{Y: -bedShield}} {
		// the land's kind: a post's own cell reaches past the rows, where water must not
		pt := plane.Point{At: at.Add(d), Height: near.bed}
		if near.wall > 0 {
			pt.Step = bedStep
		}
		kind, ok := k.bedKind(g.plane, groups, pt.At)
		if !ok {
			continue
		}
		if off < near.wall && k.b.Water.Stone > 0 {
			kind = dryBed
		}
		put(kind, pt)
	}
}
