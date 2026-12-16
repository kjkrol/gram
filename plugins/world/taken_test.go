package world_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

const wallOutline = "wall"

func TestSpawnPart_WhatStandsForGoodIsLeftOutWhereAnOutlineNotItsOwnLies(t *testing.T) {
	for _, c := range []struct {
		name string
		of   fieldStage
		none bool
	}{
		{name: "a part standing for good", of: fieldStage{fixed: true}, none: true},
		{name: "a part that may move", of: fieldStage{}},
		{name: "a part on its own outline", of: fieldStage{fixed: true, own: true}},
	} {
		f := c.of
		f.at, f.walled = geom.NewVec(256, 256), true
		newFieldOf(t, &f)
		f.start(t, false)
		f.run(2)
		f.plantedIn(t, 2, 1, 8)
		got, want := len(f.bySector()[0]), plantedIn(f.id(), 0, 2)
		if want == 0 {
			t.Fatal("the field's rules plant nothing in the sector the outline lies over")
		}
		if c.none {
			want = 0
		}
		if got != want {
			t.Errorf("%s: %d stand in the sector an outline lies over, want %d", c.name, got,
				want)
		}
	}
}

func TestPreview_LeavesOutWhatWouldStandOnAnOutline(t *testing.T) {
	f := &fieldStage{at: geom.NewVec(256, 256), fixed: true, walled: true}
	newFieldOf(t, f, fieldLooks{})
	f.sheeted(t, false)
	for range 3 {
		f.cycle()
	}
	want := f.planting(2, seenAtL4...)
	if want[0] == 0 {
		t.Fatal("the field's rules plant nothing in the sector the outline lies over")
	}
	want[0] = 0
	for s, n := range f.w.SheetShots() {
		if n != want[s] {
			t.Errorf("the sheets keep %d parts of sector %d, want %d: none where the outline "+
				"lies, the rest as planted", n, s, want[s])
		}
	}
}
