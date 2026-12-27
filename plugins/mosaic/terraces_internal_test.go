package mosaic

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// slopeMap is a map of two houses apart on a slope rising 0.3 a metre east, their ground laid
// level under each as the bands' bake lays it
func slopeMap() Map {
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	on := &site.On{}
	on.Stand([]mapfile.Footprint{
		{Mid: geom.NewVec(50, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(66, 0), Size: geom.NewVec(10, 8)},
	}, g)
	return Map{Ground: g, Far: g, on: on}
}

func TestTerracesUnsetLeaveTheGroundAsItIs(t *testing.T) {
	m := slopeMap()
	got := m.terraced(Terraces{})
	if got.terraces != nil || len(got.on.Terraces) != 0 {
		t.Fatal("terraces laid with none asked for")
	}
	for _, at := range []geom.Vec{geom.NewVec(50, 0), geom.NewVec(58, 3)} {
		if got.Ground(at) != m.Ground(at) {
			t.Errorf("the ground at %v moved to %v from %v", at, got.Ground(at), m.Ground(at))
		}
	}
}

func TestTerracesHoldTheGroundOnTheirPlanes(t *testing.T) {
	m := slopeMap().terraced(Terraces{Face: Pavement})
	ts := m.on.Terraces
	if len(ts) != 2 {
		t.Fatalf("%d terraces, want one a house", len(ts))
	}
	for _, at := range []geom.Vec{geom.NewVec(50, 0), geom.NewVec(44, 6), geom.NewVec(66, -5),
		geom.NewVec(70, 7)} {
		i := m.terraces.on(at)
		if i < 0 {
			t.Errorf("%v on no terrace", at)
			continue
		}
		if want := ts[i].Height(at); m.Ground(at) != want {
			t.Errorf("the ground at %v stands at %v, want its terrace's %v", at, m.Ground(at), want)
		}
		bare, _ := m.unheld()
		if bare(at) != m.Ground(at) {
			t.Errorf("the relief a cell is told by at %v is %v, not its terrace's", at, bare(at))
		}
	}
	if at := geom.NewVec(30, 0); m.Ground(at) != 0.3*at.X {
		t.Errorf("the ground off the terraces at %v stands at %v, want the relief's", at,
			m.Ground(at))
	}
	// the lower terrace, west, faces the higher one's wall standing out of the higher
	high := 0
	if ts[1].Height(geom.NewVec(58, 0)) > ts[0].Height(geom.NewVec(58, 0)) {
		high = 1
	}
	out := 0
	for _, w := range ts[high].Walls {
		if w.Out && w.A.X > 57 && w.A.X < 59 && w.High[0]-w.Low[0] > 1 {
			out++
		}
	}
	if out == 0 {
		t.Error("no wall down from the higher terrace to the lower between the houses")
	}
	for _, p := range m.on.Plazas {
		b := m.on.Buildings[p.Building]
		want := ts[m.terraces.on(b.Mid)].Height(b.Mid) - mapfile.FloorOver
		if f32.Abs(p.Heights[0]-want) > 1e-3 {
			t.Errorf("the ground under the house at %v at %v, want its terrace's %v", b.Mid,
				p.Heights[0], want)
		}
	}
}

func TestTerracesAreLaidAsTopsAndWalls(t *testing.T) {
	m := slopeMap().terraced(Terraces{Top: Square, Face: Pavement})
	var add onMesh
	walls := 0
	for i := range m.on.Terraces {
		tr := &m.on.Terraces[i]
		add.terrace(tr, Square, Pavement, m.terraces.banked)
		walls += len(tr.Walls)
	}
	tops, faces := 0, 0
	for _, k := range add.kinds {
		switch k {
		case Square:
			tops++
		case Pavement:
			faces++
		}
	}
	if tops == 0 || faces != 2*walls || len(add.taken) == 0 {
		t.Errorf("%d triangles of tops, %d of %d walls' faces, %d pieces taken", tops, faces,
			walls, len(add.taken))
	}
	for i := range m.on.Terraces {
		tr := &m.on.Terraces[i]
		var one onMesh
		one.terrace(tr, Square, Pavement, m.terraces.banked)
		for k := range one.kinds {
			if one.kinds[k] != Square {
				continue
			}
			for c := range 3 {
				p := one.pos[9*k+3*c:]
				at := geom.NewVec(p[0], p[1])
				if f32.Abs(p[2]-tr.Height(at)) > 1e-3 {
					t.Errorf("a top's corner at %v stands at %v, its plane there at %v", at, p[2],
						tr.Height(at))
				}
			}
		}
	}
}

func TestATerraceEndsAtARoadBuiltAcrossItsPlot(t *testing.T) {
	m := slopeMap()
	before := m.terraced(Terraces{Face: Pavement})
	far := 0.0
	for _, r := range before.on.Terraces[0].Rings {
		for _, v := range r {
			far = max(far, float64(v.Y))
		}
	}
	if far < 8 {
		t.Fatalf("the plot reaches %v m south, want past the road to come", far)
	}
	// a square laid across the plots south of the houses, as a road built there
	m = slopeMap()
	sq := []geom.Vec{geom.NewVec(30, 6), geom.NewVec(90, 6), geom.NewVec(90, 12),
		geom.NewVec(30, 12)}
	h := func(at geom.Vec) float32 { return 0.3 * at.X }
	m.on.Plazas = append(m.on.Plazas, site.Plaza{Kind: site.Square, Square: 0, Park: -1,
		Building: -1, Outline: sq, Heights: []float32{h(sq[0]), h(sq[1]), h(sq[2]), h(sq[3])},
		Middle: [][3]geom.Vec{{sq[0], sq[1], sq[2]}, {sq[0], sq[2], sq[3]}},
		Highs:  [][3]float32{{h(sq[0]), h(sq[1]), h(sq[2])}, {h(sq[0]), h(sq[2]), h(sq[3])}}})
	after := m.terraced(Terraces{Face: Pavement})
	for _, tr := range after.on.Terraces {
		for _, r := range tr.Rings {
			for _, v := range r {
				if v.Y > 6+1e-3 {
					t.Errorf("a terrace's corner %v past the road's edge", v)
				}
			}
		}
	}
}

func TestARoadsBankGivesWayToATerraceAlongIt(t *testing.T) {
	m := &onMesh{}
	m.band(Roadside, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
	sq := []geom.Vec{geom.NewVec(2, -1), geom.NewVec(5, -1), geom.NewVec(5, 5), geom.NewVec(2, 5)}
	tr := &site.Terrace{Rings: [][]geom.Vec{sq},
		Middle: [][3]geom.Vec{{sq[0], sq[1], sq[2]}, {sq[0], sq[2], sq[3]}}}
	m.terrace(tr, Square, Pavement, func(geom.Vec) float32 { return 0 })
	m.yield([]laidBy{{tris: [2]int{0, 2}}, {tris: [2]int{2, 4}, taken: [2]int{0, 2}, rank: 2}})
	var bank float32
	for k := range m.kinds {
		if p := m.pos[9*k : 9*k+9]; m.kinds[k] == Roadside {
			bank += f32.Abs((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1])) / 2
		}
	}
	if f32.Abs(bank-8) > 0.01 {
		t.Errorf("%g m² of a bank of 16 left, half of it under a terrace", bank)
	}
}

func TestAnApronIsLaidAsItsSurfaceAndItsKerbs(t *testing.T) {
	sq := []geom.Vec{geom.NewVec(0, 0), geom.NewVec(4, 0), geom.NewVec(4, 1), geom.NewVec(0, 1)}
	a := &site.Apron{Rings: [][]geom.Vec{sq},
		Middle: [][3]geom.Vec{{sq[0], sq[1], sq[2]}, {sq[0], sq[2], sq[3]}},
		Highs:  [][3]float32{{0.12, 0.12, 0.2}, {0.12, 0.2, 0.2}},
		Walls: []site.TerraceWall{{A: sq[0], B: sq[1], Low: [2]float32{0, 0},
			High: [2]float32{0.12, 0.12}, Out: true}}}
	var m onMesh
	m.apron(a, Pavement, Square)
	if len(m.kinds) != 4 || len(m.taken) != 2 {
		t.Fatalf("%d triangles and %d pieces taken, want two of its surface, two of its kerb "+
			"and its two triangles", len(m.kinds), len(m.taken))
	}
	for k := range 2 {
		if z := m.pos[9*k+2]; z != 0.12 && z != 0.2 {
			t.Errorf("the surface's corner at %v, not the apron's", z)
		}
	}
	if m.kinds[2] != Pavement || m.kinds[3] != Pavement {
		t.Errorf("a kerb of the apron in %v, want the apron's own", m.kinds[2:])
	}
	// a face as high as a wall is of the walls' surface
	a.Walls[0].High = [2]float32{0.8, 0.8}
	var tall onMesh
	tall.apron(a, Pavement, Square)
	if tall.kinds[2] != Square || tall.kinds[3] != Square {
		t.Errorf("an apron's face 0.8 m high in %v, want the walls' surface", tall.kinds[2:])
	}
}

func TestASurfaceCrossingATilesSeamIsKeptOnceEachSideItsPart(t *testing.T) {
	c := func(x, y, z float32) corner { return corner{at: geom.NewVec(x, y), height: z} }
	tri := [3]corner{c(2, 0, 1), c(18, 2, 1.8), c(4, 9, 1.4)}
	area := func(ps [][3]corner) float32 {
		var a float32
		for _, p := range ps {
			u, v := p[1].at.Sub(p[0].at), p[2].at.Sub(p[0].at)
			a += f32.Abs(u.X*v.Y-u.Y*v.X) / 2
		}
		return a
	}
	west := clippedTo(tri, geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(10, 10)))
	east := clippedTo(tri, geom.NewAABB(geom.NewVec(10, 0), geom.NewVec(20, 10)))
	if whole := area([][3]corner{tri}); f32.Abs(area(west)+area(east)-whole) > 1e-3 {
		t.Errorf("the two parts cover %v and %v, want the triangle's %v between them",
			area(west), area(east), whole)
	}
	for _, p := range west {
		for _, q := range p {
			if q.at.X > 10+1e-4 {
				t.Errorf("a corner %v of the west part past the seam", q.at)
			}
		}
	}
}

