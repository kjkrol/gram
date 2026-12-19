package buildings

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// the house of two storeys of the external tests (testdata/storeys.glb), a metre 4 units
func storeysMesh(t *testing.T) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("testdata/storeys.glb")
	if err != nil {
		t.Fatal(err)
	}
	return model.Must(glb).Scaled(4)
}

func TestStoreysOf_TellsTheStoreysOfAPlansRoomsByTheirFloorsAndARefusalPastACellsOrThirtyTwoRooms(
	t *testing.T) {
	spec := modelled("storeys", Spec{Mesh: storeysMesh(t)})
	storeys, n := storeysOf(spec.plan.Rooms)
	if n != 2 || spec.storeyed() != nil {
		t.Fatalf("the house of two storeys has rooms on %d storeys (%v), refused %v; want 2, "+
			"taken", n, storeys, spec.storeyed())
	}
	for i, r := range spec.plan.Rooms {
		if want := strings.HasSuffix(r.Name, "upper"); (storeys[i] == 1) != want {
			t.Errorf("%q is on the storey %d", r.Name, storeys[i])
		}
	}
	room := func(floor float32) model.Span {
		return model.Span{Min: [3]float32{-10, -10, floor}, Max: [3]float32{10, 10, floor + 10}}
	}
	four := spec
	four.plan.Rooms = []model.Span{room(0), room(12), room(24), room(36)}
	if err := four.storeyed(); err == nil || !strings.Contains(err.Error(), "4 storeys") {
		t.Errorf("a plan of rooms on four storeys is refused with %v, want for its storeys", err)
	}
	many := spec
	many.plan.Rooms = nil
	for k := range lampRooms {
		many.plan.Rooms = append(many.plan.Rooms, room(float32(12*(k%3))))
	}
	if err := many.storeyed(); err != nil {
		t.Errorf("a plan of %d rooms is refused: %v", lampRooms, err)
	}
	many.plan.Rooms = append(many.plan.Rooms, room(0))
	if err := many.storeyed(); err == nil || !strings.Contains(err.Error(), "33 rooms") {
		t.Errorf("a plan of 33 rooms is refused with %v, want for its rooms", err)
	}
	three := spec
	three.plan.Rooms = []model.Span{room(0), room(12), room(24)}
	if err := three.storeyed(); err != nil {
		t.Errorf("a plan of rooms on three storeys is refused: %v", err)
	}
}

// storeysDrawn is the house of two storeys standing at (128, 128) unturned on level ground 10
// high, its rooms standing on the board, an uncovered entity in the one named bared, if any,
// seen through cam: its picture
func storeysDrawn(t *testing.T, cam camera.Camera, bared string) []byte {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	spec := modelled("storeys", Spec{Mesh: storeysMesh(t)})
	whole, coarse, err := w.NewAtlas().Mesh(spec.Mesh)
	if err != nil {
		t.Fatal(err)
	}
	at := spec.of(Row{Mid: [2]float32{128, 128}})
	stood, in := render.PackInstances(modelFloats, map[int][]float32{0: modelAt([]float32{
		128, 128, 10, at.walls,
		1, 0, 0, 0,
		1, 1, 1, float32(spec.hung.room),
	})})
	var roomed []stoodRoom
	var insides []float32
	var frame []int
	for i, span := range spec.plan.Rooms {
		lo := at.placed([2]float32{span.Min[0], span.Min[1]})
		hi := at.placed([2]float32{span.Max[0], span.Max[1]})
		room := stoodOf(planRoom{span: span, cells: []cell.ID{cell.ID(i)},
			lo: geom.NewVec(min(lo.X, hi.X), min(lo.Y, hi.Y)),
			hi: geom.NewVec(max(lo.X, hi.X), max(lo.Y, hi.Y))}, 10, 0, "storeys", 0, i)
		if span.Name == bared {
			frame = append(frame, len(roomed))
		}
		roomed = append(roomed, room)
		insides = append(insides, room.inner[:]...)
	}
	inside, _ := render.PackInstances(innerFloats, map[int][]float32{0: insides})
	level := func(geom.Vec) float32 { return 10 }
	far := map[int][]float32{0: lay(nil, spec, at, level, 0, false, nil, 0, false)}
	kept, ranges := render.PackInstances(solidFloats, map[int][]float32{}, far)
	p.solids.shown = &stock{kept: kept, fine: ranges[0], coarse: ranges[1],
		spans: map[int][2]float32{0: {0, 60}}, bays: 1,
		models: []modelStock{{of: &stoodModel{whole: whole, coarse: coarse}, kept: stood,
			at: in[0]}},
		roomed: roomed, roomedIn: inside}
	p.solids.frames[p.solids.frame].roomed = frame
	c := render.NewComposer(depthOnly{}, p.solids, p.near)
	c.Light(func() *render.Lights {
		return &render.Lights{Sun: render.Distant{Dir: [3]float32{0.3, 0.2, 1}, Strength: 1,
			Ambient: 0.4}}
	})
	screen := render.NewImage(64, 64)
	for range 2 {
		c.DrawWorld(screen, cam)
	}
	pix := make([]byte, 4*64*64)
	screen.ReadPixels(pix)
	return pix
}

