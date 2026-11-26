package grids

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"runtime"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Mosaic is a grid of a map's own cells round points, read from a level's tiles: each cell a
// polygon of its own numbered as the level numbers it, found at a place through squares of
// IndexSide, which are an index alone. A cell's neighbours are the level's, in its order.
type Mosaic struct {
	width, height float32
	level         *mapfile.File
	anchors       []geom.Vec
	boxes         []geom.AABB
	kinds         []uint8
	// by cell the first of its rings, by ring one past its last corner: a cell's rings run
	// from rings[c] to rings[c+1]
	rings   []uint32
	ends    []uint32
	corners []geom.Vec
	// by cell the first of its neighbours in nears; by neighbour, as nears has them, which of
	// its own neighbours the cell is (noBack where none) and the ends of the edge the two share
	near    []uint32
	nears   []uint32
	back    []uint8
	portals [][2]geom.Vec
	// the index: the squares row by row, the cells whose boxes meet each from squares[i] to
	// squares[i+1] in inSquare
	cols, rows int
	squares    []uint32
	inSquare   []uint32
	// the number of the cells, worked out as it is first asked for
	geometry     uint64
	geometryOnce sync.Once
}

// MosaicDirections is the most neighbours a cell of a Mosaic has.
const MosaicDirections = 32

// IndexSide is the side of a Mosaic's squares, world units: the index its cells are found by
// at a place, and the span a cell is told as.
const IndexSide = 32

// noBack is a neighbour's back where the cell is not among its own
const noBack = math.MaxUint8

// ReadMosaic is the grid of the cells the tiles of level keep, laid by the rules of the version
// rules, read on every processor at once; a level whose cells are not each numbered once, from
// zero on, is refused.
func ReadMosaic(level *mapfile.File, rules uint32) (*Mosaic, error) {
	side, ok := level.Tiled()
	if !ok {
		return nil, fmt.Errorf("board: a level in one piece keeps no cells")
	}
	boarded, err := level.Boarded(rules)
	if err != nil {
		return nil, err
	}
	if !boarded {
		return nil, fmt.Errorf("board: the level carries no board")
	}
	cols, rows := int(f32.Ceil(level.Width/side)), int(f32.Ceil(level.Height/side))
	tiles := make([][]mapfile.Cell, cols*rows)
	errs := make([]error, len(tiles))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				tiles[i], errs[i] = level.CellsOf(i%cols, i/cols, rules)
			}
		})
	}
	for i := range tiles {
		next <- i
	}
	close(next)
	wg.Wait()
	n := 0
	for i, t := range tiles {
		if errs[i] != nil {
			return nil, errs[i]
		}
		n += len(t)
	}
	all := make([]*mapfile.Cell, n)
	for _, t := range tiles {
		for k := range t {
			c := &t[k]
			if int(c.ID) >= n || all[c.ID] != nil {
				return nil, fmt.Errorf("board: the level's cell %d is out of its %d or twice",
					c.ID, n)
			}
			all[c.ID] = c
		}
	}
	m, err := newMosaic(all, level.Width, level.Height)
	if err != nil {
		return nil, err
	}
	m.level = level
	return m, nil
}

// NewMosaic is the grid of cells, each numbered by its place among them, over a map width by
// height.
func NewMosaic(cells []mapfile.Cell, width, height float32) (*Mosaic, error) {
	all := make([]*mapfile.Cell, len(cells))
	for i := range cells {
		if cells[i].ID != uint32(i) {
			return nil, fmt.Errorf("board: the cell numbered %d lies %d-th", cells[i].ID, i)
		}
		all[i] = &cells[i]
	}
	return newMosaic(all, width, height)
}

