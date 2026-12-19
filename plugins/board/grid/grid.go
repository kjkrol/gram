package grid

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// Grid abstracts a board's topology (square, hex, a map's own cells) behind neighbour, place,
// distance and outline queries: what every grid answers, a lattice's shared directions apart
// (Lattice).
type Grid interface {
	Neighbors(c cell.ID) []cell.ID
	// Degree is how many neighbours c has, Toward's i below it: a lattice's every direction, a
	// cell of a map its own.
	Degree(c cell.ID) int
	// Toward is c's i-th neighbour, across a seam where the grid wraps; false off the grid or
	// past c's Degree.
	Toward(c cell.ID, i int) (cell.ID, bool)
	// Back is which neighbour c is of its i-th: Toward(Toward(c, i), Back(c, i)) is c. It is -1
	// past c's Degree, and where c is not among the neighbour's own.
	Back(c cell.ID, i int) int
	// StepOf is the way from c's middle to its i-th neighbour's, in world units, the same across
	// a seam where the grid wraps.
	StepOf(c cell.ID, i int) geom.Vec
	// Portal is the two ends of the edge c shares with its i-th neighbour, one point twice where
	// the two meet at a corner alone.
	Portal(c cell.ID, i int) (a, b geom.Vec)
	// PassageWidth is how wide the way from c to its i-th neighbour is, in world units: a
	// lattice's has no bound.
	PassageWidth(c cell.ID, i int) float32
	// Through appends to dst the places a walk from from, a place in c, passes on its way to to,
	// a place in c's i-th neighbour, to the last; with i under 0 it walks within c. A lattice's
	// walk is to alone.
	Through(c cell.ID, from geom.Vec, i int, to geom.Vec, dst []geom.Vec) []geom.Vec
	// Into appends to dst the places a walk on its way from from, a place in c, passes into c's
	// i-th neighbour, the last where it is in: a lattice's is the neighbour's middle.
	Into(c cell.ID, from geom.Vec, i int, dst []geom.Vec) []geom.Vec
	// Directions is the most neighbours a cell of the grid has, every Degree at most it, but
	// where rooms hang on a lattice: the lattice's there, their ways and its doors past them.
	Directions() int
	CellCenter(c cell.ID) geom.Vec
	CellAt(pos geom.Vec) (cell.ID, bool)
	// NeighborCost is the geometric step cost from a to its neighbor b.
	NeighborCost(a, b cell.ID) float64
	// Distance must never overestimate the true cost — it's the pathfinding heuristic.
	Distance(a, b cell.ID) float64
	// CellSpan is the world-space side length of one cell; on a grid of a map's own cells the
	// side of the squares it is indexed by, no cell's size.
	CellSpan() float32
	// CellBounds is the width and height of the rectangle round one cell; on a grid of a map's
	// own cells the square it is indexed by, no cell's.
	CellBounds() (w, h float32)
	// CellOutline appends to dst the corners of c, in order round the cell.
	CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec
	// CellBoxes appends to dst boxes that together cover c, exactly or from outside.
	CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB
	// CellsUnder calls fn for every cell the box touches, each once.
	CellsUnder(box geom.AABB, fn func(c cell.ID))
	// EachCell calls fn for every cell of the grid.
	EachCell(fn func(c cell.ID))
	// Ordinal is c's index in a table with one slot per cell, below CellCount; false for no cell.
	Ordinal(c cell.ID) (int, bool)
	// CellCount is how many cells the grid has.
	CellCount() int
}

// Lattice is a grid whose cells all have their neighbours in the same directions, in columns and
// rows: the square grid and the hex one. What only such a grid can answer is its: a direction's
// way back, offset and step wherever it starts, its corners, the coordinates.
type Lattice interface {
	Grid
	// Opposite is the direction back from the neighbour in direction i.
	Opposite(i int) int
	// Offset is direction i as a pair the same wherever it starts: a square grid's step in
	// At's coordinates, a hex one's along its axes (grid.Direction finds i by it).
	Offset(i int) (da, db int)
	// Step is the way from a cell's middle to its neighbour's in direction i, in world units.
	Step(i int) geom.Vec
	// Corner reports whether direction i leaves the cell through a corner, not across an edge.
	Corner(i int) bool
	// Flanks are the edge directions either side of corner direction i; false for an edge one.
	Flanks(i int) (a, b int, ok bool)
	// DiagonalNeighbors returns the two cells flanking the corner between a and its diagonal b.
	DiagonalNeighbors(a, b cell.ID) (c1, c2 cell.ID, ok bool)
	// At is the cell at grid coordinates (a column and a row), wrapped where the grid
	// wraps; one off a closed axis panics by its coordinates.
	At(a, b uint32) cell.ID
	// Coords inverts At: c's grid coordinates (a column and a row).
	Coords(c cell.ID) (a, b uint32, ok bool)
}

// LatticeOf is g as a Lattice, or the one a grid wrapping it says it is (a board's read,
// Lattice()); false for a grid whose cells are each of their own, a map's.
func LatticeOf(g Grid) (Lattice, bool) {
	switch l := g.(type) {
	case Lattice:
		return l, true
	case interface{ Lattice() (Lattice, bool) }:
		return l.Lattice()
	}
	return nil, false
}
