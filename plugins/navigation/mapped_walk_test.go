package navigation

import (
	"fmt"
	"io/fs"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	ownerpkg "github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// funchal is the grid of the stretch of Funchal in roads/site's testdata (© OpenStreetMap
// contributors, under the ODbL), baked
func funchal(t testing.TB) grid.Mapped {
	t.Helper()
	return readGrid(t, bakedFunchal(t))
}

func bakedFunchal(t testing.TB) fs.FS {
	t.Helper()
	return baked(t, sourceOf(t, "../roads/site/testdata/funchal"))
}

// sourceOf are the files of a level in one piece, kept in dir
func sourceOf(t testing.TB, dir string) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		files[f] = &fstest.MapFile{Data: raw}
	}
	return files
}

// the levels baked, by what they were baked of: one that several tests read is baked once
var bakedLevels = map[string]fs.FS{}

// baked is a level funchalSide a side cut into tiles of 256 m, its board kept and baked
func baked(t testing.TB, level fstest.MapFS) fs.FS {
	t.Helper()
	var of strings.Builder
	for _, f := range slices.Sorted(maps.Keys(level)) {
		of.Write(level[f].Data)
	}
	if files, ok := bakedLevels[of.String()]; ok {
		return files
	}
	dir := t.TempDir()
	if err := mosaic.Cut(level, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	brd := m.Lay(funchalSide, funchalSide)
	if brd == nil {
		brd = &site.Board{}
	}
	if err := mapfile.CutBoard(dir, "level.yaml", brd.Kept()); err != nil {
		t.Fatal(err)
	}
	laid, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	err = mosaic.Bake(laid, m.Roads, funchalSide, funchalSide, dir, "level.yaml", mosaic.Baking{})
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	err = fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(dir, path))
		files[path] = &fstest.MapFile{Data: raw}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	bakedLevels[of.String()] = files
	return files
}

// readGrid is the grid of a level baked, read anew: none of its walks worked out yet
func readGrid(t testing.TB, baked fs.FS) grid.Mapped {
	t.Helper()
	level, err := mapfile.Load(baked, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

const funchalSide = 592

// the kinds of a map's cells a walker goes on, by the map's numbers: the island's, all of the
// land but the sea
var mappedKinds = []struct {
	name string
	pace float64
}{
	{"lane", 1}, {"pavement", 1}, {"verge", 0.6}, {"middle", 1}, {"sector", 1}, {"island", 0.6},
	{"bank", 0.5}, {"separator", 0.6}, {"islet", 0.6}, {"square", 1}, {"pedestrian", 1},
	{"footway", 1}, {"green", 0.6}, {"track", 0.8}, {"crossing", 1}, {"steps", 0.5},
	{"car park", 1}, {"building", 1}, {"ground", 0.4}, {"sea", 1},
}

// layMapped defines mappedKinds over brd and lays its map's cells as them
func layMapped(t testing.TB, brd *board.Plugin) { layMappedWith(t, brd, "") }

// layMappedWith is layMapped of a level with more lines, and that level
func layMappedWith(t testing.TB, brd *board.Plugin, more string) *board.Level {
	t.Helper()
	level := "geography:\n  board: {"
	for k, mk := range mappedKinds {
		allows := cell.Land
		if mk.name == "sea" {
			allows = cell.Water
		}
		brd.Read(0).CellKinds().Define(mk.name, cell.Kind{Pace: mk.pace, Allows: allows})
		level += fmt.Sprintf("%d: %s, ", k, mk.name)
	}
	laid, err := brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level + "}\n" + more)}},
		"board.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return laid
}

// the island's walker, 0.6 m wide, steered as a walker of the island at the speed it walks
// there: half its body a tick, as motion lets it, of the 75 m/s it is told; and at a body's own
// pace, 5 m/s
var (
	walkerSide = float32(0.6)
	islandWalk = steering.Steering{MaxSpeed: 18, Accel: 36, Brake: 72, V0: 9, TurnRate: 0.15}
	bodysWalk  = steering.Steering{MaxSpeed: 5, Accel: 10, Brake: 20, V0: 2.5, TurnRate: 0.15}
)

// mappedWorld is a world of a board over g, walkers under BodySpacing on it, cells holding any
// number: each walker its own player's, selected
type mappedWorld struct {
	grid  grid.Mapped
	ecs   *goke.ECS
	nav   *Plugin
	brd   *board.Plugin
	q     *goke.Query
	base  goke.Comp[world.Base]
	at    goke.Comp[unit.At]
	order goke.OptComp[MoveOrder]
	ids   []uid.UID64
}

