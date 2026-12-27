package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// The rules of the land beside the kerbs, from the mosaic's proof, lengths in metres.
const (
	// how far either side of the line amid two kerbs with no land between their rows stand
	noseHalf = 0.6
	// the least two rows holding a narrow land's two kerbs stand apart across it
	rowsApart = 0.6
	// a bank's slope at least amidLeast wide carries a row amid it, amidClear along its road
	// from an end of the road's land
	amidLeast = 3.0
	amidClear = 8.0
	// what stands beside a kerb changing nearer another change or a cut than this is no cut
	// of its own: its rows go by the stations either side
	changeLeast = 1.5
	// the station's frame is read off a row so far from the path
	frameRow = 0.5
	// a green strip as wide as this or wider has each of its edges held by its own side's rows
	// alone: their stations stand close enough
	greenWide = 4.0
	// a kerb's row led in on the inside of a bend: by how much at a time, how near the kerb
	// at the least, and how much nearer another place of the path it may stand than its own
	leadStep  = 0.1
	leadLeast = 0.3
	leadSlack = 0.05
)

// landInfo is a land of the network as the board lays it: an island between roads, a small
// block whose verges are one cell, the land whose cells its narrow land's are, the lands whose
// cells are its own, and the line its cells are cut along every 400 m, the longest of their
// stretches as the network has it, worked out the first time asked
type landInfo struct {
	islet, yard bool
	as          int
	members     []int
	spine       *line
	spun        bool
}

// numbered is a cell of land no road's, numbered among its kind's: its kind, the land or the
// square it is of, and its piece
type numbered struct {
	kind      Kind
	of, piece int
}

// numberOf is the cell of land no road's of a kind, of a land or a square, its piece
func (b *builder) numberOf(k Kind, of, piece int) Cell {
	key := numbered{k, of, piece}
	n, ok := b.numbers[key]
	if !ok {
		n = b.counts[k]
		b.counts[k]++
		b.numbers[key] = n
	}
	return Cell{Kind: k, Stretch: -1, Strip: -1, Junction: -1, Piece: n}
}

// planLands notes the network's lands and indexes its reaches by their kerbs
func (b *builder) planLands() {
	for i := range b.net.Reaches {
		k := b.net.Reaches[i].Kerb
		b.reaches[k] = append(b.reaches[k], i)
	}
	b.lands = make([]landInfo, len(b.net.Lands))
	for li, l := range b.net.Lands {
		info := landInfo{islet: l.Islet(), as: li}
		info.yard = l.Outline != nil && !info.islet && float64(l.Deep) <= float64(l.Room)+margin/2
		b.lands[li] = info
	}
	b.joinLands()
}

// spineOf is the line a land's cells are cut along: the longest stretch of its own and the
// lands joined to it, the network's whole, so that every laying of a part of it cuts it alike
func (b *builder) spineOf(li int) *line {
	info := &b.lands[li]
	if info.spun {
		return info.spine
	}
	info.spun = true
	best := -1.0
	for _, m := range info.members {
		for _, k := range b.net.Lands[m].Kerbs {
			if k.Stretch < 0 {
				continue
			}
			s := &b.net.Stretches[k.Stretch]
			if len(s.Path) < 2 {
				continue
			}
			if l := lineOf(xys(s.Laid())); l.total > best && len(l.pts) >= 2 {
				best, info.spine = l.total, l
			}
		}
	}
	return info.spine
}

// joinLands lays as one land the open lands whose kerbs face each other across narrow land: the
// network walks a land open where a road leaves the ground (a portal), so the two sides of a
// median between two such were two lands, their rows two cells chopped into dozens
func (b *builder) joinLands() {
	root := func(li int) int {
		for b.lands[li].as != li {
			li = b.lands[li].as
		}
		return li
	}
	for _, r := range b.net.Reaches {
		li := b.net.Land(r.Kerb)
		if li < 0 || b.net.Lands[li].Outline != nil {
			continue
		}
		for _, f := range r.Across {
			lj := -1
			if f.Square < 0 && f.Footway < 0 {
				lj = b.net.Land(f.Kerb)
			}
			if lj < 0 || b.net.Lands[lj].Outline != nil {
				continue
			}
			if a, c := root(li), root(lj); a != c {
				b.lands[max(a, c)].as = min(a, c)
			}
		}
	}
	for li := range b.lands {
		to := root(li)
		b.lands[li].as = to
		b.lands[to].members = append(b.lands[to].members, li)
	}
}

