package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// kindOf is the kind of a strip's cell
func kindOf(k roads.StripKind) Kind {
	switch k {
	case roads.Lane:
		return Lane
	case roads.Pavement:
		return Pavement
	case roads.Pedestrian:
		return Pedestrian
	case roads.Track:
		return Track
	case roads.Walkway:
		return Footway
	case roads.Flight:
		return Steps
	case roads.Green:
		return Green
	}
	return Verge
}

func turnOf(k Kind) int {
	switch k {
	case Lane, Pedestrian, Track, Crossing:
		return turnLane
	case Pavement, Footway, Steps:
		return turnPavement
	}
	return turnVerge
}

// lift is how far over the ground a cell of a kind stands: what stands past a kerb, its height
func lift(k Kind, kerb float32) float32 {
	switch k {
	case Pavement, Verge, Island, Separator, Islet, Footway, Green, Steps:
		return kerb
	}
	return 0
}

// stepOf is the step a cell of a kind stands apart in height at: the carriageway's from what
// stands past its kerb, a crossing's way on through the land between roads with it
func stepOf(k Kind) uint32 {
	switch k {
	case Lane, Middle, Sector, Pedestrian, Track, Crossing:
		return 1
	}
	return 0
}

// heightOn is the ground's height a line's rows stand at, read on its path
func (b *builder) heightOn(ground func(xy) float32) func(geom.Vec) float32 {
	return func(at geom.Vec) float32 { return ground(xyOf(at)) }
}

// layRoad lays a stretch's strips piece by piece, each piece of each strip a cell: rows of
// points along it, a pair either side of every cut across and of every place where what stands
// beyond a kerb changes, the land beyond each kerb as it is there, its ends capped where it
// ends with nothing, its ground masked, and the road told plainly
func (b *builder) layRoad(r *road) {
	reach := r.rows.reach()
	for k := range r.pieces() {
		bounds := b.bounds(r, r.cuts[k], r.cuts[k+1])
		for q := 0; q+1 < len(bounds); q++ {
			head, tail := float32(2*cutHalf), float32(2*cutHalf)
			if k == 0 && q == 0 {
				head = float32(2 * r.half[0])
			}
			if k == r.pieces()-1 && q+2 == len(bounds) {
				tail = float32(2 * r.half[1])
			}
			if length := float32(bounds[q+1] - bounds[q]); head+tail > length-0.2 {
				head, tail = min(head, length/2), min(tail, length/2)
			}
			l := plane.Line{
				Path: vecs(r.path.between(bounds[q], bounds[q+1])), Spacing: float32(r.spacing[k]),
				Fine: b.fineOf(r, bounds[q], bounds[q+1]), Within: strays, Smooth: smooth,
				Reach: reach, Head: head,
				Tail: tail, Height: b.heightOn(b.ground), Keep: b.cfg.Keep, Detail: b.cfg.Detail,
			}
			for _, st := range b.stationsOf(l) {
				s, _ := r.path.foot(st.at)
				b.station(r, st, s, 0.5)
			}
		}
		path := r.path.between(r.cuts[k], r.cuts[k+1])
		b.board.Masks = append(b.board.Masks, corridor(path, float64(reach)+margin))
	}
	for e := range 2 {
		switch {
		case r.ends[e] == deadEnd:
			b.cap(r, e)
		case r.half[e] > 0 && (r.ends[e] == open || r.ends[e] == atJoint && r.joined[e] < 0):
			b.closeEnd(r, e, r.half[e])
		}
	}
	plain := plane.Line{
		Path: vecs(r.path.pts), Spacing: plainApart, Within: strays,
		Reach: 1.5 * r.rows.half, Height: b.heightOn(b.far), From: b.cfg.Plain,
	}
	if r.ends[0] == atJunction {
		plain.Head = plainLead
	}
	if r.ends[1] == atJunction {
		plain.Tail = plainLead
	}
	b.tellPlainly(r, plain, []float32{-r.rows.half / 2, r.rows.half / 2},
		[]float32{-1.5 * r.rows.half, 1.5 * r.rows.half})
}

// fineOf is how far apart the view's own stations stand along a road from one place of its
// path to another: fineBeside where its rows come within BesideReach of a line of the Config's
// Beside, whose points will stand nearer its edge than fineApart holds
func (b *builder) fineOf(r *road, from, to float64) float32 {
	if len(b.cfg.Beside) == 0 {
		return fineApart
	}
	reach := BesideReach + float64(r.rows.reach())
	for s := from; ; s += fineSampled {
		at, _ := r.path.frame(math.Min(s, to))
		if b.beside(at, reach) {
			return fineBeside
		}
		if s >= to {
			return fineApart
		}
	}
}

