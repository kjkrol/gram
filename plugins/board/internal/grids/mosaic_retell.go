package grids

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Mosaic is a grid of a map's own cells round points, read from a level's tiles: each cell a
// polygon of its own numbered as the level numbers it, found at a place through squares of
// IndexSide, which are an index alone. A cell's neighbours are the level's, in its order, and
// where its roads' cells lie over the ground's own a game lays them anew (Retell).
type Mosaic struct {
	t atomic.Pointer[tiling]
	// the tiling the level's cells were read as, and how many of them are the ground's own,
	// numbered before the roads': none where the roads' cells lie over none of them
	first   *tiling
	grounds int
	retold  atomic.Uint64
}

// The numbers a grid whose roads' cells lie over the ground's own keeps free for the roads' cells
// laid anew: so many, and one more a share of its roads' cells.
const (
	roadsFree      = 1024
	roadsFreeShare = 4
)

// mosaicOf is the grid of all, with numbers kept free past them where the roads' cells lie over
// the ground's own, all numbered after them
func mosaicOf(all []*mapfile.Cell, width, height float32) (*Mosaic, error) {
	t, err := newMosaic(all, width, height)
	if err != nil {
		return nil, err
	}
	m := &Mosaic{first: t}
	grounds := slices.IndexFunc(all, roadCell)
	if t.overlaid && grounds > 0 && !slices.ContainsFunc(all[grounds:],
		func(c *mapfile.Cell) bool { return !roadCell(c) }) {
		free := roadsFree + (len(all)-grounds)/roadsFreeShare
		all = slices.Clone(all)
		for range free {
			all = append(all, emptyCell(len(all)))
		}
		if t, err = newMosaic(all, width, height); err != nil {
			return nil, err
		}
		m.first, m.grounds = t, grounds
	}
	m.t.Store(t)
	return m, nil
}

// roadCell reports whether c is a road's or a building's: what lies over the ground's own
func roadCell(c *mapfile.Cell) bool { return c.Stretch >= 0 || c.Junction >= 0 || c.Walled }

// emptyCell is the number s kept free: no cell lies there
func emptyCell(s int) *mapfile.Cell {
	return &mapfile.Cell{ID: uint32(s), Stretch: -1, Strip: -1, Junction: -1, Piece: -1}
}

// Retell lays the cells of the map's roads anew as cells gives them, the level's as a bake over
// other roads would keep them, with the storeys of them all: a road's cell lying as one the
// grid holds keeps its number, the others take numbers lying free. It reports the cells
// changed, the grid refusing where its roads' cells lie over none of the ground's or too few
// numbers lie free.
func (m *Mosaic) Retell(cells []mapfile.Cell, storeys []mapfile.Storey) ([]cell.ID, error) {
	t := m.t.Load()
	g, n := m.grounds, len(t.kinds)
	switch {
	case g == 0:
		return nil, errors.New("board: a grid whose roads' cells lie over none of the " +
			"ground's lays none anew")
	case len(cells) < g:
		return nil, fmt.Errorf("board: %d cells laid anew, the ground's own alone are %d",
			len(cells), g)
	}
	for i := range cells {
		if c := &cells[i]; c.ID != uint32(i) || roadCell(c) != (i >= g) {
			return nil, fmt.Errorf("board: the cell laid anew numbered %d lies %d-th, the "+
				"ground's %d first", c.ID, i, g)
		}
	}
	held := map[geom.Vec][]int{}
	for s := g; s < n; s++ {
		if t.filled(s) {
			held[t.anchors[s]] = append(held[t.anchors[s]], s)
		}
	}
	// by cell laid anew, the number it takes: a road's lying as one held keeps that one's
	slot := make([]uint32, len(cells))
	for i := range g {
		slot[i] = uint32(i)
	}
	taken := make([]bool, n)
	for i := g; i < len(cells); i++ {
		for _, s := range held[cells[i].Anchor] {
			if !taken[s] && t.same(s, &cells[i]) {
				slot[i], taken[s] = uint32(s), true
				break
			}
		}
	}
	free := g
	for i := g; i < len(cells); i++ {
		if slot[i] != 0 {
			continue
		}
		for free < n && t.filled(free) {
			free++
		}
		if free == n {
			return nil, fmt.Errorf("board: %d roads' cells laid anew, too many for the %d "+
				"numbers the grid keeps for them", len(cells)-g, n-g)
		}
		slot[i] = uint32(free)
		free++
	}
	all := make([]*mapfile.Cell, n)
	for i := range cells {
		c := cells[i]
		c.ID = slot[i]
		c.Neighbours = slices.Clone(c.Neighbours)
		for k := range c.Neighbours {
			nb := &c.Neighbours[k]
			if int(nb.ID) >= len(cells) {
				return nil, fmt.Errorf("board: the cell laid anew %d's neighbour %d is none "+
					"of the %d", i, nb.ID, len(cells))
			}
			nb.ID = slot[nb.ID]
		}
		all[c.ID] = &c
	}
	for s := range all {
		if all[s] == nil {
			all[s] = emptyCell(s)
		}
	}
	fresh, err := newMosaic(all, t.width, t.height)
	if err != nil {
		return nil, err
	}
	if !fresh.overlaid {
		// every road razed: the ground's cells are still the ones roads lie over
		fresh.overlaid = true
		for s, c := range all {
			fresh.over[s] = roadCell(c)
		}
	}
	fresh.level = t.level
	if t.storeyAt != nil || len(storeys) > 0 {
		fresh.storeys = slices.Clone(storeys)
		for k := range fresh.storeys {
			s := &fresh.storeys[k]
			if int(s.Cell) >= len(cells) {
				return nil, fmt.Errorf("board: a storey laid anew of the cell %d, none of "+
					"the %d", s.Cell, len(cells))
			}
			s.Cell = slot[s.Cell]
		}
		if err := fresh.storeyed(); err != nil {
			return nil, err
		}
	}
	var changed []cell.ID
	for s := range n {
		if !t.sameAs(fresh, s) || !sameStoreys(t.Storeys(cell.ID(s)), fresh.Storeys(cell.ID(s))) {
			changed = append(changed, cell.ID(s))
		}
	}
	m.t.Store(fresh)
	m.retold.Add(1)
	return changed, nil
}

