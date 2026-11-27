package mosaic

import (
	"io/fs"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// bakedFlat is testdata/flat cut into tiles of 512 m, its board laid and kept in them, and
// baked a window of a part at a time, a part round it, as b says
func bakedFlat(t *testing.T, b Baking) *mapfile.File {
	t.Helper()
	return bakedFlatOf(t, os.DirFS("testdata/flat"), b)
}

func bakedFlatOf(t *testing.T, flat fs.FS, b Baking) *mapfile.File {
	t.Helper()
	const side = 2048
	dir := t.TempDir()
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

// bankDrawn is the surface a bank's triangle is drawn as whose point lies in a cell: the land
// it cuts, the cell's own cover, else the kind most of the land's cells beside it are
func bankDrawn(c *mapfile.Cell, byID map[uint32]*mapfile.Cell) Kind {
	land := func(kind uint8) bool { return kind == GroundCell || kind >= CoverCell }
	if land(c.Kind) {
		return surfaceOf(c.Kind)
	}
	if c.Kind == SeaCell {
		return Roadside
	}
	count := map[uint8]int{}
	for _, n := range c.Neighbours {
		if o := byID[n.ID]; o != nil && land(o.Kind) {
			count[o.Kind]++
		}
	}
	k, most := Roadside, 0
	for _, kind := range slices.Sorted(maps.Keys(count)) {
		if count[kind] > most {
			k, most = surfaceOf(kind), count[kind]
		}
	}
	return k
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
// sea at zero, else as the cover of the cell their own point lies in, a bank's as the land it
// cuts, nothing of the mesh moved; and a sector keeps its standard mesh where it did.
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
	banks, seas, otherwise := 0, 0, 0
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
				case w.kind == Ground:
					want = surfaceOf(c.Kind)
				case w.kind == Roadside:
					want = bankDrawn(c, byID)
					if want != Roadside {
						banks++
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
	if banks == 0 || nearSeas == 0 || seas == nearSeas {
		t.Errorf("%d triangles of banks drawn as the land they cut, %d as the sea, %d from afar",
			banks, nearSeas, seas-nearSeas)
	}
	t.Logf("%d cells, by kind %v; %d triangles drawn as covers, %d from afar; %d triangles of "+
		"banks drawn as the land they cut; %d as the sea, %d from afar; %d of the land of a "+
		"cell of the sea's drawn as other land than most of the cells beside it", len(cells),
		kinds, covers, farCovers, banks, nearSeas, seas-nearSeas, otherwise)
}
