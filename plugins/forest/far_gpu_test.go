package forest_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// a ground of nothing but its depth, for the trees to stand in
type depthOnly struct{}

func (depthOnly) Compose(f *render.Frame, _ camera.Camera)           { f.DrawOpaque() }
func (depthOnly) Draw(render.Target, camera.Camera, render.Uniforms) {}

// looking is a camera in relief looking along ahead from elevation radians over the level at the
// world point at, a pixel a world unit, its lines of sight all one way
type looking struct {
	camera.Camera
	ahead     geom.Vec
	elevation float32
	at        [3]float32
	// world units a pixel, 1 where zero
	per float32
}

const shotSide = 64

func lookingAt(at [3]float32, ahead geom.Vec, elevation float32) looking {
	c := cameratest.NewFromAbove(width, height)
	c.SetViewport(shotSide, shotSide)
	return looking{Camera: c, ahead: ahead, elevation: elevation, at: at}
}

func (looking) Projection() camera.Projection { return standingUp{} }

func (l looking) Rays() (camera.RayField, bool) {
	ce, se := float32(math.Cos(float64(l.elevation))), float32(math.Sin(float64(l.elevation)))
	dir := [3]float32{l.ahead.X * ce, l.ahead.Y * ce, -se}
	// the world's y runs south: the way across a picture looking along ahead
	right := [3]float32{-l.ahead.Y, l.ahead.X, 0}
	down := [3]float32{right[1]*dir[2] - right[2]*dir[1], right[2]*dir[0] - right[0]*dir[2],
		right[0]*dir[1] - right[1]*dir[0]}
	per := max(l.per, 1)
	for k := range 3 {
		right[k], down[k] = right[k]*per, down[k]*per
	}
	var o [3]float32
	for k := range o {
		o[k] = l.at[k] - (right[k]+down[k])*shotSide/2 - dir[k]*500
	}
	return camera.RayField{Origin: o, DX: right, DY: down, Dir: dir}, true
}

// sky is a sky whose air hazes what lies some way off
type sky struct{ sight float32 }

func (s sky) Air() air.Weather { return air.Weather{Sight: s.sight} }

// raysOf is a camera in relief seeing what cam sees, its lines of sight straight down
type raysOf struct{ inRelief }

func (raysOf) Rays() (camera.RayField, bool) {
	return camera.RayField{DX: [3]float32{1, 0, 0}, DY: [3]float32{0, 1, 0},
		Dir: [3]float32{0, 0, -1}}, true
}

type hazed struct{}

func (hazed) Hazes() bool { return true }

// a ball of wood beside the trunk, on the body's y, under the crown of leaves
var sided = append(append([]world.Part(nil), oakParts...), world.Part{Shape: world.Spheroid,
	From: [3]float32{0, 6, 10}, To: [3]float32{0, 6, 14}, Wide: 6, Paint: forest.Wood})

// farShot is an oak with a body far off seen through cam, its foot at (1024, 512), unturned, in
// the light of a sun as strong as sun, the sky's air hazing it where hazes: the screen's pixels
func farShot(t *testing.T, cam func() camera.Camera, sun float32, haze float32) []byte {
	t.Helper()
	bodied := oak
	bodied.Parts = sided
	g := newGrove(t, planting(forest.Stand{Mix: []forest.Share{{Tree: "oak"}}},
		tree{"oak", bodied}), nil)
	if haze > 0 {
		g.p.WithAir(sky{sight: haze}, hazed{})
	}
	if err := g.eng.Frame(); err != nil {
		t.Fatal(err)
	}
	c := cam()
	if !g.p.FarShow(c, []forest.FarTree{{Kind: "oak", At: geom.NewVec(1024, 512)}}, 1) {
		t.Fatal("the forest draws no trees far off")
	}
	g.p.FarPublish()
	comp := render.NewComposer(depthOnly{}, g.p.FarSource())
	comp.Light(func() *render.Lights {
		return &render.Lights{Sun: render.Distant{Dir: [3]float32{0.3, 0.2, 1}, Strength: sun,
			Ambient: 0.4}}
	})
	screen := render.NewImage(shotSide, shotSide)
	for range 2 {
		g.p.FarShow(c, []forest.FarTree{{Kind: "oak", At: geom.NewVec(1024, 512)}}, 1)
		comp.DrawWorld(screen, c)
	}
	pix := make([]byte, 4*shotSide*shotSide)
	screen.ReadPixels(pix)
	return pix
}

