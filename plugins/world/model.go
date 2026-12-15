package world

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/world/internal/gltf"
	"github.com/kjkrol/gram/render"
)

// Model is a kind's shape as a mesh read from a glTF file (ReadModel), in world units off the
// middle of its foot: X the way it heads, Y deep and Z up. A view in relief stands it whole near
// the camera and as a card of it further off, as a Body is stood (Atlas.AddModel).
type Model struct {
	mesh gltf.Mesh
}

// Meshed is a model as a Look stands it whole: its Vertices, seven words each (model.wgsl),
// the Indices of its triangles and the Image they are painted from.
type Meshed struct {
	Vertices *render.Vertices
	Indices  *render.Indices
	Image    *render.Image
}

// ModelWords is how many 32-bit words a vertex of a Meshed is.
const ModelWords = 7

// modelImage is the most pixels a side an image a model is painted from keeps; modelSlabs the
// levels a model is told in to say how it lies under an eye looking down
const (
	modelImage = 1024
	modelSlabs = 8
)

// the bits over a vertex's colour (model.wgsl): it shines, it is painted from the image, from
// the image's nearest pixel, and from the fourth up the alpha it is cut out under, in 31sts
const (
	modelEmits    = 1
	modelTextured = 2
	modelNearest  = 4
	modelCutShift = 3
	modelCuts     = 31
)

var modelShotShader = render.NewMeshShaderWith("world's model shot",
	render.Files(shaders, "shaders/shot.wgsl", "shaders/model_shot.wgsl"), []render.Uniform{
		{Name: "ShotBody", Size: 4},
		{Name: "ShotFrom", Size: 4},
	}).Vertexed(ModelWords)

var _ = render.RegisterMaterials(render.Files(shaders, "shaders/model.wgsl"), nil)

// ReadModel is the model of a glTF 2.0 file kept whole in one .glb, as Blender exports it: a
// metre of the file a world unit, its front, which looks out of Blender's front view, the way
// the model heads, its up up, and its origin the middle of its foot.
func ReadModel(glb []byte) (Model, error) {
	mesh, err := gltf.Read(glb)
	if err != nil {
		return Model{}, err
	}
	// the file's y is up and its z its front; the world's y runs south, so its frame is the
	// other hand's
	turned := func(v [3]float32) [3]float32 { return [3]float32{v[2], -v[0], v[1]} }
	for i, v := range mesh.Vertices {
		mesh.Vertices[i].At, mesh.Vertices[i].Out = turned(v.At), turned(v.Out)
	}
	return Model{mesh: *mesh}, nil
}

// MustModel is ReadModel for a file a game ships: it panics where the file is not read.
func MustModel(glb []byte) Model {
	m, err := ReadModel(glb)
	if err != nil {
		panic(err)
	}
	return m
}

// Scaled is the model by times as large: a game's world units a metre.
func (m Model) Scaled(by float32) Model {
	return m.moved(func(at [3]float32) [3]float32 {
		return [3]float32{at[0] * by, at[1] * by, at[2] * by}
	})
}

// Footed is the model stood on the middle of its foot: its lowest point on the level, the
// middle of what it covers at its origin. For a model whose maker put its origin elsewhere.
func (m Model) Footed() Model {
	low, high := m.bounds()
	return m.moved(func(at [3]float32) [3]float32 {
		return [3]float32{at[0] - (low[0]+high[0])/2, at[1] - (low[1]+high[1])/2, at[2] - low[2]}
	})
}

// Size is how wide a box about the model's foot holds it turned any way, and how tall it
// stands over its foot.
func (m Model) Size() (wide, tall float32) {
	for _, v := range m.mesh.Vertices {
		wide = max(wide, 2*f32.Hypot(v.At[0], v.At[1]))
		tall = max(tall, v.At[2])
	}
	return wide, tall
}

// Triangles is how many triangles the model is drawn in, whole.
func (m Model) Triangles() int { return len(m.mesh.Indices) / 3 }

func (m Model) moved(to func([3]float32) [3]float32) Model {
	out := Model{mesh: gltf.Mesh{
		Vertices: make([]gltf.Vertex, len(m.mesh.Vertices)),
		Indices:  m.mesh.Indices,
		Images:   m.mesh.Images,
	}}
	for i, v := range m.mesh.Vertices {
		v.At = to(v.At)
		out.mesh.Vertices[i] = v
	}
	return out
}