// landCell is the cell of a land's of a kind a place lies in: its piece along the land's
// spine, cut as a strip is and where a crossing's refuge cuts it
func (b *builder) landCell(k Kind, li int, at xy) Cell {
	piece := 0
	if li >= 0 {
		li = b.lands[li].as
		sp := b.spineOf(li)
		if sp != nil && sp.total > longest {
			n := int(math.Ceil(sp.total / longest))
			s, _ := sp.foot(at)
			piece = max(0, min(n-1, int(s*float64(n)/sp.total)))
		}
		if cuts := b.refugeBreaks[li]; len(cuts) > 0 && sp != nil {
			s, _ := sp.foot(at)
			passed, _ := slices.BinarySearch(cuts, s)
			piece = piece*(len(cuts)+1) + passed
		}
	}
	return b.numberOf(k, li, piece)
}

// facingAt is what lies across a kerb's land at a place along it, and whether the land there
// is narrow
func (b *builder) facingAt(k roads.Kerb, s float64) (roads.Facing, bool) {
	f, _, ok := b.reachAt(k, s)
	return f, ok
}

// reachAt is what lies across a kerb's land at a place along it, the reach that tells it, and
// whether the land there is narrow
func (b *builder) reachAt(k roads.Kerb, s float64) (roads.Facing, int, bool) {
	for _, i := range b.reaches[k] {
		r := &b.net.Reaches[i]
		if s >= float64(r.From) && s <= float64(r.To) {
			return r.At(float32(s)), i, true
		}
	}
	return roads.Facing{Footway: -1}, -1, false
}

// beyond is what stands past a kerb at a place: its own strips, with its verge a small
// block's where it bounds one, or narrow land, its pavement kept or not, and the land's cell
type beyond struct {
	narrow, walk, across bool
	f                    roads.Facing
	land                 Cell
	yard                 *Cell
}

// beyondAt is what stands past a kerb at a place along it, at, the way out over its land
// there: a road across laid shorter than the network's, cut back from another's carriageway,
// lies across no more
func (b *builder) beyondAt(k roads.Kerb, s float64, at, out xy) beyond {
	li := b.net.Land(k)
	f, ri, narrow := b.reachAt(k, s)
	if narrow && f.Footway >= 0 && b.foots[f.Footway] != nil {
		return beyond{narrow: true, across: true, walk: f.Walk, f: f, land: b.greenCell(ri, s)}
	}
	if narrow && f.Square < 0 && f.Kerb.Stretch >= 0 {
		o := b.roads[f.Kerb.Stretch]
		if o == nil {
			narrow = false
		} else if t, _ := o.path.foot(at.add(out.mul(math.Max(0, float64(f.Width))))); t < -0.5 ||
			t > o.path.total+0.5 {
			narrow = false
		}
	}
	if li >= 0 && b.lands[li].islet {
		if !narrow {
			f = roads.Facing{Width: 1e3, Gap: 1e3, Square: -1, Footway: -1}
		}
		f.Walk = false
		return beyond{narrow: true, across: narrow, f: f, land: b.landCell(Islet, li, at)}
	}
	if narrow {
		return beyond{narrow: true, across: true, walk: f.Walk, f: f,
			land: b.landCell(Separator, li, at)}
	}
	if li >= 0 && b.lands[li].yard {
		c := b.numberOf(Verge, li, 0)
		return beyond{yard: &c}
	}
	return beyond{}
}

// side is what a kerb keeps beyond it of its own: where the land lies of the path (left
// where positive), how far from the path the kerb runs, the carriageway's row nearest it,
// the rows of its pavement and its verge, its pavement's width, its bank and its height
type side struct {
	sign, kerb float64
	inner      row
	strips     []row
	walk       float64
	bank       row
	lift       float32
	// edge is how far from the path its strips reach
	edge float64
	// whole is a road's side whose land goes on unnarrowed for amidClear either way along: its
	// bank's slope may carry a row amid it
	whole bool
}

