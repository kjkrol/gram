package mapfile

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/kjkrol/aabbworld/geom"
)

// Board is a board laid over a level and kept in its tiles: the points its cells stand round,
// each naming its group, and what each group is. The rules that laid it are a reader's own
// (mosaic/site); the file keeps what they made as it is.
type Board struct {
	// Rules is the version of the rules that laid the board: a reader of other rules refuses it.
	Rules uint32
	// Points stand in full and Plain for the coarse tolerances alone; Masks are where the
	// ground's own points give way.
	Points []BoardPoint
	Plain  []BoardPoint
	Masks  [][]geom.Vec
	// Cells is what each group the points name is.
	Cells []BoardCell
}

// BoardPoint is a point of a board as its rules laid it: its place and height, the
// tolerances it stands from and to, whether the game's diagram leaves it out, the step setting
// its cell apart, its group, the level's, and its kind, a number of the rules'.
type BoardPoint struct {
	At     geom.Vec
	Height float32
	Keep   float32
	From   float32
	Drawn  bool
	Step   uint32
	Group  uint32
	Kind   uint8
}

// BoardCell is what a group of a board's points is: its kind and the stretch, strip,
// junction and piece of the level's roads it is, -1 where none, as the rules that laid it
// number them.
type BoardCell struct {
	Group    uint32
	Kind     uint8
	Stretch  int32
	Strip    int32
	Junction int32
	Piece    int32
	// Way is the line through the middle of the strip the cell is, as the rules laid it along a
	// path, from its start to its end; none for a cell of no such strip.
	Way []geom.Vec
}

const (
	// boardFile is a tile's board, in the finest tier's tiles alone
	boardFile = "board.bin"
	// boardFormat is the version of the file's layout, the README's
	boardFormat = 2
	// the most of anything a board's file may count, so a damaged one asks for no memory
	boardMost = 1 << 26
)

var boardMagic = [4]byte{'G', 'R', 'B', 'D'}

// tileBoard is what a tile keeps of a board: its masks by their number in the level's board
type tileBoard struct {
	rules  uint32
	points []BoardPoint
	plain  []BoardPoint
	masks  []int
	shapes [][]geom.Vec
	cells  []BoardCell
}

