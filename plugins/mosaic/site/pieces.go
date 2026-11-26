package site

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	// a piece of a cell smaller than this goes to a neighbour, square metres; a piece as large
	// or larger is a cell of its own
	pieceLeast = 4.0
	// a pavement's or a verge's cell smaller than this goes to a neighbour whole
	cellLeast = 5.0
	// how many neighbours a cell may have at the most, and at the least that is counted
	neighboursMost = 32
	neighboursMany = 16
	// a middle's cut is held by rows of points this far apart along it, none nearer its
	// outline than splitClear, either side of it as a road's cut is (cutHalf)
	splitStep  = 2.0
	splitClear = 0.6
	// the squares the ground's own points are asked for in, and how far past the roads'
	// masks they reach
	terrainSide  = 512.0
	terrainReach = 64.0
	// an edge shorter than this tells no length: the plane keeps its corners to a millimetre
	edgeLeast = 0.002
)

// land reports whether a cell of a kind is the land beside the carriageways: what takes a
// small piece of another land's cell
func land(k Kind) bool {
	switch k {
	case Pavement, Verge, Island, Separator, Islet, Square, Footway, Green, Steps, CarPark:
		return true
	}
	return false
}

// region is a board's point's cell in the diagram: how large it is and its neighbours across
// its edges, a point's index, or one of the ground's own points below -1, with how long each
// edge is
type region struct {
	area  float64
	edges []edge
}

type edge struct {
	to     int
	length float64
}

// diagram works every board's point's own cell out among the others and the ground's own
// points: the cells a group's are made of, and what each touches
func (b *builder) diagram() (game []int, regions []region) {
	pts := b.board.Points
	area := b.board.bounds(80)
	if b.cfg.Area != (geom.AABB{}) {
		area = b.cfg.Area
	}
	pl := plane.New(area, 10, b.cfg.Keep)
	pl.Show(area, float32(math.NaN()))
	of := map[uid.UID64]int{}
	var ids []uid.UID64
	for i, p := range pts {
		if p.Drawn || p.Group == 0 {
			continue
		}
		q := p.Point
		q.Group = 0
		id := pl.Put(1<<3, q)[0]
		of[id] = len(game)
		ids = append(ids, id)
		game = append(game, i)
	}
	for _, m := range b.board.Masks {
		pl.Mask(2<<3, m)
	}
	if b.cfg.Terrain != nil {
		pl.Put(plane.Terrain, b.terrain(area)...)
	}
	for pl.Pending() {
		pl.Update(1 << 30)
	}
	ground := map[uid.UID64]int{}
	regions = make([]region, len(game))
	var buf []uid.UID64
	for k, id := range ids {
		poly, at, _ := pl.Outline(id)
		if len(poly) < 3 {
			continue
		}
		r := &regions[k]
		r.area = math.Abs(area2(poly))
		// the neighbours are the plane's, as the census counts them; an edge's length goes to
		// the neighbour whose point is the mirror of this one's in it, which on an edge of
		// millimetres may go astray
		buf = pl.Neighbours(id, buf[:0])
		r.edges = make([]edge, len(buf))
		sites := make([]xy, len(buf))
		for n, o := range buf {
			j, ok := of[o]
			if !ok {
				if _, seen := ground[o]; !seen {
					ground[o] = -2 - len(ground)
				}
				j = ground[o]
			}
			_, oat, _ := pl.Outline(o)
			r.edges[n], sites[n] = edge{to: j}, xyOf(oat)
		}
		for e := range poly {
			u, v := xyOf(poly[e]), xyOf(poly[(e+1)%len(poly)])
			d := v.sub(u)
			if d.len() < edgeLeast {
				continue
			}
			n := d.unit().left()
			p := xyOf(at)
			mirror := p.sub(n.mul(2 * p.sub(u).dot(n)))
			best, to := math.Inf(1), -1
			for q, o := range sites {
				if dd := o.sub(mirror).len(); dd < best {
					best, to = dd, q
				}
			}
			if to >= 0 && best <= math.Max(0.5, 0.05*p.sub(mirror).len()) {
				r.edges[to].length += d.len()
			}
		}
	}
	return game, regions
}

