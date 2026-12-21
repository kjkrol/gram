package painter

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"math/rand/v2"
	"sort"

	xdraw "golang.org/x/image/draw"

	"github.com/kjkrol/gram/plugins/board/cell"
	public "github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/render"
)

// Every tile of the sheet Details bakes lies in a cell CopiesWidth by CopiesHeight with its
// copies, as many cells a row as make a square: the copy at level n (DetailPx >> n square, n to
// ChainLevels - 1, the last a pixel) at CopyAt(n), each bordered by a pixel of its far side. A
// level's meshes read the first CopiesLevels of them. A tier's tiles lie one after another, and
// under the cells lies a header row heading each tier at its first tile: its tiles' side in world
// units, an f16 with its low byte in red and its high in green, in blue the tier laid over it at
// the close scale (its first tile, from 1, 0 none) and in alpha how many tiles it has, in its low
// three bits, a middle tier's hold over them (holdCode); a close tier's relief lies in the same
// row ReliefAt further on, an f16 in world units as the side, and each tile's mottle MottleAt
// further on: its mean colour over its tier's in halves (a ratio of 1 a half), the tier's Mottle
// in alpha.
// Texels, not uniforms, as the ground's uniforms are at the edge of what an Intel GPU pushes.
const (
	DetailPx     = public.DetailPx
	DetailPitch  = DetailPx + 2
	MaxDetails   = public.MaxDetails
	CopiesLevels = 4
	CopiesWidth  = DetailPitch + DetailPx/2 + 2 + DetailPx/4 + 2 + DetailPx/8 + 2
	CopiesHeight = DetailPitch
	ChainLevels  = 10
	HeaderRows   = 1
	ReliefAt     = MaxDetails
	MottleAt     = 2 * MaxDetails
	MaxVariants  = public.MaxVariants
)

// the weights a colour's brightness is taken by (Rec. 709), the lattice's ground's alike
const (
	lumaR = 0.2126
	lumaG = 0.7152
	lumaB = 0.0722
)

// the sheet the details are baked into, as the grounds read it
func init() { render.RegisterImage("GroundDetail") }

// Grounds is the WGSL the topography's grounds share, the lattice's and the meshes': the light
// on the ground as a Shading styles it, and how near a level's meshes see a detail whole.
func Grounds() []byte { return render.Files(shaders, "shaders/grounds.wgsl") }

// Sheet is the WGSL a ground or a bake reading the sheet Details bakes finds its cells and their
// headers by: its constants and its readers (shaders/sheet.wgsl).
func Sheet() []byte {
	x, y := NoiseAt()
	return append(fmt.Appendf(nil, "const detailPx: f32 = %d.0;\n"+
		"const detailCellWidth: f32 = %d.0;\n"+
		"const detailCellHeight: f32 = %d.0;\n"+
		"const detailCopiesLevels: f32 = %d.0;\n"+
		"const detailChainLevels: f32 = %d.0;\n"+
		"const noisePx: f32 = %d.0;\n"+
		"const noiseSmooth: f32 = %d.0;\n"+
		"const detailReliefAt: f32 = %d.0;\n"+
		"const detailMottleAt: f32 = %d.0;\n"+
		"const noiseAt = vec2<f32>(%d.0, %d.0);\n"+
		"const grainLow = vec4<f32>(%g, %g, %g, %g);\n"+
		"const grainHigh = vec4<f32>(%g, %g, %g, %g);\n"+
		"const grainE1 = vec3<f32>(%g, %g, %g);\n"+
		"const grainE2 = vec3<f32>(%g, %g, %g);\n",
		DetailPx, CopiesWidth, CopiesHeight, CopiesLevels, ChainLevels, NoisePx, NoiseSmooth,
		ReliefAt, MottleAt, x, y, grainALow, grainTLow, grainDLow, grainDLow, grainAHigh,
		grainTHigh, grainDHigh, grainDHigh, grainE1[0], grainE1[1], grainE1[2], grainE2[0],
		grainE2[1], grainE2[2]), render.Files(shaders, "shaders/sheet.wgsl")...)
}

