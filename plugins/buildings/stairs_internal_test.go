package buildings

import (
	"image/color"
	"reflect"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// what stands round a house's steps in a test: rings standing for good, those of them its door
// is joined to, and where nobody walks
type around struct {
	stood, paths [][]geom.Vec
	water        func(geom.Vec) bool
}

func (a around) taken(ring []geom.Vec) bool {
	for _, s := range append(append([][]geom.Vec{}, a.stood...), a.paths...) {
		if (outline.Outline{Ring: ring}).Meets(outline.Outline{Ring: s}) {
			return true
		}
	}
	return false
}

func (a around) wet(at geom.Vec) bool { return a.water != nil && a.water(at) }

func (a around) joined(s outline.Socket) (float32, bool) {
	s.Reach = 40
	before := outline.Outline{Ring: s.Before(nil)}
	near, found := f32.Inf(1), false
	for _, p := range a.paths {
		if before.Meets(outline.Outline{Ring: p}) {
			near, found = min(near, distanceTo(s.At, outline.Outline{Ring: p})), true
		}
	}
	return near, found
}

func (around) barred(outline.Socket) bool { return false }

// the test's house stands about (100, 50) looking east, its threshold's middle at (106.4, 50),
// its door 4 wide: its steps 6 wide, a landing 4 deep, treads of 1.12 a riser of 0.72 lower
// each; the right as one walks out is south, +y
func cabinAt(t *testing.T, stairs float32) (Spec, standing) {
	t.Helper()
	spec := modelled("cabin", Spec{Mesh: cabin(t), Stairs: stairs})
	return spec, spec.of(Row{Mid: [2]float32{100, 50}})
}

// hemmed is what stands in the way of every straight flight of the test's house: past the far
// corner of the one straight out, and by its wall either side of its landing
var hemmed = [][]geom.Vec{
	box(116, 46, 118, 47.8),
	box(106.5, 56, 110, 60),
	box(106.5, 40, 110, 44),
}

// stepped is the ground under the test's house high, drop lower from a pace before its door
func stepped(high, drop float32) func(geom.Vec) float32 {
	return func(v geom.Vec) float32 {
		if v.X < 107 {
			return high
		}
		return high - drop
	}
}

// falling is the ground falling a tenth the way the test's house looks, 20 under its middle
func falling(v geom.Vec) float32 { return 20 - (v.X-100)/10 }

// stairsOn are the steps of the test's house standing on the ground at, round them round
func stairsOn(spec Spec, b standing, at func(geom.Vec) float32, round surround) flight {
	return spec.stairs(b, solidsOf(spec, b, at, nil)[0].foot, at, round, nil)
}

func TestStairs_TheShapeIsChosenByTheGroundAndByWhatItsDoorIsJoinedTo(t *testing.T) {
	spec, b := cabinAt(t, 8)
	names := map[stairShape]string{straightStairs: "straight", rightStairs: "right",
		leftStairs: "left", rightWinding: "winding right", leftWinding: "winding left"}
	for _, c := range []struct {
		name   string
		ground func(geom.Vec) float32
		round  around
		want   stairShape
	}{
		// each shape falls six steps down to level ground: alike, straight out
		{"level ground under the threshold", stepped(25, 5), around{}, straightStairs},
		// out of its door the ground falls, along its wall it stays
		{"ground falling out of the door", falling, around{}, rightStairs},
		{"a building at its right", falling, around{stood: [][]geom.Vec{
			box(106.5, 53.5, 112, 60)}}, leftStairs},
		{"water at its right", falling, around{water: func(v geom.Vec) bool {
			return v.Y > 52
		}}, leftStairs},
		{"a path before its door", falling, around{paths: [][]geom.Vec{
			box(118, 44, 124, 56)}}, straightStairs},
		{"a path at its left", stepped(25, 5), around{paths: [][]geom.Vec{
			box(106, 30, 112, 40)}}, leftStairs},
		// a straight flight wherever one may stand
		{"a path at its right past the turn", stepped(25, 5), around{paths: [][]geom.Vec{
			box(113.8, 56, 120, 64)}}, straightStairs},
		// out past the landing and its turn, to the right
		{"hemmed in, a path at its right past the turn", stepped(25, 5), around{
			stood: hemmed, paths: [][]geom.Vec{box(113.8, 56, 120, 64)}}, rightWinding},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := stairsOn(spec, b, c.ground, c.round)
			if len(got.steps) == 0 {
				t.Fatalf("no steps lead down from its door, want %s", names[c.want])
			}
			if got.shape != c.want {
				t.Errorf("its steps lead %s, want %s", names[got.shape], names[c.want])
			}
			for _, st := range got.steps {
				if c.round.taken(st.ring(nil, 0.1)) {
					t.Errorf("a step about %v lies over what stands there", st.mid)
				}
			}
			if c.round.wet(got.foot) {
				t.Errorf("its steps end in the water at %v", got.foot)
			}
		})
	}
}

