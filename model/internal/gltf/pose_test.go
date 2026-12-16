package gltf_test

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// put is where a pose puts a vertex
func put(pose []gltf.Placed, v gltf.Vertex) [3]float32 {
	if v.Weights == [4]float32{} {
		return v.At
	}
	var out [3]float32
	for k, w := range v.Weights {
		p := pose[v.Joints[k]]
		for r := range 3 {
			out[r] += w * (p[4*r]*v.At[0] + p[4*r+1]*v.At[1] + p[4*r+2]*v.At[2] + p[4*r+3])
		}
	}
	return out
}

// middle is the middle of where a pose puts the vertices keep holds
func middle(m *gltf.Mesh, pose []gltf.Placed, keep func(gltf.Vertex) bool) [3]float32 {
	var sum [3]float64
	n := 0
	for _, v := range m.Vertices {
		if !keep(v) {
			continue
		}
		at := put(pose, v)
		for k := range 3 {
			sum[k] += float64(at[k])
		}
		n++
	}
	return [3]float32{float32(sum[0]) / float32(n), float32(sum[1]) / float32(n),
		float32(sum[2]) / float32(n)}
}

func clipOf(t *testing.T, m *gltf.Mesh, name string) (int, float64) {
	t.Helper()
	for i, c := range m.Clips() {
		if c.Name == name {
			return i, c.Lasts
		}
	}
	t.Fatalf("no clip %q among %v", name, m.Clips())
	return 0, 0
}

// the file's y is up and Blender's front, its -y, the file's z
func TestPose_ASkinnedArmBendsAsItsBoneTurnsItsMiddleHalfWithEither(t *testing.T) {
	m := read(t, "arm.glb")
	bend, lasts := clipOf(t, m, "Bend")
	if math.Abs(lasts-1) > 1e-3 || m.Joints() != 2 {
		t.Fatalf("Bend lasts %v s on %d joints: a second, on two", lasts, m.Joints())
	}
	tip := func(v gltf.Vertex) bool { return v.At[1] > 1.9 }
	for at, want := range map[float64][3]float32{
		-1:  {0, 2, 0},
		0:   {0, 2, 0},
		0.5: {0, 1 + math.Sqrt2/2, math.Sqrt2 / 2},
		1:   {0, 1, 1},
		7:   {0, 1, 1},
	} {
		if got := middle(m, m.Pose(bend, at*lasts), tip); !near(got, want) {
			t.Errorf("%v of the way along Bend the tip is at %v: at %v", at, got, want)
		}
	}
	if got := middle(m, m.Pose(-1, 0), tip); !near(got, [3]float32{0, 2, 0}) {
		t.Errorf("as it is made the tip is at %v: two metres up", got)
	}
	corner := func(v gltf.Vertex) bool {
		return near(v.At, [3]float32{0.1, 1, -0.1})
	}
	// its lower bone leaves it, its upper one takes it 0.1 forward and 0.1 up
	if got := middle(m, m.Pose(bend, lasts), corner); !near(got, [3]float32{0.1, 1.05, -0.05}) {
		t.Errorf("a corner of the elbow ends at %v: half way between where either bone has it",
			got)
	}
}

func TestPose_ANodeAClipMovesIsAJointOfWhatHangsOnItAndTheRestStands(t *testing.T) {
	m := read(t, "vane.glb")
	turn, lasts := clipOf(t, m, "Turn")
	red := func(v gltf.Vertex) bool { return v.Colour[0] > 0.9 && v.Colour[1] < 0.1 }
	green := func(v gltf.Vertex) bool { return v.Colour[1] > 0.9 && v.Colour[0] < 0.1 }
	grey := func(v gltf.Vertex) bool { return !red(v) && !green(v) }
	if m.Joints() != 2 {
		t.Fatalf("%d joints: the vane and the flag hanging on it", m.Joints())
	}
	for _, v := range m.Vertices {
		hangs := v.Weights != [4]float32{}
		if hangs == grey(v) || hangs && v.Weights[0] != 1 {
			t.Fatalf("a vertex in %v hangs by %v: the base on nothing, the rest whole on a joint",
				v.Colour, v.Weights)
		}
	}
	end := func(v gltf.Vertex) bool { return red(v) && v.At[0] > 0.9 }
	for at, want := range map[float64][2][3]float32{
		0: {{1, 1, 0}, {0.9, 1.3, 0}},
		0.5: {
			{math.Sqrt2 / 2, 1, -math.Sqrt2 / 2},
			{0.9 * math.Sqrt2 / 2, 1.3, -0.9 * math.Sqrt2 / 2},
		},
		1: {{0, 1, -1}, {0, 1.3, -0.9}},
	} {
		pose := m.Pose(turn, at*lasts)
		if got := middle(m, pose, end); !near(got, want[0]) {
			t.Errorf("%v of the way along Turn the vane's end is at %v: at %v", at, got, want[0])
		}
		if got := middle(m, pose, green); !near(got, want[1]) {
			t.Errorf("%v of the way along Turn the flag is at %v: at %v", at, got, want[1])
		}
		if got := middle(m, pose, grey); !near(got, [3]float32{0, 0.25, 0}) {
			t.Errorf("%v of the way along Turn the base is at %v: where it stood", at, got)
		}
	}
}

