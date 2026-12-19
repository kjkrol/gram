package grids

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// lattice is a grid whose cells all have their neighbours in the same directions: grid.Lattice,
// which this package may not import
type lattice interface {
	Neighbors(c cell.ID) []cell.ID
	Degree(c cell.ID) int
	Toward(c cell.ID, i int) (cell.ID, bool)
	Back(c cell.ID, i int) int
	StepOf(c cell.ID, i int) geom.Vec
	Portal(c cell.ID, i int) (a, b geom.Vec)
	PassageWidth(c cell.ID, i int) float32
	Through(c cell.ID, from geom.Vec, i int, to geom.Vec, dst []geom.Vec) []geom.Vec
	Into(c cell.ID, from geom.Vec, i int, dst []geom.Vec) []geom.Vec
	Directions() int
	CellCenter(c cell.ID) geom.Vec
	CellAt(pos geom.Vec) (cell.ID, bool)
	NeighborCost(a, b cell.ID) float64
	Distance(a, b cell.ID) float64
	CellSpan() float32
	CellBounds() (w, h float32)
	CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec
	CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB
	CellsUnder(box geom.AABB, fn func(c cell.ID))
	EachCell(fn func(c cell.ID))
	Ordinal(c cell.ID) (int, bool)
	CellCount() int
	Opposite(i int) int
	Offset(i int) (da, db int)
	Step(i int) geom.Vec
	Corner(i int) bool
	Flanks(i int) (a, b int, ok bool)
	DiagonalNeighbors(a, b cell.ID) (c1, c2 cell.ID, ok bool)
	At(a, b uint32) cell.ID
	Coords(c cell.ID) (a, b uint32, ok bool)
}

// Hanging is a room hung on a lattice (Roomed.Hang): its outline round from its first corner,
// its middle and the ways out of it; Open, a porch, walked on its ground and walled by none.
type Hanging struct {
	Ring []geom.Vec
	Mid  geom.Vec
	Ways []HangingWay
	Open bool
}

// HangingWay is a way out of a room hung: across its outline from A to B, Width wide, into the
// room Into hung with it, or, Into under 0, out onto the lattice's cell the ground past its
// middle lies in. A way into another room is the way back out of it too, told once.
type HangingWay struct {
	A, B  geom.Vec
	Width float32
	Into  int
}

// Roomed is a lattice with rooms hung on it: each a cell of its own numbered past the lattice's,
// met from the lattice's cell its door opens onto and from the rooms hung with it. It keeps
// free so many numbers past the lattice's, every one a cell of no room till one is hung there.
type Roomed struct {
	base  lattice
	dirs  int
	count int
	free  int
	// the first number past the lattice's: its cell count on a square grid, whose numbers are
	// its ordinals, else a bit no lattice's number has
	first cell.ID
	h     atomic.Pointer[hangs]
}

// a bit no lattice's number sets: a hex's packs a column and a row of 30 bits at the most
const hungBit = cell.ID(1) << 62

// hangs are the rooms hung at one time, never written once read
type hangs struct {
	rooms []hung // by slot past the lattice's; a ring of none where no room hangs
	// by the lattice's cell, the doors into rooms on it, and the rooms whose boxes lie over it
	doors map[cell.ID][]hungDoor
	over  map[cell.ID][]int32
	// by the lattice's cell, the rooms joined to the lattice through it
	anchored map[cell.ID][]int32
	count    uint64
	hung     int
	// the houses hung, the number of the next
	houses int32
}

// a room hung: its outline, middle and the box round it, its ways out and the lattice's cell its
// house opens onto
type hung struct {
	ring   []geom.Vec
	mid    geom.Vec
	box    geom.AABB
	ways   []hungWay
	anchor cell.ID
	house  int32
	open   bool
}

// a way out of a room hung: into to, back by its way back, across a to b width wide
type hungWay struct {
	to    cell.ID
	back  int
	a, b  geom.Vec
	width float32
}