// drawn is what of pix is drawn: its box, the mean colour of its pixels, and the middle across
// of those of wood, browner than they are green
type drawn struct {
	x0, y0, x1, y1 int
	n              int
	mean           [3]float32
	wood           float32
}

func drawnOf(pix []byte) drawn {
	d := drawn{x0: shotSide, y0: shotSide, x1: -1, y1: -1}
	var woods, woodX float32
	for y := range shotSide {
		for x := range shotSide {
			p := pix[4*(y*shotSide+x):]
			if p[3] < 128 {
				continue
			}
			d.n++
			d.x0, d.y0, d.x1, d.y1 = min(d.x0, x), min(d.y0, y), max(d.x1, x), max(d.y1, y)
			for k := range 3 {
				d.mean[k] += float32(p[k])
			}
			if p[0] > p[1] {
				woods++
				woodX += float32(x)
			}
		}
	}
	for k := range 3 {
		d.mean[k] /= float32(max(d.n, 1))
	}
	d.wood = woodX / max(woods, 1)
	return d
}

func TestFar_ATreeIsDrawnAsItsBodysCardAtItsPlaceCutOutInItsColoursLit(t *testing.T) {
	gputest.Need(t)
	side := func() camera.Camera {
		return lookingAt([3]float32{1024, 512, 20}, geom.NewVec(1, 0), math.Pi/6)
	}
	d := drawnOf(farShot(t, side, 1, 0))
	if d.n == 0 {
		t.Fatal("nothing drawn of the oak far off")
	}
	if mid := (d.x0 + d.x1) / 2; mid < shotSide/2-3 || mid > shotSide/2+3 {
		t.Errorf("the oak drawn across %d to %d, want it about the middle", d.x0, d.x1)
	}
	// the card is its crown's width across, the corners round the crown cut out
	if w := d.x1 - d.x0 + 1; w < 14 || w > 24 {
		t.Errorf("the oak drawn %d pixels across, want about its crown's 20", w)
	}
	if d.n > (d.x1-d.x0+1)*(d.y1-d.y0+1)*9/10 {
		t.Errorf("%d of the oak's card's pixels drawn, want what is round its crown cut out", d.n)
	}
	if d.mean[1] <= d.mean[0] || d.mean[1] <= d.mean[2] {
		t.Errorf("the oak drawn in %v, want the green of its leaves", d.mean)
	}
	dark := drawnOf(farShot(t, side, 0.1, 0))
	if luma(dark.mean) >= luma(d.mean)*0.9 {
		t.Errorf("the oak under a weak sun drawn as bright as %v, under a strong one %v",
			luma(dark.mean), luma(d.mean))
	}
}

func luma(c [3]float32) float32 { return 0.3*c[0] + 0.59*c[1] + 0.11*c[2] }

func TestFar_ATreeFarOffIsHazedByTheAir(t *testing.T) {
	gputest.Need(t)
	side := func() camera.Camera {
		return lookingAt([3]float32{1024, 512, 20}, geom.NewVec(1, 0), math.Pi/6)
	}
	clear, hazy := drawnOf(farShot(t, side, 1, 0)), drawnOf(farShot(t, side, 1, 100))
	if hazy.n == 0 {
		t.Fatal("nothing drawn of the oak in the haze")
	}
	var off float32
	for k := range 3 {
		off += f32abs(hazy.mean[k] - clear.mean[k])
	}
	if off < 20 {
		t.Errorf("the oak drawn in %v in the haze, %v in clear air: want it hazed", hazy.mean,
			clear.mean)
	}
}

