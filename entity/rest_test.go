package entity_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/entity"
)

// a slope rising 0.25 a unit along x and falling 0.1 a unit along y, 10 high at the origin
func slope(at geom.Vec) float32 { return 10 + 0.25*at.X - 0.1*at.Y }

func about(a, b, by float32) bool { return math.Abs(float64(a-b)) <= float64(by) }

func TestRest_StoodOnASlopeItLeansWithItItsFootOnTheGroundUnderItsMiddle(t *testing.T) {
	r := entity.Rest{
		Points: [entity.MaxRests][3]float32{{1, 0.5, 0}, {1, -0.5, 0}, {-1, 0.5, 0}, {-1, -0.5, 0}},
		Count:  4,
	}
	for _, turn := range []float32{0, 1, 2.5, -2} {
		mid := geom.NewVec(3, 7)
		foot := r.Stand(mid, turn, slope)
		if !about(r.Lean.X, 0.25, 1e-4) || !about(r.Lean.Y, -0.1, 1e-4) ||
			!about(foot, slope(mid), 1e-4) {
			t.Errorf("turned by %v it leans %v with its foot at %v: by (0.25, -0.1) at %v",
				turn, r.Lean, foot, slope(mid))
		}
	}
	up := r.Up()
	if long := up[0]*up[0] + up[1]*up[1] + up[2]*up[2]; !about(long, 1, 1e-5) || up[0] >= 0 ||
		up[1] <= 0 {
		t.Errorf("its way up is %v: a unit leaning down the slope", up)
	}
}

func TestRest_OnGroundItsPointsDoNotAllMeetNoneIsUnderIt(t *testing.T) {
	// a bump under one wheel alone
	bump := func(at geom.Vec) float32 {
		if at.X > 0 && at.Y > 0 {
			return 0.4
		}
		return 0
	}
	r := entity.Rest{
		Points: [entity.MaxRests][3]float32{{1, 0.5, 0}, {1, -0.5, 0}, {-1, 0.5, 0}, {-1, -0.5, 0}},
		Count:  4,
	}
	foot := r.Stand(geom.Vec{}, 0, bump)
	for i := range int(r.Count) {
		p := r.Points[i]
		at := geom.NewVec(p[0], p[1])
		if high := foot + r.Lean.X*p[0] + r.Lean.Y*p[1]; high < bump(at)-1e-4 {
			t.Errorf("the point %v stands at %v, under the ground at %v", p, high, bump(at))
		}
	}
	if r.Lean == (geom.Vec{}) {
		t.Error("with one wheel on a bump it stands level")
	}
}

func TestRest_ByTwoPointsItLeansAlongTheirLineByOneOrNoneItStandsLevel(t *testing.T) {
	two := entity.Rest{Points: [entity.MaxRests][3]float32{{1, 0, 0}, {-1, 0, 0}}, Count: 2}
	if foot := two.Stand(geom.Vec{}, 0, slope); !about(two.Lean.X, 0.25, 1e-4) ||
		two.Lean.Y != 0 || !about(foot, 10, 1e-4) {
		t.Errorf("by two points along x it leans %v at %v: 0.25 along x alone, at 10", two.Lean,
			foot)
	}
	one := entity.Rest{Points: [entity.MaxRests][3]float32{{2, 0, 0.5}}, Count: 1}
	if foot := one.Stand(geom.Vec{}, 0, slope); one.Lean != (geom.Vec{}) ||
		!about(foot, 10, 1e-4) {
		t.Errorf("by one point half a unit up it, two ahead, it leans %v at %v: level at 10",
			one.Lean, foot)
	}
	var none entity.Rest
	if foot := none.Stand(geom.NewVec(4, 0), 0, slope); none.Lean != (geom.Vec{}) ||
		!about(foot, 11, 1e-4) {
		t.Errorf("by no point it leans %v at %v: level on the ground under its middle",
			none.Lean, foot)
	}
}

func TestRest_ItsHungPartComesDownTillItsTipMeetsTheGroundWithinItsReach(t *testing.T) {
	shaft := entity.Rest{
		Points: [entity.MaxRests][3]float32{{1, 0.5, 0}, {1, -0.5, 0}, {-1, 0.5, 0}, {-1, -0.5, 0}},
		Count:  4,
		Hung:   true,
		Hinge:  [3]float32{1, 0, 1},
		Tip:    [3]float32{3, 0, 1},
		Reach:  math.Pi / 3,
	}
	level := func(geom.Vec) float32 { return 5 }
	shaft.Stand(geom.Vec{}, 0.7, level)
	if want := float32(-math.Pi / 6); !about(shaft.Bend, want, 1e-3) {
		t.Errorf("on level ground its shaft, a unit up and two long, is turned by %v: by %v",
			shaft.Bend, want)
	}
	// a wall before it as high as its hinge and higher
	step := func(at geom.Vec) float32 {
		if at.X > 2 {
			return 6.5
		}
		return 5
	}
	shaft.Stand(geom.Vec{}, 0, step)
	if !about(shaft.Bend, float32(math.Asin(0.25)), 0.02) {
		t.Errorf("before a step half a unit over its hinge its shaft is turned by %v: by %v",
			shaft.Bend, math.Asin(0.25))
	}
	pit := func(at geom.Vec) float32 {
		if at.X > 1.5 {
			return -100
		}
		return 5
	}
	shaft.Stand(geom.Vec{}, 0, pit)
	if !about(shaft.Bend, -shaft.Reach, 1e-4) {
		t.Errorf("over a pit its shaft is turned by %v: as far as it reaches, %v", shaft.Bend,
			-shaft.Reach)
	}
	// on a slope it leans with, its tip comes down as far as on the level
	shaft.Stand(geom.Vec{}, 0, slope)
	if want := float32(-math.Pi / 6); !about(shaft.Bend, want, 0.02) {
		t.Errorf("on a slope its shaft is turned by %v: by %v, as on the level", shaft.Bend, want)
	}
}
