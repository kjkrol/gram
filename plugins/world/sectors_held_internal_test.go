package world

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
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
	above, persp := cameratest.NewFromAbove(islandW, islandH),
		cameratest.NewWithPerspective(islandW, islandH)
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
	cam := cameratest.NewWithPerspective(islandW, islandH)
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

// a camera walked along a path: its foot, the way it goes a step, and a rider's heading
type walker struct {
	cam     camera.Camera
	x, y    float32
	vx, vy  float32
	rider   bool
	heading float32
}

func (k *walker) put() {
	if k.rider {
		cameratest.Inside(k.cam, [3]float32{k.x, k.y, 1.7}, k.heading)
		return
	}
	k.cam.CenterOn(k.x, k.y, 0)
}

// a pace a step: a pixel at 24 pixels a metre, a walk, a run, a car, a jump across a ring
func (k *walker) pace(rng *rand.Rand) {
	paces := []float32{0, 1.0 / 24, 1.4, 6, 30, 300}
	v, a := paces[rng.IntN(len(paces))], rng.Float64()*2*math.Pi
	k.vx, k.vy = v*float32(math.Cos(a)), v*float32(math.Sin(a))
	k.heading = float32(a)
}

func TestSectors_HoldAgainWhatAMoveMayChangeAsHoldingTheWholeRowWould(t *testing.T) {
	for _, torus := range []bool{false, true} {
		rng := rand.New(rand.NewPCG(9, 3))
		w, h := uint32(islandW), uint32(islandH)
		ladder := islandLadder
		var walkers []*walker
		if torus {
			// a world wrapping both ways seen from above, seeing 6 km, rings at 1.5 and 3 km
			w, h = 24_576, 16_384
			ladder.Sight = 6000
			ladder.Rings[lod.L2], ladder.Rings[lod.L3] = 1500, 3000
			for range 2 {
				walkers = append(walkers, &walker{cam: cameratest.NewFromSpace(w, h,
					aabbworld.Torus)})
			}
		} else {
			// a split screen of four: from above, turned and tilted, in perspective, riding
			for k := range 4 {
				cam := cameratest.NewWithPerspective(w, h)
				switch k {
				case 1:
					cameratest.Turn(cam, math.Pi/4)
					cameratest.Tilt(cam, -0.7)
				case 2, 3:
					cameratest.Switch(cam)
				}
				walkers = append(walkers, &walker{cam: cam, rider: k == 3})
			}
		}
		var cams []camera.Camera
		for _, k := range walkers {
			k.cam.SetViewport(1280, 800)
			k.x, k.y = rng.Float32()*float32(w), rng.Float32()*float32(h)
			k.put()
			sx, sy := k.cam.ToScreen(k.x, k.y)
			k.cam.ZoomIn(24/k.cam.Zoom(), sx, sy)
			k.pace(rng)
			cams = append(cams, k.cam)
		}
		obs := &watchers{cams: cams}
		supervisor := func() *sectors {
			s := &sectors{grid: sector.NewGrid(w, h, torus, torus, islandSide), ladder: ladder,
				observers: []sector.Observers{obs}, unobserved: lod.L4}
			s.gather = func(cam camera.Camera) { s.cams = append(s.cams, cam) }
			s.keen = make([]lod.Level, s.grid.Len())
			for i := range s.keen {
				s.keen[i] = lod.Omitted
			}
			return s
		}
		kept, held := supervisor(), supervisor()
		moved, kept0 := 0, 0
		for step := range 700 {
			for _, k := range walkers {
				switch r := rng.IntN(60); {
				case r < 3:
					k.pace(rng)
				case r < 5:
					k.vx, k.vy = -k.vx, -k.vy
				case r < 7:
					k.vx, k.vy = 0, 0
				case r < 9 && !k.rider:
					sx, sy := k.cam.ToScreen(k.x, k.y)
					k.cam.ZoomIn(float32(math.Exp2(rng.Float64()*2-1)), sx, sy)
				case r < 11 && !k.rider:
					cameratest.Turn(k.cam, rng.Float32()-0.5)
					cameratest.Tilt(k.cam, (rng.Float32()-0.5)/2)
				case r < 12:
					k.cam.(interface{ See(factor float32) }).See(
						float32(math.Exp2(rng.Float64() - 0.5)))
				case r < 13:
					k.cam.SetViewport(float32(400+rng.IntN(1200)), float32(300+rng.IntN(700)))
				case r < 14:
					k.x, k.y = rng.Float32()*float32(w), rng.Float32()*float32(h)
				}
				if k.rider && rng.IntN(4) == 0 {
					// a rider turning as it goes
					k.heading += (rng.Float32() - 0.5) / 4
				}
				k.x, k.y = k.x+k.vx, k.y+k.vy
				k.put()
			}
			switch rng.IntN(40) {
			case 0:
				obs.cams[0], obs.cams[1] = obs.cams[1], obs.cams[0]
			case 1, 2:
				// a Keen entity coming to a sector, or going
				i := rng.IntN(kept.grid.Len())
				l := lod.Level(rng.IntN(int(lod.Levels)))
				kept.keen[i], held.keen[i] = l, l
			}
			before := make([]float64, len(kept.held))
			for j := range kept.held {
				before[j] = kept.held[j].travel
			}
			kept.observe()
			clear(held.held)
			held.observe()
			for j := range before {
				switch {
				case kept.held[j].travel > before[j]:
					moved++
				case kept.held[j].travel == before[j] && kept.held[j].travel > 0:
					kept0++
				}
			}
			if kept.lifts != held.lifts || kept.finest != held.finest {
				t.Fatalf("torus %v, step %d: %d lifted, the finest L%d; held again %d, L%d",
					torus, step, kept.lifts, kept.finest, held.lifts, held.finest)
			}
			for j := range kept.cams {
				for i := range kept.raw[j] {
					if kept.raw[j][i] != held.raw[j][i] ||
						kept.graded[j][i] != held.graded[j][i] {
						t.Fatalf("torus %v, step %d: observer %d holds sector %d at L%d graded "+
							"L%d; held again L%d graded L%d", torus, step, j, i, kept.raw[j][i],
							kept.graded[j][i], held.raw[j][i], held.graded[j][i])
					}
				}
			}
			for i := range kept.keen {
				if a, b := kept.ticked(i), held.ticked(i); a != b {
					t.Fatalf("torus %v, step %d: sector %d ticked at L%d; held again L%d", torus,
						step, i, a, b)
				}
			}
		}
		if moved < 500 {
			t.Fatalf("torus %v: %d rows held again only where they moved, want 500 and more",
				torus, moved)
		}
		if testing.Verbose() {
			t.Logf("torus %v: %d rows held again where they moved, %d kept", torus, moved, kept0)
		}
	}
}

