package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// The rules of the roads off the ground's level, from the mosaic's proof, lengths in metres.
const (
	// how far under a deck the ground stands at the least, the clearance growing a metre a
	// metre from where the deck leaves the ground; how much room a road of the ground passing
	// under it keeps, lowered along its own corridor and so far past it, the lowering falling
	// off along its line so steeply from the deck's edges
	floorClear = 2.0
	roadClear  = 5.0
	cutBeyond  = 2.0
	cutFall    = 0.12
	// the steepest a lowering may fall off to nothing by its road's end where 12 % would not
	cutSteepest = 0.40
	// how far apart along a road of the ground its line is read for where it runs under a deck,
	// and its ends there
	cutStep = 0.25
	cutFine = 0.05
	// how far over a tube's floor the ground of its own stands at the least, its room and its
	// cover: behind a portal level so far past it, the raise growing to its full over so far
	// more, never more than its room and cover, nor on a road of the ground or a junction's
	// ground, which the tube is sunk under; a portal's ground is shaped so far along the tube
	tubeHeld   = 7.0
	portalSkip = 3.0
	portalRise = 6.0
	portalHeld = 40.0
	// how far under a road of the ground passing over it a tube's floor lies at the least, its
	// room and the road's bed: its mouths are sunk till it does, each as deep as the road going
	// on from it may be cut down to it, and no deeper than this; and how far under its floor
	// the ground may lie for the tube to be covered there, a tube standing higher over it open
	tubeUnder = 5.5
	tubeAloft = 1.0
	// how far apart along a tube the roads over it are read, and how finely its mouths' sinks
	// are told
	sinkStep = 1.0
	sinkFine = 0.05
	// how far past a structure's cross-section either side the ground is held, and past that how
	// far its side slopes up from the hold a metre a metre, a road of the ground's left as it is
	holdBeyond = 1.0
	sideSlope  = 10.0
	// the side of the squares the structures are found by place in
	offCell = 32.0
	// how close the heights of a structure's places within it come to their rest
	restWithin = 0.001
)

// What became of a stretch or a junction off the ground.
const (
	ToldDeck     = "a deck"
	ToldTube     = "a tube"
	ToldInner    = "an inner road of a junction off the ground"
	ToldNothing  = "a stretch with nothing left of it"
	ToldJunction = "a junction drawn within its outline"
	ToldShapes   = "a junction with no shape"
	ToldUncut    = "a junction whose outline cuts into no triangles"
	ToldUntold   = "not told: no roads off the ground given"
)

// Off is a network's roads off the ground's level as its ground draws them, in metres: each
// stretch on a bridge a deck and each in a tunnel a tube, a straight line in height between
// its places, and the ground they hold under and over them.
type Off struct {
	Decks []Deck
	Hubs  []Hub
	// Told counts the stretches and junctions off the ground by what became of them.
	Told map[string]int
	// what became of each stretch and junction off the ground
	stretches map[int]string
	junctions map[int]string
	// the decks' and the ground's roads' pieces of line by the squares of offCell they reach
	decks map[[2]int][]piece
	hubs  map[[2]int][]int
	under map[[2]int][]piece
	roads map[int]corridorOf
	// the junctions of the ground by the squares of offCell their outlines reach
	ground map[[2]int][]int
	rings  map[int][]xy
	// Cuts are the roads of the ground lowered to pass under the decks, by the squares of
	// offCell they reach
	Cuts []Cut
	cuts map[[2]int][]int
}

// Cut is a road of the ground lowered where it passes under a deck: the stretch, where it
// passes, how long along its line it runs under the deck, how deep, the room it keeps under
// it, the steepest its lowering falls off either way, and whether 12 % would not have brought
// it to nothing by a junction's end line.
// The lowering is nothing at the stretch's ends but where it ends dead, none at all where the
// deck stands over the end.
type Cut struct {
	Stretch  int
	At       geom.Vec
	Under    float32
	Depth    float32
	Room     float32
	Ramp     float32
	Junction bool
	// Mouth says the road is lowered to a tube's mouth sunk under the roads over the tube, as
	// deep at its end there; Under is nothing then.
	Mouth bool
	// along the stretch's line where the deck stands over it, how steep the lowering falls off
	// towards its start and its end, and how far either side of the line it reaches
	from, to float64
	falls    [2]float64
	half     float64
}

// lowering is how far a cut lowers the ground u along its road's line
func (c *Cut) lowering(u float64) float32 {
	switch {
	case u < c.from:
		return max(0, c.Depth-float32(c.falls[0]*(c.from-u)))
	case u > c.to:
		return max(0, c.Depth-float32(c.falls[1]*(u-c.to)))
	}
	return c.Depth
}

// corridorOf is a road of the ground's line and how far either side of it its strips reach
type corridorOf struct {
	line *line
	half float64
}

