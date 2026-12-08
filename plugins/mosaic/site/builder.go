package site

import (
	"math"
	"slices"
	"strings"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// The rules a board is laid by, from the mosaic's proof, lengths in metres.
const (
	// how far apart a road's points stand along it, closer where another road or a junction's
	// ground lies beside it, and how near its cells' edges keep to a bend's curve
	spacing     = 12.0
	spacingNear = 4.0
	// how far apart a road's points stand beside a square, whose outline's points stand
	// sqApart apart: no nearer the kerb than the road's own between them
	spacingSquare = 2.0
	strays        = 0.5
	smooth        = 0.05
	// how far apart the view's own points stand between the game's along a road: two between
	// two of them, as a lane's width apart; beside a line of the Config's Beside half as far
	fineApart   = spacing / 3
	fineBeside  = fineApart / 2
	fineSampled = 6.0
	// the longest a strip's cell is along its road
	longest = 400.0
	// a road that ends inside another is cut back at the most so far, leaving at least so
	// much of it, to where its end's row stands so far clear of the other's
	deadMost  = 30.0
	deadLeft  = 6.0
	deadClear = 0.5
	// how far either side of a cut across its pair of rows stands at the most, and how far
	// either side of an edge between two strips a cut's points stand where a row of the other
	// road lies on it
	cutHalf   = 0.5
	cutBeside = 0.45
	// no point of a junction's middle but an end line's own rows stands nearer the line; a
	// kerb farther from the carriageway's rows there has a pair of its own beside it
	endKeep  = 0.45
	endSlack = 0.05
	kerbFar  = 0.9
	// a point of the land a junction lays beside its kerb gives way so deep within its middle
	middleSlack = 0.1
	// a corner's points along its kerb and how near its cells' edges keep to its curve
	cornerApart = 3.0
	cornerSag   = 0.1
	// a junction's middle filled every fillStep, its points no nearer its outline than guard
	fillStep = 3.5
	guard    = 2.8
	// how far either side of an island's edge and of a ring's cut their rows stand, and how
	// far apart along them
	islandRow = 1.5
	ringRow   = 1.25
	// no point of a ring's sector but a cut's own rows stands nearer the cut than this
	cutKeep = 1.1
	// how far past a road's bank the ground's own points give way
	margin = 6.5
	// the roads told plainly: their points along, and how long they run on into a junction
	plainApart = 24.0
	plainLead  = 3.5
	plainFill  = 6.0
)

// end is what stands at a stretch's end
type end uint8

const (
	open end = iota
	atJunction
	atJoint
	deadEnd
)

// road is a stretch laid on the ground: its path between its end lines, its rows, what
// stands at its ends, the pieces its strips are cut into and how far apart their points
// stand along each
type road struct {
	si      int
	s       *roads.Stretch
	path    *line
	rows    across
	walk    [2]float64
	rank    int
	ends    [2]end
	junc    [2]int
	joined  [2]int
	half    [2]float64 // how far either side of each end its pair of rows stands
	cuts    []float64
	spacing []float64
	// from is how far along the stretch's laid path the road's begins, a dead end cut back
	from float64
	// where a road that ends runs into this one with no place of the map there, along it
	mouths [][2]float64
	// the crossings across it, in order along it
	crossings []crossAt
}

func (r *road) pieces() int { return len(r.cuts) - 1 }

// paved is how far the road is paved on a side of its line, the left where positive
func (r *road) paved(side float64) float64 {
	if side > 0 {
		return float64(r.rows.half) + r.walk[1]
	}
	return float64(r.rows.half) + r.walk[0]
}

// bank is how far from the road's line its bank stands on a side, the left where positive
func (r *road) bank(side float64) float64 {
	return math.Abs(float64(r.rows.banks[sideOf(side)]))
}

// junc is a junction of the ground laid: its outline, its islands and its own stretches
type junc struct {
	ji      int
	j       *roads.Junction
	outline []xy
	islands [][]xy
	lo, hi  xy
	own     map[int]bool
	kerb    float32
	stopgap bool
	// ends are the places of the rows across each arm's end line on the arm's side, kerbs
	// what each corner with land of a road's beyond it lays along its kerb
	ends  [][]xy
	kerbs []*kerbRows
}

// in reports whether a place lies in the junction's ground deeper than slack
func (j *junc) in(p xy, slack float64) bool {
	if p.x < j.lo.x || p.y < j.lo.y || p.x > j.hi.x || p.y > j.hi.y {
		return false
	}
	return inside(j.outline, p) && edgeDist(j.outline, p) > slack
}

// cand is a point waiting to be laid: of which cell, of which thing (a stretch's index or
// a junction's, -1 less), how near a point of another thing's may stand, and when its turn
// comes; a road's, how far along its path and on which side of it (left where positive, 0 on
// it); a square's, which (1 the first); a junction's, whether it is an end line's own row; a
// footway's, which (1 the first), and whether it is a point of what its end meets
type cand struct {
	p      plane.Point
	kind   Kind
	cell   Cell
	thing  int
	apart  float64
	turn   int
	test   Kind
	plain  bool
	along  float64
	side   float64
	square int
	end    bool
	foot   int
	target bool
	park   int
	// the station of the view's own it stands at, 0 none
	station int32
	// the station it is laid at among every one, 0 none, and its row's offset there
	laid int32
	off  float32
	// slope marks a bank's foot, amid the row amid its slope and toe the foot's offset
	slope bool
	amid  bool
	toe   float32
	// gone marks a point told plainly let go of before it is laid
	gone bool
}

// The turns things are laid in: what is laid first keeps its place where another's would
// stand too near.
const (
	turnLane = iota
	turnMiddle
	turnIslet
	turnJoint
	turnSquare
	turnPavement
	turnCornerPavement
	turnPassage
	turnLand
	turnVerge
	turnCornerVerge
	turnPark
	turnCap
	turnIsland
	turnBank
)

type builder struct {
	net    *roads.Network
	cfg    Config
	board  *Board
	ground func(xy) float32
	far    func(xy) float32
	groups map[Cell]plane.Group
	roads  []*road
	juncs  []*junc
	segs   map[[2]int][]int
	cands  []cand
	// the stations of the view's own numbered as they are laid, and every station as it is
	// put on
	stations int32
	frames   []frame
	// the reaches by their kerbs, the lands and the squares as the board lays them, and the
	// cells of land no road's numbered
	reaches map[roads.Kerb][]int
	lands   []landInfo
	squares []*square
	parks   []*square
	numbers map[numbered]int
	counts  map[Kind]int
	// the footways laid and by place, where a green strip's cell is cut along its reach and
	// the piece of another it goes on as, and where the footways' ends come onto each kerb
	foots    []*foot
	footSegs map[[2]int][]int
	breaks   map[int][]float64
	joins    map[green]green
	endsOn   map[roads.Kerb][]float64
	// the junctions by the squares of segCell their boxes reach, made the first time asked
	juncSegs map[[2]int][]*junc
	// where the crossings go on past their kerbs, by the squares of segCell they reach, and
	// where they cut a reach's green strip and a land's cells along its spine
	passages     []*passage
	passageSegs  map[[2]int][]*passage
	linkBreaks   map[int][]float64
	refugeBreaks map[int][]float64
	// the points laid by the squares of laidSide they stand in
	laid map[[2]int][]laidPoint
	// the roads told plainly
	ribbons []ribbon
	// the squares and the car parks a point of the game's is laid of
	areaLaid map[*square]bool
	// the Config's Beside lines' stretches by the squares they pass, made as first asked
	besides map[[2]int][][2]xy
}

// the side of the squares the roads are found by place in
const segCell = 16.0

// reachCos is the cosine of the angle within which two roads run alongside, not across
var reachCos = math.Cos(30 * math.Pi / 180)

func newBuilder(n *roads.Network, cfg Config) *builder {
	return &builder{
		net: n, cfg: cfg, board: &Board{Report: Report{Dropped: map[string]int{}}},
		ground: graded(cfg.Ground), far: graded(cfg.Far), groups: map[Cell]plane.Group{},
		roads: make([]*road, len(n.Stretches)), juncs: make([]*junc, len(n.Junctions)),
		segs: map[[2]int][]int{}, reaches: map[roads.Kerb][]int{}, numbers: map[numbered]int{},
		counts: map[Kind]int{}, footSegs: map[[2]int][]int{}, breaks: map[int][]float64{},
		areaLaid: map[*square]bool{},
	}
}

// juncsNear are the junctions whose boxes reach the square of segCell a place lies in
func (b *builder) juncsNear(p xy) []*junc {
	if b.juncSegs == nil {
		b.juncSegs = map[[2]int][]*junc{}
		for _, j := range b.juncs {
			if j == nil {
				continue
			}
			lo, hi := cellAt(j.lo), cellAt(j.hi)
			for x := lo[0]; x <= hi[0]; x++ {
				for y := lo[1]; y <= hi[1]; y++ {
					b.juncSegs[[2]int{x, y}] = append(b.juncSegs[[2]int{x, y}], j)
				}
			}
		}
	}
	return b.juncSegs[cellAt(p)]
}

// juncsWithin are the junctions whose boxes lie within reach of a place, in their order: what
// the squares of segCell happen to hold of them must not decide
func (b *builder) juncsWithin(p xy, reach float64) []*junc {
	b.juncsNear(p)
	lo, hi := cellAt(p.sub(xy{reach, reach})), cellAt(p.add(xy{reach, reach}))
	var out []*junc
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, j := range b.juncSegs[[2]int{x, y}] {
				if p.x >= j.lo.x-reach && p.y >= j.lo.y-reach && p.x <= j.hi.x+reach &&
					p.y <= j.hi.y+reach && !slices.Contains(out, j) {
					out = append(out, j)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, c *junc) int { return a.ji - c.ji })
	return out
}

// rank is how much a road of a highway has the say over another where both would lie
func rank(highway string) int {
	base := strings.TrimSuffix(highway, "_link")
	order := []string{"motorway", "trunk", "primary", "secondary", "tertiary", "unclassified",
		"residential", "living_street", "service", "track"}
	if k := slices.Index(order, base); k >= 0 {
		if base != highway {
			return 2*k + 1
		}
		return 2 * k
	}
	return 99
}

// before reports whether a road has the say over another: the greater, and of two alike the
// one the network holds first
func (b *builder) before(a, o *road) bool {
	return a.rank < o.rank || a.rank == o.rank && a.si < o.si
}

// plan finds what is laid: the junctions of the ground and the stretches between them, each
// stretch's ends, its pieces and how closely its points stand
func (b *builder) plan() {
	for ji := range b.net.Junctions {
		j := &b.net.Junctions[ji]
		if b.away(b.junctionBox(j)) {
			continue
		}
		if j.Level != 0 {
			b.board.Report.Off++
			b.tellOff(-1, ji)
			continue
		}
		jc := &junc{ji: ji, j: j, own: map[int]bool{}}
		for _, si := range j.Inner {
			jc.own[si] = true
		}
		var round []xy
		for _, a := range j.Arms {
			jc.own[a.End.Stretch] = true
			jc.kerb = max(jc.kerb, b.net.Stretches[a.End.Stretch].Across.Kerb)
			round = append(round, xyOf(a.Line[0]), xyOf(a.Line[1]))
		}
		if j.Refused == "" && len(j.Outline) >= 3 {
			jc.outline = xys(j.Outline)
			for _, is := range j.Islands {
				jc.islands = append(jc.islands, xys(is))
			}
		} else {
			for _, pi := range j.Places {
				round = append(round, xyOf(b.net.Places[pi].At))
			}
			jc.outline, jc.stopgap = hull(round), true
			if len(jc.outline) < 3 {
				b.board.Report.Dropped["a junction with no ground"]++
				continue
			}
			b.board.Report.Stopgaps++
		}
		jc.lo, jc.hi = box(jc.outline, 0)
		b.juncs[ji] = jc
		b.board.Report.Junctions++
	}
	for si := range b.net.Stretches {
		s := &b.net.Stretches[si]
		if s.Inner >= 0 || b.away(box(xys(s.Path), 0)) {
			continue
		}
		if s.Level != 0 {
			b.board.Report.Off++
			b.tellOff(si, -1)
			continue
		}
		laid := s.Laid()
		if len(laid) < 2 {
			b.board.Report.Dropped["a stretch with nothing left of it"]++
			continue
		}
		l := lineOf(xys(laid))
		if l.total < 1 || len(l.pts) < 2 {
			b.board.Report.Dropped["a stretch with nothing left of it"]++
			continue
		}
		r := &road{si: si, s: s, path: l, rows: rowsOf(s.Across), rank: rank(s.Highway),
			junc: [2]int{-1, -1}, joined: [2]int{-1, -1}}
		for _, st := range s.Across.Strips {
			if st.Kind == roads.Pavement {
				r.walk[sideOf(float64(st.Offset))] = float64(st.Width)
			}
		}
		b.roads[si] = r
		b.board.Report.Stretches++
	}
	for _, r := range b.roads {
		if r != nil {
			b.index(r)
		}
	}
	b.deadEnds()
	for _, r := range b.roads {
		if r == nil {
			continue
		}
		h := math.Min(cutHalf, r.path.total/8)
		for e := range 2 {
			p := b.net.Places[r.s.Places[e]]
			switch {
			case p.Junction >= 0 && b.juncs[p.Junction] != nil:
				r.ends[e], r.junc[e], r.half[e] = atJunction, p.Junction, h
			case p.Kind == roads.Joint:
				r.ends[e], r.half[e] = atJoint, h
				for _, x := range p.Ends {
					if x.Stretch != r.si && b.roads[x.Stretch] != nil {
						r.joined[e] = x.Stretch
					}
				}
			case p.Kind == roads.DeadEnd:
				r.ends[e], r.half[e] = deadEnd, h
			case p.Kind != roads.Edge:
				// an end meeting nothing laid is a line across too, closed past it
				r.half[e] = h
			}
		}
		n := max(1, int(math.Ceil(r.path.total/longest)))
		for k := 0; k <= n; k++ {
			r.cuts = append(r.cuts, r.path.total*float64(k)/float64(n))
		}
	}
	b.planCrossings()
	// two roads end to end stand their pairs as far either side of the line they meet on
	for _, r := range b.roads {
		for e := range 2 {
			if r == nil || r.ends[e] != atJoint || r.joined[e] < 0 {
				continue
			}
			o := b.roads[r.joined[e]]
			for oe := range 2 {
				if o.ends[oe] == atJoint && o.joined[oe] == r.si {
					h := math.Min(r.half[e], o.half[oe])
					r.half[e], o.half[oe] = h, h
				}
			}
		}
	}
	b.planLands()
	b.planSquares()
	b.planFootways()
	b.planPassages()
	for _, r := range b.roads {
		if r != nil {
			b.space(r)
		}
	}
}

// deadEnds cuts a road that ends inside another, at an angle with no place of the map there,
// back to where its end clears the other's rows; the other stands its points closer past the
// mouth
func (b *builder) deadEnds() {
	type cut struct {
		r  *road
		e  int
		by float64
		o  *road
		at float64
	}
	var cuts []cut
	for _, r := range b.roads {
		if r == nil {
			continue
		}
		for e := range 2 {
			p := b.net.Places[r.s.Places[e]]
			if p.Kind != roads.DeadEnd || r.path.total < 2*deadLeft {
				continue
			}
			at := func(s float64) (xy, xy) {
				if e == 1 {
					s = r.path.total - s
				}
				return r.path.frame(s)
			}
			best := cut{}
			for _, o := range b.roads {
				if o == nil || o == r || o.s.Places[0] == r.s.Places[0] ||
					o.s.Places[0] == r.s.Places[1] || o.s.Places[1] == r.s.Places[0] ||
					o.s.Places[1] == r.s.Places[1] {
					continue
				}
				clear := float64(o.rows.reach()) + float64(r.s.Lead[e]) + deadClear
				in := func(s float64) (float64, bool) {
					c, dir := at(s)
					along, off := o.path.foot(c)
					if along < 0 || along > o.path.total || math.Abs(off) >= clear {
						return 0, false
					}
					_, od := o.path.frame(along)
					return along, math.Abs(od.dot(dir)) < reachCos
				}
				along, ok := in(0)
				if !ok {
					continue
				}
				s := 0.0
				for s+0.5 <= math.Min(deadMost, r.path.total-deadLeft) {
					if _, ok := in(s + 0.5); !ok {
						break
					}
					s += 0.5
				}
				if s+0.5 > best.by {
					best = cut{r: r, e: e, by: s + 0.5, o: o, at: along}
				}
			}
			if best.r != nil {
				cuts = append(cuts, best)
			}
		}
	}
	for _, c := range cuts {
		l := c.r.path
		// a road cut back at both its ends keeps deadLeft of it all the same
		if c.by = math.Min(c.by, l.total-deadLeft); c.by <= 0 {
			continue
		}
		if c.e == 0 {
			c.r.path = lineOf(l.between(c.by, l.total))
			c.r.from = c.by
		} else {
			c.r.path = lineOf(l.between(0, l.total-c.by))
		}
		reach := float64(c.r.rows.reach()) + spacing/2
		c.o.mouths = append(c.o.mouths, [2]float64{c.at - reach, c.at + reach})
		b.board.Report.Cut++
	}
}

// sideOf is which side of a line an offset lies on: the right 0, the left 1
func sideOf(off float64) int {
	if off > 0 {
		return 1
	}
	return 0
}

func cellAt(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / segCell)), int(math.Floor(p.y / segCell))}
}

