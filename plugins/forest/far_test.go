package forest_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/world"
)

func TestFar_TheTreesFarOffAreThoseAnUnfoldPlants(t *testing.T) {
	g := newGrove(t, planting(forest.Stand{Jitter: 0.25, Mix: []forest.Share{
		{Tree: "oak", To: 160},
		{Tree: "pine", From: 128, To: 320},
		{Tree: "heather", From: 400},
	}}, tree{"oak", oak}, tree{"pine", pine}, tree{"heather", heather}), nil)
	far := map[string]map[geom.Vec]forest.FarTree{}
	n := 0
	for _, i := range g.p.FarSectors() {
		for _, trees := range g.p.FarTrees(i) {
			for _, tr := range trees {
				if far[tr.Kind] == nil {
					far[tr.Kind] = map[geom.Vec]forest.FarTree{}
				}
				far[tr.Kind][tr.At] = tr
				n++
			}
		}
	}
	g.run(2)
	planted := g.planted()
	if total(planted) == 0 || total(planted) != n {
		t.Fatalf("%d trees laid far off, %d planted", n, total(planted))
	}
	for name, at := range planted {
		for _, p := range at {
			tr, ok := far[name][p]
			switch {
			case !ok:
				t.Fatalf("a %s planted at %v, none laid far off there", name, p)
			case f32.Abs(tr.Turn-world.TurnOf(geom.Vec{}, p)) > 1e-3:
				t.Fatalf("the %s at %v turned %v far off, %v planted", name, p, tr.Turn,
					world.TurnOf(geom.Vec{}, p))
			case tr.Z != g.w.Read(0).GroundAt(p):
				t.Fatalf("the %s at %v stands %v up far off, the ground %v", name, p, tr.Z,
					g.w.Read(0).GroundAt(p))
			}
		}
	}
}

func TestFar_ASectorsTreesFollowTheLevelsAndScalesItIsSeenAt(t *testing.T) {
	// standard from 0.8 shown pixels a unit, coarse from 0.4, strategic from 0.2, coarse under
	g := newGroveOver(t, planting(forest.Stand{Mix: []forest.Share{{Tree: "oak"}}},
		tree{"oak", oak}), nil, lod.Ladder{
		Scales: [lod.Levels - 1]float32{0, 0, 0.8, 0.4, 0.2},
		Fold:   float32(foldAfter.Seconds()),
	})
	// a picture small enough to see the whole grove at the scales tried
	g.cam.SetViewport(10, 10)
	v := g.w.Write().NewView(g.cam)
	for _, c := range []struct {
		zoom        float32
		share, grow float32
	}{
		{zoom: 0.3, share: 1, grow: 1},
		{zoom: 0.1, share: 0.25, grow: 2},
		// within the last eighth of the range the trees shrink to nothing
		{zoom: 0.06, share: 0.0884, grow: 3.364 * 0.5625},
		{zoom: 0.04},
	} {
		g.zoom(c.zoom)
		g.run(1)
		wants := g.p.FarWants(v)
		if c.share == 0 {
			if len(wants) > 0 {
				t.Errorf("zoom %v: %d sectors draw far trees, want none", c.zoom, len(wants))
			}
			continue
		}
		if len(wants) != 8 {
			t.Fatalf("zoom %v: %d sectors draw far trees, want all 8", c.zoom, len(wants))
		}
		for _, w := range wants {
			if f32.Abs(w.Share-c.share) > 1e-3 || f32.Abs(w.Grow-c.grow) > 1e-2 || w.Parts != 1 {
				t.Errorf("zoom %v: sector %d draws %v of its trees %v times their size, of %d "+
					"parts, want %v, %v, 1", c.zoom, w.Sector, w.Share, w.Grow, w.Parts, c.share,
					c.grow)
			}
		}
	}
}

func TestFar_AtTheStandardScaleOnlyWhereTheTreesAreNotUnfoldedYet(t *testing.T) {
	g := newGrove(t, planting(forest.Stand{Mix: []forest.Share{{Tree: "oak"}}},
		tree{"oak", oak}), nil)
	v := g.w.Write().NewView(g.cam)
	g.zoom(0.5)
	// the first step tells the Unfold, the next spawns the trees
	g.run(1)
	wanted := map[int]bool{}
	for _, w := range g.p.FarWants(v) {
		wanted[w.Sector] = true
	}
	for _, i := range g.p.FarSectors() {
		if unfolded := g.p.FarUnfolded(i); wanted[i] == unfolded {
			t.Errorf("sector %d: far trees drawn %v, its trees unfolded %v", i, wanted[i], unfolded)
		}
	}
	g.run(2)
	if got := len(g.p.FarWants(v)); got != 0 {
		t.Errorf("the trees standing: %d sectors draw far trees, want none", got)
	}
}

func TestFar_ASmallShareAsksTheBoardOfItsPlotsAlone(t *testing.T) {
	g := newGrove(t, planting(forest.Stand{Mix: []forest.Share{{Tree: "oak"}}},
		tree{"oak", oak}), nil)
	allWorked, all := g.p.FarLaidTo(0, 1)
	someWorked, some := g.p.FarLaidTo(0, 1.0/16)
	if all == 0 || some == 0 || some > all/8 || someWorked > allWorked/8 {
		t.Errorf("a sixteenth of the trees laid %d of %d, asking the board of %d plots of %d; "+
			"want some 1/16 of each", some, all, someWorked, allWorked)
	}
}