// sliding is a document of one triangle a clip slides along x: at times, by values, running
// as runs says between them
func sliding(runs string, times, values []float32) (map[string]any, []byte) {
	doc, bin := triangle(4)
	views := doc["bufferViews"].([]any)
	accessors := doc["accessors"].([]any)
	add := func(numbers []float32, kind string, count int) int {
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin),
			"byteLength": 4 * len(numbers)})
		for _, f := range numbers {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
		}
		accessors = append(accessors, map[string]any{"bufferView": len(views) - 1,
			"componentType": 5126, "count": count, "type": kind})
		return len(accessors) - 1
	}
	spread := make([]float32, 0, 3*len(values))
	for _, v := range values {
		spread = append(spread, v, 0, 0)
	}
	in, out := add(times, "SCALAR", len(times)), add(spread, "VEC3", len(values))
	doc["bufferViews"], doc["accessors"] = views, accessors
	doc["buffers"] = []any{map[string]any{"byteLength": len(bin)}}
	doc["animations"] = []any{map[string]any{
		"name": "Slide",
		"channels": []any{map[string]any{"sampler": 0,
			"target": map[string]any{"node": 0, "path": "translation"}}},
		"samplers": []any{map[string]any{"input": in, "output": out, "interpolation": runs}},
	}}
	return doc, bin
}

func TestPose_AClipRunsBetweenItsKeysEvenlyInStepsOrAlongACurve(t *testing.T) {
	times := []float32{1, 2, 4}
	plain := []float32{0, 1, 3}
	// each key the slope it is come to by, its value and the slope it is left by
	curved := []float32{0, 0, 4, 0, 1, 0, 0, 3, 0}
	cases := []struct {
		runs   string
		values []float32
		want   map[float64]float32
	}{
		{"LINEAR", plain, map[float64]float32{0: 0, 0.25: 0.25, 1: 1, 2: 2, 3: 3, 9: 3}},
		{"STEP", plain, map[float64]float32{0: 0, 0.25: 0, 0.99: 0, 1: 1, 2.5: 1, 3: 3}},
		// leaving 0 by a slope of 4: 0.71875 a quarter of the way to 1; level between 1 and 3
		{"CUBICSPLINE", curved, map[float64]float32{0: 0, 0.25: 0.71875, 1: 1, 2: 2, 3: 3}},
	}
	for _, c := range cases {
		doc, bin := sliding(c.runs, times, c.values)
		m, err := gltf.Read(glb(t, doc, bin), nil)
		if err != nil {
			t.Fatal(c.runs, err)
		}
		clips := m.Clips()
		if len(clips) != 1 || clips[0].Name != "Slide" || clips[0].Lasts != 3 {
			t.Fatalf("%s: the clips %v: Slide, three seconds from its first key", c.runs, clips)
		}
		for at, want := range c.want {
			if got := m.Pose(0, at)[0][3]; math.Abs(float64(got-want)) > 1e-5 {
				t.Errorf("%s: %v s in the triangle is slid by %v: by %v", c.runs, at, got, want)
			}
		}
	}
}

func TestPose_AClipThatIsNotReadIsRefusedByName(t *testing.T) {
	cases := map[string]func(doc map[string]any){
		"runs BEZIER": func(doc map[string]any) {
			a := doc["animations"].([]any)[0].(map[string]any)
			a["samplers"].([]any)[0].(map[string]any)["interpolation"] = "BEZIER"
		},
		"kept as a matrix": func(doc map[string]any) {
			doc["nodes"] = []any{map[string]any{"mesh": 0, "matrix": []float32{
				1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}}}
		},
		"times": func(doc map[string]any) {
			doc["accessors"].([]any)[1].(map[string]any)["count"] = 2
		},
	}
	for want, spoil := range cases {
		doc, bin := sliding("LINEAR", []float32{0, 1, 2}, []float32{0, 1, 2})
		spoil(doc)
		_, err := gltf.Read(glb(t, doc, bin), nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a clip that %s is read with %v: refused, saying so", want, err)
		}
	}
}
