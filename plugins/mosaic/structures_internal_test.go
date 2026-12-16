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