func newMosaic(all []*mapfile.Cell, width, height float32) (*Mosaic, error) {
	n := len(all)
	m := &Mosaic{width: width, height: height, anchors: make([]geom.Vec, n),
		boxes: make([]geom.AABB, n), kinds: make([]uint8, n), rings: make([]uint32, n+1),
		near: make([]uint32, n+1)}
	var rings, corners, nears int
	for _, c := range all {
		rings += len(c.Rings)
		for _, r := range c.Rings {
			corners += len(r)
		}
		if len(c.Neighbours) > MosaicDirections {
			return nil, fmt.Errorf("board: the level's cell %d has %d neighbours, more than %d",
				c.ID, len(c.Neighbours), MosaicDirections)
		}
		nears += len(c.Neighbours)
	}
	m.ends = make([]uint32, 0, rings)
	m.corners = make([]geom.Vec, 0, corners)
	m.nears = make([]uint32, 0, nears)
	m.portals = make([][2]geom.Vec, 0, nears)
	for i, c := range all {
		m.anchors[i], m.boxes[i], m.kinds[i] = c.Anchor, c.Box, c.Kind
		for _, r := range c.Rings {
			for _, k := range r {
				m.corners = append(m.corners, k.At)
			}
			m.ends = append(m.ends, uint32(len(m.corners)))
		}
		m.rings[i+1] = uint32(len(m.ends))
		for _, nb := range c.Neighbours {
			m.nears = append(m.nears, nb.ID)
			m.portals = append(m.portals, nb.Portal)
		}
		m.near[i+1] = uint32(len(m.nears))
	}
	m.backs()
	m.index()
	return m, nil
}

// backs finds, for every neighbour of every cell, which of the neighbour's own the cell is, on
// every processor at once
func (m *Mosaic) backs() {
	n := len(m.kinds)
	m.back = make([]uint8, len(m.nears))
	runs := runtime.GOMAXPROCS(0)
	size := (n + runs - 1) / runs
	var wg sync.WaitGroup
	for k := range runs {
		wg.Go(func() {
			for c := min(k*size, n); c < min((k+1)*size, n); c++ {
				for at := m.near[c]; at < m.near[c+1]; at++ {
					m.back[at] = m.backOf(uint32(c), m.nears[at])
				}
			}
		})
	}
	wg.Wait()
}

func (m *Mosaic) backOf(c, nb uint32) uint8 {
	if int(nb) >= len(m.kinds) {
		return noBack
	}
	for j, o := range m.nears[m.near[nb]:m.near[nb+1]] {
		if o == c {
			return uint8(j)
		}
	}
	return noBack
}

// index lists every cell in the squares its box meets
func (m *Mosaic) index() {
	m.cols = max(int(f32.Ceil(m.width/IndexSide)), 1)
	m.rows = max(int(f32.Ceil(m.height/IndexSide)), 1)
	m.squares = make([]uint32, m.cols*m.rows+1)
	for c := range m.boxes {
		x0, y0, x1, y1 := m.squaresOf(m.boxes[c])
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				m.squares[y*m.cols+x+1]++
			}
		}
	}
	for i := 1; i < len(m.squares); i++ {
		m.squares[i] += m.squares[i-1]
	}
	m.inSquare = make([]uint32, m.squares[len(m.squares)-1])
	fill := append([]uint32(nil), m.squares[:len(m.squares)-1]...)
	for c := range m.boxes {
		x0, y0, x1, y1 := m.squaresOf(m.boxes[c])
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				i := y*m.cols + x
				m.inSquare[fill[i]] = uint32(c)
				fill[i]++
			}
		}
	}
}

// the squares a box meets, clamped to the grid
func (m *Mosaic) squaresOf(b geom.AABB) (x0, y0, x1, y1 int) {
	at := func(v float32, n int) int {
		return min(max(int(math.Floor(float64(v/IndexSide))), 0), n-1)
	}
	return at(b.TopLeft.X, m.cols), at(b.TopLeft.Y, m.rows), at(b.BottomRight.X, m.cols),
		at(b.BottomRight.Y, m.rows)
}

// File is the level the grid's cells were read from; nil for a grid made of cells given.
func (m *Mosaic) File() *mapfile.File { return m.level }

// KindOf is c's kind as the map maker numbers it; false for no cell.
func (m *Mosaic) KindOf(c cell.ID) (uint8, bool) {
	if c >= cell.ID(len(m.kinds)) {
		return 0, false
	}
	return m.kinds[c], true
}

// Size is the map's width and height the cells lie over.
func (m *Mosaic) Size() (w, h float32) { return m.width, m.height }

func (m *Mosaic) Neighbors(c cell.ID) []cell.ID {
	if c >= cell.ID(len(m.kinds)) {
		return nil
	}
	out := make([]cell.ID, 0, m.near[c+1]-m.near[c])
	for _, n := range m.nears[m.near[c]:m.near[c+1]] {
		out = append(out, cell.ID(n))
	}
	return out
}

// Degree is how many neighbours the level gives c; 0 for no cell.
func (m *Mosaic) Degree(c cell.ID) int {
	if c >= cell.ID(len(m.kinds)) {
		return 0
	}
	return int(m.near[c+1] - m.near[c])
}

