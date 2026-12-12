package bench_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// a town of houses in rows, a door in each one's south wall and a lane before it
const (
	townSide   = 1 << 13
	townHouses = 64
	townPitch  = townSide / townHouses
)

type townHouse struct{ x, y float32 }

// Benchmark_Outlines_Sockets is a step of a world of 4096 houses with a door each, a lane laid
// before one of them and taken off the step after.
func Benchmark_Outlines_Sockets(b *testing.B) {
	ctx := newHeadless()
	w := ctx.UseWorld(world.Config{
		Space:    world.SpaceCfg{Width: townSide, Height: townSide},
		Entities: world.EntitiesCfg{MaxCount: townHouses * townHouses, MinSize: 20, MaxSize: 20},
		Sectors:  world.SectorsCfg{Buckets: 8},
	})
	outlines := w.Write().Outlines()
	outlines.Kind("lane")
	outlines.Kind("house")
	outlines.SocketKind("door")
	outlines.Fits("door", "lane")
	outlines.Bars("door", "house")
	door := outlines.SocketNamed("door")
	kind.Define[townHouse](w.Kinds(), "house", kind.Spec{
		comp.Load(func(r townHouse) world.Position {
			return world.Position{AABB: plane.NewAABB(geom.NewVec(r.x-10, r.y-20), 20, 20)}
		}),
		comp.Const(world.Velocity{}),
		comp.Const(world.Fixed{}),
		comp.Load(func(r townHouse) world.Socket {
			return world.Socket{Socket: outline.Socket{
				At:    geom.NewVec(r.x, r.y),
				Way:   geom.NewVec(0, 1),
				Width: 2,
				Reach: 6,
				Kind:  door,
			}}
		}),
	})
	houses := kind.Named[townHouse](w.Kinds(), "house")
	entries := make([]kind.Entry, 0, townHouses*townHouses)
	at := func(i int) (x, y float32) {
		return float32(i%townHouses)*townPitch + townPitch/2,
			float32(i/townHouses)*townPitch + townPitch/2
	}
	lane := func(i int) outline.Outline {
		x, y := at(i)
		return outline.Outline{Kind: outlineKind(outlines, "lane"), Ring: outline.Band(
			[]geom.Vec{geom.NewVec(x-40, y+4), geom.NewVec(x+40, y+4)}, 3)}
	}
	for i := range townHouses * townHouses {
		x, y := at(i)
		entries = append(entries, houses.Entry(townHouse{x, y}))
		outlines.Lay(outline.Outline{Kind: outlineKind(outlines, "house"), Ring: []geom.Vec{
			geom.NewVec(x-10, y-20), geom.NewVec(x+10, y-20), geom.NewVec(x+10, y),
			geom.NewVec(x-10, y)}})
		if i%2 == 0 {
			outlines.Lay(lane(i))
		}
	}
	w.Write().Seed(entries...)
	ecs := ctx.start(b, func(rc goke.RunCtx, d time.Duration) { w.RunPlan(rc, d) })
	for range 4 {
		ecs.Tick(time.Second / 60)
	}
	var laid outline.Lot
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		outlines.Lift(laid)
		laid = outlines.Lay(lane((2*i + 1) * 37 % (townHouses * townHouses)))
		ecs.Tick(time.Second / 60)
	}
}