// index notes a road in every square its path passes through
func (b *builder) index(r *road) {
	seen := map[[2]int]bool{}
	for k := 1; k < len(r.path.pts); k++ {
		a, c := r.path.pts[k-1], r.path.pts[k]
		n := max(1, int(math.Ceil(c.sub(a).len()/(segCell/2))))
		for i := 0; i <= n; i++ {
			sq := cellAt(a.add(c.sub(a).mul(float64(i) / float64(n))))
			if !seen[sq] {
				seen[sq] = true
				b.segs[sq] = append(b.segs[sq], r.si)
			}
		}
	}
}

// others calls fn with every laid road but self within reach of a place: how far off its
// line the place lies, to its left where positive, and how far along it
func (b *builder) others(p xy, self int, reach float64, fn func(o *road, off, along float64)) {
	c := cellAt(p)
	n := int(math.Ceil(reach/segCell)) + 1
	var seen []int
	for dx := -n; dx <= n; dx++ {
		for dy := -n; dy <= n; dy++ {
			for _, si := range b.segs[[2]int{c[0] + dx, c[1] + dy}] {
				if si == self || slices.Contains(seen, si) {
					continue
				}
				seen = append(seen, si)
				o := b.roads[si]
				along, off := o.path.foot(p)
				if math.Abs(off) <= reach {
					fn(o, off, along)
				}
			}
		}
	}
}