// Toward is c's i-th neighbour as the level lists them; false for no cell or past its Degree.
func (m *Mosaic) Toward(c cell.ID, i int) (cell.ID, bool) {
	at, ok := m.nearAt(c, i)
	if !ok {
		return 0, false
	}
	return cell.ID(m.nears[at]), true
}

// nearAt is where c's i-th neighbour lies in nears
func (m *Mosaic) nearAt(c cell.ID, i int) (uint32, bool) {
	if c >= cell.ID(len(m.kinds)) || i < 0 || i >= int(m.near[c+1]-m.near[c]) {
		return 0, false
	}
	return m.near[c] + uint32(i), true
}

func (m *Mosaic) Back(c cell.ID, i int) int {
	at, ok := m.nearAt(c, i)
	if !ok || m.back[at] == noBack {
		return -1
	}
	return int(m.back[at])
}

// StepOf is the way from c's anchor to its i-th neighbour's.
func (m *Mosaic) StepOf(c cell.ID, i int) geom.Vec {
	at, ok := m.nearAt(c, i)
	if !ok {
		return geom.Vec{}
	}
	return m.CellCenter(cell.ID(m.nears[at])).Sub(m.anchors[c])
}

// Portal is the ends of the longest stretch of edge c shares with its i-th neighbour, as the
// level keeps them.
func (m *Mosaic) Portal(c cell.ID, i int) (geom.Vec, geom.Vec) {
	at, ok := m.nearAt(c, i)
	if !ok {
		return geom.Vec{}, geom.Vec{}
	}
	return m.portals[at][0], m.portals[at][1]
}

func (m *Mosaic) Directions() int { return MosaicDirections }

// CellCenter is c's anchor, the least of its points of the map's.
func (m *Mosaic) CellCenter(c cell.ID) geom.Vec {
	if c >= cell.ID(len(m.anchors)) {
		return geom.Vec{}
	}
	return m.anchors[c]
}

// CellAt is the cell whose outline holds pos, one alone on an edge two share; where none does,
// as a crumb between two outlines may, the cell of the nearest anchor among those whose boxes
// hold it; false off the map.
func (m *Mosaic) CellAt(pos geom.Vec) (cell.ID, bool) {
	if pos.X < 0 || pos.Y < 0 || pos.X >= m.width || pos.Y >= m.height {
		return 0, false
	}
	x, y := int(pos.X/IndexSide), int(pos.Y/IndexSide)
	i := min(y, m.rows-1)*m.cols + min(x, m.cols-1)
	best, near := -1, float32(math.MaxFloat32)
	for _, c := range m.inSquare[m.squares[i]:m.squares[i+1]] {
		if !holds(m.boxes[c], pos) {
			continue
		}
		if m.inside(c, pos) {
			return cell.ID(c), true
		}
		if d := m.anchors[c].Sub(pos); d.X*d.X+d.Y*d.Y < near {
			best, near = int(c), d.X*d.X+d.Y*d.Y
		}
	}
	if best < 0 {
		return 0, false
	}
	return cell.ID(best), true
}

func holds(b geom.AABB, p geom.Vec) bool {
	return p.X >= b.TopLeft.X && p.X <= b.BottomRight.X && p.Y >= b.TopLeft.Y &&
		p.Y <= b.BottomRight.Y
}

// inside reports whether p lies within c's rings, each crossed by a ray towards +x
func (m *Mosaic) inside(c uint32, p geom.Vec) bool {
	in := false
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		ring := m.corners[first:end]
		j := len(ring) - 1
		for i := range ring {
			a, b := ring[i], ring[j]
			if (a.Y > p.Y) != (b.Y > p.Y) &&
				p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
				in = !in
			}
			j = i
		}
		first = end
	}
	return in
}

// NeighborCost is how far apart the anchors of a and b lie.
func (m *Mosaic) NeighborCost(a, b cell.ID) float64 { return m.Distance(a, b) }

// Distance is how far apart the anchors of a and b lie.
func (m *Mosaic) Distance(a, b cell.ID) float64 {
	d := m.CellCenter(a).Sub(m.CellCenter(b))
	return math.Hypot(float64(d.X), float64(d.Y))
}

// CellSpan is the side of the index's squares, no cell's size.
func (m *Mosaic) CellSpan() float32 { return IndexSide }

// CellBounds is the index's square, no cell's.
func (m *Mosaic) CellBounds() (w, h float32) { return IndexSide, IndexSide }