// NoisePx is the side of the sheet's noise tile in texels: four noises of their own, one a
// channel, a byte a texel, the third smooth over NoiseSmooth texels and the rest from texel to
// texel, laid in the first cell beside the small copies (NoiseAt) and bordered by a texel of its
// far side, for a ground working out where its tiles lie.
const (
	NoisePx     = 64
	NoiseSmooth = 8
)

// NoiseAt is where in the sheet's first cell the noise tile lies, inside its border.
func NoiseAt() (x, y int) {
	x, y = CopyAt(ChainLevels - 1)
	return x + 12, DetailPx/2 + 3
}

// noise is the bytes of the noise tile, the same at every bake: the third channel random at
// every NoiseSmooth texels and blended smoothly between them
func noise() []byte {
	r := rand.New(rand.NewPCG(0x6772616d, 0x6e6f697365))
	out := make([]byte, 4*NoisePx*NoisePx)
	for i := range out {
		out[i] = byte(r.Uint32())
	}
	const n = NoisePx / NoiseSmooth
	var knots [n][n]float64
	for y := range n {
		for x := range n {
			knots[y][x] = r.Float64()
		}
	}
	smooth := func(f float64) float64 { return f * f * (3 - 2*f) }
	for y := range NoisePx {
		for x := range NoisePx {
			ky, kx := y/NoiseSmooth, x/NoiseSmooth
			fy := smooth(float64(y%NoiseSmooth) / NoiseSmooth)
			fx := smooth(float64(x%NoiseSmooth) / NoiseSmooth)
			at := func(dx, dy int) float64 { return knots[(ky+dy)%n][(kx+dx)%n] }
			top := at(0, 0) + (at(1, 0)-at(0, 0))*fx
			bottom := at(0, 1) + (at(1, 1)-at(0, 1))*fx
			out[4*(y*NoisePx+x)+2] = byte((top+(bottom-top)*fy)*255 + 0.5)
		}
	}
	return out
}

// layNoise lays the noise tile in the cell at the sheet's top-left, its border round it
func layNoise(pix []byte, w int) {
	n := noise()
	x0, y0 := NoiseAt()
	for y := -1; y <= NoisePx; y++ {
		for x := -1; x <= NoisePx; x++ {
			s := 4 * (((y+NoisePx)%NoisePx)*NoisePx + (x+NoisePx)%NoisePx)
			o := 4 * ((y0+y)*w + x0 + x)
			copy(pix[o:o+4], n[s:s+4])
		}
	}
}

// CopyX is where in its cell the copy at level n of a tile lies, inside its border, for n under
// CopiesLevels.
func CopyX(n int) int {
	x := 1
	for i := range n {
		x += DetailPx>>i + 2
	}
	return x
}

// CopyAt is where in its cell the copy at level n of a tile lies, inside its border: the first
// CopiesLevels in a row along the cell's top, the rest in a row under the second.
func CopyAt(n int) (x, y int) {
	if n < CopiesLevels {
		return CopyX(n), 1
	}
	x = CopyX(1)
	for i := CopiesLevels; i < n; i++ {
		x += DetailPx>>i + 2
	}
	return x, DetailPx/2 + 3
}

type detailSheet struct {
	img     *render.Image
	of      map[render.SpriteID]byte // the detail a sprite's kind carries, 0 none
	styled  uint64
	longest float32
}

// Details is every styled kind's Detail baked into one sheet, a tile with its copies a cell in
// a grid over a header row, each tile's tone scaled to a mean of a half; nil while no kind has
// one. The count says how many times it was baked anew, 0 none.
func (l *Painter) Details() (sheet *render.Image, baked uint64) {
	l.bakeDetails()
	if l.details == nil || l.details.img == nil {
		return nil, l.detailsBaked
	}
	return l.details.img, l.detailsBaked
}

