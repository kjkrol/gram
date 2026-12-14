package gpu

import "testing"

func TestInstances_PatchedBeforeTheirFirstDrawGoToTheGPUPatched(t *testing.T) {
	x := NewInstances([]float32{1, 2, 3, 4, 5, 6, 7, 8})
	x.Patch(5, []float32{60, 70})
	x.Patch(7, []float32{80, 90})
	want := []float32{1, 2, 3, 4, 5, 60, 70, 8}
	for i, v := range x.data {
		if v != want[i] {
			t.Fatalf("patched, the instances are %v, want %v: a patch past the end is none",
				x.data, want)
		}
	}
}