// CellOutline appends c's outline, the first ring of its first piece.
func (m *Mosaic) CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec {
	if c >= cell.ID(len(m.kinds)) || m.rings[c] == m.rings[c+1] {
		return dst
	}
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	return append(dst, m.corners[first:m.ends[m.rings[c]]]...)
}

// Rings calls fn with each ring of c's outline, round each of its pieces and each of its holes;
// fn keeps none of them.
func (m *Mosaic) Rings(c cell.ID, fn func(ring []geom.Vec)) {
	if c >= cell.ID(len(m.kinds)) {
		return
	}
	first := uint32(0)
	if r := m.rings[c]; r > 0 {
		first = m.ends[r-1]
	}
	for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
		fn(m.corners[first:end])
		first = end
	}
}

// Geometry is a number of the cells, of their kinds, anchors, boxes, outlines and neighbours,
// the same on every run for the same cells.
func (m *Mosaic) Geometry() uint64 {
	m.geometryOnce.Do(func() {
		n := len(m.kinds)
		size := (n + geometryRuns - 1) / geometryRuns
		var runs [geometryRuns]uint64
		next := make(chan int)
		var wg sync.WaitGroup
		for range runtime.GOMAXPROCS(0) {
			wg.Go(func() {
				for k := range next {
					runs[k] = m.geometryOf(min(k*size, n), min((k+1)*size, n))
				}
			})
		}
		for k := range runs {
			next <- k
		}
		close(next)
		wg.Wait()
		h := fnv.New64a()
		var buf []byte
		buf = binary.LittleEndian.AppendUint64(buf, uint64(n))
		for _, r := range runs {
			buf = binary.LittleEndian.AppendUint64(buf, r)
		}
		h.Write(buf)
		m.geometry = h.Sum64()
	})
	return m.geometry
}

// the runs of cells, by their numbers, the geometry is worked out over apart: as many whatever
// the processors, so the number is the same on every machine
const geometryRuns = 256

// geometryOf is a number of the cells from one up to another
func (m *Mosaic) geometryOf(from, to int) uint64 {
	h := fnv.New64a()
	buf := make([]byte, 0, 1<<14)
	put := func(v uint32) {
		if len(buf)+4 > cap(buf) {
			h.Write(buf)
			buf = buf[:0]
		}
		buf = binary.LittleEndian.AppendUint32(buf, v)
	}
	vec := func(v geom.Vec) {
		put(math.Float32bits(v.X))
		put(math.Float32bits(v.Y))
	}
	for c := from; c < to; c++ {
		put(uint32(m.kinds[c]))
		vec(m.anchors[c])
		vec(m.boxes[c].TopLeft)
		vec(m.boxes[c].BottomRight)
		put(m.rings[c+1] - m.rings[c])
		m.Rings(cell.ID(c), func(ring []geom.Vec) {
			put(uint32(len(ring)))
			for _, k := range ring {
				vec(k)
			}
		})
		put(m.near[c+1] - m.near[c])
		for _, n := range m.nears[m.near[c]:m.near[c+1]] {
			put(n)
		}
	}
	h.Write(buf)
	return h.Sum64()
}

// CellBoxes appends the box round c.
func (m *Mosaic) CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB {
	if c >= cell.ID(len(m.boxes)) {
		return dst
	}
	return append(dst, m.boxes[c])
}

// CellsUnder calls fn for every cell whose box meets box, each once: from the first square
// both boxes meet.
func (m *Mosaic) CellsUnder(box geom.AABB, fn func(c cell.ID)) {
	x0, y0, x1, y1 := m.squaresOf(box)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			i := y*m.cols + x
			for _, c := range m.inSquare[m.squares[i]:m.squares[i+1]] {
				b := m.boxes[c]
				if b.TopLeft.X > box.BottomRight.X || b.BottomRight.X < box.TopLeft.X ||
					b.TopLeft.Y > box.BottomRight.Y || b.BottomRight.Y < box.TopLeft.Y {
					continue
				}
				cx, cy, _, _ := m.squaresOf(b)
				if max(cx, x0) == x && max(cy, y0) == y {
					fn(cell.ID(c))
				}
			}
		}
	}
}

func (m *Mosaic) EachCell(fn func(c cell.ID)) {
	for c := range m.kinds {
		fn(cell.ID(c))
	}
}

// Ordinal is c itself.
func (m *Mosaic) Ordinal(c cell.ID) (int, bool) { return int(c), c < cell.ID(len(m.kinds)) }

func (m *Mosaic) CellCount() int { return len(m.kinds) }
