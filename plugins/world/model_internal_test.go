package world

import (
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/internal/gltf"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// modelOf is the model of a file of the reader's, made in Blender
func modelOf(t *testing.T, name string) Model {
	t.Helper()
	data, err := os.ReadFile("internal/gltf/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ReadModel(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// modelShot is the world's sheet with m added as a kind's own, size a side, photographed: the
// pixel (x, y) of a sprite, and the kind's body
func modelShot(t *testing.T, m Model, size int) (at func(id render.SpriteID, x, y int) color.RGBA,
	own render.SpriteID, b *Bodied) {
	t.Helper()
	gputest.Need(t)
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 1024, Height: 1000},
		Entities: EntitiesCfg{MaxCount: 100, MinSize: 1, MaxSize: 100},
	})
	a := p.NewAtlas()
	own = p.Kinds().NewSprite()
	a.AddModel(own, size, m).Above(lod.L3)
	a.Close()
	if err := render.Prepare(); err != nil {
		t.Fatal(err)
	}
	sheet := a.Atlas()
	w, h := sheet.Bounds().Dx(), sheet.Bounds().Dy()
	pix := make([]byte, 4*w*h)
	sheet.ReadPixels(pix)
	return func(id render.SpriteID, x, y int) color.RGBA {
		x0, y0, _, _ := a.UV(id)
		i := 4 * ((int(y0)+y)*w + int(x0) + x)
		return color.RGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]}
	}, own, a.bodied[own]
}

// found is the column and the row the middle of the pixels of the sprite id that is holds
// stands in, size a side, and how many they are
func found(at func(id render.SpriteID, x, y int) color.RGBA, id render.SpriteID, size int,
	is func(color.RGBA) bool) (col, row float32, n int) {
	for y := range size {
		for x := range size {
			if is(at(id, x, y)) {
				col, row, n = col+float32(x)+0.5, row+float32(y)+0.5, n+1
			}
		}
	}
	if n > 0 {
		col, row = col/float32(n), row/float32(n)
	}
	return col, row, n
}

func greenish(c color.RGBA) bool {
	return c.A == 255 && int(c.G) > int(c.R)+60 && int(c.G) > int(c.B)+60
}

func TestModel_ReadFromBlenderHeadsTheWayItsFrontLooksOnItsFoot(t *testing.T) {
	m := modelOf(t, "post.glb")
	if wide, tall := m.Size(); math.Abs(float64(tall-2.2)) > 1e-3 || wide < 1.41 || wide > 1.42 {
		t.Errorf("the post is %v wide and %v tall: 1.414 about its foot, its fruit's corners "+
			"0.707 off it, and 2.2 it was made", wide, tall)
	}
	if m.Triangles() != 36 {
		t.Errorf("%d triangles, three boxes are 36", m.Triangles())
	}
	for _, v := range m.mesh.Vertices {
		if v.Colour == [4]float32{0, 1, 0, 1} && (v.At[0] < 0.49 || v.At[0] > 0.71 ||
			math.Abs(float64(v.At[1])) > 0.11 || math.Abs(float64(v.At[2]-1)) > 0.11) {
			t.Fatalf("the fruit, before the post in Blender, has a corner at %v: ahead along "+
				"x, a metre up, it lies", v.At)
		}
	}
	twice := m.Scaled(2)
	if wide, tall := twice.Size(); math.Abs(float64(tall-4.4)) > 1e-3 || wide < 2.79 {
		t.Errorf("twice as large it is %v wide and %v tall", wide, tall)
	}
	low, high := m.Footed().bounds()
	if math.Abs(float64(low[2])) > 1e-5 || math.Abs(float64(low[0]+high[0])) > 1e-5 ||
		math.Abs(float64(low[1]+high[1])) > 1e-5 {
		t.Errorf("stood on its foot it lies from %v to %v: on the level, about its origin", low,
			high)
	}
}

