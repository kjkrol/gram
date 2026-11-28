package topography_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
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
		"ground: {format: 3, tolerances: {L2: 0.25, L4: 2, L5: 4}}}\n"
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

// a camera from above, a pixel a world unit, seeing every sector at the strategic scale's
// coarse level
type afar struct{ near }

func (afar) ScaleAt(_, _, _ float32) float32 { return 0.01 }

func (a afar) Observers(each func(camera.Camera)) { each(a) }

// seaPicture is level drawn width by height through cam once tiles of its tiles' meshes are
// read, its surfaces' kinds sea, land and rock, all of the water's colour, the sea styled as
// relief's water is and as sea says
func seaPicture(t *testing.T, level *mapfile.File, width, height int, cam interface {
	camera.Camera
	sector.Observers
}, tiles int, sea painter.Sea) []byte {
	t.Helper()
	return meshPictures(t, level, width, height, cam, tiles, func(p *topography.Plugin) {
		p.Style("sea", painter.Style{Under: true, Shine: 0.9}).WithSea(sea)
	}, 1, 0)[0]
}

// meshPictures are level drawn width by height through cam once tiles of its tiles' meshes
// are read, its surfaces' kinds sea, land and rock, all of the water's colour, styled so: as
// many frames as asked, apart in the world's time and the composer's between them
func meshPictures(t *testing.T, level *mapfile.File, width, height int, cam interface {
	camera.Camera
	sector.Observers
}, tiles int, styled func(*topography.Plugin), frames int, apart time.Duration) [][]byte {
	t.Helper()
	g, err := grid.DefaultGrids{}.Mosaic(level, 7)
	if err != nil {
		t.Fatal(err)
	}
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: uint32(width), Height: uint32(height)},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 4, MaxSize: 4},
		Heights:  true,
		Sectors:  world.SectorsCfg{Buckets: 4},
		LOD:      lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.5, 0.2, 0.05, 0}},
	})
	b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
	names := []string{"sea", "land", "rock"}
	b.Res.Laid.Surfaces = map[uint8]string{}
	for k, name := range names {
		b.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		b.Res.Laid.Surfaces[uint8(k)] = name
	}
	p := topography.NewPlugin(w, b, nil, topography.Config{})
	styled(p)
	a := b.NewAtlas(8)
	for _, name := range names {
		a.Add(name, render.Solid(color.RGBA{R: 40, G: 90, B: 170, A: 255}))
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
	w.Write().Observe(cam)
	w.Write().NewView(cam)
	screen := render.NewImage(width, height)
	defer screen.Deallocate()
	composer := render.NewComposer(ctx.Sources()...)
	read := func() (n, reading int) {
		p.Read(0).Reporter().Report(func(label, value string) {
			if label == "Meshes" {
				fmt.Sscanf(value, "read %d\nreading %d", &n, &reading)
			}
		})
		return n, reading
	}
	for range 200 {
		ecs.Tick(time.Second / 60)
		composer.DrawWorld(screen, cam)
		if n, reading := read(); n >= tiles && reading == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n, reading := read(); n < tiles || reading != 0 {
		t.Fatalf("%d tiles' meshes read and %d reading, want %d and none", n, reading, tiles)
	}
	var out [][]byte
	for f := range frames {
		if f > 0 {
			// the frame's clock is the game's where a source keeps one, else the composer's own
			for range int(apart / (time.Second / 60)) {
				ecs.Tick(time.Second / 60)
			}
			time.Sleep(apart)
		}
		composer.DrawWorld(screen, cam)
		pix := make([]byte, 4*width*height)
		screen.ReadPixels(pix)
		out = append(out, pix)
	}
	return out
}

// TestAMappedSeaWavesShortOfL5AndLiesStillAtIt draws three tiles of a mapped level from above,
// the first of a kind styled as the sea's still water and the second of one of the same colour
// that does not shine, at the standard scale and at L5: the sea waves at the first, its water
// as still as the land's at the second.
func TestAMappedSeaWavesShortOfL5AndLiesStillAtIt(t *testing.T) {
	gputest.Need(t)
	const width, height = 768, 256
	// the lightest and the darkest blue along a row through tile col, its edges left out, and
	// the mean of its red
	along := func(pix []byte, col int) (low, high int, red float64) {
		low, high = 255, 0
		for x := 256*col + 8; x < 256*col+248; x++ {
			v := int(pix[4*(128*width+x)+2])
			low, high = min(low, v), max(high, v)
			red += float64(pix[4*(128*width+x)])
		}
		return low, high, red / 240
	}
	cam := near{cameratest.NewFromSpace(width, height, 0)}
	nearby := seaPicture(t, tiledLevel(t), width, height, cam, 3, painter.Sea{})
	seaLow, seaHigh, _ := along(nearby, 0)
	landLow, landHigh, landRed := along(nearby, 1)
	if landHigh-landLow > 2 {
		t.Errorf("the land's blue from %d to %d along a row, want it even", landLow, landHigh)
	}
	if seaHigh-seaLow < 12 {
		t.Errorf("the sea's blue from %d to %d along a row, want waves", seaLow, seaHigh)
	}
	far := seaPicture(t, tiledLevel(t), width, height, afar{cam}, 0, painter.Sea{})
	for col := range 2 {
		low, high, red := along(far, col)
		if high-low > 2 || math.Abs(red-landRed) > 2 {
			t.Errorf("at L5 tile %d's blue from %d to %d and red %.1f, want the land's still "+
				"%d to %d and %.1f", col, low, high, red, landLow, landHigh, landRed)
		}
	}
}

// shoreLevel is a level of 256 x 256 m in a tile: the sea at zero west of x 128, the land
// rising east of it to 10 m, its corners on the line between them marked on the shore where
// marked, at the standard scale and from afar
func shoreLevel(t *testing.T, marked bool) *mapfile.File {
	t.Helper()
	type corner struct {
		x, y, h float32
		kind    uint8
		shore   bool
	}
	var vertices []mapfile.GroundVertex
	// the sea's fan to its shore and the two triangles beside it, then the land's slope
	for _, c := range []corner{
		{128, 0, 0, 0, true}, {128, 256, 0, 0, true}, {0, 128, 0, 0, false},
		{0, 0, 0, 0, false}, {128, 0, 0, 0, true}, {0, 128, 0, 0, false},
		{0, 128, 0, 0, false}, {128, 256, 0, 0, true}, {0, 256, 0, 0, false},
		{128, 0, 0, 1, true}, {256, 0, 10, 1, false}, {128, 256, 0, 1, true},
		{256, 0, 10, 1, false}, {256, 256, 10, 1, false}, {128, 256, 0, 1, true},
	} {
		vertices = append(vertices, mapfile.GroundVertex{At: geom.NewVec(c.x, c.y),
			Height: c.h, Up: [3]float32{0, 0, 1}, Kind: c.kind, Shore: c.shore && marked})
	}
	return trianglesLevel(t, vertices, nil)
}

// depthLevel is a level of 256 x 256 m in a tile, the sea at zero all over it, as deep as its
// sea's depths tell where told: 100 m west of x 128, falling to none at x 192 and none east of
// it, a depth every 64 m; at the standard scale and from afar
func depthLevel(t *testing.T, told bool) *mapfile.File {
	t.Helper()
	var vertices []mapfile.GroundVertex
	for _, c := range [6][2]float32{{0, 0}, {256, 0}, {0, 256}, {256, 0}, {256, 256}, {0, 256}} {
		vertices = append(vertices, mapfile.GroundVertex{At: geom.NewVec(c[0], c[1]),
			Up: [3]float32{0, 0, 1}})
	}
	if !told {
		return trianglesLevel(t, vertices, nil)
	}
	sea := image.NewGray(image.Rect(0, 0, 5, 5))
	for j := range 5 {
		for i := range 3 {
			sea.SetGray(i, j, color.Gray{Y: 200})
		}
	}
	return trianglesLevel(t, vertices, sea)
}

// trianglesLevel is a level of 256 x 256 m in a tile, a cell over it, its ground the
// triangles of vertices, three a triangle, at the standard scale and from afar, its sea's
// depths a pixel every 64 m in steps of half a metre where sea is given
func trianglesLevel(t *testing.T, vertices []mapfile.GroundVertex, sea *image.Gray) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
	mesh := func(finest, coarsest uint8) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(256, 256)),
			Finest: finest, Coarsest: coarsest}
		for _, v := range vertices {
			w, ok := mapfile.PackVertex(v, geom.Vec{}, 0, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Indices = append(m.Indices, uint32(len(m.Vertices)/mapfile.VertexWords))
			m.Vertices = append(m.Vertices, w[:]...)
		}
		return m
	}
	b := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(256, 256))
	ring := []mapfile.Corner{{At: b.TopLeft}, {At: geom.NewVec(256, 0)}, {At: b.BottomRight},
		{At: geom.NewVec(0, 256)}}
	cells := []mapfile.Cell{{ID: 0, Kind: 17, Anchor: geom.NewVec(1, 1),
		Middle: geom.NewVec(128, 128), Height: 0, Box: b, Rings: [][]mapfile.Corner{ring}}}
	if err := mapfile.KeepCells(dir, 0, 0, 7, cells); err != nil {
		t.Fatal(err)
	}
	g := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{mesh(2, 3), mesh(4, 4)}}
	if err := mapfile.KeepGround(dir, 0, 0, 0, g); err != nil {
		t.Fatal(err)
	}
	far := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{mesh(5, 5)}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, far); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [256, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 3, tolerances: {L2: 0.25, L4: 2, L5: 4}}}\n"
	if sea != nil {
		manifest += "sea: {file: sea.png, pixel: 64, step: 0.5}\n"
		var b bytes.Buffer
		if err := png.Encode(&b, sea); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sea.png"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// TestAMappedSeaBreaksOnTheShoreItsCornersMark draws a level from above whose sea meets the
// land along a line its corners mark: within the surf's reach of it the sea foams, lighter
// than any of the open water far off it; with the corners unmarked it does not.
func TestAMappedSeaBreaksOnTheShoreItsCornersMark(t *testing.T) {
	gputest.Need(t)
	const side = 256
	cam := near{cameratest.NewFromSpace(side, side, 0)}
	// the lightest red along the row through the fan's middle, from x0 to x1
	lightest := func(pix []byte, x0, x1 int) int {
		most := 0
		for x := x0; x < x1; x++ {
			most = max(most, int(pix[4*(128*side+x)]))
		}
		return most
	}
	for _, marked := range []bool{true, false} {
		pix := seaPicture(t, shoreLevel(t, marked), side, side, cam, 1, painter.Sea{Reach: 96})
		surf, open := lightest(pix, 100, 126), lightest(pix, 8, 40)
		if foams := surf > open+15; foams != marked {
			t.Errorf("marked %v: the sea's red at most %d by the shore and %d far off, "+
				"foaming %v, want %v", marked, surf, open, foams, marked)
		}
	}
}

// TestAMappedSeaTurnsToItsShallowsWhereTheLevelTellsItShallow draws a level of the sea from
// above, close and from afar: where its sea's depths tell none deep it is the shallows'
// colour, as pale as they are, over the deep sea west of it all but the sea's own; with no
// depths told the sea is the sea's own all over, as with no shallows at all.
func TestAMappedSeaTurnsToItsShallowsWhereTheLevelTellsItShallow(t *testing.T) {
	gputest.Need(t)
	const side = 256
	cam := near{cameratest.NewFromSpace(side, side, 0)}
	// the mean green and blue along the row through the middle, from x0 to x1
	mean := func(pix []byte, x0, x1 int) (g, b float64) {
		for x := x0; x < x1; x++ {
			g += float64(pix[4*(128*side+x)+1])
			b += float64(pix[4*(128*side+x)+2])
		}
		return g / float64(x1-x0), b / float64(x1-x0)
	}
	shallows := painter.Sea{Shoal: 30, Shallows: color.RGBA{R: 64, G: 164, B: 176, A: 255}}
	for _, c := range []struct {
		name string
		cam  interface {
			camera.Camera
			sector.Observers
		}
		tiles int
	}{{"close", cam, 1}, {"from afar", afar{cam}, 0}} {
		for _, told := range []bool{true, false} {
			pix := seaPicture(t, depthLevel(t, told), side, side, c.cam, c.tiles, shallows)
			plain := seaPicture(t, depthLevel(t, told), side, side, c.cam, c.tiles,
				painter.Sea{})
			deepG, _ := mean(pix, 8, 100)
			shallowG, shallowB := mean(pix, 200, 248)
			plainG, _ := mean(plain, 8, 100)
			if math.Abs(deepG-plainG) > 6 {
				t.Errorf("%s, told %v: the deep sea's green %.1f, %.1f with no shallows", c.name,
					told, deepG, plainG)
			}
			if pale := shallowG > deepG+30 && shallowG > shallowB*0.8; pale != told {
				t.Errorf("%s, told %v: the sea's green %.1f over the shallows (blue %.1f) and "+
					"%.1f over the deep, pale %v", c.name, told, shallowG, shallowB, deepG, pale)
			}
		}
	}
}

// slopeLevel is a level of 512 x 256 m in two tiles of 256, a cell each, the ground of each a
// square of the surface 0: the first falling 64 m to the east, the second level, at the
// standard scale and the strategic one, and from afar
func slopeLevel(t *testing.T) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
	square := func(b geom.AABB, origin geom.Vec, fall float32,
		finest, coarsest uint8) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: b, Finest: finest, Coarsest: coarsest}
		up := [3]float32{fall / 256, 0, 1}
		for _, c := range [4]geom.Vec{b.TopLeft, geom.NewVec(b.BottomRight.X, b.TopLeft.Y),
			geom.NewVec(b.TopLeft.X, b.BottomRight.Y), b.BottomRight} {
			h := 10 + fall*(b.BottomRight.X-c.X)/256
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: h, Up: up},
				origin, 0, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Vertices = append(m.Vertices, w[:]...)
		}
		m.Indices = []uint32{0, 1, 2, 1, 3, 2}
		return m
	}
	for col, fall := range []float32{64, 0} {
		x := float32(256 * col)
		origin := geom.NewVec(x, 0)
		b := geom.NewAABB(origin, geom.NewVec(x+256, 256))
		ring := []mapfile.Corner{{At: b.TopLeft}, {At: geom.NewVec(x+256, 0)},
			{At: b.BottomRight}, {At: geom.NewVec(x, 256)}}
		cells := []mapfile.Cell{{ID: uint32(col), Kind: 17, Anchor: geom.NewVec(x+1, 1),
			Middle: geom.NewVec(x+128, 128), Height: 10, Box: b,
			Rings: [][]mapfile.Corner{ring}}}
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
		g := &mapfile.Ground{Origin: origin, Step: heightStep, Meshes: []mapfile.GroundMesh{
			square(b, origin, fall, 2, 3), square(b, origin, fall, 4, 4)}}
		if err := mapfile.KeepGround(dir, 0, col, 0, g); err != nil {
			t.Fatal(err)
		}
	}
	far := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{
		square(geom.NewAABB(geom.Vec{}, geom.NewVec(512, 256)), geom.Vec{}, 0, 5, 5)}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, far); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 3, tolerances: {L2: 0.25, L4: 2, L5: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// TestAMappedStreamRunsDownItsSlopeAndLevelWaterRunsNowhere draws a level from above whose
// two tiles are of a kind of running water, the first falling to the east and the second
// level, twice two fifths of a second apart: the first's ripples are carried east, downhill,
// the second lies still.
func TestAMappedStreamRunsDownItsSlopeAndLevelWaterRunsNowhere(t *testing.T) {
	gputest.Need(t)
	const width, height = 512, 256
	cam := near{cameratest.NewFromSpace(width, height, 0)}
	pix := meshPictures(t, slopeLevel(t), width, height, cam, 2, func(p *topography.Plugin) {
		p.Style("sea", painter.Style{Under: true, Shine: 0.9, Flow: 30})
	}, 2, 2*time.Second/5)
	// the shift east of the second frame's row against the first's that differs the least
	shift := func(x0 int) int {
		best, least := 0, math.Inf(1)
		for s := -8; s <= 8; s++ {
			sum := 0.0
			for x := x0 + 16; x < x0+240; x++ {
				for y := 64; y < 192; y += 8 {
					d := float64(pix[1][4*(y*width+x)]) - float64(pix[0][4*(y*width+x-s)])
					sum += d * d
				}
			}
			if sum < least {
				best, least = s, sum
			}
		}
		return best
	}
	if s := shift(0); s < 2 {
		t.Errorf("the falling water's ripples carried %d px east in two fifths of a second, "+
			"want them downhill, 2 px or more", s)
	}
	most := 0
	for y := 64; y < 192; y++ {
		for x := 256 + 16; x < 496; x++ {
			for c := range 3 {
				d := int(pix[1][4*(y*width+x)+c]) - int(pix[0][4*(y*width+x)+c])
				most = max(most, d, -d)
			}
		}
	}
	if most > 2 {
		t.Errorf("the level water's colour changed by %d between the frames, want it still", most)
	}
}
