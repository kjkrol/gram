package forest

import (
	"slices"
	"testing"

	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

func TestFar_ShaderCompiles(t *testing.T) {
	gputest.Need(t)
	for _, s := range []*render.Shader{farShader, meanShader} {
		if err := s.Compile(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestThinned_KeepsTheCoverTheTreesHadAndShrinksThemOverTheLastEighth(t *testing.T) {
	const from, least = 0.6, 0.25
	share, grow := float32(1), float32(1)
	for scale := float32(0.6); scale > 0.21; scale -= 0.01 {
		s, g := thinned(scale, from, least)
		if s > share || s <= 0 {
			t.Fatalf("at %v the share is %v after %v at a larger scale", scale, s, share)
		}
		// a share a step off the scale's own, an eighth of a halving at the most
		if want := scale * scale / from / from; s < want*0.95 || s > want*1.05 {
			t.Errorf("at %v the share is %v, want about %v", scale, s, want)
		}
		if cover := s * g * g; f32.Abs(cover-1) > 1e-4 {
			t.Errorf("at %v the trees cover %v of what they did, want all", scale, cover)
		}
		share, grow = s, g
	}
	if grow < 2.7 {
		t.Errorf("at the end of the range a tree is drawn %v times its size, want some 3", grow)
	}
	last := float32(0.15) + 0.45/8
	if _, g := thinned(last-0.02, from, least); g > grow*0.9 || g <= 0 {
		t.Errorf("within the last eighth a tree is drawn %v times its size, want it shrinking "+
			"from %v", g, grow)
	}
	if s, _ := thinned(0.149, from, least); s != 0 {
		t.Errorf("under a quarter of the range's start %v of the trees are drawn, want none", s)
	}
}

func TestFar_ASmallerShareDrawsTheFirstOfTheTreesALargerOneDraws(t *testing.T) {
	var trees []rankedTree
	for k := range 40 {
		trees = append(trees, rankedTree{key: uint64(k*ranks/40) << 40,
			tree: [treeFloats]float32{float32(k)}})
	}
	r := &far{laid: []*farLaid{3: {parts: []farList{{trees: trees, upto: ranks}}}}}
	var was []float32
	for _, share := range []float32{1, 0.7, 0.4, 0.1} {
		data := r.gathered([]farWant{{sector: 3, share: share, grow: 1 / f32.Sqrt(share),
			every: true}})
		var drawn []float32
		for k := 0; k < len(data); k += drawnFloats {
			drawn = append(drawn, data[k])
		}
		if want := share * 40; f32.Abs(float32(len(drawn))-want) > 1 {
			t.Fatalf("a share %v draws %d trees, want %v", share, len(drawn), want)
		}
		if was != nil && !slices.Equal(drawn, was[:len(drawn)]) {
			t.Errorf("a share %v draws %v, not the first of %v", share, drawn, was)
		}
		was = drawn
	}
}

func TestFar_KeepsTheTreesOfAtMostSoManySectorsLaid(t *testing.T) {
	n := farKept + farKept/8 + 1
	r := &far{laid: make([]*farLaid, n), kept: n}
	for i := range n {
		r.laid[i] = &farLaid{used: uint64(i)}
	}
	r.forget()
	if r.kept > farKept {
		t.Fatalf("%d sectors' trees kept, want %d at the most", r.kept, farKept)
	}
	for i := n - farKept; i < n; i++ {
		if r.laid[i] == nil {
			t.Fatalf("the trees of sector %d, among the last wanted, were let go", i)
		}
	}
}
