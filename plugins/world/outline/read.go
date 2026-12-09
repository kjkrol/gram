package outline

import (
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// Read asks a Register what lies where, on one goroutine at a time.
type Read struct {
	r     *Register
	parts []sector.Part
	seen  []uint32
	ring  []geom.Vec
}

// Fork reads the same register through a reader of its own, for another goroutine.
func (r *Read) Fork() *Read { return r.r.Read() }

// At calls each for every outline of a layer a place lies within, till it says false.
func (r *Read) At(place geom.Vec, layer uint8, each func(Laid) bool) {
	r.over(geom.NewAABB(place, place), layer, func(i uint32) bool {
		if e := &r.r.laid[i]; e.Holds(place) {
			return each(Laid{Lot: r.r.lot(i), Outline: e.Outline})
		}
		return true
	})
}

// Meeting calls each for every outline lying that shares ground with o, till it says false:
// what a thing laid along o would lie over.
func (r *Read) Meeting(o Outline, each func(Laid) bool) {
	r.over(o.Box(), o.Layer, func(i uint32) bool {
		if e := &r.r.laid[i]; e.Meets(o) {
			return each(Laid{Lot: r.r.lot(i), Outline: e.Outline})
		}
		return true
	})
}

// Changed is how many times the outlines lying in a sector changed: whoever keeps something
// worked out of them works it out anew as the count moves.
func (r *Read) Changed(sector int) uint64 { return r.r.changed[sector] }

// ChangedAnywhere is how many times the outlines lying in the world, or what fits them,
// changed.
func (r *Read) ChangedAnywhere() uint64 { return r.r.version }

// over calls each for every outline of a layer whose box meets box, each once, till it says
// false
func (r *Read) over(box geom.AABB, layer uint8, each func(i uint32) bool) {
	r.parts = r.r.cover(box, r.parts[:0])
	r.seen = r.seen[:0]
	for _, part := range r.parts {
		for _, i := range r.r.by[part.Sector] {
			e := &r.r.laid[i]
			if e.Layer != layer ||
				e.box.BottomRight.X < box.TopLeft.X || box.BottomRight.X < e.box.TopLeft.X ||
				e.box.BottomRight.Y < box.TopLeft.Y || box.BottomRight.Y < e.box.TopLeft.Y {
				continue
			}
			if len(r.parts) > 1 {
				if slices.Contains(r.seen, i) {
					continue
				}
				r.seen = append(r.seen, i)
			}
			if !each(i) {
				return
			}
		}
	}
}