// a door from the lattice's cell into a room hung: its room, the room's way back, across a to b
type hungDoor struct {
	to    cell.ID
	back  int
	a, b  geom.Vec
	width float32
}

// NewRoomed is base with free numbers past its cells kept for rooms hung on it.
func NewRoomed(base lattice, free int) *Roomed {
	r := &Roomed{base: base, dirs: base.Directions(), count: base.CellCount(), free: max(free, 0)}
	r.first = hungBit
	if _, ok := base.(*Square); ok {
		r.first = cell.ID(r.count)
	}
	r.h.Store(&hangs{rooms: make([]hung, r.free)})
	return r
}

// Base is the lattice the rooms hang on.
func (r *Roomed) Base() any { return r.base }

// Square is the square grid the rooms hang on; false over another.
func (r *Roomed) Square() (*Square, bool) {
	sq, ok := r.base.(*Square)
	return sq, ok
}

// slot is c's slot past the lattice's cells; false for a lattice's cell
func (r *Roomed) slot(c cell.ID) (int, bool) {
	if c < r.first {
		return 0, false
	}
	k := c - r.first
	return int(k), k < cell.ID(r.free)
}

func (r *Roomed) cellOf(k int) cell.ID { return r.first + cell.ID(k) }

// room is the room hung at c, nil for a lattice's cell or a number of no room
func (r *Roomed) room(c cell.ID) *hung {
	k, ok := r.slot(c)
	if !ok {
		return nil
	}
	h := r.h.Load()
	if rm := &h.rooms[k]; len(rm.ring) > 0 {
		return rm
	}
	return nil
}

// Walled reports whether c is a room hung on the lattice, no porch: entered by its ways alone.
func (r *Roomed) Walled(c cell.ID) bool {
	rm := r.room(c)
	return rm != nil && !rm.open
}

// Hung reports whether c is a number past the lattice's, a room hung there or none.
func (r *Roomed) Hung(c cell.ID) bool {
	_, ok := r.slot(c)
	return ok
}

// Hangs counts the times rooms were hung or taken down.
func (r *Roomed) Hangs() uint64 { return r.h.Load().count }

// Rooms is how many rooms hang.
func (r *Roomed) Rooms() int { return r.h.Load().hung }

// Free is how many numbers past the lattice's are kept for rooms.
func (r *Roomed) Free() int { return r.free }

// Rings calls fn with the outline of the room hung at c; none for any other cell.
func (r *Roomed) Rings(c cell.ID, fn func(ring []geom.Vec)) {
	if rm := r.room(c); rm != nil {
		fn(rm.ring)
	}
}

// Anchor is the lattice's cell the house of the room hung at c opens onto; c itself for a
// lattice's cell, false for a number of no room.
func (r *Roomed) Anchor(c cell.ID) (cell.ID, bool) {
	if c < r.first {
		return c, true
	}
	if rm := r.room(c); rm != nil {
		return rm.anchor, true
	}
	return 0, false
}

// House is the number of the house the room hung at c is of, the same for the rooms hung
// together; false for any other cell.
func (r *Roomed) House(c cell.ID) (int, bool) {
	if rm := r.room(c); rm != nil {
		return int(rm.house), true
	}
	return 0, false
}

// Anchored is the i-th room hung whose house opens onto the lattice's cell c; false past the
// last.
func (r *Roomed) Anchored(c cell.ID, i int) (cell.ID, bool) {
	h := r.h.Load()
	if len(h.anchored) == 0 {
		return 0, false
	}
	rooms := h.anchored[c]
	if i < 0 || i >= len(rooms) {
		return 0, false
	}
	return r.cellOf(int(rooms[i])), true
}

// Hang hangs rooms on the lattice and reports their cells, in order: at the numbers at gives,
// one a room, or at the least free where at is nil. It refuses where too few numbers are free,
// a number at gives holds a room already, a room's ring has under three corners, a way leads
// into no room of rooms, or a door's outer side lies off the lattice.
func (r *Roomed) Hang(rooms []Hanging, at []cell.ID) ([]cell.ID, error) {
	var where [][]cell.ID
	if at != nil {
		where = [][]cell.ID{at}
	}
	cells, errs := r.HangAll([][]Hanging{rooms}, where)
	return cells[0], errs[0]
}

