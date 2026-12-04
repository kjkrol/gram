package mesh

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/topography/internal/relief"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render/gputest"
)

// a level of 512 x 256 m in two tiles of 256 m, each keeping its ground at the standard scale
// and the strategic one, the overview's tile the whole of it from afar: three planes leaning
// alike, a metre apart, so a height tells which mesh it was read through
func plane(lift float32) func(x, y float32) float32 {
	return func(x, y float32) float32 { return 20 + lift + 0.1*x + 0.05*y }
}

var (
	fine   = plane(0)
	coarse = plane(1)
	afar   = plane(2)
)

const step = 0.05

// square is the ground over a box as two triangles of its corners, its heights as at says
func square(box geom.AABB, origin geom.Vec, at func(x, y float32) float32, finest,
	coarsest uint8) mapfile.GroundMesh {
	m := mapfile.GroundMesh{Square: box, Finest: finest, Coarsest: coarsest}
	m.Base = mapfile.StepOf(at(box.TopLeft.X, box.TopLeft.Y), step) - 10
	for _, c := range [4]geom.Vec{box.TopLeft, geom.NewVec(box.BottomRight.X, box.TopLeft.Y),
		geom.NewVec(box.TopLeft.X, box.BottomRight.Y), box.BottomRight} {
		w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: at(c.X, c.Y),
			Up: [3]float32{0, 0, 1}, Kind: 3}, origin, m.Base, step)
		if !ok {
			panic("a corner the mesh cannot tell")
		}
		m.Vertices = append(m.Vertices, w[:]...)
	}
	m.Indices = []uint32{0, 1, 2, 1, 3, 2}
	return m
}

func keepLevel(t *testing.T) *mapfile.File { return keepLevelOf(t, false) }

