package topography_test

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world"
)

// the ground of a level of 512 x 256 m told from afar, a plane leaning east and south
func leaning(x, y float32) float32 { return 20 + 0.1*x + 0.05*y }

const heightStep = 0.05

// mappedLevel is a level of three cells over 512 x 256 m in two tiles of 256 m, keeping its
// ground from afar alone: the overview's tile, the leaning plane as two triangles
func mappedLevel(t *testing.T) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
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
	left := []mapfile.Cell{{ID: 0, Kind: 17, Anchor: geom.NewVec(50, 50),
		Middle: geom.NewVec(50, 50), Height: leaning(50, 50),
		Box: box(0, 0, 300, 256), Rings: ring(0, 0, 300, 0, 200, 256, 0, 256)}}
	right := []mapfile.Cell{
		{ID: 1, Kind: 0, Anchor: geom.NewVec(400, 50), Box: box(250, 0, 512, 128),
			Middle: geom.NewVec(400, 50), Height: leaning(400, 50),
			Rings: ring(300, 0, 512, 0, 512, 128, 250, 128)},
		{ID: 2, Kind: 18, Anchor: geom.NewVec(400, 200), Box: box(200, 128, 512, 256),
			Middle: geom.NewVec(400, 200), Height: leaning(400, 200),
			Rings: ring(250, 128, 512, 128, 512, 256, 200, 256)},
	}
	for col, cells := range [][]mapfile.Cell{left, right} {
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
	}
	m := mapfile.GroundMesh{Square: box(0, 0, 512, 256), Finest: 5, Coarsest: 5}
	for _, c := range []geom.Vec{geom.NewVec(0, 0), geom.NewVec(512, 0), geom.NewVec(0, 256),
		geom.NewVec(512, 256)} {
		w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: leaning(c.X, c.Y),
			Up: [3]float32{0, 0, 1}}, geom.Vec{}, 0, heightStep)
		if !ok {
			t.Fatal("a corner the mesh cannot tell")
		}
		m.Vertices = append(m.Vertices, w[:]...)
	}
	m.Indices = []uint32{0, 1, 2, 1, 3, 2}
	g := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{m}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, g); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 4, tolerances: {L5: 4}, afar: {3: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

func TestAReliefOfPointsIsTheGroundTheLevelsMeshesTell(t *testing.T) {
	level := mappedLevel(t)
	g, err := grid.DefaultGrids{}.Mosaic(level, 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 512, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 16},
		Heights:  true,
	})
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
	near := func(a, b float32) bool { return f32.Abs(a-b) <= heightStep/2+f32.Eps(a) }
	relief := topo.Write().Relief()
	for _, p := range []geom.Vec{geom.NewVec(3, 4), geom.NewVec(260, 128), geom.NewVec(511, 255),
		geom.NewVec(100, 230)} {
		if got := relief.At(p); !near(got, leaning(p.X, p.Y)) {
			t.Errorf("the ground at %v %v, want %v", p, got, leaning(p.X, p.Y))
		}
	}
	if low, high := topo.Read(0).Span(); !near(low, 0) || !near(high, leaning(512, 256)) {
		t.Errorf("the span %v to %v, want the sea's level to %v", low, high, leaning(512, 256))
	}
	for c := range cell.ID(3) {
		at := g.CellCenter(c)
		want := leaning(at.X, at.Y)
		if got := relief.Altitude(c); !near(got, want) {
			t.Errorf("the cell %d's level %v, want the map's at its middle %v", c, got, want)
		}
		corners, level := topo.Top(c, 2)
		if !near(level, want) || corners != [4]float32{level + 2, level + 2, level + 2, level + 2} {
			t.Errorf("the cell %d's top %v at %v, want all 2 over its level %v", c, corners,
				level, want)
		}
	}
	// from middle to middle: east 350 m up 35, south 150 m up 7.5
	for _, s := range []struct {
		from, to cell.ID
		want     float64
	}{{0, 1, 0.1}, {1, 0, -0.1}, {1, 2, 0.05}} {
		if got := topo.Rise(s.from, s.to); math.Abs(got-s.want) > 1e-3 {
			t.Errorf("the rise from %d to %d %v, want %v", s.from, s.to, got, s.want)
		}
	}
	read := topo.Read(0)
	if read.Free(100, 100, leaning(100, 100)-1) || !read.Free(100, 100, leaning(100, 100)+1) {
		t.Error("the cage stands otherwise than the ground")
	}
	if topo.Write().Grade(0, []float32{1, 2, 3, 4}) {
		t.Error("a cell of a map's ground graded")
	}
}

