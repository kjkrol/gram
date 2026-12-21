package painter

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// gradient is a tile of a gradient in each channel and a speck
func gradient() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, DetailPx, DetailPx))
	for y := range DetailPx {
		for x := range DetailPx {
			v := uint8((x*3 + y*5) % 256)
			if x == 100 && y == 7 {
				v = 255
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: 255 - v, B: v / 2, A: 255})
		}
	}
	return img
}

// TestASheetsTilesHoldTheirCopiesDownToAPixelEachTheMeanOfTheOneAbove bakes two tiles, the
// second a gradient, and reads the second's cell: its first copy the tile as baked, each next
// one the mean of the four under it in the one above, each bordered by a pixel of its far side.
func TestASheetsTilesHoldTheirCopiesDownToAPixelEachTheMeanOfTheOneAbove(t *testing.T) {
	img := gradient()
	pix, w, h := sheetOf([]sheetTier{
		{imgs: [MaxVariants]image.Image{solidImage(90, 8)}, n: 1, side: 32},
		{imgs: [MaxVariants]image.Image{img}, n: 1, side: 96},
	}, true)
	if w != 2*CopiesWidth || h != CopiesHeight+HeaderRows {
		t.Fatalf("the sheet is %d by %d, want two cells in a row over a header, %d by %d", w, h,
			2*CopiesWidth, CopiesHeight+HeaderRows)
	}
	at := func(level, x, y int) []byte {
		cx, cy := CopyAt(level)
		o := 4 * ((cy+y)*w + CopiesWidth + cx + x)
		return pix[o : o+4]
	}
	tile := make([]byte, 4*DetailPitch*DetailPitch)
	bakeTile(tile, DetailPitch, 1, 1, img, 1, true)
	for y := range DetailPx {
		for x := range DetailPx {
			o := 4 * ((1+y)*DetailPitch + 1 + x)
			if got, want := at(0, x, y), tile[o:o+4]; string(got) != string(want) {
				t.Fatalf("the first copy at %d, %d %v, want the tile's %v", x, y, got, want)
			}
		}
	}
	for level := 1; level < ChainLevels; level++ {
		side := DetailPx >> level
		for y := range side {
			for x := range side {
				for c := range 4 {
					sum := 0
					for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
						sum += int(at(level-1, 2*x+d[0], 2*y+d[1])[c])
					}
					if got, want := at(level, x, y)[c], byte((sum+2)/4); got != want {
						t.Fatalf("the copy %d at %d, %d channel %d %d, want %d", level, x, y,
							c, got, want)
					}
				}
			}
		}
		if string(at(level, -1, side/2)) != string(at(level, side-1, side/2)) ||
			string(at(level, side, side)) != string(at(level, 0, 0)) ||
			string(at(level, side/2, -1)) != string(at(level, side/2, side-1)) {
			t.Errorf("the copy %d is not bordered by a pixel of its far side", level)
		}
	}
	if last := at(ChainLevels-1, 0, 0); last[0] < 127 || last[0] > 129 || last[1] < 127 ||
		last[1] > 129 || last[2] < 127 || last[2] > 129 {
		t.Errorf("the last copy, a pixel, is %v, want the tile's mean, 128 in each channel", last)
	}
	header := func(k int) uint16 {
		o := 4 * ((h-1)*w + k)
		return uint16(pix[o]) | uint16(pix[o+1])<<8
	}
	if header(0) != half(32) || header(1) != half(96) {
		t.Errorf("the header holds %#x and %#x, want the sides 32 and 96 as halves %#x and %#x",
			header(0), header(1), half(32), half(96))
	}
}

