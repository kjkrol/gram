package grid

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
)

// Roomed is a lattice with rooms hung on it, of houses standing anywhere over its cells: each
// room a cell of its own numbered past the lattice's, entered by its house's door from the
// lattice's cell the ground before the threshold lies in and by doorways from its house's rooms.
type Roomed interface {
	Lattice
	// Hang hangs rooms, a house's, and reports their cells in order: at the numbers at gives, or
	// at the least kept free where at is nil; an error where they do not hang so.
	Hang(rooms []Room, at []cell.ID) ([]cell.ID, error)
	// HangAll hangs the rooms of several houses, a house each, as Hang hangs each, in one change
	// of what the lattice holds: their cells and, of a house refused, its error and no cells.
	HangAll(houses [][]Room, at [][]cell.ID) ([][]cell.ID, []error)
	// Unhang takes the rooms hung at cells down, their doors and the ways into them with them.
	Unhang(cells []cell.ID)
	// Walled reports whether c is a room hung, no porch: entered by its ways alone.
	Walled(c cell.ID) bool
	// Hung reports whether c is a number past the lattice's, a room hung there or one kept free.
	Hung(c cell.ID) bool
	// Rings calls fn with the outline of the room hung at c; none for any other cell.
	Rings(c cell.ID, fn func(ring []geom.Vec))
	// Anchor is the lattice's cell the house of the room hung at c opens onto, c itself for a
	// lattice's cell; false for a number of no room.
	Anchor(c cell.ID) (cell.ID, bool)
	// Anchored is the i-th room hung whose house opens onto the lattice's cell c; false past
	// the last.
	Anchored(c cell.ID, i int) (cell.ID, bool)
	// House is the number of the house the room hung at c is of, the same for the rooms hung
	// together; false for any other cell.
	House(c cell.ID) (int, bool)
	// Hangs counts the times rooms were hung or taken down.
	Hangs() uint64
}

// Room is a room to hang on a lattice (Roomed.Hang): its outline round from its first corner,
// its middle and the ways out of it; Open, a porch before a door, walked on its ground.
type Room struct {
	Ring []geom.Vec
	Mid  geom.Vec
	Ways []RoomWay
	Open bool
}

// RoomWay is a way out of a Room across its outline from A to B, Width wide: into the room Into
// hung with it, told once for both, or, Into under 0, a door onto the lattice's cell the ground
// just past its middle lies in.
type RoomWay struct {
	A, B  geom.Vec
	Width float32
	Into  int
}

// Roomed is l with free numbers past its cells kept for rooms hung on it, l's cells numbered as
// l numbers them; a board wraps it as it wraps l.
func (DefaultGrids) Roomed(l Lattice, free int) Roomed {
	return roomed{grids.NewRoomed(l, free)}
}

// a lattice with rooms hung, taking them as the grid package tells them
type roomed struct{ *grids.Roomed }

var _ Roomed = roomed{}

func (r roomed) Hang(rooms []Room, at []cell.ID) ([]cell.ID, error) {
	return r.Roomed.Hang(hanging(rooms), at)
}

func (r roomed) HangAll(houses [][]Room, at [][]cell.ID) ([][]cell.ID, []error) {
	hung := make([][]grids.Hanging, len(houses))
	for i, rooms := range houses {
		hung[i] = hanging(rooms)
	}
	return r.Roomed.HangAll(hung, at)
}

// hanging are rooms as the grid package tells them
func hanging(rooms []Room) []grids.Hanging {
	hung := make([]grids.Hanging, len(rooms))
	for i, rm := range rooms {
		hung[i] = grids.Hanging{Ring: rm.Ring, Mid: rm.Mid, Ways: make([]grids.HangingWay,
			len(rm.Ways)), Open: rm.Open}
		for k, w := range rm.Ways {
			hung[i].Ways[k] = grids.HangingWay{A: w.A, B: w.B, Width: w.Width, Into: w.Into}
		}
	}
	return hung
}

// RoomedOf is g as a lattice with rooms hung on it, or the one a grid wrapping it says it is (a
// board's read, Roomed()); false for any other grid.
func RoomedOf(g Grid) (Roomed, bool) {
	switch r := g.(type) {
	case Roomed:
		return r, true
	case interface{ Roomed() (Roomed, bool) }:
		return r.Roomed()
	}
	return nil, false
}
