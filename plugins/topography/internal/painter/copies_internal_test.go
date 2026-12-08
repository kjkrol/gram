package painter

import (
	"image"
	"image/color"
	"testing"
)

// TestADetailsCopiesAreEachTheMeanOfTheOneAbove bakes a tile of a gradient and a speck and
// reads its copies: each pixel of a copy the mean of the four under it in the copy above, the
// first the tile as baked, each bordered by a pixel of its far side.
func TestADetailsCopiesAreEachTheMeanOfTheOneAbove(t *testing.T) {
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
	w := 2 * DetailPitch
	pix := make([]byte, 4*w*(1+DetailPitch))
	bakeTile(pix, w, DetailPitch+1, 2, img)
	out := copiesOf(pix, w, 2, 1, 2)
	cw := 2 * CopiesWidth
	// tile 1 lies in the second cell, the second tile of the sheet's row
	at := func(level, x, y int) []byte {
		o := 4 * ((1+y)*cw + CopiesWidth + CopyX(level) + x)
		return out[o : o+4]
	}
	for y := range DetailPx {
		for x := range DetailPx {
			o := 4 * ((2+y)*w + DetailPitch + 1 + x)
			if got, want := at(0, x, y), pix[o:o+4]; string(got) != string(want) {
				t.Fatalf("the first copy at %d, %d %v, want the tile's %v", x, y, got, want)
			}
		}
	}
	for level := 1; level < CopiesLevels; level++ {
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
		if string(at(level, -1, 3)) != string(at(level, side-1, 3)) ||
			string(at(level, side, side)) != string(at(level, 0, 0)) {
			t.Errorf("the copy %d is not bordered by a pixel of its far side", level)
		}
	}
}