// HangAll hangs the rooms of houses, a house each, as Hang hangs each, all in one change of
// what the lattice holds: their cells and, of a house refused, its error and no cells.
func (r *Roomed) HangAll(houses [][]Hanging, at [][]cell.ID) ([][]cell.ID, []error) {
	cells, errs := make([][]cell.ID, len(houses)), make([]error, len(houses))
	if len(houses) == 0 {
		return cells, errs
	}
	h := r.h.Load().clone()
	free, hung := 0, false
	for n, rooms := range houses {
		var where []cell.ID
		if at != nil {
			where = at[n]
		}
		cells[n], errs[n] = r.hang(h, rooms, where, &free)
		hung = hung || errs[n] == nil
	}
	if hung {
		h.count++
		r.h.Store(h)
	}
	return cells, errs
}

// hang hangs rooms into h, as Hang tells, the least number that may be free from *free on,
// h untouched where it refuses them
func (r *Roomed) hang(h *hangs, rooms []Hanging, at []cell.ID, free *int) ([]cell.ID, error) {
	if at != nil && len(at) != len(rooms) {
		return nil, fmt.Errorf("board: %d rooms hung at %d cells", len(rooms), len(at))
	}
	cells := make([]cell.ID, len(rooms))
	next := *free
	for i := range rooms {
		if at != nil {
			k, ok := r.slot(at[i])
			if !ok || len(h.rooms[k].ring) > 0 || slices.Contains(cells[:i], at[i]) {
				return nil, fmt.Errorf("board: no room hangs at %d, held or past those kept", at[i])
			}
			cells[i] = at[i]
			continue
		}
		for next < r.free && len(h.rooms[next].ring) > 0 {
			next++
		}
		if next == r.free {
			return nil, fmt.Errorf("board: %d rooms hung, too many for the %d numbers kept for "+
				"them", h.hung+len(rooms), r.free)
		}
		cells[i] = r.cellOf(next)
		next++
	}
	// the lattice's cell the house opens onto: its first door's; how many ways each room has
	// and how many doors open onto each lattice's cell
	anchor, anchored := cell.ID(0), false
	ways := make([]int, len(rooms))
	var doors map[cell.ID]int
	for i, rm := range rooms {
		if len(rm.Ring) < 3 {
			return nil, fmt.Errorf("board: room %d hung has %d corners", i, len(rm.Ring))
		}
		for _, w := range rm.Ways {
			if w.Into >= len(rooms) || w.Into == i {
				return nil, fmt.Errorf("board: a way of room %d hung leads into room %d", i, w.Into)
			}
			ways[i]++
			if w.Into >= 0 {
				ways[w.Into]++
				continue
			}
			c, ok := r.outside(rm, w)
			if !ok {
				return nil, fmt.Errorf("board: room %d hung opens off the lattice", i)
			}
			if !anchored {
				anchor, anchored = c, true
			}
			if doors == nil {
				doors = map[cell.ID]int{}
			}
			doors[c]++
		}
	}
	for c, n := range doors {
		if n += len(h.doors[c]); r.dirs+n > 32 {
			return nil, fmt.Errorf("board: %d doors open onto the cell %d, past a cell's 32 ways",
				n, c)
		}
	}
	for i, n := range ways {
		if n > 32 {
			return nil, fmt.Errorf("board: room %d hung has %d ways, past a cell's 32", i, n)
		}
	}
	if !anchored && len(rooms) > 0 {
		c, ok := r.base.CellAt(rooms[0].Mid)
		if !ok {
			return nil, errors.New("board: a room hung off the lattice")
		}
		anchor = c
	}
	if at == nil {
		*free = next
	}
	for i, rm := range rooms {
		k, _ := r.slot(cells[i])
		box := geom.NewAABB(rm.Ring[0], rm.Ring[0])
		for _, q := range rm.Ring {
			box = geom.NewAABB(geom.NewVec(min(box.TopLeft.X, q.X), min(box.TopLeft.Y, q.Y)),
				geom.NewVec(max(box.BottomRight.X, q.X), max(box.BottomRight.Y, q.Y)))
		}
		h.rooms[k] = hung{ring: slices.Clone(rm.Ring), mid: rm.Mid, box: box, anchor: anchor,
			house: h.houses, open: rm.Open}
		h.hung++
		h.anchored[anchor] = append(slices.Clone(h.anchored[anchor]), int32(k))
		r.base.CellsUnder(box, func(c cell.ID) {
			h.over[c] = append(slices.Clone(h.over[c]), int32(k))
		})
	}
	for i, rm := range rooms {
		k, _ := r.slot(cells[i])
		for _, w := range rm.Ways {
			if w.Into >= 0 {
				j, _ := r.slot(cells[w.Into])
				a, b := &h.rooms[k], &h.rooms[j]
				a.ways = append(a.ways, hungWay{to: cells[w.Into], back: len(b.ways), a: w.A,
					b: w.B, width: w.Width})
				b.ways = append(b.ways, hungWay{to: cells[i], back: len(a.ways) - 1, a: w.B,
					b: w.A, width: w.Width})
				continue
			}
			c, _ := r.outside(rm, w)
			doors := slices.Clone(h.doors[c])
			a := &h.rooms[k]
			a.ways = append(a.ways, hungWay{to: c, back: r.dirs + len(doors), a: w.A, b: w.B,
				width: w.Width})
			h.doors[c] = append(doors, hungDoor{to: cells[i], back: len(a.ways) - 1, a: w.B,
				b: w.A, width: w.Width})
		}
	}
	h.houses++
	return cells, nil
}