// DetailSide is the longest side of the tiles Details bakes, world units; 0 without any.
func (l *Painter) DetailSide() float32 {
	l.bakeDetails()
	if l.details == nil {
		return 0
	}
	return l.details.longest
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

// a tier as the sheet holds it: its pictures in a row, each muted so much, laid so many world
// units a side, the tier laid over it at the close scale (its first tile, from 1, 0 none) and its
// side, and its relief
type sheetTier struct {
	imgs      [MaxVariants]image.Image
	muted     [MaxVariants]float32
	n         int
	side      float32
	close     byte
	closeSide float32
	relief    float32
	mottle    float32
}

// usable reports whether t has a tile to lay and a side to lay it at
func usable(t Tier) bool { return t.Side > 0 && len(t.Tiles) > 0 && t.Tiles[0].Image != nil }

// tierOf is t as the sheet holds it, the tier over it close, of side closeSide, its tiles of no
// picture left out
func tierOf(t Tier, close byte, closeSide float32) sheetTier {
	st := sheetTier{side: t.Side, close: close, closeSide: closeSide, relief: t.Relief,
		mottle: min(max(t.Mottle, 0), 1)}
	for _, tile := range t.Tiles {
		if tile.Image != nil {
			st.imgs[st.n], st.muted[st.n] = tile.Image, min(max(tile.Muted, 0), 1)
			st.n++
		}
	}
	return st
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
		if usable(s.Detail.Middle) {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool { return names[i].String() < names[j].String() })
	index := map[sheetTier]byte{}
	var tiers []sheetTier
	tiles := 0
	add := func(t sheetTier) byte {
		if i, seen := index[t]; seen {
			return i
		}
		if tiles+t.n > MaxDetails {
			panic("painter: more tiles of the kinds' Details than MaxDetails")
		}
		tiers = append(tiers, t)
		index[t] = byte(tiles + 1)
		tiles += t.n
		d.longest = max(d.longest, t.side)
		return index[t]
	}
	for _, name := range names {
		k, ok := l.kinds.Get(name.String())
		if !ok {
			continue
		}
		detail := l.styles[name].Detail
		var over byte
		if usable(detail.Close) {
			over = add(tierOf(detail.Close, 0, 0))
		}
		d.of[k.SpriteID] = add(tierOf(detail.Middle, over, detail.Close.Side))
	}
	if len(tiers) == 0 {
		return
	}
	pix, w, h := sheetOf(tiers, l.tones)
	d.img = render.NewImage(w, h)
	d.img.WritePixels(pix)
	l.detailsBaked++
}

// sheetOf is the pixels of the sheet Details bakes of tiers, w by h, as tones where tones says:
// their tiles one after another, the header of each tier at its first
func sheetOf(tiers []sheetTier, tones bool) (pix []byte, w, h int) {
	tiles := 0
	for _, t := range tiers {
		tiles += t.n
	}
	cols := 1
	for cols*cols < tiles {
		cols++
	}
	rows := (tiles + cols - 1) / cols
	w, h = cols*CopiesWidth, rows*CopiesHeight+HeaderRows
	pix = make([]byte, 4*w*h)
	layNoise(pix, w)
	k := 0
	for _, t := range tiers {
		side := half(t.side)
		o := 4 * ((h-1)*w + k)
		pix[o], pix[o+1], pix[o+2] = byte(side), byte(side>>8), t.close
		pix[o+3] = byte(t.n) | holdCode(t)<<3
		relief := half(t.relief)
		o += 4 * ReliefAt
		pix[o], pix[o+1] = byte(relief), byte(relief>>8)
		var means [MaxVariants][3]float64
		var mean [3]float64
		for v := range t.n {
			cx, cy := (k+v)%cols*CopiesWidth, (k+v)/cols*CopiesHeight
			x0, y0 := CopyAt(0)
			means[v] = bakeTile(pix, w, cx+x0, cy+y0, t.imgs[v], 1-float64(t.muted[v]), tones)
			chain(pix, w, cx, cy)
			for c := range mean {
				mean[c] += means[v][c] / float64(t.n)
			}
		}
		for v := range t.n {
			o := 4 * ((h-1)*w + MottleAt + k + v)
			for c := range mean {
				pix[o+c] = unit255(float32(means[v][c] / max(mean[c], 1e-3) / 2))
			}
			pix[o+3] = unit255(t.mottle)
		}
		k += t.n
	}
	return pix, w, h
}

// chain lays the copies of the tile baked at level 0 of the cell at (cx, cy) in pix, stride w
// wide, each the exact mean of the one above, bordered by a pixel of its far side
func chain(pix []byte, w, cx, cy int) {
	level := make([]byte, 4*DetailPx*DetailPx)
	x0, y0 := CopyAt(0)
	for y := range DetailPx {
		from := 4 * ((cy+y0+y)*w + cx + x0)
		copy(level[4*y*DetailPx:4*(y+1)*DetailPx], pix[from:from+4*DetailPx])
	}
	side := DetailPx
	for lv := 1; lv < ChainLevels; lv++ {
		level, side = halved(level, side), side/2
		at := func(x, y int) int {
			x, y = (x+side)%side, (y+side)%side
			return 4 * (y*side + x)
		}
		lx, ly := CopyAt(lv)
		for y := -1; y <= side; y++ {
			for x := -1; x <= side; x++ {
				o := 4 * ((cy+ly+y)*w + cx + lx + x)
				copy(pix[o:o+4], level[at(x, y):at(x, y)+4])
			}
		}
	}
}

// holdCode is the level, in halves, of the copy of t's tiles whose texel is half the side of the
// close tile over it, 0 to 31 (detail.wgsl's detailHoldOf): what is finer comes from the close tier
// alone
func holdCode(t sheetTier) byte {
	if t.close == 0 || t.closeSide <= 0 || t.side <= 0 {
		return 0
	}
	q := 2 * math.Log2(float64(DetailPx/2*t.closeSide/t.side))
	return byte(min(max(math.Round(q), 0), 31))
}

// half is v as an IEEE 754 half, rounded to the nearest; the greatest half past it, zero under
// the least normal one.
func half(v float32) uint16 {
	b := math.Float32bits(v)
	sign := uint16(b>>16) & 0x8000
	exp := int(b>>23&0xff) - 127 + 15
	mant := b & 0x7fffff
	switch {
	case exp >= 31:
		return sign | 0x7bff
	case exp <= 0:
		return sign
	}
	h := uint32(exp)<<10 | mant>>13
	if rest := mant & 0x1fff; rest > 0x1000 || rest == 0x1000 && h&1 == 1 {
		h++
	}
	return sign | uint16(min(h, 0x7bff))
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

// the tile DetailPx square at (x0, y0) with its border round it, chroma of its own colour kept
// round its grey: as the four numbers a lattice's ground works its colour out from (grains), or
// as tones, each channel scaled to a mean of 128, so a level's meshes doubling it leave the kind's
// colour as it is far off; it is the tile's mean colour, 0 to 1
func bakeTile(pix []byte, stride, x0, y0 int, src image.Image, chroma float64,
	tones bool) (mean [3]float64) {
	tile := image.NewRGBA(image.Rect(0, 0, DetailPx, DetailPx))
	if b := src.Bounds(); b.Dx() == DetailPx && b.Dy() == DetailPx {
		draw.Draw(tile, tile.Bounds(), src, b.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(tile, tile.Bounds(), src, b, xdraw.Src, nil)
	}
	at := func(x, y int) int {
		x, y = (x+DetailPx)%DetailPx, (y+DetailPx)%DetailPx
		return 4 * (y*DetailPx + x)
	}
	if !tones {
		grained, mean := grains(tile.Pix, chroma)
		for y := -1; y <= DetailPx; y++ {
			for x := -1; x <= DetailPx; x++ {
				s, o := at(x, y), 4*((y0+y)*stride+x0+x)
				copy(pix[o:o+4], grained[s:s+4])
			}
		}
		return mean
	}
	var sum [3]float64
	for i := 0; i < len(tile.Pix); i += 4 {
		for c := range sum {
			sum[c] += float64(tile.Pix[i+c])
		}
	}
	var scale [3]float64
	for c := range scale {
		if m := sum[c] / float64(DetailPx*DetailPx); m > 0 {
			scale[c], mean[c] = 128/m, m/255
		}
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
				pix[o+c] = byte(min(max(grey+(v[c]-grey)*chroma, 0), 255) + 0.5)
			}
			pix[o+3] = 255
		}
	}
	return mean
}

// the ranges grains keeps a texel's four numbers in, a byte each, wide of every photograph's
// tried: what falls outside clips
const (
	grainALow  = 0.0
	grainAHigh = 3.0
	grainTLow  = -1.0
	grainTHigh = 3.0
	grainDLow  = -0.3
	grainDHigh = 0.3
	// how far a tile's mean colour may lie from its grey before a pixel's share of it is told by
	// how much of it the pixel carries rather than by its brightness: a grey mean's colour is no
	// guide
	grainGrey = 0.03
)

// the basis grains tells a texel's colour of its own in: orthonormal, of no brightness
var grainE1, grainE2 = grainBasis()

func grainBasis() (e1, e2 [3]float64) {
	w := [3]float64{lumaR, lumaG, lumaB}
	e1 = [3]float64{w[1], -w[0], 0}
	e2 = [3]float64{w[1]*e1[2] - w[2]*e1[1], w[2]*e1[0] - w[0]*e1[2], w[0]*e1[1] - w[1]*e1[0]}
	for _, e := range []*[3]float64{&e1, &e2} {
		n := math.Sqrt(e[0]*e[0] + e[1]*e[1] + e[2]*e[2])
		e[0], e[1], e[2] = e[0]/n, e[1]/n, e[2]/n
	}
	return e1, e2
}

// grains is the RGBA pixels of a lattice's tile from the picture's, chroma of each pixel's own
// colour kept round its grey: the four numbers its colour over ground of colour k is worked out
// from, A·L(k) + t·(k − L(k)) + d1·e1 + d2·e2 (L a colour's brightness), A its brightness over
// the tile's mean's, t how much of the mean's colour it carries, d1 and d2 its own colour beyond
// that; over the tile's own mean they give the picture back. Its second is that mean, 0 to 1.
func grains(src []byte, chroma float64) ([]byte, [3]float64) {
	n := len(src) / 4
	px := make([][3]float64, n)
	var m [3]float64
	for i := range px {
		var v [3]float64
		for c := range v {
			v[c] = float64(src[4*i+c]) / 255
		}
		grey := lumaR*v[0] + lumaG*v[1] + lumaB*v[2]
		for c := range v {
			px[i][c] = grey + (v[c]-grey)*chroma
			m[c] += px[i][c] / float64(n)
		}
	}
	lm := max(lumaR*m[0]+lumaG*m[1]+lumaB*m[2], 1e-3)
	tint := [3]float64{m[0] - lm, m[1] - lm, m[2] - lm}
	t2 := tint[0]*tint[0] + tint[1]*tint[1] + tint[2]*tint[2]
	share := t2 / (t2 + grainGrey*grainGrey)
	byteOf := func(v, lo, hi float64) byte { return byte(min(max((v-lo)/(hi-lo), 0), 1)*255 + 0.5) }
	out := make([]byte, len(src))
	for i, p := range px {
		lp := lumaR*p[0] + lumaG*p[1] + lumaB*p[2]
		c := [3]float64{p[0] - lp, p[1] - lp, p[2] - lp}
		t := lp / lm
		if t2 > 0 {
			t += ((c[0]*tint[0]+c[1]*tint[1]+c[2]*tint[2])/t2 - t) * share
		}
		d := [3]float64{c[0] - t*tint[0], c[1] - t*tint[1], c[2] - t*tint[2]}
		d1 := d[0]*grainE1[0] + d[1]*grainE1[1] + d[2]*grainE1[2]
		d2 := d[0]*grainE2[0] + d[1]*grainE2[1] + d[2]*grainE2[2]
		out[4*i] = byteOf(lp/lm, grainALow, grainAHigh)
		out[4*i+1] = byteOf(t, grainTLow, grainTHigh)
		out[4*i+2] = byteOf(d1, grainDLow, grainDHigh)
		out[4*i+3] = byteOf(d2, grainDLow, grainDHigh)
	}
	return out, m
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