// TestAMappedGroundsKindsTellTheirDetailsSidesAndSways styles two kinds of a mapped level's
// ground with details of their own and a third with one of no side: each kind's column tells
// its detail's tile, the tile's side in tenths of a world unit and how much it sways, none for a
// kind of no detail, of no side or with the details off.
func TestAMappedGroundsKindsTellTheirDetailsSidesAndSways(t *testing.T) {
	g, err := grid.DefaultGrids{}.Mosaic(mappedLevel(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 512, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 16},
		Heights:  true,
	})
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	kinds := brd.Read(0).CellKinds()
	kinds.Define("ground", cell.Kind{Pace: 1, Allows: cell.Land, Sway: 0.6})
	kinds.Define("lane", cell.Kind{Pace: 1, Allows: cell.Land})
	kinds.Define("sea", cell.Kind{Pace: 1, Allows: cell.Water, Sway: 0.2})
	brd.Res.Laid.Surfaces = map[uint8]string{0: "ground", 3: "lane", 7: "sea"}
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
	grain := func() image.Image { return image.NewRGBA(image.Rect(0, 0, 8, 8)) }
	detail := func(side float32) painter.Detail {
		return painter.Detail{Middle: painter.Tier{Tiles: []painter.Tile{{Image: grain()}},
			Side: side}}
	}
	topo.Style("ground", painter.Style{Detail: detail(600)})
	topo.Style("lane", painter.Style{Detail: detail(300.25)})
	topo.Style("sea", painter.Style{Detail: detail(0)})
	// the sheet's tiles by name: ground, lane, sea
	want := map[int][4]byte{
		0: {1, 6000 & 255, 6000 >> 8, 153},
		3: {2, 3003 & 255, 3003 >> 8, 0},
		7: {0, 0, 0, 51},
	}
	row := topo.SurfaceLooks(true)
	for k := range 256 {
		got := [4]byte(row[4*k : 4*k+4])
		if got != want[k] {
			t.Errorf("the kind %d's look %v, want %v", k, got, want[k])
		}
	}
	row = topo.SurfaceLooks(false)
	if got := [4]byte(row[0:4]); got != [4]byte{0, 0, 0, 153} {
		t.Errorf("without the details, the ground's look %v, want its sway alone", got)
	}
}

func TestALevelsMeshesHaveTheWorldPhotographNoSheetOfWhatStandsAsTheLatticeHasIt(t *testing.T) {
	world0 := func() *world.Plugin {
		return world.NewPlugin(world.Config{
			Space:    world.SpaceCfg{Width: 512, Height: 256},
			Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 4, MaxSize: 4},
			Heights:  true,
			Sectors:  world.SectorsCfg{Buckets: 4},
			LOD:      lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.5, 0.2, 0.05, 0}},
		})
	}
	mosaic, err := grid.DefaultGrids{}.Mosaic(mappedLevel(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		g      grid.Grid
		sheets bool
	}{
		{"a level's meshes", mosaic, false},
		{"a lattice", grid.DefaultGrids{}.Square(16, 8, 32), true},
	} {
		w := world0()
		topography.NewPlugin(w, board.NewPlugin(c.g, &cell.MultipleOccupancy{}, w), nil,
			topography.Config{})
		if albedo, _, _, _, _ := w.Read(0).Sheet(); (albedo != nil) != c.sheets {
			t.Errorf("over %s the sheets of what stands made %v, want %v", c.name,
				albedo != nil, c.sheets)
		}
	}
}

