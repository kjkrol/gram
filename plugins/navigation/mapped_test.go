package navigation

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/look"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation/internal/pathfind"
	"github.com/kjkrol/gram/plugins/navigation/internal/spacing"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// a world over the board of a map's own cells, its ground the map's relief, a walker's kind of
// unit defined, navigated as h and c say: the climbs' world
type climbWorld struct {
	nav   *Plugin
	brd   *board.Plugin
	grid  grid.Mapped
	coord interface {
		Hierarchies() *spacing.Hierarchies
		Builds() uint64
	}
}

func newClimbWorld(t *testing.T, g grid.Mapped, h Hierarchy, c Cache) *climbWorld {
	t.Helper()
	return newClimbWorldOver(t, g, h, c, nil)
}

// newClimbWorldOver is newClimbWorld's world over relief in place of the topography where it is
// not nil: over a level keeping no ground drawn ahead
func newClimbWorldOver(t *testing.T, g grid.Mapped, h Hierarchy, c Cache,
	relief board.Map) *climbWorld {
	t.Helper()
	width, height := g.(interface{ Size() (float32, float32) }).Size()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: uint32(width), Height: uint32(height)},
		Entities: world.EntitiesCfg{MaxCount: 16, MaxSize: 16},
		Heights:  true,
	})
	m := motion.NewPlugin(w)
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
		WithMotion(m, steep{cell.DefaultHiking})
	layMapped(t, brd)
	var topo *topography.Plugin
	if relief != nil {
		brd.WithMap(relief)
	} else {
		topo = topography.NewPlugin(w, brd, nil, topography.Config{})
	}
	sel := selection.NewPlugin(w)
	drive := driving.NewPlugin(w, m, sel).WithGround(brd)
	nav := NewPlugin(brd, w, m, sel, drive).WithSpacing(BodySpacing).WithHierarchy(h).
		WithCache(c)
	walking := steering.Steering{MaxSpeed: 1.4, Accel: 2.8, Brake: 5.6, V0: 0.7, TurnRate: 0.15}
	board.NewUnits(brd, board.Shape{Size: 0.6, Height: 1.8},
		func(r walkerRow) geom.Vec { return r.At }).
		Define("walker", unit.Mover{Domain: cell.Land}, walking)
	if err := w.Carry(nav); err != nil {
		t.Fatal(err)
	}
	ctx := &stubInstallCtx{ecs: goke.New()}
	for _, install := range []func() error{
		func() error { return w.Install(ctx) },
		func() error { return m.Install(ctx) },
		func() error { return brd.Install(ctx) },
		func() error {
			if topo == nil {
				return nil
			}
			return topo.Install(ctx)
		},
		func() error { return sel.Install(ctx) },
		func() error { return drive.Install(ctx) },
		func() error { return nav.Install(ctx) },
	} {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	if err := brd.Populate(); err != nil {
		t.Fatal(err)
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	ctx.ecs.Setup(systems...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		m.RunPlan(rc, d)
		brd.RunPlan(rc, d)
		if topo != nil {
			topo.RunPlan(rc, d)
		}
		nav.RunPlan(rc, d)
		rc.Sync()
	})
	return &climbWorld{nav: nav, brd: brd, grid: g, coord: nav.coordinator}
}

// the walker's hierarchy, its domain's
var walkers = pathfind.Key{Domain: cell.Land}

// built is the walker's hierarchy as the routing builds it, Sweep after Sweep, the walks worked
// out first, and how many Sweeps it took
func (mw *climbWorld) built(t *testing.T) (*pathfind.Hierarchy, int) {
	t.Helper()
	hs := mw.coord.Hierarchies()
	hs.Expect(walkers)
	for sweeps, began := 0, time.Now(); time.Since(began) < time.Minute; sweeps++ {
		if h := hs.Take(walkers); h != nil && !hs.Due() {
			return h, sweeps
		}
		hs.Sweep()
	}
	t.Fatal("the hierarchy never built")
	return nil, 0
}

