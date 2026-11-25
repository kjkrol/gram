package site

import (
	"math"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// The rules of the squares, from the mosaic's proof, lengths in metres.
const (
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

// square is a square of the network as the board lays it: its outline, the square on its
// left, its box, and the way its length runs, along which it is cut as a strip is
type square struct {
	q      int
	poly   []xy
	lo, hi xy
	inmost xy
	u      xy
	a, b   float64
	parts  int
}

// planSquares notes the network's squares large enough to be cells
func (b *builder) planSquares() {
	b.squares = make([]*square, len(b.net.Squares))
	for q, s := range b.net.Squares {
		poly := xys(s.Outline)
		if s.Deep < sqThin || area(poly) < sqLeast || b.away(box(poly, 0)) {
			continue
		}
		sq := &square{q: q, poly: poly, inmost: xyOf(s.Inmost)}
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
		b.squares[q] = sq
	}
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
	return b.numberOf(Square, q, sq.partOf(at)), true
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

// laySquares lays every square: a pair of rows either side of its outline, the inner the
// square's, the outer another square's where one lies there, none where a road's kerb holds
// the land beyond, else its closing row; a pair on the bisector where the outline turns
// sharply; its inside filled; its innermost place; and its ground masked
func (b *builder) laySquares() {
	for _, sq := range b.squares {
		if sq == nil {
			continue
		}
		thing := -1 - len(b.net.Junctions) - sq.q
		put := func(at xy, cell Cell, apart float64) {
			p := b.point(at, cell.Kind, 0)
			p.Height += b.ground(at)
			b.add(cand{p: p, kind: cell.Kind, cell: cell, thing: thing, apart: apart,
				turn: turnSquare, test: cell.Kind, square: sq.q + 1})
		}
		// a pair across the outline at a place, the way in given
		pair := func(k, in xy, h float64, both bool) {
			if b.onRoad(k, roads.LandLeast) {
				return
			}
			outer := k.sub(in.mul(h))
			switch o := b.squareAt(outer); {
			case o == sq:
				return
			case o != nil:
				c, _ := b.squareCell(o.q, outer)
				put(outer, c, 0.5)
			case b.roadAlong(k, in.mul(-1), sqReach) <= sqReach:
				if c, ok := b.kerbsLand(k, in.mul(-1)); ok {
					put(outer, c, 0.5)
				}
			default:
				put(outer, b.numberOf(Verge, -1-sq.q, 0), 0.5)
			}
			if inner := k.add(in.mul(h)); both && sq.holds(inner) {
				c, _ := b.squareCell(sq.q, inner)
				put(inner, c, 0.5)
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
				if !sq.holds(p) || edgeDist(sq.poly, p) < sqInside || b.onRoad(p, sqInside) {
					continue
				}
				c, _ := b.squareCell(sq.q, p)
				put(p, c, 2.0)
			}
		}
		if !b.onRoad(sq.inmost, 0.5) {
			c, _ := b.squareCell(sq.q, sq.inmost)
			put(sq.inmost, c, 1.0)
		}
		b.board.Masks = append(b.board.Masks, vecs(sq.poly))
	}
}
