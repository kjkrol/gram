package forest_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

const woodCell = "wood"

// cells has the board's cells of the grove's kind but those between the cells from and to,
// which are of the kind named other, none where it is empty
func cells(from, to [2]uint32, other string) func(b *board.Plugin) {
	return func(b *board.Plugin) {
		bd := b.Write().Board()
		g := b.Read(0).Board().Grid.(grid.Lattice)
		for y := range uint32(rows) {
			for x := range uint32(cols) {
				name := groveCell
				if x >= from[0] && x < to[0] && y >= from[1] && y < to[1] {
					name = other
				}
				bd.Set(g.At(x, y), cell.Kind{Name: cell.Named(name), Pace: 1, Allows: cell.Land})
			}
		}
	}
}

// dense is three oaks and pines a cell of the grove: their plots 8 apart, a tree asked round
// 20 off, the oaks' crown
var dense = forest.Stand{
	Cells:   []string{groveCell},
	Density: 3,
	Jitter:  0.25,
	Mix:     []forest.Share{{Tree: "oak"}, {Tree: "pine"}},
}

const round = 20

// standing are the places of the trees of each kind
func standing(planted map[string][]geom.Vec) map[geom.Vec]string {
	got := map[geom.Vec]string{}
	for name, at := range planted {
		for _, p := range at {
			got[p] = name
		}
	}
	return got
}

func placesOf(trees []forest.FarTree) map[geom.Vec]string {
	got := map[geom.Vec]string{}
	for _, tr := range trees {
		got[tr.At] = tr.Kind
	}
	return got
}

// massedGrove is the grove of oaks and pines stand plants, its cells laid as lay says, seen at
// L3 and unfolded, with its view
func massedGrove(t *testing.T, stand forest.Stand, lay func(b *board.Plugin),
	ladder lod.Ladder) (*grove, *view.View) {
	t.Helper()
	g := newGroveOver(t, planting(stand, tree{"oak", oak}, tree{"pine", pine}), lay, ladder)
	v := g.w.Write().NewView(g.cam)
	// the Unfold, the trees spawned, the stretch standing unfolded
	g.run(3)
	return g, v
}

var groveLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{0, 0, 0.8, 0.4},
	Fold:   float32(foldAfter.Seconds()),
}

// split checks the trees a massed grove stands as entities and those it draws are, one for one,
// those an unmassed one plants, and returns them; a tree spawned off the forest's middle after
// its Unfold stands a bit or two off where the Unfold stands it
func split(t *testing.T, g *grove, v *view.View, want map[geom.Vec]string) (edge,
	within map[geom.Vec]string) {
	t.Helper()
	edge, within = standing(g.planted()), placesOf(g.p.FarDrawnBy(v))
	if len(edge) == 0 || len(within) == 0 {
		t.Fatalf("%d trees stand as entities and %d within the forest, want both", len(edge),
			len(within))
	}
	drawn := keyed(within)
	for at, name := range edge {
		if _, ok := drawn.near(at); ok {
			t.Fatalf("the %s at %v stands as an entity and is drawn within the forest", name, at)
		}
	}
	if len(edge)+len(within) != len(want) {
		t.Fatalf("%d trees as entities and %d within the forest, %d planted unmassed", len(edge),
			len(within), len(want))
	}
	planted := keyed(want)
	for _, trees := range []map[geom.Vec]string{edge, within} {
		for at, name := range trees {
			if got, _ := planted.near(at); got != name {
				t.Fatalf("a %s at %v, where the forest unmassed plants %q", name, at, got)
			}
		}
	}
	return edge, within
}

// near are places of trees by the square of a sixteenth of a unit they lie in
type near map[[2]int32]map[geom.Vec]string

func keyOf(at geom.Vec) [2]int32 {
	return [2]int32{int32(math.Floor(float64(at.X) * 16)), int32(math.Floor(float64(at.Y) * 16))}
}

func keyed(trees map[geom.Vec]string) near {
	n := near{}
	for at, name := range trees {
		k := keyOf(at)
		if n[k] == nil {
			n[k] = map[geom.Vec]string{}
		}
		n[k][at] = name
	}
	return n
}

// near is the kind of the tree within a fiftieth of a unit of at
func (n near) near(at geom.Vec) (string, bool) {
	k := keyOf(at)
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			for p, name := range n[[2]int32{k[0] + dx, k[1] + dy}] {
				if f32abs(p.X-at.X) <= 0.02 && f32abs(p.Y-at.Y) <= 0.02 {
					return name, true
				}
			}
		}
	}
	return "", false
}

