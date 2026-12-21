package painter

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

type testKinds map[string]cell.Kind

func (k testKinds) Define(name string, kind cell.Kind, _ ...*ceremony.Part) { k[name] = kind }
func (k testKinds) Named(name string) cell.Of {
	return cell.OfKind(k[name])
}
func (k testKinds) Get(name string) (cell.Kind, bool) {
	kind, ok := k[name]
	return kind, ok
}
func (k testKinds) All() []cell.Kind {
	var all []cell.Kind
	for _, kind := range k {
		all = append(all, kind)
	}
	return all
}

// detailed is a detail of the one tile img laid side world units a side
func detailed(img image.Image, side float32) Detail {
	return Detail{Middle: Tier{Tiles: []Tile{{Image: img}}, Side: side}}
}

func solidImage(v uint8, size int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = v, v, v, 255
	}
	return img
}

func TestBakeTile_ScalesTheToneToAMeanOfAHalfAndBordersTheTileWithItsFarSide(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, DetailPx, DetailPx))
	for y := range DetailPx {
		for x := range DetailPx {
			v := uint8(40)
			if x < DetailPx/2 {
				v = 120
			}
			src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	stride := DetailPitch
	pix := make([]byte, 4*stride*(DetailPitch+1))
	bakeTile(pix, stride, 1, 2, src, 1, true)
	at := func(x, y int) byte { return pix[4*((2+y)*stride+1+x)] }
	if left, right := at(0, 0), at(DetailPx-1, 0); left != 192 || right != 64 {
		t.Errorf("the tile's left is %d and its right %d, want 192 and 64: a mean of 128",
			left, right)
	}
	if at(-1, 0) != at(DetailPx-1, 0) || at(DetailPx, 0) != at(0, 0) ||
		at(0, -1) != at(0, DetailPx-1) {
		t.Error("the border does not carry the far side across the seam")
	}
}

func TestPainter_BakesTheDetailsOnceAndPaintsEachPixelsKind(t *testing.T) {
	gputest.Need(t)
	st := map[cell.Name]Style{}
	kinds := testKinds{}
	grid := grid.DefaultGrids{}.Square(4, 4, 32)
	brd, brdW := newBoard(grid)
	grass := solidImage(200, 8)
	land := styled(st, cell.Kind{Name: cell.Named("k50"), Allows: cell.Land, SpriteID: 1},
		Style{Spread: 0.3, Detail: detailed(grass, 64)})
	sand := styled(st, cell.Kind{Name: cell.Named("k51"), Allows: cell.Land, SpriteID: 2},
		Style{Spread: 0.3, Detail: detailed(solidImage(90, 8), 32)})
	bare := styled(st, cell.Kind{Name: cell.Named("k52"), Allows: cell.Land, SpriteID: 3}, Style{})
	kinds.Define("k50", land)
	kinds.Define("k51", sand)
	kinds.Define("k52", bare)
	brdW.SetAll(land)
	at := func(x, y uint32) cell.ID { return grid.At(x, y) }
	for y := range uint32(4) {
		brdW.Set(at(3, y), sand)
	}
	brdW.Set(at(2, 0), sand)
	brdW.Set(at(0, 3), bare)
	d := New(brd, fixed(reliefFor(brd)), false, st).WithKinds(kinds)
	sheet, baked := d.Details()
	if sheet == nil {
		t.Fatal("no details were baked")
	}
	w, h := sheet.Bounds().Dx(), sheet.Bounds().Dy()
	if baked != 1 || w != 2*CopiesWidth || h != CopiesHeight+HeaderRows {
		t.Fatalf("the details are %v baked %d times, want two tiles in a row over a header, once",
			sheet, baked)
	}
	pix := make([]byte, 4*w*h)
	sheet.ReadPixels(pix)
	side := func(k int) uint16 {
		o := 4 * ((h-1)*w + k)
		return uint16(pix[o]) | uint16(pix[o+1])<<8
	}
	if side(0) != half(64) || side(1) != half(32) {
		t.Errorf("the header holds %#x and %#x, want the sides 64 and 32 as halves", side(0),
			side(1))
	}
	if d.DetailSide() != 64 {
		t.Errorf("the longest side is %v, want 64", d.DetailSide())
	}
	o := 4 * ((1+DetailPx/2)*w + 1 + DetailPx/2)
	for c, want := range [4]int{85, 128, 128, 128} {
		if got := int(pix[o+c]); got < want-1 || got > want+1 {
			t.Errorf("the first tile's middle is %v, want its mean's brightness and colour, "+
				"none of its own: 85, 128, 128, 128", pix[o:o+4])
		}
	}
	meshes := New(brd, fixed(reliefFor(brd)), false, st).WithKinds(kinds).ForMeshes()
	if tones, _ := meshes.Details(); tones != nil {
		tones.ReadPixels(pix)
		if v := pix[4*((1+DetailPx/2)*w+1+DetailPx/2)]; v != 128 {
			t.Errorf("for a level's meshes the first tile's middle is %d, want 128: a solid "+
				"tile scaled to a half", v)
		}
	}
	if d.detailOf(1) != 1 || d.detailOf(2) != 2 || d.detailOf(3) != 0 {
		t.Errorf("the details of the sprites are %d, %d and %d, want 1, 2 and none",
			d.detailOf(1), d.detailOf(2), d.detailOf(3))
	}
	if _, again := d.Details(); again != 1 {
		t.Error("the details were baked again with the styles as they were")
	}
	atlas := sheetAtlas{render.NewImage(32, 8)}
	if _, _, px, _ := d.Surface(atlas); px != 16 {
		t.Fatalf("the albedo is %d pixels a cell, want 16", px)
	}
	kindsSheet := d.Kinds()
	if kindsSheet == nil || kindsSheet.Bounds().Dx() != 64 || kindsSheet.Bounds().Dy() != 64 {
		t.Fatalf("the kinds are %v, want a 64 by 64 sheet", kindsSheet)
	}
	pix = make([]byte, 4*64*64)
	kindsSheet.ReadPixels(pix)
	kindAt := func(x, y int) byte { return pix[4*(y*64+x)] }
	if got := kindAt(40, 24); got != 1 {
		t.Errorf("the middle of a cell of the first kind holds %d, want 1", got)
	}
	if got := kindAt(56, 24); got != 2 {
		t.Errorf("the middle of the sand holds %d, want 2", got)
	}
	if got := kindAt(8, 56); got != 0 {
		t.Errorf("the middle of the bare cell holds %d, want none", got)
	}
	if got := kindAt(47, 17); got != 2 {
		t.Errorf("the land's corner among three cells of sand holds %d, want the sand in, 2",
			got)
	}
	for y := range 64 {
		for x := range 64 {
			if g, b := pix[4*(y*64+x)+1], pix[4*(y*64+x)+2]; g != 0 || b != 0 {
				t.Fatalf("pixel %d, %d holds %v, want its kind in red alone", x, y,
					pix[4*(y*64+x):4*(y*64+x)+4])
			}
		}
	}
	cells, _ := d.CellDetails()
	if cells[4] != 1 || cells[12] != 0 || cells[6] != Dressed {
		t.Errorf("the cells carry %v, want 1, none and dressed at 4, 12 and 6", cells)
	}
	d.Style("k52", Style{Detail: detailed(grass, 64)})
	if _, again := d.Details(); again != 2 {
		t.Error("the details were not baked anew after a style changed")
	}
	d.Surface(atlas)
	d.Kinds().ReadPixels(pix)
	if got := kindAt(8, 56); got != 1 {
		t.Errorf("after the bare kind took the grass its cell holds %d, want 1", got)
	}
}

func TestPainter_RefusesATierOfMoreTilesThanMaxVariantsOrAMiddleOneInReliefNamingTheKind(
	t *testing.T) {
	many := Tier{Side: 8}
	for range MaxVariants + 1 {
		many.Tiles = append(many.Tiles, Tile{Image: solidImage(90, 8)})
	}
	one := detailed(solidImage(90, 8), 64).Middle
	raised := func(t Tier, relief float32) Tier {
		t.Relief = relief
		return t
	}
	for name, detail := range map[string]Detail{
		"a middle tier of too many tiles":    {Middle: many},
		"a close tier of too many tiles":     {Middle: one, Close: many},
		"a close tier and no middle one":     {Close: one},
		"a middle tier in relief":            {Middle: raised(one, 1)},
		"a close tier past half its side":    {Middle: one, Close: raised(one, 33)},
		"a close tier in a relief under one": {Middle: one, Close: raised(one, -1)},
	} {
		t.Run(name, func(t *testing.T) {
			brd, _ := newBoard(grid.DefaultGrids{}.Square(2, 2, 32))
			d := New(brd, fixed(reliefFor(brd)), false, map[cell.Name]Style{})
			defer func() {
				if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "clover") {
					t.Errorf("%s was taken, %v, want a panic naming the kind clover", name, r)
				}
			}()
			d.Style("clover", Style{Detail: detail})
		})
	}
}