// TestACellsCopiesLieApartWithinIt lays every copy's box with its border in a cell and finds
// none overlapping another or running out of the cell.
func TestACellsCopiesLieApartWithinIt(t *testing.T) {
	var boxes []image.Rectangle
	for level := range ChainLevels {
		x, y := CopyAt(level)
		side := DetailPx >> level
		box := image.Rect(x-1, y-1, x+side+1, y+side+1)
		if !box.In(image.Rect(0, 0, CopiesWidth, CopiesHeight)) {
			t.Errorf("the copy %d lies at %v, out of the cell", level, box)
		}
		for k, other := range boxes {
			if box.Overlaps(other) {
				t.Errorf("the copy %d at %v overlaps the copy %d at %v", level, box, k, other)
			}
		}
		boxes = append(boxes, box)
	}
	for level := range CopiesLevels {
		if x, y := CopyAt(level); x != CopyX(level) || y != 1 {
			t.Errorf("the copy %d lies at %d, %d, want a level's meshes' %d, 1", level, x, y,
				CopyX(level))
		}
	}
}

func TestHalf_IsTheNearestHalfFloat(t *testing.T) {
	for v, want := range map[float32]uint16{
		1:       0x3c00,
		0.5:     0x3800,
		32:      0x5000,
		192:     0x5a00,
		300.25:  0x5cb1,
		65504:   0x7bff,
		1e6:     0x7bff,
		1e-9:    0,
		-2:      0xc000,
		2049.99: 0x6801,
	} {
		if got := half(v); got != want {
			t.Errorf("half(%v) is %#x, want %#x", v, got, want)
		}
	}
}

// TestASheetsNoiseTileLiesBesideTheCopiesBorderedByItsFarSide bakes a sheet and reads its noise
// tile: clear of every copy of the first cell, the same bytes at every bake, each channel spread
// evenly round a half, the third smooth, bordered by a texel of its far side.
func TestASheetsNoiseTileLiesBesideTheCopiesBorderedByItsFarSide(t *testing.T) {
	x0, y0 := NoiseAt()
	tile := image.Rect(x0-1, y0-1, x0+NoisePx+1, y0+NoisePx+1)
	if !tile.In(image.Rect(0, 0, CopiesWidth, CopiesHeight)) {
		t.Fatalf("the noise tile lies at %v, out of the cell", tile)
	}
	for level := range ChainLevels {
		x, y := CopyAt(level)
		side := DetailPx >> level
		if box := image.Rect(x-1, y-1, x+side+1, y+side+1); box.Overlaps(tile) {
			t.Errorf("the noise tile at %v overlaps the copy %d at %v", tile, level, box)
		}
	}
	pix, w, _ := sheetOf([]sheetTier{
		{imgs: [MaxVariants]image.Image{solidImage(90, 8)}, n: 1, side: 32},
	}, true)
	at := func(x, y int) []byte {
		o := 4 * ((y0+y)*w + x0 + x)
		return pix[o : o+4]
	}
	want := noise()
	var sum [4]float64
	for y := range NoisePx {
		for x := range NoisePx {
			got, o := at(x, y), 4*(y*NoisePx+x)
			if string(got) != string(want[o:o+4]) {
				t.Fatalf("the noise at %d, %d is %v, want %v", x, y, got, want[o:o+4])
			}
			for c := range sum {
				sum[c] += float64(got[c])
			}
		}
	}
	// the smooth channel is but NoiseSmooth knots squared: its mean wanders further
	for c, s := range sum {
		spread := 8.0
		if c == 2 {
			spread = 32
		}
		if mean := s / NoisePx / NoisePx; math.Abs(mean-127.5) > spread {
			t.Errorf("the noise's channel %d has a mean of %.1f, want about 127.5", c, mean)
		}
	}
	if string(at(-1, 5)) != string(at(NoisePx-1, 5)) ||
		string(at(NoisePx, NoisePx)) != string(at(0, 0)) ||
		string(at(7, -1)) != string(at(7, NoisePx-1)) {
		t.Error("the noise tile is not bordered by a texel of its far side")
	}
	if string(noise()) != string(want) {
		t.Error("the noise is not the same at every bake")
	}
	for y := range NoisePx {
		for x := range NoisePx - 1 {
			if d := int(at(x+1, y)[2]) - int(at(x, y)[2]); d < -64 || d > 64 {
				t.Fatalf("the smooth noise steps by %d from %d, %d to the next texel", d, x, y)
			}
		}
	}
}
