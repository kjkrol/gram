package roads_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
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
	"github.com/kjkrol/gram/plugins/roads/site"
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
	return bandsLevelWith(t, "")
}

// bandsLevelWith is bandsLevel with more sections in its table of roads, each a line
func bandsLevelWith(t *testing.T, sections string) string {
	t.Helper()
	return bandsLevelOver(t, sections, nil)
}

// bandsLevelOver is bandsLevelWith, its heights, pixels of 16 m in hundredths of a metre,
// shaped first where shape is given
func bandsLevelOver(t *testing.T, sections string, shape func(*image.Gray16)) string {
	t.Helper()
	src := t.TempDir()
	for _, name := range []string{"level.yaml", "heights.png", "features.geojson"} {
		data, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "level.yaml" {
			data = bytes.Replace(data, []byte("  residential:"),
				[]byte(sections+"  residential:"), 1)
			data = append(data, "\nmosaic:\n  roads: bands\n"...)
		}
		if name == "heights.png" && shape != nil {
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			shape(img.(*image.Gray16))
			if err := png.Encode(&out, img); err != nil {
				t.Fatal(err)
			}
			data = out.Bytes()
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
// level's own), and the lines from afar of the overview's, and has the topography draw them
type recorder struct {
	g     ground.Patcher
	tiles map[[2]int]*mapfile.Ground
	calls int
	lines map[[2]int][]mapfile.LinePiece
	lined int
}

func (r *recorder) PatchLines(col, row int, lines []mapfile.LinePiece) {
	r.lines[[2]int{col, row}] = lines
	r.lined++
	r.g.PatchLines(col, row, lines)
}

// along reports whether a line from afar told anew runs along the way from a to b
func (r *recorder) along(a, b geom.Vec) bool {
	mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
	off := func(p geom.Vec, a, b geom.Vec) float32 {
		d := b.Sub(a)
		t := min(max(((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/(d.X*d.X+d.Y*d.Y), 0), 1)
		return f32.Hypot(a.X+d.X*t-p.X, a.Y+d.Y*t-p.Y)
	}
	for _, tile := range r.lines {
		for _, p := range tile {
			if p.From != p.To && off(mid, p.From, p.To) < 0.5 && off(p.From, a, b) < 3 &&
				off(p.To, a, b) < 3 {
				return true
			}
		}
	}
	return false
}

// relined ticks f till the lines from afar a change reached are told anew, PatchLines called
// more than before
func (f *field) relined(rec *recorder, before int) {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for rec.lined == before {
		if time.Now().After(deadline) {
			f.t.Fatal("the lines from afar never told anew")
		}
		f.ticks(1)
		time.Sleep(5 * time.Millisecond)
	}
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
	f.held = &cell.MultipleOccupancy{}
	f.board = board.NewPlugin(g, f.held, f.w)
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
		lines: map[[2]int][]mapfile.LinePiece{}}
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

// bakedAhead ticks f, the road tool held, till the ground of the road in hand is baked
func (f *field) bakedAhead() {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for !f.roads.BakedAhead() {
		if time.Now().After(deadline) {
			f.t.Fatal("the ground of the road in hand never baked")
		}
		f.give(roads.Held{})
		time.Sleep(5 * time.Millisecond)
	}
}

// celled ticks f till the board's cell at a place is of a kind
func (f *field) celled(at geom.Vec, want string) {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for f.kindAt(at) != want {
		if time.Now().After(deadline) {
			f.t.Fatalf("the cell at %v never of %q, of %q still", at, want, f.kindAt(at))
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
	return kindNear(g, at, mosaic.Carriageway)
}

// kindNear reports whether a tile's meshes of the standard scale lay a surface of a kind
// within 4 m of a point
func kindNear(g *mapfile.Ground, at geom.Vec, kind mosaic.Kind) bool {
	for i := range g.Meshes {
		m := &g.Meshes[i]
		if m.Finest > 3 {
			continue
		}
		for v := range len(m.Vertices) / mapfile.VertexWords {
			gv := g.Vertex(m, v)
			d := gv.At.Sub(at)
			if gv.Kind == uint8(kind) && d.X*d.X+d.Y*d.Y < 16 {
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
	if ask, _, reason := f.roads.Says(); ask != "" {
		t.Fatalf("the window asks %q (%q) once the ends are marked, want nothing till OK", ask,
			reason)
	}
	f.give(roads.Done{})
	if ask, _, reason := f.roads.Says(); ask != "Build the road?" {
		t.Fatalf("the window asks %q, the reason %q", ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	if edits := f.roads.Res.Edits; len(edits) != 1 || edits[0].Raze {
		t.Fatalf("the edits once built %v, want the road", edits)
	}
	f.baked(rec, 0)
	f.celled(geom.NewVec(300, 220), "road")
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
	north, south := geom.NewVec(300, 150), geom.NewVec(300, 296)
	f.relined(rec, 0)
	if !rec.along(north, south) {
		t.Error("no line from afar along the road built")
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
	loaded.relined(again, 0)
	if !again.along(north, south) {
		t.Error("after a load no line from afar along the road built")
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
	other.give(roads.Done{})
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
	f.celled(geom.NewVec(300, 220), "ground")
	if rec.along(north, south) {
		t.Error("a line from afar along the road razed")
	}
	if !rec.along(geom.NewVec(200, 296), geom.NewVec(400, 296)) {
		t.Error("no line from afar along the level's own road, a road razed off it")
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

// TestMapped_ARoadBendsThroughThePointsMarkedAfterItsEnds lays a road out from the field onto
// the level's road by its ends, then bends it: the cursor shows it through the point aimed at
// till the cursor leaves the picture; a point marked bends it through it, one marked nearer its
// start goes before it and is taken back marked again, one bending it too tight is refused with
// its bend named; the road is kept while its tool is held, asked about only at OK, and built and
// walked as it bends.
func TestMapped_ARoadBendsThroughThePointsMarkedAfterItsEnds(t *testing.T) {
	dir := bandsLevel(t)
	f, rec := mappedField(t, dir)
	f.start()
	start, end := geom.NewVec(200, 120), geom.NewVec(300, 296)
	f.give(roads.Mark{At: start})
	f.give(roads.Mark{At: geom.NewVec(300, 297)})
	if title, _ := f.roads.Bends(); title != "The road laid out" {
		t.Fatalf("the window of the road laid out titled %q once its ends are marked", title)
	}
	line := func() []geom.Vec {
		t.Helper()
		e, _, ok := f.roads.Read(0).Estimate(1)
		if !ok {
			_, _, reason := f.roads.Says()
			t.Fatalf("no road planned: %q", reason)
		}
		return e.Line
	}
	if l := line(); len(l) != 2 || l[0] != start || l[1] != end {
		t.Fatalf("the road planned by its ends runs %v, want straight from %v to %v", l, start,
			end)
	}
	bend := geom.NewVec(290, 150)
	f.give(roads.Aim{At: bend})
	if !slices.Contains(line(), bend) {
		t.Errorf("the road aimed at %v runs %v, want it through the point", bend, line())
	}
	f.ticks(4)
	if l := line(); len(l) != 2 {
		t.Errorf("the road runs %v once the cursor left the picture, want straight again", l)
	}
	f.give(roads.Mark{At: bend})
	l := line()
	if l[0] != start || l[len(l)-1] != end || !slices.Contains(l, bend) {
		t.Fatalf("the road bent runs %v, want it from %v through %v to %v", l, start, bend, end)
	}
	for k := 2; k < len(l); k++ {
		a, b := l[k-1].Sub(l[k-2]), l[k].Sub(l[k-1])
		turn := math.Abs(math.Remainder(math.Atan2(float64(b.Y), float64(b.X))-
			math.Atan2(float64(a.Y), float64(a.X)), 2*math.Pi))
		if turn > math.Pi/36 {
			t.Errorf("the road turns %.2f° at %v, want 5° at the most", turn*180/math.Pi,
				l[k-1])
		}
	}
	nearer := geom.NewVec(240, 125)
	f.give(roads.Mark{At: nearer})
	l = line()
	if i, j := slices.Index(l, nearer), slices.Index(l, bend); i < 0 || j < 0 || i > j {
		t.Errorf("a point marked nearer the start lies at %d of the road, the first at %d", i, j)
	}
	f.give(roads.Mark{At: nearer})
	if l = line(); slices.Contains(l, nearer) || !slices.Contains(l, bend) {
		t.Errorf("a point marked again left the road through %v, want it taken back", l)
	}
	tight := geom.NewVec(212, 112)
	f.give(roads.Mark{At: tight})
	if _, _, ok := f.roads.Read(0).Estimate(1); ok {
		t.Error("a road bent too tight planned, want it refused")
	}
	if _, _, reason := f.roads.Says(); !strings.Contains(reason, "m round, where a") {
		t.Errorf("the road bent too tight refused for %q, want its bend named", reason)
	}
	f.give(roads.Mark{At: tight})
	for range 40 {
		f.give(roads.Held{})
	}
	if l = line(); !slices.Contains(l, bend) {
		t.Fatalf("the road held 40 ticks runs %v, want it bent still", l)
	}
	if ask, _, reason := f.roads.Says(); ask != "" {
		t.Fatalf("the window asks %q (%q) before OK", ask, reason)
	}
	f.give(roads.Done{})
	if ask, _, reason := f.roads.Says(); ask != "Build the road?" {
		t.Fatalf("the window asks %q at OK, the reason %q", ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, 0)
	if g := rec.tiles[[2]int{1, 0}]; g == nil || !carriagewayNear(g, bend) {
		t.Errorf("the tile the road bends in drawn %v, want its lanes laid through %v", g, bend)
	}
	f.celled(bend, "road")
}

// TestMapped_ARoadInHandIsBakedAheadAndDrawnOnlyOnceBuilt lays a road out from the field onto
// the level's road: its ground is baked while it is in hand, no tile drawn anew and no cell
// laid; built, its lanes are drawn within two ticks, no bake waited for, and the cells follow.
// A road built while its ground is still baked waits for no bake of its own.
func TestMapped_ARoadInHandIsBakedAheadAndDrawnOnlyOnceBuilt(t *testing.T) {
	dir := bandsLevel(t)
	f, rec := mappedField(t, dir)
	f.start()
	f.give(roads.Mark{At: geom.NewVec(300, 150)})
	f.give(roads.Mark{At: geom.NewVec(300, 297)})
	f.bakedAhead()
	if rec.calls != 0 || rec.lined != 0 {
		t.Errorf("%d tiles and the lines from afar of %d told anew before the road is built",
			rec.calls, rec.lined)
	}
	if got := f.kindAt(geom.NewVec(300, 220)); got != "ground" {
		t.Errorf("the road in hand's line lies in a cell of %q before it is built", got)
	}
	f.give(roads.Done{})
	f.give(roads.Build{})
	f.ticks(2)
	if g := rec.tiles[[2]int{1, 0}]; g == nil || !carriagewayNear(g, geom.NewVec(300, 220)) {
		t.Errorf("the tile the road runs in drawn %v two ticks after it is built, want its "+
			"lanes laid", g)
	}
	f.celled(geom.NewVec(300, 220), "road")
	f.relined(rec, 0)
	if !rec.along(geom.NewVec(300, 150), geom.NewVec(300, 296)) {
		t.Error("no line from afar along the road built of its ground baked ahead")
	}

	calls := rec.calls
	f.give(roads.Mark{At: geom.NewVec(150, 150)})
	f.give(roads.Mark{At: geom.NewVec(150, 297)})
	f.give(roads.Done{})
	f.give(roads.Build{})
	f.ticks(2)
	if f.roads.Waiting() {
		t.Error("a road built while its ground is baked ahead waits for a bake of its own")
	}
	f.baked(rec, calls)
	if g := rec.tiles[[2]int{0, 0}]; g == nil || !carriagewayNear(g, geom.NewVec(150, 220)) {
		t.Errorf("the tile the second road runs in drawn %v, want its lanes laid", g)
	}
	f.celled(geom.NewVec(150, 220), "road")
}

// TestMapped_ASquareAndACrossingBuiltAreBakedIntoTheGroundAndRazedLeaveTheLevelsOwn lays a
// square beside the level's road by its corners and a crossing on the road by one point: each
// lies in the ground drawn once baked, the square's cells walked, and razed both leave every
// tile the level's own.
func TestMapped_ASquareAndACrossingBuiltAreBakedIntoTheGroundAndRazedLeaveTheLevelsOwn(
	t *testing.T) {
	dir := bandsLevelWith(t, "  pedestrian: {lanes: 1, lane: 5}\n  crossing: {lane: 4}\n")
	f, rec := mappedField(t, dir)
	f.start()
	f.give(roads.Kind{Name: site.AsSquare})
	// the road's pavement ends 5 m north of its line along y 296
	for _, at := range []geom.Vec{geom.NewVec(80, 250), geom.NewVec(130, 250),
		geom.NewVec(130, 290), geom.NewVec(80, 290)} {
		f.give(roads.Mark{At: at})
	}
	f.give(roads.Done{})
	e, _, ok := f.roads.Read(0).Estimate(1)
	if ask, _, reason := f.roads.Says(); !ok || ask != "Build the square?" ||
		e.Line[2] != geom.NewVec(130, 291) || e.Area != 50*41 {
		t.Fatalf("the square planned %v of %g m², asked %q, the reason %q", e.Line, e.Area,
			ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, 0)
	f.celled(geom.NewVec(105, 270), "road")
	// a level square's ground has corners at its outline alone
	if g := rec.tiles[[2]int{0, 1}]; g == nil || !kindNear(g, geom.NewVec(130, 259),
		mosaic.Square) {
		t.Errorf("the tile the square lies in is drawn with none of its ground, told anew %v",
			g != nil)
	}

	calls := rec.calls
	f.give(roads.Kind{Name: site.AsCrossing})
	f.give(roads.Mark{At: geom.NewVec(100, 297)})
	e, _, ok = f.roads.Read(0).Estimate(1)
	if ask, _, reason := f.roads.Says(); !ok || ask != "Build the crossing?" ||
		len(e.Line) != 2 || e.Line[0].X != 100 || e.Line[1].X != 100 {
		t.Fatalf("the crossing planned %v, asked %q, the reason %q", e.Line, ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, calls)
	if g := rec.tiles[[2]int{0, 1}]; g == nil || !kindNear(g, geom.NewVec(100, 296),
		mosaic.Crossing) {
		t.Errorf("the tile the crossing lies in is drawn with none of its stripes, told "+
			"anew %v", g != nil)
	}

	for _, at := range []geom.Vec{geom.NewVec(100, 296), geom.NewVec(105, 270)} {
		calls = rec.calls
		f.give(roads.Raze{At: at, Pick: true})
		if e, _, ok := f.roads.Read(0).Estimate(1); !ok || !e.Razes {
			t.Fatalf("nothing asked about to raze at %v: %v", at, e)
		}
		f.give(roads.Build{})
		f.ticks(2)
		f.baked(rec, calls)
	}
	for at, g := range rec.tiles {
		if g != nil {
			t.Errorf("the tile %v told anew once both are razed, want the level's own", at)
		}
	}
	f.celled(geom.NewVec(105, 270), "ground")
}

// valleyAndRidge sinks a valley 10 m deep from x 80 to 144 and raises a ridge 12 m high from
// x 448 to 512, both from y 64 to 224, their sides half as far off the plane
func valleyAndRidge(g *image.Gray16) {
	for row := 4; row <= 14; row++ {
		for col, by := range map[int]int{5: -500, 6: -1000, 7: -1000, 8: -1000, 9: -500,
			28: 600, 29: 1200, 30: 1200, 31: 1200, 32: 600} {
			px := g.Gray16At(col, row)
			px.Y = uint16(int(px.Y) + by)
			g.SetGray16(col, row, px)
		}
	}
}

// storeysAt is how many storeys the board's cells keep at a place
func (f *field) storeysAt(at geom.Vec) int {
	f.t.Helper()
	m, ok := f.board.Read(0).Board().Mapped()
	if !ok {
		f.t.Fatal("the board is of no map's own cells")
	}
	n := 0
	m.StoreysOn(at, func(cell.ID, uint8, float32, float32) bool {
		n++
		return true
	})
	return n
}

// storeyed ticks f till the board's cells keep storeys at a place or, where none is wanted,
// keep none
func (f *field) storeyed(at geom.Vec, want bool) {
	f.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for (f.storeysAt(at) > 0) != want {
		if time.Now().After(deadline) {
			f.t.Fatalf("the cells at %v keep %d storeys still", at, f.storeysAt(at))
		}
		f.ticks(1)
		time.Sleep(5 * time.Millisecond)
	}
}

// TestMapped_ABridgeAndATunnelBuiltAreStoreysOfTheBoardAndRazedLeaveTheLevelsOwn lays a bridge
// over a valley and a tunnel through a ridge with their tools: each is planned on its level
// with how far it stands off the ground, built it is storeys of the cells under and over it, a
// game loaded keeps them, and razed the board keeps none there and every tile is the level's.
func TestMapped_ABridgeAndATunnelBuiltAreStoreysOfTheBoardAndRazedLeaveTheLevelsOwn(
	t *testing.T) {
	dir := bandsLevelOver(t, "", valleyAndRidge)
	f, rec := mappedField(t, dir)
	f.start()
	over, under := geom.NewVec(112, 144), geom.NewVec(480, 144)
	for _, at := range []geom.Vec{over, under} {
		if n := f.storeysAt(at); n != 0 {
			t.Fatalf("the level keeps %d storeys at %v, want none", n, at)
		}
	}

	f.give(roads.Held{Level: 1})
	f.give(roads.Mark{At: geom.NewVec(66, 144)})
	f.give(roads.Mark{At: geom.NewVec(160, 144)})
	e, _, ok := f.roads.Read(0).Estimate(1)
	if !ok || e.Level != 1 || e.Lift < 9 || e.Lift > 11 || e.Drop > 0.5 {
		_, _, reason := f.roads.Says()
		t.Fatalf("the bridge planned %+v (%q), want one a level up 10 m over the valley", e,
			reason)
	}
	f.give(roads.Done{})
	if ask, _, reason := f.roads.Says(); ask != "Build the bridge?" {
		t.Fatalf("the window asks %q, the reason %q", ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, 0)
	f.storeyed(over, true)

	calls := rec.calls
	f.give(roads.Held{Level: -1})
	f.give(roads.Mark{At: geom.NewVec(436, 144)})
	f.give(roads.Mark{At: geom.NewVec(526, 144)})
	e, _, ok = f.roads.Read(0).Estimate(1)
	if !ok || e.Level != -1 || e.Drop < 11 || e.Drop > 13 {
		_, _, reason := f.roads.Says()
		t.Fatalf("the tunnel planned %+v (%q), want one a level down 12 m under the ridge", e,
			reason)
	}
	f.give(roads.Done{})
	if ask, _, reason := f.roads.Says(); ask != "Build the tunnel?" {
		t.Fatalf("the window asks %q, the reason %q", ask, reason)
	}
	f.give(roads.Build{})
	f.ticks(2)
	f.baked(rec, calls)
	f.storeyed(under, true)
	f.storeyed(over, true)

	loaded, again := mappedField(t, dir)
	loaded.start()
	loaded.load(f)
	// before a step: who stood on a storey as the game was saved stands on it still
	for _, at := range []geom.Vec{over, under} {
		if loaded.storeysAt(at) == 0 {
			t.Errorf("the game loaded keeps no storey at %v before its first step", at)
		}
	}
	loaded.baked(again, 0)
	loaded.storeyed(over, true)
	loaded.storeyed(under, true)

	m, _ := f.board.Read(0).Board().Mapped()
	var deck cell.ID
	var level cell.Level
	m.StoreysOn(over, func(c cell.ID, l uint8, _, _ float32) bool {
		deck, level = c, cell.Level(l)
		return false
	})
	f.held.Enter(deck, level, 77, cell.Land)
	f.give(roads.Raze{At: over, Pick: true})
	_, _, reason := f.roads.Says()
	if _, _, ok := f.roads.Read(0).Estimate(1); ok || !strings.Contains(reason, "nobody") {
		t.Fatalf("the bridge somebody stands on is razed, the reason %q", reason)
	}
	f.held.Leave(deck, 77)

	for _, at := range []geom.Vec{over, under} {
		calls = rec.calls
		f.give(roads.Raze{At: at, Pick: true})
		if e, _, ok := f.roads.Read(0).Estimate(1); !ok || !e.Razes || e.Level == 0 {
			_, _, reason := f.roads.Says()
			t.Fatalf("the plan razing at %v %+v (%q), want the road off the ground", at, e,
				reason)
		}
		f.give(roads.Build{})
		f.ticks(2)
		f.baked(rec, calls)
		f.storeyed(at, false)
	}
	for at, g := range rec.tiles {
		if g != nil {
			t.Errorf("the tile %v told anew once both are razed, want the level's own", at)
		}
	}
}

// TestMapped_ARoadOffTheGroundIsRefusedWhereItIsNoBridgesOrTunnelsWay lays bridges and tunnels
// where none may lie, each refused for its reason.
func TestMapped_ARoadOffTheGroundIsRefusedWhereItIsNoBridgesOrTunnelsWay(t *testing.T) {
	f, _ := mappedField(t, bandsLevelOver(t, "", valleyAndRidge))
	f.start()
	for _, c := range []struct {
		name     string
		level    int
		from, to geom.Vec
		why      string
	}{
		{"a bridge over the plane", 1, geom.NewVec(300, 100), geom.NewVec(380, 100),
			"a road's way"},
		{"a bridge through the ridge", 1, geom.NewVec(436, 144), geom.NewVec(526, 144),
			"a tunnel's way"},
		{"a tunnel under the plane", -1, geom.NewVec(300, 100), geom.NewVec(380, 100),
			"a road's way"},
		{"a tunnel under the valley", -1, geom.NewVec(66, 144), geom.NewVec(160, 144),
			"a road's way"},
		{"a bridge across the level's bridge", 1, geom.NewVec(150, 300),
			geom.NewVec(250, 300), "crosses a bridge"},
		{"a tunnel across the level's tunnel", -1, geom.NewVec(380, 300),
			geom.NewVec(460, 300), "crosses a tunnel"},
	} {
		f.give(roads.Held{Level: c.level})
		f.give(roads.Mark{At: c.from})
		f.give(roads.Mark{At: c.to})
		_, _, reason := f.roads.Says()
		if _, _, ok := f.roads.Read(0).Estimate(1); ok || !strings.Contains(reason, c.why) {
			t.Errorf("%s is planned, the reason %q, want it refused as %q", c.name, reason,
				c.why)
		}
		f.give(roads.Cancel{})
		f.give(roads.Held{})
	}
}
