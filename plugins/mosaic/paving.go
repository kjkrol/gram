package mosaic

import (
	"math"
	"runtime"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
)

// Paving is how the open ground of a level's built-up blocks is paved, a block the ground its
// roads' kerbs close round, where covers are told (Baking.Cover): all of a block its buildings
// cover at least Whole of, and of one they cover at least Fronts of a skirt round each building
// and the ground between its walls and a road's edge within Reach of them; the ground under a
// building is paved wherever, and round a square and a car park as before a building, as far
// as a wall too; and what lies between a road's edge and another's, a square's or a wall
// nearer than 5 m, its verges with it. The zero value paves none.
type Paving struct {
	// Whole and Fronts are shares of a block's ground, 0 to 1; zero, never.
	Whole, Fronts float32
	// Reach is how far from a building's wall a road's edge lies at the most for the ground
	// between them to be paved, metres; zero, 6 m.
	Reach float32
	// Cover is the cover the paved ground lies under, one of the map maker's as Baking.Cover
	// tells them.
	Cover uint8
}

// pavingSide is the side of the squares the blocks, the buildings and the roads' edges are
// found by, metres
const pavingSide = 32

// A front's paving, metres: how far from a building's wall the ground round it is paved, how
// long a stretch of a wall is led to the road's edge as one piece at the most, how far
// out of a side the edge it faces is looked for from, and how far from a road's edge another
// edge lies at the most for what lies between them to be paved.
const (
	pavingSkirt  = 2
	pavingPart   = 2
	pavingOff    = 0.05
	pavingNarrow = 5
)

// paving finds what of a level's ground is paved
type paving struct {
	p      Paving
	blocks []pavedBlock
	by     map[[2]int32][]int32
	// the roads' edges, each a segment, by the squares it crosses, and with them the
	// buildings' walls
	edges, walls map[[2]int32][][2]geom.Vec
	// the squares' and the car parks' outlines, by the squares each reaches
	plazas map[[2]int32][][]geom.Vec
	// the buildings' outlines, by the squares each reaches
	stood map[[2]int32][][]geom.Vec
	// the paved ground of the blocks paved along their fronts, convex pieces turning left, by
	// the squares each reaches
	fronts []taken
	boxes  []geom.AABB
	laid   map[[2]int32][]int32
	// the surface a stream's stone is drawn as, never paved; zero, none
	stone Kind
}

type pavedBlock struct {
	outline []geom.Vec
	box     geom.AABB
	share   float32
}

// paved is the baking told its paving, its covers the paving's where the ground is paved, and
// what finds the paved ground, nil where none is
func (b Baking) paved(m Map, n *roads.Network) (Baking, *paving) {
	p := b.Paving
	if b.Cover == nil || n == nil || p.Cover == 0 || p.Whole <= 0 && p.Fronts <= 0 {
		return b, nil
	}
	if p.Reach == 0 {
		p.Reach = 6
	}
	w := &paving{p: p, by: map[[2]int32][]int32{}, edges: map[[2]int32][][2]geom.Vec{},
		stood: map[[2]int32][][]geom.Vec{}, laid: map[[2]int32][]int32{},
		walls: map[[2]int32][][2]geom.Vec{}, plazas: map[[2]int32][][]geom.Vec{}}
	if b.Water.Stone != 0 {
		w.stone = surfaceOf(CoverCell + b.Water.Stone - 1)
	}
	for _, l := range n.Lands {
		if len(l.Outline) < 3 {
			continue
		}
		bl := pavedBlock{outline: l.Outline, box: boxOf(l.Outline)}
		id := int32(len(w.blocks))
		w.blocks = append(w.blocks, bl)
		eachSquare(bl.box, pavingSide, func(k [2]int32) { w.by[k] = append(w.by[k], id) })
		if p.Fronts > 0 {
			segments(w.edges, l.Outline, true)
		}
		segments(w.walls, l.Outline, true)
	}
	standing := m.standing()
	built := make([]float64, len(w.blocks))
	for _, f := range standing {
		o := f.Outline()
		if i, ok := w.blockAt(f.Mid); ok {
			built[i] += ringSize(o)
		}
		eachSquare(boxOf(o), pavingSide, func(k [2]int32) {
			w.stood[k] = append(w.stood[k], o)
		})
		segments(w.walls, o, true)
	}
	for i := range w.blocks {
		if a := ringSize(w.blocks[i].outline); a > 0 {
			w.blocks[i].share = float32(built[i] / a)
		}
	}
	for _, f := range standing {
		if i, ok := w.blockAt(f.Mid); ok && w.fronted(i) {
			w.front(f.Outline(), w.edges)
		}
	}
	for _, plazas := range [2][]roads.Square{n.Squares, n.Parks} {
		for _, q := range plazas {
			if len(q.Outline) < 3 {
				continue
			}
			w.front(q.Outline, w.walls)
			eachSquare(boxOf(q.Outline), pavingSide, func(k [2]int32) {
				w.plazas[k] = append(w.plazas[k], q.Outline)
			})
		}
	}
	if m.on != nil {
		w.narrow(m.on, standing, n)
	}
	cover := b.Cover
	b.Cover = func(c mapfile.Cell) uint8 {
		if w.at(c.Middle) || w.under(c.Middle) {
			return p.Cover
		}
		return cover(c)
	}
	return b, w
}

