package grids

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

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
	middles       []geom.Vec
	heights       []float32
	boxes         []geom.AABB
	kinds         []uint8
	// by cell whether it is a road's lying over the ground's own cells, a level's roads laid as
	// bands of their own, and whether the level's are
	over     []bool
	overlaid bool
	// by cell the first of its line's places in ways
	way  []uint32
	ways []geom.Vec
	// by cell the first of its rings, by ring one past its last corner: a cell's rings run
	// from rings[c] to rings[c+1]
	rings   []uint32
	ends    []uint32
	corners []geom.Vec
	// by corner, the ground's height there on its cell's side
	cornerHeights []float32
	// by cell the first of its neighbours in nears; by neighbour, as nears has them, which of
	// its own neighbours the cell is (noBack where none) and the ends of the edge the two share
	near    []uint32
	nears   []uint32
	back    []uint8
	portals [][2]geom.Vec
	// by neighbour, as nears has them, how much higher it stands than the cell at their stretch
	kerbs  []float32
	widths []float32
	feet   [][2]float32
	// by neighbour, as nears has them, how long the walk from the cell's middle to its is, its
	// float's bits, and where in corners the stretch the two share begins and ends, the first
	// in the high half; by cell whether its neighbours' are worked out: each as a cell is
	// first asked for
	runs           []atomic.Uint32
	stretches      []atomic.Uint64
	ran, stretched []atomic.Bool
	// by neighbour, as nears has them, how steep the walk from the cell's middle to its is at
	// its steeper leg, its float's bits: worked out with runs
	rises []atomic.Uint32
	// the index: the squares row by row, the cells whose boxes meet each from squares[i] to
	// squares[i+1] in inSquare
	cols, rows int
	squares    []uint32
	inSquare   []uint32
	// the cells by the square of the index their middles lie in, row by row: a square's from
	// centred[i] to centred[i+1] in middled, least first
	centred []uint32
	middled []uint32
	// the number of the cells, worked out as it is first asked for
	geometry     uint64
	geometryOnce sync.Once
	// the places asked for lately and the cells found there: a unit's place is asked for by
	// several passes a tick, and a unit standing asks for one place tick after tick
	asked     [askedSlots]asked
	askedLock sync.Mutex
	// by square, its cells' edges a place in it is told by, made as one is first asked for
	bands []atomic.Pointer[band]
	// by cell the first of its storeys in storeys, the level's where it keeps them, by level
	storeyAt []uint32
	storeys  []mapfile.Storey
	storey   storeyed
}

// band is the edges of the rings of a square's cells, the cells as the index lists them, that
// run across its rows: the only edges a ray towards +x from a place in it may cross. A cell's
// edges run from first[k] to first[k+1], an edge from its first corner to its second, kept
// together as the corners lie apart.
type band struct {
	first []uint32
	edges [][2]geom.Vec
}

// askedSlots is how many places a Mosaic keeps the cells found at, by askedBits of a hash of
// the place
const (
	askedBits  = 13
	askedSlots = 1 << askedBits
)

// asked is a place, by its bits, and the cell found there, if one is
type asked struct {
	x, y   uint32
	cell   uint32
	ok     bool
	filled bool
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
	if err := m.readStoreys(rules); err != nil {
		return nil, err
	}
	return m, nil
}