// outside is the lattice's cell the ground just past the middle of w, a door of rm, lies in
func (r *Roomed) outside(rm Hanging, w HangingWay) (cell.ID, bool) {
	mid := geom.NewVec((w.A.X+w.B.X)/2, (w.A.Y+w.B.Y)/2)
	out := outOf(w.A, w.B)
	if (mid.X-rm.Mid.X)*out.X+(mid.Y-rm.Mid.Y)*out.Y < 0 {
		out = geom.NewVec(-out.X, -out.Y)
	}
	past := r.base.CellSpan() / 64
	return r.base.CellAt(geom.NewVec(mid.X+out.X*past, mid.Y+out.Y*past))
}

// Unhang takes the rooms hung at cells down, their doors and the ways into them with them;
// a cell holding none is passed over.
func (r *Roomed) Unhang(cells []cell.ID) {
	old := r.h.Load()
	h := old.clone()
	gone := map[cell.ID]bool{}
	for _, c := range cells {
		if k, ok := r.slot(c); ok && len(h.rooms[k].ring) > 0 {
			gone[c] = true
		}
	}
	if len(gone) == 0 {
		return
	}
	for c := range gone {
		k, _ := r.slot(c)
		rm := h.rooms[k]
		h.rooms[k] = hung{}
		h.hung--
		h.anchored[rm.anchor] = slices.DeleteFunc(slices.Clone(h.anchored[rm.anchor]),
			func(j int32) bool { return int(j) == k })
		if len(h.anchored[rm.anchor]) == 0 {
			delete(h.anchored, rm.anchor)
		}
		r.base.CellsUnder(rm.box, func(l cell.ID) {
			h.over[l] = slices.DeleteFunc(slices.Clone(h.over[l]),
				func(j int32) bool { return int(j) == k })
			if len(h.over[l]) == 0 {
				delete(h.over, l)
			}
		})
	}
	// the ways left, renumbered: a lattice's doors, then every room's ways
	for c, doors := range h.doors {
		kept := slices.DeleteFunc(slices.Clone(doors), func(d hungDoor) bool { return gone[d.to] })
		if len(kept) == 0 {
			delete(h.doors, c)
		} else {
			h.doors[c] = kept
		}
	}
	for k := range h.rooms {
		rm := &h.rooms[k]
		if len(rm.ring) == 0 {
			continue
		}
		rm.ways = slices.DeleteFunc(slices.Clone(rm.ways),
			func(w hungWay) bool { return gone[w.to] })
	}
	r.relink(h)
	h.count++
	r.h.Store(h)
}