// allGrove is every cell the grove's
var allGrove = cells([2]uint32{}, [2]uint32{}, "")

// a glade of 8 by 8 cells in the grove's middle
var gladeFrom, gladeTo = [2]uint32{24, 8}, [2]uint32{32, 16}

func TestMassed_ATreeWithTreesAllRoundStandsAsNoEntityTheOthersAsTheyDid(t *testing.T) {
	glade := cells(gladeFrom, gladeTo, "glade")
	g0, _ := massedGrove(t, dense, glade, groveLadder)
	planted := standing(g0.planted())
	massed := dense
	massed.Massed = true
	g, v := massedGrove(t, massed, glade, groveLadder)
	edge, within := split(t, g, v, planted)
	box := geom.NewAABB(geom.NewVec(float32(gladeFrom[0])*cellSize,
		float32(gladeFrom[1])*cellSize), geom.NewVec(float32(gladeTo[0])*cellSize,
		float32(gladeTo[1])*cellSize))
	seam := 0
	for at, name := range planted {
		_, isEdge := edge[at]
		// beside the glade across, a tree has the glade the way it is asked
		beside := at.Y > box.TopLeft.Y && at.Y < box.BottomRight.Y &&
			(at.X < box.TopLeft.X && at.X > box.TopLeft.X-round ||
				at.X > box.BottomRight.X && at.X < box.BottomRight.X+round)
		if beside && !isEdge {
			t.Errorf("the %s at %v beside the glade stands within the forest", name, at)
		}
		// a round and more from the glade and the world's edges, the forest is all round
		far := at.X > round*1.01 && at.X < width-round*1.01 && at.Y > round*1.01 &&
			at.Y < height-round*1.01 && (at.X < box.TopLeft.X-round*1.01 ||
			at.X > box.BottomRight.X+round*1.01 || at.Y < box.TopLeft.Y-round*1.01 ||
			at.Y > box.BottomRight.Y+round*1.01)
		if far && isEdge {
			t.Errorf("the %s at %v, the forest all round it, stands as an entity", name, at)
		}
		if _, in := within[at]; in && f32abs(at.X-sectorSide) < round {
			seam++
		}
	}
	if seam == 0 {
		t.Error("no tree within the forest by the seam of its sectors: the seam stops it")
	}
}

func TestMassed_TwoMassedStandsSideBySideAreOneForestWithin(t *testing.T) {
	for _, massed := range []bool{true, false} {
		east := forest.Stand{Cells: []string{woodCell}, Density: 3, Massed: massed,
			Mix: []forest.Share{{Tree: "pine"}}}
		west := dense
		west.Massed = true
		f := woods{
			trees: []tree{{"oak", oak}, {"pine", pine}},
			plays: []string{"west", "east"},
			rules: func(p *forest.Plugin) {
				p.Stands().Define("west", west)
				p.Stands().Define("east", east)
			},
		}
		g := newGroveOver(t, f, cells([2]uint32{cols / 2, 0}, [2]uint32{cols, rows}, woodCell),
			groveLadder)
		v := g.w.Write().NewView(g.cam)
		g.run(3)
		edge := standing(g.planted())
		within := placesOf(g.p.FarDrawnBy(v))
		by := 0
		for at, name := range edge {
			if f32abs(at.X-width/2) < round/2 && at.Y > 2*round && at.Y < height-2*round {
				by++
				if massed && name == "oak" {
					t.Errorf("the oak at %v by a massed stand stands as an entity", at)
				}
			}
		}
		for at, name := range within {
			if !massed && name == "oak" && f32abs(at.X-width/2) < round/2 {
				t.Errorf("the oak at %v by a stand not massed stands within the forest", at)
			}
		}
		if !massed && by == 0 {
			t.Error("no tree by the stand not massed stands as an entity")
		}
	}
}

// closeLadder is the grove's ladder with the close scale's coarser rung from 1.6
var closeLadder = lod.Ladder{
	Scales: [lod.Levels - 1]float32{0, 1.6, 0.8, 0.4},
	Fold:   float32(foldAfter.Seconds()),
}