func green(c color.RGBA) bool { return int(c.G) > int(c.R)+40 && int(c.G) > int(c.B)+40 }

func TestNear_AModelOfStoreysOpensRoundTheStoreyAnUncoveredEntityStandsOn(t *testing.T) {
	gputest.Need(t)
	cam := above{cameratest.NewFromSpace(64, 64, 0)}
	// over the west rooms' middle, (128, 144), off the flight's hole in the east ones
	roof := func(c color.RGBA) bool { return c.A > 0 && !brown(c) && !green(c) }
	for name, tc := range map[string]struct {
		bared string
		shows func(color.RGBA) bool
		what  string
	}{
		"none in it":     {"", roof, "its roof"},
		"one downstairs": {"room.west.ground", brown, "the brown boards of its ground floor"},
		"one upstairs":   {"room.west.upper", green, "the green boards of its upper floor"},
	} {
		pix := storeysDrawn(t, cam, tc.bared)
		i := 4 * (36*64 + 32)
		if got := (color.RGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]}); !tc.shows(got) {
			t.Errorf("%s: the house shows %v over its west rooms, want %s", name, got, tc.what)
		}
	}
}

func TestCage_LetsALineOfSightIntoAnUpperRoomAndItsStairwellAndStopsItAtAShutOnesFloors(
	t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	spec := modelled("storeys", Spec{Mesh: storeysMesh(t)})
	row := Row{Mid: [2]float32{80, 96}}
	l, ok := p.laidOut(spec, row)
	if !ok {
		t.Fatal("the house of two storeys stands no rooms on the board")
	}
	level := func(geom.Vec) float32 { return 0 }
	c := &p.cage
	c.stale, c.cells, c.low, c.high, c.rooms = false, map[cell.ID][]int32{}, 0, 50, true
	c.halls = append(c.halls, modelHall(spec, l, level))
	for _, part := range heldOf(spec, spec.of(row), level, nil, 0) {
		c.parts = append(c.parts, part)
		c.index(brd.Read(0).Board().CellAt, 32, int32(len(c.parts)-1))
	}
	shut := func(int32) bool { return false }
	open := func(int32) bool { return true }
	board := brd.Read(0).Board()
	free := func(at [3]float32, open func(int32) bool) bool {
		in, _ := board.CellAt(geom.NewVec(at[0], at[1]))
		return c.freeIn(in, at[0], at[1], at[2], open, insideLaid)
	}
	// down into the upper west room through its roof, 20.4 to 21.6, down its stairwell
	for z := float32(30); z > 1; z -= 0.25 {
		at := [3]float32{80, 112, z}
		if z > 12 && !free(at, open) {
			t.Fatalf("the house open, a line of sight down into its upper room stops at %v", at)
		}
		if roof := z >= 20.5 && z < 21.6; z > 12 && free(at, shut) == roof {
			t.Errorf("the house shut, at %v down into its upper room: free %v, want it stopped "+
				"by its roof alone", at, !roof)
		}
		down := [3]float32{67, 80, z}
		if roof := z >= 20.5 && z < 21.6; free(down, shut) == roof {
			t.Errorf("the house shut, at %v down its stairwell: free %v, want it stopped by its "+
				"roof alone", down, !roof)
		}
	}
	for name, tc := range map[string]struct {
		at         [3]float32
		free, open bool
	}{
		"in the upper west room":           {[3]float32{80, 112, 15}, true, true},
		"in the floor between the storeys": {[3]float32{80, 112, 11}, false, true},
		"in the east rooms' floor":         {[3]float32{80, 80, 11}, false, true},
		"in the stairwell":                 {[3]float32{67, 80, 11}, true, true},
		"in the upper doorway":             {[3]float32{80, 96, 14}, true, true},
		"in the wall between upstairs":     {[3]float32{88, 96, 14}, false, true},
	} {
		if got := free(tc.at, shut); got != tc.free {
			t.Errorf("%s, at %v, the house shut: free %v, want %v", name, tc.at, got, tc.free)
		}
		if got := free(tc.at, open); got != tc.open {
			t.Errorf("%s, at %v, the house open: free %v, want %v", name, tc.at, got, tc.open)
		}
	}
}
