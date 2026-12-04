package roads_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/mosaic"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/roads"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// decksSide is the side of mosaic's testdata/decks, metres
const decksSide = 592

// bandsLevel is the folder of mosaic's testdata/decks, a residential road west to east along
// y 296 crossed by a bridge and a tunnel, its roads laid as bands, cut into tiles of 256 m and
// baked whole
func bandsLevel(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	for _, name := range []string{"level.yaml", "heights.png", "features.geojson"} {
		data, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "level.yaml" {
			data = append(data, "\nmosaic:\n  roads: bands\n"...)
		}
		if err := os.WriteFile(filepath.Join(src, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	err := mosaic.Cut(os.DirFS(src), "level.yaml", dir, mosaic.Cutting{Tile: 256})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(decksSide, decksSide)
	if board == nil {
		board = &msite.Board{}
	}
	if err := mapfile.CutBoard(dir, "level.yaml", board.Kept()); err != nil {
		t.Fatal(err)
	}
	laid, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	err = mosaic.Bake(laid, worked.Roads, decksSide, decksSide, dir, "level.yaml",
		mosaic.Baking{})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// recorder notes the tiles of the finest tier told anew, last as each was told (nil the
// level's own), and has the topography draw them
type recorder struct {
	g     ground.Patcher
	tiles map[[2]int]*mapfile.Ground
	calls int
}

func (r *recorder) Patch(tier, col, row int, t *mapfile.Ground) error {
	if tier == 0 {
		r.tiles[[2]int{col, row}] = t
	}
	r.calls++
	return r.g.Patch(tier, col, row, t)
}

// mappedField is a field over the level in dir, the roads drawn by its topography through rec
func mappedField(t *testing.T, dir string) (*field, *recorder) {
	side := uint32(decksSide)
	if l, err := mapfile.Load(os.DirFS(dir), "level.yaml"); err == nil {
		side = uint32(l.Width)
	}
	t.Helper()
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, msite.Rules)
	if err != nil {
		t.Fatal(err)
	}
	f := &field{t: t}
	f.w = world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: side, Height: side},
		Entities: world.EntitiesCfg{MaxCount: 16, MinSize: 1, MaxSize: 16},
		Heights:  true,
	})
	f.m = motion.NewPlugin(f.w)
	f.col = collision.NewPlugin(f.w, f.m)
	f.board = board.NewPlugin(g, &cell.MultipleOccupancy{}, f.w)
	f.topo = topography.NewPlugin(f.w, f.board, nil, topography.Config{})
	rec := &recorder{g: f.topo.Write(), tiles: map[[2]int]*mapfile.Ground{}}
	f.roads = roads.NewPlugin(f.w, f.board, roads.Config{Kind: "residential"}).
		WithPatcher(rec)
	if err := f.w.Carry(f.roads); err != nil {
		t.Fatal(err)
	}
	return f, rec
}

// baked ticks f till the ground a change reached is drawn anew, calls Patch calls more than
// before
func (f *field) baked(rec *recorder, before int) {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for rec.calls == before {
		if time.Now().After(deadline) {
			f.t.Fatal("the ground never baked anew")
		}
		f.ticks(1)
		time.Sleep(5 * time.Millisecond)
	}
}

// carriagewayNear reports whether a tile's meshes of the standard scale lay a road's lanes
// within 4 m of a point
func carriagewayNear(g *mapfile.Ground, at geom.Vec) bool {
	for i := range g.Meshes {
		m := &g.Meshes[i]
		if m.Finest > 3 {
			continue
		}
		for v := range len(m.Vertices) / mapfile.VertexWords {
			gv := g.Vertex(m, v)
			d := gv.At.Sub(at)
			if gv.Kind == uint8(mosaic.Carriageway) && d.X*d.X+d.Y*d.Y < 16 {
				return true
			}
		}
	}
	return false
}

// TestMapped_ARoadBuiltIsBakedIntoTheGroundAndRazedLeavesTheLevelsOwn builds a residential
// road from the field south of the level's road onto it: once built and baked its lanes lie in
// the ground drawn where they run and no tile far off is told anew; a game saved and loaded
// draws the same; razed, every tile told anew is the level's own again.
func TestMapped_ARoadBuiltIsBakedIntoTheGroundAndRazedLeavesTheLevelsOwn(t *testing.T) {
	dir := bandsLevel(t)
	f, rec := mappedField(t, dir)
	f.start()
	f.give(roads.Mark{At: geom.NewVec(300, 150)})
	f.give(roads.Mark{At: geom.NewVec(300, 297)})
	e, _, ok := f.roads.Read(0).Estimate(1)
	if !ok || len(e.Line) != 2 || e.Line[1] != geom.NewVec(300, 296) ||
		e.Highway != "residential" {
		t.Fatalf("the road planned %v, want one onto the level's road's line at 300, 296", e)
	}
	if ask, _, reason := f.roads.Says(); ask != "Build the road?" {
		t.Fatalf("the window asks %q, the reason %q", ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	if edits := f.roads.Res.Edits; len(edits) != 1 || edits[0].Raze {
		t.Fatalf("the edits once built %v, want the road", edits)
	}
	f.baked(rec, 0)
	built := map[[2]int]*mapfile.Ground{}
	for at, g := range rec.tiles {
		built[at] = g
	}
	if g := built[[2]int{1, 0}]; g == nil || !carriagewayNear(g, geom.NewVec(300, 220)) {
		t.Errorf("the tile the road runs in drawn %v, want its lanes laid", g)
	}
	for _, far := range [][2]int{{0, 2}, {2, 2}} {
		if _, ok := built[far]; ok {
			t.Errorf("the tile %v far off told anew", far)
		}
	}

	loaded, again := mappedField(t, dir)
	loaded.start()
	loaded.load(f)
	loaded.baked(again, 0)
	if len(again.tiles) != len(built) {
		t.Errorf("after a load %d tiles told anew, want %d", len(again.tiles), len(built))
	}
	for at, g := range built {
		if !sameTile(again.tiles[at], g) {
			t.Errorf("after a load the tile %v drawn otherwise", at)
		}
	}

	calls := rec.calls
	f.give(roads.Raze{At: geom.NewVec(300, 220), Pick: true})
	if e, _, ok := f.roads.Read(0).Estimate(1); !ok || !e.Razes || len(e.Line) != 2 {
		t.Fatalf("the plan razing %v, want the road built", e)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, calls)
	for at, g := range rec.tiles {
		if g != nil {
			t.Errorf("the tile %v told anew once the road is razed, want the level's own", at)
		}
	}
}

// sameTile reports whether two tiles keep the same ground to the word
func sameTile(a, b *mapfile.Ground) bool {
	if a == nil || b == nil || len(a.Meshes) != len(b.Meshes) {
		return a == b
	}
	for i := range a.Meshes {
		x, y := &a.Meshes[i], &b.Meshes[i]
		if x.Square != y.Square || x.Base != y.Base || len(x.Vertices) != len(y.Vertices) {
			return false
		}
		for k := range x.Vertices {
			if x.Vertices[k] != y.Vertices[k] {
				return false
			}
		}
	}
	return true
}
