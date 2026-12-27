package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
)

// a box a metre a side standing on its origin
func boxModel(t *testing.T) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("../../model/internal/gltf/testdata/box.glb")
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Read(glb)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestABridgesPiersAndRailingAreBakedOfTheirModels(t *testing.T) {
	box := boxModel(t)
	worked, dir := bakedBandsBy(t, "testdata/valley", false, nil, Baking{Pier: box, Rail: box})
	near, far := bakedTriangles(t, dir, lod.L3), bakedTriangles(t, dir, lod.L4)
	level := func(tr zdTri, h float32) bool {
		return math.Abs(float64(tr.z[0]-h)) < 0.05 && math.Abs(float64(tr.z[1]-h)) < 0.05 &&
			math.Abs(float64(tr.z[2]-h)) < 0.05
	}
	bridges := 0
	for _, d := range worked.Off().Decks {
		if d.Tube {
			continue
		}
		bridges++
		long := float64(d.Length())
		edge := float64(max(-d.Bands[0].From, d.Bands[len(d.Bands)-1].To))
		// the tops of the railing's boxes, two triangles a stretch a side, and of the piers'
		tops, caps, afar := 0, 0, 0
		for _, tr := range near {
			along, off := footOn(d.Path, tr.mid())
			if tr.kind != Pavement || off > edge+0.05 || along < 0.5 ||
				along > long-0.5 {
				continue
			}
			deck := d.Height(float32(along), 0)
			switch {
			case tr.z[0] > deck+0.9 && tr.z[0] < deck+1.4 &&
				math.Abs(float64(tr.z[1]-tr.z[0])) < 0.2 &&
				math.Abs(float64(tr.z[2]-tr.z[0])) < 0.2:
				if off < edge-1.05 {
					t.Fatalf("a railing's top %g m off the deck's line, its edge %g m off",
						off, edge)
				}
				tops++
			case level(tr, deck-deckFace):
				caps++
			}
		}
		for _, tr := range far {
			along, off := footOn(d.Path, tr.mid())
			deck := d.Height(float32(along), 0)
			if tr.kind == Pavement && off <= edge+0.05 && tr.z[0] > deck+0.9 &&
				tr.z[1] > deck+0.9 && tr.z[2] > deck+0.9 {
				afar++
			}
		}
		// a stretch's ends' triangles lie within half a metre of the deck's ends: left out
		if want := 4 * (int(math.Round(long)) - 2); tops < want {
			t.Errorf("a bridge %g m long is railed by %d tops of its railing's boxes: %d",
				long, tops, want)
		}
		if caps < 2 {
			t.Errorf("a bridge %g m long: %d faces of its piers' model under its slab", long,
				caps)
		}
		if afar != 0 {
			t.Errorf("a bridge is railed at L4 by %d triangles: by none", afar)
		}
	}
	if bridges == 0 {
		t.Fatal("the level has no bridge")
	}
}

// TestABridgesPiersStandAsFarApartAndOfTheSurfacesTheGameSays bakes the valley's bridge on the
// box's piers and railing twice: as the game says nothing, the piers 24 m apart in Pavement, and
// with them 12 m apart in a surface of its own, its deck's edges in that too, and the railing in
// another
func TestABridgesPiersStandAsFarApartAndOfTheSurfacesTheGameSays(t *testing.T) {
	box := boxModel(t)
	structure, railing := Kinds+1, Kinds+2
	piers := func(b Baking, kind Kind) (int, int, int) {
		worked, dir := bakedBandsBy(t, "testdata/valley", false, nil, b)
		at := map[int]bool{}
		rails, faces := 0, 0
		for _, d := range worked.Off().Decks {
			if d.Tube {
				continue
			}
			for _, tr := range bakedTriangles(t, dir, lod.L3) {
				along, _ := footOn(d.Path, tr.mid())
				deck := d.Height(float32(along), 0)
				if tr.kind == kind && math.Abs(float64(tr.z[0]-(deck-deckFace))) < 0.05 {
					at[int(math.Round(along/4))] = true
				}
				if tr.kind == railing && tr.z[0] > deck+0.9 {
					rails++
				}
				if tr.kind == kind && max(tr.z[0], tr.z[1], tr.z[2]) > deck-0.05 {
					faces++
				}
			}
		}
		return len(at), rails, faces
	}
	plain, plainRails, _ := piers(Baking{Pier: box, Rail: box}, Pavement)
	near, rails, faces := piers(Baking{Pier: box, Rail: box, Structure: structure,
		Railing: railing, Span: func(string) float32 { return 12 }}, structure)
	if faces == 0 {
		t.Error("no edge of the bridge's deck is drawn in the structure's surface")
	}
	if plain == 0 || near <= plain {
		t.Errorf("the bridge stands on piers at %d places 24 m apart and at %d 12 m apart",
			plain, near)
	}
	if plainRails != 0 || rails == 0 {
		t.Errorf("the railing's tops in a surface of the game's: %d as it says nothing, %d as "+
			"it says one", plainRails, rails)
	}
}
