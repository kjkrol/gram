package mapfile_test

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// aGround is a tile's ground of two meshes: a fan of a cell over a square and a step's face,
// and a mesh of none
func aGround(t testing.TB, origin geom.Vec) (*mapfile.Ground, [][]mapfile.GroundVertex) {
	t.Helper()
	g := &mapfile.Ground{Origin: origin, Step: 0.05}
	vertices := [][]mapfile.GroundVertex{{
		{At: origin.Add(geom.NewVec(10, 10)), Height: 101.25, Up: [3]float32{0, 0, 1}, Kind: 1},
		{At: origin.Add(geom.NewVec(-12.5, 4)), Height: 100.5, Up: [3]float32{0.6, 0, 0.8},
			Shore: true},
		{At: origin.Add(geom.NewVec(30, 2.25)), Height: 102, Up: [3]float32{0, -0.6, 0.8},
			Kind: 13, Takes: 9, Shore: true},
		{At: origin.Add(geom.NewVec(520, 300)), Height: 100.15, Up: [3]float32{1, 0, 0}},
		{At: origin.Add(geom.NewVec(40, 20)), Height: 101.5, Up: [3]float32{0, 0, 1}, Kind: 1,
			Takes: 9, Under: true},
		{At: origin.Add(geom.NewVec(41, 20)), Height: 101.5, Up: [3]float32{0.6, -0.8, 0},
			Kind: 4, Takes: 9, Line: true},
	}}
	m := mapfile.GroundMesh{Square: geom.NewAABB(origin, origin.Add(geom.NewVec(256, 256))),
		Finest: 2, Coarsest: 3, Base: mapfile.StepOf(100, g.Step)}
	for _, v := range vertices[0] {
		w, ok := mapfile.PackVertex(v, origin, m.Base, g.Step)
		if !ok {
			t.Fatalf("%+v not told", v)
		}
		m.Vertices = append(m.Vertices, w[:]...)
	}
	m.Indices = []uint32{0, 1, 2, 0, 2, 3, 0, 3, 4}
	g.Meshes = append(g.Meshes, m, mapfile.GroundMesh{Finest: 4, Coarsest: 4,
		Square: geom.NewAABB(origin.Add(geom.NewVec(256, 0)), origin.Add(geom.NewVec(512, 256)))})
	return g, append(vertices, nil)
}

func TestATilesGroundIsReadAsItWasKept(t *testing.T) {
	_, _, dir := cut(t)
	origin := geom.NewVec(128, 0)
	g, vertices := aGround(t, origin)
	if err := mapfile.KeepGround(dir, 0, 1, 0, g); err != nil {
		t.Fatal(err)
	}
	tolerances := map[string]float32{"L2": 0.25, "L3": 0.25, "L4": 2}
	if err := mapfile.KeepGrounded(dir, "level.yaml", tolerances,
		map[int]float32{1: 2, 2: 4}); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	said, ok, err := l.GroundKept()
	if err != nil || !ok || !reflect.DeepEqual(said, tolerances) {
		t.Fatalf("the manifest says %v (%v, %v) of the ground", said, ok, err)
	}
	if afar := l.AfarTiers(); !slices.Equal(afar, []int{1, 2}) ||
		!slices.Equal(l.AfarTolerances(), []float32{2, 4}) {
		t.Errorf("the ground told from afar kept in the tiers %v to %v", afar,
			l.AfarTolerances())
	}
	read, err := l.GroundOf(0, 1, 0)
	if err != nil || read == nil {
		t.Fatalf("the tile's ground read as %v: %v", read, err)
	}
	if none, err := l.GroundOf(0, 0, 0); none != nil || err != nil {
		t.Errorf("a tile keeping none read as %v, %v", none, err)
	}
	if read.Origin != origin || read.Step != g.Step || len(read.Meshes) != len(g.Meshes) {
		t.Fatalf("read at %v in steps of %g, %d meshes", read.Origin, read.Step,
			len(read.Meshes))
	}
	for i := range read.Meshes {
		if err := read.Read(i); err != nil {
			t.Fatal(err)
		}
		m, kept := &read.Meshes[i], &g.Meshes[i]
		if m.Square != kept.Square || m.Finest != kept.Finest || m.Coarsest != kept.Coarsest ||
			m.Base != kept.Base || !slices.Equal(m.Indices, kept.Indices) ||
			len(m.Vertices) != len(kept.Vertices) {
			t.Fatalf("the mesh %d read as %+v, kept as %+v", i, m, kept)
		}
		for k, want := range vertices[i] {
			v := read.Vertex(m, k)
			d := v.At.Sub(want.At)
			if math.Abs(float64(d.X)) > 1.0/256 || math.Abs(float64(d.Y)) > 1.0/256 ||
				math.Abs(float64(v.Height-want.Height)) > 0.025+1e-4 || v.Kind != want.Kind ||
				v.Takes != want.Takes || v.Shore != want.Shore || v.Under != want.Under ||
				v.Line != want.Line {
				t.Errorf("the vertex %d read as %+v, kept as %+v", k, v, want)
			}
			if a := angle(v.Up, want.Up); a > 1.5 {
				t.Errorf("the vertex %d's way up read %g° off", k, a)
			}
		}
	}
	file := filepath.Join(dir, "0", "1_0", "ground.bin")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// a byte changed anywhere, in the head, the table or a mesh's stream, is refused as it is
	// read, or read other than kept
	for _, at := range []int{0, 5, 9, 30, 41, 60, len(raw) - 3} {
		bad := append([]byte(nil), raw...)
		bad[at] ^= 0x5a
		if err := os.WriteFile(file, bad, 0o644); err != nil {
			t.Fatal(err)
		}
		if same(t, l, g) {
			t.Errorf("the byte %d changed, the ground read as kept", at)
		}
	}
}

