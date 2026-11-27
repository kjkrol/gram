package site

import (
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// The rules of the crossings on the board, lengths in metres.
const (
	// the lines a crossing goes on along past its kerb, through a green strip to a footway or
	// through the land between roads to the kerb across, are held by pairs of rows this far
	// apart along them, none nearer either end than passageClear
	passageStep  = 1.2
	passageClear = 0.6
	// a crossing that leaves less of its road than this laid is none; one this near an end of
	// it reaches the end
	crossLeast = 0.5
	crossSnap  = 0.01
)

// crossAt is a crossing of the network on a road laid: its number in the network and where along
// the road's path it begins and ends
type crossAt struct {
	ci       int
	from, to float64
}

// passage is where a crossing goes on past its kerb: a link through a green strip to the footway
// beyond, the footway's own cell, or a refuge through the land between roads to the kerb across,
// the crossing's; its outline, the kerb it leaves and where along it, the cell it is, and the
// land it takes in: a reach's green strip, or a land's cells between roads
type passage struct {
	poly     []xy
	lo, hi   xy
	r        *road
	sign     float64
	from, to float64
	link     bool
	cell     Cell
	ri, li   int
}

// planCrossings notes the network's crossings on the roads laid, a cut every 400 m falling within
// one moved to its nearer end
func (b *builder) planCrossings() {
	for ci, c := range b.net.Crossings {
		r := b.roads[c.Stretch]
		if r == nil {
			continue
		}
		from := math.Max(0, float64(c.From)-r.from)
		to := math.Min(r.path.total, float64(c.To)-r.from)
		if to-from < crossLeast {
			continue
		}
		// a crossing the network stands at a stretch's end reaches the road's, however its
		// float32 places round
		if from < crossSnap {
			from = 0
		}
		if r.path.total-to < crossSnap {
			to = r.path.total
		}
		r.crossings = append(r.crossings, crossAt{ci: ci, from: from, to: to})
		for k := 1; k+1 < len(r.cuts); k++ {
			if cut := r.cuts[k]; cut > from && cut < to {
				r.cuts[k] = from
				if to-cut < cut-from {
					r.cuts[k] = to
				}
			}
		}
	}
}

// crossCell is a crossing's cell: one across its stretch's whole carriageway, of the stretch so
// a board taken a block at a time keeps its number
func crossCell(si, ci int) Cell {
	return Cell{Kind: Crossing, Stretch: si, Strip: -1, Junction: -1, Piece: ci}
}

// stripCell is the cell of a road's strip at a place s along its path: a carriageway's lane
// within a crossing the crossing's, else its piece between the cuts and the crossings; a strip
// beyond a kerb its piece between the cuts
func (r *road) stripCell(i int, s float64) Cell {
	st := r.s.Across.Strips[i]
	k := kindOf(st.Kind)
	s = math.Max(0, math.Min(r.path.total, s))
	piece := r.pieceAt(s)
	if k == Lane || k == Track {
		passed := 0
		for _, c := range r.crossings {
			if s >= c.from && s <= c.to {
				return crossCell(r.si, c.ci)
			}
			if s > c.to {
				passed++
			}
		}
		piece += passed
	}
	return Cell{Kind: k, Stretch: r.si, Strip: i, Junction: -1, Piece: piece}
}

// A crossing's kerbs are dropped: the pavement stands at the carriageway's height across the
// crossing and the pair of rows either side of it, rising to its kerb along the pavement at
// one in dropSlope.
const dropSlope = 10.0

// dropsKerb tells the kinds whose kerb a crossing drops: a pavement's and a footway's
func dropsKerb(k Kind) bool { return k == Pavement || k == Footway }

// dropped is how much of its kerb a pavement's or a footway's point at a place keeps, none on
// a crossing's way across it and all past its ramps, and the height of the carriageway it comes
// down to there
func (b *builder) dropped(at xy) (keep, base float64) {
	keep = 1.0
	b.others(at, -1, 30, func(o *road, off, along float64) {
		if len(o.crossings) == 0 || math.Abs(off) > o.paved(off)+cutHalf {
			return
		}
		ramp := dropSlope * float64(o.s.Across.Kerb)
		for _, c := range o.crossings {
			d := math.Max(c.from-cutHalf-along, along-c.to-cutHalf)
			if ramp > 0 && d < ramp && math.Max(0, d)/ramp < keep {
				keep = math.Max(0, d) / ramp
				base = float64(b.ground(o.path.point(along)))
			}
		}
	})
	return keep, base
}

// lowered is a pavement's or a footway's point's height at a place over its own height there,
// its kerb dropped by a crossing: from the carriageway's height on the crossing's way up its
// ramp
func (b *builder) lowered(at xy, own, lift float64) float64 {
	keep, base := b.dropped(at)
	if keep >= 1 {
		return own + lift
	}
	return own + (1-keep)*(base-own) + keep*lift
}

// bounds are the places a piece of a road from from to to is cut across at: where what stands
// beyond a kerb changes, and every crossing's two ends, a change nearer a crossing's end than
// changeLeast none
func (b *builder) bounds(r *road, from, to float64) []float64 {
	var ends []float64
	for _, c := range r.crossings {
		for _, e := range [2]float64{c.from, c.to} {
			if e > from+cutHalf && e < to-cutHalf {
				ends = append(ends, e)
			}
		}
	}
	out := []float64{from}
	for _, s := range b.changes(r, from, to) {
		if !slices.ContainsFunc(ends, func(e float64) bool { return math.Abs(e-s) < changeLeast }) {
			out = append(out, s)
		}
	}
	out = append(out, ends...)
	slices.Sort(out)
	return append(out, to)
}

// planPassages notes where the crossings go on past their kerbs, as the network tells each side: a
// link through the green strip to the footway, the green strip cut there; a refuge through the
// land between roads, its cells cut there, laid by the first of two crossings facing each other
// across it
func (b *builder) planPassages() {
	b.linkBreaks = map[int][]float64{}
	b.refugeBreaks = map[int][]float64{}
	for _, r := range b.roads {
		if r == nil {
			continue
		}
		for _, c := range r.crossings {
			cr := b.net.Crossings[c.ci]
			for k, side := range cr.Sides {
				switch side {
				case roads.ToLink:
				case roads.ToRefuge:
					if o := cr.Across[k]; o >= 0 && o < c.ci && b.facesBack(o, c.ci) {
						continue
					}
				default:
					continue
				}
				if pa := b.passageOf(r, c, k, side); pa != nil {
					b.passages = append(b.passages, pa)
				}
			}
		}
	}
	b.passageSegs = map[[2]int][]*passage{}
	for _, pa := range b.passages {
		lo, hi := cellAt(pa.lo), cellAt(pa.hi)
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				b.passageSegs[[2]int{x, y}] = append(b.passageSegs[[2]int{x, y}], pa)
			}
		}
	}
}