func newMappedWorld(t *testing.T, g grid.Mapped, starts []geom.Vec) *mappedWorld {
	t.Helper()
	return newMappedWorldOf(t, g, starts,
		func(i int) command.Issuer { return command.Issuer(1 + i) })
}

// newMappedWorldOf is newMappedWorld with each walker the one's whom owner names
func newMappedWorldOf(t testing.TB, g grid.Mapped, starts []geom.Vec,
	owner func(i int) command.Issuer) *mappedWorld {
	t.Helper()
	return newMappedWorldAt(t, g, starts, owner, islandWalk)
}

// newMappedWorldAt is newMappedWorldOf with its walkers steered as walk says
func newMappedWorldAt(t testing.TB, g grid.Mapped, starts []geom.Vec,
	owner func(i int) command.Issuer, walk steering.Steering) *mappedWorld {
	t.Helper()
	return newMappedWorldAs(t, g, starts, owner, walk, Hierarchy{})
}

// newMappedWorldWith is newMappedWorldOf whose navigation keeps the hierarchy h
func newMappedWorldWith(t testing.TB, g grid.Mapped, starts []geom.Vec,
	owner func(i int) command.Issuer, h Hierarchy) *mappedWorld {
	t.Helper()
	return newMappedWorldAs(t, g, starts, owner, islandWalk, h)
}

// newMappedWorldAs is newMappedWorldOf with its walkers steered as walk says and its navigation
// keeping the hierarchy h
func newMappedWorldAs(t testing.TB, g grid.Mapped, starts []geom.Vec,
	owner func(i int) command.Issuer, walk steering.Steering, h Hierarchy) *mappedWorld {
	t.Helper()
	return newMappedWorldMade(t, g, starts, owner, walk, h, nil)
}

// stander is what stands on a mapped world's board beside its walkers: the plugin of it, the
// lines of the level that tell it, what defines its kinds and what stands it of the level laid
type stander struct {
	plugin interface {
		Install(plugin.Installer) error
		RunPlan(goke.RunCtx, time.Duration)
	}
	lines  string
	define func()
	stand  func(*board.Level) error
}

