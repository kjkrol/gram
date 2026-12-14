package mosaic

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// What KeepStoreys finds of a level's storeys, counted.
const (
	toldComplex   = "a complex of roads off the ground"
	toldStorey    = "a storey"
	toldCells     = "a cell of storeys: %d"
	toldCorner    = "a way stepped through a corner"
	toldCut       = "a way cut where its cells share no edge"
	toldOffCells  = "a way's piece over no cell, the way cut there"
	toldGap       = "a way's piece in a gap between cells, the nearest's"
	toldOver      = "a cell of more than three storeys"
	toldOverThree = "a storey left out of a cell of more than three, of the rank %d"
	toldShallow   = "a tube with less ground over its floor than its room"
	toldShallowM  = "a metre of a tube with less ground over its floor than its room"
	toldHeadIn    = "a head lying within its road's cell"
	toldHeadBy    = "a head lying beside its road's cell, a metre off at the most"
	toldAstray    = "a head lying on no cell of its road"
	// the landings, where there is no cell to cross from, by why
	toldLandMouth  = "a landing at a tube's dead-end mouth"
	toldLandNoCell = "a landing at a head on no cell"
	toldLandWithin = "a landing at a head of a way within its head's cell"
	toldOverLand   = "a cell of more than three storeys, a landing one among them"
	toldNoCross    = "a landing storey with no crossing"
	toldMixed      = "a storey holding a deck's and a tube's part"
	toldDead       = "a dead end"
	toldShapeless  = "an end at a junction off the ground with no shape"
	toldLongest    = "the longest way within one cell"
	toldOverAgain  = "a cell of more than three storeys, a way coming back into it"
	// how far a way runs outside its own cell and comes back, beyond a head over the head's
	// cell, and the farthest it lies off its cell's region
	toldOutside    = "the longest stretch of a way outside its own cell"
	toldBeyondHead = "the longest stretch of a way beyond its head"
	toldFarthest   = "the farthest a way lies off its cell's region"
	// a cell of more than three storeys whose pieces of one way were joined into one, and the
	// farthest such a way lies off the cell's region between them
	toldJoined    = "a cell of more than three storeys joining the pieces of one way"
	toldFarJoined = "the farthest a way joined in a cell lies off its region"
	// what the landing storeys measure: the way from a head's or a mouth's landing to its
	// storey's nearest crossing, and how far off its cell's own ground the storey stands there
	measHeadWay  = "the way from a head's landing to its first crossing"
	measMouthWay = "the way from a mouth's landing to its first crossing"
	measHeadOff  = "a head's landing storey off its cell's ground at its first crossing"
	measMouthOff = "a mouth's landing storey off its cell's ground at its first crossing"
)

const (
	// how far in from a tube's mouth the ground over it is held in full (site's portalSkip and
	// portalRise), and how far apart along it the ground over it is read, metres
	coverFrom = 9.0
	coverStep = 1.0
	// how far apart a hub's leg's stations stand, metres
	legStep = 2.0
	// how far off a cell's region a way leaving it and coming back stays the cell's at the
	// least, and how far apart along it its strays are read, metres
	stickAway = 3.0
	strayStep = 1.0
	// how near two places where a way crosses edges are one, how near a cell's edge a head lies
	// beside it and on it, metres
	crossNear = 1e-4
	edgeNear  = 1.0
	onEdge    = 0.01
	// the side of the squares the cells under the roads off the ground are found by place in
	storeySquare = 64.0
)

// Storeyed is what was found of a level's storeys as they were written: counts by what each is,
// of each the three worst places, the worst first, and the medians of what is measured.
type Storeyed struct {
	Told   map[string]int
	Worst  map[string][]Worst
	Median map[string]float32
}

// Worst is a place found, and by how much, metres where it is a length.
type Worst struct {
	At geom.Vec
	By float32
}

func (s *Storeyed) count(what string, k int) {
	if k != 0 {
		s.Told[what] += k
	}
}

func (s *Storeyed) worst(what string, at geom.Vec, by float32) {
	w := append(s.Worst[what], Worst{at, by})
	slices.SortStableFunc(w, func(a, b Worst) int { return cmp.Compare(b.By, a.By) })
	s.Worst[what] = w[:min(len(w), 3)]
}

// KeepStoreys writes the storeys of the cells of the level in tiles in dir, its manifest name,
// baked before (Bake): each connected piece of its roads off the ground within a cell a storey
// of it, the cells' own read from its tiles; and tells what it found. n is the network its
// board is of, nil the roads its overview keeps.
func KeepStoreys(m Map, n *roads.Network, dir, name string, b Baking) (Storeyed, error) {
	told := Storeyed{Told: map[string]int{}, Worst: map[string][]Worst{},
		Median: map[string]float32{}}
	l := m.level
	if l == nil {
		return told, errors.New("mosaic: storeys are written once a level's tiles carry its " +
			"board")
	}
	side, _ := l.Tiled()
	if n == nil {
		tier := 0
		if l.Tier(mapfile.Overview) {
			tier = mapfile.Overview
		}
		features, err := roadFeatures(l, tier)
		if err != nil {
			return told, err
		}
		bare, _ := m.unheld()
		_, features = m.roadsOf(l, features, bare)
		// the network the board was laid by, whose stretches and junctions its cells are of
		if n, err = networkOf(l, features, m.bands); err != nil {
			return told, err
		}
	}
	m = m.filled().held(n)
	rank := b.Ranks
	if rank == nil {
		rank = LineRank
	}
	cells, err := cellsRead(l, side)
	if err != nil {
		return told, err
	}
	st := storeying{m: m, n: n, cells: cells, rank: rank, told: &told,
		measured: map[string][]float32{}}
	storeys := st.lay()
	for what, vs := range st.measured {
		slices.Sort(vs)
		told.Median[what] = vs[len(vs)/2]
	}
	over := side * (1 << mapfile.Overview)
	cols, rows := int(f32.Ceil(l.Width/over)), int(f32.Ceil(l.Height/over))
	tiles := make([][]mapfile.Storey, cols*rows)
	for _, s := range storeys {
		mid := cells[s.Cell].Middle
		c := min(max(int(mid.X/over), 0), cols-1)
		r := min(max(int(mid.Y/over), 0), rows-1)
		tiles[r*cols+c] = append(tiles[r*cols+c], s)
	}
	for t, ss := range tiles {
		if err := mapfile.KeepStoreys(dir, t%cols, t/cols, site.Rules, ss); err != nil {
			return told, err
		}
	}
	counts := map[string]int{}
	for k, v := range told.Told {
		if v != 0 {
			counts[k] = v
		}
	}
	return told, mapfile.KeepStoreyed(dir, name, counts, m.bands)
}

