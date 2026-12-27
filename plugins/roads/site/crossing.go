package site

import (
	"math"
	"slices"

	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// The rules of the crossings, from the mosaic's proof, lengths in metres.
const (
	// a crossing node this near a road's line stands on it, and one this near a crossing way's
	// mark is that crossing
	nodeOnRoad = 0.5
	nodeNear   = 6.0
	// a mark stands on a stretch whose carriageway passes within so much of it, the two running
	// within acos(markCos) of each other; one on a junction's inner road on the end line of its
	// road within markInner, running within acos(innerCos) of it
	markBy    = 2.0
	markInner = 30.0
	// a crossing so near past an arm's end line stands at the line
	markMouth = 8.0
	// a stretch shorter than so many crossings' widths is a crossing whole
	wholeWidths = 1.5
	// two crossings of a stretch nearer each other than this are one; one nearer a stretch's end
	// than crossEnd reaches it
	crossApart = 2.0
	crossEnd   = 1.5
	// a crossing's width tag is believed between these
	crossNarrowest = 1.5
	crossWidest    = 12.0
	// the most cells a crossing may cost a board, the user's word
	crossMost = 2
)

// the cosines of the angles within which a crossing's mark runs along a stretch's line
var markCos, innerCos = 0.7, 0.8

// Placed is how a crossing the map draws came to stand where it is laid.
type Placed uint8

// The placings: across a stretch where the map draws it, at an arm's end line it lies near,
// over the whole of a stretch too short to stand it and road either side, and at the end line
// of its road nearest it where the map draws it on a junction's inner road.
const (
	Midway Placed = iota
	AtEnd
	Whole
	FromInner
)

func (p Placed) String() string {
	return [...]string{"midway", "at an end line", "the stretch whole",
		"from a junction's inner road"}[p]
}

// CrossSide is what a pedestrian finds past a crossing's kerb.
type CrossSide uint8

// The sides: nothing to walk on, the road's pavement by the kerb, a link through a green strip
// to the footway beyond, a refuge within the separator to the kerb across, a square's edge, or
// the carriageway across with no land between.
const (
	ToNothing CrossSide = iota
	ToPavement
	ToLink
	ToRefuge
	ToSquare
	ToRoad
)

func (s CrossSide) String() string {
	return [...]string{"nothing", "a pavement", "a link", "a refuge", "a square",
		"a carriageway"}[s]
}

// Crossing is a pedestrian crossing across a stretch of the ground: its lanes between two lines
// across the road, From and To along its laid path, shared by traffic and pedestrians.
type Crossing struct {
	Stretch  int
	From, To float32
	// Placed is how its first mark came to stand; Marks counts the marks it lays, those the map
	// draws nearer each other than crossApart being one crossing.
	Placed Placed
	Marks  int
	// Sides is what each side meets past its kerb, the right's first as the world lies; Footway
	// is a link's footway and Across a refuge's or the carriageway's crossing across, -1 none.
	Sides   [2]CrossSide
	Footway [2]int
	Across  [2]int
}

// Crossed is what the network made of the map's crossings.
type Crossed struct {
	// Ways counts the map's crossing ways on the ground, Nodes its crossing nodes; Marks the
	// places a way crosses a carriageway's line at and the nodes on one no way's mark lies near.
	Ways  int
	Nodes int
	Marks int
	// Placed counts the marks laid by how, Merged those laid as one crossing with another and
	// Refused those laid none by why; Idle the crossings meeting nothing to walk on past one of
	// their kerbs and past both, and Dear those costing a board more than two cells, laid none.
	Placed  map[Placed]int
	Merged  int
	Refused map[string]int
	Idle    [2]int
	Dear    int
}

// Why a crossing's mark is laid as none.
const (
	whyRing  = "on a roundabout's ring"
	whyLevel = "on a bridge or in a tunnel"
	whyInner = "on a junction's inner road, no end line of its road near"
	whyNone  = "no stretch of the ground there"
)

// mark is a place the map draws a crossing on a carriageway's line: the road's way there and
// how wide the crossing is
type mark struct {
	at, way xy
	wide    float64
}

// laysCrossings reports whether a level lays its crossings: its table has a section for them
func (t Table) laysCrossings() bool {
	_, ok := t.Sections[crossing]
	return ok
}

// crossWidth is how wide along the road a crossing of the tags is
func (t Table) crossWidth(tags map[string]string) float64 {
	s := t.Sections[crossing]
	w := float64(max(1, s.Lanes)) * float64(s.Lane)
	if v, ok := metres(tags["width"]); ok && v >= crossNarrowest && v <= crossWidest {
		w = float64(v)
	}
	return math.Max(w, crossNarrowest)
}

// marks are the places the level's crossings stand on its carriageways' lines: where a crossing
// way crosses one, and a crossing node on one with no way's mark within nodeNear
func (n *Network) marks(features []mapfile.Feature, t Table) []mark {
	type seg struct {
		a, b xy
		ring bool
	}
	ix := map[[2]int][]seg{}
	key := func(p xy) [2]int {
		return [2]int{int(math.Floor(p.x / footCell)), int(math.Floor(p.y / footCell))}
	}
	roads, _ := (&mapfile.File{Features: features}).Network()
	for _, r := range roads {
		if r.Highway == pedestrian || under(r.Tags) || len(r.Path) < 2 {
			continue
		}
		ring := r.Tags["junction"] == "roundabout" || r.Tags["junction"] == "circular"
		pts := xys(r.Path)
		for k := 1; k < len(pts); k++ {
			s := seg{pts[k-1], pts[k], ring}
			lo := key(xy{math.Min(s.a.x, s.b.x), math.Min(s.a.y, s.b.y)})
			hi := key(xy{math.Max(s.a.x, s.b.x), math.Max(s.a.y, s.b.y)})
			for x := lo[0]; x <= hi[0]; x++ {
				for y := lo[1]; y <= hi[1]; y++ {
					ix[[2]int{x, y}] = append(ix[[2]int{x, y}], s)
				}
			}
		}
	}
	near := func(p xy, reach float64, fn func(s seg)) {
		lo, hi := key(p.sub(xy{reach, reach})), key(p.add(xy{reach, reach}))
		var seen []seg
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for _, s := range ix[[2]int{x, y}] {
					if !slices.Contains(seen, s) {
						seen = append(seen, s)
						fn(s)
					}
				}
			}
		}
	}
	var out []mark
	ring := 0
	for _, f := range features {
		if f.Kind() != mapfile.Crossing || f.Shape != mapfile.Line || len(f.Path) < 2 {
			continue
		}
		n.Crossed.Ways++
		pts := xys(f.Path)
		w := t.crossWidth(f.Tags)
		// a way through a road's own point meets both its pieces there: one mark
		var at []xy
		for k := 1; k < len(pts); k++ {
			a, b := pts[k-1], pts[k]
			mid := a.add(b).mul(0.5)
			near(mid, b.sub(a).len()/2+1, func(s seg) {
				tt, _, ok := hits2(a, b, s.a, s.b)
				if !ok {
					return
				}
				p := a.add(b.sub(a).mul(tt))
				if slices.ContainsFunc(at, func(q xy) bool { return q.sub(p).len() < 1 }) {
					return
				}
				at = append(at, p)
				if s.ring {
					ring++
					return
				}
				out = append(out, mark{at: p, way: s.b.sub(s.a).unit(), wide: w})
			})
		}
	}
	ways := len(out)
	for _, f := range features {
		if f.Kind() != mapfile.Crossing || f.Shape != mapfile.Point {
			continue
		}
		n.Crossed.Nodes++
		p := xyOf(f.Path[0])
		var on *seg
		best := nodeOnRoad
		near(p, nodeOnRoad, func(s seg) {
			if d := dist(p, s.a, s.b); d <= best {
				best, on = d, &s
			}
		})
		if on == nil || slices.ContainsFunc(out[:ways], func(m mark) bool {
			return m.at.sub(p).len() < nodeNear
		}) {
			continue
		}
		if on.ring {
			ring++
			continue
		}
		out = append(out, mark{at: p, way: on.b.sub(on.a).unit(), wide: t.crossWidth(f.Tags)})
	}
	n.Crossed.Marks = len(out) + ring
	if ring > 0 {
		n.Crossed.Refused[whyRing] += ring
	}
	return out
}

