package bench_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
)

// the island demo's world: 68.6 by 38.4 km in sectors of 256 m, its ground up to 1862 m, the
// camera opening over Funchal at 4 pixels a metre
const (
	islandW      = 68_608
	islandH      = 38_400
	islandSector = 256
	islandTop    = 1862
	funchalX     = 39_162
	funchalY     = 30_563
)

// every sector of the island at L5, as its demo sees it without end
type afar struct{ grid *sector.Grid }

func (s afar) Len() int                         { return s.grid.Len() }
func (s afar) Cols() int                        { return s.grid.Cols() }
func (s afar) Box(i int) geom.AABB              { return s.grid.Box(i) }
func (s afar) Of(x, y float32) int              { return s.grid.Of(x, y) }
func (afar) Level(camera.Camera, int) lod.Level { return lod.L5 }
func (afar) Ladder() lod.Ladder                 { return lod.Ladder{} }

// the island's ground as it cages a camera
type islandGround struct{}

func (islandGround) Free(_, _, z float32) bool { return z > 0 }
func (islandGround) Span() (low, high float32) { return 0, islandTop }

// zoom 0, the floor
func zoomTo(cam camera.Camera, zoom, x, y float32) { cam.ZoomIn(zoom/cam.Zoom(), x, y) }

// Benchmark_World_SectorsSeen is a camera's view of the island demo's world refreshed, every
// sector at L5: isometric as the demo opens, from above framing the whole world, and in
// perspective, whose camera tells no reach.
func Benchmark_World_SectorsSeen(b *testing.B) {
	for _, sc := range []struct {
		name string
		pose func(cam camera.Camera)
	}{
		{"iso", func(cam camera.Camera) {
			cam.CenterOn(funchalX, funchalY, 0)
			zoomTo(cam, 4, funchalX, funchalY)
		}},
		{"whole", func(cam camera.Camera) {
			cameratest.Turn(cam, -math.Pi/4)
			cameratest.Tilt(cam, math.Pi/2)
			zoomTo(cam, 0, islandW/2, islandH/2)
		}},
		{"persp", func(cam camera.Camera) {
			cam.CenterOn(funchalX, funchalY, 0)
			zoomTo(cam, 4, funchalX, funchalY)
			cameratest.Switch(cam)
		}},
	} {
		b.Run(sc.name, func(b *testing.B) {
			ctx := newHeadless()
			ctx.UseWorld(world.Config{
				Space:    world.SpaceCfg{Width: islandW, Height: islandH},
				Entities: world.EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 8},
			})
			cam := ctx.camera(cameras.Config{Turn: true, Tilt: true, Perspective: true,
				Cell: 10, HeightUnit: 1, Cage: islandGround{}}, cameras.Isometrically, 1280, 800)
			sc.pose(cam)
			space, err := aabbworld.NewSpace(aabbworld.Config{Width: islandW, Height: islandH,
				BucketSize: islandSector})
			if err != nil {
				b.Fatal(err)
			}
			space.Rebuild(nil)
			grid := sector.NewGrid(islandW, islandH, false, false, islandSector)
			views := []*view.View{view.NewSeen(cam, afar{grid})}
			sys := view.NewSystem(space, &views, islandW, islandH)
			sys.Update(nil, 0)
			seen := 0
			views[0].Sectors(func(int, geom.AABB, lod.Level) { seen++ })
			b.ReportAllocs()
			for b.Loop() {
				sys.Update(nil, 0)
			}
			b.ReportMetric(float64(seen), "sectors")
		})
	}
}
