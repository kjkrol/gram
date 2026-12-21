package painter

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// a board of one kind of the flat colour c styled s, 32 cells a side of 32 world units, the
// ground rising as heights says, its albedo baked; its pixels and the sheet of the details
func bakedOne(t *testing.T, c color.RGBA, s Style, heights func(geom.Vec) float32) (*Painter,
	[]byte, []byte) {
	t.Helper()
	st := map[cell.Name]Style{}
	g := grid.DefaultGrids{}.Square(32, 32, 32)
	brd, brdW := newBoard(g)
	kind := styled(st, cell.Kind{Name: cell.Named("m1"), Allows: cell.Land, SpriteID: 1}, s)
	brdW.SetAll(kind)
	reliefFor(brd).SetHeights(heights)
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 16, render.Solid(c))
	atlas.Close()
	d := New(brd, fixed(reliefFor(brd)), true, st)
	d.kinds = kindsOf{kind}
	d.Surface(atlas)
	img := d.albedo.img
	pix := make([]byte, 4*img.Bounds().Dx()*img.Bounds().Dy())
	img.ReadPixels(pix)
	var sheet []byte
	if s, _ := d.Details(); s != nil {
		sheet = make([]byte, 4*s.Bounds().Dx()*s.Bounds().Dy())
		s.ReadPixels(sheet)
	}
	return d, pix, sheet
}

func solidRGB(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

// smoothNoise is the sheet's smooth noise at q as the grounds read it (sheet.wgsl's grainNoise,
// its blue): turned half a radian, its texels blended smoothly
func smoothNoise(sheet []byte, w int, q [2]float64) float64 {
	r := [2]float64{math.Cos(0.5)*q[0] - math.Sin(0.5)*q[1], math.Sin(0.5)*q[0] +
		math.Cos(0.5)*q[1]}
	nx, ny := NoiseAt()
	var at [2]float64
	for k := range r {
		t := r[k] - math.Floor(r[k]/NoisePx)*NoisePx
		i := math.Floor(t)
		f := t - i
		at[k] = float64([2]int{nx, ny}[k]) + i + f*f*(3-2*f)
	}
	// the sampler's blend of the four texels round at, a texel's middle at its half
	x0, y0 := int(math.Floor(at[0])), int(math.Floor(at[1]))
	fx, fy := at[0]-float64(x0), at[1]-float64(y0)
	b := func(x, y int) float64 { return float64(sheet[4*(y*w+x)+2]) / 255 }
	return (b(x0, y0)*(1-fx)+b(x0+1, y0)*fx)*(1-fy) + (b(x0, y0+1)*(1-fx)+b(x0+1, y0+1)*fx)*fy
}

// A middle tier of a reddish tile and a bluish one, mottling the ground wholly, turns its grey
// albedo red where the lattice lays the first tile's patch and blue where the second's, by the
// same noise, in between where they blend.
func TestPainter_MottlesTheAlbedoByItsMiddleTiersPatches(t *testing.T) {
	gputest.Need(t)
	grey := color.RGBA{128, 128, 128, 255}
	s := Style{Detail: Detail{Middle: Tier{Tiles: []Tile{{Image: solidRGB(color.RGBA{200, 120,
		80, 255})}, {Image: solidRGB(color.RGBA{80, 120, 200, 255})}}, Side: 64, Mottle: 1}}}
	flat := func(geom.Vec) float32 { return 0 }
	d, pix, sheet := bakedOne(t, grey, s, flat)
	sw := d.details.img.Bounds().Dx()
	px, top, w := d.albedo.px, d.albedo.top, d.albedo.img.Bounds().Dx()
	reds, blues, off := 0, 0, 0
	for y := range 32 * px {
		for x := range 32 * px {
			q := [2]float64{(float64(x) + 0.5) / float64(px) * 32 / 64,
				(float64(y) + 0.5) / float64(px) * 32 / 64}
			v := smoothNoise(sheet, sw, q)*2 - 0.5
			n := math.Floor(v)
			share := v - n
			if n < 0 {
				share = 0
			} else if n >= 1 {
				share = 1
			}
			want := 128 * (200.0/140*(1-share) + 80.0/140*share)
			got := float64(pix[4*((top+y)*w+x)])
			if math.Abs(got-want) > 6 {
				off++
			}
			switch {
			case got > 150:
				reds++
			case got < 106:
				blues++
			}
		}
	}
	n := 32 * px * 32 * px
	if off > n/50 || reds < n/8 || blues < n/8 {
		t.Errorf("of %d pixels %d red, %d blue, %d off the patches' colour by over 6, want "+
			"both patches and few off", n, reds, blues, off)
	}
	_, still, _ := bakedOne(t, grey, Style{Detail: Detail{Middle: Tier{Tiles: s.Detail.Middle.
		Tiles, Side: 64}}}, flat)
	for i := 0; i < len(still); i += 4 {
		if still[i+3] != 0 && still[i] != 128 {
			t.Fatalf("with no mottle a pixel is %v, want the kind's grey", still[i:i+4])
		}
	}
}

// A kind steep from 30 degrees on a ground growing steeper across the board keeps its colour where
// its slope lies under 30 degrees, takes the steep colour from 35 and lies between in between.
func TestPainter_ColoursASteepGroundBySteepness(t *testing.T) {
	gputest.Need(t)
	green := color.RGBA{60, 160, 60, 255}
	rock := color.RGBA{110, 110, 110, 255}
	const c = 0.0009 // a slope of 2c x: 60 degrees at the far edge
	ramp := func(p geom.Vec) float32 { return c * p.X * p.X }
	d, pix, _ := bakedOne(t, green, Style{Steep: rock, SteepFrom: 30}, ramp)
	px, top, w := d.albedo.px, d.albedo.top, d.albedo.img.Bounds().Dx()
	for col := range 32 {
		x0, x1 := float64(col*32), float64(col*32+32)
		deg := math.Atan((c*x1*x1-c*x0*x0)/32) * 180 / math.Pi
		got := pix[4*((top+16*px)*w+col*px+px/2)+1]
		switch {
		case deg < 29.5 && got != green.G:
			t.Errorf("a slope of %.1f degrees is %d green, want the kind's %d", deg, got, green.G)
		case deg > 35.5 && got != rock.G:
			t.Errorf("a slope of %.1f degrees is %d green, want the rock's %d", deg, got, rock.G)
		case deg >= 30.5 && deg <= 34.5 && (got >= green.G || got <= rock.G):
			t.Errorf("a slope of %.1f degrees is %d green, want it between", deg, got)
		}
	}
}

func TestPainterShaders_AreWrittenForMetal(t *testing.T) {
	for name, s := range map[string]*render.Shader{"ground": groundShader, "ways": waysShader,
		"tops": topsShader} {
		t.Run(name, func(t *testing.T) { gputest.Metal(t, s.Source()) })
	}
}