// facesBack reports whether a crossing has a refuge facing another crossing
func (b *builder) facesBack(o, ci int) bool {
	c := b.net.Crossings[o]
	for k, s := range c.Sides {
		if s == roads.ToRefuge && c.Across[k] == ci {
			return true
		}
	}
	return false
}

// passageOf is where a crossing goes on past its kerb on a side, the right's 0: from the kerb along
// the crossing's two ends straight out over the land as far as what lies across, the land there
// telling how far; none where the land tells no width
func (b *builder) passageOf(r *road, c crossAt, k int, side roads.CrossSide) *passage {
	sign := float64(2*k - 1)
	kerb := roads.Kerb{Stretch: r.si, Left: k == 1, Junction: -1, Corner: -1}
	half := float64(r.rows.half)
	mid := (c.from + c.to) / 2
	wide := func(s float64) (float64, int, bool) {
		f, ri, ok := b.reachAt(kerb, s+r.from)
		if !ok || side == roads.ToLink && f.Footway < 0 || side == roads.ToRefuge &&
			(f.Footway >= 0 || f.Square >= 0) || f.Width <= 2*passageClear {
			return 0, -1, false
		}
		return float64(f.Width), ri, true
	}
	wm, ri, ok := wide(mid)
	if !ok {
		return nil
	}
	pa := &passage{r: r, sign: sign, from: c.from, to: c.to, link: side == roads.ToLink, ri: ri,
		li: b.net.Land(kerb)}
	var near, far []xy
	for _, s := range [2]float64{c.from, c.to} {
		w, _, ok := wide(s)
		if !ok {
			w = wm
		}
		at, dir := r.path.frame(s)
		out := dir.left().mul(sign)
		kp := at.add(out.mul(half))
		near, far = append(near, kp), append(far, kp.add(out.mul(w)))
	}
	pa.poly = []xy{near[0], near[1], far[1], far[0]}
	pa.lo, pa.hi = box(pa.poly, 0)
	if pa.link {
		ft := b.foots[b.net.Crossings[c.ci].Footway[k]]
		if ft == nil {
			return nil
		}
		s, _ := ft.path.foot(far[0].add(far[1]).mul(0.5))
		pa.cell = b.footCell(ft, s)
		b.linkBreaks[ri] = append(b.linkBreaks[ri], mid+r.from)
		return pa
	}
	if pa.li < 0 {
		return nil
	}
	pa.li = b.lands[pa.li].as
	sp := b.spineOf(pa.li)
	if sp == nil {
		return nil
	}
	pa.cell = crossCell(r.si, c.ci)
	t, _ := sp.foot(centroidOf(pa.poly))
	b.refugeBreaks[pa.li] = append(b.refugeBreaks[pa.li], t)
	slices.Sort(b.refugeBreaks[pa.li])
	return pa
}

