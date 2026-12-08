package topography_test

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/render/gputest"
)

// a camera from above seeing the sectors west of x at the standard scale and the rest at L5
type split struct {
	near
	x float32
}

func (s split) ScaleAt(x, _, _ float32) float32 {
	if x < s.x {
		return 1
	}
	return 0.01
}

func (s split) Observers(each func(camera.Camera)) { each(s) }

// linedFarLevel is a level of 1024 x 512 m in tiles of 256, a cell each, level ground 10 m
// high, its tiles west of 512 m drawn of their own meshes and all of it from afar, its overview
// keeping a road of the rank 3 7 m wide along y 384 and one of the rank 1 1 m wide along y 128
func linedFarLevel(t *testing.T) *mapfile.File {
	t.Helper()
	dir := t.TempDir()
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	square := func(b geom.AABB, origin geom.Vec, finest, coarsest uint8) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: b, Finest: finest, Coarsest: coarsest}
		for _, c := range [4]geom.Vec{b.TopLeft, geom.NewVec(b.BottomRight.X, b.TopLeft.Y),
			geom.NewVec(b.TopLeft.X, b.BottomRight.Y), b.BottomRight} {
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: 10,
				Up: [3]float32{0, 0, 1}, Kind: 1}, origin, 0, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Vertices = append(m.Vertices, w[:]...)
		}
		m.Indices = []uint32{0, 1, 2, 1, 3, 2}
		return m
	}
	for row := range 2 {
		for col := range 4 {
			x, y := float32(256*col), float32(256*row)
			b := box(x, y, x+256, y+256)
			ring := []mapfile.Corner{{At: b.TopLeft}, {At: geom.NewVec(x+256, y)},
				{At: b.BottomRight}, {At: geom.NewVec(x, y+256)}}
			cells := []mapfile.Cell{{ID: uint32(row*4 + col), Kind: 17,
				Anchor: geom.NewVec(x+1, y+1), Middle: geom.NewVec(x+128, y+128), Height: 10,
				Box: b, Rings: [][]mapfile.Corner{ring}}}
			if err := mapfile.KeepCells(dir, col, row, 7, cells); err != nil {
				t.Fatal(err)
			}
			if col >= 2 {
				continue
			}
			origin := b.TopLeft
			g := &mapfile.Ground{Origin: origin, Step: heightStep, Meshes: []mapfile.GroundMesh{
				square(b, origin, 2, 3), square(b, origin, 4, 4)}}
			if err := mapfile.KeepGround(dir, 0, col, row, g); err != nil {
				t.Fatal(err)
			}
		}
	}
	far := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{
		square(box(0, 0, 1024, 512), geom.Vec{}, 5, 5)}}
	if err := mapfile.KeepGround(dir, 3, 0, 0, far); err != nil {
		t.Fatal(err)
	}
	var lines []mapfile.LinePiece
	for x := float32(0); x < 1024; x += 128 {
		lines = append(lines,
			mapfile.LinePiece{From: geom.NewVec(x, 384), To: geom.NewVec(x+128, 384),
				Heights: [2]float32{10, 10}, Half: 3.5, Rank: 3},
			mapfile.LinePiece{From: geom.NewVec(x, 128), To: geom.NewVec(x+128, 128),
				Heights: [2]float32{10, 10}, Half: 0.5, Rank: 1})
	}
	if err := mapfile.KeepLines(dir, 3, 0, 0, lines); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [1024, 512]\ntiles: {side: 256, tiers: [0, 3], board: {rules: 7}, " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: {3: 4}}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mapfile.KeepLined(dir, "level.yaml"); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// TestAMappedRoadIsDrawnFromAfarNoThinnerThanItsRanksFloor draws a level from above at 4 m a
// pixel and ten times as far, its east half from afar and its west half of its own meshes: a
// pixel on the road of the rank 3 over the east differs from the ground's at both, the road
// of the rank 1 there gone at the farther, and no road is drawn over the west.
func TestAMappedRoadIsDrawnFromAfarNoThinnerThanItsRanksFloor(t *testing.T) {
	gputest.Need(t)
	const width, height = 512, 256
	level := linedFarLevel(t)
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	styled := func(p *topography.Plugin) {
		p.WithLines(painter.Lines{Road: white, Ranks: painter.DefaultLines.Ranks})
	}
	at := func(pix []byte, x, y int) [3]int {
		i := 4 * (y*width + x)
		return [3]int{int(pix[i]), int(pix[i+1]), int(pix[i+2])}
	}
	apart := func(a, b [3]int) int {
		d := 0
		for k := range 3 {
			d = max(d, a[k]-b[k], b[k]-a[k])
		}
		return d
	}
	const space = 40960
	// pixels on the road of the rank 3 over the east and the ground beside it, on the road of
	// the rank 1 there, and on the road of the rank 3 over the west and the ground beside it
	for _, c := range []struct {
		zoom              float32
		far, ground, thin [2]int
		west, westGround  [2]int
		thinShown         bool
	}{
		{zoom: 0.25, far: [2]int{200, 96}, ground: [2]int{200, 64}, thin: [2]int{200, 32},
			west: [2]int{50, 96}, westGround: [2]int{50, 64}, thinShown: true},
		{zoom: 0.025, far: [2]int{20, 9}, ground: [2]int{20, 6}, thin: [2]int{20, 3},
			west: [2]int{5, 9}, westGround: [2]int{5, 6}},
	} {
		cam := cameratest.NewFromSpace(space, space, 0,
			geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)))
		cam.ZoomOut(1/c.zoom, 0, 0)
		if z := cam.Zoom(); z < c.zoom*0.99 || z > c.zoom*1.01 {
			t.Fatalf("the camera zoomed to %g, not %g", z, c.zoom)
		}
		pix := meshPicturesOver(t, level, [2]int{space, space}, width, height,
			split{near{cam}, 512}, 4, styled, 1, 0)[0]
		ground := at(pix, c.ground[0], c.ground[1])
		if d := apart(at(pix, c.far[0], c.far[1]), ground); d < 60 {
			t.Errorf("at %g px a metre the road of the rank 3 from afar %v, the ground %v",
				c.zoom, at(pix, c.far[0], c.far[1]), ground)
		}
		if d := apart(at(pix, c.thin[0], c.thin[1]), ground); (d >= 8) != c.thinShown {
			t.Errorf("at %g px a metre the road of the rank 1 from afar %v, the ground %v",
				c.zoom, at(pix, c.thin[0], c.thin[1]), ground)
		}
		westGround := at(pix, c.westGround[0], c.westGround[1])
		t.Logf("at %g px a metre: the rank 3 %v and the rank 1 %v over %v, the west %v over %v",
			c.zoom, at(pix, c.far[0], c.far[1]), at(pix, c.thin[0], c.thin[1]), ground,
			at(pix, c.west[0], c.west[1]), westGround)
		if d := apart(at(pix, c.west[0], c.west[1]), westGround); d > 3 {
			t.Errorf("at %g px a metre a road drawn over a sector drawn of its own: %v, the "+
				"ground %v", c.zoom, at(pix, c.west[0], c.west[1]), westGround)
		}
	}
}

