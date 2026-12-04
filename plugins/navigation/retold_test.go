package navigation

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// decksBands is the grid of mosaic's testdata/decks, a residential road west to east along y
// 296 crossed by a bridge and a tunnel, its roads laid as bands, and the level's map
func decksBands(t *testing.T) (grid.Mapped, mosaic.Map) {
	t.Helper()
	const side = 592
	src := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "level.yaml" && !bytes.Contains(raw, []byte("roads: bands")) {
			raw = append(raw, "\nmosaic:\n  roads: bands\n"...)
		}
		src[f] = &fstest.MapFile{Data: raw}
	}
	dir := t.TempDir()
	if err := mosaic.Cut(src, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(side, side)
	if board == nil {
		board = &site.Board{}
	}
	if err := mapfile.CutBoard(dir, "level.yaml", board.Kept()); err != nil {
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
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(read, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	if m, err = mosaic.Of(read); err != nil {
		t.Fatal(err)
	}
	return g, m
}

// TestMapped_AWalkerFindsItsWayAnewOverARoadLaidAcrossIt sends a walker from the field south of
// the level's road to a place on it, once after a road is laid from the field onto that place
// and once before, the road laid while it is under way: either way it walks the road's cells,
// the one under way turning onto them, and stands on the place, whose cell the road's junction
// laid anew.
func TestMapped_AWalkerFindsItsWayAnewOverARoadLaidAcrossIt(t *testing.T) {
	from, to := geom.NewVec(152, 154), geom.NewVec(300, 291)
	for _, before := range []bool{false, true} {
		g, m := decksBands(t)
		features, err := m.Features()
		if err != nil {
			t.Fatal(err)
		}
		more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
			Tags:  map[string]string{"highway": "residential"},
			Shape: mapfile.Line,
			Path:  []geom.Vec{geom.NewVec(150, 150), geom.NewVec(300, 296)},
		}))
		if err != nil {
			t.Fatal(err)
		}
		cells, err := mosaic.NewRegrounding(mosaic.Baking{}).Cells(more, more.Roads)
		if err != nil {
			t.Fatal(err)
		}
		own := 0
		g.EachCell(func(c cell.ID) {
			if _, ok := g.KindOf(c); ok {
				own++
			}
		})
		goal, _ := g.CellAt(to)
		mw := newMappedWorld(t, g, []geom.Vec{from})
		retell := func() {
			if err := mw.brd.Write().Retell(cells); err != nil {
				t.Fatal(err)
			}
		}
		if before {
			mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: goal, At: to})
			for range 30 {
				mw.ecs.Tick(time.Second / 60)
			}
			retell()
		} else {
			retell()
			mw.ecs.Tick(time.Second / 60)
			goal, _ = g.CellAt(to)
			mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: goal, At: to})
		}
		ways := make([]wayWalked, 1)
		if !mw.run(2*time.Minute, ways) {
			t.Fatalf("sent before the road is laid %v, the walker never stood", before)
		}
		w := ways[0]
		laid := 0
		for _, c := range w.visited {
			if int(c) >= own {
				laid++
			}
		}
		if laid < 3 || dist(w.at, to) > 0.5 {
			t.Errorf("sent before the road is laid %v, the walker went by %v, %d of them the "+
				"road's laid anew, and stands at %v, want on the road to %v", before, w.visited,
				laid, w.at, to)
		}
	}
}
