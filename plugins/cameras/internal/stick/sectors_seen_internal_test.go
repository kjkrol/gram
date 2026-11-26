package stick

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	contract "github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras/internal/topdown"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/uid"
)

// a world's sectors as its view takes them, each at a level of its own
type levelled struct {
	grid   *sector.Grid
	levels []lod.Level
}

func (s levelled) Len() int                                 { return s.grid.Len() }
func (s levelled) Cols() int                                { return s.grid.Cols() }
func (s levelled) Box(i int) geom.AABB                      { return s.grid.Box(i) }
func (s levelled) Of(x, y float32) int                      { return s.grid.Of(x, y) }
func (s levelled) Level(_ contract.Camera, i int) lod.Level { return s.levels[i] }
func (levelled) Ladder() lod.Ladder                         { return lod.Ladder{} }

// the view's sectors seen the way it found them before it asked a camera's reach: every sector
// asked of its level, then of the camera
func seenEverySector(
	cam contract.Camera,
	sectors view.Sectors,
	space *aabbworld.Space,
) ([]lod.Level, *view.EntitySet) {
	levels := make([]lod.Level, sectors.Len())
	var in view.EntitySet
	bounds := cam.Bounds()
	cfg := space.Config
	wx, wy := float32(cfg.Width), float32(cfg.Height)
	shift := contract.LevelShiftOf(cam)
	for i := range levels {
		levels[i] = lod.Omitted
		level := sectors.Level(cam, i)
		if level > lod.Standard && level < lod.Omitted {
			level += min(shift, lod.Omitted-1-level)
		}
		box := sectors.Box(i)
		if level == lod.Omitted || !cam.Visible(box) {
			continue
		}
		levels[i] = level
		for kx := -1; kx <= 1; kx++ {
			for ky := -1; ky <= 1; ky++ {
				if kx != 0 && !cfg.Edges.WrapsX() || ky != 0 && !cfg.Edges.WrapsY() {
					continue
				}
				by := geom.NewVec(float32(kx)*wx, float32(ky)*wy)
				seen := geom.NewAABB(bounds.TopLeft.Add(by), bounds.BottomRight.Add(by))
				tl := geom.NewVec(max(box.TopLeft.X, seen.TopLeft.X),
					max(box.TopLeft.Y, seen.TopLeft.Y))
				br := geom.NewVec(min(box.BottomRight.X, seen.BottomRight.X),
					min(box.BottomRight.Y, seen.BottomRight.Y))
				if tl.X < br.X && tl.Y < br.Y {
					space.Query(geom.NewAABB(tl, br), aabbworld.AnyCapability, in.Add)
				}
			}
		}
	}
	return levels, &in
}

// a world w by h cut into sectors side a side, at random levels, and n boxes strewn over it
type sectored struct {
	w, h    uint32
	edges   aabbworld.Edges
	sectors levelled
	space   *aabbworld.Space
	ids     []uid.UID64
}

func newSectored(t *testing.T, rng *rand.Rand, w, h uint32, side float32,
	edges aabbworld.Edges, n int) sectored {
	t.Helper()
	space, err := aabbworld.NewSpace(aabbworld.Config{Width: w, Height: h, Edges: edges,
		BucketSize: 64})
	if err != nil {
		t.Fatal(err)
	}
	grid := sector.NewGrid(w, h, edges.WrapsX(), edges.WrapsY(), side)
	levels := make([]lod.Level, grid.Len())
	for i := range levels {
		levels[i] = lod.Level(rng.IntN(int(lod.Levels)))
	}
	s := sectored{w: w, h: h, edges: edges, sectors: levelled{grid, levels}, space: space}
	items := make([]aabbworld.Item, n)
	for i := range items {
		id := uid.UID64(i + 1)
		at := geom.NewVec(rng.Float32()*float32(w), rng.Float32()*float32(h))
		items[i] = aabbworld.Item{ID: id, Box: space.WrapAABB(geom.NewAABBAt(at,
			1+rng.Float32()*20, 1+rng.Float32()*20))}
		s.ids = append(s.ids, id)
	}
	space.Rebuild(items)
	return s
}

