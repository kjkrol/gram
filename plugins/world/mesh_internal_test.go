package world

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// modelOf is the model of a file made in Blender (testdata/make.py)
func modelOf(t *testing.T, name string) model.Mesh {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// modelShot is the world's sheet with m added as a kind's own, size a side, photographed: the
// pixel (x, y) of a sprite, and the kind's body
func modelShot(t *testing.T, m model.Mesh, size int) (
	at func(id render.SpriteID, x, y int) color.RGBA, own render.SpriteID, b *Bodied) {
	t.Helper()
	return modelShotAs(t, m, size, func(s Slot) {})
}

// modelShotAs is modelShot of a kind declared further as dress says
func modelShotAs(t *testing.T, m model.Mesh, size int, dress func(Slot)) (
	at func(id render.SpriteID, x, y int) color.RGBA, own render.SpriteID, b *Bodied) {
	t.Helper()
	gputest.Need(t)
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 1024, Height: 1000},
		Entities: EntitiesCfg{MaxCount: 100, MinSize: 1, MaxSize: 100},
	})
	a := p.NewAtlas()
	own = p.Kinds().NewSprite()
	dress(a.AddMesh(own, size, m).Above(lod.L3))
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

func TestMesh_ItsCardsShowItFromEightSidesAsABodysDo(t *testing.T) {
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

func TestMesh_ItsCardsHoldTheWaysOutOfItsFaces(t *testing.T) {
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

func TestMesh_ItIsPaintedFromItsImage(t *testing.T) {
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

func TestMesh_EachOfItsImagesPaintsItsOwnTriangles(t *testing.T) {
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

func TestMesh_AnImageCutOutLeavesItsClearPixelsOut(t *testing.T) {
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

func TestMesh_ItLiesUnderAnEyeLookingDownAsItsLevelsSay(t *testing.T) {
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

func TestMesh_AKindGoingRoundInAClipHasCardsInPosesOfIt(t *testing.T) {
	const size = 64
	m := modelOf(t, "arm.glb")
	at, own, b := modelShotAs(t, m, size, func(s Slot) { s.Clip("Bend") })
	if len(b.Paces) != ClipPaces {
		t.Fatalf("%d paces of cards: ClipPaces of them", len(b.Paces))
	}
	wide, _ := m.Size()
	// looking along y what is ahead along x shows to the left; the arm's tip, straight up as
	// it is made, goes a quarter of a turn forward and down over the clip
	if col, _, n := found(at, b.Views[2], size, greenish); n == 0 ||
		math.Abs(float64(col-size/2)) > 1 {
		t.Errorf("as made its card shows the mark in %d pixels about column %.1f: over its foot",
			n, col)
	}
	above := float32(-1)
	for p, paced := range b.Paces {
		turned := float64(p) / ClipPaces * math.Pi / 2
		want := (0.5 - float32(math.Sin(turned))/wide) * size
		col, row, n := found(at, paced.Views[2], size, greenish)
		if n == 0 || math.Abs(float64(col-want)) > 1.5 || row <= above {
			t.Errorf("the pace %d shows the mark in %d pixels about (%.1f, %.1f): about column "+
				"%.1f, lower than the pace before at row %.1f", p+1, n, col, row, want, above)
		}
		above = row
		view, ways, lies := b.Card([3]float32{0, 1, 0}, 0, p+1)
		if view != paced.Views[2] || ways != paced.Ways[2] || lies || ways == b.Ways[2] {
			t.Errorf("the card of the pace %d looking along y is %d by %d: its own view %d by "+
				"its own ways %d", p+1, view, ways, paced.Views[2], paced.Ways[2])
		}
	}
	r := &renderer{bodyOf: make([]*Bodied, int(own)+1)}
	r.bodyOf[own] = b
	top := b.Above
	for name, c := range map[string][4]render.SpriteID{
		"standing":          {own, own, 0, own},
		"at its third pace": {own, own, 3, b.Paces[2].Own},
		"drawn from above":  {own, top, 3, top},
		"past its paces":    {own, own, ClipPaces + 1, own},
		"another kind's":    {own + 1, own + 1, 3, own + 1},
	} {
		if got := r.paced(c[0], c[1], int(c[2])); got != c[3] {
			t.Errorf("%s its shadow is cast in the sprite %d: in %d", name, got, c[3])
		}
	}
	// its own sprite looks along its x, the way the arm bends: the mark stays over the foot
	// and comes down
	_, rest, _ := found(at, own, size, greenish)
	if col, row, n := found(at, b.Paces[2].Own, size, greenish); n == 0 || row < rest+size/16 ||
		math.Abs(float64(col-size/2)) > 1 {
		t.Errorf("the third pace's own sprite shows the mark in %d pixels about (%.1f, %.1f), "+
			"as made at the row %.1f: lower, over its foot", n, col, row, rest)
	}
	if view, _, _ := b.Card([3]float32{0, 1, 0}, 0, 0); view != b.Views[2] {
		t.Errorf("the card of no pace is %d: the body as made, %d", view, b.Views[2])
	}
}

type left map[effect.Effect]time.Duration

func (l left) Left(e effect.Effect) (time.Duration, bool) {
	d, ok := l[e]
	return d, ok
}

func TestPlaying_AnEntityIsPosedByItsClipsAsItMovesAndWhatItIsUnder(t *testing.T) {
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 100, Height: 100},
		Entities: EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 10},
	})
	fx := p.write.Effects()
	fx.Define("still", effect.Spec{})
	fx.Define("waving", effect.Spec{effect.Lasts(2 * time.Second)})
	fx.Define("open", effect.Spec{})
	still, waving, open := fx.Named("still"), fx.Named("waving"), fx.Named("open")
	clip := func(name string, first int) model.Posed {
		return model.Posed{Clip: model.Clip{Name: name, Lasts: time.Second}, First: first,
			Steps: 30}
	}
	walk := clip("Walk", 1)
	walker := &playing{round: &walk, moving: true, under: []clipUnder{
		{effect: still, clip: clip("Look", 40), how: clipRound},
		{effect: waving, clip: clip("Wave", 80), how: clipAlong, lasts: 2 * time.Second},
		{effect: open, clip: clip("Open", 120), how: clipHeld},
	}}
	mill := &playing{round: &walk}
	ms := time.Millisecond
	cases := []struct {
		name   string
		plays  *playing
		now    time.Duration
		moving bool
		under  lasting
		want   Pose
	}{
		{"standing, a walker stands as made", walker, 250 * ms, false, nil, Pose{}},
		{"walking, a quarter round its clip", walker, 3250 * ms, true, nil,
			Pose{Row: 8.5, Pace: 2}},
		{"walking, nearly round, the card of the first pace again", walker, 900 * ms, true, nil,
			Pose{Row: 28, Pace: 1}},
		{"what turns by itself goes round standing", mill, 500 * ms, false, nil,
			Pose{Row: 16, Pace: 3}},
		{"under an effect, round its clip, its card as made", walker, 500 * ms, true,
			left{still: effect.Forever}, Pose{Row: 55, Pace: 0}},
		{"along an effect a quarter run", walker, 0, false,
			left{waving: 1500 * ms}, Pose{Row: 87.5, Pace: 0}},
		{"under two effects, the later declared", walker, 500 * ms, false,
			left{still: effect.Forever, waving: 1000 * ms}, Pose{Row: 95, Pace: 0}},
		{"held in a clip's last pose", walker, 500 * ms, false,
			left{open: effect.Forever}, Pose{Row: 150, Pace: 0}},
	}
	for _, c := range cases {
		if got := c.plays.pose(c.now, c.moving, c.under); got != c.want {
			t.Errorf("%s: posed %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestSlot_AClipItsKindCannotPlayPanics(t *testing.T) {
	gputest.Need(t)
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 100, Height: 100},
		Entities: EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 10},
	})
	p.write.Effects().Define("open", effect.Spec{})
	open := p.write.Effects().Named("open")
	a := p.NewAtlas()
	plain, arm := p.Kinds().NewSprite(), p.Kinds().NewSprite()
	a.Add(plain, 8, render.Solid(color.RGBA{}))
	a.AddMesh(arm, 16, modelOf(t, "arm.glb")).Clip("Bend")
	cases := map[string]func(){
		"with no mesh":   func() { Slot{a: a, id: plain, size: 8}.Clip("Bend") },
		"its mesh has":   func() { Slot{a: a, id: arm, size: 16}.ClipUnder(open, "Wave") },
		"in two clips":   func() { Slot{a: a, id: arm, size: 16}.Clip("Bend") },
		"never runs out": func() { Slot{a: a, id: arm, size: 16}.ClipAlong(open, "Bend") },
	}
	for want, declare := range cases {
		func() {
			defer func() {
				if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), want) {
					t.Errorf("declared, it panicked with %v: saying %q", r, want)
				}
			}()
			declare()
		}()
	}
}

