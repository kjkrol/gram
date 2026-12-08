package bench_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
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

// the relief demo's world: Madeira at 100 m a cell of 32 units, 640 by 320 cells in sectors of
// 16, its ladder seeing 30 km
const (
	reliefW      = 640 * 32
	reliefH      = 320 * 32
	reliefSector = 512
)

var reliefLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{5, 2.5, 0.6, 0.4, 0.12, 0},
	Sight:  9600,
}

// Benchmark_World_SectorsHeld is a tick of a world, empty, its sectors held round its camera,
// still and moving: the island demo's 40 200 at 24 pixels a metre over Funchal, isometric, in
// perspective panning a pixel a tick and riding a walker east at a walk, over sea level and over
// a ground rising east and south, and the relief demo's 800 isometric at a pixel a unit.
func Benchmark_World_SectorsHeld(b *testing.B) {
	for _, sc := range []struct {
		name          string
		relief, persp bool
		move          func(cam camera.Camera, tick int)
		ground        bool
	}{
		{"iso/still", false, false, nil, false},
		{"iso/panning", false, false, pan, false},
		{"persp/still", false, true, nil, false},
		{"persp/panning", false, true, pan, false},
		{"persp/riding", false, true, ride, false},
		{"persp/still/ground", false, true, nil, true},
		{"persp/panning/ground", false, true, pan, true},
		{"persp/riding/ground", false, true, ride, true},
		{"relief/still", true, false, nil, false},
		{"relief/panning", true, false, pan, false},
	} {
		b.Run(sc.name, func(b *testing.B) {
			ctx := newHeadless()
			cfg := world.Config{
				Space:    world.SpaceCfg{Width: islandW, Height: islandH},
				Entities: world.EntitiesCfg{MaxCount: 1024, MinSize: 1, MaxSize: 16},
				Sectors:  world.SectorsCfg{Buckets: 2},
				LOD:      islandLadder,
				Heights:  true,
			}
			x, y, zoom, side := float32(funchalX), float32(funchalY), float32(24),
				float32(islandSector)
			if sc.relief {
				cfg.Space = world.SpaceCfg{Width: reliefW, Height: reliefH}
				cfg.Entities = world.EntitiesCfg{MaxCount: 100_000, MinSize: 2, MaxSize: 32}
				cfg.Sectors, cfg.LOD = world.SectorsCfg{Buckets: 8}, reliefLadder
				x, y, zoom, side = reliefW/2, reliefH/2, 1, reliefSector
			}
			w := ctx.UseWorld(cfg)
			if sc.ground {
				w.Write().SetGround(func(at geom.Vec) float32 { return 0.02*at.X + 0.01*at.Y })
			}
			cam := ctx.camera(cameras.Config{Turn: true, Tilt: true, Perspective: true,
				Cell: 10, HeightUnit: 1, Cage: islandGround{}}, cameras.Isometrically, 1280, 800)
			cam.CenterOn(x, y, 0)
			zoomTo(cam, zoom, x, y)
			if sc.persp {
				cameratest.Switch(cam)
			}
			if got := w.Read(0).SectorSide(); got != side {
				b.Fatalf("sectors %v a side, want %v", got, side)
			}
			ecs := ctx.start(b, func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				rc.Sync()
			})
			ticks := 0
			tick := func() {
				if sc.move != nil {
					sc.move(cam, ticks)
				}
				ticks++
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
func pan(cam camera.Camera, _ int) {
	x, y := cam.FromScreen(641, 400)
	cam.CenterOn(x, y, 0)
}

// ride has cam ride a walker east from Funchal at 1.4 metres a second, its eye 1.7 metres up
func ride(cam camera.Camera, tick int) {
	cameratest.Inside(cam, [3]float32{funchalX + 1.4*float32(tick)/60, funchalY, 1.7}, 0)
}
