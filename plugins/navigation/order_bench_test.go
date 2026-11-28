package navigation

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
)

// orderParty is how many walkers far off one MoveTo sends in Benchmark_Routing_Order
const orderParty = 200

// Benchmark_Routing_Order is one MoveTo to a party of 200 walkers standing far off, to a goal
// across the board: how long the tick of the order takes (order-ms) and how many ticks pass till
// the last walker has its route (ticks); on the stretch of Funchal (a map's own cells, climbed
// through a hierarchy of 4 squares a side) and on a lattice of relief's size, 640 by 320 cells,
// its hierarchy built first. The party stands only for the first order: run it -benchtime=1x.
func Benchmark_Routing_Order(b *testing.B) {
	b.Run("funchal", func(b *testing.B) {
		g := funchal(b)
		var starts []geom.Vec
		var goals []cell.ID
		g.EachCell(func(c cell.ID) {
			kind, _ := g.KindOf(c)
			if mappedKinds[kind].name == "sea" || mappedKinds[kind].name == "ground" {
				return
			}
			at := g.CellCenter(c)
			switch {
			case at.X < 200 && len(starts) < orderParty:
				starts = append(starts, at)
			case at.X > 450:
				goals = append(goals, c)
			}
		})
		if len(starts) < orderParty || len(goals) == 0 {
			b.Fatalf("%d starts, %d goals", len(starts), len(goals))
		}
		mw := newMappedWorldWith(b, g, starts, func(int) command.Issuer { return 1 },
			funchalHierarchy)
		routed := func() int {
			n := 0
			for mw.q.All(); mw.q.Next(); {
				for _, o := range mw.order.Slice(mw.q.Cursor()) {
					if o.Path.Length > 0 {
						n++
					}
				}
			}
			return n
		}
		buildFirst(b, mw.nav, func() { mw.ecs.Tick(time.Second / 60) })
		orderBench(b, mw.nav, 1, func() { mw.ecs.Tick(time.Second / 60) }, routed, len(starts),
			func(k int) MoveTo {
				c := goals[k*7919%len(goals)]
				return MoveTo{Cell: c, At: g.CellCenter(c)}
			})
	})
	b.Run("lattice", func(b *testing.B) {
		const cols, rows = 640, 320
		lattice := grid.DefaultGrids{}.Square(cols, rows, legCellSize)
		units := make([]navUnit, orderParty)
		for i := range units {
			start := lattice.At(uint32(2+i%20), uint32(2+i/20))
			profile := steering.Steering{MaxSpeed: 4 * float32(legCellSize)}
			units[i] = navUnit{box: cellBox(lattice, start, legEntitySize), at: start,
				profile: &profile, selected: true}
		}
		var (
			q     *goke.Query
			order goke.OptComp[MoveOrder]
			base  goke.Comp[world.Base]
		)
		nw := newNavWorldIn(b, nil, cols, rows, legCellSize, units,
			world.SectorsCfg{Buckets: 2}, abstractLadder, nil,
			goke.SystemFn{OnInit: func(si *goke.SysInit) {
				q = si.NewQueryBuilder(&base).Optional(&order).Build()
			}})
		routed := func() int {
			n := 0
			for q.All(); q.Next(); {
				for _, o := range order.Slice(q.Cursor()) {
					if o.Path.Length > 0 {
						n++
					}
				}
			}
			return n
		}
		tick := func() { nw.ecs.Tick(time.Second / 60) }
		buildFirst(b, nw.nav, tick)
		orderBench(b, nw.nav, command.Nobody, tick, routed, orderParty, func(k int) MoveTo {
			return MoveTo{Cell: lattice.At(cols-3, uint32(2+k*37%(rows-4)))}
		})
	})
}

// buildFirst builds the hierarchy the walkers climb through before the benchmark times anything
func buildFirst(b *testing.B, nav *Plugin, tick func()) {
	b.Helper()
	hs := nav.coordinator.Hierarchies()
	hs.Expect(walkers)
	for began := time.Now(); time.Since(began) < 5*time.Minute; {
		if h := hs.Take(walkers); h != nil && !hs.Due() {
			return
		}
		hs.Sweep()
	}
	b.Fatal("the hierarchy never built")
}

// orderBench times the order by whom each op gives, to goal(op), and counts the ticks till all
// of the party's walkers have routes
func orderBench(b *testing.B, nav *Plugin, by command.Issuer, tick func(), routed func() int,
	party int, goal func(k int) MoveTo) {
	b.Helper()
	tick()
	var order time.Duration
	ticks := 0
	b.ReportAllocs()
	for k := 0; b.Loop(); k++ {
		if k > 0 {
			b.Fatal("the party walks after its first order: run the benchmark -benchtime=1x")
		}
		nav.moves.Add(by, goal(k))
		began := time.Now()
		tick()
		order += time.Since(began)
		n := 1
		for ; n < 5000 && routed() < party; n++ {
			tick()
		}
		if routed() < party {
			b.Fatalf("%d of %d routed after %d ticks", routed(), party, n)
		}
		ticks += n
	}
	b.ReportMetric(order.Seconds()*1000/float64(b.N), "order-ms")
	b.ReportMetric(float64(ticks)/float64(b.N), "ticks")
}