func TestAtlas_AModelOfManyFacesHasACoarserMeshWhereTheLadderHasAnL3(t *testing.T) {
	added := func(cfg Config, name string) *Bodied {
		a := NewPlugin(cfg).NewAtlas()
		own := a.p.Kinds().NewSprite()
		a.AddMesh(own, 32, modelOf(t, name).Scaled(8))
		return a.bodied[own]
	}
	flat := Config{
		Space:    SpaceCfg{Width: 1024, Height: 1000},
		Entities: EntitiesCfg{MaxCount: 100, MinSize: 1, MaxSize: 100},
	}
	laddered := flat
	// L3 from a pixel a unit to two and a half: a globe 16 about is 40 pixels there
	laddered.Sectors = SectorsCfg{Buckets: 2}
	laddered.LOD = lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 2.5, 1, 0.1, 0}, Fold: 1}
	globe := added(laddered, "globe.glb")
	if globe.Coarse == nil {
		t.Fatalf("a globe of %d triangles has no coarser mesh", globe.Mesh.Triangles)
	}
	if was, is := globe.Mesh.Triangles, globe.Coarse.Triangles; is*2 > was || is < 20 {
		t.Errorf("its %d triangles are %d in its coarser mesh; want under a half, a globe "+
			"still", was, is)
	}
	if globe.Coarse.Image != globe.Mesh.Image || globe.Coarse.Poses != globe.Mesh.Poses {
		t.Error("its coarser mesh is painted from another image or posed by another table")
	}
	if b := added(laddered, "box.glb"); b.Coarse != nil {
		t.Errorf("a box of %d triangles has a coarser mesh of %d", b.Mesh.Triangles,
			b.Coarse.Triangles)
	}
	if b := added(flat, "globe.glb"); b.Coarse != nil {
		t.Errorf("in a world of no ladder the globe has a coarser mesh of %d triangles",
			b.Coarse.Triangles)
	}
}

func TestAtlas_ABodyAndAModelKeepTheirOutlineSeenFromAbove(t *testing.T) {
	a := NewPlugin(Config{
		Space:    SpaceCfg{Width: 1024, Height: 1000},
		Entities: EntitiesCfg{MaxCount: 100, MinSize: 1, MaxSize: 100},
	}).NewAtlas()
	box, post := a.p.Kinds().NewSprite(), a.p.Kinds().NewSprite()
	a.AddMesh(box, 32, modelOf(t, "box.glb").Scaled(8))
	a.AddBody(post, 32, ball(10, [2]float32{}))
	// a metre a side, eight units a metre
	if foot := a.bodied[box].Foot; len(foot) != 4 || f32.Abs(f32.Abs(foot[0][0])-4) > 0.01 ||
		f32.Abs(f32.Abs(foot[0][1])-4) > 0.01 {
		t.Errorf("a box 8 a side has the outline %v, want its four corners", foot)
	}
	if foot := a.bodied[post].Foot; len(foot) != model.FootSides {
		t.Errorf("a ball's outline is %v, want %d corners round it", foot, model.FootSides)
	}
}
