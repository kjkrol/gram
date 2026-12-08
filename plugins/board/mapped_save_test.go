package board_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/world"
)

// gridOf is the grid of a level kept in dir of three cells over 512 x 256 m, of the map's
// kinds 0, 17 and 18, the corner the second and the third share at x 250 moved east by moved
func gridOf(t *testing.T, dir string, moved float32) grid.Mapped {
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
	at := 250 + moved
	left := []mapfile.Cell{{ID: 0, Kind: 17, Anchor: geom.NewVec(50, 50),
		Middle: geom.NewVec(50, 50),
		Box:    box(0, 0, 300, 256), Rings: ring(0, 0, 300, 0, at, 128, 200, 256, 0, 256)}}
	right := []mapfile.Cell{
		{ID: 1, Kind: 0, Anchor: geom.NewVec(400, 50), Box: box(at, 0, 512, 128),
			Middle: geom.NewVec(400, 50),
			Rings:  ring(300, 0, 512, 0, 512, 128, at, 128)},
		{ID: 2, Kind: 18, Anchor: geom.NewVec(400, 200), Box: box(200, 128, 512, 256),
			Middle: geom.NewVec(400, 200),
			Rings:  ring(at, 128, 512, 128, 512, 256, 200, 256)},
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

// a level over a board of a map's cells: its kinds, and the kinds its ground is drawn as
const mappedFile = `
geography:
  board: {0: lane, 17: ground, 18: sea}
  surfaces: {0: ground, 1: lane, 2: sea}
`

// mappedEngine is an engine of one Stage of a board over g, the kinds of cell lane, ground and
// sea defined, its Spawn laying mappedFile
func mappedEngine(g grid.Grid, b **board.Plugin) *engine.Engine {
	st := stage.New("mapped").
		World(world.Config{
			Space:    world.SpaceCfg{Width: 512, Height: 256},
			Entities: world.EntitiesCfg{MaxCount: 4, MinSize: 1, MaxSize: 20},
			Heights:  true,
		}).
		Plugins(func(w *world.Plugin) { *b = board.NewPlugin(g, &cell.MultipleOccupancy{}, w) }).
		Kinds(func() {
			for _, name := range []string{"lane", "ground", "sea"} {
				(*b).Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
			}
		}).
		Spawn(func() error {
			_, err := (*b).Lay(fstest.MapFS{"board.yaml": {Data: []byte(mappedFile)}},
				"board.yaml")
			return err
		}).
		Update(func(goke.RunCtx, time.Duration) {})
	return engine.NewEngine(boardtest.OneStageGame{Stage: st})
}

func TestSave_ABoardOfAMapsCellsComesBackAsLaidOverTheSameCellsAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	level := t.TempDir()
	var b *board.Plugin
	eng := mappedEngine(gridOf(t, level, 0), &b)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b.Write().ShowGrid(false)
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}

	var loaded *board.Plugin
	again := mappedEngine(gridOf(t, level, 0), &loaded)
	if err := again.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := again.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	r := loaded.Read(0)
	for k, want := range map[uint8]string{0: "ground", 1: "lane", 2: "sea"} {
		if got, ok := r.Surface(k); !ok || got != want {
			t.Errorf("loaded, the map's ground %d is drawn as %q (%v), want %q", k, got, ok,
				want)
		}
	}
	if _, ok := r.Surface(3); ok {
		t.Error("loaded, a kind of ground the level names not is drawn")
	}
	if r.GridShown() {
		t.Error("loaded, the grid hidden at the save is shown")
	}
	for c, want := range []string{"ground", "lane", "sea"} {
		if got := r.Board().Kind(cell.ID(c)).Name.String(); got != want {
			t.Errorf("loaded, the cell %d is %q, want %q", c, got, want)
		}
	}

	var other *board.Plugin
	elsewhere := mappedEngine(gridOf(t, t.TempDir(), 0.5), &other)
	if err := elsewhere.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	err := elsewhere.Init()
	if err == nil || !strings.Contains(err.Error(), "saved over other cells") {
		t.Errorf("a game saved over other cells loaded: %v, want it refused, saying so", err)
	}
}
