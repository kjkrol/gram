package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// On is a network's roads on the ground's level as its ground draws them, in metres: each
// stretch between its junctions' end lines a bed, each junction a hub with a bed round each
// of its corners, all at heights of their own.
type On struct {
	Beds []Bed
	Hubs []Hub
}

// Bed is a strip of road as it is drawn: its bands across, from its right edge to its left,
// and its sections in the order it runs.
type Bed struct {
	// Stretch is the stretch it is, Junction the junction whose corner it runs round; -1 the
	// one it is not.
	Stretch  int
	Junction int
	Bands    []Band
	Sections []Section
	// Banked says whether the ground meets it past its right edge and its left, a bank
	// standing there; Kerbs how far its edge stands over what it is joined to where none does.
	Banked [2]bool
	Kerbs  [2]float32
	// Capped says whether the ground meets it past its first section and its last, where it
	// ends at no junction and goes on to no other level.
	Capped [2]bool
}

// Section is a bed's cross-section: where its bands' edges stand from its right to its left,
// the height its carriageway stands at there, level across, and the ways out past its edges.
type Section struct {
	At     []geom.Vec
	Height float32
	Out    [2]geom.Vec
	// Lifts is how far over the carriageway each band stands there, where a bed's bands rise
	// or sink along it; nil, each band's own Lift.
	Lifts []float32
}

// How far apart a bed's sections stand along it at the most, how many times its heights are
// evened along it, and how far a corner's bed may run past its kerb before its outer edge
// folds, all metres but the count.
const (
	bedApart = 8.0
	bedEven  = 3
	bedLeast = 0.5
)

// OnGround is what of a network lies on the ground's level, over a ground: a stretch at the
// ground's height evened along its line, level across, a junction's ground between its arms'
// ends, and a road going on to another level at that level's height there.
func OnGround(n *roads.Network, ground func(geom.Vec) float32, off *Off) *On {
	o := &On{}
	g := graded(ground)
	ends := map[roads.End]float32{}
	for si := range n.Stretches {
		b, ok := bedOf(n, si, g, off)
		if !ok {
			continue
		}
		ends[roads.End{Stretch: si, First: true}] = b.Sections[0].Height
		ends[roads.End{Stretch: si}] = b.Sections[len(b.Sections)-1].Height
		o.Beds = append(o.Beds, b)
	}
	for ji := range n.Junctions {
		j := &n.Junctions[ji]
		if j.Level != 0 || j.Refused != "" || len(j.Outline) < 3 || len(j.Arms) == 0 {
			continue
		}
		corners, outline := cornersOf(j)
		h := Hub{Junction: ji, Outline: outline}
		for _, is := range j.Islands {
			h.Islands = append(h.Islands, vecs(thinned(xys(is), true)))
		}
		if h.Middle = fanOf(h.Outline, h.Islands); len(h.Middle) == 0 {
			continue
		}
		for _, is := range h.Islands {
			h.Isles = append(h.Isles, cutOf(is, nil)...)
		}
		for _, a := range j.Arms {
			h.Kerb = max(h.Kerb, n.Stretches[a.End.Stretch].Across.Kerb)
			height, ok := ends[a.End]
			if !ok {
				height = g(xyOf(n.Places[a.Place].At))
			}
			h.Lines = append(h.Lines, a.Line)
			h.Heights = append(h.Heights, height)
		}
		h.lo, h.hi = box(xys(j.Outline), holdBeyond)
		for ci := range j.Corners {
			if b, ok := cornerOf(n, j, ci, corners[ci], &h); ok {
				o.Beds = append(o.Beds, b)
			}
		}
		o.Hubs = append(o.Hubs, h)
	}
	return o
}

// how far a kerb drawn may lie from the kerb as the network tells it, metres
const kerbWithin = 0.02