// space has a piece of a road stand its points closer where another road's rows or a
// junction's ground lie beside it, away from its ends: there the two sides' cells would bite
// into each other between points standing far apart
func (b *builder) space(r *road) {
	reach := float64(r.rows.reach())
	r.spacing = make([]float64, r.pieces())
	for k := range r.spacing {
		r.spacing[k] = spacing
	}
	// near is how closely the road's points stand at a place: where another road's rows or a
	// junction's ground lie beside it, and where a square does, its spacing else
	near := func(s float64) float64 {
		at := r.path.point(s)
		for _, sq := range slices.Concat(b.squares, b.parks) {
			if sq == nil || at.x < sq.lo.x-reach-margin || at.y < sq.lo.y-reach-margin ||
				at.x > sq.hi.x+reach+margin || at.y > sq.hi.y+reach+margin {
				continue
			}
			if sq.holds(at) || edgeDist(sq.poly, at) < reach+margin {
				return spacingSquare
			}
		}
		hit := false
		b.others(at, r.si, reach+30, func(o *road, off, along float64) {
			if slices.Contains(r.joined[:], o.si) || along < 0 || along > o.path.total {
				return
			}
			hit = hit || math.Abs(off) < float64(o.rows.reach())+reach+1
		})
		b.footsNear(at, -1, reach+footNear, func(f *foot, off, along float64) {
			hit = hit || along > 0 && along < f.path.total &&
				math.Abs(off) < reach+footNear
		})
		for _, j := range b.juncs {
			if j == nil || j.ji == r.junc[0] || j.ji == r.junc[1] {
				continue
			}
			if at.x < j.lo.x-reach || at.y < j.lo.y-reach || at.x > j.hi.x+reach ||
				at.y > j.hi.y+reach {
				continue
			}
			hit = hit || inside(j.outline, at) ||
				edgeDist(j.outline, at) < float64(r.rows.half)+4.5
		}
		if hit {
			return spacingNear
		}
		return spacing
	}
	for _, m := range r.mouths {
		for k := range r.spacing {
			if r.cuts[k] < m[1] && r.cuts[k+1] > m[0] {
				r.spacing[k] = spacingNear
			}
		}
	}
	from, to := 15.0, r.path.total-15
	if r.path.total < 40 {
		from, to = 0.25*r.path.total, 0.75*r.path.total
	}
	for s := from; s <= to; s += 3 {
		if d := near(s); d < spacing {
			k := 0
			for k < r.pieces()-1 && r.cuts[k+1] < s {
				k++
			}
			r.spacing[k] = math.Min(r.spacing[k], d)
		}
	}
}