// has the view the world keeps of cam see what the old way saw: the same sectors at the same
// levels and the same entities in them
func (s sectored) check(t *testing.T, name string, cam contract.Camera) {
	t.Helper()
	want, in := seenEverySector(cam, s.sectors, s.space)
	v := view.NewSeen(cam, s.sectors)
	views := []*view.View{v}
	view.NewSystem(s.space, &views, s.w, s.h).Update(nil, time.Second/60)
	got := make([]lod.Level, len(want))
	for i := range got {
		got[i] = lod.Omitted
	}
	v.Sectors(func(i int, _ geom.AABB, level lod.Level) { got[i] = level })
	shown := 0
	for i := range want {
		if want[i] != lod.Omitted {
			shown++
		}
		if got[i] != want[i] {
			t.Errorf("%s: sector %d (%v) seen at L%d, the old way at L%d", name, i,
				s.sectors.Box(i), got[i], want[i])
			return
		}
	}
	for _, id := range s.ids {
		if v.Contains(id) != in.Has(id) {
			t.Errorf("%s: entity %v in view %v, the old way %v", name, id, v.Contains(id),
				in.Has(id))
			return
		}
	}
	if testing.Verbose() {
		t.Logf("%s: %d sectors seen of %d, %d entities", name, shown, len(want), in.Len())
	}
}

// a relief camera over s in one of the poses a game puts it in, the frame budget's shift and the
// extent of its ground at random
func (s sectored) relief(rng *rand.Rand, pose string) (*viewCamera, string) {
	start := FromAbove
	if pose == "isometric" {
		start = Isometrically
	}
	top := []float32{0, 0, 40, 600}[rng.IntN(4)]
	cam := newCamera(testOptics, start, s.w, s.h, 0, contract.Config{}, 0, true,
		func(x, y float32) float32 { return 0 }, func() (float32, float32) { return 0, top }, 0)
	size := [][2]float32{{400, 300}, {1280, 800}, {200, 700}}[rng.IntN(3)]
	cam.SetViewport(size[0], size[1])
	x, y := rng.Float32()*float32(s.w), rng.Float32()*float32(s.h)
	cam.CenterOn(x, y, 0)
	zoom := float32(math.Exp2(rng.Float64()*16 - 10))
	cam.ZoomIn(zoom/cam.Zoom(), x, y)
	switch pose {
	case "turned":
		cam.Turn(rng.Float32() * 2 * math.Pi)
	case "tilted", "perspective":
		cam.Turn(rng.Float32() * 2 * math.Pi)
		cam.Tilt(-rng.Float32() * 1.4)
	case "turned an eighth":
		cam.Turn(float32(rng.IntN(8)) * eighth)
	}
	if pose == "perspective" {
		cam.next()
		cam.Tilt(rng.Float32()*0.8 - 0.4)
	}
	if pose == "riding" {
		eye := [3]float32{rng.Float32() * float32(s.w), rng.Float32() * float32(s.h), 2}
		cam.enterInside(eye, rng.Float32()*2*math.Pi, 0)
		cam.Tilt(rng.Float32()*0.6 - 0.3)
	}
	shift := lod.Level(rng.IntN(3))
	cam.SetLevelShift(shift)
	return cam, fmt.Sprintf("%s %vx%v at (%.0f, %.0f) zoom %.4g top %v shift %d",
		pose, size[0], size[1], x, y, cam.Zoom(), top, shift)
}

func TestSectorsSeen_TheSameForEveryCameraAsEverySectorAsked(t *testing.T) {
	rng := rand.New(rand.NewPCG(12, 8))
	for _, world := range []struct {
		w, h uint32
		side float32
	}{
		{640, 640, 48},
		{1000, 700, 64},
		{3000, 2000, 1000},
		{4096, 4096, 256},
		{68608, 38400, 256},
	} {
		s := newSectored(t, rng, world.w, world.h, world.side, 0, 300)
		of := fmt.Sprintf("%dx%d by %v", world.w, world.h, world.side)
		for _, pose := range []string{"from above", "isometric", "turned", "turned an eighth",
			"tilted", "perspective", "riding"} {
			for range 12 {
				cam, name := s.relief(rng, pose)
				s.check(t, of+": "+name, cam)
			}
		}
		for range 12 {
			x0, y0 := rng.Float32()*float32(world.w), rng.Float32()*float32(world.h)
			win := geom.NewAABBAt(geom.NewVec(x0, y0), 1+rng.Float32()*float32(world.w),
				1+rng.Float32()*float32(world.h))
			cam := topdown.NewFromSpace(world.w, world.h, 0, win)
			cam.(contract.Shifted).SetLevelShift(lod.Level(rng.IntN(3)))
			s.check(t, fmt.Sprintf("%s: from above, the window %v", of, cam.Bounds()), cam)
		}
		torus := newSectored(t, rng, world.w, world.h, world.side, aabbworld.Torus, 300)
		for k := range 16 {
			// windows across a seam, and one nearly the world's own, whose left edge's sector a
			// camera on a torus does not show
			x0, y0 := rng.Float32()*float32(world.w), rng.Float32()*float32(world.h)
			ww, wh := 1+rng.Float32()*float32(world.w)/2, 1+rng.Float32()*float32(world.h)/2
			if k%4 == 0 {
				ww, wh = float32(world.w)*0.97, float32(world.h)*0.97
			}
			cam := topdown.NewFromSpace(world.w, world.h, aabbworld.Torus,
				geom.NewAABBAt(geom.NewVec(x0, y0), ww, wh))
			torus.check(t, fmt.Sprintf("%s on a torus: the window %v", of, cam.Bounds()), cam)
		}
	}
}

