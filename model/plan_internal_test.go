package model

import (
	"math"
	"slices"
	"testing"
)

func TestPlan_AMeshTellsItsFilesRoomsDoorsStairsLampsAndLeafAsItStands(t *testing.T) {
	m := modelOf(t, "house.glb").Scaled(2)
	p := m.Plan()
	if len(p.Rooms) != 2 || len(p.Doors) != 1 || len(p.Stairs) != 1 || len(p.Lamps) != 2 {
		t.Fatalf("the house has %d rooms, %d doors, %d flights and %d lamps, want 2, 1, 1, 2",
			len(p.Rooms), len(p.Doors), len(p.Stairs), len(p.Lamps))
	}
	close := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	// twice as large: its front, Blender's -y, the way the mesh heads, +x
	ground, upper := p.Rooms[0], p.Rooms[1]
	if ground.Name != "room.ground" || !close(ground.Min[2], 0.1) || !close(ground.Max[2], 4.9) ||
		!close(ground.Max[0], 2.8) || !close(ground.Min[0], -2.8) || !close(ground.Max[1], 3.8) {
		t.Errorf("the ground room is %+v, want 5.6 deep, 7.6 wide, from 0.1 to 4.9 up", ground)
	}
	if !close(upper.Min[2], 5.1) || !close(upper.Max[2], 9.9) {
		t.Errorf("the upper room is %+v, want from 5.1 to 9.9 up", upper)
	}
	door := p.Doors[0]
	if !close(door.Min[0], 2.8) || !close(door.Max[0], 3.2) || !close(door.Min[1], -1) ||
		!close(door.Max[1], 1) || !close(door.Min[2], 0) || !close(door.Max[2], 4) {
		t.Errorf("the door is %+v, want in the front wall at x 3, 2 wide and 4 tall", door)
	}
	if !p.Leaf || !close(p.Hinge[0], 3) || !close(float32(math.Abs(float64(p.Hinge[1]))), 1) ||
		!close(p.Hinge[2], 0) {
		t.Errorf("its leaf hangs at %v (%v), want on a jamb of the door, on the floor",
			p.Hinge, p.Leaf)
	}
	flight := p.Stairs[0]
	if flight.Way != [2]float32{-1, 0} || !close(flight.Min[2], 0) || !close(flight.Max[2], 5) ||
		!close(flight.Max[0]-flight.Min[0], 5) || !close(flight.Max[1]-flight.Min[1], 1.6) {
		t.Errorf("the flight is %+v, want climbing away from the front, 5 long, 1.6 wide "+
			"and 5 up", flight)
	}
	if !close(p.Lamps[0][2], 4.6) || !close(p.Lamps[1][2], 9.6) || !ground.Holds(p.Lamps[0], 0) ||
		!upper.Holds(p.Lamps[1], 0) || ground.Holds(p.Lamps[1], 0) {
		t.Errorf("its lamps hang at %v, want one in each room, at 4.6 and 9.6", p.Lamps)
	}
	if r := m.Rests(); r.Hung {
		t.Errorf("a leaf is told as a part let down to rest: %+v", r)
	}
	if got := modelOf(t, "barrow.glb").Plan(); got.Leaf || len(got.Rooms) != 0 {
		t.Errorf("a barrow has a plan: %+v", got)
	}
}

func TestBuffers_ALeafsPosesReachFartherThanAPartLetDown(t *testing.T) {
	leaf, err := modelOf(t, "house.glb").Buffers()
	if err != nil {
		t.Fatal(err)
	}
	shaft, err := modelOf(t, "barrow.glb").Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if leaf.Bent.Reach != LeafReach || shaft.Bent.Reach != BendReach {
		t.Errorf("a leaf turns %v and a shaft %v either way, want %v and %v", leaf.Bent.Reach,
			shaft.Bent.Reach, float32(LeafReach), float32(BendReach))
	}
	if row := leaf.Bent.Row(0); row != float32(leaf.Bent.First)+float32(leaf.Bent.Steps)/2 {
		t.Errorf("shut the leaf is posed by the row %v, want the middle one of its %d", row,
			leaf.Bent.Steps)
	}
}

