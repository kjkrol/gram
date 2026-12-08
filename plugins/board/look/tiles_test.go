package look_test

import (
	"embed"
	"github.com/kjkrol/aabbworld/geom"
	"image/color"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/internal/draw"
	"github.com/kjkrol/gram/plugins/board/look"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// marked is a board some of whose cells are under the effect mark
type marked struct {
	*board.BoardRead
	mark  tag.Tag[effect.States]
	cells map[cell.ID]bool
}

func (m marked) States(c cell.ID) tag.Tags[effect.States] {
	if m.cells[c] {
		return tag.Tags[effect.States](0).With(m.mark)
	}
	return 0
}

// dressed is a flat map laid as l says, dressed by d
type dressed struct {
	l look.Look
	d look.Dressing
}

func (m dressed) Look() look.Look                               { return m.l }
func (dressed) Heights() ground.Heights                         { return nil }
func (m dressed) Dressing() look.Dressing                       { return m.d }
func (dressed) Top(cell.ID) (corners [4]float32, level float32) { return corners, 0 }

// weather is a source holding the frame's time and wind still
type weather struct{ wind [2]float32 }

func (weather) Clock() (time.Duration, bool) { return 1300 * time.Millisecond, true }

func (w weather) Compose(
	f *render.Frame,
	_ camera.Camera,
) {
	f.Uniform("Wind", w.wind[0], w.wind[1])
}

var (
	green = color.RGBA{R: 60, G: 160, B: 60, A: 255}
	snow  = color.RGBA{R: 240, G: 240, B: 250, A: 200}
	brown = color.RGBA{R: 150, G: 110, B: 70, A: 255}
)

// over is c with the cover snow laid over it
func over(c color.RGBA) color.RGBA {
	a := float32(snow.A) / 255
	mix := func(s, d uint8) uint8 { return uint8(float32(s)*a + float32(d)*(1-a) + 0.5) }
	return color.RGBA{mix(snow.R, c.R), mix(snow.G, c.G), mix(snow.B, c.B), 255}
}

func TestTiles_LayTheCoversAndTheWaysOverTheTiles(t *testing.T) {
	gputest.Need(t)
	grass := cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land}
	road := cell.Kind{SpriteID: 3, Pace: 1, Allows: cell.Land}
	const mark tag.Tag[effect.States] = 3
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	brd, brdW := board.NewBoard(g)
	brdW.SetAll(grass)
	m := marked{BoardRead: brd, mark: mark, cells: map[cell.ID]bool{}}
	for _, at := range [][2]uint32{{2, 2}, {3, 2}, {2, 3}, {3, 3}, {4, 3}, {4, 4}, {5, 5}, {0, 7}} {
		m.cells[g.At(at[0], at[1])] = true
	}
	for i := range uint32(8) {
		brdW.SetWay(g.At(i, i), cell.Way{Kind: road, Width: 9, Links: 0xff})
		brdW.SetWay(g.At(6, i), cell.Way{Kind: road, Width: 6, Links: 0x03, Fade: 0.4})
	}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(green))
	atlas.Add(render.SpriteID(2), 32, render.Solid(snow))
	atlas.Add(render.SpriteID(3), 32, render.Solid(brown))
	atlas.Close()
	d := draw.NewBands(m)
	d.Cover(mark, 2)
	space := world.SpaceCfg{Width: 256, Height: 256}
	r := look.NewRenderer(brd, atlas, dressed{look.Flat, d}, space)
	cam := cameratest.NewFromSpace(space.Width, space.Height, 0)
	cam.SetViewport(256, 256)
	at := shot(cam, 256, 256, r)
	for _, c := range []struct {
		x, y float32
		want color.RGBA
		what string
	}{
		{3*32 + 16, 2*32 + 16, over(green), "a covered cell's middle"},
		{1*32 + 16, 5*32 + 16, green, "a bare cell's middle, away from the covers"},
		{3*32 + 30, 2*32 + 2, green, "the covered block's outer corner, the line cutting it"},
		{3 * 32, 2*32 + 16, over(green), "between two covered cells, unbroken"},
		{4*32 + 16, 4*32 + 16, brown, "the way across a covered cell, over its cover"},
		{1*32 + 16, 1*32 + 16, brown, "the way across a bare cell"},
	} {
		if got := at(c.x, c.y); !near(got, c.want, 3) {
			t.Errorf("%s is %v, want %v", c.what, got, c.want)
		}
	}
	// the way fading out, as far as it shows
	if got := at(6*32+16, 1*32+16); near(got, brown, 6) || near(got, green, 6) {
		t.Errorf("a way faded by 0.4 is %v, want it between the way's %v and the grass's %v", got,
			brown, green)
	}
}

