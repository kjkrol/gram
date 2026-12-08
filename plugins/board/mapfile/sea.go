package mapfile

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
)

// SeaFile is the name KeepSea keeps a level's sea's depths under, beside its manifest.
const SeaFile = "sea.png"

// Sea is how deep the sea lies under a level, told to the picture alone, its ground staying
// where its heights say: a depth a corner a pixel, Columns by Rows of them Pixel metres apart,
// the first row the north edge, Step metres a step of a value.
type Sea struct {
	Columns int
	Rows    int
	Pixel   float32
	Step    float32
	Values  []uint8
}

// At is how deep the sea lies at a place of the world, metres: even between the corners
// (bilinear), held at the edge.
func (s *Sea) At(x, y float32) float32 {
	x = min(max(x/s.Pixel, 0), float32(s.Columns-1))
	y = min(max(y/s.Pixel, 0), float32(s.Rows-1))
	i, j := min(int(x), s.Columns-2), min(int(y), s.Rows-2)
	tx, ty := x-float32(i), y-float32(j)
	at := func(i, j int) float32 { return float32(s.Values[j*s.Columns+i]) * s.Step }
	a := at(i, j)*(1-tx) + at(i+1, j)*tx
	b := at(i, j+1)*(1-tx) + at(i+1, j+1)*tx
	return a*(1-ty) + b*ty
}

// readSea reads a sea's depths kept as an image of 8-bit grey
func readSea(fsys fs.FS, file string, pixel, step float32) (*Sea, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	grey, ok := img.(*image.Gray)
	if !ok {
		return nil, fmt.Errorf("board: %s: not an 8-bit grey image", file)
	}
	if pixel <= 0 || step <= 0 {
		return nil, fmt.Errorf("board: %s: its pixel and step are not set", file)
	}
	w, h := grey.Rect.Dx(), grey.Rect.Dy()
	if w < 2 || h < 2 {
		return nil, fmt.Errorf("board: %s: %dx%d pixels are no sea", file, w, h)
	}
	s := &Sea{Columns: w, Rows: h, Pixel: pixel, Step: step, Values: make([]uint8, w*h)}
	for j := range h {
		copy(s.Values[j*w:(j+1)*w], grey.Pix[j*grey.Stride:j*grey.Stride+w])
	}
	return s, nil
}

// KeepSea has the level whose manifest is name in dir keep s as its sea's depths, an image
// beside the manifest; nothing else of the level is touched.
func KeepSea(dir, name string, s *Sea) error {
	if s.Columns < 2 || s.Rows < 2 || len(s.Values) != s.Columns*s.Rows || s.Pixel <= 0 ||
		s.Step <= 0 {
		return fmt.Errorf("board: a sea of %dx%d values, %d told, a pixel of %g, a step of %g",
			s.Columns, s.Rows, len(s.Values), s.Pixel, s.Step)
	}
	manifest := filepath.Join(dir, filepath.FromSlash(name))
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	text, err := saying(raw, "", "sea", map[string]any{"file": SeaFile, "pixel": s.Pixel,
		"step": s.Step})
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	img := image.NewGray(image.Rect(0, 0, s.Columns, s.Rows))
	copy(img.Pix, s.Values)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(manifest), SeaFile), b.Bytes(),
		0o644); err != nil {
		return err
	}
	return os.WriteFile(manifest, text, 0o644)
}
