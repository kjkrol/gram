package grid

import (
	"io"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

var (
	_ Lattice = (*grids.Square)(nil)
	_ Lattice = (*grids.Hex)(nil)
	_ Mapped  = (*grids.Mosaic)(nil)
)

// DefaultGrids makes the grids gram ships; a board wraps them along the axes its world's edges
// wrap.
type DefaultGrids struct{}

// Square is a grid of width x height square cells cellSize wide, eight neighbours each.
func (DefaultGrids) Square(width, height, cellSize uint32) Lattice {
	return grids.NewSquare(width, height, cellSize)
}

// Hex is a grid of width x height pointy-top hexagonal cells of the given size, every other row
// half a cell east of the one over it.
func (DefaultGrids) Hex(width, height uint32, size float32) Lattice {
	return grids.NewHex(width, height, size)
}

// Mosaic is the grid of the cells a map laid in the tiles of level by the rules of the version
// rules, each the level's own, numbered as it numbers them; a level of other rules is refused.
func (DefaultGrids) Mosaic(level *mapfile.File, rules uint32) (Mapped, error) {
	return grids.ReadMosaic(level, rules)
}

// Mapped is a grid a map laid in a level's tiles: its cells and the ground under them the
// level's own.
type Mapped interface {
	Grid
	// File is the level the cells were read from.
	File() *mapfile.File
	// KindOf is c's kind as the map maker numbers it; false for no cell.
	KindOf(c cell.ID) (uint8, bool)
	// Rings calls fn with each ring of c's outline, round each of its pieces and each of its
	// holes; fn keeps none of them.
	Rings(c cell.ID, fn func(ring []geom.Vec))
	// Geometry is a number of the cells and of all the level tells of them, the same on every
	// run for the same cells: a game saved over other cells is refused by it.
	Geometry() uint64
	// HeightOf is the ground's height at c's middle as the level keeps it, wherever the ground
	// drawn is read: a cell's level.
	HeightOf(c cell.ID) float32
	// Storeys are c's storeys as the level keeps them, by their levels, the lowest first: the
	// grid's own, never to be changed; none where the level keeps none.
	Storeys(c cell.ID) []mapfile.Storey
	// StoreyTop is the height of c's storey of level at its middle, where its steps are told
	// from; false where c has none there.
	StoreyTop(c cell.ID, level uint8) (float32, bool)
	// StoreysOn calls visit with every storey p lies on, within half a way's width or a hub's
	// outline and short of a way's end crossing out of its cell, till it returns false: its
	// cell and level, its height at p and how far p lies off its way's line.
	StoreysOn(p geom.Vec, visit func(c cell.ID, level uint8, height, off float32) bool)
	// StoreysIn calls visit with every storey whose ways, half their widths out, or hubs may
	// meet box, each once, till it returns false: its cell and level.
	StoreysIn(box geom.AABB, visit func(c cell.ID, level uint8) bool)
	// StoreyLeg is the step from c on level, 0 its ground, into its i-th neighbour on onto,
	// where a storey's node leads one: its walk's length from middle to middle, its rise over
	// that and how wide its narrowest way is.
	StoreyLeg(c cell.ID, level uint8, i int, onto uint8) (length, rise, width float32, ok bool)
	// StoreyHead is the head the StoreyLeg between c's ground and a storey of a neighbour's, or
	// between c's storey and a neighbour's ground, meets the ground at, and how much of the leg
	// is walked on the ground to it; false for no such leg.
	StoreyHead(c cell.ID, level uint8, i int, onto uint8) (at geom.Vec, run float32, ok bool)
	// StoreyInto appends to dst the places a walk from from, on c's level, passes on its way
	// into c's i-th neighbour on onto, the last where it is in; none where no node leads there.
	StoreyInto(c cell.ID, level uint8, from geom.Vec, i int, onto uint8,
		dst []geom.Vec) []geom.Vec
	// StoreyThrough appends to dst the places a walk from from to to passes along c's storey of
	// level, to the last.
	StoreyThrough(c cell.ID, level uint8, from, to geom.Vec, dst []geom.Vec) []geom.Vec
	// Way appends c's line, through the middle of the strip it is from its start to its end;
	// none for a cell of no such strip.
	Way(c cell.ID, dst []geom.Vec) []geom.Vec
	// Width is how long the stretch of edge c shares with its i-th neighbour is, metres, 0
	// where the two meet at a point.
	Width(c cell.ID, i int) float32
	// Feet are how far along c's Way from its start the stretch it shares with its i-th
	// neighbour lies beside it, the least and the greatest; zeros where c has no Way.
	Feet(c cell.ID, i int) (from, to float32)
	// Overlaid reports whether the roads' cells lie over the ground's own, a level's roads laid
	// as bands of their own.
	Overlaid() bool
	// Walled reports whether c is walled round, a building's: entered across the stretches it
	// shares with its neighbours alone, and walked round, with those sharing its sides as one, by
	// whoever crosses a cell under it.
	Walled(c cell.ID) bool
	// Barred reports whether a walled cell stands in the straight way from p to q, neither
	// within it.
	Barred(p, q geom.Vec) bool
	// Kerb is how much higher c's i-th neighbour stands than c at the stretch the two share,
	// metres, as the level tells it.
	Kerb(c cell.ID, i int) float32
	// Across is how long a walk across c is from the place at in it to where it goes out: the
	// stretch c shares with its out-th neighbour, at the place Leaves tells, or the place to
	// where out is -1; straight where the way keeps within c, else by its middle.
	Across(c cell.ID, at geom.Vec, out int, to geom.Vec) float32
	// Leaves is the place of the stretch c shares with its out-th neighbour a walk from the
	// place at in c leaves it by: the nearest, or the nearest c's middle where the straight way
	// to that leaves c.
	Leaves(c cell.ID, at geom.Vec, out int) geom.Vec
	// Rise is how steep the step from from to its neighbour to is at its steeper leg, from
	// from's middle to where it crosses the stretch the two share or on to to's; 0 for no step.
	Rise(from, to cell.ID) float32
	// Squares is how many columns and rows the squares the grid is indexed by have, each
	// CellSpan a side: a cell lies in the one its middle lies in.
	Squares() (cols, rows int)
	// SquareOf is the column and the row of the square c's middle lies in; false for no cell.
	SquareOf(c cell.ID) (x, y int, ok bool)
	// Centred is the numbers of the cells whose middles lie in the square at column x and row
	// y, least first, none off the index: the grid's own, never to be changed.
	Centred(x, y int) []uint32
	// Warm works out the walk from every cell to each of its neighbours on workers goroutines
	// at once, as a cell first asked works out its own, and returns once all are.
	Warm(workers int)
	// WriteWalks writes the walk from every cell to each of its neighbours, each worked out where
	// it is not yet, for ReadWalks to read in another run over the same cells.
	WriteWalks(w io.Writer) error
	// ReadWalks reads the walks WriteWalks wrote over the same cells, each then worked out; walks
	// of other cells or heights, or worked out otherwise, are refused and none read.
	ReadWalks(r io.Reader) error
	// Retell lays the cells of the map's roads anew as cells gives them, the level's as a bake
	// over other roads would keep them, with the storeys of them all, and reports the cells
	// changed: a road's cell lying as one held keeps its number, the others take numbers kept
	// free for them.
	Retell(cells []mapfile.Cell, storeys []mapfile.Storey) ([]cell.ID, error)
	// Retold counts the times the roads' cells were laid anew; a number whose cell lies no more
	// (KindOf false) may hold another's after the next.
	Retold() uint64
}

// MappedOf is g as a grid a map laid, or the one a grid wrapping it says it is (a board's read,
// Mapped()); false for a lattice.
func MappedOf(g Grid) (Mapped, bool) {
	switch m := g.(type) {
	case Mapped:
		return m, true
	case interface{ Mapped() (Mapped, bool) }:
		return m.Mapped()
	}
	return nil, false
}