// mappedPairs are count pairs of cells of a land kind at least apart by the grid's distance,
// each with a route the finder finds
func (mw *climbWorld) mappedPairs(t *testing.T, body pathfind.Body, count int, apart float64,
	seed uint64) [][2]cell.ID {
	t.Helper()
	f, brd := mw.nav.finder, mw.brd.Read(0).Board()
	var land []cell.ID
	mw.grid.EachCell(func(c cell.ID) {
		if brd.Kind(c).Admits(cell.Land) {
			land = append(land, c)
		}
	})
	rng := rand.New(rand.NewPCG(seed, 3))
	var pairs [][2]cell.ID
	var dst [4096]cell.ID
	for tries := 0; len(pairs) < count && tries < 100*count; tries++ {
		a, b := land[rng.IntN(len(land))], land[rng.IntN(len(land))]
		if mw.grid.Distance(a, b) < apart {
			continue
		}
		if _, ok := f.Find(1, cell.Land, body, a, b, pathfind.Either, dst[:]); ok {
			pairs = append(pairs, [2]cell.ID{a, b})
		}
	}
	if len(pairs) < count {
		t.Fatalf("%d pairs %v apart with a route, want %d", len(pairs), apart, count)
	}
	return pairs
}

// priced is what the route from from along steps costs the walker, step by step as the finder
// prices them; false where a step is no neighbour's or is refused
func (mw *climbWorld) priced(body pathfind.Body, from cell.ID, steps []cell.ID) (float64,
	bool) {
	f, total, prev := mw.nav.finder, 0.0, from
	for _, s := range steps {
		if _, ok := grid.Way(mw.grid, prev, s); !ok {
			return 0, false
		}
		onto, ok := f.Steps(cell.Land, body, prev, s)
		if !ok {
			return 0, false
		}
		cost, ok := f.Price(prev, s, f.KindAt(s, onto), onto, cell.Land)
		if !ok {
			return 0, false
		}
		total, prev = total+cost, s
	}
	return total, true
}

// climbs climbs each pair through h and searches it: a climb a route of the walker's steps to
// its goal costing at most 1.15 times the search's and 1.04 times on average, hpastar's bound of
// A*; it reports the climbs' routes and the mean and worst of their costs over the searches'
func (mw *climbWorld) climbs(t *testing.T, h *pathfind.Hierarchy,
	pairs [][2]cell.ID) (routes [][]cell.ID, mean, worst float64) {
	t.Helper()
	f, body := mw.nav.finder, h.Classes()[0]
	var climbed, found [4096]cell.ID
	for _, pr := range pairs {
		from, to := pr[0], pr[1]
		m, ok := f.Find(1, cell.Land, body, from, to, pathfind.Either, found[:])
		if !ok {
			t.Fatalf("no route from %v to %v", from, to)
		}
		search, _ := mw.priced(body, from, found[:m])
		n, ok := f.Climb(h, 1, cell.Land, body, from, to, pathfind.Either, climbed[:])
		if !ok {
			t.Fatalf("no climb from %v to %v, %.0f m apart", from, to,
				mw.grid.Distance(from, to))
		}
		route := slices.Clone(climbed[:n])
		cost, walked := mw.priced(body, from, route)
		if !walked || route[n-1] != to {
			t.Fatalf("the climb from %v to %v takes a step refused or ends off it: %v", from, to,
				route)
		}
		ratio := cost / search
		if ratio > 1.15 || ratio < 1-1e-4 {
			t.Errorf("the climb from %v to %v costs %.4f of the search's", from, to, ratio)
		}
		routes = append(routes, route)
		mean, worst = mean+ratio/float64(len(pairs)), max(worst, ratio)
	}
	if mean > 1.04 {
		t.Errorf("the climbs cost %.4f of the searches on average, want at most 1.04", mean)
	}
	return routes, mean, worst
}

// land is the cell of a land kind whose middle lies nearest at
func (mw *climbWorld) land(at geom.Vec) cell.ID {
	brd := mw.brd.Read(0).Board()
	var c cell.ID
	near := math.Inf(1)
	mw.grid.EachCell(func(n cell.ID) {
		d := mw.grid.CellCenter(n).Sub(at)
		if r := math.Hypot(float64(d.X), float64(d.Y)); r < near &&
			brd.Kind(n).Admits(cell.Land) {
			c, near = n, r
		}
	})
	return c
}

// walled has the cell of a land kind nearest at walled in, its neighbours rock, and reports it
func (mw *climbWorld) walled(at geom.Vec) cell.ID {
	brdW := mw.brd.Write().Board()
	c := mw.land(at)
	for i := range mw.grid.Degree(c) {
		n, _ := mw.grid.Toward(c, i)
		brdW.Set(n, cell.Kind{Pace: 1, Solid: true})
	}
	return c
}

