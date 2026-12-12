package collision_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/collision/internal/collisiontest"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/world"
)

// a wall turning on its end A, a quarter turn in turns steps
type swinging struct {
	a     geom.Vec
	long  float32
	turns float32
	step  float32
}

func (s *swinging) Walls(_ world.Layers, _ collision.Band, _ geom.AABB,
	visit func(collide.FieldWall) bool) {
	t := min(s.step/s.turns, 1)
	b := geom.NewVec(s.a.X+s.long*(1-t), s.a.Y+s.long*t)
	visit(collide.FieldWall{A: s.a, B: b, Half: 1, Cell: 1, Open: collide.EndB})
}

func TestWalls_AWallSwungIntoABodyPushesItOutOfItsWay(t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 1000, Height: 1000},
		Entities: world.EntitiesCfg{MaxCount: 2, MinSize: 10, MaxSize: 10},
	})
	m := motion.NewPlugin(w)
	// lying along X from (500, 500), it swings towards +Y through the stander at (520, 515)
	wall := &swinging{a: geom.NewVec(500, 500), long: 40, turns: 30}
	c := collision.NewPlugin(w, m).WithWalls(wall)
	kind.Define[raised](w.Kinds(), "stander", kind.Spec{
		comp.Load(func(r raised) world.Position { return posAt(r.x, 510, 10, 10) }),
		comp.Const(world.Velocity{}),
		comp.Const(collision.Collider{}),
		comp.Const(collision.Physics{}),
	})
	w.Write().Seed(kind.Named[raised](w.Kinds(), "stander").Entry(raised{x: 515}))
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var base goke.Comp[world.Base]
	var q *goke.Query
	ecs := collisiontest.Start(t, w, m, c, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q = si.NewQueryBuilder(&base).Build()
	}})
	for range 30 {
		wall.step++
		ecs.Tick(time.Second / 60)
	}
	for q.All(); q.Next(); {
		for _, b := range base.Slice(q.Cursor()) {
			// swung a quarter the wall stands along Y at x 500, a unit thick either side
			if b.Pos.TopLeft.X < 501 && b.Pos.BottomRight.X > 499 &&
				b.Pos.TopLeft.Y < 540 && b.Pos.BottomRight.Y > 500 {
				t.Errorf("the stander is left in the wall, at %v", b.Pos)
			}
			if b.Pos.TopLeft == geom.NewVec(515, 510) {
				t.Error("the stander was not moved by the wall swung through it")
			}
		}
	}
}