// relink sets every way's way back anew, the ways having been taken out
func (r *Roomed) relink(h *hangs) {
	for c, doors := range h.doors {
		for j := range doors {
			d := &doors[j]
			k, _ := r.slot(d.to)
			for i, w := range h.rooms[k].ways {
				if w.to == c && w.a == d.b && w.b == d.a {
					d.back = i
					h.rooms[k].ways[i].back = r.dirs + j
				}
			}
		}
	}
	for k := range h.rooms {
		rm := &h.rooms[k]
		for i := range rm.ways {
			w := &rm.ways[i]
			j, hungTo := r.slot(w.to)
			if !hungTo {
				continue
			}
			for b, back := range h.rooms[j].ways {
				if back.to == r.cellOf(k) && back.a == w.b && back.b == w.a {
					w.back = b
				}
			}
		}
	}
}

// clone is h to be written: its maps and its rooms copied, what they hold shared, so a slice of
// theirs is copied before it is written
func (h *hangs) clone() *hangs {
	c := &hangs{
		rooms:    slices.Clone(h.rooms),
		doors:    maps.Clone(h.doors),
		over:     maps.Clone(h.over),
		anchored: maps.Clone(h.anchored),
		count:    h.count,
		hung:     h.hung,
		houses:   h.houses,
	}
	if c.doors == nil {
		c.doors = map[cell.ID][]hungDoor{}
	}
	if c.over == nil {
		c.over = map[cell.ID][]int32{}
	}
	if c.anchored == nil {
		c.anchored = map[cell.ID][]int32{}
	}
	return c
}

// SetWrap sets the axes the lattice wraps along.
func (r *Roomed) SetWrap(x, y bool) {
	if w, ok := r.base.(interface{ SetWrap(x, y bool) }); ok {
		w.SetWrap(x, y)
	}
}

func (r *Roomed) Neighbors(c cell.ID) []cell.ID {
	if _, hung := r.slot(c); !hung {
		out := r.base.Neighbors(c)
		for _, d := range r.h.Load().doors[c] {
			out = append(out, d.to)
		}
		return out
	}
	var out []cell.ID
	if rm := r.room(c); rm != nil {
		for _, w := range rm.ways {
			out = append(out, w.to)
		}
	}
	return out
}

// Degree is a lattice's cell's directions and the doors opening onto it; a room's ways.
func (r *Roomed) Degree(c cell.ID) int {
	if _, hung := r.slot(c); !hung {
		h := r.h.Load()
		if len(h.doors) == 0 {
			return r.dirs
		}
		return r.dirs + len(h.doors[c])
	}
	if rm := r.room(c); rm != nil {
		return len(rm.ways)
	}
	return 0
}

func (r *Roomed) Toward(c cell.ID, i int) (cell.ID, bool) {
	if _, hung := r.slot(c); !hung {
		if i < r.dirs {
			return r.base.Toward(c, i)
		}
		doors := r.h.Load().doors[c]
		if i -= r.dirs; i < 0 || i >= len(doors) {
			return 0, false
		}
		return doors[i].to, true
	}
	if w, ok := r.way(c, i); ok {
		return w.to, true
	}
	return 0, false
}

func (r *Roomed) way(c cell.ID, i int) (hungWay, bool) {
	rm := r.room(c)
	if rm == nil || i < 0 || i >= len(rm.ways) {
		return hungWay{}, false
	}
	return rm.ways[i], true
}

func (r *Roomed) door(c cell.ID, i int) (hungDoor, bool) {
	doors := r.h.Load().doors[c]
	if i -= r.dirs; i < 0 || i >= len(doors) {
		return hungDoor{}, false
	}
	return doors[i], true
}