// Deck is a stretch off the ground's level as it is drawn, a bridge's deck or a tunnel's tube:
// its line between its junctions' end lines, its strips across, the height its carriageway's
// line stands at at each end and how much it rises there across a metre to its left, and at
// which ends a tube opens onto the ground, a bridge or a dead end.
type Deck struct {
	Stretch int
	Tube    bool
	Path    []geom.Vec
	Bands   []Band
	Half    float32
	Ends    [2]float32
	Tilts   [2]float32
	Mouths  [2]bool
	// Sunk is how far each end of a tube was sunk under the roads of the ground passing over
	// it, and Short how much room under them it still lacks where its mouths may sink no deeper.
	Sunk  [2]float32
	Short float32
	// at which ends it leaves the ground, its clearance growing from nothing there, and the
	// ground's roads it never passes over, those meeting it at its places
	leaves [2]bool
	shared []int
	line   *line
	reach  float64
}

// Hub is a junction off the ground's level as it is drawn: its outline and its islands, the
// junction on their left, how high its islands stand over it, and each arm's end line across
// it with the height the arm's deck stands at there.
type Hub struct {
	Junction int
	Tube     bool
	Outline  []geom.Vec
	Islands  [][]geom.Vec
	Kerb     float32
	Lines    [][2]geom.Vec
	Heights  []float32
	// Middle is its middle cut into triangles, its islands left out, and Isles its islands
	Middle [][3]geom.Vec
	Isles  [][3]geom.Vec
	// Driven and Walked are its middle cut in two where a pedestrian street or a track ends in
	// it, the carriageway and the rest, the ground of the kind As; nil, a carriageway all over.
	Driven [][3]geom.Vec
	Walked [][3]geom.Vec
	As     Kind
	walks  [][]xy
	// the box round its outline grown by holdBeyond
	lo, hi xy
	// the plane it lies on; nil, between its arms' heights
	plane *hubPlane
}

// Height is the hub's height at a place: its plane's where its arms end on one, else its arms'
// heights, each the more the nearer its end line, an end line's own on it.
func (h *Hub) Height(at geom.Vec) float32 {
	p := xyOf(at)
	if h.plane != nil {
		return float32(h.plane.at(p))
	}
	var sum, w float64
	for k, l := range h.Lines {
		d := segDist(p, xyOf(l[0]), xyOf(l[1]))
		if d < 1e-3 {
			return h.Heights[k]
		}
		sum += float64(h.Heights[k]) / (d * d)
		w += 1 / (d * d)
	}
	return float32(sum / w)
}

// Band is a strip of a deck as it is drawn: what it is, from where to where across the deck,
// to its line's left where positive, and how far over the carriageway it stands.
type Band struct {
	Kind     Kind
	From, To float32
	Lift     float32
}

// piece is a piece of a line: whose, and which of its pieces
type piece struct{ of, k int }

// Length is how long the deck is along its path.
func (d *Deck) Length() float32 { return float32(d.line.total) }

// Over is the height of the deck's surface over a place, where the place lies under the deck
// no nearer an end of it than within.
func (d *Deck) Over(at geom.Vec, within float32) (float32, bool) {
	if len(d.Bands) == 0 {
		return 0, false
	}
	s, off := d.line.foot(xyOf(at))
	if s < float64(within) || s > d.line.total-float64(within) ||
		float32(off) < d.Bands[0].From || float32(off) > d.Bands[len(d.Bands)-1].To {
		return 0, false
	}
	return d.Height(float32(s), float32(off)), true
}

// Portal reports whether s along a tube lies behind one of its mouths, as far in as the ground
// over it is shaped there.
func (d *Deck) Portal(s float32) bool {
	return d.Mouths[0] && float64(s) < portalHeld ||
		d.Mouths[1] && d.line.total-float64(s) < portalHeld
}

// Along is the place s along the deck's path and the way to its left there.
func (d *Deck) Along(s float32) (at, left geom.Vec) {
	p, dir := d.line.frame(float64(s))
	return p.vec(), dir.left().vec()
}

// Height is the deck's carriageway's height s along its path, off its line to its left.
func (d *Deck) Height(s, off float32) float32 {
	t := s / max(d.Length(), 1e-3)
	t = min(max(t, 0), 1)
	return (1-t)*(d.Ends[0]+d.Tilts[0]*off) + t*(d.Ends[1]+d.Tilts[1]*off)
}

// OffGround is what of a network lies off the ground's level, over a ground: a place where a
// stretch off it ends or goes on to another level stands at the ground's height there, the
// height a road of the ground meeting it is laid at, the others as far between as the
// stretches along them run.
func OffGround(n *roads.Network, ground func(geom.Vec) float32) *Off {
	o := &Off{Told: map[string]int{}, stretches: map[int]string{}, junctions: map[int]string{},
		decks: map[[2]int][]piece{}, hubs: map[[2]int][]int{}, under: map[[2]int][]piece{},
		roads: map[int]corridorOf{}, cuts: map[[2]int][]int{}, ground: map[[2]int][]int{},
		rings: map[int][]xy{}}
	g := graded(ground)
	height, fixed := placeHeights(n, g)
	for ji, j := range n.Junctions {
		if j.Level == 0 {
			continue
		}
		told := o.hub(n, ji, height)
		o.junctions[ji] = told
		o.Told[told]++
	}
	for si := range n.Stretches {
		s := &n.Stretches[si]
		if s.Level == 0 {
			continue
		}
		told := o.deck(n, si, g, height, fixed)
		o.stretches[si] = told
		o.Told[told]++
	}
	for si, s := range n.Stretches {
		if s.Level != 0 {
			continue
		}
		half := float64(s.Across.Half() + max(s.Across.Beyond(1), s.Across.Beyond(-1)))
		l := lineOf(xys(s.Path))
		if len(l.pts) < 2 {
			continue
		}
		o.roads[si] = corridorOf{l, half}
		o.index(o.under, si, l, half)
	}
	for ji, j := range n.Junctions {
		if j.Level != 0 || len(j.Outline) < 3 {
			continue
		}
		ring := xys(j.Outline)
		o.rings[ji] = ring
		lo, hi := box(ring, holdBeyond)
		cell := func(v float64) int { return int(math.Floor(v / offCell)) }
		for gx := cell(lo.x); gx <= cell(hi.x); gx++ {
			for gy := cell(lo.y); gy <= cell(hi.y); gy++ {
				o.ground[[2]int{gx, gy}] = append(o.ground[[2]int{gx, gy}], ji)
			}
		}
	}
	for i := range o.Decks {
		if o.Decks[i].Tube {
			o.sinkUnder(n, i, g)
		} else {
			o.cutUnder(n, i, g)
		}
	}
	return o
}

