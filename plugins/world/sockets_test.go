package world_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

const (
	houseKind  = "house"
	houseRole  = "house"
	doorSocket = "door"
	roadKind   = "road"
	woodKind   = "wood"
)

// a house 20 a side with its door in the middle of its south wall, at x
type houseRow struct{ x float32 }

// a street running west to east just south of two houses' doors, the second's standing off it
type street struct {
	eng    *engine.Engine
	w      *world.Plugin
	ecs    *goke.ECS
	orders heards
	heard  []string
	road   outline.Lot
	// how far off a door's height the ground on its threshold may lie, zero any
	step float32
}

func newStreet(t *testing.T) *street {
	t.Helper()
	s := &street{}
	st := stage.New("street").
		World(world.Config{
			Space:    world.SpaceCfg{Width: 1024, Height: 1024},
			Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 5, MaxSize: 20},
			Sectors:  world.SectorsCfg{Buckets: 1},
		}).
		Plugins(func(w *world.Plugin) {
			s.w = w
			if err := w.Carry(&s.orders); err != nil {
				t.Fatal(err)
			}
			outlines := w.Write().Outlines()
			outlines.Kind(roadKind)
			outlines.Kind(woodKind)
			outlines.SocketKind(doorSocket)
			outlines.Fits(doorSocket, roadKind)
			outlines.Bars(doorSocket, woodKind)
			s.lay()
			// a wood before the second house's door, which fits no door
			outlines.Lay(outline.Outline{Kind: outlines.Named(woodKind), Ring: []geom.Vec{
				geom.NewVec(600, 310), geom.NewVec(700, 310), geom.NewVec(700, 400),
				geom.NewVec(600, 400)}})
		}).
		Effects(func(ctx game.Initializer) { s.ecs = ctx.ECS() }).
		Rules(func() {
			s.w.Roles().Define(houseRole,
				act.Branch[world.Joined]{
					Name: "joined",
					When: cond.Self.If(world.JoinedTo(roadKind)),
					Then: act.Self.Do(heard{Rule: "joined"}),
				},
				act.Branch[world.Parted]{
					Name: "parted",
					When: cond.Self.If(cond.Always),
					Then: act.Self.Do(heard{Rule: "parted"}),
				},
				act.Branch[world.Barred]{
					Name: "barred",
					When: cond.Self.If(cond.Always),
					Then: act.Self.Do(heard{Rule: "barred"}),
				},
				act.Branch[world.Cleared]{
					Name: "cleared",
					When: cond.Self.If(cond.Always),
					Then: act.Self.Do(heard{Rule: "cleared"}),
				})
		}).
		Kinds(func() {
			door := s.w.Write().Outlines().SocketNamed(doorSocket)
			kind.Define[houseRow](s.w.Kinds(), houseKind, kind.Spec{
				comp.Load(func(r houseRow) world.Position {
					return world.Position{AABB: plane.NewAABB(geom.NewVec(r.x-10, 280), 20, 20)}
				}),
				comp.Const(world.Velocity{}),
				comp.Const(world.Fixed{}),
				comp.Load(func(r houseRow) world.Socket {
					return world.Socket{Step: s.step, Socket: outline.Socket{
						At:    geom.NewVec(r.x, 300),
						Way:   geom.NewVec(0, 1),
						Width: 2,
						Kind:  door,
					}}
				}),
				ceremony.Plays(s.w.Roles().Named(houseRole)),
			})
		}).
		Spawn(func() {
			houses := kind.Named[houseRow](s.w.Kinds(), houseKind)
			s.w.Write().Seed(houses.Entry(houseRow{300}), houses.Entry(houseRow{650}))
		}).
		Update(func(ctx goke.RunCtx, dt time.Duration) { s.w.RunPlan(ctx, dt) })
	s.eng = engine.NewEngine(oneStageGame{stage: st})
	return s
}

func (s *street) lay() {
	outlines := s.w.Write().Outlines()
	s.road = outlines.Lay(outline.Outline{Kind: outlines.Named(roadKind), Ring: outline.Band(
		[]geom.Vec{geom.NewVec(20, 304), geom.NewVec(500, 304)}, 4)})
}

// runs ticks and is what the houses' rules said in them
func (s *street) run(ticks int) []string {
	var said []string
	for range ticks {
		s.ecs.Tick(frame)
		s.orders.Drain(func(i command.Issued[heard]) { said = append(said, i.Command.Rule) })
	}
	return said
}

func TestSockets_AnEntityIsToldOnceAsWhatFitsItsSocketComesToLieBeforeItAndGoes(t *testing.T) {
	s := newStreet(t)
	if err := s.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if got := s.run(4); len(got) != 1 || got[0] != "joined" {
		t.Fatalf("a house by a street and one by a wood heard %v, want one joined", got)
	}
	if got := s.run(4); len(got) != 0 {
		t.Fatalf("nothing changing, the houses heard %v", got)
	}
	s.w.Write().Outlines().Lift(s.road)
	if got := s.run(2); len(got) != 1 || got[0] != "parted" {
		t.Fatalf("the street gone, the houses heard %v, want one parted", got)
	}
	s.lay()
	if got := s.run(2); len(got) != 1 || got[0] != "joined" {
		t.Fatalf("the street laid again, the houses heard %v, want one joined", got)
	}

	t.Chdir(t.TempDir())
	if err := s.eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded := newStreet(t)
	if err := loaded.eng.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := loaded.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if got := loaded.run(4); len(got) != 0 {
		t.Fatalf("a game loaded, the houses joined before it heard %v", got)
	}
	loaded.w.Write().Outlines().Lift(loaded.road)
	if got := loaded.run(2); len(got) != 1 || got[0] != "parted" {
		t.Fatalf("the street gone in a game loaded, the houses heard %v, want one parted", got)
	}
}

