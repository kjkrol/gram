package site

import (
	"math"
	"slices"
)

// The rules of the reaches, from the mosaic's proof, lengths in metres.
const (
	// ReachStep is how far apart along its kerb a reach is told.
	ReachStep = 0.5
	// how far across the land a kerb looks for what lies across
	lookMost = 24.0
	// a run of narrow land shorter than this along a kerb is none, a break in one shorter than
	// this none either
	narrowLeast = 1.0
	// a pavement kept in a reach for less of its length than this is none
	walkLeast = 6.0
	// the side of the squares the kerbs are found by place in
	kerbCell = 8.0
)

// sideBy is the cosine of the angle within which two kerbs run side by side, not to a tip
var sideBy = math.Cos(30 * math.Pi / 180)

// Facing is what lies across the land from a place of a kerb: how far, and the kerb, or the
// square whose outline lies there instead.
type Facing struct {
	// Width is how far it lies, less where the two carriageways overlap by so much; Gap how
	// much land is left between the pavements kept either side.
	Width float32
	Gap   float32
	// Kerb is the kerb across, Square the square, -1 where a kerb lies across, and the kerb
	// one of no stretch and no junction where a square does.
	Kerb   Kerb
	Square int
	// Footway is the footway whose edge lies across instead, -1 where none: its left edge as the
	// world lies where FootwayLeft. Along is how far along the path of the kerb or the footway
	// across the place meets it.
	Footway     int
	FootwayLeft bool
	Along       float32
	// Beside reports whether the two run side by side, within 30°; else the land narrows to a
	// tip between them.
	Beside bool
	// Walk reports whether the kerb keeps its pavement here: side by side, with room for it,
	// the pavement across and the least land between, and WalkAcross whether the kerb across
	// keeps its own; Line whether no land is left between, the two kerbs one line amid it.
	Walk       bool
	WalkAcross bool
	Line       bool
	// walks are the two kerbs' pavements' widths
	walks [2]float64
}

// left is what is left of the land between the pavements kept
func (f *Facing) left() {
	g := float64(f.Width)
	if f.Walk {
		g -= f.walks[0]
	}
	if f.WalkAcross {
		g -= f.walks[1]
	}
	f.Gap, f.Line = float32(g), g < LandLeast
}

// Reach is a run along a kerb where the land across is narrower than the kerb's room and the
// room of what lies across together: no verge stands there, the land between is the land's
// own cell, a pavement only where Facing.Walk says.
type Reach struct {
	Kerb     Kerb
	From, To float32
	// Across is what lies across, told at even steps of about ReachStep from From to To.
	Across []Facing
}

// At is what lies across the reach at a place along its kerb.
func (r Reach) At(s float32) Facing {
	k := int(math.Floor(float64((s - r.From) / (r.To - r.From) * float32(len(r.Across)))))
	return r.Across[max(0, min(len(r.Across)-1, k))]
}

// seg is a piece of a kerb's, a square's outline or a footway's edge, indexed by place: the
// footway lies on its left
type seg struct {
	a, b     xy
	kerb     *kerbLine
	square   int
	footway  int
	leftEdge bool
	// the places along the kerb's or the footway's path its ends stand at
	s0, s1 float64
}

// kerbIndex is the ground's kerbs and squares' outlines by the squares of kerbCell they pass
type kerbIndex map[[2]int][]seg

func cellOfXY(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / kerbCell)), int(math.Floor(p.y / kerbCell))}
}

func (ix kerbIndex) add(s seg) {
	lo, hi := cellOfXY(xy{math.Min(s.a.x, s.b.x), math.Min(s.a.y, s.b.y)}),
		cellOfXY(xy{math.Max(s.a.x, s.b.x), math.Max(s.a.y, s.b.y)})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			ix[[2]int{x, y}] = append(ix[[2]int{x, y}], s)
		}
	}
}

