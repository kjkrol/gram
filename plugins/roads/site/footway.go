package site

import (
	"maps"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// The rules of the footways, pavements the map draws as lines of their own, from the mosaic's
// proof, lengths in metres.
const (
	// a footway running beside a road no farther than this from its kerb is the road's side's
	// pavement, told every besideStep along the road, its nearest place no farther along than
	// abeam
	besideMost = 12.0
	besideStep = 5.0
	abeam      = 4.0
	// a road's side keeps one answer for at least runLeast, and within endKeep of its ends the
	// answer of the stretch beyond
	runLeast = 12.0
	endKeep  = 25.0
	// a footway's places are told no farther apart than footStep; a piece of one shorter than
	// footLeast is laid nowhere, one shorter than remnant between two pieces the pavements of
	// two roads turning a corner stand for is the corner's
	footStep  = 1.0
	footLeast = 3.0
	remnant   = 12.0
	// how far straight on past its end a footway meets what lies there
	meetReach = 3.0
	// a footway's end is put on what it meets to so near; one where a road's pavement begins
	// to stand for it is drawn over onto that pavement along so many metres
	meetTight = 0.01
	onto      = 6.0
)

// alongCos is the cosine of the angle within which a footway runs along a road
var alongCos = 0.7

// Footway is a pavement the map draws as a line of its own, or a flight of steps, laid along
// that line: its path from end to end, its cross-section, and what each end meets.
type Footway struct {
	Path   []geom.Vec
	Length float32
	Across Across
	Ends   [2]FootEnd
	// Line is the map's line it is laid of, the first of those joined, in Walked.Lines; -1 for
	// a flight of steps.
	Line int
}

// Flight reports whether the footway is a flight of steps.
func (f Footway) Flight() bool {
	for _, s := range f.Across.Strips {
		if s.Kind == Flight {
			return true
		}
	}
	return false
}

// Meets is what a footway's end stands on.
type Meets uint8

// The ends: loose, closed across; on a road's kerb, or on its pavement's outer edge where it
// has one there; on another footway's edge or end; on a pedestrian street's edge; on a square's
// outline; cut by the level's edge.
const (
	Loose Meets = iota
	OnKerb
	OnFootway
	OnStreet
	OnSquare
	OnEdge
)

func (m Meets) String() string {
	return [...]string{"loose", "a kerb", "a footway", "a pedestrian street", "a square",
		"the level's edge"}[m]
}

// FootEnd is what a footway's end meets: the stretch whose kerb or pedestrian street, the
// junction whose corner, the footway or the square, -1 where none.
type FootEnd struct {
	Meets    Meets
	Stretch  int
	Junction int
	Footway  int
	Square   int
}

func endOf(m Meets) FootEnd {
	return FootEnd{Meets: m, Stretch: -1, Junction: -1, Footway: -1, Square: -1}
}

// Joins reports whether the end meets something to walk on.
func (e FootEnd) Joins() bool { return e.Meets != Loose && e.Meets != OnEdge }

// Laid reports whether a board lays the footway: a pavement line always, a flight of steps where
// an end of it meets something to walk on, else it joins nothing.
func (f Footway) Laid() bool { return !f.Flight() || f.Ends[0].Joins() || f.Ends[1].Joins() }

// Walked is what the network made of the map's pavement lines, their lengths in metres.
type Walked struct {
	// Lines are the map's pavement lines on the ground; Length is how long all its lines are,
	// those on a bridge or in a tunnel among them.
	Lines  [][]geom.Vec
	Length float32
	// Laid is how much of them the footways lay, Kerbside how much the roads' pavements by the
	// kerb stand for, and Refused the rest by why; Gone counts the lines none of which is laid,
	// by why most of each went.
	Laid     float32
	Kerbside float32
	Refused  map[string]float32
	Gone     map[string]int
	// Cuts counts where a road's pavements by the kerb change with the footways beside it.
	Cuts int
	// Stood are the pieces of the lines another pavement stands for: a road's by the kerb, or
	// a footway's they run along.
	Stood [][]geom.Vec
	// Flights counts the map's flights of steps the network reads, FlightsOff those of them on
	// a bridge or in a tunnel, laid none.
	Flights    int
	FlightsOff int
}

// Why a piece of a pavement line is laid as no footway.
const (
	whyOff     = "on a bridge or in a tunnel"
	whyKerb    = "by the kerb, the road's pavement"
	whyRoad    = "on a carriageway"
	whyJunc    = "on a junction's ground"
	whyStreet  = "on a pedestrian street"
	whySquare  = "on a square"
	whyShort   = "too short"
	whyCorner  = "round a corner, the kerbs' pavements"
	whyFootway = "on another footway"
)

// footLine is a pavement line of the map on the ground, or a flight of steps, as its footway
// lies across
type footLine struct {
	pts    []xy
	across Across
	half   float64
	line   int
	flight bool
}

// pavementLines are the level's pavement lines the network lays, where its table has a section
// for footways, and its flights of steps, where it has one for steps: those on the ground, the
// rest refused. A flight is told apart from the pavement lines in Walked.
func (n *Network) pavementLines(features []mapfile.Feature, t Table) []footLine {
	n.Walked = Walked{Refused: map[string]float32{}, Gone: map[string]int{}}
	walked := func(f *mapfile.Feature) bool {
		k := f.Kind()
		return (k == mapfile.Pavement || k == mapfile.Steps) && f.Shape == mapfile.Line &&
			len(f.Path) >= 2
	}
	// a place two lines share stays a corner of both: they meet there
	shared := map[geom.Vec]int{}
	for i := range features {
		if !walked(&features[i]) {
			continue
		}
		seen := map[geom.Vec]bool{}
		for _, q := range features[i].Path {
			if !seen[q] {
				seen[q] = true
				shared[q]++
			}
		}
	}
	met := func(q xy) bool { return shared[q.vec()] > 1 }
	var out []footLine
	for _, f := range features {
		k := f.Kind()
		if !walked(&f) {
			continue
		}
		flight := k == mapfile.Steps
		a, ok := t.footwayAcross(f.Tags, flight)
		if !ok {
			n.Aside.Kinds[k]++
			continue
		}
		pts := xys(f.Path)
		l := float32(lengthOf(pts))
		off := tagged(f.Tags, "bridge") || tagged(f.Tags, "tunnel") || under(f.Tags)
		if flight {
			n.Walked.Flights++
			if off {
				n.Walked.FlightsOff++
				continue
			}
			out = append(out, footLine{pts: smoothedBut(pts, fillet, met), across: a,
				half: float64(a.Half()), line: -1, flight: true})
			continue
		}
		n.Walked.Length += l
		if off {
			n.Walked.Refused[whyOff] += l
			n.Walked.Gone[whyOff]++
			continue
		}
		k2 := len(n.Walked.Lines)
		n.Walked.Lines = append(n.Walked.Lines, f.Path)
		out = append(out, footLine{pts: smoothedBut(pts, fillet, met), across: a,
			half: float64(a.Half()), line: k2})
	}
	return out
}

// footSeg is a piece of a footway's line, indexed by place
type footSeg struct {
	a, b xy
	line int
}

// the side of the squares the footways' and the roads' pieces are found by place in
const footCell = 20.0

type footIndex map[[2]int][]footSeg

func footKey(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / footCell)), int(math.Floor(p.y / footCell))}
}

