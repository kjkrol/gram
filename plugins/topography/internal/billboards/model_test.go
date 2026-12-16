package billboards_test

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// modelOf is the model of a file made in Blender (testdata/make.py): a head on a post, 60
// tall, as the tests' bodies are
func modelOf(t *testing.T, name string) model.Mesh {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestModels_AWholeModelAndItsCardStandAlikeInTheSameLight(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "marked.glb"))
	whole := g.seen(placed{at: middle, turn: markRight, whole: true})
	card := g.seen(placed{at: middle, turn: markRight})
	if whole.greens == 0 || card.greens == 0 || whole.red == 0 || card.red == 0 {
		t.Fatalf("the model's greens show in %d pixels whole and %d as a card, its mark in %d "+
			"and %d; want all", whole.greens, card.greens, whole.red, card.red)
	}
	if lo, hi := whole.greens*7/10, whole.greens*14/10; card.greens < lo || card.greens > hi {
		t.Errorf("the card's greens cover %d pixels, the whole model's %d; want them alike",
			card.greens, whole.greens)
	}
	if d := card.greensAt - whole.greensAt; d < -2 || d > 2 {
		t.Errorf("the card's greens stand about column %.1f, the whole model's about %.1f; "+
			"want them in one place", card.greensAt, whole.greensAt)
	}
	if d := card.greensRow - whole.greensRow; d < -3 || d > 3 {
		t.Errorf("the card's greens stand about row %.1f, the whole model's about %.1f; want "+
			"them as high", card.greensRow, whole.greensRow)
	}
	if d := card.green / whole.green; d < 0.88 || d > 1.14 {
		t.Errorf("the card's greens are %.0f green, the whole model's %.0f; want them lit "+
			"alike", card.green, whole.green)
	}
}

func TestModels_AreLitFromTheSideTheSunStandsOnWholeAndAsCards(t *testing.T) {
	for _, whole := range []bool{true, false} {
		stander := placed{at: middle, whole: whole}
		from := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb")).seen(stander)
		if from.greens == 0 || from.leftLit < from.rightLit+6 {
			t.Errorf("whole %v, the sun on the left: the %d greens are %.0f on their left and "+
				"%.0f on their right, want the left lit", whole, from.greens, from.leftLit,
				from.rightLit)
		}
		from = newLawn(t, rightSun, air.Weather{}, false, modelOf(t, "green.glb")).seen(stander)
		if from.greens == 0 || from.rightLit < from.leftLit+6 {
			t.Errorf("whole %v, the sun on the right: the %d greens are %.0f on their left and "+
				"%.0f on their right, want the right lit", whole, from.greens, from.leftLit,
				from.rightLit)
		}
	}
}

func TestModels_ShowTheSideTheCameraSeesThemFromAsTheyAreTurned(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "marked.glb"))
	// the mark is on the model's front, the way it heads: to the eye's right, turned half
	// round to its left
	for _, whole := range []bool{true, false} {
		one := g.seen(placed{at: middle, turn: markRight, whole: whole})
		other := g.seen(placed{at: middle, turn: markRight + math.Pi, whole: whole})
		if one.red == 0 || other.red == 0 {
			t.Fatalf("whole %v: the mark shows in %d pixels, turned round in %d; want it "+
				"either way", whole, one.red, other.red)
		}
		side, turned := one.redAt-one.greensAt, other.redAt-other.greensAt
		if side < 5 || turned > -5 {
			t.Errorf("whole %v: the mark hangs %.1f columns off the greens' middle, turned "+
				"half round %.1f; want it to the right and then to the left", whole, side,
				turned)
		}
	}
}

func TestModels_TheNearerHidesTheOneBehindItAmongBodiesToo(t *testing.T) {
	models := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb"),
		modelOf(t, "red.glb"))
	// the eye looks from the south-east: what stands south-east stands before
	before, behind := geom.NewVec(138, 138), geom.NewVec(118, 118)
	redBefore := models.seen(placed{at: behind, kind: 0, whole: true},
		placed{at: before, kind: 1, whole: true})
	greenBefore := models.seen(placed{at: before, kind: 0, whole: true},
		placed{at: behind, kind: 1, whole: true})
	if redBefore.red*10 < greenBefore.red*12 || greenBefore.greens*10 < redBefore.greens*12 {
		t.Errorf("the red model shows in %d pixels before the green and %d behind it, the "+
			"green in %d before and %d behind; want each hidden where it stands behind",
			redBefore.red, greenBefore.red, greenBefore.greens, redBefore.greens)
	}
}