func f32abs(v float32) float32 { return float32(math.Abs(float64(v))) }

func TestFar_TheCardFollowsTheEyeRoundTheTreeAndLiesSeenSteeplyFromAbove(t *testing.T) {
	gputest.Need(t)
	along := func(x float32) func() camera.Camera {
		return func() camera.Camera {
			return lookingAt([3]float32{1024, 512, 20}, geom.NewVec(x, 0), math.Pi/6)
		}
	}
	east, west := drawnOf(farShot(t, along(1), 1, 0)), drawnOf(farShot(t, along(-1), 1, 0))
	// the ball of wood on the body's y is on the right looking east, on the left looking west
	if mid := float32(east.x0+east.x1) / 2; east.wood <= mid {
		t.Errorf("looking east the wood is drawn at %v, left of the middle %v", east.wood, mid)
	}
	if mid := float32(west.x0+west.x1) / 2; west.wood >= mid {
		t.Errorf("looking west the wood is drawn at %v, right of the middle %v", west.wood, mid)
	}
	standing := east
	if h, w := standing.y1-standing.y0+1, standing.x1-standing.x0+1; h < 3*w/2 {
		t.Errorf("seen from the side the oak is %d tall and %d wide, want it standing", h, w)
	}
	down := drawnOf(farShot(t, func() camera.Camera {
		return lookingAt([3]float32{1024, 512, 20}, geom.NewVec(1, 0), math.Pi/2-0.01)
	}, 1, 0))
	if h, w := down.y1-down.y0+1, down.x1-down.x0+1; down.n == 0 || h > 5*w/4 || w > 5*h/4 {
		t.Errorf("straight from above the oak is %d tall and %d wide, want its crown seen from "+
			"above", h, w)
	}
}

func TestFar_NoTreeFarOffWhileTheWorldsSheetsAreOpen(t *testing.T) {
	gputest.Need(t)
	// a board on a lattice opens the world's sheets; seen at L4, every sector wants its trees
	g := newGroveOver(t, planting(forest.Stand{Mix: []forest.Share{{Tree: "oak"}}},
		tree{"oak", oak}), nil, lod.Ladder{
		Scales: [lod.Levels - 1]float32{0, 0, 0.8, 0.4, 0.2},
		Fold:   float32(foldAfter.Seconds()),
	})
	if err := g.eng.Frame(); err != nil {
		t.Fatal(err)
	}
	g.zoom(0.3)
	v := g.w.Write().NewView(raysOf{inRelief{g.cam}})
	g.run(2)
	if got := len(g.p.FarWants(v)); got != 8 {
		t.Fatalf("the camera wants the far trees of %d sectors, want all 8", got)
	}
	if got := g.p.FarPublish(); got > 0 {
		t.Errorf("with the sheets open %d cameras draw trees far off, want none", got)
	}
}

func TestFar_ATreeSmallOnTheScreenIsDrawnInItsPhotographsMeanColour(t *testing.T) {
	gputest.Need(t)
	at := func(per float32) func() camera.Camera {
		return func() camera.Camera {
			l := lookingAt([3]float32{1024, 512, 20}, geom.NewVec(1, 0), math.Pi/6)
			l.per = per
			return l
		}
	}
	// some 50 pixels tall, then some 4
	near, far := drawnOf(farShot(t, at(1), 1, 0)), drawnOf(farShot(t, at(12), 1, 0))
	if far.n == 0 || far.n > near.n/20 {
		t.Fatalf("the oak drawn %d pixels near and %d far, want far a few", near.n, far.n)
	}
	for k := range 3 {
		if f32abs(far.mean[k]-near.mean[k]) > 0.15*max(near.mean[k], 20) {
			t.Fatalf("the oak drawn small in %v, large in %v: want the same tone", far.mean,
				near.mean)
		}
	}
}