// saved is h as a file holds it, written by the Finder that built it
func saved(t *testing.T, f *pathfind.Finder, h *pathfind.Hierarchy) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := f.Save(h, &b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// a hierarchy of clusters of 4 squares of the index, 128 m, the far routes from 8, 256 m
var funchalHierarchy = Hierarchy{Side: 4, From: 8}

// a cell walled in on the stretch of Funchal: no walker reaches it
var walledAt = geom.NewVec(450, 120)

func TestNavigation_AMapsOwnCellsClimbAHierarchyOfTheSquaresOfTheirIndex(t *testing.T) {
	level := bakedFunchal(t)
	g := readGrid(t, level)
	cache := Cache{Dir: t.TempDir(), Keep: true, Version: "funchal"}
	mw := newClimbWorld(t, g, funchalHierarchy, cache)
	walled := mw.walled(walledAt)
	// a first build waits for the walks, worked out off the tick far slower than Expect returns
	if mw.coord.Hierarchies().Expect(walkers); !mw.coord.Hierarchies().Warming() {
		t.Fatal("a first build over a map's own cells waits for no walks")
	}
	h, _ := mw.built(t)
	side := float64(funchalHierarchy.Side) * float64(mw.grid.CellSpan())
	if h.Side() != int(funchalHierarchy.Side) || h.Clusters() != 25 {
		t.Fatalf("clusters %d squares a side, %d of them; want 4 and 5 by 5 over %d m",
			h.Side(), h.Clusters(), funchalSide)
	}
	from := float64(funchalHierarchy.From) * float64(mw.grid.CellSpan())
	rng := rand.New(rand.NewPCG(1, 1))
	for range 100 {
		a := cell.ID(rng.IntN(mw.grid.CellCount()))
		b := cell.ID(rng.IntN(mw.grid.CellCount()))
		if far := mw.coord.Hierarchies().Far(a, b); far != (mw.grid.Distance(a, b) >= from) {
			t.Fatalf("from %v to %v, %.0f m apart: far %v; want far from %.0f m", a, b,
				mw.grid.Distance(a, b), far, from)
		}
	}
	body := h.Classes()[0]
	pairs := mw.mappedPairs(t, body, 40, 2*side, 5)

	t.Run("its climbs cost within hpastar's bound of a search", func(t *testing.T) {
		_, mean, worst := mw.climbs(t, h, pairs)
		t.Logf("%d cells, %d clusters of level 1; %d climbs cost %.4f of the searches on "+
			"average, %.4f at worst", mw.grid.CellCount(), h.Clusters(), len(pairs), mean, worst)
	})

	t.Run("its clusters hold every cell once, by its middle", func(t *testing.T) {
		across := (funchalSide + int(side) - 1) / int(side)
		seen := make([]int, mw.grid.CellCount())
		for k := range h.Clusters() {
			x0, y0 := float32(k%across)*float32(side), float32(k/across)*float32(side)
			h.EachCell(k, func(c cell.ID) {
				seen[c]++
				at := mw.grid.CellCenter(c)
				if h.ClusterOf(c) != k || at.X < x0 || at.Y < y0 || at.X >= x0+float32(side) ||
					at.Y >= y0+float32(side) {
					t.Fatalf("the cell %v, its middle at %v, of cluster %d (%d), want the "+
						"cluster from %v, %v", c, at, k, h.ClusterOf(c), x0, y0)
				}
			})
		}
		for c, n := range seen {
			if n != 1 {
				t.Fatalf("the cell %d in %d clusters", c, n)
			}
		}
	})

	t.Run("what it reaches a search finds", func(t *testing.T) {
		f, brd := mw.nav.finder, mw.brd.Read(0).Board()
		rng := rand.New(rand.NewPCG(9, 9))
		var dst [4096]cell.ID
		unreached := 0
		for k := range 300 {
			a := cell.ID(rng.IntN(mw.grid.CellCount()))
			b := cell.ID(rng.IntN(mw.grid.CellCount()))
			if k%10 == 0 {
				b = walled
			}
			if !brd.Kind(a).Admits(cell.Land) || a == walled {
				continue
			}
			_, found := f.Find(1, cell.Land, body, a, b, pathfind.Either, dst[:])
			if reached := f.Reaches(h, cell.Land, body, a, b); reached != found {
				t.Errorf("from %v to %v: reached %v, found %v", a, b, reached, found)
			}
			if !found {
				unreached++
			}
		}
		if unreached == 0 {
			t.Error("every pair reached; want the cell walled in unreached")
		}
	})

	t.Run("its file gives the same routes", func(t *testing.T) {
		routes, _, _ := mw.climbs(t, h, pairs)
		hs := mw.coord.Hierarchies()
		hs.Store()
		hs.Flush()
		// a run after, its grid read anew, its walks none: they are worked out off the tick for
		// the hierarchy read too, or a group's field beside it worked them out in one tick
		next := newClimbWorld(t, readGrid(t, level), funchalHierarchy, cache)
		next.walled(walledAt)
		if next.coord.Hierarchies().Expect(walkers); !next.coord.Hierarchies().Loading() {
			t.Error("a hierarchy's file over a map's own cells is read on the tick")
		}
		loaded, _ := next.built(t)
		if got, built := next.coord.Hierarchies().Loaded(), next.coord.Builds(); got != 1 ||
			built != 0 {
			t.Fatalf("%d hierarchies loaded, %d clusters built further; want the one, built", got,
				built)
		}
		// the walks are read on a goroutine of their own, which a quick loading may outrun
		for began := time.Now(); !next.coord.Hierarchies().Walked() &&
			time.Since(began) < 2*time.Second; {
			time.Sleep(time.Millisecond)
		}
		if !next.coord.Hierarchies().Walked() {
			t.Error("a hierarchy read from its file leaves the walks to the tick")
		}
		if _, err := os.Stat(filepath.Join(cache.Dir, "walks.bin")); err != nil {
			t.Errorf("the walks are not kept: %v", err)
		}
		again, _, _ := next.climbs(t, loaded, pairs)
		for i := range routes {
			if !slices.Equal(routes[i], again[i]) {
				t.Errorf("from %v to %v the loaded hierarchy climbs %v, the saved one %v",
					pairs[i][0], pairs[i][1], again[i], routes[i])
			}
		}
		other := newClimbWorld(t, g, funchalHierarchy, Cache{Dir: cache.Dir, Keep: true,
			Version: "another"})
		other.built(t)
		if got := other.coord.Hierarchies().Loaded(); got != 0 {
			t.Errorf("%d hierarchies of another version loaded", got)
		}
	})

	t.Run("a cell changed stales its clusters alone", func(t *testing.T) {
		mw := newClimbWorld(t, g, funchalHierarchy, Cache{})
		read := mw.brd.Read(0)
		brd, brdW := read.Board(), mw.brd.Write().Board()
		builder := func() *pathfind.Finder {
			f := spacing.NewFinder(brd, brd, read, spacing.OpenOccupancy{}).
				WithLevels(spacing.BoardLevels{Read: read}).WithClasses(&mw.nav.classes)
			return f.Finder
		}
		f := builder()
		h := f.NewHierarchy(walkers, int(funchalHierarchy.Side), []pathfind.Body{body})
		if f.Build(h, math.MaxInt); !h.Ready() {
			t.Fatal("the hierarchy is not built")
		}
		whole := f.Builds()
		// at the corner of four clusters
		c := mw.land(geom.NewVec(2*float32(side), 2*float32(side)))
		clusters := map[int]bool{h.ClusterOf(c): true}
		for i := range mw.grid.Degree(c) {
			n, _ := mw.grid.Toward(c, i)
			clusters[h.ClusterOf(n)] = true
		}
		if len(clusters) < 2 {
			t.Fatalf("the cell %v and its neighbours lie in one cluster", c)
		}
		since := brd.Passage()
		brdW.Set(c, cell.Kind{Pace: 1, Solid: true})
		if marked := f.Stale(h, since); marked != len(clusters) || h.Ready() {
			t.Fatalf("%d clusters marked, ready %v; want the %d of the cell and its neighbours",
				marked, h.Ready(), len(clusters))
		}
		f.Build(h, math.MaxInt)
		again := f.Builds() - whole
		fresh := builder()
		anew := fresh.NewHierarchy(walkers, int(funchalHierarchy.Side), []pathfind.Body{body})
		fresh.Build(anew, math.MaxInt)
		if !h.Ready() || again >= whole {
			t.Fatalf("%d clusters built again of %d; want fewer, ready", again, whole)
		}
		if !bytes.Equal(saved(t, f, h), saved(t, fresh, anew)) {
			t.Error("the hierarchy built again is not the one built from nothing")
		}
		t.Logf("a cell changed in cluster %d: %d clusters of level 1 marked, %d of every level "+
			"built again of %d", h.ClusterOf(c), len(clusters), again, whole)
	})
}

// steep is hiking that turns back where a slope rises or falls more than 1 in 1, as a game's
// walkers may
type steep struct{ cell.Hiking }

var _ cell.Mobility = steep{}

func (s steep) Pace(st cell.Step) float64 {
	if st.Domain&s.Free == 0 && math.Abs(st.Slope) > 1 {
		return 0
	}
	return s.Hiking.Pace(st)
}

// embankment is the grid of a level of 512 x 128 m: a low lane along its foot, a high one over
// it and an embankment between them, 6 m up in the 3 m from the low lane's edge to its middle
// and 6 m in 23 from the low lane's middle to its; at the left end a ramp from lane to lane
func embankment(t *testing.T) (g grid.Mapped, ramp, low, bank, high cell.ID) {
	t.Helper()
	const lane, verge = 0, 2
	west := []mapfile.Cell{
		{ID: 0, Kind: lane, Anchor: geom.NewVec(50, 44), Middle: geom.NewVec(50, 44),
			Height: 3, Box: boxOf(0, 40, 100, 48),
			Rings: ringOf(0, 40, 0, 100, 40, 0, 100, 48, 6, 0, 48, 6),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 0, 40, 100, 40),
				edgeTo(2, 100, 40, 100, 48), edgeTo(3, 0, 48, 100, 48)}},
	}
	east := []mapfile.Cell{
		{ID: 1, Kind: lane, Anchor: geom.NewVec(256, 20), Middle: geom.NewVec(256, 20),
			Box:   boxOf(0, 0, 512, 40),
			Rings: ringOf(0, 0, 0, 512, 0, 0, 512, 40, 0, 100, 40, 0, 0, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 0, 40, 100, 40),
				edgeTo(2, 100, 40, 512, 40)}},
		{ID: 2, Kind: verge, Anchor: geom.NewVec(256, 43), Middle: geom.NewVec(256, 43),
			Height: 6, Box: boxOf(100, 40, 512, 48),
			Rings: ringOf(100, 40, 0, 512, 40, 0, 512, 48, 6, 100, 48, 6),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 100, 40, 100, 48),
				edgeTo(1, 100, 40, 512, 40), edgeTo(3, 100, 48, 512, 48)}},
		{ID: 3, Kind: lane, Anchor: geom.NewVec(256, 88), Middle: geom.NewVec(256, 88),
			Height: 6, Box: boxOf(0, 48, 512, 128),
			Rings: ringOf(0, 48, 6, 100, 48, 6, 512, 48, 6, 512, 128, 6, 0, 128, 6),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 0, 48, 100, 48),
				edgeTo(2, 100, 48, 512, 48)}},
	}
	return levelOf(t, 512, 128, west, east), 0, 1, 2, 3
}