// cellsRead are the cells of the game's a level's tiles keep, by their numbers
func cellsRead(l *mapfile.File, side float32) ([]*mapfile.Cell, error) {
	cols, rows := int(f32.Ceil(l.Width/side)), int(f32.Ceil(l.Height/side))
	tiles := make([][]mapfile.Cell, cols*rows)
	errs := make([]error, len(tiles))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				tiles[i], errs[i] = l.CellsOf(i%cols, i/cols, site.Rules)
			}
		})
	}
	for i := range tiles {
		next <- i
	}
	close(next)
	wg.Wait()
	total := 0
	for i, t := range tiles {
		if errs[i] != nil {
			return nil, errs[i]
		}
		total += len(t)
	}
	all := make([]*mapfile.Cell, total)
	for _, t := range tiles {
		for k := range t {
			c := &t[k]
			if int(c.ID) >= total || all[c.ID] != nil {
				return nil, fmt.Errorf("mosaic: the level's cell %d is out of its %d or twice",
					c.ID, total)
			}
			all[c.ID] = c
		}
	}
	return all, nil
}

// storeying is a level's storeys being worked out: the roads off the ground as one graph of
// edges, decks and hubs' legs, joined at nodes, cut by the cells into pieces
type storeying struct {
	m     Map
	n     *roads.Network
	cells []*mapfile.Cell
	rank  func(string) uint8
	told  *Storeyed
	// the cells under the roads off the ground by the squares of storeySquare their boxes meet,
	// and their rings as places
	index map[[2]int][]int32
	rings map[int32][][]geom.Vec
	edges []sEdge
	// by node, a place of it and the cell it lies in
	nodes []geom.Vec
	held  []int32
	// what of the hubs became an edge, by its junction
	hubOf map[int]int
	// how many edges' ends each node joins, and the ways within their heads' cells waiting
	// at a node for the way they go on into
	degree  map[int]int
	pending map[int]pendingHead
	// the values of each measure
	measured map[string][]float32
}

// sEdge is a deck or a hub's leg: its line and how far along it each of its places lies, the
// deck (with how far along it a length along the line is) or the hub it is of, half its width
// walked, whether it runs under the ground, its road's rank and its ends
type sEdge struct {
	pts   []geom.Vec
	at    []float64
	deck  *site.Deck
	scale float64
	hub   int
	half  float32
	under bool
	rank  uint8
	ends  [2]sEnd
}

// endKind is what an edge's or a piece's end is
type endKind uint8

const (
	endJoint endKind = iota
	endGround
	endLanding
	endDead
	endCross
)

// sEnd is an edge's end: a node it joins others at, a road of the ground it meets, the
// junction's or the stretches' whose cells its head lies in, a tube's mouth where it ends, or
// dead
type sEnd struct {
	kind      endKind
	node      int
	junction  int32
	stretches []int32
}

func (e *sEdge) total() float64 { return e.at[len(e.at)-1] }

func (e *sEdge) point(s float64) geom.Vec {
	k, _ := slices.BinarySearch(e.at, s)
	k = min(max(k, 1), len(e.at)-1)
	a, b := e.pts[k-1], e.pts[k]
	t := 0.0
	if d := e.at[k] - e.at[k-1]; d > 0 {
		t = min(max((s-e.at[k-1])/d, 0), 1)
	}
	return between(a, b, t)
}

// height is the edge's carriageway's height s along it and its rise across a metre to its left
func (e *sEdge) height(st *storeying, s float64) (float32, float32) {
	if e.deck != nil {
		sd := float32(s * e.scale)
		h := e.deck.Height(sd, 0)
		return h, e.deck.Height(sd, 1) - h
	}
	return st.m.off.Hubs[e.hub].Height(e.point(s)), 0
}

// sPiece is an edge's piece within a cell, from s0 to s1 along it, its ends and the storey it
// is of
type sPiece struct {
	edge   int
	cell   int32
	s0, s1 float64
	ends   [2]pEnd
	group  int
}

// pEnd is a piece's end: a node, the piece it crosses into, the cell whose ground it crosses
// into at a head, a landing, at a head or at a tube's mouth, or a dead end
type pEnd struct {
	kind  endKind
	node  int
	other int
	cell  int32
	head  bool
}

func (st *storeying) node(at geom.Vec) int {
	st.nodes = append(st.nodes, at)
	return len(st.nodes) - 1
}

// lay works out the storeys of the cells under the roads off the ground
func (st *storeying) lay() []mapfile.Storey {
	o := st.m.off
	if o == nil || len(o.Decks) == 0 {
		return nil
	}
	st.graph()
	st.indexCells()
	st.held = make([]int32, len(st.nodes))
	for i, at := range st.nodes {
		st.held[i] = st.locate(at)
	}
	st.degree, st.pending = map[int]int{}, map[int]pendingHead{}
	for _, e := range st.edges {
		for _, end := range e.ends {
			if end.kind == endJoint {
				st.degree[end.node]++
			}
		}
	}
	var pieces []sPiece
	for ei := range st.edges {
		pieces = st.cut(ei, pieces)
	}
	for _, node := range slices.Sorted(maps.Keys(st.pending)) {
		st.landed(pieces, st.pending[node])
	}
	return st.storeys(pieces)
}