func TestStairs_AStraightFlightIsALandingAtTheThresholdAndStepsARiserLowerEach(t *testing.T) {
	spec, b := cabinAt(t, 8)
	// two metres under the threshold at 25 a pace before the door: alike every way, straight
	f := stairsOn(spec, b, stepped(25, 2), around{})
	if f.shape != straightStairs || len(f.steps) != 3 {
		t.Fatalf("its steps are of the shape %d, %d solids; want straight out, a landing and "+
			"two steps", f.shape, len(f.steps))
	}
	// a landing 4 deep and 6 wide, then treads of 1.12 a riser of 0.72 lower each
	landing, last := f.steps[0], f.steps[2]
	if landing.mid != geom.NewVec(108.4, 50) || landing.half != geom.NewVec(2, 3) ||
		landing.eaves != 25 || landing.foot != 23 {
		t.Errorf("its landing lies about %v, half %v, from %v up to %v; want before its "+
			"threshold at its floor, down to the ground", landing.mid, landing.half,
			landing.foot, landing.eaves)
	}
	if f32.Abs(last.mid.X-112.08) > 1e-3 || last.mid.Y != 50 || f32.Abs(last.eaves-23.56) > 1e-3 {
		t.Errorf("its last step lies about %v up to %v, want two risers under its floor",
			last.mid, last.eaves)
	}
	if f32.Abs(f.foot.X-112.64) > 1e-3 || f.foot.Y != 50 || f.way != geom.NewVec(1, 0) ||
		f.ground != 23 || f.treads != 2 {
		t.Errorf("its steps end at %v the way %v over %v after %d steps, want past its two "+
			"treads, out of the door, on the ground at 23", f.foot, f.way, f.ground, f.treads)
	}
}