// keepLevelOf is the level, its second tile keeping one mesh at the strategic scale alone,
// drawn from L2 to L4, where lean
func keepLevelOf(t *testing.T, lean bool) *mapfile.File {
	t.Helper()
	level, err := mapfile.Load(os.DirFS(keptIn(t, lean)), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// keptIn is the folder the level is kept in
func keptIn(t *testing.T, lean bool) string {
	t.Helper()
	dir := t.TempDir()
	for col := range 2 {
		origin := geom.NewVec(float32(256*col), 0)
		box := geom.NewAABB(origin, geom.NewVec(origin.X+256, 256))
		g := &mapfile.Ground{Origin: origin, Step: step, Meshes: []mapfile.GroundMesh{
			square(box, origin, fine, 2, 3),
			square(box, origin, coarse, 4, 4),
		}}
		if lean && col == 1 {
			g.Meshes = []mapfile.GroundMesh{square(box, origin, coarse, 2, 4)}
		}
		if err := mapfile.KeepGround(dir, 0, col, 0, g); err != nil {
			t.Fatal(err)
		}
	}
	whole := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 256))
	g := &mapfile.Ground{Step: step, Meshes: []mapfile.GroundMesh{
		square(whole, geom.Vec{}, afar, 5, 5),
	}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, g); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: {3: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func near(a, b float32) bool { return f32.Abs(a-b) <= step/2+f32.Eps(a) }

// read has the meshes of u read and waits for them
func read(t *testing.T, g *Ground, u unit) {
	t.Helper()
	g.ask(u)
	for range 500 {
		if g.meshesOf(u, 1) != nil {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("the meshes of %v never read", u)
}

func TestTheGroundIsReadThroughTheFinestMeshReadThere(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	if low, high := g.Span(); !near(low, afar(0, 0)) || !near(high, afar(512, 256)) {
		t.Errorf("the span %v to %v, want the ground from afar's %v to %v", low, high,
			afar(0, 0), afar(512, 256))
	}
	places := []geom.Vec{geom.NewVec(10, 20), geom.NewVec(200, 37), geom.NewVec(300, 250),
		geom.NewVec(511, 1), geom.NewVec(128, 128)}
	check := func(what string, want func(x, y float32) float32) {
		t.Helper()
		for _, p := range places {
			if got := g.HeightAt(p); !near(got, want(p.X, p.Y)) {
				t.Errorf("%s: the ground at %v %v, want %v", what, p, got, want(p.X, p.Y))
			}
		}
	}
	check("from afar", afar)
	read(t, g, unit{0, 0, true, 0})
	read(t, g, unit{1, 0, true, 0})
	check("at the strategic scale", coarse)
	read(t, g, unit{0, 0, false, 0})
	read(t, g, unit{1, 0, false, 0})
	check("at the standard scale", fine)
	g.forget(2)
	check("its meshes let go", afar)
	if h := g.HeightAt(geom.NewVec(600, 10)); h != 0 {
		t.Errorf("off the map the ground at %v", h)
	}
}

// TestAMeshDrawnAtBothScalesIsReadWithEither reads a level whose second tile keeps its
// strategic mesh alone, drawn from L2: either scale's meshes read there tell its ground.
func TestAMeshDrawnAtBothScalesIsReadWithEither(t *testing.T) {
	for _, coarser := range []bool{false, true} {
		g, err := New(keepLevelOf(t, true))
		if err != nil {
			t.Fatal(err)
		}
		read(t, g, unit{0, 0, coarser, 0})
		read(t, g, unit{1, 0, coarser, 0})
		want := fine
		if coarser {
			want = coarse
		}
		for _, p := range []geom.Vec{geom.NewVec(10, 20), geom.NewVec(300, 250)} {
			if p.X >= 256 {
				want = coarse
			}
			if got := g.HeightAt(p); !near(got, want(p.X, p.Y)) {
				t.Errorf("the meshes of the coarser scale %v read: the ground at %v %v, want %v",
					coarser, p, got, want(p.X, p.Y))
			}
		}
	}
}

func TestALevelKeepingNoGroundIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "0"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0]}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(level); err == nil {
		t.Error("a level keeping no ground read")
	}
}

func TestTheGroundsShaderCompiles(t *testing.T) {
	gputest.Need(t)
	if err := groundShader.Compile(); err != nil {
		t.Error(err)
	}
}

func TestTheGroundFromAfarJoinedTellsEveryVertexWhereItsOwnMeshDoes(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	read(t, g, unit{0, 0, false, 0})
	read(t, g, unit{1, 0, false, 0})
	parts := append(g.meshesOf(unit{0, 0, false, 0}, 1), g.meshesOf(unit{1, 0, false, 0}, 1)...)
	j, words, indices := joinWords(parts, geom.NewVec(300, 100))
	if j == nil || len(j.ranges) != len(parts) {
		t.Fatalf("joined %v", j)
	}
	at := &part{tile: j.tile, words: words}
	for k, p := range parts {
		r := j.ranges[k]
		for n, i := range p.indices {
			x, y, h := p.at(i)
			jx, jy, jh := at.at(indices[r.first+n])
			if jx != x || jy != y || !near(jh, h) {
				t.Fatalf("the mesh %d's vertex %d at %v,%v,%v, joined at %v,%v,%v", k, i, x, y,
					h, jx, jy, jh)
			}
		}
	}
	far := &part{tile: parts[0].tile, words: parts[0].words, indices: parts[0].indices}
	far.tile[0] += 70000
	if j, _, _ := joinWords([]*part{parts[0], far}, geom.Vec{}); j != nil {
		t.Error("a vertex too far from the corner joined")
	}
}

// TestACellsLevelIsTheMapsWhateverMeshIsRead holds a cell's level over the level's own cells,
// and a step's rise, to the heights its cells keep at their middles, a metre and more off every
// mesh's ground there: the same with the ground from afar alone, the strategic meshes read, the
// finest read and all of them let go.
func TestACellsLevelIsTheMapsWhateverMeshIsRead(t *testing.T) {
	dir := keptIn(t, false)
	box := func(x0, x1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, 0), geom.NewVec(x1, 256))
	}
	ring := func(x0, x1 float32) [][]mapfile.Corner {
		return [][]mapfile.Corner{{{At: geom.NewVec(x0, 0)}, {At: geom.NewVec(x1, 0)},
			{At: geom.NewVec(x1, 256)}, {At: geom.NewVec(x0, 256)}}}
	}
	cells := [][]mapfile.Cell{
		{{ID: 0, Kind: 17, Anchor: geom.NewVec(0, 0), Middle: geom.NewVec(128, 128),
			Height: 30.5, Box: box(0, 256), Rings: ring(0, 256), Neighbours: []mapfile.Neighbour{
				{ID: 1, Portal: [2]geom.Vec{geom.NewVec(256, 256), geom.NewVec(256, 0)},
					Width: 256}}}},
		{{ID: 1, Kind: 17, Anchor: geom.NewVec(256, 0), Middle: geom.NewVec(384, 128),
			Height: 50.5, Box: box(256, 512), Rings: ring(256, 512),
			Neighbours: []mapfile.Neighbour{{ID: 0, Width: 256,
				Portal: [2]geom.Vec{geom.NewVec(256, 0), geom.NewVec(256, 256)}}}}},
	}
	for col, cs := range cells {
		if err := mapfile.KeepCells(dir, col, 0, 7, cs); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: {3: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(level)
	if err != nil {
		t.Fatal(err)
	}
	cellsOf, err := grid.DefaultGrids{}.Mosaic(level, 7)
	if err != nil {
		t.Fatal(err)
	}
	r := relief.Over(cellsOf, g, cellsOf)
	check := func(what string) {
		t.Helper()
		if a, b := r.Altitude(0), r.Altitude(1); a != 30.5 || b != 50.5 {
			t.Errorf("%s: the cells' levels %v and %v, want the map's 30.5 and 50.5", what, a, b)
		}
		if rise := r.Rise(0, 1); math.Abs(rise-20.0/256) > 1e-6 {
			t.Errorf("%s: the rise %v, want 20 m over 256", what, rise)
		}
	}
	check("the ground from afar alone")
	read(t, g, unit{0, 0, true, 0})
	read(t, g, unit{1, 0, true, 0})
	check("the strategic meshes read")
	read(t, g, unit{0, 0, false, 0})
	read(t, g, unit{1, 0, false, 0})
	if h := g.HeightAt(geom.NewVec(128, 128)); !near(h, fine(128, 128)) {
		t.Fatalf("the finest mesh not read: the ground %v at the first cell's middle", h)
	}
	check("the finest read")
	g.forget(2)
	check("its meshes let go")
}

// steppedLevel is keptIn's level told from afar in two steps, tiers 1 and 2, lying as finer
// and coarser say
func steppedLevel(t *testing.T, finer, coarser func(x, y float32) float32) *mapfile.File {
	t.Helper()
	dir := keptIn(t, false)
	whole := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 256))
	for tier, at := range map[int]func(x, y float32) float32{1: finer, 2: coarser} {
		g := &mapfile.Ground{Step: step, Meshes: []mapfile.GroundMesh{
			square(whole, geom.Vec{}, at, 5, 5)}}
		if err := mapfile.KeepGround(dir, tier, 0, 0, g); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: {1: 2, 2: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// TestASectorFromAfarIsDrawnInTheStepItsScaleAsksFor sees the level's two sectors at L5 at
// scales asking for either step, a world unit spanning under half of L4's threshold and over
// it, or past it: the coarsest step stands in and the finer is asked for till it is read, then
// drawn; each step's word of the sectors leaves it its own sector and a band into the other's;
// the ground is told through the finer step once it is read.
func TestASectorFromAfarIsDrawnInTheStepItsScaleAsksFor(t *testing.T) {
	finer, coarser := plane(3), plane(4)
	g, err := New(steppedLevel(t, finer, coarser))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.steps) != 2 || !near(g.HeightAt(geom.NewVec(100, 100)), coarser(100, 100)) {
		t.Fatalf("the steps %v, the ground at 100 100 %v; want the coarser's", g.steps,
			g.HeightAt(geom.NewVec(100, 100)))
	}
	r := NewRenderer(g, Config{})
	sector := func(i int) geom.AABB {
		return geom.NewAABB(geom.NewVec(float32(256*i), 0), geom.NewVec(float32(256*i+256), 256))
	}
	see := func(scales [2]float32) *sight {
		r.frame++
		s := &sight{cols: 2, rows: 1, side: 256, top: 0.6}
		s.fresh(2, len(g.steps))
		for i := range 2 {
			r.sector(s, i, sector(i), lod.L5, scales[i], false, false)
		}
		r.stepWords(s)
		r.neighbours(s)
		return s
	}
	// the worker may read the tile as soon as it is asked for: the first look alone is unread
	if s := see([2]float32{0.31, 0.29}); s.step[0] != 2 || s.step[1] != 2 ||
		len(s.stepParts[0]) != 0 {
		t.Errorf("unread, the sectors drawn in the steps %v", s.step)
	}
	if read, asked := g.count(); read+asked != 1 {
		t.Errorf("the finer step's tile read %d times and asked for %d, want once", read, asked)
	}
	read(t, g, unit{0, 0, false, 1})
	for _, c := range []struct {
		scales [2]float32
		steps  [2]int
	}{
		{[2]float32{0.31, 0.29}, [2]int{1, 2}},
		{[2]float32{0.8, 0.1}, [2]int{1, 2}},
		{[2]float32{0.55, 0}, [2]int{1, 2}},
		{[2]float32{0.2, 0.4}, [2]int{2, 1}},
	} {
		s := see(c.scales)
		got := [2]int{int(s.step[0]), int(s.step[1])}
		if got != c.steps || len(s.stepParts[0]) != 1 || !s.stepped[1] ||
			!s.stepped[2] || !s.afar {
			t.Errorf("at %v the sectors drawn in the steps %v, the finer's meshes %d, want %v",
				c.scales, s.step, len(s.stepParts[0]), c.steps)
		}
		for k := 1; k <= 2; k++ {
			band := s.word[8*k : 8*k+8]
			own, other := 4*(k-1), 4*(2-k)
			if c.steps[0] != 1 {
				own, other = other, own
			}
			// its own sector left to it, the other drawn otherwise with it a band into it
			if band[own] != 0 || band[own+1] != 255 || band[other] != 255 ||
				band[other+1] != 255 || band[other+2]&3 == 0 {
				t.Errorf("at %v the word of step %d %v", c.scales, k, band)
			}
		}
	}
	if got := g.HeightAt(geom.NewVec(100, 101)); !near(got, finer(100, 101)) {
		t.Errorf("the finer step read, the ground at 100 101 %v, want %v", got, finer(100, 101))
	}
}

// TestAFinerStepsTilesReadAreJoinedAsTheyChange reads the finer step's tile and has the join
// made: not before it has stood joinEvery frames, then holding the tile, its own GPU buffers let
// go, a part taken from it drawn by its range and one it does not hold of its own; the tile
// forgotten, the next making holds none.
func TestAFinerStepsTilesReadAreJoinedAsTheyChange(t *testing.T) {
	g, err := New(steppedLevel(t, plane(3), plane(4)))
	if err != nil {
		t.Fatal(err)
	}
	read(t, g, unit{0, 0, false, 1})
	parts, _ := g.meshesRead(unit{0, 0, false, 1}, 1)
	if len(parts) != 1 {
		t.Fatalf("the finer step's tile read as %d parts", len(parts))
	}
	p := parts[0]
	p.gpu()
	if g.joinSteps(joinEvery - 1); g.joins[1].joined != nil {
		t.Error("the join made before it stood joinEvery frames")
	}
	g.joinSteps(joinEvery)
	j := &g.joins[1]
	if _, in := j.ranges[p]; j.joined == nil || !in || p.vertices != nil || j.bytes == 0 {
		t.Fatalf("the join made of %d parts, the tile's in it: %v, its own buffers kept: %v",
			len(j.ranges), in, p.vertices != nil)
	}
	stray := &part{}
	in, loose := j.pieces([]*part{p, stray}, nil, nil)
	if len(in) != 1 || in[0] != j.ranges[p] || len(loose) != 1 || loose[0] != stray {
		t.Errorf("of the parts taken, %v joined and %d drawn of their own", in, len(loose))
	}
	g.forget(2 * joinEvery)
	if g.joinSteps(2*joinEvery - 1); g.joins[1].joined == nil {
		t.Error("the join made anew before it stood joinEvery frames")
	}
	if g.joinSteps(2 * joinEvery); g.joins[1].joined != nil || len(g.joins[1].ranges) != 0 {
		t.Errorf("its tile forgotten, the join holds %d parts", len(g.joins[1].ranges))
	}
}

// TestTheStepsWordsFollowACameraAsLaidAfresh moves a camera's sectors over the stepped level, 8
// by 4 sectors of 64 m, across a step's threshold, back and through a frame that sees as the one
// before, the finer step's tile read in between: each frame's words equal those laid on a sight
// of no frame before.
func TestTheStepsWordsFollowACameraAsLaidAfresh(t *testing.T) {
	g, err := New(steppedLevel(t, plane(3), plane(4)))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer(g, Config{})
	sector := func(i int) geom.AABB {
		x, y := float32(64*(i%8)), float32(64*(i/8))
		return geom.NewAABB(geom.NewVec(x, y), geom.NewVec(x+64, y+64))
	}
	type seen struct {
		c0, r0, c1, r1 int
		scale          func(col int) float32
		level          lod.Level
	}
	flat := func(v float32) func(int) float32 { return func(int) float32 { return v } }
	split := func(col int) float32 { return map[bool]float32{true: 0.4, false: 0.2}[col < 4] }
	frames := []seen{
		{0, 0, 3, 1, flat(0.4), lod.L5},
		{0, 0, 3, 1, flat(0.4), lod.L5},
		{0, 0, 3, 1, flat(0.4), lod.L5},
		{2, 1, 6, 3, split, lod.L5},
		{2, 1, 6, 3, flat(0.1), lod.L5},
		{2, 1, 6, 3, flat(0.1), lod.L5},
		{0, 0, 7, 3, split, lod.L4},
		{2, 1, 6, 3, split, lod.L5},
	}
	lay := func(s *sight, f seen) {
		s.fresh(32, len(g.steps))
		s.cols, s.rows, s.side, s.top = 8, 4, 64, 0.6
		for row := f.r0; row <= f.r1; row++ {
			for col := f.c0; col <= f.c1; col++ {
				level := lod.L5
				if col == f.c0 && row == f.r0 {
					level = f.level
				}
				r.sector(s, row*8+col, sector(row*8+col), level, f.scale(col), false, false)
			}
		}
		r.stepWords(s)
		r.neighbours(s)
	}
	// the finer step's tile is held back till the test reads it: asked for by the frames before,
	// a worker would read it between two of them as it pleased
	held := unit{0, 0, false, 1}
	g.mu.Lock()
	g.asked[held] = true
	g.mu.Unlock()
	moving := &sight{cols: 8, rows: 4, side: 64}
	for n, f := range frames {
		if n == 2 {
			g.mu.Lock()
			delete(g.asked, held)
			g.mu.Unlock()
			read(t, g, held)
		}
		r.frame++
		lay(moving, f)
		afresh := &sight{cols: 8, rows: 4, side: 64}
		lay(afresh, f)
		if !slices.Equal(moving.word, afresh.word) {
			t.Errorf("frame %d: the words laid as the camera moved differ from those laid afresh",
				n)
		}
		if n == 1 && moving.relaid {
			t.Error("a frame seeing as the one before laid the steps' words anew")
		}
	}
}

// the level's two tiles as a world's two sectors, each at the level the world sees it at
type sectors [2]lod.Level

func (sectors) Len() int  { return 2 }
func (sectors) Cols() int { return 2 }

func (sectors) Box(i int) geom.AABB {
	return geom.NewAABB(geom.NewVec(float32(256*i), 0), geom.NewVec(float32(256*i+256), 256))
}

func (sectors) Of(x, _ float32) int                      { return min(max(int(x/256), 0), 1) }
func (s sectors) Level(_ camera.Camera, i int) lod.Level { return s[i] }
func (sectors) Ladder() lod.Ladder                       { return lod.Ladder{} }

// TestASectorAtL5ByTheShiftAloneIsToldSoByTheViewsCopy draws the copy of a View the frame
// budget shifts a level coarser, both tiles' strategic meshes read: the sector the world sees at
// L4 in its own, the one it sees at L5 from afar.
func TestASectorAtL5ByTheShiftAloneIsToldSoByTheViewsCopy(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	read(t, g, unit{0, 0, true, 0})
	read(t, g, unit{1, 0, true, 0})
	space, err := aabbworld.NewSpace(aabbworld.Config{Width: 512, Height: 256, BucketSize: 64})
	if err != nil {
		t.Fatal(err)
	}
	space.Rebuild(nil)
	cam := cameratest.NewFromSpace(512, 256, 0)
	cam.(camera.Shifted).SetLevelShift(1)
	views := []*view.View{view.NewSeen(cam, sectors{lod.L4, lod.L5})}
	view.NewSystem(space, &views, 512, 256).Update(nil, 0)
	var drawn view.View
	views[0].CopyInto(&drawn)
	r := NewRenderer(g, Config{})
	r.frame++
	s := &sight{cols: 2, rows: 1, side: 256}
	s.fresh(2, len(g.steps))
	s.strategic, s.coarse = g.strategic()
	r.see(s, &drawn, false)
	if s.counts[lod.L5] != 2 || len(s.parts) != 1 || s.word[0] != 255 || s.word[4] != 0 ||
		!s.afar {
		t.Errorf("at L5 %d sectors, drawn of their own %v in %d meshes, from afar %v; want two, "+
			"the first alone in its mesh", s.counts[lod.L5], s.word, len(s.parts), s.afar)
	}
}

// TestASectorShiftedToL5IsDrawnInItsStrategicMeshOnceRead sees a sector at L5 by the frame
// budget's shift before and after the first one's tile's strategic mesh is read: the ground
// from afar till then, nothing asked for, its own strategic mesh after, the second's never
// asked for; seen at L5 by the world itself, the ground from afar.
func TestASectorShiftedToL5IsDrawnInItsStrategicMeshOnceRead(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer(g, Config{})
	sector := func(i int) geom.AABB {
		return geom.NewAABB(geom.NewVec(float32(256*i), 0), geom.NewVec(float32(256*i+256), 256))
	}
	see := func(near bool) *sight {
		r.frame++
		s := &sight{cols: 2, rows: 1, side: 256}
		s.fresh(2, len(g.steps))
		s.strategic, s.coarse = g.strategic()
		for i := range 2 {
			r.sector(s, i, sector(i), lod.L5, 0, near, false)
		}
		return s
	}
	s := see(true)
	if !s.afar || len(s.parts) != 0 || s.word[0] != 0 || s.word[4] != 0 {
		t.Errorf("unread, the sectors at L5 drawn of their own %v, %d meshes, from afar %v",
			s.word, len(s.parts), s.afar)
	}
	if read, asked := g.count(); read != 0 || asked != 0 {
		t.Errorf("unread, a sector at L5 has %d units read and %d asked for, want none", read,
			asked)
	}
	read(t, g, unit{0, 0, true, 0})
	s = see(true)
	if len(s.parts) != 1 || s.word[0] != 255 || s.word[4] != 0 || !s.afar {
		t.Fatalf("its strategic mesh read, the sectors drawn of their own %v, %d meshes, "+
			"from afar %v; want the first alone in its mesh", s.word, len(s.parts), s.afar)
	}
	if !near(s.parts[0].low, coarse(0, 0)) {
		t.Errorf("the first sector drawn in the mesh standing at %v, want the strategic %v",
			s.parts[0].low, coarse(0, 0))
	}
	if _, asked := g.count(); asked != 0 {
		t.Errorf("a sector at L5 asked for %d units, want none", asked)
	}
	if !r.strategic(s, sector(0)) || r.strategic(s, sector(1)) {
		t.Error("the tiles of strategic meshes read are told otherwise than the first alone")
	}
	if s = see(false); len(s.parts) != 0 || s.word[0] != 0 {
		t.Errorf("seen at L5 by the world, the sectors drawn of their own %v, %d meshes",
			s.word, len(s.parts))
	}
}

// the coast runs down the level's middle, the land west of it; the ground from afar leans on
// over the sea
func TestTheGroundPastACoastlineIsTheSeasWhereOnlyTheGroundFromAfarTellsIt(t *testing.T) {
	dir := keptIn(t, false)
	coast := `{"type":"FeatureCollection","features":[{"type":"Feature","properties":` +
		`{"natural":"coastline"},"geometry":{"type":"Polygon","coordinates":` +
		`[[[-10,-10],[256,-10],[256,266],[-10,266],[-10,-10]]]}}]}`
	if err := os.WriteFile(filepath.Join(dir, "3", "0_0", "features.geojson"), []byte(coast),
		0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(level)
	if err != nil {
		t.Fatal(err)
	}
	land, sea := geom.NewVec(100, 100), geom.NewVec(400, 100)
	if h := g.HeightAt(land); !near(h, afar(land.X, land.Y)) {
		t.Fatalf("the land from afar %.2f m high, want %.2f", h, afar(land.X, land.Y))
	}
	if h := g.HeightAt(sea); h != 0 {
		t.Fatalf("the ground past the coastline %.2f m high from afar, want the sea's 0", h)
	}
	read(t, g, unit{1, 0, false, 0})
	if h := g.HeightAt(sea); !near(h, fine(sea.X, sea.Y)) {
		t.Fatalf("a mesh read tells %.2f m there, want its own %.2f", h, fine(sea.X, sea.Y))
	}
}

// TestATileToldAnewIsReadInPlaceOfTheLevelsOwn tells the first tile anew, its finest mesh five
// metres higher, and then the ground from afar's: the meshes read there are the told tile's at
// once, a height read through them, those they stand in for let go as a frame begins, a mesh
// asked for after read from it; the ground from afar's told from the next frame on; told none,
// each reads the level's own again to the word.
func TestATileToldAnewIsReadInPlaceOfTheLevelsOwn(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	fineAt := unit{0, 0, false, 0}
	read(t, g, fineAt)
	read(t, g, unit{1, 0, false, 0})
	kept := slices.Clone(g.meshesOf(fineAt, 1)[0].words)
	raised, lowered := plane(5), plane(-3)
	box := geom.NewAABB(geom.Vec{}, geom.NewVec(256, 256))
	told := &mapfile.Ground{Step: step, Meshes: []mapfile.GroundMesh{
		square(box, geom.Vec{}, raised, 2, 3),
		square(box, geom.Vec{}, lowered, 4, 4),
	}}
	check := func(what string, p geom.Vec, want func(x, y float32) float32) {
		t.Helper()
		if got := g.HeightAt(p); !near(got, want(p.X, p.Y)) {
			t.Errorf("%s: the ground at %v %v, want %v", what, p, got, want(p.X, p.Y))
		}
	}
	if err := g.Patch(0, 0, 0, told); err != nil {
		t.Fatal(err)
	}
	check("the first tile told anew", geom.NewVec(100, 50), raised)
	check("the first tile told anew", geom.NewVec(300, 50), fine)
	if len(g.retired) != 1 {
		t.Errorf("%d meshes waiting to be let go, want the one read there", len(g.retired))
	}
	g.retire()
	if len(g.retired) != 0 {
		t.Errorf("%d meshes waiting to be let go after a frame began", len(g.retired))
	}
	read(t, g, unit{0, 0, true, 0})
	if ws := g.meshesOf(unit{0, 0, true, 0}, 1)[0].words; !slices.Equal(ws,
		told.Meshes[1].Vertices) {
		t.Error("the strategic mesh asked for after is not the told tile's")
	}
	if err := g.Patch(0, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	check("the first tile's own again", geom.NewVec(100, 50), fine)
	if ws := g.meshesOf(fineAt, 1)[0].words; !slices.Equal(ws, kept) {
		t.Error("the level's own mesh read again differs from the one first read")
	}
	g.forget(10)
	check("from afar", geom.NewVec(100, 50), afar)
	whole := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 256))
	farTold := &mapfile.Ground{Step: step, Meshes: []mapfile.GroundMesh{
		square(whole, geom.Vec{}, raised, 5, 5),
	}}
	if err := g.Patch(3, 0, 0, farTold); err != nil {
		t.Fatal(err)
	}
	check("from afar before a frame", geom.NewVec(100, 50), afar)
	g.retire()
	check("from afar told anew", geom.NewVec(400, 200), raised)
	if g.afar == nil || len(g.afar.ranges) != 1 {
		t.Errorf("the ground from afar joined anew %v, want its one mesh", g.afar)
	}
	if err := g.Patch(3, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	g.retire()
	check("from afar its own again", geom.NewVec(400, 200), afar)
}

// TestATileProjectedIsDrawnWhileItsHeightsStayTheTilesRead projects a tile over the level's own
// first tile: its mesh is drawn there, read for a unit asked after too, while a height read
// there is the level's own; taken back, the level's own is drawn again and the projected mesh
// waits to be let go as the next frame begins.
func TestATileProjectedIsDrawnWhileItsHeightsStayTheTilesRead(t *testing.T) {
	g, err := New(keepLevel(t))
	if err != nil {
		t.Fatal(err)
	}
	fineAt := unit{0, 0, false, 0}
	read(t, g, fineAt)
	kept := slices.Clone(g.meshesOf(fineAt, 1)[0].words)
	raised := plane(5)
	box := geom.NewAABB(geom.Vec{}, geom.NewVec(256, 256))
	shown := &mapfile.Ground{Step: step, Meshes: []mapfile.GroundMesh{
		square(box, geom.Vec{}, raised, 2, 3),
		square(box, geom.Vec{}, raised, 4, 4),
	}}
	p := geom.NewVec(100, 50)
	g.Project(0, 0, shown)
	if ws := g.meshesOf(fineAt, 1)[0].words; !slices.Equal(ws, shown.Meshes[0].Vertices) {
		t.Error("the tile projected is not drawn in place of the level's own")
	}
	if got := g.HeightAt(p); !near(got, fine(p.X, p.Y)) {
		t.Errorf("the ground under a projection at %v %v, want the level's own %v", p, got,
			fine(p.X, p.Y))
	}
	read(t, g, unit{0, 0, true, 0})
	if ws := g.meshesOf(unit{0, 0, true, 0}, 1)[0].words; !slices.Equal(ws,
		shown.Meshes[1].Vertices) {
		t.Error("the strategic mesh asked for under a projection is not the projected tile's")
	}
	g.Project(0, 0, nil)
	if ws := g.meshesOf(fineAt, 1)[0].words; !slices.Equal(ws, kept) {
		t.Error("the level's own mesh is not drawn once the projection is taken back")
	}
	if len(g.retired) != 2 {
		t.Errorf("%d meshes projected waiting to be let go, want both drawn", len(g.retired))
	}
}