// rowsBeyond are a kerb's rows at a station: its own strips where the land has room for
// them, else the pavement where it is kept and a pair of rows either side of the land's
// edge, the outer the land's, or with no land left the two kerbs one line amid it; the
// place's thing the station's, other things' rows naming theirs
func (b *builder) rowsBeyond(sd side, bs beyond, at, left xy) []row {
	if !bs.narrow {
		out := make([]row, 0, len(sd.strips)+2)
		far := 0.0
		for _, r := range sd.strips {
			if r.kind == Verge && bs.yard != nil {
				r.cell = *bs.yard
			}
			out = append(out, r)
			far = math.Max(far, sd.sign*float64(r.off))
		}
		// a car park beyond the strips holds their far edge by the mirror of their last row, or
		// past it where the row stands past the edge
		if m := math.Max(2*sd.edge-far, far+rowsApart); sd.edge > 0 && far > 0 &&
			len(b.parks) > 0 {
			q := at.add(left.mul(sd.sign * m))
			if pk := b.parkAt(q); pk != nil {
				out = append(out, row{off: float32(sd.sign * m), kind: CarPark,
					cell: b.areaCell(pk, q), turn: turnPark, park: pk.q + 1})
				return append(out, sd.bank)
			}
		}
		return append(out, b.slopeFoot(sd, at, left, far)...)
	}
	var out []row
	edge, own := sd.kerb, sd.inner
	if bs.walk && sd.walk > 0 {
		edge = sd.kerb + sd.walk
		best := -math.Inf(1)
		for _, r := range sd.strips {
			if r.kind == Pavement {
				out = append(out, r)
				if d := sd.sign * float64(r.off); d > best {
					best, own = d, r
				}
			}
		}
	}
	c := edge - sd.sign*float64(own.off)
	shift := func(r row, off float64) row {
		r.off = float32(sd.sign * off)
		return r
	}
	f := bs.f
	g := float64(f.Gap)
	if f.Line {
		// the line amid the two kerbs, but a junction's own kerb where the other is a road's,
		// no nearer the carriageway's middle than its own row
		line := g / 2
		mine := own.kind == Middle || own.kind == Sector
		switch {
		case mine && f.Square < 0 && f.Kerb.Stretch >= 0:
			line = 0
		case !mine && f.Square < 0 && f.Kerb.Junction >= 0:
			line = g
		}
		line = math.Max(line, noseHalf-c)
		out = append(out, shift(own, edge+line-noseHalf))
		mirror := shift(row{}, edge+line+noseHalf)
		if fr, ok := b.facingRow(f, at.add(left.mul(float64(mirror.off)))); ok {
			fr.off = mirror.off
			out = append(out, fr)
		}
		return out
	}
	// every pair along a narrow land's edges as deep, the far edge's laid from across too:
	// pairs of two depths along one line saw it
	d := math.Min(c, math.Min(noseHalf, (g-rowsApart)/2))
	land := row{kind: bs.land.Kind, cell: bs.land, lift: sd.lift, turn: turnLand}
	if bs.land.Kind == Islet {
		land.turn = turnIslet
	}
	out = append(out, shift(land, edge+d))
	if d < c-0.05 {
		out = append(out, shift(own, edge-d))
	}
	if !bs.across || f.WalkAcross || bs.land.Kind == Green && g >= greenWide {
		return out
	}
	// the edge across the land held here too by a pair of rows mirrored in it, so both its
	// edges stand on their lines whichever side's stations a place lies between
	d2 := math.Min(noseHalf, (g-rowsApart)/2)
	if c2, ok := b.kerbDepth(f.Kerb); ok {
		d2 = math.Min(d2, c2)
	}
	// square to the kerb across, which runs at an angle to this one where the land narrows; none
	// where that kerb keeps its pavement after all, its own pairs holding its edge
	near, far, kept := b.across(f, at.add(left.mul(sd.sign*(edge+g))), d2)
	if kept {
		return out
	}
	if g-d2 > d+rowsApart/2 {
		r := shift(land, edge+g-d2)
		r.at = near
		out = append(out, r)
	}
	if fr, ok := b.facingRow(f, at.add(left.mul(sd.sign*(edge+g+d2)))); ok {
		r := shift(fr, edge+g+d2)
		r.at = far
		out = append(out, r)
	}
	return out
}

