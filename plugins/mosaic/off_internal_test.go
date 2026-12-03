package mosaic

import (
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	usite "github.com/kjkrol/gram/plugins/underground/site"
)

const decksSide = 592

// bakedDecks is the level of testdata/decks cut into tiles of 256 m, its board laid and kept in
// them and baked a window of one part at a time, a part round it, its roads off the ground
// holding its heights where held
func bakedDecks(t *testing.T, held bool) (Map, string) {
	t.Helper()
	if !held {
		of := offOf
		offOf = func(*roads.Network, func(geom.Vec) float32) *site.Off { return nil }
		defer func() { offOf = of }()
	}
	dir := t.TempDir()
	if err := Cut(os.DirFS("testdata/decks"), "level.yaml", dir, Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml",
		worked.Lay(decksSide, decksSide).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	side, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 256, 256
	defer func() { bakeSide, bakeReach = side, reach }()
	if err := Bake(m, worked.Roads, decksSide, decksSide, dir, "level.yaml",
		Baking{}); err != nil {
		t.Fatal(err)
	}
	return worked, dir
}

// bakedTriangles are the triangles of the meshes a level's tiles keep for a level of detail
func bakedTriangles(t *testing.T, dir string, at lod.Level) []zdTri {
	t.Helper()
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var out []zdTri
	for row := range 3 {
		for col := range 3 {
			g, err := read.GroundOf(0, col, row)
			if err != nil || g == nil {
				t.Fatalf("tile %d,%d: %v", col, row, err)
			}
			for i := range g.Meshes {
				ms := &g.Meshes[i]
				if lod.Level(ms.Finest) > at || lod.Level(ms.Coarsest) < at {
					continue
				}
				if err := g.Read(i); err != nil {
					t.Fatal(err)
				}
				for k := 0; k+3 <= len(ms.Indices); k += 3 {
					var tr zdTri
					for v := range 3 {
						gv := g.Vertex(ms, int(ms.Indices[k+v]))
						tr.at[v], tr.z[v] = gv.At, gv.Height
						if v == 0 {
							tr.kind, tr.up, tr.under = Kind(gv.Kind), gv.Up, gv.Under
						}
					}
					out = append(out, tr)
				}
			}
		}
	}
	return out
}

type zdTri struct {
	at    [3]geom.Vec
	z     [3]float32
	up    [3]float32
	kind  Kind
	under bool
}

func (tr zdTri) mid() geom.Vec {
	return geom.NewVec((tr.at[0].X+tr.at[1].X+tr.at[2].X)/3, (tr.at[0].Y+tr.at[1].Y+tr.at[2].Y)/3)
}

func TestABakedLevelDrawsItsDeckAtItsHeightsAndItsTunnelsMouths(t *testing.T) {
	m, dir := bakedDecks(t, true)
	deck, tube := -1, -1
	for i, d := range m.off.Decks {
		if d.Tube {
			tube = i
		} else {
			deck = i
		}
	}
	if deck < 0 || tube < 0 || len(m.off.Decks) != 2 {
		t.Fatalf("the roads off the ground are %d", len(m.off.Decks))
	}
	d := &m.off.Decks[deck]
	south := d.Path[0].Y < d.Path[len(d.Path)-1].Y
	along := func(at geom.Vec) float32 {
		if south {
			return at.Y - d.Path[0].Y
		}
		return d.Path[0].Y - at.Y
	}
	for _, at := range []lod.Level{lod.L2, lod.L4} {
		half := d.Half
		if at == lod.L2 {
			half += d.Bands[len(d.Bands)-1].To - d.Half
		}
		laid, ground := 0, 0
		for _, tr := range bakedTriangles(t, dir, at) {
			mid := tr.mid()
			if f32.Abs(mid.X-200) > half-0.2 || mid.Y < 241 || mid.Y > 351 {
				continue
			}
			on := true
			for v := range 3 {
				want := d.Height(along(tr.at[v]), 200-tr.at[v].X)
				if tr.kind == Pavement || tr.kind == Verge {
					want += 0.12
				}
				on = on && f32.Abs(tr.z[v]-want) <= 0.05
			}
			switch {
			case on && tr.kind == Carriageway:
				laid++
			case tr.kind == Ground:
				ground++
				// no ground stands over the deck: near its ends the road's end cells and the
				// ground's beside them reach some metres under it at the road's height
				for v := range 3 {
					if limit := d.Height(along(tr.at[v]), 0) + 0.05; tr.z[v] > limit &&
						f32.Abs(tr.at[v].X-200) < half && along(tr.at[v]) > 1 &&
						along(tr.at[v]) < d.Length()-1 {
						t.Errorf("L%d: the ground at %v stands at %g over the deck at %g", at,
							tr.at[v], tr.z[v], limit-0.05)
					}
				}
			}
		}
		if laid < 10 {
			t.Errorf("L%d: %d triangles of the deck's carriageway at its heights", at, laid)
		}
	}
	tb := &m.off.Decks[tube]
	ends := []geom.Vec{tb.Path[0], tb.Path[len(tb.Path)-1]}
	for e, want := range ends {
		// the way out of the tube there, along y
		out := float32(1)
		if want.Y < ends[1-e].Y {
			out = -1
		}
		// the mouth stands open onto the tube: its headwall over it, no surface of its own
		// across it
		lintel := 0
		for _, tr := range bakedTriangles(t, dir, lod.L2) {
			mid := tr.mid()
			if tr.kind == Mouth {
				t.Fatalf("a surface lies over a tube's mouth at %v: %+v", mid, tr)
			}
			if tr.kind == Pavement && f32.Abs(mid.X-want.X) < tb.Half-0.2 &&
				f32.Abs(mid.Y-want.Y) < 0.1 && tr.up[1]*out >= 0.99 &&
				min(tr.z[0], tr.z[1], tr.z[2]) >= tb.Ends[e]+mouthHigh-0.05 {
				lintel++
			}
		}
		if lintel < 2 {
			t.Errorf("the tube's headwall over its mouth at its end %d, %v: %d triangles", e, want,
				lintel)
		}
	}
}

func TestTheRoadsOffTheGroundMoveNoCellButItsHeights(t *testing.T) {
	_, with := bakedDecks(t, true)
	_, without := bakedDecks(t, false)
	cells := func(dir string) []mapfile.Cell {
		read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
		if err != nil {
			t.Fatal(err)
		}
		var out []mapfile.Cell
		for row := range 3 {
			for col := range 3 {
				cs, err := read.CellsOf(col, row, site.Rules)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range cs {
					c.Height = 0
					for k := range c.Neighbours {
						c.Neighbours[k].Kerb = 0
					}
					for _, r := range c.Rings {
						for k := range r {
							r[k].Height = 0
						}
					}
					out = append(out, c)
				}
			}
		}
		return out
	}
	a, b := cells(with), cells(without)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("held, %d cells; as the ground lies, %d", len(a), len(b))
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			t.Errorf("held, the cell %+v; as the ground lies, %+v", a[i], b[i])
		}
	}
}

