package mapfile_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// a storey of a deck crossing a cell from west to east, rising 2 m over 100 m and leaning a
// tenth to its left, and a hub at its east end with a leg to its middle
func deckStorey() mapfile.Storey {
	v := geom.NewVec
	return mapfile.Storey{Cell: 41, Level: 2, Complex: 7, Thickness: 1.2, Room: 5,
		Nodes: []mapfile.StoreyNode{
			{At: v(0, 50), Height: 10, Kind: mapfile.NodeCrossing, Neighbour: 3, Level: 1},
			{At: v(100, 50), Height: 12, Kind: mapfile.NodeJoint},
			{At: v(110, 50), Height: 12.5, Kind: mapfile.NodeJoint},
			{At: v(110, 60), Height: 12.5, Kind: mapfile.NodeDead},
		},
		Ways: []mapfile.StoreyWay{
			{From: 0, To: 1, Half: 4, Stations: []mapfile.Station{
				{At: v(0, 50), Height: 10, Tilt: 0.1},
				{At: v(40, 50), Height: 10.8, Tilt: 0.1},
				{At: v(100, 50), Height: 12, Tilt: 0.1},
			}},
			{From: 1, To: 2, Half: 4, Stations: []mapfile.Station{
				{At: v(100, 50), Height: 12},
				{At: v(110, 50), Height: 12.5},
			}},
			{From: 2, To: 3, Half: 2.5, Under: true, Stations: []mapfile.Station{
				{At: v(110, 50), Height: 12.5, Tilt: -0.03},
				{At: v(110, 60), Height: 12.5, Tilt: -0.03},
			}},
		},
		Hubs: []mapfile.StoreyHub{{
			Outline: []geom.Vec{v(100, 40), v(120, 40), v(120, 60), v(100, 60)},
			Lines:   [][2]geom.Vec{{v(100, 54), v(100, 46)}, {v(120, 46), v(120, 54)}},
			Heights: []float32{12, 13},
		}},
	}
}

func TestATilesStoreysAreReadAsTheyWereKept(t *testing.T) {
	_, _, dir := cut(t)
	kept := []mapfile.Storey{deckStorey(), {Cell: 3, Level: 1, Complex: 7, Room: 5,
		Nodes: []mapfile.StoreyNode{
			{At: geom.NewVec(-10, 50), Height: -4.25, Kind: mapfile.NodeLanding},
			{At: geom.NewVec(0, 50), Height: 10, Kind: mapfile.NodeCrossing, Level: 2},
		},
		Ways: []mapfile.StoreyWay{{From: 0, To: 1, Half: 4, Stations: []mapfile.Station{
			{At: geom.NewVec(-10, 50), Height: -4.25, Tilt: 0.1},
			{At: geom.NewVec(0, 50), Height: 10, Tilt: 0.1},
		}}}}}
	const rules = 9
	if err := mapfile.KeepStoreys(dir, 0, 0, rules, kept); err != nil {
		t.Fatal(err)
	}
	told := map[string]int{"a cell needing more than three storeys": 2}
	if err := mapfile.KeepStoreyed(dir, "level.yaml", told, true); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ok, said, err := l.StoreysKept(); !ok || err != nil || len(said) != 1 ||
		said["a cell needing more than three storeys"] != 2 {
		t.Fatalf("the manifest says %v, %v: %v", ok, said, err)
	}
	if !l.TubesFloored() {
		t.Error("a level whose ground lays its tubes' floors does not say so")
	}
	read, err := l.StoreysOf(0, 0, rules)
	if err != nil || len(read) != len(kept) {
		t.Fatalf("the tile's storeys read as %v: %v", read, err)
	}
	if _, err := l.StoreysOf(0, 0, rules+1); err == nil {
		t.Error("storeys laid by other rules read")
	}
	if none, err := l.StoreysOf(1, 0, rules); none != nil || err != nil {
		t.Errorf("a tile keeping none read as %v, %v", none, err)
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1.0/256 }
	vnear := func(a, b geom.Vec) bool { return near(a.X, b.X) && near(a.Y, b.Y) }
	for i, w := range kept {
		r := read[i]
		if r.Cell != w.Cell || r.Level != w.Level || r.Complex != w.Complex ||
			!near(r.Thickness, w.Thickness) || !near(r.Room, w.Room) ||
			len(r.Nodes) != len(w.Nodes) || len(r.Ways) != len(w.Ways) ||
			len(r.Hubs) != len(w.Hubs) {
			t.Fatalf("the storey %d read as %+v, kept as %+v", i, r, w)
		}
		for k, n := range w.Nodes {
			if m := r.Nodes[k]; !vnear(m.At, n.At) || !near(m.Height, n.Height) ||
				m.Kind != n.Kind || m.Neighbour != n.Neighbour || m.Level != n.Level {
				t.Errorf("the storey %d's node %d read as %+v, kept as %+v", i, k, m, n)
			}
		}
		for k, wy := range w.Ways {
			ry := r.Ways[k]
			if ry.From != wy.From || ry.To != wy.To || !near(ry.Half, wy.Half) ||
				ry.Under != wy.Under || len(ry.Stations) != len(wy.Stations) {
				t.Fatalf("the storey %d's way %d read as %+v, kept as %+v", i, k, ry, wy)
			}
			for j, st := range wy.Stations {
				if rs := ry.Stations[j]; !vnear(rs.At, st.At) || !near(rs.Height, st.Height) ||
					math.Abs(float64(rs.Tilt-st.Tilt)) > 1e-4 {
					t.Errorf("the storey %d's way %d's station %d read as %+v, kept as %+v", i,
						k, j, rs, st)
				}
			}
		}
		for k, h := range w.Hubs {
			rh := r.Hubs[k]
			if len(rh.Outline) != len(h.Outline) || len(rh.Lines) != len(h.Lines) {
				t.Fatalf("the hub read as %+v, kept as %+v", rh, h)
			}
			for j := range h.Lines {
				if !vnear(rh.Lines[j][0], h.Lines[j][0]) || !vnear(rh.Lines[j][1], h.Lines[j][1]) ||
					!near(rh.Heights[j], h.Heights[j]) {
					t.Errorf("the hub's line %d read as %v at %g", j, rh.Lines[j], rh.Heights[j])
				}
			}
		}
	}
	file := filepath.Join(dir, "3", "0_0", "storeys.bin")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, 5, 13, len(raw) - 3} {
		bad := append([]byte(nil), raw...)
		bad[at] ^= 0x5a
		if err := os.WriteFile(file, bad, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := l.StoreysOf(0, 0, rules); err == nil {
			t.Errorf("the byte %d changed, the storeys read", at)
		}
	}
	if err := mapfile.KeepStoreys(dir, 0, 0, rules, nil); err != nil {
		t.Fatal(err)
	}
	if none, err := l.StoreysOf(0, 0, rules); none != nil || err != nil {
		t.Errorf("a tile told to keep none read as %v, %v", none, err)
	}
}