// levelOf is the grid of a level of width x height m in a row of tiles of 256 m, the cells of
// each tile in turn
func levelOf(t *testing.T, width, height int, tiles ...[]mapfile.Cell) grid.Mapped {
	t.Helper()
	return storeyedLevelOf(t, width, height, nil, tiles...)
}

// storeyedLevelOf is levelOf with the storeys of the first tile's cells
func storeyedLevelOf(t *testing.T, width, height int, storeys []mapfile.Storey,
	tiles ...[]mapfile.Cell) grid.Mapped {
	t.Helper()
	dir := t.TempDir()
	for col, cells := range tiles {
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
	}
	manifest := fmt.Sprintf("size: [%d, %d]\ntiles: {side: 256, tiers: [0], board: {rules: 7}}\n",
		width, height)
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(storeys) > 0 {
		if err := mapfile.KeepStoreys(dir, 0, 0, 7, storeys); err != nil {
			t.Fatal(err)
		}
		if err := mapfile.KeepStoreyed(dir, "level.yaml", nil, false); err != nil {
			t.Fatal(err)
		}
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

// ringOf is an outline of one ring, its corners as x, y and the ground's height there
func ringOf(pts ...float32) [][]mapfile.Corner {
	var r []mapfile.Corner
	for i := 0; i < len(pts); i += 3 {
		r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1]), Height: pts[i+2]})
	}
	return [][]mapfile.Corner{r}
}