func TestSockets_AnEntityIsToldAsWhatBarsItsSocketComesOnItsThresholdAndGoes(t *testing.T) {
	s := newStreet(t)
	if err := s.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	s.run(4)
	// a wood grown up to the second house's door
	outlines := s.w.Write().Outlines()
	wood := outlines.Lay(outline.Outline{Kind: outlines.Named(woodKind), Ring: []geom.Vec{
		geom.NewVec(640, 301), geom.NewVec(660, 301), geom.NewVec(660, 309),
		geom.NewVec(640, 309)}})
	if got := s.run(2); len(got) != 1 || got[0] != "barred" {
		t.Fatalf("a wood on a door's threshold, the houses heard %v, want one barred", got)
	}
	if got := s.run(4); len(got) != 0 {
		t.Fatalf("nothing changing, the houses heard %v", got)
	}
	s.w.Write().Outlines().Lift(wood)
	if got := s.run(2); len(got) != 1 || got[0] != "cleared" {
		t.Fatalf("the wood gone, the houses heard %v, want one cleared", got)
	}
}

func TestSockets_AnOutlineLaidFarOffAsksNoSocketAndWhatFitsSaidAnewAsksEveryOne(t *testing.T) {
	s := newStreet(t)
	if err := s.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	s.run(4)
	outlines := s.w.Write().Outlines()
	asked := s.w.SocketsAsked()
	outlines.Lay(outline.Outline{Kind: outlines.Named(woodKind), Ring: []geom.Vec{
		geom.NewVec(900, 900), geom.NewVec(950, 900), geom.NewVec(950, 950),
		geom.NewVec(900, 950)}})
	if got := s.run(2); len(got) != 0 || s.w.SocketsAsked() != asked {
		t.Fatalf("a wood laid far off, the houses heard %v and %d sockets were asked, want none",
			got, s.w.SocketsAsked()-asked)
	}
	outlines.Lay(outline.Outline{Kind: outlines.Named(woodKind), Ring: []geom.Vec{
		geom.NewVec(280, 320), geom.NewVec(320, 320), geom.NewVec(320, 340),
		geom.NewVec(280, 340)}})
	if got := s.run(2); len(got) != 0 || s.w.SocketsAsked() != asked+1 {
		t.Fatalf("a wood laid by the first house, the houses heard %v and %d sockets were "+
			"asked, want the one", got, s.w.SocketsAsked()-asked)
	}
	outlines.Fits(doorSocket, woodKind)
	if got := s.run(2); len(got) != 0 || s.w.SocketsAsked() != asked+3 {
		t.Fatalf("a wood said to fit a door, the houses heard %v and %d sockets were asked, "+
			"want both asked", got, s.w.SocketsAsked()-asked-1)
	}
}

func TestSockets_TheGroundMovedOnAThresholdBarsItsSocketAndOneMovedFarOffAsksNone(t *testing.T) {
	s := newStreet(t)
	s.step = 0.5
	if err := s.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	var dug geom.AABB
	s.w.Write().SetGround(func(at geom.Vec) float32 {
		if at.X > dug.TopLeft.X && at.X < dug.BottomRight.X && at.Y > dug.TopLeft.Y &&
			at.Y < dug.BottomRight.Y {
			return -2
		}
		return 0
	})
	s.run(4)
	asked := s.w.SocketsAsked()
	dig := func(x, y float32) {
		dug = geom.NewAABB(geom.NewVec(x-5, y-5), geom.NewVec(x+5, y+5))
		s.w.Write().GroundChanged(dug)
	}
	dig(900, 900)
	if got := s.run(2); len(got) != 0 || s.w.SocketsAsked() != asked {
		t.Fatalf("the ground dug far off, the houses heard %v and %d sockets were asked, want "+
			"none", got, s.w.SocketsAsked()-asked)
	}
	dig(300, 302)
	if got := s.run(2); len(got) != 1 || got[0] != "barred" || s.w.SocketsAsked() != asked+1 {
		t.Fatalf("the ground dug on a door's threshold, the houses heard %v and %d sockets "+
			"were asked, want one barred", got, s.w.SocketsAsked()-asked)
	}
	filled := dug
	dug = geom.AABB{}
	s.w.Write().GroundChanged(filled)
	if got := s.run(2); len(got) != 1 || got[0] != "cleared" {
		t.Fatalf("the ground filled again, the houses heard %v, want one cleared", got)
	}
}

func TestSockets_AShownSocketsGroundIsDrawnOnTheGroundBeforeItAndNoLowerThanItself(t *testing.T) {
	s := newStreet(t)
	if err := s.eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	// a bank rising south of the first house's door, a hollow south of the second's
	s.w.Write().SetGround(func(at geom.Vec) float32 {
		switch {
		case at.Y <= 300:
			return 0
		case at.X < 500:
			return at.Y - 300
		}
		return -3
	})
	s.w.Write().ShowSockets(true)
	s.run(2)
	marks := s.w.SocketMarks()
	if len(marks) != 2 {
		t.Fatalf("%d sockets are shown, want both houses'", len(marks))
	}
	for _, m := range marks {
		low, high := min(m[0], m[1], m[2], m[3]), max(m[0], m[1], m[2], m[3])
		// a door 2 wide reaches 1 before it where its Reach is zero
		if (high != 1 || low != 0) && (high != 0 || low != 0) {
			t.Fatalf("a socket's ground is drawn %v high, want it on the bank before one door, "+
				"0 to 1, and at the other's own height over the hollow, 0", m)
		}
	}
	if marks[0] == marks[1] {
		t.Fatalf("both sockets' grounds are drawn %v high, want one on its bank", marks[0])
	}
}