// across is where a pair of rows d either side of the kerb across a land stands, square to it,
// a place k on it given: this side's and the far side's, none where the kerb is no road's or
// junction's; and whether that kerb keeps its pavement there as its own reach tells
func (b *builder) across(f roads.Facing, k xy, d float64) (near, far *xy, kept bool) {
	var l *line
	out := 1.0
	var kerb float64
	switch {
	case f.Kerb.Stretch >= 0:
		o := b.roads[f.Kerb.Stretch]
		if o == nil {
			return nil, nil, false
		}
		l, kerb = o.path, float64(o.rows.half)
		if !f.Kerb.Left {
			out = -1
		}
		along, _ := l.foot(k)
		back, narrow := b.facingAt(f.Kerb, along+o.from)
		if narrow && back.Walk && o.walk[sideOf(out)] > 0 {
			return nil, nil, true
		}
	case f.Kerb.Junction >= 0:
		j := b.juncs[f.Kerb.Junction]
		if j == nil || j.stopgap || j.kerbs == nil || j.kerbs[f.Kerb.Corner] == nil {
			return nil, nil, false
		}
		// the land lies on a corner's kerb's right
		l, out = j.kerbs[f.Kerb.Corner].path, -1
	default:
		return nil, nil, false
	}
	s, _ := l.foot(k)
	if s < 0 || s > l.total {
		return nil, nil, false
	}
	at, dir := l.frame(s)
	n := dir.left().mul(out)
	at = at.add(n.mul(kerb))
	a, c := at.add(n.mul(d)), at.sub(n.mul(d))
	return &a, &c, false
}

// kerbDepth is how far inside a kerb the carriageway's row nearest it stands: a road's, or a
// junction's corner's inside its middle, which the land beyond pairs; none where neither
func (b *builder) kerbDepth(k roads.Kerb) (float64, bool) {
	var r *road
	sign := -1.0
	switch {
	case k.Stretch >= 0:
		r = b.roads[k.Stretch]
		if k.Left {
			sign = 1
		}
	case k.Junction >= 0:
		if b.juncs[k.Junction] == nil || b.juncs[k.Junction].stopgap {
			return 0, false
		}
		end, on := b.net.Owner(k.Junction, k.Corner)
		r, sign = b.roads[end.Stretch], float64(on)
	}
	if r == nil {
		return 0, false
	}
	near := math.Inf(-1)
	for i, s := range r.s.Across.Strips {
		if !s.Kind.Within() {
			continue
		}
		for _, o := range r.rows.strips[i] {
			near = math.Max(near, sign*float64(o))
		}
	}
	if math.IsInf(near, -1) {
		return 0, false
	}
	return float64(r.rows.half) - near, true
}

// slopeFoot is a side's bank at a station, its outermost row far from the path: its crest at
// the road's height, and where the ground beside lies higher or lower its foot, as far past
// the crest as the ground there lies off it, a slope of one in one, on the ground; no farther
// than the ground's own points give way, the board's ground beyond untouched, and none whose
// slope comes within a row's spacing of a car park, its own ground
func (b *builder) slopeFoot(sd side, at, left xy, far float64) []row {
	crest := sd.bank
	if far <= 0 {
		return []row{crest}
	}
	top := float64(b.ground(at))
	from := math.Abs(float64(crest.off))
	// as far as the ground lies off there: on a hillside gentler than one in one it settles
	d := 0.0
	// the ground as the roads off it hold it: a bank under a deck ends under it
	ground := func(p xy) float32 { return b.cfg.Off.Held(p.vec(), b.cfg.Ground(p.vec())) }
	for range 16 {
		p := at.add(left.mul(sd.sign * (from + d)))
		d = math.Min(margin, math.Abs(float64(ground(p))-top))
	}
	if d < bankLeast {
		return []row{crest}
	}
	for o := from; len(b.parks) > 0 && o <= from+d+rowsApart; o += 0.25 {
		if b.parkAt(at.add(left.mul(sd.sign*o))) != nil {
			return []row{crest}
		}
	}
	foot := crest
	p := at.add(left.mul(sd.sign * (from + d)))
	foot.slope = true
	foot.off = float32(sd.sign * (from + d))
	foot.lift = ground(p) - b.ground(at)
	if d < amidLeast || !sd.whole {
		return []row{crest, foot}
	}
	// a slope this wide carries a row amid it: two rows alone pleat it from station to station
	mid := foot
	mid.off = float32(sd.sign * (from + d/2))
	mid.lift = foot.lift / 2
	mid.amid, mid.toe = true, foot.off
	return []row{crest, mid, foot}
}

