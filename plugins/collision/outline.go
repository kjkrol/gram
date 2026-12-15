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
// they lie in, span a side: what the collision pushes bodies out of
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

// a ring's walls, n from from, the layers and the band it stands in, the box round it and the
// lowest of the buckets it lies in
type outlineRing struct {
	from, n int32
	layers  world.Layers
	band    Band
	box     geom.AABB
	first   [2]int32
}

var _ Walled = (*outlined)(nil)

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
				for _, w := range o.walls[r.from : r.from+r.n] {
					if !visit(w) {
						return
					}
				}
			}
		}
	}
}
