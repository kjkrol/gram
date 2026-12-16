package main

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
)

// how long a cart's box is, without its shaft, and how fast it rolls, metres and metres a
// second
const (
	cartLong  = 2.2
	cartSpeed = 1.4
)

type cartRow struct {
	At cell.ID `yaml:"at"`
	// Turn is the way its shaft points, degrees from the board's x towards its y.
	Turn float64 `yaml:"turn"`
}

// cart stands on its four wheels as the meadow slopes under them, its shaft let down on the
// grass, and rolls where it is sent or driven.
type cart struct{}

var _ board.Figure = cart{}

func (cart) Define(b *board.Plugin) {
	m := mesh(CartKind)
	_, tall := m.Size()
	units := board.NewUnits[cartRow](b, board.Shape{Size: scale.Units(cartLong), Height: tall},
		func(u cartRow) geom.Vec { return b.Read(0).Board().CellCenter(u.At) })
	speed := scale.Units(cartSpeed)
	profile := steering.Steering{
		MaxSpeed: speed,
		Accel:    speed,
		Brake:    speed * 3,
		TurnRate: 0.05,
	}
	units.Define(CartKind, unit.Mover{Domain: cell.Land}, profile,
		comp.Load(func(u cartRow) world.Velocity {
			turn := u.Turn * math.Pi / 180
			return world.Velocity{
				Dir: geom.NewVec(float32(math.Cos(turn)), float32(math.Sin(turn))),
			}
		}),
		comp.Const(world.RestOn(m.Rests())),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (cart) Look(a *world.Atlas, w *world.Plugin) {
	a.AddMesh(kind.Named[cartRow](w.Kinds(), CartKind), modelPx, mesh(CartKind))
}
