package world

import (
	"testing"
	"time"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/render"
)

func TestFeature_IsSeenInTheFormItsDeclarationGivesEachSectorsLevel(t *testing.T) {
	ladder := lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 2, 0.5, 0.25, 0.125}}
	ladder.Rings[lod.L3] = 600
	r, v := seeing(t, ladder)
	houses := r.p.Feature(lod.Feature{
		Name:  "Houses",
		Goes:  lod.Contact,
		Shows: lod.Shown(lod.UpTo(lod.L3, 1), lod.UpTo(lod.L4, 2)),
	})
	r.p.Feature(lod.Feature{Name: "Doors", Goes: lod.Contact})
	want := levels(v)
	var forms [3]int
	seen := 0
	houses.Seen(v, func(s Showing) {
		seen++
		forms[s.Form]++
		if at := want[int(s.Box.TopLeft.X)/512]; s.Level != at || s.Form != houses.Form(at) {
			t.Errorf("sector %d at %v in form %d, want level %v and form %d", s.Sector, s.Level,
				s.Form, at, houses.Form(at))
		}
		// a pixel a unit: two thirds of the way from L3's 2 down to its 0.5
		if s.Level == lod.L3 && (s.Share < 0.33 || s.Share > 0.34) {
			t.Errorf("sector %d at L3 lies at %v of its span, want a third", s.Sector, s.Share)
		}
	})
	if forms[1] == 0 || forms[2] == 0 || forms[0] != 0 {
		t.Fatalf("the houses are seen whole in %d sectors and as bodies in %d of levels %v, "+
			"want some of each", forms[1], forms[2], want)
	}
	reported := map[string]string{}
	r.p.read.Seen().Report(func(label, value string) { reported[label] = value })
	if _, drawn := reported["Doors"]; drawn || reported["Houses"] == "" {
		t.Errorf("the panel says %q of the houses and %q of the doors, want the houses alone",
			reported["Houses"], reported["Doors"])
	}
	houses.Seen(nil, func(Showing) { t.Error("a feature seen through no view") })
	defer func() {
		if recover() == nil {
			t.Error("a feature declared twice did not panic")
		}
	}()
	r.p.Feature(lod.Feature{Name: "Houses"})
}

func TestFeature_SetCoarserIsSeenInTheFormOfTheLevelBeyond(t *testing.T) {
	ladder := lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 2, 0.5, 0.25, 0.125}}
	ladder.Rings[lod.L3] = 600
	r, v := seeing(t, ladder)
	trees := r.p.Feature(lod.Feature{
		Name:   "Trees",
		Shows:  lod.Shown(lod.UpTo(lod.L3, 1), lod.UpTo(lod.L4, 2)),
		Yields: 1,
	})
	r.p.write.Coarsen("Trees", 1)
	whole := 0
	trees.Seen(v, func(s Showing) {
		if s.Form == 1 {
			whole++
		}
		if s.Level == lod.L3 && s.Form != 2 {
			t.Errorf("a level coarser, sector %d at L3 is seen in form %d, want L4's", s.Sector,
				s.Form)
		}
	})
	if whole != 0 {
		t.Errorf("a level coarser, %d sectors of none finer than L3 are seen whole", whole)
	}
}

func TestCast_AShadowIsCastAsTheMostItsLevelLetsSays(t *testing.T) {
	for _, c := range []struct{ declared, most, want render.Casting }{
		{render.Silhouette, render.Silhouette, render.Silhouette},
		{render.Silhouette, render.Patch, render.Patch},
		{render.Silhouette, render.NoShadow, render.NoShadow},
		{render.Patch, render.Silhouette, render.Patch},
		{render.Patch, render.NoShadow, render.NoShadow},
		{render.Baked, render.NoShadow, render.Baked},
		{render.NoShadow, render.Silhouette, render.NoShadow},
	} {
		if got := cast(render.Shadowing{Cast: c.declared}, c.most).Cast; got != c.want {
			t.Errorf("declared %v where the most is %v casts %v, want %v", c.declared, c.most,
				got, c.want)
		}
	}
}

func TestDetail_TheBudgetShowsYieldingFeaturesCoarserInTheOrderDeclaredAndFinerBack(t *testing.T) {
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 1024, Height: 1000},
		Entities: EntitiesCfg{MaxCount: 100, MinSize: 1, MaxSize: 100},
	})
	lever := p.Detail()
	if lever.Following() || lever.Coarser() {
		t.Fatal("a world with no body and no feature yielding follows the frame budget")
	}
	walls := p.Feature(lod.Feature{
		Name:   "Walls",
		Shows:  lod.Shown(lod.UpTo(lod.L3, 1), lod.UpTo(lod.L5, 2)),
		Yields: 1,
	})
	roofs := p.Feature(lod.Feature{Name: "Roofs", Shows: lod.Shown(lod.UpTo(lod.L2, 1)), Yields: 2})
	p.Feature(lod.Feature{Name: "Marks", Shows: lod.Always})
	clock := time.Unix(1000, 0)
	p.now = func() time.Time { return clock }
	if !lever.Following() || !lever.Coarser() || walls.Shift() != 1 || roofs.Shift() != 0 ||
		walls.Form(lod.L3) != 2 || walls.Form(lod.L5) != 2 || walls.Form(lod.Omitted) != 0 {
		t.Fatalf("coarser once, the walls are shown %d coarser and the roofs %d, the walls at "+
			"L3 in the form %d; want the first declared alone a level coarser, its far form "+
			"held to L5", walls.Shift(), roofs.Shift(), walls.Form(lod.L3))
	}
	if !lever.Coarser() || !lever.Coarser() || lever.Coarser() || roofs.Shift() != 2 ||
		roofs.Form(lod.L0) != 1 || roofs.Form(lod.L1) != 0 {
		t.Fatalf("coarser to the end, the roofs are shown %d coarser, at L1 in the form %d; "+
			"want the two levels they yield and no further", roofs.Shift(), roofs.Form(lod.L1))
	}
	if !lever.Finer() || !lever.Finer() || roofs.Shift() != 0 || walls.Shift() != 1 ||
		!lever.Finer() || walls.Shift() != 0 || lever.Finer() {
		t.Fatalf("finer again, the roofs are shown %d coarser and the walls %d; want the last "+
			"drawn in let out first, then nothing more", roofs.Shift(), walls.Shift())
	}
	p.write.FollowBudget("Walls", false)
	p.write.Coarsen("Roofs", 1)
	if !lever.Coarser() || lever.Coarser() || walls.Shift() != 0 || roofs.Shift() != 2 {
		t.Errorf("the walls still and the roofs set a level coarser, the budget has the walls "+
			"%d coarser and the roofs %d; want the roofs alone, one more", walls.Shift(),
			roofs.Shift())
	}
	p.write.Coarsen("Marks", 1)
	if p.Res.Settings.Features["Marks"] != (Yielding{}) {
		t.Error("a feature that does not yield was set coarser")
	}
}