// TestTheGroundFromAfarIsToldAnewOverTheTolerancesKept has a level whose manifest says its
// ground of the format before refused with a word to write its grounds from afar anew, and
// told them anew keeping the tolerances it said.
func TestTheGroundFromAfarIsToldAnewOverTheTolerancesKept(t *testing.T) {
	_, _, dir := cut(t)
	manifest := filepath.Join(dir, "level.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	before := strings.Replace(string(raw), "tiles: {",
		"tiles: {ground: {format: 3, tolerances: {L4: 2, L5: 4}}, ", 1)
	if before == string(raw) {
		t.Fatalf("no tiles in the manifest: %s", raw)
	}
	if err := os.WriteFile(manifest, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := l.GroundKept(); !ok || err == nil ||
		!strings.Contains(err.Error(), "from afar anew") {
		t.Fatalf("a ground of format 3 read: %v, %v", ok, err)
	}
	afar := map[int]float32{1: 2, 2: 4, 3: 8}
	if err := mapfile.KeepGrounded(dir, "level.yaml", nil, afar); err != nil {
		t.Fatal(err)
	}
	if l, err = mapfile.Load(os.DirFS(dir), "level.yaml"); err != nil {
		t.Fatal(err)
	}
	said, ok, err := l.GroundKept()
	want := map[string]float32{"L4": 2, "L5": 4}
	if err != nil || !ok || !reflect.DeepEqual(said, want) ||
		!slices.Equal(l.AfarTiers(), []int{1, 2, 3}) {
		t.Errorf("told anew, the manifest says %v (%v, %v) from afar in %v", said, ok, err,
			l.AfarTiers())
	}
}

// same reports whether the tile's ground reads as g, its meshes all read
func same(t *testing.T, l *mapfile.File, g *mapfile.Ground) bool {
	t.Helper()
	read, err := l.GroundOf(0, 1, 0)
	if err != nil || read == nil || read.Origin != g.Origin || read.Step != g.Step ||
		len(read.Meshes) != len(g.Meshes) {
		return false
	}
	for i := range read.Meshes {
		if read.Read(i) != nil {
			return false
		}
		m, kept := read.Meshes[i], g.Meshes[i]
		if m.Square != kept.Square || m.Base != kept.Base || m.Finest != kept.Finest ||
			m.Coarsest != kept.Coarsest ||
			!slices.Equal(m.Vertices, kept.Vertices) || !slices.Equal(m.Indices, kept.Indices) {
			return false
		}
	}
	return true
}

func angle(a, b [3]float32) float64 {
	la := math.Sqrt(float64(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]))
	lb := math.Sqrt(float64(b[0]*b[0] + b[1]*b[1] + b[2]*b[2]))
	dot := float64(a[0]*b[0]+a[1]*b[1]+a[2]*b[2]) / la / lb
	return math.Acos(min(max(dot, -1), 1)) * 180 / math.Pi
}

func TestAVertexTooFarToTellIsRefused(t *testing.T) {
	origin := geom.NewVec(1024, 1024)
	for _, v := range []mapfile.GroundVertex{
		{At: geom.NewVec(1024+65537, 1024), Height: 10},
		{At: geom.NewVec(1024, 1024-65537), Height: 10},
		{At: origin, Height: -0.1},
		{At: origin, Height: 3277},
	} {
		if _, ok := mapfile.PackVertex(v, origin, 0, 0.05); ok {
			t.Errorf("%+v told in a mesh based at zero", v)
		}
	}
}

func TestATilesCellsAreReadAsTheyWereKept(t *testing.T) {
	l, dir := boarded(t)
	cells := []mapfile.Cell{
		{ID: 0, Kind: 0, Stretch: 4, Strip: 1, Junction: -1, Piece: 0,
			Anchor: geom.NewVec(100, 50), Middle: geom.NewVec(125.5, 50), Height: 3.25,
			Box: geom.NewAABB(geom.NewVec(90, 40), geom.NewVec(160, 60)),
			Rings: [][]mapfile.Corner{{
				{At: geom.NewVec(90, 40), Height: 3}, {At: geom.NewVec(160, 40), Height: 3.5},
				{At: geom.NewVec(160, 60), Height: 3.75}, {At: geom.NewVec(90, 60), Height: 3.2},
			}},
			Way: []geom.Vec{geom.NewVec(91, 50), geom.NewVec(125.5, 50), geom.NewVec(159, 50.25)},
			Neighbours: []mapfile.Neighbour{
				{ID: 7, Portal: [2]geom.Vec{geom.NewVec(90, 60), geom.NewVec(160, 60)},
					Kerb: 0.12, Width: 70, Feet: [2]float32{0, 68.01}},
				{ID: 9, Portal: [2]geom.Vec{geom.NewVec(160, 40), geom.NewVec(160, 60)},
					Width: 20, Feet: [2]float32{68.01, 68.01}},
			}},
		{ID: 7, Kind: 18, Stretch: -1, Strip: -1, Junction: -1, Piece: -1, Walled: true,
			Anchor: geom.NewVec(95, 61), Middle: geom.NewVec(110, 75), Height: 3.37,
			Box: geom.NewAABB(geom.NewVec(90, 60), geom.NewVec(160, 120)),
			Rings: [][]mapfile.Corner{
				{{At: geom.NewVec(90, 60)}, {At: geom.NewVec(160, 60)},
					{At: geom.NewVec(160, 120)}},
				{{At: geom.NewVec(120, 80)}, {At: geom.NewVec(110, 90)},
					{At: geom.NewVec(130, 90)}},
			},
			Neighbours: []mapfile.Neighbour{{ID: 0, Kerb: -0.12, Width: 70,
				Portal: [2]geom.Vec{geom.NewVec(160, 60), geom.NewVec(90, 60)}}}},
	}
	if err := mapfile.KeepCells(dir, 0, 0, rules, cells); err != nil {
		t.Fatal(err)
	}
	read, err := l.CellsOf(0, 0, rules)
	if err != nil || !reflect.DeepEqual(read, cells) {
		t.Fatalf("the cells read as %+v (%v), kept as %+v", read, err, cells)
	}
	if _, err := l.CellsOf(0, 0, rules+1); err == nil {
		t.Errorf("cells laid by the rules %d read by those of %d", rules, rules+1)
	}
	if none, err := l.CellsOf(2, 2, rules); none != nil || err != nil {
		t.Errorf("a tile keeping none read as %v, %v", none, err)
	}
	file := filepath.Join(dir, "0", "0_0", "cells.bin")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, 5, 9, 14, len(raw) / 2, len(raw) - 2} {
		bad := append([]byte(nil), raw...)
		bad[at] ^= 0x5a
		if err := os.WriteFile(file, bad, 0o644); err != nil {
			t.Fatal(err)
		}
		if read, err := l.CellsOf(0, 0, rules); err == nil && reflect.DeepEqual(read, cells) {
			t.Errorf("the byte %d changed, the cells read as kept", at)
		}
	}
	// the format before told no cell walled
	old := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint32(old[4:], 3)
	if err := os.WriteFile(file, old, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.CellsOf(0, 0, rules); err == nil ||
		!strings.Contains(err.Error(), "cells of format 3, where this reader reads 4") {
		t.Errorf("cells of the format 3 read: %v", err)
	}
}