// thinned is a path with the places left out that lie within kerbWithin of the line through
// those kept, its ends kept, a ring's first place its end
func thinned(path []xy, ring bool) []xy {
	if ring && len(path) > 1 && path[0].sub(path[len(path)-1]).len() > 1e-9 {
		path = append(slices.Clone(path), path[0])
	}
	if len(path) < 3 {
		return path
	}
	keep := make([]bool, len(path))
	keep[0], keep[len(path)-1] = true, true
	var cut func(a, b int)
	cut = func(a, b int) {
		far, at := kerbWithin, -1
		for k := a + 1; k < b; k++ {
			if d := segDist(path[k], path[a], path[b]); d > far {
				far, at = d, k
			}
		}
		if at >= 0 {
			keep[at] = true
			cut(a, at)
			cut(at, b)
		}
	}
	if ring {
		// a ring's two ends are one place: cut it at the place farthest from it first
		far, at := 0.0, len(path)/2
		for k := 1; k+1 < len(path); k++ {
			if d := path[k].sub(path[0]).len(); d > far {
				far, at = d, k
			}
		}
		keep[at] = true
		cut(0, at)
		cut(at, len(path)-1)
	} else {
		cut(0, len(path)-1)
	}
	var out []xy
	for k, p := range path {
		if keep[k] {
			out = append(out, p)
		}
	}
	if ring {
		out = out[:len(out)-1]
	}
	return out
}

// cornersOf are a junction's corners' kerbs thinned and the outline they make with its arms'
// end lines between; the junction's own outline and kerbs where the two do not agree
func cornersOf(j *roads.Junction) ([][]xy, []geom.Vec) {
	corners := make([][]xy, len(j.Corners))
	var outline []geom.Vec
	for ci, c := range j.Corners {
		corners[ci] = thinned(xys(c.Path), false)
		for _, p := range corners[ci] {
			if n := len(outline); n == 0 || outline[n-1] != p.vec() {
				outline = append(outline, p.vec())
			}
		}
	}
	if n := len(outline); n > 1 && outline[0] == outline[n-1] {
		outline = outline[:n-1]
	}
	whole, made := math.Abs(ringArea(j.Outline)), math.Abs(ringArea(outline))
	if len(outline) < 3 || math.Abs(whole-made) > 0.02*whole {
		for ci, c := range j.Corners {
			corners[ci] = xys(c.Path)
		}
		return corners, j.Outline
	}
	return corners, outline
}

// fanOf is a ring as triangles round the place deepest within it, where every corner of it is
// seen from there and no hole lies in it: a ground of even triangles shades evenly. Else the
// ring cut into ears.
func fanOf(ring []geom.Vec, holes [][]geom.Vec) [][3]geom.Vec {
	poly := xys(ring)
	if len(holes) > 0 || len(poly) < 3 {
		return cutOf(ring, holes)
	}
	mid := inmost(poly)
	for i, p := range poly {
		for k, a := range poly {
			b := poly[(k+1)%len(poly)]
			if k == i || (k+1)%len(poly) == i {
				continue
			}
			// the way from the middle to a corner must cross no edge of the ring
			d1 := b.sub(a).cross(mid.sub(a))
			d2 := b.sub(a).cross(p.sub(a))
			d3 := p.sub(mid).cross(a.sub(mid))
			d4 := p.sub(mid).cross(b.sub(mid))
			if d1*d2 < 0 && d3*d4 < 0 {
				return cutOf(ring, holes)
			}
		}
	}
	out := make([][3]geom.Vec, 0, len(ring))
	for i := range ring {
		out = append(out, [3]geom.Vec{mid.placed(), ring[i], ring[(i+1)%len(ring)]})
	}
	return out
}