func (t *tileBoard) encode() ([]byte, error) {
	var out bytes.Buffer
	out.Write(boardMagic[:])
	head := [2]uint32{boardFormat, t.rules}
	if err := binary.Write(&out, binary.LittleEndian, head); err != nil {
		return nil, err
	}
	z, err := zlib.NewWriterLevel(&out, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	w := &writer{w: z}
	w.put(uint32(len(t.points)), uint32(len(t.plain)), uint32(len(t.masks)),
		uint32(len(t.cells)))
	w.points(t.points)
	w.points(t.plain)
	for k, id := range t.masks {
		w.put(uint32(id), uint32(len(t.shapes[k])))
		w.vecs(t.shapes[k])
	}
	for _, c := range t.cells {
		w.put(c.Group, c.Kind, c.Stretch, c.Strip, c.Junction, c.Piece, uint32(len(c.Way)))
		w.vecs(c.Way)
	}
	if w.err != nil {
		return nil, w.err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// writer writes little-endian values, keeping the first error
type writer struct {
	w   io.Writer
	err error
}

func (w *writer) put(values ...any) {
	for _, v := range values {
		if w.err == nil {
			w.err = binary.Write(w.w, binary.LittleEndian, v)
		}
	}
}

// column writes 32-bit values each as its difference from the one before, the first as it is:
// neighbours alike, the differences are small and deflate well
func (w *writer) column(values []uint32) {
	diffs := make([]uint32, len(values))
	var last uint32
	for i, v := range values {
		diffs[i], last = v-last, v
	}
	w.put(diffs)
}

func (w *writer) vecs(vs []geom.Vec) {
	xs, ys := make([]uint32, len(vs)), make([]uint32, len(vs))
	for i, v := range vs {
		xs[i], ys[i] = math.Float32bits(v.X), math.Float32bits(v.Y)
	}
	w.column(xs)
	w.column(ys)
}

// points writes points a column at a time, so what repeats lies together
func (w *writer) points(ps []BoardPoint) {
	values := make([]uint32, len(ps))
	for _, c := range pointColumns {
		for i := range ps {
			values[i] = c.get(&ps[i])
		}
		w.column(values)
	}
	flags := make([]uint8, len(ps))
	for i, p := range ps {
		flags[i] = p.Kind & 0x7f
		if p.Drawn {
			flags[i] |= 0x80
		}
	}
	w.put(flags)
}

// pointColumns are a point's 32-bit values in the file's order, a float by its bits
var pointColumns = [...]struct {
	get func(*BoardPoint) uint32
	set func(*BoardPoint, uint32)
}{
	{func(p *BoardPoint) uint32 { return math.Float32bits(p.At.X) },
		func(p *BoardPoint, v uint32) { p.At.X = math.Float32frombits(v) }},
	{func(p *BoardPoint) uint32 { return math.Float32bits(p.At.Y) },
		func(p *BoardPoint, v uint32) { p.At.Y = math.Float32frombits(v) }},
	{func(p *BoardPoint) uint32 { return math.Float32bits(p.Height) },
		func(p *BoardPoint, v uint32) { p.Height = math.Float32frombits(v) }},
	{func(p *BoardPoint) uint32 { return math.Float32bits(p.Keep) },
		func(p *BoardPoint, v uint32) { p.Keep = math.Float32frombits(v) }},
	{func(p *BoardPoint) uint32 { return math.Float32bits(p.From) },
		func(p *BoardPoint, v uint32) { p.From = math.Float32frombits(v) }},
	{func(p *BoardPoint) uint32 { return p.Step },
		func(p *BoardPoint, v uint32) { p.Step = v }},
	{func(p *BoardPoint) uint32 { return p.Group },
		func(p *BoardPoint, v uint32) { p.Group = v }},
}

func decodeBoard(raw []byte) (*tileBoard, error) {
	if len(raw) < 12 || !bytes.Equal(raw[:4], boardMagic[:]) {
		return nil, errors.New("no board's file")
	}
	format := binary.LittleEndian.Uint32(raw[4:])
	if format != boardFormat {
		return nil, fmt.Errorf("a board of format %d, where this reader reads %d", format,
			boardFormat)
	}
	t := &tileBoard{rules: binary.LittleEndian.Uint32(raw[8:])}
	z, err := zlib.NewReader(bytes.NewReader(raw[12:]))
	if err != nil {
		return nil, err
	}
	r := &reader{r: z}
	var counts [4]uint32
	r.get(&counts)
	for _, n := range counts {
		if n > boardMost {
			return nil, fmt.Errorf("a board of %d of something", n)
		}
	}
	t.points = r.points(int(counts[0]))
	t.plain = r.points(int(counts[1]))
	for range counts[2] {
		var head [2]uint32
		r.get(&head)
		if head[1] > boardMost {
			return nil, fmt.Errorf("a mask of %d points", head[1])
		}
		t.masks = append(t.masks, int(head[0]))
		t.shapes = append(t.shapes, r.vecs(int(head[1])))
	}
	t.cells = make([]BoardCell, counts[3])
	for i := range t.cells {
		c := &t.cells[i]
		r.get(&c.Group)
		r.get(&c.Kind)
		r.get(&c.Stretch)
		r.get(&c.Strip)
		r.get(&c.Junction)
		r.get(&c.Piece)
		var way uint32
		if r.get(&way); way > boardMost {
			return nil, fmt.Errorf("a cell's way of %d places", way)
		}
		if way > 0 {
			c.Way = r.vecs(int(way))
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	// the stream's end checks what was read against its sum
	if _, err := io.Copy(io.Discard, z); err != nil {
		return nil, err
	}
	return t, z.Close()
}

// reader reads little-endian values, keeping the first error
type reader struct {
	r   io.Reader
	err error
}

func (r *reader) get(v any) {
	if r.err == nil {
		r.err = binary.Read(r.r, binary.LittleEndian, v)
	}
}

// column reads n 32-bit values written as differences
func (r *reader) column(n int) []uint32 {
	values := make([]uint32, n)
	r.get(values)
	var last uint32
	for i := range values {
		values[i] += last
		last = values[i]
	}
	return values
}

func (r *reader) vecs(n int) []geom.Vec {
	xs, ys := r.column(n), r.column(n)
	out := make([]geom.Vec, n)
	for i := range out {
		out[i] = geom.NewVec(math.Float32frombits(xs[i]), math.Float32frombits(ys[i]))
	}
	return out
}

func (r *reader) points(n int) []BoardPoint {
	ps := make([]BoardPoint, n)
	for _, c := range pointColumns {
		for i, v := range r.column(n) {
			c.set(&ps[i], v)
		}
	}
	flags := make([]uint8, n)
	r.get(flags)
	for i := range ps {
		ps[i].Kind, ps[i].Drawn = flags[i]&0x7f, flags[i]&0x80 != 0
	}
	return ps
}

// rulesRefused is the error of a board laid by the rules of one version read by those of
// another
func rulesRefused(laid, reader uint32) error {
	return fmt.Errorf("board: the level's board was laid by the rules of version %d, the "+
		"reader's are of version %d: lay it anew", laid, reader)
}

// overlaps reports whether the box from lo to hi and box overlap, their edges counted
func overlaps(lo, hi geom.Vec, box geom.AABB) bool {
	return lo.X <= box.BottomRight.X && hi.X >= box.TopLeft.X && lo.Y <= box.BottomRight.Y &&
		hi.Y >= box.TopLeft.Y
}

func bounds(vs []geom.Vec) (lo, hi geom.Vec) {
	lo, hi = vs[0], vs[0]
	for _, v := range vs {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return lo, hi
}
