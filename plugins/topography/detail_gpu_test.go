package topography_test

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/topography/internal/topotest"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// the ladder seeing a pixel a world unit at the standard scale, at the close scale's L1 and at
// its L0 (the cameras' scale held at 1, near)
var (
	standardLadder = lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.5, 0.2, 0.05, 0}}
	closeLadder    = lod.Ladder{Scales: [lod.Levels - 1]float32{2, 0.75, 0.5, 0.2, 0.05, 0}}
	finestLadder   = lod.Ladder{Scales: [lod.Levels - 1]float32{1, 0.75, 0.5, 0.2, 0.05, 0}}
)

// latticePicture is a square board of one dark grey kind styled so, 512 by 256 world units,
// drawn from above a pixel a world unit, every sector at the level ladder gives it
func latticePicture(t *testing.T, style painter.Style, ladder lod.Ladder) []byte {
	t.Helper()
	return latticePictures(t, 16, 8, style, ladder, 1,
		geom.NewAABBAt(geom.NewVec(0, 0), 512, 256))[0]
}

// latticePictures is a square board of cols by rows cells of one dark grey kind styled so,
// drawn from above zoom pixels a world unit through a camera over each of views in turn (its
// screen as many pixels as the view has units, from the view's top-left), every sector at the
// level ladder gives it
func latticePictures(t *testing.T, cols, rows uint32, style painter.Style, ladder lod.Ladder,
	zoom float32, views ...geom.AABB) [][]byte {
	return colouredPictures(t, cols, rows, style, ladder, zoom, color.RGBA{R: 60, G: 60, B: 60,
		A: 255}, views...)
}

// colouredPictures is latticePictures of a kind of the colour colour
func colouredPictures(t *testing.T, cols, rows uint32, style painter.Style, ladder lod.Ladder,
	zoom float32, colour color.RGBA, views ...geom.AABB) [][]byte {
	t.Helper()
	return litPictures(t, cols, rows, style, ladder, zoom, colour, nil, 1, views...)
}

// litPictures is colouredPictures under the sun sun, the relief's still sky where nil, drawn
// at res of its shown pixels, as a layer of a picture drawn in layers may be
func litPictures(t *testing.T, cols, rows uint32, style painter.Style, ladder lod.Ladder,
	zoom float32, colour color.RGBA, sun *light.Distant, res float32,
	views ...geom.AABB) [][]byte {
	t.Helper()
	width, height := 32*cols, 32*rows
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: width, Height: height},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 4, MaxSize: 4},
		Heights:  true,
		Sectors:  world.SectorsCfg{Buckets: 4},
		LOD:      ladder,
	})
	b := board.NewPlugin(grid.DefaultGrids{}.Square(cols, rows, 32), &cell.MultipleOccupancy{},
		w)
	b.Write().ShowGrid(false)
	b.Read(0).CellKinds().Define("ground", cell.Kind{Pace: 1, Allows: cell.Land})
	ground, _ := b.Read(0).CellKinds().Get("ground")
	b.Write().Board().SetAll(ground)
	p := topography.NewPlugin(w, b, nil, topography.Config{})
	p.Style("ground", style)
	a := b.NewAtlas(8)
	a.Add("ground", render.Solid(colour))
	a.Close()
	ctx := topotest.NewInstallCtx()
	for _, pl := range []interface {
		Install(plugin.Installer) error
	}{w, b, p} {
		if err := pl.Install(ctx); err != nil {
			t.Fatal(err)
		}
	}
	ecs := ctx.ECS()
	ecs.Setup(ctx.Systems()...)
	ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		b.RunPlan(rc, d)
		p.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	var pictures [][]byte
	for _, view := range views {
		cam := resolved{near{cameratest.NewFromSpace(width, height, 0, view)}, res}
		cam.ZoomIn(zoom, view.TopLeft.X, view.TopLeft.Y)
		w.Write().Observe(cam)
		w.Write().NewView(cam)
		ecs.Tick(time.Second / 60)
		ecs.Tick(time.Second / 60)
		vw, vh := int(view.BottomRight.X-view.TopLeft.X), int(view.BottomRight.Y-view.TopLeft.Y)
		screen := render.NewImage(vw, vh)
		sources := ctx.Sources()
		if sun != nil {
			sources = append(sources, framing{sun: *sun})
		}
		render.NewComposer(sources...).DrawWorld(screen, cam)
		pix := make([]byte, 4*vw*vh)
		screen.ReadPixels(pix)
		screen.Deallocate()
		pictures = append(pictures, pix)
	}
	return pictures
}