// newMappedWorldMade is newMappedWorldAs with what stood makes of its world standing on it
func newMappedWorldMade(t testing.TB, g grid.Mapped, starts []geom.Vec,
	owner func(i int) command.Issuer, walk steering.Steering, h Hierarchy,
	stood func(w *world.Plugin, c *collision.Plugin, brd *board.Plugin) []stander) *mappedWorld {
	t.Helper()
	mw := &mappedWorld{grid: g}
	width, height := g.(interface{ Size() (float32, float32) }).Size()
	cfg := world.Config{
		Space:    world.SpaceCfg{Width: uint32(width), Height: uint32(height)},
		Entities: world.EntitiesCfg{MaxCount: len(starts), MinSize: 0, MaxSize: 1},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
	}
	if stood != nil {
		cfg.Entities.MaxCount, cfg.Entities.MaxSize = len(starts)+64, 32
		// what stands seen near, at the close scale, where a house's insides are laid
		cfg.Sectors = world.SectorsCfg{Buckets: 1}
		cfg.LOD = lod.Ladder{Scales: [lod.Levels - 1]float32{12, 6, 2, 1}}
	}
	w := world.NewPlugin(cfg)
	if stood != nil {
		cam := cameratest.Showing(cameratest.NewFromSpace(cfg.Space.Width, cfg.Space.Height, 0))
		cam.SetViewport(100, 100)
		cam.ZoomIn(16, 0, 0)
		w.Write().Observe(&observed{cams: []camera.Camera{cam}})
	}
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m)
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
		WithMotion(m, cell.DefaultHiking).WithCollision(c)
	var stands []stander
	if stood != nil {
		stands = stood(w, c, brd)
	}
	sel := selection.NewPlugin(w)
	drv := driving.NewPlugin(w, m, sel).WithGround(brd)
	mw.brd = brd
	mw.nav = NewPlugin(brd, w, m, sel, drv).WithCollision(c).WithSpacing(BodySpacing).
		WithHierarchy(h)
	if err := w.Carry(mw.nav); err != nil {
		t.Fatal(err)
	}
	lines := ""
	for _, s := range stands {
		lines += s.lines
		if s.define != nil {
			s.define()
		}
	}
	level := layMappedWith(t, brd, lines)
	for _, s := range stands {
		if s.stand == nil {
			continue
		}
		if err := s.stand(level); err != nil {
			t.Fatal(err)
		}
	}
	if err := brd.Populate(); err != nil {
		t.Fatal(err)
	}
	ctx := &stubInstallCtx{ecs: goke.New()}
	installs := []func() error{
		func() error { return w.Install(ctx) }, func() error { return m.Install(ctx) },
		func() error { return c.Install(ctx) }, func() error { return brd.Install(ctx) },
	}
	for _, s := range stands {
		installs = append(installs, func() error { return s.plugin.Install(ctx) })
	}
	installs = append(installs,
		func() error { return mw.nav.Install(ctx) }, func() error { return drv.Install(ctx) })
	for _, install := range installs {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}

	kinds := make([]kind.ID, len(starts))
	for i, at := range starts {
		s := kind.Spec{
			comp.Load(func(at geom.Vec) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(at.X-walkerSide/2,
					at.Y-walkerSide/2), walkerSide, walkerSide)}
			}),
			comp.Const(world.Velocity{}),
			comp.Const(walk),
			comp.Load(func(at geom.Vec) unit.At { c, _ := g.CellAt(at); return unit.At{Cell: c} }),
			comp.Const(collision.Collider{}),
			comp.Const(world.Layers(cell.Land)),
			comp.Const(collision.Physics{}),
			comp.Const(unit.Mover{Domain: cell.Land}),
			comp.Const(steering.Pace{Share: 1}),
			comp.Tagged(sel.Tags().Selectable, sel.Tags().Selected),
			comp.Tagged(ownerpkg.Of(owner(i))),
		}
		kind.Define[geom.Vec](w.Kinds(), fmt.Sprintf("walker%d", i), s)
		k := kind.Named[geom.Vec](w.Kinds(), fmt.Sprintf("walker%d", i))
		kinds[i] = k.ID()
		w.Write().Seed(k.Entry(at))
	}
	// the roles' rules to the hosts, as the engine has them once a Stage's Init returns
	if err := ctx.Deliver(w.Kinds().Played()...); err != nil {
		t.Fatal(err)
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	systems = append(systems, asKinds(mw.nav), goke.SystemFn{OnInit: func(si *goke.SysInit) {
		mw.q = si.NewQueryBuilder(&mw.base, &mw.at).Optional(&mw.order).Build()
	}})
	ctx.ecs.Setup(systems...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		m.RunPlan(rc, d)
		c.RunPlan(rc, d)
		brd.RunPlan(rc, d)
		for _, s := range stands {
			s.plugin.RunPlan(rc, d)
		}
		mw.nav.RunPlan(rc, d)
		drv.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	mw.ecs = ctx.ecs
	mw.ids = make([]uid.UID64, len(starts))
	for mw.q.All(); mw.q.Next(); {
		cur := mw.q.Cursor()
		bases := mw.base.Slice(cur)
		for i, id := range cur.IDs {
			for k, kd := range kinds {
				if bases[i].TypeID == kd {
					mw.ids[k] = id
				}
			}
		}
	}
	return mw
}

// wayWalked is what a walker did on its way: where it stands, its route's cells, how far it
// strayed off them, how far it walked and how long its route is, priced step by step
type wayWalked struct {
	at            geom.Vec
	cell          cell.ID
	order         bool
	cells         map[cell.ID]bool
	stray         float64
	walked, route float64
	refused       int
	visited       []cell.ID
	last          MoveOrder
	strayAt       geom.Vec // where it strayed farthest
	strayIn       cell.ID  // the cell it stood in there
	strayOff      cell.ID  // the cell its step left
	// back is the most it walked back along a cell's line within one stay in the cell and
	// that cell, in the stay's cell and the least, greatest and first of where along the line
	// it stood
	back                   float64
	backIn, in             cell.ID
	least, most, enteredAt float64
}

// run ticks the world till no walker has an order or limit passes, telling each walker's way
func (mw *mappedWorld) run(limit time.Duration, ways []wayWalked) bool {
	byID := map[uid.UID64]int{}
	for k, id := range mw.ids {
		byID[id] = k
		ways[k].cells = map[cell.ID]bool{}
	}
	for tick := 0; time.Duration(tick)*time.Second/60 < limit; tick++ {
		mw.ecs.Tick(time.Second / 60)
		busy := false
		for mw.q.All(); mw.q.Next(); {
			cur := mw.q.Cursor()
			bases, ats, orders := mw.base.Slice(cur), mw.at.Slice(cur), mw.order.Slice(cur)
			for i, id := range cur.IDs {
				w := &ways[byID[id]]
				p := bases[i].Pos.Center()
				if tick > 0 {
					w.walked += dist(w.at, p)
				}
				w.at, w.order = p, orders != nil
				c, ok := mw.grid.CellAt(p)
				if !ok || !mw.admits(c) {
					w.refused++
				}
				if line := mw.grid.Way(c, nil); orders != nil && len(line) >= 2 {
					along := arcOf(line, p)
					if c != w.in {
						w.in, w.least, w.most, w.enteredAt = c, along, along, along
					}
					w.least, w.most = min(w.least, along), max(w.most, along)
					if b := w.most - w.least - math.Abs(along-w.enteredAt); b > w.back {
						w.back, w.backIn = b, c
					}
				} else {
					w.in = c
				}
				if n := len(w.visited); n == 0 || w.visited[n-1] != ats[i].Cell {
					if n > 0 {
						w.route += mw.grid.NeighborCost(w.visited[n-1], ats[i].Cell)
					}
					w.visited = append(w.visited, ats[i].Cell)
				}
				w.cell = ats[i].Cell
				if orders == nil {
					continue
				}
				busy = true
				o := &orders[i]
				w.last = *o
				clear(w.cells)
				w.cells[o.Target] = true
				if o.Leg.Active {
					w.cells[o.Leg.From], w.cells[o.Leg.To] = true, true
				}
				for k := max(int(o.Path.Index)-1, 0); k < int(o.Path.Length); k++ {
					w.cells[o.Path.Steps[k]] = true
				}
				if o.Path.Index == 0 && o.Path.Length > 0 {
					w.cells[o.Path.From] = true
				}
				if off := mw.offCells(p, w.cells); off > w.stray {
					w.stray, w.strayAt, w.strayOff = off, p, ats[i].Cell
					w.strayIn, _ = mw.grid.CellAt(p)
					if o.Leg.Active {
						w.strayOff = o.Leg.From
					}
				}
			}
		}
		// the orders a MoveTo gives come a tick or two after it
		if !busy && tick > 10 {
			return true
		}
	}
	return false
}

func (mw *mappedWorld) admits(c cell.ID) bool {
	kind, _ := mw.grid.KindOf(c)
	return mappedKinds[kind].name != "sea"
}

// offCells is how far p lies off the nearest of cells, none where one holds it
func (mw *mappedWorld) offCells(p geom.Vec, cells map[cell.ID]bool) float64 {
	if c, ok := mw.grid.CellAt(p); ok && cells[c] {
		return 0
	}
	near := math.Inf(1)
	for c := range cells {
		mw.grid.Rings(c, func(r []geom.Vec) {
			for k := range r {
				near = min(near, offPiece(p, r[k], r[(k+1)%len(r)]))
			}
		})
	}
	return near
}

// spread is the least, the median and the greatest of xs, which it sorts
func spread(xs []float64) string {
	if len(xs) == 0 {
		return "none"
	}
	sort.Float64s(xs)
	return fmt.Sprintf("%.2f / %.2f / %.2f", xs[0], xs[len(xs)/2], xs[len(xs)-1])
}

// arcOf is how far along line from its start the place of it nearest p lies
func arcOf(line []geom.Vec, p geom.Vec) float64 {
	best, far, along := 0.0, math.Inf(1), 0.0
	for k := 1; k < len(line); k++ {
		a, b := line[k-1], line[k]
		ab, ap := b.Sub(a), p.Sub(a)
		l := math.Hypot(float64(ab.X), float64(ab.Y))
		t := 0.0
		if l > 0 {
			t = math.Max(0, math.Min(1, float64(ap.X*ab.X+ap.Y*ab.Y)/(l*l)))
		}
		if d := math.Hypot(float64(ap.X)-float64(ab.X)*t, float64(ap.Y)-float64(ab.Y)*t); d < far {
			best, far = along+t*l, d
		}
		along += l
	}
	return best
}

func offPiece(p, a, b geom.Vec) float64 {
	ab, ap := b.Sub(a), p.Sub(a)
	l := float64(ab.X*ab.X + ab.Y*ab.Y)
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, float64(ap.X*ab.X+ap.Y*ab.Y)/l))
	}
	return math.Hypot(float64(ap.X)-float64(ab.X)*t, float64(ap.Y)-float64(ab.Y)*t)
}

