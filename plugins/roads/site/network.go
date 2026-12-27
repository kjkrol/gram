package site

import (
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// The rules a level's roads are read by, from the mosaic's proof, lengths in metres.
const (
	// the radius a road's own line is smoothed at before anything is laid along it
	fillet = 15.0
	// the least turn a line's point is smoothed at, and the step of a smoothed arc
	smoothLeast = 3 * math.Pi / 180
	smoothStep  = 6 * math.Pi / 180
	// two stretches end to end turning less than this are a joint, more a junction's place
	jointTurn = 20 * math.Pi / 180
	// the cosine of the least angle a road going on to another level leaves a place at from
	// each of the place's own, to be an arm of their meeting
	onwardApart = 0.7
	// how far within an arm's carriageway a corner's point lies before it is put on its edge
	clearSlack = 0.05
	// what must be left of a stretch between two junctions, and of one on another level; what
	// must be left of a stretch of the ground once its junctions are shaped, less and they
	// take it in
	bodyLeast  = 5.0
	levelLeast = 1.5
	bodyShaped = 1.0
	// a tunnel shorter than this crossing no road of the ground is a passage on the ground
	passageMost = 12.0
	// how far a corner's rounding reaches along its edges and how long an arm keeps straight
	// before its end, at the least where a stretch has no room for more
	bareRound = 1.0
	bareLead  = 1.0
	// how long an arm keeps straight before its end where its stretch has room, and at the most
	// what part of the stretch left between its end lines
	leadWant  = 3.0
	leadShare = 3.3
	// an island of a junction smaller than this, square metres, is the junction's middle
	islandLeast = 30.0
	// a ring's kerb between two arms is as near its centre as its nearest point within this;
	// one whose nearest lies farther than noseOff past the ring's carriageway is no ring's
	noseSlack = 0.25
	noseOff   = 4.0
	// the side of the squares the roads' lines are sought in for crossing another's
	crossCell = 40.0
)

// The rules of the mosaic's meetings the junctions are composed by, as it has them.
const (
	wayRead     = 8.0
	unparted    = 25.0
	cornerReach = 60.0
	folding     = 0.15
	atEnd       = 0.3
	loopLand    = 2.0
	// a corner's point this near a road's edge lies on it; two arms whose carriageways reach
	// so deep into each other at their end lines meet amid them
	onEdge    = 0.02
	amidDepth = 0.02
	// a corner of another place this near an arm's carriageway past its end lies along it: a
	// straight run past a short inner road strays from an arm bending on so far
	kerbSlack = 0.5
)

// Network is a level's roads as they lie on the ground, in metres: the places their lines
// meet, end or change their cross-section at, the stretches between, and the junctions the
// places gather into, each shaped. What the network lays no road of yet it counts as Aside.
type Network struct {
	Places    []Place
	Stretches []Stretch
	Junctions []Junction
	// Squares are the map's pedestrian areas, laid where the level lays its pedestrian streets.
	Squares []Square
	// Lands are the ground's pieces its kerbs close round or run along, Reaches the runs along
	// its kerbs where the land across is narrower than both sides' room.
	Lands   []Land
	Reaches []Reach
	// Footways are the map's pavement lines laid where the table has a section for footways and
	// its flights of steps where it has one for steps, Walked what became of each of them.
	Footways []Footway
	Walked   Walked
	// Crossings are the map's crossings laid across the stretches of the ground where the table
	// has a section for crossings, Crossed what became of each the map draws.
	Crossings []Crossing
	Crossed   Crossed
	// Parks are the map's car parks on the ground, laid where the table has a section for
	// parking.
	Parks []Square
	Aside Aside
	kerbs map[Kerb]*kerbLine
	order []*kerbLine
	// over are the stretches of the ground each stretch of another level passes over or under
	over map[int][]int
}

// PlaceKind is what a place is on its level.
type PlaceKind uint8

// The places: a road's end, its cut at the level's edge, where it goes on onto another level,
// where two stretches of two cross-sections run on one into the other, and a junction's place.
const (
	DeadEnd PlaceKind = iota
	Edge
	Portal
	Joint
	Meeting
)

func (k PlaceKind) String() string {
	return [...]string{"dead end", "edge", "portal", "joint", "meeting"}[k]
}

// Place is where a level's road lines meet, end or change, on one level: the ends of its
// stretches there in the order that turns left.
type Place struct {
	At    geom.Vec
	Level int
	Kind  PlaceKind
	Ends  []End
	// Onward are the places at the same point on other levels.
	Onward []int
	// Junction is the junction the place is of, -1 where none.
	Junction int
}

// End is a stretch's end at a place: the stretch, and whether its path begins there.
type End struct {
	Stretch int
	First   bool
}

// Stretch is a road from one place to the next on one level, of one highway and one
// cross-section all along.
type Stretch struct {
	Highway string
	// Tags is what all its lines tell alike, of the tags mapfile.Keys names.
	Tags   map[string]string
	Across Across
	// Level is the level it runs on: the ground's 0, a bridge's over a road above, a tunnel's
	// below, as far as its layer says.
	Level int
	Ring  bool
	// Path is its line smoothed, from its first place to its last; everything along it is
	// laid along this.
	Path   []geom.Vec
	Length float32
	Places [2]int
	// Inner is the junction the stretch lies within, its inner road; -1 where it stands between
	// its places.
	Inner int
	// Set is how far from each of its places it begins, where a junction's end line stands
	// across it, zero where none; Lead how far past that its line runs straight.
	Set  [2]float32
	Lead [2]float32
}

// Laid is the stretch's path between its junctions' end lines; nil for an inner road.
func (s Stretch) Laid() []geom.Vec {
	if s.Inner >= 0 {
		return nil
	}
	l := lineOf(xys(s.Path))
	return vecs(l.between(float64(s.Set[0]), l.total-float64(s.Set[1])))
}

// Aside is what the level holds that the network lays no road of yet.
type Aside struct {
	// Kinds counts the features the network lays none of: the pedestrian streets, squares,
	// pavement lines, flights of steps, crossings and car parks of a level whose table has no
	// section for them, and the car parks it leaves out; Parks those car parks by why.
	Kinds map[mapfile.Kind]int
	Parks map[string]int
	// Under counts the roads the map says lie under the ground or within, with no tunnel.
	Under int
	// Apart counts the roads' sides whose pavement the map draws as a line of its own.
	Apart int
	// Squared counts the pieces of pedestrian street the map draws across a square's own
	// ground, laid as the square.
	Squared int
	// Aisles counts the service roads the map draws within a car park, its own ground.
	Aisles int
}

// piece is a road of the level's network as mapfile gives it, read
type piece struct {
	road   mapfile.Road
	pts    []xy
	ends   [2]point
	across Across
	level  int
	ring   bool
	lines  bool // a road of the network, not a pedestrian street
}

// point is a place of the lines to a centimetre, as mapfile meets them
type point [2]int32

func pointOf(p xy) point {
	return point{int32(math.Round(p.x * 100)), int32(math.Round(p.y * 100))}
}

// NewNetwork is the network of a level's features under its table: its roads' cross-sections,
// their places and stretches, its junctions shaped, a junction that cannot be telling why, and
// the land between its kerbs. A level whose table has a section for pedestrian streets lays
// them and its squares; a piece of pedestrian street across a square's own ground is the
// square's. One whose table has a section for footways lays the map's pavement lines as
// footways, a road's pavements by its kerbs as the footways beside it say.
func NewNetwork(features []mapfile.Feature, t Table) (*Network, error) {
	n := &Network{Aside: Aside{Kinds: map[mapfile.Kind]int{}, Parks: map[string]int{}}}
	_, streets := t.Sections[pedestrian]
	_, parks := t.Sections[parking]
	for _, f := range features {
		switch k := f.Kind(); k {
		case mapfile.Pedestrian, mapfile.Square:
			if !streets {
				n.Aside.Kinds[k]++
			}
		case mapfile.Crossing:
			if !t.laysCrossings() {
				n.Aside.Kinds[k]++
			}
		case mapfile.Parking:
			if why := parkedOff(f.Tags); !parks || why != "" {
				n.Aside.Kinds[k]++
				if parks {
					n.Aside.Parks[why]++
				}
			}
		}
	}
	lines := n.pavementLines(features, t)
	if streets {
		n.Squares = squaresOf(features, mapfile.Square, func(mapfile.Feature) bool { return true })
	}
	if parks {
		n.Parks = squaresOf(features, mapfile.Parking, func(f mapfile.Feature) bool {
			return parkedOff(f.Tags) == ""
		})
	}
	roads, _ := (&mapfile.File{Features: features}).Network()
	var pieces []piece
	for _, r := range roads {
		if len(r.Path) < 2 {
			continue
		}
		if under(r.Tags) {
			n.Aside.Under++
			continue
		}
		p := piece{road: r, pts: xys(r.Path), lines: r.Highway != pedestrian || streets}
		p.ends = [2]point{pointOf(p.pts[0]), pointOf(p.pts[len(p.pts)-1])}
		p.ring = r.Tags["junction"] == "roundabout" || r.Tags["junction"] == "circular"
		if p.lines {
			a, err := t.Across(r.Highway, r.Tags)
			if err != nil {
				return nil, err
			}
			p.across = a
			n.Aside.Apart += apart(r.Tags)
			if r.Highway == pedestrian && squared(p.pts, float64(a.Half()), n.Squares) {
				p.lines = false
				n.Aside.Squared++
			}
			if r.Highway == service && squared(p.pts, float64(a.Half()), n.Parks) {
				p.lines = false
				n.Aside.Aisles++
			}
		}
		pieces = append(pieces, p)
	}
	levels(pieces)
	var kept []piece
	for _, p := range pieces {
		if p.level > 0 {
			p.across = p.across.decked()
		}
		if p.lines {
			kept = append(kept, p)
		}
	}
	if walks := sidewalks(lines); len(walks) > 0 {
		var err error
		if kept, err = n.besides(kept, walks, t); err != nil {
			return nil, err
		}
	}
	n.join(kept)
	n.crumbs(t)
	n.place(t)
	n.crossings()
	for _, level := range n.levels() {
		n.settle(level, t)
	}
	n.land()
	if len(lines) > 0 {
		// the footways lie where the roads' pavements by the kerb are not kept, and the land
		// is told again with them across it
		n.footways(lines, t)
		n.Reaches = nil
		n.reach(n.order)
	}
	if t.laysCrossings() {
		n.walkCrossings(features, t)
	}
	return n, nil
}

// sidewalks are the pavement lines among footways' lines, its flights of steps left out: a
// flight is never a road's pavement
func sidewalks(lines []footLine) []footLine {
	var out []footLine
	for _, l := range lines {
		if !l.flight {
			out = append(out, l)
		}
	}
	return out
}

// under reports whether the map says a road lies under the ground or within, with no tunnel
func under(tags map[string]string) bool {
	if v := tags["tunnel"]; v != "" && v != "no" {
		return false
	}
	return tags["location"] == "underground" || tags["indoor"] != "" && tags["indoor"] != "no"
}

// apart is how many of a road's sides have a pavement the map draws as a line of its own
func apart(tags map[string]string) int {
	switch {
	case tags["sidewalk"] == "separate" || tags["sidewalk:both"] == "separate":
		return 2
	}
	n := 0
	for _, k := range []string{"sidewalk:left", "sidewalk:right"} {
		if tags[k] == "separate" {
			n++
		}
	}
	return n
}

func tagged(tags map[string]string, key string) bool {
	v := tags[key]
	return v != "" && v != "no"
}

// Standing is the bridge tag of a bridge that stands whatever it crosses: one a game builds.
const Standing = "standing"

// levels says which level every piece runs on. Bridges that share a point are one run, over a
// road on a level of its own where one of them crosses the line of a road outside the run that
// is no tunnel, at a place they share no point, or is told Standing; a run that crosses none
// lies with the ground.
// Tunnels sharing a point are one run too, under the ground, but a building's passage and a run
// shorter than passageMost crossing no road of the ground. A layer tag lifts or sinks a run
// further.
func levels(ps []piece) {
	type seg struct{ p, i int }
	grid := map[[2]int][]seg{}
	cell := func(v float64) int { return int(math.Floor(v / crossCell)) }
	cells := func(a, b xy, fn func([2]int)) {
		for gx := cell(min(a.x, b.x)); gx <= cell(max(a.x, b.x)); gx++ {
			for gy := cell(min(a.y, b.y)); gy <= cell(max(a.y, b.y)); gy++ {
				fn([2]int{gx, gy})
			}
		}
	}
	for pi, p := range ps {
		for i := 0; i+1 < len(p.pts); i++ {
			cells(p.pts[i], p.pts[i+1], func(k [2]int) { grid[k] = append(grid[k], seg{pi, i}) })
		}
	}
	crossed := func(pi int, counts func(o int) bool) bool {
		p := ps[pi]
		found := false
		for i := 0; i+1 < len(p.pts) && !found; i++ {
			a, b := p.pts[i], p.pts[i+1]
			cells(a, b, func(k [2]int) {
				for _, s := range grid[k] {
					if found || s.p == pi || !counts(s.p) {
						continue
					}
					q := ps[s.p].pts
					c, d := q[s.i], q[s.i+1]
					ka, kb, kc, kd := pointOf(a), pointOf(b), pointOf(c), pointOf(d)
					if ka == kc || ka == kd || kb == kc || kb == kd {
						continue
					}
					if _, _, ok := meet(a, b, c, d); ok {
						found = true
					}
				}
			})
		}
		return found
	}
	runs := func(pick func(piece) bool) [][]int {
		parent := map[int]int{}
		var find func(int) int
		find = func(i int) int {
			if parent[i] != i {
				parent[i] = find(parent[i])
			}
			return parent[i]
		}
		at := map[point]int{}
		var order []int
		for pi, p := range ps {
			if !pick(p) {
				continue
			}
			parent[pi] = pi
			order = append(order, pi)
			for _, e := range p.ends {
				if o, ok := at[e]; ok {
					parent[find(pi)] = find(o)
				} else {
					at[e] = pi
				}
			}
		}
		by := map[int][]int{}
		var roots []int
		for _, pi := range order {
			r := find(pi)
			if len(by[r]) == 0 {
				roots = append(roots, r)
			}
			by[r] = append(by[r], pi)
		}
		out := make([][]int, len(roots))
		for i, r := range roots {
			out[i] = by[r]
		}
		return out
	}
	layer := func(p piece) int {
		l, _ := strconv.Atoi(p.road.Tags["layer"])
		return l
	}
	for _, run := range runs(func(p piece) bool { return tagged(p.road.Tags, "bridge") }) {
		in := map[int]bool{}
		for _, pi := range run {
			in[pi] = true
		}
		over, lift := false, 1
		for _, pi := range run {
			over = over || crossed(pi, func(o int) bool {
				return !in[o] && !tagged(ps[o].road.Tags, "tunnel")
			})
			over = over || ps[pi].road.Tags["bridge"] == Standing
			lift = max(lift, layer(ps[pi]))
		}
		if over {
			for _, pi := range run {
				ps[pi].level = lift
			}
		}
	}
	tunnel := func(p piece) bool {
		return tagged(p.road.Tags, "tunnel") && !tagged(p.road.Tags, "bridge")
	}
	for _, run := range runs(tunnel) {
		passage, total, sink := true, 0.0, -1
		for _, pi := range run {
			passage = passage && ps[pi].road.Tags["tunnel"] == "building_passage"
			total += lengthOf(ps[pi].pts)
			sink = min(sink, layer(ps[pi]))
		}
		under := false
		for _, pi := range run {
			under = under || crossed(pi, func(o int) bool {
				return ps[o].level == 0 && !tunnel(ps[o])
			})
		}
		if (passage || total < passageMost) && !under {
			continue
		}
		for _, pi := range run {
			ps[pi].level = sink
		}
	}
}

// join makes the stretches of the pieces: two of one highway, cross-section, level and ring
// meeting alone at a point, no other level's road ending there, are one
func (n *Network) join(ps []piece) {
	type pend struct {
		p     int
		start bool
	}
	at := map[point][]pend{}
	for pi, p := range ps {
		at[p.ends[0]] = append(at[p.ends[0]], pend{pi, true})
		at[p.ends[1]] = append(at[p.ends[1]], pend{pi, false})
	}
	joins := func(k point) (pend, pend, bool) {
		es := at[k]
		if len(es) != 2 || es[0].p == es[1].p {
			return pend{}, pend{}, false
		}
		a, b := ps[es[0].p], ps[es[1].p]
		ok := a.road.Highway == b.road.Highway && a.level == b.level && a.ring == b.ring &&
			a.across.same(b.across)
		return es[0], es[1], ok
	}
	used := make([]bool, len(ps))
	chain := func(first pend) {
		var pts []xy
		var tags map[string]string
		cur := first
		for whole := true; ; whole = false {
			p := ps[cur.p]
			used[cur.p] = true
			path := append([]xy(nil), p.pts...)
			if !cur.start {
				reverse(path)
			}
			if len(pts) > 0 {
				path = path[1:]
			}
			pts = append(pts, path...)
			tags = common(tags, p.road.Tags, whole)
			far := p.ends[1]
			if !cur.start {
				far = p.ends[0]
			}
			a, b, ok := joins(far)
			if !ok {
				break
			}
			next := a
			if a.p == cur.p {
				next = b
			}
			if used[next.p] {
				break
			}
			cur = next
		}
		p := ps[first.p]
		n.Stretches = append(n.Stretches, Stretch{
			Highway: p.road.Highway, Tags: tags, Across: p.across, Level: p.level,
			Ring: p.ring, Path: vecs(pts), Inner: -1,
		})
	}
	// a chain begins where a piece's end cannot be joined; what is left closes on itself
	for pi, p := range ps {
		for e, k := range p.ends {
			if _, _, ok := joins(k); !ok && !used[pi] {
				chain(pend{pi, e == 0})
			}
		}
	}
	for pi := range ps {
		if !used[pi] {
			chain(pend{pi, true})
		}
	}
}

// crumbs drops the stretches ending loose that are shorter than their carriageway is wide: a
// map's crumb, lying whole within the ground of the road it leaves, where a junction would take
// it in and its end's cap stand past that road's far kerb
func (n *Network) crumbs(t Table) {
	ends := map[point]int{}
	for _, s := range n.Stretches {
		ends[pointOf(xyOf(s.Path[0]))]++
		ends[pointOf(xyOf(s.Path[len(s.Path)-1]))]++
	}
	loose := func(v geom.Vec) bool { return ends[pointOf(xyOf(v))] == 1 && !onEdgeOf(v, t.Size) }
	kept := n.Stretches[:0]
	for _, s := range n.Stretches {
		if s.Ring || lengthOf(xys(s.Path)) >= 2*float64(s.Across.Half()) ||
			!loose(s.Path[0]) && !loose(s.Path[len(s.Path)-1]) {
			kept = append(kept, s)
		}
	}
	n.Stretches = kept
}

// common is the tags two sets share alike, the first set taken whole
func common(have, more map[string]string, first bool) map[string]string {
	if first {
		out := make(map[string]string, len(more))
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	for k, v := range have {
		if more[k] != v {
			delete(have, k)
		}
	}
	return have
}

// place smooths the stretches and makes their places, each level's own
func (n *Network) place(t Table) {
	type key struct {
		at    point
		level int
	}
	index := map[key]int{}
	byPoint := map[point][]int{}
	for si := range n.Stretches {
		s := &n.Stretches[si]
		raw := xys(s.Path)
		path := smoothed(raw, fillet)
		s.Path, s.Length = vecs(path), float32(lengthOf(path))
		for e, p := range [2]xy{raw[0], raw[len(raw)-1]} {
			k := key{pointOf(p), s.Level}
			pi, ok := index[k]
			if !ok {
				pi = len(n.Places)
				index[k] = pi
				n.Places = append(n.Places, Place{At: p.placed(), Level: s.Level, Junction: -1})
				byPoint[k.at] = append(byPoint[k.at], pi)
			}
			s.Places[e] = pi
			n.Places[pi].Ends = append(n.Places[pi].Ends, End{Stretch: si, First: e == 0})
		}
	}
	for pi := range n.Places {
		p := &n.Places[pi]
		for _, o := range byPoint[pointOf(xyOf(p.At))] {
			if o != pi {
				p.Onward = append(p.Onward, o)
			}
		}
		sort.SliceStable(p.Ends, func(i, j int) bool {
			a, b := n.outward(p.Ends[i]).away(), n.outward(p.Ends[j]).away()
			return math.Atan2(a.y, a.x) < math.Atan2(b.y, b.x)
		})
		ring := false
		for _, e := range p.Ends {
			ring = ring || n.Stretches[e.Stretch].Ring
		}
		switch {
		case len(p.Ends) >= 3 || ring:
			p.Kind = Meeting
		case len(p.Ends) == 2:
			a, b := n.outward(p.Ends[0]).away(), n.outward(p.Ends[1]).away()
			p.Kind = Joint
			if p.Ends[0].Stretch == p.Ends[1].Stretch ||
				math.Abs(math.Pi-math.Acos(math.Max(-1, math.Min(1, a.dot(b))))) >= jointTurn {
				p.Kind = Meeting
			}
		case len(p.Onward) > 0:
			p.Kind = Portal
		case onEdgeOf(p.At, t.Size):
			p.Kind = Edge
		default:
			p.Kind = DeadEnd
		}
	}
}

// onEdgeOf reports whether a place lies on the edge of a level of a size
func onEdgeOf(at, size geom.Vec) bool {
	if size.X <= 0 || size.Y <= 0 {
		return false
	}
	const near = 0.01
	return at.X <= near || at.Y <= near || at.X >= size.X-near || at.Y >= size.Y-near
}

// outward is a stretch's line from one of its ends
func (n *Network) outward(e End) *line {
	p := xys(n.Stretches[e.Stretch].Path)
	if !e.First {
		reverse(p)
	}
	return lineOf(p)
}

// levels are the levels the stretches run on, the lowest first
func (n *Network) levels() []int {
	var out []int
	for _, s := range n.Stretches {
		if !slices.Contains(out, s.Level) {
			out = append(out, s.Level)
		}
	}
	slices.Sort(out)
	return out
}