// TestALatticesKindKeepsItsColourUnderItsTierWholeAndFaded draws a board of one kind plain, then
// under stripes in a tile of 256 world units (seen whole, 256 pixels) and of 16 (under the
// pixels it fades out at): striped, the ground's mean is the plain one's; faded, it is the plain
// ground pixel for pixel.
func TestALatticesKindKeepsItsColourUnderItsTierWholeAndFaded(t *testing.T) {
	gputest.Need(t)
	tier := func(side float32) painter.Style {
		return painter.Style{Detail: painter.Detail{
			Middle: painter.Tier{Tiles: []painter.Tile{{Image: stripes()}}, Side: side},
		}}
	}
	plain := latticePicture(t, painter.Style{}, standardLadder)
	whole := latticePicture(t, tier(256), standardLadder)
	faded := latticePicture(t, tier(16), standardLadder)
	m0, low0, high0 := reds(plain)
	if high0-low0 > 2 {
		t.Fatalf("the plain ground runs from %d to %d, want it even", low0, high0)
	}
	m, low, high := reds(whole)
	if high-low < 40 {
		t.Errorf("under a tile seen whole the ground runs from %d to %d, want it striped", low,
			high)
	}
	if m < m0-3 || m > m0+3 {
		t.Errorf("under a tile seen whole the ground's mean is %.1f, want the kind's, %.1f", m,
			m0)
	}
	same(t, "under a tile faded out", faded, plain)
}

// TestALatticesKindKeepsItsColourUnderItsCloseTier draws a board of one kind at the close scale
// under an even middle tile, then under stripes laid over it at the close scale in a tile of
// 256 world units (whole), of 48 (half faded) and of 16 (gone): the ground's mean is the even
// one's throughout, its stripes weaker half faded, none where the tile is gone; at the standard
// scale the close tile is not laid at all.
func TestALatticesKindKeepsItsColourUnderItsCloseTier(t *testing.T) {
	gputest.Need(t)
	even := painter.Tier{Tiles: []painter.Tile{{Image: solid(128)}}, Side: 256}
	closer := func(side float32) painter.Style {
		return painter.Style{Detail: painter.Detail{
			Middle: even,
			Close:  painter.Tier{Tiles: []painter.Tile{{Image: stripes()}}, Side: side},
		}}
	}
	plain := latticePicture(t, painter.Style{Detail: painter.Detail{Middle: even}}, closeLadder)
	m0, low0, high0 := reds(plain)
	if high0-low0 > 2 {
		t.Fatalf("the ground under an even tile runs from %d to %d, want it even", low0, high0)
	}
	m, low, high := reds(latticePicture(t, closer(256), closeLadder))
	if high-low < 40 || m < m0-3 || m > m0+3 {
		t.Errorf("under a close tile seen whole the ground runs from %d to %d, its mean %.1f, "+
			"want it striped round the even ground's %.1f", low, high, m, m0)
	}
	mh, lowh, highh := reds(latticePicture(t, closer(48), closeLadder))
	if highh-lowh < 10 || highh-lowh > (high-low)*3/4 || mh < m0-3 || mh > m0+3 {
		t.Errorf("under a close tile half faded the ground runs from %d to %d, its mean %.1f, "+
			"want it striped more weakly than %d to %d round %.1f", lowh, highh, mh, low,
			high, m0)
	}
	same(t, "under a close tile gone", latticePicture(t, closer(16), closeLadder), plain)
	same(t, "at the standard scale under a close tile",
		latticePicture(t, closer(256), standardLadder),
		latticePicture(t, painter.Style{Detail: painter.Detail{Middle: even}}, standardLadder))
}

// reds is the mean, the least and the most of the reds of the picture's middle rows, clear of
// the world's edge
func reds(pix []byte) (mean float64, low, high int) {
	low, n := 255, 0
	for y := 32; y < 224; y++ {
		for x := 32; x < 480; x++ {
			v := int(pix[4*(y*512+x)])
			mean += float64(v)
			low, high = min(low, v), max(high, v)
			n++
		}
	}
	return mean / float64(n), low, high
}

