package bench_test

import (
	"testing"
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
)

// the island demo's ladder: a metre in 6 pixels the standard scale exact, in 2.5 L3, in 0.6 L4,
// L5 past 4096 and without end
var islandLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{0, 0, 6, 2.5, 0.6, 0},
	Rings:  [lod.Levels - 1]float32{lod.L4: 4096},
}

// Benchmark_World_SectorsHeld is a tick of the island demo's world, empty, its 40 200 sectors
// held round its camera at 24 pixels a metre over Funchal, isometric and in perspective, still
// and panning a pixel a tick.
func Benchmark_World_SectorsHeld(b *testing.B) {
	for _, sc := range []struct {
		name           string
		persp, panning bool
	}{
		{"iso/still", false, false},
		{"iso/panning", false, true},
		{"persp/still", true, false},
		{"persp/panning", true, true},
	} {
		b.Run(sc.name, func(b *testing.B) {
			ctx := newHeadless()
			w := ctx.UseWorld(world.Config{
				Space:    world.SpaceCfg{Width: islandW, Height: islandH},
				Entities: world.EntitiesCfg{MaxCount: 1024, MinSize: 1, MaxSize: 16},
				Sectors:  world.SectorsCfg{Buckets: 2},
				LOD:      islandLadder,
				Heights:  true,
			})
			cam := ctx.camera(cameras.Config{Turn: true, Tilt: true, Perspective: true,
				Cell: 10, HeightUnit: 1, Cage: islandGround{}}, cameras.Isometrically, 1280, 800)
			cam.CenterOn(funchalX, funchalY, 0)
			zoomTo(cam, 24, funchalX, funchalY)
			if sc.persp {
				cameratest.Switch(cam)
			}
			if side := w.Read(0).SectorSide(); side != islandSector {
				b.Fatalf("sectors %v a side, want %v", side, islandSector)
			}
			ecs := ctx.start(b, func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				rc.Sync()
			})
			tick := func() {
				if sc.panning {
					pan(cam)
				}
				ecs.Tick(time.Second / 60)
			}
			for range 8 {
				tick()
			}
			b.ReportAllocs()
			for b.Loop() {
				tick()
			}
			b.ReportMetric(float64(w.Read(0).SectorsLen()), "sectors")
		})
	}
}

// pan moves cam a pixel across
func pan(cam camera.Camera) {
	x, y := cam.FromScreen(641, 400)
	cam.CenterOn(x, y, 0)
}
