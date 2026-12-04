package roads_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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
// level's own), and those projected, last as each was (nil taken back), and has the topography
// draw them
type recorder struct {
	g     ground.Patcher
	tiles map[[2]int]*mapfile.Ground
	calls int
	shown map[[2]int]*mapfile.Ground
}

func (r *recorder) Project(col, row int, t *mapfile.Ground) {
	r.shown[[2]int{col, row}] = t
	r.g.Project(col, row, t)
}

// projecting is the tiles projected and not taken back
func (r *recorder) projecting() map[[2]int]*mapfile.Ground {
	out := map[[2]int]*mapfile.Ground{}
	for at, t := range r.shown {
		if t != nil {
			out[at] = t
		}
	}
	return out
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
	// the roads' kinds of cell a road, the ground's and the sea's the ground
	kinds := f.board.Read(0).CellKinds()
	kinds.Define("road", cell.Kind{Pace: 1, Allows: cell.Land})
	kinds.Define("ground", cell.Kind{Pace: 0.5, Allows: cell.Land})
	var table []string
	for k := range 19 {
		table = append(table, fmt.Sprintf("%d: %s", k, map[bool]string{true: "ground",
			false: "road"}[k >= 17]))
	}
	geography := "geography:\n  board: {" + strings.Join(table, ", ") + "}\n"
	if _, err := f.board.Lay(fstest.MapFS{"board.yaml": {Data: []byte(geography)}},
		"board.yaml"); err != nil {
		t.Fatal(err)
	}
	f.topo = topography.NewPlugin(f.w, f.board, nil, topography.Config{})
	rec := &recorder{g: f.topo.Write(), tiles: map[[2]int]*mapfile.Ground{},
		shown: map[[2]int]*mapfile.Ground{}}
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

// projected ticks f till some tile is projected
func (f *field) projected(rec *recorder) {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for len(rec.projecting()) == 0 {
		if time.Now().After(deadline) {
			f.t.Fatal("the road in hand never shown on the ground")
		}
		f.ticks(1)
		time.Sleep(5 * time.Millisecond)
	}
}

// kindAt is the name of the kind of the board's cell at a place
func (f *field) kindAt(at geom.Vec) string {
	f.t.Helper()
	brd := f.board.Read(0).Board()
	c, ok := brd.CellAt(at)
	if !ok {
		f.t.Fatalf("no cell at %v", at)
	}
	return brd.Kind(c).Name.String()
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
// draws the same, loaded over a game with a road of its own too; razed, every tile told anew
// is the level's own again.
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
	if got := f.kindAt(geom.NewVec(300, 220)); got != "road" {
		t.Errorf("the road built's line lies in a cell of %q, want a road's", got)
	}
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
	if got := loaded.kindAt(geom.NewVec(300, 220)); got != "road" {
		t.Errorf("after a load the road built's line lies in a cell of %q, want a road's", got)
	}
	if len(again.tiles) != len(built) {
		t.Errorf("after a load %d tiles told anew, want %d", len(again.tiles), len(built))
	}
	for at, g := range built {
		if !sameTile(again.tiles[at], g) {
			t.Errorf("after a load the tile %v drawn otherwise", at)
		}
	}
	other, more := mappedField(t, dir)
	other.start()
	other.give(roads.Mark{At: geom.NewVec(150, 150)})
	other.give(roads.Mark{At: geom.NewVec(150, 297)})
	other.give(roads.Build{})
	other.ticks(2)
	other.baked(more, 0)
	calls := more.calls
	other.load(f)
	other.baked(more, calls)
	for at, g := range more.tiles {
		if !sameTile(g, built[at]) {
			t.Errorf("after a load over a road of its own the tile %v drawn otherwise", at)
		}
	}
	for at, g := range built {
		if !sameTile(more.tiles[at], g) {
			t.Errorf("after a load over a road of its own the tile %v not drawn as loaded", at)
		}
	}
	for at, want := range map[geom.Vec]string{geom.NewVec(300, 220): "road",
		geom.NewVec(150, 220): "ground"} {
		if got := other.kindAt(at); got != want {
			t.Errorf("after a load over a road of its own the cell at %v is of %q, want %q",
				at, got, want)
		}
	}

	calls = rec.calls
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
	if got := f.kindAt(geom.NewVec(300, 220)); got != "ground" {
		t.Errorf("the road razed's line lies in a cell of %q, want the ground's", got)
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

// TestMapped_ACurveRoundsItsCornerAndOneFoldedBackIsRefused lays a road in curves from the
// field onto the level's road round a corner: one folded back round its corner is refused, its
// bend named; with its end marked anew the window asks once the end is marked, not at the
// corner; its line runs from its start onto the road's line nearer the corner than the straight
// way, no piece turning more than 5°, and it is baked into the ground where it bends.
func TestMapped_ACurveRoundsItsCornerAndOneFoldedBackIsRefused(t *testing.T) {
	dir := bandsLevel(t)
	f, rec := mappedField(t, dir)
	f.start()
	f.give(roads.Curved{On: true})
	start, corner, back := geom.NewVec(200, 120), geom.NewVec(300, 120), geom.NewVec(250, 121)
	f.give(roads.Mark{At: start})
	f.give(roads.Mark{At: corner})
	if ask, _, reason := f.roads.Says(); ask != "" {
		t.Fatalf("the window asks %q at the corner (%q), want nothing till the end", ask, reason)
	}
	f.give(roads.Mark{At: back})
	if _, _, ok := f.roads.Read(0).Estimate(1); ok {
		t.Error("a curve folded back round its corner planned, want it refused")
	}
	if _, _, reason := f.roads.Says(); !strings.Contains(reason, "bends 0 m round") {
		t.Errorf("the curve folded back refused for %q, want its bend named", reason)
	}
	// marked again, the end folded back is taken back
	f.give(roads.Mark{At: back})
	f.give(roads.Mark{At: geom.NewVec(300, 297)})
	e, _, ok := f.roads.Read(0).Estimate(1)
	end := geom.NewVec(300, 296)
	if !ok || e.Line[0] != start || e.Line[len(e.Line)-1] != end {
		t.Fatalf("the curve planned %v, want one from %v onto the road's line at %v", e.Line,
			start, end)
	}
	if ask, _, reason := f.roads.Says(); ask != "Build the road?" {
		t.Fatalf("the window asks %q at the curve's end, the reason %q", ask, reason)
	}
	nearest := float32(1e9)
	for k, p := range e.Line {
		d := p.Sub(corner)
		nearest = min(nearest, float32(math.Sqrt(float64(d.X*d.X+d.Y*d.Y))))
		if k < 2 {
			continue
		}
		a, b := e.Line[k-1].Sub(e.Line[k-2]), p.Sub(e.Line[k-1])
		turn := math.Abs(math.Remainder(math.Atan2(float64(b.Y), float64(b.X))-
			math.Atan2(float64(a.Y), float64(a.X)), 2*math.Pi))
		if turn > math.Pi/36 {
			t.Errorf("the curve turns %.2f° at %v, want 5° at the most", turn*180/math.Pi,
				e.Line[k-1])
		}
	}
	// the straight way from the start to the end passes the corner 87 m off, the curve 51 m
	if nearest > 60 {
		t.Errorf("the curve passes the corner %.0f m off, want it bowed toward it", nearest)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, 0)
	if g := rec.tiles[[2]int{1, 0}]; g == nil || !carriagewayNear(g, geom.NewVec(275, 164)) {
		t.Errorf("the tile the curve bends in drawn %v, want its lanes laid round the bend", g)
	}
}

// TestMapped_ARoadInHandIsShownOnTheGroundAndBuiltAsShown lays a road out from the field onto
// the level's road: its ground is projected where its lanes run before any tile is told anew;
// built, the tiles shown are told anew as they were within two ticks, no bake waited for, and
// the projection is taken back; a road laid out, its window cancelled and the tool put down,
// takes its projection back.
func TestMapped_ARoadInHandIsShownOnTheGroundAndBuiltAsShown(t *testing.T) {
	dir := bandsLevel(t)
	f, rec := mappedField(t, dir)
	f.start()
	f.give(roads.Mark{At: geom.NewVec(300, 150)})
	f.give(roads.Mark{At: geom.NewVec(300, 297)})
	f.projected(rec)
	shown := rec.projecting()
	if got := f.kindAt(geom.NewVec(300, 220)); got != "ground" {
		t.Errorf("the road in hand's line lies in a cell of %q before it is built", got)
	}
	if rec.calls != 0 {
		t.Errorf("%d tiles told anew before the road is built", rec.calls)
	}
	if g := shown[[2]int{1, 0}]; g == nil || !carriagewayNear(g, geom.NewVec(300, 220)) {
		t.Errorf("the tile the road runs in projected %v, want its lanes laid", g)
	}
	f.give(roads.Build{})
	f.ticks(2)
	if len(rec.tiles) != len(shown) {
		t.Errorf("%d tiles told anew two ticks after the road is built, want the %d shown",
			len(rec.tiles), len(shown))
	}
	for at, g := range shown {
		if !sameTile(rec.tiles[at], g) {
			t.Errorf("the tile %v told otherwise than it was shown", at)
		}
	}
	if left := rec.projecting(); len(left) != 0 {
		t.Errorf("the tiles %d still projected once the road is built", len(left))
	}
	if got := f.kindAt(geom.NewVec(300, 220)); got != "road" {
		t.Errorf("the road built's line lies in a cell of %q two ticks after, want a road's",
			got)
	}

	f.give(roads.Mark{At: geom.NewVec(150, 150)})
	f.give(roads.Mark{At: geom.NewVec(150, 297)})
	f.projected(rec)
	f.give(roads.Cancel{})
	f.ticks(40)
	if left := rec.projecting(); len(left) != 0 {
		t.Errorf("the tiles %d still projected once the road in hand is put down", len(left))
	}
}