// same fails t where the pictures differ by more than a step in any byte
func same(t *testing.T, what string, got, want []byte) {
	t.Helper()
	for i := range want {
		if d := int(got[i]) - int(want[i]); d < -1 || d > 1 {
			t.Fatalf("%s the byte %d is %d, want %d", what, i, got[i], want[i])
		}
	}
}

// solid is a tile of one grey
func solid(v uint8) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = v, v, v, 255
	}
	return img
}

// TestALatticesTilesLieWithoutRepeatingAndKeepTheKindsColour draws a wide board of one kind
// under a tile of white noise 128 world units a side, seen whole, a pixel a texel: the ground's
// mean is the even ground's, and a pixel is as unlike the one a tile's side or two or three
// away as any other. Laid as a lattice the noise would match itself there wholly (1); a pattern
// gives way to another about every tile, so the rows a side apart share theirs over a few of
// the ground's patches at most: 0.25 leaves the noise's own wavering in hand.
func TestALatticesTilesLieWithoutRepeatingAndKeepTheKindsColour(t *testing.T) {
	gputest.Need(t)
	const width, height = 2048, 1024
	view := geom.NewAABBAt(geom.NewVec(0, 0), width, height)
	noise := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < len(noise.Pix); i += 4 {
		v := uint8(r.IntN(256))
		noise.Pix[i], noise.Pix[i+1], noise.Pix[i+2], noise.Pix[i+3] = v, v, v, 255
	}
	tier := painter.Tier{Tiles: []painter.Tile{{Image: noise}}, Side: 128}
	pix := latticePictures(t, 64, 32, painter.Style{Detail: painter.Detail{Middle: tier}},
		standardLadder, 1, view)[0]
	plain := latticePictures(t, 64, 32, painter.Style{}, standardLadder, 1, view)[0]
	mean := func(p []byte) float64 {
		sum := 0.0
		for i := 0; i < len(p); i += 4 {
			sum += float64(p[i])
		}
		return sum / float64(len(p)/4)
	}
	if m, m0 := mean(pix), mean(plain); math.Abs(m-m0) > 3 {
		t.Errorf("the ground's mean is %.1f, want the even ground's %.1f", m, m0)
	}
	red := func(x, y int) float64 { return float64(pix[4*(y*width+x)]) }
	for _, lag := range []int{128, 256, 384} {
		var sa, sb, saa, sbb, sab, n float64
		for y := 16; y < height-16; y += 2 {
			for x := 16; x < width-16-lag; x += 2 {
				a, b := red(x, y), red(x+lag, y)
				sa, sb, saa, sbb, sab, n = sa+a, sb+b, saa+a*a, sbb+b*b, sab+a*b, n+1
			}
		}
		cov := sab/n - sa/n*sb/n
		corr := cov / math.Sqrt((saa/n-sa*sa/n/n)*(sbb/n-sb*sb/n/n))
		if v := saa/n - sa*sa/n/n; v < 10 {
			t.Fatalf("the ground's reds vary by %.1f, want it grained", v)
		}
		if corr > 0.25 {
			t.Errorf("a pixel and the one %d world units on correlate %.2f, want under 0.25: "+
				"the tile repeats", lag, corr)
		}
	}
}

// TestALatticesGrainIsTheSameAtEveryLevelAndThroughEveryCamera draws a board under one tier at
// the standard scale's two levels, and through two cameras seeing it 256 and 128 world units
// apart: a point of the ground comes out alike each time.
func TestALatticesGrainIsTheSameAtEveryLevelAndThroughEveryCamera(t *testing.T) {
	gputest.Need(t)
	style := painter.Style{Detail: painter.Detail{Middle: painter.Tier{
		Tiles: []painter.Tile{{Image: stripes()}, {Image: solid(128)}},
		Side:  96,
	}}}
	coarser := lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 2, 0.5, 0.05, 0}}
	at2 := latticePicture(t, style, standardLadder)
	if _, low, high := reds(at2); high-low < 40 {
		t.Fatalf("the ground runs from %d to %d, want it striped", low, high)
	}
	same(t, "at L3 against L2", latticePicture(t, style, coarser), at2)
	const width, height = 512, 256
	both := latticePictures(t, 32, 16, style, standardLadder, 1,
		geom.NewAABBAt(geom.NewVec(0, 0), width, height),
		geom.NewAABBAt(geom.NewVec(256, 128), width, height))
	for y := 128; y < height; y++ {
		for x := 256; x < width; x++ {
			a, b := both[0][4*(y*width+x)], both[1][4*((y-128)*width+x-256)]
			if d := int(a) - int(b); d < -1 || d > 1 {
				t.Fatalf("the point %d, %d is %d through one camera and %d through the other",
					x, y, a, b)
			}
		}
	}
}

