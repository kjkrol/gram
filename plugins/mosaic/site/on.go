package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// On is a network's roads on the ground's level as its ground draws them, in metres: each
// stretch between its junctions' end lines a bed, each junction a hub with a bed round each
// of its corners, all at heights of their own.
type On struct {
	Beds []Bed
	Hubs []Hub
	// Plazas are the squares and the car parks on the ground, and the ground under each of
	// Buildings, the buildings standing on it.
	Plazas    []Plaza
	Buildings []mapfile.Footprint
	// Terraces are the platforms the ground round Buildings lies on and Aprons the narrow
	// pockets of open ground between them and the roads, where Terrace laid them.
	Terraces []Terrace
	Aprons   []Apron
	// what Terrace worked out, kept to lay the terraces anew where the roads change, and the open
	// ground's banks to the platforms it laid
	kept  *Terraced
	banks *terraceBanks
	foots *laying
	// the surface the ground lies on by the roads
	tied *span
}

// Bed is a strip of road as it is drawn: its bands across, from its right edge to its left,
// and its sections in the order it runs.
type Bed struct {
	// Stretch is the stretch it is, Junction the junction whose corner it runs round; -1 the
	// one it is not.
	Stretch  int
	Junction int
	// Footway is the footway of the network it is, a flight of steps among them; -1, none.
	Footway  int
	Bands    []Band
	Sections []Section
	// Banked says whether the ground meets it past its right edge and its left, a bank
	// standing there; Kerbs how far its edge stands over what it is joined to where none does.
	Banked [2]bool
	Kerbs  [2]float32
	// Capped says whether the ground meets it past its first section and its last, where it
	// ends at no junction and goes on to no other level.
	Capped [2]bool
	// Faced says whether its first section and its last stand at a tube's mouth, the ground
	// over the tube standing up past them: a cutting's banks end on a face there.
	Faced [2]bool
	// Zebras are the pedestrian crossings on it, in the order it runs.
	Zebras []Zebra
	// alongside says at each section of a footway's bed which side of it, 0 its right, 1 its
	// left, a street lies on whose cross-section it is a part of there; -1, nil, none
	alongside []int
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
	// Tilts is how far over its height the section stands at each of its places, where it
	// lies as the edge it stands on does; nil, level across.
	Tilts []float32
	// how much of it lies as a plaza's plane by the plaza, 0 to 1
	flat float32
	// whether a footway's lies whole on the surface the kerbs and the squares span
	trodden bool
}

// Tilt is how far over its height the section stands at a place of it.
func (s *Section) Tilt(j int) float32 {
	if j < len(s.Tilts) {
		return s.Tilts[j]
	}
	return 0
}

// How far apart a bed's sections stand along it at the most, how many times its heights are
// evened along it, the least a bed or a section of one is long, and the steepest a bed
// climbs along its line where the ground under it is steeper, cut into it and banked up over
// it by halves: all metres but the count and the climb, a rise a metre along.
const (
	bedApart = 8.0
	bedEven  = 3
	bedLeast = 0.5
	bedGrade = 0.12
	// how far along a corner's kerb its bands are led from the one arm's to the other's
	cornerLead = 12.0
	// how near the line across a road going on a corner's place lies to be on it
	onwardWithin = 0.3
)