// whole reports whether a block is paved all over, fronted whether along its fronts alone
func (w *paving) whole(i int32) bool {
	return w.p.Whole > 0 && w.blocks[i].share >= w.p.Whole
}

func (w *paving) fronted(i int32) bool {
	return w.p.Fronts > 0 && w.blocks[i].share >= w.p.Fronts && !w.whole(i)
}

// front paves an outline's fronts, a building's or a square's: a skirt along each side of
// it, squared at its corners, and the ground between a stretch of a side and the edge of
// those told its two ends face within reach
func (w *paving) front(outline []geom.Vec, edges map[[2]int32][][2]geom.Vec) {
	ring := slices.Clone(outline)
	if turn(ring) < 0 {
		slices.Reverse(ring)
	}
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		along := mul(d, 1/l)
		// a ring turning left has its inside on an edge's left
		out := geom.NewVec(along.Y, -along.X)
		past, off := mul(along, pavingSkirt), mul(out, pavingSkirt)
		w.piece(a.Sub(past), b.Add(past), b.Add(past).Add(off), a.Sub(past).Add(off))
		parts := max(int(l/pavingPart+0.999), 1)
		var from, edge geom.Vec
		faced := false
		for q := range parts + 1 {
			at := a.Add(mul(d, float32(q)/float32(parts)))
			// the edge the side looks at, not one past its end or behind it, nor its own
			e, ok := nearest(edges, at.Add(mul(out, pavingOff)), w.p.Reach)
			to := e.Sub(at)
			ok = ok && to.X*out.X+to.Y*out.Y > f32.Hypot(to.X, to.Y)/2
			if ok && faced {
				w.piece(from, at, e, edge)
			}
			from, edge, faced = at, e, ok
		}
	}
}

// narrow paves what lies between a road's edge and another edge nearer than pavingNarrow
// straight out of it: the edge of either's outermost band that is no verge, a square's or a
// car park's outline, a building's wall. No strip of the ground or of a verge is left green
// between two that are paved.
func (w *paving) narrow(on *site.On, standing []mapfile.Footprint, n *roads.Network) {
	hard := map[[2]int32][][2]geom.Vec{}
	type side struct{ at, out [2]geom.Vec }
	var sides []side
	for bi := range on.Beds {
		b := &on.Beds[bi]
		last := len(b.Bands)
		lo, hi := 0, last
		for lo < last && b.Bands[lo].Kind == site.Verge {
			lo++
		}
		for hi > lo && b.Bands[hi-1].Kind == site.Verge {
			hi--
		}
		// a junction's corner of verges alone, or of nothing, has its kerb for its edge
		if lo >= hi && b.Junction < 0 {
			continue
		}
		for i := 1; i < len(b.Sections); i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			if len(a.At) <= last || len(c.At) <= last {
				continue
			}
			for e, j := range [2]int{lo, hi} {
				// a corner's last place is its kerb, the carriageway past it
				if e == 1 && b.Junction >= 0 {
					continue
				}
				s := side{[2]geom.Vec{a.At[j], c.At[j]}, [2]geom.Vec{a.Out[e], c.Out[e]}}
				segments(hard, s.at[:], false)
				sides = append(sides, s)
			}
		}
	}
	for _, f := range standing {
		segments(hard, f.Outline(), true)
	}
	for _, plazas := range [2][]roads.Square{n.Squares, n.Parks} {
		for _, q := range plazas {
			if len(q.Outline) >= 3 {
				segments(hard, q.Outline, true)
			}
		}
	}
	for _, s := range sides {
		d := s.at[1].Sub(s.at[0])
		parts := max(int(f32.Hypot(d.X, d.Y)/pavingPart+0.999), 1)
		var from, edge geom.Vec
		faced := false
		for q := range parts + 1 {
			t := float32(q) / float32(parts)
			at := s.at[0].Add(mul(d, t))
			out := s.out[0].Add(mul(s.out[1].Sub(s.out[0]), t))
			l := f32.Hypot(out.X, out.Y)
			if l == 0 {
				faced = false
				continue
			}
			e, ok := ahead(hard, at, mul(out, 1/l), pavingNarrow)
			if ok && faced {
				w.piece(from, at, e, edge)
			}
			from, edge, faced = at, e, ok
		}
	}
}