// Reaches reports whether a road off the ground holds the ground anywhere in an area.
func (o *Off) Reaches(area geom.AABB) bool {
	if o == nil {
		return false
	}
	cell := func(v float32) int { return int(math.Floor(float64(v) / offCell)) }
	for gx := cell(area.TopLeft.X); gx <= cell(area.BottomRight.X); gx++ {
		for gy := cell(area.TopLeft.Y); gy <= cell(area.BottomRight.Y); gy++ {
			key := [2]int{gx, gy}
			if len(o.decks[key]) > 0 || len(o.hubs[key]) > 0 || len(o.cuts[key]) > 0 {
				return true
			}
		}
	}
	return false
}

// onRoad reports whether a place lies on a road of the ground, within its corridor, or within a
// junction's outline and a metre
func (o *Off) onRoad(p xy, key [2]int) bool {
	for _, pc := range o.under[key] {
		r := o.roads[pc.of]
		if _, _, dist := pieceFoot(r.line, pc.k, p, false); dist <= r.half {
			return true
		}
	}
	for _, ji := range o.ground[key] {
		if ring := o.rings[ji]; inside(ring, p) || edgeDist(ring, p) <= holdBeyond {
			return true
		}
	}
	return false
}

// cutUnder lowers every road of the ground running under a deck, across it or along, but
// those meeting it at its places, along its own corridor so its road has the room under it
// wherever the deck stands over its line, the road's own evening kept
func (o *Off) cutUnder(n *roads.Network, di int, g func(xy) float32) {
	d := &o.Decks[di]
	width := d.reach - holdBeyond
	seen := map[int]bool{}
	var near []int
	for k := 1; k < len(d.line.pts); k++ {
		a, b := d.line.pts[k-1], d.line.pts[k]
		cell := func(v float64) int { return int(math.Floor(v / offCell)) }
		for gx := cell(math.Min(a.x, b.x) - width); gx <= cell(math.Max(a.x, b.x)+width); gx++ {
			for gy := cell(math.Min(a.y, b.y) - width); gy <= cell(math.Max(a.y, b.y)+width); gy++ {
				for _, pc := range o.under[[2]int{gx, gy}] {
					if !seen[pc.of] && !slices.Contains(d.shared, pc.of) {
						seen[pc.of] = true
						near = append(near, pc.of)
					}
				}
			}
		}
	}
	slices.Sort(near)
	for _, si := range near {
		r := o.roads[si]
		// where the road's line runs under the deck, and the room the deck leaves it there
		at := func(u float64) (float32, bool) {
			p := r.line.point(u)
			s, off := d.line.foot(p)
			if s < 0 || s > d.line.total || math.Abs(off) > width {
				return 0, false
			}
			return g(p) - (d.Height(float32(s), 0) - roadClear), true
		}
		from, want, in := 0.0, float32(0), false
		for u := 0.0; ; u = math.Min(r.line.total, u+cutStep) {
			w, ok := at(u)
			if ok && !in {
				from, want, in = u, w, true
			}
			if ok {
				want = max(want, w)
			}
			if in && (!ok || u >= r.line.total) {
				to := u
				if !ok {
					to = u - cutStep
				}
				// the ends read finer, as a deck's edge crossing the line lies between two reads
				for _, ok := at(from - cutFine); ok && from > 0; _, ok = at(from - cutFine) {
					from -= cutFine
				}
				for _, ok := at(to + cutFine); ok && to < r.line.total; _, ok = at(to + cutFine) {
					to += cutFine
				}
				o.cut(n, si, r, from, to, want)
				in = false
			}
			if u >= r.line.total {
				break
			}
		}
	}
}