// steppedFarLevel is a level of 1024 x 512 m in tiles of 256, a cell each, drawn from afar
// alone in two steps, tiers 1 and 2: the finer's ground 10 m high over its west tile and the
// band past it alone, the coarser's 30 m high over the east half and the band before it alone
func steppedFarLevel(t *testing.T) *mapfile.File {
	t.Helper()
	return steppedFarLevelIn(t, t.TempDir(), "", nil)
}

// steppedFarLevelIn is steppedFarLevel kept in dir, its steps' tolerances as afar says, those
// it says, and its overview keeping lines where any is given
func steppedFarLevelIn(t *testing.T, dir, afar string, lines []mapfile.LinePiece) *mapfile.File {
	t.Helper()
	square := func(b geom.AABB, height float32) mapfile.GroundMesh {
		m := mapfile.GroundMesh{Square: b, Finest: 5, Coarsest: 5}
		for _, c := range [4]geom.Vec{b.TopLeft, geom.NewVec(b.BottomRight.X, b.TopLeft.Y),
			geom.NewVec(b.TopLeft.X, b.BottomRight.Y), b.BottomRight} {
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: c, Height: height,
				Up: [3]float32{0, 0, 1}, Kind: 1}, geom.Vec{}, 0, heightStep)
			if !ok {
				t.Fatal("a corner the mesh cannot tell")
			}
			m.Vertices = append(m.Vertices, w[:]...)
		}
		m.Indices = []uint32{0, 1, 2, 1, 3, 2}
		return m
	}
	for row := range 2 {
		for col := range 4 {
			x, y := float32(256*col), float32(256*row)
			b := geom.NewAABB(geom.NewVec(x, y), geom.NewVec(x+256, y+256))
			ring := []mapfile.Corner{{At: b.TopLeft}, {At: geom.NewVec(x+256, y)},
				{At: b.BottomRight}, {At: geom.NewVec(x, y+256)}}
			cells := []mapfile.Cell{{ID: uint32(row*4 + col), Kind: 17,
				Anchor: geom.NewVec(x+1, y+1), Middle: geom.NewVec(x+128, y+128), Height: 10,
				Box: b, Rings: [][]mapfile.Corner{ring}}}
			if err := mapfile.KeepCells(dir, col, row, 7, cells); err != nil {
				t.Fatal(err)
			}
		}
	}
	fine := square(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(528, 512)), 10)
	fine.Square = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 512))
	g := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{fine}}
	if err := mapfile.KeepGround(dir, 1, 0, 0, g); err != nil {
		t.Fatal(err)
	}
	coarse := &mapfile.Ground{Step: heightStep, Meshes: []mapfile.GroundMesh{
		square(geom.NewAABB(geom.NewVec(496, 0), geom.NewVec(1024, 512)), 30)}}
	if err := mapfile.KeepGround(dir, 2, 0, 0, coarse); err != nil {
		t.Fatal(err)
	}
	if afar == "" {
		afar = "{1: 2, 2: 4}"
	}
	tiers := "[0]"
	if lines != nil {
		tiers = "[0, 3]"
		if err := mapfile.KeepLines(dir, 3, 0, 0, lines); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [1024, 512]\ntiles: {side: 256, tiers: " + tiers + ", board: {rules: 7}, " +
		"ground: {format: 4, tolerances: {L2: 0.25, L4: 2, L5: 4}, afar: " + afar + "}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if lines != nil {
		if err := mapfile.KeepLined(dir, "level.yaml"); err != nil {
			t.Fatal(err)
		}
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return level
}

// a camera from above seeing the sectors west of x at a scale asking for the first step from
// afar and the rest at one asking for the second
type twoSteps struct {
	near
	x float32
}

func (s twoSteps) ScaleAt(x, _, _ float32) float32 {
	if x < s.x {
		return 0.04
	}
	return 0.02
}

func (s twoSteps) Observers(each func(camera.Camera)) { each(s) }

// TestTwoStepsFromAfarMeetWithNoHole draws a level from afar from above, its west half in the
// finer step and its east in the coarser, each step's ground over its half alone: every pixel
// along a row across where they meet is the ground's, the finer step drawn joined as it was
// drawn of its tile's own mesh.
func TestTwoStepsFromAfarMeetWithNoHole(t *testing.T) {
	gputest.Need(t)
	const width, height = 512, 256
	const space = 40960
	cam := cameratest.NewFromSpace(space, space, 0,
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)))
	cam.ZoomOut(2, 0, 0)
	// the finer step drawn of its tile's own mesh first, joined once it has stood 30 frames
	pictures := meshPicturesOver(t, steppedFarLevel(t), [2]int{space, space}, width, height,
		twoSteps{near{cam}, 512}, 1, func(*topography.Plugin) {}, 40, 0)
	pix := pictures[0]
	if !slices.Equal(pix, pictures[len(pictures)-1]) {
		t.Error("the finer step drawn joined otherwise than of its tile's own mesh")
	}
	at := func(x, y int) [4]int {
		i := 4 * (y*width + x)
		return [4]int{int(pix[i]), int(pix[i+1]), int(pix[i+2]), int(pix[i+3])}
	}
	like := func(a, b [4]int) bool {
		for k := range 4 {
			if d := a[k] - b[k]; d > 6 || d < -6 {
				return false
			}
		}
		return true
	}
	west, east := at(100, 128), at(400, 128)
	if !like(west, east) || west[3] != 255 {
		t.Fatalf("the finer step %v west, the coarser %v east", west, east)
	}
	for x := 160; x < 360; x++ {
		if got := at(x, 128); !like(got, west) {
			t.Fatalf("the pixel at %d 128 %v, the ground's %v", x, got, west)
		}
	}
}