// graph makes the decks and the hubs' legs edges, joined at nodes: the places where stretches
// off the ground meet or go on onto another level off it, a hub's middle and where a leg leaves
// a deck's end
func (st *storeying) graph() {
	o, n := st.m.off, st.n
	parent := make([]int, len(n.Places))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for pi, p := range n.Places {
		if p.Level == 0 {
			continue
		}
		for _, q := range p.Onward {
			if n.Places[q].Level != 0 {
				parent[find(q)] = find(pi)
			}
		}
	}
	placeNode := map[int]int{}
	st.hubOf = map[int]int{}
	hubNode := map[int]int{}
	for h := range o.Hubs {
		j := n.Junctions[o.Hubs[h].Junction]
		var x, y float64
		for _, pi := range j.Places {
			x += float64(n.Places[pi].At.X)
			y += float64(n.Places[pi].At.Y)
		}
		k := float64(max(len(j.Places), 1))
		st.hubOf[o.Hubs[h].Junction] = h
		hubNode[h] = st.node(geom.NewVec(float32(x/k), float32(y/k)))
	}
	for di := range o.Decks {
		d := &o.Decks[di]
		if len(d.Path) < 2 {
			continue
		}
		s := n.Stretches[d.Stretch]
		e := sEdge{pts: d.Path, deck: d, hub: -1, half: walkedHalf(d), under: d.Tube,
			rank: st.rank(s.Highway)}
		e.at = make([]float64, len(d.Path))
		for k := 1; k < len(d.Path); k++ {
			e.at[k] = e.at[k-1] + dist64(d.Path[k-1], d.Path[k])
		}
		if e.total() <= 0 {
			continue
		}
		e.scale = float64(d.Length()) / e.total()
		var legs []sEdge
		for end := range 2 {
			at := d.Path[0]
			if end == 1 {
				at = d.Path[len(d.Path)-1]
			}
			pi := s.Places[end]
			p := n.Places[pi]
			var ground []int
			for _, q := range p.Onward {
				if n.Places[q].Level == 0 {
					ground = append(ground, q)
				}
			}
			h, hubbed := st.hubOf[p.Junction]
			switch {
			case len(ground) > 0:
				e.ends[end] = sEnd{kind: endGround, junction: -1}
				for _, q := range ground {
					st.lands(&e.ends[end], n.Places[q])
				}
			case p.Junction >= 0 && n.Junctions[p.Junction].Level == 0:
				e.ends[end] = sEnd{kind: endGround, junction: int32(p.Junction)}
			case p.Junction >= 0 && hubbed:
				mid := hubNode[h]
				if dist64(at, st.nodes[mid]) < 0.01 {
					e.ends[end] = sEnd{kind: endJoint, node: mid}
					break
				}
				joint := st.node(at)
				e.ends[end] = sEnd{kind: endJoint, node: joint}
				legs = append(legs, st.leg(h, at, st.nodes[mid], joint, mid, e))
			case p.Junction >= 0 && n.Junctions[p.Junction].Level != 0:
				e.ends[end] = sEnd{kind: endDead}
				st.told.count(toldShapeless, 1)
				st.told.worst(toldShapeless, at, 0)
			case len(p.Ends) > 1 || find(pi) != pi || hasOnward(n, pi):
				r := find(pi)
				node, ok := placeNode[r]
				if !ok {
					node = st.node(at)
					placeNode[r] = node
				}
				e.ends[end] = sEnd{kind: endJoint, node: node}
			case d.Tube && p.Kind == roads.DeadEnd:
				e.ends[end] = sEnd{kind: endLanding}
			case p.Kind == roads.DeadEnd && st.footed(&e, end):
				e.ends[end] = sEnd{kind: endGround, junction: -1}
			default:
				e.ends[end] = sEnd{kind: endDead}
			}
		}
		st.edges = append(st.edges, e)
		st.edges = append(st.edges, legs...)
	}
}

// hasOnward reports whether a place goes on onto another level off the ground
func hasOnward(n *roads.Network, pi int) bool {
	for _, q := range n.Places[pi].Onward {
		if n.Places[q].Level != 0 {
			return true
		}
	}
	return false
}

// lands has an end meeting the ground land on the cells of a place of the ground: its
// junction's and its stretches'
func (st *storeying) lands(e *sEnd, p roads.Place) {
	if p.Junction >= 0 {
		e.junction = int32(p.Junction)
	}
	for _, end := range p.Ends {
		e.stretches = append(e.stretches, int32(end.Stretch))
	}
}

// leg is a hub's leg from a deck's end to its middle
func (st *storeying) leg(h int, from, to geom.Vec, fromNode, toNode int, deck sEdge) sEdge {
	l := dist64(from, to)
	return sEdge{pts: []geom.Vec{from, to}, at: []float64{0, l}, hub: h, half: deck.half,
		under: st.m.off.Hubs[h].Tube, rank: deck.rank,
		ends: [2]sEnd{{kind: endJoint, node: fromNode}, {kind: endJoint, node: toNode}}}
}

// walkedHalf is how far either side of a deck's line its strips reach
func walkedHalf(d *site.Deck) float32 {
	half := d.Half
	for _, b := range d.Bands {
		half = max(half, f32.Abs(b.From), f32.Abs(b.To))
	}
	return half
}

// indexCells finds the cells whose boxes meet a square of storeySquare some road off the
// ground reaches
func (st *storeying) indexCells() {
	sq := func(v float32) int { return int(math.Floor(float64(v) / storeySquare)) }
	near := map[[2]int]bool{}
	mark := func(lo, hi geom.Vec, grow float32) {
		for x := sq(lo.X - grow); x <= sq(hi.X+grow); x++ {
			for y := sq(lo.Y - grow); y <= sq(hi.Y+grow); y++ {
				near[[2]int{x, y}] = true
			}
		}
	}
	for _, e := range st.edges {
		for k := 1; k < len(e.pts); k++ {
			a, b := e.pts[k-1], e.pts[k]
			mark(geom.NewVec(min(a.X, b.X), min(a.Y, b.Y)), geom.NewVec(max(a.X, b.X),
				max(a.Y, b.Y)), edgeNear+1)
		}
	}
	st.index = map[[2]int][]int32{}
	st.rings = map[int32][][]geom.Vec{}
	for id, c := range st.cells {
		lo, hi := c.Box.TopLeft, c.Box.BottomRight
		for x := sq(lo.X); x <= sq(hi.X); x++ {
			for y := sq(lo.Y); y <= sq(hi.Y); y++ {
				if key := [2]int{x, y}; near[key] {
					st.index[key] = append(st.index[key], int32(id))
					if _, ok := st.rings[int32(id)]; !ok {
						st.rings[int32(id)] = ringsOf(c)
					}
				}
			}
		}
	}
}

func ringsOf(c *mapfile.Cell) [][]geom.Vec {
	out := make([][]geom.Vec, len(c.Rings))
	for i, r := range c.Rings {
		out[i] = make([]geom.Vec, len(r))
		for k, cn := range r {
			out[i][k] = cn.At
		}
	}
	return out
}

// near are the cells the index holds round a place
func (st *storeying) near(at geom.Vec) []int32 {
	return st.index[[2]int{int(math.Floor(float64(at.X) / storeySquare)),
		int(math.Floor(float64(at.Y) / storeySquare))}]
}

