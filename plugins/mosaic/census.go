package mosaic

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// Census is a board counted on the ground's own diagram, every part of it laid in full, a
// window of them at a time: what a map maker holds a board to before keeping it.
type Census struct {
	// Kinds counts the board's cells by their kind, Bare those of them with no point of the
	// game's, the view's alone: no cell of the game's stands for them. Ground counts the
	// ground's own cells of the game's, of no board's group, a flat square's once.
	Kinds  [site.Kinds]int
	Bare   int
	Ground int
	// Unlaid counts the junctions of the ground the board lays no shape of, Rings the
	// roundabouts of the ground and Open those whose sectors, each all its cells, close round no
	// island.
	Unlaid int
	Rings  int
	Open   int
	// Strays counts the junctions of the ground whose cells stray farther than StrayMost from
	// their outline, Stray is the farthest any does: a place within it not theirs, or past it
	// theirs.
	Strays int
	Stray  float32
	// Pieces counts the cells in more than one piece, Over32 those with more than 32
	// neighbours, the board's and, in the windows it lies in, the ground's own; Most is the
	// most neighbours a cell has; Split the middles cut in two for it.
	Pieces int
	Over32 int
	Most   int
	Split  int
	// Places counts the places sampled along the lanes' own lines, every half a metre where
	// their points stand, and Astray those lying in a cell of another.
	Places int
	Astray int
	// Edges counts the places sampled along the squares' outlines every quarter of a metre,
	// where no carriageway lies within the least land and the square's cell stands, and Off
	// those where its edge lies farther than half a metre from the map's line.
	Edges int
	Off   int
	// Ends counts the footways' ends that meet something; Short those where nothing they meet
	// lies past their own cell across their width, a cell of something else between, and
	// Pointed those meeting it along less than half their width; Flights, FlightsShort and
	// FlightsPointed the same of the flights of steps'.
	Ends           int
	Short          int
	Pointed        int
	Flights        int
	FlightsShort   int
	FlightsPointed int
	// Unwalked is how far the map's pavement lines on the ground run with no walkable cell of
	// the board within reach, metres; Mouths how much of it lies on a junction's ground, across
	// a road's mouth.
	Unwalked float32
	Mouths   float32
	// Crossings counts the crossings laid by the sides of their road a walkable cell is reached
	// on straight out from their middle: none, one, both. Cost is the cells they cost the board
	// together, each its own and one more of every strip it cuts in two (a lane, the green strip
	// its link goes through, the land its refuge goes through), Costliest the most one does and
	// Dearer how many cost more than two.
	Crossings [3]int
	Cost      int
	Costliest int
	Dearer    int
	// Walks counts the parts the walkable cells fall in, neighbour by neighbour, Joined the
	// largest's share of their area; WalksApart and JoinedApart the same with no crossing
	// walkable.
	Walks       int
	Joined      float32
	WalksApart  int
	JoinedApart float32
	// Parked is the area of the car parks' cells, square metres.
	Parked float32
}

// CensusOf lays the ground of a map in full over width by height, a window of its parts at a
// time, and counts its board, the network n saying what the board's cells are of: its
// stretches, junctions and roundabouts.
func CensusOf(m Map, n *roads.Network, width, height float32) (Census, error) {
	var c Census
	g := newGround(m, width, height, Config{}.filled())
	b := g.board
	if m.level != nil {
		kept, err := m.level.BoardWithin(geom.NewAABB(geom.NewVec(0, 0),
			geom.NewVec(width, height)), site.Rules)
		if err != nil {
			return c, err
		}
		if b, err = boardRead(kept); err != nil {
			return c, err
		}
	}
	if b == nil {
		return c, nil
	}
	k := newCounting(g, b, n, width, height)
	k.all(&c)
	var idle []int
	for wy := range k.rows {
		for wx := range k.cols {
			if !k.busy[wy*k.cols+wx] {
				idle = append(idle, wy*k.cols+wx)
				continue
			}
			k.lay(wx, wy)
			if err := k.count(wx, wy, &c); err != nil {
				return c, err
			}
		}
	}
	c.Ground += k.ground(idle)
	c.Walks, c.Joined = k.parts[0].count()
	c.WalksApart, c.JoinedApart = k.parts[1].count()
	c.Parked = float32(k.parked)
	return c, nil
}

// ground counts the ground's own cells of the game's in windows the board has nothing in, no
// mask hiding any: the points of their parts' relief that stand at the game's tolerance, a flat
// square's cell once, where its least point lies
func (k *counting) ground(windows []int) int {
	g := k.g
	var parts []int
	for _, w := range windows {
		wx, wy := w%k.cols, w/k.cols
		for y := wy * k.side; y < min((wy+1)*k.side, g.prows); y++ {
			for x := wx * k.side; x < min((wx+1)*k.side, g.pcols); x++ {
				parts = append(parts, y*g.pcols+x)
			}
		}
	}
	var all sync.WaitGroup
	var next, cells atomic.Int64
	for range runtime.GOMAXPROCS(0) {
		all.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(parts); i = int(next.Add(1)) - 1 {
				part := parts[i]
				terrain := plane.Relief(g.parts[part].box, g.m.Apart, g.m.Seed, g.m.Ground,
					g.m.Rungs)
				for j := range terrain {
					terrain[j].Drawn = terrain[j].Keep < g.within
				}
				n := 0
				for _, at := range g.flatten(part, terrain, g.boardOf(part)) {
					if g.partAt(at) == part {
						n++
					}
				}
				for _, p := range terrain {
					if !p.Drawn && p.Group == 0 {
						n++
					}
				}
				cells.Add(int64(n))
			}
		})
	}
	all.Wait()
	return int(cells.Load())
}