// add notes a point waiting to be laid
func (b *builder) add(c cand) { b.cands = append(b.cands, c) }

// accept lays the points waiting in their turns: a point gives way to another thing it would
// lie in, and to a point of another cell standing nearer than it may, the view's own among
// them: they tell where a row runs between the game's points
func (b *builder) accept() {
	slices.SortStableFunc(b.cands, func(x, y cand) int { return x.turn - y.turn })
	if b.laid == nil {
		b.laid = map[[2]int][]laidPoint{}
	}
	grid, sq := b.laid, laidKey
	for _, c := range b.cands {
		at := xyOf(c.p.At)
		if !b.inArea(at) {
			continue
		}
		if c.plain {
			if !c.gone {
				b.board.Plain = append(b.board.Plain, Point{Point: c.p, Kind: c.kind})
			}
			continue
		}
		if c.test == Verge && c.thing >= 0 && c.foot == 0 && c.square == 0 {
			c = b.vergeOf(c, at)
		}
		if why := b.gives(c, at); why != "" {
			b.board.Report.Dropped[why]++
			continue
		}
		g := plane.Group(0)
		if c.kind != Bank {
			g = b.cellOf(c.cell)
		}
		s := sq(at)
		clash := false
		for dx := -1; dx <= 1 && !clash; dx++ {
			for dy := -1; dy <= 1 && !clash; dy++ {
				for _, o := range grid[[2]int{s[0] + dx, s[1] + dy}] {
					d := at.sub(o.at).len()
					switch {
					case o.group == g:
						clash = d < 0.05
					case o.thing == c.thing:
						clash = d < 0.1
					default:
						clash = d < c.apart
					}
					if clash {
						break
					}
				}
			}
		}
		if clash {
			b.board.Report.Dropped[c.test.String()+": too near another point"]++
			continue
		}
		grid[s] = append(grid[s], laidPoint{at, g, c.thing})
		switch {
		case c.kind == Square && c.square > 0:
			b.areaLaid[b.squares[c.square-1]] = true
		case c.kind == CarPark && c.park > 0:
			b.areaLaid[b.parks[c.park-1]] = true
		}
		c.p.Group = g
		b.board.Points = append(b.board.Points, Point{Point: c.p, Kind: c.kind,
			station: c.station, laid: c.laid, off: c.off})
	}
	b.cands = nil
}

