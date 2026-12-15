package main

import (
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/ceremony/plan"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
)

// how long the gate's leaf swings, its clips' length
const gateSwing = 1200 * time.Millisecond

type gateRow struct {
	At   cell.ID `yaml:"at"`
	Turn float64 `yaml:"turn"`
}

// gate is a field gate told to stand open or shut (E), its leaf moved by its file's clips
// along the effects of the swing.
type gate struct{}

var (
	_ board.Figure   = gate{}
	_ board.Stateful = gate{}
)

// told to stand open, open for good, and the swings each way, the opening ending open
func (gate) Effects(b *board.Plugin) {
	fx := b.Read(0).World().Write().Effects()
	fx.Define(GateAjarEf, effect.Spec{effect.Described("Told to stand open.")})
	fx.Define(GateOpenEf, effect.Spec{})
	fx.Define(GateOpeningEf, effect.Spec{
		effect.Lasts(gateSwing),
		effect.Then(fx.Named(GateOpenEf)),
	})
	fx.Define(GateShuttingEf, effect.Spec{effect.Lasts(gateSwing)})
}

func (gate) Define(b *board.Plugin) {
	fx := b.Read(0).World().Write().Effects()
	ajar, open := fx.Named(GateAjarEf), fx.Named(GateOpenEf)
	swings := plan.New(SwingsPlan, plan.OneOf(
		plan.Loop[any]{
			Name: "open",
			When: cond.Self.If(ajar).
				And(cond.Self.If(cond.Not(open))).
				And(cond.Self.If(cond.Not(fx.Named(GateOpeningEf)))),
			Then: plan.Steps(
				plan.Self.Put(fx.Named(GateOpeningEf)),
				plan.Self.Wait(gateSwing),
			),
		},
		plan.Loop[any]{
			Name: "shut",
			When: cond.Self.If(cond.Not(ajar)).And(cond.Self.If(open)),
			Then: plan.Steps(
				plan.Self.Take(open),
				plan.Self.Put(fx.Named(GateShuttingEf)),
				plan.Self.Wait(gateSwing),
			),
		},
		plan.Loop[any]{Name: "idle", When: cond.Self.If(cond.Always), Then: plan.Self.Idle()},
	))
	wide, tall := mesh(GateKind).Size()
	board.NewEntities(b, board.Shape{Size: wide, Height: tall},
		func(r gateRow) cell.ID { return r.At }).Define(GateKind, swings,
		comp.Load(func(r gateRow) world.Velocity {
			turn := r.Turn * math.Pi / 180
			return world.Velocity{
				Dir: geom.NewVec(float32(math.Cos(turn)), float32(math.Sin(turn))),
			}
		}),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (gate) Look(a *world.Atlas, w *world.Plugin) {
	fx := w.Write().Effects()
	a.AddMesh(kind.Named[gateRow](w.Kinds(), GateKind), modelPx, mesh(GateKind)).
		ClipHeld(fx.Named(GateOpenEf), OpenClip).
		ClipAlong(fx.Named(GateOpeningEf), OpenClip).
		ClipAlong(fx.Named(GateShuttingEf), ShutClip)
}