func TestModel_ItsCardsShowItFromEightSidesAsABodysDo(t *testing.T) {
	const size = 64
	at, own, b := modelShot(t, modelOf(t, "post.glb"), size)
	if b.Mesh == nil || !b.Shines {
		t.Fatalf("the post's body has the mesh %v and shines %v: a model's, its cap glowing",
			b.Mesh, b.Shines)
	}
	if c := at(own, size/2, size/2); c.A != 255 {
		t.Errorf("the post's own sprite holds %v in its middle: the post, photographed", c)
	}
	// the fruit stands ahead of the post along its x, the y running south as the world's:
	// hidden looking along x, before the post looking back, to the left looking along y
	if _, _, n := found(at, b.Views[0], size, greenish); n != 0 {
		t.Errorf("looking along the post's x %d pixels of the fruit behind it show", n)
	}
	for k, want := range map[int]float32{2: 0.075, 4: 0.5, 6: 0.925} {
		col, _, n := found(at, b.Views[k], size, greenish)
		if n == 0 || col < (want-0.08)*size || col > (want+0.08)*size {
			t.Errorf("view %d shows the fruit in %d pixels about column %.1f: about %v of the "+
				"picture across", k, n, col, want*size)
		}
	}
	col, row, n := found(at, b.Top, size, greenish)
	if n == 0 || col < 0.85*size || row < 0.45*size || row > 0.55*size {
		t.Errorf("from above the fruit shows in %d pixels about (%.1f, %.1f): to the right, "+
			"ahead along x, in the middle row", n, col, row)
	}
	yellow := func(c color.RGBA) bool { return c.A == 255 && c.R > 200 && c.G > 200 && c.B < 80 }
	gcol, grow, glows := found(at, b.Glow, size, yellow)
	_, _, all := found(at, b.Glow, size, func(c color.RGBA) bool { return c.A != 0 })
	if glows == 0 || glows != all || math.Abs(float64(gcol-size/2)) > 2 ||
		math.Abs(float64(grow-size/2)) > 2 {
		t.Errorf("the glow holds %d pixels, %d of them the cap's yellow, about (%.1f, %.1f): "+
			"the cap alone, over the post's middle", all, glows, gcol, grow)
	}
}

func TestModel_ItsCardsHoldTheWaysOutOfItsFaces(t *testing.T) {
	const size = 64
	at, _, b := modelShot(t, modelOf(t, "box.glb"), size)
	// looking along the box's x from the cards' elevation: its side faces the eye, half down
	// the picture; its top a row up, nearly up the picture
	side, top := at(b.Ways[0], size/2, size*5/8), at(b.Ways[0], size/2, size*3/8)
	if side.A != 255 || side.R < 120 || side.R > 136 || side.G < 56 || side.G > 72 {
		t.Errorf("the ways of the box's side are %v: none across and a half down, 128 and 64",
			side)
	}
	if top.A != 255 || top.R < 120 || top.R > 136 || top.G < 230 {
		t.Errorf("the ways of the box's top are %v: none across and nearly all up, 128 and 238",
			top)
	}
	if c := at(b.Views[0], size/2, size/2); c.R < 250 || c.G > 5 || c.B > 5 {
		t.Errorf("the box's card holds %v in its middle: its red untoned", c)
	}
	// a quarter turn on, the picture's right is the box's x
	if c := at(b.TopWays, size/2, size/2); c.A != 255 || c.R < 120 || c.R > 136 ||
		c.G < 120 || c.G > 136 {
		t.Errorf("from above the ways of the box's top are %v: straight at the eye", c)
	}
}

func TestModel_ItIsPaintedFromItsImage(t *testing.T) {
	const size = 64
	at, _, b := modelShot(t, modelOf(t, "textured.glb"), size)
	seen := map[string]bool{}
	for _, id := range append(b.Views[:], b.Top) {
		for y := range size {
			for x := range size {
				switch c := at(id, x, y); {
				case c.A != 255:
				case c.R > 200 && c.G < 60 && c.B < 60:
					seen["red"] = true
				case c.G > 200 && c.R < 60 && c.B < 60:
					seen["green"] = true
				case c.B > 200 && c.R < 60 && c.G < 60:
					seen["blue"] = true
				case c.R > 200 && c.G > 200 && c.B > 200:
					seen["white"] = true
				}
			}
		}
	}
	if len(seen) < 3 {
		t.Errorf("the crate's cards show %v: the squares of its image, red, green, blue and "+
			"white", seen)
	}
}

// flat is a model of the squares given, lying level a unit over the foot: each from its
// corner, a unit a side, in the image of its number, painted from uv on
func flat(images []image.Image, uv [][2]float32, corners ...[2]float32) Model {
	var m Model
	m.mesh.Images = images
	for i, c := range corners {
		first := uint32(len(m.mesh.Vertices))
		for _, d := range [][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			m.mesh.Vertices = append(m.mesh.Vertices, gltf.Vertex{
				At:     [3]float32{c[0] + d[0], c[1] + d[1], 1},
				Out:    [3]float32{0, 0, 1},
				UV:     [2]float32{uv[i][0] + d[0]*0.5, uv[i][1] + d[1]*0.5},
				Colour: [4]float32{1, 1, 1, 1},
				Image:  i,
			})
		}
		m.mesh.Indices = append(m.mesh.Indices, first, first+1, first+2, first, first+2, first+3)
	}
	return m
}