// TestPainter_HeadsEachTierAtItsFirstTile styles two kinds over one grass, one of them in three
// variants with a close tier of two over it: six tiles, the close tier's first, then the
// variants, then the other kind's grass, each tier headed at its first tile with its side, the
// close tier over it and how many tiles it has, the middle one held at the close one's side
// (holdCode), the close tier's relief ReliefAt further on.
func TestPainter_HeadsEachTierAtItsFirstTile(t *testing.T) {
	gputest.Need(t)
	st := map[cell.Name]Style{}
	kinds := testKinds{}
	brd, brdW := newBoard(grid.DefaultGrids{}.Square(4, 4, 32))
	grass := solidImage(200, 8)
	lawn := Detail{
		Middle: Tier{
			Tiles: []Tile{{Image: grass}, {Image: solidImage(150, 8)}, {Image: solidImage(99, 8)}},
			Side:  192,
		},
		Close: Tier{Tiles: []Tile{{Image: solidImage(90, 8)}, {Image: solidImage(70, 8)}}, Side: 2,
			Relief: 0.25},
	}
	meadow := styled(st, cell.Kind{Name: cell.Named("k60"), Allows: cell.Land, SpriteID: 1},
		Style{Detail: lawn})
	field := styled(st, cell.Kind{Name: cell.Named("k61"), Allows: cell.Land, SpriteID: 2},
		Style{Detail: detailed(grass, 192)})
	kinds.Define("k60", meadow)
	kinds.Define("k61", field)
	brdW.SetAll(meadow)
	d := New(brd, fixed(reliefFor(brd)), false, st).WithKinds(kinds)
	sheet, _ := d.Details()
	if sheet == nil {
		t.Fatal("no details were baked")
	}
	w, h := sheet.Bounds().Dx(), sheet.Bounds().Dy()
	if w != 3*CopiesWidth || h != 2*CopiesHeight+HeaderRows {
		t.Fatalf("the sheet is %d by %d, want six tiles three a row over the header", w, h)
	}
	pix := make([]byte, 4*w*h)
	sheet.ReadPixels(pix)
	type head struct {
		side     uint16
		close, n byte
	}
	header := func(k int) head {
		o := 4 * ((h-1)*w + k)
		return head{side: uint16(pix[o]) | uint16(pix[o+1])<<8, close: pix[o+2], n: pix[o+3]}
	}
	for k, want := range map[int]head{
		0: {side: half(2), n: 2},
		// held at the copy whose texel is a world unit, half the close side: log2(512 / 192)
		// levels, three halves rounded, over its three tiles
		2: {side: half(192), close: 1, n: 3 | 3<<3},
		5: {side: half(192), n: 1},
	} {
		if got := header(k); got != want {
			t.Errorf("the tile %d's header holds %+v, want %+v", k+1, got, want)
		}
	}
	o := 4 * ((h-1)*w + ReliefAt)
	if got := uint16(pix[o]) | uint16(pix[o+1])<<8; got != half(0.25) {
		t.Errorf("the close tier's relief is held as %#x, want 0.25 as a half", got)
	}
	if d.detailOf(1) != 3 || d.detailOf(2) != 6 {
		t.Errorf("the kinds carry the tiles %d and %d, want 3 and 6", d.detailOf(1),
			d.detailOf(2))
	}
	if d.DetailSide() != 192 {
		t.Errorf("the longest side is %v, want 192", d.DetailSide())
	}
}

