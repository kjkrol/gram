package topography_test

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/topography/internal/topotest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// linedLevel is a level of 512 x 256 m in two tiles of 256 m, its ground level at 20 m drawn in
// a mesh a tile at either scale and from afar, of three cells: a column 64 m wide at the west
// and the rest of the north half, the south half under them
func linedLevel(t *testing.T) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
	ring := func(pts ...float32) [][]mapfile.Corner {
		var r []mapfile.Corner
		for i := 0; i < len(pts); i += 2 {
			r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1])})
		}
		return [][]mapfile.Corner{r}
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	west := []mapfile.Cell{
		{ID: 0, Kind: 17, Anchor: geom.NewVec(30, 60), Box: box(0, 0, 64, 128),
			Middle: geom.NewVec(30, 60),
			Rings:  ring(0, 0, 64, 0, 64, 128, 0, 128)},
		{ID: 1, Kind: 17, Anchor: geom.NewVec(100, 60), Box: box(64, 0, 512, 128),
			Middle: geom.NewVec(100, 60),
			Rings:  ring(64, 0, 512, 0, 512, 128, 64, 128)},
		{ID: 2, Kind: 17, Anchor: geom.NewVec(100, 200), Box: box(0, 128, 512, 256),
			Middle: geom.NewVec(100, 200),
			Rings:  ring(0, 128, 64, 128, 512, 128, 512, 256, 0, 256)},
	}
	if err := mapfile.KeepCells(dir, 0, 0, 7, west); err != nil {
		t.Fatal(err)
	}
	flat := func(sq geom.AABB, origin geom.Vec, finest, coarsest uint8) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: sq, Finest: finest, Coarsest: coarsest}
		m.Base = mapfile.StepOf(20, heightStep) - 10
		for _, c := range [4]geom.Vec{sq.TopLeft, geom.NewVec(sq.BottomRight.X, sq.TopLeft.Y),
			geom.NewVec(sq.TopLeft.X, sq.BottomRight.Y), sq.BottomRight} {
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: 20,
				Up: [3]float32{0, 0, 1}}, origin, m.Base, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Vertices = append(m.Vertices, w[:]...)
		}
		m.Indices = []uint32{0, 1, 2, 1, 3, 2}
		return m
	}
	for col := range 2 {
		origin := geom.NewVec(float32(256*col), 0)
		sq := geom.NewAABB(origin, geom.NewVec(origin.X+256, 256))
		g := &mapfile.Ground{Origin: origin, Step: heightStep, Meshes: []mapfile.GroundMesh{
			flat(sq, origin, 2, 3), flat(sq, origin, 4, 4)}}
		if err := mapfile.KeepGround(dir, 0, col, 0, g); err != nil {
			t.Fatal(err)
		}
	}
	whole := box(0, 0, 512, 256)
	g := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{
		flat(whole, geom.Vec{}, 5, 5)}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, g); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: {3: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// linedAtLevels is the level's ground drawn from above, a world unit a pixel, each column of
// sectors of 128 at a level coarser than the one before (stepped: L2 to L5), the cells' lines
// in line where shown, drawn again once the meshes are read and read back
func linedAtLevels(t *testing.T, line board.Line, shown bool) []byte {
	t.Helper()
	const width, height = 512, 256
	g, err := grid.DefaultGrids{}.Mosaic(linedLevel(t), 7)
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
	b.Write().ShowGrid(shown)
	p := topography.NewPlugin(w, b, nil, topography.Config{})
	a := b.NewAtlas(8)
	a.Grid(line)
	a.Close()
	ctx := topotest.NewInstallCtx()
	for _, plugin := range []interface {
		Install(plugin.Installer) error
	}{w, b, p} {
		if err := plugin.Install(ctx); err != nil {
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
	cam := stepped{cameratest.NewFromSpace(width, height, 0)}
	w.Write().Observe(cam)
	w.Write().NewView(cam)
	ecs.Tick(time.Second / 60)
	ecs.Tick(time.Second / 60)
	screen := render.NewImage(width, height)
	defer screen.Deallocate()
	composer := render.NewComposer(ctx.Sources()...)
	// the first frames ask for the meshes, read on workers; the lines are asked for once they
	// are, made on a worker of their own and drawn a frame after
	pix := make([]byte, 4*width*height)
	for range 200 {
		screen.Clear()
		composer.DrawWorld(screen, cam)
		if !meshesReading(p) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	for range 3 {
		time.Sleep(20 * time.Millisecond)
		screen.Clear()
		composer.DrawWorld(screen, cam)
	}
	screen.ReadPixels(pix)
	return pix
}

// meshesReading is whether the topography's panel says meshes are being read, or none is yet
func meshesReading(p *topography.Plugin) bool {
	reading := true
	p.Read(0).Reporter().Report(func(label, value string) {
		if label == "Meshes" {
			reading = value != "read 2\nreading 0" && value != "read 4\nreading 0"
		}
	})
	return reading
}

func TestMeshes_DrawTheCellsLinesAtL2AloneWhileShown(t *testing.T) {
	gputest.Need(t)
	magenta := color.RGBA{R: 255, B: 255, A: 255}
	line := board.Line{Color: magenta, Width: 3}
	pix := linedAtLevels(t, line, true)
	const width = 512
	lined := func(x, y int) bool {
		i := 4 * (y*width + x)
		return nearColour(color.RGBA{pix[i], pix[i+1], pix[i+2], pix[i+3]}, magenta, 40)
	}
	// along the west column's east edge and along the north half's south edge, in the L2
	// column of sectors; the south edge on into the L3 column undrawn
	for _, at := range [][2]int{{64, 30}, {64, 100}, {20, 128}, {100, 128}} {
		if !lined(at[0], at[1]) {
			t.Errorf("no line at (%d, %d), on a cell's edge at L2", at[0], at[1])
		}
	}
	for _, at := range [][2]int{{30, 60}, {100, 60}, {64, 200}, {100, 180}} {
		if lined(at[0], at[1]) {
			t.Errorf("a line at (%d, %d), off every cell's edge", at[0], at[1])
		}
	}
	var by [4]int
	for y := range 256 {
		for x := range width {
			if lined(x, y) {
				by[x/128]++
			}
		}
	}
	if by[0] < 300 || by[1] != 0 || by[2] != 0 || by[3] != 0 {
		t.Errorf("pixels of the cells' lines by column of sectors, L2 to L5: %v; want the two "+
			"edges at L2 alone", by)
	}
	hidden := linedAtLevels(t, line, false)
	for i := 0; i < len(hidden); i += 4 {
		if nearColour(color.RGBA{hidden[i], hidden[i+1], hidden[i+2], hidden[i+3]}, magenta,
			40) {
			t.Fatalf("a line at (%d, %d) with the grid hidden", i/4%width, i/4/width)
		}
	}
}
