package main

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
)

type propRow struct {
	At cell.ID `yaml:"at"`
	// Turn is the way its front looks, degrees from the board's x towards its y.
	Turn float64 `yaml:"turn"`
}

// prop is a kind of thing standing on the meadow that is nothing but its model: a well, a
// bench, a crate, as large as it was made and turned as its line of the map says, its shadow
// its own shape; one that turns goes round in that clip of its file, and one that stops whoever
// walks into it does so by its model's outline.
type prop struct {
	kind  string
	turns string
	stops bool
}

var _ board.Figure = prop{}

func (p prop) Define(b *board.Plugin) {
	wide, tall := mesh(p.kind).Size()
	props := board.NewEntities(b, board.Shape{Size: wide, Height: tall},
		func(r propRow) cell.ID { return r.At })
	// an outline of no corners stops nobody
	var outline collision.Outline
	if p.stops {
		outline = collision.OutlineOf(mesh(p.kind).Footprint())
	}
	props.Define(p.kind,
		comp.Load(func(r propRow) world.Velocity {
			turn := r.Turn * math.Pi / 180
			return world.Velocity{
				Dir: geom.NewVec(float32(math.Cos(turn)), float32(math.Sin(turn))),
			}
		}),
		comp.Const(outline),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (p prop) Look(a *world.Atlas, w *world.Plugin) {
	s := a.AddMesh(kind.Named[propRow](w.Kinds(), p.kind), modelPx, mesh(p.kind))
	if p.turns != "" {
		s.Clip(p.turns)
	}
}