func TestBuffers_AVertexTellsItsRoomAndItsPaneAndTheRoomsLampsLieInThePoses(t *testing.T) {
	m := modelOf(t, "house.glb").Glazed("glass")
	b, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	var inside, panes, hung int
	for i := 0; i < len(b.Vertices); i += VertexWords {
		last := b.Vertices[i+VertexWords-1]
		room := last >> modelRoomShift & 0xff
		z := math.Float32frombits(b.Vertices[i+2])
		switch {
		case room == 1:
			inside++
			if z < 0.05 || z > 0.15 {
				t.Fatalf("a vertex at %v up lies in the ground room, want its boards alone", z)
			}
		case room != 0:
			t.Fatalf("a vertex lies in the room %d, which holds nothing", room)
		}
		if last>>24&modelGlazed != 0 {
			panes++
		}
		if last>>24&modelHung != 0 {
			hung++
		}
	}
	if inside != 24 || panes != 24 || hung != 24 {
		t.Errorf("%d vertices lie in a room, %d are a pane's and %d the leaf's, want a box's "+
			"24 each", inside, panes, hung)
	}
	if b.Lamps != b.Bent.First+b.Bent.Steps+1 || b.Rows != b.Lamps+2 {
		t.Fatalf("the lamps begin at the row %d of %d, want two rows after the leaf's poses "+
			"from %d", b.Lamps, b.Rows, b.Bent.First)
	}
	wide := PoseNumbers * b.Joints
	for room, want := range [][4]float32{{0, 0, 2.3, 2.25}, {0, 0, 4.8, 2.25}} {
		var got [4]float32
		for k := range got {
			at := 4 * ((b.Lamps+room)*wide + k)
			got[k] = math.Float32frombits(uint32(b.Poses[at]) | uint32(b.Poses[at+1])<<8 |
				uint32(b.Poses[at+2])<<16 | uint32(b.Poses[at+3])<<24)
		}
		for k := range got {
			if math.Abs(float64(got[k]-want[k])) > 1e-3 {
				t.Errorf("the lamp of the room %d is told as %v, want %v", room+1, got, want)
				break
			}
		}
	}
	if plain, _ := modelOf(t, "barrow.glb").Buffers(); plain.Lamps != 0 {
		t.Errorf("a barrow's lamps begin at the row %d, want none", plain.Lamps)
	}
}

func TestPanes_AreTheBoxesRoundTheRunsOfAMeshsPanesAsItStands(t *testing.T) {
	if got := modelOf(t, "house.glb").Panes(); len(got) != 0 {
		t.Errorf("a house of no panes named has panes %+v", got)
	}
	got := modelOf(t, "rooms.glb").Scaled(2).Glazed("glass").Panes()
	if len(got) != 2 {
		t.Fatalf("the house of two rooms has %d panes, want its two", len(got))
	}
	close := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	// twice as large, its front, Blender's -y, at x 7.75: the west room's pane over Blender's
	// x -6, a metre wide, the east one's over 4, 1.2 wide, both from 1 to 2 m up
	for _, p := range got {
		west := close(p.Min[1], 11) && close(p.Max[1], 13)
		east := close(p.Min[1], -9.2) && close(p.Max[1], -6.8)
		if !west && !east || p.Name != "glass" || !close(p.Min[0], 7.73) ||
			!close(p.Max[0], 7.77) || !close(p.Min[2], 2) || !close(p.Max[2], 4) {
			t.Errorf("a pane spans %+v, want one on the front of each room", p)
		}
	}
}

