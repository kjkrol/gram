package world

import (
	"testing"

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
