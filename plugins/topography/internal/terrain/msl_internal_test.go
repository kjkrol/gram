package terrain

import (
	"fmt"
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/render/gputest"
)

func TestTerrainShaders_AreWrittenForMetal(t *testing.T) {
	for l := lod.Standard; l < lod.Omitted; l++ {
		for g, s := range byLevel[l] {
			if s == nil {
				continue
			}
			t.Run(fmt.Sprintf("L%d grain %d", l, g), func(t *testing.T) {
				gputest.Metal(t, s.Source())
			})
		}
	}
}

// The grain is drawn close over middle at the close scale, in relief at L0, the middle alone at
// the standard one and none past it, each level by a shader of that form or, where none was
// made, the finest coarser one.
func TestTerrain_DrawsTheGrainInTheFormOfItsLevel(t *testing.T) {
	want := lod.Forms{ReliefGrain, CloseGrain, MiddleGrain, MiddleGrain, 0, 0, 0}
	if GrainForms != want {
		t.Errorf("the grain's forms %v, want %v", GrainForms, want)
	}
	for l := range lod.Omitted {
		if s := shaderFor(l, GrainForms[l]); s != byLevel[max(l, lod.Standard)][GrainForms[l]] {
			t.Errorf("L%d drawn by another shader than its form's", l)
		}
	}
	if shaderFor(lod.L4, CloseGrain) != byLevel[lod.L4][0] {
		t.Error("L4 asked for the close grain drawn by another shader than its own of none")
	}
	if shaderFor(lod.L1, MiddleGrain) == shaderFor(lod.L1, CloseGrain) {
		t.Error("L1 with the middle grain alone drawn by the close grain's shader")
	}
	if shaderFor(lod.L0, CloseGrain) == shaderFor(lod.L0, ReliefGrain) {
		t.Error("L0 with the close grain flat drawn by the relief's shader")
	}
}
