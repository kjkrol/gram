package topography_test

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/topography/internal/topotest"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// a camera from above, a pixel a world unit, seeing every sector at the standard scale
type near struct{ camera.Camera }

func (n near) ScaleAt(_, _, _ float32) float32 { return 1 }

func (n near) Rays() (camera.RayField, bool) { return n.Camera.(camera.Rays).Rays() }

func (n near) Observers(each func(camera.Camera)) { each(n) }

var _ sector.Observers = near{}

// tiledLevel is a level of 768 x 256 m in three tiles of 256, a cell each, the ground of each
// tile a level square of the kind of surface of its column, at the standard scale and the
// strategic one, and from afar
func tiledLevel(t *testing.T) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	square := func(b geom.AABB, origin geom.Vec, kind, finest, coarsest uint8) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: b, Finest: finest, Coarsest: coarsest}
		for _, c := range [4]geom.Vec{b.TopLeft, geom.NewVec(b.BottomRight.X, b.TopLeft.Y),
			geom.NewVec(b.TopLeft.X, b.BottomRight.Y), b.BottomRight} {
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: 10,
				Up: [3]float32{0, 0, 1}, Kind: kind}, origin, 0, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Vertices = append(m.Vertices, w[:]...)
		}
		m.Indices = []uint32{0, 1, 2, 1, 3, 2}
		return m
	}
	for col := range 3 {
		x := float32(256 * col)
		origin := geom.NewVec(x, 0)
		b := box(x, 0, x+256, 256)
		ring := []mapfile.Corner{{At: b.TopLeft}, {At: geom.NewVec(x+256, 0)},
			{At: b.BottomRight}, {At: geom.NewVec(x, 256)}}
		cells := []mapfile.Cell{{ID: uint32(col), Kind: 17, Anchor: geom.NewVec(x+1, 1),
			Middle: geom.NewVec(x+128, 128), Height: 10, Box: b,
			Rings: [][]mapfile.Corner{ring}}}
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
		g := &mapfile.Ground{Origin: origin, Step: heightStep, Meshes: []mapfile.GroundMesh{
			square(b, origin, uint8(col), 2, 3), square(b, origin, uint8(col), 4, 4)}}
		if err := mapfile.KeepGround(dir, 0, col, 0, g); err != nil {
			t.Fatal(err)
		}
	}
	far := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{
		square(box(0, 0, 768, 256), geom.Vec{}, 0, 5, 5)}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, far); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [768, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 2, tolerances: {L2: 0.25, L4: 2, L5: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// stripes is a detail's tile of eight black and white stripes across
func stripes() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, painter.DetailPx, painter.DetailPx))
	for y := range painter.DetailPx {
		for x := range painter.DetailPx {
			v := uint8(0)
			if x/(painter.DetailPx/16)%2 == 1 {
				v = 255
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

// TestAMappedGroundIsGrainedByItsKindsDetailsAsAPixelLetsThem draws three tiles of a mapped
// level from above, a pixel a metre, each of a kind whose detail is the same stripes laid every
// 256 m (its far octave whole, its near one of 32 px gone), every 32 m (a tile of 32 px: neither
// octave seen) and every 8192 m (its near octave of 1024 m whole): stripes 32 and 128 px apart
// grain the first and the third, the second is its kind's colour alone.
func TestAMappedGroundIsGrainedByItsKindsDetailsAsAPixelLetsThem(t *testing.T) {
	gputest.Need(t)
	const width, height = 768, 256
	g, err := grid.DefaultGrids{}.Mosaic(tiledLevel(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: width, Height: height},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 4, MaxSize: 4},
		Heights:  true,
		Sectors:  world.SectorsCfg{Buckets: 4},
		LOD:      lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.5, 0.2, 0.05, 0}},
	})
	b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	names := []string{"far", "fine", "wide"}
	b.Res.Laid.Surfaces = map[uint8]string{}
	for k, name := range names {
		b.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		b.Res.Laid.Surfaces[uint8(k)] = name
	}
	p := topography.NewPlugin(w, b, nil, topography.Config{})
	tile := stripes()
	for name, metres := range map[string]float32{"far": 256, "fine": 32, "wide": 8192} {
		p.Style(name, painter.Style{Detail: painter.Detail{Image: tile, Metres: metres}})
	}
	a := b.NewAtlas(8)
	for _, name := range names {
		a.Add(name, render.Solid(color.RGBA{R: 128, G: 128, B: 128, A: 255}))
	}
	a.Close()
	ctx := topotest.NewInstallCtx()
	for _, pl := range []interface {
		Install(plugin.Installer) error
	}{w, b, p} {
		if err := pl.Install(ctx); err != nil {
			t.Fatal(err)
		}
	}
	ecs := ctx.ECS()
	ecs.Setup(ctx.Systems()...)
	ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		b.RunPlan(rc, d)
		p.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	cam := near{cameratest.NewFromSpace(width, height, 0)}
	w.Write().Observe(cam)
	w.Write().NewView(cam)
	screen := render.NewImage(width, height)
	defer screen.Deallocate()
	composer := render.NewComposer(ctx.Sources()...)
	read := func() string {
		var got string
		p.Read(0).Reporter().Report(func(label, value string) {
			if label == "Meshes" {
				got = value
			}
		})
		return got
	}
	// every tile's standard meshes read, and nothing more being read
	done := func(meshes string) bool {
		var n, reading int
		_, err := fmt.Sscanf(meshes, "read %d\nreading %d", &n, &reading)
		return err == nil && n >= 3 && reading == 0
	}
	for range 200 {
		ecs.Tick(time.Second / 60)
		composer.DrawWorld(screen, cam)
		if done(read()) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := read(); !done(got) {
		t.Fatalf("the tiles' meshes %q, want the three read", got)
	}
	composer.DrawWorld(screen, cam)
	pix := make([]byte, 4*width*height)
	screen.ReadPixels(pix)
	// the lightest and the darkest along a row through each tile, its edges left out
	for col, want := range []bool{true, false, true} {
		low, high := 255, 0
		for x := 256*col + 8; x < 256*col+248; x++ {
			v := int(pix[4*(128*width+x)])
			low, high = min(low, v), max(high, v)
		}
		if grained := high-low > 60; grained != want {
			t.Errorf("the %s kind's ground from %d to %d along a row, grained %v, want %v",
				names[col], low, high, grained, want)
		}
	}
}
