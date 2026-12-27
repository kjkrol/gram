package buildings

import (
	"image/color"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

// a red box a unit a side, made by times
func redBox(t *testing.T, by float32) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("testdata/box.glb")
	if err != nil {
		t.Fatal(err)
	}
	return model.Must(glb).Scaled(by)
}

func TestSpec_AKindWithAMeshIsAsLargeAsItsModelItsPartsTheModelsBoxes(t *testing.T) {
	spec := modelled("crate", Spec{Mesh: redBox(t, 24), Bay: 8})
	if f32.Abs(spec.Size.X-24) > 0.01 || f32.Abs(spec.Size.Y-24) > 0.01 ||
		f32.Abs(spec.Storey-24) > 0.01 || spec.Bay != 0 {
		t.Errorf("a box 24 a side is a kind %v by %v, a storey of %v, a bay of %v; want 24 "+
			"each way and no windows", spec.Size.X, spec.Size.Y, spec.Storey, spec.Bay)
	}
	var top float32
	for _, p := range spec.Parts {
		if p.footing {
			continue
		}
		top = max(top, p.Height)
		if !p.Blind || p.Roof != Flat || f32.Abs(p.Size.X-24) > 0.01 || p.Walls.R < 200 {
			t.Errorf("a part of it is %+v, want a blind red box 24 wide under a level lid", p)
		}
	}
	if len(spec.Parts) == 0 || f32.Abs(top-24) > 0.01 {
		t.Errorf("its %d parts reach %v, want the model's 24", len(spec.Parts), top)
	}
	b := spec.of(Row{Mid: [2]float32{100, 50}, Size: [2]float32{90, 70}, Turn: 45, Floors: 3})
	if b.size != spec.Size || f32.Abs(b.walls-24) > 0.01 {
		t.Errorf("a line's size and storeys make it %v, %v high: a model is as it was made",
			b.size, b.walls)
	}
	ring := b.outline(0).Ring
	// turned an eighth, its corners lie on the axes, half its diagonal off its middle
	far := 12 * f32.Sqrt(2)
	if len(ring) != 4 {
		t.Fatalf("its outline has %d corners, want the box's four", len(ring))
	}
	for _, c := range ring {
		dx, dy := f32.Abs(c.X-100), f32.Abs(c.Y-50)
		if f32.Abs(max(dx, dy)-far) > 0.01 || min(dx, dy) > 0.01 {
			t.Errorf("a corner of its outline lies at %v, want %v off its middle along an axis",
				c, far)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a kind standing as a model took a door")
		}
	}()
	modelled("hut", Spec{Mesh: redBox(t, 24), Door: cell.Gap{Width: 4, Height: 8}})
}

// modelDrawn is the picture of a red box 24 a side standing as a building at (128, 128) on
// level ground 10 high, its sector shown in form
func modelDrawn(t *testing.T, cam camera.Camera, form uint8) []byte {
	t.Helper()
	return washedDrawn(t, cam, form, redBox(t, 24), [3]float32{1, 1, 1})
}

// washedDrawn is modelDrawn of the model box, washed wash
func washedDrawn(t *testing.T, cam camera.Camera, form uint8, box model.Mesh,
	wash [3]float32) []byte {
	t.Helper()
	return stoodDrawn(t, cam, form, box, wash, false)
}