func (m Model) bounds() (low, high [3]float32) {
	low = [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	high = [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, v := range m.mesh.Vertices {
		for k := range 3 {
			low[k], high[k] = min(low[k], v.At[k]), max(high[k], v.At[k])
		}
	}
	return low, high
}

// AddModel takes m on as of's own, as AddBody takes a Body: a view in relief stands it whole
// near the camera and as a card of it beyond, a view from above draws it photographed from
// above. Its sprite, size x size, is the model photographed from the side, a cutout.
func (a *Atlas) AddModel(of render.Sprited, size int, m Model) Slot {
	id := of.SpriteID()
	wide, tall := m.Size()
	if m.Triangles() == 0 || wide <= 0 || tall <= 0 {
		panic(fmt.Sprintf("world: the model of sprite %d has no triangle over its foot", id))
	}
	meshed, err := m.meshed()
	if err != nil {
		panic(fmt.Sprintf("world: the model of sprite %d: %v", id, err))
	}
	stand := m.stand(wide, tall)
	b := &Bodied{
		Row:       -1,
		Wide:      wide,
		Tall:      tall,
		Elevation: bodyElevation,
		Margin:    wide / 2 * float32(math.Tan(bodyElevation)),
		TopAt:     stand.topAt(),
		Mesh:      meshed,
		steep:     stand.steep(bodyElevation),
	}
	for _, i := range m.mesh.Indices {
		b.Shines = b.Shines || m.mesh.Vertices[i].Emits
	}
	a.bodied[id] = b
	a.cutout[id] = true
	a.photographs(of, size, b)
	a.owns = append(a.owns, owned{id: id, size: size, draw: render.Diamond(m.mean())})
	return Slot{a: a, id: id, size: size}
}

// stand is a body of boxes standing where the model does, a box a level of it: what tells
// how the model lies under an eye looking down, as a Body's parts tell of it
func (m Model) stand(wide, tall float32) Body {
	type slab struct {
		low, high [2]float32
		any       bool
	}
	var slabs [modelSlabs]slab
	in := func(z float32) int {
		return min(max(int(z/tall*modelSlabs), 0), modelSlabs-1)
	}
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		var c [3][3]float32
		for k := range 3 {
			c[k] = m.mesh.Vertices[m.mesh.Indices[t+k]].At
		}
		from := in(min(c[0][2], c[1][2], c[2][2]))
		to := in(max(c[0][2], c[1][2], c[2][2]))
		for s := from; s <= to; s++ {
			for _, at := range c {
				for k := range 2 {
					if !slabs[s].any {
						slabs[s].low[k], slabs[s].high[k] = at[k], at[k]
						continue
					}
					slabs[s].low[k] = min(slabs[s].low[k], at[k])
					slabs[s].high[k] = max(slabs[s].high[k], at[k])
				}
				slabs[s].any = true
			}
		}
	}
	out := Body{Wide: wide, Tall: tall}
	for s, sl := range slabs {
		if !sl.any {
			continue
		}
		x, y := (sl.low[0]+sl.high[0])/2, (sl.low[1]+sl.high[1])/2
		thin := f32.Eps(wide)
		out.Parts = append(out.Parts, Part{
			Shape: Box,
			From:  [3]float32{x, y, tall * float32(s) / modelSlabs},
			To:    [3]float32{x, y, tall * float32(s+1) / modelSlabs},
			Wide:  max(sl.high[0]-sl.low[0], thin),
			Tip:   max(sl.high[1]-sl.low[1], thin),
		})
	}
	return out
}

// mean is the colour the model is far off: its triangles' colours, each by how large it is
// and by what its image holds
func (m Model) mean() color.RGBA {
	tints := make([][3]float64, len(m.mesh.Images))
	for i, img := range m.mesh.Images {
		pix := straight(img, modelImage)
		var sum [3]float64
		var all float64
		for p := 0; p < len(pix.Pix); p += 4 {
			alpha := float64(pix.Pix[p+3])
			for k := range 3 {
				sum[k] += float64(pix.Pix[p+k]) / 255 * alpha
			}
			all += alpha
		}
		tints[i] = [3]float64{1, 1, 1}
		if all > 0 {
			tints[i] = [3]float64{sum[0] / all, sum[1] / all, sum[2] / all}
		}
	}
	var sum [3]float64
	var all float64
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		a := m.mesh.Vertices[m.mesh.Indices[t]]
		b := m.mesh.Vertices[m.mesh.Indices[t+1]]
		c := m.mesh.Vertices[m.mesh.Indices[t+2]]
		u := [3]float64{float64(b.At[0] - a.At[0]), float64(b.At[1] - a.At[1]),
			float64(b.At[2] - a.At[2])}
		v := [3]float64{float64(c.At[0] - a.At[0]), float64(c.At[1] - a.At[1]),
			float64(c.At[2] - a.At[2])}
		area := math.Sqrt(sq(u[1]*v[2]-u[2]*v[1])+sq(u[2]*v[0]-u[0]*v[2])+
			sq(u[0]*v[1]-u[1]*v[0])) / 2
		for k := range 3 {
			shade := float64(encoded(a.Colour[k])) / 255
			if a.Image >= 0 {
				shade *= tints[a.Image][k]
			}
			sum[k] += area * shade
		}
		all += area
	}
	if all == 0 {
		return color.RGBA{}
	}
	return color.RGBA{R: uint8(sum[0] / all * 255), G: uint8(sum[1] / all * 255),
		B: uint8(sum[2] / all * 255), A: 255}
}

