package world_test

import (
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
)

func TestRead_FieldPartsCutAFieldAsItsUnfoldsTellIt(t *testing.T) {
	f := newField(t, geom.NewVec(256, 256))
	f.start(t, false)
	f.run(2)
	var parts []sector.Part
	for f.fields.All(); f.fields.Next(); {
		b := f.base.Slice(f.fields.Cursor())[0]
		parts = f.w.Read(0).FieldParts(&b, world.Field{Size: geom.NewVec(fieldSide, fieldSide)},
			nil)
	}
	if len(parts) != 4 {
		t.Fatalf("the field cut into %d parts, want the 4 sectors it covers", len(parts))
	}
	for _, u := range f.unfolded {
		if !slices.Contains(parts, sector.Part{Sector: u.Sector, Box: u.Box}) {
			t.Errorf("the Unfold of sector %d boxed %v is none of the field's parts %v", u.Sector,
				u.Box, parts)
		}
	}
}

func TestRead_UnfoldedTellsTheStretchesWhosePartsStand(t *testing.T) {
	f := newField(t, geom.NewVec(256, 256))
	f.start(t, false)
	f.run(3)
	read := f.w.Read(0)
	for _, s := range []int{0, 1, 8} {
		if !read.Unfolded(f.id(), s) {
			t.Errorf("sector %d, unfolded with its parts standing, told not unfolded", s)
		}
	}
	if read.Unfolded(f.id(), 9) {
		t.Error("the field's own sector, asleep, told unfolded")
	}
}