// facingRow is the row of what lies across a narrow land's kerb that stands at a place: the
// carriageway's nearest the kerb across, the junction's middle or the square's, the place's
// own thing told
func (b *builder) facingRow(f roads.Facing, at xy) (row, bool) {
	switch {
	case f.Footway >= 0:
		ft := b.foots[f.Footway]
		if ft == nil {
			return row{}, false
		}
		s, _ := ft.path.foot(at)
		return row{kind: ft.kind, cell: b.footCell(ft, s), turn: turnPavement, foot: ft.fi + 1,
			lift: ft.f.Across.Kerb}, true
	case f.Square >= 0:
		c, ok := b.squareCell(f.Square, at)
		return row{kind: Square, cell: c, turn: turnSquare, square: f.Square + 1}, ok
	case f.Kerb.Stretch >= 0:
		o := b.roads[f.Kerb.Stretch]
		if o == nil {
			return row{}, false
		}
		sign := -1.0
		if f.Kerb.Left {
			sign = 1
		}
		strip, best := -1, math.Inf(-1)
		for i, s := range o.s.Across.Strips {
			if s.Kind.Within() && sign*float64(s.Offset) > best {
				strip, best = i, sign*float64(s.Offset)
			}
		}
		if strip < 0 {
			return row{}, false
		}
		s, _ := o.path.foot(at)
		c := o.stripCell(strip, s)
		return row{kind: c.Kind, turn: turnOf(c.Kind), owner: o.si + 1, cell: c}, true
	case f.Kerb.Junction >= 0:
		j := b.juncs[f.Kerb.Junction]
		if j == nil {
			return row{}, false
		}
		c := j.middle(at)
		return row{kind: c.Kind, cell: c, turn: turnMiddle, owner: -1 - j.ji}, true
	}
	return row{}, false
}

// pieceAt is the piece of a road's strips a place s along its path lies in
func (r *road) pieceAt(s float64) int {
	k := 0
	for k < r.pieces()-1 && r.cuts[k+1] < s {
		k++
	}
	return k
}

// sideOfRoad is what a road keeps beyond its kerb on a side at a place s along it, the left
// where sign > 0
func (r *road) sideOfRoad(sign, s float64) side {
	sd := side{sign: sign, kerb: float64(r.rows.half), lift: r.s.Across.Kerb,
		walk: r.walk[sideOf(sign)], inner: row{off: 0}}
	best := math.Inf(-1)
	for i, st := range r.s.Across.Strips {
		cell := r.stripCell(i, s)
		kind := cell.Kind
		for _, o := range r.rows.strips[i] {
			rw := row{off: o, kind: kind, cell: cell, lift: lift(kind, r.s.Across.Kerb),
				turn: turnOf(kind)}
			switch {
			case st.Kind.Within():
				if d := sign * float64(o); d > best {
					best, sd.inner = d, rw
				}
			case float64(st.Offset)*sign > 0:
				sd.strips = append(sd.strips, rw)
			}
		}
	}
	sd.bank = row{off: r.rows.banks[sideOf(sign)], kind: Bank, turn: turnBank, drawn: true}
	sd.edge = r.edge(sign)
	return sd
}

