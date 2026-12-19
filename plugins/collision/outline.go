package collision

import (
	"unsafe"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// OutlineCorners is how many corners an Outline has at the most.
const OutlineCorners = 8

// Outline is the ring a thing standing for good stops others by (Plugin.WithOutlines): its
// Corners corners off its middle in its own frame, round from x towards y, turned as it is
// headed (world.TurnOf).
type Outline struct {
	Ring    [OutlineCorners][2]float32
	Corners uint8
}

// OutlineOf is the Outline of the corners foot, as a model tells its own (model.Mesh.Footprint),
// those past OutlineCorners left out.
func OutlineOf(foot [][2]float32) Outline {
	var o Outline
	o.Corners = uint8(copy(o.Ring[:], foot))
	return o
}

// half an outline's wall's thickness, world units
const outlineHalf = 0.01

// outlined are the rings of what stands with an Outline, as walls by the buckets of the plane
// they lie in, span a side: what the collision pushes bodies out of. A body with a path behind
// it meets a ring's sides; one where it stands is pushed out of the ring the shortest way
// (rest), which its sides one by one would not do: a wall pushes a body to whichever side of
// its line the body's middle lies on, into the ring by the next side's corner.
type outlined struct {
	restills func() uint64
	heights  bool

	q      *goke.Query
	ring   goke.Comp[Outline]
	base   goke.Comp[world.Base]
	z      goke.OptComp[world.Z]
	layers goke.OptComp[world.Layers]

	chunks []outlineChunk
	stood  uint64
	span   float32
	rings  []outlineRing
	walls  []collide.FieldWall
	at     map[[2]int32][]int32
}

// a chunk of outlines as last gathered: where its ids lay and how many, and its table's version
type outlineChunk struct {
	ids *uid.UID64
	n   int
	ver uint32
}

// a ring's walls, n from from, the layers and the band it stands in, the box round it, the
// middle of its corners and the lowest of the buckets it lies in
type outlineRing struct {
	from, n int32
	layers  world.Layers
	band    Band
	box     geom.AABB
	mid     geom.Vec
	first   [2]int32
}

var (
	_ Walled = (*outlined)(nil)
	_ rested = (*outlined)(nil)
)

func (o *outlined) init(si *goke.SysInit) {
	o.q = si.NewQueryBuilder(&o.ring, &o.base).Optional(&o.z, &o.layers).Build()
	o.at = map[[2]int32][]int32{}
}

func (o *outlined) bucket(v float32) int32 { return int32(f32.Floor(v / o.span)) }

// refresh gathers the rings anew where a chunk of them came, went or moved, or the world's
// restills moved: in the ticks between they stand as gathered
func (o *outlined) refresh() {
	stood := o.restills()
	if !o.moved() && stood == o.stood && o.span > 0 {
		return
	}
	o.stood = stood
	o.rings, o.walls = o.rings[:0], o.walls[:0]
	clear(o.at)
	var widest float32
	for o.q.All(); o.q.Next(); {
		cur := o.q.Cursor()
		bases, zs, layers := o.base.Slice(cur), o.z.Slice(cur), o.layers.Slice(cur)
		ids := cur.IDs
		for i, ring := range o.ring.Slice(cur) {
			if ring.Corners < 2 {
				continue
			}
			mid := bases[i].Pos.Center()
			sin, cos := f32.Sincos(world.TurnOf(bases[i].Vel.Dir, mid))
			r := outlineRing{from: int32(len(o.walls)), band: Everywhere}
			if layers != nil {
				r.layers = layers[i]
			}
			if o.heights && zs != nil {
				r.band = BandOf(&zs[i])
			}
			at := func(k uint8) geom.Vec {
				p := ring.Ring[k%ring.Corners]
				return geom.NewVec(mid.X+p[0]*cos-p[1]*sin, mid.Y+p[0]*sin+p[1]*cos)
			}
			lo, hi := at(0), at(0)
			for k := range ring.Corners {
				a, b := at(k), at(k+1)
				r.mid.X += a.X / float32(ring.Corners)
				r.mid.Y += a.Y / float32(ring.Corners)
				lo = geom.NewVec(min(lo.X, a.X), min(lo.Y, a.Y))
				hi = geom.NewVec(max(hi.X, a.X), max(hi.Y, a.Y))
				o.walls = append(o.walls, collide.FieldWall{
					A:    a,
					B:    b,
					Half: outlineHalf,
					Cell: uint64(ids[i]),
				})
			}
			r.n = int32(len(o.walls)) - r.from
			r.box = geom.NewAABBAt(lo, hi.X-lo.X, hi.Y-lo.Y)
			widest = max(widest, hi.X-lo.X, hi.Y-lo.Y)
			o.rings = append(o.rings, r)
		}
	}
	o.span = max(widest, 1)
	for i := range o.rings {
		r := &o.rings[i]
		x0, y0 := o.bucket(r.box.TopLeft.X), o.bucket(r.box.TopLeft.Y)
		x1, y1 := o.bucket(r.box.BottomRight.X), o.bucket(r.box.BottomRight.Y)
		r.first = [2]int32{x0, y0}
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				o.at[[2]int32{x, y}] = append(o.at[[2]int32{x, y}], int32(i))
			}
		}
	}
}