func TestMassed_AtTheCloseScaleEveryTreeStandsAsAnEntityTillTheSectorComesBack(t *testing.T) {
	g0, _ := massedGrove(t, dense, allGrove, closeLadder)
	planted := standing(g0.planted())
	massed := dense
	massed.Massed = true
	g, v := massedGrove(t, massed, allGrove, closeLadder)
	edge, within := split(t, g, v, planted)
	g.zoom(2)
	g.run(4)
	if got := standing(g.planted()); len(got) != len(planted) {
		t.Fatalf("at the close scale %d trees stand as entities, want all %d", len(got),
			len(planted))
	}
	if got := g.p.FarDrawnBy(v); len(got) != 0 {
		t.Errorf("at the close scale %d trees are drawn within the forest, want none", len(got))
	}
	g.zoom(0.5)
	g.run(int(foldAfter/frame) + 4)
	if got := standing(g.planted()); len(got) != len(edge) {
		t.Errorf("back at the standard scale %d trees stand as entities, want the %d at the "+
			"forest's edges", len(got), len(edge))
	}
	if got := placesOf(g.p.FarDrawnBy(v)); len(got) != len(within) {
		t.Errorf("back at the standard scale %d trees are drawn within the forest, want %d",
			len(got), len(within))
	}
	g.zoom(2)
	g.run(4)
	if got := standing(g.planted()); len(got) != len(planted) {
		t.Errorf("at the close scale again %d trees stand as entities, want all %d", len(got),
			len(planted))
	}
}

// lie lays an outline over the grove's middle row of cells, west to east
func lie(g *grove) geom.AABB {
	lot := geom.NewAABB(geom.NewVec(0, 496), geom.NewVec(width, 528))
	outlines := g.w.Write().Outlines()
	outlines.Kind("road")
	outlines.Lay(outline.Outline{Kind: outlines.Named("road"), Ring: []geom.Vec{lot.TopLeft,
		geom.NewVec(lot.BottomRight.X, lot.TopLeft.Y), lot.BottomRight,
		geom.NewVec(lot.TopLeft.X, lot.BottomRight.Y)}})
	return lot
}

func TestMassed_ARoadThroughTheForestTakesItsTreesAwayAndStandsThoseAtItsEdge(t *testing.T) {
	g0, _ := massedGrove(t, dense, allGrove, groveLadder)
	lie(g0)
	g0.run(3)
	planted := standing(g0.planted())
	massed := dense
	massed.Massed = true
	g, v := massedGrove(t, massed, allGrove, groveLadder)
	before := placesOf(g.p.FarDrawnBy(v))
	lot := lie(g)
	g.run(3)
	edge, within := split(t, g, v, planted)
	came := 0
	was := keyed(before)
	for at := range edge {
		if _, ok := was.near(at); ok {
			came++
		}
	}
	for at, name := range within {
		if at.Y > lot.TopLeft.Y-oak.Crown/2 && at.Y < lot.BottomRight.Y+oak.Crown/2 {
			t.Errorf("the %s at %v is drawn on the road", name, at)
		}
	}
	if came == 0 {
		t.Error("no tree within the forest came to stand as an entity at the road's edge")
	}
}

func TestMassed_ALoadedForestStandsItsTreesWithinOnceAndTakesThemInAsBefore(t *testing.T) {
	t.Chdir(t.TempDir())
	massed := dense
	massed.Massed = true
	f := planting(massed, tree{"oak", oak}, tree{"pine", pine})
	g, _ := massedGrove(t, massed, allGrove, closeLadder)
	edge := len(g.planted()["oak"]) + len(g.planted()["pine"])
	g.zoom(2)
	g.run(4)
	count := g.w.Res.Telemetry.Count
	if err := g.eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	l := groveOf(t, f, allGrove, closeLadder, true)
	l.zoom(2)
	l.run(4)
	if got := l.w.Res.Telemetry.Count; got != count {
		t.Fatalf("loaded at the close scale, %d entities, want the %d saved: none twice", got,
			count)
	}
	l.zoom(0.5)
	l.run(int(foldAfter/frame) + 4)
	if got := len(l.planted()["oak"]) + len(l.planted()["pine"]); got != edge {
		t.Errorf("loaded and back at the standard scale, %d trees stand as entities, want the "+
			"%d at the forest's edges", got, edge)
	}
}

