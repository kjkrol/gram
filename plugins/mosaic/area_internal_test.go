package mosaic

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// areaRules has Funchal's stretch laid a block of 256 m at a time and baked a window of a tile
// of 256 m at a time, as an island is of its own, till the test ends
func areaRules(t *testing.T) {
	t.Helper()
	block, reach, side, round, lay := layBlock, layReach, bakeSide, bakeReach, layOf
	layBlock, layReach, bakeSide, bakeReach = 256, 256, 256, 256
	t.Cleanup(func() {
		layBlock, layReach, bakeSide, bakeReach, layOf = block, reach, side, round, lay
	})
}

// raised is the rules' lay with every point of the board's cells lifted by its place alone: a
// change of the rules that moves heights and nothing else
func raised(n *roads.Network, cfg site.Config) *site.Board {
	b := site.Lay(n, cfg)
	for i := range b.Points {
		if p := &b.Points[i]; p.Group != 0 {
			p.Height += 0.6 + 0.4*f32.Sin(p.At.X/37)*f32.Cos(p.At.Y/53)
		}
	}
	return b
}

// areaLevel is Funchal's stretch cut into tiles of 256 m in a folder of its own, its board laid
// by the rules as they stand, kept in them and baked whole
func areaLevel(t *testing.T) (m Map, n *roads.Network, dir string) {
	t.Helper()
	dir = t.TempDir()
	err := Cut(os.DirFS("../roads/site/testdata/funchal"), "level.yaml", dir, Cutting{Tile: 256})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(funchalSide, funchalSide).Kept()
	if err := mapfile.CutBoard(dir, "level.yaml", board); err != nil {
		t.Fatal(err)
	}
	if m, err = Load(os.DirFS(dir), "level.yaml"); err != nil {
		t.Fatal(err)
	}
	err = Bake(m, worked.Roads, funchalSide, funchalSide, dir, "level.yaml", Baking{})
	if err != nil {
		t.Fatal(err)
	}
	return m, worked.Roads, dir
}

// filesOf are a level's files by their paths
func filesOf(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		out[filepath.ToSlash(rel)] = raw
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// unlikeFiles are the paths two levels keep other files under, or one of them alone
func unlikeFiles(a, b map[string][]byte) []string {
	var out []string
	for path, raw := range a {
		if other, ok := b[path]; !ok || !bytes.Equal(raw, other) {
			out = append(out, path)
		}
	}
	for path := range b {
		if _, ok := a[path]; !ok {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

func box(x0, y0, x1, y1 float32) geom.AABB {
	return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
}

// TestAnAreaBakedAnewByTheSameRulesLeavesTheLevelAsItWas bakes a window of Funchal's stretch
// anew by the rules that baked it, and then by rules that leave a point of its board out: after
// the first no file of the level differs by a byte, its cells of land no road's numbered as
// the level has them, not as the board laid round the window would; the second is refused,
// naming the bake of the whole, and touches none.
func TestAnAreaBakedAnewByTheSameRulesLeavesTheLevelAsItWas(t *testing.T) {
	areaRules(t)
	m, n, dir := areaLevel(t)
	// the level numbers its land's pieces as a board wider than the window's would
	pieces := 0
	for tile := range 9 {
		cells, err := m.level.CellsOf(tile%3, tile/3, site.Rules)
		if err != nil {
			t.Fatal(err)
		}
		for i := range cells {
			if c := &cells[i]; c.Stretch < 0 && c.Junction < 0 && c.Piece >= 0 {
				c.Piece += 1000
				pieces++
			}
		}
		err = mapfile.KeepCells(dir, tile%3, tile/3, site.Rules, keptAgain(cells))
		if err != nil {
			t.Fatal(err)
		}
	}
	if pieces == 0 {
		t.Fatal("the stretch has no cell of land no road's to number")
	}
	was := filesOf(t, dir)
	told, err := BakeArea(m, n, dir, "level.yaml", box(300, 300, 400, 400), Baking{})
	if err != nil {
		t.Fatal(err)
	}
	if told.Windows != 1 || told.Cells == 0 || told.Moved != 0 || told.Kinds != 0 ||
		told.Beside != 0 {
		t.Errorf("a window baked anew told %+v: want one window, its cells where they were", told)
	}
	if differ := unlikeFiles(was, filesOf(t, dir)); len(differ) > 0 {
		t.Errorf("a window baked anew by the same rules left other files: %v", differ)
	}
	layOf = func(n *roads.Network, cfg site.Config) *site.Board {
		b := site.Lay(n, cfg)
		for i, p := range b.Points {
			if p.Group != 0 && p.At.X > 300 && p.At.X < 400 && p.At.Y > 300 && p.At.Y < 400 {
				b.Points = slices.Delete(b.Points, i, i+1)
				break
			}
		}
		return b
	}
	_, err = BakeArea(m, n, dir, "level.yaml", box(300, 300, 400, 400), Baking{})
	if err == nil || !strings.Contains(err.Error(), "bake the level whole") {
		t.Fatalf("a board laid without a point baked anew: %v, want it refused", err)
	}
	if differ := unlikeFiles(was, filesOf(t, dir)); len(differ) > 0 {
		t.Errorf("the bake refused left other files: %v", differ)
	}
}

// TestALevelBakedAnewAnAreaAtATimeIsTheLevelBakedWhole bakes Funchal's stretch by rules that lay
// its board higher, whole, and holds to it the level baked before them and then baked anew by
// them an area at a time, the later area first: every file of the two alike to a byte.
func TestALevelBakedAnewAnAreaAtATimeIsTheLevelBakedWhole(t *testing.T) {
	areaRules(t)
	layOf = raised
	_, _, whole := areaLevel(t)
	want := filesOf(t, whole)
	layOf = site.Lay
	m, n, dir := areaLevel(t)
	if differ := unlikeFiles(want, filesOf(t, dir)); len(differ) == 0 {
		t.Fatal("the rules that lay the board higher bake the level as the others do")
	}
	layOf = raised
	moved, beside := 0, 0
	for _, area := range []geom.AABB{box(260, 0, funchalSide, funchalSide),
		box(0, 0, 250, funchalSide)} {
		told, err := BakeArea(m, n, dir, "level.yaml", area, Baking{})
		if err != nil {
			t.Fatal(err)
		}
		moved, beside = moved+told.Moved, beside+told.Beside
	}
	if moved == 0 || beside == 0 {
		t.Errorf("%d cells moved and %d tiles beside an area were told a kerb: want some of "+
			"both", moved, beside)
	}
	if differ := unlikeFiles(want, filesOf(t, dir)); len(differ) > 0 {
		t.Errorf("baked anew an area at a time, the level keeps other files than baked whole: %v",
			differ)
	}
}