// locate is the cell a place lies in, -1 none
func (st *storeying) locate(at geom.Vec) int32 {
	for _, c := range st.near(at) {
		if inRings(st.rings[c], at) {
			return c
		}
	}
	return -1
}

// nearest is the cell whose outline passes nearest a place lying in none, edgeNear off at the
// most; -1 none
func (st *storeying) nearest(at geom.Vec) int32 {
	best, near := float32(edgeNear), int32(-1)
	for _, c := range st.near(at) {
		if d := dist(st.rings[c], at); d < best {
			best, near = d, c
		}
	}
	return near
}

// cut cuts an edge into its pieces within the cells, each end told what it is: a node's piece
// in its node's cell, two pieces of cells sharing no edge stepped through a cell sharing one
// with both, a piece keeping what of the way leaves its cell and comes back near (sticky), and
// the way from a head a piece of the cell beyond the head's, crossing into the head's ground:
// a way lying within its head's cell up to a node joining one other edge alone is the cell's
// beyond along that edge
func (st *storeying) cut(ei int, out []sPiece) []sPiece {
	e := &st.edges[ei]
	breaks := slices.Clone(e.at)
	sq := func(v float32) int { return int(math.Floor(float64(v) / storeySquare)) }
	for k := 1; k < len(e.pts); k++ {
		a, b := e.pts[k-1], e.pts[k]
		seen := map[int32]bool{}
		for x := sq(min(a.X, b.X)); x <= sq(max(a.X, b.X)); x++ {
			for y := sq(min(a.Y, b.Y)); y <= sq(max(a.Y, b.Y)); y++ {
				for _, c := range st.index[[2]int{x, y}] {
					if seen[c] {
						continue
					}
					seen[c] = true
					for _, mt := range meetings(st.rings[c], a, b) {
						if mt.ring >= 0 {
							breaks = append(breaks, e.at[k-1]+mt.t*(e.at[k]-e.at[k-1]))
						}
					}
				}
			}
		}
	}
	slices.Sort(breaks)
	var ps []sPiece
	for i := 1; i < len(breaks); i++ {
		s0, s1 := breaks[i-1], breaks[i]
		if s1-s0 < crossNear {
			continue
		}
		mid := e.point((s0 + s1) / 2)
		c := st.locate(mid)
		if c < 0 {
			if c = st.nearest(mid); c >= 0 {
				st.told.count(toldGap, 1)
				st.told.worst(toldGap, mid, float32(s1-s0))
			}
		}
		if len(ps) > 0 && ps[len(ps)-1].cell == c {
			ps[len(ps)-1].s1 = s1
			continue
		}
		if len(ps) > 0 {
			s0 = ps[len(ps)-1].s1
		}
		ps = append(ps, sPiece{edge: ei, cell: c, s0: s0, s1: s1})
	}
	if len(ps) == 0 {
		return out
	}
	ps[0].s0, ps[len(ps)-1].s1 = 0, e.total()
	ps = st.headed(e, ps)
	ps = st.stubbed(e, ps)
	var runs [][]sPiece
	var run []sPiece
	for _, p := range ps {
		if p.cell < 0 {
			st.told.count(toldOffCells, 1)
			st.told.worst(toldOffCells, e.point(p.s0), float32(p.s1-p.s0))
			if len(run) > 0 {
				runs, run = append(runs, run), nil
			}
			continue
		}
		if len(run) > 0 && !st.share(run[len(run)-1].cell, p.cell) {
			if via, ok := st.stepVia(run[len(run)-1].cell, p.cell, e.point(p.s0)); ok {
				run = append(run, sPiece{edge: ei, cell: via, s0: p.s0, s1: p.s0})
				st.told.count(toldCorner, 1)
				st.told.worst(toldCorner, e.point(p.s0), 0)
			} else {
				st.told.count(toldCut, 1)
				st.told.worst(toldCut, e.point(p.s0), 0)
				runs, run = append(runs, run), nil
			}
		}
		run = append(run, p)
	}
	if len(run) > 0 {
		runs = append(runs, run)
	}
	for ri, run := range runs {
		run = st.sticky(e, run)
		for k := range run {
			run[k].ends = [2]pEnd{{kind: endCross}, {kind: endCross}}
		}
		headed := false
		var first sPiece
		switch {
		case run[0].s0 > 0 && ri == 0 && e.ends[0].kind == endGround:
			run[0].ends[0] = st.landing(toldLandNoCell, e.point(run[0].s0), true)
		case run[0].s0 > 0:
			run[0].ends[0] = pEnd{kind: endDead}
		case e.ends[0].kind == endGround && len(run) > 1:
			head := run[0]
			run = run[1:]
			st.beyond(e, run[0].cell, head)
			run[0].s0, run[0].ends[0] = head.s0, pEnd{kind: endGround, cell: head.cell}
			headed, first = true, head
		case e.ends[0].kind == endGround && len(run) == 1 && run[0].s1 == e.total() &&
			st.alone(e.ends[1]):
			st.pending[e.ends[1].node] = pendingHead{run[0].cell, []int{len(out)}, 0}
			run[0].ends[0] = pEnd{kind: endLanding, head: true}
		case e.ends[0].kind == endGround:
			run[0].ends[0] = st.landing(toldLandWithin, e.point(0), true)
		case e.ends[0].kind == endJoint && st.pendingIn(e.ends[0].node, run[0].cell, len(out)):
			p := st.pending[e.ends[0].node]
			delete(st.pending, e.ends[0].node)
			run[0].ends[0] = st.endOf(e.ends[0], e.point(0))
			if len(run) > 1 {
				head := run[0]
				run = run[1:]
				run[0].s0, run[0].ends[0] = head.s0, head.ends[0]
				st.relabel(out, p, run[0].cell)
			} else if p.pieces = append(p.pieces, len(out)); run[0].s1 == e.total() &&
				st.alone(e.ends[1]) {
				st.pending[e.ends[1].node] = p
			} else {
				st.landed(out, p)
			}
		default:
			run[0].ends[0] = st.endOf(e.ends[0], e.point(0))
		}
		last := len(run) - 1
		switch {
		case run[last].s1 < e.total():
			run[last].ends[1] = pEnd{kind: endDead}
		case e.ends[1].kind == endGround && len(run) > 1:
			head := run[last]
			run = run[:last]
			st.beyond(e, run[last-1].cell, head)
			run[last-1].s1, run[last-1].ends[1] = head.s1, pEnd{kind: endGround, cell: head.cell}
		case e.ends[1].kind == endGround && headed:
			// a way between two neighbouring cells: each keeps the stretch over the other, a
			// storey of its own crossing onto the other's ground at its head
			far := run[last]
			far.cell, far.s0 = first.cell, first.s1
			far.ends = [2]pEnd{{kind: endCross}, {kind: endGround, cell: run[last].cell}}
			st.beyond(e, far.cell, far)
			run[last].s1, run[last].ends[1] = first.s1, pEnd{kind: endCross}
			run = append(run, far)
			last++
		case e.ends[1].kind == endGround && len(run) == 1 && run[0].s0 == 0 &&
			st.alone(e.ends[0]):
			st.pending[e.ends[0].node] = pendingHead{run[0].cell, []int{len(out)}, 1}
			run[0].ends[1] = pEnd{kind: endLanding, head: true}
		case e.ends[1].kind == endGround:
			run[last].ends[1] = st.landing(toldLandWithin, e.point(e.total()), true)
		case e.ends[1].kind == endJoint && st.pendingIn(e.ends[1].node, run[last].cell, len(out)):
			p := st.pending[e.ends[1].node]
			delete(st.pending, e.ends[1].node)
			run[last].ends[1] = st.endOf(e.ends[1], e.point(e.total()))
			if len(run) > 1 {
				head := run[last]
				run = run[:last]
				run[last-1].s1, run[last-1].ends[1] = head.s1, head.ends[1]
				st.relabel(out, p, run[last-1].cell)
			} else if p.pieces = append(p.pieces, len(out)); run[0].s0 == 0 &&
				st.alone(e.ends[0]) {
				st.pending[e.ends[0].node] = p
			} else {
				st.landed(out, p)
			}
		default:
			run[last].ends[1] = st.endOf(e.ends[1], e.point(e.total()))
		}
		base := len(out)
		for k := range run {
			for end := range 2 {
				if run[k].ends[end].kind == endCross {
					run[k].ends[end].other = base + k + 2*end - 1
				}
			}
		}
		out = append(out, run...)
	}
	return out
}