// a hex's box reaches over its neighbours': each cell's tile and the cover on it lie over the
// cells laid before it, row by row, and under those after it
func TestTiles_LayAHexBoardsTilesInTheOrderOfItsCells(t *testing.T) {
	gputest.Need(t)
	const mark tag.Tag[effect.States] = 3
	g := grid.DefaultGrids{}.Hex(8, 8, 16)
	brd, brdW := board.NewBoard(g)
	colours := []color.RGBA{green, {R: 40, G: 80, B: 200, A: 255}, {R: 200, G: 180, B: 90, A: 255}}
	kinds := make([]cell.Kind, len(colours))
	atlas := render.NewAtlas()
	for i, c := range colours {
		kinds[i] = cell.Kind{SpriteID: render.SpriteID(i + 1), Pace: 1, Allows: cell.Land}
		atlas.Add(kinds[i].SpriteID, 28, render.Solid(c))
	}
	atlas.Add(render.SpriteID(4), 28, render.Solid(snow))
	atlas.Close()
	m := marked{BoardRead: brd, mark: mark, cells: map[cell.ID]bool{}}
	for r := range uint32(8) {
		for q := range uint32(8) {
			brdW.Set(g.At(q, r), kinds[(q+2*r)%3])
			if (q+r)%4 == 1 {
				m.cells[g.At(q, r)] = true
			}
		}
	}
	d := draw.NewBands(m)
	d.Cover(mark, 4)
	space := world.SpaceCfg{Width: 400, Height: 300}
	r := look.NewRenderer(brd, atlas, dressed{look.Flat, d}, space)
	cam := cameratest.NewFromSpace(space.Width, space.Height, 0)
	cam.SetViewport(320, 240)
	at := shot(cam, 320, 240, r)
	w, h := brd.CellBounds()
	checked := 0
	for sy := float32(1); sy < 240; sy += 3 {
	pixels:
		for sx := float32(1); sx < 320; sx += 3 {
			x, y := cam.FromScreen(sx+0.5, sy+0.5)
			// the last cell, row by row, whose box holds the point, away from every box's edge
			top := -1
			for i := range brd.CellCount() {
				mid := brd.CellCenter(brd.Grid.(grid.Lattice).At(uint32(i%8), uint32(i/8)))
				dx, dy := float32(x)-mid.X, float32(y)-mid.Y
				ex, ey := w/2-max(dx, -dx), h/2-max(dy, -dy)
				if ex > -1 && ey > -1 && (ex < 1 || ey < 1) {
					continue pixels
				}
				if ex > 0 && ey > 0 {
					top = i
				}
			}
			if top < 0 {
				continue
			}
			c := brd.Grid.(grid.Lattice).At(uint32(top%8), uint32(top/8))
			want := colours[(top%8+2*(top/8))%3]
			if m.cells[c] {
				want = over(want)
			}
			if got := at(sx, sy); !near(got, want, 3) {
				t.Fatalf("the pixel (%v, %v) is %v, want %v of the cell %d laid last over it",
					sx, sy, got, want, top)
			}
			checked++
		}
	}
	if checked < 1000 {
		t.Errorf("only %d pixels checked, want the board in view", checked)
	}
}

