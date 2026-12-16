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
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 64},
		Heights:  true,
	})
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(8, 8, 32), &cell.MultipleOccupancy{}, w)
	p := NewPlugin(w, brd)
	p.shown = w.Feature(lod.Feature{Name: "as", Shows: lod.Shown(lod.UpTo(lod.L3, form))})
	spec := modelled("crate", Spec{Mesh: box})
	whole, coarse, err := w.NewAtlas().Mesh(spec.Mesh)
	if err != nil {
		t.Fatal(err)
	}
	level := func(geom.Vec) float32 { return 10 }
	at := spec.of(Row{Mid: [2]float32{128, 128}})
	far := map[int][]float32{0: lay(nil, spec, at, level, 0, false, nil, 0, false)}
	kept, ranges := render.PackInstances(solidFloats, map[int][]float32{}, far)
	stood, in := render.PackInstances(modelFloats, map[int][]float32{0: {
		128, 128, 10, 24,
		1, 0, 0, 0,
		wash[0], wash[1], wash[2], 0,
	}})
	p.solids.shown = &stock{kept: kept, fine: ranges[0], coarse: ranges[1],
		spans: map[int][2]float32{0: {0, 60}}, bays: 1,
		models: []modelStock{{of: &stoodModel{whole: whole, coarse: coarse}, kept: stood,
			at: in[0]}}}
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

func TestLay_ABuildingOfAModelIsItsBoxesFromItsFootFarOffAndNoPartNear(t *testing.T) {
	spec := modelled("crate", Spec{Mesh: redBox(t, 24)})
	at := spec.of(Row{Mid: [2]float32{100, 50}})
	far := lay(nil, spec, at, slope, 0, false, nil, 0, false)
	if len(far) != len(spec.Parts)*solidFloats {
		t.Fatalf("far off %d floats, want a part a box, %d", len(far),
			len(spec.Parts)*solidFloats)
	}
	// its corners lie at x 88 and 112: the ground 22 and 28 there
	var top float32
	for i := 0; i < len(far); i += solidFloats {
		top = max(top, far[i+3])
		if far[i+19] != 22 || far[i+11] != 0 || far[i+12] < 0.8 {
			t.Errorf("a box of it counts from %v with a bay of %v, its red %v; want from its "+
				"foot at 22, blind, red", far[i+19], far[i+11], far[i+12])
		}
	}
	if far[2] != 22 || f32.Abs(top-46) > 0.01 {
		t.Errorf("its boxes stand from %v up to %v, want the model's 24 over its foot at 22",
			far[2], top)
	}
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
