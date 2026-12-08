package painter

import (
	"image"
	"image/draw"
	"sort"

	xdraw "golang.org/x/image/draw"

	"github.com/kjkrol/gram/plugins/board/cell"
	public "github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/render"
)

// Every detail's tile in the sheet Details bakes is DetailPx square, lies under a header row
// and is bordered by a pixel of its far side either way, so the GPU blends across its seam. The
// header's pixel k holds tile k's Across over AcrossScale in red: a texel, not a uniform, as the
// ground's uniforms are at the edge of what an Intel GPU pushes (64 bytes more cost 1.5 ms).
const (
	DetailPx    = public.DetailPx
	DetailPitch = DetailPx + 2
	AcrossScale = 16
	MaxDetails  = public.MaxDetails
)

// the sheet the details are baked into, as the grounds read it
func init() { render.RegisterImage("GroundDetail") }

// Grounds is the WGSL the topography's grounds share, the lattice's and the meshes': the light
// on the ground as a Shading styles it, and where a detail's tile lies in the sheet Details bakes.
func Grounds() []byte { return render.Files(shaders, "shaders/grounds.wgsl") }

// The sheet of copies DetailCopies bakes holds each tile in a cell CopiesWidth by CopiesHeight, as
// many a row as the details' sheet has, the cell's copy at level n (DetailPx >> n square, n to
// CopiesLevels - 1) at x CopyX(n) and y 1, each bordered by a pixel of its far side.
const (
	CopiesLevels = 4
	CopiesWidth  = DetailPitch + DetailPx/2 + 2 + DetailPx/4 + 2 + DetailPx/8 + 2
	CopiesHeight = DetailPitch
)

// CopyX is where in its cell the copy at level n of a tile lies, inside its border.
func CopyX(n int) int {
	x := 1
	for i := range n {
		x += DetailPx>>i + 2
	}
	return x
}

type detailSheet struct {
	img    *render.Image
	copies *render.Image
	of     map[render.SpriteID]byte // the detail a sprite's kind carries, 0 none
	styled uint64
}

// Details is every styled kind's Detail baked into one sheet, DetailPx pixels a tile in a grid
// under a header row, each tile's tone scaled to a mean of a half; nil while no kind has one.
// The count says how many times it was baked anew, 0 none.
func (l *Painter) Details() (sheet *render.Image, baked uint64) {
	l.bakeDetails()
	if l.details == nil || l.details.img == nil {
		return nil, l.detailsBaked
	}
	return l.details.img, l.detailsBaked
}

// DetailCopies is every tile of the sheet Details bakes at its own size and at a half, a quarter
// and an eighth of it, each the exact mean of the one above: for a ground reading a tile far
// smaller on the screen than it is, with no mipmaps. Nil while no kind has a Detail.
func (l *Painter) DetailCopies() *render.Image {
	l.bakeDetails()
	if l.details == nil {
		return nil
	}
	return l.details.copies
}

// DetailOf is the tile in the sheet Details bakes of the detail the kind drawn from sprite
// carries, from 1; 0 none.
func (l *Painter) DetailOf(sprite render.SpriteID) byte { return l.detailOf(sprite) }

func (l *Painter) detailOf(sprite render.SpriteID) byte {
	l.bakeDetails()
	if l.details == nil {
		return 0
	}
	return l.details.of[sprite]
}