// TestALatticesGrainHasNoPeriodAtTheNoiseTilesSide draws a long board under a tile of blocks of
// noise 18 world units a side, four pixels a unit, through three cameras, the second as far on
// as the noise tile spans at the fine noise's scale and the third as far as at the coarse one's:
// the ground there is as unlike the first as any other, the noise tile laid turned so it repeats
// along no axis of the world.
func TestALatticesGrainHasNoPeriodAtTheNoiseTilesSide(t *testing.T) {
	gputest.Need(t)
	const side, zoom, width, height = 18, 4, 512, 128
	// in blocks of 16 texels, so the copies read at 72 pixels a tile keep its contrast
	noise := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	r := rand.New(rand.NewPCG(3, 4))
	var blocks [32][32]uint8
	for y := range blocks {
		for x := range blocks[y] {
			blocks[y][x] = uint8(r.IntN(256))
		}
	}
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := blocks[y/16][x/16]
			noise.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	tier := painter.Tier{Tiles: []painter.Tile{{Image: noise}}, Side: side}
	fine, coarse := float32(64*side), float32(64*8*side)
	pics := latticePictures(t, 292, 4, painter.Style{Detail: painter.Detail{Middle: tier}},
		standardLadder, zoom,
		geom.NewAABBAt(geom.NewVec(0, 0), width, height),
		geom.NewAABBAt(geom.NewVec(fine, 0), width, height),
		geom.NewAABBAt(geom.NewVec(coarse, 0), width, height))
	for k, far := range []float32{fine, coarse} {
		var sa, sb, saa, sbb, sab, n float64
		for y := 8; y < height-8; y++ {
			for x := 8; x < width-8; x++ {
				a, b := float64(pics[0][4*(y*width+x)]), float64(pics[k+1][4*(y*width+x)])
				sa, sb, saa, sbb, sab, n = sa+a, sb+b, saa+a*a, sbb+b*b, sab+a*b, n+1
			}
		}
		if v := saa/n - sa*sa/n/n; v < 10 {
			t.Fatalf("the ground's reds vary by %.1f, want it grained", v)
		}
		cov := sab/n - sa/n*sb/n
		corr := cov / math.Sqrt((saa/n-sa*sa/n/n)*(sbb/n-sb*sb/n/n))
		if corr > 0.25 {
			t.Errorf("the ground %v world units on correlates %.2f with its start, want under "+
				"0.25: the noise tile repeats", far, corr)
		}
	}
}

// TestALatticesPatternsChangeAboutOnceATileWhateverTheCell draws a board of cells 32 world units
// across under a tile of 8 by 8 blocks, 128 units a side, four cells: a pixel and the one half a
// block on share their block half the time where they share their pattern, correlating 0.5 where
// they nearly always do. Laid by the cell, some ten patterns crossed a tile and it fell to 0.29.
func TestALatticesPatternsChangeAboutOnceATileWhateverTheCell(t *testing.T) {
	gputest.Need(t)
	const width, height, lag = 1024, 512, 8
	blocks := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	r := rand.New(rand.NewPCG(5, 6))
	var v [8][8]uint8
	for y := range v {
		for x := range v[y] {
			v[y][x] = uint8(r.IntN(256))
		}
	}
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			c := v[y/64][x/64]
			blocks.SetRGBA(x, y, color.RGBA{R: c, G: c, B: c, A: 255})
		}
	}
	tier := painter.Tier{Tiles: []painter.Tile{{Image: blocks}}, Side: 128}
	pix := latticePictures(t, 32, 16, painter.Style{Detail: painter.Detail{Middle: tier}},
		standardLadder, 1, geom.NewAABBAt(geom.NewVec(0, 0), width, height))[0]
	var sa, sb, saa, sbb, sab, n float64
	for y := 16; y < height-16; y++ {
		for x := 16; x < width-16-lag; x++ {
			a, b := float64(pix[4*(y*width+x)]), float64(pix[4*(y*width+x+lag)])
			sa, sb, saa, sbb, sab, n = sa+a, sb+b, saa+a*a, sbb+b*b, sab+a*b, n+1
		}
	}
	corr := (sab/n - sa/n*sb/n) / math.Sqrt((saa/n-sa*sa/n/n)*(sbb/n-sb*sb/n/n))
	if corr < 0.42 {
		t.Errorf("a pixel and the one %d units on correlate %.2f, want 0.42 at least: the "+
			"patterns change within the tile", lag, corr)
	}
}

