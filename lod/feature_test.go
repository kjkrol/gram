package lod_test

import (
	"testing"

	"github.com/kjkrol/gram/lod"
)

func TestShown_LaysSpansOneAfterAnotherAndNonePastTheLast(t *testing.T) {
	got := lod.Shown(lod.UpTo(lod.L3, 1), lod.UpTo(lod.L5, 2))
	if want := (lod.Forms{1, 1, 1, 1, 2, 2, 0}); got != want {
		t.Errorf("whole to L3 and bodies to L5 is %v, want %v", got, want)
	}
	if got := lod.Shown(lod.UpTo(lod.L4, 3)); got != (lod.Forms{3, 3, 3, 3, 3, 0, 0}) {
		t.Errorf("one form to L4 is %v", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("a span ending at Omitted did not panic")
		}
	}()
	lod.Shown(lod.UpTo(lod.Omitted, 1))
}

func TestForms_CoarserShowsEachLevelAsTheOnePastItAndHoldsTheLast(t *testing.T) {
	f := lod.Shown(lod.UpTo(lod.L3, 1), lod.UpTo(lod.L5, 2))
	if got, want := f.Coarser(1), (lod.Forms{1, 1, 1, 2, 2, 2, 0}); got != want {
		t.Errorf("a level coarser is %v, want %v", got, want)
	}
	if got, want := f.Coarser(9), (lod.Forms{2, 2, 2, 2, 2, 2, 0}); got != want {
		t.Errorf("nine levels coarser is %v, want %v", got, want)
	}
	if f.Coarser(0) != f {
		t.Error("no level coarser is another table")
	}
}

func TestLadder_ShareRunsFromTheFineEndOfALevelsScalesToItsCoarseOne(t *testing.T) {
	l := lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 2, 1, 0.5, 0.25}}
	for _, c := range []struct {
		level lod.Level
		scale float32
		want  float32
	}{
		{lod.L3, 2, 1},
		{lod.L3, 1.5, 0.5},
		{lod.L3, 1, 0},
		{lod.L3, 0.2, 0},
		{lod.L5, 0.375, 0.5},
		{lod.L2, 5, 1},
		{lod.L0, 5, 1},
	} {
		if got := l.Share(c.level, c.scale); got != c.want {
			t.Errorf("at %v a scale of %v lies at %v of its span, want %v", c.level, c.scale,
				got, c.want)
		}
	}
}

func TestFeature_CheckWantsANameAndNoFormAtOmitted(t *testing.T) {
	lod.Feature{Name: "houses", Goes: lod.Contact, Shows: lod.Always}.Check()
	for name, f := range map[string]lod.Feature{
		"no name":              {Shows: lod.Always},
		"drawn at Omitted":     {Name: "x", Shows: lod.Forms{1, 1, 1, 1, 1, 1, 1}},
		"paces that cannot be": {Name: "x", Goes: lod.Paces{0, 1}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a feature of %s did not panic", name)
				}
			}()
			f.Check()
		}()
	}
}
