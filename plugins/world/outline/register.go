package outline

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// Register is the outlines lying in a world, whatever plugin laid them, kept by the sectors
// their boxes cover. It is worked out of what the plugins keep, each laying its own again after
// a load.
type Register struct {
	grid *sector.Grid
	// the kinds of outlines by their names, and by kind less one its name
	kinds     map[string]Kind
	kindNames []string
	laid      []entry
	free      []uint32
	// the kinds of sockets by their names, and by kind less one its name and the kinds of
	// outlines it fits
	sockets     map[string]SocketKind
	socketNames []string
	fits        []kindSet
	// and the kinds of outlines barring it
	bars []kindSet
	// how many times what fits and what bars was said
	said uint64
	// the outlines of a sector, by their places in laid; how many times each sector's changed,
	// and any
	by      [][]uint32
	changed []uint64
	version uint64
	parts   []sector.Part
}

// kinds of outlines, a bit a kind
type kindSet [4]uint64

func (s *kindSet) add(k Kind) { s[k>>6] |= 1 << (k & 63) }

func (s *kindSet) has(k Kind) bool { return s[k>>6]&(1<<(k&63)) != 0 }

type entry struct {
	Outline
	box  geom.AABB
	turn uint32
	live bool
}

// NewRegister is an empty register over a world's sectors; a nil grid is a world of one.
func NewRegister(grid *sector.Grid) *Register {
	n := 1
	if grid != nil {
		n = grid.Len()
	}
	return &Register{
		grid:    grid,
		kinds:   map[string]Kind{},
		sockets: map[string]SocketKind{},
		by:      make([][]uint32, n),
		changed: make([]uint64, n),
	}
}

// Read is a reader of the register for one goroutine.
func (r *Register) Read() *Read { return &Read{r: r} }

// Kind names a kind of thing lying by its outline, for the outlines its plugin lays; a name
// given twice is one kind.
func (r *Register) Kind(name string) {
	if _, ok := r.kinds[name]; ok {
		return
	}
	if len(r.kindNames) == 255 {
		panic("outline: more than 255 kinds of outlines")
	}
	r.kindNames = append(r.kindNames, name)
	r.kinds[name] = Kind(len(r.kindNames))
}

// Named is the kind of outline named name; it panics for one no plugin named.
func (r *Register) Named(name string) Kind {
	k, ok := r.kinds[name]
	if !ok {
		panic(fmt.Sprintf("outline: outlines of the kind %q, which no plugin named", name))
	}
	return k
}

// Lay has an outline lie in the world, of a kind named before (Kind): it panics for any other.
// An outline of fewer than three corners lies nowhere, its Lot zero.
func (r *Register) Lay(o Outline) Lot {
	if o.Kind == 0 || int(o.Kind) > len(r.kindNames) {
		panic(fmt.Sprintf("outline: an outline of the kind %d, which no plugin named", o.Kind))
	}
	if len(o.Ring) < 3 {
		return 0
	}
	var i uint32
	if n := len(r.free); n > 0 {
		i, r.free = r.free[n-1], r.free[:n-1]
	} else {
		i = uint32(len(r.laid))
		r.laid = append(r.laid, entry{})
	}
	e := &r.laid[i]
	e.Outline, e.box, e.live = o, o.Box(), true
	e.turn++
	r.parts = r.cover(e.box, r.parts[:0])
	for _, part := range r.parts {
		r.by[part.Sector] = append(r.by[part.Sector], i)
		r.changed[part.Sector]++
	}
	r.version++
	return r.lot(i)
}

// Lift takes an outline off the world; a Lot that names none takes nothing.
func (r *Register) Lift(l Lot) {
	i, ok := r.at(l)
	if !ok {
		return
	}
	e := &r.laid[i]
	r.parts = r.cover(e.box, r.parts[:0])
	for _, part := range r.parts {
		list := r.by[part.Sector]
		for k, j := range list {
			if j == i {
				list[k] = list[len(list)-1]
				r.by[part.Sector] = list[:len(list)-1]
				break
			}
		}
		r.changed[part.Sector]++
	}
	r.version++
	e.live, e.Ring = false, nil
	r.free = append(r.free, i)
}

func (r *Register) lot(i uint32) Lot {
	return Lot(uint64(r.laid[i].turn)<<32 | uint64(i+1))
}

func (r *Register) at(l Lot) (uint32, bool) {
	i := uint32(l) - 1
	if l == 0 || int(i) >= len(r.laid) || !r.laid[i].live || r.laid[i].turn != uint32(l>>32) {
		return 0, false
	}
	return i, true
}

// the sectors a box covers; the one a box of no size lies in, which covers none
func (r *Register) cover(box geom.AABB, dst []sector.Part) []sector.Part {
	switch {
	case r.grid == nil:
		return append(dst, sector.Part{})
	case box.TopLeft == box.BottomRight:
		return append(dst, sector.Part{Sector: r.grid.Of(box.TopLeft.X, box.TopLeft.Y)})
	}
	return r.grid.Cover(box, dst)
}