func dist(a, b geom.Vec) float64 {
	return math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
}

// a place within c, drawn from its box till one lies in it
func placeIn(g grid.Mapped, c cell.ID, r *rand.Rand) geom.Vec {
	box := g.CellBoxes(c, nil)[0]
	for range 1000 {
		p := geom.NewVec(box.TopLeft.X+r.Float32()*(box.BottomRight.X-box.TopLeft.X),
			box.TopLeft.Y+r.Float32()*(box.BottomRight.Y-box.TopLeft.Y))
		if in, ok := g.CellAt(p); ok && in == c {
			return p
		}
	}
	return g.CellCenter(c)
}

// alongWay is the place a share of its length along c's line
func alongWay(g grid.Mapped, c cell.ID, share float64) geom.Vec {
	way := g.Way(c, nil)
	total := 0.0
	for k := 1; k < len(way); k++ {
		total += dist(way[k-1], way[k])
	}
	s := share * total
	for k := 1; k < len(way); k++ {
		l := dist(way[k-1], way[k])
		if s <= l {
			t := float32(s / l)
			a, b := way[k-1], way[k]
			return geom.NewVec(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t)
		}
		s -= l
	}
	return way[len(way)-1]
}

func lengthOfWay(g grid.Mapped, c cell.ID) float64 {
	way := g.Way(c, nil)
	total := 0.0
	for k := 1; k < len(way); k++ {
		total += dist(way[k-1], way[k])
	}
	return total
}

