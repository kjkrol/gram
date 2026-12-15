package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// the side of the box a wood's own entity stands in, at the middle of its field
const woodSide = 16

type woodRow struct {
	From cell.ID `yaml:"from"`
	To   cell.ID `yaml:"to"`
}

// wood stands over the cells From to To: each sector of it come near plants its oaks and
// pines on the grass, every tree its kind's model.
type wood struct{}

var (
	_ forest.Figure = wood{}
	_ forest.Ruled  = wood{}
)

func (wood) Rules(p *forest.Plugin) {
	p.Stands().Define(WoodRole, forest.Stand{
		Cells:      []string{GrassCell},
		PerHectare: 380,
		Jitter:     0.5,
		Mix: []forest.Share{
			{Tree: OakKind, Weight: 2},
			{Tree: PineKind},
		},
	})
}

func (wood) Define(p *forest.Plugin) {
	shape := light.Shadow{Cast: light.Silhouette}
	p.Types().Define(OakKind, forest.Spec{Model: model(OakKind), Sway: 0.35, Shadow: shape})
	p.Types().Define(PineKind, forest.Spec{Model: model(PineKind), Sway: 0.3, Shadow: shape})
	w := p.World()
	corners := func(r woodRow) (geom.Vec, geom.Vec) {
		bd := p.Board().Read(0).Board()
		return bd.CellCenter(r.From), bd.CellCenter(r.To)
	}
	kind.Define[woodRow](w.Kinds(), WoodKind, w.Roster().Spec(world.EntityTemplate,
		comp.Load(func(r woodRow) world.Position {
			from, to := corners(r)
			corner := geom.NewVec((from.X+to.X-woodSide)/2, (from.Y+to.Y-woodSide)/2)
			return world.Position{AABB: plane.NewAABB(corner, woodSide, woodSide)}
		}),
		comp.Load(func(r woodRow) world.Field {
			from, to := corners(r)
			return world.Field{Size: geom.NewVec(to.X-from.X+CellSize, to.Y-from.Y+CellSize)}
		}),
		comp.Const(world.Aggregate{}),
		comp.Const(world.Fixed{}),
		ceremony.Plays(w.Roles().Named(WoodRole))))
}

// its trees near, nothing of its own far off: the world's sheets hold them there
func (wood) Look(a *world.Atlas, p *forest.Plugin) {
	a.Add(kind.Named[woodRow](p.World().Kinds(), WoodKind), woodSide,
		func(*render.Canvas, int) {}).Nothing(lod.L4)
}