// pendingHead is a way lying within its head's cell up to a node where it goes on into one
// edge alone, and on so through such nodes: the head's cell, the pieces, the first with the
// head at its end of that side
type pendingHead struct {
	head   int32
	pieces []int
	side   int
}

// alone reports whether an edge's end joins one other edge alone
func (st *storeying) alone(e sEnd) bool { return e.kind == endJoint && st.degree[e.node] == 2 }

// pendingIn reports whether a way within its head's cell waits at a node lying in a cell, an
// edge's but for the one whose pieces begin at from
func (st *storeying) pendingIn(node int, c int32, from int) bool {
	p, ok := st.pending[node]
	return ok && p.head == c && p.pieces[0] < from
}

// relabel gives a way that lay within its head's cell to the cell beyond, the way it goes on
// into, its head a crossing into the head's cell's ground
func (st *storeying) relabel(out []sPiece, p pendingHead, c int32) {
	for _, k := range p.pieces {
		out[k].cell = c
		st.beyond(&st.edges[out[k].edge], c, out[k])
	}
	out[p.pieces[0]].ends[p.side] = pEnd{kind: endGround, cell: p.head}
}

// landed counts a way within its head's cell that goes on into no cell beyond it: it lands at
// its head
func (st *storeying) landed(out []sPiece, p pendingHead) {
	e := &st.edges[out[p.pieces[0]].edge]
	at := e.point(0)
	if p.side == 1 {
		at = e.point(e.total())
	}
	st.landing(toldLandWithin, at, true)
}

// sticky is a run of an edge's pieces each in a cell sharing an edge with the next, a cell's
// piece keeping what of the way leaves it and comes back no farther off its region than the
// way's half width, stickAway at the least: the pieces of the cells it passes then made none
func (st *storeying) sticky(e *sEdge, run []sPiece) []sPiece {
	away := max(float64(e.half), stickAway)
	out := []sPiece{run[0]}
	for i := 1; i < len(run); {
		c := out[len(out)-1].cell
		back, far := -1, 0.0
		for j := i; j < len(run); j++ {
			if run[j].cell == c {
				back = j
				break
			}
			if far = max(far, st.strays(e, c, run[j].s0, run[j].s1)); far > away {
				break
			}
		}
		if back < 0 {
			out = append(out, run[i])
			i++
			continue
		}
		at := e.point(run[i].s0)
		st.told.worst(toldOutside, at, float32(run[back].s0-run[i].s0))
		st.told.worst(toldFarthest, at, float32(far))
		out[len(out)-1].s1 = run[back].s1
		i = back + 1
	}
	return out
}

// beyond notes how far a way runs past its head, over the head's cell, a storey of the cell
// beyond, and how far off that cell's region
func (st *storeying) beyond(e *sEdge, c int32, head sPiece) {
	at := e.point(head.s0)
	if head.s0 > 0 {
		at = e.point(head.s1)
	}
	st.told.worst(toldBeyondHead, at, float32(head.s1-head.s0))
	st.told.worst(toldFarthest, at, float32(st.strays(e, c, head.s0, head.s1)))
}

// strays is how far off a cell's region the way lies at the most from s0 to s1 along it
func (st *storeying) strays(e *sEdge, c int32, s0, s1 float64) float64 {
	rings := ringsOrRead(st, c)
	far := 0.0
	for s := s0; ; s = min(s+strayStep, s1) {
		at := e.point(s)
		if !inRings(rings, at) {
			far = max(far, float64(dist(rings, at)))
		}
		if s >= s1 {
			break
		}
	}
	for k, a := range e.at {
		if a > s0 && a < s1 && !inRings(rings, e.pts[k]) {
			far = max(far, float64(dist(rings, e.pts[k])))
		}
	}
	return far
}

// footReach is how far off the ground a deck's dead end stands at the most to meet it, metres
const footReach = 1

// footed reports whether a deck's end stands on the ground: a dead end there meets the ground
// of the cell it lies in as one a road runs on from does
func (st *storeying) footed(e *sEdge, end int) bool {
	s := float64(end) * e.total()
	h, _ := e.height(st, s)
	return f32.Abs(h-st.m.Ground(e.point(s))) < footReach
}

