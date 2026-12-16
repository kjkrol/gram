package collision_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/collision/internal/collisiontest"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/world"
)

// where the standers of a world with a crate round (500, 500) stand after a second: the crate a
// box 40 a side whose Outline is the square set on its corner within it, headed east or north
func roundACrate(t *testing.T, outlines bool, north bool, standers ...geom.Vec) []geom.Vec {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 1000, Height: 1000},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 10, MaxSize: 40},
	})
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m)
	if outlines {
		c.WithOutlines()
	}
	heading := geom.NewVec(1, 0)
	if north {
		heading = geom.NewVec(0, -1)
	}
	// a corner cut off the square: its side from (20, -10) to (10, -20) faces north-east
	ring := collision.OutlineOf([][2]float32{{20, 20}, {-20, 20}, {-20, -20}, {10, -20}, {20, -10}})
	kind.Define[struct{}](w.Kinds(), "crate", kind.Spec{
		comp.Const(posAt(480, 480, 40, 40)),
		comp.Const(world.Velocity{Dir: heading}),
		comp.Const(ring),
	})
	kind.Define[geom.Vec](w.Kinds(), "stander", kind.Spec{
		comp.Load(func(at geom.Vec) world.Position { return posAt(at.X-5, at.Y-5, 10, 10) }),
		comp.Const(world.Velocity{}),
		comp.Const(collision.Collider{}),
		comp.Const(collision.Physics{}),
	})
	w.Write().Seed(kind.Named[struct{}](w.Kinds(), "crate").Entry(struct{}{}))
	for _, at := range standers {
		w.Write().Seed(kind.Named[geom.Vec](w.Kinds(), "stander").Entry(at))
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var base goke.Comp[world.Base]
	var q *goke.Query
	ecs := collisiontest.Start(t, w, m, c, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q = si.NewQueryBuilder(&base).With(goke.Include[collision.Collider]()).Build()
	}})
	for range 60 {
		ecs.Tick(time.Second / 60)
	}
	var out []geom.Vec
	for q.All(); q.Next(); {
		for _, b := range base.Slice(q.Cursor()) {
			out = append(out, b.Pos.Center())
		}
	}
	return out
}

func TestOutlines_WhatStandsWithAnOutlinePushesBodiesOutOfItsRingAlone(t *testing.T) {
	// in the corner cut off the crate: within its box, out of its ring
	free := geom.NewVec(522, 478)
	// over the cut side from outside it, the stander's corner within it
	in := geom.NewVec(519, 481)
	if got := roundACrate(t, true, false, free); got[0] != free {
		t.Errorf("a stander in the corner cut off the ring is moved to %v", got[0])
	}
	got := roundACrate(t, true, false, in)[0]
	// its south-west corner lies on the cut side, x - y = 30 round the crate's middle, or past it
	if d := (got.X - 5 - 500) - (got.Y + 5 - 500); d < 30-0.1 || got == in {
		t.Errorf("a stander over the ring's cut side ends at %v, %.2f along the way out of it; "+
			"want it out, at 30", got, d)
	}
	if got := roundACrate(t, false, false, in); got[0] != in {
		t.Errorf("without the outlines asked for the stander is moved to %v", got[0])
	}
	// headed north the ring is turned a quarter: the cut corner lies to the north-west
	if got := roundACrate(t, true, true, free); got[0] == free {
		t.Error("the crate turned a quarter, a stander where its ring's corner now lies stays")
	}
	if at := geom.NewVec(478, 478); roundACrate(t, true, true, at)[0] != at {
		t.Errorf("the crate turned a quarter, a stander in its cut corner is moved")
	}
}

// where a walker 3.2 a side ends after three seconds heading way from at towards a well round
// (500, 500), its Outline the eight corners given
func intoAWell(t *testing.T, ring [][2]float32, at, way geom.Vec) geom.Vec {
	t.Helper()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 1000, Height: 1000},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 3, MaxSize: 40},
	})
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m).WithOutlines()
	kind.Define[struct{}](w.Kinds(), "well", kind.Spec{
		comp.Const(posAt(496, 496, 8, 8)),
		comp.Const(world.Velocity{Dir: geom.NewVec(1, 0)}),
		comp.Const(collision.OutlineOf(ring)),
	})
	kind.Define[struct{}](w.Kinds(), "walker", kind.Spec{
		comp.Const(posAt(at.X-1.6, at.Y-1.6, 3.2, 3.2)),
		comp.Const(world.Velocity{Dir: way, Value: 20}),
		comp.Const(collision.Collider{}),
		comp.Const(collision.Physics{}),
	})
	w.Write().Seed(kind.Named[struct{}](w.Kinds(), "well").Entry(struct{}{}))
	w.Write().Seed(kind.Named[struct{}](w.Kinds(), "walker").Entry(struct{}{}))
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var base goke.Comp[world.Base]
	var q *goke.Query
	ecs := collisiontest.Start(t, w, m, c, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q = si.NewQueryBuilder(&base).With(goke.Include[collision.Collider]()).Build()
	}})
	for range 180 {
		ecs.Tick(time.Second / 60)
	}
	var out geom.Vec
	for q.All(); q.Next(); {
		for _, b := range base.Slice(q.Cursor()) {
			out = b.Pos.Center()
		}
	}
	return out
}

func TestOutlines_ABodyWalkingIntoARingStopsAtItsSideWhereverItMeetsIt(t *testing.T) {
	eight := [][2]float32{{3.88, 3.7}, {3, 4.6}, {-3, 4.6}, {-3.88, 3.7},
		{-3.88, -3.7}, {-3, -4.6}, {3, -4.6}, {3.88, -3.7}}
	// the walker's middle a hair within the line of the cut corner beside the side it meets
	for _, y := range []float32{500, 500.1, 499.9, 502.3, 497.7} {
		got := intoAWell(t, eight, geom.NewVec(470, y), geom.NewVec(1, 0))
		if got.X+1.6 > 500-3.88+0.05 || f32.Abs(got.Y-y) > 1.2 {
			t.Errorf("walking east at y %v the walker ends at %v; want it at the ring's west "+
				"side, x %.2f", y, got, 500-3.88-1.6)
		}
	}
	// a ring set on its corner: the corner meets the walker's flat side, which is pushed back
	// the way it came, not aside
	diamond := [][2]float32{{4, 0}, {0, 4}, {-4, 0}, {0, -4}}
	got := intoAWell(t, diamond, geom.NewVec(500, 470), geom.NewVec(0, 1))
	if f32.Abs(got.X-500) > 0.05 || got.Y+1.6 > 496.05 {
		t.Errorf("walking south onto a ring's corner the walker ends at %v; want it stopped "+
			"at the corner, (500, %.1f)", got, 496-1.6)
	}
}