// laidPoint is a point laid, by its place: its group and its thing, notThing where no more told
type laidPoint struct {
	at    xy
	group plane.Group
	thing int
}

// the side of the squares the laid points are found by place in, metres, and the thing of a
// point laid past the turns
const (
	laidSide = 2.0
	notThing = math.MinInt
)

func laidKey(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / laidSide)), int(math.Floor(p.y / laidSide))}
}

// how far round the ground's extent a thing is laid, metres: its points within the extent
// and what of it they give way to or stand beside
const areaReach = 64.0

// away reports whether a box lies farther from the ground's extent than areaReach, where one is
// set: what lies there is no board's of this extent, and is not laid
func (b *builder) away(lo, hi xy) bool {
	a := b.cfg.Area
	return a != (geom.AABB{}) && (hi.x+areaReach < float64(a.TopLeft.X) ||
		lo.x-areaReach > float64(a.BottomRight.X) || hi.y+areaReach < float64(a.TopLeft.Y) ||
		lo.y-areaReach > float64(a.BottomRight.Y))
}

// junctionBox is the box round a junction's places, its arms' end lines and its outline
func (b *builder) junctionBox(j *roads.Junction) (lo, hi xy) {
	var pts []xy
	for _, pi := range j.Places {
		pts = append(pts, xyOf(b.net.Places[pi].At))
	}
	for _, a := range j.Arms {
		pts = append(pts, xyOf(a.Line[0]), xyOf(a.Line[1]))
	}
	pts = append(pts, xys(j.Outline)...)
	return box(pts, 0)
}

