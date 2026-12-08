package grids

import (
	"fmt"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// Square is a grid of Width x Height square cells with 8-directional neighbors;
// a diagonal step costs √2 of an orthogonal one. Its ids count row by row.
type Square struct {
	Width, Height uint32
	CellSize      uint32
	WrapX, WrapY  bool
}

// NewSquare is a square grid of width x height cells cellSize wide, wrapping along no axis.
func NewSquare(width, height, cellSize uint32) *Square {
	return &Square{Width: width, Height: height, CellSize: cellSize}
}

func (g *Square) idAt(x, y uint32) cell.ID {
	return cell.ID(uint64(y)*uint64(g.Width) + uint64(x))
}

// a division of 32 bits where the id has no more: several times quicker than one of 64
func (g *Square) cellXY(c cell.ID) (x, y uint32) {
	if c <= math.MaxUint32 {
		return uint32(c) % g.Width, uint32(c) / g.Width
	}
	return uint32(uint64(c) % uint64(g.Width)), uint32(uint64(c) / uint64(g.Width))
}

// x, y as At has them: no folding where both lie on the grid
func (g *Square) on(x, y int64) (cell.ID, bool) {
	if x >= 0 && x < int64(g.Width) && y >= 0 && y < int64(g.Height) {
		return g.idAt(uint32(x), uint32(y)), true
	}
	return 0, false
}

// Fold is the cell at column x, row y, folded across a wrapping seam; false off an axis that does
// not wrap.
func (g *Square) Fold(x, y int64) (cell.ID, bool) {
	fx, okX := foldAxis(x, int64(g.Width), g.WrapX)
	fy, okY := foldAxis(y, int64(g.Height), g.WrapY)
	if !okX || !okY {
		return 0, false
	}
	return g.idAt(uint32(fx), uint32(fy)), true
}

// Toward is c's neighbour in the i-th of squareDirs, across a seam where the grid wraps; false
// off the grid or past the directions.
func (g *Square) Toward(c cell.ID, i int) (cell.ID, bool) {
	if i < 0 || i >= len(squareDirs) {
		return 0, false
	}
	x, y := g.cellXY(c)
	nx, ny := int64(x)+squareDirs[i][0], int64(y)+squareDirs[i][1]
	if n, ok := g.on(nx, ny); ok {
		return n, true
	}
	return g.Fold(nx, ny)
}

// north, south, west, east, then north-west, north-east, south-west, south-east; y runs down the
// screen
var squareDirs = [8][2]int64{
	{0, -1}, {0, 1}, {-1, 0}, {1, 0},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

var (
	squareBack   = [8]int{1, 0, 3, 2, 7, 6, 5, 4}
	squareFlanks = [8][2]int{4: {0, 2}, 5: {0, 3}, 6: {1, 2}, 7: {1, 3}}
)

func (g *Square) Directions() int { return len(squareDirs) }

// Degree is every direction's; Toward answers false for one off the grid.
func (g *Square) Degree(cell.ID) int { return len(squareDirs) }

func (g *Square) Back(_ cell.ID, i int) int {
	if i < 0 || i >= len(squareDirs) {
		return -1
	}
	return squareBack[i]
}

func (g *Square) StepOf(_ cell.ID, i int) geom.Vec { return g.Step(i) }

// the corners of CellOutline each of squareDirs leaves by: an edge's two, a corner's one twice
var squarePortals = [8][2]int{{0, 1}, {2, 3}, {3, 0}, {1, 2}, {0, 0}, {1, 1}, {3, 3}, {2, 2}}

// Portal is the ends of the edge direction i crosses, as CellOutline has them, or the corner it
// passes twice.
func (g *Square) Portal(c cell.ID, i int) (geom.Vec, geom.Vec) {
	corners := g.corners(c)
	return corners[squarePortals[i][0]], corners[squarePortals[i][1]]
}

// PassageWidth has no bound: what narrows a step on a lattice is a band along it.
func (g *Square) PassageWidth(cell.ID, int) float32 { return f32.Inf(1) }

// Through is to alone: a lattice's cells are walked straight from middle to middle.
func (g *Square) Through(_ cell.ID, _ geom.Vec, _ int, to geom.Vec, dst []geom.Vec) []geom.Vec {
	return append(dst, to)
}

// Into is the neighbour's middle: a lattice's cells are walked from middle to middle.
func (g *Square) Into(c cell.ID, _ geom.Vec, i int, dst []geom.Vec) []geom.Vec {
	if n, ok := g.Toward(c, i); ok {
		return append(dst, g.CellCenter(n))
	}
	return dst
}

func (g *Square) Opposite(i int) int { return squareBack[i] }

func (g *Square) Offset(i int) (int, int) { return int(squareDirs[i][0]), int(squareDirs[i][1]) }

func (g *Square) Step(i int) geom.Vec {
	s := float32(g.CellSize)
	return geom.NewVec(float32(squareDirs[i][0])*s, float32(squareDirs[i][1])*s)
}

func (g *Square) Corner(i int) bool { return i >= 4 }

func (g *Square) Flanks(i int) (int, int, bool) {
	if i < 4 {
		return 0, 0, false
	}
	return squareFlanks[i][0], squareFlanks[i][1], true
}

func (g *Square) Neighbors(c cell.ID) []cell.ID {
	x, y := g.cellXY(c)
	out := make([]cell.ID, 0, 8)
	for _, d := range squareDirs {
		nx, okX := foldAxis(int64(x)+d[0], int64(g.Width), g.WrapX)
		ny, okY := foldAxis(int64(y)+d[1], int64(g.Height), g.WrapY)
		if !okX || !okY {
			continue
		}
		out = append(out, g.idAt(uint32(nx), uint32(ny)))
	}
	return out
}

func (g *Square) CellCenter(c cell.ID) geom.Vec {
	x, y := g.cellXY(c)
	half := float32(g.CellSize) / 2
	return geom.NewVec(float32(x)*float32(g.CellSize)+half, float32(y)*float32(g.CellSize)+half)
}

func (g *Square) CellAt(pos geom.Vec) (cell.ID, bool) {
	if g.CellSize == 0 {
		return 0, false
	}
	x, okX := foldAxis(int64(f32.Floor(pos.X/float32(g.CellSize))), int64(g.Width), g.WrapX)
	y, okY := foldAxis(int64(f32.Floor(pos.Y/float32(g.CellSize))), int64(g.Height), g.WrapY)
	if !okX || !okY {
		return 0, false
	}
	return g.idAt(uint32(x), uint32(y)), true
}

func (g *Square) CellSpan() float32 { return float32(g.CellSize) }

func (g *Square) CellBounds() (w, h float32) { return float32(g.CellSize), float32(g.CellSize) }

func (g *Square) CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec {
	corners := g.corners(c)
	return append(dst, corners[:]...)
}

func (g *Square) corners(c cell.ID) [4]geom.Vec {
	x, y := g.cellXY(c)
	size := float32(g.CellSize)
	x0, y0 := float32(x)*size, float32(y)*size
	return [4]geom.Vec{
		geom.NewVec(x0, y0),
		geom.NewVec(x0+size, y0),
		geom.NewVec(x0+size, y0+size),
		geom.NewVec(x0, y0+size),
	}
}

// CellsUnder walks the columns and rows the box touches, edges included, each cell once however
// far the box reaches round a wrapping axis.
func (g *Square) CellsUnder(box geom.AABB, fn func(c cell.ID)) {
	if g.CellSize == 0 {
		return
	}
	size := float32(g.CellSize)
	x0, x1, okX := spanOf(box.TopLeft.X, box.BottomRight.X, size, g.Width, g.WrapX)
	y0, y1, okY := spanOf(box.TopLeft.Y, box.BottomRight.Y, size, g.Height, g.WrapY)
	if !okX || !okY {
		return
	}
	for y := y0; y <= y1; y++ {
		fy, _ := foldAxis(y, int64(g.Height), g.WrapY)
		for x := x0; x <= x1; x++ {
			fx, _ := foldAxis(x, int64(g.Width), g.WrapX)
			fn(g.idAt(uint32(fx), uint32(fy)))
		}
	}
}

// in float64, where eps still counts against a float32 edge lying on a cell's
func spanOf(a, b, size float32, n uint32, wraps bool) (lo, hi int64, ok bool) {
	const eps = 1e-9
	lo = int64(math.Floor((float64(a) - eps) / float64(size)))
	hi = int64(math.Floor((float64(b) + eps) / float64(size)))
	if wraps {
		return lo, min(hi, lo+int64(n)-1), true
	}
	lo, hi = max(lo, 0), min(hi, int64(n)-1)
	return lo, hi, lo <= hi
}

// CellBoxes is the cell's own square.
func (g *Square) CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB {
	x, y := g.cellXY(c)
	size := float32(g.CellSize)
	topLeft := geom.NewVec(float32(x)*size, float32(y)*size)
	return append(dst, geom.NewAABB(topLeft, geom.NewVec(topLeft.X+size, topLeft.Y+size)))
}

func (g *Square) EachCell(fn func(c cell.ID)) {
	for y := uint32(0); y < g.Height; y++ {
		for x := uint32(0); x < g.Width; x++ {
			fn(g.idAt(x, y))
		}
	}
}

// SetWrap sets the axes the grid wraps along.
func (g *Square) SetWrap(x, y bool) { g.WrapX, g.WrapY = x, y }

func (g *Square) Ordinal(c cell.ID) (int, bool) {
	x, y := g.cellXY(c)
	if x >= g.Width || y >= g.Height {
		return 0, false
	}
	return int(y)*int(g.Width) + int(x), true
}

func (g *Square) CellCount() int { return int(g.Width) * int(g.Height) }

func (g *Square) Coords(c cell.ID) (uint32, uint32, bool) {
	x, y := g.cellXY(c)
	return x, y, x < g.Width && y < g.Height
}

func (g *Square) At(col, row uint32) cell.ID {
	x, okX := foldAxis(int64(col), int64(g.Width), g.WrapX)
	y, okY := foldAxis(int64(row), int64(g.Height), g.WrapY)
	if !okX || !okY {
		panic(fmt.Sprintf("board: no cell at (%d, %d)", col, row))
	}
	return g.idAt(uint32(x), uint32(y))
}

func (g *Square) dxdy(a, b cell.ID) (dx, dy float64) {
	ax, ay := g.cellXY(a)
	bx, by := g.cellXY(b)
	width, height := uint32(0), uint32(0)
	if g.WrapX {
		width = g.Width
	}
	if g.WrapY {
		height = g.Height
	}
	return float64(wrapDistance1D(ax, bx, width)), float64(wrapDistance1D(ay, by, height))
}

// NeighborCost is 1 for an orthogonal step, √2 for a diagonal one.
func (g *Square) NeighborCost(a, b cell.ID) float64 {
	dx, dy := g.dxdy(a, b)
	return math.Sqrt(dx*dx + dy*dy)
}

// Distance is octile distance.
func (g *Square) Distance(a, b cell.ID) float64 {
	dx, dy := g.dxdy(a, b)
	if dx < dy {
		dx, dy = dy, dx
	}
	return dx + (math.Sqrt2-1)*dy
}

// DiagonalNeighbors returns the two cells flanking the corner between a and its diagonal b.
func (g *Square) DiagonalNeighbors(a, b cell.ID) (c1, c2 cell.ID, ok bool) {
	ax, ay := g.cellXY(a)
	bx, by := g.cellXY(b)
	dx := axisDelta(ax, bx, g.Width, g.WrapX)
	dy := axisDelta(ay, by, g.Height, g.WrapY)
	if dx == 0 || dy == 0 {
		return 0, 0, false
	}
	x1, y2 := wrapModI64(int64(ax)+dx, int64(g.Width)), wrapModI64(int64(ay)+dy, int64(g.Height))
	var ok1, ok2 bool
	if c1, ok1 = g.on(x1, int64(ay)); !ok1 {
		c1 = g.At(uint32(x1), ay)
	}
	if c2, ok2 = g.on(int64(ax), y2); !ok2 {
		c2 = g.At(ax, uint32(y2))
	}
	return c1, c2, true
}

func axisDelta(a, b, size uint32, wraps bool) int64 {
	if a == b {
		return 0
	}
	if !wraps {
		if b > a {
			return 1
		}
		return -1
	}
	if wrapModI64(int64(b)-int64(a), int64(size)) == 1 {
		return 1
	}
	return -1
}

func absDiffU32(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

// size 0 never wraps
func wrapDistance1D(a, b, size uint32) uint32 {
	d := absDiffU32(a, b)
	if size == 0 {
		return d
	}
	if alt := size - d; alt < d {
		return alt
	}
	return d
}

func wrapModI64(v, m int64) int64 {
	if v >= 0 && v < m {
		return v
	}
	v %= m
	if v < 0 {
		v += m
	}
	return v
}
