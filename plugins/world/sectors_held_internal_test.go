package world

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// the island demo's world, 68.6 by 38.4 km in sectors of 256 m, and its ladder: a metre in 6
// pixels the standard scale exact, in 2.5 L3, in 0.6 L4, L5 past 4096
const (
	islandW    = 68_608
	islandH    = 38_400
	islandSide = 256
)

var islandLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{0, 0, 6, 2.5, 0.6, 0},
	Rings:  [lod.Levels - 1]float32{lod.L4: 4096},
}

// a supervisor of the island's sectors, its observers' cameras those of w
func islandSectors(w *watchers) *sectors {
	s := &sectors{grid: sector.NewGrid(islandW, islandH, false, false, islandSide),
		ladder: islandLadder, observers: []sector.Observers{w}, unobserved: lod.L4}
	s.gather = func(cam camera.Camera) { s.cams = append(s.cams, cam) }
	return s
}

func TestSectors_KeepARowWhoseCameraShowsTheSameAsHoldingItAgainWould(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 2))
	// two observers as a split screen has them, one switched to the perspective
	above, persp := cameratest.NewFromAbove(islandW, islandH), cameratest.NewFromAbove(islandW,
		islandH)
	cameratest.Switch(persp)
	cams := []camera.Camera{above, persp}
	for _, cam := range cams {
		cam.SetViewport(1280, 800)
		cam.CenterOn(39_150, 30_560, 0)
	}
	w := &watchers{cams: cams}
	kept, held := islandSectors(w), islandSectors(w)
	still := 0
	for step := range 400 {
		cam := cams[rng.IntN(len(cams))]
		switch rng.IntN(10) {
		case 0:
			cam.CenterOn(rng.Float32()*islandW, rng.Float32()*islandH, 0)
		case 1:
			x, y := cam.ToScreen(39_150, 30_560)
			cam.ZoomIn(float32(math.Exp2(rng.Float64()*4-2)), x, y)
		case 2:
			cameratest.Turn(cam, rng.Float32()-0.5)
		case 3:
			cameratest.Tilt(cam, rng.Float32()-0.5)
		case 4:
			cam.(interface{ See(factor float32) }).See(float32(math.Exp2(rng.Float64() - 0.5)))
		case 5:
			cam.SetViewport(float32(400+rng.IntN(1200)), float32(300+rng.IntN(700)))
		case 6:
			// the observers in the other order
			w.cams[0], w.cams[1] = w.cams[1], w.cams[0]
		default:
			still++
		}
		kept.observe()
		clear(held.held)
		held.observe()
		if kept.lifts != held.lifts || kept.finest != held.finest {
			t.Fatalf("step %d: %d lifted, the finest L%d; held again %d, L%d", step, kept.lifts,
				kept.finest, held.lifts, held.finest)
		}
		for j := range kept.cams {
			for i := range kept.raw[j] {
				if kept.raw[j][i] != held.raw[j][i] || kept.graded[j][i] != held.graded[j][i] {
					t.Fatalf("step %d: observer %d holds sector %d at L%d graded L%d; held "+
						"again L%d graded L%d", step, j, i, kept.raw[j][i], kept.graded[j][i],
						held.raw[j][i], held.graded[j][i])
				}
			}
		}
	}
	if still < 100 {
		t.Fatalf("%d steps with the cameras still, want a hundred and more", still)
	}
}

func TestSectors_HoldTheViewpointsSectorAndTheEightRoundFineWhereverThePerspectiveLooks(
	t *testing.T) {
	cam := cameratest.NewFromAbove(islandW, islandH)
	cameratest.Switch(cam)
	cam.SetViewport(1280, 800)
	cam.CenterOn(39_150, 30_560, 0)
	x, y := cam.ToScreen(39_150, 30_560)
	cam.ZoomIn(8/cam.Zoom(), x, y)
	s := islandSectors(&watchers{cams: []camera.Camera{cam}})
	for range 16 {
		cameratest.Turn(cam, math.Pi/8)
		s.observe()
		vx, vy, _ := camera.Viewpoint(cam)
		home := s.grid.Of(vx, vy)
		round := []int{home}
		s.grid.Neighbours(home, func(j int) { round = append(round, j) })
		for _, i := range round {
			if s.raw[0][i] >= lod.Strategic {
				t.Fatalf("turned to %v: sector %d round the viewpoint held at L%d, want finer "+
					"than Strategic", cam.(interface{ Heading() float32 }).Heading(), i,
					s.raw[0][i])
			}
		}
	}
}