func (r *Roomed) Back(c cell.ID, i int) int {
	if _, hung := r.slot(c); !hung {
		if i < r.dirs {
			return r.base.Back(c, i)
		}
		if d, ok := r.door(c, i); ok {
			return d.back
		}
		return -1
	}
	if w, ok := r.way(c, i); ok {
		return w.back
	}
	return -1
}

func (r *Roomed) StepOf(c cell.ID, i int) geom.Vec {
	if _, hung := r.slot(c); !hung && i < r.dirs {
		return r.base.StepOf(c, i)
	}
	n, ok := r.Toward(c, i)
	if !ok {
		return geom.Vec{}
	}
	return r.CellCenter(n).Sub(r.CellCenter(c))
}

func (r *Roomed) Portal(c cell.ID, i int) (geom.Vec, geom.Vec) {
	if _, hung := r.slot(c); !hung {
		if i < r.dirs {
			return r.base.Portal(c, i)
		}
		d, _ := r.door(c, i)
		return d.a, d.b
	}
	w, _ := r.way(c, i)
	return w.a, w.b
}

// PassageWidth is a door's or a doorway's width; the lattice's between its own cells.
func (r *Roomed) PassageWidth(c cell.ID, i int) float32 {
	if _, hung := r.slot(c); !hung {
		if i < r.dirs {
			return r.base.PassageWidth(c, i)
		}
		d, _ := r.door(c, i)
		return d.width
	}
	w, _ := r.way(c, i)
	return w.width
}

// through is how a way of c's crosses into a room hung or out of one: squarely across the
// middle of its edge, from the place before it to the one as far past it
func (r *Roomed) through(c cell.ID, i int) (before, sill, past geom.Vec, ok bool) {
	_, hung := r.slot(c)
	if !hung && i < r.dirs {
		return before, sill, past, false
	}
	n, ok := r.Toward(c, i)
	if !ok {
		return before, sill, past, false
	}
	a, b := r.Portal(c, i)
	sill = geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
	on := outOf(a, b)
	to := r.CellCenter(n)
	if _, into := r.slot(n); !into {
		// out onto the lattice: away from the room's middle
		to = sill.Add(sill.Sub(r.CellCenter(c)))
	}
	if (to.X-sill.X)*on.X+(to.Y-sill.Y)*on.Y < 0 {
		on = geom.NewVec(-on.X, -on.Y)
	}
	clear := r.base.CellSpan() / 16
	before = geom.NewVec(sill.X-on.X*clear, sill.Y-on.Y*clear)
	past = geom.NewVec(sill.X+on.X*clear, sill.Y+on.Y*clear)
	return before, sill, past, true
}

// Through is the lattice's walk between its own cells, and squarely through a door or a
// doorway where it crosses one.
func (r *Roomed) Through(c cell.ID, from geom.Vec, i int, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	if before, sill, past, ok := r.through(c, i); ok {
		return append(dst, before, sill, past, to)
	}
	return append(dst, to)
}

// Into is the neighbour's middle, through a door or a doorway squarely where it crosses one.
func (r *Roomed) Into(c cell.ID, from geom.Vec, i int, dst []geom.Vec) []geom.Vec {
	n, ok := r.Toward(c, i)
	if !ok {
		return dst
	}
	if before, sill, past, ok := r.through(c, i); ok {
		dst = append(dst, before, sill, past)
		if _, into := r.slot(n); into {
			return append(dst, r.CellCenter(n))
		}
		return dst
	}
	return append(dst, r.CellCenter(n))
}

// Directions is the lattice's: the doors onto its cells and a room's ways lie past them.
func (r *Roomed) Directions() int { return r.dirs }

func (r *Roomed) CellCenter(c cell.ID) geom.Vec {
	if _, hung := r.slot(c); !hung {
		return r.base.CellCenter(c)
	}
	if rm := r.room(c); rm != nil {
		return rm.mid
	}
	return geom.Vec{}
}