// hits2 is where the segment a–b crosses c–d, how far along each, their ends counted
func hits2(a, b, c, d xy) (t, u float64, ok bool) {
	ab, cd := b.sub(a), d.sub(c)
	den := ab.cross(cd)
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	t, u = c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
	return t, u, t >= 0 && t <= 1 && u >= 0 && u <= 1
}

// span is a crossing being placed on a stretch: where along its laid path, and by how
type span struct {
	si       int
	from, to float64
	placed   Placed
}

// walkCrossings lays the map's crossings across the ground's stretches: one the map draws across
// a stretch stands there, one near an arm's end line at the line, one on a junction's inner road
// at the end line of its road nearest it, a stretch too short for one and road either side is a
// crossing whole; crossings of a stretch nearer each other than crossApart are one. Each side of
// each is told what it meets past its kerb; one meeting nothing walkable on a side is none, and
// so is one costing a board more than two cells.
func (n *Network) walkCrossings(features []mapfile.Feature, t Table) {
	n.Crossed = Crossed{Placed: map[Placed]int{}, Refused: map[string]int{}}
	marks := n.marks(features, t)
	g := n.groundOf()
	var all *lineIndex
	var spans []span
	for _, m := range marks {
		if sp, ok := n.stand(g, m); ok {
			spans = append(spans, sp)
			n.Crossed.Placed[sp.placed]++
			continue
		}
		if all == nil {
			all = n.allLines()
		}
		n.Crossed.Refused[n.whyNot(all, m)]++
	}
	slices.SortStableFunc(spans, func(a, b span) int {
		switch {
		case a.si != b.si:
			return a.si - b.si
		case a.from < b.from:
			return -1
		case a.from > b.from:
			return 1
		}
		return 0
	})
	for _, sp := range spans {
		if k := len(n.Crossings) - 1; k >= 0 && n.Crossings[k].Stretch == sp.si &&
			sp.from < float64(n.Crossings[k].To)+crossApart {
			c := &n.Crossings[k]
			c.To = float32(math.Max(float64(c.To), sp.to))
			c.Marks++
			n.Crossed.Merged++
			continue
		}
		n.Crossings = append(n.Crossings, Crossing{Stretch: sp.si, From: float32(sp.from),
			To: float32(sp.to), Placed: sp.placed, Marks: 1, Footway: [2]int{-1, -1},
			Across: [2]int{-1, -1}})
	}
	for ci := range n.Crossings {
		n.reachEnds(ci, g)
	}
	for ci := range n.Crossings {
		n.sides(ci)
	}
	// a crossing meeting nothing to walk on past a kerb joins nothing across its road, and one
	// costing a board more than crossMost cells is too dear: none of either is laid; the rest are
	// told their sides again, the crossings across them numbered anew
	// and again while any goes: one led to the kerb across by a crossing gone leads nowhere
	for {
		var kept []Crossing
		for ci, c := range n.Crossings {
			switch {
			case c.Sides == [2]CrossSide{ToNothing, ToNothing}:
				n.Crossed.Idle[1]++
			case c.Sides[0] == ToNothing || c.Sides[1] == ToNothing:
				n.Crossed.Idle[0]++
			case n.cost(ci, g, t.Banded) > crossMost:
				n.Crossed.Dear++
			default:
				kept = append(kept, c)
			}
		}
		gone := len(n.Crossings) - len(kept)
		n.Crossings = kept
		for ci := range n.Crossings {
			c := &n.Crossings[ci]
			c.Sides, c.Footway, c.Across = [2]CrossSide{}, [2]int{-1, -1}, [2]int{-1, -1}
			n.sides(ci)
		}
		if gone == 0 {
			return
		}
	}
}