// stoodDrawn is washedDrawn of a kind that is a landmark or none
func stoodDrawn(t *testing.T, cam camera.Camera, form uint8, box model.Mesh, wash [3]float32,
	landmark bool) []byte {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	p.shown = w.Feature(lod.Feature{Name: "as", Shows: lod.Shown(lod.UpTo(lod.L3, form))})
	spec := modelled("crate", Spec{Mesh: box, Landmark: landmark})
	whole, coarse, err := w.NewAtlas().Mesh(spec.Mesh)
	if err != nil {
		t.Fatal(err)
	}
	level := func(geom.Vec) float32 { return 10 }
	at := spec.of(Row{Mid: [2]float32{128, 128}})
	far := map[int][]float32{0: lay(nil, spec, at, level, 0, landmark, nil, 0, false)}
	kept, ranges := render.PackInstances(solidFloats, map[int][]float32{}, far)
	stood, in := render.PackInstances(modelFloats, map[int][]float32{0: modelAt([]float32{
		128, 128, 10, 24,
		1, 0, 0, 0,
		wash[0], wash[1], wash[2], 0,
	})})
	p.solids.shown = &stock{kept: kept, fine: ranges[0], coarse: ranges[1],
		spans: map[int][2]float32{0: {0, 60}}, bays: 1,
		afar: map[int]bool{0: landmark},
		models: []modelStock{{of: &stoodModel{whole: whole, coarse: coarse, far: landmark},
			kept: stood, at: in[0]}}}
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

func TestLay_AModelStandsOnItsHighestGroundItsBoxesFarOffAFootingUnderItNearToo(t *testing.T) {
	spec := modelled("crate", Spec{Mesh: redBox(t, 24)})
	at := spec.of(Row{Mid: [2]float32{100, 50}})
	far := lay(nil, spec, at, slope, 0, false, nil, 0, false)
	if len(far) != len(spec.Parts)*solidFloats {
		t.Fatalf("far off %d floats, want a part a box and its footing, %d", len(far),
			len(spec.Parts)*solidFloats)
	}
	// its corners lie at x 88 and 112: the ground 22 and 28 there
	boxes := far[:len(far)-solidFloats]
	var top float32
	for i := 0; i < len(boxes); i += solidFloats {
		top = max(top, boxes[i+3])
		if boxes[i+19] != 28 || boxes[i+11] != 0 || boxes[i+12] < 0.8 {
			t.Errorf("a box of it counts from %v with a bay of %v, its red %v; want from the "+
				"highest ground at 28, blind, red", boxes[i+19], boxes[i+11], boxes[i+12])
		}
	}
	if boxes[2] != 28 || f32.Abs(top-52) > 0.01 {
		t.Errorf("its boxes stand from %v up to %v, want the model's 24 over the highest "+
			"ground at 28", boxes[2], top)
	}
	footing := far[len(far)-solidFloats:]
	if footing[2] != 22 || footing[3] != 28 || footing[11] != 0 || footing[12] > 0.7 {
		t.Errorf("its footing stands from %v to %v with a bay of %v, its red %v; want from "+
			"the lowest ground at 22 to the model's foot at 28, blind, darker than the model",
			footing[2], footing[3], footing[11], footing[12])
	}
	near := lay(nil, spec, at, slope, 0, true, nil, 0, false)
	if len(near) != solidFloats || near[2] != 22 || near[3] != 28 {
		t.Errorf("near it is %d floats from %v to %v, want its footing alone, 22 to 28",
			len(near), near[2:3], near[3:4])
	}
	level := func(geom.Vec) float32 { return 10 }
	if flat := lay(nil, spec, at, level, 0, true, nil, 0, false); len(flat) != 0 {
		t.Errorf("on level ground it has %d floats near, want no footing", len(flat))
	}
}

// the model of a house 3 by 4 m, a leaf a metre wide hung in the middle of its front, a metre
// 4 units
func cabin(t *testing.T) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("testdata/house.glb")
	if err != nil {
		t.Fatal(err)
	}
	return model.Must(glb).Scaled(4)
}

func TestNear_ABuildingOfAModelIsDrawnAsItWholeAndPlain(t *testing.T) {
	gputest.Need(t)
	cam := above{cameratest.NewFromSpace(64, 64, 0)}
	red := func(pix []byte, x, y int) bool {
		i := 4 * (y*64 + x)
		return pix[i+3] > 0 && int(pix[i]) > int(pix[i+1])+60 && int(pix[i]) > int(pix[i+2])+60
	}
	for _, form := range []uint8{wholeForm, plainForm} {
		pix := modelDrawn(t, cam, form)
		// a pixel 4 units: the box lies over the pixels 29 to 34 either way
		if !red(pix, 32, 32) || !red(pix, 30, 34) {
			t.Errorf("in the form %d the box is not drawn red over its middle", form)
		}
		if red(pix, 24, 32) || red(pix, 32, 40) {
			t.Errorf("in the form %d the box is drawn past its sides", form)
		}
	}
}