// OnGround is what of a network lies on the ground's level, over a ground: a stretch at the
// ground's height evened along its line, level across, a junction's ground the plane nearest
// its arms' ends, and a road going on to another level at that level's height there. A deck of
// off leaving a junction of the ground is levelled across at that end.
func OnGround(n *roads.Network, ground func(geom.Vec) float32, off *Off) *On {
	o := &On{}
	g := graded(ground)
	ends := map[roads.End]float32{}
	for si := range n.Stretches {
		if b, ok := bedOf(n, si, g, off); ok {
			o.Beds = append(o.Beds, b)
		}
	}
	r := &rims{by: map[[2]int32][]rim{}}
	for i := range o.Beds {
		r.road(&o.Beds[i])
	}
	o.plazas(n, ground, r)
	o.seated(n, ground, off, nil)
	// the junctions' planes move their arms' ends, which the plazas beside them lie by
	planes := o.planed(n, off)
	if len(planes) > 0 && len(o.Plazas) > 0 {
		r = &rims{by: map[[2]int32][]rim{}}
		for i := range o.Beds {
			r.road(&o.Beds[i])
		}
		o.Plazas = nil
		o.plazas(n, ground, r)
		o.seated(n, ground, off, planes)
	}
	for i := range o.Beds {
		b := &o.Beds[i]
		ends[roads.End{Stretch: b.Stretch, First: true}] = b.Sections[0].Height
		ends[roads.End{Stretch: b.Stretch}] = b.Sections[len(b.Sections)-1].Height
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
		// a road going on to another level leaves the junction's ground as high as it stands
		// there, level across as every arm does
		for _, pi := range j.Places {
			for _, d := range deckEndsOf(n, off, pi) {
				d.deck.Tilts[d.end] = 0
				h.Lines = append(h.Lines, d.line)
				h.Heights = append(h.Heights, d.deck.Ends[d.end])
			}
		}
		if p, ok := planes[ji]; ok && p.holds(&h) {
			h.plane = &p
		}
		h.lo, h.hi = box(xys(j.Outline), holdBeyond)
		h.part(n, j, corners)
		for ci := range j.Corners {
			for _, b := range cornerOf(n, j, ci, corners[ci], &h) {
				b.unfolded()
				// round a junction on a plane a corner's bed lies on it across too
				for i := range b.Sections {
					s := &b.Sections[i]
					if h.plane == nil {
						break
					}
					s.Tilts = make([]float32, len(s.At))
					for k, at := range s.At {
						s.Tilts[k] = h.Height(at) - s.Height
					}
				}
				o.Beds = append(o.Beds, b)
			}
		}
		o.Hubs = append(o.Hubs, h)
	}
	r = &rims{by: map[[2]int32][]rim{}}
	for i := range o.Beds {
		r.road(&o.Beds[i])
	}
	for i := range o.Plazas {
		r.plaza(&o.Plazas[i])
	}
	o.footways(n, g, r, o.streetsOf())
	o.besideFootways()
	o.eased(n)
	o.flat(n, ground, off)
	o.walk()
	o.tied = o.tiedOf(ground)
	// a footway laid after ends on the roads' edges as they stand eased
	r = &rims{by: map[[2]int32][]rim{}}
	for i := range o.Beds {
		if o.Beds[i].Footway < 0 {
			r.road(&o.Beds[i])
		}
	}
	for i := range o.Plazas {
		r.plaza(&o.Plazas[i])
	}
	o.foots = &laying{n: n, g: g, r: r}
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

// cornersOf are a junction's corners' kerbs thinned, their steps eased, and the outline they
// make with its arms' end lines between; the junction's own outline and kerbs where the
// thinned do not agree with it
func cornersOf(j *roads.Junction) ([][]xy, []geom.Vec) {
	corners := make([][]xy, len(j.Corners))
	for ci, c := range j.Corners {
		corners[ci] = thinned(xys(c.Path), false)
	}
	outline := outlineOf(corners)
	whole, made := math.Abs(ringArea(j.Outline)), math.Abs(ringArea(outline))
	if len(outline) < 3 || math.Abs(whole-made) > 0.02*whole {
		for ci, c := range j.Corners {
			corners[ci] = xys(c.Path)
		}
		return corners, j.Outline
	}
	for ci := range corners {
		corners[ci] = eased(corners[ci])
		// a place where the corner's bands begin to be led to the next arm's and one where
		// they end, the junction's outline's too
		if l := lineOf(corners[ci]); len(l.pts) >= 2 {
			from, lead := leadOf(l)
			corners[ci] = withPlaces(l, from, from+lead)
		}
	}
	return corners, outlineOf(corners)
}

// leadOf is where along a corner's kerb its bands are led from the one arm's to the other's:
// from where and how far, round the middle of the kerb's turning and no farther than
// cornerLead, so round a long corner each arm's bands run as they are up to there, a pavement
// the other arm lacks not thinning out all along it
func leadOf(l *line) (from, lead float64) {
	lead = math.Min(l.total, cornerLead)
	return math.Max(0, math.Min(turningAt(l)-lead/2, l.total-lead)), lead
}

// outlineOf is the ring a junction's corners' kerbs make, one after another
func outlineOf(corners [][]xy) []geom.Vec {
	var outline []geom.Vec
	for _, c := range corners {
		for _, p := range c {
			if n := len(outline); n == 0 || outline[n-1] != p.vec() {
				outline = append(outline, p.vec())
			}
		}
	}
	if n := len(outline); n > 1 && outline[0] == outline[n-1] {
		outline = outline[:n-1]
	}
	return outline
}

// The rules of a step in a corner's kerb: where two arms run on as one and one is the wider,
// the network steps the kerb across at their place.
const (
	// the least length of a step, metres, and the least turn into it and out of it
	stepLeast = 0.25
	stepTurn  = math.Pi / 4
	// how far along a kerb the other's line run straight on is looked for
	easeReach = 80.0
	// how many times a step's length a kerb leans across it where the two never meet
	easeRun = 6.0
	// how far from a corner's end its kerb stays as the network tells it
	easeKeep = 0.5
)

// eased is a corner's kerb with its steps taken out: the kerb before a step runs straight on
// to where the kerb after meets it, or the kerb after straight back; where neither meets the
// other, the kerb leans across the step
func eased(p []xy) []xy {
	for i := 1; i+2 < len(p); i++ {
		a, b := p[i], p[i+1]
		step := b.sub(a)
		d0, d2 := a.sub(p[i-1]).unit(), p[i+2].sub(b).unit()
		in, out := turned(d0, step), turned(step, d2)
		if step.len() < stepLeast || in*out >= 0 || math.Abs(in) < stepTurn ||
			math.Abs(out) < stepTurn {
			continue
		}
		before := slices.Clone(p[:i+1])
		slices.Reverse(before)
		after := p[i+1:]
		x1, k1, s1, on := metAlong(a, d0, after)
		x2, k2, s2, back := metAlong(b, d2.mul(-1), before)
		var made []xy
		switch {
		case on && (!back || s1 <= s2):
			made = append(append(slices.Clone(p[:i+1]), x1), after[k1+1:]...)
		case back:
			made = slices.Clone(before[k2+1:])
			slices.Reverse(made)
			made = append(append(made, x2), after...)
		default:
			made = leaned(before, after, easeRun*step.len())
		}
		if made == nil {
			continue
		}
		return eased(made)
	}
	return p
}

// turned is the turn from a way to another, left positive, in radians
func turned(a, b xy) float64 { return math.Atan2(a.cross(b), a.dot(b)) }

// metAlong is where a line from a place run straight on a way meets a path, within easeReach
// along the path and short of easeKeep of its end: the place, the path's segment it lies in
// and how far along the line
func metAlong(from, way xy, path []xy) (xy, int, float64, bool) {
	run, whole := 0.0, 0.0
	for k := 0; k+1 < len(path); k++ {
		whole += path[k+1].sub(path[k]).len()
	}
	for k := 0; k+1 < len(path) && run < easeReach; k++ {
		c, d := path[k], path[k+1]
		cd := d.sub(c)
		if den := way.cross(cd); math.Abs(den) > 1e-12 {
			s, u := c.sub(from).cross(cd)/den, c.sub(from).cross(way)/den
			if s > stepLeast && u >= 0 && u <= 1 && run+u*cd.len() < whole-easeKeep {
				return from.add(way.mul(s)), k, s, true
			}
		}
		run += cd.len()
	}
	return xy{}, 0, 0, false
}

// leaned is a kerb across a step, from its place before the step (before runs back from it)
// straight to the place a length on along the kerb after, or back along the one before where
// that has the more room; none where neither has any
func leaned(before, after []xy, long float64) []xy {
	room := func(path []xy) float64 {
		l := -easeKeep
		for k := 0; k+1 < len(path); k++ {
			l += path[k+1].sub(path[k]).len()
		}
		return l
	}
	// past is a path from a length along it on, the place at that length first
	past := func(path []xy, l float64) []xy {
		for k := 0; k+1 < len(path); k++ {
			d := path[k+1].sub(path[k])
			if l < d.len() {
				return append([]xy{path[k].add(d.mul(l / d.len()))}, path[k+1:]...)
			}
			l -= d.len()
		}
		return path[len(path)-1:]
	}
	ra, rb := room(after), room(before)
	if max(ra, rb) <= stepLeast {
		return nil
	}
	if ra >= rb {
		out := slices.Clone(before)
		slices.Reverse(out)
		return append(out, past(after, min(long, ra))...)
	}
	out := past(before, min(long, rb))
	slices.Reverse(out)
	return append(out, after...)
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
	l, bands, edges, ok := bedLine(n, si)
	if !ok {
		return Bed{}, false
	}
	b := Bed{Stretch: si, Junction: -1, Footway: -1, Bands: bands, Banked: [2]bool{true, true}}
	var along []float64
	for k := 1; k < len(l.pts); k++ {
		seg := l.at[k] - l.at[k-1]
		parts := max(1, int(math.Ceil(seg/bedApart)))
		for q := range parts {
			along = append(along, l.at[k-1]+seg*float64(q)/float64(parts))
		}
	}
	// where it runs on into a road of another cross-section its bands are led to the joint's
	var joints [2]*joint
	var leads []float64
	for e := range 2 {
		j, ok := jointOf(n, si, e)
		if !ok {
			continue
		}
		j.lead = min(j.lead, jointShare*l.total)
		joints[e] = &j
		for q := 1; q <= 4; q++ {
			d := j.lead * float64(q) / 4
			if e == 1 {
				d = l.total - d
			}
			leads = append(leads, d)
		}
	}
	along = marked(append(along, l.total), slices.Concat(
		cutMarks(off, si, float64(s.Set[0])), zebraMarks(n, si), leads,
		foldMarks(l, edges[0], edges[len(edges)-1])))
	ground := make([]float64, len(along))
	for i, a := range along {
		ground[i] = float64(g(l.point(a)))
	}
	evened(along, ground)
	heights := sloped(along, ground, bedGrade)
	var free [2]bool
	for e := range 2 {
		k := n.Places[s.Places[e]].Kind
		free[e] = k == roads.DeadEnd || k == roads.Edge
	}
	ceiling := cutCeiling(off, si, float64(s.Set[0]), along, ground)
	// an end lowered to a tube's sunk mouth stands as low as the mouth
	for e, at := range [2]int{0, len(along) - 1} {
		free[e] = free[e] || !math.IsInf(ceiling[at], 1)
	}
	lowered(along, heights, ceiling, bedGrade, free)
	for i, a := range along {
		at, dir := l.frame(a)
		left := dir.left()
		across, lifts := edges, []float32(nil)
		for e, j := range joints {
			if j == nil {
				continue
			}
			d := a
			if e == 1 {
				d = l.total - a
			}
			if i == e*(len(along)-1) {
				d, at, left = 0, j.mid, j.left
			}
			w := j.led(d)
			if w == 0 {
				continue
			}
			across = make([]float64, len(edges))
			for k, x := range edges {
				across[k] = x + (j.edges[k]-x)*w
			}
			lifts = make([]float32, len(bands))
			for k, band := range bands {
				lifts[k] = band.Lift + float32((j.lifts[k]-float64(band.Lift))*w)
			}
		}
		sec := Section{Height: float32(heights[i]), Lifts: lifts,
			Out: [2]geom.Vec{left.mul(-1).vec(), left.vec()}}
		// a bed stops short of another leg of its own line
		in := [2]float64{l.held(a, at, left, across[0]),
			l.held(a, at, left, across[len(across)-1])}
		for _, e := range across {
			sec.At = append(sec.At, at.add(left.mul(max(in[0], min(in[1], e)))).placed())
		}
		b.Sections = append(b.Sections, sec)
	}
	b.zebras(n, si, along)
	for e, first := range [2]bool{true, false} {
		line, ok := armLineOf(n, roads.End{Stretch: si, First: first})
		if !ok {
			line, b.Faced[e], ok = deckLineOf(n, off, s.Places[e])
		}
		if !ok {
			b.Capped[e] = len(n.Places[s.Places[e]].Onward) == 0 && joints[e] == nil
			continue
		}
		k := 0
		if e == 1 {
			k = len(b.Sections) - 1
		}
		across, half := edges, float64(s.Across.Half())
		if joints[e] != nil {
			across, half = joints[e].kerbed(bands)
		}
		b.Sections[k] = onLine(b.Sections[k], line, across, half)
	}
	b.unfolded()
	return b, true
}

// Profile is how a road laid along a line on the ground climbs as its bed is laid: its
// stations, metres along the line from its first point, the ground's height at each and the
// bed's, evened along and no steeper than a bed climbs.
func Profile(line []geom.Vec, ground func(geom.Vec) float32) (along, grounds, heights []float64) {
	l := lineOf(xys(line))
	if len(l.pts) < 2 || l.total <= 0 {
		return nil, nil, nil
	}
	for k := 1; k < len(l.pts); k++ {
		seg := l.at[k] - l.at[k-1]
		parts := max(1, int(math.Ceil(seg/bedApart)))
		for q := range parts {
			along = append(along, l.at[k-1]+seg*float64(q)/float64(parts))
		}
	}
	along = append(along, l.total)
	grounds = make([]float64, len(along))
	for i, a := range along {
		grounds[i] = float64(ground(l.point(a).vec()))
	}
	evenly := slices.Clone(grounds)
	evened(along, evenly)
	return along, grounds, sloped(along, evenly, bedGrade)
}

// evened evens heights told at stations along a line, its ends kept: each drawn bedEven times
// halfway to the line between its neighbours, where it stands between them
func evened(along, h []float64) {
	for range bedEven {
		prev := h[0]
		for i := 1; i+1 < len(h); i++ {
			was := h[i]
			t := (along[i] - along[i-1]) / (along[i+1] - along[i-1])
			h[i] = (was + prev + (h[i+1]-prev)*t) / 2
			prev = was
		}
	}
}

// sloped are heights told at stations along a line as a road climbs them: no steeper than
// grade, its ends kept, as much over the heights as under them where they are steeper. A line
// steeper from end to end climbs as steeply as that and a quarter more.
func sloped(along, h []float64, grade float64) []float64 {
	n := len(h)
	total := along[n-1] - along[0]
	if n < 3 || total <= 0 {
		return slices.Clone(h)
	}
	grade = max(grade, 1.25*math.Abs(h[n-1]-h[0])/total)
	held := make([]float64, n)
	for i, a := range along {
		from, to := a-along[0], along[n-1]-a
		lo := max(h[0]-grade*from, h[n-1]-grade*to)
		hi := min(h[0]+grade*from, h[n-1]+grade*to)
		held[i] = min(max(h[i], lo), hi)
	}
	under, over := slices.Clone(held), slices.Clone(held)
	for i := 1; i < n; i++ {
		d := grade * (along[i] - along[i-1])
		under[i], over[i] = min(under[i], under[i-1]+d), max(over[i], over[i-1]-d)
	}
	for i := n - 2; i >= 0; i-- {
		d := grade * (along[i+1] - along[i])
		under[i], over[i] = min(under[i], under[i+1]+d), max(over[i], over[i+1]-d)
	}
	for i := range held {
		held[i] = (under[i] + over[i]) / 2
	}
	return held
}

// lowered lowers heights told at stations along a line under ceilings, infinite where none
// hangs over a station: no higher than a ceiling, climbing away from it no steeper than grade,
// an end kept at its height but a free one, steeper towards it where it lies too near; a free
// end is lowered with the rest
func lowered(along, h, ceiling []float64, grade float64, free [2]bool) {
	n := len(h)
	low := make([]float64, n)
	any := false
	for i := range h {
		low[i] = min(h[i], ceiling[i])
		any = any || ceiling[i] < h[i]
	}
	if !any {
		return
	}
	for i := 1; i < n; i++ {
		low[i] = min(low[i], low[i-1]+grade*(along[i]-along[i-1]))
	}
	for i := n - 2; i >= 0; i-- {
		low[i] = min(low[i], low[i+1]+grade*(along[i+1]-along[i]))
	}
	// the way down from each kept end, steep enough to pass under every ceiling
	ends := [2]int{0, n - 1}
	var steep [2]float64
	for e, at := range ends {
		steep[e] = grade
		for i, c := range ceiling {
			if d := math.Abs(along[i] - along[at]); d > 0 && !math.IsInf(c, 1) {
				steep[e] = max(steep[e], (h[at]-c)/d)
			}
		}
	}
	for i := range h {
		for e, at := range ends {
			if !free[e] {
				low[i] = max(low[i], h[at]-steep[e]*math.Abs(along[i]-along[at]))
			}
		}
		h[i] = min(h[i], low[i])
	}
	// the turns into the lowering and out of it rounded, no station over its ceiling
	evened(along, h)
	for i, c := range ceiling {
		h[i] = min(h[i], c)
	}
}

// cutCeiling is how high a stretch's bed may stand at each of its stations, set in from its
// line's start, under the decks over it: the ground's height there less each cut's depth,
// infinite where no deck stands over the station
func cutCeiling(off *Off, si int, set float64, along, ground []float64) []float64 {
	out := make([]float64, len(along))
	for i := range out {
		out[i] = math.Inf(1)
	}
	if off == nil {
		return out
	}
	for ci := range off.Cuts {
		c := &off.Cuts[ci]
		if c.Stretch != si || c.Depth <= 0 {
			continue
		}
		for i, a := range along {
			if u := a + set; u >= c.from-bedLeast && u <= c.to+bedLeast {
				out[i] = min(out[i], ground[i]-float64(c.Depth))
			}
		}
	}
	return out
}

// cutMarks are where along a stretch's bed, set in from its line's start, the decks over the
// roads lowered under them begin and end: its profile turns there
func cutMarks(off *Off, si int, set float64) []float64 {
	if off == nil {
		return nil
	}
	var out []float64
	for ci := range off.Cuts {
		c := &off.Cuts[ci]
		if c.Stretch == si && c.Depth > 0 {
			out = append(out, c.from-set, c.to-set)
		}
	}
	return out
}

// marked are a bed's stations with marks among them, in order: a station nearer a mark than
// bedLeast gives way to it, the bed's two ends to none
func marked(along, marks []float64) []float64 {
	if len(marks) == 0 {
		return along
	}
	total := along[len(along)-1]
	type station struct {
		at   float64
		mark bool
	}
	all := make([]station, 0, len(along)+len(marks))
	for _, a := range along {
		all = append(all, station{at: a})
	}
	for _, m := range marks {
		if m > bedLeast && m < total-bedLeast {
			all = append(all, station{m, true})
		}
	}
	slices.SortStableFunc(all, func(a, b station) int { return cmp.Compare(a.at, b.at) })
	out := all[:1]
	for _, st := range all[1:] {
		last := &out[len(out)-1]
		switch {
		case st.at-last.at >= bedLeast:
			out = append(out, st)
		case st.at >= total:
			if len(out) > 1 {
				*last = st
			}
		case st.mark && !last.mark && len(out) > 1:
			*last = st
		}
	}
	if out[len(out)-1].at < total {
		out = append(out, station{at: total})
	}
	made := make([]float64, len(out))
	for i, st := range out {
		made[i] = st.at
	}
	return made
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

// deckEnd is the end of a deck or a tube at a place: which end of which, and the line across
// it there, kerb to kerb
type deckEnd struct {
	deck *Deck
	end  int
	line [2]geom.Vec
}

// deckEndsOf are the ends of the decks and the tubes the roads of the ground go on to at a
// place
func deckEndsOf(n *roads.Network, off *Off, pi int) []deckEnd {
	if off == nil {
		return nil
	}
	var ends []deckEnd
	at := xyOf(n.Places[pi].At)
	for _, on := range n.Places[pi].Onward {
		for _, e := range n.Places[on].Ends {
			for di := range off.Decks {
				d := &off.Decks[di]
				if d.Stretch != e.Stretch || d.line == nil {
					continue
				}
				along, end := 0.0, 0
				if d.line.point(d.line.total).sub(at).len() < d.line.point(0).sub(at).len() {
					along, end = d.line.total, 1
				}
				mid, dir := d.line.frame(along)
				left := dir.left().mul(float64(d.Half))
				ends = append(ends, deckEnd{d, end,
					[2]geom.Vec{mid.sub(left).placed(), mid.add(left).placed()}})
			}
		}
	}
	return ends
}

// deckLineOf is the line across the end of the deck or the tube a road of the ground goes on
// to at a place, kerb to kerb, and whether it is a tube's; false for a place none leaves: the
// road's bed ends on it, a bend at the place leaving no wedge between the two
func deckLineOf(n *roads.Network, off *Off, pi int) ([2]geom.Vec, bool, bool) {
	ends := deckEndsOf(n, off, pi)
	if len(ends) == 0 {
		return [2]geom.Vec{}, false, false
	}
	return ends[0].line, ends[0].deck.Tube, true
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

// cornerOf are the beds round a junction's corner: what its two arms keep past their kerbs led
// from the one's end to the other's along the corner's kerb, none where neither keeps
// anything there; a corner running across the end of a road going on to another level is two,
// either arm's own kept as far as that road's edge, nothing laid across its end
func cornerOf(n *roads.Network, j *roads.Junction, ci int, path []xy, h *Hub) []Bed {
	c := j.Corners[ci]
	if len(path) < 2 || c.From >= len(j.Arms) || c.To >= len(j.Arms) {
		return nil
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
	head, tail, on, cut := acrossOnward(n, j, path)
	if !cut {
		return cornerBed(h, path, sides, outs)
	}
	// either part ends on the road going on, in what that road keeps past its kerb there
	across := n.Stretches[on.Stretch].Across
	l := lineOf(xys(n.Stretches[on.Stretch].Path))
	past := func(at xy) []Band {
		_, side := l.foot(at)
		return pastKerb(across, math.Copysign(1, side))
	}
	var beds []Bed
	if len(head) > 1 {
		at := head[len(head)-1]
		end := at.sub(head[len(head)-2]).unit().left().mul(-1)
		beds = cornerBed(h, head, [2][]Band{sides[0], past(at)}, [2]xy{outs[0], end})
	}
	if len(tail) > 1 {
		start := tail[1].sub(tail[0]).unit().left().mul(-1)
		beds = append(beds,
			cornerBed(h, tail, [2][]Band{past(tail[0]), sides[1]}, [2]xy{start, outs[1]})...)
	}
	return beds
}

// acrossOnward parts a corner's kerb where it runs across the end of a road going on to another
// level from one of the junction's places: the kerb up to that road's one edge and from its
// other on, and that road's end; false where it runs across none
func acrossOnward(n *roads.Network, j *roads.Junction, path []xy,
) (head, tail []xy, on roads.End, cut bool) {
	for _, pi := range j.Places {
		at := xyOf(n.Places[pi].At)
		for _, o := range n.Places[pi].Onward {
			for _, e := range n.Places[o].Ends {
				s := &n.Stretches[e.Stretch]
				if len(s.Path) < 2 {
					continue
				}
				way := xyOf(s.Path[1]).sub(xyOf(s.Path[0]))
				if !e.First {
					way = xyOf(s.Path[len(s.Path)-2]).sub(xyOf(s.Path[len(s.Path)-1]))
				}
				way = way.unit()
				half := float64(s.Across.Half()) + onwardWithin
				first, last := -1, -1
				for k, q := range path {
					d := q.sub(at)
					if math.Abs(d.dot(way)) < onwardWithin && math.Abs(d.cross(way)) < half {
						if first < 0 {
							first = k
						}
						last = k
					}
				}
				if last > first {
					return path[:first+1], path[last:], e, true
				}
			}
		}
	}
	return nil, nil, roads.End{}, false
}

// cornerBed is a bed along a corner's kerb, the bands past the kerb at its start led to those
// at its end, the ways out of the junction at its two ends given
func cornerBed(h *Hub, path []xy, sides [2][]Band, outs [2]xy) []Bed {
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
	b := Bed{Stretch: -1, Junction: h.Junction, Footway: -1, Banked: [2]bool{true, false}}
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
		return []Bed{b}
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
		return nil
	}
	from0, lead := leadOf(l)
	for i, p := range l.pts {
		t := math.Max(0, math.Min(1, (l.at[i]-from0)/lead))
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
	return []Bed{b}
}

// turningAt is how far along a line the middle of its turning lies: each bend's place by how
// much the line turns there; halfway along one that turns nowhere
func turningAt(l *line) float64 {
	var sum, all float64
	for i := 1; i+1 < len(l.pts); i++ {
		t := math.Abs(turned(l.pts[i].sub(l.pts[i-1]), l.pts[i+1].sub(l.pts[i])))
		sum, all = sum+t*l.at[i], all+t
	}
	if all < 1e-6 {
		return l.total / 2
	}
	return sum / all
}

// withPlaces are a line's places with those so far along it put in where none stands near
func withPlaces(l *line, along ...float64) []xy {
	out := slices.Clone(l.pts)
	at := slices.Clone(l.at)
	for _, s := range along {
		k, _ := slices.BinarySearch(at, s)
		if k < len(at) && at[k]-s < bedLeast/2 || k > 0 && s-at[k-1] < bedLeast/2 {
			continue
		}
		// where a file tells a place: the same wherever it is read from
		out = slices.Insert(out, k, xyOf(l.point(s).placed()))
		at = slices.Insert(at, k, s)
	}
	return out
}

// unfold takes the loops out of a corner's bed's edges: where an edge past the kerb crosses
// itself, the corner turning tighter than the bed is wide there, its places from the one
// crossing to the other stand at the crossing
func unfold(b *Bed, _ *line) {
	n := len(b.Sections)
	if n < 4 {
		return
	}
	// how many sections on at the most a loop closes
	const reach = 24
	for k := 0; k+1 < len(b.Sections[0].At); k++ {
		at := func(i int) xy { return xyOf(b.Sections[i].At[k]) }
		for i := 1; i+2 < n; i++ {
			a, c := at(i-1), at(i)
			for j := min(n-2, i+reach); j > i; j-- {
				t, _, ok := crossed(a, c, at(j), at(j+1))
				if !ok {
					continue
				}
				x := a.add(c.sub(a).mul(t)).placed()
				for q := i; q <= j; q++ {
					b.Sections[q].At[k] = x
				}
				i = j
				break
			}
		}
	}
}

// crossed is where the segments a-b and c-d cross, how far along each, where they do
func crossed(a, b, c, d xy) (t, u float64, ok bool) {
	r, s := b.sub(a), d.sub(c)
	den := r.cross(s)
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	t = c.sub(a).cross(s) / den
	u = c.sub(a).cross(r) / den
	return t, u, t >= 0 && t <= 1 && u >= 0 && u <= 1
}