func TestStairs_TheFootLiesOnTheGroundWithinAStepAndTheyClimbNoHigherThanTheKindSays(t *testing.T) {
	spec, b := cabinAt(t, 8)
	riser := float32(0.72)
	for _, c := range []struct {
		name    string
		ground  func(geom.Vec) float32
		round   around
		winders int
	}{
		{"straight", stepped(25, 5), around{}, 0},
		{"along", falling, around{}, 0},
		{"winding", stepped(25, 5), around{stood: hemmed,
			paths: [][]geom.Vec{box(113.8, 56, 120, 64)}}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := stairsOn(spec, b, c.ground, c.round)
			if len(f.steps) == 0 {
				t.Fatal("no steps lead down from its door")
			}
			// a winder is pointed, its point at the turn's inner corner, 2.24 out of the
			// landing and the steps' half width to the right
			winders := 0
			for _, st := range f.steps {
				if st.taper == 1 {
					winders++
					point := st.mid.Sub(scaled(st.dir, st.half.X))
					if f32.Hypot(point.X-112.64, point.Y-53) > 1e-3 {
						t.Errorf("a winder points at %v, want the turn's corner", point)
					}
				}
			}
			if winders != c.winders {
				t.Errorf("%d winders, want %d", winders, c.winders)
			}
			floor := f.steps[0].eaves
			last := floor - float32(f.treads)*riser
			if f.ground != c.ground(f.foot) || last-f.ground < riser/2 || last-f.ground > 2*riser {
				t.Errorf("its last step stands %v over the ground at its foot %v, %v; want half "+
					"a riser to two", last-f.ground, f.foot, f.ground)
			}
			if fall := float32(f.treads) * riser; fall > spec.Stairs {
				t.Errorf("its %d steps fall %v, more than the kind's %v", f.treads, fall,
					spec.Stairs)
			}
			if len(f.steps) < f.treads+1 {
				t.Errorf("%d solids for a landing and %d steps", len(f.steps), f.treads)
			}
		})
	}
	// six risers fall 4.32, the winder's turn five
	low, _ := cabinAt(t, 4)
	if f := stairsOn(low, b, stepped(25, 5), around{}); len(f.steps) != 0 ||
		f.foot != geom.NewVec(106.4, 50) || f.way != geom.NewVec(1, 0) {
		t.Errorf("a kind of steps no higher than 4 has %d of them ending at %v, want none, its "+
			"door joined at its threshold", len(f.steps), f.foot)
	}
	if f := stairsOn(spec, b, stepped(25, 0.5), around{}); len(f.steps) != 0 {
		t.Errorf("with the ground half a riser under its threshold %d steps lead down from its "+
			"door, want none", len(f.steps))
	}
}

func TestStairs_AFlightFallingFartherThanTheThresholdIsRailedOnItsFreeSides(t *testing.T) {
	spec, b := cabinAt(t, 8)
	// a rail a door's width, 4, over the nosings, 0.4 thick
	for _, c := range []struct {
		name   string
		drop   float32
		round  around
		railed bool
	}{
		{"straight, under", 3.8, around{}, false},
		{"straight, over", 4.4, around{}, true},
		{"along, over", 5, around{paths: [][]geom.Vec{box(106, 30, 112, 40)}}, true},
		{"winding, over", 5, around{paths: [][]geom.Vec{box(113.8, 56, 120, 64)}}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := stairsOn(spec, b, stepped(25, c.drop), c.round)
			if len(f.steps) == 0 {
				t.Fatal("no steps lead down from its door")
			}
			if got := len(f.rails) > 0; got != c.railed {
				t.Fatalf("falling %v its steps have %d rails and posts, want railed %v", c.drop,
					len(f.rails), c.railed)
			}
			for _, r := range f.rails {
				// none runs along the wall, the house's front at x 106.4
				if r.half.X != r.half.Y && f32.Abs(r.dir.Y) > 0.99 && r.mid.X-106.4 < 1 {
					t.Errorf("a rail runs along the wall at %v", r.mid)
				}
				// over a nosing a door's width, as thick as an arm, a post a little thicker
				thick := float32(0.2)
				if r.half.X == r.half.Y {
					thick = 0.28
				}
				if r.half.Y > thick+1e-3 || r.eaves > 25+4+0.2+1e-3 {
					t.Errorf("a rail or post about %v is %v thick and reaches %v", r.mid,
						2*r.half.Y, r.eaves)
				}
			}
		})
	}
	// down a straight flight the rail leans as the nosings fall, a riser a tread
	f := stairsOn(spec, b, stepped(25, 5), around{})
	leaning := 0
	for _, r := range f.rails {
		if r.lean != 0 {
			leaning++
			if f32.Abs(r.lean+0.72/1.12) > 1e-3 {
				t.Errorf("a rail about %v leans %v, want %v", r.mid, r.lean, -0.72/1.12)
			}
		}
	}
	if leaning == 0 {
		t.Error("no rail leans down the flight")
	}
}