func TestNear_ALandmarkIsDrawnAsItsModelFarOffToo(t *testing.T) {
	gputest.Need(t)
	cam := above{cameratest.NewFromSpace(64, 64, 0)}
	at := 4 * (32*64 + 32)
	wash := [3]float32{1, 1, 1}
	plain := stoodDrawn(t, cam, plainForm, redBox(t, 24), wash, true)
	far := stoodDrawn(t, cam, bodyForm, redBox(t, 24), wash, true)
	if plain[at] < 200 || far[at] != plain[at] || far[at+1] != plain[at+1] {
		t.Errorf("far off a landmark's middle is drawn %d red and %d green, want as plainly, "+
			"%d and %d: its model", far[at], far[at+1], plain[at], plain[at+1])
	}
	if none := stoodDrawn(t, cam, bodyForm, redBox(t, 24), wash, false); none[at+3] != 0 {
		t.Errorf("far off a model that is no landmark is drawn among the figures, %v",
			none[at:at+4])
	}
}

func TestNear_AModelsMarkedMaterialTakesItsBuildingsWash(t *testing.T) {
	gputest.Need(t)
	cam := above{cameratest.NewFromSpace(64, 64, 0)}
	at := 4 * (32*64 + 32)
	plain := washedDrawn(t, cam, wholeForm, redBox(t, 24), [3]float32{0.25, 1, 1})
	half := washedDrawn(t, cam, wholeForm, redBox(t, 24).Marked("red"), [3]float32{0.5, 1, 1})
	quarter := washedDrawn(t, cam, wholeForm, redBox(t, 24).Marked("red"),
		[3]float32{0.25, 1, 1})
	if plain[at] < 250 {
		t.Fatalf("unmarked, the box's red is %d under a wash, want its own", plain[at])
	}
	// under a light that leaves neither at the picture's most
	if got, want := int(quarter[at]), int(half[at])/2; half[at] > 250 || got < want-6 ||
		got > want+6 {
		t.Errorf("marked, the box's red is %d washed a quarter red and %d half; want half",
			got, half[at])
	}
}

func TestSpec_AModelWashedIsItsWashFarOffWhereItIsMarked(t *testing.T) {
	blue := color.RGBA{B: 255, A: 255}
	spec := modelled("crate", Spec{
		Mesh:   redBox(t, 24).Marked("red"),
		Washes: []Wash{{Colour: blue, Share: 1}},
	})
	at := spec.of(Row{Mid: [2]float32{100, 50}})
	far := lay(nil, spec, at, slope, 0, false, nil, 0, false)
	if far[12] > 0.05 {
		t.Errorf("far off the marked red box washed blue is red by %v, want none", far[12])
	}
}

func TestLampsOf_TellsEachRoomsLampInANibbleOfItsOwnThosePastItFull(t *testing.T) {
	shares := make([]float32, lampRooms)
	for k := range shares {
		shares[k] = 1
	}
	shares[0], shares[1], shares[2], shares[6], shares[lampRooms-1] = 1, 0, 0.5, 0, 0.5
	got := lampsOf(shares)
	for k := range lampRooms {
		want := uint32(shares[k]*lampLevels + 0.5)
		if share := uint32(got[k/lampNibble]) >> (4 * (k % lampNibble)) & 15; share != want {
			t.Errorf("the lamp of the room %d burns by %d shares, want %d", k+1, share, want)
		}
	}
	for i, f := range lampsOf(nil) {
		if want := min(lampRooms-i*lampNibble, lampNibble); want > 0 && f != float32(int(1)<<(4*want)-1) {
			t.Errorf("the float %d of the lamps of a model of no rooms on the board is %v, "+
				"want all full", i, f)
		}
	}
}

