package bench_test

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// the island demo's forests' fields: one in every fourth sector, a block within it
const islandFields = 10_016

// Benchmark_World_Fields is a tick of the island demo's world holding its forests' fields, each
// standing within a sector and none unfolding: from above framing the whole island, every sector
// at L5, and over Funchal at 4 pixels a metre as the demo opens, a few dozen sectors at L3.
func Benchmark_World_Fields(b *testing.B) {
	for _, sc := range []struct {
		name string
		zoom float32
	}{{"whole", 0}, {"start", 4}} {
		b.Run(sc.name, func(b *testing.B) {
			ctx := newHeadless()
			w := ctx.UseWorld(world.Config{
				Space:    world.SpaceCfg{Width: islandW, Height: islandH},
				Entities: world.EntitiesCfg{MaxCount: 250_000, MinSize: 1, MaxSize: 16},
				Sectors:  world.SectorsCfg{Buckets: 2},
				LOD:      islandLadder,
				Heights:  true,
			})
			kind.Define[fieldRow](w.Kinds(), "field", kind.Spec{
				comp.Load(func(r fieldRow) world.Position {
					return world.Position{AABB: plane.NewAABB(geom.NewVec(r.x-8, r.y-8), 16, 16)}
				}),
				comp.Const(world.Velocity{}),
				comp.Const(world.Aggregate{}),
				comp.Const(world.Field{Size: geom.NewVec(200, 200)}),
				comp.Const(world.Fixed{}),
			})
			fields := kind.Named[fieldRow](w.Kinds(), "field")
			atlas := w.NewAtlas()
			atlas.Add(fields, 16, render.Solid(color.RGBA{R: 40, G: 120, B: 50, A: 255}))
			atlas.Close()
			cols := islandW / islandSector
			for k := range islandFields {
				i := k * 4
				x, y := float32(i%cols)*islandSector, float32(i/cols)*islandSector
				w.Write().Seed(fields.Entry(fieldRow{x + islandSector/2, y + islandSector/2}))
			}
			cam := ctx.camera(cameras.Config{Turn: true, Tilt: true, Cell: 10, HeightUnit: 1,
				Cage: islandGround{}}, cameras.Isometrically, 1280, 800)
			if sc.zoom > 0 {
				cam.CenterOn(funchalX, funchalY, 0)
				zoomTo(cam, sc.zoom, funchalX, funchalY)
			} else {
				cameratest.Turn(cam, -math.Pi/4)
				cameratest.Tilt(cam, math.Pi/2)
				zoomTo(cam, 0, islandW/2, islandH/2)
			}
			ecs := ctx.start(b, func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				rc.Sync()
			})
			for range 8 {
				ecs.Tick(step)
			}
			b.ReportAllocs()
			for b.Loop() {
				ecs.Tick(step)
			}
		})
	}
}
