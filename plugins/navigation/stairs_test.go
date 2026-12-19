package navigation

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	ownerpkg "github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// a board of 6 by 6 cells 8 m wide on level ground; in the cell (2, 2) a house of two rooms,
// one over the other: the lower on the ground, entered by a door in its southern wall, the upper
// 3 m up, come onto from the lower by a flight up its western side from south to north, 1.2 m
// wide and 5 m long, and by nothing else
const (
	stairLower float32 = 0
	stairUpper float32 = 3
	stairWidth float32 = 1.2
	stairX     float32 = -2.5
)

type stairFloorRow struct {
	At    cell.ID
	Floor cell.Floor
	Stair cell.Stair
}

type stairWalkerRow struct{ At geom.Vec }

// stairWorld is that board with a walker starting at start, its every tick told
type stairWorld struct {
	ecs   *goke.ECS
	g     grid.Lattice
	brd   *board.Plugin
	nav   *Plugin
	q     *goke.Query
	base  goke.Comp[world.Base]
	z     goke.Comp[world.Z]
	order goke.OptComp[MoveOrder]
	pace  goke.OptComp[steering.Pace]
	house cell.ID
}

// newStairWorld is the stair world, its walker starting at start; far, a world no one observes,
// every sector ticked at L4, where the walker walks its route in the far mode
func newStairWorld(t *testing.T, start geom.Vec, far bool) *stairWorld {
	t.Helper()
	g := grid.DefaultGrids{}.Square(6, 6, 8)
	sw := &stairWorld{g: g, house: g.At(2, 2)}
	cfg := world.Config{
		Space:    world.SpaceCfg{Width: 48, Height: 48},
		Entities: world.EntitiesCfg{MaxCount: 16, MinSize: 0, MaxSize: 8},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
	}
	if far {
		cfg.Sectors, cfg.LOD = world.SectorsCfg{Buckets: 1}, abstractLadder
	}
	w := world.NewPlugin(cfg)
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m)
	sw.brd = board.NewPlugin(g, &cell.MultipleOccupancy{}, w).WithMotion(m, cell.DefaultHiking).
		WithCollision(c)
	topo := topography.NewPlugin(w, sw.brd, nil, topography.Config{})
	sel := selection.NewPlugin(w)
	drv := driving.NewPlugin(w, m, sel).WithGround(sw.brd)
	sw.nav = NewPlugin(sw.brd, w, m, sel, drv).WithCollision(c).WithSpacing(BodySpacing)
	sw.brd.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	floors := board.NewEntities(sw.brd, board.Shape{Size: 8},
		func(r stairFloorRow) cell.ID { return r.At })
	floors.Define("room", comp.Load(func(r stairFloorRow) cell.Floor { return r.Floor }),
		comp.Load(func(r stairFloorRow) cell.Stair { return r.Stair }))
	south, _ := grid.Direction(g, 0, 1)
	room := cell.Floor{Allows: cell.Land, Pace: 1, Graded: true, Clear: 2.7, Standing: true}
	lower, upper := room, room
	lower.Height, lower.Links, lower.Door = stairLower, 1<<south, cell.Gap{Width: 2, Height: 2.2}
	upper.Height, upper.Storey = stairUpper, 1
	w.Write().Seed(floors.Named("room").Entry(stairFloorRow{At: sw.house, Floor: lower}))
	w.Write().Seed(floors.Named("room").Entry(stairFloorRow{At: sw.house, Floor: upper,
		Stair: cell.Stair{Line: [cell.StairPoints]geom.Vec{{X: stairX, Y: 2.5},
			{X: stairX, Y: -2.5}}, Points: 2, Width: stairWidth}}))
	walkers := board.NewUnits(sw.brd, board.Shape{Size: walkerSide, Height: 1.8},
		func(r stairWalkerRow) geom.Vec { return r.At })
	walkers.Define("walker", unit.Mover{Domain: cell.Land}, bodysWalk,
		comp.Tagged(sel.Tags().Selectable, sel.Tags().Selected),
		comp.Tagged(ownerpkg.Of(command.Issuer(1))))
	w.Write().Seed(walkers.Named("walker").Entry(stairWalkerRow{At: start}))
	if err := w.Carry(sw.nav); err != nil {
		t.Fatal(err)
	}
	ctx := &stubInstallCtx{ecs: goke.New()}
	for _, install := range []func() error{
		func() error { return w.Install(ctx) },
		func() error { return m.Install(ctx) },
		func() error { return c.Install(ctx) },
		func() error { return sw.brd.Install(ctx) },
		func() error { return topo.Install(ctx) },
		func() error { return sel.Install(ctx) },
		func() error { return drv.Install(ctx) },
		func() error { return sw.nav.Install(ctx) },
	} {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	systems = append(systems, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		sw.q = si.NewQueryBuilder(&sw.base, &sw.z).Optional(&sw.order).Optional(&sw.pace).
			Include(goke.Include[unit.Mover]()).Build()
	}})
	ctx.ecs.Setup(systems...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		m.RunPlan(rc, d)
		c.RunPlan(rc, d)
		sw.brd.RunPlan(rc, d)
		topo.RunPlan(rc, d)
		sw.nav.RunPlan(rc, d)
		drv.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	sw.ecs = ctx.ecs
	sw.ecs.Tick(time.Second / 60)
	return sw
}