// what sways leans with the wind, its tile and the cover on it: over the cells laid before it,
// under those after it
func TestTiles_LeanWhatSwaysWithTheWind(t *testing.T) {
	gputest.Need(t)
	grass := cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land}
	// tall, so the steady wind's lean is one to test
	reeds := cell.Kind{SpriteID: 2, Pace: 1, Allows: cell.Land, Sway: 1, Height: 40}
	yellow := color.RGBA{R: 200, G: 190, B: 80, A: 255}
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	brd, brdW := board.NewBoard(g)
	brdW.SetAll(grass)
	brdW.Set(g.At(5, 3), reeds)
	brdW.Set(g.At(6, 5), reeds)
	const mark tag.Tag[effect.States] = 3
	m := marked{BoardRead: brd, mark: mark, cells: map[cell.ID]bool{g.At(6, 5): true}}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(green))
	atlas.Add(render.SpriteID(2), 32, render.Solid(yellow))
	atlas.Add(render.SpriteID(4), 32, render.Solid(snow))
	atlas.Close()
	d := draw.NewBands(m)
	d.Cover(mark, 4)
	wind := [2]float32{-50, -20} // to the north-west, over the cells before
	space := world.SpaceCfg{Width: 256, Height: 256}
	r := look.NewRenderer(brd, atlas, dressed{look.Swaying, d}, space)
	cam := cameratest.NewFromSpace(space.Width, space.Height, 0)
	cam.SetViewport(256, 256)
	at := shot(cam, 256, 256, weather{wind}, r)
	for _, c := range []struct {
		x, y    uint32
		covered bool
	}{{5, 3, false}, {6, 5, true}} {
		mx, my := float32(c.x)*32+16, float32(c.y)*32+16
		lx, ly := air.Weather{Wind: wind}.Sway(1.3, mx, my, 1)
		lx, ly = lx*40, ly*40
		if lx > -4 {
			t.Fatalf("the reeds at %d, %d lean %v, %v; want a lean to test", c.x, c.y, lx, ly)
		}
		// past the cell's west edge, inside the leant tile: the reeds, and the cover fading in
		// over them where it lies
		got := at(mx-16+lx/2, my)
		if covered := got.B > yellow.B+20; !near(got, yellow, 3) && !covered ||
			covered != c.covered || got.R < yellow.R-3 {
			t.Errorf("past the reeds' west edge at %d, %d the screen is %v, want them leant over "+
				"it, %v, covered %v", c.x, c.y, got, yellow, c.covered)
		}
		// inside the cell's box by its east edge, left behind
		if got := at(mx+16+lx/2, my); got.R >= yellow.R-3 {
			t.Errorf("by the reeds' east edge at %d, %d the screen is %v, want them leant away",
				c.x, c.y, got)
		}
	}
}

// under a camera turned and tilted every pixel is the cell under it
func TestTiles_LayTheBoardUnderATurnedAndTiltedCamera(t *testing.T) {
	gputest.Need(t)
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	brd, brdW := board.NewBoard(g)
	kinds := []cell.Kind{{SpriteID: 1, Pace: 1, Allows: cell.Land},
		{SpriteID: 2, Pace: 1, Allows: cell.Water}}
	colours := []color.RGBA{{R: 60, G: 160, B: 60, A: 255}, {R: 40, G: 80, B: 200, A: 255}}
	for y := range uint32(8) {
		for x := range uint32(8) {
			brdW.Set(g.At(x, y), kinds[(x+y)%2])
		}
	}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(colours[0]))
	atlas.Add(render.SpriteID(2), 32, render.Solid(colours[1]))
	atlas.Close()
	space := world.SpaceCfg{Width: 256, Height: 256}
	r := look.NewRenderer(brd, atlas, brd.Map(), space)
	cam := cameratest.NewFromAbove(space.Width, space.Height)
	cameratest.Turn(cam, 0.785)
	cameratest.Tilt(cam, -0.6)
	const w, h = 320, 240
	cam.SetViewport(w, h)
	cam.CenterOn(128, 128, 0)
	screen := render.NewImage(w, h)
	render.NewComposer(r).DrawWorld(screen, cam)
	pix := make([]byte, 4*w*h)
	screen.ReadPixels(pix)
	if !look.Tiled(r) {
		t.Fatal("the board's tiles were not laid on the GPU")
	}
	checked := 0
	for sy := 4; sy < h; sy += 8 {
		for sx := 4; sx < w; sx += 8 {
			x, y := cam.Unproject(float32(sx)+0.5, float32(sy)+0.5, 0)
			cx, cy := int(x)/32, int(y)/32
			fx, fy := x-float32(cx*32), y-float32(cy*32)
			if x < 0 || y < 0 || cx > 7 || cy > 7 || fx < 3 || fy < 3 || fx > 29 || fy > 29 {
				continue // off the board or near a cell's edge
			}
			want := colours[(cx+cy)%2]
			i := 4 * (sy*w + sx)
			if got := (color.RGBA{pix[i], pix[i+1], pix[i+2], pix[i+3]}); got != want {
				t.Fatalf("the pixel (%d, %d) over the cell (%d, %d) is %v, want %v", sx, sy, cx,
					cy, got, want)
			}
			checked++
		}
	}
	if checked < 100 {
		t.Errorf("only %d pixels lay over the board, want the view to see it", checked)
	}
}

