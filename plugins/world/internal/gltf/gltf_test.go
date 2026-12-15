package gltf_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/kjkrol/gram/plugins/world/internal/gltf"
)

func read(t *testing.T, name string) *gltf.Mesh {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := gltf.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// bounds are the lowest and the highest the vertices keep lie, and of those in the colour c
func bounds(m *gltf.Mesh, keep func(gltf.Vertex) bool) (low, high [3]float32) {
	low = [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	high = [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, v := range m.Vertices {
		if keep != nil && !keep(v) {
			continue
		}
		for k := range 3 {
			low[k], high[k] = min(low[k], v.At[k]), max(high[k], v.At[k])
		}
	}
	return low, high
}

func near(a, b [3]float32) bool {
	for k := range 3 {
		if math.Abs(float64(a[k]-b[k])) > 1e-4 {
			return false
		}
	}
	return true
}

func TestRead_ABoxFromBlenderIsItsTwelveTrianglesInItsColour(t *testing.T) {
	m := read(t, "box.glb")
	if len(m.Indices) != 36 || len(m.Vertices) != 24 {
		t.Fatalf("%d indices of %d vertices, 36 of 24 a box has", len(m.Indices), len(m.Vertices))
	}
	low, high := bounds(m, nil)
	if !near(low, [3]float32{-0.5, 0, -0.5}) || !near(high, [3]float32{0.5, 1, 0.5}) {
		t.Fatalf("the box lies from %v to %v: a metre a side on the origin, y up, it was made",
			low, high)
	}
	for i, v := range m.Vertices {
		if v.Colour != [4]float32{1, 0, 0, 1} || v.Image != -1 || v.Emits || v.Cut != 0 {
			t.Fatalf("vertex %d is %+v: plain red it was painted", i, v)
		}
		long := v.Out[0]*v.Out[0] + v.Out[1]*v.Out[1] + v.Out[2]*v.Out[2]
		if math.Abs(float64(long-1)) > 1e-4 {
			t.Fatalf("vertex %d faces %v, no unit way out", i, v.Out)
		}
	}
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Vertices[m.Indices[i]], m.Vertices[m.Indices[i+1]], m.Vertices[m.Indices[i+2]]
		mid := [3]float32{(a.At[0] + b.At[0] + c.At[0]) / 3, (a.At[1]+b.At[1]+c.At[1])/3 - 0.5,
			(a.At[2] + b.At[2] + c.At[2]) / 3}
		if a.Out[0]*mid[0]+a.Out[1]*mid[1]+a.Out[2]*mid[2] <= 0 {
			t.Fatalf("triangle %d faces %v at %v: into the box", i/3, a.Out, mid)
		}
	}
}

func TestRead_WhatIsBeforeAModelLiesTowardZAndWhatShinesIsTold(t *testing.T) {
	m := read(t, "post.glb")
	green := func(v gltf.Vertex) bool { return v.Colour == [4]float32{0, 1, 0, 1} }
	low, high := bounds(m, green)
	if !near(low, [3]float32{-0.1, 0.9, 0.5}) || !near(high, [3]float32{0.1, 1.1, 0.7}) {
		t.Fatalf("the fruit lies from %v to %v: before the post, toward z, a metre up", low, high)
	}
	var shining, dull int
	for _, v := range m.Vertices {
		if v.Emits {
			shining++
			if v.At[1] < 1.99 {
				t.Fatalf("a vertex at %v shines: the cap alone, over two metres, does", v.At)
			}
		} else {
			dull++
		}
	}
	if shining != 24 || dull != 48 {
		t.Fatalf("%d vertices shine and %d do not: the cap's 24 of 72", shining, dull)
	}
}

func TestRead_ANodesPlaceCountsWithItsParents(t *testing.T) {
	m := read(t, "nodes.glb")
	low, high := bounds(m, nil)
	// in Blender: a box 2 x 1 x 1 at (1, 0, 0.5) under a parent at (2, 0, 0) turned a quarter
	// about z and half the size: from (1.75, 0, 0) to (2.25, 1, 0.5) there, y up here
	if !near(low, [3]float32{1.75, 0, -1}) || !near(high, [3]float32{2.25, 0.5, 0}) {
		t.Fatalf("the arm lies from %v to %v", low, high)
	}
	for i, v := range m.Vertices {
		axes := 0
		for k := range 3 {
			if math.Abs(math.Abs(float64(v.Out[k]))-1) < 1e-4 {
				axes++
			}
		}
		if axes != 1 {
			t.Fatalf("vertex %d faces %v: along an axis a turned box's side still faces", i, v.Out)
		}
	}
}

func TestRead_ATexturedBoxKeepsItsImageAndWhereItIsReadOn(t *testing.T) {
	m := read(t, "textured.glb")
	if len(m.Images) != 1 || m.Images[0].Bounds().Dx() != 2 || m.Images[0].Bounds().Dy() != 2 {
		t.Fatalf("%d images: the one of 2 x 2 it was painted from", len(m.Images))
	}
	for i, v := range m.Vertices {
		if v.Image != 0 || !v.Nearest || v.UV[0] < 0 || v.UV[0] > 1 || v.UV[1] < 0 ||
			v.UV[1] > 1 {
			t.Fatalf("vertex %d reads the image %d at %v, by its nearest pixel %v: the one "+
				"image, within it, by the nearest as Blender was told", i, v.Image, v.UV,
				v.Nearest)
		}
	}
}

// glb is a .glb of the document doc and the data bin
func glb(t *testing.T, doc map[string]any, bin []byte) []byte {
	t.Helper()
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(12+8+len(text)+8+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(text)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, text...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	return append(out, bin...)
}

// triangle is a document of one triangle, level, with no normals and no indices, drawn as
// mode says
func triangle(mode int) (map[string]any, []byte) {
	var bin []byte
	for _, f := range []float32{0, 0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 1} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
	}
	return map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(bin)}},
		"accessors": []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 4,
			"type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]any{"POSITION": 0}, "mode": mode}}}},
		"nodes": []any{map[string]any{"mesh": 0}},
	}, bin
}