func TestSectors_HoldWhatAPerspectiveShowsOfAPlateauAsTheScaleOnItSays(t *testing.T) {
	const plateau = 1200
	for _, tilt := range []float32{0.3, 0.6} {
		cam := cameratest.NewWithPerspective(islandW, islandH)
		cameratest.Switch(cam)
		cam.SetViewport(1280, 800)
		cam.CenterOn(39_150, 30_560, plateau)
		x, y := cam.ToScreen(39_150, 30_560)
		cam.ZoomIn(6/cam.Zoom(), x, y)
		cameratest.Tilt(cam, tilt)
		s := islandSectors(&watchers{cams: []camera.Camera{cam}})
		s.ground = func(geom.Vec) float32 { return plateau }
		s.observe()
		hd := s.holdOf(cam, nil)
		fine := 0
		for i := range s.grid.Len() {
			round := slices.Contains(s.round, i)
			if !round && !s.shown(cam, i, hd.margin) {
				continue
			}
			nx, ny, dist := s.grid.Nearest(i, hd.x, hd.y)
			want := islandLadder.At(camera.ScaleShown(cam, nx, ny, plateau), dist)
			if s.raw[0][i] != want {
				t.Errorf("tilted %v: sector %d held at L%d, want L%d as the scale on the "+
					"plateau says", tilt, i, s.raw[0][i], want)
			}
			if want < lod.Strategic {
				fine++
			}
		}
		if fine < 9 {
			t.Errorf("tilted %v: %d sectors the plateau shows finer than Strategic, want the "+
				"viewpoint's and the eight round at least", tilt, fine)
		}
	}
}

func TestSectors_KeepARowOverAGroundRisingAndFallingAsHoldingItAgainWould(t *testing.T) {
	const w, h = 8192, 4096
	step := 0
	// a hill a kilometre high rising and falling as the steps go, wandering east
	ground := func(at geom.Vec) float32 {
		d := f32.Hypot(at.X-float32(step%100)*80, at.Y-h/2)
		return max(0, 1000-d/2) * float32(1+math.Sin(float64(step)/5)) / 2
	}
	var cams []camera.Camera
	for k, tilt := range []float32{0.6, 0.2} {
		cam := cameratest.NewWithPerspective(w, h)
		cameratest.Switch(cam)
		cam.SetViewport(1280, 800)
		cam.CenterOn(float32(2000+k*3000), h/2, 0)
		sx, sy := cam.ToScreen(float32(2000+k*3000), h/2)
		cam.ZoomIn(2/cam.Zoom(), sx, sy)
		cameratest.Tilt(cam, tilt)
		cams = append(cams, cam)
	}
	obs := &watchers{cams: cams}
	supervisor := func() *sectors {
		s := &sectors{grid: sector.NewGrid(w, h, false, false, islandSide), ladder: islandLadder,
			observers: []sector.Observers{obs}, unobserved: lod.L4, ground: ground}
		s.gather = func(cam camera.Camera) { s.cams = append(s.cams, cam) }
		return s
	}
	kept, held := supervisor(), supervisor()
	changed := 0
	var was []lod.Level
	for step = 0; step < 300; step++ {
		if step%3 == 0 {
			// the second walks a little, the first stands still
			cams[1].CenterOn(float32(5000+step), h/2, 0)
		}
		kept.observe()
		clear(held.held)
		held.observe()
		for j := range kept.cams {
			for i := range kept.raw[j] {
				if kept.raw[j][i] != held.raw[j][i] || kept.graded[j][i] != held.graded[j][i] {
					t.Fatalf("step %d: observer %d holds sector %d at L%d graded L%d; held "+
						"again L%d graded L%d", step, j, i, kept.raw[j][i], kept.graded[j][i],
						held.raw[j][i], held.graded[j][i])
				}
			}
		}
		if was != nil && !slices.Equal(was, kept.raw[0]) {
			changed++
		}
		was = append(was[:0], kept.raw[0]...)
	}
	if changed < 10 {
		t.Fatalf("the still camera's row changed %d times as the hill went, want ten and more",
			changed)
	}
}