func plain(c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func TestModel_SeveralImagesLieOnOneSheetEachPaintingItsOwnTriangles(t *testing.T) {
	const size = 64
	red, blue := plain(color.NRGBA{R: 255, A: 255}), plain(color.NRGBA{B: 255, A: 255})
	// the second square is painted from three squares of its image on: moved in whole
	m := flat([]image.Image{red, blue}, [][2]float32{{0.25, 0.25}, {3.25, -1.75}},
		[2]float32{-1, -0.5}, [2]float32{0, -0.5})
	at, _, b := modelShot(t, m, size)
	reds, _, nr := found(at, b.Top, size, func(c color.RGBA) bool { return c.R > 250 && c.B < 5 })
	blues, _, nb := found(at, b.Top, size, func(c color.RGBA) bool { return c.B > 250 && c.R < 5 })
	if nr == 0 || nb == 0 || reds > size/2 || blues < size/2 {
		t.Errorf("from above %d pixels are red about column %.1f and %d blue about %.1f: the "+
			"left square red and the right blue, each from its own image", nr, reds, nb, blues)
	}
	across := flat([]image.Image{red, blue}, [][2]float32{{0.25, 0.25}, {0.8, 0}},
		[2]float32{-1, -0.5}, [2]float32{0, -0.5})
	across.mesh.Vertices[5].UV[0] = 2.5
	if _, err := across.meshed(); err == nil || !strings.Contains(err.Error(), "several images") {
		t.Errorf("a triangle painted across more than its image was taken with %v", err)
	}
}

func TestModel_AnImageCutOutLeavesItsClearPixelsOut(t *testing.T) {
	const size = 64
	half := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			c := color.NRGBA{G: 255, A: 255}
			if x >= 2 {
				c.A = 0
			}
			half.SetNRGBA(x, y, c)
		}
	}
	m := flat([]image.Image{half}, [][2]float32{{0.125, 0.25}}, [2]float32{-0.5, -0.5})
	for i := range m.mesh.Vertices {
		m.mesh.Vertices[i].UV[0] = 0.125 + (m.mesh.Vertices[i].At[0]+0.5)*0.75
		m.mesh.Vertices[i].Cut = 0.5
	}
	at, _, b := modelShot(t, m, size)
	col, _, n := found(at, b.Top, size, greenish)
	_, _, all := found(at, b.Top, size, func(c color.RGBA) bool { return c.A != 0 })
	if n == 0 || n != all || col > size/2 {
		t.Errorf("from above %d pixels show, %d green about column %.1f: the left half alone, "+
			"the clear half of the image cut out", all, n, col)
	}
}

func TestModel_ItLiesUnderAnEyeLookingDownAsItsLevelsSay(t *testing.T) {
	_, _, box := modelShot(t, modelOf(t, "box.glb"), 32)
	if math.Abs(float64(box.TopAt-0.5)) > 1e-3 || box.Steep() <= 0 {
		t.Errorf("the box shows from above about %v over its foot and its card lies from the "+
			"slope whose square is %v: its middle, and some slope", box.TopAt, box.Steep())
	}
	// a post with a cap as wide as itself and a fruit beside it, a metre up
	_, _, post := modelShot(t, modelOf(t, "post.glb"), 32)
	if post.TopAt < 0.9 || post.TopAt > 1.3 {
		t.Errorf("the post shows from above about %v over its foot: about its middle, 1.1",
			post.TopAt)
	}
}

func TestModel_FarOffIsItsColoursByHowLargeEachIs(t *testing.T) {
	if c := modelOf(t, "box.glb").mean(); c != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("the red box is %v far off", c)
	}
	// a file's half of the light is 188 of a picture's 255
	post := modelOf(t, "post.glb").mean()
	if post.R < 150 || post.R > 200 || post.B < 150 || post.G < post.B {
		t.Errorf("the post is %v far off: mostly its grey, a little of its fruit and its cap",
			post)
	}
}

func TestModel_AWayOutFoldedIntoAWordIsReadBackWithinAThousandth(t *testing.T) {
	back := func(word uint32) [3]float32 {
		x := float32(word&0xffff)/65535*2 - 1
		y := float32(word>>16)/65535*2 - 1
		z := 1 - float32(math.Abs(float64(x))) - float32(math.Abs(float64(y)))
		if t := max(-z, 0); t > 0 {
			if x >= 0 {
				x -= t
			} else {
				x += t
			}
			if y >= 0 {
				y -= t
			} else {
				y += t
			}
		}
		long := float32(math.Sqrt(float64(x*x + y*y + z*z)))
		return [3]float32{x / long, y / long, z / long}
	}
	for _, n := range [][3]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {-1, 0, 0}, {0, -1, 0},
		{0, 0, -1}, {0.6, 0, -0.8}, {-0.48, 0.6, -0.64}, {0.36, -0.48, 0.8}} {
		got := back(folded(n))
		for k := range 3 {
			if math.Abs(float64(got[k]-n[k])) > 1e-3 {
				t.Errorf("%v folded and read back is %v", n, got)
				break
			}
		}
	}
}