// TestAMappedGroundsRunningWaterTellsHowWideItRipplesAndHowSlowItRunsAtTheLeast styles a kind
// of a mapped level's ground as running water rippling 0.8 m wide and never slower than 0.32 m
// a second, a second as running water styled no further and a third as still water: the first
// kind's column under its water tells its ripples' width in hundredths of a metre and its least
// speed in 65535ths of the fastest flow, the others none.
func TestAMappedGroundsRunningWaterTellsHowWideItRipplesAndHowSlowItRunsAtTheLeast(t *testing.T) {
	g, err := grid.DefaultGrids{}.Mosaic(mappedLevel(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 512, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 16},
		Heights:  true,
	})
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	kinds := brd.Read(0).CellKinds()
	for _, name := range []string{"stream", "levada", "sea"} {
		kinds.Define(name, cell.Kind{Pace: 1, Allows: cell.Water})
	}
	brd.Res.Laid.Surfaces = map[uint8]string{2: "stream", 5: "levada", 9: "sea"}
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
	topo.Style("stream", painter.Style{Shine: 0.9, Flow: 10.75, Ripple: 0.8, Least: 0.32})
	topo.Style("levada", painter.Style{Shine: 0.9, Flow: 0.25})
	topo.Style("sea", painter.Style{Shine: 0.9, Ripple: 3, Least: 1})
	// 0.32 m a second of 64: 327.68 65535ths
	want := map[int][4]byte{2: {80, 0, 328 & 255, 328 >> 8}}
	rows := topo.SurfaceLooks(false)
	if len(rows) != 4*4*256 {
		t.Fatalf("%d bytes of the kinds' looks under their colours, want four rows", len(rows))
	}
	for k := range 256 {
		if got := [4]byte(rows[4*(512+k) : 4*(512+k)+4]); got != want[k] {
			t.Errorf("the kind %d's running water %v, want %v", k, got, want[k])
		}
	}
	if got := [4]byte(rows[4*(256+2) : 4*(256+2)+4]); got != [4]byte{0, 230, 43, 0} {
		t.Errorf("the stream's water %v, want its shine and flow as ever", got)
	}
}

func TestAMappedGroundsKindTellsItsSteepColourAndItsShareOfThePhotograph(t *testing.T) {
	g, err := grid.DefaultGrids{}.Mosaic(mappedLevel(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 512, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 16},
		Heights:  true,
	})
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	kinds := brd.Read(0).CellKinds()
	for _, name := range []string{"bank", "lane"} {
		kinds.Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
	}
	brd.Res.Laid.Surfaces = map[uint8]string{3: "bank", 6: "lane"}
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
	bare := color.RGBA{R: 104, G: 88, B: 72, A: 255}
	topo.Style("bank", painter.Style{Steep: bare, SteepFrom: 32.25, Photographed: 0.35})
	topo.Style("lane", painter.Style{Shine: 0.2})
	rows := topo.SurfaceLooks(false)
	// 32.25° in halves of a degree, rounded, past one
	want := map[int][4]byte{3: {104, 88, 72, 66}}
	for k := range 256 {
		if got := [4]byte(rows[4*(768+k) : 4*(768+k)+4]); got != want[k] {
			t.Errorf("the kind %d's steep %v, want %v", k, got, want[k])
		}
		// 0.35 in 127ths, the top bit telling a steep colour
		told := byte(0)
		if k == 3 {
			told = 44 | 128
		}
		if got := rows[4*(256+k)+3]; got != told {
			t.Errorf("the kind %d's share of the photograph and steep %d, want %d", k, got, told)
		}
	}
}