func TestAHubIsDrawnAtItsHeightsItsIslandOverItByItsKerb(t *testing.T) {
	v := geom.NewVec
	h := &site.Hub{
		Outline: []geom.Vec{v(0, 0), v(20, 0), v(20, 20), v(0, 20)},
		Islands: [][]geom.Vec{{v(7, 7), v(7, 13), v(13, 13), v(13, 7)}},
		Kerb:    0.15,
		Lines:   [][2]geom.Vec{{v(0, 20), v(0, 0)}, {v(20, 0), v(20, 20)}},
		Heights: []float32{10, 12},
		Middle: [][3]geom.Vec{{v(0, 0), v(20, 0), v(13, 7)}, {v(0, 0), v(13, 7), v(7, 7)},
			{v(20, 0), v(20, 20), v(13, 13)}, {v(20, 0), v(13, 13), v(13, 7)},
			{v(20, 20), v(0, 20), v(7, 13)}, {v(20, 20), v(7, 13), v(13, 13)},
			{v(0, 20), v(0, 0), v(7, 7)}, {v(0, 20), v(7, 7), v(7, 13)}},
		Isles: [][3]geom.Vec{{v(7, 7), v(13, 7), v(13, 13)}, {v(7, 7), v(13, 13), v(7, 13)}},
	}
	var m offMesh
	m.hub(h, true)
	area := map[Kind]float64{}
	faces := 0
	for i := range m.kinds {
		p := m.pos[9*i : 9*i+9]
		a := math.Abs(float64((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1]))) / 2
		if a == 0 {
			faces++
			continue
		}
		area[m.kinds[i]] += a
		for c := range 3 {
			at := v(p[3*c], p[3*c+1])
			want := h.Height(at)
			if m.kinds[i] == Verge {
				want += h.Kerb
			}
			if f32.Abs(p[3*c+2]-want) > 1e-4 {
				t.Errorf("a %v corner at %v stands at %g, want %g", m.kinds[i], at, p[3*c+2],
					want)
			}
		}
	}
	if math.Abs(area[Middle]-364) > 1e-3 || math.Abs(area[Verge]-36) > 1e-3 {
		t.Errorf("the middle covers %g m², the island %g", area[Middle], area[Verge])
	}
	// a face down either kerb of the outline the arms leave alone, one up each of the
	// island's four, two triangles each
	if faces != 2*(2+4) {
		t.Errorf("%d faces' triangles", faces)
	}
	for k, l := range h.Lines {
		if got := h.Height(v((l[0].X+l[1].X)/2, 10)); got != h.Heights[k] {
			t.Errorf("on its arm %d's end line the hub stands at %g", k, got)
		}
	}
}

