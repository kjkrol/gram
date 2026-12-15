package world

import (
	"image/color"
	"math"
	"os"
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
	"github.com/kjkrol/gram/solid"
)

// modelOf is the model of a file made in Blender (testdata/make.py)
func modelOf(t *testing.T, name string) solid.Model {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := solid.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// modelShot is the world's sheet with m added as a kind's own, size a side, photographed: the
// pixel (x, y) of a sprite, and the kind's body
func modelShot(t *testing.T, m solid.Model, size int) (
	at func(id render.SpriteID, x, y int) color.RGBA, own render.SpriteID, b *Bodied) {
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

func TestModel_EachOfItsImagesPaintsItsOwnTriangles(t *testing.T) {
	const size = 64
	// a red square behind the model's origin and a blue one before it
	at, _, b := modelShot(t, modelOf(t, "two.glb"), size)
	reds, _, nr := found(at, b.Top, size, func(c color.RGBA) bool { return c.R > 250 && c.B < 5 })
	blues, _, nb := found(at, b.Top, size, func(c color.RGBA) bool { return c.B > 250 && c.R < 5 })
	if nr == 0 || nb == 0 || reds > size/2 || blues < size/2 {
		t.Errorf("from above %d pixels are red about column %.1f and %d blue about %.1f: the "+
			"square behind red and the one ahead blue, each from its own image", nr, reds, nb,
			blues)
	}
}

func TestModel_AnImageCutOutLeavesItsClearPixelsOut(t *testing.T) {
	const size = 64
	// a square green on the half to the model's left, which lies south of it, clear on the other
	at, _, b := modelShot(t, modelOf(t, "cut.glb"), size)
	_, row, n := found(at, b.Top, size, greenish)
	_, _, all := found(at, b.Top, size, func(c color.RGBA) bool { return c.A != 0 })
	if n == 0 || n != all || row < size/2 {
		t.Errorf("from above %d pixels show, %d green about row %.1f: the half to its left "+
			"alone, the clear half of the image cut out", all, n, row)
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