func (ix footIndex) add(s footSeg) {
	lo := footKey(xy{math.Min(s.a.x, s.b.x), math.Min(s.a.y, s.b.y)})
	hi := footKey(xy{math.Max(s.a.x, s.b.x), math.Max(s.a.y, s.b.y)})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			ix[[2]int{x, y}] = append(ix[[2]int{x, y}], s)
		}
	}
}

// a road side's answer at a place by the footways: none beside, one lying on the kerb, one
// running beside farther off
const (
	noFootway int8 = iota
	onKerb
	besideKerb
)

// nearest is what a footway does by a road's side at a place q, the road's way d there, half
// its carriageway wide: the footway running along nearest it on the side within besideMost of
// the kerb, and how wide that footway is
func (ix footIndex) nearest(lines []footLine, q, d xy, side, half float64) (int8, float64) {
	reach := half + besideMost
	best, width := math.Inf(1), 0.0
	lo, hi := footKey(q.sub(xy{reach, reach})), footKey(q.add(xy{reach, reach}))
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, sg := range ix[[2]int{x, y}] {
				sd := sg.b.sub(sg.a)
				sl := sd.len()
				if sl < 0.01 || math.Abs(sd.dot(d))/sl < alongCos {
					continue
				}
				u := math.Max(0, math.Min(1, q.sub(sg.a).dot(sd)/(sl*sl)))
				v := sg.a.add(sd.mul(u)).sub(q)
				if math.Abs(v.dot(d)) > abeam {
					continue
				}
				lat := v.dot(d.left()) * side
				if lat < 0.3 || lat > reach || lat >= best {
					continue
				}
				best, width = lat, 2*lines[sg.line].half
			}
		}
	}
	switch {
	case math.IsInf(best, 1):
		return noFootway, 0
	case best-half-width/2 < LandLeast:
		return onKerb, width
	}
	return besideKerb, width
}