func (l *Painter) bakeDetails() {
	if l.details != nil && l.details.styled == l.styleVersion {
		return
	}
	d := &detailSheet{of: map[render.SpriteID]byte{}, styled: l.styleVersion}
	l.details = d
	if l.kinds == nil {
		return
	}
	names := make([]cell.Name, 0, len(l.styles))
	for name, s := range l.styles {
		if s.Detail.Image != nil {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool { return names[i].String() < names[j].String() })
	index := map[image.Image]byte{}
	var tiles []Detail
	for _, name := range names {
		k, ok := l.kinds.Get(name.String())
		if !ok {
			continue
		}
		detail := l.styles[name].Detail
		i, seen := index[detail.Image]
		if !seen {
			if len(tiles) == MaxDetails {
				panic("painter: more kinds with a Detail of their own than MaxDetails")
			}
			tiles = append(tiles, detail)
			i = byte(len(tiles))
			index[detail.Image] = i
		}
		d.of[k.SpriteID] = i
	}
	if len(tiles) == 0 {
		return
	}
	cols := 1
	for cols*cols < len(tiles) {
		cols++
	}
	rows := (len(tiles) + cols - 1) / cols
	w, h := cols*DetailPitch, 1+rows*DetailPitch
	pix := make([]byte, 4*w*h)
	for k, t := range tiles {
		x0, y0 := (k%cols)*DetailPitch+1, 1+(k/cols)*DetailPitch+1
		bakeTile(pix, w, x0, y0, t.Image)
		across := t.Across
		if across <= 0 {
			across = 1
		}
		o := 4 * k
		pix[o], pix[o+3] = byte(min(across/AcrossScale, 1)*255+0.5), 255
	}
	d.img = render.NewImage(w, h)
	d.img.WritePixels(pix)
	d.copies = bakeCopies(pix, w, cols, rows, len(tiles))
	l.detailsBaked++
}

// bakeCopies is the sheet DetailCopies holds of the n tiles baked in pix, stride w wide, laid
// cols a row as there
func bakeCopies(pix []byte, w, cols, rows, n int) *render.Image {
	img := render.NewImage(cols*CopiesWidth, rows*CopiesHeight)
	img.WritePixels(copiesOf(pix, w, cols, rows, n))
	return img
}

// copiesOf is the pixels of bakeCopies' sheet
func copiesOf(pix []byte, w, cols, rows, n int) []byte {
	cw, ch := cols*CopiesWidth, rows*CopiesHeight
	out := make([]byte, 4*cw*ch)
	for k := range n {
		level := make([]byte, 4*DetailPx*DetailPx)
		x0, y0 := (k%cols)*DetailPitch+1, 1+(k/cols)*DetailPitch+1
		for y := range DetailPx {
			from := 4 * ((y0+y)*w + x0)
			copy(level[4*y*DetailPx:4*(y+1)*DetailPx], pix[from:from+4*DetailPx])
		}
		cx, cy := (k%cols)*CopiesWidth, (k/cols)*CopiesHeight
		side := DetailPx
		for lv := range CopiesLevels {
			if lv > 0 {
				level, side = halved(level, side), side/2
			}
			at := func(x, y int) int {
				x, y = (x+side)%side, (y+side)%side
				return 4 * (y*side + x)
			}
			for y := -1; y <= side; y++ {
				for x := -1; x <= side; x++ {
					o := 4 * ((cy+1+y)*cw + cx + CopyX(lv) + x)
					copy(out[o:o+4], level[at(x, y):at(x, y)+4])
				}
			}
		}
	}
	return out
}

// halved is the side by side square of pixels at half its side, each the mean of four
func halved(pix []byte, side int) []byte {
	h := side / 2
	out := make([]byte, 4*h*h)
	for y := range h {
		for x := range h {
			for c := range 4 {
				sum := 0
				for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					sum += int(pix[4*((2*y+d[1])*side+2*x+d[0])+c])
				}
				out[4*(y*h+x)+c] = byte((sum + 2) / 4)
			}
		}
	}
	return out
}

// how much of a tile's own hue is kept once its mean is grey: a patch far from the mean in
// hue comes out in the mean's complement, a purple on a reddish rock
const detailChroma = 0.35

// the tile DetailPx square at (x0, y0) with its border round it, its tone scaled so each
// channel's mean is 128, so the shader's doubling leaves the kind's colour as it is far off
func bakeTile(pix []byte, stride, x0, y0 int, src image.Image) {
	tile := image.NewRGBA(image.Rect(0, 0, DetailPx, DetailPx))
	if b := src.Bounds(); b.Dx() == DetailPx && b.Dy() == DetailPx {
		draw.Draw(tile, tile.Bounds(), src, b.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(tile, tile.Bounds(), src, b, xdraw.Src, nil)
	}
	var sum [3]float64
	for i := 0; i < len(tile.Pix); i += 4 {
		for c := range sum {
			sum[c] += float64(tile.Pix[i+c])
		}
	}
	var scale [3]float64
	for c := range scale {
		mean := sum[c] / float64(DetailPx*DetailPx)
		scale[c] = 0
		if mean > 0 {
			scale[c] = 128 / mean
		}
	}
	at := func(x, y int) int {
		x, y = (x+DetailPx)%DetailPx, (y+DetailPx)%DetailPx
		return 4 * (y*DetailPx + x)
	}
	for y := -1; y <= DetailPx; y++ {
		for x := -1; x <= DetailPx; x++ {
			s, o := at(x, y), 4*((y0+y)*stride+x0+x)
			var v [3]float64
			for c := range scale {
				v[c] = float64(tile.Pix[s+c]) * scale[c]
			}
			grey := (v[0] + v[1] + v[2]) / 3
			for c := range v {
				pix[o+c] = byte(min(grey+(v[c]-grey)*detailChroma, 255) + 0.5)
			}
			pix[o+3] = 255
		}
	}
}

// Kinds is the board's own sheet of the detail each pixel's kind carries (in red, the sheet
// Details bakes), as many pixels a cell as the albedo, painted while Details has a sheet; nil
// before Surface.
func (l *Painter) Kinds() *render.Image {
	if l.albedo == nil {
		return nil
	}
	return l.albedo.kinds
}

// CellDetails is, by cell row by row, the detail the cell's kind carries, or Dressed where its
// pixels in Kinds hold more than one kind; and a count of its changes. Nil before Surface.
func (l *Painter) CellDetails() ([]byte, uint64) {
	if l.albedo == nil {
		return nil, 0
	}
	return l.albedo.cells, l.albedo.cellsAt
}