// cast is what a ray from a place s along a kerb meets first the way out over the land, up to
// lookMost: how far, the piece it meets and how far along that piece
func (ix kerbIndex) cast(from *kerbLine, s float64, at, out xy) (float64, *seg, float64) {
	end := at.add(out.mul(lookMost))
	lo, hi := cellOfXY(xy{math.Min(at.x, end.x), math.Min(at.y, end.y)}),
		cellOfXY(xy{math.Max(at.x, end.x), math.Max(at.y, end.y)})
	best, bt := math.Inf(1), 0.0
	var hit *seg
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for i := range ix[[2]int{x, y}] {
				sg := &ix[[2]int{x, y}][i]
				t, u, ok := hits(at, end, sg.a, sg.b)
				if !ok || t*lookMost < 0.05 || t*lookMost >= best {
					continue
				}
				d := t * lookMost
				// the kerb's own line meets the ray only farther along than straight across
				if sg.kerb == from && math.Abs(sg.s0+u*(sg.s1-sg.s0)-s) < d+2 {
					continue
				}
				best, hit, bt = d, sg, u
			}
		}
	}
	return best, hit, bt
}

// entering reports whether a ray the way out crosses a piece from what lies on its right into
// what lies on its left: into a carriageway past its kerb, into a square past its outline; a
// ray leaving one began within it
func (sg *seg) entering(out xy) bool { return out.dot(sg.b.sub(sg.a).left()) > 0 }

// hits is where the ray a–b meets the segment c–d, how far along each: past the ray's start,
// within the segment, its ends counted
func hits(a, b, c, d xy) (t, u float64, ok bool) {
	ab, cd := b.sub(a), d.sub(c)
	den := ab.cross(cd)
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	t, u = c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
	return t, u, t > 0 && t <= 1 && u >= -1e-9 && u <= 1+1e-9
}

// reach finds along every kerb where the land across is narrow and what lies across there
func (n *Network) reach(kerbs []*kerbLine) {
	ix := kerbIndex{}
	for _, kl := range kerbs {
		for i := 1; i < len(kl.pts); i++ {
			ix.add(seg{a: kl.pts[i-1], b: kl.pts[i], kerb: kl, square: -1, footway: -1,
				s0: kl.at[i-1], s1: kl.at[i]})
		}
	}
	for q, sq := range n.Squares {
		o := xys(sq.Outline)
		for i := range o {
			ix.add(seg{a: o[i], b: o[(i+1)%len(o)], square: q, footway: -1})
		}
	}
	for f, fw := range n.Footways {
		l := lineOf(xys(fw.Path))
		half := float64(fw.Across.Half())
		var at []float64
		at = append(at, l.at...)
		for x := kerbApart; x < l.total; x += kerbApart {
			at = append(at, x)
		}
		slices.Sort(at)
		at = slices.CompactFunc(at, func(a, b float64) bool { return math.Abs(b-a) < 0.05 })
		for i := 1; i < len(at); i++ {
			r0, r1 := l.edge(-1, half, at[i-1]), l.edge(-1, half, at[i])
			ix.add(seg{a: r0, b: r1, square: -1, footway: f, s0: at[i-1], s1: at[i]})
			l0, l1 := l.edge(1, half, at[i-1]), l.edge(1, half, at[i])
			ix.add(seg{a: l1, b: l0, square: -1, footway: f, leftEdge: true, s0: at[i],
				s1: at[i-1]})
		}
	}
	// what lies across from each kerb is looked for on every processor, the kerbs told in turn
	faced := make([][]Facing, len(kerbs))
	narrows := make([][]bool, len(kerbs))
	each(len(kerbs), func(i int) {
		kl := kerbs[i]
		steps := int(math.Floor(kl.path.total / ReachStep))
		if steps < 1 {
			return
		}
		faced[i], narrows[i] = make([]Facing, steps), make([]bool, steps)
		for k := range steps {
			s := (float64(k) + 0.5) * kl.path.total / float64(steps)
			faced[i][k], narrows[i][k] = n.facing(ix, kl, s)
		}
	})
	for i, kl := range kerbs {
		total := kl.path.total
		steps := len(faced[i])
		if steps < 1 {
			continue
		}
		across, narrow := faced[i], narrows[i]
		evened(narrow, int(math.Round(narrowLeast/ReachStep)))
		for k := 0; k < steps; {
			if !narrow[k] {
				k++
				continue
			}
			e := k
			for e < steps && narrow[e] {
				e++
			}
			r := Reach{Kerb: kl.k, From: float32(float64(k) * total / float64(steps)),
				To: float32(float64(e) * total / float64(steps)), Across: across[k:e:e]}
			walks := make([]bool, len(r.Across))
			for i, f := range r.Across {
				walks[i] = f.Walk
			}
			kept(walks, int(math.Round(walkLeast/ReachStep)))
			for i := range r.Across {
				r.Across[i].Walk = walks[i]
				r.Across[i].WalkAcross = r.Across[i].WalkAcross && walks[i]
				r.Across[i].left()
			}
			n.Reaches = append(n.Reaches, r)
			k = e
		}
	}
}

