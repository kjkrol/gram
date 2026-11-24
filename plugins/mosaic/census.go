package mosaic

import (
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// Census is a board counted on the ground's own diagram, every part of it laid in full: what
// a map maker holds a board to before keeping it.
type Census struct {
	// Kinds counts the board's cells by their kind, Bare those of them with no point of the
	// game's, the view's alone: no cell of the game's stands for them.
	Kinds [site.Kinds]int
	Bare  int
	// Unlaid counts the junctions of the ground the board lays no shape of, Rings the
	// roundabouts of the ground and Open those whose sectors close round no island.
	Unlaid int
	Rings  int
	Open   int
	// Strays counts the junctions of the ground whose cells stray farther than StrayMost from
	// their outline, Stray is the farthest any does: a place within it not theirs, or past it
	// theirs.
	Strays int
	Stray  float32
	// Pieces counts the cells in more than one piece, Over32 those with more than 32
	// neighbours; Most is the most neighbours a cell has; Split the middles cut in two for it.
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
	// Pointed those meeting it along less than half their width.
	Ends    int
	Short   int
	Pointed int
	// Unwalked is how far the map's pavement lines on the ground run with no walkable cell of
	// the board, a pavement, a footway, a square or a pedestrian street, within reach, metres;
	// Mouths how much of it lies on a junction's ground, across a road's mouth.
	Unwalked float32
	Mouths   float32
}

// CensusOf lays the ground of a map in full over width by height and counts its board, the
// network n saying what the board's cells are of: its stretches, junctions and roundabouts.
func CensusOf(m Map, n *roads.Network, width, height float32) (Census, error) {
	var c Census
	g := newGround(m, width, height, Config{}.filled())
	whole(g, full)
	for g.plane.Pending() {
		g.plane.Update(math.MaxInt)
	}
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
	for _, cell := range b.Cells {
		c.Kinds[cell.Kind]++
		if cell.Kind == site.Middle && cell.Piece > 0 {
			c.Split++
		}
	}
	ids, err := cellIDs(g, b)
	if err != nil {
		return c, err
	}
	c.Bare = len(b.Cells) - len(ids)
	var rings [][]geom.Vec
	var buf []uid.UID64
	for _, id := range ids {
		rings = g.plane.Rings(id, rings[:0])
		pieces := 0
		for _, r := range rings {
			if area2(r) > 0 {
				pieces++
			}
		}
		if pieces != 1 {
			c.Pieces++
		}
		buf = g.plane.Neighbours(id, buf[:0])
		c.Most = max(c.Most, len(buf))
		if len(buf) > 32 {
			c.Over32++
		}
	}
	laid := map[int]bool{}
	for _, cell := range b.Cells {
		if cell.Kind == site.Middle || cell.Kind == site.Sector {
			laid[cell.Junction] = true
		}
	}
	for ji, j := range n.Junctions {
		if j.Level != 0 {
			continue
		}
		if j.Refused != "" || len(j.Outline) < 3 || !laid[ji] {
			c.Unlaid++
		}
		if j.Ring != nil {
			c.Rings++
			if !closes(g, b, ids, ji, j) {
				c.Open++
			}
		}
	}
	for ji, j := range n.Junctions {
		if j.Level != 0 || j.Refused != "" || len(j.Outline) < 3 || !laid[ji] {
			continue
		}
		d := stray(g, b, ids, ji, j, width, height)
		if d > StrayMost {
			c.Strays++
		}
		c.Stray = max(c.Stray, d)
	}
	c.Places, c.Astray = lanesAstray(g, b, ids, n)
	c.Edges, c.Off = squaresOff(g, b, ids, n, width, height)
	c.Ends, c.Short, c.Pointed = footEnds(g, b, ids, n)
	c.Unwalked, c.Mouths = unwalked(g, b, ids, n, width, height)
	return c, nil
}

// the share of its width along which a footway's end meets what it meets, at the least, and
// how far back from its end its own cell is sought
const (
	metAlong = 0.5
	endBack  = 1.5
)

// footEnds counts the footways' ends that meet something, and of them those where what they
// meet lies past their own cell nowhere across their width, and along less than metAlong of it
func footEnds(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, n *roads.Network,
) (ends, short, pointed int) {
	kinds := kindsOf(b, ids)
	for _, f := range n.Footways {
		for e, end := range f.Ends {
			if end.Meets == roads.Loose || end.Meets == roads.OnEdge || len(f.Path) < 2 {
				continue
			}
			ends++
			switch met := endMet(g, kinds, f, e, end.Meets); {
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
				k == site.Sector || k == site.Pavement
		case roads.OnFootway:
			return k == site.Footway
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
		if !ok || kinds[own] != site.Footway {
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

// unwalked is how far the map's pavement lines run with no walkable cell within reach of
// them, and how much of that on a junction's ground: every half a metre along each, a metre or
// more inside the level, the cells across it at up to a metre and a half either side
func unwalked(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, n *roads.Network, w, h float32,
) (lost, mouths float32) {
	// a line another pavement stands for is walked by it as far off as the rules let it stand
	const step, reach, stood = float32(0.5), float32(1.5), float32(3)
	kinds := kindsOf(b, ids)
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
	standsFor := func(p geom.Vec) bool {
		for _, sg := range stoodAt[key(p)] {
			if segDist(p, sg.a, sg.c) < 0.3 {
				return true
			}
		}
		return false
	}
	walkable := func(p geom.Vec) bool {
		id, ok := g.plane.CellAt(p)
		if !ok {
			return false
		}
		switch kinds[id] {
		case site.Pavement, site.Footway, site.Square, site.Pedestrian:
			return true
		}
		return false
	}
	for _, line := range n.Walked.Lines {
		for k := 1; k < len(line); k++ {
			a, c := line[k-1], line[k]
			d := c.Sub(a)
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if l < 1e-3 {
				continue
			}
			across := geom.NewVec(-d.Y/l, d.X/l)
			for x := step / 2; x < l; x += step {
				p := geom.NewVec(a.X+d.X*x/l, a.Y+d.Y*x/l)
				if p.X < 1 || p.Y < 1 || p.X > w-1 || p.Y > h-1 {
					continue
				}
				found, far := false, reach
				if standsFor(p) {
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
					for _, j := range n.Junctions {
						if j.Level == 0 && len(j.Outline) >= 3 && inside(j.Outline, p) {
							mouths += step
							break
						}
					}
				}
			}
		}
	}
	return lost, mouths
}

// StrayMost is the farthest a junction's cells may stray from its outline, metres.
const StrayMost = 2

// stray is how far a junction's cells stray from its outline at the most: of the places every
// half a metre over it and round it, within the level a metre from its edge, one inside the
// outline in a cell neither the junction's nor, within an island, the island's, or one outside
// it in the junction's
func stray(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, ji int, j roads.Junction,
	w, h float32,
) float32 {
	const step, round = 0.5, 6
	mine := map[uid.UID64]bool{}
	islands := map[uid.UID64]int{}
	for k, c := range b.Cells {
		if c.Junction != ji {
			continue
		}
		switch c.Kind {
		case site.Middle, site.Sector:
			mine[ids[plane.Group(k+1)]] = true
		case site.Island:
			islands[ids[plane.Group(k+1)]] = c.Piece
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
			for k, is := range j.Islands {
				if in && inside(is, p) {
					within = k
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
// metre, and asks the plane where across the line the square's cell ends: how many places,
// and how many with the edge farther than half a metre off
func squaresOff(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, n *roads.Network, w, h float32,
) (places, off int) {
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
	roadsNear := carriageways(n)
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
				k := geom.NewVec(a.X+dir.X*x, a.Y+dir.Y*x)
				// the level's edge cuts a square there, the map's line is not its edge
				if k.X < 1 || k.Y < 1 || k.X > w-1 || k.Y > h-1 {
					continue
				}
				if roadsNear(k, roads.LandLeast) || squareAt(across(k, -0.6), q) {
					continue
				}
				mine := at(across(k, 1.2))
				if mine == 0 || b.Cells[mine-1].Kind != site.Square {
					continue
				}
				places++
				stray := float32(1.2)
				if at(across(k, 0.05)) == mine && at(across(k, -0.05)) != mine {
					stray = 0.05
				} else {
					for y := float32(1.15); y >= -1.2; y -= 0.05 {
						if at(across(k, y)) != mine {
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

// cellIDs is the cell of the game's on the plane of every group with a point of the game's
func cellIDs(g *ground, b *site.Board) (map[plane.Group]uid.UID64, error) {
	ids := map[plane.Group]uid.UID64{}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		if _, ok := ids[p.Group]; ok {
			continue
		}
		id, ok := g.plane.CellAt(p.At)
		if !ok {
			return nil, fmt.Errorf("mosaic: no cell where a point of %+v stands",
				b.Cells[p.Group-1])
		}
		ids[p.Group] = id
	}
	return ids, nil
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
// island's, all round, or its one sector its island's
func closes(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, ji int, j roads.Junction,
) bool {
	sectors := map[int]uid.UID64{}
	var island uid.UID64
	for k, c := range b.Cells {
		switch {
		case c.Junction != ji:
		case c.Kind == site.Sector:
			sectors[c.Piece] = ids[plane.Group(k+1)]
		case c.Kind == site.Island && len(j.Islands[c.Piece]) == len(j.Ring.Island):
			island = ids[plane.Group(k+1)]
		}
	}
	// a ring with no cuts, of one arm, is one sector all round
	if len(sectors) != max(1, len(j.Ring.Cuts)) || island == 0 {
		return false
	}
	var buf []uid.UID64
	for k := range len(sectors) {
		buf = g.plane.Neighbours(sectors[k], buf[:0])
		next, round := len(sectors) == 1, false
		for _, id := range buf {
			next = next || id == sectors[(k+1)%len(sectors)]
			round = round || id == island
		}
		if !next || !round {
			return false
		}
	}
	return true
}

// lanesAstray samples every lane's own line every half a metre where its points stand: how
// many places, and how many lie in a cell of another
func lanesAstray(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, n *roads.Network,
) (places, astray int) {
	type strip struct{ stretch, strip int }
	mine := map[strip]map[uid.UID64]bool{}
	reach := map[strip][2]float32{}
	for gr, c := range b.Cells {
		if c.Kind != site.Lane && c.Kind != site.Track {
			continue
		}
		k := strip{c.Stretch, c.Strip}
		if mine[k] == nil {
			mine[k] = map[uid.UID64]bool{}
			reach[k] = [2]float32{float32(math.Inf(1)), float32(math.Inf(-1))}
		}
		mine[k][ids[plane.Group(gr+1)]] = true
	}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn || p.Kind != site.Lane && p.Kind != site.Track {
			continue
		}
		c := b.Cells[p.Group-1]
		k := strip{c.Stretch, c.Strip}
		s := along(n.Stretches[c.Stretch].Laid(), p.At)
		reach[k] = [2]float32{min(reach[k][0], s), max(reach[k][1], s)}
	}
	for k, cells := range mine {
		path := n.Stretches[k.stretch].Laid()
		off := n.Stretches[k.stretch].Across.Strips[k.strip].Offset
		for s := reach[k][0]; s <= reach[k][1]; s += 0.5 {
			at, ok := beside(path, s, off)
			if !ok {
				continue
			}
			places++
			if id, _ := g.plane.CellAt(at); !cells[id] {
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
