package mesh

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// straight down from 100 up, a screen pixel a world unit
type downward struct{ camera.Camera }

func (downward) Rays() (camera.RayField, bool) {
	return camera.RayField{
		Origin: [3]float32{0, 0, 100},
		DX:     [3]float32{1, 0, 0},
		DY:     [3]float32{0, 1, 0},
		Dir:    [3]float32{0, 0, -1},
	}, true
}

// level is a part of the ground over box at height, of the surface kind
func level(t *testing.T, box geom.AABB, height float32, kind uint8) *part {
	t.Helper()
	p := &part{square: box, reach: box, low: height, high: height, tile: [4]float32{0, 0, step, 0}}
	for _, c := range [4]geom.Vec{box.TopLeft, geom.NewVec(box.BottomRight.X, box.TopLeft.Y),
		geom.NewVec(box.TopLeft.X, box.BottomRight.Y), box.BottomRight} {
		w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: height,
			Up: [3]float32{0, 0, 1}, Kind: kind}, geom.Vec{}, 0, step)
		if !ok {
			t.Fatal("a corner the mesh cannot tell")
		}
		p.words = append(p.words, w[:]...)
	}
	p.indices = []uint32{0, 1, 2, 1, 3, 2}
	return p
}

func TestASurfaceOfAClearKindLeavesThePixelToWhatLiesBehindIt(t *testing.T) {
	gputest.Need(t)
	const side = 64
	// the kinds' colours: red, clear, green, blue
	kinds := render.NewImage(256, 4)
	pix := make([]byte, 4*256*4)
	for k, c := range [][4]byte{{255, 0, 0, 255}, {0, 0, 0, 0}, {0, 255, 0, 255},
		{0, 0, 255, 255}} {
		copy(pix[4*k:], c[:])
	}
	kinds.WritePixels(pix)
	r := NewRenderer(&Ground{level: &mapfile.File{}}, Config{
		Kinds: func() (*render.Image, *render.Image) { return kinds, nil },
	})
	cam := downward{cameratest.NewFromSpace(side, side, 0)}
	box := func(x0, x1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, 0), geom.NewVec(x1, side))
	}
	screen := render.NewImage(side, side)
	depth := render.NewDepth()
	screen.ClearDepth(depth)
	u := render.UniformsOf(map[string]any{"Ambience": []float32{1, 1, 1}})
	draw := func(parts ...*part) {
		r.seen[cam] = &sight{parts: parts, alive: make([]bool, len(parts))}
		r.Draw(render.Target{Screen: screen, Depth: depth}, cam, u)
	}
	// green ground at 0; over it at 10 the clear kind's west half and red's east half
	draw(level(t, box(0, side), 0, 2), level(t, box(0, side/2), 10, 1),
		level(t, box(side/2, side), 10, 0))
	shown := make([]byte, 4*side*side)
	read := func(x int) [3]byte {
		screen.ReadPixels(shown)
		p := shown[4*(side/2*side+x):]
		return [3]byte{p[0], p[1], p[2]}
	}
	most := func(c [3]byte) int {
		k := 0
		for i := range 3 {
			if c[i] > c[k] {
				k = i
			}
		}
		return k
	}
	if w, e := read(16), read(48); most(w) != 1 || most(e) != 0 {
		t.Errorf("under the clear kind %v, under the red %v: want the green behind it, the red",
			w, e)
	}
	// blue at 5 after: it shows where the clear kind wrote no depth, the red hides it
	draw(level(t, box(0, side), 5, 3))
	if w, e := read(16), read(48); most(w) != 2 || most(e) != 0 {
		t.Errorf("blue drawn under the clear kind %v, under the red %v: want blue, then red",
			w, e)
	}
}