// The map's ground stood in a tube's room behind its mouths, and all along one running no
// deeper than its room: seen through the mouth, it hid the tube drawn from inside.
func TestNoGroundOfItsOwnIsDrawnInATubesRoom(t *testing.T) {
	m, dir := bakedDecks(t, true)
	var tube *site.Deck
	for i := range m.off.Decks {
		if d := &m.off.Decks[i]; d.Tube {
			tube = d
		}
	}
	if tube == nil {
		t.Fatal("the level has no tube")
	}
	south := tube.Path[0].Y < tube.Path[len(tube.Path)-1].Y
	along := func(y float32) float32 {
		if south {
			return y - tube.Path[0].Y
		}
		return tube.Path[0].Y - y
	}
	for _, at := range []lod.Level{lod.L2, lod.L4} {
		beside := 0
		for _, tr := range bakedTriangles(t, dir, at) {
			if tr.kind != Ground && tr.kind != Roadside && tr.kind < Kinds {
				continue
			}
			mid := tr.mid()
			s := along(mid.Y)
			if s < 1 || s > tube.Length()-1 {
				continue
			}
			z := (tr.z[0] + tr.z[1] + tr.z[2]) / 3
			floor := tube.Height(s, 0)
			switch off := f32.Abs(mid.X - tube.Path[0].X); {
			case off < tube.Half-0.2 && z > floor-0.2 && z < floor+roomHigh(tube, s)-0.1:
				t.Errorf("L%d: the ground at %v, %.2f high, stands in the tube's room over its "+
					"floor at %.2f", at, mid, z, floor)
			case off > tube.Half+1 && off < tube.Half+12:
				beside++
			}
		}
		if beside == 0 {
			t.Errorf("L%d: no ground left beside the tube", at)
		}
	}
}

