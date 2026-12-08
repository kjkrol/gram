package board

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// outlines is what lies on the board by its outline, whatever plugin laid it: each kept by the
// world's sectors its box covers, told to whoever asks what lies at a place or meets a ring.
// It is worked out of what the plugins keep, each laying its own again after a load.
type outlines struct {
	p     *Plugin
	kinds map[string]struct{}
	laid  []outlined
	free  []uint32
	// the outlines of a sector, by their places in laid; how many times each sector's changed,
	// and any
	by      map[int][]uint32
	changed map[int]uint64
	version uint64
	parts   []sector.Part
	seen    map[uint32]struct{}
}

type outlined struct {
	ground.Outline
	box  geom.AABB
	turn uint32
	live bool
}

func newOutlines(p *Plugin) *outlines {
	return &outlines{p: p, kinds: map[string]struct{}{}, by: map[int][]uint32{},
		changed: map[int]uint64{}, seen: map[uint32]struct{}{}}
}

func (o *outlines) sectors(box geom.AABB) []sector.Part {
	o.parts = o.p.worldPlugin.Read(0).SectorsOver(box, o.parts[:0])
	return o.parts
}

func (o *outlines) lot(i uint32) ground.Lot {
	return ground.Lot(uint64(o.laid[i].turn)<<32 | uint64(i+1))
}

func (o *outlines) at(l ground.Lot) (uint32, bool) {
	i := uint32(l) - 1
	if l == 0 || int(i) >= len(o.laid) || !o.laid[i].live || o.laid[i].turn != uint32(l>>32) {
		return 0, false
	}
	return i, true
}

func (o *outlines) touch(box geom.AABB) {
	o.version++
	for _, part := range o.sectors(box) {
		o.changed[part.Sector]++
	}
}

func (o *outlines) lay(out ground.Outline) ground.Lot {
	if _, ok := o.kinds[out.Kind]; !ok {
		panic(fmt.Sprintf("board: an outline of the kind %q, which no plugin named", out.Kind))
	}
	if len(out.Ring) < 3 {
		return 0
	}
	var i uint32
	if n := len(o.free); n > 0 {
		i, o.free = o.free[n-1], o.free[:n-1]
	} else {
		i = uint32(len(o.laid))
		o.laid = append(o.laid, outlined{})
	}
	e := &o.laid[i]
	e.Outline, e.box, e.live = out, out.Box(), true
	e.turn++
	for _, part := range o.sectors(e.box) {
		o.by[part.Sector] = append(o.by[part.Sector], i)
	}
	o.touch(e.box)
	return o.lot(i)
}

func (o *outlines) lift(l ground.Lot) {
	i, ok := o.at(l)
	if !ok {
		return
	}
	e := &o.laid[i]
	for _, part := range o.sectors(e.box) {
		list := o.by[part.Sector]
		for k, j := range list {
			if j == i {
				list[k] = list[len(list)-1]
				o.by[part.Sector] = list[:len(list)-1]
				break
			}
		}
	}
	o.touch(e.box)
	e.live, e.Ring = false, nil
	o.free = append(o.free, i)
}

// over calls each for every outline of a level whose box meets box, each once, till it says
// false
func (o *outlines) over(box geom.AABB, level cell.Level, each func(i uint32) bool) {
	parts := o.sectors(box)
	if box.TopLeft == box.BottomRight {
		at := box.TopLeft
		parts = append(parts[:0],
			sector.Part{Sector: o.p.worldPlugin.Read(0).SectorOf(at.X, at.Y)})
	}
	clear(o.seen)
	for _, part := range parts {
		for _, i := range o.by[part.Sector] {
			e := &o.laid[i]
			if _, done := o.seen[i]; done || e.Level != level ||
				e.box.BottomRight.X < box.TopLeft.X || box.BottomRight.X < e.box.TopLeft.X ||
				e.box.BottomRight.Y < box.TopLeft.Y || box.BottomRight.Y < e.box.TopLeft.Y {
				continue
			}
			if len(parts) > 1 {
				o.seen[i] = struct{}{}
			}
			if !each(i) {
				return
			}
		}
	}
}

// OutlineKind names a kind of thing lying on the board by its outline, for the outlines its
// plugin lays; a name given twice is one kind.
func (w *Write) OutlineKind(name string) { w.p.outlines.kinds[name] = struct{}{} }

// Lay has an outline lie on the board, of a kind named before (OutlineKind): it panics for
// any other. An outline of fewer than three corners lies nowhere, its Lot zero.
func (w *Write) Lay(o ground.Outline) ground.Lot { return w.p.outlines.lay(o) }

// Lift takes an outline off the board; a Lot that names none takes nothing.
func (w *Write) Lift(l ground.Lot) { w.p.outlines.lift(l) }

// Lying calls each for every outline on a level a place lies within, till it says false.
func (r *Read) Lying(at geom.Vec, level cell.Level, each func(ground.Laid) bool) {
	o := r.p.outlines
	o.over(geom.NewAABB(at, at), level, func(i uint32) bool {
		if e := &o.laid[i]; e.Holds(at) {
			return each(ground.Laid{Lot: o.lot(i), Outline: e.Outline})
		}
		return true
	})
}

// Meeting calls each for every outline lying on the board that shares ground with o, till it
// says false: what a thing laid along o would lie over.
func (r *Read) Meeting(out ground.Outline, each func(ground.Laid) bool) {
	o := r.p.outlines
	o.over(out.Box(), out.Level, func(i uint32) bool {
		if e := &o.laid[i]; e.Meets(out) {
			return each(ground.Laid{Lot: o.lot(i), Outline: e.Outline})
		}
		return true
	})
}

// Outlined is how many times the outlines lying in a sector of the world changed: whoever keeps
// something worked out of them works it out anew as the count moves.
func (r *Read) Outlined(sector int) uint64 { return r.p.outlines.changed[sector] }

// OutlinedAnywhere is how many times the outlines lying on the board changed.
func (r *Read) OutlinedAnywhere() uint64 { return r.p.outlines.version }