// TestMapped_WalkersGoAlongTheStripsOfTheirRoutesAndStopWhereTold sends island walkers over the
// stretch of Funchal through the plugins' real path: fifty between places drawn at random, two
// to places a quarter and three quarters along strips over 100 m, one round the bend of a strip
// folded back. Each arrives, stands on no cell it may not, keeps near its route's cells, walks
// no more than twice its route's length and stops within a metre of a place told on a strip.

// a walk a walker is sent on: from where it stands to a place in a cell, told on a strip where
// it is to be reached within a metre
type sent struct {
	from, to geom.Vec
	cell     cell.ID
	told     bool
}

// funchalWalks are fifty walks between places drawn at random among the land's cells, two to
// places a quarter and three quarters along strips over 100 m and one round the bend of a strip
// folded back, which is folded
func funchalWalks(t *testing.T, g grid.Mapped) (walks []sent, folded cell.ID) {
	t.Helper()
	r := rand.New(rand.NewPCG(6, 2))
	var land, long []cell.ID
	folds := false
	g.EachCell(func(c cell.ID) {
		kind, _ := g.KindOf(c)
		if mappedKinds[kind].name == "sea" {
			return
		}
		land = append(land, c)
		way := g.Way(c, nil)
		if len(way) < 2 {
			return
		}
		l := lengthOfWay(g, c)
		if l > 100 && mappedKinds[kind].name != "verge" {
			long = append(long, c)
		}
		if !folds && l > 100 && dist(way[0], way[len(way)-1]) < 0.2*l {
			folded, folds = c, true
		}
	})
	if len(long) < 2 || !folds {
		t.Fatalf("the stretch has %d strips over 100 m, folded %v: the test tells nothing",
			len(long), folds)
	}
	for range 50 {
		from, to := land[r.IntN(len(land))], land[r.IntN(len(land))]
		walks = append(walks, sent{from: g.CellCenter(from), to: placeIn(g, to, r), cell: to})
	}
	for k, share := range []float64{0.25, 0.75} {
		c := long[k*len(long)/2]
		walks = append(walks, sent{from: g.CellCenter(land[r.IntN(len(land))]),
			to: alongWay(g, c, share), cell: c, told: true})
	}
	walks = append(walks, sent{from: alongWay(g, folded, 0.02), to: alongWay(g, folded, 0.98),
		cell: folded})
	return walks, folded
}

func TestMapped_WalkersGoAlongTheStripsOfTheirRoutesAndStopWhereTold(t *testing.T) {
	walkStrips(t, islandWalk)
}

func TestMapped_WalkersAtABodysPaceGoAlongTheStripsOfTheirRoutesAndStopWhereTold(t *testing.T) {
	walkStrips(t, bodysWalk)
}