func TestRead_AStripWithoutNormalsIsFlatTrianglesFacingTheWayTheyWind(t *testing.T) {
	doc, bin := triangle(5)
	m, err := gltf.Read(glb(t, doc, bin))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Indices) != 6 {
		t.Fatalf("%d indices: a strip of four points is two triangles", len(m.Indices))
	}
	for _, i := range m.Indices {
		if out := m.Vertices[i].Out; !near(out, [3]float32{0, 1, 0}) {
			t.Fatalf("a corner faces %v: up, as both triangles of the strip wind", out)
		}
		if c := m.Vertices[i].Colour; c != [4]float32{1, 1, 1, 1} {
			t.Fatalf("a corner without a material is %v, white it is", c)
		}
	}
}

func TestRead_WhatIsNotReadIsRefusedByName(t *testing.T) {
	cases := map[string]func() []byte{
		"does not begin with glTF": func() []byte { return []byte("not a model, by any reading") },
		"KHR_draco_mesh_compression": func() []byte {
			doc, bin := triangle(4)
			doc["extensionsRequired"] = []any{"KHR_draco_mesh_compression"}
			return glb(t, doc, bin)
		},
		"outside the .glb": func() []byte {
			doc, bin := triangle(4)
			doc["buffers"] = []any{map[string]any{"byteLength": len(bin), "uri": "model.bin"}}
			return glb(t, doc, bin)
		},
		"points and lines": func() []byte {
			doc, bin := triangle(1)
			return glb(t, doc, bin)
		},
		"past the file's data": func() []byte {
			doc, bin := triangle(4)
			return glb(t, doc, bin[:20])
		},
		"holds no triangle": func() []byte {
			doc, bin := triangle(4)
			doc["nodes"] = []any{map[string]any{}}
			return glb(t, doc, bin)
		},
	}
	for want, file := range cases {
		if _, err := gltf.Read(file()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the file was read with %v: %q it is refused with", err, want)
		}
	}
}
