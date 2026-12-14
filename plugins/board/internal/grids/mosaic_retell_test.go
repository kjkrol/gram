package grids_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// banded is the mosaic's level of decks baked with its roads laid as bands, and its grid
func banded(t *testing.T) (mosaic.Map, grid.Mapped) {
	t.Helper()
	const side = 592
	src := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../../../mosaic/testdata/decks", f))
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
	return m, g
}

// TestTheRoadsCellsLaidAnewKeepTheirNumbersWhereTheyLieAsTheyLay lays the roads' cells of a
// level whose roads lie as bands anew: over its own roads nothing changes; with a road added its
// cells hold the road's line under numbers past the level's own, the cells lying as before keep
// theirs and every neighbour tells its cell back; over its own roads again the roads' cells
// lie as the level's.
func TestTheRoadsCellsLaidAnewKeepTheirNumbersWhereTheyLieAsTheyLay(t *testing.T) {
	m, g := banded(t)
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	line := []geom.Vec{geom.NewVec(40, 100), geom.NewVec(150, 170)}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential"},
		Shape: mapfile.Line,
		Path:  line,
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := mosaic.NewRegrounding(mosaic.Baking{})
	cells, err := r.Cells(own, own.Roads)
	if err != nil {
		t.Fatal(err)
	}
	if g.CellCount() <= len(cells) {
		t.Fatalf("the grid keeps %d numbers for the level's %d cells, none free", g.CellCount(),
			len(cells))
	}
	grounds := slices.IndexFunc(cells, func(c mapfile.Cell) bool { return c.Stretch >= 0 })
	storeys, err := r.Storeys(own, own.Roads, cells)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := g.Retell(cells, storeys); err != nil || len(changed) != 0 {
		t.Fatalf("over the level's own roads the cells %v changed (%v)", changed, err)
	}
	middles := map[cell.ID]geom.Vec{}
	for c := grounds; c < len(cells); c++ {
		middles[cell.ID(c)] = g.CellCenter(cell.ID(c))
	}
	added, err := r.Cells(more, more.Roads)
	if err != nil {
		t.Fatal(err)
	}
	addedStoreys, err := r.Storeys(more, more.Roads, added)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := g.Retell(added, addedStoreys)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("with a road added no cell changed")
	}
	for s := 3.0; s < 120; s += 6 {
		c, ok := g.CellAt(placeAlong(line, s))
		if _, laid := g.KindOf(c); !ok || !laid || int(c) < len(cells) {
			t.Errorf("the road added's line at %g m lies in the cell %d of the level's %d",
				s, c, len(cells))
		}
	}
	at := map[geom.Vec]bool{}
	for _, c := range added[grounds:] {
		at[c.Middle] = true
	}
	kept := 0
	for c, mid := range middles {
		if !at[mid] {
			continue
		}
		if g.CellCenter(c) != mid {
			t.Errorf("the road's cell %d lying as it lay is numbered otherwise", c)
		}
		kept++
	}
	if kept < len(middles)/2 {
		t.Errorf("%d of the level's %d roads' cells kept their numbers", kept, len(middles))
	}
	g.EachCell(func(c cell.ID) {
		if _, ok := g.KindOf(c); !ok {
			if g.Degree(c) != 0 {
				t.Errorf("the number %d kept free has %d neighbours", c, g.Degree(c))
			}
			return
		}
		for i := range g.Degree(c) {
			n, _ := g.Toward(c, i)
			if j := g.Back(c, i); j < 0 || j >= g.Degree(n) {
				t.Errorf("the cell %d's neighbour %d tells it back as its %d-th", c, n, j)
			} else if back, _ := g.Toward(n, j); back != c {
				t.Errorf("the cell %d's neighbour %d tells back %d", c, n, back)
			}
		}
	})
	if _, err := g.Retell(cells, storeys); err != nil {
		t.Fatal(err)
	}
	for _, c := range cells[grounds:] {
		if found, ok := g.CellAt(c.Middle); !ok || g.CellCenter(found) != c.Middle {
			t.Errorf("over the level's own roads again its cell at %v is %d, whose middle is %v",
				c.Middle, found, g.CellCenter(found))
		}
	}
}

// TestABridgeLaidAnewIsStoreysOfTheCellsUnderItAndGoneWithIt lays a standing bridge over a
// level whose roads lie as bands: the cells under its line have storeys holding it and are
// among those changed, no other storey moves, and over the level's own roads again the
// storeys are the level's.
func TestABridgeLaidAnewIsStoreysOfTheCellsUnderItAndGoneWithIt(t *testing.T) {
	m, g := banded(t)
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	line := []geom.Vec{geom.NewVec(40, 100), geom.NewVec(150, 170)}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential", "bridge": roads.Standing},
		Shape: mapfile.Line,
		Path:  line,
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := mosaic.NewRegrounding(mosaic.Baking{})
	lay := func(m mosaic.Map) []cell.ID {
		cells, err := r.Cells(m, m.Roads)
		if err != nil {
			t.Fatal(err)
		}
		storeys, err := r.Storeys(m, m.Roads, cells)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := g.Retell(cells, storeys)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	count := func() (n int) {
		g.EachCell(func(c cell.ID) { n += len(g.Storeys(c)) })
		return n
	}
	before := count()
	if before == 0 {
		t.Fatal("the level keeps no storeys")
	}
	changed := lay(more)
	if count() <= before {
		t.Fatalf("%d storeys with a bridge laid, %d before", count(), before)
	}
	holds := func(p geom.Vec) (cell.ID, bool) {
		var at cell.ID
		found := false
		g.StoreysOn(p, func(c cell.ID, _ uint8, _, _ float32) bool {
			at, found = c, true
			return false
		})
		return at, found
	}
	for s := 6.0; s < 120; s += 6 {
		p := placeAlong(line, s)
		c, ok := holds(p)
		if !ok {
			t.Errorf("no storey holds the bridge's line at %v", p)
		} else if !slices.Contains(changed, c) {
			t.Errorf("the cell %d under the bridge at %v is not among those changed", c, p)
		}
	}
	if again := lay(more); len(again) != 0 {
		t.Errorf("the same laid again changed the cells %v", again)
	}
	lay(own)
	if count() != before {
		t.Errorf("%d storeys over the level's own roads again, %d before", count(), before)
	}
	if _, ok := holds(placeAlong(line, 60)); ok {
		t.Error("a storey still holds the bridge's line once it is gone")
	}
}

// placeAlong is the place s along a line
func placeAlong(line []geom.Vec, s float64) geom.Vec {
	for k := 1; k < len(line); k++ {
		d := line[k].Sub(line[k-1])
		l := float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y)
		if l = math.Sqrt(l); s <= l || k == len(line)-1 {
			f := float32(s / l)
			return line[k-1].Add(geom.NewVec(d.X*f, d.Y*f))
		}
		s -= l
	}
	return line[len(line)-1]
}