// besides cuts the roads' pieces on the ground where what stands by a kerb changes with the
// footways beside them: a footway lying on the kerb is the road's pavement there, one running
// beside it farther off leaves the road none, a green strip between; where none runs, the
// tags and the highway say
func (n *Network) besides(ps []piece, lines []footLine, t Table) ([]piece, error) {
	ix := footIndex{}
	for i, l := range lines {
		for k := 1; k < len(l.pts); k++ {
			ix.add(footSeg{a: l.pts[k-1], b: l.pts[k], line: i})
		}
	}
	var out []piece
	for _, p := range ps {
		if !p.lines || p.level != 0 || p.road.Highway == pedestrian || len(p.pts) < 2 {
			out = append(out, p)
			continue
		}
		l := lineOf(p.pts)
		if l.total < 0.5 {
			out = append(out, p)
			continue
		}
		count := max(1, int(math.Round(l.total/besideStep)))
		half := float64(p.across.Half())
		says := make([][2]int8, count)
		widths := make([][2]float64, count)
		for s := range count {
			q, d := l.frame(l.total * (float64(s) + 0.5) / float64(count))
			for k, side := range [2]float64{-1, 1} {
				says[s][k], widths[s][k] = ix.nearest(lines, q, d, side, half)
			}
		}
		for k := range 2 {
			evenSides(says, k, count, l.total)
		}
		// the kerbs as each station has them, a pavement for a footway lying on the kerb
		kerbs := make([][2]int8, count)
		walks := make([]float64, count)
		for s := range count {
			for k := range 2 {
				switch says[s][k] {
				case onKerb:
					kerbs[s][k], walks[s] = 1, math.Max(walks[s], widths[s][k])
				case besideKerb:
					kerbs[s][k] = -1
				}
			}
		}
		acrossAt := make([]Across, count)
		for s := range count {
			a, err := t.acrossBy(p.road.Highway, p.road.Tags, kerbs[s], float32(walks[s]))
			if err != nil {
				return nil, err
			}
			acrossAt[s] = a
		}
		from := 0.0
		first := 0
		emit := func(to float64, last int) {
			q := p
			q.pts = l.between(from, to)
			q.ends = [2]point{pointOf(q.pts[0]), pointOf(q.pts[len(q.pts)-1])}
			q.across = acrossAt[first]
			out = append(out, q)
			from, first = to, last
		}
		for s := 1; s < count; s++ {
			if acrossAt[s].same(acrossAt[first]) {
				continue
			}
			emit(l.total*float64(s)/float64(count), s)
			n.Walked.Cuts++
		}
		emit(l.total, count)
	}
	return out, nil
}

// evenSides evens a road side's answers along it: an answer kept for less than runLeast takes its
// longer neighbour's, and within endKeep of either end the side keeps the answer of the
// stretch beyond unless most of that end is a footway's; a short road has one answer, a
// footway's only where the footway runs along for runLeast
func evenSides(says [][2]int8, k, count int, total float64) {
	step := total / float64(count)
	least := max(1, int(math.Ceil(runLeast/step)))
	for changed := true; changed; {
		changed = false
		for a := 0; a < count; {
			b := a
			for b < count && says[b][k] == says[a][k] {
				b++
			}
			if b-a < least && (a > 0 || b < count) {
				var v int8
				switch {
				case a == 0:
					v = says[b][k]
				case b == count:
					v = says[a-1][k]
				default:
					la, lb := 0, 0
					for i := a - 1; i >= 0 && says[i][k] == says[a-1][k]; i-- {
						la++
					}
					for i := b; i < count && says[i][k] == says[b][k]; i++ {
						lb++
					}
					v = says[a-1][k]
					if lb > la {
						v = says[b][k]
					}
				}
				for i := a; i < b; i++ {
					says[i][k] = v
				}
				changed = true
			}
			a = b
		}
	}
	keep := int(math.Ceil(endKeep / step))
	mode := func(a, b int) int8 {
		var c [3]int
		for i := a; i < b; i++ {
			c[says[i][k]]++
		}
		best := int8(0)
		for v := int8(1); v < 3; v++ {
			if c[v] > c[best] {
				best = v
			}
		}
		return best
	}
	if count <= 2*keep+2 {
		v := mode(0, count)
		c := 0
		for i := range count {
			if says[i][k] == v {
				c++
			}
		}
		if v != noFootway && float64(c)*step < runLeast {
			v = noFootway
		}
		for i := range count {
			says[i][k] = v
		}
		return
	}
	for _, end := range [][3]int{{0, keep, keep}, {count - keep, count, count - keep - 1}} {
		v := says[end[2]][k]
		if m := mode(end[0], end[1]); v == noFootway && m != noFootway {
			v = m
		}
		for i := end[0]; i < end[1]; i++ {
			says[i][k] = v
		}
	}
}

// groundOf is the ground's roads as the footways meet them: the laid stretches by place, the
// junctions and the squares
type groundOf struct {
	n       *Network
	lines   map[int]*line
	cells   map[[2]int][]int
	most    float64
	reaches map[Kerb][]int
	// the ground's junctions and squares by the squares of footCell their boxes reach
	juncs, squares map[[2]int][]int
}

func (n *Network) groundOf() *groundOf {
	g := &groundOf{n: n, lines: map[int]*line{}, cells: map[[2]int][]int{},
		reaches: map[Kerb][]int{}, juncs: map[[2]int][]int{}, squares: map[[2]int][]int{}}
	for i, r := range n.Reaches {
		g.reaches[r.Kerb] = append(g.reaches[r.Kerb], i)
	}
	boxed := func(into map[[2]int][]int, k int, path []geom.Vec) {
		b := boundsOf(xys(path))
		lo, hi := footKey(b.lo), footKey(b.hi)
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				into[[2]int{x, y}] = append(into[[2]int{x, y}], k)
			}
		}
	}
	for ji, j := range n.Junctions {
		if j.Level == 0 && len(j.Outline) >= 3 {
			boxed(g.juncs, ji, j.Outline)
		}
	}
	for q, sq := range n.Squares {
		boxed(g.squares, q, sq.Outline)
	}
	for si, s := range n.Stretches {
		if s.Level != 0 || s.Inner >= 0 {
			continue
		}
		laid := xys(s.Laid())
		if len(laid) < 2 {
			continue
		}
		l := lineOf(laid)
		if l.total < 0.1 {
			continue
		}
		g.lines[si] = l
		g.most = math.Max(g.most, float64(s.Across.Half()+s.Across.Walk(1)+s.Across.Walk(-1)))
		seen := map[[2]int]bool{}
		for k := 1; k < len(l.pts); k++ {
			a, b := l.pts[k-1], l.pts[k]
			steps := max(1, int(math.Ceil(b.sub(a).len()/(footCell/2))))
			for i := 0; i <= steps; i++ {
				c := footKey(a.add(b.sub(a).mul(float64(i) / float64(steps))))
				if !seen[c] {
					seen[c] = true
					g.cells[c] = append(g.cells[c], si)
				}
			}
		}
	}
	return g
}