// the ground is counted a window of its parts at a time, so its memory is a window's: a core
// of censusSide at the most, laid in full with censusReach round it, what a strip's longest
// cell and the sparse ground round it reach past its own part, and farther where a cell it
// counts reaches farther, metres
var (
	censusSide  float32 = 2048
	censusReach float32 = 512
)

// counting is a board counted window by window: what of it lies where, told once
type counting struct {
	g    *ground
	b    *site.Board
	n    *roads.Network
	w, h float32
	// anchor is the first point of the game's of each group, -1 where none, the one its cell
	// is sought at and counted by; box the box round its points of the game's
	anchor []int
	box    []geom.AABB
	// juncs are the groups of each junction, laid whether a junction has a middle or a sector
	juncs map[int][]plane.Group
	laid  map[int]bool
	// a window's core is side parts a side, laid with reach parts round it and farther where a
	// cell it counts reaches farther (wider: its least column and row and past its greatest);
	// cols by rows of them, busy where the board has anything to count
	side, reach int
	cols, rows  int
	busy        []bool
	wider       map[int][4]int
	at          [2]int
	lo, hi      [2]int
	// the lanes' strips, their cells and how far along their stretch's laid path their points
	// stand
	strips map[strip][]plane.Group
	reachs map[strip][2]float32
	paths  map[int][]geom.Vec
	// the crossings' cells, the walkable cells' parts with them and with none, and the car
	// parks' area
	crossed []plane.Group
	parts   [2]parts
	parked  float64
	// what the squares' edges and the pavement lines are read against
	roadsNear func(geom.Vec, float32) bool
	stood     func(geom.Vec) bool
	outlines  map[[2]int][]int
	// a cell's rings and neighbours, as it is judged
	rings [][]geom.Vec
	near  []uid.UID64
}

type strip struct{ stretch, strip int }

func newCounting(g *ground, b *site.Board, n *roads.Network, w, h float32) *counting {
	k := &counting{g: g, b: b, n: n, w: w, h: h, anchor: make([]int, len(b.Cells)),
		box: make([]geom.AABB, len(b.Cells)), juncs: map[int][]plane.Group{},
		laid: map[int]bool{}, strips: map[strip][]plane.Group{},
		reachs: map[strip][2]float32{}, paths: map[int][]geom.Vec{}}
	k.side = max(1, int(censusSide/g.tile))
	k.reach = int(math.Ceil(float64(censusReach / g.tile)))
	k.cols = (g.pcols + k.side - 1) / k.side
	k.rows = (g.prows + k.side - 1) / k.side
	k.busy = make([]bool, k.cols*k.rows)
	for i := range k.anchor {
		k.anchor[i] = -1
	}
	for i, p := range b.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		gi := int(p.Group) - 1
		if k.anchor[gi] < 0 {
			k.anchor[gi] = i
			k.box[gi] = geom.NewAABB(p.At, p.At)
		}
		bx := &k.box[gi]
		bx.TopLeft = geom.NewVec(min(bx.TopLeft.X, p.At.X), min(bx.TopLeft.Y, p.At.Y))
		bx.BottomRight = geom.NewVec(max(bx.BottomRight.X, p.At.X),
			max(bx.BottomRight.Y, p.At.Y))
	}
	k.wider = map[int][4]int{}
	t := g.tile
	for gi, a := range k.anchor {
		if a < 0 {
			continue
		}
		wx, wy := k.windowOf(b.Points[a].At)
		bx := k.box[gi]
		need := [4]int{
			max(int((bx.TopLeft.X-cellRound)/t), 0), max(int((bx.TopLeft.Y-cellRound)/t), 0),
			min(int(math.Ceil(float64((bx.BottomRight.X+cellRound)/t))), g.pcols),
			min(int(math.Ceil(float64((bx.BottomRight.Y+cellRound)/t))), g.prows),
		}
		if f, ok := k.wider[wy*k.cols+wx]; ok {
			need = [4]int{min(f[0], need[0]), min(f[1], need[1]), max(f[2], need[2]),
				max(f[3], need[3])}
		}
		k.wider[wy*k.cols+wx] = need
	}
	// a window is counted where a point of the board lies near its core, or a pavement line
	// runs through it, walked or not
	const near = 32
	for _, p := range b.Points {
		k.mark(geom.NewAABB(p.At.Sub(geom.NewVec(near, near)), p.At.Add(geom.NewVec(near, near))))
	}
	for _, line := range n.Walked.Lines {
		if len(line) > 0 {
			k.mark(boxOf(line))
		}
	}
	for gi, c := range b.Cells {
		gr := plane.Group(gi + 1)
		if c.Junction >= 0 && (c.Kind == site.Middle || c.Kind == site.Sector ||
			c.Kind == site.Island) {
			k.juncs[c.Junction] = append(k.juncs[c.Junction], gr)
		}
		if c.Kind == site.Middle || c.Kind == site.Sector {
			k.laid[c.Junction] = true
		}
		// a crossing's cell is every lane's of its stretch where it stands
		for _, key := range k.lanesOf(c) {
			if k.strips[key] == nil {
				k.reachs[key] = [2]float32{float32(math.Inf(1)), float32(math.Inf(-1))}
			}
			k.strips[key] = append(k.strips[key], gr)
		}
		if c.Kind == site.Crossing {
			k.crossed = append(k.crossed, gr)
		}
	}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn || p.Kind != site.Lane && p.Kind != site.Track &&
			p.Kind != site.Crossing {
			continue
		}
		c := b.Cells[p.Group-1]
		s := along(k.path(c.Stretch), p.At)
		for _, key := range k.lanesOf(c) {
			k.reachs[key] = [2]float32{min(k.reachs[key][0], s), max(k.reachs[key][1], s)}
		}
	}
	k.roadsNear = carriageways(n)
	k.stood = standing(n)
	k.outlines = map[[2]int][]int{}
	for ji, j := range n.Junctions {
		if j.Level != 0 || len(j.Outline) < 3 {
			continue
		}
		lo, hi := bounds(j.Outline)
		for x := int(lo.X / outlineSide); x <= int(hi.X/outlineSide); x++ {
			for y := int(lo.Y / outlineSide); y <= int(hi.Y/outlineSide); y++ {
				k.outlines[[2]int{x, y}] = append(k.outlines[[2]int{x, y}], ji)
			}
		}
	}
	return k
}