// CellAt is the room hung over pos, else the lattice's cell there.
func (r *Roomed) CellAt(pos geom.Vec) (cell.ID, bool) {
	c, ok := r.base.CellAt(pos)
	if !ok {
		return c, false
	}
	h := r.h.Load()
	for _, k := range h.over[c] {
		if rm := &h.rooms[k]; boxHolds(rm.box, pos) && ringHolds(rm.ring, pos) {
			return r.cellOf(int(k)), true
		}
	}
	return c, true
}

// boxHolds reports whether p lies in box or on its edges, within onSegment's slack
func boxHolds(box geom.AABB, p geom.Vec) bool {
	const slack = 1e-3
	return p.X >= box.TopLeft.X-slack && p.X <= box.BottomRight.X+slack &&
		p.Y >= box.TopLeft.Y-slack && p.Y <= box.BottomRight.Y+slack
}

// ringHolds reports whether p lies in the ring, its edges in it
func ringHolds(ring []geom.Vec, p geom.Vec) bool {
	if inRing(ring, p) {
		return true
	}
	for i := range ring {
		if onSegment(p, ring[i], ring[(i+1)%len(ring)]) {
			return true
		}
	}
	return false
}

func onSegment(p, a, b geom.Vec) bool {
	cross := (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X)
	l := f32.Hypot(b.X-a.X, b.Y-a.Y)
	if f32.Abs(cross) > 1e-4*l*max(l, 1) {
		return false
	}
	return min(a.X, b.X)-1e-4 <= p.X && p.X <= max(a.X, b.X)+1e-4 &&
		min(a.Y, b.Y)-1e-4 <= p.Y && p.Y <= max(a.Y, b.Y)+1e-4
}

// NeighborCost is the lattice's between its cells, a walk from middle to middle in its cells'
// spans through a door or a doorway.
func (r *Roomed) NeighborCost(a, b cell.ID) float64 {
	_, ha := r.slot(a)
	_, hb := r.slot(b)
	if !ha && !hb {
		return r.base.NeighborCost(a, b)
	}
	d := r.CellCenter(b).Sub(r.CellCenter(a))
	return float64(f32.Hypot(d.X, d.Y) / r.base.CellSpan())
}

// Distance is the lattice's between the cells the two open onto: a room is left by its house's
// door alone.
func (r *Roomed) Distance(a, b cell.ID) float64 {
	if aa, ok := r.Anchor(a); ok {
		a = aa
	}
	if bb, ok := r.Anchor(b); ok {
		b = bb
	}
	if a == b {
		return 0
	}
	return r.base.Distance(a, b)
}

func (r *Roomed) CellSpan() float32 { return r.base.CellSpan() }

func (r *Roomed) CellBounds() (w, h float32) { return r.base.CellBounds() }

func (r *Roomed) CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec {
	if _, hung := r.slot(c); !hung {
		return r.base.CellOutline(c, dst)
	}
	if rm := r.room(c); rm != nil {
		return append(dst, rm.ring...)
	}
	return dst
}

// CellBoxes is a lattice's cell's own, or the box round a room.
func (r *Roomed) CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB {
	if _, hung := r.slot(c); !hung {
		return r.base.CellBoxes(c, dst)
	}
	if rm := r.room(c); rm != nil {
		return append(dst, rm.box)
	}
	return dst
}

// CellsUnder walks the lattice's cells the box touches, each followed by the rooms hung over it
// whose boxes meet box and which it is the first such cell of, so each once.
func (r *Roomed) CellsUnder(box geom.AABB, fn func(c cell.ID)) {
	h := r.h.Load()
	if h.hung == 0 {
		r.base.CellsUnder(box, fn)
		return
	}
	sq, ok := r.base.(*Square)
	if !ok {
		r.base.CellsUnder(box, func(c cell.ID) { r.under(h, c, box, fn) })
		return
	}
	// the square's own walk, no closure made a call: the collision asks it of every body
	if sq.CellSize == 0 {
		return
	}
	size := float32(sq.CellSize)
	x0, x1, okX := spanOf(box.TopLeft.X, box.BottomRight.X, size, sq.Width, sq.WrapX)
	y0, y1, okY := spanOf(box.TopLeft.Y, box.BottomRight.Y, size, sq.Height, sq.WrapY)
	if !okX || !okY {
		return
	}
	for y := y0; y <= y1; y++ {
		fy, _ := foldAxis(y, int64(sq.Height), sq.WrapY)
		for x := x0; x <= x1; x++ {
			fx, _ := foldAxis(x, int64(sq.Width), sq.WrapX)
			r.under(h, sq.idAt(uint32(fx), uint32(fy)), box, fn)
		}
	}
}