func (s sighted) Rays() (camera.RayField, bool) {
	r, ok := s.Camera.(camera.Rays)
	if !ok {
		return camera.RayField{}, false
	}
	return r.Rays()
}

// the tiles of a 4 by 4 board of cells 32 wide, a way across its first row, a cover on its last
// and the grid in red, laid on the GPU through a camera seeing its halves as ladder says
func laidSeen(t *testing.T, ladder lod.Ladder) func(x, y int) color.RGBA {
	t.Helper()
	g := grid.DefaultGrids{}.Square(4, 4, 32)
	brd, brdW := board.NewBoard(g)
	grass := cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land}
	road := cell.Kind{SpriteID: 3, Pace: 1, Allows: cell.Land}
	brdW.SetAll(grass)
	const mark tag.Tag[effect.States] = 3
	m := marked{BoardRead: brd, mark: mark, cells: map[cell.ID]bool{}}
	for x := range uint32(4) {
		brdW.SetWay(g.At(x, 0), cell.Way{Kind: road, Width: 12, Links: 0x0c})
		m.cells[g.At(x, 3)] = true
	}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(color.RGBA{R: 60, G: 160, B: 60, A: 255}))
	atlas.Add(render.SpriteID(2), 32, render.Solid(color.RGBA{R: 240, G: 240, B: 250, A: 255}))
	atlas.Add(render.SpriteID(3), 32, render.Solid(color.RGBA{R: 150, G: 110, B: 70, A: 255}))
	atlas.Close()
	bands := draw.NewBands(m)
	bands.Cover(mark, 2)
	cam := sighted{Camera: cameratest.NewFromSpace(128, 128, 0)}
	v := view.NewSeen(cam, halves{ladder: ladder})
	space, err := aabbworld.NewSpace(aabbworld.Config{Width: 128, Height: 128, BucketSize: 32})
	if err != nil {
		t.Fatal(err)
	}
	views := []*view.View{v}
	view.NewSystem(space, &views, 128, 128).Update(nil, 0)
	r := look.NewRenderer(brd, atlas, dressed{look.Flat, bands},
		world.SpaceCfg{Width: 128, Height: 128}).
		WithSeen(func(camera.Camera) *view.View { return v })
	*r.State() = gridOf(red, 2)
	screen := render.NewImage(128, 128)
	screen.Fill(color.RGBA{A: 255})
	render.NewComposer(r).DrawWorld(screen, cam)
	pix := make([]byte, 4*128*128)
	screen.ReadPixels(pix)
	if !look.Tiled(r) {
		t.Fatal("the board's tiles were not laid on the GPU")
	}
	return func(x, y int) color.RGBA {
		i := 4 * (y*128 + x)
		return color.RGBA{pix[i], pix[i+1], pix[i+2], pix[i+3]}
	}
}

var red = color.RGBA{R: 255, A: 255}