// landing is a landing where there is no cell to cross from, counted by why
func (st *storeying) landing(why string, at geom.Vec, head bool) pEnd {
	st.told.count(why, 1)
	st.told.worst(why, at, 0)
	return pEnd{kind: endLanding, head: head}
}

// endOf is a piece's end where its edge ends on no ground
func (st *storeying) endOf(e sEnd, at geom.Vec) pEnd {
	switch e.kind {
	case endJoint:
		return pEnd{kind: endJoint, node: e.node}
	case endLanding:
		return st.landing(toldLandMouth, at, false)
	}
	return pEnd{kind: endDead}
}

// share reports whether two cells share a stretch of edge
func (st *storeying) share(a, b int32) bool {
	return st.neighbour(a, b) >= 0
}

// neighbour is which of a's neighbours b is, sharing a stretch of edge with it; -1 none
func (st *storeying) neighbour(a, b int32) int {
	for i, nb := range st.cells[a].Neighbours {
		if int32(nb.ID) == b && nb.Width > 0 {
			return i
		}
	}
	return -1
}

// stepVia is a cell sharing a stretch of edge with both a and b whose outline passes a place
func (st *storeying) stepVia(a, b int32, at geom.Vec) (int32, bool) {
	for _, nb := range st.cells[a].Neighbours {
		c := int32(nb.ID)
		if nb.Width <= 0 || !st.share(c, b) {
			continue
		}
		rings, ok := st.rings[c]
		if !ok {
			rings = ringsOf(st.cells[c])
		}
		if dist(rings, at) < edgeNear {
			return c, true
		}
	}
	return 0, false
}

// headed has each end of an edge meeting the ground, its head, start in the cell the head lies
// in, a cell of its road's where it lies on the edge of one, a piece of no length put there
// where the way runs on from another; and tells where it lies: within a cell of its road's,
// its junction's or its stretches', beside one, a metre off at the most, or not
func (st *storeying) headed(e *sEdge, ps []sPiece) []sPiece {
	for end := range 2 {
		if e.ends[end].kind != endGround {
			continue
		}
		k, s := 0, 0.0
		if end == 1 {
			k, s = len(ps)-1, e.total()
		}
		at := e.point(s)
		road := func(c int32) bool {
			cl := st.cells[c]
			if cl.Junction >= 0 && cl.Junction == e.ends[end].junction {
				return true
			}
			return cl.Stretch >= 0 && slices.Contains(e.ends[end].stretches, cl.Stretch)
		}
		told, in := toldAstray, st.locate(at)
		if in < 0 {
			in = st.nearest(at)
		}
		if in >= 0 && road(in) {
			told = toldHeadIn
		} else if in >= 0 {
			for _, nb := range st.cells[in].Neighbours {
				d := dist(ringsOrRead(st, int32(nb.ID)), at)
				if road(int32(nb.ID)) && d < edgeNear {
					told = toldHeadBy
					if d < onEdge {
						in = int32(nb.ID)
					}
					break
				}
			}
		}
		st.told.count(told, 1)
		if told != toldHeadIn {
			st.told.worst(told, at, 0)
		}
		if in < 0 || in == ps[k].cell {
			continue
		}
		stub := sPiece{edge: ps[k].edge, cell: in, s0: s, s1: s}
		if end == 0 {
			ps = append([]sPiece{stub}, ps...)
		} else {
			ps = append(ps, stub)
		}
	}
	return ps
}

func ringsOrRead(st *storeying, c int32) [][]geom.Vec {
	if r, ok := st.rings[c]; ok {
		return r
	}
	return ringsOf(st.cells[c])
}

// stubbed are an edge's pieces with a piece of no length in its node's cell put at an end
// joining others at a node lying in another cell than the end's piece
func (st *storeying) stubbed(e *sEdge, ps []sPiece) []sPiece {
	if end := e.ends[0]; end.kind == endJoint && st.held[end.node] != ps[0].cell {
		ps = append([]sPiece{{edge: ps[0].edge, cell: st.held[end.node]}}, ps...)
	}
	if end := e.ends[1]; end.kind == endJoint && st.held[end.node] != ps[len(ps)-1].cell {
		ps = append(ps, sPiece{edge: ps[0].edge, cell: st.held[end.node], s0: e.total(),
			s1: e.total()})
	}
	return ps
}

// sGroup is a storey taking shape: its cell, its pieces, its road's highest rank and its ways'
// length within the cell, its mean height and its level
type sGroup struct {
	cell    int32
	pieces  []int
	rank    uint8
	length  float64
	height  float64
	level   uint8
	dropped bool
	landing bool
	// joins are pieces of one way the storey joins along it outside its cell, each to the next
	joins [][2]int
}

// storeys gathers the pieces of each cell joined at nodes into its storeys, at most three a
// cell: the higher road's rank kept first, then the longer ways within the cell, the levels
// from the lowest
func (st *storeying) storeys(pieces []sPiece) []mapfile.Storey {
	parent := make([]int, len(pieces))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	at := map[[2]int]int{}
	for i, p := range pieces {
		for _, end := range p.ends {
			if end.kind != endJoint {
				continue
			}
			key := [2]int{int(p.cell), end.node}
			if j, ok := at[key]; ok {
				parent[find(i)] = find(j)
			} else {
				at[key] = i
			}
		}
	}
	complexes := st.complexes()
	byRoot := map[int]int{}
	var groups []sGroup
	for i := range pieces {
		r := find(i)
		g, ok := byRoot[r]
		if !ok {
			g = len(groups)
			byRoot[r] = g
			groups = append(groups, sGroup{cell: pieces[i].cell})
		}
		pieces[i].group = g
		gr := &groups[g]
		p := pieces[i]
		e := &st.edges[p.edge]
		gr.pieces = append(gr.pieces, i)
		gr.landing = gr.landing || p.ends[0].head || p.ends[1].head
		gr.rank = max(gr.rank, e.rank)
		gr.length += p.s1 - p.s0
		h0, _ := e.height(st, p.s0)
		h1, _ := e.height(st, p.s1)
		gr.height += float64(h0+h1) / 2
		if p.s1-p.s0 > 0 {
			st.told.worst(toldLongest, e.point((p.s0+p.s1)/2), float32(p.s1-p.s0))
		}
	}
	byCell := map[int32][]int{}
	var cellsHeld []int32
	for g := range groups {
		groups[g].height /= float64(len(groups[g].pieces))
		c := groups[g].cell
		if _, ok := byCell[c]; !ok {
			cellsHeld = append(cellsHeld, c)
		}
		byCell[c] = append(byCell[c], g)
	}
	slices.Sort(cellsHeld)
	for _, c := range cellsHeld {
		gs := byCell[c]
		if len(gs) > 3 {
			gs = st.joined(pieces, groups, gs)
		}
		if len(gs) > 3 {
			slices.SortStableFunc(gs, func(a, b int) int {
				return cmp.Or(cmp.Compare(groups[b].rank, groups[a].rank),
					cmp.Compare(groups[b].length, groups[a].length))
			})
			for _, g := range gs[3:] {
				groups[g].dropped = true
				st.told.count(fmt.Sprintf(toldOverThree, groups[g].rank), 1)
			}
			for _, g := range gs {
				if groups[g].landing {
					st.told.count(toldOverLand, 1)
					break
				}
			}
			in, again := map[int]int{}, 0
			for _, g := range gs {
				for _, e := range groupEdges(pieces, groups[g]) {
					if in[e]++; in[e] == 2 {
						again = 1
					}
				}
			}
			st.told.count(toldOverAgain, again)
			st.told.count(toldOver, 1)
			st.told.worst(toldOver, st.cells[c].Middle, float32(len(gs)-3))
			gs = gs[:3]
		}
		slices.SortStableFunc(gs, func(a, b int) int {
			return cmp.Compare(groups[a].height, groups[b].height)
		})
		for k, g := range gs {
			groups[g].level = uint8(k + 1)
		}
		byCell[c] = gs
		st.told.count(fmt.Sprintf(toldCells, len(gs)), 1)
	}
	var out []mapfile.Storey
	for _, c := range cellsHeld {
		for _, g := range byCell[c] {
			out = append(out, st.storey(pieces, groups, g, complexes))
		}
	}
	st.told.count(toldStorey, len(out))
	st.cover()
	return out
}