// terrain is the ground's own points of the game's in the squares the roads' masks reach,
// and as far again round them: what a road's cells meet past their rows
func (b *builder) terrain(area geom.AABB) []plane.Point {
	type square [2]int
	seen := map[square]bool{}
	var squares []square
	for _, m := range b.board.Masks {
		lo, hi := box(xys(m), terrainReach)
		x0, x1 := int(math.Floor(lo.x/terrainSide)), int(math.Floor(hi.x/terrainSide))
		y0, y1 := int(math.Floor(lo.y/terrainSide)), int(math.Floor(hi.y/terrainSide))
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				if sq := (square{x, y}); !seen[sq] {
					seen[sq] = true
					squares = append(squares, sq)
				}
			}
		}
	}
	slices.SortFunc(squares, func(a, c square) int {
		if a[1] != c[1] {
			return a[1] - c[1]
		}
		return a[0] - c[0]
	})
	got := make([][]plane.Point, len(squares))
	var all sync.WaitGroup
	next := atomic.Int64{}
	for range runtime.GOMAXPROCS(0) {
		all.Go(func() {
			for k := int(next.Add(1)) - 1; k < len(squares); k = int(next.Add(1)) - 1 {
				lo := geom.NewVec(float32(squares[k][0])*terrainSide,
					float32(squares[k][1])*terrainSide)
				sq := geom.NewAABB(lo, lo.Add(geom.NewVec(terrainSide, terrainSide)))
				if sq.TopLeft.X < area.BottomRight.X && sq.TopLeft.Y < area.BottomRight.Y &&
					sq.BottomRight.X > area.TopLeft.X && sq.BottomRight.Y > area.TopLeft.Y {
					got[k] = b.cfg.Terrain(sq)
				}
			}
		})
	}
	all.Wait()
	var out []plane.Point
	at := map[geom.Vec]bool{}
	for _, pts := range got {
		for _, p := range pts {
			if !at[p.At] && p.At.X >= area.TopLeft.X && p.At.Y >= area.TopLeft.Y &&
				p.At.X < area.BottomRight.X && p.At.Y < area.BottomRight.Y {
				at[p.At] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func area2(poly []geom.Vec) float64 {
	var a float64
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		a += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return a / 2
}

// settle is the rule of the pieces, once the diagram is known: of a cell in several pieces
// the largest stays, a piece as large as pieceLeast or larger becomes a cell of its own and
// a smaller one goes to the cell it shares its longest edge with, the land's to the land's;
// a pavement's or a verge's cell smaller than cellLeast goes so whole. Then every cell's
// neighbours are counted.
func (b *builder) settle() {
	game, regions := b.diagram()
	pts := b.board.Points
	group := func(k int) plane.Group { return pts[game[k]].Group }
	kind := func(g plane.Group) Kind { return b.board.Cells[g-1].Kind }
	// the pieces of each group, by the edges between its own points' cells
	members := map[plane.Group][]int{}
	for k := range game {
		members[group(k)] = append(members[group(k)], k)
	}
	groups := make([]plane.Group, 0, len(members))
	for g := range members {
		groups = append(groups, g)
	}
	slices.Sort(groups)
	type piece struct {
		of    plane.Group
		pts   []int
		area  float64
		small bool
	}
	pieceOf := make([]int, len(game))
	for i := range pieceOf {
		pieceOf[i] = -1
	}
	var pieces []*piece
	for _, g := range groups {
		var mine []*piece
		for _, start := range members[g] {
			if pieceOf[start] >= 0 {
				continue
			}
			p := &piece{of: g}
			id := len(pieces) + len(mine)
			pieceOf[start] = id
			todo := []int{start}
			for len(todo) > 0 {
				k := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				p.pts = append(p.pts, k)
				p.area += regions[k].area
				for _, e := range regions[k].edges {
					if e.to >= 0 && group(e.to) == g && pieceOf[e.to] < 0 {
						pieceOf[e.to] = id
						todo = append(todo, e.to)
					}
				}
			}
			mine = append(mine, p)
		}
		if len(mine) > 1 {
			b.board.Report.Pieces[kind(g)]++
			largest := 0
			for q, p := range mine {
				if p.area > mine[largest].area {
					largest = q
				}
			}
			for q, p := range mine {
				p.small = q != largest && p.area < pieceLeast
				if q != largest && !p.small {
					// a piece large enough stands as a cell of its own, of the same kind
					b.board.Cells = append(b.board.Cells, b.board.Cells[g-1])
					p.of = plane.Group(len(b.board.Cells))
					b.board.Report.Apart++
				}
			}
		}
		pieces = append(pieces, mine...)
	}
	// a small piece goes to the cell it shares its longest edge with
	to := make([]plane.Group, len(pieces))
	for q, p := range pieces {
		to[q] = p.of
		if !p.small {
			continue
		}
		with := map[plane.Group]float64{}
		for _, k := range p.pts {
			for _, e := range regions[k].edges {
				if e.to < 0 || pieceOf[e.to] == q {
					continue
				}
				o := pieces[pieceOf[e.to]]
				if o.small {
					continue
				}
				if land(kind(p.of)) && !land(kind(o.of)) {
					continue
				}
				with[o.of] += e.length
			}
		}
		if best, ok := longestOf(with); ok {
			to[q] = best
			b.board.Report.Given++
		} else {
			b.board.Cells = append(b.board.Cells, b.board.Cells[p.of-1])
			to[q] = plane.Group(len(b.board.Cells))
			b.board.Report.Apart++
		}
	}
	for q, p := range pieces {
		for _, k := range p.pts {
			b.relabel(game[k], to[q])
		}
	}
	b.merge(game, regions)
	if b.split(game, regions) {
		game, regions = b.diagram()
	}
	b.crowd(game, regions)
	b.count(game, regions)
}

// how many times a crowd's cutting goes round: a cut cell's neighbours gain a neighbour
const crowdRounds = 4

// a station's rows lie within this of one another along their road, metres
const stationSpan = 0.1

// crowd cuts a road's strip's cell of more neighbours than a cell may have across its road
// into the fewest runs of its stations that bring each under, amid two stations: a row
// across either side of the cut, none of its points moved, so a cut lane stays a lane on its
// line
func (b *builder) crowd(game []int, regions []region) {
	pts := b.board.Points
	group := func(k int) plane.Group { return pts[game[k]].Group }
	for range crowdRounds {
		members := map[plane.Group][]int{}
		for k := range game {
			members[group(k)] = append(members[group(k)], k)
		}
		groups := make([]plane.Group, 0, len(members))
		for g := range members {
			groups = append(groups, g)
		}
		slices.Sort(groups)
		var cuts []crowdCut
		for _, g := range groups {
			c := b.board.Cells[g-1]
			if c.Stretch < 0 || c.Junction >= 0 || b.roads[c.Stretch] == nil ||
				c.Kind == Middle || c.Kind == Sector || c.Kind == Island {
				continue
			}
			if b.neighbours(game, regions, members[g], g, nil) <= neighboursMost {
				continue
			}
			if runs := b.runs(game, regions, members[g], g); len(runs) > 1 {
				cuts = append(cuts, crowdCut{g, runs})
			}
		}
		if len(cuts) == 0 {
			return
		}
		for _, cut := range cuts {
			b.cutRuns(game, cut)
		}
	}
}

// crowdCut is a cell cut into runs of its points of the game's, each a cell
type crowdCut struct {
	g    plane.Group
	runs [][]int
}

// neighbours counts the cells and the ground's points the points ks of a group g touch, run
// telling the run each of g's own points is in where the group is being cut, -1 the one after
func (b *builder) neighbours(game []int, regions []region, ks []int, g plane.Group,
	run map[int]int) int {
	pts := b.board.Points
	seen, runs := map[int]bool{}, map[int]bool{}
	for _, k := range ks {
		for _, e := range regions[k].edges {
			switch {
			case e.to < 0:
				seen[e.to] = true
			case pts[game[e.to]].Group != g:
				seen[int(pts[game[e.to]].Group)] = true
			case run != nil:
				if r, ok := run[e.to]; !ok {
					runs[-1] = true
				} else if r != run[k] {
					runs[r] = true
				}
			}
		}
	}
	return len(seen) + len(runs)
}

// runs are a strip's cell's points of the game's cut into the fewest runs of its stations
// along its road that each touch no more cells than a cell may: one run where none would
func (b *builder) runs(game []int, regions []region, ks []int, g plane.Group) [][]int {
	r := b.roads[b.board.Cells[g-1].Stretch]
	along := map[int]float64{}
	for _, k := range ks {
		along[k], _ = r.path.foot(xyOf(b.board.Points[game[k]].At))
	}
	ks = slices.Clone(ks)
	slices.SortStableFunc(ks, func(x, y int) int { return cmp.Compare(along[x], along[y]) })
	var stations [][]int
	for i, k := range ks {
		if i == 0 || along[k]-along[ks[i-1]] > stationSpan {
			stations = append(stations, nil)
		}
		stations[len(stations)-1] = append(stations[len(stations)-1], k)
	}
	run := map[int]int{}
	var runs [][]int
	var cur []int
	for _, st := range stations {
		for _, k := range st {
			run[k] = len(runs)
		}
		if len(cur) > 0 && b.neighbours(game, regions, append(cur, st...), g, run) >
			neighboursMost {
			for _, k := range st {
				delete(run, k)
			}
			runs = append(runs, cur)
			cur = nil
			for _, k := range st {
				run[k] = len(runs)
			}
		}
		cur = append(cur, st...)
	}
	return append(runs, cur)
}

// cutRuns gives each run of a cell but the first a cell of its own, alike, and the view's own
// points of the cell the run's beside them along its road
func (b *builder) cutRuns(game []int, cut crowdCut) {
	c := b.board.Cells[cut.g-1]
	r := b.roads[c.Stretch]
	pts := b.board.Points
	ends := make([]float64, len(cut.runs))
	to := make([]plane.Group, len(cut.runs))
	to[0] = cut.g
	for q, run := range cut.runs {
		for _, k := range run {
			s, _ := r.path.foot(xyOf(pts[game[k]].At))
			if q < len(cut.runs)-1 {
				ends[q] = math.Max(ends[q], s)
			}
		}
		if q > 0 {
			b.board.Cells = append(b.board.Cells, c)
			to[q] = plane.Group(len(b.board.Cells))
			for _, k := range run {
				b.relabel(game[k], to[q])
			}
		}
	}
	for i := range pts {
		if !pts[i].Drawn || pts[i].Group != cut.g {
			continue
		}
		s, _ := r.path.foot(xyOf(pts[i].At))
		q := 0
		for q < len(cut.runs)-1 && s > ends[q] {
			q++
		}
		b.relabel(i, to[q])
	}
	b.board.Report.Crowded++
}

// split cuts a junction's middle of more neighbours than a cell may have in two, straight
// along the axis of its widest opposite arms through its places (its widest arm where none
// are opposite, the next pair where the halves would not both come under or be one piece
// each), the cut held by a pair of rows mirrored in it. It reports whether it cut any.
func (b *builder) split(game []int, regions []region) bool {
	pts := b.board.Points
	members := map[plane.Group][]int{}
	for k, i := range game {
		members[pts[i].Group] = append(members[pts[i].Group], k)
	}
	groups := make([]plane.Group, 0, len(members))
	for g := range members {
		groups = append(groups, g)
	}
	slices.Sort(groups)
	// the neighbours of a group's points on one side of a line, the other side one of them
	near := func(g plane.Group, ks []int, left func(k int) bool, mine bool) int {
		seen := map[int]bool{}
		for _, k := range ks {
			if left(k) != mine {
				continue
			}
			for _, e := range regions[k].edges {
				switch {
				case e.to < 0:
					seen[e.to] = true
				case pts[game[e.to]].Group != g:
					seen[int(pts[game[e.to]].Group)] = true
				case left(e.to) != mine:
					seen[0] = true
				}
			}
		}
		return len(seen)
	}
	// whether a group's points on one side of a line are one piece, and some
	whole := func(g plane.Group, ks []int, left func(k int) bool, mine bool) bool {
		seen := map[int]bool{}
		var todo []int
		for _, k := range ks {
			if left(k) == mine {
				if len(todo) == 0 {
					todo, seen[k] = append(todo, k), true
				}
			}
		}
		for len(todo) > 0 {
			k := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, e := range regions[k].edges {
				if e.to >= 0 && !seen[e.to] && pts[game[e.to]].Group == g && left(e.to) == mine {
					seen[e.to] = true
					todo = append(todo, e.to)
				}
			}
		}
		n := 0
		for _, k := range ks {
			if left(k) == mine {
				n++
			}
		}
		return n > 0 && len(seen) == n
	}
	cut := false
	for _, g := range groups {
		c := b.board.Cells[g-1]
		ks := members[g]
		all := func(int) bool { return true }
		if c.Kind != Middle || c.Junction < 0 || b.juncs[c.Junction] == nil ||
			near(g, ks, all, true) <= neighboursMost {
			continue
		}
		j := b.juncs[c.Junction]
		for _, ax := range b.axes(j) {
			left := func(k int) bool {
				return ax.way.cross(xyOf(pts[game[k]].At).sub(ax.at)) > 0
			}
			if near(g, ks, left, true) > neighboursMost ||
				near(g, ks, left, false) > neighboursMost || !whole(g, ks, left, true) ||
				!whole(g, ks, left, false) {
				continue
			}
			half := c
			half.Piece = 1
			b.board.Cells = append(b.board.Cells, half)
			h := plane.Group(len(b.board.Cells))
			for _, k := range ks {
				if !left(k) {
					b.relabel(game[k], h)
				}
			}
			b.holdCut(j, ax, g, h)
			b.board.Report.Split++
			cut = true
			break
		}
	}
	return cut
}

// axis is a line across a junction: a place on it and its way
type axis struct{ at, way xy }

// two arms leave a junction within 45 degrees of straight on where the cosine of the angle
// between their ways is no more than -oppositeCos
var oppositeCos = math.Cos(math.Pi / 4)

// axes are the lines a junction's middle may be cut along, the widest first: through the mean
// of its places, then through each of them, along each pair of its arms leaving within 45
// degrees of straight on, else along each arm
func (b *builder) axes(j *junc) []axis {
	var c xy
	for _, p := range j.j.Places {
		c = c.add(xyOf(b.net.Places[p].At))
	}
	c = c.mul(1 / float64(max(1, len(j.j.Places))))
	type arm struct {
		way  xy
		half float64
	}
	var arms []arm
	for _, a := range j.j.Arms {
		if d := xyOf(a.Line[0]).add(xyOf(a.Line[1])).mul(0.5).sub(c); d.len() > 0.01 {
			arms = append(arms, arm{d.unit(), float64(a.Half)})
		}
	}
	type pair struct {
		way  xy
		wide float64
	}
	var ps []pair
	for i := range arms {
		for k := i + 1; k < len(arms); k++ {
			if arms[i].way.dot(arms[k].way) <= -oppositeCos {
				way := arms[i].way.sub(arms[k].way).unit()
				ps = append(ps, pair{way, arms[i].half + arms[k].half})
			}
		}
	}
	if len(ps) == 0 {
		for _, a := range arms {
			ps = append(ps, pair{a.way, a.half})
		}
	}
	slices.SortStableFunc(ps, func(x, y pair) int {
		switch {
		case x.wide > y.wide:
			return -1
		case x.wide < y.wide:
			return 1
		}
		return 0
	})
	// through the mean first, then through each place: a junction of several places is cut
	// where one of them stands, the mean falling between them
	centres := []xy{c}
	if len(j.j.Places) > 1 {
		for _, p := range j.j.Places {
			centres = append(centres, xyOf(b.net.Places[p].At))
		}
	}
	out := make([]axis, 0, len(ps)*len(centres))
	for _, at := range centres {
		for _, p := range ps {
			out = append(out, axis{at, p.way})
		}
	}
	return out
}

// holdCut stands a pair of rows along a middle's cut, the left half's and the right's, each
// point the other's mirror in it, within the outline and off its islands
func (b *builder) holdCut(j *junc, ax axis, left, right plane.Group) {
	reach := 0.0
	for _, v := range j.outline {
		reach = math.Max(reach, v.sub(ax.at).len())
	}
	side := ax.way.left()
	for s := -reach; s <= reach; s += splitStep {
		at := ax.at.add(ax.way.mul(s))
		if !inside(j.outline, at) || edgeDist(j.outline, at) < splitClear ||
			slices.ContainsFunc(j.islands, func(is []xy) bool {
				return inside(is, at) || edgeDist(is, at) < splitClear
			}) {
			continue
		}
		for _, h := range [2]struct {
			off float64
			g   plane.Group
		}{{cutHalf, left}, {-cutHalf, right}} {
			q := at.add(side.mul(h.off))
			p := b.point(q, Middle, 0)
			p.Height += b.ground(q)
			p.Group = h.g
			b.board.Points = append(b.board.Points, Point{Point: p, Kind: Middle})
		}
	}
}

// longestOf is the group with the most edge, the least of those alike
func longestOf(with map[plane.Group]float64) (plane.Group, bool) {
	var best plane.Group
	bl := 0.0
	for g, l := range with {
		if l > bl || l == bl && g < best {
			best, bl = g, l
		}
	}
	return best, bl > 0
}

// relabel gives a board's point to another cell, its kind with it
func (b *builder) relabel(i int, g plane.Group) {
	p := &b.board.Points[i]
	if p.Group == g {
		return
	}
	p.Group, p.Kind = g, b.board.Cells[g-1].Kind
	p.Step = stepOf(p.Kind)
}

// merge gives a pavement's, a verge's, a separator's or a green strip's cell too small to stand
// to the land's cell it shares its longest edge with, whole
func (b *builder) merge(game []int, regions []region) {
	pts := b.board.Points
	for range 3 {
		areas := map[plane.Group]float64{}
		for k, i := range game {
			areas[pts[i].Group] += regions[k].area
		}
		var small []plane.Group
		for g, a := range areas {
			if k := b.board.Cells[g-1].Kind; (k == Pavement || k == Verge || k == Separator ||
				k == Green) && a < cellLeast {
				small = append(small, g)
			}
		}
		slices.SortFunc(small, func(x, y plane.Group) int {
			switch {
			case areas[x] < areas[y]:
				return -1
			case areas[x] > areas[y]:
				return 1
			}
			return int(x) - int(y)
		})
		gone := map[plane.Group]plane.Group{}
		follow := func(g plane.Group) plane.Group {
			for {
				t, ok := gone[g]
				if !ok {
					return g
				}
				g = t
			}
		}
		for _, g := range small {
			with := map[plane.Group]float64{}
			for k, i := range game {
				if pts[i].Group != g {
					continue
				}
				for _, e := range regions[k].edges {
					if e.to < 0 {
						continue
					}
					if t := follow(pts[game[e.to]].Group); t != g && land(b.board.Cells[t-1].Kind) {
						with[t] += e.length
					}
				}
			}
			if best, ok := longestOf(with); ok {
				gone[g] = best
				b.board.Report.Merged++
			}
		}
		if len(gone) == 0 {
			return
		}
		for _, i := range game {
			if t := follow(pts[i].Group); t != pts[i].Group {
				b.relabel(i, t)
			}
		}
	}
}

// count counts every cell's neighbours: other cells and the ground's own points alike
func (b *builder) count(game []int, regions []region) {
	pts := b.board.Points
	near := map[plane.Group]map[int]bool{}
	for k, i := range game {
		g := pts[i].Group
		if near[g] == nil {
			near[g] = map[int]bool{}
		}
		for _, e := range regions[k].edges {
			switch {
			case e.to < 0:
				near[g][e.to] = true
			case pts[game[e.to]].Group != g:
				near[g][int(pts[game[e.to]].Group)] = true
			}
		}
	}
	r := &b.board.Report
	for _, n := range near {
		r.Most = max(r.Most, len(n))
		if len(n) > neighboursMany {
			r.Over16++
		}
		if len(n) > neighboursMost {
			r.Over32++
		}
	}
}