func TestModels_LeanTheirTopsWithTheWindAsFarAsTheySway(t *testing.T) {
	east := air.Weather{Wind: [2]float32{60, 0}}
	calm := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb"))
	blown := newLawn(t, leftSun, east, false, modelOf(t, "green.glb"))
	still := calm.seen(placed{at: middle, whole: true, sway: 1})
	stiff := blown.seen(placed{at: middle, whole: true})
	leant := blown.seen(placed{at: middle, whole: true, sway: 1})
	if d := stiff.greensAt - still.greensAt; d < -0.5 || d > 0.5 {
		t.Errorf("what does not sway stands with its greens about column %.1f in the wind, "+
			"%.1f in the calm; want it upright", stiff.greensAt, still.greensAt)
	}
	if leant.greensAt < still.greensAt+2 {
		t.Errorf("in an east wind what sways stands with its greens about column %.1f, in "+
			"the calm %.1f; want them leant east", leant.greensAt, still.greensAt)
	}
}

func TestModels_ThroughAnEyeAWholeModelStandsWhereItsCardDoes(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, true, modelOf(t, "green.glb"))
	whole := g.seen(placed{at: middle, whole: true})
	card := g.seen(placed{at: middle})
	if whole.greens == 0 || card.greens == 0 {
		t.Fatalf("through an eye the greens show in %d pixels whole and %d as a card, want "+
			"both", whole.greens, card.greens)
	}
	if lo, hi := whole.greens*5/10, whole.greens*2; card.greens < lo || card.greens > hi {
		t.Errorf("through an eye the card's greens cover %d pixels, the whole model's %d; "+
			"want them alike", card.greens, whole.greens)
	}
	if d := card.greensAt - whole.greensAt; d < -4 || d > 4 {
		t.Errorf("through an eye the card's greens stand about column %.1f, the whole "+
			"model's about %.1f; want them in one place", card.greensAt, whole.greensAt)
	}
}

func TestModels_WhatShinesKeepsItsColourByNightWholeAndAsACard(t *testing.T) {
	g := newLawn(t, night, air.Weather{}, false, modelOf(t, "green.glb"),
		modelOf(t, "glowing.glb"))
	for _, whole := range []bool{true, false} {
		plain := g.seen(placed{at: middle, whole: whole, inLight: true})
		shining := g.seen(placed{at: middle, kind: 1, whole: whole, inLight: true})
		if shining.greens == 0 || shining.green < float32(headGreen.G)-10 {
			t.Errorf("by night (whole %v) a head that shines shows in %d pixels %.0f green, "+
				"want it as green as its colour, %d", whole, shining.greens, shining.green,
				headGreen.G)
		}
		if plain.greens > shining.greens/4 {
			t.Errorf("by night (whole %v) a plain head shows green in %d pixels, one that "+
				"shines in %d; want the plain one dark", whole, plain.greens, shining.greens)
		}
	}
}

func TestModels_OneGivingWayShowsWhatIsUncoveredBehindIt(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb"),
		modelOf(t, "red.glb").Scaled(0.2))
	mid, ahead := geom.NewVec(128, 128), g.ahead()
	behind := &covering{where: mid, whole: true,
		at: geom.NewVec(mid.X+ahead.X*30, mid.Y+ahead.Y*30), up: 21}
	hidden, none := g.covered(behind)
	if none != 0 || hidden == 0 {
		t.Fatalf("a thing behind the model shows %d pixels and the model %d, want it hidden "+
			"behind the model", none, hidden)
	}
	behind.gives, behind.bares = true, true
	if greens, red := g.covered(behind); red < 20 || greens >= hidden {
		t.Errorf("with the model giving way to the thing behind it %d of its pixels show and "+
			"%d of the model's, %d before; want the thing showing through", red, greens, hidden)
	}
	behind.gives = false
	if greens, red := g.covered(behind); red != 0 || greens != hidden {
		t.Errorf("a model not giving way shows %d pixels and the thing behind it %d; want "+
			"the model whole, %d, and none", greens, red, hidden)
	}
}