// joined are a cell's storeys of more than three with those holding pieces of one way joined
// into one, its walk going out and back along the way between them however far it strays
func (st *storeying) joined(pieces []sPiece, groups []sGroup, gs []int) []int {
	parent := map[int]int{}
	var find func(int) int
	find = func(g int) int {
		if p, ok := parent[g]; ok && p != g {
			r := find(p)
			parent[g] = r
			return r
		}
		return g
	}
	by := map[int]int{}
	for _, g := range gs {
		for _, e := range groupEdges(pieces, groups[g]) {
			if h, ok := by[e]; ok {
				if a, b := find(h), find(g); a != b {
					parent[b] = a
				}
			} else {
				by[e] = g
			}
		}
	}
	var out []int
	for _, g := range gs {
		r := find(g)
		if r == g {
			out = append(out, g)
			continue
		}
		to, from := &groups[r], &groups[g]
		n := float64(len(to.pieces) + len(from.pieces))
		to.height = (to.height*float64(len(to.pieces)) + from.height*float64(len(from.pieces))) / n
		to.rank, to.length = max(to.rank, from.rank), to.length+from.length
		to.landing = to.landing || from.landing
		for _, pi := range from.pieces {
			pieces[pi].group = r
		}
		to.pieces = append(to.pieces, from.pieces...)
		from.pieces = nil
	}
	if len(out) == len(gs) {
		return gs
	}
	c := groups[gs[0]].cell
	st.told.count(toldJoined, 1)
	for _, g := range out {
		ps := slices.Clone(groups[g].pieces)
		slices.SortFunc(ps, func(a, b int) int {
			return cmp.Or(cmp.Compare(pieces[a].edge, pieces[b].edge),
				cmp.Compare(pieces[a].s0, pieces[b].s0))
		})
		for k := 1; k < len(ps); k++ {
			a, b := pieces[ps[k-1]], pieces[ps[k]]
			if a.edge != b.edge || a.s1 >= b.s0 || a.ends[1].kind != endCross {
				continue
			}
			groups[g].joins = append(groups[g].joins, [2]int{ps[k-1], ps[k]})
			e := &st.edges[a.edge]
			st.told.worst(toldFarJoined, e.point((a.s1+b.s0)/2),
				float32(st.strays(e, c, a.s1, b.s0)))
		}
	}
	return out
}

