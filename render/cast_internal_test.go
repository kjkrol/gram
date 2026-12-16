package render

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/render/gputest"
)

// the ground of a 64 by 64 world seen from above, a pixel a unit, under a sun 45° up in the
// west, with what casts lays on it
func shaded(t *testing.T, casts func(f *Frame)) func(x, y int) [4]byte {
	t.Helper()
	cam := cameratest.NewFromSpace(64, 64, 0)
	cam.SetViewport(64, 64)
	screen := NewImage(64, 64)
	ground := new(groundSource).quad(0, 0, 64, 64, 0, groundGreen)
	c := NewComposer(ground, items(casts))
	lit := &Lights{Sun: Distant{Dir: [3]float32{-1, 0, 1}, Strength: 1}}
	c.Light(func() *Lights { return lit })
	c.DrawWorld(screen, cam)
	return pixelsOf(screen)
}

func TestFrame_APatchCastOverAnOutlineHasItsShapeDrawnOutAwayFromTheLight(t *testing.T) {
	gputest.Need(t)
	// a corner of a square 8 a side, its right angle to the north-west, 8 tall round (20, 32):
	// under this sun its shadow is drawn out 8 east
	foot := [][2]float32{{-4, -4}, {4, -4}, {-4, 4}}
	box := geom.NewAABBAt(geom.NewVec(16, 28), 8, 8)
	over := func(foot [][2]float32, turn float32, s Shadowing) func(x, y int) [4]byte {
		return shaded(t, func(f *Frame) { f.CastOver(foot, turn, box, 0, 8, s, nil, 0) })
	}
	dark := func(p [4]byte) bool { return p[1] < groundGreen.G-40 }
	bare := func(p [4]byte) bool { return p[1] > groundGreen.G-4 }
	at := over(foot, 0, Shadowing{})
	for _, p := range [][2]int{{19, 31}, {26, 30}, {22, 34}} {
		if !dark(at(p[0], p[1])) {
			t.Errorf("the ground at %v is %v, want it in the shadow", p, at(p[0], p[1]))
		}
	}
	// within the rectangle round the shadow, past the outline's long side; and before the light
	for _, p := range [][2]int{{30, 35}, {27, 35}, {35, 30}, {12, 30}, {20, 24}} {
		if !bare(at(p[0], p[1])) {
			t.Errorf("the ground at %v is %v, want it out of the shadow", p, at(p[0], p[1]))
		}
	}
	// turned half round, the right angle lies to the south-east: its far side is square now
	at = over(foot, math.Pi, Shadowing{})
	if !bare(at(17, 29)) || !dark(at(30, 34)) || !dark(at(22, 34)) {
		t.Errorf("turned half round the ground is %v at (17, 29), %v at (30, 34) and %v at "+
			"(22, 34); want the first bare and the others in the shadow", at(17, 29), at(30, 34),
			at(22, 34))
	}
	// what casts none casts none over an outline either, and an outline of too many corners or
	// of too few leaves the patch its box's
	if at := over(foot, 0, Shadowing{Cast: NoShadow}); !bare(at(19, 31)) {
		t.Errorf("casting none, the ground under it is %v", at(19, 31))
	}
	for _, odd := range [][][2]float32{foot[:2], make([][2]float32, OutlineCorners+1)} {
		if at := over(odd, 0, Shadowing{}); !dark(at(27, 34)) {
			t.Errorf("over an outline of %d corners the ground at (27, 34) is %v, want the "+
				"patch of its box there", len(odd), at(27, 34))
		}
	}
}
