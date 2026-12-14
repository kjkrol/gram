package mapfile

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// Cell is a cell of the game's a level keeps, of the board's or of the ground's own: its number
// in the level, its kind, a number of the rules' (the board's kinds, then the ground's own),
// the stretch, strip, junction and piece of the level's roads it is of, -1 where none, and its
// anchor, the least of its points of the game's.
type Cell struct {
	ID       uint32
	Kind     uint8
	Stretch  int32
	Strip    int32
	Junction int32
	Piece    int32
	Anchor   geom.Vec
	// Middle is where one stands in the cell and what one aims at in it, within its outline;
	// Height is the ground's height there.
	Middle geom.Vec
	Height float32
	// Box holds its outline; Rings are the outline in the game's diagram, round each piece the
	// way round that turns left and round each hole the other way.
	Box   geom.AABB
	Rings [][]Corner
	// Way is the line through the middle of a strip the rules lay along a path, from its start
	// to its end, within the outline; none for a cell of no such strip.
	Way []geom.Vec
	// Neighbours are the cells sharing an edge with it.
	Neighbours []Neighbour
	// Walled says the cell is walled round, a building's: entered by its neighbours alone and
	// walked round by whoever crosses a cell it lies over.
	Walled bool
}

// Corner is a corner of a cell's outline and the ground's height there on the cell's side.
type Corner struct {
	At     geom.Vec
	Height float32
}

// Neighbour is a cell beside another: its number, the ends of the longest stretch of edge the
// two share, in the order the cell's outline runs, and how much higher the ground lies on its
// side of it than on the other's, metres.
type Neighbour struct {
	ID     uint32
	Portal [2]geom.Vec
	Kerb   float32
	// Width is how long the stretch is along the edge, metres, 0 where the two meet at a point.
	Width float32
	// Feet are how far along the cell's Way from its start the stretch lies beside it, the
	// least and the greatest, metres; zeros where the cell has no Way.
	Feet [2]float32
}

const (
	cellsFile   = "cells.bin"
	cellsFormat = 4
	// a length the file keeps in whole centimetres
	centimetre = 0.01
)

var cellsMagic = [4]byte{'G', 'R', 'C', 'L'}