// groupEdges are the edges a group's pieces are of, each once
func groupEdges(pieces []sPiece, g sGroup) []int {
	var out []int
	for _, pi := range g.pieces {
		if e := pieces[pi].edge; !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// complexes numbers each edge's complex, the edges joined at nodes one, and counts them
func (st *storeying) complexes() []uint32 {
	parent := make([]int, len(st.edges))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	by := map[int]int{}
	for i, e := range st.edges {
		for _, end := range e.ends {
			if end.kind != endJoint {
				continue
			}
			if j, ok := by[end.node]; ok {
				parent[find(i)] = find(j)
			} else {
				by[end.node] = i
			}
		}
	}
	number := map[int]uint32{}
	out := make([]uint32, len(st.edges))
	for i := range st.edges {
		r := find(i)
		k, ok := number[r]
		if !ok {
			k = uint32(len(number))
			number[r] = k
		}
		out[i] = k
	}
	st.told.count(toldComplex, len(number))
	return out
}

// storey is the record of a group of pieces
func (st *storeying) storey(pieces []sPiece, groups []sGroup, g int,
	complexes []uint32) mapfile.Storey {
	gr := groups[g]
	c := st.cells[gr.cell]
	s := mapfile.Storey{Cell: uint32(gr.cell), Level: gr.level,
		Complex: complexes[pieces[gr.pieces[0]].edge]}
	joints := map[int]int{}
	nodeOf := map[[2]int]uint16{}
	hubs := map[int]bool{}
	type landing struct {
		node int
		head bool
	}
	var landings []landing
	decks, tubes := false, false
	for _, pi := range gr.pieces {
		p := pieces[pi]
		e := &st.edges[p.edge]
		var ends [2]uint16
		for end := range 2 {
			sAt := p.s0
			if end == 1 {
				sAt = p.s1
			}
			at := e.point(sAt)
			h, _ := e.height(st, sAt)
			node := mapfile.StoreyNode{At: at, Height: h, Neighbour: -1}
			pe := p.ends[end]
			switch pe.kind {
			case endJoint:
				if k, ok := joints[pe.node]; ok {
					ends[end] = uint16(k)
					continue
				}
				joints[pe.node] = len(s.Nodes)
				node.Kind = mapfile.NodeJoint
			case endCross, endGround:
				other, level := pe.cell, uint8(0)
				if pe.kind == endCross {
					q := pieces[pe.other]
					other, level = q.cell, groups[q.group].level
					if groups[q.group].dropped {
						other = -1
					}
				}
				node.Kind = mapfile.NodeDead
				if other >= 0 {
					if i := st.neighbour(gr.cell, other); i >= 0 {
						node.Kind = mapfile.NodeCrossing
						node.Neighbour, node.Level = int32(i), level
					} else {
						st.told.count(toldCut, 1)
						st.told.worst(toldCut, at, 0)
					}
				}
			case endLanding:
				node.Kind = mapfile.NodeLanding
				landings = append(landings, landing{len(s.Nodes), pe.head})
			default:
				node.Kind = mapfile.NodeDead
			}
			if node.Kind == mapfile.NodeDead {
				st.told.count(toldDead, 1)
			}
			ends[end] = uint16(len(s.Nodes))
			s.Nodes = append(s.Nodes, node)
		}
		nodeOf[[2]int{pi, 0}], nodeOf[[2]int{pi, 1}] = ends[0], ends[1]
		s.Ways = append(s.Ways, mapfile.StoreyWay{From: ends[0], To: ends[1], Half: e.half,
			Under: e.under, Stations: st.stations(e, p.s0, p.s1)})
		if e.hub >= 0 {
			hubs[e.hub] = true
		}
		if e.under {
			tubes = true
			s.Room = mouthHigh
		} else {
			decks = true
			s.Thickness = deckFace
		}
	}
	for _, j := range gr.joins {
		a, b := pieces[j[0]], pieces[j[1]]
		e := &st.edges[a.edge]
		s.Ways = append(s.Ways, mapfile.StoreyWay{From: nodeOf[[2]int{j[0], 1}],
			To: nodeOf[[2]int{j[1], 0}], Half: e.half, Under: e.under,
			Stations: st.stations(e, a.s1, b.s0)})
	}
	degree := make([]int, len(s.Nodes))
	for _, w := range s.Ways {
		degree[w.From]++
		degree[w.To]++
	}
	for k := range s.Nodes {
		if s.Nodes[k].Kind == mapfile.NodeJoint && degree[k] < 2 {
			s.Nodes[k].Kind = mapfile.NodeDead
			st.told.count(toldDead, 1)
		}
	}
	if decks && tubes {
		st.told.count(toldMixed, 1)
		st.told.worst(toldMixed, c.Middle, 0)
	}
	for _, l := range landings {
		way, off := measHeadWay, measHeadOff
		if !l.head {
			way, off = measMouthWay, measMouthOff
		}
		first, length := -1, float32(0)
		for k, n := range s.Nodes {
			if n.Kind != mapfile.NodeCrossing {
				continue
			}
			if walk, far := s.Walk(l.node, k, nil); len(walk) > 0 && (first < 0 || far < length) {
				first, length = k, far
			}
		}
		if first < 0 {
			st.told.count(toldNoCross, 1)
			st.told.worst(toldNoCross, s.Nodes[l.node].At, 0)
			continue
		}
		n := s.Nodes[first]
		st.measure(way, s.Nodes[l.node].At, length)
		st.measure(off, n.At, f32.Abs(n.Height-groundOn(c, n.At)))
	}
	for h := range st.m.off.Hubs {
		if hubs[h] {
			hub := &st.m.off.Hubs[h]
			s.Hubs = append(s.Hubs, mapfile.StoreyHub{Outline: hub.Outline, Lines: hub.Lines,
				Heights: hub.Heights})
		}
	}
	return s
}

// measure notes a measure's value at a place, its median and its three greatest told
func (st *storeying) measure(what string, at geom.Vec, v float32) {
	st.measured[what] = append(st.measured[what], v)
	st.told.worst(what, at, v)
}

// groundOn is a cell's own ground at a place of its outline: its corners' heights along the
// edge nearest it
func groundOn(c *mapfile.Cell, at geom.Vec) float32 {
	best, h := math.Inf(1), float32(0)
	for _, r := range c.Rings {
		for k := range r {
			a, b := r[k], r[(k+1)%len(r)]
			dx, dy := float64(b.At.X-a.At.X), float64(b.At.Y-a.At.Y)
			px, py := float64(at.X-a.At.X), float64(at.Y-a.At.Y)
			t := 0.0
			if l2 := dx*dx + dy*dy; l2 > 0 {
				t = min(max((px*dx+py*dy)/l2, 0), 1)
			}
			if d := math.Hypot(px-t*dx, py-t*dy); d < best {
				best, h = d, a.Height+(b.Height-a.Height)*float32(t)
			}
		}
	}
	return h
}

// stations are an edge's places from s0 to s1 along it: its own between, and a hub's leg's
// legStep apart
func (st *storeying) stations(e *sEdge, s0, s1 float64) []mapfile.Station {
	put := func(out []mapfile.Station, s float64) []mapfile.Station {
		h, tilt := e.height(st, s)
		return append(out, mapfile.Station{At: e.point(s), Height: h, Tilt: tilt})
	}
	out := put(nil, s0)
	if e.deck == nil {
		for s := s0 + legStep; s < s1-legStep/2; s += legStep {
			out = put(out, s)
		}
	} else {
		for k, a := range e.at {
			if a > s0+crossNear && a < s1-crossNear {
				h, tilt := e.height(st, a)
				out = append(out, mapfile.Station{At: e.pts[k], Height: h, Tilt: tilt})
			}
		}
	}
	return put(out, s1)
}

// cover counts the tubes with less ground over their floors than their room, from coverFrom in
// from their mouths
func (st *storeying) cover() {
	for _, e := range st.edges {
		d := e.deck
		if d == nil || !d.Tube {
			continue
		}
		total := e.total()
		worst, metres := float32(0), 0
		var where geom.Vec
		for s := 0.0; s <= total; s += coverStep {
			if d.Mouths[0] && s < coverFrom || d.Mouths[1] && total-s < coverFrom {
				continue
			}
			at := e.point(s)
			h, _ := e.height(st, s)
			if short := mouthHigh - (st.m.Ground(at) - h); short > 0 {
				metres++
				if short > worst {
					worst, where = short, at
				}
			}
		}
		if metres > 0 {
			st.told.count(toldShallow, 1)
			st.told.count(toldShallowM, metres)
			st.told.worst(toldShallow, where, worst)
		}
	}
}