func TestALevelWithoutStoreysSaysNone(t *testing.T) {
	_, _, dir := cut(t)
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ok, told, err := l.StoreysKept(); ok || told != nil || err != nil {
		t.Errorf("a level without storeys says %v, %v, %v", ok, told, err)
	}
	if l.TubesFloored() {
		t.Error("a level without storeys says its ground lays their tubes' floors")
	}
}

func TestAStoreyIsStoodOnWithinItsWaysAndHubs(t *testing.T) {
	s := deckStorey()
	v := geom.NewVec
	for _, c := range []struct {
		at     geom.Vec
		height float32
		off    float32
		on     bool
		why    string
	}{
		{v(20, 50), 10.4, 0, true, "on the deck's line, a fifth along"},
		{v(20, 53), 10.7, 3, true, "3 m to its left, a tenth higher a metre"},
		{v(70, 46), 11, -4, true, "on its right edge"},
		{v(70, 45), 10.9, -5, false, "a metre past its right edge"},
		{v(110, 50), 12.5, 0, true, "within the hub, between its lines"},
		{v(100.0001, 50), 12, 0, true, "on the hub's west line"},
		{v(110, 62), 12.44, 2, true, "past the tube's end, within its half"},
	} {
		h, off, on := s.At(c.at)
		if math.Abs(float64(h-c.height)) > 0.01 || math.Abs(float64(off-c.off)) > 0.01 ||
			on != c.on {
			t.Errorf("%s: %g high, %g off, on %v; want %g, %g, %v", c.why, h, off, on,
				c.height, c.off, c.on)
		}
	}
}

func TestAStoreyIsWalkedFromNodeToNode(t *testing.T) {
	s := deckStorey()
	walk, length := s.Walk(3, 0, nil)
	if math.Abs(float64(length-120)) > 1e-3 {
		t.Errorf("the walk is %g long, want 120", length)
	}
	want := []geom.Vec{geom.NewVec(110, 60), geom.NewVec(110, 50), geom.NewVec(100, 50),
		geom.NewVec(40, 50), geom.NewVec(0, 50)}
	if len(walk) != len(want) {
		t.Fatalf("the walk's stations %v", walk)
	}
	for i, at := range want {
		if walk[i].At != at {
			t.Errorf("the walk's station %d at %v, want %v", i, walk[i].At, at)
		}
	}
	if walk[0].Tilt != 0.03 || walk[3].Tilt != -0.1 {
		t.Errorf("walked back, the tilts %g and %g, want them to its left", walk[0].Tilt,
			walk[3].Tilt)
	}
	if none, l := s.Walk(0, 9, nil); none != nil || l != 0 {
		t.Errorf("a walk to no node is %v, %g long", none, l)
	}
}