// passageAt is the passage a place lies in that takes in the land of a kind, nil for none
func (b *builder) passageAt(p xy, k Kind) *passage {
	if len(b.passages) == 0 {
		return nil
	}
	for _, pa := range b.passageSegs[cellAt(p)] {
		if p.x < pa.lo.x || p.y < pa.lo.y || p.x > pa.hi.x || p.y > pa.hi.y ||
			!inside(pa.poly, p) {
			continue
		}
		if pa.link && k == Green || !pa.link && (k == Separator || k == Islet) {
			return pa
		}
	}
	return nil
}

// layPassages holds each passage's two lines out from its kerb by pairs of rows mirrored in
// them, the passage's inside, the land's outside; a line on its road's end line has the
// junction's corner beyond it, whose rows hold it
func (b *builder) layPassages() {
	for _, pa := range b.passages {
		r := pa.r
		kerb := roads.Kerb{Stretch: r.si, Left: pa.sign > 0, Junction: -1, Corner: -1}
		h := math.Min(cutHalf, (pa.to-pa.from)/4)
		for e, s := range [2]float64{pa.from, pa.to} {
			if s <= 0 || s >= r.path.total {
				continue
			}
			near, far := pa.poly[e], pa.poly[3-e]
			length := far.sub(near).len()
			way := far.sub(near).unit()
			// into the passage along its kerb
			in := pa.poly[1-e].sub(near).unit()
			outside := s - h
			if e == 1 {
				outside = s + h
			}
			steps := max(1, int(math.Round((length-2*passageClear)/passageStep)))
			for q := 0; q <= steps; q++ {
				d := passageClear + (length-2*passageClear)*float64(q)/float64(steps)
				if length < 2*passageClear {
					d = length / 2
				}
				at := near.add(way.mul(d))
				inner, outer := at.add(in.mul(h)), at.sub(in.mul(h))
				land := b.passageLand(pa, kerb, outside, outer)
				b.passagePoint(pa, inner, pa.cell, land.Kind, s)
				b.passagePoint(pa, outer, land, land.Kind, outside)
			}
		}
	}
}

// passageLand is the land's cell a passage's line has outside it at a place, s along its
// kerb's road
func (b *builder) passageLand(pa *passage, kerb roads.Kerb, s float64, at xy) Cell {
	r := pa.r
	if pa.link {
		ri := pa.ri
		if _, i, ok := b.reachAt(kerb, s+r.from); ok {
			ri = i
		}
		return b.greenCell(ri, s+r.from)
	}
	k := Separator
	if b.lands[pa.li].islet {
		k = Islet
	}
	return b.landCell(k, pa.li, at)
}

// passagePoint notes a point of a passage's line, of the passage or of the land it takes in: a
// point of the road's whose kerb it leaves, s along its path
func (b *builder) passagePoint(pa *passage, at xy, cell Cell, test Kind, s float64) {
	p := b.point(at, cell.Kind, lift(cell.Kind, pa.r.s.Across.Kerb))
	p.Height += b.ground(at)
	b.add(cand{p: p, kind: cell.Kind, cell: cell, thing: pa.r.si, apart: 0.3, turn: turnPassage,
		test: test, along: s, side: pa.sign})
}