// walkAt is how wide a stretch's pavement by its kerb on a side is at a place along its laid
// path: none where the land there has no room for it
func (g *groundOf) walkAt(si int, left bool, along float64) float64 {
	sign := float32(-1)
	if left {
		sign = 1
	}
	w := float64(g.n.Stretches[si].Across.Walk(sign))
	for _, i := range g.reaches[sideKerb(si, left)] {
		r := g.n.Reaches[i]
		if along >= float64(r.From) && along <= float64(r.To) && !r.At(float32(along)).Walk {
			return 0
		}
	}
	return w
}

// stretches calls fn with every laid stretch within reach of a place: how far along its laid
// path the place's foot is and how far off it, to the left where positive
func (g *groundOf) stretches(p xy, reach float64, fn func(si int, along, off float64)) {
	c := footKey(p)
	r := int(math.Ceil(reach/footCell)) + 1
	var seen []int
	for dx := -r; dx <= r; dx++ {
		for dy := -r; dy <= r; dy++ {
			for _, si := range g.cells[[2]int{c[0] + dx, c[1] + dy}] {
				if slices.Contains(seen, si) {
					continue
				}
				seen = append(seen, si)
				along, off := g.lines[si].foot(p)
				if math.Abs(off) <= reach {
					fn(si, along, off)
				}
			}
		}
	}
}

// under is what of the ground's a footway's place lies on, half the footway wide and running
// the way d: a junction's ground, a carriageway, a road's pavement by the kerb as the footway
// runs along it within the least land of it or lies on it, a pedestrian street or a square;
// why it is laid as no footway there, empty where it is, and what its end there meets. A
// footway running along a kerb with no pavement lies on it as far as its middle is off the
// carriageway.
func (g *groundOf) under(p, d xy, half float64) (string, FootEnd) {
	n := g.n
	c := footKey(p)
	for _, q := range g.squares[c] {
		if n.Squares[q].holds(p) {
			e := endOf(OnSquare)
			e.Square = q
			return whySquare, e
		}
	}
	for _, ji := range g.juncs[c] {
		if inside(xys(n.Junctions[ji].Outline), p) {
			e := endOf(OnKerb)
			e.Junction = ji
			return whyJunc, e
		}
	}
	why, at := "", endOf(Loose)
	best := math.Inf(1)
	g.stretches(p, g.most+half+LandLeast+1, func(si int, along, off float64) {
		s := g.n.Stretches[si]
		l := g.lines[si]
		if along < -0.05 || along > l.total+0.05 {
			return
		}
		_, way := l.frame(along)
		runs := math.Abs(way.dot(d)) >= alongCos
		sign := math.Copysign(1, off)
		a, kerb := math.Abs(off), float64(s.Across.Half())
		walk := g.walkAt(si, sign > 0, along)
		e := endOf(OnKerb)
		e.Stretch = si
		w := ""
		switch {
		case s.Highway == pedestrian:
			if a < kerb {
				w, e = whyStreet, endOf(OnStreet)
				e.Stretch = si
			}
		case runs && walk > 0 && a-half < kerb+walk+LandLeast:
			w = whyKerb
		case a < kerb:
			w = whyRoad
		case !runs && walk > 0 && a < kerb+walk:
			w = whyKerb
		}
		if w != "" && a < best {
			best, why, at = a, w, e
		}
	})
	return why, at
}

// footPiece is a piece of a pavement line being laid as a footway: its places, what each end
// meets and whether it was cut there
type footPiece struct {
	line  footLine
	pts   []xy
	ends  [2]FootEnd
	cut   [2]bool
	whys  [2]string
	gone  bool
	ahead [2]*footPiece
}

