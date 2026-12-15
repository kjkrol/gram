package model

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// posedBy is where the row of b's poses, the part past a whole number of the way to the
// next, puts the vertex i of b: what model.wgsl's modelPosed works out
func posedBy(b Buffers, row float32, i int) [3]float32 {
	w := b.Vertices[VertexWords*i : VertexWords*(i+1)]
	at := [3]float32{math.Float32frombits(w[0]), math.Float32frombits(w[1]),
		math.Float32frombits(w[2])}
	joints, weights := w[7], w[8]
	if weights == 0 {
		return at
	}
	number := func(joint uint32, row, k int) float32 {
		return math.Float32frombits(binary.LittleEndian.Uint32(
			b.Poses[4*((row*b.Joints+int(joint))*PoseNumbers+k):]))
	}
	whole := int(row)
	next, part := min(whole+1, b.Rows-1), row-float32(whole)
	var out [3]float32
	for k := range 4 {
		weight := float32(weights>>(8*k)&255) / 255
		joint := joints >> (8 * k) & 255
		for r := range 3 {
			var here, there float32
			for c := range 4 {
				by := float32(1)
				if c < 3 {
					by = at[c]
				}
				here += number(joint, whole, 4*r+c) * by
				there += number(joint, next, 4*r+c) * by
			}
			out[r] += weight * (here + (there-here)*part)
		}
	}
	return out
}

// tipOf is the middle of where the row of b's poses puts the vertices that lie over high
func tipOf(b Buffers, row, high float32) [3]float32 {
	var sum [3]float32
	var n float32
	for i := range len(b.Vertices) / VertexWords {
		if math.Float32frombits(b.Vertices[VertexWords*i+2]) < high {
			continue
		}
		at := posedBy(b, row, i)
		sum, n = [3]float32{sum[0] + at[0], sum[1] + at[1], sum[2] + at[2]}, n+1
	}
	return [3]float32{sum[0] / n, sum[1] / n, sum[2] / n}
}

func close3(a, b [3]float32) bool {
	for k := range 3 {
		if math.Abs(float64(a[k]-b[k])) > 2e-3 {
			return false
		}
	}
	return true
}

func TestMesh_ItsPosesAreItAsMadeThenEachClipFromItsStartToItsEnd(t *testing.T) {
	m := modelOf(t, "arm.glb")
	clips := m.Clips()
	if len(clips) != 1 || clips[0].Name != "Bend" ||
		(clips[0].Lasts-time.Second).Abs() > time.Millisecond {
		t.Fatalf("the clips %v: Bend, a second long", clips)
	}
	b, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Clips) != 1 || b.Clips[0].Clip != clips[0] || b.Clips[0].First != 1 ||
		b.Clips[0].Steps < PoseRate || b.Rows != 2+b.Clips[0].Steps || b.Joints != 2 ||
		len(b.Poses) != 4*PoseNumbers*b.Joints*b.Rows {
		t.Fatalf("%d rows of %d joints in %d bytes, the clips %+v: a row as made, then Bend's "+
			"from the second, PoseRate a second and its end", b.Rows, b.Joints, len(b.Poses),
			b.Clips)
	}
	first, steps := float32(b.Clips[0].First), float32(b.Clips[0].Steps)
	// the arm bends forward, along the x the mesh heads: half way its tip is an eighth of a
	// turn round the elbow a metre up, at the end a metre before it
	half := float32(math.Sqrt2 / 2)
	for row, want := range map[float32][3]float32{
		0:               {0, 0, 2},
		first:           {0, 0, 2},
		first + steps/2: {half, 0, 1 + half},
		first + steps:   {1, 0, 1},
	} {
		if got := tipOf(b, row, 1.9); !close3(got, want) {
			t.Errorf("the row %v puts the arm's tip at %v: at %v", row, got, want)
		}
	}
}

func TestMesh_ScaledAndMovedItsPosesPutItWhereItThenStands(t *testing.T) {
	m := modelOf(t, "arm.glb").Scaled(2).moved(frame{
		lin: [3][3]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		off: [3]float32{3, -1, 0.5},
	})
	b, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	half := float32(math.Sqrt2)
	row := float32(b.Clips[0].First) + float32(b.Clips[0].Steps)/2
	if got, want := tipOf(b, row, 4.3), [3]float32{3 + half, -1, 2.5 + half}; !close3(got, want) {
		t.Errorf("twice as large and moved, half way its tip is at %v: at %v", got, want)
	}
	if got, want := tipOf(b, 0, 4.3), [3]float32{3, -1, 4.5}; !close3(got, want) {
		t.Errorf("twice as large and moved, as made its tip is at %v: at %v", got, want)
	}
}

func TestMesh_ItsSizeHoldsItInEveryPoseOfItsClips(t *testing.T) {
	wide, tall := modelOf(t, "arm.glb").Size()
	if wide < 2 || wide > 2.05 || tall < 2 || tall > 2.01 {
		t.Errorf("the arm is %v wide and %v tall: bent it reaches a metre off its foot, its "+
			"tip's far corner just over the two metres it was made", wide, tall)
	}
}

func TestMesh_AVertexHangsOnItsJointsByWeightsThatMakeAWhole(t *testing.T) {
	cases := []struct {
		v               gltf.Vertex
		joints, weights uint32
	}{
		{gltf.Vertex{}, 0, 0},
		{gltf.Vertex{Joints: [4]uint8{3}, Weights: [4]float32{1}}, 3, 255},
		{gltf.Vertex{Joints: [4]uint8{1, 2}, Weights: [4]float32{0.5, 0.5}}, 2<<8 | 1,
			127<<8 | 128},
		{gltf.Vertex{Joints: [4]uint8{4, 5, 6, 9}, Weights: [4]float32{0.25, 0.25, 0.5}},
			6<<16 | 5<<8 | 4, 129<<16 | 63<<8 | 63},
	}
	for _, c := range cases {
		if joints, weights := hung(c.v); joints != c.joints || weights != c.weights {
			t.Errorf("%v by %v is told %#x by %#x: %#x by %#x", c.v.Joints, c.v.Weights, joints,
				weights, c.joints, c.weights)
		}
	}
}