// ahead is where the way out of a place first meets a segment of the squares', past
// pavingOff of the place and within reach of it
func ahead(of map[[2]int32][][2]geom.Vec, at, out geom.Vec, reach float32) (geom.Vec, bool) {
	to := at.Add(mul(out, reach))
	least, found := reach, false
	eachSquare(boxOf([]geom.Vec{at, to}), pavingSide, func(k [2]int32) {
		for _, s := range of[k] {
			d := s[1].Sub(s[0])
			den := out.X*d.Y - out.Y*d.X
			if den == 0 {
				continue
			}
			r := s[0].Sub(at)
			t := (r.X*d.Y - r.Y*d.X) / den
			u := (r.X*out.Y - r.Y*out.X) / den
			if t > pavingOff && t <= least && u >= 0 && u <= 1 {
				least, found = t, true
			}
		}
	})
	return at.Add(mul(out, least)), found
}

// piece notes a piece of the plane as paved, its convex pieces
func (w *paving) piece(ring ...geom.Vec) {
	for _, r := range convexOf(ring) {
		order := make([]int, len(r))
		for k := range order {
			order[k] = k
		}
		id := int32(len(w.fronts))
		box := boxOf(r)
		w.fronts = append(w.fronts, taken{ring: r, order: order})
		w.boxes = append(w.boxes, box)
		eachSquare(box, pavingSide, func(k [2]int32) { w.laid[k] = append(w.laid[k], id) })
	}
}

// at reports whether the ground at a place is paved
func (w *paving) at(at geom.Vec) bool {
	if i, ok := w.blockAt(at); ok && w.whole(i) {
		return true
	}
	for _, i := range w.laid[squareBy(at, pavingSide)] {
		if inConvex(w.fronts[i].ring, at) {
			return true
		}
	}
	for _, o := range w.plazas[squareBy(at, pavingSide)] {
		if inRing(o, at) {
			return true
		}
	}
	return false
}

// under reports whether a place lies under a building
func (w *paving) under(at geom.Vec) bool {
	for _, o := range w.stood[squareBy(at, pavingSide)] {
		if inRing(o, at) {
			return true
		}
	}
	return false
}

