package gltf_test

import (
	"math"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// the file's y is up and Blender's front, its -y, the file's z
func TestRests_AFilesNodesNamedRestAreWhatItRestsByAndThePartOneHangsOnIsHung(t *testing.T) {
	m := read(t, "barrow.glb")
	// in the order of the file's nodes, which Blender writes by their names
	want := [][3]float32{{0, 0, -0.5}, {-0.4, 0, 0.5}, {0.4, 0, 0.5}}
	if len(m.Rests) != len(want) {
		t.Fatalf("the barrow rests by %v, want %v", m.Rests, want)
	}
	for i, at := range want {
		if !near(m.Rests[i], at) {
			t.Fatalf("the barrow rests by %v, want %v", m.Rests, want)
		}
	}
	if m.Hung == nil || !near(m.Hung.Hinge, [3]float32{0, 0.75, 0.5}) ||
		!near(m.Hung.Tip, [3]float32{0, 0.75, 1.5}) {
		t.Fatalf("the shaft is hung as %+v, want from (0, 0.75, 0.5) to (0, 0.75, 1.5)", m.Hung)
	}
	for _, v := range m.Vertices {
		if red := v.Colour[0] > 0.9 && v.Colour[1] < 0.1; v.Hung != red {
			t.Fatalf("a vertex of the colour %v is hung: %v", v.Colour, v.Hung)
		}
	}
	if read(t, "box.glb").Hung != nil || len(read(t, "box.glb").Rests) != 0 {
		t.Fatal("a box of no such node rests by something")
	}
}

func TestBent_AHungPartTurnsAboutItsHingeItsTipRaisedAndTheRestStays(t *testing.T) {
	m := read(t, "barrow.glb")
	red := func(v gltf.Vertex) bool { return v.Hung }
	grey := func(v gltf.Vertex) bool { return !v.Hung }
	if m.Joints() != 1 {
		t.Fatalf("the barrow hangs on %d joints, want the shaft's one", m.Joints())
	}
	still := middle(m, m.Bent(0), grey)
	for _, c := range []struct {
		by   float64
		want [3]float32
	}{
		{0, [3]float32{0, 0.75, 1}},
		{math.Pi / 6, [3]float32{0, 1, 0.5 + 0.5*float32(math.Cos(math.Pi/6))}},
		{-math.Pi / 2, [3]float32{0, 0.25, 0.5}},
	} {
		pose := m.Bent(c.by)
		if got := middle(m, pose, red); !near(got, c.want) {
			t.Errorf("turned by %.2f the shaft's middle is at %v, want %v", c.by, got, c.want)
		}
		if got := middle(m, pose, grey); !near(got, still) {
			t.Errorf("turned by %.2f the barrow's middle moved to %v from %v", c.by, got, still)
		}
	}
}
