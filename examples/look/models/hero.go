package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
)

// how fast the hero runs, metres a second
const heroSpeed = 5

type heroRow struct {
	Start cell.ID `yaml:"start"`
}

// upClose is the hero's own way of moving besides the land's: up to what stands on the meadow,
// over the cells no villager is sent across
const upClose = cell.Domain(1 << 3)

// hero walks on WSAD, its model turned the way it heads.
type hero struct{}

var _ board.Figure = hero{}

func (hero) Define(b *board.Plugin) {
	wide, tall := mesh(HeroKind).Size()
	units := board.NewUnits[heroRow](b, board.Shape{Size: wide, Height: tall},
		func(u heroRow) geom.Vec { return b.Read(0).Board().CellCenter(u.Start) })
	speed := scale.Units(heroSpeed)
	profile := steering.Steering{
		MaxSpeed: speed,
		Accel:    speed * 4,
		Brake:    speed * 6,
	}
	units.Define(HeroKind, unit.Mover{Domain: cell.Land | upClose}, profile,
		comp.Const(world.Velocity{Dir: geom.NewVec(0, 1)}),
		comp.Const(light.Shadow{Cast: light.Silhouette}),
		ceremony.Plays(b.Read(0).World().Roles().Named(WalkerRole)))
}

func (hero) Look(a *world.Atlas, w *world.Plugin) {
	fx := w.Write().Effects()
	a.AddMesh(kind.Named[heroRow](w.Kinds(), HeroKind), modelPx, mesh(HeroKind)).
		Clip(WalkClip).WhileMoving().
		ClipUnder(fx.Named(StillEf), LookClip).
		ClipAlong(fx.Named(WavingEf), WaveClip).
		Uncovered()
}