// walkStrips sends Funchal's walkers on their ways steered as walk says and checks them
func walkStrips(t *testing.T, walk steering.Steering) {
	g := funchal(t)
	walks, folded := funchalWalks(t, g)
	starts := make([]geom.Vec, len(walks))
	for k, s := range walks {
		starts[k] = s.from
	}
	mw := newMappedWorldAt(t, g, starts, func(i int) command.Issuer {
		return command.Issuer(1 + i)
	}, walk)
	for k, s := range walks {
		mw.nav.moves.Add(command.Issuer(1+k), MoveTo{Cell: s.cell, At: s.to})
	}
	ways := make([]wayWalked, len(walks))
	limit := time.Duration(float32(3*time.Minute) * islandWalk.MaxSpeed / walk.MaxSpeed)
	if !mw.run(limit, ways) {
		for k, w := range ways {
			if w.order {
				t.Errorf("walker %d from %v to %v stands at %v in %d, its order not done: "+
					"path %d of %d, ask %d, waited %v, retry %v, stalled %v, leg %v", k,
					walks[k].from, walks[k].to, w.at, w.cell, w.last.Path.Index,
					w.last.Path.Length, w.last.Ask, w.last.Waited, w.last.Retry, w.last.Stalled,
					w.last.Leg)
			}
		}
	}
	var strays []float64
	longest, told := 0.0, []float64{}
	var priced, straight, backs []float64
	for k, w := range ways {
		strays = append(strays, w.stray)
		backs = append(backs, w.back)
		short := dist(w.at, walks[k].to)
		if w.route > 0 {
			longest = max(longest, w.walked/w.route)
			priced = append(priced, w.walked/w.route)
		}
		if d := dist(walks[k].from, walks[k].to); d > 1 {
			straight = append(straight, w.walked/d)
		}
		if walks[k].told {
			told = append(told, short)
		}
		if w.refused > 0 || w.cell != walks[k].cell && !w.order {
			t.Errorf("walker %d stood %d ticks where it may not, ends in %d, not %d, %.1f m off "+
				"the place, its order's target %d at %v (ask %d, stalls %d, fails %d, waited %v, "+
				"bumped %v, path %d of %d)", k, w.refused, w.cell, walks[k].cell, short,
				w.last.Target, w.last.Spot, w.last.Ask, w.last.Stalls, w.last.Fails, w.last.Waited,
				w.last.Bumped, w.last.Path.Index, w.last.Path.Length)
		}
		if walks[k].told && short > 1 {
			t.Errorf("walker %d told to %v along a strip stops %.2f m off it", k, walks[k].to,
				short)
		}
		if w.route > 0 && w.walked > 2*w.route+2 {
			t.Errorf("walker %d walked %.0f m along a route of %.0f m", k, w.walked, w.route)
		}
	}
	fold := ways[len(ways)-1]
	if fold.walked < 0.8*lengthOfWay(g, folded) || fold.stray > 1 {
		t.Errorf("the walker round the strip folded back walked %.0f m of its %.0f, %.2f m off "+
			"it", fold.walked, lengthOfWay(g, folded), fold.stray)
	}
	worst := make([]int, len(ways))
	for k := range worst {
		worst[k] = k
	}
	sort.Slice(worst, func(a, b int) bool { return ways[worst[a]].stray > ways[worst[b]].stray })
	for _, k := range worst[:3] {
		w := ways[k]
		in, _ := g.KindOf(w.strayIn)
		off, _ := g.KindOf(w.strayOff)
		t.Logf("walker %d strayed %.2f m at %v, in %s %d, its step from %s %d", k, w.stray,
			w.strayAt, mappedKinds[in].name, w.strayIn, mappedKinds[off].name, w.strayOff)
	}
	t.Logf("a walk %.2f times its route's length at the most; the places told on strips reached "+
		"to %.2f m; the strip folded back walked %.0f m of its %.0f", longest, told, fold.walked,
		lengthOfWay(g, folded))
	t.Logf("walked over priced (Σ NeighborCost of its cells): %s; walked over the straight way "+
		"between its ends: %s; walked back along a line within a stay in its cell: %s, %d over "+
		"a body's length", spread(priced), spread(straight), spread(backs),
		len(backs)-sort.SearchFloat64s(backs, float64(walkerSide)+1e-9))
	for k, w := range ways {
		if w.back > float64(walkerSide) {
			kind, _ := g.KindOf(w.backIn)
			t.Logf("walker %d walked %.1f m back along the line of %s %d", k, w.back,
				mappedKinds[kind].name, w.backIn)
		}
	}
	sort.Float64s(strays)
	at := func(q float64) float64 { return strays[min(int(q*float64(len(strays))), len(strays)-1)] }
	over := len(strays) - sort.SearchFloat64s(strays, 1+1e-9)
	t.Logf("%d walks: off their routes' cells at most, the median %.2f m, p90 %.2f m, the worst "+
		"%.2f m; %d over 1 m", len(strays), at(0.5), at(0.9), strays[len(strays)-1], over)
	if strays[len(strays)-1] > strayBound {
		t.Errorf("a walker strayed %.2f m off its route's cells", strays[len(strays)-1])
	}
}

// strayBound is how far off its route's cells a walker may stray: a leg of a walk across a bay
// of a ragged outline (walkHolds, the grid's) and the corner its turn cuts
const strayBound = 8