// the side of the squares the junctions' outlines are sought in, metres
const outlineSide = 64

// lanesOf are the lanes' strips a cell is of: a lane's or a track's way its own, a crossing's
// every lane of its stretch
func (k *counting) lanesOf(c site.Cell) []strip {
	switch c.Kind {
	case site.Lane, site.Track:
		return []strip{{c.Stretch, c.Strip}}
	case site.Crossing:
		var out []strip
		for i, st := range k.n.Stretches[c.Stretch].Across.Strips {
			if st.Kind == roads.Lane || st.Kind == roads.Track {
				out = append(out, strip{c.Stretch, i})
			}
		}
		return out
	}
	return nil
}

// path is a stretch's laid path, worked out once
func (k *counting) path(si int) []geom.Vec {
	p, ok := k.paths[si]
	if !ok {
		p = k.n.Stretches[si].Laid()
		k.paths[si] = p
	}
	return p
}

// mark has every window whose core a box reaches counted
func (k *counting) mark(b geom.AABB) {
	x0, y0 := k.windowOf(b.TopLeft)
	x1, y1 := k.windowOf(b.BottomRight)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			k.busy[y*k.cols+x] = true
		}
	}
}

// windowOf is the window whose core holds a place's part
func (k *counting) windowOf(at geom.Vec) (int, int) {
	i := k.g.partAt(at)
	return i % k.g.pcols / k.side, i / k.g.pcols / k.side
}

// all counts what needs no plane: the cells by kind, those of the view's alone, the middles
// cut, the junctions not laid and the roundabouts
func (k *counting) all(c *Census) {
	for gi, cell := range k.b.Cells {
		c.Kinds[cell.Kind]++
		if cell.Kind == site.Middle && cell.Piece > 0 {
			c.Split++
		}
		if k.anchor[gi] < 0 {
			c.Bare++
		}
	}
	for ji, j := range k.n.Junctions {
		if j.Level != 0 {
			continue
		}
		if j.Refused != "" || len(j.Outline) < 3 || !k.laid[ji] {
			c.Unlaid++
		}
		if j.Ring != nil {
			c.Rings++
		}
	}
}

// lay has the parts of a window's core stand in full with those within its reach and those
// the cells it counts reach, every other part bare
func (k *counting) lay(wx, wy int) {
	g := k.g
	k.lo = [2]int{max(wx*k.side-k.reach, 0), max(wy*k.side-k.reach, 0)}
	k.hi = [2]int{min((wx+1)*k.side+k.reach, g.pcols), min((wy+1)*k.side+k.reach, g.prows)}
	if f, ok := k.wider[wy*k.cols+wx]; ok {
		k.lo = [2]int{min(k.lo[0], f[0]), min(k.lo[1], f[1])}
		k.hi = [2]int{max(k.hi[0], f[2]), max(k.hi[1], f[3])}
	}
	for i := range g.parts {
		x, y := i%g.pcols, i/g.pcols
		g.parts[i].want = bare
		if x >= k.lo[0] && x < k.hi[0] && y >= k.lo[1] && y < k.hi[1] {
			g.parts[i].want = full
		}
	}
	g.order(true)
	g.turn(math.MaxInt)
	for g.plane.Pending() {
		g.plane.Update(math.MaxInt)
	}
}