// over is a surface with its ground and its roads' banks drawn as they lie: paved all over in
// a block paved whole and under a building, within a front's pieces where fronts, each cut
// along the piece's edges, and as the ground's own elsewhere, whatever cell told them paved.
// A step's face, a stream's stone and what the roads lay beside their banks stay as they are.
func (w *paving) over(s lib.Mesh, kinds []Kind, fronts bool) (lib.Mesh, []Kind) {
	yard := Kinds + Kind(w.p.Cover-1)
	normals, colours := len(s.Normals) == len(s.Positions), len(s.Colors) == len(s.Positions)
	runs := max(1, min(runtime.GOMAXPROCS(0), s.Triangles()/cutRun))
	cut := make([]lib.Mesh, runs)
	cutKinds := make([][]Kind, runs)
	_ = inTurn(runs, func(r int) error {
		t0, t1 := s.Triangles()*r/runs, s.Triangles()*(r+1)/runs
		out := lib.Mesh{}
		kept := make([]Kind, 0, t1-t0)
		var seen []int32
		whole := func(t int, kind Kind) {
			out.Positions = append(out.Positions, s.Positions[9*t:9*t+9]...)
			if normals {
				out.Normals = append(out.Normals, s.Normals[9*t:9*t+9]...)
			}
			if colours {
				out.Colors = append(out.Colors, s.Colors[9*t:9*t+9]...)
			}
			out.Tags = append(out.Tags, s.Tags[t])
			kept = append(kept, kind)
		}
		fan := func(t int, kind Kind, piece []clearVertex) {
			for q := 2; q < len(piece); q++ {
				for _, v := range [3]clearVertex{piece[0], piece[q-1], piece[q]} {
					out.Positions = append(out.Positions, v[0], v[1], v[2])
					if normals {
						out.Normals = append(out.Normals, v[3], v[4], v[5])
					}
					if colours {
						out.Colors = append(out.Colors, v[6], v[7], v[8])
					}
				}
				out.Tags = append(out.Tags, s.Tags[t])
				kept = append(kept, kind)
			}
		}
		for t := t0; t < t1; t++ {
			p := s.Positions[9*t : 9*t+9]
			tag := plane.Origin(s.Tags[t])
			kind := kinds[t]
			switch {
			case stepFace(p), tag&(laidOff|laidLine) != 0, w.stone != 0 && kind == w.stone:
				whole(t, kind)
				continue
			case tag&laidOn != 0 && kind != Roadside:
				whole(t, kind)
				continue
			case tag&laidOn == 0 && kind != Ground && kind < Kinds:
				whole(t, kind)
				continue
			}
			if kind == yard {
				kind = Ground
			}
			mid := geom.NewVec((p[0]+p[3]+p[6])/3, (p[1]+p[4]+p[7])/3)
			if i, ok := w.blockAt(mid); ok && w.whole(i) || w.under(mid) {
				whole(t, yard)
				continue
			}
			if !fronts {
				whole(t, kind)
				continue
			}
			lo := geom.NewVec(min(p[0], p[3], p[6]), min(p[1], p[4], p[7]))
			hi := geom.NewVec(max(p[0], p[3], p[6]), max(p[1], p[4], p[7]))
			seen = seen[:0]
			eachSquare(geom.NewAABB(lo, hi), pavingSide, func(k [2]int32) {
				for _, i := range w.laid[k] {
					b := w.boxes[i]
					if b.BottomRight.X >= lo.X && b.TopLeft.X <= hi.X &&
						b.BottomRight.Y >= lo.Y && b.TopLeft.Y <= hi.Y &&
						!slices.Contains(seen, i) {
						seen = append(seen, i)
					}
				}
			})
			if len(seen) == 0 {
				whole(t, kind)
				continue
			}
			slices.Sort(seen)
			var tri [3]clearVertex
			for v := range 3 {
				copy(tri[v][:3], p[3*v:3*v+3])
				if normals {
					copy(tri[v][3:6], s.Normals[9*t+3*v:9*t+3*v+3])
				}
				if colours {
					copy(tri[v][6:9], s.Colors[9*t+3*v:9*t+3*v+3])
				}
			}
			left := [][]clearVertex{tri[:]}
			cuts := 0
			for _, i := range seen {
				var in [][]clearVertex
				left, in = partedOff(left, w.fronts[i])
				for _, piece := range in {
					fan(t, yard, piece)
					cuts++
				}
			}
			if cuts == 0 {
				whole(t, kind)
				continue
			}
			for _, piece := range left {
				fan(t, kind, piece)
			}
		}
		cut[r], cutKinds[r] = out, kept
		return nil
	})
	out := lib.Mesh{}
	var kept []Kind
	for r := range runs {
		out.Positions = append(out.Positions, cut[r].Positions...)
		out.Normals = append(out.Normals, cut[r].Normals...)
		out.Colors = append(out.Colors, cut[r].Colors...)
		out.Tags = append(out.Tags, cut[r].Tags...)
		kept = append(kept, cutKinds[r]...)
	}
	return out, kept
}