func TestTiles_LayTheCellsOfTheSectorsSeenAtTheirLevels(t *testing.T) {
	gputest.Need(t)
	grass := color.RGBA{R: 60, G: 160, B: 60, A: 255}
	road := color.RGBA{R: 150, G: 110, B: 70, A: 255}
	snow := color.RGBA{R: 240, G: 240, B: 250, A: 255}
	// the left half seen a world unit a pixel, the right a tenth of that
	for _, tc := range []struct {
		name        string
		scales      [lod.Levels - 1]float32
		way, cover  [2]bool
		grid        [2]bool
		left, right lod.Level
	}{
		{"L2 and L3", [lod.Levels - 1]float32{0, 0, 0.5}, [2]bool{true, true}, [2]bool{true, false},
			[2]bool{true, false}, lod.L2, lod.L3},
		{"L2 and L4", [lod.Levels - 1]float32{0, 0, 0.5, 0.2}, [2]bool{true, false},
			[2]bool{true, false}, [2]bool{true, false}, lod.L2, lod.L4},
		{"L4 and L5", [lod.Levels - 1]float32{0, 0, 5, 2, 0.5}, [2]bool{}, [2]bool{}, [2]bool{},
			lod.L4, lod.L5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := laidSeen(t, lod.Ladder{Scales: tc.scales})
			for half, x := range [2]int{0, 64} {
				level := [2]lod.Level{tc.left, tc.right}[half]
				for _, c := range []struct {
					x, y  int
					shown bool
					on    color.RGBA
					what  string
				}{
					{x + 16, 16, tc.way[half], road, "the way"},
					{x + 16, 112, tc.cover[half], snow, "the cover"},
					{x + 32, 48, tc.grid[half], red, "the grid's line"},
				} {
					want := grass
					if c.shown {
						want = c.on
					}
					if got := at(c.x, c.y); got != want {
						t.Errorf("%s at L%d is %v, want %v", c.what, level, got, want)
					}
				}
			}
		})
	}
	at := laidSeen(t, lod.Ladder{Sight: 60, Fog: 40})
	if got := at(96, 16); got != (color.RGBA{A: 255}) {
		t.Errorf("the right half, at L6, is %v, want nothing drawn", got)
	}
	// the middles 23 and 51 off the left edge's middle, into the fog from 20 to 60
	near, far := at(16, 48), at(48, 80)
	if far.G >= grass.G*3/4 || near.G <= far.G {
		t.Errorf("the cells 23 and 51 off are %v and %v, want them fading into the fog, the "+
			"farther more", near, far)
	}
}

// a tile left half red and right half blue, at L3 so, from L4 in their mean colour across it
func TestTiles_LayATileInOneColourFromL4(t *testing.T) {
	gputest.Need(t)
	g := grid.DefaultGrids{}.Square(4, 4, 32)
	brd, brdW := board.NewBoard(g)
	brdW.SetAll(cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land})
	left := color.RGBA{R: 200, G: 40, B: 20, A: 255}
	right := color.RGBA{R: 20, G: 60, B: 220, A: 255}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.SpriteDrawer(func(dst *render.Canvas, size int) {
		dst.Fill(left)
		dst.FillRect(float32(size)/2, 0, float32(size)/2, float32(size), right)
	}))
	atlas.Close()
	mean := color.RGBA{R: 110, G: 50, B: 120, A: 255}
	for _, tc := range []struct {
		scales  [lod.Levels - 1]float32
		levels  [2]lod.Level
		striped [2]bool
	}{
		{[lod.Levels - 1]float32{0, 0, 0.5}, [2]lod.Level{lod.L2, lod.L3}, [2]bool{true, true}},
		{[lod.Levels - 1]float32{0, 0, 0.5, 0.2}, [2]lod.Level{lod.L2, lod.L4},
			[2]bool{true, false}},
		{[lod.Levels - 1]float32{0, 0, 5, 2, 0.5}, [2]lod.Level{lod.L4, lod.L5},
			[2]bool{false, false}},
	} {
		cam := sighted{Camera: cameratest.NewFromSpace(128, 128, 0)}
		v := view.NewSeen(cam, halves{ladder: lod.Ladder{Scales: tc.scales}})
		space, err := aabbworld.NewSpace(aabbworld.Config{Width: 128, Height: 128,
			BucketSize: 32})
		if err != nil {
			t.Fatal(err)
		}
		views := []*view.View{v}
		view.NewSystem(space, &views, 128, 128).Update(nil, 0)
		r := look.NewRenderer(brd, atlas, dressed{look.Flat, nil},
			world.SpaceCfg{Width: 128, Height: 128}).
			WithSeen(func(camera.Camera) *view.View { return v })
		at := shot(cam, 128, 128, r)
		for half, x := range [2]float32{0, 64} {
			a, b := at(x+40, 48), at(x+56, 48)
			level := tc.levels[half]
			switch {
			case tc.striped[half] && (!near(a, left, 2) || !near(b, right, 2)):
				t.Errorf("the tile at L%d is %v and %v, want its halves %v and %v", level, a, b,
					left, right)
			case !tc.striped[half] && (!near(a, mean, 2) || !near(b, mean, 2)):
				t.Errorf("the tile at L%d is %v and %v, want their mean %v across it", level, a,
					b, mean)
			}
		}
	}
}