// laidAt reports whether a place's part stands in full
func (k *counting) laidAt(at geom.Vec) bool {
	i := k.g.partAt(at)
	x, y := i%k.g.pcols, i/k.g.pcols
	return x >= k.lo[0] && x < k.hi[0] && y >= k.lo[1] && y < k.hi[1]
}

// how far round a cell's points their neighbours lie, metres
const cellRound = 64

// within reports whether a box and cellRound round it is laid in full, or past the ground's edge
func (k *counting) within(b geom.AABB) bool {
	t := k.g.tile
	return (k.lo[0] == 0 || b.TopLeft.X-cellRound >= float32(k.lo[0])*t) &&
		(k.lo[1] == 0 || b.TopLeft.Y-cellRound >= float32(k.lo[1])*t) &&
		(k.hi[0] == k.g.pcols || b.BottomRight.X+cellRound <= float32(k.hi[0])*t) &&
		(k.hi[1] == k.g.prows || b.BottomRight.Y+cellRound <= float32(k.hi[1])*t)
}

// own reports whether a place lies in the core of the window laid
func (k *counting) own(at geom.Vec) bool {
	x, y := k.windowOf(at)
	return x == k.at[0] && y == k.at[1]
}

// count counts what of the board a window's core holds, laid
func (k *counting) count(wx, wy int, c *Census) error {
	g, b := k.g, k.b
	k.at = [2]int{wx, wy}
	own := k.own
	ids := map[plane.Group]uid.UID64{}
	known := map[uid.UID64]bool{}
	for gi, a := range k.anchor {
		if a < 0 || !k.laidAt(b.Points[a].At) {
			continue
		}
		id, ok := g.plane.CellAt(b.Points[a].At)
		if !ok {
			return fmt.Errorf("mosaic: no cell where a point of %+v stands", b.Cells[gi])
		}
		ids[plane.Group(gi+1)] = id
		known[id] = true
	}
	for gi, a := range k.anchor {
		if a < 0 || !own(b.Points[a].At) {
			continue
		}
		if !k.within(k.box[gi]) {
			return fmt.Errorf("mosaic: a %v reaches farther than the ground laid round it",
				b.Cells[gi].Kind)
		}
		k.judge(ids[plane.Group(gi+1)], c)
	}
	g.plane.Each(func(id uid.UID64) {
		if known[id] {
			return
		}
		if _, at, o := g.plane.Outline(id); kindOf(uint64(o)) == Ground && own(at) {
			c.Ground++
			k.judge(id, c)
		}
	})
	for ji, j := range k.n.Junctions {
		if j.Level != 0 || len(j.Places) == 0 || !own(k.n.Places[j.Places[0]].At) {
			continue
		}
		if j.Ring != nil && !k.closes(ids, ji, j) {
			c.Open++
		}
		if j.Refused != "" || len(j.Outline) < 3 || !k.laid[ji] {
			continue
		}
		d := k.stray(ids, ji, j)
		if d > StrayMost {
			c.Strays++
		}
		c.Stray = max(c.Stray, d)
	}
	places, astray := k.lanesAstray(ids)
	c.Places += places
	c.Astray += astray
	edges, off := k.squaresOff(ids)
	c.Edges += edges
	c.Off += off
	ends, short, pointed := k.footEnds(ids, false)
	c.Ends += ends
	c.Short += short
	c.Pointed += pointed
	ends, short, pointed = k.footEnds(ids, true)
	c.Flights += ends
	c.FlightsShort += short
	c.FlightsPointed += pointed
	lost, mouths := k.unwalked(ids)
	c.Unwalked += lost
	c.Mouths += mouths
	k.crossings(ids, c)
	k.walks(ids, c)
	return nil
}

// judge counts a cell of the game's in more than one piece or of more than 32 neighbours, and
// the most neighbours a cell has
func (k *counting) judge(id uid.UID64, c *Census) {
	k.rings = k.g.plane.Rings(id, k.rings[:0])
	pieces := 0
	for _, r := range k.rings {
		if area2(r) > 0 {
			pieces++
		}
	}
	if pieces != 1 {
		c.Pieces++
	}
	k.near = k.g.plane.Neighbours(id, k.near[:0])
	c.Most = max(c.Most, len(k.near))
	if len(k.near) > 32 {
		c.Over32++
	}
}

func boxOf(path []geom.Vec) geom.AABB {
	lo, hi := bounds(path)
	return geom.NewAABB(lo, hi)
}