// footways lays the pavement lines as footways: a line is cut where it lies on what the ground
// keeps for itself, a junction's ground, a carriageway, a road's pavement by the kerb that
// stands for it, a pedestrian street or a square, and ends on that; where three or more meet,
// one runs through and the rest end on its edge, two alike meeting alone are one; an end
// straight on short of what it meets is led on to it
func (n *Network) footways(lines []footLine, t Table) {
	g := n.groundOf()
	var pieces []*footPiece
	for _, fl := range lines {
		pts := densified(fl.pts, footStep)
		whys := make([]string, len(pts))
		ends := make([]FootEnd, len(pts))
		for k := range pts {
			whys[k], ends[k] = g.under(pts[k], wayAt(pts, k), fl.half)
		}
		laid := float32(0)
		account := func(k int, l float32) {
			if fl.flight {
				return
			}
			switch w := whys[k]; w {
			case "":
				laid += l
			case whyKerb:
				n.Walked.Kerbside += l
			default:
				n.Walked.Refused[w] += l
			}
		}
		for k := 1; k < len(pts); k++ {
			l := float32(pts[k].sub(pts[k-1]).len())
			account(k-1, l/2)
			account(k, l/2)
		}
		for a := 0; a < len(pts) && !fl.flight; a++ {
			b := a
			for b < len(pts) && whys[b] == whyKerb {
				b++
			}
			if b-a >= 2 {
				n.Walked.Stood = append(n.Walked.Stood, vecs(pts[a:b]))
			}
			a = b
		}
		before := len(pieces)
		for a := 0; a < len(pts); {
			if whys[a] != "" {
				a++
				continue
			}
			b := a
			for b+1 < len(pts) && whys[b+1] == "" {
				b++
			}
			fp := &footPiece{line: fl, ends: [2]FootEnd{endOf(Loose), endOf(Loose)}}
			run := slices.Clone(pts[a : b+1])
			if a > 0 {
				fp.cut[0], fp.whys[0], fp.ends[0] = true, whys[a-1], ends[a-1]
				run = endAt(run, g.edge(pts[a], pts[a-1], fl.half), true)
			}
			if b+1 < len(pts) {
				fp.cut[1], fp.whys[1], fp.ends[1] = true, whys[b+1], ends[b+1]
				run = endAt(run, g.edge(pts[b], pts[b+1], fl.half), false)
			}
			fp.pts = run
			pieces = append(pieces, fp)
			a = b + 1
		}
		mine := pieces[before:]
		for _, fp := range mine {
			l := float32(lengthOf(fp.pts))
			switch {
			case fp.whys[0] == whyKerb && fp.whys[1] == whyKerb && l < remnant &&
				!fl.flight && n.cornered(fp.ends[0].Stretch, fp.ends[1].Stretch):
				fp.gone = true
				laid -= l
				n.Walked.Kerbside += l
			case l < footLeast:
				fp.gone = true
				laid -= l
				if !fl.flight {
					n.Walked.Refused[whyShort] += l
				}
			}
		}
		if fl.flight {
			continue
		}
		n.Walked.Laid += laid
		if laid <= 0 {
			n.Walked.Gone[mostWhy(whys)]++
		}
	}
	pieces = slices.DeleteFunc(pieces, func(fp *footPiece) bool { return fp.gone })
	for _, fp := range pieces {
		for e := range 2 {
			if fp.whys[e] == whyKerb && fp.ends[e].Stretch >= 0 {
				g.ontoPavement(fp, e)
			}
		}
	}
	pieces = n.throughs(pieces)
	pieces = n.joinFootways(pieces)
	near := newPiecesNear(pieces)
	for _, fp := range pieces {
		for e := range 2 {
			if fp.ahead[e] == nil {
				n.leadOn(g, fp, e, near)
			}
		}
	}
	index := map[*footPiece]int{}
	for _, fp := range pieces {
		if l := lengthOf(fp.pts); l >= footLeast/2 {
			index[fp] = len(n.Footways)
			n.Footways = append(n.Footways, Footway{Path: vecs(fp.pts), Length: float32(l),
				Across: fp.line.across, Line: fp.line.line})
		}
	}
	for fp, f := range index {
		for e := range 2 {
			end := fp.ends[e]
			if o := fp.ahead[e]; o != nil {
				end = endOf(OnFootway)
				if k, ok := index[o]; ok {
					end.Footway = k
				} else {
					end = endOf(Loose)
				}
			}
			if at := fp.pts[(len(fp.pts)-1)*e]; end.Meets == Loose && onEdgeOf(at.vec(), t.Size) {
				end = endOf(OnEdge)
			}
			n.Footways[f].Ends[e] = end
		}
	}
}

// ontoPavement leads a footway's end where the road's pavement by the kerb it runs along begins
// to stand for it onto that pavement's own line, the footway drawn over to it along its last
// onto metres: the two meet end to end across their width
func (g *groundOf) ontoPavement(fp *footPiece, e int) {
	si := fp.ends[e].Stretch
	l, ok := g.lines[si]
	if !ok || len(fp.pts) < 2 {
		return
	}
	pts := fp.pts
	if e == 0 {
		pts = slices.Clone(pts)
		reverse(pts)
	}
	end := pts[len(pts)-1]
	s, off := l.foot(end)
	a := g.n.Stretches[si].Across
	sign := math.Copysign(1, off)
	walk := g.walkAt(si, sign > 0, s)
	at, dir := l.frame(s)
	if walk <= 0 || math.Abs(dir.dot(wayAt(pts, len(pts)-1))) < alongCos {
		return
	}
	shift := at.add(dir.left().mul(sign * (float64(a.Half()) + walk/2))).sub(end)
	total := lengthOf(pts)
	run := 0.0
	for k := len(pts) - 1; k >= 0; k-- {
		if k < len(pts)-1 {
			run += pts[k+1].sub(pts[k]).len()
		}
		if run >= onto {
			break
		}
		pts[k] = pts[k].add(shift.mul(1 - run/math.Min(onto, total)))
	}
	if e == 0 {
		reverse(pts)
	}
	fp.pts = pts
}

