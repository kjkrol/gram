package driving

import (
	"math"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

type cellKept struct {
	occupancy cell.Occupancy
	ordered   bool
}

func (k *cellKept) MayStep(id uid.UID64, _ world.Position, at, ahead cell.ID, deck cell.Level,
	domain cell.Domain, _ geom.Vec) bool {
	return ahead == at || k.occupancy.CanEnter(ahead, deck, id, domain)
}

func (k *cellKept) Ordered(uid.UID64) bool { return k.ordered }

type driveRig struct {
	t         *testing.T
	ecs       *goke.ECS
	grid      grid.Lattice
	occupancy *cell.SingleOccupancy
	kept      *cellKept
	sys       *driveSystem
	walker    uid.UID64

	cell   goke.Comp[unit.At]
	base   goke.Comp[world.Base]
	steer  goke.Comp[steering.Steering]
	course goke.Comp[steering.Course]
	driven goke.Comp[steering.Driven]
	places goke.OptComp[tag.Tags[unit.States]]
	mover  goke.OptComp[unit.Mover]
	q      *goke.Query
}

func newDriveRig(t *testing.T, mover ...unit.Mover) *driveRig {
	t.Helper()
	r := &driveRig{
		t:         t,
		ecs:       goke.New(),
		grid:      grid.DefaultGrids{}.Square(10, 1, 10),
		occupancy: &cell.SingleOccupancy{},
	}
	brd, brdW := board.NewBoard(r.grid)
	brdW.SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	brdW.Set(r.grid.At(6, 0), cell.Kind{Pace: 1, Allows: cell.Water})
	r.kept = &cellKept{occupancy: r.occupancy}
	sys := &driveSystem{board: brd, occupancy: r.occupancy, keeping: r.kept, units: &units{}}
	r.sys = sys

	var at goke.Comp[unit.At]
	var base goke.Comp[world.Base]
	var steer goke.Comp[steering.Steering]
	var course goke.Comp[steering.Course]
	var driven goke.Comp[steering.Driven]
	var mov goke.Comp[unit.Mover]
	r.ecs.Setup(goke.SystemFn{OnInit: func(si *goke.SysInit) {
		r.q = si.NewQueryBuilder(&r.cell, &r.base, &r.steer, &r.course, &r.driven).
			Optional(&r.places).
			Optional(&r.mover).
			Build()
		comps := []goke.Addable{&at, &base, &steer, &course, &driven}
		if len(mover) > 0 {
			comps = append(comps, &mov)
		}
		f := si.NewFactory(comps...)
		f.Create(1)
		for f.Next() {
			r.walker = f.Cursor.IDs[0]
			start := r.grid.At(2, 0)
			at.Slice(&f.Cursor)[0] = unit.At{Cell: start}
			b := &base.Slice(&f.Cursor)[0]
			b.Pos = world.Position{AABB: plane.NewAABB(geom.NewVec(23, 3), 4, 4)}
			b.Vel.Dir = geom.NewVec(1, 0)
			steer.Slice(&f.Cursor)[0] = steering.Steering{MaxSpeed: 20}
			r.occupancy.Enter(start, cell.OnGround, r.walker, cell.Land)
			if len(mover) > 0 {
				mov.Slice(&f.Cursor)[0] = mover[0]
			}
		}
	}})
	run := r.ecs.RegSys(sys)
	r.ecs.SetPlan(func(ctx goke.RunCtx, d time.Duration) { ctx.Run(run, d); ctx.Sync() })
	return r
}

func (r *driveRig) with(
	fn func(c *unit.At, b *world.Base, st steering.Helm, d *steering.Driven, entered bool),
) {
	r.q.All()
	for r.q.Next() {
		cur := r.q.Cursor()
		fn(
			&r.cell.Slice(cur)[0],
			&r.base.Slice(cur)[0],
			steering.Helm{Steering: &r.steer.Slice(cur)[0], Course: &r.course.Slice(cur)[0]},
			&r.driven.Slice(cur)[0],
			entered(r.places.Slice(cur)),
		)
	}
}

func (r *driveRig) drive(in steering.Driven) {
	r.with(func(_ *unit.At, _ *world.Base, _ steering.Helm, d *steering.Driven, _ bool) {
		*d = in
	})
	r.ecs.Tick(time.Second / 60)
}

func (r *driveRig) place(x float32) {
	r.with(func(_ *unit.At, b *world.Base, _ steering.Helm, _ *steering.Driven, _ bool) {
		b.Pos.AABB = plane.NewAABB(geom.NewVec(x-2, 3), 4, 4)
	})
}

func (r *driveRig) steering() steering.Course {
	var st steering.Course
	r.with(func(_ *unit.At, _ *world.Base, s steering.Helm, _ *steering.Driven, _ bool) {
		st = *s.Course
	})
	return st
}

func (r *driveRig) at() unit.At {
	var at unit.At
	r.with(func(c *unit.At, _ *world.Base, _ steering.Helm, _ *steering.Driven, _ bool) {
		at = *c
	})
	return at
}

func TestDrive_AStepTheMobilityRefusesIsNotDrivenAndLeadsNowhere(t *testing.T) {
	r := newDriveRig(t)
	refused := r.grid.At(5, 0)
	r.sys.pace = func(_, to cell.ID, _ cell.Kind, _ cell.Level, _ cell.Domain) float64 {
		if to == refused {
			return 0
		}
		return 1
	}
	r.place(28) // its box's edge and the margin reach into (3,0)
	r.drive(steering.Driven{Ahead: 1})
	if st, at := r.steering(), r.at(); st.WantSpeed != 20 || at.Next != r.grid.At(3, 0) {
		t.Errorf(
			"driven east over open ground: asks %v, led into %v, want its top speed into (3,0)",
			st.WantSpeed,
			at.Next,
		)
	}
	r.place(48) // in (4,0), the refused (5,0) ahead
	r.drive(steering.Driven{Ahead: 1})
	if st, at := r.steering(), r.at(); st.WantSpeed != 0 || st.Speed != 0 || at.Next != 0 {
		t.Errorf("driven at a refused step: asks %v at speed %v, led into %v from %v, want stopped"+
			" and led nowhere", st.WantSpeed, st.Speed, at.Next, at.Cell)
	}
	r.drive(steering.Driven{})
	if at := r.at(); at.Next != 0 {
		t.Errorf("the hand lifted: led into %v from %v, want nowhere", at.Next, at.Cell)
	}
}

type floorAt func(x float32) float32

func (f floorAt) Surface(p geom.Vec, _ cell.Domain, _, _ float32) (float32, float32) {
	return f(p.X), float32(math.Inf(1))
}

func TestDrive_AUnitUnderGravityClimbsASlopeAndIsStoppedByAFloorOverItsStepAtItsEdge(t *testing.T) {
	r := newDriveRig(t)
	east := geom.NewVec(1, 0)
	// four wide and four tall: it steps a metre up
	standing := func(x, altitude float32) walker {
		return walker{
			id:     r.walker,
			pos:    world.Position{AABB: plane.NewAABB(geom.NewVec(x-2, 3), 4, 4)},
			at:     r.grid.At(2, 0),
			domain: cell.Land,
			z:      &world.Z{Altitude: altitude, Height: 4},
			falls:  true,
		}
	}
	slope := floorAt(func(x float32) float32 { return 0.4 * x })
	r.sys.surfaces = func() ground.Surfaces { return slope }
	if !r.sys.opens(standing(25, slope(25)), east) {
		t.Error("driven up a slope climbing 0.4 a metre, under its step at its edge: stopped")
	}
	wall := floorAt(func(x float32) float32 {
		if x > 30 {
			return 2
		}
		return 0
	})
	r.sys.surfaces = func() ground.Surfaces { return wall }
	if !r.sys.opens(standing(25, 0), east) {
		t.Error("driven at a wall three metres past its edge: stopped, want driven up to it")
	}
	if r.sys.opens(standing(28, 0), east) {
		t.Error("driven at a wall two metres high at its edge, over its step of one: let on")
	}
}

func TestDrive_WalksOnTheWayItFacesAndTurnsByHand(t *testing.T) {
	r := newDriveRig(t)
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 20 || st.Want != geom.NewVec(1, 0) {
		t.Errorf("Up held: asks %v at %v, want its top speed east", st.WantSpeed, st.Want)
	}
	r.drive(steering.Driven{Turn: 1})
	st := r.steering()
	if want := geom.NewVec(f32.Cos(driveTurn), f32.Sin(driveTurn)); f32.Abs(
		st.Want.X-want.X,
	) > f32.Eps(
		1,
	) ||
		f32.Abs(st.Want.Y-want.Y) > f32.Eps(1) ||
		st.WantSpeed != 0 {
		t.Errorf(
			"Right held alone: asks %v at %v, want turning clockwise by %v and standing",
			st.WantSpeed,
			st.Want,
			driveTurn,
		)
	}
}

func TestDrive_StrafesAcrossTheWayItFacesAndStopsAtTheWaterBeside(t *testing.T) {
	r := newDriveRig(t)
	r.place(45)
	r.drive(steering.Driven{Side: 1})
	var dir geom.Vec
	r.with(
		func(_ *unit.At, b *world.Base, _ steering.Helm, _ *steering.Driven,
			_ bool) {
			dir = b.Vel.Dir
		},
	)
	if st := r.steering(); st.Side != 20 || st.WantSpeed != 0 || dir != geom.NewVec(1, 0) {
		t.Errorf(
			"Right held: strafes at %v, asks %v ahead, faces %v; want 20 across, standing, east",
			st.Side,
			st.WantSpeed,
			dir,
		)
	}
	r.with(
		func(_ *unit.At, _ *world.Base, s steering.Helm, _ *steering.Driven,
			_ bool) {
			s.Sprint = 2
		},
	)
	r.drive(steering.Driven{Side: -1, Sprint: true})
	if st := r.steering(); st.Side != -40 {
		t.Errorf("Left with Shift: strafes at %v, want -40, the sprint", st.Side)
	}
	r.drive(steering.Driven{})
	if st := r.steering(); st.Side != 0 {
		t.Errorf("no key held strafes at %v, want 0", st.Side)
	}
	r.with(func(_ *unit.At, b *world.Base, _ steering.Helm, _ *steering.Driven, _ bool) {
		b.Vel.Dir = geom.NewVec(0, -1)
	})
	r.place(57) // facing north, the water 3 to its right
	r.drive(steering.Driven{Side: 1})
	if st := r.steering(); st.Side != 0 {
		t.Errorf("Right into the water strafes at %v, want 0", st.Side)
	}
}

func TestDrive_StopsAtTheWaterAndAtACellTakenAndBrakesWithNoHand(t *testing.T) {
	r := newDriveRig(t)
	r.place(57) // in cell 5, 3 short of the water
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 0 || st.Speed != 0 {
		t.Errorf("Up at the water's edge: asks %v, speed %v; want stopped", st.WantSpeed, st.Speed)
	}
	r.place(45)
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 20 {
		t.Fatalf("Up in the middle of cell 4 asks %v, want walking on", st.WantSpeed)
	}
	r.drive(steering.Driven{})
	if st := r.steering(); st.WantSpeed != 0 {
		t.Errorf("no key held asks %v, want braking", st.WantSpeed)
	}
	stranger := uid.UID64(99)
	next := r.grid.At(5, 0)
	r.occupancy.Enter(next, cell.OnGround, stranger, cell.Land)
	r.place(47)
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 0 {
		t.Errorf("Up towards a cell another holds asks %v, want stopped", st.WantSpeed)
	}
}

// 4 across and 8 down, facing east: its side, not its length, runs out ahead
func TestDrive_AnOblongWalkerLooksAheadFromItsSideTheWayItGoes(t *testing.T) {
	r := newDriveRig(t)
	at := func(x float32) {
		r.with(func(_ *unit.At, b *world.Base, _ steering.Helm, _ *steering.Driven, _ bool) {
			b.Pos.AABB = plane.NewAABB(geom.NewVec(x, 1), 4, 8)
		})
	}
	at(52) // its side 4 short of the water
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 20 {
		t.Errorf("Up 4 short of the water asks %v, want walking on", st.WantSpeed)
	}
	at(55) // 1 short
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 0 {
		t.Errorf("Up 1 short of the water asks %v, want stopped", st.WantSpeed)
	}
}

func TestDrive_KeepsTheCellAndTheOccupancyWithTheWalker(t *testing.T) {
	r := newDriveRig(t)
	r.place(35)
	r.drive(steering.Driven{Ahead: 1})
	cell3 := r.grid.At(3, 0)
	cell2 := r.grid.At(2, 0)
	r.with(func(c *unit.At, _ *world.Base, _ steering.Helm, _ *steering.Driven, entered bool) {
		if c.Cell != cell3 || !entered {
			t.Errorf(
				"walked into cell 3 the walker stands on %v, entered %v; want cell 3, entered",
				c.Cell,
				entered,
			)
		}
	})
	if !r.occupancy.CanEnter(cell2, cell.OnGround, uid.UID64(99), cell.Land) ||
		r.occupancy.CanEnter(cell3, cell.OnGround, uid.UID64(99), cell.Land) {
		t.Error("the occupancy did not follow the walker from cell 2 to cell 3")
	}
}

func TestDrive_LeavesAnOrderedWalkerBeWithNoHand(t *testing.T) {
	r := newDriveRig(t)
	r.kept.ordered = true
	r.drive(steering.Driven{})
	if st := r.steering(); st.WantSpeed != 0 || st.Want != (geom.Vec{}) {
		t.Errorf("no hand on an ordered walker: steering %+v; want it untouched", st)
	}
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 20 {
		t.Errorf("a hand on an ordered walker asks %v, want walking on", st.WantSpeed)
	}
}

func TestDrive_FaceAndLookTurnItToFaceAWay(t *testing.T) {
	r := newDriveRig(t)
	r.drive(steering.Driven{Face: geom.NewVec(0, -3), Turn: 1})
	if st := r.steering(); st.Want != geom.NewVec(0, -1) || st.WantSpeed != 0 {
		t.Errorf("driven to face north: asks %v at %v, want north, standing", st.WantSpeed, st.Want)
	}
	r.drive(steering.Driven{Face: geom.NewVec(1, 1), Ahead: 1})
	if st := r.steering(); f32.Abs(st.Want.X-math.Sqrt2/2) > f32.Eps(1) ||
		f32.Abs(st.Want.Y-math.Sqrt2/2) > f32.Eps(1) || st.WantSpeed != 20 {
		t.Errorf(
			"driven on to face south-east: asks %v at %v, want its top speed south-east",
			st.WantSpeed,
			st.Want,
		)
	}
	r.drive(steering.Driven{Face: geom.NewVec(1, 0), Look: geom.NewVec(0, 2)})
	if st := r.steering(); st.Want != geom.NewVec(0, 1) {
		t.Errorf("the eye looking south, the hand east: asks %v, want south", st.Want)
	}
}

func TestDrive_BrakesThenBacksAwayFacingOn(t *testing.T) {
	r := newDriveRig(t)
	r.with(func(_ *unit.At, _ *world.Base, st steering.Helm, _ *steering.Driven, _ bool) {
		st.Accel, st.Brake, st.V0, st.Speed = 40, 80, 5, 20
	})
	r.place(45)
	r.drive(steering.Driven{Ahead: -1})
	if st := r.steering(); st.WantSpeed != 0 || st.Speed != 20 {
		t.Fatalf(
			"S held walking at 20: asks %v, speed %v; want braking, not stopped at once",
			st.WantSpeed,
			st.Speed,
		)
	}
	r.with(func(_ *unit.At, _ *world.Base, st steering.Helm, _ *steering.Driven, _ bool) {
		st.Speed = 0
	})
	r.drive(steering.Driven{Ahead: -1})
	if st := r.steering(); st.WantSpeed != -5 || st.Want != geom.NewVec(1, 0) {
		t.Errorf(
			"S held standing: asks %v facing %v, want backing at V0 5, still facing east",
			st.WantSpeed,
			st.Want,
		)
	}
	r.place(3) // at the board's west edge: nothing behind
	r.drive(steering.Driven{Ahead: -1})
	if st := r.steering(); st.WantSpeed != 0 || st.Speed != 0 {
		t.Errorf(
			"S held with the edge behind: asks %v, speed %v; want stopped",
			st.WantSpeed,
			st.Speed,
		)
	}
}

func (r *driveRig) lift() float32 {
	var lift float32
	r.q.All()
	for r.q.Next() {
		if movers := r.mover.Slice(r.q.Cursor()); movers != nil {
			lift = movers[0].Lift
		}
	}
	return lift
}

func TestDrive_SprintsWhereUrged(t *testing.T) {
	r := newDriveRig(t)
	r.with(func(_ *unit.At, _ *world.Base, st steering.Helm, _ *steering.Driven, _ bool) {
		st.Sprint = 4
	})
	r.place(35)
	r.drive(steering.Driven{Ahead: 1, Sprint: true})
	if st := r.steering(); st.WantSpeed != 80 {
		t.Errorf("urged on: asks %v, want 4 times its top speed 20", st.WantSpeed)
	}
	r.drive(steering.Driven{Ahead: 1})
	if st := r.steering(); st.WantSpeed != 20 {
		t.Errorf("walked on: asks %v, want its top speed", st.WantSpeed)
	}
}

func TestDrive_AFlyerFlownUpGoesTheLessAlongTheGround(t *testing.T) {
	r := newDriveRig(t, unit.Mover{Domain: cell.Land | cell.Air, Lift: 10}) // over the rig's land
	r.with(func(_ *unit.At, _ *world.Base, st steering.Helm, _ *steering.Driven, _ bool) {
		st.Sprint, st.Speed = 4, 20
	})
	r.place(35)
	r.drive(steering.Driven{Ahead: 1, Flown: true, Climb: 0.6})
	if st := r.steering(); f32.Abs(st.WantSpeed-16) > f32.Eps(16) {
		t.Errorf(
			"flown up at a rise of 0.6: asks %v along the ground, want 20 times 0.8",
			st.WantSpeed,
		)
	}
	r.drive(steering.Driven{Ahead: 1, Sprint: true, Flown: true, Climb: -0.6})
	if st := r.steering(); f32.Abs(st.WantSpeed-64) > f32.Eps(64) {
		t.Errorf(
			"flown down at a rise of -0.6, sprinting: asks %v along the ground, want 80 times 0.8",
			st.WantSpeed,
		)
	}
	if lift := r.lift(); lift != 10 {
		t.Errorf("the drive changed the lift to %v, want it left at 10", lift)
	}
	r.drive(steering.Driven{Ahead: 1, Climb: 0.6})
	if st := r.steering(); st.WantSpeed != 20 {
		t.Errorf("steered from behind: asks %v, want its top speed", st.WantSpeed)
	}
	w := newDriveRig(t, unit.Mover{Domain: cell.Land})
	w.place(35)
	w.drive(steering.Driven{Ahead: 1, Flown: true, Climb: 0.6})
	if st := w.steering(); st.WantSpeed != 20 {
		t.Errorf("a walker ridden looking up asks %v, want its top speed", st.WantSpeed)
	}
}

func entered(places []tag.Tags[unit.States]) bool {
	return places != nil && places[0].Has(unit.Entered)
}