// moved reports whether a chunk of outlines has come, gone, grown or shrunk since they were
// last gathered, or goke has moved entities of its table between slots, and keeps the chunks as
// they are now
func (o *outlined) moved() bool {
	moved, k := false, 0
	for o.q.All(); o.q.Next(); k++ {
		ids := o.q.Cursor().IDs
		now := outlineChunk{ids: unsafe.SliceData(ids), n: len(ids),
			ver: o.q.ChunkSnapshot().TableVer}
		if k == len(o.chunks) {
			o.chunks = append(o.chunks, now)
			moved = true
		} else if o.chunks[k] != now {
			o.chunks[k] = now
			moved = true
		}
	}
	if k != len(o.chunks) {
		o.chunks = o.chunks[:k]
		moved = true
	}
	return moved
}

// Walls visits the rings' walls a body on layers spanning band may overlap within box, each
// ring's once.
func (o *outlined) Walls(layers world.Layers, band Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	o.near(layers, band, box, func(r *outlineRing) bool {
		for _, w := range o.walls[r.from : r.from+r.n] {
			if !visit(w) {
				return false
			}
		}
		return true
	})
}

// Standing calls each with the ring of every thing standing with an Outline a body on layers
// spanning band may meet within box, a side of it from its A round to its B, till it says false.
func (p *Plugin) Standing(layers world.Layers, band Band, box geom.AABB,
	each func(sides []collide.FieldWall) bool) {
	if p.outlines == nil {
		return
	}
	o := p.outlines
	o.near(layers, band, box, func(r *outlineRing) bool {
		return each(o.walls[r.from : r.from+r.n])
	})
}

func (o *outlined) rest(layers world.Layers, band Band, box geom.AABB, round bool,
	visit func(collide.FieldWall) bool) {
	o.near(layers, band, box, func(r *outlineRing) bool {
		if w, ok := o.out(r, box, round); ok {
			return visit(w)
		}
		return true
	})
}

// near calls fn with every ring a body on layers spanning band may overlap within box, once
func (o *outlined) near(layers world.Layers, band Band, box geom.AABB,
	fn func(*outlineRing) bool) {
	if len(o.rings) == 0 {
		return
	}
	x0, y0 := o.bucket(box.TopLeft.X), o.bucket(box.TopLeft.Y)
	x1, y1 := o.bucket(box.BottomRight.X), o.bucket(box.BottomRight.Y)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, i := range o.at[[2]int32{x, y}] {
				r := &o.rings[i]
				// in the first bucket the two share alone
				if x != max(x0, r.first[0]) || y != max(y0, r.first[1]) {
					continue
				}
				if !layers.Meets(r.layers) || !band.Meets(r.band) || !box.Intersects(r.box) {
					continue
				}
				if !fn(r) {
					return
				}
			}
		}
	}
}

// out is the wall that pushes box, round the circle inscribed in it, out of ring r the shortest
// way, square to a side of the ring or of the box round it: a slab from that line into the ring,
// long and thick enough to hold the box's middle on its outer half. False where a line parts them.
func (o *outlined) out(r *outlineRing, box geom.AABB, round bool) (collide.FieldWall, bool) {
	ex, ey := (box.BottomRight.X-box.TopLeft.X)/2, (box.BottomRight.Y-box.TopLeft.Y)/2
	mid := geom.NewVec(box.TopLeft.X+ex, box.TopLeft.Y+ey)
	lo, hi := r.box.TopLeft, r.box.BottomRight
	way, on := geom.NewVec(-1, 0), lo
	depth := box.BottomRight.X - lo.X
	if d := hi.X - box.TopLeft.X; d < depth {
		depth, way, on = d, geom.NewVec(1, 0), hi
	}
	if d := box.BottomRight.Y - lo.Y; d < depth {
		depth, way, on = d, geom.NewVec(0, -1), lo
	}
	if d := hi.Y - box.TopLeft.Y; d < depth {
		depth, way, on = d, geom.NewVec(0, 1), hi
	}
	if depth <= 0 {
		return collide.FieldWall{}, false
	}
	sides := o.walls[r.from : r.from+r.n]
	for _, side := range sides {
		dx, dy := side.B.X-side.A.X, side.B.Y-side.A.Y
		l := f32.Hypot(dx, dy)
		if l < f32.Eps(l) {
			continue
		}
		n := geom.NewVec(-dy/l, dx/l)
		if (r.mid.X-side.A.X)*n.X+(r.mid.Y-side.A.Y)*n.Y > 0 {
			n = geom.NewVec(-n.X, -n.Y)
		}
		reach := ex*f32.Abs(n.X) + ey*f32.Abs(n.Y)
		if round {
			reach = min(ex, ey)
		}
		d := reach - ((mid.X-side.A.X)*n.X + (mid.Y-side.A.Y)*n.Y)
		if d <= 0 {
			return collide.FieldWall{}, false
		}
		if d < depth {
			depth, way, on = d, n, side.A
		}
	}
	// the slab: half as thick as it is long either way, its outer face the line through on
	far := hi.X - lo.X + hi.Y - lo.Y + 2*(ex+ey)
	off := (mid.X-on.X)*way.X + (mid.Y-on.Y)*way.Y
	at := geom.NewVec(mid.X-way.X*(off+far), mid.Y-way.Y*(off+far))
	along := geom.NewVec(-way.Y*far, way.X*far)
	return collide.FieldWall{
		A:    geom.NewVec(at.X-along.X, at.Y-along.Y),
		B:    geom.NewVec(at.X+along.X, at.Y+along.Y),
		Half: far,
		Cell: sides[0].Cell,
	}, true
}