func boxOf(x0, y0, x1, y1 float32) geom.AABB {
	return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
}

// edgeTo is the neighbour id sharing the straight edge from (x0, y0) to (x1, y1), along an axis
func edgeTo(id uint32, x0, y0, x1, y1 float32) mapfile.Neighbour {
	return mapfile.Neighbour{ID: id, Portal: [2]geom.Vec{geom.NewVec(x0, y0),
		geom.NewVec(x1, y1)}, Width: max(x1-x0, y1-y0)}
}

// a step whose whole rise between the middles is gentle but whose leg up an embankment is too
// steep is refused, the routes between the lanes going round by the ramp
func TestNavigation_ARouteOverAMapsOwnCellsGoesRoundAnEmbankmentTooSteepToClimb(t *testing.T) {
	g, ramp, low, bank, high := embankment(t)
	mw := newClimbWorldOver(t, g, Hierarchy{Side: 4}, Cache{}, levelRelief{g})
	h, _ := mw.built(t)
	f, body := mw.nav.finder, h.Classes()[0]
	if share := f.Pace(low, bank, f.KindAt(bank, cell.OnGround), cell.OnGround,
		cell.Land); share != 0 {
		t.Errorf("the step up the embankment is walked at %.3f of the pace, want refused", share)
	}
	var found [64]cell.ID
	for _, way := range [][3]cell.ID{{low, ramp, high}, {high, ramp, low}} {
		n, ok := f.Find(1, cell.Land, body, way[0], way[2], pathfind.Either, found[:])
		if !ok || !slices.Equal(found[:n], way[1:]) {
			t.Errorf("the route from %d to %d is %v (found %v), want by the ramp %v", way[0],
				way[2], found[:n], ok, way[1:])
		}
	}
}