// TestALatticesGreyStaysGreyUnderAKindOfAnotherHue draws a tile of grey stones among green grass
// over a grey kind and over a reddish one: the stones come out grey either way, and the ground's
// mean is the kind's colour.
func TestALatticesGreyStaysGreyUnderAKindOfAnotherHue(t *testing.T) {
	gputest.Need(t)
	tile := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			c := color.RGBA{R: 70, G: 150, B: 40, A: 255}
			if (x/64+y/64)%2 == 0 {
				c = color.RGBA{R: 150, G: 150, B: 150, A: 255}
			}
			tile.SetRGBA(x, y, c)
		}
	}
	style := painter.Style{Detail: painter.Detail{
		Middle: painter.Tier{Tiles: []painter.Tile{{Image: tile}}, Side: 256},
	}}
	kinds := []color.RGBA{{R: 90, G: 90, B: 90, A: 255}, {R: 130, G: 80, B: 60, A: 255}}
	for _, kind := range kinds {
		pix := colouredPictures(t, 16, 8, style, standardLadder, 1, kind,
			geom.NewAABBAt(geom.NewVec(0, 0), 512, 256))[0]
		// a stone's middle, wherever the pattern laid it: the greyest pixel of a row
		greyest := 255
		for x := 32; x < 480; x++ {
			o := 4 * (128*512 + x)
			r, g, b := int(pix[o]), int(pix[o+1]), int(pix[o+2])
			greyest = min(greyest, max(r, g, b)-min(r, g, b))
		}
		if greyest > 3 {
			t.Errorf("over %v no pixel of a row is grey, the nearest %d apart: a stone took a "+
				"tint", kind, greyest)
		}
		var sum [3]float64
		for i := 0; i < len(pix); i += 4 {
			for c := range sum {
				sum[c] += float64(pix[i+c])
			}
		}
		n := float64(len(pix) / 4)
		for c, want := range [3]uint8{kind.R, kind.G, kind.B} {
			if mean := sum[c] / n; math.Abs(mean-float64(want)) > 4 {
				t.Errorf("over %v the ground's channel %d has a mean of %.1f, want %d", kind,
					c, mean, want)
			}
		}
	}
}

// TestALatticesGreyTileTakesTheKindsHue draws a tile of greys over a reddish kind: every pixel
// comes out of the kind's hue, red over green over blue, its mean the kind's colour.
func TestALatticesGreyTileTakesTheKindsHue(t *testing.T) {
	gputest.Need(t)
	kind := color.RGBA{R: 130, G: 80, B: 60, A: 255}
	pix := colouredPictures(t, 16, 8, painter.Style{Detail: painter.Detail{
		Middle: painter.Tier{Tiles: []painter.Tile{{Image: stripes()}}, Side: 256},
	}}, standardLadder, 1, kind, geom.NewAABBAt(geom.NewVec(0, 0), 512, 256))[0]
	var sum [3]float64
	for i := 0; i < len(pix); i += 4 {
		r, g, b := pix[i], pix[i+1], pix[i+2]
		if r < g || g < b {
			t.Fatalf("a pixel is %v, want the kind's hue, red over green over blue",
				pix[i:i+3])
		}
		sum[0], sum[1], sum[2] = sum[0]+float64(r), sum[1]+float64(g), sum[2]+float64(b)
	}
	n := float64(len(pix) / 4)
	for c, want := range [3]uint8{kind.R, kind.G, kind.B} {
		if mean := sum[c] / n; math.Abs(mean-float64(want)) > 4 {
			t.Errorf("the ground's channel %d has a mean of %.1f, want %d", c, mean, want)
		}
	}
}