// readStoreys reads the storeys of the cells where the level keeps them, each of a cell of
// the grid's and of a level no other of the cell's is
func (m *Mosaic) readStoreys(rules uint32) error {
	kept, _, err := m.level.StoreysKept()
	if err != nil || !kept {
		return err
	}
	side, _ := m.level.Tiled()
	side *= 1 << mapfile.Overview
	cols, rows := int(f32.Ceil(m.width/side)), int(f32.Ceil(m.height/side))
	n := len(m.kinds)
	for i := range cols * rows {
		ss, err := m.level.StoreysOf(i%cols, i/cols, rules)
		if err != nil {
			return err
		}
		for _, s := range ss {
			if int(s.Cell) >= n {
				return fmt.Errorf("board: a storey of the cell %d, of the level's %d", s.Cell,
					n)
			}
		}
		m.storeys = append(m.storeys, ss...)
	}
	slices.SortStableFunc(m.storeys, func(a, b mapfile.Storey) int {
		return cmp.Or(cmp.Compare(a.Cell, b.Cell), cmp.Compare(a.Level, b.Level))
	})
	m.storeyAt = make([]uint32, n+1)
	for k, s := range m.storeys {
		if k > 0 && m.storeys[k-1].Cell == s.Cell && m.storeys[k-1].Level == s.Level {
			return fmt.Errorf("board: two storeys of the cell %d at the level %d", s.Cell,
				s.Level)
		}
		m.storeyAt[s.Cell+1]++
	}
	for c := range n {
		m.storeyAt[c+1] += m.storeyAt[c]
	}
	m.laid()
	return nil
}

// Storeys are c's storeys as the level keeps them, by their levels, the lowest first: the
// grid's own, never to be changed; none where the level keeps none.
func (m *Mosaic) Storeys(c cell.ID) []mapfile.Storey {
	if m.storeyAt == nil || c >= cell.ID(len(m.kinds)) {
		return nil
	}
	return m.storeys[m.storeyAt[c]:m.storeyAt[c+1]:m.storeyAt[c+1]]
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
		near: make([]uint32, n+1), over: make([]bool, n)}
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
	m.cornerHeights = make([]float32, 0, corners)
	m.nears = make([]uint32, 0, nears)
	m.portals = make([][2]geom.Vec, 0, nears)
	m.kerbs = make([]float32, 0, nears)
	for i, c := range all {
		m.anchors[i], m.boxes[i], m.kinds[i] = c.Anchor, c.Box, c.Kind
		for _, r := range c.Rings {
			for _, k := range r {
				m.corners = append(m.corners, k.At)
				m.cornerHeights = append(m.cornerHeights, k.Height)
			}
			m.ends = append(m.ends, uint32(len(m.corners)))
		}
		m.rings[i+1] = uint32(len(m.ends))
		for _, nb := range c.Neighbours {
			m.nears = append(m.nears, nb.ID)
			m.portals = append(m.portals, nb.Portal)
			m.kerbs = append(m.kerbs, nb.Kerb)
		}
		m.near[i+1] = uint32(len(m.nears))
	}
	m.passages(all)
	m.backs()
	m.runs, m.stretches = make([]atomic.Uint32, len(m.nears)), make([]atomic.Uint64, len(m.nears))
	m.rises = make([]atomic.Uint32, len(m.nears))
	m.ran, m.stretched = make([]atomic.Bool, n), make([]atomic.Bool, n)
	m.index()
	m.centre()
	m.overlay(all)
	return m, nil
}

// overlay marks the roads' cells lying over the ground's own: a level's whose first road's cell
// has its middle within a cell of no road
func (m *Mosaic) overlay(all []*mapfile.Cell) {
	road := func(c *mapfile.Cell) bool { return c.Stretch >= 0 || c.Junction >= 0 }
	first := slices.IndexFunc(all, road)
	if first < 0 {
		return
	}
	p := all[first].Middle
	if p.X < 0 || p.Y < 0 || p.X >= m.width || p.Y >= m.height {
		return
	}
	x, y := int(p.X/IndexSide), int(p.Y/IndexSide)
	i := min(y, m.rows-1)*m.cols + min(x, m.cols-1)
	for _, c := range m.inSquare[m.squares[i]:m.squares[i+1]] {
		if !road(all[c]) && holds(m.boxes[c], p) && m.within(cell.ID(c), p) {
			m.overlaid = true
			break
		}
	}
	if !m.overlaid {
		return
	}
	for i, c := range all {
		m.over[i] = road(c)
	}
}

