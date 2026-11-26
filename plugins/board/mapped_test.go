package board_test

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/world"
)

// mappedGrid is the grid of a level of three cells over 512 x 256 m, of the map's kinds 0, 17
// and 18, kept in its tiles of 256 m
func mappedGrid(t *testing.T) grid.Mapped {
	t.Helper()
	ring := func(pts ...float32) [][]mapfile.Corner {
		var r []mapfile.Corner
		for i := 0; i < len(pts); i += 2 {
			r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1])})
		}
		return [][]mapfile.Corner{r}
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	dir := t.TempDir()
	left := []mapfile.Cell{{ID: 0, Kind: 17, Anchor: geom.NewVec(50, 50),
		Box: box(0, 0, 300, 256), Rings: ring(0, 0, 300, 0, 200, 256, 0, 256)}}
	right := []mapfile.Cell{
		{ID: 1, Kind: 0, Anchor: geom.NewVec(400, 50), Box: box(250, 0, 512, 128),
			Rings: ring(300, 0, 512, 0, 512, 128, 250, 128)},
		{ID: 2, Kind: 18, Anchor: geom.NewVec(400, 200), Box: box(200, 128, 512, 256),
			Rings: ring(250, 128, 512, 128, 512, 256, 200, 256)},
	}
	for col, cells := range [][]mapfile.Cell{left, right} {
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0], board: {rules: 7}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, 7)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// layMapped lays level over a board of g, the kinds of cell lane, ground and sea defined, and
// reports what Lay said
func layMapped(t *testing.T, g grid.Grid, level string) (*boardtest.World, error) {
	t.Helper()
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		_, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}}, "board.yaml")
		if laid == nil {
			if err := brd.Populate(); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	return bw, laid
}

func TestLay_ABoardOfAMapsCellsIsOfTheKindsItsGeographyNames(t *testing.T) {
	g := mappedGrid(t)
	bw, err := layMapped(t, g, `
geography:
  board: {0: lane, 17: ground, 18: sea}
  surfaces: {0: ground, 1: lane}
`)
	if err != nil {
		t.Fatal(err)
	}
	bw.Tick()
	brd := bw.Board.Read(0).Board()
	for c, want := range []string{"ground", "lane", "sea"} {
		if got := brd.Kind(cell.ID(c)).Name.String(); got != want {
			t.Errorf("the cell %d laid as %q, want %q", c, got, want)
		}
		if _, ok := brd.CellEntity(cell.ID(c)); !ok {
			t.Errorf("the cell %d is no entity", c)
		}
	}
	for k, want := range map[uint8]string{0: "ground", 1: "lane"} {
		if got, ok := bw.Board.Read(0).Surface(k); !ok || got != want {
			t.Errorf("the map's surface %d drawn as %q (%v), want %q", k, got, ok, want)
		}
	}
	if got, ok := bw.Board.Read(0).Surface(2); ok {
		t.Errorf("a surface the geography names not drawn as %q", got)
	}
}

func TestLay_ABoardOfAMapsCellsRefusesWhatItsGeographyCannotLay(t *testing.T) {
	g := mappedGrid(t)
	for _, level := range []string{
		// a kind of the map's none is laid as
		"geography:\n  board: {0: lane, 17: ground}\n",
		// a kind of cell no tile defines
		"geography:\n  board: {0: lane, 17: ground, 18: lava}\n",
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\n  surfaces: {0: lava}\n",
		// a ground of the level's own over the map's
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\nrelief:\n  cells: [[1]]\n",
		"geography:\n  file: level.yaml\n  board: {0: lane, 17: ground, 18: sea}\n",
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\n  fords: ford\n",
		"board:\n  default: lane\ngeography:\n  board: {0: lane, 17: ground, 18: sea}\n",
		// no table at all
		"board:\n  default: lane\n",
	} {
		if _, err := layMapped(t, g, level); err == nil {
			t.Errorf("laid:\n%s", level)
		}
	}
}

func TestLay_ABoardOfAMapsCellsStandsInAWorldOfAUnitAMetre(t *testing.T) {
	g := mappedGrid(t)
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\n"
		_, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}}, "board.yaml")
		return nil
	}
	boardtest.NewWorldIn(t, g, 512, 256, func(c *world.Config) {
		c.Scale = world.Scale{Metres: 2}
	}, prepare, nil)
	if laid == nil {
		t.Error("a board of a map's cells laid in a world of two metres a unit")
	}
}