func TestMapped_TwentyToldOnePlaceAllStandRoundIt(t *testing.T) {
	g := funchal(t)
	var pavements []cell.ID
	g.EachCell(func(c cell.ID) {
		if kind, _ := g.KindOf(c); mappedKinds[kind].name == "pavement" &&
			lengthOfWay(g, c) > 30 {
			pavements = append(pavements, c)
		}
	})
	goal := pavements[len(pavements)/2]
	place := alongWay(g, goal, 0.5)
	var starts []geom.Vec
	g.EachCell(func(c cell.ID) {
		kind, _ := g.KindOf(c)
		if at := g.CellCenter(c); len(starts) < 20 && mappedKinds[kind].name != "sea" &&
			c != goal && dist(at, place) > 20 && dist(at, place) < 120 {
			starts = append(starts, at)
		}
	})
	mw := newMappedWorld(t, g, starts)
	for k := range starts {
		mw.nav.moves.Add(command.Issuer(1+k), MoveTo{Cell: goal, At: place})
	}
	ways := make([]wayWalked, len(starts))
	if !mw.run(2*time.Minute, ways) {
		t.Fatal("the twenty have not all stood")
	}
	round := float64(walkerSide) * (2 + math.Sqrt(float64(len(starts)))) * 1.5
	nearest := math.Inf(1)
	for k, w := range ways {
		nearest = min(nearest, dist(w.at, place))
		if d := dist(w.at, place); d > round || w.refused > 0 {
			t.Errorf("walker %d stands %.1f m from the place, %d ticks where it may not", k, d,
				w.refused)
		}
	}
	if nearest > 2*float64(walkerSide) {
		t.Errorf("the nearest stands %.2f m from the place, want one on it", nearest)
	}
	t.Logf("twenty from 20 to 120 m off stand within %.1f m of the place, the nearest %.2f m",
		round, nearest)
}

// cellAmid is the cell whose middle lies at a place, to a centimetre and a half: a cell found
// by where it lies, its number moving with the rules that lay the board
func cellAmid(t *testing.T, g grid.Mapped, at geom.Vec) cell.ID {
	t.Helper()
	found, best := cell.ID(0), math.Inf(1)
	g.EachCell(func(c cell.ID) {
		if d := dist(g.CellCenter(c), at); d < best {
			found, best = c, d
		}
	})
	if best > 0.015 {
		t.Fatalf("no cell's middle lies at %v: the nearest, %d's, %.2f m off", at, found, best)
	}
	return found
}

func TestMapped_FromAVergeOntoThePavementBesideItAWalkerCrossesWhereItIs(t *testing.T) {
	g := funchal(t)
	// a verge and a pavement of 90 m side by side, the pavement's next piece by the verge's end
	verge := cellAmid(t, g, geom.NewVec(97.92, 405.67))
	pavement := cellAmid(t, g, geom.NewVec(97.10, 406.59))
	next := cellAmid(t, g, geom.NewVec(137.49, 393.37))
	from := alongWay(g, verge, 0.05)
	if far := alongWay(g, verge, 0.95); dist(far, g.CellCenter(next)) <
		dist(from, g.CellCenter(next)) {
		from = far
	}
	to := alongWay(g, next, 0.5)
	mw := newMappedWorld(t, g, []geom.Vec{from})
	mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: next, At: to})
	ways := make([]wayWalked, 1)
	if !mw.run(time.Minute, ways) || dist(ways[0].at, to) > 0.1 {
		t.Fatalf("the walker stands at %v, not at %v", ways[0].at, to)
	}
	w := ways[0]
	middles := dist(from, g.CellCenter(pavement)) + dist(g.CellCenter(pavement), to)
	if !slices.Equal(w.visited, []cell.ID{verge, pavement, next}) {
		t.Fatalf("the walker went by %v, want %v", w.visited, []cell.ID{verge, pavement, next})
	}
	if w.walked > 1.5*dist(from, to) {
		t.Errorf("the walker walked %.1f m of a straight way of %.1f m, by the pavement's middle "+
			"%.1f m", w.walked, dist(from, to), middles)
	}
	t.Logf("verge %d, pavement %d, pavement %d: walked %.1f m, priced %.1f m, the straight way "+
		"%.1f m, by the pavement's middle %.1f m", verge, pavement, next, w.walked, w.route,
		dist(from, to), middles)
}

