package site

import (
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// The rules of the mirrors across a junction's outline, from the mosaic's proof, lengths in
// metres.
const (
	// a point of the middle so near its outline has its mirror across it, one of the land so
	// near its own in the middle; across an end line, no deeper than mirrorEnd
	mirrorGuard = 2.3
	mirrorOuter = 1.9
	mirrorEnd   = 1.0
	// a point nearer the line than this is no row of its own to mirror
	mirrorLeast = 0.2
	// a point this near a mirror's place is the mirror; none stands nearer another than
	// mirrorClear
	mirrorHave  = 0.25
	mirrorClear = 0.2
	// how far from a mirror's place the land's point whose cell it takes may stand
	mirrorDonor = 3.0
	// the side of the squares the laid points are found by place in
	mirrorCell = 2.0
	// how near a corner's kerb a mirror's foot lies to be that corner's, and how much nearer
	// the kerb than its own row a point of the middle stands to have its own mirror beyond it
	mirrorSame = 0.05
)

// laidIndex is the board's laid points by the squares of mirrorCell they stand in
type laidIndex map[[2]int][]int

func mirrorKey(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / mirrorCell)), int(math.Floor(p.y / mirrorCell))}
}

// near calls fn with every laid point within r of p, in the board's order: the squares fall
// elsewhere where the map lies elsewhere
func (ix laidIndex) near(pts []Point, p xy, r float64, fn func(i int)) {
	lo, hi := mirrorKey(p.sub(xy{r, r})), mirrorKey(p.add(xy{r, r}))
	var found []int
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, i := range ix[[2]int{x, y}] {
				if xyOf(pts[i].At).sub(p).len() <= r {
					found = append(found, i)
				}
			}
		}
	}
	slices.Sort(found)
	for _, i := range found {
		fn(i)
	}
}

// edgeOf is an edge of a junction's outline: its ends, the arm whose end line it is, -1 none,
// and the piece of the outline it is of, an end line or the run of kerb between two
type edgeOf struct {
	a, b  xy
	arm   int
	piece int
}

// mirrors holds every junction's outline by mirrors: a point of its middle near the outline
// has its mirror across each piece of it within reach, of the arm's lane across an end line
// and of the land beyond across a kerb, and a point of the land near a kerb has its own in the
// middle, so the cells' edges lie on the outline
func (b *builder) mirrors() {
	ix := laidIndex{}
	for i, p := range b.board.Points {
		if !p.Drawn && p.Group != 0 {
			k := mirrorKey(xyOf(p.At))
			ix[k] = append(ix[k], i)
		}
	}
	for _, j := range b.juncs {
		if j != nil && !j.stopgap {
			b.mirrorJunction(j, ix)
		}
	}
}

// edgesOf are a junction's outline's edges, each end line a piece and each run of kerb between
// two another, and each piece's edges
func edgesOf(j *junc) ([]edgeOf, [][]int) {
	n := len(j.outline)
	edges := make([]edgeOf, n)
	for i := range j.outline {
		edges[i] = edgeOf{a: j.outline[i], b: j.outline[(i+1)%n], arm: -1}
		for k, a := range j.j.Arms {
			l0, l1 := xyOf(a.Line[0]), xyOf(a.Line[1])
			if edges[i].a.sub(l0).len() < 0.01 && edges[i].b.sub(l1).len() < 0.01 ||
				edges[i].a.sub(l1).len() < 0.01 && edges[i].b.sub(l0).len() < 0.01 {
				edges[i].arm = k
			}
		}
	}
	pieces := 0
	for i := range edges {
		if i == 0 || edges[i].arm >= 0 || edges[i-1].arm >= 0 {
			pieces++
		}
		edges[i].piece = pieces - 1
	}
	// the run the outline begins in goes on from its last edges
	for i := n - 1; i > 0 && edges[0].arm < 0 && edges[i].arm < 0 && edges[i].piece != 0; i-- {
		edges[i].piece = 0
	}
	of := make([][]int, pieces)
	for i, e := range edges {
		of[e.piece] = append(of[e.piece], i)
	}
	return edges, of
}

