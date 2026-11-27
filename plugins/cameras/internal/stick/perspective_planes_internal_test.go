package stick

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	contract "github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/uid"
)

// the island demo's world: 68.6 by 38.4 km in sectors of 256 m, its ground up to 1862 m, the
// Earth's curve sinking what lies far off, its camera opening over Funchal
const (
	islandW    = 68_608
	islandH    = 38_400
	islandSide = 256
	islandTop  = 1862
	islandBend = 6.8e-8
	funchalX   = 39_150
	funchalY   = 30_560
)

// its ladder: a metre in 6 pixels the standard scale exact, in 2.5 L3, in 0.6 L4, L5 past 4096
var islandLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{0, 0, 6, 2.5, 0.6, 0},
	Rings:  [lod.Levels - 1]float32{lod.L4: 4096},
}

// the visibility test the planes replaced: the box's corners over the layer's heights drawn, one
// behind the eye thrown far off the screen the way it lies, and the rectangle round them meeting
// the screen
func cornersVisible(c *perspCamera, box contract.AABB) bool {
	low, high := c.layer()
	minX, minY, maxX, maxY := c.rect(box.TopLeft.X, box.TopLeft.Y, box.BottomRight.X,
		box.BottomRight.Y, low, high)
	return maxX > 0 && minX < c.viewportSize.X && maxY > 0 && minY < c.viewportSize.Y
}

// c seeing as the corners did
type cornered struct{ *perspCamera }

func (k cornered) Visible(box contract.AABB) bool { return cornersVisible(k.perspCamera, box) }

// whether box lies behind c's eye: its middle on the layer's low ground behind the near plane
func behindEye(c *perspCamera, box contract.AABB) bool {
	low, _ := c.layer()
	_, _, ahead := c.proj.view((box.TopLeft.X+box.BottomRight.X)/2,
		(box.TopLeft.Y+box.BottomRight.Y)/2, low)
	return ahead < c.proj.near
}

// a pose of the island's camera: over Funchal at zoom, pitched and turned, or riding a walker
// there at a walker's eye
type islandPose struct {
	heading, pitch, zoom float32
	riding               bool
}

func (p islandPose) camera() *perspCamera {
	o := optics{Cell: 10, HeightUnit: 1}.withDefaults()
	c := newPerspCamera(o, p.heading, p.pitch, 0, geom.NewVec(islandW, islandH),
		geom.NewAABBAt(geom.NewVec(0, 0), 1280, 800), nil,
		func() (float32, float32) { return 0, islandTop })
	c.bend = islandBend
	if p.riding {
		c.enterInside([3]float32{funchalX, funchalY, 1.7}, p.heading, 0)
		c.pitch = p.pitch
		c.look()
		return c
	}
	c.CenterOn(funchalX, funchalY, 0)
	c.ZoomIn(p.zoom/c.Zoom(), 640, 400)
	return c
}

// the levels cam holds the sectors at from Omitted, as the world's supervisor does, a sector the
// picture shows none of (shown on the sector grown by half a sector) no finer than Strategic but
// the viewpoint's and the eight round it; then graded as it grades them
func heldAndGraded(cam contract.Camera, grid *sector.Grid,
	shown func(contract.AABB) bool) (raw, graded []lod.Level) {
	ladder := islandLadder.Widened(contract.SightOf(cam))
	margin := grid.Side() / 2
	x, y, ok := contract.Viewpoint(cam)
	round := map[int]bool{}
	if ok {
		home := grid.Of(x, y)
		round[home] = true
		grid.Neighbours(home, func(j int) { round[j] = true })
	}
	raw = make([]lod.Level, grid.Len())
	m := geom.NewVec(margin, margin)
	for i := range raw {
		nx, ny, dist := grid.Nearest(i, x, y)
		level := ladder.Hold(lod.Omitted, contract.ScaleShown(cam, nx, ny, 0), dist, margin)
		box := grid.Box(i)
		if level < lod.Strategic && !round[i] &&
			!shown(geom.NewAABB(box.TopLeft.Sub(m), box.BottomRight.Add(m))) {
			level = lod.Strategic
		}
		raw[i] = level
	}
	graded = append([]lod.Level(nil), raw...)
	for k := lod.L0; k+1 < lod.Omitted; k++ {
		for i, l := range graded {
			if l != k {
				continue
			}
			grid.Neighbours(i, func(j int) {
				if l := graded[j]; l > k+1 && l < lod.Omitted {
					graded[j] = k + 1
				}
			})
		}
	}
	return raw, graded
}