// changes are the places along a piece of a road's path, between from and to, where what
// stands beyond a kerb of it changes: a pavement or a verge ends there on a line across
func (b *builder) changes(r *road, from, to float64) []float64 {
	var at []float64
	for _, left := range []bool{false, true} {
		k := roads.Kerb{Stretch: r.si, Left: left, Junction: -1, Corner: -1}
		if li := b.net.Land(k); li >= 0 && b.lands[li].islet {
			continue
		}
		for _, i := range b.reaches[k] {
			re := &b.net.Reaches[i]
			at = append(at, float64(re.From)-r.from, float64(re.To)-r.from)
			step := float64(re.To-re.From) / float64(len(re.Across))
			for q := 1; q < len(re.Across); q++ {
				if re.Across[q].Walk != re.Across[q-1].Walk {
					at = append(at, float64(re.From)+float64(q)*step-r.from)
				}
			}
		}
	}
	return spaced(at, from, to)
}

// spaced are the places within (from, to), changeLeast clear of either end and of each other
func spaced(at []float64, from, to float64) []float64 {
	var out []float64
	sorted := append([]float64(nil), at...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	last := from
	for _, s := range sorted {
		if s-last >= changeLeast && to-s >= changeLeast {
			out = append(out, s)
			last = s
		}
	}
	return out
}

// stationsOf are the places a line's rows stand at as the plane lays them: each its place on
// the path, the way left there, and a point standing there whose height, tolerances and
// drawing every row at it takes; those of the view's own the drawing may leave out numbered
func (b *builder) stationsOf(l plane.Line) []station {
	l.Offsets = []float32{0, frameRow}
	pts, o := laidAt(l)
	out := make([]station, 0, len(pts)/2)
	for i := 0; i+1 < len(pts); i += 2 {
		at := xyOf(pts[i].At)
		left := xyOf(pts[i+1].At).sub(at).mul(1 / frameRow)
		p := pts[i]
		p.At = at.add(o).placed()
		out = append(out, station{at: at.add(o), left: left, p: p, n: b.numbered()})
	}
	if n := len(l.Path); n >= 2 && len(out) > 0 {
		ends := [2]xy{xyOf(l.Path[0]), xyOf(l.Path[n-1])}
		lefts := [2]xy{xyOf(l.Path[1]).sub(ends[0]).unit().left(),
			ends[1].sub(xyOf(l.Path[n-2])).unit().left()}
		// the way left as the rows are laid, whichever way round the plane lays them
		if lefts[0].dot(out[0].left) < 0 {
			lefts = [2]xy{lefts[0].mul(-1), lefts[1].mul(-1)}
		}
		for i := range out {
			out[i].ends, out[i].lefts = ends, lefts
		}
	}
	needs(out, l)
	for i := range out {
		if p := out[i].p; p.Drawn && p.Keep < l.Detail {
			b.stations++
			out[i].id = b.stations
		}
	}
	return out
}

// needs has each station of the view's own between two of the game's stand to the tolerance
// the drawing needs it at, as the ground's own points stand: how far its height and its rows'
// places, out to the line's reach, lie off the line through the game's either side, Detail at
// the most. Every row of a station takes it, so the rows either side of an edge go together.
func needs(sts []station, l plane.Line) {
	if l.Detail <= 0 || l.Detail == l.Keep {
		return
	}
	own := func(st station) bool { return st.p.Drawn && st.p.Keep == l.Detail }
	reach := math.Abs(float64(l.Reach))
	along := make([]float64, len(sts))
	for i := 1; i < len(sts); i++ {
		along[i] = along[i-1] + sts[i].at.sub(sts[i-1].at).len()
	}
	from := -1
	for j, st := range sts {
		if own(st) {
			continue
		}
		if from >= 0 && j > from+1 {
			a, b := sts[from], st
			run := along[j] - along[from]
			for k := from + 1; k < j; k++ {
				t := 0.0
				if run > 0 {
					t = (along[k] - along[from]) / run
				}
				lerp := float64(a.p.Height) + t*float64(b.p.Height-a.p.Height)
				need := math.Abs(float64(sts[k].p.Height) - lerp)
				for _, off := range [3]float64{-reach, 0, reach} {
					need = math.Max(need, segDist(sts[k].at.add(sts[k].left.mul(off)),
						a.at.add(a.left.mul(off)), b.at.add(b.left.mul(off))))
				}
				sts[k].p.Keep = float32(math.Min(need, float64(l.Detail)))
			}
		}
		from = j
	}
}

// BesideReach is how far from a line of Config.Beside a road's stations of the view's own all
// stand, metres: as far as a stream's bed's points lie from its line, and a road's rows from
// them.
const BesideReach = 18.0

// the side of the squares the Config's Beside lines are found by place in
const besideSide = 2 * BesideReach

func besideSquare(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / besideSide)), int(math.Floor(p.y / besideSide))}
}