func TestAHighBankStandsAsAWallOfTheStructure(t *testing.T) {
	ground := func(geom.Vec) (float32, bool) { return 0, true }
	end := func(x float32, z float32) bankEnd {
		e := bankEnd{rim: corner3{x, 0, z}, out: geom.NewVec(0, 1)}
		e.foot, e.cut = footOf(ground, geom.NewVec(x, 0), e.out, z)
		return e
	}
	for _, c := range []struct {
		high       float32
		wall, bank bool
	}{{1, false, true}, {5, true, false}} {
		m := onMesh{offMesh: offMesh{structure: Square}, bankWall: 2}
		m.bank(ground, end(0, c.high), end(8, c.high))
		walls, banks := 0, 0
		for _, k := range m.kinds {
			switch k {
			case Square:
				walls++
			case Roadside:
				banks++
			}
		}
		if (walls > 0) != c.wall || (banks > 0) != c.bank {
			t.Errorf("a road %v m over the ground: %d triangles of wall, %d of bank", c.high,
				walls, banks)
		}
	}
}

func TestABanksHeightsAreTheGroundsForEverythingThatAsksThem(t *testing.T) {
	m := slopeMap().terraced(Terraces{Face: Pavement, Bank: 0.5})
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	bare, _ := m.unheld()
	box := geom.NewAABB(geom.NewVec(0, -50), geom.NewVec(120, 50))
	rows := m.terraces.edgeRows(box, func(at geom.Vec) float32 {
		return g(at) + m.terraces.banked(at)
	}, 0.5)
	banked, feet, pairs := 0, 0, 0
	for _, p := range rows {
		// a point on a terrace is the pair of one across the edge, at that one's height
		if m.terraces.on(p.At) >= 0 {
			paired := false
			for _, q := range rows {
				d := q.At.Sub(p.At)
				paired = paired || m.terraces.on(q.At) < 0 && q.Height == p.Height &&
					f32.Hypot(d.X, d.Y) < 2*edgeRowOut+1e-3
			}
			if !paired {
				t.Errorf("a row's point %v on a terrace has no pair across the edge", p.At)
			}
			pairs++
			continue
		}
		bank := m.on.Bank(p.At)
		if bank == 0 {
			feet++
		} else {
			banked++
		}
		want := g(p.At) + bank
		for name, f := range map[string]func(geom.Vec) float32{"ground": m.Ground, "far": m.Far,
			"relief": bare, "row": func(geom.Vec) float32 { return p.Height }} {
			if got := f(p.At); f32.Abs(got-want) > 1e-4 {
				t.Errorf("the %s at %v on a bank stands at %v, want %v", name, p.At, got, want)
			}
		}
	}
	if banked == 0 || feet == 0 || pairs == 0 {
		t.Fatalf("%d points of a row on a bank, %d at its foot and %d pairs on a terrace, want all",
			banked, feet, pairs)
	}
	// a row's point stands just past each corner a wall to the open ground is told at, so the
	// ground's edge runs as the wall's foot does
	at := map[[2]int32]bool{}
	for _, p := range rows {
		at[[2]int32{int32(p.At.X * 100), int32(p.At.Y * 100)}] = true
	}
	for _, tr := range m.on.Terraces {
		for _, w := range tr.Walls {
			d := w.B.Sub(w.A)
			l := f32.Hypot(d.X, d.Y)
			out := geom.NewVec(d.Y/l*edgeRowOut, -d.X/l*edgeRowOut)
			past, mid := w.A.Add(out), geom.NewVec((w.A.X+w.B.X)/2+out.X, (w.A.Y+w.B.Y)/2+out.Y)
			if m.terraces.on(mid) >= 0 || m.terraces.on(past) >= 0 || m.on.Bank(past) == 0 {
				continue
			}
			found := false
			for dx := int32(-5); dx <= 5 && !found; dx++ {
				for dy := int32(-5); dy <= 5 && !found; dy++ {
					found = at[[2]int32{int32(past.X*100) + dx, int32(past.Y*100) + dy}]
				}
			}
			if !found {
				t.Errorf("no row's point by the corner of a wall at %v", w.A)
			}
		}
	}
}