// inArea reports whether a place lies within the ground's extent, where one is set
func (b *builder) inArea(p xy) bool {
	a := b.cfg.Area
	return a == (geom.AABB{}) || p.x >= float64(a.TopLeft.X) && p.y >= float64(a.TopLeft.Y) &&
		p.x < float64(a.BottomRight.X) && p.y < float64(a.BottomRight.Y)
}

// gives says why a point gives way to another thing it would lie in, empty where it does not:
// a road's lane to a carriageway that has the say, its pavement to any carriageway and to a
// pavement that has the say, its verge and bank to whatever is paved and to a verge that has
// the say, its bank to another road's bank too, none of them in its own junction and nothing
// of its land in another; a junction's point to another junction and to a road not its own
func (b *builder) gives(c cand, at xy) string {
	switch c.test {
	case Verge, Bank, Separator, Islet, Green:
		if b.inFootway(at, c.foot-1, footSlack) {
			return c.test.String() + ": inside a footway"
		}
	}
	if c.park > 0 {
		return b.parkGives(at)
	}
	if c.foot > 0 {
		return b.footGives(c, at)
	}
	if c.square > 0 {
		return ""
	}
	switch c.test {
	case Pavement, Verge, Bank, Separator, Islet, Green:
		if b.inSquare(at, 0.3) {
			return c.test.String() + ": inside a square"
		}
	}
	if c.thing >= 0 {
		r := b.roads[c.thing]
		for e := range 2 {
			if j := r.junc[e]; j >= 0 && b.juncs[j].in(at, 0.3) {
				return c.test.String() + ": inside its own junction"
			}
		}
		if land(c.test) || c.test == Bank {
			for _, j := range b.juncsNear(at) {
				if j.ji != r.junc[0] && j.ji != r.junc[1] && j.in(at, 0.3) {
					return c.test.String() + ": inside another junction"
				}
			}
		}
		// what lies across the land from the point's own kerb
		var across roads.Facing
		narrow := false
		if c.side != 0 {
			k := roads.Kerb{Stretch: r.si, Left: c.side > 0, Junction: -1, Corner: -1}
			across, narrow = b.facingAt(k, c.along+r.from)
		}
		if c.amid {
			f := b.frames[c.laid-1]
			toe := c
			toe.amid, toe.off = false, c.toe
			toe.p.At = f.at.add(f.left.mul(float64(c.toe))).placed()
			if why := b.gives(toe, xyOf(toe.p.At)); why != "" {
				return "bank: the foot of its slope gives way"
			}
		}
		why := ""
		b.others(at, r.si, 30, func(o *road, off, along float64) {
			if why != "" || slices.Contains(r.joined[:], o.si) {
				return
			}
			if c.slope {
				// a bank's foot stands no nearer another road's bank than its own crest, past
				// that road's ends too
				d := math.Abs(off)
				if along < 0 {
					d = at.sub(o.path.point(0)).len()
				} else if along > o.path.total {
					d = at.sub(o.path.point(o.path.total)).len()
				}
				if d < o.bank(off)+math.Abs(float64(c.off))-r.bank(float64(c.off)) {
					why = "bank: its foot nearer another road"
					return
				}
			}
			if along < -0.3 || along > o.path.total+0.3 {
				return
			}
			d, paved := math.Abs(off), b.pavedAt(o, off, along)
			half := float64(o.rows.half)
			first := b.before(o, r)
			var over bool
			switch {
			case narrow && across.Square < 0 && across.Kerb.Stretch == o.si:
				// the two keep each their side of the land between, or of the line amid
				// their carriageways where they overlap
				line := half + math.Min(float64(across.Width), 0)/2
				switch c.test {
				case Lane, Pedestrian, Track, Pavement:
					over = d < line-0.05
				case Separator, Islet, Green:
					over = d < paved+0.25
				default:
					over = d < paved+0.6
				}
			case c.test == Lane || c.test == Pedestrian || c.test == Track:
				over = d < half-0.3 && first
			case c.test == Pavement:
				over = d < half+0.6 || d < paved-0.3 && first
			case c.test == Separator || c.test == Islet || c.test == Green:
				// the land between stands close by its own kerb and gives way only to what
				// another road has paved
				over = d < paved+0.25
			case c.test == Bank:
				// no bank stands within another road's, whichever has the say
				over = d < paved+0.6 || d < o.bank(off)+0.6 && first || d < o.bank(off)
			default:
				// beside another road, its verge is the one that has the say's
				over = d < paved+0.6 || d < o.bank(off)+0.6 && first
			}
			if over {
				why = c.test.String() + ": inside another road"
			}
		})
		return why
	}
	j := b.juncs[-1-c.thing]
	if (c.kind == Middle || c.kind == Sector) && c.square == 0 {
		own := b.juncs[c.cell.Junction]
		if !inside(own.outline, at) {
			return "a middle's point: outside its outline"
		}
		if !c.end && own.nearEnd(at) {
			return "a middle's point: nearer an end line than its rows"
		}
	}
	for _, o := range b.juncs {
		if o != nil && o != j && o.in(at, 0.3) {
			return c.test.String() + " of a junction: inside another junction"
		}
	}
	if c.test == Island {
		return ""
	}
	if c.kind != Middle && c.kind != Sector && c.square == 0 && j.in(at, middleSlack) {
		return c.test.String() + " of a junction: inside its middle"
	}
	why := ""
	b.others(at, -1, 30, func(o *road, off, along float64) {
		if why != "" || j.own[o.si] || along < -0.3 || along > o.path.total+0.3 {
			return
		}
		d, paved := math.Abs(off), b.pavedAt(o, off, along)
		var over bool
		switch c.test {
		case Pavement:
			over = d < float64(o.rows.half)+0.6
		case Verge, Bank:
			over = d < paved+0.6
		case Separator, Islet, Green:
			over = d < paved+0.25
		default:
			over = d < paved+0.3
		}
		if over {
			why = c.test.String() + " of a junction: inside a road not its own"
		}
	})
	return why
}