// beside reports whether a place lies within reach of a line of the Config's Beside
func (b *builder) beside(at xy, reach float64) bool {
	if len(b.cfg.Beside) == 0 {
		return false
	}
	if b.besides == nil {
		b.besides = map[[2]int][][2]xy{}
		for _, l := range b.cfg.Beside {
			for i := 1; i < len(l); i++ {
				a, c := xyOf(l[i-1]), xyOf(l[i])
				lo := besideSquare(xy{math.Min(a.x, c.x) - besideSide,
					math.Min(a.y, c.y) - besideSide})
				hi := besideSquare(xy{math.Max(a.x, c.x) + besideSide,
					math.Max(a.y, c.y) + besideSide})
				for x := lo[0]; x <= hi[0]; x++ {
					for y := lo[1]; y <= hi[1]; y++ {
						b.besides[[2]int{x, y}] = append(b.besides[[2]int{x, y}], [2]xy{a, c})
					}
				}
			}
		}
	}
	for _, s := range b.besides[besideSquare(at)] {
		if segDist(at, s[0], s[1]) < reach {
			return true
		}
	}
	return false
}

// heldBeside are the stations of the view's own a point of which lies within BesideReach of a
// line of the Config's Beside
func (b *builder) heldBeside() map[int32]bool {
	hold := map[int32]bool{}
	for _, p := range b.board.Points {
		if p.station != 0 && !hold[p.station] && b.beside(xyOf(p.At), BesideReach) {
			hold[p.station] = true
		}
	}
	return hold
}

// the reach round a point of a station of the view's own within which the nearest point
// standing at every tolerance is looked for, metres: one farther off leaves the station standing
const holdReach = 16.0

// holdEdges has a station of the view's own the drawing may leave out stand at Detail where a
// place of its rows would fall to another cell without it: the nearest point standing whatever
// the tolerance is another cell's, or none within holdReach. There its rows hold an edge the
// game's stations do not: a road's end against a junction's middle, a crossing.
func (b *builder) holdEdges() {
	const side = 4.0
	sq := func(p geom.Vec) [2]int {
		return [2]int{int(math.Floor(float64(p.X) / side)), int(math.Floor(float64(p.Y) / side))}
	}
	grid := map[[2]int][]int{}
	for i, p := range b.board.Points {
		if p.station == 0 {
			grid[sq(p.At)] = append(grid[sq(p.At)], i)
		}
	}
	hold := b.heldBeside()
	for _, p := range b.board.Points {
		if p.station == 0 || hold[p.station] {
			continue
		}
		at, near := sq(p.At), -1
		d := holdReach
		for ring := 0; ring <= int(holdReach/side)+1 && float64(ring-1)*side < d; ring++ {
			for x := at[0] - ring; x <= at[0]+ring; x++ {
				for y := at[1] - ring; y <= at[1]+ring; y++ {
					if x != at[0]-ring && x != at[0]+ring && y != at[1]-ring && y != at[1]+ring {
						continue
					}
					for _, i := range grid[[2]int{x, y}] {
						if e := xyOf(b.board.Points[i].At).sub(xyOf(p.At)).len(); e < d {
							near, d = i, e
						}
					}
				}
			}
		}
		if near < 0 {
			hold[p.station] = true
		} else if q := b.board.Points[near]; q.Group != p.Group || q.Kind != p.Kind {
			hold[p.station] = true
		}
	}
	for i := range b.board.Points {
		p := &b.board.Points[i]
		if hold[p.station] {
			p.Keep = b.cfg.Detail
		}
		p.station = 0
	}
}

type station struct {
	at, left xy
	p        plane.Point
	// its number among the stations of the view's own the drawing may leave out, 0 none
	id int32
	// its number among every station laid, from 1; the ends of the path its line's rows are laid
	// along between and the way left at each, none where it stands alone
	n           int32
	ends, lefts [2]xy
}