// facing is what lies across the land from a place s along a kerb, and whether the land is
// narrower there than the kerb's room and the room of what lies across together
func (n *Network) facing(ix kerbIndex, kl *kerbLine, s float64) (Facing, bool) {
	at, out := kl.base(s)
	f := Facing{Kerb: Kerb{Stretch: -1, Junction: -1, Corner: -1}, Square: -1, Footway: -1,
		Width: lookMost}
	// a kerb whose land is a square's is that square's edge
	beyond := at.add(out.mul(0.3))
	for q, sq := range n.Squares {
		if sq.holds(beyond) {
			f.Width, f.Square, f.Beside, f.Line = 0, q, true, true
			return f, true
		}
	}
	d, hit, u := ix.cast(kl, s, at, out)
	if hit == nil {
		return f, false
	}
	if hit.footway >= 0 {
		return n.facingFootway(f, kl, s, d, hit, u, out)
	}
	room, walk := float64(LandLeast/2), 0.0
	way := hit.b.sub(hit.a).unit()
	if hit.kerb != nil {
		f.Kerb = hit.kerb.k
		room, walk = hit.kerb.room, hit.kerb.walk
		at := hit.s0 + u*(hit.s1-hit.s0)
		f.Along = float32(at)
		_, way = hit.kerb.path.frame(at)
	} else {
		f.Square = hit.square
	}
	if !hit.entering(out) {
		// the kerb lies within what it meets, past its far kerb: the two carriageways overlap
		// so far
		over := 0.0
		if k := hit.kerb; k != nil && k.k.Stretch >= 0 {
			over = 2 * k.half
			f.Kerb.Left = !k.k.Left
		}
		d, walk = math.Min(0, d-over), 0
	}
	f.Width = float32(d)
	_, mine := kl.path.frame(s)
	f.Beside = math.Abs(mine.dot(way)) >= sideBy
	fits := f.Beside && d >= kl.walk+walk+LandLeast
	f.Walk, f.WalkAcross, f.walks = kl.walk > 0 && fits, walk > 0 && fits, [2]float64{kl.walk, walk}
	f.left()
	return f, d < kl.room+room
}

// facingFootway is what lies across a kerb's land where a ray from s along it meets a
// footway's edge d away: running beside the kerb within besideMost of it, the land between is
// all a green strip, narrow whatever its width, and the kerb keeps its pavement only where it
// has room for it and the least land before the footway
func (n *Network) facingFootway(
	f Facing, kl *kerbLine, s, d float64, hit *seg, u float64, out xy,
) (Facing, bool) {
	if !hit.entering(out) {
		// the ray came in by the footway's end: its end lies across, no land beside it
		return f, false
	}
	f.Footway, f.FootwayLeft = hit.footway, hit.leftEdge
	f.Along = float32(hit.s0 + u*(hit.s1-hit.s0))
	l := lineOf(xys(n.Footways[hit.footway].Path))
	_, way := l.frame(float64(f.Along))
	_, mine := kl.path.frame(s)
	f.Width = float32(d)
	f.Beside = math.Abs(mine.dot(way)) >= sideBy
	f.Walk = kl.walk > 0 && d >= kl.walk+LandLeast
	f.walks = [2]float64{kl.walk, 0}
	f.left()
	return f, f.Beside && d <= besideMost
}

// evened fills the runs of false shorter than least between two of true, then drops the runs
// of true shorter than least
func evened(on []bool, least int) {
	for _, want := range []bool{false, true} {
		for k := 0; k < len(on); {
			if on[k] != want {
				k++
				continue
			}
			e := k
			for e < len(on) && on[e] == want {
				e++
			}
			inner := k > 0 && e < len(on)
			if e-k < least && (want || inner) {
				for i := k; i < e; i++ {
					on[i] = !want
				}
			}
			k = e
		}
	}
}

// kept drops the runs of true shorter than least
func kept(on []bool, least int) {
	for k := 0; k < len(on); {
		if !on[k] {
			k++
			continue
		}
		e := k
		for e < len(on) && on[e] {
			e++
		}
		if e-k < least {
			for i := k; i < e; i++ {
				on[i] = false
			}
		}
		k = e
	}
}