// sameStoreys reports whether two cells' storeys are alike but for the numbers of the
// complexes they are pieces of, which are told anew with every laying
func sameStoreys(a, b []mapfile.Storey) bool {
	return slices.EqualFunc(a, b, func(x, y mapfile.Storey) bool {
		x.Complex, x.Cell, y.Complex, y.Cell = 0, 0, 0, 0
		return reflect.DeepEqual(x, y)
	})
}

// Retold counts the times the roads' cells were laid anew.
func (m *Mosaic) Retold() uint64 { return m.retold.Load() }

// same reports whether the cell in the slot s lies as c does: of its kind, its anchor, middle
// and height, its box, its outline and its line
func (m *tiling) same(s int, c *mapfile.Cell) bool {
	if !m.filled(s) || m.kinds[s] != c.Kind || m.anchors[s] != c.Anchor ||
		m.middles[s] != c.Middle || m.heights[s] != c.Height || m.boxes[s] != c.Box ||
		!slices.Equal(m.ways[m.way[s]:m.way[s+1]], c.Way) ||
		int(m.rings[s+1]-m.rings[s]) != len(c.Rings) {
		return false
	}
	first := uint32(0)
	if r := m.rings[s]; r > 0 {
		first = m.ends[r-1]
	}
	for k, ring := range c.Rings {
		end := m.ends[int(m.rings[s])+k]
		if int(end-first) != len(ring) {
			return false
		}
		for q, corner := range ring {
			at := first + uint32(q)
			if m.corners[at] != corner.At || m.cornerHeights[at] != corner.Height {
				return false
			}
		}
		first = end
	}
	return true
}

// sameAs reports whether the slot s holds the same in f as in m: no cell in either, or one
// lying alike with the same neighbours told alike
func (m *tiling) sameAs(f *tiling, s int) bool {
	if m.filled(s) != f.filled(s) {
		return false
	}
	if !m.filled(s) {
		return true
	}
	c := mapfile.Cell{Kind: f.kinds[s], Anchor: f.anchors[s], Middle: f.middles[s],
		Height: f.heights[s], Box: f.boxes[s], Way: f.ways[f.way[s]:f.way[s+1]]}
	first := uint32(0)
	if r := f.rings[s]; r > 0 {
		first = f.ends[r-1]
	}
	for _, end := range f.ends[f.rings[s]:f.rings[s+1]] {
		ring := make([]mapfile.Corner, 0, end-first)
		for at := first; at < end; at++ {
			ring = append(ring, mapfile.Corner{At: f.corners[at], Height: f.cornerHeights[at]})
		}
		c.Rings = append(c.Rings, ring)
		first = end
	}
	if !m.same(s, &c) {
		return false
	}
	a, b := m.near[s], f.near[s]
	k := m.near[s+1] - a
	if f.near[s+1]-b != k {
		return false
	}
	return slices.Equal(m.nears[a:a+k], f.nears[b:b+k]) &&
		slices.Equal(m.portals[a:a+k], f.portals[b:b+k]) &&
		slices.Equal(m.kerbs[a:a+k], f.kerbs[b:b+k]) &&
		slices.Equal(m.widths[a:a+k], f.widths[b:b+k]) &&
		slices.Equal(m.feet[a:a+k], f.feet[b:b+k])
}

