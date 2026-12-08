package board_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/world"
)

// TestLay_ABoardOfAMapsCellsLaysTheWaterItsCellsKeep bakes the mosaic's flat testdata with a
// stream running east down its hill, lays its cells as a board whose rivers table makes the
// map's streams of a kind of pace 0.2, and finds every cell the bake gave water a stream's way,
// at that pace, its current on into the cell the water runs into.
func TestLay_ABoardOfAMapsCellsLaysTheWaterItsCellsKeep(t *testing.T) {
	const side = 2048
	flat := os.DirFS("../mosaic/testdata/flat")
	raw, err := fs.ReadFile(flat, "features.geojson")
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	// north is up in the file: from the hill's top at (1408, 640) east to its foot
	c["features"] = append(c["features"].([]any), map[string]any{
		"type": "Feature", "id": "way/1",
		"properties": map[string]any{"waterway": "stream", "name": "Ribeira"},
		"geometry": map[string]any{"type": "LineString", "coordinates": [][2]float64{
			{1410, 2048 - 641}, {1600, 2048 - 660}, {1850, 2048 - 700}}},
	})
	features, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over := fstest.MapFS{"features.geojson": {Data: features}}
	for _, name := range []string{"level.yaml", "heights.png"} {
		raw, err := fs.ReadFile(flat, name)
		if err != nil {
			t.Fatal(err)
		}
		over[name] = &fstest.MapFile{Data: raw}
	}
	dir := t.TempDir()
	if err := mosaic.Cut(over, "level.yaml", dir, mosaic.Cutting{Tile: 512}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mosaic.Bake(m, worked.Roads, side, side, dir, "level.yaml",
		mosaic.Baking{}); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	waters := map[cell.ID]mapfile.Water{}
	for row := range 4 {
		for col := range 4 {
			ws, err := level.WatersOf(col, row)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range ws {
				waters[cell.ID(w.Cell)] = w
			}
		}
	}
	if len(waters) < 5 {
		t.Fatalf("the stream crosses %d cells, want its run down the hill", len(waters))
	}
	var tables []string
	for k := range site.Kinds {
		tables = append(tables, fmt.Sprintf("%d: lane", k))
	}
	yaml := "geography:\n  board: {" + strings.Join(tables, ", ") +
		fmt.Sprintf(", %d: ground, %d: sea}\n", mosaic.GroundCell, mosaic.SeaCell) +
		"  rivers: {stream: {kind: stream, width: 1}}\n"
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		kinds := brd.Read(0).CellKinds()
		kinds.Define("lane", cell.Kind{Pace: 1, Allows: cell.Land})
		kinds.Define("ground", cell.Kind{Pace: 1, Allows: cell.Land})
		kinds.Define("sea", cell.Kind{Pace: 1, Allows: cell.Water | cell.Air})
		kinds.Define("stream", cell.Kind{Pace: 0.2, Allows: cell.Land | cell.Water})
		if _, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(yaml)}},
			"board.yaml"); laid == nil {
			laid = brd.Populate()
		}
		return nil
	}
	bw := boardtest.NewWorldIn(t, g, side, side, func(c *world.Config) {
		c.Entities.MaxCount = 1024
	}, prepare, nil)
	if laid != nil {
		t.Fatal(laid)
	}
	read := bw.Board.Read(0).Board()
	flows := 0
	for c, w := range waters {
		way := read.Way(c)
		if !way.Runs() || way.Over(read.Bare(c)).Pace != 0.2 {
			t.Fatalf("the cell %d the stream crosses carries %+v, want a stream's way at 0.2", c,
				way)
		}
		if w.Down == mapfile.NoCell {
			continue
		}
		flows++
		if !read.Along(c, cell.ID(w.Down)) {
			t.Errorf("the stream runs from the cell %d on into %d, which its ways do not join",
				c, w.Down)
		}
		at, next := g.CellCenter(c), g.CellCenter(cell.ID(w.Down))
		if next.X < at.X-50 {
			t.Errorf("the stream runs back west from %v to %v", at, next)
		}
	}
	if flows == 0 {
		t.Error("no cell's water runs on into another's")
	}
	t.Logf("%d cells of the stream's, %d of them running on into the next", len(waters), flows)
}