// cornered reports whether two stretches are two roads turning a corner: neither the same nor
// two of one road joined end to end
func (n *Network) cornered(a, b int) bool {
	if a == b || a < 0 || b < 0 {
		return false
	}
	for _, p := range n.Stretches[a].Places {
		if slices.Contains(n.Stretches[b].Places[:], p) && n.Places[p].Kind == Joint {
			return false
		}
	}
	return true
}

// endAt puts a path's end, its first where first, at a place: in the end's stead where the two
// lie nearer than a footStep's tenth, so no two of its places all but coincide
func endAt(path []xy, at xy, first bool) []xy {
	k := len(path) - 1
	if first {
		k = 0
	}
	if path[k].sub(at).len() < footStep/10 {
		path[k] = at
		return path
	}
	if first {
		return append([]xy{at}, path...)
	}
	return append(path, at)
}

// mostWhy is the reason most of a line's places give for laying it as no footway
func mostWhy(whys []string) string {
	c := map[string]int{}
	for _, w := range whys {
		if w != "" {
			c[w]++
		}
	}
	best := whyShort
	for _, w := range slices.Sorted(maps.Keys(c)) {
		if c[w] > c[best] {
			best = w
		}
	}
	return best
}

// densified is a path with a point at least every step along it
func densified(pts []xy, step float64) []xy {
	out := []xy{pts[0]}
	for k := 1; k < len(pts); k++ {
		a, b := pts[k-1], pts[k]
		m := int(math.Ceil(b.sub(a).len() / step))
		for i := 1; i < m; i++ {
			out = append(out, a.add(b.sub(a).mul(float64(i)/float64(m))))
		}
		out = append(out, b)
	}
	return out
}

// wayAt is the way a path runs at its k-th point
func wayAt(pts []xy, k int) xy {
	a, b := pts[max(0, k-1)], pts[min(len(pts)-1, k+1)]
	return b.sub(a).unit()
}

// edge is where between a place of a footway laid and the next not laid the footway stops: the
// last place laid as the ground has it, to within meetTight
func (g *groundOf) edge(in, out xy, half float64) xy {
	d := out.sub(in).unit()
	for range 40 {
		if out.sub(in).len() < meetTight {
			break
		}
		m := in.add(out).mul(0.5)
		if w, _ := g.under(m, d, half); w == "" {
			in = m
		} else {
			out = m
		}
	}
	return in
}

// throughs meets the footways that share a place three or more: one runs through, the line
// passing it or the two ends most nearly opposite, and the others end on its edge
func (n *Network) throughs(pieces []*footPiece) []*footPiece {
	for range 6 {
		type use struct {
			p *footPiece
			k int
		}
		at := map[point][]use{}
		var keys []point
		for _, fp := range pieces {
			for k, q := range fp.pts {
				pk := pointOf(q)
				if len(at[pk]) == 0 {
					keys = append(keys, pk)
				}
				at[pk] = append(at[pk], use{fp, k})
			}
		}
		slices.SortFunc(keys, func(a, b point) int {
			if a[0] != b[0] {
				return int(a[0] - b[0])
			}
			return int(a[1] - b[1])
		})
		changed := false
		gone := map[*footPiece]bool{}
		var more []*footPiece
		for _, key := range keys {
			us := at[key]
			deg := 0
			for _, u := range us {
				if u.k == 0 || u.k == len(u.p.pts)-1 {
					deg++
				} else {
					deg += 2
				}
			}
			if deg < 3 {
				continue
			}
			busy := false
			for _, u := range us {
				busy = busy || gone[u.p]
			}
			if busy {
				changed = true
				continue
			}
			here := us[0].p.pts[us[0].k]
			var through []xy
			var by *footPiece
			keep := map[*footPiece]bool{}
			for _, u := range us {
				if u.k != 0 && u.k != len(u.p.pts)-1 {
					through, by, keep[u.p] = u.p.pts, u.p, true
					break
				}
			}
			if through == nil {
				away := func(u use) xy {
					q := u.p.pts
					if u.k == 0 {
						return q[1].sub(q[0]).unit()
					}
					return q[len(q)-2].sub(q[len(q)-1]).unit()
				}
				best, bi, bj := 2.0, -1, -1
				for i := range us {
					for j := i + 1; j < len(us); j++ {
						if us[i].p == us[j].p {
							continue
						}
						if d := away(us[i]).dot(away(us[j])); d < best {
							best, bi, bj = d, i, j
						}
					}
				}
				if bi < 0 {
					continue
				}
				keep[us[bi].p], keep[us[bj].p] = true, true
				through = []xy{here.add(away(us[bi]).mul(20)), here, here.add(away(us[bj]).mul(20))}
				by = us[bi].p
			}
			edge := 0.0
			for p := range keep {
				edge = math.Max(edge, p.line.half)
			}
			l := lineOf(through)
			clear := func(q xy) bool {
				_, off := l.foot(q)
				return math.Abs(off) >= edge
			}
			for _, u := range us {
				if keep[u.p] {
					continue
				}
				gone[u.p], changed = true, true
				var cuts [][2]int
				switch last := len(u.p.pts) - 1; {
				case u.k == 0:
					cuts = [][2]int{{0, last}}
				case u.k == last:
					cuts = [][2]int{{0, last}}
				default:
					cuts = [][2]int{{0, u.k}, {u.k, last}}
				}
				for _, c := range cuts {
					np := &footPiece{line: u.p.line, ends: u.p.ends, cut: u.p.cut, whys: u.p.whys,
						ahead: u.p.ahead}
					np.pts = slices.Clone(u.p.pts[c[0] : c[1]+1])
					e := 1
					if c[0] == u.k {
						e = 0
					}
					q := trimmedBy(np.pts, e == 0, clear)
					flight := np.line.flight
					if !flight {
						n.Walked.Stood = append(n.Walked.Stood, vecs(np.pts))
					}
					if len(q) < 2 || lengthOf(q) < footLeast {
						if !flight {
							n.Walked.Refused[whyFootway] += float32(lengthOf(np.pts))
							n.Walked.Laid -= float32(lengthOf(np.pts))
						}
						continue
					}
					if cutLen := lengthOf(np.pts) - lengthOf(q); !flight {
						n.Walked.Refused[whyFootway] += float32(cutLen)
						n.Walked.Laid -= float32(cutLen)
					}
					np.pts = q
					np.ends[e], np.cut[e], np.whys[e], np.ahead[e] = endOf(Loose), true, "", by
					more = append(more, np)
				}
			}
		}
		if !changed {
			break
		}
		pieces = slices.DeleteFunc(pieces, func(fp *footPiece) bool { return gone[fp] })
		pieces = append(pieces, more...)
	}
	return pieces
}