// partedOff parts convex pieces by a convex piece of the plane: what of them is left past it,
// and what lies within it; a piece with next to nothing within stays whole
func partedOff(pieces [][]clearVertex, t taken) (left, in [][]clearVertex) {
	ring := t.ring
	for _, piece := range pieces {
		within := piece
		var outside [][]clearVertex
		for _, q := range t.order {
			var past []clearVertex
			within, past = partedBy(within, ring[q], ring[(q+1)%len(ring)])
			if len(past) >= 3 {
				outside = append(outside, past)
			}
			if len(within) < 3 {
				break
			}
		}
		if len(within) < 3 || spread(within) < cutLeast {
			left = append(left, piece)
			continue
		}
		left = append(left, outside...)
		in = append(in, within)
	}
	return left, in
}

// turn is twice the size of a ring, positive where it turns left as the roads' pieces do
func turn(ring []geom.Vec) float64 {
	var area float64
	for i := range ring {
		q := ring[(i+1)%len(ring)]
		area += float64(ring[i].X-ring[0].X)*float64(q.Y-ring[0].Y) -
			float64(q.X-ring[0].X)*float64(ring[i].Y-ring[0].Y)
	}
	return area
}

// inConvex reports whether a place lies within a convex ring turning left
func inConvex(ring []geom.Vec, at geom.Vec) bool {
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		if (b.X-a.X)*(at.Y-a.Y)-(b.Y-a.Y)*(at.X-a.X) < 0 {
			return false
		}
	}
	return true
}

// blockAt is the block a place lies in, the smallest where blocks lie within blocks
func (w *paving) blockAt(at geom.Vec) (int32, bool) {
	best, found := int32(0), false
	for _, i := range w.by[squareBy(at, pavingSide)] {
		bl := &w.blocks[i]
		if !inBox(bl.box, at) || !inRing(bl.outline, at) {
			continue
		}
		if !found || boxSize(bl.box) < boxSize(w.blocks[best].box) {
			best, found = i, true
		}
	}
	return best, found
}

func squareBy(at geom.Vec, side float32) [2]int32 {
	return [2]int32{int32(math.Floor(float64(at.X / side))),
		int32(math.Floor(float64(at.Y / side)))}
}

func eachSquare(box geom.AABB, side float32, fn func([2]int32)) {
	lo, hi := squareBy(box.TopLeft, side), squareBy(box.BottomRight, side)
	for y := lo[1]; y <= hi[1]; y++ {
		for x := lo[0]; x <= hi[0]; x++ {
			fn([2]int32{x, y})
		}
	}
}

func boxSize(b geom.AABB) float32 {
	return (b.BottomRight.X - b.TopLeft.X) * (b.BottomRight.Y - b.TopLeft.Y)
}

func ringSize(p []geom.Vec) float64 {
	a := 0.0
	for i := range p {
		q := p[(i+1)%len(p)]
		a += float64(p[i].X)*float64(q.Y) - float64(q.X)*float64(p[i].Y)
	}
	return math.Abs(a) / 2
}

func inRing(p []geom.Vec, at geom.Vec) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a.Y > at.Y) != (b.Y > at.Y) && at.X < (b.X-a.X)*(at.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// segments adds a line's segments to the squares they cross, a ring's last to its first too
func segments(into map[[2]int32][][2]geom.Vec, p []geom.Vec, ring bool) {
	n := len(p) - 1
	if ring {
		n = len(p)
	}
	for i := range n {
		s := [2]geom.Vec{p[i], p[(i+1)%len(p)]}
		eachSquare(boxOf(s[:]), pavingSide, func(k [2]int32) { into[k] = append(into[k], s) })
	}
}

// nearest is the place nearest a place on the segments of the squares', within reach of it
func nearest(of map[[2]int32][][2]geom.Vec, at geom.Vec, reach float32) (geom.Vec, bool) {
	r := geom.NewVec(reach, reach)
	best, least := at, reach*reach
	found := false
	eachSquare(geom.NewAABB(at.Sub(r), at.Add(r)), pavingSide, func(k [2]int32) {
		for _, s := range of[k] {
			d := s[1].Sub(s[0])
			t := float32(0)
			if l := d.X*d.X + d.Y*d.Y; l > 0 {
				t = min(max(((at.X-s[0].X)*d.X+(at.Y-s[0].Y)*d.Y)/l, 0), 1)
			}
			on := geom.NewVec(s[0].X+d.X*t, s[0].Y+d.Y*t)
			if q := on.Sub(at); q.X*q.X+q.Y*q.Y <= least {
				best, least, found = on, q.X*q.X+q.Y*q.Y, true
			}
		}
	})
	return best, found
}
