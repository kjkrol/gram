package gputest

import (
	"testing"

	"github.com/gogpu/naga/backend"
	"github.com/gogpu/naga/msl"
	"github.com/gogpu/naga/wgsl"
)

// Metal fails t where the WGSL source is not written to Metal as wgpu's Metal backend has naga
// write it, its bounds checks restricting: a shader's Source checked with no Mac at hand.
func Metal(t testing.TB, source string) {
	t.Helper()
	module, _, err := wgsl.Parse(source, wgsl.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	checks := backend.BoundsCheckPolicies{
		Index:        backend.BoundsCheckRestrict,
		Buffer:       backend.BoundsCheckRestrict,
		ImageLoad:    backend.BoundsCheckRestrict,
		BindingArray: backend.BoundsCheckUnchecked,
	}
	if _, _, err := msl.Compile(module, msl.Options{BoundsCheckPolicies: checks}); err != nil {
		t.Errorf("in MSL: %v", err)
	}
}