func bounds(path []geom.Vec) (lo, hi geom.Vec) {
	lo, hi = path[0], path[0]
	for _, v := range path {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return lo, hi
}

// reaches reports whether a box, grown by slack, reaches the core of the window laid
func (k *counting) reaches(b geom.AABB, slack float32) bool {
	x0, y0 := k.windowOf(b.TopLeft.Sub(geom.NewVec(slack, slack)))
	x1, y1 := k.windowOf(b.BottomRight.Add(geom.NewVec(slack, slack)))
	return k.at[0] >= x0 && k.at[0] <= x1 && k.at[1] >= y0 && k.at[1] <= y1
}

// the share of its width along which a footway's end meets what it meets, at the least, and
// how far back from its end its own cell is sought
const (
	metAlong = 0.5
	endBack  = 1.5
)

// footEnds counts the footways' ends in the window's core that meet something, the flights' of
// steps where flights, and of them those where what they meet lies past their own cell nowhere
// across their width, and along less than metAlong of it
func (k *counting) footEnds(
	ids map[plane.Group]uid.UID64, flights bool,
) (ends, short, pointed int) {
	kinds := kindsOf(k.b, ids)
	for _, f := range k.n.Footways {
		if f.Flight() != flights || !f.Laid() {
			continue
		}
		for e, end := range f.Ends {
			if end.Meets == roads.Loose || end.Meets == roads.OnEdge || len(f.Path) < 2 {
				continue
			}
			at := f.Path[len(f.Path)-1]
			if e == 0 {
				at = f.Path[0]
			}
			if !k.own(at) {
				continue
			}
			ends++
			switch met := endMet(k.g, kinds, f, e, end.Meets); {
			case met == 0:
				short++
			case met < metAlong:
				pointed++
			}
		}
	}
	return ends, short, pointed
}

// kindsOf is the kind of the board's cell each cell of the plane's is
func kindsOf(b *site.Board, ids map[plane.Group]uid.UID64) map[uid.UID64]site.Kind {
	out := make(map[uid.UID64]site.Kind, len(ids))
	for gr, id := range ids {
		out[id] = b.Cells[gr-1].Kind
	}
	return out
}

// endMet is the share of a footway's end's width along which the cell past its own, straight
// on from its end, is of what the end meets
func endMet(
	g *ground, kinds map[uid.UID64]site.Kind, f roads.Footway, e int, m roads.Meets,
) float64 {
	at, prev := f.Path[len(f.Path)-1], f.Path[len(f.Path)-2]
	if e == 0 {
		at, prev = f.Path[0], f.Path[1]
	}
	d := at.Sub(prev)
	l := float32(math.Hypot(float64(d.X), float64(d.Y)))
	out := geom.NewVec(d.X/l, d.Y/l)
	left := geom.NewVec(-out.Y, out.X)
	half := f.Across.Half() - 0.15
	place := func(along, across float32) geom.Vec {
		return geom.NewVec(at.X+out.X*along+left.X*across, at.Y+out.Y*along+left.Y*across)
	}
	wants := func(k site.Kind) bool {
		switch m {
		case roads.OnKerb:
			return k == site.Lane || k == site.Track || k == site.Middle ||
				k == site.Sector || k == site.Pavement || k == site.Crossing
		case roads.OnFootway:
			return k == site.Footway || k == site.Steps
		case roads.OnStreet:
			return k == site.Pedestrian
		case roads.OnSquare:
			return k == site.Square
		}
		return false
	}
	// the footway's own cell is sought so far back from its end, and what lies past it so far
	// on: the cell it meets may reach into its end, never anything else between
	back := min(endBack, float32(math.Hypot(float64(d.X), float64(d.Y)))/2)
	samples, met := 0, 0
	for o := -half; o <= half+1e-3; o += 0.1 {
		samples++
		own, ok := g.plane.CellAt(place(-back, o))
		if k := kinds[own]; !ok || k != site.Footway && k != site.Steps {
			continue
		}
		for a := -back; a <= 1.0; a += 0.02 {
			id, ok := g.plane.CellAt(place(a, o))
			if !ok || id == own {
				continue
			}
			if k, mine := kinds[id]; mine && wants(k) {
				met++
			}
			break
		}
	}
	if samples == 0 {
		return 0
	}
	return float64(met) / float64(samples)
}

// unwalked is how far the map's pavement lines in the window's core run with no walkable cell
// within reach of them, and how much of that on a junction's ground: every half a metre along
// each, a metre or more inside the level, the cells across it at up to a metre and a half
// either side
func (k *counting) unwalked(ids map[plane.Group]uid.UID64) (lost, mouths float32) {
	// a line another pavement stands for is walked by it as far off as the rules let it stand
	const step, reach, stood = float32(0.5), float32(1.5), float32(3)
	g, w, h := k.g, k.w, k.h
	kinds := kindsOf(k.b, ids)
	walkable := func(p geom.Vec) bool {
		id, ok := g.plane.CellAt(p)
		return ok && walksOn(kinds[id], true)
	}
	for _, line := range k.n.Walked.Lines {
		if len(line) == 0 || !k.reaches(boxOf(line), 0) {
			continue
		}
		for i := 1; i < len(line); i++ {
			a, c := line[i-1], line[i]
			d := c.Sub(a)
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if l < 1e-3 {
				continue
			}
			across := geom.NewVec(-d.Y/l, d.X/l)
			for x := step / 2; x < l; x += step {
				p := geom.NewVec(a.X+d.X*x/l, a.Y+d.Y*x/l)
				if p.X < 1 || p.Y < 1 || p.X > w-1 || p.Y > h-1 || !k.own(p) {
					continue
				}
				found, far := false, reach
				if k.stood(p) {
					far = stood
				}
				for o := float32(0); o <= far && !found; o += 0.5 {
					for _, sign := range []float32{1, -1} {
						q := geom.NewVec(p.X+across.X*o*sign, p.Y+across.Y*o*sign)
						if walkable(q) {
							found = true
							break
						}
					}
				}
				if !found {
					lost += step
					if k.onJunction(p) {
						mouths += step
					}
				}
			}
		}
	}
	return lost, mouths
}

// standing reports whether a place lies on a stretch of the pavement lines another pavement
// stands for
func standing(n *roads.Network) func(geom.Vec) bool {
	type seg struct{ a, c geom.Vec }
	stoodAt := map[[2]int][]seg{}
	key := func(p geom.Vec) [2]int { return [2]int{int(p.X / 4), int(p.Y / 4)} }
	for _, l := range n.Walked.Stood {
		for k := 1; k < len(l); k++ {
			lo, hi := key(geom.NewVec(min(l[k-1].X, l[k].X), min(l[k-1].Y, l[k].Y))),
				key(geom.NewVec(max(l[k-1].X, l[k].X), max(l[k-1].Y, l[k].Y)))
			for x := lo[0]; x <= hi[0]; x++ {
				for y := lo[1]; y <= hi[1]; y++ {
					stoodAt[[2]int{x, y}] = append(stoodAt[[2]int{x, y}], seg{l[k-1], l[k]})
				}
			}
		}
	}
	return func(p geom.Vec) bool {
		for _, sg := range stoodAt[key(p)] {
			if segDist(p, sg.a, sg.c) < 0.3 {
				return true
			}
		}
		return false
	}
}

// onJunction reports whether a place lies within a junction's outline of the ground
func (k *counting) onJunction(p geom.Vec) bool {
	for _, ji := range k.outlines[[2]int{int(p.X / outlineSide), int(p.Y / outlineSide)}] {
		if inside(k.n.Junctions[ji].Outline, p) {
			return true
		}
	}
	return false
}

// StrayMost is the farthest a junction's cells may stray from its outline, metres.
const StrayMost = 2

// stray is how far a junction's cells stray from its outline at the most: of the places every
// half a metre over it and round it, within the level a metre from its edge, one inside the
// outline in a cell neither the junction's nor, within an island, the island's, or one outside
// it in the junction's
func (k *counting) stray(ids map[plane.Group]uid.UID64, ji int, j roads.Junction) float32 {
	const step, round = 0.5, 6
	g, w, h := k.g, k.w, k.h
	mine := map[uid.UID64]bool{}
	islands := map[uid.UID64]int{}
	for _, gr := range k.juncs[ji] {
		switch c := k.b.Cells[gr-1]; c.Kind {
		case site.Middle, site.Sector:
			mine[ids[gr]] = true
		case site.Island:
			islands[ids[gr]] = c.Piece
		}
	}
	lo, hi := j.Outline[0], j.Outline[0]
	for _, v := range j.Outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	var most float32
	for x := max(1, lo.X-round); x <= min(w-1, hi.X+round); x += step {
		for y := max(1, lo.Y-round); y <= min(h-1, hi.Y+round); y += step {
			p := geom.NewVec(x, y)
			id, ok := g.plane.CellAt(p)
			if !ok {
				continue
			}
			in := inside(j.Outline, p)
			within := -1
			for i, is := range j.Islands {
				if in && inside(is, p) {
					within = i
				}
			}
			var wrong bool
			switch {
			case within >= 0:
				k, isl := islands[id]
				wrong = !isl || k != within
			case in:
				wrong = !mine[id]
			default:
				wrong = mine[id]
			}
			if !wrong {
				continue
			}
			d := polyDist(j.Outline, p)
			for _, is := range j.Islands {
				d = min(d, polyDist(is, p))
			}
			if !in && d > round {
				continue
			}
			most = max(most, d)
		}
	}
	return most
}

// squaresOff walks every square's outline as the map gives it, a place every quarter of a
// metre in the window's core, and asks the plane where across the line the square's cell
// ends: how many places, and how many with the edge farther than half a metre off
func (k *counting) squaresOff(ids map[plane.Group]uid.UID64) (places, off int) {
	g, b, n, w, h := k.g, k.b, k.n, k.w, k.h
	group := map[uid.UID64]plane.Group{}
	for gr, id := range ids {
		group[id] = gr
	}
	at := func(p geom.Vec) plane.Group {
		if id, ok := g.plane.CellAt(p); ok {
			return group[id]
		}
		return 0
	}
	roadsNear := k.roadsNear
	squareAt := func(p geom.Vec, not int) bool {
		for q, sq := range n.Squares {
			if q != not && inside(sq.Outline, p) {
				return true
			}
		}
		return false
	}
	for q, sq := range n.Squares {
		o := sq.Outline
		if len(o) == 0 || !k.reaches(boxOf(o), 1) {
			continue
		}
		for i := range o {
			a, e := o[i], o[(i+1)%len(o)]
			d := e.Sub(a)
			length := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if length < 0.05 {
				continue
			}
			dir := geom.NewVec(d.X/length, d.Y/length)
			in := geom.NewVec(-dir.Y, dir.X)
			across := func(k geom.Vec, y float32) geom.Vec {
				return geom.NewVec(k.X+in.X*y, k.Y+in.Y*y)
			}
			for x := float32(0.125); x < length; x += 0.25 {
				on := geom.NewVec(a.X+dir.X*x, a.Y+dir.Y*x)
				// the level's edge cuts a square there, the map's line is not its edge
				if on.X < 1 || on.Y < 1 || on.X > w-1 || on.Y > h-1 || !k.own(on) {
					continue
				}
				if roadsNear(on, roads.LandLeast) || squareAt(across(on, -0.6), q) {
					continue
				}
				mine := at(across(on, 1.2))
				if mine == 0 || b.Cells[mine-1].Kind != site.Square {
					continue
				}
				places++
				stray := float32(1.2)
				if at(across(on, 0.05)) == mine && at(across(on, -0.05)) != mine {
					stray = 0.05
				} else {
					for y := float32(1.15); y >= -1.2; y -= 0.05 {
						if at(across(on, y)) != mine {
							stray = float32(math.Abs(float64(y)))
							break
						}
					}
				}
				if stray > 0.5 {
					off++
				}
			}
		}
	}
	return places, off
}

// carriageways reports whether a place lies within a distance of the ground's carriageways:
// its laid stretches' and its junctions' ground
func carriageways(n *roads.Network) func(geom.Vec, float32) bool {
	const side = 16.0
	type seg struct {
		a, b geom.Vec
		half float32
	}
	cells := map[[2]int][]seg{}
	key := func(v geom.Vec) [2]int {
		return [2]int{int(math.Floor(float64(v.X) / side)), int(math.Floor(float64(v.Y) / side))}
	}
	add := func(s seg) {
		lo, hi := key(geom.NewVec(min(s.a.X, s.b.X), min(s.a.Y, s.b.Y))),
			key(geom.NewVec(max(s.a.X, s.b.X), max(s.a.Y, s.b.Y)))
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				cells[[2]int{x, y}] = append(cells[[2]int{x, y}], s)
			}
		}
	}
	for _, s := range n.Stretches {
		if s.Level != 0 || s.Inner >= 0 {
			continue
		}
		laid := s.Laid()
		for k := 1; k < len(laid); k++ {
			add(seg{laid[k-1], laid[k], s.Across.Half()})
		}
	}
	type outline struct {
		poly   []geom.Vec
		lo, hi geom.Vec
	}
	var outlines []outline
	for _, j := range n.Junctions {
		if j.Level != 0 || len(j.Outline) < 3 {
			continue
		}
		o := outline{poly: j.Outline, lo: j.Outline[0], hi: j.Outline[0]}
		for _, v := range j.Outline {
			o.lo = geom.NewVec(min(o.lo.X, v.X), min(o.lo.Y, v.Y))
			o.hi = geom.NewVec(max(o.hi.X, v.X), max(o.hi.Y, v.Y))
		}
		outlines = append(outlines, o)
	}
	return func(p geom.Vec, slack float32) bool {
		c := key(p)
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, s := range cells[[2]int{c[0] + dx, c[1] + dy}] {
					if segDist(p, s.a, s.b) < s.half+slack {
						return true
					}
				}
			}
		}
		for _, o := range outlines {
			if p.X < o.lo.X-slack || p.Y < o.lo.Y-slack || p.X > o.hi.X+slack ||
				p.Y > o.hi.Y+slack {
				continue
			}
			if inside(o.poly, p) || polyDist(o.poly, p) < slack {
				return true
			}
		}
		return false
	}
}