// sinkUnder sinks a tube's mouths till its floor lies tubeUnder below every road of the ground
// passing over it, those meeting it at its places apart, the least that does: a mouth no
// deeper than the road going on from it on the ground may be cut down to it, none where a
// junction of the ground stands at it or the tube goes on off the ground there. Each road
// going on is lowered to its mouth, the lowering falling off along it.
func (o *Off) sinkUnder(n *roads.Network, di int, g func(xy) float32) {
	d := &o.Decks[di]
	s := n.Stretches[d.Stretch]
	var deep [2]float64
	var onward [2][]roads.End
	// the junctions of the ground the tube opens onto, which lie at its mouths, not over it
	var met []int
	for e := range 2 {
		if !d.Mouths[e] {
			continue
		}
		deep[e] = tubeUnder
		for _, q := range n.Places[s.Places[e]].Onward {
			op := n.Places[q]
			if op.Level != 0 {
				continue
			}
			if op.Junction >= 0 {
				met = append(met, op.Junction)
				deep[e] = 0
				break
			}
			for _, oe := range op.Ends {
				r, ok := o.roads[oe.Stretch]
				if !ok {
					deep[e] = 0
					break
				}
				os := n.Stretches[oe.Stretch]
				room := r.line.total - float64(os.Set[0]) - float64(os.Set[1])
				far := os.Places[1]
				if !oe.First {
					far = os.Places[0]
				}
				if k := n.Places[far].Kind; k == roads.DeadEnd || k == roads.Edge {
					room = math.Inf(1)
				}
				deep[e] = math.Min(deep[e], cutSteepest*math.Max(room, 0))
				onward[e] = append(onward[e], oe)
			}
		}
		if len(onward[e]) == 0 {
			deep[e] = 0
		}
	}
	// a road over the tube's line and over its floor: one lying under the floor passes under
	// the tube as under a deck, one beside a mouth runs along it
	type lack struct{ t, need float64 }
	var lacks []lack
	for at := 0.0; ; at = math.Min(d.line.total, at+sinkStep) {
		q := d.line.point(at)
		key := [2]int{int(math.Floor(q.x / offCell)), int(math.Floor(q.y / offCell))}
		// what lies by a mouth, as far in as its portal stands level, lies beside it
		by := d.Mouths[0] && at < portalSkip || d.Mouths[1] && d.line.total-at < portalSkip
		if !by && o.roadOver(q, key, d.shared, met) {
			need := float64(d.Height(float32(at), 0)) + tubeUnder - float64(g(q))
			if need > 0 && need <= tubeUnder {
				lacks = append(lacks, lack{at / d.line.total, need})
			}
		}
		if at >= d.line.total {
			break
		}
	}
	if len(lacks) == 0 {
		return
	}
	// what the roads over the tube still lack with its mouths sunk so
	short := func(c0, c1 float64) float64 {
		worst := 0.0
		for _, l := range lacks {
			worst = math.Max(worst, l.need-c0*(1-l.t)-c1*l.t)
		}
		return worst
	}
	best := [2]float64{deep[0], deep[1]}
	least, left := math.Inf(1), short(deep[0], deep[1])
	if left <= 1e-6 {
		left = 0
		for c0 := 0.0; ; c0 = math.Min(deep[0], c0+sinkFine) {
			// the least the other mouth sinks with this one sunk so
			c1 := 0.0
			for _, l := range lacks {
				if l.t > 0 {
					c1 = math.Max(c1, (l.need-c0*(1-l.t))/l.t)
				}
			}
			if c1 <= deep[1] && short(c0, c1) <= 1e-6 && c0+c1 < least {
				least, best = c0+c1, [2]float64{c0, c1}
			}
			if c0 >= deep[0] {
				break
			}
		}
	}
	d.Short = float32(left)
	for e := range 2 {
		if best[e] <= 0 {
			continue
		}
		d.Sunk[e] = float32(best[e])
		d.Ends[e] -= d.Sunk[e]
		for _, oe := range onward[e] {
			o.lower(n, oe, best[e])
		}
	}
}

// roadOver reports whether a place lies on a road of the ground, within its corridor, but for
// the stretches apart, or within the outline of a junction of the ground, but for those met
func (o *Off) roadOver(p xy, key [2]int, apart, met []int) bool {
	for _, pc := range o.under[key] {
		if slices.Contains(apart, pc.of) {
			continue
		}
		r := o.roads[pc.of]
		if _, _, dist := pieceFoot(r.line, pc.k, p, false); dist <= r.half {
			return true
		}
	}
	for _, ji := range o.ground[key] {
		if !slices.Contains(met, ji) && o.rings[ji] != nil && inside(o.rings[ji], p) {
			return true
		}
	}
	return false
}

// lower lowers a road of the ground to a tube's mouth sunk at its end, so deep there, the
// lowering falling off along it at cutFall, or as steeply as brings it to nothing by the
// junction's end line at its far end
func (o *Off) lower(n *roads.Network, end roads.End, depth float64) {
	r := o.roads[end.Stretch]
	s := n.Stretches[end.Stretch]
	at := r.line.total
	if end.First {
		at = 0
	}
	room := r.line.total - float64(s.Set[0]) - float64(s.Set[1])
	fall := cutFall
	if room > 0 {
		fall = math.Max(cutFall, depth/room)
	}
	c := Cut{Stretch: end.Stretch, At: r.line.point(at).vec(), Depth: float32(depth),
		Room: tubeUnder, Ramp: float32(fall), Mouth: true, from: at, to: at,
		falls: [2]float64{fall, fall}, half: r.half}
	ci := len(o.Cuts)
	o.Cuts = append(o.Cuts, c)
	lo := math.Max(0, at-depth/fall)
	hi := math.Min(r.line.total, at+depth/fall)
	cell := func(v float64) int { return int(math.Floor(v / offCell)) }
	seen := map[[2]int]bool{}
	for u := lo; ; u = math.Min(hi, u+offCell/2) {
		p := r.line.point(u)
		for gx := cell(p.x - c.half); gx <= cell(p.x+c.half); gx++ {
			for gy := cell(p.y - c.half); gy <= cell(p.y+c.half); gy++ {
				if key := [2]int{gx, gy}; !seen[key] {
					seen[key] = true
					o.cuts[key] = append(o.cuts[key], ci)
				}
			}
		}
		if u >= hi {
			break
		}
	}
}

