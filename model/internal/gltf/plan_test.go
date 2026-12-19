package gltf_test

import (
	"math"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// span is the box square to the file round b's corners
func span(b gltf.Box) (lo, hi [3]float32) {
	lo, hi = b.Corners[0], b.Corners[0]
	for _, c := range b.Corners {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], c[k]), max(hi[k], c[k])
		}
	}
	return lo, hi
}

func TestPlan_AFilesCubesNamedRoomDoorAndStairsAreItsInsideItsLampsPoints(t *testing.T) {
	m := read(t, "house.glb")
	p := m.Plan
	if len(p.Rooms) != 2 || len(p.Doors) != 1 || len(p.Stairs) != 1 || len(p.Lamps) != 2 {
		t.Fatalf("the house has %d rooms, %d doors, %d flights and %d lamps, want 2, 1, 1, 2",
			len(p.Rooms), len(p.Doors), len(p.Stairs), len(p.Lamps))
	}
	for _, c := range []struct {
		box    gltf.Box
		name   string
		lo, hi [3]float32
	}{
		{p.Rooms[0], "room.ground", [3]float32{-1.9, 0.05, -1.4}, [3]float32{1.9, 2.45, 1.4}},
		{p.Rooms[1], "room.upper", [3]float32{-1.9, 2.55, -1.4}, [3]float32{1.9, 4.95, 1.4}},
		{p.Doors[0], "door.front", [3]float32{-0.5, 0, 1.4}, [3]float32{0.5, 2, 1.6}},
		{p.Stairs[0], "stairs", [3]float32{1, 0, -1.25}, [3]float32{1.8, 2.5, 1.25}},
	} {
		lo, hi := span(c.box)
		if c.box.Name != c.name || !near(lo, c.lo) || !near(hi, c.hi) {
			t.Errorf("%q spans %v to %v, want %q from %v to %v", c.box.Name, lo, hi, c.name,
				c.lo, c.hi)
		}
	}
	// turned a quarter, the flight's own x runs to Blender's +y, the file's -z
	s := p.Stairs[0]
	if way := [3]float32{s.Corners[1][0] - s.Corners[0][0], s.Corners[1][1] - s.Corners[0][1],
		s.Corners[1][2] - s.Corners[0][2]}; !near(way, [3]float32{0, 0, -2.5}) {
		t.Errorf("the flight's x runs %v, want 2.5 along the file's -z", way)
	}
	if !near(p.Lamps[0], [3]float32{0, 2.3, 0}) || !near(p.Lamps[1], [3]float32{0, 4.8, 0}) {
		t.Errorf("its lamps hang at %v, want over the middle at 2.3 and 4.8", p.Lamps)
	}
	if got := read(t, "box.glb").Plan; len(got.Rooms)+len(got.Doors)+len(got.Lamps) != 0 {
		t.Errorf("a box of no such node has a plan: %+v", got)
	}
}

func TestBent_ALeafTurnsAboutTheUprightLineThroughItsOriginAndTheHouseStays(t *testing.T) {
	m := read(t, "house.glb")
	if m.Hung == nil || !m.Hung.Upright || !near(m.Hung.Hinge, [3]float32{-0.5, 0, 1.5}) {
		t.Fatalf("the leaf is hung as %+v, want upright at (-0.5, 0, 1.5)", m.Hung)
	}
	red := func(v gltf.Vertex) bool { return v.Hung }
	grey := func(v gltf.Vertex) bool { return !v.Hung }
	for _, v := range m.Vertices {
		if isRed := v.Colour[0] > 0.9 && v.Colour[1] < 0.1; v.Hung != isRed {
			t.Fatalf("a vertex of the colour %v is hung: %v", v.Colour, v.Hung)
		}
	}
	still := middle(m, m.Bent(0), grey)
	if got := middle(m, m.Bent(0), red); !near(got, [3]float32{0, 1, 1.5}) {
		t.Fatalf("shut the leaf's middle is at %v, want (0, 1, 1.5)", got)
	}
	for _, by := range []float64{math.Pi / 2, -math.Pi / 2} {
		pose := m.Bent(by)
		got := middle(m, pose, red)
		// half its width off the hinge, square to the wall, either side of it by the turn's sign
		if math.Abs(float64(got[0]+0.5)) > 1e-4 || math.Abs(float64(got[1]-1)) > 1e-4 ||
			math.Abs(math.Abs(float64(got[2]-1.5))-0.5) > 1e-4 {
			t.Errorf("turned by %.2f the leaf's middle is at %v, want half a metre off its "+
				"hinge at (-0.5, 1, 1.5) square to the wall", by, got)
		}
		if side := middle(m, pose, grey); !near(side, still) {
			t.Errorf("turned by %.2f the house's middle moved to %v from %v", by, side, still)
		}
	}
	a, b := middle(m, m.Bent(math.Pi/2), red), middle(m, m.Bent(-math.Pi/2), red)
	if math.Abs(float64(a[2]-b[2])) < 0.9 {
		t.Errorf("turned either way the leaf's middle is at %v and %v, want either side of "+
			"the wall", a, b)
	}
}

func TestPlan_ThePointsHungOnAFlightAreItsLineByTheirNamesAndNothingElse(t *testing.T) {
	p := read(t, "tower.glb").Plan
	if len(p.Rooms) != 2 || len(p.Doors) != 1 || len(p.Stairs) != 1 || len(p.Lamps) != 2 {
		t.Fatalf("the tower has %d rooms, %d doors, %d flights and %d lamps, want 2, 1, 1, 2",
			len(p.Rooms), len(p.Doors), len(p.Stairs), len(p.Lamps))
	}
	// Blender's (x, y, z) the file's (x, z, -y)
	want := [][3]float32{{2.9, 2, -2.9}, {2.9, 4, -0.1}}
	if got := p.Stairs[0].Points; len(got) != 2 || !near(got[0], want[0]) ||
		!near(got[1], want[1]) {
		t.Errorf("the flight's points are %v, want %v", got, want)
	}
	if got := read(t, "house.glb").Plan.Stairs[0].Points; len(got) != 0 {
		t.Errorf("a straight flight has points %v, want none", got)
	}
}
