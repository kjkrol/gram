package buildings

import (
	"math"
	"testing"
)

func TestTiledNoise_RepeatsEveryCellsAndStaysInItsRange(t *testing.T) {
	const cells = 16
	for i := range 200 {
		x, y := float64(i)*0.173, float64(i)*0.311
		v := tiledNoise(x, y, cells, 3)
		if v < 0 || v >= 1 {
			t.Fatalf("the noise at (%v, %v) is %v, want within [0, 1)", x, y, v)
		}
		if w := tiledNoise(x+cells, y+2*cells, cells, 3); math.Abs(v-w) > 1e-9 {
			t.Fatalf("the noise at (%v, %v) is %v and a tile on %v, want the same", x, y, v, w)
		}
	}
}