// crossing is where two pieces of line cross, if they do
func crossing(a, b, c, d xy) (xy, bool) {
	r, s := b.sub(a), d.sub(c)
	den := r.cross(s)
	if math.Abs(den) < 1e-12 {
		return xy{}, false
	}
	t, u := c.sub(a).cross(s)/den, c.sub(a).cross(r)/den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return xy{}, false
	}
	return a.add(r.mul(t)), true
}

// cut lowers a road of the ground running under a deck from from to to along its line, as
// much as its room asks there at the most
func (o *Off) cut(n *roads.Network, si int, r corridorOf, from, to float64, want float32) {
	c := Cut{Stretch: si, At: r.line.point((from + to) / 2).vec(), Under: float32(to - from),
		from: from, to: to, half: r.half + cutBeyond}
	if want <= 0 {
		return
	}
	// the room each side leaves the lowering to fall off in by the stretch's end, its junction's
	// end line, none needed where it ends dead
	s := n.Stretches[si]
	ends := [2]float64{c.from - float64(s.Set[0]), r.line.total - float64(s.Set[1]) - c.to}
	c.Depth = want
	for e := range 2 {
		if k := n.Places[s.Places[e]].Kind; k == roads.DeadEnd || k == roads.Edge {
			ends[e] = math.Inf(1)
		}
		c.Depth = min(c.Depth, float32(cutSteepest*math.Max(ends[e], 0)))
	}
	c.Depth = max(c.Depth, 0)
	c.Room = roadClear - (want - c.Depth)
	for e := range 2 {
		c.falls[e] = cutFall
		if c.Depth > 0 {
			c.falls[e] = math.Max(cutFall, float64(c.Depth)/ends[e])
		}
		c.Ramp = max(c.Ramp, float32(c.falls[e]))
		if c.falls[e] > cutFall && n.Places[s.Places[e]].Junction >= 0 {
			c.Junction = true
		}
	}
	ci := len(o.Cuts)
	o.Cuts = append(o.Cuts, c)
	if c.Depth == 0 {
		return
	}
	lo := math.Max(0, c.from-float64(c.Depth)/c.falls[0])
	hi := math.Min(r.line.total, c.to+float64(c.Depth)/c.falls[1])
	cell := func(v float64) int { return int(math.Floor(v / offCell)) }
	seen := map[[2]int]bool{}
	for u := lo; ; u = math.Min(hi, u+offCell/2) {
		p := r.line.point(u)
		for gx := cell(p.x - c.half); gx <= cell(p.x+c.half); gx++ {
			for gy := cell(p.y - c.half); gy <= cell(p.y+c.half); gy++ {
				if key := [2]int{gx, gy}; !seen[key] {
					seen[key] = true
					o.cuts[key] = append(o.cuts[key], ci)
				}
			}
		}
		if u >= hi {
			break
		}
	}
}

// placeHeights is the height of each place off the ground: the graded ground's where a stretch
// ends there or goes on to another level, the others' at rest between their neighbours along
// the stretches, each the nearer weighing more
func placeHeights(n *roads.Network, g func(xy) float32) (map[int]float32, map[int]bool) {
	height, fixed := map[int]float32{}, map[int]bool{}
	var inner []int
	for pi, p := range n.Places {
		if p.Level == 0 {
			continue
		}
		height[pi] = g(xyOf(p.At))
		if len(p.Ends) <= 1 || len(p.Onward) > 0 {
			fixed[pi] = true
		} else {
			inner = append(inner, pi)
		}
	}
	for range 20000 {
		moved := 0.0
		for _, pi := range inner {
			var sum, w float64
			for _, e := range n.Places[pi].Ends {
				s := n.Stretches[e.Stretch]
				q := s.Places[1]
				if !e.First {
					q = s.Places[0]
				}
				if q == pi {
					continue
				}
				l := math.Max(float64(s.Length), 1)
				sum += float64(height[q]) / l
				w += 1 / l
			}
			if w == 0 {
				continue
			}
			h := float32(sum / w)
			moved = math.Max(moved, math.Abs(float64(h-height[pi])))
			height[pi] = h
		}
		if moved < restWithin {
			break
		}
	}
	return height, fixed
}