// the sheet of what stands lies over the tiles of the sectors at L4 and L5, a square board's and a
// hex board's, the plain pass's and the full one's: L4's where a sector is seen at L4, L5's,
// half as fine, where none is
func TestTiles_LayTheSheetOverTheTilesAtL4AndL5(t *testing.T) {
	gputest.Need(t)
	// L4's a texel a world unit, a world unit a pixel: red under the left half and the right;
	// L5's blue over two texels by two under the right
	albedo := render.NewImage(128, 128)
	pix := make([]byte, 4*128*128)
	for _, p := range [][2]int{{18, 40}, {98, 40}} {
		copy(pix[4*(p[1]*128+p[0]):], []byte{255, 0, 0, 255})
	}
	albedo.WritePixels(pix)
	half := render.NewImage(64, 64)
	pix = make([]byte, 4*64*64)
	for _, p := range [][2]int{{49, 20}, {50, 20}, {49, 21}, {50, 21}} {
		copy(pix[4*(p[1]*64+p[0]):], []byte{0, 0, 255, 255})
	}
	half.WritePixels(pix)
	sheet := func() (_, _, _, _ *render.Image, _ float32) { return albedo, nil, half, nil, 1 }
	blue := color.RGBA{B: 255, A: 255}
	for _, g := range []grid.Lattice{grid.DefaultGrids{}.Square(4, 4, 32),
		grid.DefaultGrids{}.Hex(4, 4, 16)} {
		hex := g.Directions() == 6
		brd, brdW := board.NewBoard(g)
		brdW.SetAll(cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land})
		atlas := render.NewAtlas()
		atlas.Add(render.SpriteID(1), 32, render.Solid(green))
		atlas.Close()
		// the left half at L4 and the right at L5 under the first thresholds, both at L5 under
		// the second
		laid := func(l4 float32, withSheet bool) func(x, y float32) color.RGBA {
			cam := sighted{Camera: cameratest.NewFromSpace(128, 128, 0)}
			v := view.NewSeen(cam,
				halves{ladder: lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 5, 2, l4}}})
			space, err := aabbworld.NewSpace(aabbworld.Config{Width: 128, Height: 128,
				BucketSize: 32})
			if err != nil {
				t.Fatal(err)
			}
			views := []*view.View{v}
			view.NewSystem(space, &views, 128, 128).Update(nil, 0)
			r := look.NewRenderer(brd, atlas, dressed{look.Flat, nil},
				world.SpaceCfg{Width: 128, Height: 128}).
				WithSeen(func(camera.Camera) *view.View { return v })
			if withSheet {
				r.WithSheet(sheet)
			}
			return shot(cam, 128, 128, r)
		}
		without, with := laid(0.5, false), laid(0.5, true)
		for _, p := range [][2]float32{{18, 40}, {98, 40}} {
			if got := with(p[0], p[1]); got != red || without(p[0], p[1]) != green {
				t.Errorf("hex %v: the tile under the sheet's red at %v is %v, %v without; want "+
					"red, green", hex, p, got, without(p[0], p[1]))
			}
		}
		for y := range 128 {
			for x := range 128 {
				if x == 18 && y == 40 || x == 98 && y == 40 {
					continue
				}
				if a, b := without(float32(x), float32(y)), with(float32(x), float32(y)); a != b {
					t.Fatalf("hex %v: the pixel (%v, %v) is %v, %v without the sheet; want them "+
						"alike off L4's texels", hex, x, y, b, a)
				}
			}
		}
		without, with = laid(1.5, false), laid(1.5, true)
		for _, p := range [][2]float32{{99, 41}, {100, 41}, {99, 42}, {100, 42}} {
			if got := with(p[0], p[1]); got != blue {
				t.Errorf("hex %v: at L5 alone the tile under L5's blue at %v is %v, want blue",
					hex, p, got)
			}
		}
		if a, b := without(18, 40), with(18, 40); a != b {
			t.Errorf("hex %v: at L5 alone the tile under L4's red is %v, %v without the sheet; "+
				"want L4's sheet unread", hex, b, a)
		}
	}
}

