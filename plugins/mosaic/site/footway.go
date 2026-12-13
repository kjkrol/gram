package site

import (
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// The rules of the footways, lengths in metres.
const (
	// a point of the land within a footway's way or this near its edge gives way to it
	footSlack = 0.3
	// a footway's edge is told green where a kerb's reach meets it within this of a place
	faceNear = 1.5
	// a road with a footway's way this near its rows stands its points as close as beside
	// another road
	footNear = 4.0
	// a footway's station stands where a kerb's rows across a green strip stand on it, unless
	// one of its own stands so near
	stationClear = 0.3
	// how far in from a footway's edges its end's pairs of rows stand
	endIn = 0.3
	// a reach this near its kerb's end goes on into the reach as near the next kerb's start
	greenJoin = 0.5
)

// foot is a footway laid on the ground: its path, rows and pieces, its thing among the points
// waiting, and where the kerbs' reaches meet each of its edges, its right's first
type foot struct {
	fi    int
	f     *roads.Footway
	kind  Kind
	path  *line
	rows  across
	cuts  []float64
	thing int
	faces [2][]face
	// across are the places along it where a kerb's rows across a green strip stand on it
	across []float64
}

// face is where a kerb's reach meets a footway's edge: how far along the footway, and the
// reach and its place there
type face struct {
	along float64
	ri, q int
}

func (f *foot) pieces() int { return len(f.cuts) - 1 }

// cutAt cuts a footway's cells across at a place along it, unless a cut or an end stands
// nearer it than changeLeast
func (f *foot) cutAt(s float64) {
	if s <= 0 || s >= f.path.total {
		return
	}
	for _, c := range f.cuts {
		if math.Abs(c-s) < changeLeast {
			return
		}
	}
	f.cuts = append(f.cuts, s)
	slices.Sort(f.cuts)
}

func (f *foot) pieceAt(s float64) int {
	k := 0
	for k < f.pieces()-1 && f.cuts[k+1] < s {
		k++
	}
	return k
}

// footCell is a footway's way's cell a place s along its path lies in
func (b *builder) footCell(f *foot, s float64) Cell {
	return b.numberOf(f.kind, f.fi, f.pieceAt(s))
}

// footVerge is a footway's verge's cell on a side, its right's 0, of a piece; a flight of
// steps' verges are its own cell, a cell the fewer either side
func (b *builder) footVerge(f *foot, side, piece int) Cell {
	if f.kind == Steps {
		return b.numberOf(Steps, f.fi, piece)
	}
	return b.numberOf(Verge, -1-len(b.net.Squares)-len(b.net.Junctions)-2*f.fi-side, piece)
}

// footOf is the footway a thing among the points waiting is, -1 where none
func (b *builder) footOf(thing int) int {
	if base := -1 - len(b.net.Junctions) - len(b.net.Squares); thing <= base {
		return base - thing
	}
	return -1
}

// planFootways notes the network's footways, each cut every 400 m and where another ends on
// it, and where the kerbs' reaches meet their edges
func (b *builder) planFootways() {
	b.foots = make([]*foot, len(b.net.Footways))
	base := -1 - len(b.net.Junctions) - len(b.net.Squares)
	for fi := range b.net.Footways {
		fw := &b.net.Footways[fi]
		if len(fw.Path) == 0 || !fw.Laid() || b.away(box(xys(fw.Path), 0)) {
			continue
		}
		l := lineOf(xys(fw.Path))
		if l.total < 0.5 || len(l.pts) < 2 {
			continue
		}
		f := &foot{fi: fi, f: fw, kind: Footway, path: l, rows: rowsOf(fw.Across),
			thing: base - fi}
		if fw.Flight() {
			f.kind = Steps
		}
		n := max(1, int(math.Ceil(l.total/longest)))
		for k := 0; k <= n; k++ {
			f.cuts = append(f.cuts, l.total*float64(k)/float64(n))
		}
		b.foots[fi] = f
		b.board.Report.Footways++
		seen := map[[2]int]bool{}
		for k := 1; k < len(l.pts); k++ {
			a, c := l.pts[k-1], l.pts[k]
			m := max(1, int(math.Ceil(c.sub(a).len()/(segCell/2))))
			for i := 0; i <= m; i++ {
				sq := cellAt(a.add(c.sub(a).mul(float64(i) / float64(m))))
				if !seen[sq] {
					seen[sq] = true
					b.footSegs[sq] = append(b.footSegs[sq], fi)
				}
			}
		}
	}
	b.endsOn = map[roads.Kerb][]float64{}
	for _, f := range b.foots {
		if f == nil {
			continue
		}
		for e := range 2 {
			if k, s, ok := b.kerbOfEnd(f, e); ok {
				b.endsOn[k] = append(b.endsOn[k], s)
			}
			// a footway another ends on is cut there, as a road at its junction
			if end := f.f.Ends[e]; end.Meets == roads.OnFootway && end.Footway >= 0 {
				if o := b.foots[end.Footway]; o != nil && o != f {
					at, _, _ := f.ending(e)
					s, _ := o.path.foot(at)
					o.cutAt(s)
				}
			}
		}
	}
	for ri := range b.net.Reaches {
		r := &b.net.Reaches[ri]
		for q, fc := range r.Across {
			if fc.Footway < 0 || b.foots[fc.Footway] == nil {
				continue
			}
			side := 0
			if fc.FootwayLeft {
				side = 1
			}
			f := b.foots[fc.Footway]
			f.faces[side] = append(f.faces[side], face{along: float64(fc.Along), ri: ri, q: q})
		}
	}
	for _, f := range b.foots {
		if f == nil {
			continue
		}
		for side := range 2 {
			slices.SortFunc(f.faces[side], func(a, c face) int {
				switch {
				case a.along < c.along:
					return -1
				case a.along > c.along:
					return 1
				}
				return 0
			})
		}
	}
}

// faceAt is where a kerb's reach meets a footway's edge on a side nearest a place s along it,
// none where none does within faceNear
func (f *foot) faceAt(side int, s float64) (face, bool) {
	fs := f.faces[side]
	k, _ := slices.BinarySearchFunc(fs, s, func(a face, s float64) int {
		switch {
		case a.along < s:
			return -1
		case a.along > s:
			return 1
		}
		return 0
	})
	best, at := faceNear, -1
	for _, i := range []int{k - 1, k} {
		if i >= 0 && i < len(fs) && math.Abs(fs[i].along-s) <= best {
			best, at = math.Abs(fs[i].along-s), i
		}
	}
	if at < 0 {
		return face{}, false
	}
	return fs[at], true
}

// footsNear calls fn with every footway within reach of a place but one: how far off its line
// the place lies, to its left where positive, and how far along it
func (b *builder) footsNear(p xy, not int, reach float64, fn func(f *foot, off, along float64)) {
	c := cellAt(p)
	n := int(math.Ceil(reach/segCell)) + 1
	var seen []int
	for dx := -n; dx <= n; dx++ {
		for dy := -n; dy <= n; dy++ {
			for _, fi := range b.footSegs[[2]int{c[0] + dx, c[1] + dy}] {
				if fi == not || slices.Contains(seen, fi) {
					continue
				}
				seen = append(seen, fi)
				f := b.foots[fi]
				along, off := f.path.foot(p)
				if math.Abs(off) <= reach {
					fn(f, off, along)
				}
			}
		}
	}
}

// inFootway reports whether a place lies within a footway's way but one, or within slack of
// its edges, between its ends
func (b *builder) inFootway(p xy, not int, slack float64) bool {
	in := false
	b.footsNear(p, not, 8, func(f *foot, off, along float64) {
		in = in || along > 0 && along < f.path.total &&
			math.Abs(off) < float64(f.rows.half)+slack
	})
	return in
}

// footGives says why a footway's point gives way, empty where it does not: on a carriageway, a
// junction's ground, a square or another footway's way; the points its ends lay of what they
// meet never do
func (b *builder) footGives(c cand, at xy) string {
	if c.target {
		return ""
	}
	for _, j := range b.juncs {
		if j != nil && j.in(at, 0.05) {
			return c.test.String() + " of a footway: on a junction's ground"
		}
	}
	if b.inSquare(at, 0.05) {
		return c.test.String() + " of a footway: inside a square"
	}
	why := ""
	b.others(at, -1, 30, func(o *road, off, along float64) {
		if why == "" && along >= 0 && along <= o.path.total &&
			math.Abs(off) < float64(o.rows.half)-0.05 {
			why = c.test.String() + " of a footway: on a carriageway"
		}
	})
	if why == "" && (c.test == Footway || c.test == Steps) {
		b.footsNear(at, c.foot-1, 8, func(f *foot, off, along float64) {
			if why == "" && along > 0 && along < f.path.total &&
				math.Abs(off) < float64(f.rows.half)-0.05 {
				why = "footway: inside another footway"
			}
		})
	}
	return why
}

// greenCell is the cell of the green strip a reach of a kerb holds at a place s along it: cut
// where a footway's end comes onto the kerb and every 400 m, it goes on into the reach of the
// next kerb of its land where the two meet at the kerbs' ends
func (b *builder) greenCell(ri int, s float64) Cell {
	piece := 0
	for br := b.greenBreaks(ri); piece < len(br) && br[piece] <= s; {
		piece++
	}
	g := b.greenJoined(green{ri, piece})
	return b.numberOf(Green, g.ri, g.piece)
}

// green is a piece of a reach's green strip
type green struct{ ri, piece int }

// greenBreaks are the places along a reach's kerb its green strip is cut at
func (b *builder) greenBreaks(ri int) []float64 {
	br, ok := b.breaks[ri]
	if !ok {
		r := &b.net.Reaches[ri]
		for x := float64(r.From) + longest; x < float64(r.To); x += longest {
			br = append(br, x)
		}
		for _, e := range append(slices.Clone(b.endsOn[r.Kerb]), b.linkBreaks[ri]...) {
			if e > float64(r.From) && e < float64(r.To) {
				br = append(br, e)
			}
		}
		slices.Sort(br)
		b.breaks[ri] = br
	}
	return br
}

// greenJoined is the piece a green strip's piece is one with: the piece of the reach that
// begins where the kerb before it in its land ends goes on as the piece of the reach that
// ends there, both reaches facing a footway
func (b *builder) greenJoined(g green) green {
	if b.joins == nil {
		b.joins = map[green]green{}
		for _, l := range b.net.Lands {
			n := len(l.Kerbs)
			last := n - 1
			if l.Outline != nil {
				last = n
			}
			for i := 0; i < last; i++ {
				from, okFrom := b.greenAt(l.Kerbs[i], true)
				to, okTo := b.greenAt(l.Kerbs[(i+1)%n], false)
				if !okFrom || !okTo || from.ri == to.ri {
					continue
				}
				if from, to = b.greenRoot(from), b.greenRoot(to); from != to {
					b.joins[to] = from
				}
			}
		}
	}
	return b.greenRoot(g)
}

// greenAt is the piece of a green strip a kerb's reach holds at its end where the land runs
// on past it, or at its start, where a reach facing a footway reaches it
func (b *builder) greenAt(k roads.Kerb, end bool) (green, bool) {
	var length float64
	if k.Stretch >= 0 {
		length = lineOf(xys(b.net.Stretches[k.Stretch].Laid())).total
	} else {
		length = lineOf(xys(b.net.Junctions[k.Junction].Corners[k.Corner].Path)).total
	}
	// a stretch's left kerb runs against its path
	last := end != k.Left
	for _, ri := range b.reaches[k] {
		r := &b.net.Reaches[ri]
		f, ok := r.Across[0], float64(r.From) <= greenJoin
		piece := 0
		if last {
			f, ok = r.Across[len(r.Across)-1], float64(r.To) >= length-greenJoin
			piece = len(b.greenBreaks(ri))
		}
		if ok && f.Footway >= 0 && b.foots[f.Footway] != nil {
			return green{ri, piece}, true
		}
	}
	return green{}, false
}

// greenRoot is the piece a green strip's piece is one with, as joined so far
func (b *builder) greenRoot(g green) green {
	for {
		to, ok := b.joins[g]
		if !ok {
			return g
		}
		g = to
	}
}

// kerbOfEnd is the kerb a footway's end comes onto and how far along it, where it meets one
func (b *builder) kerbOfEnd(f *foot, e int) (roads.Kerb, float64, bool) {
	end := f.f.Ends[e]
	if end.Meets != roads.OnKerb {
		return roads.Kerb{}, 0, false
	}
	at, _, _ := f.ending(e)
	if end.Stretch >= 0 {
		r := b.roads[end.Stretch]
		if r == nil {
			return roads.Kerb{}, 0, false
		}
		s, off := r.path.foot(at)
		return roads.Kerb{Stretch: r.si, Left: off > 0, Junction: -1, Corner: -1}, s + r.from,
			true
	}
	if end.Junction < 0 || b.juncs[end.Junction] == nil {
		return roads.Kerb{}, 0, false
	}
	c, s := b.cornerNear(b.juncs[end.Junction], at)
	if c < 0 {
		return roads.Kerb{}, 0, false
	}
	return roads.Kerb{Stretch: -1, Junction: end.Junction, Corner: c}, s, true
}

// cornerNear is the corner of a junction nearest a place and how far along its kerb the place's
// foot is, -1 where it has none
func (b *builder) cornerNear(j *junc, at xy) (int, float64) {
	best, ci, along := math.Inf(1), -1, 0.0
	for c, cn := range j.j.Corners {
		l := lineOf(xys(cn.Path))
		if len(l.pts) < 2 {
			continue
		}
		s, off := l.foot(at)
		if math.Abs(off) < best {
			best, ci, along = math.Abs(off), c, s
		}
	}
	return ci, along
}

// ending is a footway's end: its place, the way out of it there and its line's left
func (f *foot) ending(e int) (at, out, left xy) {
	if e == 0 {
		at, dir := f.path.frame(0)
		return at, dir.mul(-1), dir.left()
	}
	at, dir := f.path.frame(f.path.total)
	return at, dir, dir.left()
}

// changes are the places between from and to along a footway where what stands beyond an edge
// of it changes: where the green strip a kerb's reach holds there begins or ends
func (f *foot) changes(from, to float64) []float64 {
	var at []float64
	for side := range 2 {
		fs := f.faces[side]
		for i := range fs {
			if i == 0 || fs[i].along-fs[i-1].along > 2*faceNear {
				at = append(at, fs[i].along)
			}
			if i == len(fs)-1 || fs[i+1].along-fs[i].along > 2*faceNear {
				at = append(at, fs[i].along)
			}
		}
	}
	return spaced(at, from, to)
}

// sideOf is what a footway keeps beyond its edge on a side, the left where sign > 0: its way's
// row nearest the edge within, its verge's beyond, its bank
func (b *builder) sideOfFoot(f *foot, sign float64, piece int, s float64) side {
	kerb := f.f.Across.Kerb
	sd := side{sign: sign, kerb: float64(f.rows.half), lift: kerb}
	best := math.Inf(-1)
	way := b.footCell(f, s)
	for i, st := range f.f.Across.Strips {
		for _, o := range f.rows.strips[i] {
			switch {
			case st.Kind.Within():
				if d := sign * float64(o); d > best {
					best = d
					sd.inner = row{off: o, kind: f.kind, cell: way, lift: kerb,
						turn: turnPavement, foot: f.fi + 1}
				}
			case float64(st.Offset)*sign > 0:
				sd.strips = append(sd.strips, row{off: o, kind: Verge, lift: kerb,
					cell: b.footVerge(f, sideOf(sign), piece), turn: turnVerge, foot: f.fi + 1})
			}
		}
	}
	sd.bank = row{off: f.rows.banks[sideOf(sign)], kind: Bank, turn: turnBank, drawn: true,
		foot: f.fi + 1}
	sd.edge = float64(f.rows.half) + float64(f.f.Across.Beyond(float32(sign)))
	return sd
}

// greenBeyond is what a footway's edge has beyond it where a kerb's reach meets it: the green
// strip the reach holds, the kerb across
func (b *builder) greenBeyond(fc face) beyond {
	r := &b.net.Reaches[fc.ri]
	f := r.Across[fc.q]
	step := float64(r.To-r.From) / float64(len(r.Across))
	s := float64(r.From) + (float64(fc.q)+0.5)*step
	across := roads.Facing{Width: f.Width, Gap: f.Gap, Line: f.Line, Kerb: r.Kerb, Square: -1,
		Footway: -1, Beside: f.Beside, WalkAcross: f.Walk}
	return beyond{narrow: true, across: true, f: across, land: b.greenCell(fc.ri, s)}
}

// layFootway lays a footway's way piece by piece, each piece a cell: rows of points along it,
// a pair either side of every cut across and of every place where what stands beyond an edge
// changes, beyond each edge the green strip a kerb's reach holds there or its own verge, its
// ends on what they meet or closed, its ground masked
func (b *builder) layFootway(f *foot) {
	reach := f.rows.reach()
	kerb := f.f.Across.Kerb
	for k := range f.pieces() {
		bounds := append(append([]float64{f.cuts[k]}, f.changes(f.cuts[k], f.cuts[k+1])...),
			f.cuts[k+1])
		for q := 0; q+1 < len(bounds); q++ {
			head, tail := float32(2*cutHalf), float32(2*cutHalf)
			if float64(head+tail) > bounds[q+1]-bounds[q]-0.2 {
				head, tail = 0, 0
			}
			l := plane.Line{
				Path: vecs(f.path.between(bounds[q], bounds[q+1])), Spacing: spacingNear,
				Within: strays, Smooth: smooth, Reach: reach, Head: head,
				Tail: tail, Height: b.heightOn(b.ground), Keep: b.cfg.Keep, Detail: b.cfg.Detail,
			}
			for _, st := range b.footStations(f, l, bounds[q], bounds[q+1]) {
				s, _ := f.path.foot(st.at)
				way := b.footCell(f, s)
				for i, strip := range f.f.Across.Strips {
					if !strip.Kind.Within() {
						continue
					}
					for _, o := range f.rows.strips[i] {
						b.put(st, row{off: o, kind: f.kind, cell: way, lift: kerb,
							turn: turnPavement, foot: f.fi + 1}, f.path, f.thing, s, 0.5)
					}
				}
				for side, sign := range [2]float64{-1, 1} {
					sd := b.sideOfFoot(f, sign, k, s)
					bs := beyond{}
					if fc, ok := f.faceAt(side, s); ok {
						bs = b.greenBeyond(fc)
					}
					for _, rw := range b.rowsBeyond(sd, bs, st.at, st.left) {
						if rw.owner == 0 && rw.square == 0 && rw.foot == 0 {
							rw.foot = f.fi + 1
						}
						b.put(st, rw, f.path, f.thing, s, 0.5)
					}
				}
			}
		}
		path := f.path.between(f.cuts[k], f.cuts[k+1])
		b.board.Masks = append(b.board.Masks, corridor(path, float64(reach)+margin))
	}
	for e := range 2 {
		b.footEnd(f, e)
	}
}

// footEnd lays what stands at a footway's end: across a line on what it meets, a pair of rows
// mirrored in it, the footway's and what it meets, over the footway's width and its verges';
// across a loose end, its verge
func (b *builder) footEnd(f *foot, e int) {
	end := f.f.Ends[e]
	if end.Meets == roads.OnEdge {
		return
	}
	at, out, left := f.ending(e)
	kerb := f.f.Across.Kerb
	h := math.Min(cutHalf, f.path.total/8)
	piece := 0
	if e == 1 {
		piece = f.pieces() - 1
	}
	along := 0.0
	if e == 1 {
		along = f.path.total
	}
	if end.Meets == roads.Loose {
		cell := b.footVerge(f, 1, piece)
		for _, rows := range f.rows.strips {
			for _, o := range rows {
				q := at.add(out.mul(h)).add(left.mul(float64(o)))
				p := b.point(q, Verge, kerb)
				p.Height += b.ground(at)
				b.add(cand{p: p, kind: Verge, cell: cell, thing: f.thing, apart: 0.5,
					turn: turnCap, test: Verge, foot: f.fi + 1})
			}
		}
		w := 0.0
		for _, st := range f.f.Across.Strips {
			if !st.Kind.Within() && st.Offset > 0 {
				w = float64(st.Width)
			}
		}
		b.closeAcross(at, out, left, h+math.Max(2*(w-h), bankLeast), f.rows,
			cand{thing: f.thing, foot: f.fi + 1})
		reach := float64(f.rows.reach()) + margin
		b.board.Masks = append(b.board.Masks, corridor([]xy{at, at.add(out.mul(reach))}, reach))
		return
	}
	offs := []float64{0}
	if in := float64(f.rows.half) - endIn; in > 0.25 {
		offs = append(offs, -in, in)
	}
	ways := len(offs)
	// what it meets stands past its verges' rows too, which its own stations lay
	for i, st := range f.f.Across.Strips {
		if !st.Kind.Within() {
			for _, o := range f.rows.strips[i] {
				offs = append(offs, float64(o))
			}
		}
	}
	way := b.footCell(f, along)
	var stations []float64
	for k, o := range offs {
		if k < ways {
			mine := at.sub(out.mul(h)).add(left.mul(o))
			p := b.point(mine, f.kind, kerb)
			p.Height += b.ground(mine)
			b.add(cand{p: p, kind: f.kind, cell: way, thing: f.thing, apart: 0.3,
				turn: turnLane, test: f.kind, foot: f.fi + 1, along: along, side: o})
		}
		there := at.add(out.mul(h)).add(left.mul(o))
		c, ok := b.endTarget(end, there)
		if !ok {
			continue
		}
		t := b.point(there, c.Kind, lift(c.Kind, kerb))
		t.Height += b.ground(there)
		b.add(cand{p: t, kind: c.Kind, cell: c, thing: f.thing, apart: 0.3, turn: turnLane,
			test: c.Kind, foot: f.fi + 1, target: true})
		if c.Stretch >= 0 {
			stations = b.stationAt(c.Stretch, there, stations)
		}
	}
}

// stationAt stands a road's rows across it at the place nearest at, where what meets it puts
// points of its strips, its own stations standing farther apart there than beside another road,
// and none within a metre of a place of those given already: its carriageway's rows alone would
// bend its kerb across from there. It gives those places with this one's.
func (b *builder) stationAt(si int, at xy, have []float64) []float64 {
	r := b.roads[si]
	if r == nil {
		return have
	}
	s, _ := r.path.foot(at)
	if s < 0 || s > r.path.total || r.spacing[r.pieceAt(s)] <= spacingNear ||
		slices.ContainsFunc(have, func(h float64) bool { return math.Abs(h-s) < 1 }) {
		return have
	}
	p, dir := r.path.frame(s)
	pt := b.point(p, Lane, 0)
	pt.Height += b.ground(p)
	b.station(r, station{at: p, left: dir.left(), p: pt, n: b.numbered()}, s, 0.3)
	return append(have, s)
}

// endTarget is the cell of what a footway's end meets at a place just past its end, by what
// the ground keeps there: a junction's middle, a road's carriageway or the pavement it keeps by
// its kerb, a pedestrian street's way, another footway's or a square; none where it is none of
// those
func (b *builder) endTarget(end roads.FootEnd, at xy) (Cell, bool) {
	if end.Meets == roads.OnSquare {
		return b.squareCell(end.Square, at)
	}
	for _, j := range b.juncs {
		if j != nil && j.in(at, 0) {
			return j.middle(at), true
		}
	}
	var best *road
	bs, boff, bd := 0.0, 0.0, math.Inf(1)
	b.others(at, -1, 30, func(o *road, off, along float64) {
		if along > 0 && along < o.path.total && math.Abs(off) < bd {
			best, bs, boff, bd = o, along, off, math.Abs(off)
		}
	})
	if best != nil {
		if i, ok := band(best, boff); ok {
			st := best.s.Across.Strips[i]
			kept := st.Kind != roads.Verge
			if st.Kind == roads.Pavement {
				k := roads.Kerb{Stretch: best.si, Left: boff > 0, Junction: -1, Corner: -1}
				if f, narrow := b.facingAt(k, bs+best.from); narrow && !f.Walk {
					kept = false
				}
			}
			if kept {
				return best.stripCell(i, bs), true
			}
		}
	}
	var on *foot
	fs, least := 0.0, math.Inf(1)
	b.footsNear(at, -1, 8, func(f *foot, off, along float64) {
		if along <= 0 || along >= f.path.total || math.Abs(off) >= float64(f.rows.half) {
			return
		}
		// the footway the end meets before any other holding the place, its own among them
		d := math.Abs(off)
		if end.Meets == roads.OnFootway && f.fi == end.Footway {
			d = -1
		}
		if d < least {
			on, fs, least = f, along, d
		}
	})
	if on != nil {
		return b.footCell(on, fs), true
	}
	if sq := b.squareAt(at); sq != nil {
		return b.squareCell(sq.q, at)
	}
	return Cell{}, false
}

// footStations are a footway's stations between two places along it: the plane's, and one
// wherever a kerb's rows across a green strip stand on it clear of those, so its way stands
// whole across there
func (b *builder) footStations(f *foot, l plane.Line, from, to float64) []station {
	sts := b.stationsOf(l)
	var at []float64
	for _, st := range sts {
		if !st.p.Drawn {
			s, _ := f.path.foot(st.at)
			at = append(at, s)
		}
	}
	for _, s := range f.across {
		if s <= from+cutHalf || s >= to-cutHalf {
			continue
		}
		clear := true
		for _, a := range at {
			clear = clear && math.Abs(a-s) > stationClear
		}
		if !clear {
			continue
		}
		p, dir := f.path.frame(s)
		pt := b.point(p, Footway, 0)
		pt.Height = b.ground(p)
		pt.Step = 0
		sts = append(sts, station{at: p, left: dir.left(), p: pt, n: b.numbered()})
		at = append(at, s)
	}
	return sts
}