// deck makes a stretch off the ground a deck, telling what became of it
func (o *Off) deck(n *roads.Network, si int, g func(xy) float32, height map[int]float32,
	fixed map[int]bool) string {
	s := &n.Stretches[si]
	if s.Inner >= 0 {
		return ToldInner
	}
	laid := s.Laid()
	if len(laid) < 2 {
		return ToldNothing
	}
	l := lineOf(xys(laid))
	if l.total < 1 || len(l.pts) < 2 {
		return ToldNothing
	}
	d := Deck{Stretch: si, Tube: s.Level < 0, Path: vecs(l.pts), Half: s.Across.Half(),
		line: l}
	strips := slices.Clone(s.Across.Strips)
	slices.SortFunc(strips, func(a, b roads.Strip) int {
		return cmpFloat(a.Offset, b.Offset)
	})
	for _, st := range strips {
		k := kindOf(st.Kind)
		d.Bands = append(d.Bands, Band{Kind: k, From: st.Offset - st.Width/2,
			To: st.Offset + st.Width/2, Lift: lift(k, s.Across.Kerb)})
		d.reach = math.Max(d.reach, math.Abs(float64(st.Offset))+float64(st.Width)/2)
	}
	d.reach += holdBeyond
	total := math.Max(float64(s.Length), 1e-3)
	h0, h1 := height[s.Places[0]], height[s.Places[1]]
	at := func(along float64) float32 { return h0 + (h1-h0)*float32(along/total) }
	d.Ends = [2]float32{at(float64(s.Set[0])), at(total - float64(s.Set[1]))}
	for e := range 2 {
		pi := s.Places[e]
		p := n.Places[pi]
		d.leaves[e] = fixed[pi]
		for _, q := range p.Onward {
			op := n.Places[q]
			if op.Level == 0 {
				for _, oe := range op.Ends {
					d.shared = append(d.shared, oe.Stretch)
				}
				if op.Junction >= 0 && n.Junctions[op.Junction].Level == 0 && s.Set[e] == 0 {
					d.Tilts[e] = tiltAt(l, e, float64(d.Half), g)
				}
			}
			if d.Tube && op.Level >= 0 {
				d.Mouths[e] = len(p.Ends) == 1
			}
		}
		if d.Tube && p.Kind == roads.DeadEnd {
			d.Mouths[e] = true
		}
	}
	o.index(o.decks, len(o.Decks), l, d.reach+sideSlope)
	o.Decks = append(o.Decks, d)
	if d.Tube {
		return ToldTube
	}
	return ToldDeck
}

// hub makes a junction off the ground a hub, telling what became of it
func (o *Off) hub(n *roads.Network, ji int, height map[int]float32) string {
	j := &n.Junctions[ji]
	if j.Refused != "" || len(j.Outline) < 3 || len(j.Arms) == 0 {
		return ToldShapes
	}
	h := Hub{Junction: ji, Tube: j.Level < 0, Outline: j.Outline, Islands: j.Islands}
	if h.Middle = cutOf(j.Outline, j.Islands); len(h.Middle) == 0 {
		return ToldUncut
	}
	for _, is := range j.Islands {
		h.Isles = append(h.Isles, cutOf(is, nil)...)
	}
	for _, a := range j.Arms {
		s := n.Stretches[a.End.Stretch]
		h.Kerb = max(h.Kerb, s.Across.Kerb)
		total := max(s.Length, 1e-3)
		along := s.Set[0]
		if !a.End.First {
			along = total - s.Set[1]
		}
		h0, h1 := height[s.Places[0]], height[s.Places[1]]
		h.Lines = append(h.Lines, a.Line)
		h.Heights = append(h.Heights, h0+(h1-h0)*along/total)
	}
	h.lo, h.hi = box(xys(j.Outline), holdBeyond+sideSlope)
	cell := func(v float64) int { return int(math.Floor(v / offCell)) }
	for gx := cell(h.lo.x); gx <= cell(h.hi.x); gx++ {
		for gy := cell(h.lo.y); gy <= cell(h.hi.y); gy++ {
			o.hubs[[2]int{gx, gy}] = append(o.hubs[[2]int{gx, gy}], len(o.Hubs))
		}
	}
	o.Hubs = append(o.Hubs, h)
	return ToldJunction
}

// tiltAt is how much the graded ground rises across a metre to a line's left at one of its
// ends, read half either side of it
func tiltAt(l *line, e int, half float64, g func(xy) float32) float32 {
	s := 0.0
	if e == 1 {
		s = l.total
	}
	at, dir := l.frame(s)
	half = math.Max(half, 1)
	left := dir.left()
	return (g(at.add(left.mul(half))) - g(at.sub(left.mul(half)))) / float32(2*half)
}