// cost is how many cells a crossing costs a board: its own, one more of every lane it cuts in
// two where it stands clear of its stretch's ends, and one of the strip each link or refuge it
// lays goes through, the first of two crossings facing each other across a refuge laying it;
// where the roads lie as bands, its own and the carriageway's it cuts in two
func (n *Network) cost(ci int, g *groundOf, banded bool) int {
	c := n.Crossings[ci]
	cost := 1
	clear := c.From > 0 && float64(c.To) < g.lines[c.Stretch].total
	if banded {
		if clear {
			cost++
		}
		return cost
	}
	if clear {
		cost += n.Stretches[c.Stretch].Across.Lanes()
	}
	for k, side := range c.Sides {
		if o := c.Across[k]; side == ToLink || side == ToRefuge && (o < 0 || o > ci) {
			cost++
		}
	}
	return cost
}

// stand is where a mark stands: on the laid stretch of the ground whose carriageway it lies on
// or near, or at the end line nearest it of a stretch along its road
func (n *Network) stand(g *groundOf, m mark) (span, bool) {
	best, along, near := -1, 0.0, math.Inf(1)
	g.stretches(m.at, g.most+markBy, func(si int, s, off float64) {
		st := n.Stretches[si]
		_, way := g.lines[si].frame(s)
		if d := math.Abs(off); st.Highway != pedestrian &&
			d <= float64(st.Across.Half())+markBy && d < near &&
			math.Abs(way.dot(m.way)) >= markCos {
			best, along, near = si, s, d
		}
	})
	if best >= 0 {
		l := g.lines[best]
		w, total := m.wide, l.total
		atJunction := n.junctionEnds(best)
		switch {
		case total <= wholeWidths*w:
			return span{best, 0, total, Whole}, true
		case atJunction[0] && along < w+markMouth:
			return span{best, 0, w, AtEnd}, true
		case atJunction[1] && along > total-w-markMouth:
			return span{best, total - w, total, AtEnd}, true
		}
		return span{best, math.Max(0, along-w/2), math.Min(total, along+w/2), Midway}, true
	}
	// a mark on a junction's inner road stands at the nearest end line of a stretch along it
	bi, end, be := -1, 0, markInner
	g.stretches(m.at, markInner, func(si int, _, _ float64) {
		st := n.Stretches[si]
		if st.Highway == pedestrian {
			return
		}
		l := g.lines[si]
		ends := n.junctionEnds(si)
		for e := range 2 {
			if !ends[e] {
				continue
			}
			s := 0.0
			if e == 1 {
				s = l.total
			}
			at, way := l.frame(s)
			d := m.at.sub(at).len()
			if d >= be || math.Abs(way.dot(m.way)) < innerCos ||
				math.Abs(way.cross(m.at.sub(at))) > float64(st.Across.Half())+markBy {
				continue
			}
			bi, end, be = si, e, d
		}
	})
	if bi < 0 {
		return span{}, false
	}
	total := g.lines[bi].total
	if end == 0 {
		return span{bi, 0, math.Min(m.wide, total), FromInner}, true
	}
	return span{bi, math.Max(0, total-m.wide), total, FromInner}, true
}