func TestAWallOverABankStandsDownToTheGroundsOwn(t *testing.T) {
	m := slopeMap().terraced(Terraces{Top: Square, Face: Pavement, Bank: 0.5})
	// the heights of the walls' corners summed
	feet := func(banked func(geom.Vec) float32) float32 {
		sum := float32(0)
		for i := range m.on.Terraces {
			var one onMesh
			one.terrace(&m.on.Terraces[i], Square, Pavement, banked)
			for k := range one.kinds {
				if one.kinds[k] == Pavement {
					sum += one.pos[9*k+2] + one.pos[9*k+5] + one.pos[9*k+8]
				}
			}
		}
		return sum
	}
	raised := float32(0)
	for i := range m.on.Terraces {
		for _, w := range m.on.Terraces[i].Walls {
			if w.Out {
				raised = max(raised, m.terraces.banked(w.A), m.terraces.banked(w.B))
			}
		}
	}
	if raised <= 0 {
		t.Fatal("no wall of a terrace on a slope over ground banked up to it")
	}
	bare := feet(func(geom.Vec) float32 { return 0 })
	if got := feet(m.terraces.banked); got > bare-raised/2 {
		t.Errorf("the walls' corners sum to %v, want under %v by a bank of %v", got, bare, raised)
	}
}