// Overlaid reports whether the roads' cells lie over the ground's own, a level's roads laid as
// bands of their own.
func (m *Mosaic) Overlaid() bool { return m.overlaid }

// Kerb is how much higher c's i-th neighbour stands than c at the stretch the two share,
// metres, as the level tells it.
func (m *Mosaic) Kerb(c cell.ID, i int) float32 {
	at, ok := m.nearAt(c, i)
	if !ok {
		return 0
	}
	return m.kerbs[at]
}

// passages keeps what the level tells of the way through each cell: its middle, its line, and
// how wide each stretch it shares with a neighbour is and where along the line it lies
func (m *Mosaic) passages(all []*mapfile.Cell) {
	n, lines := len(all), 0
	for _, c := range all {
		lines += len(c.Way)
	}
	m.middles = make([]geom.Vec, n)
	m.heights = make([]float32, n)
	m.way = make([]uint32, n+1)
	m.ways = make([]geom.Vec, 0, lines)
	m.widths = make([]float32, 0, len(m.nears))
	m.feet = make([][2]float32, 0, len(m.nears))
	for i, c := range all {
		m.middles[i], m.heights[i] = c.Middle, c.Height
		m.ways = append(m.ways, c.Way...)
		m.way[i+1] = uint32(len(m.ways))
		for _, nb := range c.Neighbours {
			m.widths = append(m.widths, nb.Width)
			m.feet = append(m.feet, nb.Feet)
		}
	}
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
	m.bands = make([]atomic.Pointer[band], m.cols*m.rows)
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

// centre lists every cell in the square of the index its middle lies in, by a count of each
// square's first
func (m *Mosaic) centre() {
	m.centred = make([]uint32, m.cols*m.rows+1)
	for _, v := range m.middles {
		x, y := m.squareAt(v)
		m.centred[y*m.cols+x+1]++
	}
	for i := 1; i < len(m.centred); i++ {
		m.centred[i] += m.centred[i-1]
	}
	m.middled = make([]uint32, len(m.middles))
	fill := append([]uint32(nil), m.centred[:len(m.centred)-1]...)
	for c, v := range m.middles {
		x, y := m.squareAt(v)
		i := y*m.cols + x
		m.middled[fill[i]] = uint32(c)
		fill[i]++
	}
}

// squareAt is the column and the row of the index's square holding p, clamped to the index
func (m *Mosaic) squareAt(p geom.Vec) (x, y int) {
	at := func(v float32, n int) int {
		return min(max(int(math.Floor(float64(v/IndexSide))), 0), n-1)
	}
	return at(p.X, m.cols), at(p.Y, m.rows)
}

// Warm works out the walk from every cell to each of its neighbours on workers goroutines at
// once, as a cell first asked works out its own, and returns once all are.
func (m *Mosaic) Warm(workers int) {
	// a worker takes the next stretch of cells as it is through with its own
	const stretch = 256
	var next atomic.Int64
	n := int64(len(m.kinds))
	var wg sync.WaitGroup
	for range max(workers, 1) {
		wg.Go(func() {
			for {
				from := next.Add(stretch) - stretch
				if from >= n {
					return
				}
				for c := from; c < min(from+stretch, n); c++ {
					m.stretchesOf(cell.ID(c))
					m.runsOf(cell.ID(c))
				}
			}
		})
	}
	wg.Wait()
}

// Squares is how many columns and rows of squares of IndexSide the index has.
func (m *Mosaic) Squares() (cols, rows int) { return m.cols, m.rows }

// SquareOf is the column and the row of the index's square c's middle lies in; false for no
// cell.
func (m *Mosaic) SquareOf(c cell.ID) (x, y int, ok bool) {
	if c >= cell.ID(len(m.middles)) {
		return 0, 0, false
	}
	x, y = m.squareAt(m.middles[c])
	return x, y, true
}

// Centred is the numbers of the cells whose middles lie in the index's square at column x and
// row y, least first, none off the index: the grid's own, never to be changed.
func (m *Mosaic) Centred(x, y int) []uint32 {
	if x < 0 || y < 0 || x >= m.cols || y >= m.rows {
		return nil
	}
	i := y*m.cols + x
	return m.middled[m.centred[i]:m.centred[i+1]]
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

// StepOf is the way from c's middle to its i-th neighbour's.
func (m *Mosaic) StepOf(c cell.ID, i int) geom.Vec {
	at, ok := m.nearAt(c, i)
	if !ok {
		return geom.Vec{}
	}
	return m.CellCenter(cell.ID(m.nears[at])).Sub(m.middles[c])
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

// CellCenter is c's middle as the level keeps it, where one stands in it and what one aims at.
func (m *Mosaic) CellCenter(c cell.ID) geom.Vec {
	if c >= cell.ID(len(m.middles)) {
		return geom.Vec{}
	}
	return m.middles[c]
}

// HeightOf is the ground's height at c's middle as the level keeps it; 0 for no cell.
func (m *Mosaic) HeightOf(c cell.ID) float32 {
	if c >= cell.ID(len(m.heights)) {
		return 0
	}
	return m.heights[c]
}

// Way appends c's line, through the middle of the strip it is from its start to its end; none
// for a cell of no such strip.
func (m *Mosaic) Way(c cell.ID, dst []geom.Vec) []geom.Vec {
	if c >= cell.ID(len(m.middles)) {
		return dst
	}
	return append(dst, m.ways[m.way[c]:m.way[c+1]]...)
}

// Width is how long the stretch of edge c shares with its i-th neighbour is, metres, 0 where
// the two meet at a point.
func (m *Mosaic) Width(c cell.ID, i int) float32 {
	at, ok := m.nearAt(c, i)
	if !ok {
		return 0
	}
	return m.widths[at]
}

// Feet are how far along c's Way from its start the stretch it shares with its i-th neighbour
// lies beside it, the least and the greatest; zeros where c has no Way.
func (m *Mosaic) Feet(c cell.ID, i int) (from, to float32) {
	at, ok := m.nearAt(c, i)
	if !ok {
		return 0, 0
	}
	return m.feet[at][0], m.feet[at][1]
}

// CellAt is the cell whose outline holds pos, one alone on an edge two share and a road's
// where one lies over the ground's own; where none does, as a crumb between two outlines may,
// the cell of the nearest anchor among those whose boxes hold it; false off the map.
func (m *Mosaic) CellAt(pos geom.Vec) (cell.ID, bool) {
	if pos.X < 0 || pos.Y < 0 || pos.X >= m.width || pos.Y >= m.height {
		return 0, false
	}
	bx, by := math.Float32bits(pos.X), math.Float32bits(pos.Y)
	slot := &m.asked[(bx*0x9e3779b1^by*0x85ebca77)>>(32-askedBits)]
	m.askedLock.Lock()
	if a := *slot; a.filled && a.x == bx && a.y == by {
		m.askedLock.Unlock()
		return cell.ID(a.cell), a.ok
	}
	m.askedLock.Unlock()
	c, ok := m.cellAt(pos)
	m.askedLock.Lock()
	*slot = asked{x: bx, y: by, cell: uint32(c), ok: ok, filled: true}
	m.askedLock.Unlock()
	return c, ok
}

func (m *Mosaic) cellAt(pos geom.Vec) (cell.ID, bool) {
	x, y := int(pos.X/IndexSide), int(pos.Y/IndexSide)
	row := min(y, m.rows-1)
	i := row*m.cols + min(x, m.cols-1)
	b := m.bands[i].Load()
	if b == nil {
		b = m.banded(i, row)
		m.bands[i].Store(b)
	}
	best, near := -1, float32(math.MaxFloat32)
	under := -1
	for k, c := range m.inSquare[m.squares[i]:m.squares[i+1]] {
		if !holds(m.boxes[c], pos) {
			continue
		}
		if b.inside(k, pos) {
			if m.over[c] {
				return cell.ID(c), true
			}
			if under < 0 {
				under = int(c)
			}
			continue
		}
		if d := m.anchors[c].Sub(pos); d.X*d.X+d.Y*d.Y < near {
			best, near = int(c), d.X*d.X+d.Y*d.Y
		}
	}
	switch {
	case under >= 0:
		return cell.ID(under), true
	case best < 0:
		return 0, false
	}
	return cell.ID(best), true
}

func holds(b geom.AABB, p geom.Vec) bool {
	return p.X >= b.TopLeft.X && p.X <= b.BottomRight.X && p.Y >= b.TopLeft.Y &&
		p.Y <= b.BottomRight.Y
}

// banded is the band of the square i in row, the edges across its rows and a metre each side,
// the last row's down to the map's edge, but those wholly left of it, which no ray towards +x
// from it crosses
func (m *Mosaic) banded(i, row int) *band {
	lo, hi := float32(row)*IndexSide-1, float32(row+1)*IndexSide+1
	if row == m.rows-1 {
		hi = f32.Inf(1)
	}
	left := float32(i%m.cols)*IndexSide - 1
	cells := m.inSquare[m.squares[i]:m.squares[i+1]]
	b := &band{first: make([]uint32, len(cells)+1)}
	for k, c := range cells {
		first := uint32(0)
		if r := m.rings[c]; r > 0 {
			first = m.ends[r-1]
		}
		for _, end := range m.ends[m.rings[c]:m.rings[c+1]] {
			j := end - 1
			for at := first; at < end; at++ {
				a, z := m.corners[at], m.corners[j]
				if min(a.Y, z.Y) < hi && max(a.Y, z.Y) > lo && max(a.X, z.X) >= left {
					b.edges = append(b.edges, [2]geom.Vec{a, z})
				}
				j = at
			}
			first = end
		}
		b.first[k+1] = uint32(len(b.edges))
	}
	return b
}

// inside reports whether p, in b's square, lies within the k-th cell's rings, each crossed by
// a ray towards +x: only the edges across its rows can be
func (b *band) inside(k int, p geom.Vec) bool {
	in := false
	for _, e := range b.edges[b.first[k]:b.first[k+1]] {
		a, z := e[0], e[1]
		if (a.Y > p.Y) != (z.Y > p.Y) &&
			p.X < (z.X-a.X)*(p.Y-a.Y)/(z.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// NeighborCost is how long the walk from a's middle to its neighbour b's is, as Through leads
// it; how far apart the middles lie for cells no neighbours.
func (m *Mosaic) NeighborCost(a, b cell.ID) float64 {
	if a < cell.ID(len(m.kinds)) {
		m.runsOf(a)
		for at := m.near[a]; at < m.near[a+1]; at++ {
			if cell.ID(m.nears[at]) == b {
				return float64(math.Float32frombits(m.runs[at].Load()))
			}
		}
	}
	return m.Distance(a, b)
}

// Distance is how far apart the middles of a and b lie.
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

// Geometry is a number of the cells, of their kinds, anchors, middles and the heights there,
// boxes, outlines, lines and neighbours with their portals, widths and feet, the same on every
// run for the same cells.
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
		m.passageOf(c, put, vec)
	}
	h.Write(buf)
	return h.Sum64()
}

// passageOf puts what the level tells of the way through c into a number
func (m *Mosaic) passageOf(c int, put func(uint32), vec func(geom.Vec)) {
	vec(m.middles[c])
	put(math.Float32bits(m.heights[c]))
	put(m.way[c+1] - m.way[c])
	for _, u := range m.ways[m.way[c]:m.way[c+1]] {
		vec(u)
	}
	for at := m.near[c]; at < m.near[c+1]; at++ {
		vec(m.portals[at][0])
		vec(m.portals[at][1])
		put(math.Float32bits(m.widths[at]))
		put(math.Float32bits(m.feet[at][0]))
		put(math.Float32bits(m.feet[at][1]))
	}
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