// Storeys are c's storeys as the level keeps them, by their levels, the lowest first: the
// grid's own, never to be changed; none where the level keeps none.
func (m *Mosaic) Storeys(c cell.ID) []mapfile.Storey {
	return m.t.Load().Storeys(c)
}

// Overlaid reports whether the roads' cells lie over the ground's own, a level's roads laid as
// bands of their own.
func (m *Mosaic) Overlaid() bool {
	return m.t.Load().Overlaid()
}

// Walled reports whether c is walled round, a building's.
func (m *Mosaic) Walled(c cell.ID) bool {
	return m.t.Load().Walled(c)
}

// Barred reports whether a walled cell stands in the straight way from p to q, neither
// within it.
func (m *Mosaic) Barred(p, q geom.Vec) bool {
	return m.t.Load().Barred(p, q)
}

// Kerb is how much higher c's i-th neighbour stands than c at the stretch the two share,
// metres, as the level tells it.
func (m *Mosaic) Kerb(c cell.ID, i int) float32 {
	return m.t.Load().Kerb(c, i)
}

// Warm works out the walk from every cell to each of its neighbours on workers goroutines at
// once, as a cell first asked works out its own, and returns once all are.
func (m *Mosaic) Warm(workers int) {
	m.t.Load().Warm(workers)
}

// Squares is how many columns and rows of squares of IndexSide the index has.
func (m *Mosaic) Squares() (cols, rows int) {
	return m.t.Load().Squares()
}

// SquareOf is the column and the row of the index's square c's middle lies in; false for no
// cell.
func (m *Mosaic) SquareOf(c cell.ID) (x, y int, ok bool) {
	return m.t.Load().SquareOf(c)
}

// Centred is the numbers of the cells whose middles lie in the index's square at column x and
// row y, least first, none off the index: the grid's own, never to be changed.
func (m *Mosaic) Centred(x, y int) []uint32 {
	return m.t.Load().Centred(x, y)
}

// File is the level the grid's cells were read from; nil for a grid made of cells given.
func (m *Mosaic) File() *mapfile.File {
	return m.t.Load().File()
}

// KindOf is c's kind as the map maker numbers it; false for no cell.
func (m *Mosaic) KindOf(c cell.ID) (uint8, bool) {
	return m.t.Load().KindOf(c)
}

// Size is the map's width and height the cells lie over.
func (m *Mosaic) Size() (w, h float32) {
	return m.t.Load().Size()
}

func (m *Mosaic) Neighbors(c cell.ID) []cell.ID {
	return m.t.Load().Neighbors(c)
}

// Degree is how many neighbours the level gives c; 0 for no cell.
func (m *Mosaic) Degree(c cell.ID) int {
	return m.t.Load().Degree(c)
}

// Toward is c's i-th neighbour as the level lists them; false for no cell or past its Degree.
func (m *Mosaic) Toward(c cell.ID, i int) (cell.ID, bool) {
	return m.t.Load().Toward(c, i)
}

func (m *Mosaic) Back(c cell.ID, i int) int {
	return m.t.Load().Back(c, i)
}

// StepOf is the way from c's middle to its i-th neighbour's.
func (m *Mosaic) StepOf(c cell.ID, i int) geom.Vec {
	return m.t.Load().StepOf(c, i)
}

// Portal is the ends of the longest stretch of edge c shares with its i-th neighbour, as the
// level keeps them.
func (m *Mosaic) Portal(c cell.ID, i int) (geom.Vec, geom.Vec) {
	return m.t.Load().Portal(c, i)
}

func (m *Mosaic) Directions() int {
	return m.t.Load().Directions()
}

// CellCenter is c's middle as the level keeps it, where one stands in it and what one aims at.
func (m *Mosaic) CellCenter(c cell.ID) geom.Vec {
	return m.t.Load().CellCenter(c)
}