// pavedAt is how far from a road's line it is paved on a side at a place along it: its
// pavement's far edge, or its kerb where the land has no room for the pavement there
func (b *builder) pavedAt(o *road, off, along float64) float64 {
	k := roads.Kerb{Stretch: o.si, Left: off > 0, Junction: -1, Corner: -1}
	if li := b.net.Land(k); li >= 0 && b.lands[li].islet {
		return float64(o.rows.half)
	}
	if f, narrow := b.facingAt(k, along+o.from); narrow && !f.Walk {
		return float64(o.rows.half)
	}
	return o.paved(off)
}

// vergeOf is a road's verge point standing in the verge of another road that has the say
// there, made that verge's: it gives way to it no more, holding its own kerb still
func (b *builder) vergeOf(c cand, at xy) cand {
	r := b.roads[c.thing]
	var to *road
	var off, along float64
	b.others(at, r.si, 30, func(o *road, of, al float64) {
		if to != nil || slices.Contains(r.joined[:], o.si) || al < -0.3 ||
			al > o.path.total+0.3 || !b.before(o, r) {
			return
		}
		if d := math.Abs(of); d >= b.pavedAt(o, of, al)+0.6 && d < o.bank(of)+0.6 {
			to, off, along = o, of, al
		}
	})
	if to == nil {
		return c
	}
	k := roads.Kerb{Stretch: to.si, Left: off > 0, Junction: -1, Corner: -1}
	if _, narrow := b.facingAt(k, along+to.from); narrow {
		return c
	}
	strip, far := -1, 0.0
	for i, st := range to.s.Across.Strips {
		if o := float64(st.Offset) * math.Copysign(1, off); kindOf(st.Kind) == Verge && o > far {
			strip, far = i, o
		}
	}
	// between its stations standing far apart, or nearer its line than its verge's own row, it
	// would take a place of its lanes
	if strip < 0 || to.spacing[to.pieceAt(along)] > spacingNear {
		return c
	}
	for _, o := range to.rows.strips[strip] {
		if math.Abs(off) < math.Abs(float64(o)) {
			return c
		}
	}
	c.thing, c.along, c.side = to.si, along, math.Copysign(1, off)
	c.cell = Cell{Kind: Verge, Stretch: to.si, Strip: strip, Junction: -1,
		Piece: to.pieceAt(along)}
	if li := b.net.Land(k); li >= 0 && b.lands[li].yard {
		c.cell = b.numberOf(Verge, li, 0)
	}
	return c
}

// point is a point of the board's at a place, of a kind, so far over the ground: a pavement's
// or a footway's less by a crossing
func (b *builder) point(at xy, k Kind, lift float32) plane.Point {
	if dropsKerb(k) && lift > 0 {
		own := float64(b.ground(at))
		lift = float32(b.lowered(at, own, float64(lift)) - own)
	}
	return plane.Point{At: at.placed(), Height: lift, Keep: b.cfg.Keep, Step: stepOf(k)}
}