// a walker's state at a tick: where it stands, how high, the cell and level it holds, whether it
// is under orders and the share of its top speed it keeps
type stairTick struct {
	at    geom.Vec
	z     float32
	c     cell.ID
	level cell.Level
	// the level the walker holds its cell on, as its feet say where it holds none
	held  cell.Level
	order bool
	share float32
}

func (sw *stairWorld) tick() stairTick {
	sw.ecs.Tick(time.Second / 60)
	var s stairTick
	for sw.q.All(); sw.q.Next(); {
		cur := sw.q.Cursor()
		bases, zs, orders, paces := sw.base.Slice(cur), sw.z.Slice(cur), sw.order.Slice(cur),
			sw.pace.Slice(cur)
		for i, id := range cur.IDs {
			s = stairTick{at: bases[i].Pos.Center(), z: zs[i].Altitude, order: orders != nil,
				share: 1}
			if paces != nil {
				s.share = paces[i].Share
			}
			s.c, s.level, _ = sw.brd.Read(0).Board().LevelFor(s.at, s.z, 0.45)
			held := false
			sw.brd.Read(0).Occupancy().Holders(s.c, func(e uid.UID64, _ cell.Domain,
				l cell.Level) {
				if e == id {
					s.held, held = l, true
				}
			})
			if !held {
				s.held = s.level
			}
		}
	}
	return s
}

// walk ticks sw till the walker has no order, at most limit, calling each with every tick
func (sw *stairWorld) walk(t *testing.T, limit time.Duration, each func(stairTick)) stairTick {
	t.Helper()
	given := false
	for range int(limit.Seconds() * 60) {
		s := sw.tick()
		each(s)
		if given = given || s.order; given && !s.order {
			return s
		}
	}
	t.Fatalf("the walker has not arrived in %v", limit)
	return stairTick{}
}

// what a walk up or down the flight showed: the highest and the lowest it stood, the most it
// rose or fell a tick, whether it stood on the flight halfway up and how slow it went there
type stairWalk struct {
	low, high, jump float32
	halfway         bool
	slowest         float32
}

func (sw *stairWorld) watch(walk *stairWalk) func(stairTick) {
	last := f32.Inf(1)
	walk.low, walk.high, walk.slowest = f32.Inf(1), f32.Inf(-1), 1
	return func(s stairTick) {
		if !f32.IsInf(last, 1) {
			walk.jump = max(walk.jump, f32.Abs(s.z-last))
		}
		last = s.z
		walk.low, walk.high = min(walk.low, s.z), max(walk.high, s.z)
		mid := sw.g.CellCenter(sw.house)
		if f32.Abs(s.at.X-(mid.X+stairX)) <= stairWidth/2 && f32.Abs(s.at.Y-mid.Y) < 1 &&
			s.z > 1.3 && s.z < 2.3 {
			walk.halfway = true
			walk.slowest = min(walk.slowest, s.share)
		}
	}
}

func TestStairs_AWalkerGoesUpTheFlightToTheUpperRoomAndComesDownAndOutAgain(t *testing.T) {
	for name, far := range map[string]bool{"on the cells": false, "in the far mode": true} {
		t.Run(name, func(t *testing.T) {
			sw := newStairWorld(t, geom.NewVec(20, 40), far)
			house := sw.house
			mid := sw.g.CellCenter(house)
			up := cell.OnDeck + 1
			sw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: house, At: mid, Level: On(up)})
			var climb stairWalk
			s := sw.walk(t, time.Minute, sw.watch(&climb))
			switch {
			case s.c != house || s.level != up || s.held != up ||
				f32.Abs(s.z-stairUpper) > 0.05:
				t.Fatalf("sent up into the upper room the walker stands in %v on %v, holding "+
					"it on %v, at %v; want in %v on %v at %v", s.c, s.level, s.held, s.z,
					house, up, stairUpper)
			case !climb.halfway:
				t.Error("the walker came into the upper room and never stood halfway up the " +
					"flight")
			case climb.jump > 0.2:
				t.Errorf("going up the walker rose %v in a tick, want it step by step",
					climb.jump)
			case !far && climb.slowest > 0.5:
				t.Errorf("halfway up the flight the walker kept %v of its top speed, want it "+
					"slowed as on a slope as steep", climb.slowest)
			case far && climb.slowest < 1:
				// slowed by nothing on the abstract graph
				t.Errorf("unobserved the walker kept %v of its top speed on the flight, want "+
					"it in the far mode", climb.slowest)
			}
			out := sw.g.At(2, 4)
			sw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: out, At: sw.g.CellCenter(out),
				Level: OnGround})
			var descent stairWalk
			s = sw.walk(t, time.Minute, sw.watch(&descent))
			switch {
			case s.c != out || s.level != cell.OnGround || s.held != cell.OnGround ||
				f32.Abs(s.z) > 0.05:
				t.Fatalf("sent down and out of the house the walker stands in %v on %v, "+
					"holding it on %v, at %v; want in %v on the ground", s.c, s.level, s.held,
					s.z, out)
			case !descent.halfway:
				t.Error("the walker came down out of the upper room and never stood halfway " +
					"down the flight")
			case descent.jump > 0.2:
				t.Errorf("going down the walker fell %v in a tick, want it step by step",
					descent.jump)
			}
		})
	}
}