// junctionEnds reports which of a stretch's ends meet a junction of the ground
func (n *Network) junctionEnds(si int) [2]bool {
	var out [2]bool
	for e, pi := range n.Stretches[si].Places {
		if j := n.Places[pi].Junction; j >= 0 && n.Junctions[j].Level == 0 {
			out[e] = true
		}
	}
	return out
}

// lineIndex is every stretch's path by the squares of footCell it passes, whatever its level
type lineIndex struct {
	lines []*line
	cells map[[2]int][]int
}

func (n *Network) allLines() *lineIndex {
	ix := &lineIndex{lines: make([]*line, len(n.Stretches)), cells: map[[2]int][]int{}}
	for si, s := range n.Stretches {
		l := lineOf(xys(s.Path))
		ix.lines[si] = l
		seen := map[[2]int]bool{}
		for k := 1; k < len(l.pts); k++ {
			a, b := l.pts[k-1], l.pts[k]
			steps := max(1, int(math.Ceil(b.sub(a).len()/(footCell/2))))
			for i := 0; i <= steps; i++ {
				c := footKey(a.add(b.sub(a).mul(float64(i) / float64(steps))))
				if !seen[c] {
					seen[c] = true
					ix.cells[c] = append(ix.cells[c], si)
				}
			}
		}
	}
	return ix
}