func cmpFloat(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// index notes a line's pieces in the squares of offCell they reach, grown by a reach
func (o *Off) index(into map[[2]int][]piece, of int, l *line, reach float64) {
	cell := func(v float64) int { return int(math.Floor(v / offCell)) }
	for k := 1; k < len(l.pts); k++ {
		a, b := l.pts[k-1], l.pts[k]
		for gx := cell(math.Min(a.x, b.x) - reach); gx <= cell(math.Max(a.x, b.x)+reach); gx++ {
			for gy := cell(math.Min(a.y, b.y) - reach); gy <= cell(math.Max(a.y, b.y)+reach); gy++ {
				key := [2]int{gx, gy}
				into[key] = append(into[key], piece{of, k})
			}
		}
	}
}

// pieceFoot is how far along a line the place nearest p on its k-th piece lies, unbounded past
// the line's ends where open, and how far off p lies, to its left where positive
func pieceFoot(l *line, k int, p xy, open bool) (s, off, dist float64) {
	a, b := l.pts[k-1], l.pts[k]
	ab := b.sub(a)
	seg := ab.len()
	t := p.sub(a).dot(ab) / (seg * seg)
	lo, hi := 0.0, 1.0
	if open && k == 1 {
		lo = math.Inf(-1)
	}
	if open && k == len(l.pts)-1 {
		hi = math.Inf(1)
	}
	t = math.Max(lo, math.Min(hi, t))
	q := a.add(ab.mul(t))
	dist = p.sub(q).len()
	off = dist
	if ab.cross(p.sub(a)) < 0 {
		off = -dist
	}
	return l.at[k-1] + t*seg, off, dist
}

// Held is a height at a place as the roads off the ground hold the ground there: no higher
// than a deck over it less its clearance, over a tube raised towards its floor and its room
// and cover, each within the structure's cross-section and a metre.
func (o *Off) Held(at geom.Vec, h float32) float32 {
	if o == nil {
		return h
	}
	p := xyOf(at)
	key := [2]int{int(math.Floor(p.x / offCell)), int(math.Floor(p.y / offCell))}
	pieces, hubs := o.decks[key], o.hubs[key]
	var lowered float32
	for _, ci := range o.cuts[key] {
		c := &o.Cuts[ci]
		l := o.roads[c.Stretch].line
		if u, off := l.foot(p); math.Abs(off) <= c.half && u >= 0 && u <= l.total {
			lowered = max(lowered, c.lowering(u))
		}
	}
	h -= lowered
	if len(pieces) == 0 && len(hubs) == 0 {
		return h
	}
	type near struct{ s, off, dist float64 }
	best := map[int]near{}
	for _, pc := range pieces {
		d := &o.Decks[pc.of]
		s, off, dist := pieceFoot(d.line, pc.k, p, true)
		if b, ok := best[pc.of]; !ok || dist < b.dist {
			best[pc.of] = near{s, off, dist}
		}
	}
	lowest, highest := float32(math.Inf(1)), float32(math.Inf(-1))
	for di, b := range best {
		d := &o.Decks[di]
		side := math.Abs(b.off) - d.reach
		if side > sideSlope || side > 0 && (d.Tube || o.onRoad(p, key)) {
			continue
		}
		lo, hi := 0.0, d.line.total
		if d.Tube {
			if b.s < 0 || b.s > d.line.total || o.onRoad(p, key) {
				continue
			}
			grow := 1.0
			for e, from := range [2]float64{b.s, d.line.total - b.s} {
				if d.Mouths[e] {
					grow = math.Min(grow, math.Max(from-portalSkip, 0)/portalRise)
				}
			}
			want := d.Height(float32(b.s), float32(b.off)) + tubeHeld
			if want-h > tubeHeld+tubeAloft {
				continue
			}
			raise := min(max(want-h, 0), tubeHeld) * float32(grow)
			highest = max(highest, h+raise)
			continue
		}
		if b.s < lo || b.s > hi {
			continue
		}
		clear := floorClear
		if d.leaves[0] {
			clear = math.Min(clear, b.s)
		}
		if d.leaves[1] {
			clear = math.Min(clear, d.line.total-b.s)
		}
		lowest = min(lowest, d.Height(float32(b.s), float32(b.off))-float32(clear-max(side, 0)))
	}
	for _, hi := range hubs {
		hb := &o.Hubs[hi]
		if p.x < hb.lo.x || p.x > hb.hi.x || p.y < hb.lo.y || p.y > hb.hi.y {
			continue
		}
		outline := xys(hb.Outline)
		side := 0.0
		if !inside(outline, p) {
			side = edgeDist(outline, p) - holdBeyond
		}
		if hb.Tube || side > sideSlope || side > 0 && o.onRoad(p, key) {
			continue
		}
		lowest = min(lowest, hb.Height(at)-float32(floorClear-max(side, 0)))
	}
	return min(max(h, highest), lowest)
}

// holding is a height of the ground read as the roads off the ground hold it
func (o *Off) holding(ground func(xy) float32) func(xy) float32 {
	if o == nil {
		return ground
	}
	return func(at xy) float32 { return o.Held(at.vec(), ground(at)) }
}

// tellOff counts what became of a stretch or a junction off the ground the board lays none of
func (b *builder) tellOff(stretch, junction int) {
	if b.board.Report.Told == nil {
		b.board.Report.Told = map[string]int{}
	}
	told := ToldUntold
	if o := b.cfg.Off; o != nil {
		if junction >= 0 {
			told = o.junctions[junction]
		} else {
			told = o.stretches[stretch]
		}
	}
	b.board.Report.Told[told]++
}

// cutOf is a ring with holes as triangles: the holes joined to the ring by a cut each from
// its rightmost corner, then ears cut off the one ring left, nil where none can be
func cutOf(ring []geom.Vec, holes [][]geom.Vec) [][3]geom.Vec {
	poly := ccw(ring, true)
	hs := make([][]geom.Vec, 0, len(holes))
	for _, h := range holes {
		if len(h) >= 3 {
			hs = append(hs, ccw(h, false))
		}
	}
	slices.SortFunc(hs, func(a, b []geom.Vec) int {
		return cmp.Compare(rightmost(b).X, rightmost(a).X)
	})
	for _, h := range hs {
		poly = joined(poly, h)
	}
	return ears(poly)
}

// ccw is a ring turning left where left, else right
func ccw(p []geom.Vec, left bool) []geom.Vec {
	p = slices.Clone(p)
	if n := len(p); n > 1 && p[0] == p[n-1] {
		p = p[:n-1]
	}
	if (ringArea(p) > 0) != left {
		slices.Reverse(p)
	}
	return p
}

func ringArea(p []geom.Vec) float64 {
	var a float64
	for i := range p {
		q := p[(i+1)%len(p)]
		a += float64(p[i].X)*float64(q.Y) - float64(q.X)*float64(p[i].Y)
	}
	return a
}

// TurnedLeft is a ring turning left, the way a junction's outline runs, its last corner the
// first's left out.
func TurnedLeft(p []geom.Vec) []geom.Vec { return ccw(p, true) }

func rightmost(p []geom.Vec) geom.Vec {
	best := p[0]
	for _, v := range p {
		if v.X > best.X {
			best = v
		}
	}
	return best
}

// joined is a ring with a hole joined to it by a cut from the hole's rightmost corner to the
// nearest corner of the ring it sees
func joined(ring, hole []geom.Vec) []geom.Vec {
	hi := 0
	for i, v := range hole {
		if v.X > hole[hi].X {
			hi = i
		}
	}
	m := hole[hi]
	best, bd := -1, math.Inf(1)
	for i, v := range ring {
		d := float64(v.Sub(m).X)*float64(v.Sub(m).X) + float64(v.Sub(m).Y)*float64(v.Sub(m).Y)
		if d < bd && sees(ring, hole, m, v) {
			best, bd = i, d
		}
	}
	if best < 0 {
		return ring
	}
	out := make([]geom.Vec, 0, len(ring)+len(hole)+2)
	out = append(out, ring[:best+1]...)
	for k := range len(hole) + 1 {
		out = append(out, hole[(hi+k)%len(hole)])
	}
	out = append(out, ring[best])
	return append(out, ring[best+1:]...)
}

// sees reports whether a cut from a to b crosses no edge of a ring or a hole, passes by none
// of their corners and runs outside the hole
func sees(ring, hole []geom.Vec, a, b geom.Vec) bool {
	if inside(xys(hole), xyOf(a).add(xyOf(b)).mul(0.5)) {
		return false
	}
	for _, p := range [][]geom.Vec{ring, hole} {
		for _, c := range p {
			if c != a && c != b && segDist(xyOf(c), xyOf(a), xyOf(b)) < 1e-6 {
				return false
			}
		}
		for i := range p {
			c, d := p[i], p[(i+1)%len(p)]
			if c == a || c == b || d == a || d == b {
				continue
			}
			if cutsAcross(a, b, c, d) {
				return false
			}
		}
	}
	return true
}

func orient(a, b, c geom.Vec) float64 {
	return float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X)
}