// under calls fn with c, then with each room hung over c whose box meets box and whose first
// cell under the two boxes' meeting c is
func (r *Roomed) under(h *hangs, c cell.ID, box geom.AABB, fn func(c cell.ID)) {
	fn(c)
	for _, k := range h.over[c] {
		rm := &h.rooms[k]
		if rm.box.TopLeft.X > box.BottomRight.X || rm.box.BottomRight.X < box.TopLeft.X ||
			rm.box.TopLeft.Y > box.BottomRight.Y || rm.box.BottomRight.Y < box.TopLeft.Y {
			continue
		}
		corner := geom.NewVec(max(rm.box.TopLeft.X, box.TopLeft.X),
			max(rm.box.TopLeft.Y, box.TopLeft.Y))
		if first, ok := r.base.CellAt(corner); ok && first == c {
			fn(r.cellOf(int(k)))
		}
	}
}

// EachCell walks the lattice's cells, then every number kept past them.
func (r *Roomed) EachCell(fn func(c cell.ID)) {
	r.base.EachCell(fn)
	for k := range r.free {
		fn(r.cellOf(k))
	}
}

// Ordinal is the lattice's, then the numbers kept past its cells.
func (r *Roomed) Ordinal(c cell.ID) (int, bool) {
	if k, hung := r.slot(c); hung {
		return r.count + k, true
	}
	if c >= r.first {
		return 0, false
	}
	return r.base.Ordinal(c)
}

func (r *Roomed) CellCount() int { return r.count + r.free }

// Opposite is the lattice's; -1 past its directions, a door's way back being its cell's.
func (r *Roomed) Opposite(i int) int {
	if i < 0 || i >= r.dirs {
		return -1
	}
	return r.base.Opposite(i)
}

func (r *Roomed) Offset(i int) (int, int) {
	if i < 0 || i >= r.dirs {
		return 0, 0
	}
	return r.base.Offset(i)
}

func (r *Roomed) Step(i int) geom.Vec {
	if i < 0 || i >= r.dirs {
		return geom.Vec{}
	}
	return r.base.Step(i)
}

// Corner is the lattice's: no door passes a corner.
func (r *Roomed) Corner(i int) bool { return i >= 0 && i < r.dirs && r.base.Corner(i) }

func (r *Roomed) Flanks(i int) (int, int, bool) {
	if i < 0 || i >= r.dirs {
		return 0, 0, false
	}
	return r.base.Flanks(i)
}

// DiagonalNeighbors is the lattice's: a room meets no cell at a corner.
func (r *Roomed) DiagonalNeighbors(a, b cell.ID) (cell.ID, cell.ID, bool) {
	if r.Hung(a) || r.Hung(b) {
		return 0, 0, false
	}
	return r.base.DiagonalNeighbors(a, b)
}

func (r *Roomed) At(a, b uint32) cell.ID { return r.base.At(a, b) }

// Coords is the lattice's; false for a room.
func (r *Roomed) Coords(c cell.ID) (uint32, uint32, bool) {
	if r.Hung(c) {
		return 0, 0, false
	}
	return r.base.Coords(c)
}

// SquareOf is g as a square grid, or the square grid rooms hang on; false for any other.
func SquareOf(g any) (*Square, bool) {
	switch s := g.(type) {
	case *Square:
		return s, true
	case interface{ Square() (*Square, bool) }:
		return s.Square()
	}
	return nil, false
}