//go:embed testdata/stripes.wgsl
var stripesFS embed.FS

// stripes, a material, lays white and black stripes 8 across over what it covers
var stripes = render.RegisterMaterials(render.Files(stripesFS, "testdata/stripes.wgsl"), nil,
	"Stripes")[0]

func TestTiles_LayAMaterialAsOneColourACellFromL4(t *testing.T) {
	gputest.Need(t)
	g := grid.DefaultGrids{}.Square(4, 4, 32)
	brd, brdW := board.NewBoard(g)
	brdW.SetAll(cell.Kind{Name: cell.Named("stripes"), SpriteID: 1, Pace: 1, Allows: cell.Land})
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(green))
	atlas.Close()
	for _, tc := range []struct {
		scales  [lod.Levels - 1]float32
		striped [2]bool
	}{
		{[lod.Levels - 1]float32{0, 0, 0.5}, [2]bool{true, true}},
		{[lod.Levels - 1]float32{0, 0, 0.5, 0.2}, [2]bool{true, false}},
		{[lod.Levels - 1]float32{0, 0, 5, 2, 0.5}, [2]bool{false, false}},
	} {
		cam := sighted{Camera: cameratest.NewFromSpace(128, 128, 0)}
		v := view.NewSeen(cam, halves{ladder: lod.Ladder{Scales: tc.scales}})
		space, err := aabbworld.NewSpace(aabbworld.Config{Width: 128, Height: 128,
			BucketSize: 32})
		if err != nil {
			t.Fatal(err)
		}
		views := []*view.View{v}
		view.NewSystem(space, &views, 128, 128).Update(nil, 0)
		r := look.NewRenderer(brd, atlas, dressed{look.Flat, nil},
			world.SpaceCfg{Width: 128, Height: 128}).
			WithSeen(func(camera.Camera) *view.View { return v })
		r.Shade(map[cell.Name]render.MaterialID{cell.Named("stripes"): stripes})
		at := shot(cam, 128, 128, r)
		for half, x := range [2]float32{0, 64} {
			// two pixels of a cell's middle row, a stripe apart
			a, b := at(x+36, 48), at(x+44, 48)
			if striped := a != b; striped != tc.striped[half] {
				t.Errorf("scales %v, the %s half: %v and %v a stripe apart, want striped %v",
					tc.scales, [2]string{"left", "right"}[half], a, b, tc.striped[half])
			}
		}
	}
}