func segDist(p, a, b geom.Vec) float32 {
	d := b.Sub(a)
	l2 := d.X*d.X + d.Y*d.Y
	t := float32(0)
	if l2 > 0 {
		t = max(0, min(1, ((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/l2))
	}
	e := p.Sub(geom.NewVec(a.X+t*d.X, a.Y+t*d.Y))
	return float32(math.Hypot(float64(e.X), float64(e.Y)))
}

func polyDist(poly []geom.Vec, p geom.Vec) float32 {
	best := float32(math.Inf(1))
	for i := range poly {
		best = min(best, segDist(p, poly[i], poly[(i+1)%len(poly)]))
	}
	return best
}

func inside(poly []geom.Vec, p geom.Vec) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, c := poly[i], poly[j]
		if (a.Y > p.Y) != (c.Y > p.Y) && p.X < (c.X-a.X)*(p.Y-a.Y)/(c.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// whole has every part of the ground stand at a state, here and now
func whole(g *ground, s state) {
	for i := range g.parts {
		g.parts[i].want = s
	}
	g.order(true)
	g.turn(math.MaxInt)
}

// boardRead is a board read whole from a level's tiles, a group g's cell its Cells[g-1]
func boardRead(kept *mapfile.Board) (*site.Board, error) {
	b := &site.Board{}
	for _, p := range kept.Points {
		b.Points = append(b.Points, pointOf(p))
	}
	cells := slices.Clone(kept.Cells)
	slices.SortFunc(cells, func(a, b mapfile.BoardCell) int { return int(a.Group) - int(b.Group) })
	for k, c := range cells {
		if c.Group != uint32(k+1) {
			return nil, fmt.Errorf("mosaic: the board has no cell of the group %d", k+1)
		}
		b.Cells = append(b.Cells, site.Cell{Kind: site.Kind(c.Kind), Stretch: int(c.Stretch),
			Strip: int(c.Strip), Junction: int(c.Junction), Piece: int(c.Piece)})
	}
	return b, nil
}

func area2(r []geom.Vec) float64 {
	var a float64
	for k := range r {
		p, q := r[k], r[(k+1)%len(r)]
		a += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return a / 2
}

// closes reports whether a roundabout's sectors are each the next's neighbour and its
// island's, all round, or its one sector its island's: a sector or an island the board left
// in pieces standing apart is all its cells
func (k *counting) closes(ids map[plane.Group]uid.UID64, ji int, j roads.Junction) bool {
	g := k.g
	sectors := map[int][]uid.UID64{}
	island := map[uid.UID64]bool{}
	for _, gr := range k.juncs[ji] {
		switch c := k.b.Cells[gr-1]; {
		case c.Kind == site.Sector:
			sectors[c.Piece] = append(sectors[c.Piece], ids[gr])
		case c.Kind == site.Island && len(j.Islands[c.Piece]) == len(j.Ring.Island):
			island[ids[gr]] = true
		}
	}
	// a ring with no cuts, of one arm, is one sector all round
	if len(sectors) != max(1, len(j.Ring.Cuts)) || len(island) == 0 {
		return false
	}
	var buf []uid.UID64
	for i := range len(sectors) {
		after := map[uid.UID64]bool{}
		for _, id := range sectors[(i+1)%len(sectors)] {
			after[id] = true
		}
		next, round := len(sectors) == 1, false
		for _, cell := range sectors[i] {
			buf = g.plane.Neighbours(cell, buf[:0])
			for _, id := range buf {
				next = next || after[id]
				round = round || island[id]
			}
		}
		if !next || !round {
			return false
		}
	}
	return true
}

// lanesAstray samples every lane's own line every half a metre where its points stand, in the
// window's core: how many places, and how many lie in a cell of another
func (k *counting) lanesAstray(ids map[plane.Group]uid.UID64) (places, astray int) {
	for key, groups := range k.strips {
		path := k.path(key.stretch)
		off := k.n.Stretches[key.stretch].Across.Strips[key.strip].Offset
		if len(path) == 0 || !k.reaches(boxOf(path), float32(math.Abs(float64(off)))+1) {
			continue
		}
		cells := map[uid.UID64]bool{}
		for _, gr := range groups {
			// a cell of the view's alone has none
			cells[ids[gr]] = cells[ids[gr]] || ids[gr] != 0 || k.anchor[gr-1] < 0
		}
		for s := k.reachs[key][0]; s <= k.reachs[key][1]; s += 0.5 {
			at, ok := beside(path, s, off)
			if !ok || !k.own(at) {
				continue
			}
			places++
			if id, _ := k.g.plane.CellAt(at); !cells[id] {
				astray++
			}
		}
	}
	return places, astray
}

// along is how far along a path the place nearest at lies
func along(path []geom.Vec, at geom.Vec) float32 {
	best, out := math.Inf(1), float32(0)
	var run float32
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		t := max(0, min(1, ((at.X-a.X)*d.X+(at.Y-a.Y)*d.Y)/(l*l)))
		e := at.Sub(geom.NewVec(a.X+t*d.X, a.Y+t*d.Y))
		if dd := math.Hypot(float64(e.X), float64(e.Y)); dd < best {
			best, out = dd, run+t*l
		}
		run += l
	}
	return out
}

// beside is the place off to a path's left at s along it, none where the path turns sharply
// there: a lane's line is read where the way it runs over a metre and over three agree
func beside(path []geom.Vec, s, off float32) (geom.Vec, bool) {
	point := func(s float32) geom.Vec {
		var run float32
		for k := 1; k < len(path); k++ {
			d := path[k].Sub(path[k-1])
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if run+l >= s || k == len(path)-1 {
				t := max(0, min(1, (s-run)/l))
				return geom.NewVec(path[k-1].X+t*d.X, path[k-1].Y+t*d.Y)
			}
			run += l
		}
		return path[0]
	}
	way := func(span float32) (float32, float32) {
		d := point(s + span).Sub(point(s - span))
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		return d.X / l, d.Y / l
	}
	x1, y1 := way(0.5)
	x3, y3 := way(1.5)
	if x1*x3+y1*y3 < 0.7 {
		return geom.Vec{}, false
	}
	at := point(s)
	return geom.NewVec(at.X-y1*off, at.Y+x1*off), true
}