// HeightOf is the ground's height at c's middle as the level keeps it; 0 for no cell.
func (m *Mosaic) HeightOf(c cell.ID) float32 {
	return m.t.Load().HeightOf(c)
}

// Way appends c's line, through the middle of the strip it is from its start to its end; none
// for a cell of no such strip.
func (m *Mosaic) Way(c cell.ID, dst []geom.Vec) []geom.Vec {
	return m.t.Load().Way(c, dst)
}

// Width is how long the stretch of edge c shares with its i-th neighbour is, metres, 0 where
// the two meet at a point.
func (m *Mosaic) Width(c cell.ID, i int) float32 {
	return m.t.Load().Width(c, i)
}

// Feet are how far along c's Way from its start the stretch it shares with its i-th neighbour
// lies beside it, the least and the greatest; zeros where c has no Way.
func (m *Mosaic) Feet(c cell.ID, i int) (from, to float32) {
	return m.t.Load().Feet(c, i)
}

// CellAt is the cell whose outline holds pos, one alone on an edge two share and a road's
// where one lies over the ground's own; where none does, as a crumb between two outlines may,
// the cell of the nearest anchor among those whose boxes hold it; false off the map.
func (m *Mosaic) CellAt(pos geom.Vec) (cell.ID, bool) {
	return m.t.Load().CellAt(pos)
}

// NeighborCost is how long the walk from a's middle to its neighbour b's is, as Through leads
// it; how far apart the middles lie for cells no neighbours.
func (m *Mosaic) NeighborCost(a, b cell.ID) float64 {
	return m.t.Load().NeighborCost(a, b)
}

// Distance is how far apart the middles of a and b lie.
func (m *Mosaic) Distance(a, b cell.ID) float64 {
	return m.t.Load().Distance(a, b)
}

// CellSpan is the side of the index's squares, no cell's size.
func (m *Mosaic) CellSpan() float32 {
	return m.t.Load().CellSpan()
}

// CellBounds is the index's square, no cell's.
func (m *Mosaic) CellBounds() (w, h float32) {
	return m.t.Load().CellBounds()
}

// CellOutline appends c's outline, the first ring of its first piece.
func (m *Mosaic) CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec {
	return m.t.Load().CellOutline(c, dst)
}

// Rings calls fn with each ring of c's outline, round each of its pieces and each of its holes;
// fn keeps none of them.
func (m *Mosaic) Rings(c cell.ID, fn func(ring []geom.Vec)) {
	m.t.Load().Rings(c, fn)
}

// Geometry is a number of the cells the level keeps, of their kinds, anchors, middles and the
// heights there, boxes, outlines, lines and neighbours with their portals, widths and feet,
// the same on every run for the same level, whatever roads were laid anew over it.
func (m *Mosaic) Geometry() uint64 {
	return m.first.Geometry()
}

// CellBoxes appends the box round c.
func (m *Mosaic) CellBoxes(c cell.ID, dst []geom.AABB) []geom.AABB {
	return m.t.Load().CellBoxes(c, dst)
}

// CellsUnder calls fn for every cell whose box meets box, each once: from the first square
// both boxes meet.
func (m *Mosaic) CellsUnder(box geom.AABB, fn func(c cell.ID)) {
	m.t.Load().CellsUnder(box, fn)
}

func (m *Mosaic) EachCell(fn func(c cell.ID)) {
	m.t.Load().EachCell(fn)
}

// Ordinal is c itself.
func (m *Mosaic) Ordinal(c cell.ID) (int, bool) {
	return m.t.Load().Ordinal(c)
}

func (m *Mosaic) CellCount() int {
	return m.t.Load().CellCount()
}

// PassageWidth is how long the stretch of edge c shares with its i-th neighbour is: 0 where the
// two meet at a point.
func (m *Mosaic) PassageWidth(c cell.ID, i int) float32 {
	return m.t.Load().PassageWidth(c, i)
}

// Through keeps to a strip's line where a cell has one: in c along it to the place within the
// stretch's feet abreast of to, across onto the neighbour's line within its own feet, along it
// abreast of to, then to; a cell of no line is crossed straight, through the stretch the two
// share.
func (m *Mosaic) Through(c cell.ID, from geom.Vec, i int, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	return m.t.Load().Through(c, from, i, to, dst)
}

