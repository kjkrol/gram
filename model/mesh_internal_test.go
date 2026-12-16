package model

import (
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// modelOf is the model of a file of the reader's, made in Blender
func modelOf(t *testing.T, name string) Mesh {
	t.Helper()
	data, err := os.ReadFile("internal/gltf/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMesh_ReadFromBlenderHeadsTheWayItsFrontLooksOnItsFoot(t *testing.T) {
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

// flat is a model of the squares given, lying level a unit over the foot: each from its
// corner, a unit a side, in the image of its number, painted from uv on
func flat(images []image.Image, uv [][2]float32, corners ...[2]float32) Mesh {
	var m Mesh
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

// painted is the pixel of the mesh's image each of its triangles is painted from at its middle
func painted(m Buffers) []color.NRGBA {
	var out []color.NRGBA
	for t := 0; t+2 < len(m.Indices); t += 3 {
		var u, v float32
		for _, i := range m.Indices[t : t+3] {
			u += math.Float32frombits(m.Vertices[VertexWords*i+4]) / 3
			v += math.Float32frombits(m.Vertices[VertexWords*i+5]) / 3
		}
		x := min(int(u*float32(m.Width)), m.Width-1)
		y := min(int(v*float32(m.Height)), m.Height-1)
		at := 4 * (y*m.Width + x)
		out = append(out, color.NRGBA{R: m.Pixels[at], G: m.Pixels[at+1], B: m.Pixels[at+2],
			A: m.Pixels[at+3]})
	}
	return out
}

func TestMesh_SeveralImagesLieOnOneSheetEachPaintingItsOwnTriangles(t *testing.T) {
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	// the second square is painted from three squares of its image on: moved in whole
	m := flat([]image.Image{plain(red), plain(blue)}, [][2]float32{{0.25, 0.25}, {3.25, -1.75}},
		[2]float32{-1, -0.5}, [2]float32{0, -0.5})
	mesh, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if got := painted(mesh); len(got) != 4 || got[0] != red || got[1] != red || got[2] != blue ||
		got[3] != blue {
		t.Errorf("the triangles are painted %v: the first square's from the red image, the "+
			"second's from the blue", got)
	}
	across := flat([]image.Image{plain(red), plain(blue)}, [][2]float32{{0.25, 0.25}, {0.8, 0}},
		[2]float32{-1, -0.5}, [2]float32{0, -0.5})
	across.mesh.Vertices[5].UV[0] = 2.5
	if _, err := across.Buffers(); err == nil || !strings.Contains(err.Error(), "several images") {
		t.Errorf("a triangle painted across more than its image was taken with %v", err)
	}
}

func TestMesh_AVertexSaysTheAlphaItsImageIsCutOutUnder(t *testing.T) {
	m := flat([]image.Image{plain(color.NRGBA{G: 255, A: 255})}, [][2]float32{{0.25, 0.25}},
		[2]float32{-0.5, -0.5})
	for i := range m.mesh.Vertices {
		m.mesh.Vertices[i].Cut = 0.5
	}
	mesh, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(mesh.Vertices); i += VertexWords {
		flags := mesh.Vertices[i+6] >> 24
		if flags&modelTextured == 0 || flags>>modelCutShift != 16 {
			t.Fatalf("a vertex's flags are %b: painted from its image and cut under 16 of 31",
				flags)
		}
	}
}

func TestMesh_ToldInBoxesItStandsALevelABoxWithinItsSize(t *testing.T) {
	boxes := modelOf(t, "box.glb").Boxes()
	if len(boxes.Parts) != modelSlabs || boxes.Tall != 1 ||
		math.Abs(float64(boxes.TopAt()-0.5)) > 1e-3 {
		t.Errorf("the box of a metre is told in %d boxes, %v tall, showing from above about "+
			"%v: a box a level, its middle", len(boxes.Parts), boxes.Tall, boxes.TopAt())
	}
	for _, p := range boxes.Parts {
		if p.Shape != Box || math.Abs(float64(p.Wide-1)) > 1e-3 ||
			math.Abs(float64(p.Tip-1)) > 1e-3 {
			t.Fatalf("a level of it is %+v: a box a metre across either way", p)
		}
	}
}

func TestMesh_FarOffIsItsColoursByHowLargeEachIs(t *testing.T) {
	if c := modelOf(t, "box.glb").Mean(); c != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("the red box is %v far off", c)
	}
	// a file's half of the light is 188 of a picture's 255
	post := modelOf(t, "post.glb").Mean()
	if post.R < 150 || post.R > 200 || post.B < 150 || post.G < post.B {
		t.Errorf("the post is %v far off: mostly its grey, a little of its fruit and its cap",
			post)
	}
}

func TestMesh_AWayOutFoldedIntoAWordIsReadBackWithinAThousandth(t *testing.T) {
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

func TestMesh_AnImagesSurfaceAndGlowLieWhereItsColoursDoOnSheetsOfTheirOwn(t *testing.T) {
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	m := flat([]image.Image{plain(red), plain(blue)}, [][2]float32{{0.25, 0.25}, {0.25, 0.25}},
		[2]float32{-1, -0.5}, [2]float32{0, -0.5})
	// the second image's surface leans half across at twice the bend, half rough, a quarter
	// of metal, and glows half as bright as its image is
	lean := float32(0.5)
	up := float32(math.Sqrt(1 - 0.25))
	m.mesh.Surfaces = []gltf.Surface{{}, {
		Normal: plain(color.NRGBA{R: uint8(lean*127 + 128), G: 128, B: uint8(up*127 + 128),
			A: 255}),
		Bend:   2,
		Rough:  plain(color.NRGBA{G: 128, B: 64, A: 255}),
		Glow:   plain(color.NRGBA{R: 200, G: 100, A: 255}),
		GlowBy: [3]float32{1, 1, 1},
	}}
	for i := range m.mesh.Vertices {
		m.mesh.Vertices[i].Gloss, m.mesh.Vertices[i].Metal = 0.2, 1
	}
	mesh, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if len(mesh.Surface) != len(mesh.Pixels) || len(mesh.Glow) != len(mesh.Pixels) {
		t.Fatalf("a surface of %d bytes and a glow of %d beside %d of colours: as large each",
			len(mesh.Surface), len(mesh.Glow), len(mesh.Pixels))
	}
	at := func(tri int) int {
		var u, v float32
		for _, i := range mesh.Indices[3*tri : 3*tri+3] {
			u += math.Float32frombits(mesh.Vertices[VertexWords*i+4]) / 3
			v += math.Float32frombits(mesh.Vertices[VertexWords*i+5]) / 3
		}
		return 4 * (int(v*float32(mesh.Height))*mesh.Width + int(u*float32(mesh.Width)))
	}
	first, second := at(0), at(2)
	if got := [4]byte(mesh.Surface[first : first+4]); got != [4]byte{128, 128, 255, 255} {
		t.Errorf("under the first image the surface is %v: unbent, as its vertices say", got)
	}
	if got := [3]byte(mesh.Glow[first : first+3]); got != [3]byte{} {
		t.Errorf("under the first image the glow is %v: none", got)
	}
	// bent twice as far and told a unit long again: (1, 0, 0.866) is 0.756 across
	long := math.Sqrt(1 + float64(up*up))
	want := uint8(1/long*127 + 128.5)
	got := mesh.Surface[second : second+4]
	if d := int(got[0]) - int(want); d < -2 || d > 2 || got[1] != 128 || got[2] != 128 ||
		got[3] != 64 {
		t.Errorf("under the second image the surface is %v: %d across, unbent down, its "+
			"roughness's green and its metal's blue", got, want)
	}
	if got := [3]byte(mesh.Glow[second : second+3]); got != [3]byte{200, 100, 0} {
		t.Errorf("under the second image the glow is %v: its image's", got)
	}
	for tri, flags := range map[int]uint32{0: 0, 2: modelSurfaced | modelGlows} {
		last := mesh.Vertices[VertexWords*mesh.Indices[3*tri]+9]
		if last&0xff != 51 || last>>8&0xff != 255 || last>>24 != flags {
			t.Errorf("the last word of a corner of the triangle %d is %#x: a gloss of 51, a "+
				"metal of 255 and the bits %d over them", tri, last, flags)
		}
	}
	if !m.Shines() {
		t.Error("a mesh with a glow's image does not shine")
	}
}

func TestMesh_AMaterialMarkedSaysSoAtItsVerticesAndTakesTheMarksColourFarOff(t *testing.T) {
	box := modelOf(t, "box.glb")
	if box.Marks() {
		t.Fatal("a mesh as it is read marks nothing")
	}
	marked := box.Marked("red")
	if !marked.Marks() || box.Marks() {
		t.Fatal("marking a material marks the mesh returned and no other")
	}
	mesh, err := marked.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(mesh.Vertices); i += VertexWords {
		if mesh.Vertices[i+9]>>24&modelMarked == 0 {
			t.Fatalf("a vertex of the marked material says %b over its gloss",
				mesh.Vertices[i+9]>>24)
		}
	}
	// of no image, it is the mark's colour all over: red in half a red
	if c := marked.MeanIn(color.RGBA{R: 128, G: 255, B: 255, A: 255}); c.R < 126 || c.R > 130 ||
		c.G != 0 {
		t.Errorf("marked and painted half a red it is %v far off", c)
	}
	// an image's alpha is how much of a pixel is its own: a quarter here, the rest the mark's
	m := flat([]image.Image{plain(color.NRGBA{R: 200, G: 200, B: 200, A: 64})},
		[][2]float32{{0.25, 0.25}}, [2]float32{-0.5, -0.5})
	for i := range m.mesh.Vertices {
		m.mesh.Vertices[i].Marked = true
	}
	if c := m.MeanIn(color.RGBA{B: 255, A: 255}); c.R < 48 || c.R > 52 || c.B < 198 {
		t.Errorf("a grey a quarter its own, washed blue, is %v far off; want a red of 50", c)
	}
	defer func() {
		if recover() == nil {
			t.Error("a material the file has none of was marked")
		}
	}()
	box.Marked("blue")
}

func TestStraight_AClearPixelKeepsItsColours(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 0, color.NRGBA{R: 200, G: 100, B: 50})
	if c := straight(img, modelImage).NRGBAAt(1, 0); c != (color.NRGBA{R: 200, G: 100, B: 50}) {
		t.Errorf("a clear pixel of 200, 100, 50 is read %v: a mark's share needs its colours", c)
	}
}
