package billboards_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/light"
)

// face is four corners of a model's file, y up and z its front, told against the clock as
// seen from outside, read at uv of the images of its material
type face struct {
	corners  [4][3]float32
	uv       [4][2]float32
	material int
}

// pictureOf is a PNG of 4 by 4 pixels of one colour
func pictureOf(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// built is the model of a .glb of those faces, materials and images, a texture an image
func built(t *testing.T, materials []any, images [][]byte, faces ...face) model.Mesh {
	t.Helper()
	var places, outs, uvs, indices []byte
	number := func(to []byte, v ...float32) []byte {
		for _, f := range v {
			to = binary.LittleEndian.AppendUint32(to, math.Float32bits(f))
		}
		return to
	}
	prims := make([]any, 0, len(faces))
	views := []any{}
	accessors := []any{}
	var bin []byte
	view := func(data []byte, kind string, count, component int) int {
		views = append(views, map[string]any{
			"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)})
		bin = append(bin, data...)
		accessors = append(accessors, map[string]any{"bufferView": len(views) - 1,
			"componentType": component, "count": count, "type": kind})
		return len(accessors) - 1
	}
	for _, f := range faces {
		places, outs, uvs, indices = places[:0], outs[:0], uvs[:0], indices[:0]
		a, b, d := f.corners[0], f.corners[1], f.corners[3]
		u := [3]float32{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		v := [3]float32{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
		n := [3]float32{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		long := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
		for k := range 4 {
			places = number(places, f.corners[k][:]...)
			outs = number(outs, n[0]/long, n[1]/long, n[2]/long)
			uvs = number(uvs, f.uv[k][:]...)
		}
		for _, i := range []uint32{0, 1, 2, 0, 2, 3} {
			indices = binary.LittleEndian.AppendUint32(indices, i)
		}
		prims = append(prims, map[string]any{
			"attributes": map[string]any{
				"POSITION":   view(bytes.Clone(places), "VEC3", 4, 5126),
				"NORMAL":     view(bytes.Clone(outs), "VEC3", 4, 5126),
				"TEXCOORD_0": view(bytes.Clone(uvs), "VEC2", 4, 5126),
			},
			"indices":  view(bytes.Clone(indices), "SCALAR", 6, 5125),
			"material": f.material,
		})
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
		"materials":   materials,
		"meshes":      []any{map[string]any{"primitives": prims}},
		"nodes":       []any{map[string]any{"mesh": 0}},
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
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(12+8+len(text)+8+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(text)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, text...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	m, err := model.Read(append(out, bin...))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// green is a matt green material with what more says of it
func green(more map[string]any) map[string]any {
	m := map[string]any{"pbrMetallicRoughness": map[string]any{
		"baseColorFactor": []any{0.02, 0.6, 0.02, 1},
		"metallicFactor":  0,
		"roughnessFactor": 1,
	}}
	for k, v := range more {
		if k == "pbrMetallicRoughness" {
			for inner, v := range v.(map[string]any) {
				m[k].(map[string]any)[inner] = v
			}
			continue
		}
		m[k] = v
	}
	return m
}

var red = map[string]any{"pbrMetallicRoughness": map[string]any{
	"baseColorFactor": []any{1, 0, 0, 1}, "metallicFactor": 0, "roughnessFactor": 1}}

// wall is a wall 60 across and 60 tall looking out of the model's front, read from the left
// of its images at its left to their right at its right, with a red mark by its right edge
func wall() []face {
	return []face{
		{
			corners: [4][3]float32{{-30, 0, 0}, {30, 0, 0}, {30, 60, 0}, {-30, 60, 0}},
			uv:      [4][2]float32{{0, 1}, {1, 1}, {1, 0}, {0, 0}},
		},
		{
			corners:  [4][3]float32{{18, 26, 0.5}, {28, 26, 0.5}, {28, 36, 0.5}, {18, 36, 0.5}},
			material: 1,
		},
	}
}

// the wall's front turned to the isometric eye, which looks north-west
const facingEye = math.Pi / 4

func TestModels_ANormalMapLeansASurfaceTheWayItsImageRuns(t *testing.T) {
	// every pixel of the map leans the way its image's across grows, toward the mark
	leaning := pictureOf(t, color.NRGBA{R: 218, G: 128, B: 218, A: 255})
	mapped := built(t, []any{green(map[string]any{"normalTexture": map[string]any{"index": 0}}),
		red}, [][]byte{leaning}, wall()...)
	bare := built(t, []any{green(nil), red}, nil, wall()...)
	for _, whole := range []bool{true, false} {
		stander := placed{at: middle, turn: facingEye, whole: whole}
		lit := func(m model.Mesh, sun light.Distant) shows {
			return newLawn(t, sun, air.Weather{}, false, m).seen(stander)
		}
		left, right := lit(mapped, leftSun), lit(mapped, rightSun)
		if left.greens < 400 || left.red == 0 {
			t.Fatalf("whole %v: the wall shows in %d pixels and its mark in %d; want it "+
				"facing the eye", whole, left.greens, left.red)
		}
		toward, away := right.green, left.green
		if left.redAt < left.greensAt {
			toward, away = left.green, right.green
		}
		if toward < away+15 {
			t.Errorf("whole %v: the wall leaning toward its mark is %.0f green under the sun "+
				"on the mark's side and %.0f under the one across; want it lit from there",
				whole, toward, away)
		}
		left, right = lit(bare, leftSun), lit(bare, rightSun)
		if d := left.green - right.green; d < -6 || d > 6 {
			t.Errorf("whole %v: the wall without a map is %.0f green under one sun and %.0f "+
				"under the other; want it lit alike", whole, left.green, right.green)
		}
	}
}

func TestModels_AGlossySurfaceGleamsWhereItThrowsTheSunAtTheEye(t *testing.T) {
	// a level sheet, and the sun where the sheet throws it at the isometric eye, 30° up
	sheet := face{
		corners: [4][3]float32{{-25, 10, 25}, {25, 10, 25}, {25, 10, -25}, {-25, 10, -25}},
	}
	low := light.Distant{Dir: [3]float32{-0.612, -0.612, 0.5}, Strength: 1, Ambient: 0.3}
	dim := []any{0.02, 0.2, 0.02, 1}
	metal := map[string]any{
		"baseColorFactor": dim,
		"roughnessFactor": 0.3,
		"metallicFactor":  1,
	}
	// its card too, the eye one of the eight its cards were photographed by
	for _, whole := range []bool{true, false} {
		seen := func(gloss map[string]any, sun light.Distant) shows {
			m := built(t, []any{green(map[string]any{"pbrMetallicRoughness": gloss})}, nil,
				sheet)
			return newLawn(t, sun, air.Weather{}, false, m).
				seen(placed{at: middle, whole: whole})
		}
		matt := seen(map[string]any{"baseColorFactor": dim}, low)
		glossy := seen(metal, low)
		if matt.greens < 200 || glossy.greens < 200 {
			t.Fatalf("whole %v: the sheet shows in %d pixels matt and %d glossy; want it seen",
				whole, matt.greens, glossy.greens)
		}
		if glossy.green < matt.green+20 {
			t.Errorf("whole %v: a glossy metal sheet throwing the sun at the eye is %.0f "+
				"green, a matt one %.0f; want it gleaming", whole, glossy.green, matt.green)
		}
		if aside := seen(metal, leftSun); aside.green+20 > glossy.green {
			t.Errorf("whole %v: under a sun it throws elsewhere the glossy sheet is %.0f "+
				"green, and %.0f throwing it at the eye; want no gleam", whole, aside.green,
				glossy.green)
		}
	}
}

func TestModels_AMetalShowsTheSkyWhereItThrowsTheEyesWayUpAndTheGroundWhereDown(t *testing.T) {
	// a mirror of a metal lying level, which the eye over it sees the sky in, and standing
	// facing the eye, which it sees the ground in
	mirror := green(map[string]any{"pbrMetallicRoughness": map[string]any{
		"baseColorFactor": []any{0.1, 0.9, 0.1, 1},
		"roughnessFactor": 0,
		"metallicFactor":  1,
	}})
	level := built(t, []any{mirror}, nil, face{
		corners: [4][3]float32{{-25, 10, 25}, {25, 10, 25}, {25, 10, -25}, {-25, 10, -25}},
	})
	upright := built(t, []any{mirror}, nil, wall()[0])
	sun := light.Distant{Dir: [3]float32{0.8, -0.33, 0.5}, Strength: 1, Ambient: 0.3}
	for _, whole := range []bool{true, false} {
		sky := newLawn(t, sun, air.Weather{}, false, level).
			seen(placed{at: middle, whole: whole})
		ground := newLawn(t, sun, air.Weather{}, false, upright).
			seen(placed{at: middle, turn: facingEye, whole: whole})
		if sky.greens < 200 || ground.greens < 200 {
			t.Fatalf("whole %v: the mirror shows in %d pixels level and %d upright; want it "+
				"seen", whole, sky.greens, ground.greens)
		}
		// the sky brighter than the ambient light, the ground 0.3 of the light on it
		if sky.green < 1.4*ground.green || ground.green < 20 {
			t.Errorf("whole %v: a mirror of a metal is %.0f green lying level and %.0f "+
				"standing; want the sky in the one near twice as bright as the lit ground in "+
				"the other", whole, sky.green, ground.green)
		}
	}
}

func TestModels_AGlowsImageShinesByNightWholeAndAsACard(t *testing.T) {
	glowing := built(t, []any{green(map[string]any{
		"emissiveTexture": map[string]any{"index": 0},
		"emissiveFactor":  []any{1, 1, 1},
	}), red}, [][]byte{pictureOf(t, color.NRGBA{R: 20, G: 230, B: 20, A: 255})}, wall()...)
	dark := built(t, []any{green(nil), red}, nil, wall()...)
	for _, whole := range []bool{true, false} {
		stander := placed{at: middle, turn: facingEye, whole: whole, inLight: true}
		lit := newLawn(t, night, air.Weather{}, false, glowing).seen(stander)
		unlit := newLawn(t, night, air.Weather{}, false, dark).seen(stander)
		if lit.greens < 400 || lit.green < 200 {
			t.Errorf("whole %v: by night the glowing wall shows in %d pixels, %.0f green; "+
				"want it as bright as its glow's image", whole, lit.greens, lit.green)
		}
		if unlit.greens > lit.greens/4 {
			t.Errorf("whole %v: by night the wall with no glow shows green in %d pixels; "+
				"want it dark", whole, unlit.greens)
		}
	}
}