// trimmedBy is a path cut back from an end until clear says its end stands free, its end put
// on where it does to within meetTight; nil where it never does
func trimmedBy(p []xy, atStart bool, clear func(xy) bool) []xy {
	l := lineOf(p)
	at := func(s float64) xy {
		if !atStart {
			s = l.total - s
		}
		return l.point(s)
	}
	for s := 0.0; s < l.total; s += 0.25 {
		if !clear(at(s)) {
			continue
		}
		lo, hi := math.Max(0, s-0.25), s
		for hi-lo > meetTight {
			if m := (lo + hi) / 2; clear(at(m)) {
				hi = m
			} else {
				lo = m
			}
		}
		if atStart {
			return l.between(hi, l.total)
		}
		return l.between(0, l.total-hi)
	}
	return nil
}

// joinFootways joins two footways alike whose ends alone meet at a place into one, and has
// two of another cross-section meeting so end on each other
func (n *Network) joinFootways(pieces []*footPiece) []*footPiece {
	for joined := true; joined; {
		joined = false
		type use struct {
			p *footPiece
			e int
		}
		at := map[point][]use{}
		inner := map[point]bool{}
		for _, fp := range pieces {
			for k, q := range fp.pts {
				if k > 0 && k < len(fp.pts)-1 {
					inner[pointOf(q)] = true
				}
			}
			for e := range 2 {
				if fp.ahead[e] == nil && !fp.cut[e] {
					k := pointOf(fp.pts[(len(fp.pts)-1)*e])
					at[k] = append(at[k], use{fp, e})
				}
			}
		}
		keys := slices.SortedFunc(maps.Keys(at), func(a, b point) int {
			if a[0] != b[0] {
				return int(a[0] - b[0])
			}
			return int(a[1] - b[1])
		})
		for _, k := range keys {
			us := at[k]
			if len(us) != 2 || inner[k] || us[0].p == us[1].p {
				continue
			}
			a, b := us[0], us[1]
			if !a.p.line.across.same(b.p.line.across) {
				a.p.ahead[a.e], b.p.ahead[b.e] = b.p, a.p
				continue
			}
			pa, pb := slices.Clone(a.p.pts), slices.Clone(b.p.pts)
			ea, eb := a.p.ends, b.p.ends
			ca, cb := a.p.cut, b.p.cut
			wa, wb := a.p.whys, b.p.whys
			ha, hb := a.p.ahead, b.p.ahead
			if a.e == 0 {
				reverse(pa)
				ea[0], ea[1] = ea[1], ea[0]
				ca[0], ca[1] = ca[1], ca[0]
				wa[0], wa[1] = wa[1], wa[0]
				ha[0], ha[1] = ha[1], ha[0]
			}
			if b.e == 1 {
				reverse(pb)
				eb[0], eb[1] = eb[1], eb[0]
				cb[0], cb[1] = cb[1], cb[0]
				wb[0], wb[1] = wb[1], wb[0]
				hb[0], hb[1] = hb[1], hb[0]
			}
			fp := &footPiece{line: a.p.line, pts: append(pa, pb[1:]...),
				ends: [2]FootEnd{ea[0], eb[1]}, cut: [2]bool{ca[0], cb[1]},
				whys: [2]string{wa[0], wb[1]}, ahead: [2]*footPiece{ha[0], hb[1]}}
			for _, o := range pieces {
				for e := range 2 {
					if o.ahead[e] == a.p || o.ahead[e] == b.p {
						o.ahead[e] = fp
					}
				}
			}
			pieces = slices.DeleteFunc(pieces, func(o *footPiece) bool {
				return o == a.p || o == b.p
			})
			pieces = append(pieces, fp)
			joined = true
			break
		}
	}
	return pieces
}