// a hierarchy's file over a map's own cells is taken in whole however the ground is drawn round
// the cameras as it is read, its cells' fingerprints found a cluster a Sweep while it is read
func TestNavigation_AHierarchysFileOverAMapsOwnCellsHoldsHoweverTheGroundIsDrawn(t *testing.T) {
	level := bakedFunchal(t)
	g := readGrid(t, level)
	cache := Cache{Dir: t.TempDir(), Keep: true, Version: "funchal"}
	first := newClimbWorldOver(t, g, funchalHierarchy, cache, levelRelief{g})
	first.built(t)
	first.coord.Hierarchies().Store()
	first.coord.Hierarchies().Flush()
	next := readGrid(t, level)
	mw := newClimbWorldOver(t, next, funchalHierarchy, cache, nearRelief{levelRelief{next}})
	hs := mw.coord.Hierarchies()
	hs.Finds(1)
	h, sweeps := mw.built(t)
	if loaded, built := hs.Loaded(), mw.coord.Builds(); loaded != 1 || built != 0 {
		t.Errorf("%d hierarchies loaded, %d clusters built again; want the one, none", loaded,
			built)
	}
	if sweeps < h.Clusters() {
		t.Errorf("taken in after %d Sweeps; want a cluster's fingerprints found a Sweep, %d",
			sweeps, h.Clusters())
	}
}

// nearRelief is a level's ground drawn finer than the level keeps it, as near a camera
type nearRelief struct{ levelRelief }

func (r nearRelief) Heights() ground.Heights { return r }

func (r nearRelief) At(p geom.Vec) float32 {
	return r.levelRelief.At(p) + 0.2*float32(math.Sin(float64(p.X+p.Y)))
}

// levelRelief is the ground of a level's cells as the topography lays it: a cell's height its
// middle's, a step's rise theirs over the distance between them
type levelRelief struct{ g grid.Mapped }

var _ board.Map = levelRelief{}

func (levelRelief) Look() look.Look           { return look.Flat }
func (r levelRelief) Heights() ground.Heights { return r }
func (levelRelief) Dressing() look.Dressing   { return nil }

func (r levelRelief) Top(c cell.ID, height float32) (corners [4]float32, level float32) {
	h := r.g.HeightOf(c)
	return [4]float32{h + height, h + height, h + height, h + height}, h
}

func (r levelRelief) At(p geom.Vec) float32 {
	c, _ := r.g.CellAt(p)
	return r.g.HeightOf(c)
}

func (levelRelief) Step() float32 { return 1 }

func (r levelRelief) Rise(from, to cell.ID) float64 {
	run := r.g.Distance(from, to)
	if run <= 0 {
		return 0
	}
	return float64(r.g.HeightOf(to)-r.g.HeightOf(from)) / run
}