// whyNot is why a mark stands on no stretch of the ground: the stretch nearest it is on another
// level or a junction's inner road, or none is near
func (n *Network) whyNot(ix *lineIndex, m mark) string {
	why, near := whyNone, math.Inf(1)
	c := footKey(m.at)
	var seen []int
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for _, si := range ix.cells[[2]int{c[0] + dx, c[1] + dy}] {
				s := n.Stretches[si]
				if slices.Contains(seen, si) || s.Highway == pedestrian {
					continue
				}
				seen = append(seen, si)
				_, off := ix.lines[si].foot(m.at)
				if d := math.Abs(off); d < near && d <= float64(s.Across.Half())+markBy {
					near = d
					switch {
					case s.Level != 0:
						why = whyLevel
					case s.Inner >= 0:
						why = whyInner
					default:
						why = whyNone
					}
				}
			}
		}
	}
	return why
}

// reachEnds has a crossing nearer a stretch's end than crossEnd reach it, where no junction's
// end line is: no sliver of lane stands between
func (n *Network) reachEnds(ci int, g *groundOf) {
	c := &n.Crossings[ci]
	total := float32(g.lines[c.Stretch].total)
	if c.From < crossEnd {
		c.From = 0
	}
	if total-c.To < crossEnd {
		c.To = total
	}
}

// sides tells what each side of a crossing meets past its kerb, by what lies across the land
// there amid the crossing: the road's pavement where it keeps one, else a link through a green
// strip to the footway beyond, a refuge within the land between roads to the kerb across, the
// crossing there its own, a square's edge, the carriageway across, or nothing to walk on: a
// kerb across with no crossing of its road there leads nowhere
func (n *Network) sides(ci int) {
	c := &n.Crossings[ci]
	s := n.Stretches[c.Stretch]
	mid := (c.From + c.To) / 2
	for k, left := range [2]bool{false, true} {
		sign := float32(-1)
		if left {
			sign = 1
		}
		kerb := sideKerb(c.Stretch, left)
		f, narrow := n.facingAt(kerb, mid)
		switch {
		case !narrow:
			if s.Across.Walk(sign) > 0 {
				c.Sides[k] = ToPavement
			}
		case f.Walk:
			c.Sides[k] = ToPavement
		case f.Square >= 0:
			c.Sides[k] = ToSquare
		case f.Footway >= 0:
			c.Sides[k], c.Footway[k] = ToLink, f.Footway
		case f.Line:
			if o := n.crossingAt(f.Kerb, f.Along); o >= 0 {
				c.Sides[k], c.Across[k] = ToRoad, o
			}
		default:
			if o := n.crossingAt(f.Kerb, f.Along); o >= 0 {
				c.Sides[k], c.Across[k] = ToRefuge, o
			}
		}
	}
}

// facingAt is what lies across a kerb's land at a place along it, and whether the land there is
// narrow
func (n *Network) facingAt(k Kerb, s float32) (Facing, bool) {
	for _, r := range n.Reaches {
		if r.Kerb == k && s >= r.From && s <= r.To {
			return r.At(s), true
		}
	}
	return Facing{Square: -1, Footway: -1}, false
}

// crossingAt is the crossing of a kerb's stretch standing at a place along it, within
// crossApart, -1 where none
func (n *Network) crossingAt(k Kerb, s float32) int {
	if k.Stretch < 0 {
		return -1
	}
	for ci, c := range n.Crossings {
		if c.Stretch == k.Stretch && s >= c.From-crossApart && s <= c.To+crossApart {
			return ci
		}
	}
	return -1
}
