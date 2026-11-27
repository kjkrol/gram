package mapfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// Water is a map's water running across a cell of a level's board: its kind (Stream or
// Channel), how wide, metres, 0 where the map says not, and the cell it runs on into, NoCell
// where it ends there.
type Water struct {
	Cell  uint32
	Kind  Kind
	Width float32
	Down  uint32
}

// NoCell is a Water's Down where it runs into no cell.
const NoCell = math.MaxUint32

const (
	watersFile = "waters.bin"
	// a file of a tile's water: its magic and version, a count, a water in waterBytes
	watersMagic   = "GWTR"
	watersVersion = 1
	waterBytes    = 4 + 1 + 2 + 4
)

// KeepWaters writes the water running across the cells of a level's tile; none, no file.
func KeepWaters(dir string, col, row int, waters []Water) error {
	if len(waters) == 0 {
		err := os.Remove(filepath.Join(dir, "0", fmt.Sprintf("%d_%d", col, row), watersFile))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	data := make([]byte, 0, 12+len(waters)*waterBytes)
	data = append(data, watersMagic...)
	data = binary.LittleEndian.AppendUint32(data, watersVersion)
	data = binary.LittleEndian.AppendUint32(data, uint32(len(waters)))
	for _, w := range waters {
		data = binary.LittleEndian.AppendUint32(data, w.Cell)
		data = append(data, uint8(w.Kind))
		data = binary.LittleEndian.AppendUint16(data,
			uint16(min(math.Round(float64(w.Width)*100), math.MaxUint16)))
		data = binary.LittleEndian.AppendUint32(data, w.Down)
	}
	return keepTileFile(dir, 0, col, row, watersFile, data)
}

// WatersOf is the water running across the cells of a level's tile, as KeepWaters wrote it;
// none where the tile keeps none, as a level laid before the water does.
func (l *File) WatersOf(col, row int) ([]Water, error) {
	if l.tiles == nil {
		return nil, nil
	}
	file := l.tiles.file(tileKey{0, col, row}, watersFile)
	raw, err := fs.ReadFile(l.tiles.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 || string(raw[:4]) != watersMagic {
		return nil, fmt.Errorf("board: %s: not a tile's water", file)
	}
	if v := binary.LittleEndian.Uint32(raw[4:]); v != watersVersion {
		return nil, fmt.Errorf("board: %s: the water of version %d, the reader's is %d", file, v,
			watersVersion)
	}
	n := int(binary.LittleEndian.Uint32(raw[8:]))
	if len(raw) != 12+n*waterBytes {
		return nil, fmt.Errorf("board: %s: %d waters in %d bytes", file, n, len(raw))
	}
	out := make([]Water, n)
	for i := range out {
		w := raw[12+i*waterBytes:]
		out[i] = Water{
			Cell:  binary.LittleEndian.Uint32(w),
			Kind:  Kind(w[4]),
			Width: float32(binary.LittleEndian.Uint16(w[5:])) / 100,
			Down:  binary.LittleEndian.Uint32(w[7:]),
		}
	}
	return out, nil
}