func cutsAcross(a, b, c, d geom.Vec) bool {
	return orient(a, b, c)*orient(a, b, d) < 0 && orient(c, d, a)*orient(c, d, b) < 0
}

// ears cuts a ring turning left into triangles, an ear at a time
func ears(p []geom.Vec) [][3]geom.Vec {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	var out [][3]geom.Vec
	for guard := 0; len(idx) > 3 && guard < 4*len(p)*len(p); guard++ {
		cut := false
		for k := range idx {
			i0, i1, i2 := idx[(k+len(idx)-1)%len(idx)], idx[k], idx[(k+1)%len(idx)]
			a, b, c := p[i0], p[i1], p[i2]
			if orient(a, b, c) <= 0 {
				continue
			}
			inside := false
			for _, j := range idx {
				if j == i0 || j == i1 || j == i2 || p[j] == a || p[j] == b || p[j] == c {
					continue
				}
				if orient(a, b, p[j]) >= 0 && orient(b, c, p[j]) >= 0 && orient(c, a, p[j]) >= 0 {
					inside = true
					break
				}
			}
			if inside {
				continue
			}
			out = append(out, [3]geom.Vec{a, b, c})
			idx = append(idx[:k], idx[k+1:]...)
			cut = true
			break
		}
		if !cut {
			// what is left turns on itself: a sliver of none, dropped
			for k := range idx {
				i0, i1, i2 := idx[(k+len(idx)-1)%len(idx)], idx[k], idx[(k+1)%len(idx)]
				if orient(p[i0], p[i1], p[i2]) == 0 {
					idx = append(idx[:k], idx[k+1:]...)
					cut = true
					break
				}
			}
		}
		if !cut {
			return nil
		}
	}
	if len(idx) == 3 && orient(p[idx[0]], p[idx[1]], p[idx[2]]) > 0 {
		out = append(out, [3]geom.Vec{p[idx[0]], p[idx[1]], p[idx[2]]})
	}
	return out
}
