package gltf_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// picture is an image w by h of one colour, as a PNG
func picture(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// painted is a document of one triangle of the material mat, its corners read at (0,0), (1,0)
// and (0,1) of its images, a texture each, and the document's data
func painted(mat map[string]any, images ...[]byte) (map[string]any, []byte) {
	var bin []byte
	for _, f := range []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 1, 0, 0, 1} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
	}
	doc := map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"buffers": []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 24},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
		},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]any{"POSITION": 0, "TEXCOORD_0": 1}}}}},
		"nodes": []any{map[string]any{"mesh": 0}},
	}
	if mat != nil {
		doc["materials"] = []any{mat}
		mesh := doc["meshes"].([]any)[0].(map[string]any)
		mesh["primitives"].([]any)[0].(map[string]any)["material"] = 0
	}
	var pictures, textures []any
	for i, data := range images {
		pictures = append(pictures, map[string]any{
			"uri": "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)})
		textures = append(textures, map[string]any{"source": i})
	}
	if len(images) > 0 {
		doc["images"], doc["textures"] = pictures, textures
	}
	return doc, bin
}

func TestRead_AMaterialsSurfaceIsItsNormalMapItsRoughnessAndItsGlow(t *testing.T) {
	doc, bin := painted(map[string]any{
		"pbrMetallicRoughness": map[string]any{
			"baseColorTexture":         map[string]any{"index": 0},
			"metallicFactor":           0.25,
			"roughnessFactor":          0.6,
			"metallicRoughnessTexture": map[string]any{"index": 2},
		},
		"normalTexture":   map[string]any{"index": 1, "scale": 0.5},
		"emissiveTexture": map[string]any{"index": 3},
		"emissiveFactor":  []any{1, 0.25, 0},
		"extensions": map[string]any{
			"KHR_materials_emissive_strength": map[string]any{"emissiveStrength": 2}},
	},
		picture(t, 2, 2, color.NRGBA{R: 200, A: 255}),
		picture(t, 2, 2, color.NRGBA{R: 128, G: 128, B: 255, A: 255}),
		picture(t, 2, 2, color.NRGBA{G: 128, B: 64, A: 255}),
		picture(t, 2, 2, color.NRGBA{R: 255, G: 255, A: 255}))
	doc["extensionsRequired"] = []any{"KHR_materials_emissive_strength"}
	m, err := gltf.Read(glb(t, doc, bin), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Images) != 1 || len(m.Surfaces) != 1 {
		t.Fatalf("%d images with %d surfaces: one of each a material's images are",
			len(m.Images), len(m.Surfaces))
	}
	s := m.Surfaces[0]
	if s.Normal == nil || s.Rough == nil || s.Glow == nil || s.Plain() {
		t.Fatalf("the surface %+v: a normal map, a roughness and a glow the material has", s)
	}
	if s.Bend != 0.5 || s.GlowBy != [3]float32{1, 0.5, 0} {
		t.Fatalf("it bends by %v and glows by %v: by 0.5, and by twice its factor to the full",
			s.Bend, s.GlowBy)
	}
	for _, v := range m.Vertices {
		if v.Image != 0 || v.Emits || math.Abs(float64(v.Gloss-0.4)) > 1e-6 || v.Metal != 0.25 {
			t.Fatalf("a corner %+v: of the image, shining by its glow's image alone, of the "+
				"gloss 0.4 a roughness of 0.6 leaves and the metal 0.25", v)
		}
	}
}

func TestRead_ASurfaceWithoutColoursIsPaintedFromAWhiteImageAsLarge(t *testing.T) {
	doc, bin := painted(map[string]any{"normalTexture": map[string]any{"index": 0}},
		picture(t, 4, 2, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	m, err := gltf.Read(glb(t, doc, bin), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Images) != 1 || m.Images[0].Bounds().Size() != image.Pt(4, 2) {
		t.Fatalf("its images %v: one, as large as its normal map", m.Images)
	}
	if r, g, b, a := m.Images[0].At(3, 1).RGBA(); r&g&b&a != 0xffff {
		t.Fatalf("its image holds %v %v %v %v: white", r, g, b, a)
	}
	v := m.Vertices[0]
	if v.Image != 0 || v.Gloss != 0 || v.Metal != 1 || m.Surfaces[0].Bend != 1 {
		t.Fatalf("a corner %+v bent by %v: of the image, matt and of metal, as a material "+
			"saying neither is, bent as its map says", v, m.Surfaces[0].Bend)
	}
}

func TestRead_WhatHasNoMaterialIsMattAndOfNoMetal(t *testing.T) {
	doc, bin := painted(nil)
	m, err := gltf.Read(glb(t, doc, bin), nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := m.Vertices[0]; v.Gloss != 0 || v.Metal != 0 || v.Image != -1 {
		t.Fatalf("a corner %+v: matt, of no metal and of no image", v)
	}
}

func TestRead_AnImageLaidOverItsVerticesMovesTheirPlacesOnIt(t *testing.T) {
	doc, bin := painted(map[string]any{"pbrMetallicRoughness": map[string]any{
		"baseColorTexture": map[string]any{"index": 0, "extensions": map[string]any{
			"KHR_texture_transform": map[string]any{
				"offset":   []any{0.5, 0},
				"rotation": math.Pi / 2,
				"scale":    []any{2, 2},
			}}}}},
		picture(t, 2, 2, color.NRGBA{R: 200, A: 255}))
	doc["extensionsRequired"] = []any{"KHR_texture_transform"}
	m, err := gltf.Read(glb(t, doc, bin), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]float32{{0.5, 0}, {0.5, -2}, {2.5, 0}}
	for i := range want {
		v := m.Vertices[m.Indices[i]]
		if math.Abs(float64(v.UV[0]-want[i][0])) > 1e-5 ||
			math.Abs(float64(v.UV[1]-want[i][1])) > 1e-5 {
			t.Fatalf("the corner %d is read at %v: at %v, twice as far, turned a quarter and "+
				"moved half an image across", i, v.UV, want[i])
		}
	}
}

func TestRead_ImagesLaidDifferentlyOverAMaterialAreRefused(t *testing.T) {
	doc, bin := painted(map[string]any{
		"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}},
		"normalTexture": map[string]any{"index": 1, "extensions": map[string]any{
			"KHR_texture_transform": map[string]any{"scale": []any{4, 4}}}},
	},
		picture(t, 2, 2, color.NRGBA{R: 200, A: 255}),
		picture(t, 2, 2, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	_, err := gltf.Read(glb(t, doc, bin), nil)
	if err == nil || !strings.Contains(err.Error(), "lie differently") {
		t.Fatalf("the file was read with %v: its images lie differently over it", err)
	}
}

func TestRead_AFileInPartsIsReadWithWhatItKeepsBesideItself(t *testing.T) {
	doc, bin := painted(map[string]any{"pbrMetallicRoughness": map[string]any{
		"baseColorTexture": map[string]any{"index": 0}}})
	doc["buffers"] = []any{map[string]any{"byteLength": len(bin), "uri": "tri.bin"}}
	doc["images"] = []any{map[string]any{"uri": "its%20paint.png"}}
	doc["textures"] = []any{map[string]any{"source": 0}}
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"tri.bin":       bin,
		"its paint.png": picture(t, 3, 5, color.NRGBA{B: 255, A: 255}),
	}
	m, err := gltf.Read(text, func(name string) ([]byte, error) {
		if data, ok := files[name]; ok {
			return data, nil
		}
		return nil, errors.New("no file " + name)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Indices) != 3 || len(m.Images) != 1 ||
		m.Images[0].Bounds().Size() != image.Pt(3, 5) {
		t.Fatalf("%d corners painted from %v: three, from the image kept beside the file",
			len(m.Vertices), m.Images)
	}
	if _, err := gltf.Read(text, nil); err == nil ||
		!strings.Contains(err.Error(), "kept beside the file") {
		t.Fatalf("read alone, the file was read with %v: its parts are kept beside it", err)
	}
}