// squeezed reports whether a row folds back over its path at a station: on a bend tighter
// than it stands off, a point of it stands nearer another place of the path than its own
func (b *builder) squeezed(st station, r row, path *line) bool {
	off := math.Abs(float64(r.off))
	if off <= 0.4 || r.kind == Middle || r.kind == Sector || r.drawn && !r.slope {
		return false
	}
	_, d := path.foot(st.at.add(st.left.mul(float64(r.off))))
	return math.Abs(d) < off-0.35
}

// leadIn leads a junction's corner's kerb row folding on the inside of its bend in as near the
// kerb as the bend lets it stand, with a point of the middle as near on the other side: the
// pair holds the kerb where the row cannot
func (b *builder) leadIn(st station, r row, path *line, thing int, along float64) {
	sign := math.Copysign(1, float64(r.off))
	for o := math.Abs(float64(r.off)) - leadStep; o >= leadLeast; o -= leadStep {
		at := st.at.add(st.left.mul(sign * o))
		if _, d := path.foot(at); math.Abs(d) < o-leadSlack {
			continue
		}
		led := r
		led.off = float32(sign * o)
		b.put(st, led, path, thing, along, 0.3)
		b.put(st, row{off: float32(-sign * o), kind: Middle, turn: turnMiddle}, path, thing, along,
			0.3)
		return
	}
	b.board.Report.Dropped[r.kind.String()+": squeezed on its bend"]++
}

// put notes a row's point at a station of a path, of a thing: none where the row folds back
// over the path on a bend tighter than it stands off, but a junction's middle's
func (b *builder) put(st station, r row, path *line, thing int, along, apart float64) {
	toe := r
	toe.off = r.toe
	if b.squeezed(st, r, path) || r.amid && b.squeezed(st, toe, path) {
		b.board.Report.Dropped[r.kind.String()+": squeezed on its bend"]++
		return
	}
	at := st.at.add(st.left.mul(float64(r.off)))
	if r.at != nil {
		at = *r.at
	}
	p := st.p
	p.At = at.placed()
	raised := r.lift
	if dropsKerb(r.kind) && raised > 0 {
		raised = float32(b.lowered(at, float64(p.Height), float64(r.lift))) - p.Height
	}
	p.Height += raised
	p.Drawn = p.Drawn || r.drawn
	p.Step = stepOf(r.kind)
	c := cand{p: p, kind: r.kind, cell: r.cell, thing: thing, apart: apart, turn: r.turn,
		test: r.kind, along: along, side: math.Copysign(1, float64(r.off)), square: r.square,
		park: r.park, station: st.id, laid: st.n, off: r.off, slope: r.slope, amid: r.amid,
		toe: r.toe}
	b.frames[st.n-1] = frame{at: st.at, left: st.left, path: path, s: along, ends: st.ends,
		lefts: st.lefts}
	if fi := b.footOf(thing); fi >= 0 {
		c.foot = fi + 1
	}
	switch {
	case r.foot > 0:
		f := b.foots[r.foot-1]
		s, off := f.path.foot(xyOf(p.At))
		if thing != f.thing {
			f.across = append(f.across, s)
		}
		c.thing, c.foot, c.along, c.side = f.thing, r.foot, s, math.Copysign(1, off)
	case r.owner > 0:
		o := b.roads[r.owner-1]
		s, off := o.path.foot(xyOf(p.At))
		c.thing, c.foot, c.along, c.side = o.si, 0, s, math.Copysign(1, off)
	case r.owner < 0:
		c.thing, c.foot = r.owner, 0
	case r.off == 0:
		c.side = 0
	}
	if (r.kind == Middle || r.kind == Sector) && c.thing < 0 && r.square == 0 {
		c.cell = b.juncs[-1-c.thing].middle(xyOf(p.At))
		c.kind = c.cell.Kind
	}
	if pa := b.passageAt(at, r.kind); pa != nil {
		c.cell, c.kind = pa.cell, pa.cell.Kind
		c.p.Height += lift(c.kind, pa.r.s.Across.Kerb) - raised
		c.p.Step = stepOf(c.kind)
	}
	b.add(c)
}
