package mesh

import (
	"math"
	"testing"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
)

func TestAPixelIsTheCamerasOwnScaleSquareToItsSight(t *testing.T) {
	sin, cos := f32.Sincos(math.Pi / 6)
	// looking north and down at 30°, a pixel half a unit: its step up the screen runs twice as
	// far over the ground
	parallel := camera.RayField{
		DX:  [3]float32{0.5, 0, 0},
		DY:  [3]float32{0, -0.5 / sin, 0},
		Dir: [3]float32{0, -cos, -sin},
	}
	if got := pixelOf(parallel, 800, 600); f32.Abs(got-0.5) > f32.Eps(0.5) {
		t.Errorf("a parallel camera's pixel %g, want 0.5", got)
	}
	// looking east and down at 30°, its focal length 1000 pixels, the field told from its
	// top-left pixel
	const focal = 1000
	right := [3]float32{0, 1.0 / focal, 0}
	down := [3]float32{-sin / focal, 0, -cos / focal}
	var dir [3]float32
	for i, ahead := range [3]float32{cos, 0, -sin} {
		dir[i] = ahead - 400*right[i] - 300*down[i]
	}
	perspective := camera.RayField{DDX: right, DDY: down, Dir: dir}
	if got := pixelOf(perspective, 800, 600); f32.Abs(got-1.0/focal) > f32.Eps(1) {
		t.Errorf("a perspective's pixel at a unit of depth %g, want %g", got, 1.0/focal)
	}
}
