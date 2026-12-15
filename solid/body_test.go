package solid

import (
	"image/color"
	"testing"
)

var ballGreen = color.RGBA{R: 40, G: 160, B: 60, A: 255}

// ball is a body 40 wide and tall holding one ball 2*r across
func ball(r float32) Body {
	return Body{
		Wide: 40,
		Tall: 40,
		Parts: []Part{{
			Shape: Spheroid,
			From:  [3]float32{0, 0, 20 - r},
			To:    [3]float32{0, 0, 20 + r},
			Wide:  2 * r,
		}},
		Paints: []Paint{{Colour: ballGreen}},
	}
}

func TestBody_OneThatDoesNotHoldTogetherPanics(t *testing.T) {
	whole := ball(10)
	for name, spoil := range map[string]func(b *Body){
		"with no part":            func(b *Body) { b.Parts = nil },
		"with too many parts":     func(b *Body) { b.Parts = make([]Part, MaxParts+1) },
		"with no paint":           func(b *Body) { b.Paints = nil },
		"with a part in no paint": func(b *Body) { b.Parts[0].Paint = 1 },
		"with a part of no width": func(b *Body) { b.Parts[0].Wide = 0 },
		"past its width":          func(b *Body) { b.Parts[0].From[0] = 50 },
		"over its height":         func(b *Body) { b.Parts[0].To[2] = 45 },
		"of no size":              func(b *Body) { b.Wide = 0 },
		"with a part of no shape": func(b *Body) { b.Parts[0].Shape = Box + 1 },
		"with a box of no thickness": func(b *Body) {
			b.Parts[0] = Part{Shape: Box, To: [3]float32{0, 0, 30}, Wide: 10}
		},
		"with a box's corner past its width": func(b *Body) {
			b.Parts[0] = Part{Shape: Box, From: [3]float32{-15, 0, 5}, To: [3]float32{15, 0, 5},
				Wide: 50, Tip: 4}
		},
	} {
		body := whole
		body.Parts = append([]Part(nil), whole.Parts...)
		spoil(&body)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a body %s was taken, want a panic", name)
				}
			}()
			body.Check("a test's")
		}()
	}
}

func TestBody_APartHoldsTogetherAsFarAsItReaches(t *testing.T) {
	// each up to half the body's width off its middle across or deep, no further
	for name, part := range map[string]Part{
		"a box lying along x": {Shape: Box, From: [3]float32{-15, 0, 5},
			To: [3]float32{15, 0, 5}, Wide: 12, Tip: 4},
		"a box standing as wide and tall as the body": {Shape: Box, To: [3]float32{0, 0, 40},
			Wide: 40, Tip: 40},
		"a cylinder lying along x to its ends": {Shape: Cone, From: [3]float32{-20, 0, 10},
			To: [3]float32{20, 0, 10}, Wide: 8, Tip: 8},
		"a spheroid drawn out along y": {Shape: Spheroid, From: [3]float32{0, -20, 10},
			To: [3]float32{0, 20, 10}, Wide: 10},
	} {
		body := ball(10)
		body.Parts = []Part{part}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panics: %v; want it taken", name, r)
				}
			}()
			body.Check("a test's")
		}()
	}
}

func TestBody_FarOffIsItsPaintsByHowMuchOfItEachIs(t *testing.T) {
	body := Body{
		Wide: 40,
		Tall: 40,
		Parts: []Part{
			{Shape: Spheroid, From: [3]float32{0, 0, 20}, To: [3]float32{0, 0, 40}, Wide: 20},
			{Shape: Cone, To: [3]float32{0, 0, 20}, Wide: 2, Tip: 2, Paint: 1},
		},
		Paints: []Paint{{Colour: ballGreen}, {Colour: color.RGBA{R: 120, G: 80, B: 50, A: 255}}},
	}
	// the spheroid 20 by 20, the cone 20 by 2
	if got := body.Mean(); got.G < 150 || got.R > 50 || got.A != 255 {
		t.Errorf("far off the body is %v, want nearly its spheroid's green", got)
	}
	// from above the spheroid covers nearly all that shows: its middle stands 30 high
	if got := body.TopAt(); got < 29 || got > 30 {
		t.Errorf("the middle of what the body shows from above stands %v high, want nearly its "+
			"spheroid's 30", got)
	}
}