func TestModels_AModelStandsInAPoseOfItsClipWholeAndAsACard(t *testing.T) {
	// two metres of an arm made the 60 the tests' bodies are tall
	m := modelOf(t, "arm.glb").Scaled(30)
	buffers, err := m.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	bend := buffers.Clips[0]
	half := world.Pose{
		Row:  float32(bend.First) + float32(bend.Steps)/2,
		Pace: 1 + world.ClipPaces/2,
	}
	g := newLawn(t, leftSun, air.Weather{}, false, m)
	made := g.seen(placed{at: middle, turn: markRight, whole: true})
	whole := g.seen(placed{at: middle, turn: markRight, whole: true, pose: half})
	card := g.seen(placed{at: middle, turn: markRight, pose: half})
	if made.red == 0 || whole.red == 0 || card.red == 0 {
		t.Fatalf("the mark at the arm's tip shows in %d pixels as made, %d bent whole and %d "+
			"bent as a card; want all", made.red, whole.red, card.red)
	}
	// half way along its clip the arm's tip is an eighth of a turn forward: 21 ahead, to the
	// right as it is turned, and 9 lower
	if right, lower := whole.redAt-made.redAt, whole.redRow-made.redRow; right < 30 || lower < 8 {
		t.Errorf("bent, the whole arm's mark stands %.1f columns to the right of where it was "+
			"made and %.1f rows lower; want it forward and down", right, lower)
	}
	if d := card.redAt - whole.redAt; d < -2 || d > 2 {
		t.Errorf("the card's mark stands about column %.1f, the whole arm's about %.1f; want "+
			"them in one place", card.redAt, whole.redAt)
	}
	if d := card.redRow - whole.redRow; d < -3 || d > 3 {
		t.Errorf("the card's mark stands about row %.1f, the whole arm's about %.1f; want them "+
			"as high", card.redRow, whole.redRow)
	}
}

func TestModels_AModelStandsInItsCoarserMeshAsItDoesInItsOwn(t *testing.T) {
	globe := modelOf(t, "globe.glb")
	g := newLawn(t, leftSun, air.Weather{}, false, globe)
	whole := g.seen(placed{at: middle, whole: true})
	// the lawn's world has no ladder to fold it by: a pixel of this camera, by hand
	folded := globe.Coarser(0, 1)
	mesh, err := folded.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if folded.Triangles()*2 > globe.Triangles() {
		t.Fatalf("%d of the globe's %d triangles are left; want under a half",
			folded.Triangles(), globe.Triangles())
	}
	b := g.bodies[0]
	b.Coarse = &world.Meshed{
		Vertices:  render.NewVertices(mesh.Vertices),
		Indices:   render.NewIndices(mesh.Indices),
		Triangles: folded.Triangles(),
		Tall:      b.Mesh.Tall,
		Image:     b.Mesh.Image,
		Poses:     b.Mesh.Poses,
	}
	coarse := g.seen(placed{at: middle, coarse: true})
	if whole.greens == 0 || coarse.greens == 0 {
		t.Fatalf("the globe's greens show in %d pixels whole and %d coarser; want both",
			whole.greens, coarse.greens)
	}
	if lo, hi := whole.greens*93/100, whole.greens; coarse.greens < lo || coarse.greens > hi {
		t.Errorf("coarser, the greens cover %d pixels, whole %d; want a few fewer",
			coarse.greens, whole.greens)
	}
	if d := coarse.greensAt - whole.greensAt; d < -1 || d > 1 {
		t.Errorf("coarser, the greens stand about column %.1f, whole about %.1f; want them "+
			"in one place", coarse.greensAt, whole.greensAt)
	}
	if d := coarse.greensRow - whole.greensRow; d < -1 || d > 1 {
		t.Errorf("coarser, the greens stand about row %.1f, whole about %.1f; want them as "+
			"high", coarse.greensRow, whole.greensRow)
	}
	if d := coarse.green / whole.green; d < 0.95 || d > 1.05 {
		t.Errorf("coarser, the greens are %.0f green, whole %.0f; want them lit alike",
			coarse.green, whole.green)
	}
	b.Coarse = nil
	if same := g.seen(placed{at: middle, coarse: true}); same.greens != whole.greens {
		t.Errorf("a model of no coarser mesh shows %d greens told to stand in it, whole %d",
			same.greens, whole.greens)
	}
}