// leadOn leads a footway's end not yet on what it meets straight on to what lies there within
// meetReach: a carriageway, the pavement a road keeps by its kerb, a junction's ground, a
// pedestrian street, a square or another footway
func (n *Network) leadOn(g *groundOf, fp *footPiece, e int, near *piecesNear) {
	pts := fp.pts
	if e == 0 {
		pts = slices.Clone(pts)
		reverse(pts)
	}
	at := pts[len(pts)-1]
	prev := pts[len(pts)-2]
	for k := len(pts) - 2; k > 0 && at.sub(prev).len() < 1; k-- {
		prev = pts[k-1]
	}
	out := at.sub(prev).unit()
	hit := func(q xy) (FootEnd, *footPiece, bool) {
		if end, ok := g.on(q); ok {
			return end, nil, true
		}
		for _, o := range near.at(q) {
			if o == fp {
				continue
			}
			ol := near.line(o)
			s, off := ol.foot(q)
			if s > 0.05 && s < ol.total-0.05 && math.Abs(off) < o.line.half {
				return endOf(OnFootway), o, true
			}
		}
		return FootEnd{}, nil, false
	}
	if _, _, ok := hit(at.add(out.mul(0.05))); ok {
		return
	}
	for d := 0.25; d <= meetReach; d += 0.25 {
		end, o, ok := hit(at.add(out.mul(d)))
		if !ok {
			continue
		}
		lo, hi := d-0.25, d
		for hi-lo > meetTight {
			m := (lo + hi) / 2
			if _, _, ok := hit(at.add(out.mul(m))); ok {
				hi = m
			} else {
				lo = m
			}
		}
		fp.pts = endAt(fp.pts, at.add(out.mul(hi)), e == 0)
		near.moved(fp)
		fp.ends[e], fp.ahead[e] = end, o
		return
	}
}

// piecesNear are the footways' pieces by the squares of footCell they reach, within their half
// width, each with its line, met in the order of the pieces as they are led on
type piecesNear struct {
	order map[*footPiece]int
	cells map[[2]int][]*footPiece
	lines map[*footPiece]*line
}

func newPiecesNear(pieces []*footPiece) *piecesNear {
	p := &piecesNear{order: map[*footPiece]int{}, cells: map[[2]int][]*footPiece{},
		lines: map[*footPiece]*line{}}
	for k, fp := range pieces {
		p.order[fp] = k
		p.moved(fp)
	}
	return p
}

// moved notes a piece's line anew, its points changed
func (p *piecesNear) moved(fp *footPiece) {
	delete(p.lines, fp)
	b := boundsOf(fp.pts)
	h := xy{fp.line.half, fp.line.half}
	lo, hi := footKey(b.lo.sub(h)), footKey(b.hi.add(h))
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			c := [2]int{x, y}
			if !slices.Contains(p.cells[c], fp) {
				i, _ := slices.BinarySearchFunc(p.cells[c], fp, func(a, b *footPiece) int {
					return p.order[a] - p.order[b]
				})
				p.cells[c] = slices.Insert(p.cells[c], i, fp)
			}
		}
	}
}

// at are the pieces whose lines may lie within their half width of a place, in their order
func (p *piecesNear) at(q xy) []*footPiece { return p.cells[footKey(q)] }

func (p *piecesNear) line(fp *footPiece) *line {
	l, ok := p.lines[fp]
	if !ok {
		l = lineOf(fp.pts)
		p.lines[fp] = l
	}
	return l
}

// on is what of the ground's own a place lies on: a junction's ground, a carriageway, the
// pavement a road keeps by its kerb, a pedestrian street or a square, as a footway's end meets
// it there
func (g *groundOf) on(p xy) (FootEnd, bool) {
	n := g.n
	c := footKey(p)
	for _, q := range g.squares[c] {
		if n.Squares[q].holds(p) {
			e := endOf(OnSquare)
			e.Square = q
			return e, true
		}
	}
	for _, ji := range g.juncs[c] {
		if inside(xys(n.Junctions[ji].Outline), p) {
			e := endOf(OnKerb)
			e.Junction = ji
			return e, true
		}
	}
	found, at := false, endOf(Loose)
	g.stretches(p, g.most+1, func(si int, along, off float64) {
		s := n.Stretches[si]
		if found || along < 0 || along > g.lines[si].total {
			return
		}
		a, kerb := math.Abs(off), float64(s.Across.Half())
		switch {
		case s.Highway == pedestrian && a < kerb:
			found, at = true, endOf(OnStreet)
		case a < kerb+g.walkAt(si, off > 0, along):
			found, at = true, endOf(OnKerb)
		default:
			return
		}
		at.Stretch = si
	})
	return at, found
}