// bandsOf are a cross-section's strips as a bed's bands, from its right to its left, and
// where their edges stand across it
func bandsOf(a roads.Across) ([]Band, []float64) {
	strips := slices.Clone(a.Strips)
	slices.SortFunc(strips, func(p, q roads.Strip) int { return cmpFloat(p.Offset, q.Offset) })
	var bands []Band
	for _, st := range strips {
		if st.Width < 0.01 {
			continue
		}
		k := kindOf(st.Kind)
		raised := lift(k, a.Kerb)
		// a verge with no pavement on its side is the road's shoulder, level with its lanes
		if k == Verge && !a.Paved(st.Offset) {
			raised = 0
		}
		bands = append(bands, Band{Kind: k, From: st.Offset - st.Width/2,
			To: st.Offset + st.Width/2, Lift: raised})
	}
	if len(bands) == 0 {
		return nil, nil
	}
	edges := []float64{float64(bands[0].From)}
	for k := 1; k < len(bands); k++ {
		edges = append(edges, float64(bands[k-1].To+bands[k].From)/2)
	}
	return bands, append(edges, float64(bands[len(bands)-1].To))
}

// bedOf is a stretch of the ground as a bed, false for one off the ground, within a junction
// or with nothing left between its end lines
func bedOf(n *roads.Network, si int, g func(xy) float32, off *Off) (Bed, bool) {
	s := &n.Stretches[si]
	if s.Level != 0 || s.Inner >= 0 {
		return Bed{}, false
	}
	laid := s.Laid()
	if len(laid) < 2 {
		return Bed{}, false
	}
	l := lineOf(xys(laid))
	bands, edges := bandsOf(s.Across)
	if l.total < bedLeast || len(l.pts) < 2 || len(bands) == 0 {
		return Bed{}, false
	}
	b := Bed{Stretch: si, Junction: -1, Bands: bands, Banked: [2]bool{true, true}}
	var along []float64
	for k := 1; k < len(l.pts); k++ {
		seg := l.at[k] - l.at[k-1]
		parts := max(1, int(math.Ceil(seg/bedApart)))
		for q := range parts {
			along = append(along, l.at[k-1]+seg*float64(q)/float64(parts))
		}
	}
	along = append(along, l.total)
	heights := make([]float64, len(along))
	for i, a := range along {
		heights[i] = float64(g(l.point(a)))
	}
	for range bedEven {
		prev := heights[0]
		for i := 1; i+1 < len(heights); i++ {
			was := heights[i]
			heights[i] = (prev + 2*was + heights[i+1]) / 4
			prev = was
		}
	}
	if off != nil {
		for ci := range off.Cuts {
			c := &off.Cuts[ci]
			if c.Stretch != si {
				continue
			}
			for i, a := range along {
				heights[i] -= float64(c.lowering(a + float64(s.Set[0])))
			}
		}
	}
	for i, a := range along {
		at, dir := l.frame(a)
		left := dir.left()
		sec := Section{Height: float32(heights[i]),
			Out: [2]geom.Vec{left.mul(-1).vec(), left.vec()}}
		for _, e := range edges {
			sec.At = append(sec.At, at.add(left.mul(e)).placed())
		}
		b.Sections = append(b.Sections, sec)
	}
	for e, first := range [2]bool{true, false} {
		line, ok := armLineOf(n, roads.End{Stretch: si, First: first})
		if !ok {
			b.Capped[e] = len(n.Places[s.Places[e]].Onward) == 0
			continue
		}
		k := 0
		if e == 1 {
			k = len(b.Sections) - 1
		}
		b.Sections[k] = onLine(b.Sections[k], line, edges, float64(s.Across.Half()))
	}
	return b, true
}

// armLineOf is the end line of the arm a stretch's end is of its junction, false for an end
// at none
func armLineOf(n *roads.Network, e roads.End) ([2]geom.Vec, bool) {
	s := &n.Stretches[e.Stretch]
	pi := s.Places[1]
	if e.First {
		pi = s.Places[0]
	}
	ji := n.Places[pi].Junction
	if ji < 0 {
		return [2]geom.Vec{}, false
	}
	for _, a := range n.Junctions[ji].Arms {
		if a.End == e {
			return a.Line, true
		}
	}
	return [2]geom.Vec{}, false
}

