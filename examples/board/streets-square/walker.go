package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// a walker, metres: drawn several times life so that it shows from above, and as fast
const (
	walkerSize  = 5
	walkerSpeed = 24
)

type unitRow struct {
	Start cell.ID `yaml:"start"`
}

// walker goes where it is sent, by the roads where they are the quicker way
type walker struct{}

var _ board.Figure = walker{}

func (walker) Define(b *board.Plugin) {
	units := board.NewUnits[unitRow](b, board.Shape{Size: walkerSize},
		func(u unitRow) geom.Vec { return b.Read(0).Board().CellCenter(u.Start) })
	units.Define(WalkerKind, unit.Mover{Domain: cell.Land}, steering.Steering{
		MaxSpeed: walkerSpeed,
		Accel:    walkerSpeed * 2,
		Brake:    walkerSpeed * 4,
		V0:       walkerSpeed / 2,
		TurnRate: 0.15,
	})
}

func (walker) Look(a *world.Atlas, w *world.Plugin) {
	a.Add(kind.Named[unitRow](w.Kinds(), WalkerKind), 16, render.Diamond(walkerColor)).
		Styled(selection.Highlight{Line: walkerColor, Width: 2})
}
