package main

import (
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
)

// how high the lantern's glass hangs and how far its light reaches, metres
const (
	lanternGlass = 2.86
	lanternReach = 14
)

var lanternLight = [3]float32{1, 0.82, 0.55}

type lanternRow struct {
	At cell.ID `yaml:"at"`
}

// lantern is a lamp on a post by the path: its glass, which the model says shines, glows by
// night, and from dusk its light falls round it.
type lantern struct{}

var _ board.Figure = lantern{}

func (lantern) Define(b *board.Plugin) {
	wide, tall := model(LanternKind).Size()
	lanterns := board.NewEntities(b, board.Shape{Size: wide, Height: tall},
		func(r lanternRow) cell.ID { return r.At })
	lanterns.Define(LanternKind,
		comp.Const(light.Source{
			Color:    lanternLight,
			Strength: 1.3,
			Reach:    scale.Units(lanternReach),
			Raised:   scale.Units(lanternGlass) - tall/2,
			AtDusk:   true,
		}),
		comp.Const(light.Shadow{Cast: light.NoShadow}))
}

func (lantern) Look(a *world.Atlas, w *world.Plugin) {
	a.AddModel(kind.Named[lanternRow](w.Kinds(), LanternKind), modelPx, model(LanternKind))
}
