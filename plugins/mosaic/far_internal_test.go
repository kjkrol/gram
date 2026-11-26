package mosaic

import (
	"image/color"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// ringed is a world of sectors 64 a side looked at from a place: closely within near of it, at
// the strategic scale within mid, at its coarse rung within far, not at all past that
type ringed struct {
	at             geom.Vec
	near, mid, far float32
}

var _ levels = (*ringed)(nil)

func (s *ringed) SectorsLen() int     { return (testSide / 64) * (testSide / 64) }
func (s *ringed) SectorSide() float32 { return 64 }

func (s *ringed) LevelAt(x, y float32) lod.Level {
	switch d := f32.Hypot(x-s.at.X, y-s.at.Y); {
	case d < s.near:
		return lod.L2
	case d < s.mid:
		return lod.L4
	case d < s.far:
		return lod.L5
	}
	return lod.Omitted
}

func TestTheGroundFromAfarIsNothingLaidAndCoversWhatIsSeen(t *testing.T) {
	g := newGround(testMapCut(t), testSide, testSide, Config{Linger: 3, Afar: lod.L5}.filled())
	// from the north-west corner: the part there in full, the three round it in outline, the
	// rest seen from afar
	r := &ringed{at: geom.NewVec(40, 40), near: 80, mid: 200, far: 400}
	settle(t, g, r, nil)
	want := [9]state{full, outlined, bare, outlined, outlined, bare, bare, bare, bare}
	held := g.held()
	for i := range g.parts {
		p := &g.parts[i]
		if p.state != want[i] || !p.seen || p.drawn != (want[i] != bare) {
			t.Errorf("part %d stands %d, seen %v, drawn %v; want %d, seen, drawn %v", i,
				p.state, p.seen, p.drawn, want[i], want[i] != bare)
		}
		if laid := held[4*i] == 255; laid != p.drawn || held[4*i+1] != 255 {
			t.Errorf("part %d is told the shaders as %v, want the plane %v and seen", i,
				held[4*i:4*i+4], p.drawn)
		}
	}
	if !g.afar() {
		t.Error("no part is told drawn from afar")
	}
	// nothing of the parts from afar in the plane: its cells' points all lie in those laid
	for i := range g.parts {
		if p := &g.parts[i]; p.state == bare && len(p.origins) > 0 {
			t.Errorf("the part %d from afar holds %d origins in the plane", i, len(p.origins))
		}
	}

	// the ground from afar is whole over the world and at the heights told from afar
	f := g.makeFar()
	if n := len(f.triangles) % triangleFloats; n != 0 {
		t.Fatalf("the ground from afar is %d floats past whole triangles", n)
	}
	for k := 0; k < len(f.triangles); k += triangleFloats {
		for v := k; v < k+12; v += 4 {
			at := geom.NewVec(f.triangles[v], f.triangles[v+1])
			if got, want := f.triangles[v+2], g.m.Far(at); got != want {
				t.Fatalf("a corner from afar at %v stands at %v, told from afar %v", at, got, want)
			}
		}
	}
	for x := float32(1); x < testSide; x += 7 {
		for y := float32(1); y < testSide; y += 7 {
			if !underFar(f, x, y) {
				t.Fatalf("(%v, %v) lies under none of the ground from afar", x, y)
			}
		}
	}

	// the same seen with no level drawn from afar: every part seen is laid, as ever
	g = newGround(testMapCut(t), testSide, testSide, Config{Linger: 3}.filled())
	settle(t, g, r, nil)
	for i := range g.parts {
		if want := max(want[i], outlined); g.parts[i].state != want {
			t.Errorf("with nothing drawn from afar part %d stands %d, want %d", i,
				g.parts[i].state, want)
		}
	}
	if g.afar() {
		t.Error("with every part seen laid one is told drawn from afar")
	}
}

// underFar reports whether a triangle of the ground from afar covers (x, y)
func underFar(f farGround, x, y float32) bool {
	for k := 0; k < len(f.triangles); k += triangleFloats {
		tri := f.triangles[k:]
		ax, ay, bx, by, cx, cy := tri[0], tri[1], tri[4], tri[5], tri[8], tri[9]
		d1 := (x-bx)*(ay-by) - (ax-bx)*(y-by)
		d2 := (x-cx)*(by-cy) - (bx-cx)*(y-cy)
		d3 := (x-ax)*(cy-ay) - (cx-ax)*(y-ay)
		if !((d1 < 0 || d2 < 0 || d3 < 0) && (d1 > 0 || d2 > 0 || d3 > 0)) {
			return true
		}
	}
	return false
}

func TestHeightsAreToldFromAfarWhereNothingIsLaid(t *testing.T) {
	m := testMapCut(t)
	m.Far = func(at geom.Vec) float32 { return 1000 + at.X }
	p := &Plugin{ground: newGround(m, testSide, testSide, Config{Linger: 3, Afar: lod.L5}.filled())}
	p.read.p = p
	settle(t, p.ground, &ringed{at: geom.NewVec(40, 40), near: 80, mid: 200, far: 400}, nil)
	if got := p.Read(0).HeightAt(320, 320); got != 1320 {
		t.Errorf("where nothing is laid the ground stands at %v, want 1320 as told from afar", got)
	}
	if got := p.Read(0).HeightAt(40, 40); got >= 1000 {
		t.Errorf("where the plane stands the ground is at %v, told from afar", got)
	}
}

func TestThePlaneStandsWhereItIsLaidAndTheGroundFromAfarWhereElseItIsSeen(t *testing.T) {
	gputest.Need(t)
	const side = 4096
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: side, Height: side},
		Entities: world.EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 8},
		Heights:  true,
	})
	// sixteen parts of 1024 m: the plane stands in the sixth, the last is seen by no one
	p := NewPlugin(w, Map{Tile: 1024}, Config{})
	afar := color.RGBA{R: 40, G: 160, B: 80, A: 255}
	look := DefaultLook
	look.Colors[Ground] = afar
	p.SetLook(look)
	p.WithAtmosphere(skyOver{sun: light.Distant{Dir: [3]float32{0, 0, 1}, Strength: 1}})
	cam := cameras.NewPlugin(w, cameras.Config{}).Write().New(cameras.FromAbove,
		camera.Config{Zoom: float32(shotHeight) / side})
	cam.SetViewport(shotWidth, shotHeight)
	cam.CenterOn(side/2, side/2, 0)
	g := p.ground
	for i := range g.parts {
		g.parts[i].seen, g.parts[i].drawn = i != 15, i == 5
	}
	g.marked = true
	// the plane's cells reach over the whole world, as a part's last cells do past it
	grey := float32(200) / 255
	var tris []float32
	for _, c := range [2][3][2]float32{
		{{0, 0}, {side, 0}, {0, side}},
		{{side, 0}, {side, side}, {0, side}},
	} {
		for _, v := range c {
			tris = append(tris, v[0], v[1], 0, grey)
		}
		for range 3 {
			tris = append(tris, 0, 0, 1, float32(render.TakesAll))
		}
	}
	p.renderer.shown[0] = covering(tris)
	t.Cleanup(p.renderer.shown[0].kept.Release)
	screen := render.NewImage(shotWidth, shotHeight)
	p.renderer.Publish()
	p.renderer.Swap()
	render.NewComposer(p.renderer, skyOver{sun: light.Distant{Dir: [3]float32{0, 0, 1},
		Strength: 1}}).DrawWorld(screen, cam)
	pix := make([]byte, 4*shotWidth*shotHeight)
	screen.ReadPixels(pix)
	for py := range shotHeight {
		for px := range shotWidth {
			x, y := cam.FromScreen(float32(px)+0.5, float32(py)+0.5)
			if x <= 0 || y <= 0 || x >= side || y >= side {
				continue
			}
			c := pix[4*(py*shotWidth+px):]
			part := int(y/1024)*4 + int(x/1024)
			// how far the place lies from its part's edge: within the band of its edge both the
			// plane and the ground from afar may stand
			edge := min(f32.Mod(x, 1024), 1024-f32.Mod(x, 1024), f32.Mod(y, 1024),
				1024-f32.Mod(y, 1024))
			switch {
			case part == 15 && edge > 8:
				if c[3] != 0 {
					t.Fatalf("(%v, %v), seen by no one, is drawn %v", x, y, c[:4])
				}
			case part == 15:
			case c[3] == 0:
				t.Fatalf("(%v, %v) of the part %d seen is not drawn", x, y, part)
			case edge < 24:
			case part == 5 && (c[0] != 200 || c[1] != 200 || c[2] != 200):
				t.Fatalf("(%v, %v), where the plane stands, is %v, want its grey", x, y, c[:3])
			case part != 5 && (c[0] != afar.R || c[1] != afar.G || c[2] != afar.B):
				t.Fatalf("(%v, %v), where the plane stands not, is %v, want the ground from "+
					"afar %v", x, y, c[:3], afar)
			}
		}
	}
}