// station lays a road's rows across it at a station s along its path: its carriageway's, and
// beyond each kerb what stands there, each point standing apart from another thing's
func (b *builder) station(r *road, st station, s, apart float64) {
	for i, strip := range r.s.Across.Strips {
		if !strip.Kind.Within() {
			continue
		}
		cell := r.stripCell(i, s)
		for _, o := range r.rows.strips[i] {
			b.put(st, row{off: o, kind: cell.Kind, cell: cell, turn: turnOf(cell.Kind)}, r.path,
				r.si, s, apart)
		}
	}
	for _, sd := range [2]side{r.sideOfRoad(-1, s), r.sideOfRoad(1, s)} {
		kerb := roads.Kerb{Stretch: r.si, Left: sd.sign > 0, Junction: -1, Corner: -1}
		out := st.left.mul(sd.sign)
		bs := b.beyondAt(kerb, s+r.from, st.at.add(out.mul(sd.kerb)), out)
		sd.whole = !bs.narrow && b.goesOn(r, kerb, sd, s)
		for _, rw := range b.rowsBeyond(sd, bs, st.at, st.left) {
			b.put(st, rw, r.path, r.si, s, apart)
		}
	}
}

// goesOn reports whether a road's land beyond a kerb goes on unnarrowed for amidClear either
// way along its path from s, short of neither of its ends
func (b *builder) goesOn(r *road, kerb roads.Kerb, sd side, s float64) bool {
	for _, ds := range [2]float64{-amidClear, amidClear} {
		if s+ds < 0 || s+ds > r.path.total {
			return false
		}
		at, dir := r.path.frame(s + ds)
		out := dir.left().mul(sd.sign)
		if b.beyondAt(kerb, s+ds+r.from, at.add(out.mul(sd.kerb)), out).narrow {
			return false
		}
	}
	return true
}

// row is a row of points laid along a path: its offset, what it is and when it is laid; a
// row of another thing's than the line's names its road (1 the first) or, below zero, its
// junction (-1 the first), a square's its square (1 the first), a footway's its footway (1 the
// first)
type row struct {
	off    float32
	kind   Kind
	cell   Cell
	lift   float32
	turn   int
	drawn  bool
	owner  int
	square int
	foot   int
	park   int
	// at is where the row's point stands instead of its offset across the station, where set
	at *xy
	// slope marks a bank's foot: of the picture's alone, yet folding over no bend; amid marks
	// the row amid a bank's slope, toe the offset of the foot it runs to
	slope bool
	amid  bool
	toe   float32
}

// along notes the points of rows laid along one path at its stations, worked out once
func (b *builder) along(l plane.Line, rows []row, thing int, apart float64) {
	l.Offsets = l.Offsets[:0]
	for _, r := range rows {
		l.Offsets = append(l.Offsets, r.off)
	}
	for i, p := range pointsOf(l) {
		r := rows[i%len(rows)]
		p.Height += r.lift
		p.Drawn = p.Drawn || r.drawn
		p.Step = stepOf(r.kind)
		c, k := r.cell, r.kind
		if k == Middle {
			c = b.juncs[-1-thing].middle(xyOf(p.At))
			k = c.Kind
		}
		b.add(cand{p: p, kind: k, cell: c, thing: thing, apart: apart, turn: r.turn,
			test: r.kind})
	}
}

// plain notes the points of a road told plainly
func (b *builder) plain(l plane.Line, k Kind) {
	for _, p := range pointsOf(l) {
		p.Drawn = true
		b.add(cand{p: p, kind: k, plain: true})
	}
}

// ending is a road's end: its place, the way out of the road there and its line's left
func (r *road) ending(e int) (at, out, left xy) {
	if e == 0 {
		at, dir := r.path.frame(0)
		return at, dir.mul(-1), dir.left()
	}
	at, dir := r.path.frame(r.path.total)
	return at, dir, dir.left()
}

// cap closes a road that ends with nothing: across its end stand points of its left verge,
// as far past it as its last points stand short of it
func (b *builder) cap(r *road, e int) {
	at, out, left := r.ending(e)
	piece := 0
	if e == 1 {
		piece = r.pieces() - 1
	}
	strip := -1
	for i, s := range r.s.Across.Strips {
		if s.Kind == roads.Verge && s.Offset > 0 {
			strip = i
		}
	}
	if strip < 0 {
		return
	}
	cell := Cell{Kind: Verge, Stretch: r.si, Strip: strip, Junction: -1, Piece: piece}
	// the verge turns across the end as wide as it runs along the road
	w := float64(r.s.Across.Strips[strip].Width)
	b.closeEnd(r, e, r.half[e]+math.Max(2*(w-r.half[e]), bankLeast))
	h := b.ground(at)
	for _, rows := range r.rows.strips {
		for _, o := range rows {
			p := b.point(at.add(out.mul(r.half[e])).add(left.mul(float64(o))), Verge,
				r.s.Across.Kerb)
			p.Height += h
			b.add(cand{p: p, kind: Verge, cell: cell, thing: r.si, apart: 0.5, turn: turnCap,
				test: Verge})
		}
	}
	reach := float64(r.rows.reach()) + margin
	b.board.Masks = append(b.board.Masks, corridor([]xy{at, at.add(out.mul(reach))}, reach))
}

// closeEnd closes a road's end in the picture where nothing it meets is laid past it: a row of
// its bank across the end so far past it, at each of its rows and its banks, else what stands
// at the end would reach on to the ground's own points
func (b *builder) closeEnd(r *road, e int, past float64) {
	at, out, left := r.ending(e)
	b.closeAcross(at, out, left, past, r.rows, cand{thing: r.si})
}

