package painter

import (
	"image"
	"image/color"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// TestPainter_ColoursTheGroundByAPhotographCellByCell bakes a board of 8 by 8 cells under a
// photograph of a colour a cell: a kind taking it wholly shows each cell's colour at its middle,
// none shifted, one taking half of it lies half-way to its own, the sea taking none keeps its
// own; a cell turned to a kind taking none is baked anew in that kind's colour, and back in the
// photograph's.
func TestPainter_ColoursTheGroundByAPhotographCellByCell(t *testing.T) {
	gputest.Need(t)
	st := map[cell.Name]Style{}
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	brd, brdW := newBoard(g)
	field := styled(st, cell.Kind{Name: cell.Named("p1"), Allows: cell.Land, SpriteID: 1},
		Style{Photographed: 1})
	heath := styled(st, cell.Kind{Name: cell.Named("p2"), Allows: cell.Land, SpriteID: 2},
		Style{Photographed: 0.5})
	road := styled(st, cell.Kind{Name: cell.Named("p3"), Allows: cell.Land, SpriteID: 3}, Style{})
	sea := styled(st, cell.Kind{Name: cell.Named("p4"), Allows: cell.Water, SpriteID: 4},
		Style{Under: true, Shine: 0.8})
	brdW.SetAll(field)
	for x := range uint32(8) {
		brdW.Set(g.At(x, 6), heath)
		brdW.Set(g.At(x, 7), sea)
	}
	reliefFor(brd).SetHeights(func(geom.Vec) float32 { return 0 })
	atlas := render.NewAtlas()
	own := map[render.SpriteID]color.RGBA{1: {100, 100, 100, 255}, 2: {200, 200, 200, 255},
		3: {160, 120, 80, 255}, 4: {40, 80, 170, 255}}
	for id, c := range own {
		atlas.Add(id, 16, render.Solid(c))
	}
	atlas.Close()
	photo := image.NewRGBA(image.Rect(0, 0, 8, 8))
	at := func(x, y int) color.RGBA {
		return color.RGBA{uint8(20 + 30*x), uint8(20 + 30*y), 90, 255}
	}
	for y := range 8 {
		for x := range 8 {
			photo.SetRGBA(x, y, at(x, y))
		}
	}
	d := New(brd, fixed(reliefFor(brd)), true, st).WithPhotograph(photo)
	d.kinds = kindsOf{field, heath, road, sea}
	middle := func(x, y int) color.RGBA {
		d.Surface(atlas)
		s := d.albedo
		w := s.img.Bounds().Dx()
		pix := make([]byte, 4*w*s.img.Bounds().Dy())
		s.img.ReadPixels(pix)
		o := 4 * ((s.top+y*s.px+s.px/2)*w + x*s.px + s.px/2)
		return color.RGBA{pix[o], pix[o+1], pix[o+2], pix[o+3]}
	}
	near := func(a, b color.RGBA) bool {
		for _, d := range [3]int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
			if d < -3 || d > 3 {
				return false
			}
		}
		return true
	}
	for y := range 6 {
		for x := range 8 {
			if got := middle(x, y); !near(got, at(x, y)) {
				t.Fatalf("the field's cell %d, %d is %v in the middle, want the photograph's %v",
					x, y, got, at(x, y))
			}
		}
	}
	p, h := at(3, 6), own[2]
	half := color.RGBA{uint8((int(p.R) + int(h.R)) / 2), uint8((int(p.G) + int(h.G)) / 2),
		uint8((int(p.B) + int(h.B)) / 2), 255}
	if got := middle(3, 6); !near(got, half) {
		t.Errorf("the heath taking half the photograph is %v, want %v", got, half)
	}
	if got := middle(3, 7); got.R > 60 || got.B < 140 {
		t.Errorf("the sea is %v, want its own blue, the photograph under none of it", got)
	}
	brdW.Set(g.At(2, 2), road)
	if got := middle(2, 2); !near(got, own[3]) {
		t.Errorf("a cell turned to the road is %v, want the road's own %v", got, own[3])
	}
	brdW.Set(g.At(2, 2), field)
	if got := middle(2, 2); !near(got, at(2, 2)) {
		t.Errorf("the cell turned back to the field is %v, want the photograph's %v", got,
			at(2, 2))
	}
}
