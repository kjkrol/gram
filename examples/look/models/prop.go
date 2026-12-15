package main

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
)

type propRow struct {
	At cell.ID `yaml:"at"`
	// Turn is the way its front looks, degrees from the board's x towards its y.
	Turn float64 `yaml:"turn"`
}

// prop is a kind of thing standing on the meadow that is nothing but its model: a well, a
// cart, a crate, as large as it was made and turned as its line of the map says, its shadow
// its own shape.
type prop struct {
	kind string
}

var _ board.Figure = prop{}

func (p prop) Define(b *board.Plugin) {
	wide, tall := model(p.kind).Size()
	props := board.NewEntities(b, board.Shape{Size: wide, Height: tall},
		func(r propRow) cell.ID { return r.At })
	props.Define(p.kind,
		comp.Load(func(r propRow) world.Velocity {
			turn := r.Turn * math.Pi / 180
			return world.Velocity{
				Dir: geom.NewVec(float32(math.Cos(turn)), float32(math.Sin(turn))),
			}
		}),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (p prop) Look(a *world.Atlas, w *world.Plugin) {
	a.AddModel(kind.Named[propRow](w.Kinds(), p.kind), modelPx, model(p.kind))
}