func sq(v float64) float64 { return v * v }

// encoded is a share of light as a colour's byte holds it: a file's colours count light, a
// picture's bytes what the eye takes as even steps (sRGB)
func encoded(share float32) uint8 {
	c := float64(min(max(share, 0), 1))
	if c <= 0.0031308 {
		c *= 12.92
	} else {
		c = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(c*255 + 0.5)
}

// straight is img with its alpha apart from its colours, no more than most pixels a side: a
// larger one is told in means of squares of its pixels
func straight(img image.Image, most int) *image.NRGBA {
	b := img.Bounds()
	full := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(full, full.Bounds(), img, b.Min, draw.Src)
	by := (max(b.Dx(), b.Dy()) + most - 1) / most
	if by <= 1 {
		return full
	}
	out := image.NewNRGBA(image.Rect(0, 0, max(b.Dx()/by, 1), max(b.Dy()/by, 1)))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [4]int
			var n int
			for sy := y * by; sy < min((y+1)*by, b.Dy()); sy++ {
				for sx := x * by; sx < min((x+1)*by, b.Dx()); sx++ {
					at := full.PixOffset(sx, sy)
					for k := range 4 {
						sum[k] += int(full.Pix[at+k])
					}
					n++
				}
			}
			at := out.PixOffset(x, y)
			for k := range 4 {
				out.Pix[at+k] = uint8(sum[k] / n)
			}
		}
	}
	return out
}

// modelPad is how many pixels of its own edge lie round an image laid among others on a
// model's sheet, so none is blended into its neighbour
const modelPad = 2

// sheet is the one image the model is painted from, its alpha apart from its colours, w by h,
// and where each of its images lies on it, in shares of it: origin and size. One image is the
// sheet whole; several lie side by side in rows.
func (m Model) sheet() (pix []byte, w, h int, at [][4]float32) {
	switch len(m.mesh.Images) {
	case 0:
		return []byte{255, 255, 255, 255}, 1, 1, nil
	case 1:
		one := straight(m.mesh.Images[0], modelImage)
		return one.Pix, one.Rect.Dx(), one.Rect.Dy(), [][4]float32{{0, 0, 1, 1}}
	}
	parts := make([]*image.NRGBA, len(m.mesh.Images))
	var area, widest int
	for i, img := range m.mesh.Images {
		parts[i] = straight(img, modelImage)
		pw, ph := parts[i].Rect.Dx()+2*modelPad, parts[i].Rect.Dy()+2*modelPad
		area += pw * ph
		widest = max(widest, pw)
	}
	w = max(widest, int(math.Ceil(math.Sqrt(float64(area)))))
	places := make([]image.Point, len(parts))
	var x, y, row int
	for i, p := range parts {
		pw, ph := p.Rect.Dx()+2*modelPad, p.Rect.Dy()+2*modelPad
		if x+pw > w {
			x, y, row = 0, y+row, 0
		}
		places[i] = image.Pt(x+modelPad, y+modelPad)
		x, row = x+pw, max(row, ph)
	}
	h = y + row
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	at = make([][4]float32, len(parts))
	for i, p := range parts {
		pw, ph := p.Rect.Dx(), p.Rect.Dy()
		for dy := -modelPad; dy < ph+modelPad; dy++ {
			for dx := -modelPad; dx < pw+modelPad; dx++ {
				from := p.PixOffset(min(max(dx, 0), pw-1), min(max(dy, 0), ph-1))
				to := sheet.PixOffset(places[i].X+dx, places[i].Y+dy)
				copy(sheet.Pix[to:to+4], p.Pix[from:from+4])
			}
		}
		at[i] = [4]float32{float32(places[i].X) / float32(w), float32(places[i].Y) / float32(h),
			float32(pw) / float32(w), float32(ph) / float32(h)}
	}
	return sheet.Pix, w, h, at
}