// TestALatticesCloseTileStandsInReliefAtL0 lights a close tile of grey waves from the east, low,
// seen at L0 eight pixels a world unit: in relief each pixel takes the light of the slope its
// height (Relief times its brightness over the mean's) rises at, as the waves drawn flat tell
// it; with no relief, or at L1, the waves lie flat, the picture L1 drew before relief was.
func TestALatticesCloseTileStandsInReliefAtL0(t *testing.T) {
	gputest.Need(t)
	waves := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := uint8(128 + 100*math.Sin(2*math.Pi*8*float64(x)/painter.DetailPx))
			waves.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	const relief, zoom, side = 2, 8, 256
	styled := func(tile image.Image, relief float32) painter.Style {
		return painter.Style{Detail: painter.Detail{
			Middle: painter.Tier{Tiles: []painter.Tile{{Image: solid(128)}}, Side: 64},
			Close: painter.Tier{Tiles: []painter.Tile{{Image: tile}}, Side: 128,
				Relief: relief},
		}}
	}
	sun := &light.Distant{Dir: [3]float32{0.8, 0, 0.6}, Strength: 1, Ambient: 0.2}
	grey := color.RGBA{R: 128, G: 128, B: 128, A: 255}
	view := geom.NewAABBAt(geom.NewVec(64, 64), side, side)
	draw := func(style painter.Style, ladder lod.Ladder) []byte {
		return litPictures(t, 16, 8, style, ladder, zoom, grey, sun, 1, view)[0]
	}
	plain := draw(styled(solid(128), 0), finestLadder)
	flat := draw(styled(waves, 0), finestLadder)
	raised := draw(styled(waves, relief), finestLadder)
	same(t, "with no relief at L0 than at L1", flat, draw(styled(waves, 0), closeLadder))
	same(t, "in relief at L1 than with none", draw(styled(waves, relief), closeLadder),
		draw(styled(waves, 0), closeLadder))
	at := func(pix []byte, x, y int) float64 { return float64(pix[4*(y*side+x)]) }
	brightness := func(x, y int) float64 { return at(flat, x, y) / at(plain, x, y) }
	// the light each pixel would take at the slope the flat waves give it, against what it took
	var lean, rise, cross, spread, taken float64
	for y := 4; y < side-4; y++ {
		for x := 4; x < side-4; x++ {
			hx := relief * zoom * (brightness(x+1, y) - brightness(x-1, y)) / 2
			hy := relief * zoom * (brightness(x, y+1) - brightness(x, y-1)) / 2
			lit := (-0.8*hx + 0.6) / math.Sqrt(1+hx*hx+hy*hy)
			want := at(flat, x, y)*(0.2+max(lit, 0))/0.8 - at(flat, x, y)
			got := at(raised, x, y) - at(flat, x, y)
			lean += want * want
			rise += got * got
			cross += got * want
			spread += math.Abs(want)
			taken++
		}
	}
	if spread/taken < 5 {
		t.Fatalf("the waves' slopes would change the light by %.1f on the mean, want a test "+
			"that tells", spread/taken)
	}
	size, likeness := cross/lean, cross/math.Sqrt(lean*rise)
	if likeness < 0.9 || size < 0.8 || size > 1.25 {
		t.Errorf("in relief the light changed %.2f times as the slopes say, alike %.2f, want "+
			"about once, alike over 0.9", size, likeness)
	}
}

// TestALatticesMiddleTierUnderTheCloseOneIsHeldOnlyWhereMagnified draws a middle tile of checks a
// quarter of the close tile's side under an even close tile: where a texel of it spans a dozen
// pixels the checks are gone, finer than the close tile, at L0 and L1 and at L2, where the close
// tier is not drawn, as where the frame budget drops it; where it spans two, they are drawn.
func TestALatticesMiddleTierUnderTheCloseOneIsHeldOnlyWhereMagnified(t *testing.T) {
	gputest.Need(t)
	checks := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := uint8(60)
			if (x/8+y/8)%2 == 0 {
				v = 200
			}
			checks.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	style := painter.Style{Detail: painter.Detail{
		Middle: painter.Tier{Tiles: []painter.Tile{{Image: checks}}, Side: 256},
		Close:  painter.Tier{Tiles: []painter.Tile{{Image: solid(128)}}, Side: 16},
	}}
	// a texel of the middle tile is half a world unit
	spread := func(ladder lod.Ladder, zoom float32) float64 {
		pix := latticePictures(t, 16, 8, style, ladder, zoom,
			geom.NewAABBAt(geom.NewVec(64, 64), 256, 256))[0]
		var sum, squares float64
		for i := 0; i < len(pix); i += 4 {
			v := float64(pix[i])
			sum += v
			squares += v * v
		}
		n := float64(len(pix) / 4)
		return math.Sqrt(squares/n - sum*sum/n/n)
	}
	for _, at := range []struct {
		name   string
		ladder lod.Ladder
	}{{"L0", finestLadder}, {"L1", closeLadder}, {"L2", standardLadder}} {
		if s := spread(at.ladder, 24); s > 2 {
			t.Errorf("at %s, a texel twelve pixels wide, the middle tier's checks spread the "+
				"reds by %.1f, want them gone", at.name, s)
		}
		if s := spread(at.ladder, 4); s < 20 {
			t.Errorf("at %s, a texel two pixels wide, the middle tier's checks spread the reds "+
				"by %.1f, want them drawn", at.name, s)
		}
	}
}