// A tile keeps its colours round its mean whole where Muted is zero and none where it is one,
// its mean brought to a half either way.
func TestBakeTile_KeepsAsMuchOfTheTilesColourAsItsMutingLeaves(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, DetailPx, DetailPx))
	for y := range DetailPx {
		for x := range DetailPx {
			c := color.RGBA{R: 100, G: 60, B: 60, A: 255}
			if x%2 == 1 {
				c = color.RGBA{R: 60, G: 60, B: 100, A: 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	for chroma, want := range map[float64][3]byte{1: {160, 128, 96}, 0: {128, 128, 128}} {
		pix := make([]byte, 4*DetailPitch*DetailPitch)
		bakeTile(pix, DetailPitch, 1, 1, src, chroma, true)
		o := 4 * (DetailPitch + 1)
		if got := [3]byte(pix[o : o+3]); got != want {
			t.Errorf("a reddish pixel kept %v of its colour is %v, want %v", chroma, got, want)
		}
	}
}

// TestGrains_TellAPixelItsColourLaidOverItsOwnTilesMean bakes a tile of grey stones among green
// grass and works each texel's colour out over the tile's own mean, which gives the picture back,
// a stone grey; the texels' means are a mean's: brightness and share 1, colour of its own none.
func TestGrains_TellAPixelItsColourLaidOverItsOwnTilesMean(t *testing.T) {
	src := make([]byte, 4*DetailPx*DetailPx)
	var m [3]float64
	for y := range DetailPx {
		for x := range DetailPx {
			c := [3]byte{70, 150, 40}
			if (x/64+y/64)%2 == 0 {
				c = [3]byte{150, 150, 150}
			}
			o := 4 * (y*DetailPx + x)
			copy(src[o:o+3], c[:])
			src[o+3] = 255
			for k := range m {
				m[k] += float64(c[k]) / 255 / DetailPx / DetailPx
			}
		}
	}
	got, _ := grains(src, 1)
	lm := lumaR*m[0] + lumaG*m[1] + lumaB*m[2]
	decode := func(b byte, lo, hi float64) float64 { return lo + float64(b)/255*(hi-lo) }
	var means [4]float64
	for i := 0; i < len(got); i += 4 {
		a := decode(got[i], grainALow, grainAHigh)
		share := decode(got[i+1], grainTLow, grainTHigh)
		d1 := decode(got[i+2], grainDLow, grainDHigh)
		d2 := decode(got[i+3], grainDLow, grainDHigh)
		for k, v := range [4]float64{a, share, d1, d2} {
			means[k] += v / DetailPx / DetailPx
		}
		for k := range 3 {
			laid := a*lm + share*(m[k]-lm) + d1*grainE1[k] + d2*grainE2[k]
			if want := float64(src[i+k]) / 255; math.Abs(laid-want) > 2.0/255 {
				t.Fatalf("the texel %d channel %d over its tile's mean is %.3f, want the "+
					"picture's %.3f", i/4, k, laid, want)
			}
		}
	}
	for k, want := range [4]float64{1, 1, 0, 0} {
		if math.Abs(means[k]-want) > 0.01 {
			t.Errorf("the texels' channel %d has a mean of %.3f, want %v", k, means[k], want)
		}
	}
}