// onLine is a section laid on an arm's end line, the carriageway's edges at the line's ends,
// so the bed ends on the junction's outline to a corner
func onLine(sec Section, line [2]geom.Vec, edges []float64, half float64) Section {
	a, b := xyOf(line[0]), xyOf(line[1])
	left := xyOf(sec.Out[1])
	if b.sub(a).dot(left) < 0 {
		a, b = b, a
	}
	way := b.sub(a)
	if way.len() < 1e-6 || half <= 0 {
		return sec
	}
	mid, unit := a.add(way.mul(0.5)), way.unit()
	scale := way.len() / (2 * half)
	for k, e := range edges {
		// between the kerbs the edges keep their shares of the line, past them their widths
		at := mid.add(unit.mul(e * scale))
		if math.Abs(e) > half {
			at = mid.add(unit.mul(math.Copysign(way.len()/2+math.Abs(e)-half, e)))
		}
		sec.At[k] = at.placed()
	}
	sec.Out = [2]geom.Vec{unit.mul(-1).vec(), unit.vec()}
	return sec
}

// pastKerb are an arm's bands past its kerb on a side, outwards, the left where side > 0
func pastKerb(a roads.Across, side float64) []Band {
	bands, _ := bandsOf(a)
	half := a.Half()
	var out []Band
	for _, b := range bands {
		if mid := float64(b.From+b.To) / 2; mid*side > float64(half) {
			out = append(out, b)
		}
	}
	if side < 0 {
		slices.Reverse(out)
	}
	return out
}