// a camera saying it is drawn at res of its shown pixels (camera.Resolved), as a layer of a
// picture drawn in layers is, its viewport the pixels drawn
type resolved struct {
	near
	res float32
}

func (r resolved) Resolution() float32   { return r.res }
func (r resolved) SetResolution(float32) {}

// TestALatticesGrainGoesByShownPixelsWhateverThePicturesResolution draws a middle tile of checks
// under an even close tile, a texel of it a dozen shown pixels: at the picture's resolution and at
// half of it, as a coarse layer of a picture drawn in layers is, the checks are held away alike;
// and a close tile of waves a thousand shown pixels across stands in relief at half the
// resolution as at the whole, so no layer's edge shows where the grain changes.
func TestALatticesGrainGoesByShownPixelsWhateverThePicturesResolution(t *testing.T) {
	gputest.Need(t)
	checks := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := uint8(60)
			if (x/8+y/8)%2 == 0 {
				v = 200
			}
			checks.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	style := painter.Style{Detail: painter.Detail{
		Middle: painter.Tier{Tiles: []painter.Tile{{Image: checks}}, Side: 256},
		Close:  painter.Tier{Tiles: []painter.Tile{{Image: solid(128)}}, Side: 16},
	}}
	grey := color.RGBA{R: 60, G: 60, B: 60, A: 255}
	view := geom.NewAABBAt(geom.NewVec(64, 64), 256, 256)
	// a texel of the middle tile is half a world unit: 12 shown pixels at 24 a unit, drawn at 24
	// pixels a unit whole or at 12 a unit at half the resolution
	for _, at := range []struct{ zoom, res float32 }{{24, 1}, {12, 0.5}} {
		pix := litPictures(t, 16, 8, style, closeLadder, at.zoom, grey, nil, at.res, view)[0]
		var sum, squares float64
		for i := 0; i < len(pix); i += 4 {
			v := float64(pix[i])
			sum += v
			squares += v * v
		}
		n := float64(len(pix) / 4)
		if s := math.Sqrt(squares/n - sum*sum/n/n); s > 2 {
			t.Errorf("at %v of the shown pixels the middle tier's checks spread the reds by %.1f, "+
				"want them held away as at the whole", at.res, s)
		}
	}
	waves := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := uint8(128 + 100*math.Sin(2*math.Pi*8*float64(x)/painter.DetailPx))
			waves.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	raised := func(relief float32) painter.Style {
		return painter.Style{Detail: painter.Detail{
			Middle: painter.Tier{Tiles: []painter.Tile{{Image: solid(128)}}, Side: 64},
			Close: painter.Tier{Tiles: []painter.Tile{{Image: waves}}, Side: 128,
				Relief: relief},
		}}
	}
	sun := &light.Distant{Dir: [3]float32{0.8, 0, 0.6}, Strength: 1, Ambient: 0.2}
	// the close tile spans 512 drawn pixels, under the relief's fade, but 1024 shown ones
	flat := litPictures(t, 16, 8, raised(0), finestLadder, 4, grey, sun, 0.5, view)[0]
	stood := litPictures(t, 16, 8, raised(2), finestLadder, 4, grey, sun, 0.5, view)[0]
	var apart float64
	for i := 0; i < len(flat); i += 4 {
		apart += math.Abs(float64(stood[i]) - float64(flat[i]))
	}
	if apart /= float64(len(flat) / 4); apart < 2 {
		t.Errorf("at half the resolution the relief moves the ground's reds by %.1f on the mean, "+
			"want it standing as it does at the whole", apart)
	}
}