func encodeCells(rules uint32, cells []Cell) ([]byte, error) {
	var out bytes.Buffer
	out.Write(cellsMagic[:])
	if err := binary.Write(&out, binary.LittleEndian, [2]uint32{cellsFormat, rules}); err != nil {
		return nil, err
	}
	z, err := zlib.NewWriterLevel(&out, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	var rings, corners, near, ways int
	for _, c := range cells {
		rings += len(c.Rings)
		for _, r := range c.Rings {
			corners += len(r)
		}
		near += len(c.Neighbours)
		ways += len(c.Way)
	}
	w := &writer{w: z}
	w.put(uint32(len(cells)), uint32(rings), uint32(corners), uint32(near), uint32(ways))
	col := make([]uint32, 0, max(len(cells), rings, corners, near, ways))
	each := func(n int, get func(int) uint32) {
		col = col[:0]
		for i := range n {
			col = append(col, get(i))
		}
		w.column(col)
	}
	bits := math.Float32bits
	for _, get := range []func(*Cell) uint32{
		func(c *Cell) uint32 { return c.ID },
		func(c *Cell) uint32 { return uint32(c.Stretch) },
		func(c *Cell) uint32 { return uint32(c.Strip) },
		func(c *Cell) uint32 { return uint32(c.Junction) },
		func(c *Cell) uint32 { return uint32(c.Piece) },
		func(c *Cell) uint32 { return bits(c.Anchor.X) },
		func(c *Cell) uint32 { return bits(c.Anchor.Y) },
		func(c *Cell) uint32 { return bits(c.Middle.X) },
		func(c *Cell) uint32 { return bits(c.Middle.Y) },
		func(c *Cell) uint32 { return bits(c.Height) },
		func(c *Cell) uint32 { return bits(c.Box.TopLeft.X) },
		func(c *Cell) uint32 { return bits(c.Box.TopLeft.Y) },
		func(c *Cell) uint32 { return bits(c.Box.BottomRight.X) },
		func(c *Cell) uint32 { return bits(c.Box.BottomRight.Y) },
		func(c *Cell) uint32 { return uint32(len(c.Rings)) },
		func(c *Cell) uint32 { return uint32(len(c.Neighbours)) },
		func(c *Cell) uint32 { return uint32(len(c.Way)) },
		func(c *Cell) uint32 {
			if c.Walled {
				return 1
			}
			return 0
		},
	} {
		each(len(cells), func(i int) uint32 { return get(&cells[i]) })
	}
	kinds := make([]uint8, len(cells))
	for i, c := range cells {
		kinds[i] = c.Kind
	}
	w.put(kinds)
	var ringsOf [][]Corner
	var allCorners []Corner
	var allNear []Neighbour
	var allWays []geom.Vec
	for _, c := range cells {
		ringsOf = append(ringsOf, c.Rings...)
		for _, r := range c.Rings {
			allCorners = append(allCorners, r...)
		}
		allNear = append(allNear, c.Neighbours...)
		allWays = append(allWays, c.Way...)
	}
	each(rings, func(i int) uint32 { return uint32(len(ringsOf[i])) })
	each(corners, func(i int) uint32 { return bits(allCorners[i].At.X) })
	each(corners, func(i int) uint32 { return bits(allCorners[i].At.Y) })
	each(corners, func(i int) uint32 { return bits(allCorners[i].Height) })
	each(near, func(i int) uint32 { return allNear[i].ID })
	each(near, func(i int) uint32 { return bits(allNear[i].Portal[0].X) })
	each(near, func(i int) uint32 { return bits(allNear[i].Portal[0].Y) })
	each(near, func(i int) uint32 { return bits(allNear[i].Portal[1].X) })
	each(near, func(i int) uint32 { return bits(allNear[i].Portal[1].Y) })
	each(near, func(i int) uint32 { return bits(allNear[i].Kerb) })
	each(near, func(i int) uint32 { return lengthOf(allNear[i].Width) })
	each(near, func(i int) uint32 { return lengthOf(allNear[i].Feet[0]) })
	each(near, func(i int) uint32 { return lengthOf(allNear[i].Feet[1]) })
	each(ways, func(i int) uint32 { return bits(allWays[i].X) })
	each(ways, func(i int) uint32 { return bits(allWays[i].Y) })
	if w.err != nil {
		return nil, w.err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func decodeCells(raw []byte) (rules uint32, cells []Cell, err error) {
	if len(raw) < 12 || !bytes.Equal(raw[:4], cellsMagic[:]) {
		return 0, nil, errors.New("no cells' file")
	}
	if f := binary.LittleEndian.Uint32(raw[4:]); f != cellsFormat {
		return 0, nil, fmt.Errorf("cells of format %d, where this reader reads %d", f,
			cellsFormat)
	}
	rules = binary.LittleEndian.Uint32(raw[8:])
	z, err := zlib.NewReader(bytes.NewReader(raw[12:]))
	if err != nil {
		return 0, nil, err
	}
	r := &reader{r: z}
	var counts [5]uint32
	r.get(&counts)
	for _, n := range counts {
		if n > boardMost {
			return 0, nil, fmt.Errorf("cells of %d of something", n)
		}
	}
	n, rings, corners, near := int(counts[0]), int(counts[1]), int(counts[2]), int(counts[3])
	ways := int(counts[4])
	// deflate packs at most 1032 to 1: a body counting more than its stream holds is damaged
	if 73*n+4*rings+12*corners+36*near+8*ways > 1032*len(raw) {
		return 0, nil, errors.New("cells of more than their file holds")
	}
	cells = make([]Cell, n)
	float := math.Float32frombits
	for _, set := range []func(*Cell, uint32){
		func(c *Cell, v uint32) { c.ID = v },
		func(c *Cell, v uint32) { c.Stretch = int32(v) },
		func(c *Cell, v uint32) { c.Strip = int32(v) },
		func(c *Cell, v uint32) { c.Junction = int32(v) },
		func(c *Cell, v uint32) { c.Piece = int32(v) },
		func(c *Cell, v uint32) { c.Anchor.X = float(v) },
		func(c *Cell, v uint32) { c.Anchor.Y = float(v) },
		func(c *Cell, v uint32) { c.Middle.X = float(v) },
		func(c *Cell, v uint32) { c.Middle.Y = float(v) },
		func(c *Cell, v uint32) { c.Height = float(v) },
		func(c *Cell, v uint32) { c.Box.TopLeft.X = float(v) },
		func(c *Cell, v uint32) { c.Box.TopLeft.Y = float(v) },
		func(c *Cell, v uint32) { c.Box.BottomRight.X = float(v) },
		func(c *Cell, v uint32) { c.Box.BottomRight.Y = float(v) },
		func(c *Cell, v uint32) { c.Rings = make([][]Corner, min(int(v), rings+1)) },
		func(c *Cell, v uint32) { c.Neighbours = make([]Neighbour, min(int(v), near+1)) },
		func(c *Cell, v uint32) { c.Way = make([]geom.Vec, min(int(v), ways+1)) },
		func(c *Cell, v uint32) { c.Walled = v != 0 },
	} {
		for i, v := range r.column(n) {
			set(&cells[i], v)
		}
	}
	kinds := make([]uint8, n)
	r.get(kinds)
	sizes := r.column(rings)
	xs, ys, hs := r.column(corners), r.column(corners), r.column(corners)
	ids := r.column(near)
	ax, ay, bx, by, kerbs := r.column(near), r.column(near), r.column(near), r.column(near),
		r.column(near)
	widths, feet0, feet1 := r.column(near), r.column(near), r.column(near)
	wx, wy := r.column(ways), r.column(ways)
	if r.err != nil {
		return 0, nil, r.err
	}
	if _, err := io.Copy(io.Discard, z); err != nil {
		return 0, nil, err
	}
	ring, corner, nb, way := 0, 0, 0, 0
	for i := range cells {
		c := &cells[i]
		c.Kind = kinds[i]
		if way+len(c.Way) > ways {
			return 0, nil, errors.New("cells of more places along their ways than they count")
		}
		for k := range c.Way {
			c.Way[k] = geom.NewVec(float(wx[way]), float(wy[way]))
			way++
		}
		if len(c.Way) == 0 {
			c.Way = nil
		}
		for k := range c.Rings {
			if ring >= rings || corner+int(sizes[ring]) > corners {
				return 0, nil, errors.New("cells of more rings or corners than they count")
			}
			c.Rings[k] = make([]Corner, sizes[ring])
			for j := range c.Rings[k] {
				c.Rings[k][j] = Corner{At: geom.NewVec(float(xs[corner]), float(ys[corner])),
					Height: float(hs[corner])}
				corner++
			}
			ring++
		}
		for k := range c.Neighbours {
			if nb >= near {
				return 0, nil, errors.New("cells of more neighbours than they count")
			}
			c.Neighbours[k] = Neighbour{ID: ids[nb], Kerb: float(kerbs[nb]), Portal: [2]geom.Vec{
				geom.NewVec(float(ax[nb]), float(ay[nb])),
				geom.NewVec(float(bx[nb]), float(by[nb])),
			}, Width: metres(widths[nb]), Feet: [2]float32{metres(feet0[nb]), metres(feet1[nb])}}
			nb++
		}
	}
	if ring != rings || corner != corners || nb != near || way != ways {
		return 0, nil, errors.New("cells of fewer rings, corners, neighbours or places along " +
			"their ways than they count")
	}
	return rules, cells, z.Close()
}

// Kept is c as a level's tiles keep it: the stretches it shares with its neighbours as long and
// as far along its Way in whole centimetres.
func (c Cell) Kept() Cell {
	c.Neighbours = slices.Clone(c.Neighbours)
	for i := range c.Neighbours {
		nb := &c.Neighbours[i]
		nb.Width = metres(lengthOf(nb.Width))
		nb.Feet = [2]float32{metres(lengthOf(nb.Feet[0])), metres(lengthOf(nb.Feet[1]))}
	}
	return c
}

// lengthOf is a length in metres as the file keeps it, in whole centimetres down
func lengthOf(m float32) uint32 {
	return uint32(max(math.Floor(float64(m)/centimetre+1e-3), 0))
}

func metres(cm uint32) float32 { return float32(float64(cm) * centimetre) }

// CellsOf are the cells of the game's whose anchors lie in the tile of the finest tier at a
// column and row, by their numbers, laid by the rules of the version rules; none where the
// tile keeps none. A level whose tiles carry no board is refused, as is one laid by other
// rules.
func (l *File) CellsOf(col, row int, rules uint32) ([]Cell, error) {
	ok, err := l.Boarded(rules)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("board: the level carries no board")
	}
	file := l.tiles.file(tileKey{0, col, row}, cellsFile)
	raw, err := fs.ReadFile(l.tiles.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	laid, cells, err := decodeCells(raw)
	if err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	if laid != rules {
		return nil, fmt.Errorf("board: %s: %w", file, rulesRefused(laid, rules))
	}
	return cells, nil
}

// KeepCells writes the cells whose anchors lie in the tile of the finest tier at a column and
// row into the level in tiles in dir, laid by the rules of the version rules; the tile's folder
// is made where it had none (the sea's).
func KeepCells(dir string, col, row int, rules uint32, cells []Cell) error {
	data, err := encodeCells(rules, cells)
	if err != nil {
		return err
	}
	return keepTileFile(dir, 0, col, row, cellsFile, data)
}