// meshed is the model as the GPU keeps it: its vertices in words, its triangles and its sheet
func (m Model) meshed() (*Meshed, error) {
	pix, w, h, at := m.sheet()
	words, indices, err := m.words(at)
	if err != nil {
		return nil, err
	}
	img := render.NewImage(w, h)
	img.WritePixels(pix)
	return &Meshed{
		Vertices: render.NewVertices(words),
		Indices:  render.NewIndices(indices),
		Image:    img,
	}, nil
}

// words are the model's vertices as its shaders read them and its triangles' indices into
// them, its images lying on its sheet as at says. On a sheet of several images a triangle is
// read within its image's own square: one painted from past it is moved in whole, and a
// vertex two triangles read a square apart is told twice.
func (m Model) words(at [][4]float32) ([]uint32, []uint32, error) {
	type told struct {
		vertex uint32
		shift  [2]float32
	}
	var words, indices []uint32
	kept := map[told]uint32{}
	put := func(v gltf.Vertex, shift [2]float32, i uint32) uint32 {
		key := told{vertex: i, shift: shift}
		if n, ok := kept[key]; ok {
			return n
		}
		uv := v.UV
		flags := uint32(0)
		if v.Emits {
			flags |= modelEmits
		}
		if v.Image >= 0 {
			flags |= modelTextured
			cut := v.Cut
			if v.Colour[3] > 0 {
				cut /= v.Colour[3]
			}
			flags |= uint32(min(max(cut, 0), 1)*modelCuts+0.5) << modelCutShift
			if v.Nearest {
				flags |= modelNearest
			}
			if len(at) > 1 {
				r := at[v.Image]
				uv = [2]float32{r[0] + (uv[0]-shift[0])*r[2], r[1] + (uv[1]-shift[1])*r[3]}
			}
		}
		n := uint32(len(words) / ModelWords)
		words = append(words,
			math.Float32bits(v.At[0]), math.Float32bits(v.At[1]), math.Float32bits(v.At[2]),
			folded(v.Out),
			math.Float32bits(uv[0]), math.Float32bits(uv[1]),
			uint32(encoded(v.Colour[0]))|uint32(encoded(v.Colour[1]))<<8|
				uint32(encoded(v.Colour[2]))<<16|flags<<24)
		kept[key] = n
		return n
	}
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		var c [3]gltf.Vertex
		for k := range 3 {
			c[k] = m.mesh.Vertices[m.mesh.Indices[t+k]]
		}
		// unpainted from an image and under its cut, a triangle shows nowhere
		if c[0].Image < 0 && c[0].Cut > 0 && c[0].Colour[3] < c[0].Cut {
			continue
		}
		var shift [2]float32
		if c[0].Image >= 0 && len(at) > 1 {
			for k := range 2 {
				low := min(c[0].UV[k], c[1].UV[k], c[2].UV[k])
				high := max(c[0].UV[k], c[1].UV[k], c[2].UV[k])
				shift[k] = f32.Floor(low + f32.Eps(1))
				if high-shift[k] > 1+1e-3 {
					return nil, nil, errors.New("a triangle is painted across more than its " +
						"image whole, which a model of several images cannot be: paint it " +
						"from one image, or within each")
				}
			}
		}
		for k := range 3 {
			indices = append(indices, put(c[k], shift, m.mesh.Indices[t+k]))
		}
	}
	if len(indices) == 0 {
		return nil, nil, errors.New("nothing of it shows")
	}
	return words, indices, nil
}

// folded is the way out of a surface in a word (model.wgsl's modelOut): a point of an
// octahedron folded flat, sixteen bits each way
func folded(n [3]float32) uint32 {
	sum := f32.Abs(n[0]) + f32.Abs(n[1]) + f32.Abs(n[2])
	if sum == 0 {
		n, sum = [3]float32{0, 0, 1}, 1
	}
	x, y := n[0]/sum, n[1]/sum
	if n[2] < 0 {
		sign := func(v float32) float32 {
			if v < 0 {
				return -1
			}
			return 1
		}
		x, y = (1-f32.Abs(y))*sign(x), (1-f32.Abs(x))*sign(y)
	}
	word := func(v float32) uint32 { return uint32((v*0.5+0.5)*65535 + 0.5) }
	return word(x) | word(y)<<16
}
