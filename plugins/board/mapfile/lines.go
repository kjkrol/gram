package mapfile

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"github.com/kjkrol/aabbworld/geom"
)

// LinePiece is a piece of a road's or an open stream's line a tile keeps to be drawn from afar as a
// map draws it: its ends, the ground's heights at them as the ground told from afar tells them,
// half its width, its rank (1 to 3, the higher the more it matters; 0 none), whether it is
// water and the kind of surface whose colour it is drawn in.
type LinePiece struct {
	From, To geom.Vec
	Heights  [2]float32
	Half     float32
	Rank     uint8
	Water    bool
	// Under says the road runs under the ground there, a tunnel's: its heights the ground's
	// over it.
	Under bool
	Kind  uint8
	// Along is how far along its line the piece starts, world units, as a broken line's dashes
	// are counted: kept to a quarter of a unit, modulo LineAlong.
	Along float32
}

// LineRanks is how many ranks a line is told by, none's 0 among them.
const LineRanks = 4

// LineAlong is how far along its line a piece's start is told before it is counted from zero
// again, world units.
const LineAlong = 16384

const (
	linesFile   = "lines.bin"
	linesFormat = 1
	// a line's words: its ends, their heights, half its width and its rank, water and kind
	lineWords = 8
)

var linesMagic = [4]byte{'G', 'R', 'L', 'N'}