func TestStairs_AreChosenAlikeEachTimeAndTheDoorJoinsAtTheirFoot(t *testing.T) {
	spec, b := cabinAt(t, 8)
	round := around{paths: [][]geom.Vec{box(113.8, 56, 120, 64)}}
	ground := stepped(25, 5)
	first, again := stairsOn(spec, b, ground, round), stairsOn(spec, b, ground, round)
	if !reflect.DeepEqual(first, again) {
		t.Errorf("chosen twice the steps differ: %+v and %+v", first.shape, again.shape)
	}
	foot := solidsOf(spec, b, ground, nil)[0].foot
	door := spec.hungAt(b, foot, first, 3, 0)
	if door.Before != first.foot || door.Toward != first.way || door.Ground != ground(first.foot) {
		t.Errorf("its door joins at %v the way %v over %v; want at the foot of its steps %v "+
			"the way %v", door.Before, door.Toward, door.Ground, first.foot, first.way)
	}
	none := spec.hungAt(b, foot, flight{foot: door.At, way: door.Out, ground: door.Floor}, 3, 0)
	if none.Before != none.At || none.Toward != none.Out || none.Ground != none.Floor {
		t.Errorf("with no steps its door joins at %v the way %v, want its threshold", none.Before,
			none.Toward)
	}
	if near := lay(nil, spec, b, ground, 0, true, nil, 0, false); len(layStairs(near, spec,
		first)) != len(near)+(len(first.steps)+len(first.rails))*solidFloats {
		t.Error("its steps and rails are not laid a solid each")
	}
}

func TestStairs_WhatStandsInTheWorldIsAskedOfItsOutlines(t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	spec, b := cabinAt(t, 8)
	spec.Reach = 40
	outlines := w.Write().Outlines()
	outlines.Kind("path")
	outlines.Fits(Door, "path")
	p.outline(b)
	ground := stepped(25, 5)
	if got := stairsOn(spec, b, ground, p.round(spec, b)); got.shape != straightStairs {
		t.Errorf("with nothing round it its steps are of the shape %d, want straight out",
			got.shape)
	}
	outlines.Lay(outline.Outline{Kind: outlines.Named("path"), Ring: box(113.8, 56, 120, 64)})
	if got := stairsOn(spec, b, ground, p.round(spec, b)); got.shape != straightStairs {
		t.Errorf("with room for a straight flight its steps are of the shape %d, want straight "+
			"out", got.shape)
	}
	for _, ring := range hemmed {
		outlines.Lay(outline.Outline{Kind: p.outlineKind, Ring: ring})
	}
	if got := stairsOn(spec, b, ground, p.round(spec, b)); got.shape != rightWinding {
		t.Errorf("with a path at its right past the turn its steps are of the shape %d, want "+
			"winding to the right", got.shape)
	}
	// another building on the path's near end leaves the winder no way to it
	outlines.Lay(outline.Outline{Kind: p.outlineKind, Ring: box(113, 53.5, 120, 57)})
	if got := stairsOn(spec, b, ground, p.round(spec, b)); got.shape == rightWinding {
		t.Error("its steps wind on into another building")
	}
}

// stairsDrawn is a winder pointing east from (100, 128) and a rail along x rising half a unit a
// unit through (128, 128, 20), a picture 64 by 64 of them through cam
func stairsDrawn(t *testing.T, cam camera.Camera) []byte {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	red := color.RGBA{R: 220, G: 30, B: 30, A: 255}
	spec := Spec{Storey: 12, Parts: []Part{{Walls: red}}}
	steps := flight{
		steps: []solid{{mid: geom.NewVec(124, 128), half: geom.NewVec(24, 12),
			dir: geom.NewVec(1, 0), taper: 1, foot: 0, eaves: 4, ground: 0}},
		rails: []solid{{mid: geom.NewVec(128, 128), half: geom.NewVec(6, 0.5),
			dir: geom.NewVec(1, 0), lean: 0.5, foot: 19.5, eaves: 20.5, ground: 19.5}},
	}
	kept, ranges := render.PackInstances(solidFloats,
		map[int][]float32{0: layStairs(nil, spec, steps)}, map[int][]float32{})
	p.solids.shown = &stock{kept: kept, fine: ranges[0], coarse: ranges[1],
		spans: map[int][2]float32{0: {0, 60}}, bays: 1}
	c := render.NewComposer(depthOnly{}, p.solids, p.near)
	c.Light(func() *render.Lights {
		return &render.Lights{Sun: render.Distant{Dir: [3]float32{0.3, 0.2, 1}, Strength: 1,
			Ambient: 0.6}}
	})
	screen := render.NewImage(64, 64)
	for range 2 {
		c.DrawWorld(screen, cam)
	}
	pix := make([]byte, 4*64*64)
	screen.ReadPixels(pix)
	return pix
}