func TestModels_AStretchedModelStandsAsTallAsItsEntityWholeAndAsACard(t *testing.T) {
	stretching = true
	defer func() { stretching = false }()
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb"),
		modelOf(t, "green.glb"))
	for _, whole := range []bool{true, false} {
		own := g.seen(placed{at: middle, whole: whole, tall: 60})
		half := g.seen(placed{at: middle, whole: whole, tall: 30})
		kept := g.seen(placed{at: middle, kind: 1, whole: whole, tall: 30})
		if own.greens == 0 {
			t.Fatalf("the model (whole %v) shows no green", whole)
		}
		if r := float32(half.greens) / float32(own.greens); r < 0.4 || r > 0.75 {
			t.Errorf("a stretched model (whole %v) on an entity half as tall shows in %d "+
				"pixels, as tall as its file says in %d; want about half as many, its top "+
				"seen as ever", whole,
				half.greens, own.greens)
		}
		if r := float32(kept.greens) / float32(own.greens); r < 0.9 || r > 1.1 {
			t.Errorf("a model not stretched (whole %v) on an entity half as tall shows in %d "+
				"pixels, as tall as its file says in %d; want it as tall", whole, kept.greens,
				own.greens)
		}
	}
}

func TestModels_AModelRestingOnASlopeLeansWithItsTopDownTheSlope(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "marked.glb"))
	level := g.seen(placed{at: middle, turn: markRight, whole: true})
	east := world.Pose{Lean: geom.NewVec(0.5, 0)}
	leant := g.seen(placed{at: middle, turn: markRight, whole: true, pose: east})
	if level.greens == 0 || leant.greens == 0 {
		t.Fatalf("the model's greens show in %d pixels level and %d leant; want both",
			level.greens, leant.greens)
	}
	// the ground rising east, its head, 60 up, stands a good 20 west of its foot
	if d := leant.greensAt - level.greensAt; d > -8 {
		t.Errorf("on ground rising east its greens stand about column %.1f, level %.1f; want "+
			"them leant west", leant.greensAt, level.greensAt)
	}
}

func TestModels_AModelLyingIsDrawnOutAsLongAndAsBroadAsItsPoseSays(t *testing.T) {
	g := newLawn(t, leftSun, air.Weather{}, false, modelOf(t, "green.glb"))
	made := g.seen(placed{at: middle, whole: true})
	same := g.seen(placed{at: middle, whole: true, pose: world.Pose{Drawn: geom.NewVec(1, 1)}})
	long := g.seen(placed{at: middle, whole: true, pose: world.Pose{Drawn: geom.NewVec(2, 1)}})
	broad := g.seen(placed{at: middle, whole: true, pose: world.Pose{Drawn: geom.NewVec(1, 2)}})
	if made.greens == 0 || same.greens != made.greens {
		t.Fatalf("the model shows %d greens as made and %d drawn out once; want as many",
			made.greens, same.greens)
	}
	for name, drawn := range map[string]shows{"long": long, "broad": broad} {
		if r := float32(drawn.greens) / float32(made.greens); r < 1.3 || r > 2.2 {
			t.Errorf("drawn out twice as %s the model shows %d greens, as made %d; want "+
				"up to twice as many", name, drawn.greens, made.greens)
		}
	}
	if long.greens == broad.greens {
		t.Errorf("twice as long and twice as broad it shows %d greens alike; want them apart",
			long.greens)
	}
}

func TestModels_AModelsHungPartIsDrawnLetDownAsItsPoseSays(t *testing.T) {
	data, err := os.ReadFile("../../../../model/internal/gltf/testdata/barrow.glb")
	if err != nil {
		t.Fatal(err)
	}
	// a metre of a red shaft made 30 long, 22 up
	m, err := model.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	g := newLawn(t, leftSun, air.Weather{}, false, m.Scaled(30))
	made := g.seen(placed{at: middle, turn: markRight, whole: true})
	down := g.seen(placed{at: middle, turn: markRight, whole: true,
		pose: world.Pose{Bend: -math.Pi / 4}})
	if made.red == 0 || down.red == 0 {
		t.Fatalf("the red shaft shows in %d pixels as made and %d let down; want both",
			made.red, down.red)
	}
	if lower := down.redRow - made.redRow; lower < 4 {
		t.Errorf("let down an eighth of a turn the shaft stands %.1f rows lower than made; "+
			"want its far end well down", lower)
	}
}