// mirrorJunction mirrors the points near a junction's outline across it
func (b *builder) mirrorJunction(j *junc, ix laidIndex) {
	edges, pieces := edgesOf(j)
	mine := func(i int) bool {
		c := b.board.Cells[b.board.Points[i].Group-1]
		return (c.Kind == Middle || c.Kind == Sector) && c.Junction == j.ji
	}
	var inner, outer []int
	ix.near(b.board.Points, j.lo.add(j.hi).mul(0.5), j.hi.sub(j.lo).len()/2+mirrorGuard,
		func(i int) {
			switch c := b.board.Cells[b.board.Points[i].Group-1]; {
			case mine(i):
				inner = append(inner, i)
			case land(c.Kind) && c.Kind != Island:
				outer = append(outer, i)
			}
		})
	// has reports whether a point stands at a place already: of the middle, or of anything else
	has := func(p xy, middle bool) bool {
		found := false
		ix.near(b.board.Points, p, mirrorHave, func(i int) { found = found || mine(i) == middle })
		return found
	}
	clear := func(p xy) bool {
		free := true
		ix.near(b.board.Points, p, mirrorClear, func(int) { free = false })
		return free
	}
	put := func(p Point) bool {
		if !b.inArea(xyOf(p.At)) {
			return false
		}
		b.board.Points = append(b.board.Points, p)
		k := mirrorKey(xyOf(p.At))
		ix[k] = append(ix[k], len(b.board.Points)-1)
		at := xyOf(p.At)
		b.laid[laidKey(at)] = append(b.laid[laidKey(at)], laidPoint{at, p.Group, notThing})
		return true
	}
	for _, i := range outer {
		q := xyOf(b.board.Points[i].At)
		if inside(j.outline, q) {
			continue
		}
		for _, pc := range pieces {
			f, d, e, ok := footOn(edges, pc, q, mirrorOuter)
			if !ok || edges[e].arm >= 0 {
				continue
			}
			m := f.add(f.sub(q))
			if edgeDist(j.outline, m) < d-0.05 || !inside(j.outline, m) || j.nearCut(m) ||
				b.inIsland(j, m) || has(m, true) || !clear(m) {
				continue
			}
			c := j.middle(m)
			p := b.point(m, c.Kind, 0)
			p.Height += b.ground(m)
			p.Group = b.cellOf(c)
			if put(Point{Point: p, Kind: c.Kind}) {
				inner = append(inner, len(b.board.Points)-1)
			}
		}
	}
	for _, i := range inner {
		p := xyOf(b.board.Points[i].At)
		if !inside(j.outline, p) {
			continue
		}
		for _, pc := range pieces {
			f, d, e, ok := footOn(edges, pc, p, mirrorGuard)
			if !ok {
				continue
			}
			m := f.add(f.sub(p))
			if edgeDist(j.outline, m) < d-0.05 || inside(j.outline, m) || has(m, false) ||
				!clear(m) {
				continue
			}
			var pt Point
			if a := edges[e].arm; a >= 0 {
				kind, cell, ok := b.acrossEnd(j.j.Arms[a].End, m)
				if !ok || d > mirrorEnd {
					continue
				}
				pt = Point{Point: b.point(m, kind, 0), Kind: kind}
				pt.Height += b.ground(m)
				pt.Group = b.cellOf(cell)
			} else {
				if b.kerbHeld(j, ix, f, d) {
					continue
				}
				donor := b.donor(j, ix, m)
				if donor < 0 || b.overRoad(j, m, d) {
					continue
				}
				dn := b.board.Points[donor]
				pt = dn
				pt.At = m.placed()
				pt.Height += b.ground(m) - b.ground(xyOf(dn.At))
			}
			put(pt)
		}
	}
}

// kerbHeld holds a corner's kerb against a point of the middle d inside it, f its foot on the
// kerb: a station of the corner's rows stands at f, the kerb's own row d beyond it where the
// point stands nearer than the middle's row. A lone point of the land there toothed every edge
// beyond it.
func (b *builder) kerbHeld(j *junc, ix laidIndex, f xy, d float64) bool {
	ci, s := b.cornerNear(j, f)
	if ci < 0 || j.kerbs[ci] == nil {
		return false
	}
	k := j.kerbs[ci]
	if at := k.path.point(s); at.sub(f).len() > mirrorSame {
		return false
	}
	// within a cut's pair of rows, or an end's, a station would stand amid the pair, and by a
	// footway amid its own
	for _, c := range k.cuts {
		if math.Abs(c-s) < cutHalf {
			return false
		}
	}
	reach, byFoot := math.Abs(float64(k.sd.bank.off))+cutHalf, false
	b.footsNear(f, -1, reach, func(ft *foot, off, along float64) {
		byFoot = byFoot || along > -reach && along < ft.path.total+reach &&
			math.Abs(off) < float64(ft.rows.reach())+cutHalf
	})
	if byFoot {
		return false
	}
	from := len(b.board.Points)
	at, dir := k.path.frame(s)
	pt := plane.Point{At: at.placed(), Height: b.ground(at), Keep: b.cfg.Keep}
	st := station{at: at, left: dir.left(), p: pt, n: b.numbered()}
	b.cornerRows(j, ci, st, s, d)
	b.accept()
	held := false
	for i := from; i < len(b.board.Points); i++ {
		p := b.board.Points[i]
		if p.Drawn || p.Group == 0 {
			continue
		}
		q := mirrorKey(xyOf(p.At))
		ix[q] = append(ix[q], i)
		held = held || p.laid == st.n && !inside(j.outline, xyOf(p.At))
	}
	return held
}

