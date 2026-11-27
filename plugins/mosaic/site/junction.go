package site

import (
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// middle is the cell of a junction's carriageway a place lies in: its middle, or the sector
// of its ring
func (j *junc) middle(at xy) Cell {
	if j.j.Ring != nil && !j.stopgap {
		return Cell{Kind: Sector, Stretch: -1, Strip: -1, Junction: j.ji,
			Piece: j.j.Ring.Sector(at.placed())}
	}
	return Cell{Kind: Middle, Stretch: -1, Strip: -1, Junction: j.ji}
}

// layJunction lays a junction's ground: its middle one cell, or a ring's sectors, held along
// its corners by a pair of rows either side of the kerb, the outer the pavement's and the
// verge's of the arm whose strips go round, and across every arm's end line by a point of
// the middle across from each of its lanes; its islands and a ring's cuts held alike, the
// rest filled
func (b *builder) layJunction(j *junc) {
	thing := -1 - j.ji
	j.ends = make([][]xy, len(j.j.Arms))
	j.kerbs = make([]*kerbRows, len(j.j.Corners))
	mid := func(at xy, apart float64, turn int) {
		p := b.point(at, Middle, 0)
		p.Height += b.ground(at)
		c := j.middle(at)
		b.add(cand{p: p, kind: c.Kind, cell: c, thing: thing, apart: apart, turn: turn,
			test: Middle})
	}
	if !j.stopgap {
		for ci, c := range j.j.Corners {
			b.corner(j, ci, c)
		}
	}
	for k := range j.j.Arms {
		b.endLine(j, k)
	}
	for n, is := range j.islands {
		b.island(j, n, is, mid)
	}
	if ring := j.j.Ring; ring != nil && !j.stopgap {
		b.cutRing(j, mid)
	}
	if len(j.j.Arms) == 0 && !j.stopgap {
		b.closeRound(j, mid)
	}
	before := len(b.cands)
	b.fill(j, mid)
	if len(b.cands) == before && len(j.j.Arms) == 0 {
		// a junction no road leaves, too thin for its fill: its innermost place is its own
		mid(inmost(j.outline), 1.0, turnMiddle)
	}
	b.board.Masks = append(b.board.Masks, vecs(j.outline))
	b.plainJunction(j)
}

// endLine holds the k-th arm's end line across the arm's whole width: a point of the middle
// across from each of its carriageway's rows, and where the rows stand far from a kerb, a pair
// more beside it, the lane's and the middle's, with what stands beyond the kerb at the arm's end
func (b *builder) endLine(j *junc, k int) {
	a := j.j.Arms[k]
	r := b.roads[a.End.Stretch]
	if r == nil {
		return
	}
	e := sideAt(a.End)
	at, out, left := r.ending(e)
	h := r.half[e]
	thing := -1 - j.ji
	mid := func(o float64) {
		p := at.add(out.mul(h)).add(left.mul(o))
		pt := b.point(p, Middle, 0)
		// level across as the arm is: a crossing at the line meets them with no step
		pt.Height += b.ground(at.add(out.mul(h)))
		c := j.middle(p)
		b.add(cand{p: pt, kind: c.Kind, cell: c, thing: thing, apart: 0.3, turn: turnMiddle,
			test: Middle, end: true})
	}
	half := float64(r.rows.half)
	across := func(o float64) {
		mid(o)
		j.ends[k] = append(j.ends[k], at.sub(out.mul(h)).add(left.mul(o)))
	}
	// how near each kerb, the right's first, the carriageway's rows stand
	near := [2]float64{math.Inf(1), math.Inf(1)}
	for i, s := range r.s.Across.Strips {
		if !s.Kind.Within() {
			continue
		}
		for _, o := range r.rows.strips[i] {
			across(float64(o))
			near[0] = min(near[0], half+float64(o))
			near[1] = min(near[1], half-float64(o))
		}
	}
	along := 0.0
	if e == 1 {
		along = r.path.total
	}
	stAt := at.sub(out.mul(h))
	p := b.point(stAt, Lane, 0)
	p.Height += b.ground(stAt)
	st := station{at: stAt, left: left, p: p, n: b.numbered()}
	for side, sign := range []float64{-1, 1} {
		if near[side] <= kerbFar {
			continue
		}
		o := sign * (half - cutBeside)
		i, ok := band(r, o)
		if !ok || !r.s.Across.Strips[i].Kind.Within() {
			continue
		}
		cell := r.stripCell(i, along)
		b.put(st, row{off: float32(o), kind: cell.Kind, turn: turnOf(cell.Kind), cell: cell},
			r.path, r.si, along, 0.3)
		across(o)
		sd := r.sideOfRoad(sign, along)
		kerb := roads.Kerb{Stretch: r.si, Left: sign > 0, Junction: -1, Corner: -1}
		bs := b.beyondAt(kerb, along+r.from, stAt.add(left.mul(sign*half)), left.mul(sign))
		var first *row
		for _, rw := range b.rowsBeyond(sd, bs, stAt, left) {
			if d := sign * float64(rw.off); !rw.drawn && d > half &&
				(first == nil || d < sign*float64(first.off)) {
				first = &rw
			}
		}
		if first != nil {
			led := *first
			led.off = float32(sign * (half + cutBeside))
			b.put(st, led, r.path, r.si, along, 0.3)
		}
	}
}

// corner lays the rows along a junction's kerb from an arm's end to the next's: the middle's
// row inside it as far as the arm's outer lane stands from it, and outside, where the land
// has room for them, the rows of the pavement and the verge of the arm whose side it is (the
// network's Owner), else the narrow land's; cut where what stands beyond it changes
func (b *builder) corner(j *junc, ci int, c roads.Corner) {
	path := xys(c.Path)
	l := lineOf(path)
	if len(l.pts) < 2 {
		return
	}
	from, to := j.j.Arms[c.From], j.j.Arms[c.To]
	rf, rt := b.roads[from.End.Stretch], b.roads[to.End.Stretch]
	end, sideOn := b.net.Owner(j.ji, ci)
	owner := b.roads[end.Stretch]
	halfAt := func(r *road, e roads.End) float64 {
		if r == nil {
			return cutHalf
		}
		return r.half[sideAt(e)]
	}
	head, tail := 2*halfAt(rf, from.End), 2*halfAt(rt, to.End)
	if head+tail > l.total-0.6 {
		head, tail = 0.4*l.total, 0.4*l.total
	}
	line := plane.Line{
		Path: vecs(l.pts), Spacing: cornerApart, Within: cornerSag, Head: float32(head),
		Tail: float32(tail), Height: b.heightOn(b.ground), Keep: b.cfg.Keep,
		Detail: b.cfg.Detail,
	}
	thing := -1 - j.ji
	if owner == nil {
		b.along(line, []row{{off: 1.5, kind: Middle, turn: turnMiddle}}, thing, 0.5)
		return
	}
	on := float64(sideOn)
	half := float64(owner.rows.half)
	inner := half
	for i, s := range owner.s.Across.Strips {
		for _, o := range owner.rows.strips[i] {
			if s.Kind.Within() {
				inner = math.Min(inner, half-on*float64(o))
			}
		}
	}
	piece := 0
	if !end.First {
		piece = owner.pieces() - 1
	}
	sd := side{sign: -1, lift: owner.s.Across.Kerb, walk: owner.walk[sideOf(on)],
		inner: row{off: float32(inner), kind: Middle, turn: turnMiddle}}
	for i, s := range owner.s.Across.Strips {
		for _, o := range owner.rows.strips[i] {
			d := on * float64(o)
			if s.Kind.Within() || d <= 0 {
				continue
			}
			kind := kindOf(s.Kind)
			turn := turnCornerPavement
			if kind == Verge {
				turn = turnCornerVerge
			}
			sd.strips = append(sd.strips, row{off: float32(-(d - half)), kind: kind, turn: turn,
				lift: lift(kind, owner.s.Across.Kerb),
				cell: Cell{Kind: kind, Stretch: owner.si, Strip: i, Junction: -1, Piece: piece}})
		}
	}
	bank := math.Abs(float64(owner.rows.banks[sideOf(on)])) - half
	sd.bank = row{off: float32(-bank), kind: Bank, turn: turnBank, drawn: true}
	sd.edge = float64(owner.s.Across.Beyond(float32(on)))
	line.Reach = float32(bank)
	kerb := roads.Kerb{Stretch: -1, Junction: j.ji, Corner: ci}
	var at []float64
	for _, i := range b.reaches[kerb] {
		re := &b.net.Reaches[i]
		at = append(at, float64(re.From), float64(re.To))
		step := float64(re.To-re.From) / float64(len(re.Across))
		for q := 1; q < len(re.Across); q++ {
			if re.Across[q].Walk != re.Across[q-1].Walk {
				at = append(at, float64(re.From)+float64(q)*step)
			}
		}
	}
	if li := b.net.Land(kerb); li >= 0 && b.lands[li].islet {
		at = nil
	}
	bounds := append(append([]float64{0}, spaced(at, 0, l.total)...), l.total)
	j.kerbs[ci] = &kerbRows{path: l, sd: sd, kerb: kerb, cuts: append(at, 0, l.total)}
	for q := 0; q+1 < len(bounds); q++ {
		sub := line
		sub.Path = vecs(l.between(bounds[q], bounds[q+1]))
		if q > 0 {
			sub.Head = 2 * cutHalf
		}
		if q+2 < len(bounds) {
			sub.Tail = 2 * cutHalf
		}
		if sub.Head+sub.Tail > float32(bounds[q+1]-bounds[q])-0.2 {
			sub.Head, sub.Tail = 0, 0
		}
		for _, st := range b.stationsOf(sub) {
			s, _ := l.foot(st.at)
			b.cornerRows(j, ci, st, s, 0)
		}
	}
	b.board.Masks = append(b.board.Masks, corridor(l.pts, bank+margin))
}

// kerbRows is what a corner lays along its kerb: its path, what it keeps beyond the kerb, the
// kerb's name and where along the path what stands beyond it changes, its ends among them
type kerbRows struct {
	path *line
	sd   side
	kerb roads.Kerb
	cuts []float64
}

// cornerRows puts a corner's rows at a station s along its kerb: the middle's inside it and
// what stands beyond it there; with deep above zero, the kerb's own row stands so far beyond
// it too, the mirror of a point of the middle that deep inside
func (b *builder) cornerRows(j *junc, ci int, st station, s, deep float64) {
	k := j.kerbs[ci]
	thing := -1 - j.ji
	b.put(st, k.sd.inner, k.path, thing, s, 0.5)
	bs := b.beyondAt(k.kerb, s, st.at, st.left.mul(-1))
	rows := b.rowsBeyond(k.sd, bs, st.at, st.left)
	// the kerb's own row: the land's nearest it
	kerbRow := -1
	for n, rw := range rows {
		if land(rw.kind) && rw.square == 0 && !rw.drawn &&
			(kerbRow < 0 || rw.off > rows[kerbRow].off) {
			kerbRow = n
		}
	}
	for n, rw := range rows {
		if n == kerbRow && b.squeezed(st, rw, k.path) {
			b.leadIn(st, rw, k.path, thing, s)
			continue
		}
		b.put(st, rw, k.path, thing, s, 0.5)
	}
	if kerbRow >= 0 && deep > 0 && deep < -float64(rows[kerbRow].off)-mirrorSame {
		m := rows[kerbRow]
		m.off = float32(-deep)
		b.put(st, m, k.path, thing, s, 0.5)
	}
}

// closeRound holds the outline of a junction no road leaves, with no kerb of an arm's round
// it: a pair of rows either side of it evenly round, the middle's and a closing row of its own
func (b *builder) closeRound(j *junc, mid func(xy, float64, int)) {
	cell := b.numberOf(Verge, -1-len(b.net.Squares)-j.ji, 0)
	n := len(j.outline)
	round := lineOf(append(slices.Clone(j.outline), j.outline[0]))
	for i := range j.outline {
		a, c := j.outline[i], j.outline[(i+1)%n]
		length := c.sub(a).len()
		if length < 0.05 {
			continue
		}
		// the junction lies on its outline's left
		in := c.sub(a).unit().left()
		steps := max(1, int(math.Round(length/sqApart)))
		for q := range steps {
			k := a.add(c.sub(a).mul((float64(q) + 0.5) / float64(steps)))
			inner, outer := k.add(in.mul(sqHalf)), k.sub(in.mul(sqHalf))
			near := sqHalf - 0.05
			if edgeDist(j.outline, inner) < near || edgeDist(j.outline, outer) < near {
				continue
			}
			mid(inner, 0.5, turnMiddle)
			p := b.point(outer, Verge, j.kerb)
			p.Height += b.ground(outer)
			b.add(cand{p: p, kind: Verge, cell: cell, thing: -1 - j.ji, apart: 0.5,
				turn: turnCornerVerge, test: Verge, laid: b.outlined(round, outer)})
			b.closeRow(k, in.mul(-1), sqHalf, cand{thing: -1 - j.ji})
		}
	}
}

// island lays an island within a junction: a pair of rows either side of its edge evenly
// round, the carriageway's and the island's, and its inside filled
func (b *builder) island(j *junc, n int, is []xy, mid func(xy, float64, int)) {
	cell := Cell{Kind: Island, Stretch: -1, Strip: -1, Junction: j.ji, Piece: n}
	put := func(at xy, apart float64) {
		p := b.point(at, Island, j.kerb)
		p.Height += b.ground(at)
		b.add(cand{p: p, kind: Island, cell: cell, thing: -1 - j.ji, apart: apart,
			turn: turnIsland, test: Island})
	}
	loop := lineOf(append(append([]xy(nil), is...), is[0]))
	steps := max(6, int(math.Round(loop.total/cornerApart)))
	laid := false
	for q := range steps {
		at, dir := loop.frame((float64(q) + 0.5) * loop.total / float64(steps))
		// the junction lies on the island's edge's left
		in, out := at.add(dir.left().mul(islandRow)), at.sub(dir.left().mul(islandRow))
		if !inside(is, out) || inside(is, in) || edgeDist(is, out) < 1.2 ||
			edgeDist(is, in) < 1.2 || !inside(j.outline, in) {
			continue
		}
		mid(in, 0.5, turnMiddle)
		put(out, 0.5)
		laid = true
	}
	lo, hi := box(is, 0)
	for x := lo.x; x <= hi.x; x += fillStep {
		for y := lo.y; y <= hi.y; y += fillStep {
			p := xy{x + 0.37, y + 0.61}
			if inside(is, p) && edgeDist(is, p) >= guard {
				put(p, 2.2)
				laid = true
			}
		}
	}
	if !laid {
		// an island too small for its rows is its innermost place
		put(inmost(is), 2.2)
	}
}

// cutRing holds each cut of a ring between two sectors: a pair of rows either side of it
// along the ring's carriageway
func (b *builder) cutRing(j *junc, mid func(xy, float64, int)) {
	ring := j.j.Ring
	centre := xyOf(ring.Centre)
	far := j.hi.sub(j.lo).len()
	carriageway := func(p xy) bool {
		if !inside(j.outline, p) {
			return false
		}
		for _, is := range j.islands {
			if inside(is, p) {
				return false
			}
		}
		return true
	}
	for _, a := range ring.Cuts {
		d := xy{math.Cos(float64(a)), math.Sin(float64(a))}
		t := 0.0
		for t < far && !carriageway(centre.add(d.mul(t))) {
			t += 0.25
		}
		t0 := t
		for t < far && carriageway(centre.add(d.mul(t))) {
			t += 0.25
		}
		along := []float64{(t0 + t) / 2}
		if t-t0 > 3.5 {
			along = nil
			for x := t0 + 1.75; x < t-1.75; x += cornerApart {
				along = append(along, x)
			}
		}
		for _, x := range along {
			at := centre.add(d.mul(x))
			for _, sign := range []float64{1, -1} {
				p := at.add(d.left().mul(sign * ringRow))
				if inside(j.outline, p) && edgeDist(j.outline, p) > 1.5 {
					mid(p, 1.2, turnMiddle)
				}
			}
		}
	}
}

// nearEnd reports whether a place of the middle stands nearer an end line of the junction,
// within the arm's carriageway, than the line's own rows across it stand from its foot there
func (j *junc) nearEnd(p xy) bool {
	for k, a := range j.j.Arms {
		l0, l1 := xyOf(a.Line[0]), xyOf(a.Line[1])
		ab := l1.sub(l0)
		t := p.sub(l0).dot(ab) / ab.dot(ab)
		if t <= 0 || t >= 1 {
			continue
		}
		f, d := l0.add(ab.mul(t)), segDist(p, l0, l1)
		if d < endKeep {
			return true
		}
		var rows []xy
		if k < len(j.ends) {
			rows = j.ends[k]
		}
		held := len(rows) == 0
		for _, q := range rows {
			held = held || q.sub(f).len() <= d+endSlack
		}
		if !held {
			return true
		}
	}
	return false
}

// nearCut reports whether a place stands nearer a ring's cut than a cut's own rows keep
func (j *junc) nearCut(p xy) bool {
	ring := j.j.Ring
	if ring == nil || j.stopgap {
		return false
	}
	centre := xyOf(ring.Centre)
	for _, a := range ring.Cuts {
		d := xy{math.Cos(float64(a)), math.Sin(float64(a))}
		v := p.sub(centre)
		if v.dot(d) > 0 && math.Abs(d.cross(v)) < cutKeep {
			return true
		}
	}
	return false
}

// fill fills a junction's middle away from its outline, its islands and a ring's cuts
func (b *builder) fill(j *junc, mid func(xy, float64, int)) {
	for x := j.lo.x; x <= j.hi.x; x += fillStep {
	next:
		for y := j.lo.y; y <= j.hi.y; y += fillStep {
			p := xy{x + 0.37, y + 0.61}
			if !inside(j.outline, p) || edgeDist(j.outline, p) < guard || j.nearCut(p) {
				continue
			}
			for _, is := range j.islands {
				if inside(is, p) || edgeDist(is, p) < guard {
					continue next
				}
			}
			mid(p, 3.0, turnMiddle)
		}
	}
}

// plainJunction tells a junction plainly: its corners' kerbs and its middle filled sparsely
func (b *builder) plainJunction(j *junc) {
	half := float32(3)
	for _, a := range j.j.Arms {
		half = max(half, a.Half)
	}
	for _, c := range j.j.Corners {
		if len(c.Path) < 2 {
			continue
		}
		l := plane.Line{
			Path: c.Path, Spacing: plainApart, Within: strays, Reach: half / 2,
			Head: plainLead, Tail: plainLead, Height: b.heightOn(b.far), From: b.cfg.Plain,
		}
		l.Offsets = []float32{half / 2}
		b.plain(l, Middle)
		l.Offsets = []float32{-half / 2}
		b.plain(l, Bank)
	}
	for x := j.lo.x; x <= j.hi.x; x += plainFill {
		for y := j.lo.y; y <= j.hi.y; y += plainFill {
			p := xy{x + 0.37, y + 0.61}
			if !inside(j.outline, p) || edgeDist(j.outline, p) < float64(half) {
				continue
			}
			pt := plane.Point{At: p.placed(), Height: b.far(p), From: b.cfg.Plain,
				Keep: float32(math.Inf(1)), Drawn: true}
			b.add(cand{p: pt, kind: Middle, plain: true})
		}
	}
}