func TestNear_AWinderIsDrawnPointedAndARailLeaning(t *testing.T) {
	gputest.Need(t)
	drawnAt := func(pix []byte, x, y int) bool {
		i := 4 * (y*64 + x)
		return pix[i+3] > 0 && int(pix[i]) > int(pix[i+2])+20
	}
	// from above a pixel 4 units: the winder 4 either side of its axis 8 off its point, 22 at
	// 44 off it
	top := stairsDrawn(t, above{cameratest.NewFromSpace(64, 64, 0)})
	if !drawnAt(top, 36, 28) || !drawnAt(top, 27, 32) || drawnAt(top, 27, 28) {
		t.Error("the winder is not drawn narrowing to its point")
	}
	// from the south a pixel a quarter unit, east to the left: 19 high 2 west of its middle,
	// 21 high 2 east of it
	side := stairsDrawn(t, slant(cameratest.NewFromSpace(64, 64, 0), [3]float32{128, 128, 20},
		0, 1, 0))
	if !drawnAt(side, 40, 36) || drawnAt(side, 40, 28) || !drawnAt(side, 24, 28) ||
		drawnAt(side, 24, 36) {
		t.Error("the rail is not drawn rising along its length")
	}
}

func TestStairs_EndOnSolidGroundNobodyWalksButNotInTheWaterOrAHole(t *testing.T) {
	for _, c := range []struct {
		name string
		kind cell.Kind
		wet  bool
	}{
		{"grass", cell.Kind{Name: cell.Name{1}, Allows: cell.Land}, false},
		// a town's block a house stands on, which no walker crosses
		{"a solid block", cell.Kind{Name: cell.Name{1}, Allows: cell.Air, Solid: true}, false},
		{"the sea", cell.Kind{Name: cell.Name{1}, Allows: cell.Water | cell.Air}, true},
		{"a hole", cell.Kind{Name: cell.Name{1}}, true},
		{"a cell not told yet", cell.Kind{}, false},
	} {
		if got := wetKind(c.kind); got != c.wet {
			t.Errorf("steps ending on %s end wet: %v, want %v", c.name, got, c.wet)
		}
	}
}

func TestRound_TheHousesOwnWallsBarTheSocketOfItsStepsFootAsTheWorldReadsIt(t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	spec, b := cabinAt(t, 8)
	p.outline(b)
	round := p.round(spec, b)
	// the house's front at x 106.4: a foot along it whose threshold, the way it is come off,
	// lies over the house, and one leading away from it
	into := outline.Socket{At: geom.NewVec(107, 44), Way: geom.NewVec(-1, 0), Width: 4}
	away := outline.Socket{At: geom.NewVec(112, 44), Way: geom.NewVec(1, 0), Width: 4}
	if !round.barred(into) {
		t.Error("the steps' foot whose threshold lies over the house's own walls is not barred")
	}
	if round.barred(away) {
		t.Error("the steps' foot whose threshold lies on open ground is barred")
	}
	// the world bars it alike: the steps are not chosen where nobody could come off them
	barred := false
	w.Read(0).Outlines().Barred(outline.Socket{At: into.At, Way: into.Way, Width: into.Width,
		Kind: w.Write().Outlines().SocketNamed(Door)}, func(outline.Laid) bool {
		barred = true
		return false
	})
	if !barred {
		t.Error("the world does not bar the socket over the house's walls, the test asks nothing")
	}
}