// shadows are the blocks the light publishes for the ground to bake
func (g *grove) shadows() []render.Block {
	g.light.Publish()
	g.light.Swap()
	var out []render.Block
	for _, c := range g.w.Read(0).Lights().Casts {
		out = append(out, c.Blocks...)
	}
	return out
}

// casting checks the light bakes the shadows of every tree standing as an entity and of every
// tree drawn within the forest, each of these at its foot and as tall as its kind, and returns
// how many trees stand within
func casting(t *testing.T, g *grove, v *view.View, when string) int {
	t.Helper()
	edge, within := total(g.planted()), g.p.FarDrawnBy(v)
	blocks := g.shadows()
	if len(blocks) != edge+len(within) {
		t.Fatalf("%s, the light bakes %d shadows of %d trees standing as entities and %d within "+
			"the forest, want one each", when, len(blocks), edge, len(within))
	}
	at := keyed(map[geom.Vec]string{})
	tall := map[geom.Vec]render.Block{}
	for _, b := range blocks {
		c := geom.NewVec(b.X, b.Y)
		k := keyOf(c)
		if at[k] == nil {
			at[k] = map[geom.Vec]string{}
		}
		at[k][c] = ""
		tall[c] = b
	}
	for _, tr := range within {
		k := keyOf(tr.At)
		var b render.Block
		found := false
		for dy := int32(-1); dy <= 1 && !found; dy++ {
			for dx := int32(-1); dx <= 1 && !found; dx++ {
				for c := range at[[2]int32{k[0] + dx, k[1] + dy}] {
					if f32abs(c.X-tr.At.X) <= 0.02 && f32abs(c.Y-tr.At.Y) <= 0.02 {
						b, found = tall[c], true
					}
				}
			}
		}
		height := g.p.Types().Named(tr.Kind).Spec().Height
		if !found || b.Bottom != tr.Z || f32abs(b.Top-b.Bottom-height) > 0.01 {
			t.Fatalf("%s, the %s within the forest at %v on ground %v casts %v, want a block at "+
				"its foot %v tall", when, tr.Kind, tr.At, tr.Z, b, height)
		}
	}
	return len(within)
}

func TestMassed_ATreeWithinTheForestCastsThroughTheLightTheShadowItsEntityWould(t *testing.T) {
	massed := dense
	massed.Massed = true
	f := planting(massed, tree{"oak", oak}, tree{"pine", pine})
	f.lit = true
	g := newGroveOver(t, f, allGrove, closeLadder)
	v := g.w.Write().NewView(g.cam)
	g.zoom(1)
	g.run(3)
	within := casting(t, g, v, "unfolded at L2")
	if within == 0 {
		t.Fatal("no tree stands within the forest at L2")
	}
	g.zoom(2)
	g.run(4)
	if n := casting(t, g, v, "at the close scale"); n != 0 {
		t.Errorf("at the close scale %d trees are drawn within the forest, want none", n)
	}
	g.zoom(1)
	g.run(int(foldAfter/frame) + 4)
	if n := casting(t, g, v, "back at L2"); n != within {
		t.Errorf("back at L2 %d trees cast within the forest, want the %d before", n, within)
	}
	lie(g)
	g.run(3)
	if n := casting(t, g, v, "a road laid through the forest"); n >= within {
		t.Errorf("a road laid through the forest, %d trees cast within it, want fewer than the "+
			"%d before", n, within)
	}
	g.zoom(0.25)
	g.run(int(foldAfter/frame) + 4)
	if n := len(g.shadows()); n != 0 {
		t.Errorf("the forest folded, the light bakes %d shadows, want none", n)
	}
}

func TestMassed_FelledCountsTheTreesStandingAsEntities(t *testing.T) {
	massed := dense
	massed.Massed = true
	g := newGrove(t, woods{
		trees: []tree{{"oak", oak}, {"pine", pine}},
		plays: []string{"whole"},
		rules: func(p *forest.Plugin) {
			thinned := p.World().Write().Effects().Named(thinnedEf)
			p.Stands().Define("whole", massed, act.Branch[world.Fold]{
				Name: "thin",
				When: cond.Self.If(p.Stands().Felled(massed)),
				Then: act.Self.Put(thinned),
			})
		},
	}, cells(gladeFrom, gladeTo, "glade"))
	g.run(3)
	fx := g.w.Write().Effects()
	thinned := fx.Named(thinnedEf)
	g.zoom(0.25)
	g.run(int(foldAfter/frame) + 4)
	if fx.Has(g.forest(), thinned) {
		t.Fatal("the forest folded with every tree standing as an entity is felled")
	}
	g.zoom(0.5)
	g.run(3)
	g.fell()
	g.zoom(0.25)
	g.run(int(foldAfter/frame) + 4)
	if !fx.Has(g.forest(), thinned) {
		t.Error("the forest folded short of a tree is not felled")
	}
}