// cornerOf is the bed round a junction's corner: what its two arms keep past their kerbs led
// from the one's end to the other's along the corner's kerb, false where neither keeps
// anything there
func cornerOf(n *roads.Network, j *roads.Junction, ci int, path []xy, h *Hub) (Bed, bool) {
	c := j.Corners[ci]
	if len(path) < 2 || c.From >= len(j.Arms) || c.To >= len(j.Arms) {
		return Bed{}, false
	}
	var sides [2][]Band
	var outs [2]xy
	for e, ai := range [2]int{c.From, c.To} {
		arm := j.Arms[ai]
		a, b := xyOf(arm.Line[0]), xyOf(arm.Line[1])
		at := path[0]
		if e == 1 {
			at = path[len(path)-1]
		}
		// the corner stands at one end of the arm's line: the way out is from the other
		if at.sub(a).len() > at.sub(b).len() {
			a, b = b, a
		}
		outs[e] = a.sub(b).unit()
		s := &n.Stretches[arm.End.Stretch]
		l := lineOf(xys(s.Path))
		_, side := l.foot(at)
		sides[e] = pastKerb(s.Across, math.Copysign(1, side))
	}
	// the two arms' bands by kind, outwards as a road lays them: the green behind a kerb, the
	// pavement, the verge; one an arm lacks runs out to nothing at its end
	rank := func(k Kind) int {
		switch k {
		case Green:
			return 0
		case Pavement:
			return 1
		case Verge:
			return 2
		}
		return 3
	}
	var kinds []Band
	for _, side := range sides {
		for _, band := range side {
			if !slices.ContainsFunc(kinds, func(o Band) bool { return o.Kind == band.Kind }) {
				kinds = append(kinds, band)
			}
		}
	}
	slices.SortStableFunc(kinds, func(p, q Band) int { return rank(p.Kind) - rank(q.Kind) })
	count := len(kinds)
	b := Bed{Stretch: -1, Junction: h.Junction, Banked: [2]bool{true, false}}
	if count == 0 {
		// nothing past the kerb: the ground meets the junction's own edge
		for i, p := range path {
			var dir xy
			switch i {
			case 0:
				dir = path[1].sub(p)
			case len(path) - 1:
				dir = p.sub(path[i-1])
			default:
				dir = path[i+1].sub(path[i-1])
			}
			out := dir.unit().left().mul(-1)
			b.Sections = append(b.Sections, Section{At: []geom.Vec{p.placed()},
				Height: h.Height(p.placed()), Out: [2]geom.Vec{out.vec(), out.mul(-1).vec()}})
		}
		return b, true
	}
	for k := count - 1; k >= 0; k-- {
		b.Bands = append(b.Bands, Band{Kind: kinds[k].Kind, Lift: kinds[k].Lift})
	}
	// each arm's width and lift of every band; one it lacks stands as the other's does
	told := func(e int) (w, lifts []float64) {
		w, lifts = make([]float64, count), make([]float64, count)
		for k, kind := range kinds {
			lifts[k] = math.NaN()
			for _, band := range sides[e] {
				if band.Kind == kind.Kind {
					w[k] = math.Abs(float64(band.To - band.From))
					lifts[k] = float64(band.Lift)
				}
			}
		}
		return w, lifts
	}
	from, liftFrom := told(0)
	to, liftTo := told(1)
	for k := range count {
		if math.IsNaN(liftFrom[k]) {
			liftFrom[k] = liftTo[k]
		}
		if math.IsNaN(liftTo[k]) {
			liftTo[k] = liftFrom[k]
		}
	}
	b.Kerbs[1] = float32(math.Max(liftFrom[0], liftTo[0]))
	l := lineOf(path)
	if len(l.pts) < 2 {
		return Bed{}, false
	}
	for i, p := range l.pts {
		t := l.at[i] / l.total
		var dir xy
		switch i {
		case 0:
			dir = l.pts[1].sub(p)
		case len(l.pts) - 1:
			dir = p.sub(l.pts[i-1])
		default:
			dir = l.pts[i+1].sub(l.pts[i-1])
		}
		out := dir.unit().left().mul(-1)
		if i == 0 {
			out = outs[0]
		} else if i == len(l.pts)-1 {
			out = outs[1]
		}
		sec := Section{Height: h.Height(p.vec()), Out: [2]geom.Vec{out.vec(), out.mul(-1).vec()}}
		reach := make([]float64, count+1)
		for k := range count {
			reach[k+1] = reach[k] + from[k] + (to[k]-from[k])*t
		}
		for k := count; k >= 0; k-- {
			sec.At = append(sec.At, p.add(out.mul(reach[k])).placed())
		}
		for k := count - 1; k >= 0; k-- {
			sec.Lifts = append(sec.Lifts, float32(liftFrom[k]+(liftTo[k]-liftFrom[k])*t))
		}
		b.Sections = append(b.Sections, sec)
	}
	unfold(&b, l)
	return b, true
}

// unfold gathers a corner's bed's edges that run back along its kerb, where the corner turns
// tighter than the bed is wide, at the place its two ends' edges would meet
func unfold(b *Bed, l *line) {
	n := len(b.Sections)
	if n < 3 {
		return
	}
	first, last := b.Sections[0], b.Sections[n-1]
	for k := 0; k+1 < len(first.At); k++ {
		folded := false
		for i := 1; i < n; i++ {
			run := l.pts[i].sub(l.pts[i-1])
			edge := xyOf(b.Sections[i].At[k]).sub(xyOf(b.Sections[i-1].At[k]))
			folded = folded || run.dot(edge) < 0
		}
		if !folded {
			continue
		}
		// the edge's own ways off the two ends: along the kerb as it leaves and comes
		a, da := xyOf(first.At[k]), l.pts[1].sub(l.pts[0]).unit()
		c, dc := xyOf(last.At[k]), l.pts[n-2].sub(l.pts[n-1]).unit()
		at := a.add(c).mul(0.5)
		if d := da.cross(dc); math.Abs(d) > 1e-3 {
			at = a.add(da.mul(c.sub(a).cross(dc) / d))
		}
		for i := 1; i+1 < n; i++ {
			b.Sections[i].At[k] = at.placed()
		}
	}
}
