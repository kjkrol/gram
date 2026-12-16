package model

import (
	"math"
	"testing"
)

// the barrow's rests under it and its shaft a metre long hung on its front, three quarters of
// a metre up: the mesh heads along x, Blender's left its y
func TestMesh_ItsRestsAreItsFilesInItsOwnFrameScaledWithIt(t *testing.T) {
	r := modelOf(t, "barrow.glb").Scaled(2).Rests()
	want := [][3]float32{{-1, 0, 0}, {1, 0.8, 0}, {1, -0.8, 0}}
	if len(r.Points) != len(want) {
		t.Fatalf("the barrow rests by %v: by %v", r.Points, want)
	}
	for i, at := range want {
		if !close3(r.Points[i], at) {
			t.Fatalf("the barrow rests by %v: by %v", r.Points, want)
		}
	}
	if !r.Hung || !close3(r.Hinge, [3]float32{1, 0, 1.5}) || !close3(r.Tip, [3]float32{3, 0, 1.5}) {
		t.Fatalf("its shaft hangs %+v: from (1, 0, 1.5) to (3, 0, 1.5)", r)
	}
	if r := modelOf(t, "box.glb").Rests(); r.Hung || len(r.Points) != 0 {
		t.Fatalf("a box of no such node rests by %+v", r)
	}
}

func TestMesh_ItsHungPartsPosesRunFromLetDownToRaisedAndItsSizeIsItAsMade(t *testing.T) {
	m := modelOf(t, "barrow.glb")
	b, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if b.Bent.First != 1 || b.Bent.Steps == 0 || b.Rows != 2+b.Bent.Steps || b.Joints != 1 {
		t.Fatalf("%d rows of %d joints, the hung part's %+v: a row as made, then its own",
			b.Rows, b.Joints, b.Bent)
	}
	// the vertices of the shaft's far end, past 1.4 m ahead
	far := func(row float32) [3]float32 {
		var sum [3]float32
		var n float32
		for i := range len(b.Vertices) / VertexWords {
			if math.Float32frombits(b.Vertices[VertexWords*i]) < 1.4 {
				continue
			}
			at := posedBy(b, row, i)
			sum, n = [3]float32{sum[0] + at[0], sum[1] + at[1], sum[2] + at[2]}, n+1
		}
		return [3]float32{sum[0] / n, sum[1] / n, sum[2] / n}
	}
	sin, cos := math.Sincos(math.Pi / 6)
	for by, want := range map[float32][3]float32{
		0:            {1.5, 0, 0.75},
		math.Pi / 6:  {0.5 + float32(cos), 0, 0.75 + float32(sin)},
		-math.Pi / 6: {0.5 + float32(cos), 0, 0.75 - float32(sin)},
		-4:           {0.5 + float32(math.Cos(BendReach)), 0, 0.75 - float32(math.Sin(BendReach))},
	} {
		if got := far(b.Bent.Row(by)); !close3(got, want) {
			t.Errorf("raised by %v the shaft's end is at %v: at %v", by, got, want)
		}
	}
	if (Bent{}).Row(1) != 0 {
		t.Error("a mesh with no part hung is posed by a row of its own")
	}
	if wide, tall := m.Size(); tall > 1.01 || wide > 3.01 {
		t.Errorf("the barrow is %v wide and %v tall: as it is made, its shaft level", wide, tall)
	}
	for i := range len(b.Vertices) / VertexWords {
		w := b.Vertices[VertexWords*i : VertexWords*(i+1)]
		hung := w[9]>>24&modelHung != 0
		if red := w[6]&0xffffff == 0xff; hung != red {
			t.Fatalf("a vertex of the colour %#x is told hung: %v", w[6]&0xffffff, hung)
		}
	}
}
