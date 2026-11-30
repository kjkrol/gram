package mosaic

import (
	"io/fs"
	"maps"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// bakedFlat is testdata/flat cut into tiles of 512 m, its board laid and kept in them, and
// baked a window of a part at a time, a part round it, as b says
func bakedFlat(t *testing.T, b Baking) *mapfile.File {
	t.Helper()
	return bakedFlatOf(t, os.DirFS("testdata/flat"), b)
}

func bakedFlatOf(t *testing.T, flat fs.FS, b Baking) *mapfile.File {
	t.Helper()
	return bakedFlatIn(t, flat, t.TempDir(), b)
}

// bakedFlatIn is bakedFlatOf baking into dir
func bakedFlatIn(t *testing.T, flat fs.FS, dir string, b Baking) *mapfile.File {
	t.Helper()
	const side = 2048
	if err := Cut(flat, "level.yaml", dir, Cutting{Tile: 512}); err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	sideWas, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 512, 512
	defer func() { bakeSide, bakeReach = sideWas, reach }()
	if err := Bake(m, worked.Roads, side, side, dir, "level.yaml", b); err != nil {
		t.Fatal(err)
	}
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// a triangle of a mesh kept: its corners and the kind of surface it is drawn as, its first
// corner's, as a reader paints it: its other corners may be shared with triangles of others
type keptTriangle struct {
	at   [3]geom.Vec
	z    [3]float32
	up   [3][3]float32
	kind Kind
	// where its cell's point lies: a fan's first corner, a face down a step its fan's
	point geom.Vec
}

func keptTriangles(t *testing.T, g *mapfile.Ground) [][]keptTriangle {
	t.Helper()
	out := make([][]keptTriangle, len(g.Meshes))
	for i := range g.Meshes {
		if err := g.Read(i); err != nil {
			t.Fatal(err)
		}
		ms := &g.Meshes[i]
		fan := -1
		for k := 0; k < len(ms.Indices); k += 3 {
			var tr keptTriangle
			for v := range 3 {
				gv := g.Vertex(ms, int(ms.Indices[k+v]))
				tr.at[v], tr.z[v], tr.up[v] = gv.At, gv.Height, gv.Up
				if v == 0 {
					tr.kind = Kind(gv.Kind)
				}
			}
			tr.point = tr.at[0]
			if fan >= 0 {
				f := out[i][fan]
				if tr.at[0] == f.at[1] && tr.z[0] == f.z[1] {
					tr.point = f.point
				}
			}
			if tr.point == tr.at[0] {
				fan = len(out[i])
			}
			out[i] = append(out[i], tr)
		}
	}
	return out
}

// landDrawn is the surface the land of a cell of the sea's is drawn as: the kind most of the
// ground's own cells beside it are, the ground's where none is
func landDrawn(c *mapfile.Cell, byID map[uint32]*mapfile.Cell) Kind {
	count := map[uint8]int{}
	for _, n := range c.Neighbours {
		if o := byID[n.ID]; o != nil && (o.Kind == GroundCell || o.Kind >= CoverCell) {
			count[o.Kind]++
		}
	}
	k, most := Ground, 0
	for _, kind := range slices.Sorted(maps.Keys(count)) {
		if count[kind] > most {
			k, most = surfaceOf(kind), count[kind]
		}
	}
	return k
}

// cellUnder is the cell of those whose outline holds a place, nil none
func cellUnder(cells []mapfile.Cell, at geom.Vec) *mapfile.Cell {
	for i := range cells {
		if holds(cells[i].Box, geom.NewAABB(at, at)) && inCell(&cells[i], at) {
			return &cells[i]
		}
	}
	return nil
}

// TestABakedGroundTakesTheCoversOfItsCells bakes testdata/flat without covers and with them,
// none or a cover by a cell's middle and its height: the ground's own cells take theirs,
// everything else kept as without; their triangles, those drawn from afar too, are drawn as the
// sea at zero, else as the cover of the cell their own point lies in, the ground over a board's
// cell and a bank's as land, a triangle kept in several tiles alike in each, nothing of the
// mesh moved; a sector keeps its standard mesh where it did; and on planes laid by hand the
// ground over a board's cell and a bank are drawn as the cover told their own outline, in a
// block whose verges' cells meet amid it and in one of banks alone, and at the sea the ground at
// zero as the sea, the bank beside it as the cover told, a bank reaching zero as the bank's own,
// never the sea.
func TestABakedGroundTakesTheCoversOfItsCells(t *testing.T) {
	cover := func(c mapfile.Cell) uint8 {
		if c.Height > 30 {
			return 3
		}
		return uint8(int(c.Middle.X/64) % 3)
	}
	bare, covered := bakedFlat(t, Baking{}), bakedFlat(t, Baking{Cover: cover})
	var cells []mapfile.Cell
	kinds := map[uint8]int{}
	for row := range 4 {
		for col := range 4 {
			was, err := bare.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			now, err := covered.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(was) != len(now) {
				t.Fatalf("tile %d_%d: %d cells with covers, %d without", col, row, len(now),
					len(was))
			}
			for i, c := range now {
				w := was[i]
				want := w.Kind
				if want == GroundCell {
					if n := cover(c); n > 0 {
						want = CoverCell + n - 1
					}
				}
				if c.Kind != want {
					t.Errorf("the cell at %v is of %d, want %d", c.Anchor, c.Kind, want)
				}
				w.Kind = c.Kind
				if !slices.EqualFunc(w.Rings, c.Rings, slices.Equal) || w.Middle != c.Middle ||
					w.Height != c.Height || w.ID != c.ID {
					t.Errorf("the cell at %v is kept otherwise with covers", c.Anchor)
				}
				kinds[c.Kind]++
			}
			cells = append(cells, now...)
		}
	}
	for _, k := range []uint8{GroundCell, SeaCell, CoverCell, CoverCell + 1, CoverCell + 2} {
		if kinds[k] == 0 {
			t.Errorf("no cell of %d: %v", k, kinds)
		}
	}
	// a triangle of the ground's own is drawn as the cover of the cell its point lies in
	byID := map[uint32]*mapfile.Cell{}
	for i := range cells {
		byID[cells[i].ID] = &cells[i]
	}
	banks, seas, otherwise, overBoard := 0, 0, 0, 0
	type placed struct {
		at [3]geom.Vec
		z  [3]float32
		lv uint8
	}
	alike := map[placed]Kind{}
	shared, split, seaSplit := 0, 0, 0
	land := func(k Kind) bool { return k == Ground || k >= Kinds }
	drawn := func(was, now *mapfile.Ground) (standard, covers, astray int) {
		if len(was.Meshes) != len(now.Meshes) {
			t.Fatalf("%d meshes with covers, %d without", len(now.Meshes), len(was.Meshes))
		}
		before, after := keptTriangles(t, was), keptTriangles(t, now)
		for i := range before {
			wm, nm := was.Meshes[i], now.Meshes[i]
			if wm.Square != nm.Square || wm.Finest != nm.Finest || wm.Coarsest != nm.Coarsest ||
				len(before[i]) != len(after[i]) {
				t.Fatalf("the mesh of %v is laid otherwise with covers", wm.Square)
			}
			if lod.Level(nm.Finest) < lod.L4 {
				standard++
			}
			for j, tr := range after[i] {
				w := before[i][j]
				want := w.kind
				switch c := cellUnder(cells, tr.point); {
				case (w.kind == Ground || w.kind == Roadside) && tr.z[0] <= 0 && tr.z[1] <= 0 &&
					tr.z[2] <= 0:
					want = Sea
					seas++
				case c == nil:
				case w.kind == Ground && c.Kind == SeaCell:
					// the land beside as the window saw it, or the far ground's own: land
					if want = landDrawn(c, byID); tr.kind != want &&
						(tr.kind == Ground || tr.kind >= Kinds) {
						want = tr.kind
						otherwise++
					}
				case w.kind == Ground && c.Kind < GroundCell:
					// the land its patch over the board reaches
					if land(tr.kind) {
						want = tr.kind
						overBoard++
					}
				case w.kind == Ground:
					want = surfaceOf(c.Kind)
				case w.kind == Roadside:
					if land(tr.kind) {
						want = tr.kind
						banks++
					}
				}
				key := placed{at: tr.at, z: tr.z, lv: nm.Finest}
				if k, ok := alike[key]; !ok {
					alike[key] = tr.kind
				} else if shared++; k != tr.kind {
					// the land of a cell of the sea's is as the window saw it, as above
					if c := cellUnder(cells, tr.point); w.kind == Ground && c != nil &&
						c.Kind == SeaCell {
						seaSplit++
					} else {
						split++
					}
				}
				if want >= Kinds {
					covers++
				}
				if tr.kind != want {
					astray++
				}
				w.kind = tr.kind
				if w != tr {
					t.Fatalf("a triangle of the mesh of %v is laid otherwise with covers",
						wm.Square)
				}
			}
		}
		return standard, covers, astray
	}
	var standard, standardBare, covers, astray int
	for row := range 4 {
		for col := range 4 {
			was, err := bare.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			now, err := covered.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			s, c, a := drawn(was, now)
			standard, covers, astray = standard+s, covers+c, astray+a
			for _, ms := range was.Meshes {
				if lod.Level(ms.Finest) < lod.L4 {
					standardBare++
				}
			}
		}
	}
	if covers == 0 || astray > 0 || standard != standardBare {
		t.Errorf("%d triangles drawn as covers, %d not as the cell their point lies in; %d "+
			"standard meshes kept, %d without covers", covers, astray, standard, standardBare)
	}
	was, err := bare.GroundOf(mapfile.Overview, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	now, err := covered.GroundOf(mapfile.Overview, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	nearSeas := seas
	_, farCovers, farAstray := drawn(was, now)
	if farCovers == 0 || farAstray > 0 {
		t.Errorf("from afar %d triangles drawn as covers, %d not as the cell their point lies "+
			"in", farCovers, farAstray)
	}
	if banks == 0 || overBoard == 0 || nearSeas == 0 || seas == nearSeas {
		t.Errorf("%d triangles of banks drawn as land, %d of the ground over a board's cell, %d "+
			"as the sea, %d from afar", banks, overBoard, nearSeas, seas-nearSeas)
	}
	if shared == 0 || split > 0 {
		t.Errorf("%d triangles kept again in a tile, %d of them drawn otherwise", shared, split)
	}
	if seaSplit > otherwise {
		t.Errorf("%d triangles of the land of a cell of the sea's drawn otherwise in another "+
			"tile, more than the %d drawn as other land than most beside", seaSplit, otherwise)
	}
	t.Logf("%d cells, by kind %v; %d triangles drawn as covers, %d from afar; %d triangles of "+
		"banks drawn as land, %d of the ground over a board's cell; %d as the sea, %d from afar; "+
		"%d of the land of a cell of the sea's drawn as other land than most of the cells beside "+
		"it; %d kept again in a tile, alike but %d of the land of a cell of the sea's", len(cells),
		kinds, covers, farCovers, banks, overBoard, nearSeas, seas-nearSeas, otherwise, shared,
		seaSplit)

	lanes := func(y float32, g plane.Group) handRow {
		return handRow{y: y, h: 10, kind: Carriageway, group: g}
	}
	verge := func(y float32, g plane.Group) handRow {
		return handRow{y: y, h: 10, kind: Verge, group: g}
	}
	bank := func(y float32) handRow { return handRow{y: y, kind: Roadside, drawn: true, h: 10} }
	picture := func(y float32) handRow { return handRow{y: y, kind: Ground, drawn: true, h: 10} }
	shore := func(y float32) handRow { return handRow{y: y, kind: Ground, drawn: true} }
	wetBank := func(y float32) handRow { return handRow{y: y, kind: Roadside, drawn: true} }
	ground := func(y float32) handRow { return handRow{y: y, kind: Ground, h: 10} }
	second := Kinds + 1
	for _, c := range []struct {
		name string
		rows []handRow
		want map[float32][]Kind
	}{
		{"a block between two roads, the verges' cells meeting amid it", []handRow{
			lanes(2, 1), verge(6, 2), bank(8), bank(10), picture(14), picture(18), picture(22),
			picture(26), bank(30), bank(32), verge(34, 3), lanes(38, 4),
		}, map[float32][]Kind{
			8: {second}, 10: {second}, 14: {second}, 26: {second}, 30: {second}, 32: {second},
		}},
		{"a block beside the ground's own cells", []handRow{
			lanes(2, 1), verge(6, 2), bank(8), bank(10), picture(14), ground(30),
		}, map[float32][]Kind{8: {second}, 10: {second}, 14: {second}, 30: {second}}},
		{"a block of banks alone", []handRow{
			lanes(2, 1), verge(6, 2), bank(8), bank(10), bank(12), verge(14, 3), lanes(18, 4),
		}, map[float32][]Kind{8: {second}, 10: {second}, 12: {second}}},
		{"a bank by the sea", []handRow{
			lanes(2, 1), verge(6, 2), bank(8), bank(10), shore(14), shore(18), shore(22),
		}, map[float32][]Kind{8: {second}, 10: {second}, 18: {Sea}}},
		{"a bank reaching the sea", []handRow{
			lanes(2, 1), verge(6, 2), bank(8), wetBank(10), shore(14), shore(18), shore(22),
		}, map[float32][]Kind{10: {Roadside, Sea}, 18: {Sea}}},
	} {
		got := drawnByHand(t, c.rows)
		for y, want := range c.want {
			if slices.Sort(got[y]); !slices.Equal(got[y], want) {
				t.Errorf("%s: the row at %g is drawn as %v, want %v", c.name, y, got[y], want)
			}
		}
	}
}

// handRow is a row of points across a plane laid by hand, 2 m apart, h high: of a kind, the
// board's group's where one is named, the picture's own where drawn
type handRow struct {
	y, h  float32
	kind  Kind
	group plane.Group
	drawn bool
}

// drawnByHand is the kinds each row's triangles amid a plane laid by hand are drawn as, every
// cell of the ground's own told the second cover
func drawnByHand(t *testing.T, rows []handRow) map[float32][]Kind {
	t.Helper()
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(100, 48))
	p := plane.New(world, bucket, fullUpTo)
	p.Show(world, DefaultTolerances[lod.L3])
	for i, r := range rows {
		o := originOf(uint64(i), r.kind)
		if r.kind == Ground {
			o = plane.TerrainPart(uint64(i+1) << kindBits)
		}
		var pts []plane.Point
		for x := float32(1); x < 100; x += 2 {
			pts = append(pts, plane.Point{At: geom.NewVec(x, r.y), Height: r.h,
				Keep: float32(math.Inf(1)), Drawn: r.drawn, Group: r.group})
		}
		p.Put(o, pts...)
	}
	updated(p)
	groups := map[uid.UID64]plane.Group{}
	for _, r := range rows {
		if id, ok := p.CellAt(geom.NewVec(51, r.y)); ok && r.group > 0 {
			groups[id] = r.group
		}
	}
	k := &baking{b: Baking{Cover: func(mapfile.Cell) uint8 { return 2 }}, step: 0.05}
	s := p.Surface(world, nil)
	kinds, err := k.covering(p, groups, nil).kinds(s, world)
	if err != nil {
		t.Fatal(err)
	}
	out := map[float32][]Kind{}
	for i, at := range pointsOf(s) {
		if at.X > 30 && at.X < 70 && !slices.Contains(out[at.Y], kinds[i]) {
			out[at.Y] = append(out[at.Y], kinds[i])
		}
	}
	return out
}

func TestAFaceDownAStepAsHighAsAManIsACliffsWhereOneIsTold(t *testing.T) {
	face := func(low, high float32) []float32 {
		return []float32{0, 0, high, 0, 0, low, 4, 0, low}
	}
	fan := []float32{0, 0, 5, 4, 0, 0, 0, 4, 0}
	for _, c := range []struct {
		name  string
		p     []float32
		cliff uint8
		want  Kind
		ok    bool
	}{
		{"a face of two metres", face(0, 2), 3, Kinds + 2, true},
		{"the shore's own step", face(0, 0.5), 3, 0, false},
		{"a slope's own triangle", fan, 3, 0, false},
		{"no cliff told", face(0, 2), 0, 0, false},
	} {
		if k, ok := cliffOf(c.p, c.cliff); k != c.want || ok != c.ok {
			t.Errorf("%s: drawn as %d, %v; want %d, %v", c.name, k, ok, c.want, c.ok)
		}
	}
}

// handRun is a run of points along a row of a plane laid by hand, 2 m apart from from up to to,
// h high: cells of the game's, or the picture's own where drawn
type handRun struct {
	y, h, from, to float32
	drawn          bool
}

// TestLandStandingApartFromTheLandIsAnIslets lays by hand a shore, the land running out into
// cells of the sea's, and in them a rock amid the sea, a reef longer than an islet and a reef
// the view cuts: the rock is drawn as the islet's cover where one is told and as the land
// beside its cell where none is, the land running out and both reefs as the land beside
// either way.
func TestLandStandingApartFromTheLandIsAnIslets(t *testing.T) {
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(300, 140))
	whole := func(y, h float32, drawn bool) []handRun { return []handRun{{y, h, 1, 300, drawn}} }
	amid := func(y, h, from, to float32) []handRun {
		return []handRun{{y, 0, 1, from, true}, {y, h, from, to, true}, {y, 0, to, 300, true}}
	}
	// the land's cells reach to 23, the sea's from there to 88, mostly sea: the land runs out
	// into them at 26, the reef the view cuts stands in them at 46, the rock at 62 and the
	// long reef at 82
	rows := slices.Concat(whole(2, 10, false), whole(6, 10, false), whole(40, 0, false),
		whole(136, 0, false), amid(46, 3, 281, 300), amid(62, 3, 143, 159), amid(82, 3, 21, 281))
	for y := float32(10); y <= 130; y += 4 {
		switch {
		case y <= 26:
			rows = append(rows, whole(y, 5, true)...)
		case y != 46 && y != 62 && y != 82:
			rows = append(rows, whole(y, 0, true)...)
		}
	}
	second, islet := Kinds+1, Kinds+2
	for _, c := range []struct {
		name string
		b    Baking
		rock Kind
	}{
		{"an islet's cover told", Baking{Islet: 3}, islet},
		{"none told", Baking{}, second},
	} {
		p := plane.New(world, bucket, fullUpTo)
		p.Show(world, DefaultTolerances[lod.L3])
		for i, r := range rows {
			var pts []plane.Point
			for x := r.from; x < r.to; x += 2 {
				pts = append(pts, plane.Point{At: geom.NewVec(x, r.y), Height: r.h,
					Keep: float32(math.Inf(1)), Drawn: r.drawn})
			}
			p.Put(plane.TerrainPart(uint64(i+1)<<kindBits), pts...)
		}
		updated(p)
		c.b.Cover = func(mapfile.Cell) uint8 { return 2 }
		k := &baking{b: c.b, step: 0.05}
		s := p.Surface(world, nil)
		kinds, err := k.covering(p, map[uid.UID64]plane.Group{}, nil).kinds(s, world)
		if err != nil {
			t.Fatal(err)
		}
		points := pointsOf(s)
		for _, w := range []struct {
			what      string
			y, x0, x1 float32
			want      Kind
		}{
			{"the land", 6, 145, 157, second},
			{"the land running out", 26, 145, 157, second},
			{"the reef the view cuts", 46, 285, 297, second},
			{"the rock", 62, 145, 157, c.rock},
			{"the long reef", 82, 145, 157, second},
		} {
			var got []Kind
			for i, at := range points {
				h := max(s.Positions[9*i+2], s.Positions[9*i+5], s.Positions[9*i+8])
				if at.Y == w.y && at.X > w.x0 && at.X < w.x1 && h > 0 &&
					!slices.Contains(got, kinds[i]) {
					got = append(got, kinds[i])
				}
			}
			if !slices.Equal(got, []Kind{w.want}) {
				t.Errorf("%s: %s is drawn as %v, want %d", c.name, w.what, got, w.want)
			}
		}
	}
}

// TestTheGroundFromAfarWhosePointLiesOutAtSeaIsDrawnAsTheLandItReaches draws by hand fans of the
// ground told from afar over cells of the sea's and one of the land's: of the fan whose point
// lies in the sea's, a triangle rising to the land is drawn as the land's, one rising over a
// cell of the sea's as the land on past it, one with the sea alone on past it as its corner's
// cell, the islet's, one at zero as the sea; the fan of the land's as its own cell.
func TestTheGroundFromAfarWhosePointLiesOutAtSeaIsDrawnAsTheLandItReaches(t *testing.T) {
	second, islet := CoverCell+1, CoverCell+2
	a := &coveredAfar{by: map[[2]int32][]int32{}}
	for _, c := range []struct {
		x0, x1 float32
		kind   uint8
		drawn  uint8
	}{
		{-200, 0, SeaCell, islet}, {0, 10, SeaCell, islet}, {10, 20, SeaCell, islet},
		{20, 60, second, second},
	} {
		ring := []mapfile.Corner{{At: geom.NewVec(c.x0, 0)}, {At: geom.NewVec(c.x1, 0)},
			{At: geom.NewVec(c.x1, 10)}, {At: geom.NewVec(c.x0, 10)}}
		cell := &mapfile.Cell{Kind: c.kind, Rings: [][]mapfile.Corner{ring},
			Box: geom.NewAABB(geom.NewVec(c.x0, 0), geom.NewVec(c.x1, 10))}
		n := int32(len(a.cells))
		a.cells, a.drawn = append(a.cells, cell), append(a.drawn, c.drawn)
		lo, hi := squareOf(cell.Box.TopLeft), squareOf(cell.Box.BottomRight)
		for x := lo[0]; x <= hi[0]; x++ {
			a.by[[2]int32{x, 0}] = append(a.by[[2]int32{x, 0}], n)
		}
	}
	s := lib.Mesh{
		Positions: []float32{
			5, 5, 0, 25, 2, 6, 25, 8, 6,
			5, 5, 0, 8, 1, 0, 9, 5, 0,
			5, 5, 0, 15, 5, 1, 12, 8, 0,
			5, 5, 0, 1, 5, 2, 3, 9, 0,
			40, 5, 6, 45, 2, 6, 45, 8, 6,
		},
		Tags: make([]uint64, 5),
	}
	want := []Kind{surfaceOf(second), Sea, surfaceOf(second), surfaceOf(islet), surfaceOf(second)}
	if got := a.kinds(s, 0.05); !slices.Equal(got, want) {
		t.Errorf("drawn as %v, want %v", got, want)
	}
}

func TestTheLandOfACellOfTheSeasBesideABoardAloneIsNoIsletFromAfar(t *testing.T) {
	k := &baking{b: Baking{Islet: 3}}
	byID := map[uint32]*mapfile.Cell{
		1: {ID: 1, Kind: SeaCell},
		2: {ID: 2, Kind: uint8(site.Lane)},
		3: {ID: 3, Kind: CoverCell + 1},
	}
	beside := func(ids ...uint32) *mapfile.Cell {
		c := &mapfile.Cell{Kind: SeaCell}
		for _, id := range ids {
			c.Neighbours = append(c.Neighbours, mapfile.Neighbour{ID: id})
		}
		return c
	}
	for _, c := range []struct {
		name string
		cell *mapfile.Cell
		want uint8
	}{
		{"the sea alone beside it", beside(1), CoverCell + 2},
		{"a board's cell beside it", beside(1, 2), GroundCell},
		{"the ground's own beside it too", beside(1, 2, 3), CoverCell + 1},
	} {
		if got := k.landAfar(c.cell, byID); got != c.want {
			t.Errorf("%s: drawn as %d, want %d", c.name, got, c.want)
		}
	}
}
