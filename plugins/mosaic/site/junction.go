package site

import (
	"math"

	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// middle is the cell of a junction's carriageway a place lies in: its middle, or the sector
// of its ring
func (j *junc) middle(at xy) Cell {
	if j.j.Ring != nil && !j.stopgap {
		return Cell{Kind: Sector, Stretch: -1, Strip: -1, Junction: j.ji,
			Piece: j.j.Ring.Sector(at.vec())}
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
	mid := func(at xy, apart float64, turn int) {
		p := b.point(at, Middle, 0)
		p.Height += b.ground(at)
		c := j.middle(at)
		b.add(cand{p: p, kind: c.Kind, cell: c, thing: thing, apart: apart, turn: turn,
			test: Middle})
	}
	if !j.stopgap {
		for _, c := range j.j.Corners {
			b.corner(j, c)
		}
	}
	for _, a := range j.j.Arms {
		r := b.roads[a.End.Stretch]
		if r == nil {
			continue
		}
		e := sideAt(a.End)
		at, out, left := r.ending(e)
		for i, s := range r.s.Across.Strips {
			if s.Kind != roads.Lane {
				continue
			}
			for _, o := range r.rows.strips[i] {
				mid(at.add(out.mul(r.half[e])).add(left.mul(float64(o))), 0.3, turnMiddle)
			}
		}
	}
	for n, is := range j.islands {
		b.island(j, n, is, mid)
	}
	if ring := j.j.Ring; ring != nil && !j.stopgap {
		b.cutRing(j, mid)
	}
	b.fill(j, mid)
	b.board.Masks = append(b.board.Masks, vecs(j.outline))
	b.plainJunction(j)
}

// corner lays the rows along a junction's kerb from an arm's end to the next's: the middle's
// row inside it as far as the arm's outer lane stands from it, and outside the rows of the
// pavement and the verge of the arm whose side it is, the From's unless only the To's has a
// pavement there
func (b *builder) corner(j *junc, c roads.Corner) {
	path := xys(c.Path)
	l := lineOf(path)
	if len(l.pts) < 2 {
		return
	}
	from, to := j.j.Arms[c.From], j.j.Arms[c.To]
	rf, rt := b.roads[from.End.Stretch], b.roads[to.End.Stretch]
	// the corner lies on the left of From as it leaves the junction and on To's right
	sf, st := -1.0, 1.0
	if from.End.First {
		sf = 1
	}
	if to.End.First {
		st = -1
	}
	owner, side, end := rf, sf, from.End
	if (rf == nil || rf.walk[sideOf(sf)] == 0) && rt != nil && rt.walk[sideOf(st)] > 0 {
		owner, side, end = rt, st, to.End
	}
	if owner == nil {
		owner, side, end = rt, st, to.End
	}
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
	half := float64(owner.rows.half)
	inner := half
	for i, s := range owner.s.Across.Strips {
		for _, o := range owner.rows.strips[i] {
			if s.Kind == roads.Lane {
				inner = math.Min(inner, half-side*float64(o))
			}
		}
	}
	piece := 0
	if !end.First {
		piece = owner.pieces() - 1
	}
	rows := []row{{off: float32(inner), kind: Middle, turn: turnMiddle}}
	for i, s := range owner.s.Across.Strips {
		for _, o := range owner.rows.strips[i] {
			d := side * float64(o)
			if s.Kind == roads.Lane || d <= 0 {
				continue
			}
			kind := kindOf(s.Kind)
			turn := turnCornerPavement
			if kind == Verge {
				turn = turnCornerVerge
			}
			rows = append(rows, row{off: float32(-(d - half)), kind: kind, turn: turn,
				lift: lift(kind, owner.s.Across.Kerb),
				cell: Cell{Kind: kind, Stretch: owner.si, Strip: i, Junction: -1, Piece: piece}})
		}
	}
	bank := math.Abs(float64(owner.rows.banks[sideOf(side)])) - half
	rows = append(rows, row{off: float32(-bank), kind: Bank, turn: turnBank, drawn: true})
	line.Reach = float32(bank)
	b.along(line, rows, thing, 0.5)
	b.board.Masks = append(b.board.Masks, corridor(l.pts, bank+margin))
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
	}
	lo, hi := box(is, 0)
	for x := math.Floor(lo.x/fillStep) * fillStep; x <= hi.x; x += fillStep {
		for y := math.Floor(lo.y/fillStep) * fillStep; y <= hi.y; y += fillStep {
			p := xy{x + 0.37, y + 0.61}
			if inside(is, p) && edgeDist(is, p) >= guard {
				put(p, 2.2)
			}
		}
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
		for x := t0 + 1.75; x < t-1.75; x += cornerApart {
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
	for x := math.Floor(j.lo.x/fillStep) * fillStep; x <= j.hi.x; x += fillStep {
	next:
		for y := math.Floor(j.lo.y/fillStep) * fillStep; y <= j.hi.y; y += fillStep {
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
	for x := math.Floor(j.lo.x/plainFill) * plainFill; x <= j.hi.x; x += plainFill {
		for y := math.Floor(j.lo.y/plainFill) * plainFill; y <= j.hi.y; y += plainFill {
			p := xy{x + 0.37, y + 0.61}
			if !inside(j.outline, p) || edgeDist(j.outline, p) < float64(half) {
				continue
			}
			pt := plane.Point{At: p.vec(), Height: b.far(p), From: b.cfg.Plain,
				Keep: float32(math.Inf(1)), Drawn: true}
			b.add(cand{p: pt, kind: Middle, plain: true})
		}
	}
}