// footOn is the place on a piece of a junction's outline, its edges given, nearest a place
// within reach of it, how far, and the edge it lies on
func footOn(edges []edgeOf, piece []int, p xy, reach float64) (xy, float64, int, bool) {
	best, at, which := math.Inf(1), xy{}, -1
	for _, i := range piece {
		e := edges[i]
		ab := e.b.sub(e.a)
		l2 := ab.dot(ab)
		if l2 < 1e-12 {
			continue
		}
		t := math.Max(0, math.Min(1, p.sub(e.a).dot(ab)/l2))
		f := e.a.add(ab.mul(t))
		if d := p.sub(f).len(); d < best {
			best, at, which = d, f, i
		}
	}
	return at, best, which, which >= 0 && best >= mirrorLeast && best <= reach
}

// acrossEnd is the strip of an arm's carriageway a place past its end line lies in, where the
// arm has one lane alone and the place stands clear of its kerbs: more lanes have lines between
// them such a point would bend, and the kerbs have pairs of their own
func (b *builder) acrossEnd(e roads.End, m xy) (Kind, Cell, bool) {
	r := b.roads[e.Stretch]
	if r == nil || r.s.Across.Lanes() > 1 {
		return 0, Cell{}, false
	}
	end := sideAt(e)
	at, _, left := r.ending(end)
	o := m.sub(at).dot(left)
	if float64(r.rows.half)-math.Abs(o) < kerbFar {
		return 0, Cell{}, false
	}
	i, ok := band(r, o)
	if !ok || !r.s.Across.Strips[i].Kind.Within() {
		return 0, Cell{}, false
	}
	along := 0.0
	if end == 1 {
		along = r.path.total
	}
	c := r.stripCell(i, along)
	return c.Kind, c, true
}

// donor is the laid point of the land beyond a junction's kerb nearest a place there, whose
// cell a mirror takes, -1 for none
func (b *builder) donor(j *junc, ix laidIndex, m xy) int {
	best, out := mirrorDonor, -1
	ix.near(b.board.Points, m, mirrorDonor, func(i int) {
		p := b.board.Points[i]
		c := b.board.Cells[p.Group-1]
		q := xyOf(p.At)
		if !land(c.Kind) || c.Kind == Island || inside(j.outline, q) {
			return
		}
		if d := q.sub(m).len(); d < best {
			best, out = d, i
		}
	})
	return out
}

// inIsland reports whether a place lies within one of a junction's islands or nearer its edge
// than an island's rows
func (b *builder) inIsland(j *junc, p xy) bool {
	for _, is := range j.islands {
		if inside(is, p) || edgeDist(is, p) < islandRow {
			return true
		}
	}
	return false
}

// overRoad reports whether a place lies on another junction's ground, on a road's carriageway
// or on a footway's way, or nearer any of them than clear
func (b *builder) overRoad(j *junc, p xy, clear float64) bool {
	for _, o := range b.juncs {
		if o == nil || o == j || p.x < o.lo.x-clear || p.y < o.lo.y-clear ||
			p.x > o.hi.x+clear || p.y > o.hi.y+clear {
			continue
		}
		if inside(o.outline, p) || edgeDist(o.outline, p) < clear {
			return true
		}
	}
	hit := false
	b.others(p, -1, 30, func(o *road, off, along float64) {
		hit = hit || along >= 0 && along <= o.path.total &&
			math.Abs(off) < float64(o.rows.half)+clear
	})
	return hit || b.inFootway(p, -1, clear)
}
