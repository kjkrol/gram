package site

import (
	"github.com/kjkrol/mosaic/plane"
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// The rules of the squares, from the mosaic's proof, lengths in metres.
const (
	// a car park's point stands no nearer a road's land, a junction's ground or a footway than
	// parkClear; a corner's land lies within parkReach of its junction's box
	parkClear = 0.3
	parkReach = 8.0
	// a square's points along its outline, how far either side of it they stand, its points
	// within and how near its outline they come at the most
	sqApart  = 1.5
	sqHalf   = 0.6
	sqFill   = 3.5
	sqInside = 2.6
	// a square smaller than this, square metres, or whose innermost place lies nearer its
	// outline than sqThin, is no cell: its rows would stand nearer each other than rows may
	sqLeast = 5.0
	sqThin  = sqHalf + rowsApart/2
	// how far past a square's outline a road's carriageway holds the land between
	sqReach = 4.5
)

// sqCorner is the cosine of the turn past which a square's outline has a pair of its own
var sqCorner = math.Cos(30 * math.Pi / 180)

// square is a square of the network as the board lays it, or a car park where park: its
// outline, the area on its left, its box, and the way its length runs, along which it is cut as a
// strip is; its thing among the points waiting
type square struct {
	q      int
	poly   []xy
	lo, hi xy
	inmost xy
	u      xy
	a, b   float64
	parts  int
	park   bool
	thing  int
}

// planSquares notes the network's squares and car parks large enough to be cells, the car
// parks' things past the footways'
func (b *builder) planSquares() {
	b.squares = b.areasOf(b.net.Squares, false)
	b.parks = b.areasOf(b.net.Parks, true)
}

func (b *builder) areasOf(areas []roads.Square, park bool) []*square {
	out := make([]*square, len(areas))
	for q, s := range areas {
		poly := xys(s.Outline)
		if s.Deep < sqThin || area(poly) < sqLeast || b.away(box(poly, 0)) {
			continue
		}
		sq := &square{q: q, poly: poly, inmost: xyOf(s.Inmost), park: park,
			thing: -1 - len(b.net.Junctions) - q}
		if park {
			sq.thing = -1 - len(b.net.Junctions) - len(b.net.Squares) - len(b.net.Footways) - q
		}
		sq.lo, sq.hi = box(poly, 0)
		// its length's way: the way its outline's points spread the most
		var c xy
		for _, p := range poly {
			c = c.add(p)
		}
		c = c.mul(1 / float64(len(poly)))
		var sxx, sxy, syy float64
		for _, p := range poly {
			d := p.sub(c)
			sxx, sxy, syy = sxx+d.x*d.x, sxy+d.x*d.y, syy+d.y*d.y
		}
		ang := 0.5 * math.Atan2(2*sxy, sxx-syy)
		sq.u = xy{math.Cos(ang), math.Sin(ang)}
		sq.a, sq.b = math.Inf(1), math.Inf(-1)
		for _, p := range poly {
			sq.a, sq.b = math.Min(sq.a, p.dot(sq.u)), math.Max(sq.b, p.dot(sq.u))
		}
		sq.parts = max(1, int(math.Ceil((sq.b-sq.a)/longest)))
		out[q] = sq
	}
	return out
}

func (sq *square) partOf(p xy) int {
	if sq.parts < 2 {
		return 0
	}
	return max(0, min(sq.parts-1, int((p.dot(sq.u)-sq.a)/(sq.b-sq.a)*float64(sq.parts))))
}

func (sq *square) holds(p xy) bool {
	return p.x >= sq.lo.x && p.y >= sq.lo.y && p.x <= sq.hi.x && p.y <= sq.hi.y &&
		inside(sq.poly, p)
}

// squareCell is the cell of a square a place lies in, none where the square is no cell
func (b *builder) squareCell(q int, at xy) (Cell, bool) {
	sq := b.squares[q]
	if sq == nil {
		return Cell{}, false
	}
	return b.areaCell(sq, at), true
}

// areaCell is the cell of a square or a car park a place lies in
func (b *builder) areaCell(sq *square, at xy) Cell {
	if sq.park {
		return b.numberOf(CarPark, sq.q, sq.partOf(at))
	}
	return b.numberOf(Square, sq.q, sq.partOf(at))
}

// parkAt is the car park a place lies in, nil for none
func (b *builder) parkAt(p xy) *square {
	for _, pk := range b.parks {
		if pk != nil && pk.holds(p) {
			return pk
		}
	}
	return nil
}

// parkGives says why a car park's point gives way, empty where it does not: on a square, a
// junction's ground, a road's land, its carriageway, pavement and verge, a corner's, or a
// footway's way and verge
func (b *builder) parkGives(at xy) string {
	if b.squareAt(at) != nil {
		return "car park: inside a square"
	}
	for _, j := range b.juncsWithin(at, parkReach) {
		if j.in(at, -parkClear) {
			return "car park: on a junction's ground"
		}
		for c, cn := range j.j.Corners {
			l := lineOf(xys(cn.Path))
			if len(l.pts) < 2 || inside(j.outline, at) {
				continue
			}
			e, sideOn := b.net.Owner(j.ji, c)
			_, off := l.foot(at)
			edge := float64(b.net.Stretches[e.Stretch].Across.Beyond(sideOn))
			if math.Abs(off) < edge+parkClear {
				return "car park: on a corner's land"
			}
		}
	}
	why := ""
	b.others(at, -1, 30, func(o *road, off, along float64) {
		if why == "" && along >= -parkClear && along <= o.path.total+parkClear &&
			math.Abs(off) < o.edge(off)+parkClear {
			why = "car park: on a road's land"
		}
	})
	if why == "" {
		b.footsNear(at, -1, 8, func(f *foot, off, along float64) {
			if why == "" && along > 0 && along < f.path.total &&
				math.Abs(off) < float64(f.rows.half)+float64(f.f.Across.Beyond(1))+parkClear {
				why = "car park: on a footway"
			}
		})
	}
	return why
}

// edge is how far from a road's line its land reaches on a side, the left where positive: the
// verge's far edge
func (r *road) edge(side float64) float64 {
	return float64(r.rows.half) + float64(r.s.Across.Beyond(float32(math.Copysign(1, side))))
}

// squareAt is the square a place lies in, nil for none
func (b *builder) squareAt(p xy) *square {
	for _, sq := range b.squares {
		if sq != nil && sq.holds(p) {
			return sq
		}
	}
	return nil
}

// inSquare reports whether a place lies in a square deeper than a distance
func (b *builder) inSquare(p xy, deeper float64) bool {
	sq := b.squareAt(p)
	return sq != nil && edgeDist(sq.poly, p) > deeper
}

// onRoad reports whether a place lies on a carriageway or a junction's ground, or within
// slack of one
func (b *builder) onRoad(p xy, slack float64) bool {
	hit := false
	b.others(p, -1, 30, func(o *road, off, along float64) {
		hit = hit || along >= -0.3 && along <= o.path.total+0.3 &&
			math.Abs(off) < float64(o.rows.half)+slack
	})
	if hit {
		return true
	}
	for _, j := range b.juncs {
		if j == nil || p.x < j.lo.x-slack || p.y < j.lo.y-slack || p.x > j.hi.x+slack ||
			p.y > j.hi.y+slack {
			continue
		}
		if inside(j.outline, p) || edgeDist(j.outline, p) < slack {
			return true
		}
	}
	return false
}

// roadAlong is how far from a place a road's ground lies the way given, up to a distance
func (b *builder) roadAlong(k, way xy, upto float64) float64 {
	for d := 0.3; d <= upto; d += 0.3 {
		if b.onRoad(k.add(way.mul(d)), 0) {
			return d
		}
	}
	return math.Inf(1)
}

// kerbsLand is the cell of the land a road keeps beyond its kerb that a place the way given
// lies before: the narrow land's there, or the road's verge
func (b *builder) kerbsLand(k, way xy) (Cell, bool) {
	d := b.roadAlong(k, way, sqReach)
	if math.IsInf(d, 1) {
		return Cell{}, false
	}
	var best *road
	var at, off float64
	hit := k.add(way.mul(d))
	b.others(hit, -1, 30, func(o *road, f, along float64) {
		if best == nil && along >= -0.3 && along <= o.path.total+0.3 &&
			math.Abs(f) < float64(o.rows.half)+0.05 {
			best, at = o, along
		}
	})
	if best == nil {
		return b.cornersLand(k, hit)
	}
	_, off = best.path.foot(k)
	sign := math.Copysign(1, off)
	kerb := roads.Kerb{Stretch: best.si, Left: sign > 0, Junction: -1, Corner: -1}
	_, dir := best.path.frame(at)
	bs := b.beyondAt(kerb, at+best.from, k, dir.left().mul(sign))
	if bs.narrow {
		return bs.land, true
	}
	if bs.yard != nil {
		return *bs.yard, true
	}
	for i, st := range best.s.Across.Strips {
		if st.Kind == roads.Verge && float64(st.Offset)*sign > 0 {
			return Cell{Kind: Verge, Stretch: best.si, Strip: i, Junction: -1,
				Piece: best.pieceAt(at)}, true
		}
	}
	return Cell{}, false
}

// cornersLand is the cell of the land beyond the corner of the junction a place lies in that
// lies nearest another place: the narrow land's there, or the verge round the corner
func (b *builder) cornersLand(k, hit xy) (Cell, bool) {
	for _, j := range b.juncs {
		if j == nil || j.stopgap || !j.in(hit, -0.05) {
			continue
		}
		best, ci, along := math.Inf(1), -1, 0.0
		for c, cn := range j.j.Corners {
			l := lineOf(xys(cn.Path))
			if len(l.pts) < 2 {
				continue
			}
			s, off := l.foot(k)
			if math.Abs(off) < best {
				best, ci, along = math.Abs(off), c, s
			}
		}
		if ci < 0 {
			return Cell{}, false
		}
		kerb := roads.Kerb{Stretch: -1, Junction: j.ji, Corner: ci}
		if bs := b.beyondAt(kerb, along, k, xy{}); bs.narrow {
			return bs.land, true
		} else if bs.yard != nil {
			return *bs.yard, true
		}
		e, sideOn := b.net.Owner(j.ji, ci)
		owner := b.roads[e.Stretch]
		if owner == nil {
			return Cell{}, false
		}
		piece := 0
		if !e.First {
			piece = owner.pieces() - 1
		}
		for i, st := range owner.s.Across.Strips {
			if st.Kind == roads.Verge && st.Offset*sideOn > 0 {
				return Cell{Kind: Verge, Stretch: owner.si, Strip: i, Junction: -1, Piece: piece},
					true
			}
		}
		return Cell{}, false
	}
	return Cell{}, false
}

// across is how far across a square its outline lies again from a place on it, the way in
func (sq *square) across(k, in xy) float64 {
	best := math.Inf(1)
	for i := range sq.poly {
		a, c := sq.poly[i], sq.poly[(i+1)%len(sq.poly)]
		e := c.sub(a)
		den := in.cross(e)
		if math.Abs(den) < 1e-9 {
			continue
		}
		w := a.sub(k)
		t, u := w.cross(e)/den, w.cross(in)/den
		if t > 0.02 && u >= 0 && u <= 1 && t < best {
			best = t
		}
	}
	return best
}

// laySquares lays every square and car park: a pair of rows either side of its outline, the
// inner its own, the outer another's where one lies there, none where a road's kerb holds the
// land beyond, else its closing row; a pair on the bisector where the outline turns sharply; its
// inside filled; its innermost place; and its ground masked. A car park lies past every road's
// land and every footway, whose rows hold its edge there.
// closeRow closes a closing row standing h past a line at k, out its way out, in the picture:
// a point of the bank as far past it as a road's verge's, else the row's cell would reach on
// to the ground's own points; of the thing, the square or the car park the row is
func (b *builder) closeRow(k, out xy, h float64, of cand) {
	at := k.add(out.mul(h + math.Max(2*h, bankLeast)))
	p := b.point(at, Bank, 0)
	p.Height += b.ground(at)
	p.Drawn = true
	b.add(cand{p: p, kind: Bank, thing: of.thing, apart: 0.5, turn: turnBank, test: Bank,
		square: of.square, park: of.park})
}

func (b *builder) laySquares() {
	for _, sq := range slices.Concat(b.squares, b.parks) {
		if sq == nil {
			continue
		}
		turn, of := turnSquare, sq.q+1
		if sq.park {
			turn, of = turnPark, 0
		}
		// a square's closing row is a verge round it, a car park's its own: a cell the fewer
		closing := func(at xy) Cell {
			if sq.park {
				return b.areaCell(sq, at)
			}
			return b.numberOf(Verge, -1-sq.q, 0)
		}
		round := lineOf(append(slices.Clone(sq.poly), sq.poly[0]))
		put := func(at xy, cell Cell, apart float64) {
			p := b.point(at, cell.Kind, 0)
			p.Height += b.ground(at)
			c := cand{p: p, kind: cell.Kind, cell: cell, thing: sq.thing, apart: apart,
				turn: turn, test: cell.Kind, square: of}
			if !sq.park && cell == b.numberOf(Verge, -1-sq.q, 0) {
				c.laid = b.outlined(round, at)
			}
			if sq.park {
				c.park = sq.q + 1
			}
			b.add(c)
		}
		// off is whether a place is no square's or car park's of the board: a square's lies on
		// no carriageway, a car park's on no road's land
		off := func(p xy, slack float64) bool {
			if sq.park {
				return b.parkGives(p) != ""
			}
			return b.onRoad(p, slack)
		}
		// a pair across the outline at a place, the way in given
		pair := func(k, in xy, h float64, both bool) {
			if off(k, roads.LandLeast) {
				return
			}
			outer := k.sub(in.mul(h))
			o := b.squareAt(outer)
			if o == nil && sq.park {
				o = b.parkAt(outer)
			}
			switch {
			case o == sq:
				return
			case o != nil:
				put(outer, b.areaCell(o, outer), 0.5)
			case b.roadAlong(k, in.mul(-1), sqReach) <= sqReach:
				if c, ok := b.kerbsLand(k, in.mul(-1)); ok {
					put(outer, c, 0.5)
				}
			default:
				put(outer, closing(k), 0.5)
				row := cand{thing: sq.thing, square: of}
				if sq.park {
					row = cand{thing: sq.thing, park: sq.q + 1}
				}
				b.closeRow(k, in.mul(-1), h, row)
			}
			if inner := k.add(in.mul(h)); both && sq.holds(inner) {
				put(inner, b.areaCell(sq, inner), 0.5)
			}
		}
		n := len(sq.poly)
		inward := func(i int) xy {
			return sq.poly[(i+1)%n].sub(sq.poly[i]).unit().left()
		}
		// where the outline turns sharply a pair stands on the bisector, and the edges' own
		// keep out of its shadow
		shadow := make([]float64, n)
		for i := range sq.poly {
			n0, n1 := inward((i+n-1)%n), inward(i)
			if n0.dot(n1) > sqCorner {
				continue
			}
			m := n0.add(n1)
			if m.len() < 0.1 {
				continue
			}
			half := m.len() / 2
			pair(sq.poly[i], m.unit(), math.Min(sqHalf/half, 2*sqHalf), true)
			shadow[i] = math.Min(sqHalf*math.Sqrt(1-half*half)/half, 2*sqHalf)
		}
		for i := range sq.poly {
			a, c := sq.poly[i], sq.poly[(i+1)%n]
			length := c.sub(a).len()
			if length < 0.05 {
				continue
			}
			in := inward(i)
			steps := max(1, int(math.Round(length/sqApart)))
			for q := range steps {
				t := (float64(q) + 0.5) / float64(steps)
				if t*length < shadow[i] || (1-t)*length < shadow[(i+1)%n] {
					continue
				}
				k := a.add(c.sub(a).mul(t))
				w := math.Min(sq.across(k, in), b.roadAlong(k, in, 2*sqHalf+rowsApart))
				switch {
				case w < roads.LandLeast:
					// too thin for its rows: its ground is its neighbours'
					pair(k, in, sqHalf, false)
				case w < 2*sqHalf+rowsApart:
					pair(k, in, (w-rowsApart)/2, true)
				default:
					pair(k, in, sqHalf, true)
				}
			}
		}
		// on a grid from the square's own corner: from the world's it fell elsewhere where the
		// map lies elsewhere
		for x := sq.lo.x; x <= sq.hi.x; x += sqFill {
			for y := sq.lo.y; y <= sq.hi.y; y += sqFill {
				p := xy{x + 0.41, y + 0.57}
				if !sq.holds(p) || edgeDist(sq.poly, p) < sqInside || off(p, sqInside) {
					continue
				}
				put(p, b.areaCell(sq, p), 2.0)
			}
		}
		if !off(sq.inmost, 0.5) {
			put(sq.inmost, b.areaCell(sq, sq.inmost), 1.0)
		}
		b.board.Masks = append(b.board.Masks, vecs(sq.poly))
	}
}

// how far either side of a square's outline its pairs told plainly stand, metres
const plainPair = 3.0

// plainSquares tells the squares and the car parks laid plainly: pairs across each one's
// outline, its own within and the land's bank past it, and its inside filled sparsely; and
// lets go of the banks told plainly that stand within one
func (b *builder) plainSquares() {
	var told []*square
	for _, sq := range slices.Concat(b.squares, b.parks) {
		if sq != nil && b.areaLaid[sq] {
			told = append(told, sq)
		}
	}
	if len(told) == 0 {
		return
	}
	within := func(p xy) *square {
		for _, sq := range told {
			if sq.holds(p) {
				return sq
			}
		}
		return nil
	}
	kept := b.board.Plain[:0]
	for _, p := range b.board.Plain {
		if p.Kind != Bank || within(xyOf(p.At)) == nil {
			kept = append(kept, p)
		}
	}
	b.board.Plain = kept
	widest := 0.0
	for _, rb := range b.ribbons {
		widest = math.Max(widest, rb.edge)
	}
	put := func(at xy, k Kind) {
		b.board.Plain = append(b.board.Plain, Point{Kind: k, Point: plane.Point{At: at.placed(),
			Height: b.far(at), From: b.cfg.Plain, Keep: float32(math.Inf(1)), Drawn: true}})
	}
	for _, sq := range told {
		kind := Square
		off := func(p xy) bool { return b.onRoad(p, plainPair) }
		if sq.park {
			kind = CarPark
			off = func(p xy) bool { return b.parkGives(p) != "" }
		}
		n := len(sq.poly)
		for i := range sq.poly {
			a, c := sq.poly[i], sq.poly[(i+1)%n]
			length := c.sub(a).len()
			if length < 0.05 {
				continue
			}
			in := c.sub(a).unit().left()
			steps := max(1, int(math.Round(length/(plainApart/2))))
			for q := range steps {
				k := a.add(c.sub(a).mul((float64(q) + 0.5) / float64(steps)))
				inner, outer := k.add(in.mul(plainPair)), k.sub(in.mul(plainPair))
				if !sq.holds(inner) || off(inner) || !b.inArea(inner) {
					continue
				}
				put(inner, kind)
				if within(outer) == nil && !b.onRows(outer, -1, widest) && b.inArea(outer) {
					put(outer, Bank)
				}
			}
		}
		for x := sq.lo.x; x <= sq.hi.x; x += plainFill {
			for y := sq.lo.y; y <= sq.hi.y; y += plainFill {
				p := xy{x + 0.41, y + 0.57}
				if sq.holds(p) && edgeDist(sq.poly, p) >= plainPair+1.5 && !off(p) &&
					b.inArea(p) {
					put(p, kind)
				}
			}
		}
	}
}
