package buildings

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// an L 72 by 68, its wings 32 and 40 wide, the notch at its south-east
var ell = [][2]float32{{100, 80}, {172, 80}, {172, 112}, {140, 112}, {140, 148}, {100, 148}}

func kitSpec(t *testing.T, roof Roof) Spec {
	return Spec{Storey: 12, Floors: 2, Kit: Kit{Bay: 12, Wall: redBox(t, 12), Roof: roof,
		Pitch: 0.5, Parapet: 2}}
}

func level(geom.Vec) float32 { return 10 }

func TestAssembled_AWallTakesTheBaysNearestItsLengthEachStretchedToFillIt(t *testing.T) {
	spec := kitSpec(t, Hip)
	b := spec.of(boxed(Row{Ring: ell, Floors: 3, Doors: [][2]float32{{120, 148}}}))
	a := assembleOn(spec, b, level, nil)
	if len(a.walls) != 6 {
		t.Fatalf("an L stands %d walls, want 6", len(a.walls))
	}
	// its walls 72, 32, 32, 36, 40 and 68 long: 6, 3, 3, 3, 3 and 6 bays, three storeys each
	n, doors := 0, 0
	a.bays(spec, b, 0, func(which string, f [modelFloats]float32) {
		n++
		if which == kitDoor {
			doors++
		}
		if f[7] < 0.85 || f[7] > 1.15 {
			t.Errorf("a bay is stretched %v times, want within a sixth of its width", f[7])
		}
		if storey := (f[2] - 10) / 12; storey != f32.Floor(storey) || storey < 0 || storey > 2 {
			t.Errorf("a bay stands at %v, want on a storey's floor over the ground at 10", f[2])
		}
	})
	if n != 24*3 {
		t.Errorf("%d bays, want 24 a storey on three", n)
	}
	// no bay of the kit is a door's: its ground bay stands for it
	if doors != 0 || len(a.doors) != 1 {
		t.Errorf("%d door bays of a kit with none, %d doors placed; want none and one", doors,
			len(a.doors))
	}
	for at := range a.doors {
		if w := a.walls[at[0]]; w.a.Y != 148 || w.b.Y != 148 || at[1] != 1 {
			t.Errorf("the door at (120, 148) stands in the bay %d of the wall from %v to %v, "+
				"want in the middle one of the south wall", at[1], w.a, w.b)
		}
	}
}

func TestAssembled_PlainlyEveryWallIsPaintedWholeOnlyThoseNoBayStandsIn(t *testing.T) {
	spec := kitSpec(t, Flat)
	b := spec.of(boxed(Row{Ring: ell}))
	a := assembleOn(spec, b, level, func(before, _ geom.Vec) bool { return before.Y < 80 })
	plain := a.slabs(nil, spec, b, 0, true, false)
	if len(plain) != 6*solidFloats {
		t.Fatalf("plainly %d floats, want a slab a wall, %d", len(plain), 6*solidFloats)
	}
	for i := 0; i < len(plain); i += solidFloats {
		north := plain[i+1] < 82
		if bay := plain[i+11]; north != (bay == 0) {
			t.Errorf("the slab at y %v has the bay %v, want windows on every wall but the "+
				"one another building stands against", plain[i+1], bay)
		}
		if plain[i+2] != 10 || plain[i+3] != 10+24+2 {
			t.Errorf("a slab stands from %v to %v, want from the ground at 10 to the parapet "+
				"2 over two storeys", plain[i+2], plain[i+3])
		}
	}
	// whole, the wall against the other building alone, on level ground no footing
	whole := a.slabs(nil, spec, b, 0, false, false)
	if len(whole) != solidFloats || whole[1] > 82 {
		t.Errorf("whole %d floats, want the north wall's slab alone", len(whole))
	}
	// with those the bays stand in, painted, every wall stands once: none is lost plainly
	bayed := a.slabs(nil, spec, b, 0, true, true)
	if len(bayed)+len(whole) != len(plain) {
		t.Fatalf("%d floats of bayed walls and %d of the others, want %d between them",
			len(bayed), len(whole), len(plain))
	}
	for i := 0; i < len(bayed); i += solidFloats {
		if bayed[i+11] == 0 || bayed[i+1] < 82 {
			t.Errorf("the bayed slab at y %v has the bay %v, want a wall with windows",
				bayed[i+1], bayed[i+11])
		}
	}
}

func TestRoof_AHipRunsInAsFarAsTheOutlineLetsItLevelOverTheRest(t *testing.T) {
	for _, roof := range []Roof{Flat, Hip} {
		spec := kitSpec(t, roof)
		b := spec.of(boxed(Row{Ring: ell}))
		a := assembleOn(spec, b, level, nil)
		laid := a.roof(nil, spec, 0)
		if len(laid) == 0 || len(laid)%roofFloats != 0 {
			t.Fatalf("the roof %d is %d floats", roof, len(laid))
		}
		var covered, top float32
		for i := 0; i < len(laid); i += roofFloats {
			p, q, r := laid[i:i+3], laid[i+4:i+7], laid[i+8:i+11]
			covered += f32.Abs((q[0]-p[0])*(r[1]-p[1])-(q[1]-p[1])*(r[0]-p[0])) / 2
			top = max(top, p[2], q[2], r[2])
		}
		// the L covers 72·68 less the notch's 32·36
		switch roof {
		case Flat:
			if f32.Abs(covered-3744) > 1 || top != 34 {
				t.Errorf("a flat roof covers %v up to %v, want the outline's 3744 at the "+
					"eaves, 34", covered, top)
			}
		case Hip:
			// its narrow wing 32 wide: the slopes run 16 in, rising 8
			if covered < 3744 || f32.Abs(top-42) > 0.2 {
				t.Errorf("a hip covers %v up to %v, want the outline and its eaves, up to 8 "+
					"over the eaves at 34", covered, top)
			}
		}
	}
}

func TestMoved_AnOutlineMovedInPastItsNarrowestIsRefused(t *testing.T) {
	spec := kitSpec(t, Hip)
	ring := spec.of(boxed(Row{Ring: ell})).ring()
	by := func(d float32) []float32 { return []float32{d, d, d, d, d, d} }
	if in, ok := moved(ring, by(10)); !ok || len(in) != 6 {
		t.Fatalf("moved in by 10 it is refused, want a smaller L")
	}
	if _, ok := moved(ring, by(17)); ok {
		t.Errorf("moved in by 17, past half its wing of 32, it is taken; want it refused")
	}
	out, ok := moved(ring, by(-2))
	if !ok || out[0].X != 98 || out[0].Y != 78 {
		t.Errorf("moved out by 2 its first corner lies at %v, want at (98, 78)", out[0])
	}
}

func TestTriangles_ANotchedOutlineIsCutIntoTrianglesWithinIt(t *testing.T) {
	spec := kitSpec(t, Hip)
	ring := spec.of(boxed(Row{Ring: ell})).ring()
	cut := triangles(ring)
	if len(cut) != 4 {
		t.Fatalf("an L of six corners is cut into %d triangles, want 4", len(cut))
	}
	for _, c := range cut {
		mid := geom.NewVec((ring[c[0]].X+ring[c[1]].X+ring[c[2]].X)/3,
			(ring[c[0]].Y+ring[c[1]].Y+ring[c[2]].Y)/3)
		if !ringHolds(ring, mid) {
			t.Errorf("the triangle %v has its middle %v out of the outline", c, mid)
		}
	}
}