// modelAt is the floats of a model's instance of the first twelve, its lamps all full
func modelAt(first []float32) []float32 {
	lamps := lampsOf(nil)
	return append(first, lamps[:]...)
}

// roomedDrawn is the house of cabin standing as a building at (128, 128) on level ground 10
// high, its ground room standing on the board, an uncovered entity in it where bared, under
// settings, seen through cam: the plugin that drew it and its picture
func roomedDrawn(t *testing.T, cam camera.Camera, bared bool, settings Settings) (*Plugin,
	[]byte) {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	spec := modelled("house", Spec{Mesh: cabin(t)})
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
	span := spec.plan.Rooms[0]
	lo, hi := at.placed([2]float32{span.Min[0], span.Min[1]}), at.placed([2]float32{span.Max[0],
		span.Max[1]})
	room := stoodOf(planRoom{span: span, cells: []cell.ID{0}, lo: lo, hi: hi}, 10, 0, "house",
		0, 0)
	inside, _ := render.PackInstances(innerFloats, map[int][]float32{0: room.inner[:]})
	level := func(geom.Vec) float32 { return 10 }
	far := map[int][]float32{0: lay(nil, spec, at, level, 0, false, nil, 0, false)}
	kept, ranges := render.PackInstances(solidFloats, map[int][]float32{}, far)
	p.solids.shown = &stock{kept: kept, fine: ranges[0], coarse: ranges[1],
		spans: map[int][2]float32{0: {0, 60}}, bays: 1,
		models: []modelStock{{of: &stoodModel{whole: whole, coarse: coarse}, kept: stood,
			at: in[0]}},
		roomed: []stoodRoom{room}, roomedIn: inside}
	if bared {
		p.solids.frames[p.solids.frame].roomed = []int{0}
	}
	p.solids.frames[p.solids.frame].settings = settings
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
	return p, pix
}

func TestNear_AModelOpensRoundTheRoomAnUncoveredEntityStandsInBeforeTheCamerasTheSettingsSay(
	t *testing.T) {
	gputest.Need(t)
	tactical := above{cameratest.NewFromSpace(64, 64, 0)}
	riding := behind{above{cameratest.NewFromSpace(64, 64, 0)}}
	inside := inUnit{above{cameratest.NewFromSpace(64, 64, 0)}}
	for name, tc := range map[string]struct {
		cam      camera.Camera
		bared    bool
		settings Settings
		open     bool
	}{
		"bared by none":                 {tactical, false, Settings{}, false},
		"bared, the tactical view":      {tactical, true, Settings{}, true},
		"bared, the tactical view shut": {tactical, true, Settings{Shut: true}, false},
		"bared, behind a unit":          {riding, true, Settings{}, true},
		"bared, behind a unit shut":     {riding, true, Settings{ShutBehind: true}, false},
		"bared, inside a unit":          {inside, true, Settings{}, false},
	} {
		p, pix := roomedDrawn(t, tc.cam, tc.bared, tc.settings)
		i := 4 * (32*64 + 32)
		got := color.RGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]}
		listed := [2]int{len(p.near.roomed), len(p.near.roomedShut)}
		switch {
		case tc.open && listed != [2]int{1, 0}:
			t.Errorf("%s: its room is listed %d open and %d shut, want open", name, listed[0],
				listed[1])
		case !tc.open && tc.bared && listed != [2]int{0, 1}:
			t.Errorf("%s: its room is listed %d open and %d shut, want shut", name, listed[0],
				listed[1])
		case !tc.bared && listed != [2]int{}:
			t.Errorf("%s: its room is listed %v, want neither", name, listed)
		}
		switch {
		case tc.open && !brown(got):
			t.Errorf("%s: the house shows %v over its room, want the boards on its floor "+
				"through its roof", name, got)
		case !tc.open && (got.A == 0 || brown(got)):
			t.Errorf("%s: the house shows %v over its room, want its roof whole", name, got)
		}
	}
}