// the whole board from above, as the minimap shows it, is the board a camera from above shows
func TestTiles_LayTheWholeBoardFromAboveAsACameraShowsIt(t *testing.T) {
	gputest.Need(t)
	grass := cell.Kind{SpriteID: 1, Pace: 1, Allows: cell.Land}
	road := cell.Kind{SpriteID: 3, Pace: 1, Allows: cell.Land}
	const mark tag.Tag[effect.States] = 3
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	brd, brdW := board.NewBoard(g)
	brdW.SetAll(grass)
	m := marked{BoardRead: brd, mark: mark, cells: map[cell.ID]bool{}}
	for _, at := range [][2]uint32{{2, 2}, {3, 2}, {2, 3}, {5, 5}} {
		m.cells[g.At(at[0], at[1])] = true
	}
	for i := range uint32(8) {
		brdW.SetWay(g.At(i, i), cell.Way{Kind: road, Width: 9, Links: 0xff})
	}
	atlas := render.NewAtlas()
	atlas.Add(render.SpriteID(1), 32, render.Solid(green))
	atlas.Add(render.SpriteID(2), 32, render.Solid(snow))
	atlas.Add(render.SpriteID(3), 32, render.Solid(brown))
	atlas.Close()
	d := draw.NewBands(m)
	d.Cover(mark, 2)
	space := world.SpaceCfg{Width: 256, Height: 256}
	mp := dressed{look.Flat, d}
	for _, px := range []float32{1, 0.5} {
		n := int(256 * px)
		u := render.UniformsOf(map[string]any{"Pixel": []float32{1 / px}})
		whole := render.NewImage(n, n)
		whole.Fill(black)
		look.NewRenderer(brd, atlas, mp, space).Whole(whole, px, render.Light{1, 1, 1}, u)
		a := make([]byte, 4*n*n)
		whole.ReadPixels(a)
		cam := cameratest.NewFromSpace(space.Width, space.Height, 0)
		cam.SetViewport(float32(n), float32(n))
		if px < 1 {
			cam.ZoomOut(1/px, 0, 0)
		}
		at := shot(cam, n, n, look.NewRenderer(brd, atlas, mp, space))
		for y := range n {
			for x := range n {
				i := 4 * (y*n + x)
				want := at(float32(x), float32(y))
				if got := (color.RGBA{a[i], a[i+1], a[i+2], a[i+3]}); !near(got, want, 1) {
					t.Fatalf("at %v a unit the pixel (%d, %d) is %v, want %v as the camera shows "+
						"it", px, x, y, got, want)
				}
			}
		}
	}
}

// every other row of a hex board begins or ends half a cell in, and its first and last rows end
// in points: the cells beside it fill the rectangle it keeps to, drawn as the board's nearest
func TestTiles_AHexBoardsHemFillsItsRectangle(t *testing.T) {
	gputest.Need(t)
	g := grid.DefaultGrids{}.Hex(6, 4, 16)
	brd, brdW := board.NewBoard(g)
	colours := []color.RGBA{green, {R: 40, G: 80, B: 200, A: 255}, {R: 200, G: 180, B: 90, A: 255}}
	atlas := render.NewAtlas()
	for i, c := range colours {
		atlas.Add(render.SpriteID(i+1), 28, render.Solid(c))
	}
	atlas.Close()
	for row := range uint32(4) {
		for col := range uint32(6) {
			brdW.Set(g.At(col, row), cell.Kind{SpriteID: render.SpriteID(row%3 + 1), Pace: 1,
				Allows: cell.Land})
		}
	}
	space := world.SpaceCfg{Width: 400, Height: 300}
	r := look.NewRenderer(brd, atlas, dressed{look.Flat, draw.NewBands(brd)}, space)
	cam := cameratest.NewFromSpace(space.Width, space.Height, 0)
	cam.SetViewport(320, 240)
	at := shot(cam, 320, 240, r)
	// the rectangle: six cells of √3·16 and half a cell more, from the cells' left edge
	const left, wide, tall = 16 - 13.8564, 6.5 * 27.7128, 16 * (1.5*3 + 2)
	empty := at(318, 238)
	hem, past := 0, 0
	for sy := float32(1); sy < 240; sy += 2 {
		for sx := float32(1); sx < 320; sx += 2 {
			x, y := cam.FromScreen(sx+0.5, sy+0.5)
			got := at(sx, sy)
			switch {
			case x < left-1.5 || x > left+wide+1.5 || y < -1.5 || y > tall+1.5:
				if got != empty {
					t.Fatalf("past the rectangle at (%v, %v) the pixel is %v, want nothing", x, y, got)
				}
				past++
			case x > left+1.5 && x < left+wide-1.5 && y > 1.5 && y < tall-1.5:
				if _, on := brd.CellAt(geom.NewVec(float32(x), float32(y))); on {
					continue
				}
				// the half cell left of the row 1 is the row 1's colour
				if x < 8 && y > 36 && y < 44 && !near(got, colours[1], 3) {
					t.Fatalf("the hem by the row 1 at (%v, %v) is %v, want the row's %v", x, y, got,
						colours[1])
				}
				if got == empty {
					t.Fatalf("the hem at (%v, %v) is not drawn", x, y)
				}
				hem++
			}
		}
	}
	if hem < 100 || past < 1000 {
		t.Errorf("%d pixels of the hem and %d past the rectangle checked", hem, past)
	}
}
