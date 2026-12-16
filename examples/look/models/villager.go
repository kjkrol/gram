package main

import (
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/plan"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/world"
)

// how fast a villager walks, metres a second
const villagerSpeed = 1.6

// two steps of the walk the people's models are made with, metres: what the clip covers going
// round once
const walkStride = 1.6

type villagerRow struct {
	Start cell.ID    `yaml:"start"`
	Round [4]cell.ID `yaml:"round"`
}

// villager walks its round from the map, resting at each end of a leg.
type villager struct{}

var _ board.Figure = villager{}

func (villager) Define(b *board.Plugin) {
	wide, tall := mesh(VillagerKind).Size()
	units := board.NewUnits[villagerRow](b, board.Shape{Size: wide, Height: tall},
		func(u villagerRow) geom.Vec { return b.Read(0).Board().CellCenter(u.Start) })
	speed := scale.Units(villagerSpeed)
	profile := steering.Steering{
		MaxSpeed: speed,
		Accel:    speed * 2,
		Brake:    speed * 4,
		V0:       speed / 2,
		TurnRate: 0.15,
	}
	round := plan.New(RoundPlan, plan.Steps(
		plan.Loop[any]{
			Name:  "leg",
			When:  cond.Self.If(cond.Always),
			Then:  plan.Self.Do(navigation.Onward{}),
			Until: cond.Self.If(navigation.Arrived{}),
		},
		plan.Loop[any]{Name: "rest", When: cond.Self.If(cond.Always),
			Then: plan.Self.Wait(2 * time.Second)},
	))
	legs := comp.Load(func(u villagerRow) navigation.Round {
		return navigation.NewRound(u.Round[:]...)
	})
	units.Define(VillagerKind, unit.Mover{Domain: cell.Land}, profile, legs, round,
		comp.Const(light.Shadow{Cast: light.Silhouette}),
		ceremony.Plays(b.Read(0).World().Roles().Named(WalkerRole)))
}

func (villager) Look(a *world.Atlas, w *world.Plugin) {
	a.AddMesh(kind.Named[villagerRow](w.Kinds(), VillagerKind), modelPx, mesh(VillagerKind)).
		Clip(WalkClip).WhileMoving().Striding(scale.Units(walkStride)).
		ClipUnder(w.Write().Effects().Named(StillEf), LookClip).
		Uncovered()
}