// Into keeps to a strip's line where a cell has one only till the stretch to the neighbour
// lies beside the walker or the straight way to it keeps within c: from the place of c's line
// nearest from along it to the stretch's feet where they lie ahead or behind, then across onto
// the neighbour's line within its own feet, the walk in there; a cell of no line is crossed
// straight, by its middle where the straight way leaves it and the ways by the middle do not,
// one is entered at the place of the stretch the walk crosses, the ground's own under a road a
// little past it.
func (m *Mosaic) Into(c cell.ID, from geom.Vec, i int, dst []geom.Vec) []geom.Vec {
	return m.t.Load().Into(c, from, i, dst)
}

// WriteWalks writes the walk from every cell to each of its neighbours, each worked out where it
// is not yet, for ReadWalks to read in another run over the same cells.
func (m *Mosaic) WriteWalks(w io.Writer) error {
	return m.t.Load().WriteWalks(w)
}

// ReadWalks reads the walks WriteWalks wrote over the same cells, each then worked out; walks of
// other cells or heights, or worked out otherwise, are refused and none read.
func (m *Mosaic) ReadWalks(r io.Reader) error {
	return m.t.Load().ReadWalks(r)
}

// Rise is how steep the step from from to its neighbour to is where it is steepest: from
// from's middle to the place it crosses the stretch the two share, or on from there to to's,
// each the ground's rise over its walk, negative downhill; 0 for no step.
func (m *Mosaic) Rise(from, to cell.ID) float32 {
	return m.t.Load().Rise(from, to)
}

// Across is how long a walk across c is from the place at in it to where it goes out: the
// stretch c shares with its out-th neighbour, at the place Leaves tells, or the place to where
// out is -1; straight where the way keeps within c, else by its middle.
func (m *Mosaic) Across(c cell.ID, at geom.Vec, out int, to geom.Vec) float32 {
	return m.t.Load().Across(c, at, out, to)
}

// Leaves is the place of the stretch c shares with its out-th neighbour a walk from the place
// at in c leaves it by: the nearest, or the nearest c's middle where the straight way to that
// leaves c.
func (m *Mosaic) Leaves(c cell.ID, at geom.Vec, out int) geom.Vec {
	return m.t.Load().Leaves(c, at, out)
}

// StoreysOn calls visit with every storey p lies on, within half a way's width or a hub's
// outline and short of a way's end crossing out of its cell, till it returns false: its cell
// and level, its height at p and how far p lies off its way's line.
func (m *Mosaic) StoreysOn(p geom.Vec, visit func(c cell.ID, level uint8, height,
	off float32) bool) {
	m.t.Load().StoreysOn(p, visit)
}

// StoreyTop is the height of c's storey of level at its middle, where its walks from node to
// node are told from; false where c has none there.
func (m *Mosaic) StoreyTop(c cell.ID, level uint8) (float32, bool) {
	return m.t.Load().StoreyTop(c, level)
}

// StoreysIn calls visit with every storey whose ways, half their widths out, or hubs may meet
// box, each once, till it returns false: its cell and level.
func (m *Mosaic) StoreysIn(box geom.AABB, visit func(c cell.ID, level uint8) bool) {
	m.t.Load().StoreysIn(box, visit)
}

// StoreyHead is the head the StoreyLeg between c's ground and a storey meets the ground at and
// how much of the leg is walked on the ground to it.
func (m *Mosaic) StoreyHead(c cell.ID, level uint8, i int, onto uint8) (geom.Vec, float32,
	bool) {
	return m.t.Load().StoreyHead(c, level, i, onto)
}

// StoreyLeg is the step from c on level, 0 its ground, into its i-th neighbour on onto, where
// the map leads one: how long its walk is from the middle of one storey, or of a ground's
// cell, to the other's, how much it rises over that and how wide its narrowest way is.
func (m *Mosaic) StoreyLeg(c cell.ID, level uint8, i int, onto uint8) (length, rise,
	width float32, ok bool) {
	return m.t.Load().StoreyLeg(c, level, i, onto)
}

// StoreyInto appends to dst the places a walk from from, on c's level, passes on its way into
// c's i-th neighbour on onto, the last where it is in: along the storey's ways to the node the
// map crosses by, on a ground to the head the neighbour's storey begins at; none where no node
// leads there.
func (m *Mosaic) StoreyInto(c cell.ID, level uint8, from geom.Vec, i int, onto uint8,
	dst []geom.Vec) []geom.Vec {
	return m.t.Load().StoreyInto(c, level, from, i, onto, dst)
}

// StoreyThrough appends to dst the places a walk from from to to passes along c's storey of
// level, to the last.
func (m *Mosaic) StoreyThrough(c cell.ID, level uint8, from, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	return m.t.Load().StoreyThrough(c, level, from, to, dst)
}