// KeepLines writes the lines a tile keeps into the level in tiles in dir: the tile of a tier
// at a column and row, its folder made where the tile had none (the sea's); a tile keeping
// none loses the lines it kept.
func KeepLines(dir string, tier, col, row int, lines []LinePiece) error {
	if len(lines) == 0 {
		err := os.Remove(filepath.Join(dir, fmt.Sprint(tier), fmt.Sprintf("%d_%d", col, row),
			linesFile))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := encodeLines(lines)
	if err != nil {
		return err
	}
	return keepTileFile(dir, tier, col, row, linesFile, data)
}

// LinesOf is the lines the tile of a tier at a column and row keeps; nil where it keeps none.
func (l *File) LinesOf(tier, col, row int) ([]LinePiece, error) {
	if l.tiles == nil {
		return nil, fmt.Errorf("board: a level in one piece keeps no lines")
	}
	file := l.tiles.file(tileKey{tier, col, row}, linesFile)
	raw, err := fs.ReadFile(l.tiles.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines, err := decodeLines(raw)
	if err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	return lines, nil
}

// KeepLined has the manifest name of the level in tiles in dir say its overview's tiles keep
// the lines drawn from afar.
func KeepLined(dir, name string) error {
	manifest := filepath.Join(dir, filepath.FromSlash(name))
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	text, err := tilesSaying(raw, "lines", map[string]any{"format": linesFormat})
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	return os.WriteFile(manifest, text, 0o644)
}

// LinesKept reports whether a level's overview's tiles keep the lines drawn from afar; lines
// of another format are refused.
func (l *File) LinesKept() (bool, error) {
	if l.tiles == nil || l.tiles.lines == nil {
		return false, nil
	}
	if f := l.tiles.lines.Format; f != linesFormat {
		return true, fmt.Errorf("board: the level's lines are of format %d, where this reader "+
			"reads %d: write them anew", f, linesFormat)
	}
	return true, nil
}

// unitsOf is v in PlaceUnit steps, as a word
func unitsOf(v float32) uint32 { return uint32(int32(math.Round(float64(v) / PlaceUnit))) }

func fromUnits(w uint32) float32 { return float32(float64(int32(w)) * PlaceUnit) }

// encodeLines is a tile's lines as its file keeps them: a word a value in PlaceUnit steps, the
// words in columns as a mesh's are (planes), deflated
func encodeLines(lines []LinePiece) ([]byte, error) {
	words := make([]uint32, lineWords*len(lines))
	for i, l := range lines {
		if l.Rank >= LineRanks || l.Half < 0 {
			return nil, fmt.Errorf("a line of the rank %d, %g wide", l.Rank, 2*l.Half)
		}
		attr := uint32(l.Rank) | uint32(l.Kind)<<8
		if l.Water {
			attr |= 1 << 2
		}
		if l.Under {
			attr |= 1 << 3
		}
		attr |= uint32(int64(math.Round(float64(l.Along)*4))&0xffff) << 16
		copy(words[lineWords*i:], []uint32{unitsOf(l.From.X), unitsOf(l.From.Y),
			unitsOf(l.To.X), unitsOf(l.To.Y), unitsOf(l.Heights[0]), unitsOf(l.Heights[1]),
			unitsOf(l.Half), attr})
	}
	var out bytes.Buffer
	w := &writer{w: &out}
	w.put(linesMagic[:], uint32(linesFormat), uint32(len(lines)))
	z, err := zlib.NewWriterLevel(&out, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(columns(words, lineWords)); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), w.err
}

func decodeLines(raw []byte) ([]LinePiece, error) {
	const head = 12
	if len(raw) < head || !bytes.Equal(raw[:4], linesMagic[:]) {
		return nil, fmt.Errorf("no lines")
	}
	format := uint32(raw[4]) | uint32(raw[5])<<8 | uint32(raw[6])<<16 | uint32(raw[7])<<24
	if format != linesFormat {
		return nil, fmt.Errorf("lines of format %d, where this reader reads %d", format,
			linesFormat)
	}
	n := int(uint32(raw[8]) | uint32(raw[9])<<8 | uint32(raw[10])<<16 | uint32(raw[11])<<24)
	z, err := zlib.NewReader(bytes.NewReader(raw[head:]))
	if err != nil {
		return nil, err
	}
	data := make([]byte, 4*lineWords*n+1)
	// one byte more than the lines are: a stream holding more is no tile's
	got, err := io.ReadFull(z, data)
	if got != 4*lineWords*n || err != io.ErrUnexpectedEOF && (got > 0 || err != io.EOF) {
		return nil, fmt.Errorf("lines' stream of %d bytes, %d told: %v", got, 4*lineWords*n, err)
	}
	words := make([]uint32, lineWords*n)
	uncolumns(data[:4*lineWords*n], words, lineWords)
	lines := make([]LinePiece, n)
	for i := range lines {
		w := words[lineWords*i : lineWords*(i+1)]
		lines[i] = LinePiece{From: geom.NewVec(fromUnits(w[0]), fromUnits(w[1])),
			To:      geom.NewVec(fromUnits(w[2]), fromUnits(w[3])),
			Heights: [2]float32{fromUnits(w[4]), fromUnits(w[5])}, Half: fromUnits(w[6]),
			Rank: uint8(w[7] & 3), Water: w[7]&(1<<2) != 0, Under: w[7]&(1<<3) != 0,
			Kind: uint8(w[7] >> 8), Along: float32(w[7]>>16) / 4}
	}
	return lines, z.Close()
}

// columns are words of records stride words long as planes lays a mesh's: each of a record's
// words a column, a value as its difference from the one before, zigzagged, a column's lowest
// bytes first
func columns(words []uint32, stride int) []byte {
	n := len(words) / stride
	out := make([]byte, 4*len(words))
	for c := range stride {
		var last uint32
		at := 4 * n * c
		for i := range n {
			v := words[stride*i+c]
			d := int32(v - last)
			z := uint32(d<<1) ^ uint32(d>>31)
			last = v
			for b := range 4 {
				out[at+b*n+i] = byte(z >> (8 * b))
			}
		}
	}
	return out
}

// uncolumns reads the words back from what columns made of them
func uncolumns(raw []byte, words []uint32, stride int) {
	n := len(words) / stride
	for c := range stride {
		var last uint32
		at := 4 * n * c
		for i := range n {
			z := uint32(raw[at+i]) | uint32(raw[at+n+i])<<8 | uint32(raw[at+2*n+i])<<16 |
				uint32(raw[at+3*n+i])<<24
			last += z>>1 ^ -(z & 1)
			words[stride*i+c] = last
		}
	}
}
