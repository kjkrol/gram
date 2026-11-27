package navigation

import (
	"bytes"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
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
	coord interface{ Hierarchies() *spacing.Hierarchies }
}

func newClimbWorld(t *testing.T, g grid.Mapped, h Hierarchy, c Cache) *climbWorld {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: funchalSide, Height: funchalSide},
		Entities: world.EntitiesCfg{MaxCount: 16, MaxSize: 16},
		Heights:  true,
	})
	m := motion.NewPlugin(w)
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
		WithMotion(m, steep{cell.DefaultHiking})
	layMapped(t, brd)
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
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
		func() error { return topo.Install(ctx) },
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
		topo.RunPlan(rc, d)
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
	dir := bakeFunchal(t)
	g := readFunchal(t, dir)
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
		next := newClimbWorld(t, readFunchal(t, dir), funchalHierarchy, cache)
		next.walled(walledAt)
		if next.coord.Hierarchies().Expect(walkers); !next.coord.Hierarchies().Warming() {
			t.Error("a hierarchy read from its file leaves the walks to the tick")
		}
		loaded, sweeps := next.built(t)
		if got := next.coord.Hierarchies().Loaded(); got != 1 || sweeps != 0 {
			t.Fatalf("%d hierarchies loaded, built %d sweeps further; want the one, built", got,
				sweeps)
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