// whether sector i lies within six sectors of one listed: as far as the grading's lifts reach
func nearListed(grid *sector.Grid, i int, listed map[int]bool) bool {
	cols := grid.Cols()
	for j := range listed {
		dx, dy := i%cols-j%cols, i/cols-j/cols
		if max(dx, -dx, dy, -dy) <= int(lod.Omitted) {
			return true
		}
	}
	return false
}

func TestPerspCamera_TheSidePlanesShowWhatTheCornersShowedButBehindTheEye(t *testing.T) {
	grid := sector.NewGrid(islandW, islandH, false, false, islandSide)
	space, err := aabbworld.NewSpace(aabbworld.Config{Width: islandW, Height: islandH,
		BucketSize: islandSide})
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(7, 11))
	items := make([]aabbworld.Item, 3000)
	for i := range items {
		at := geom.NewVec(funchalX-8000+rng.Float32()*16000, funchalY-8000+rng.Float32()*8000)
		items[i] = aabbworld.Item{ID: uid.UID64(i + 1), Box: space.WrapAABB(geom.NewAABBAt(at,
			2, 2))}
	}
	space.Rebuild(items)
	levels := make([]lod.Level, grid.Len())
	for i := range levels {
		levels[i] = lod.L5
	}
	sectors := levelled{grid, levels}
	m := geom.NewVec(grid.Side()/2, grid.Side()/2)
	var poses []islandPose
	for h := range 8 {
		heading := float32(h) * math.Pi / 4
		for _, pitch := range []float32{1.3, 0.9, math.Pi / 6} {
			poses = append(poses, islandPose{heading: heading, pitch: pitch, zoom: 24})
		}
		poses = append(poses, islandPose{heading: heading, pitch: math.Pi / 6, zoom: 4})
		for _, pitch := range []float32{0, -0.2, 0.2} {
			poses = append(poses, islandPose{heading: heading, pitch: pitch, riding: true})
		}
	}
	for _, pose := range poses {
		c := pose.camera()
		// listed: the sectors the corners showed and the planes do not, the box or the box
		// grown by half a sector the supervisor asks of
		listed := map[int]bool{}
		for i := range grid.Len() {
			box := grid.Box(i)
			grown := geom.NewAABB(box.TopLeft.Sub(m), box.BottomRight.Add(m))
			for _, b := range []contract.AABB{box, grown} {
				planes, corners := c.Visible(b), cornersVisible(c, b)
				if planes && !corners {
					t.Fatalf("%+v: the planes show %v, the corners did not", pose, b)
				}
				if corners && !planes {
					if !behindEye(c, b) {
						t.Fatalf("%+v: the corners showed %v, the planes do not, and it lies "+
							"before the eye", pose, b)
					}
					listed[i] = true
				}
			}
		}
		rawOld, gradedOld := heldAndGraded(cornered{c}, grid, cornered{c}.Visible)
		rawNew, gradedNew := heldAndGraded(c, grid, c.Visible)
		lifted := 0
		for i := range rawOld {
			if rawOld[i] != rawNew[i] && !listed[i] {
				t.Fatalf("%+v: sector %d held at L%d, before at L%d, though both tests show it",
					pose, i, rawNew[i], rawOld[i])
			}
			if gradedOld[i] != gradedNew[i] && !listed[i] {
				if !nearListed(grid, i, listed) {
					t.Fatalf("%+v: sector %d graded at L%d, before at L%d, far from any listed",
						pose, i, gradedNew[i], gradedOld[i])
				}
				lifted++
			}
		}
		// the view the world keeps: through the reach and the planes as through every sector and
		// the corners, but the listed
		before, _ := seenEverySector(cornered{c}, sectors, space)
		v := view.NewSeen(c, sectors)
		views := []*view.View{v}
		view.NewSystem(space, &views, islandW, islandH).Update(nil, time.Second/60)
		got := make([]lod.Level, len(before))
		for i := range got {
			got[i] = lod.Omitted
		}
		v.Sectors(func(i int, _ geom.AABB, level lod.Level) { got[i] = level })
		seen := 0
		for i := range got {
			if got[i] != before[i] && !listed[i] {
				t.Fatalf("%+v: sector %d seen at L%d, before at L%d", pose, i, got[i], before[i])
			}
			if got[i] != lod.Omitted {
				seen++
			}
		}
		if testing.Verbose() {
			t.Logf("%+v: %d seen, %d listed behind the eye, %d lifted round them", pose, seen,
				len(listed), lifted)
		}
	}
}
