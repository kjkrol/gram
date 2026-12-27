package mosaic

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// rowMap is a map of four houses on a slope rising 0.3 a metre east, two 30 m apart at its
// west and two far east of them
func rowMap() Map {
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	on := &site.On{}
	on.Stand([]mapfile.Footprint{
		{Mid: geom.NewVec(50, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(80, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(200, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(216, 0), Size: geom.NewVec(10, 8)},
	}, g)
	return Map{Ground: g, Far: g, on: on}
}

func TestATerraceLaidAnewEndsAtTheRoadBuiltAndLeavesItsNeighboursPlanes(t *testing.T) {
	ts := Terraces{Face: Pavement}
	before := rowMap().terraced(ts)
	kept := before.on.Terraced()
	m := rowMap()
	m.kept = kept
	// a square laid across the plot south of the west house, as a road built there
	sq := []geom.Vec{geom.NewVec(30, 6), geom.NewVec(54, 6), geom.NewVec(54, 12),
		geom.NewVec(30, 12)}
	h := func(at geom.Vec) float32 { return 0.3 * at.X }
	m.on.Plazas = append(m.on.Plazas, site.Plaza{Kind: site.Square, Square: 0, Park: -1,
		Building: -1, Outline: sq, Heights: []float32{h(sq[0]), h(sq[1]), h(sq[2]), h(sq[3])},
		Middle: [][3]geom.Vec{{sq[0], sq[1], sq[2]}, {sq[0], sq[2], sq[3]}},
		Highs:  [][3]float32{{h(sq[0]), h(sq[1]), h(sq[2])}, {h(sq[0]), h(sq[2]), h(sq[3])}}})
	after := m.terraced(ts)
	if len(kept.Changed()) == 0 {
		t.Fatal("nothing laid anew round the road built")
	}
	for _, c := range kept.Changed() {
		if c.TopLeft.X > 120 {
			t.Errorf("laid anew at %v, far from the road", c)
		}
	}
	for _, tr := range after.on.Terraces {
		for _, r := range tr.Rings {
			for _, v := range r {
				if v.X > 30 && v.X < 54 && v.Y > 6+1e-3 {
					t.Errorf("a terrace's corner %v past the road's edge", v)
				}
			}
		}
	}
	// the neighbour's plane and the far houses' terraces stand as they stood
	for _, at := range []geom.Vec{geom.NewVec(80, 0), geom.NewVec(200, 0),
		geom.NewVec(216, 0)} {
		was, ok := before.terraces.at(at)
		now, ok2 := after.terraces.at(at)
		if !ok || !ok2 || was != now {
			t.Errorf("the terrace at %v stands at %v, was %v", at, now, was)
		}
	}
}

// terracedLevel is the level of decks with a row of houses north of its residential road,
// baked with terraces, and how
func terracedLevel(t *testing.T) (Map, string, Baking) {
	t.Helper()
	b := Baking{Terraces: Terraces{Face: Pavement}}
	edit := func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		var houses []string
		for x := 60; x <= 180; x += 20 {
			houses = append(houses, fmt.Sprintf(`{"type":"Feature","properties":`+
				`{"building":"house"},"geometry":{"type":"Polygon","coordinates":`+
				`[[[%d,311],[%d,311],[%d,319],[%d,319],[%d,311]]]}}`, x, x+10, x+10, x, x))
		}
		return bytes.Replace(data, []byte(`"features": [`),
			[]byte(`"features": [`+strings.Join(houses, ",")+","), 1)
	}
	_, dir := bakedBandsBy(t, "testdata/decks", false, edit, b)
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return m, dir, b
}

func TestRoadsRegroundOverTheTerracesTheBakeKept(t *testing.T) {
	m, dir, b := terracedLevel(t)
	side, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 256, 256
	t.Cleanup(func() { bakeSide, bakeReach = side, reach })
	if readTerraced(m.level) == nil {
		t.Fatal("the bake kept no terraces")
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	area := geom.NewAABB(geom.NewVec(40, 240), geom.NewVec(200, 300))
	// unlike are the squares baked anew over m's roads that differ from the level's own
	unlike := func(r *Regrounding, m Map) []string {
		t.Helper()
		tiles, err := r.Reground(m, m.Roads, area)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for at, g := range tiles {
			was, err := m.level.GroundOf(0, at[0], at[1])
			if err != nil {
				t.Fatal(err)
			}
			for i := range g.Meshes {
				b := &g.Meshes[i]
				k := slices.IndexFunc(was.Meshes, func(a mapfile.GroundMesh) bool {
					return a.Square == b.Square && a.Finest == b.Finest
				})
				if k < 0 {
					out = append(out, fmt.Sprint(b.Square.TopLeft))
					continue
				}
				if err := was.Read(k); err != nil {
					t.Fatal(err)
				}
				a := &was.Meshes[k]
				if !slices.Equal(a.Vertices, b.Vertices) || !slices.Equal(a.Indices, b.Indices) {
					out = append(out, fmt.Sprint(b.Square.TopLeft))
				}
			}
		}
		return out
	}
	r := NewRegrounding(b)
	if got := unlike(r, own); len(got) != 0 {
		t.Errorf("over its own roads, from the terraces kept, the squares %v differ", got)
	}
	if r.kept == nil {
		t.Error("the terraces kept not read")
	}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential"},
		Shape: mapfile.Line,
		Path:  []geom.Vec{geom.NewVec(50, 262), geom.NewVec(190, 262)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	tiles, err := r.Reground(more, more.Roads,
		geom.NewAABB(geom.NewVec(50, 258), geom.NewVec(60, 266)))
	if err != nil {
		t.Fatal(err)
	}
	baked := map[geom.AABB]bool{}
	for _, g := range tiles {
		for i := range g.Meshes {
			baked[g.Meshes[i].Square] = true
		}
	}
	moved := r.kept.Changed()
	if len(moved) == 0 {
		t.Fatal("no terrace laid anew under the road built")
	}
	// every square a terrace laid anew reaches is baked anew, no seam left between one baked
	// anew and one kept
	k := bakingOver(more.filled().held(more.Roads), more.Roads, m.level.Width, m.level.Height,
		b.filled(more), &site.Board{})
	for _, squares := range k.squaresOf(moved) {
		for _, sq := range squares {
			if !baked[sq] {
				t.Errorf("the square at %v a terrace laid anew reaches is not baked anew",
					sq.TopLeft)
			}
		}
	}
	// a level whose bake kept no terraces lays them whole, as it did
	if err := os.Remove(filepath.Join(dir, terracedFile)); err != nil {
		t.Fatal(err)
	}
	plain, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ownPlain, err := plain.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	r = NewRegrounding(b)
	if got := unlike(r, ownPlain); len(got) != 0 {
		t.Errorf("over its own roads, with no terraces kept, the squares %v differ", got)
	}
	if r.kept != nil {
		t.Error("terraces kept read where the level keeps none")
	}
}

func TestAnOuterVergeAlongPavedGroundIsPavedAndAlongOpenGroundGreen(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	b := site.Bed{Stretch: 0, Junction: -1, Footway: -1,
		Bands: []site.Band{{Kind: site.Verge}, {Kind: site.Lane}}}
	for x := float32(0); x <= 20; x += 10 {
		b.Sections = append(b.Sections, site.Section{Height: 1,
			At:  []geom.Vec{at(x, -4), at(x, -3), at(x, 3)},
			Out: [2]geom.Vec{at(0, -1), at(0, 1)}})
	}
	m := onMesh{paved: func(p geom.Vec) bool { return p.Y < -4 && p.X < 5 },
		pavedAs: Square}
	m.bed(&b, func(geom.Vec) (float32, bool) { return 1, true })
	count := map[Kind]int{}
	for _, k := range m.kinds {
		count[k]++
	}
	if count[Square] != 2 || count[Verge] != 2 {
		t.Errorf("the verge laid as %d triangles paved and %d green, want 2 and 2: along the "+
			"paved ground paved, along the open ground green", count[Square], count[Verge])
	}
}

// A verge lay half over the strip paved between its lane and a junction's corner laid on it: its
// middle past the strip, it stayed a wedge of green by the carriageway.
func TestAnOuterVergeLyingOnPavedGroundAnywhereAcrossItIsPaved(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	b := site.Bed{Stretch: 0, Junction: -1, Footway: -1,
		Bands: []site.Band{{Kind: site.Verge}, {Kind: site.Lane}}}
	for x := float32(0); x <= 20; x += 10 {
		b.Sections = append(b.Sections, site.Section{Height: 1,
			At:  []geom.Vec{at(x, -4), at(x, -3), at(x, 3)},
			Out: [2]geom.Vec{at(0, -1), at(0, 1)}})
	}
	m := onMesh{paved: func(p geom.Vec) bool { return p.Y > -3.3 && p.Y < -3 && p.X < 10 },
		pavedAs: Square}
	m.bed(&b, func(geom.Vec) (float32, bool) { return 1, true })
	count := map[Kind]int{}
	for _, k := range m.kinds {
		count[k]++
	}
	if count[Square] != 2 || count[Verge] != 2 {
		t.Errorf("the verge laid as %d triangles paved and %d green, want 2 and 2: paved "+
			"where a third of its width lies on paved ground, green past that",
			count[Square], count[Verge])
	}
}

func TestAFootwayOverPavedGroundIsDrawnAsThatGround(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	b := site.Bed{Stretch: -1, Junction: -1, Footway: 0,
		Bands: []site.Band{{Kind: site.Footway}}}
	for x := float32(0); x <= 20; x += 10 {
		b.Sections = append(b.Sections, site.Section{Height: 1,
			At:  []geom.Vec{at(x, -1), at(x, 1)},
			Out: [2]geom.Vec{at(0, -1), at(0, 1)}})
	}
	m := onMesh{paved: func(p geom.Vec) bool { return p.X < 10 }, pavedAs: Square}
	m.bed(&b, func(geom.Vec) (float32, bool) { return 1, true })
	count := map[Kind]int{}
	for _, k := range m.kinds {
		count[k]++
	}
	if count[Square] != 2 || count[Footway] != 2 {
		t.Errorf("the footway laid as %d triangles of the paved ground's and %d of its own, "+
			"want 2 and 2", count[Square], count[Footway])
	}
}

func TestTheGroundByATerracesEdgeIsFoundWithinTheFeet(t *testing.T) {
	m := rowMap().terraced(Terraces{Face: Pavement, Feet: 4})
	if m.terraces.feet != 4 || len(m.on.Terraces) == 0 {
		t.Fatalf("feet %v over %d terraces", m.terraces.feet, len(m.on.Terraces))
	}
	edge := m.on.Terraces[0].Rings[0][0]
	if !m.terraces.nearEdge(geom.NewVec(edge.X, edge.Y+3), 4) {
		t.Error("a place 3 m off a terrace's corner not near its edge")
	}
	if m.terraces.nearEdge(geom.NewVec(edge.X, edge.Y+300), 4) {
		t.Error("a place 300 m off near a terrace's edge")
	}
}

func TestTheGroundStandsARowAtItsOwnHeightsAlongATerracesWall(t *testing.T) {
	m := slopeMap().terraced(Terraces{Face: Pavement})
	bare, _ := m.unheld()
	box := geom.NewAABB(geom.NewVec(0, -50), geom.NewVec(120, 50))
	rows := m.terraces.edgeRows(box, bare, 0.5)
	if len(rows) == 0 {
		t.Fatal("no row along the walls of two terraces on a slope")
	}
	for _, p := range rows {
		if !p.Drawn || p.Keep != 0.5 {
			t.Errorf("a row's point at %v drawn %v keep %v, want the picture's alone", p.At,
				p.Drawn, p.Keep)
		}
		near := false
		for _, tr := range m.on.Terraces {
			for _, r := range tr.Rings {
				for k := range r {
					near = near || segmentOff(p.At, r[k], r[(k+1)%len(r)]) <= edgeRowOut+1e-3
				}
			}
		}
		if !near {
			t.Errorf("a row's point at %v not by a terrace's edge", p.At)
		}
		// a point on a terrace is the pair of one across the edge, at that one's height
		if m.terraces.on(p.At) >= 0 {
			paired := false
			for _, q := range rows {
				d := q.At.Sub(p.At)
				paired = paired || m.terraces.on(q.At) < 0 && q.Height == p.Height &&
					f32.Hypot(d.X, d.Y) < 2*edgeRowOut+1e-3
			}
			if !paired {
				t.Errorf("a row's point at %v on a terrace has no pair across the edge", p.At)
			}
			continue
		}
		if f32.Abs(p.Height-bare(p.At)) > 1e-3 {
			t.Errorf("a row's point at %v stands at %v, not at the ground's %v", p.At, p.Height,
				bare(p.At))
		}
	}
	if got := m.terraces.edgeRows(geom.NewAABB(geom.NewVec(500, 500),
		geom.NewVec(600, 600)), bare, 0.5); len(got) != 0 {
		t.Errorf("%d points of a row in a box with no terrace", len(got))
	}
}