// whether box meets reach, or a copy of it a world away where the world wraps
func meetsReach(box, reach geom.AABB, w, h float32, edges aabbworld.Edges) bool {
	for kx := -1; kx <= 1; kx++ {
		for ky := -1; ky <= 1; ky++ {
			if kx != 0 && !edges.WrapsX() || ky != 0 && !edges.WrapsY() {
				continue
			}
			x, y := float32(kx)*w, float32(ky)*h
			if box.BottomRight.X >= reach.TopLeft.X+x && box.TopLeft.X <= reach.BottomRight.X+x &&
				box.BottomRight.Y >= reach.TopLeft.Y+y && box.TopLeft.Y <= reach.BottomRight.Y+y {
				return true
			}
		}
	}
	return false
}

// has cam keep its reach: every box of the world Visible shows meets it, and of a row of boxes
// side by side in a world that does not wrap it shows one run
func keepsReach(t *testing.T, rng *rand.Rand, name string, cam contract.Camera, w, h uint32,
	edges aabbworld.Edges) {
	t.Helper()
	side := float32(w) / []float32{7, 50, 300, 2000}[rng.IntN(4)]
	reach, ok := contract.ReachOf(cam, side, side)
	if !ok {
		t.Fatalf("%s tells no reach", name)
	}
	for range 2000 {
		bw := min(side*(0.1+0.9*rng.Float32()), float32(w))
		bh := min(side*(0.1+0.9*rng.Float32()), float32(h))
		x, y := rng.Float32()*(float32(w)-bw), rng.Float32()*(float32(h)-bh)
		box := geom.NewAABBAt(geom.NewVec(x, y), bw, bh)
		if cam.Visible(box) && !meetsReach(box, reach, float32(w), float32(h), edges) {
			t.Fatalf("%s shows %v off its reach %v", name, box, reach)
		}
	}
	if edges.WrapsX() || edges.WrapsY() {
		return
	}
	for range 200 {
		y := rng.Float32() * max(float32(h)-side, 0)
		runs, was := 0, false
		for j := range int(f32.Ceil(float32(w) / side)) {
			x := float32(j) * side
			shown := cam.Visible(geom.NewAABB(geom.NewVec(x, y),
				geom.NewVec(min(x+side, float32(w)), min(y+side, float32(h)))))
			if shown && !was {
				runs++
			}
			was = shown
		}
		if runs > 1 {
			t.Fatalf("%s shows %d runs of a row of boxes %v a side at %v", name, runs, side, y)
		}
	}
}

func TestReaching_HoldsEveryBoxShown(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 9))
	for _, world := range [][2]uint32{{640, 640}, {4096, 2048}, {68608, 38400}} {
		s := sectored{w: world[0], h: world[1]}
		for _, pose := range []string{"from above", "isometric", "turned", "turned an eighth",
			"tilted"} {
			for range 8 {
				cam, name := s.relief(rng, pose)
				keepsReach(t, rng, name, cam, s.w, s.h, 0)
			}
		}
		for _, edges := range []aabbworld.Edges{0, aabbworld.Torus} {
			for range 8 {
				x0, y0 := rng.Float32()*float32(s.w), rng.Float32()*float32(s.h)
				win := geom.NewAABBAt(geom.NewVec(x0, y0), 1+rng.Float32()*float32(s.w),
					1+rng.Float32()*float32(s.h))
				cam := topdown.NewFromSpace(s.w, s.h, edges, win)
				keepsReach(t, rng, fmt.Sprintf("from above over %v, the window %v", world,
					cam.Bounds()), cam, s.w, s.h, edges)
			}
		}
	}
}

func TestReaching_NoneInPerspective(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	s := sectored{w: 4096, h: 4096}
	for _, pose := range []string{"perspective", "riding"} {
		cam, name := s.relief(rng, pose)
		if _, ok := contract.ReachOf(cam, 256, 256); ok {
			t.Errorf("%s tells a reach: its Visible shows boxes past its far and behind its eye",
				name)
		}
	}
}