// one order for a party of thirty to a place of a square far from its cell's middle: the party
// stands round the place, as one of a lattice round its goal
func TestMapped_APartyToldAPlaceFarFromItsCellsMiddleStandsRoundThePlace(t *testing.T) {
	g := funchal(t)
	// the place: of the open cells, the one farthest from its cell's middle, its whole round of
	// 4 m in that cell
	var goal cell.ID
	var place geom.Vec
	best := -1.0
	g.EachCell(func(c cell.ID) {
		if kind, _ := g.KindOf(c); mappedKinds[kind].name != "square" &&
			mappedKinds[kind].name != "car park" {
			return
		}
		mid := g.CellCenter(c)
		for dy := float32(-80); dy <= 80; dy += 2 {
			for dx := float32(-80); dx <= 80; dx += 2 {
				p := geom.NewVec(mid.X+dx, mid.Y+dy)
				if dist(p, mid) <= best || !roundIn(g, c, p, 4) {
					continue
				}
				goal, place, best = c, p, dist(p, mid)
			}
		}
	})
	var starts []geom.Vec
	g.EachCell(func(c cell.ID) {
		kind, _ := g.KindOf(c)
		if at := g.CellCenter(c); len(starts) < 30 && mappedKinds[kind].name != "sea" &&
			c != goal && dist(at, place) > 40 && dist(at, place) < 160 {
			starts = append(starts, at)
		}
	})
	mw := newMappedWorldOf(t, g, starts, func(int) command.Issuer { return 1 })
	mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: goal, At: place})
	ways := make([]wayWalked, len(starts))
	if !mw.run(3*time.Minute, ways) {
		t.Fatal("the party has not all stood")
	}
	round := float64(walkerSide) * (2 + math.Sqrt(float64(len(starts)))) * 1.5
	far := 0.0
	for k, w := range ways {
		far = max(far, dist(w.at, place))
		if d := dist(w.at, place); d > round {
			t.Errorf("walker %d stands %.1f m from the place", k, d)
		}
	}
	t.Logf("a party of %d told a place %.1f m from its cell's middle: the farthest stands %.1f m "+
		"from it, within %.1f m wanted", len(starts), dist(place, g.CellCenter(goal)), far, round)
}

// roundIn says whether every place within r of p lies in c
func roundIn(g grid.Mapped, c cell.ID, p geom.Vec, r float32) bool {
	for _, d := range []geom.Vec{{}, {X: r}, {X: -r}, {Y: r}, {Y: -r}} {
		if at, ok := g.CellAt(geom.NewVec(p.X+d.X, p.Y+d.Y)); !ok || at != c {
			return false
		}
	}
	return true
}

// a party sent through a lane into a cell 256 m across, to a place 100 m within it, all stands
// round the place, none joining the group at the cell's edge
func TestMapped_APartySentIntoACellFarAcrossStandsRoundThePlaceToldInIt(t *testing.T) {
	const lane, square, sea = 0, 9, 18
	west := []mapfile.Cell{
		{ID: 0, Kind: sea, Anchor: geom.NewVec(128, 63), Middle: geom.NewVec(128, 63),
			Box: boxOf(0, 0, 256, 126), Rings: ringOf(0, 0, 0, 256, 0, 0, 256, 126, 0, 0, 126, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 0, 126, 256, 126),
				edgeTo(3, 256, 0, 256, 126)}},
		{ID: 1, Kind: lane, Anchor: geom.NewVec(128, 128), Middle: geom.NewVec(128, 128),
			Box:   boxOf(0, 126, 256, 130),
			Rings: ringOf(0, 126, 0, 256, 126, 0, 256, 130, 0, 0, 130, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 0, 126, 256, 126),
				edgeTo(2, 0, 130, 256, 130), edgeTo(3, 256, 126, 256, 130)}},
		{ID: 2, Kind: sea, Anchor: geom.NewVec(128, 193), Middle: geom.NewVec(128, 193),
			Box:   boxOf(0, 130, 256, 256),
			Rings: ringOf(0, 130, 0, 256, 130, 0, 256, 256, 0, 0, 256, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 0, 130, 256, 130),
				edgeTo(3, 256, 130, 256, 256)}},
	}
	east := []mapfile.Cell{
		{ID: 3, Kind: square, Anchor: geom.NewVec(384, 128), Middle: geom.NewVec(384, 128),
			Box: boxOf(256, 0, 512, 256),
			Rings: ringOf(256, 0, 0, 512, 0, 0, 512, 256, 0, 256, 256, 0, 256, 130, 0,
				256, 126, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 256, 0, 256, 126),
				edgeTo(1, 256, 126, 256, 130), edgeTo(2, 256, 130, 256, 256)}},
	}
	g := levelOf(t, 512, 256, west, east)
	const party = 20
	starts := make([]geom.Vec, party)
	for k := range starts {
		starts[k] = geom.NewVec(150+float32(k/2)*3, 127+float32(k%2)*2)
	}
	place := geom.NewVec(356, 128)
	mw := newMappedWorldOf(t, g, starts, func(int) command.Issuer { return 1 })
	mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: 3, At: place})
	ways := make([]wayWalked, party)
	if !mw.run(3*time.Minute, ways) {
		t.Fatal("the party has not all stood")
	}
	round := float64(walkerSide) * (2 + math.Sqrt(party)) * 1.5
	far := 0.0
	for k, w := range ways {
		far = max(far, dist(w.at, place))
		if d := dist(w.at, place); d > round {
			t.Errorf("walker %d stands %.1f m from the place, at %v", k, d, w.at)
		}
	}
	t.Logf("a party of %d told a place 100 m within a cell 256 m across: the farthest stands "+
		"%.1f m from it, within %.1f m wanted", party, far, round)
}