// closeAcross lays a row of the bank across an end at a place, so far out past it, at each
// row of its cross-section and its banks, of a thing and the footway it is
func (b *builder) closeAcross(at, out, left xy, past float64, rows across, of cand) {
	h := b.ground(at)
	offs := []float32{rows.banks[0], rows.banks[1]}
	for _, rs := range rows.strips {
		offs = append(offs, rs...)
	}
	for _, o := range offs {
		p := b.point(at.add(out.mul(past)).add(left.mul(float64(o))), Bank, 0)
		p.Height += h
		p.Drawn = true
		b.add(cand{p: p, kind: Bank, thing: of.thing, apart: 0.5, turn: turnBank, test: Bank,
			foot: of.foot})
	}
}

// layJoints holds the line two roads of two cross-sections meet on end to end: every row of
// either has a point across the line on the other's side, in the strip it lies in there, so
// every strip's cell ends on that line
func (b *builder) layJoints() {
	for pi := range b.net.Places {
		p := &b.net.Places[pi]
		if p.Kind != roads.Joint || p.Level != 0 || len(p.Ends) != 2 {
			continue
		}
		ra, rb := b.roads[p.Ends[0].Stretch], b.roads[p.Ends[1].Stretch]
		if ra == nil || rb == nil || ra == rb || same(ra.s.Across, rb.s.Across) {
			continue
		}
		ea, eb := sideAt(p.Ends[0]), sideAt(p.Ends[1])
		pa, oa, _ := ra.ending(ea)
		pb, ob, _ := rb.ending(eb)
		// from the first road into the second, and the cut's left
		t := oa.sub(ob).unit()
		if t.len() < 0.5 {
			continue
		}
		mid, n := pa.add(pb).mul(0.5), t.left()
		// a road's left is the cut's where it runs the cut's way
		flip := func(r *road, e int) float64 {
			if (e == 1) == (r == ra) {
				return 1
			}
			return -1
		}
		fa, fb := flip(ra, ea), flip(rb, eb)
		// every row of either across the line, or a place either side of it where it lies on
		// an edge between two strips of the other
		var us []float64
		rows := func(r *road, f float64, o *road, of float64) {
			for _, rs := range r.rows.strips {
				for _, row := range rs {
					u := f * float64(row)
					if e, ok := edgeNear(o, of*u, cutBeside+0.15); ok {
						us = append(us, of*(e-cutBeside), of*(e+cutBeside))
					} else {
						us = append(us, u)
					}
				}
			}
		}
		rows(ra, fa, rb, fb)
		rows(rb, fb, ra, fa)
		slices.Sort(us)
		us = slices.CompactFunc(us, func(a, b float64) bool { return math.Abs(b-a) < 0.3 })
		side := func(r *road, e int, f, u, along float64) {
			own := f * u
			i, ok := band(r, own)
			if !ok {
				return
			}
			for _, o := range r.rows.strips[i] {
				if math.Abs(float64(o)-own) < 0.05 {
					return
				}
			}
			end := 0.0
			if e == 1 {
				end = r.path.total
			}
			cell := r.stripCell(i, end)
			kind := cell.Kind
			at := mid.add(t.mul(along)).add(n.mul(u))
			pt := b.point(at, kind, lift(kind, r.s.Across.Kerb))
			pt.Height += b.ground(mid)
			b.add(cand{p: pt, kind: kind, thing: r.si, apart: 0.3, turn: turnJoint,
				test: kindOf(r.s.Across.Strips[i].Kind), cell: cell})
		}
		for _, u := range us {
			side(ra, ea, fa, u, -ra.half[ea])
			side(rb, eb, fb, u, rb.half[eb])
		}
	}
}

func sideAt(e roads.End) int {
	if e.First {
		return 0
	}
	return 1
}

// band is the strip of a road an offset from its line lies in, none where it lies on an edge
// between two or past them all
func band(r *road, off float64) (int, bool) {
	for i, s := range r.s.Across.Strips {
		lo, hi := float64(s.Offset-s.Width/2), float64(s.Offset+s.Width/2)
		if off > lo+0.05 && off < hi-0.05 {
			return i, true
		}
	}
	return 0, false
}

// edgeNear is the edge between two of a road's strips an offset lies within near of
func edgeNear(r *road, off, near float64) (float64, bool) {
	ss := r.s.Across.Strips
	for i := range ss {
		for j := range ss {
			e := float64(ss[i].Offset + ss[i].Width/2)
			if math.Abs(float64(ss[j].Offset-ss[j].Width/2)-e) < 1e-3 && math.Abs(off-e) < near {
				return e, true
			}
		}
	}
	return 0, false
}

func same(a, b roads.Across) bool {
	if a.Kerb != b.Kerb || len(a.Strips) != len(b.Strips) {
		return false
	}
	for i := range a.Strips {
		if a.Strips[i] != b.Strips[i] {
			return false
		}
	}
	return true
}