// TestALineFromAfarIsDrawnWholeOverACoarserStep draws a road from afar, its heights the finer
// step's, along a level whose east half is drawn in a coarser step 20 m higher: from above the
// picture is the same whether the coarser step may lie 27 m off the finer or 4 (no pixel a
// vertical metre moves, none widened); tilted, and from as low an eye as the camera allows, the
// road leaves no column of its run undrawn where the coarser step may lie far enough off.
func TestALineFromAfarIsDrawnWholeOverACoarserStep(t *testing.T) {
	gputest.Need(t)
	const width, height = 512, 256
	const space = 40960
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	styled := func(p *topography.Plugin) {
		p.WithLines(painter.Lines{Road: white, Ranks: painter.DefaultLines.Ranks})
	}
	var road []mapfile.LinePiece
	for x := float32(0); x < 1024; x += 128 {
		road = append(road, mapfile.LinePiece{From: geom.NewVec(x, 256),
			To: geom.NewVec(x+128, 256), Heights: [2]float32{10, 10}, Half: 3.5, Rank: 3})
	}
	picture := func(afar string, cam camera.Camera) []byte {
		level := steppedFarLevelIn(t, t.TempDir(), afar, road)
		return meshPicturesOver(t, level, [2]int{space, space}, width, height,
			twoSteps{near{cam}, 512}, 1, styled, 1, 0)[0]
	}
	above := func() camera.Camera {
		cam := cameratest.NewFromSpace(space, space, 0,
			geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)))
		cam.ZoomOut(2, 0, 0)
		return cam
	}
	far, near := picture("{1: 2, 2: 25}", above()), picture("{1: 2, 2: 2}", above())
	if !slices.Equal(far, near) {
		t.Error("from above, the road drawn otherwise as the coarser step may lie farther off")
	}
	tilted := func(angle float32) camera.Camera {
		cam := cameratest.NewFromAbove(space, space)
		cam.SetViewport(width, height)
		cam.CenterOn(512, 256, 10)
		cam.ZoomOut(2, 512, 256)
		if !cameratest.Tilt(cam, angle) {
			t.Fatal("the camera does not tilt")
		}
		return cam
	}
	for _, angle := range []float32{-0.5, -10} {
		pix := picture("{1: 2, 2: 25}", tilted(angle))
		first, last, columns := width, -1, map[int]bool{}
		for y := range height {
			for x := range width {
				if i := 4 * (y*width + x); pix[i] > 150 && pix[i+1] > 150 {
					first, last, columns[x] = min(first, x), max(last, x), true
				}
			}
		}
		if last-first < width/2 {
			t.Fatalf("tilted by %g the road drawn from %d to %d alone", angle, first, last)
		}
		for x := first; x <= last; x++ {
			if !columns[x] {
				t.Errorf("tilted by %g the road leaves the column %d undrawn", angle, x)
				break
			}
		}
	}
}