func TestPlan_AFlightsLineRunsFromItsFootThroughThePointsHungOnItToItsHead(t *testing.T) {
	near := func(a, b [2]float32) bool {
		return math.Abs(float64(a[0]-b[0])) < 1e-3 && math.Abs(float64(a[1]-b[1])) < 1e-3
	}
	lined := func(got, want [][2]float32) bool {
		if len(got) != len(want) {
			return false
		}
		for k := range got {
			if !near(got[k], want[k]) {
				return false
			}
		}
		return true
	}
	// twice as large: Blender's -y the mesh's x, its -x the mesh's y; the tower's flight a metre
	// wide from (-0.2, 2.9) in Blender, a quarter turned at (2.9, 2.9), its head at (2.9, 0.1)
	f := modelOf(t, "tower.glb").Scaled(2).Plan().Stairs[0]
	if want := [][2]float32{{-5.8, 0.4}, {-5.8, -5.8}, {-0.2, -5.8}}; !lined(f.Line, want) ||
		f.Wide != 2 || f.Way != [2]float32{0, -1} {
		t.Errorf("the tower's flight runs %v, %v wide, climbing %v; want %v, 2 wide, climbing "+
			"-y first", f.Line, f.Wide, f.Way, want)
	}
	if !near([2]float32{f.Min[0], f.Min[1]}, [2]float32{-6.8, -6.8}) ||
		!near([2]float32{f.Max[0], f.Max[1]}, [2]float32{-0.2, 0.4}) || f.Min[2] != 0 ||
		math.Abs(float64(f.Max[2]-8)) > 1e-3 {
		t.Errorf("the tower's flight spans %v to %v, want its band round the turn from "+
			"(-6.8, -6.8) to (-0.2, 0.4), 8 up", f.Min, f.Max)
	}
	s := modelOf(t, "house.glb").Scaled(2).Plan().Stairs[0]
	if want := [][2]float32{{2.5, -2.8}, {-2.5, -2.8}}; !lined(s.Line, want) ||
		math.Abs(float64(s.Wide-1.6)) > 1e-3 {
		t.Errorf("the house's straight flight runs %v, %v wide; want %v from the middle of its "+
			"foot end to its head end, 1.6 wide", s.Line, s.Wide, want)
	}
}

func TestPlan_AFlightTurnsOnALandingWherePointsNamedSoAreHung(t *testing.T) {
	f := modelOf(t, "hall.glb").Plan().Stairs[0]
	if want := []bool{false, true, true, false}; len(f.Landing) != len(want) ||
		len(f.Line) != len(want) {
		t.Fatalf("the hall's flight runs %v turning on landings %v, want four points, the "+
			"middle two landings", f.Line, f.Landing)
	}
	for k, want := range []bool{false, true, true, false} {
		if f.Landing[k] != want {
			t.Errorf("the hall's flight turns on a landing at its point %d %v, want %v", k,
				f.Landing[k], want)
		}
	}
	if s := modelOf(t, "tower.glb").Plan().Stairs[0]; slices.Contains(s.Landing, true) {
		t.Errorf("the tower's winders turn on landings %v, want none", s.Landing)
	}
}

func TestBuffers_APartHungOnARoomIsOfItWhereverItLies(t *testing.T) {
	b, err := modelOf(t, "tied.glb").Buffers()
	if err != nil {
		t.Fatal(err)
	}
	// by its height: the reveal half in the front wall hung on the upper room, the tread over
	// the ground room's ceiling hung on it, the sill half in the wall hung on neither, its faces
	// in the room of it and those reaching out of none
	parts := []struct {
		name      string
		low, high float32
		want      uint32
	}{
		{"reveal", 3.4, 3.6, 2},
		{"tread", 2.4, 2.6, 1},
		{"sill", 0.9, 1.1, 0},
	}
	seen, none := make([]int, len(parts)), make([]int, len(parts))
	for i := 0; i < len(b.Vertices); i += VertexWords {
		z := math.Float32frombits(b.Vertices[i+2])
		room := b.Vertices[i+VertexWords-1] >> modelRoomShift & 0xff
		for k, p := range parts {
			if z < p.low || z > p.high {
				continue
			}
			seen[k]++
			if room == 0 {
				none[k]++
			}
			if p.want > 0 && room != p.want {
				t.Errorf("a vertex of the %s at %v up is of the room %d, want %d", p.name, z, room,
					p.want)
			}
		}
	}
	for k, p := range parts {
		if seen[k] != 24 {
			t.Errorf("the %s has %d vertices, want a box's 24", p.name, seen[k])
		}
	}
	if none[2] == 0 || none[2] == seen[2] {
		t.Errorf("%d of the sill's %d vertices are of no room, want those reaching out of it",
			none[2], seen[2])
	}
}