// TestATubesRoomIsClearedAsHighAsItsRoofIsDrawn cuts ground lying 3.5 m and 1 m over a tube's
// floor out of a stretch of its room cleared whole and out of one cleared as high as its roof
// stands at the least: under the whole roof both go, under the low one the higher stays, the
// roof drawn under it.
func TestATubesRoomIsClearedAsHighAsItsRoofIsDrawn(t *testing.T) {
	room := func(high float32) *tubesRooms {
		r := tubeRoom{
			outline: [4]geom.Vec{
				geom.NewVec(0, -4),
				geom.NewVec(10, -4),
				geom.NewVec(10, 4),
				geom.NewVec(0, 4),
			},
			from:  geom.NewVec(0, 0),
			along: geom.NewVec(1, 0),
			long:  10,
			high:  [2]float32{high, high},
			lo:    geom.NewVec(0, -4),
			hi:    geom.NewVec(10, 4),
		}
		return &tubesRooms{rooms: []tubeRoom{r}, by: map[[2]int32][]int32{
			underSquare(0, -4):  {0},
			underSquare(10, -4): {0},
			underSquare(0, 4):   {0},
			underSquare(10, 4):  {0},
		}}
	}
	ground := func(z float32) [3]clearVertex {
		return [3]clearVertex{
			{2, -2, z},
			{8, -2, z},
			{5, 2, z},
		}
	}
	whole := mouthHigh + tubeOver
	for _, c := range []struct {
		high, z float32
		cut     bool
	}{
		{whole, 3.5, true},
		{whole, 1, true},
		{usite.RoofLeast, 3.5, false},
		{usite.RoofLeast, 1, true},
	} {
		pieces, cut := room(c.high).cleared(ground(c.z))
		if cut != c.cut {
			t.Errorf("ground %.1f over the floor of a room cleared %.1f high: cut %v, want %v",
				c.z, c.high, cut, c.cut)
		}
		if c.cut && len(pieces) != 0 {
			t.Errorf("ground %.1f over the floor of a room cleared %.1f high: %d pieces left "+
				"of a triangle wholly within it", c.z, c.high, len(pieces))
		}
	}
}

// TestATubesRoomIsClearedFarFromTheMapsCorner cuts a small triangle of ground lying whole in a
// tube's room tens of kilometres from the map's corner: it goes, where its area told in the
// map's own places came to nothing and it stayed.
func TestATubesRoomIsClearedFarFromTheMapsCorner(t *testing.T) {
	r := tubeRoom{
		outline: [4]geom.Vec{
			geom.NewVec(22563.447, 27596.47),
			geom.NewVec(22571.732, 27595.387),
			geom.NewVec(22572.682, 27602.625),
			geom.NewVec(22564.396, 27603.709),
		},
		from:  geom.NewVec(22563.922, 27600.09),
		along: geom.NewVec(0.9915526, -0.12970525),
		long:  7.8,
		floor: [2]float32{26.657778, 26.694292},
		high:  [2]float32{mouthHigh + tubeOver, mouthHigh + tubeOver},
		lo:    geom.NewVec(22563.447, 27595.387),
		hi:    geom.NewVec(22572.682, 27603.709),
	}
	rs := &tubesRooms{rooms: []tubeRoom{r}, by: map[[2]int32][]int32{}}
	a, b := underSquare(r.lo.X, r.lo.Y), underSquare(r.hi.X, r.hi.Y)
	for x := a[0]; x <= b[0]; x++ {
		for y := a[1]; y <= b[1]; y++ {
			rs.by[[2]int32{x, y}] = []int32{0}
		}
	}
	pieces, cut := rs.cleared([3]clearVertex{
		{22568.8, 27598.9, 27.9},
		{22569.3, 27600.9, 28.1},
		{22566.4, 27599.8, 27.6},
	})
	if !cut || len(pieces) != 0 {
		t.Errorf("a triangle whole in the room: cut %v, %d pieces left, want it gone", cut,
			len(pieces))
	}
}

// TestATubesRoomIsClearedWholeBehindAMouth asks how high a tube's room is cleared along it:
// whole as far in from a mouth as the ground over it is shaped, 40 m, and beyond as high as its
// roof stands at the least.
func TestATubesRoomIsClearedWholeBehindAMouth(t *testing.T) {
	m, _ := bakedDecks(t, true)
	const reach = 40
	for i := range m.off.Decks {
		d := &m.off.Decks[i]
		if !d.Tube {
			continue
		}
		long := d.Length()
		for _, s := range []float32{0, 1, long / 4, long / 2, long - 1, long} {
			near := float32(math.Inf(1))
			if d.Mouths[0] {
				near = s
			}
			if d.Mouths[1] {
				near = min(near, long-s)
			}
			want := float32(usite.RoofLeast)
			if near < reach {
				want = mouthHigh + tubeOver
			}
			if got := roomHigh(d, s); got != want {
				t.Errorf("a tube %.0f m long, mouths %v, cleared %.2f high %.0f m along, "+
					"want %.2f", long, d.Mouths, got, s, want)
			}
		}
		t.Logf("a tube %.0f m long, mouths %v", long, d.Mouths)
	}
}