func TestMassed_AStandMixingASolidKindOrPlantingAsAnEffectSaysIsRefused(t *testing.T) {
	solid := oak
	solid.Solid = true
	refused := func(stand forest.Stand) string {
		var msg string
		func() {
			defer func() { msg = fmt.Sprint(recover()) }()
			newGrove(t, planting(stand, tree{"oak", solid}, tree{"pine", pine}), allGrove)
		}()
		return msg
	}
	massed := dense
	massed.Massed = true
	if msg := refused(massed); !strings.Contains(msg, `"oak"`) ||
		!strings.Contains(msg, "Solid") {
		t.Errorf("a massed stand of a Solid oak: %q, want it refused naming the oak", msg)
	}
	when := massed
	when.Mix, when.When = []forest.Share{{Tree: "pine"}}, cond.Self.If(cond.Always)
	if msg := refused(when); !strings.Contains(msg, "effect") {
		t.Errorf("a massed stand planting as an effect says: %q, want it refused", msg)
	}
}

func TestMassed_ATreeWithinTheForestIsDrawnInThePixelsItsEntityWouldStandIn(t *testing.T) {
	gputest.Need(t)
	bodied := oak
	bodied.Parts = sided
	sparse := forest.Stand{Cells: []string{groveCell}, Density: 0.5, Massed: true,
		Mix: []forest.Share{{Tree: "oak"}}}
	g := newGrove(t, planting(sparse, tree{"oak", bodied}), allGrove)
	v := g.w.Write().NewView(g.cam)
	g.run(3)
	if err := g.eng.Frame(); err != nil {
		t.Fatal(err)
	}
	within := g.p.FarDrawnBy(v)
	// one with no other within a crown and a bit, its card alone over its pixels
	var lone forest.FarTree
	found := false
	for _, a := range within {
		clear := true
		for _, b := range within {
			if a.At != b.At && f32abs(a.At.X-b.At.X) < 24 && f32abs(a.At.Y-b.At.Y) < 24 {
				clear = false
				break
			}
		}
		if clear && a.At.X > 64 && a.At.Y > 64 && a.At.X < width-64 && a.At.Y < height-64 {
			lone, found = a, true
			break
		}
	}
	if !found {
		t.Fatal("no tree within the forest stands alone over its pixels")
	}
	cam := lookingAt([3]float32{lone.At.X, lone.At.Y, lone.Z + 20}, geom.NewVec(1, 0),
		math.Pi/2-0.01)
	// its view over the tree, its lines of sight its own
	cam.CenterOn(lone.At.X, lone.At.Y, 0)
	g.w.Write().NewView(cam)
	g.run(1)
	shot := func(show func()) []byte {
		comp := render.NewComposer(depthOnly{}, g.p.FarSource())
		comp.Light(func() *render.Lights {
			return &render.Lights{Sun: render.Distant{Dir: [3]float32{0.3, 0.2, 1}, Strength: 1,
				Ambient: 0.4}}
		})
		screen := render.NewImage(shotSide, shotSide)
		for range 2 {
			show()
			comp.DrawWorld(screen, cam)
		}
		pix := make([]byte, 4*shotSide*shotSide)
		screen.ReadPixels(pix)
		return pix
	}
	drawn := shot(func() { g.p.FarPublish() })
	entity := shot(func() { g.p.FarShow(cam, []forest.FarTree{lone}, 1) })
	n := 0
	for k := 0; k < len(entity); k += 4 {
		if entity[k+3] < 128 {
			continue
		}
		n++
		for c := range 4 {
			if d := int(drawn[k+c]) - int(entity[k+c]); d < -3 || d > 3 {
				t.Fatalf("pixel %d of the tree's card is %v drawn within the forest, %v where "+
					"its entity would stand", k/4, drawn[k:k+4], entity[k:k+4])
			}
		}
	}
	if n == 0 {
		t.Fatal("nothing drawn of the tree where its entity would stand")
	}
}
