package main

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/forest"
	"github.com/kjkrol/gram/plugins/world"
)

// wood stands over a field of the meadow behind the houses: each sector of it come down to L3
// plants its oaks and pines on the ground's own cells, none where a road or a building lies, their
// crowns closed; a tree with the wood all round stands as no entity but close up.
type wood struct{}

var (
	_ forest.Figure = wood{}
	_ forest.Ruled  = wood{}
)

// fieldRow is a field of the level's file: the rectangle a wood stands over, its corners in
// metres
type fieldRow struct {
	From geom.Vec `yaml:"from"`
	To   geom.Vec `yaml:"to"`
}

// the side of the box a field's own entity stands in, at the middle of its rectangle
const fieldSide = 16

func (wood) Rules(p *forest.Plugin) {
	p.Stands().Define(WoodRole, forest.Stand{
		Cells:      []string{GroundCell},
		PerHectare: 450,
		Jitter:     0.5,
		Massed:     true,
		Mix: []forest.Share{
			{Tree: OakKind, Weight: 3},
			{Tree: PineKind},
		},
	})
}

func (wood) Define(p *forest.Plugin) {
	p.Types().Define(OakKind, oak())
	p.Types().Define(PineKind, pine())
	w := p.World()
	kind.Define[fieldRow](w.Kinds(), WoodKind, w.Roster().Spec(world.EntityTemplate,
		comp.Load(func(r fieldRow) world.Position {
			corner := geom.NewVec((r.From.X+r.To.X-fieldSide)/2, (r.From.Y+r.To.Y-fieldSide)/2)
			return world.Position{AABB: plane.NewAABB(corner, fieldSide, fieldSide)}
		}),
		comp.Load(func(r fieldRow) world.Field { return world.Field{Size: r.To.Sub(r.From)} }),
		comp.Const(world.Aggregate{}),
		comp.Const(world.Fixed{}),
		ceremony.Plays(w.Roles().Named(WoodRole))))
}

// its trees near, nothing of its own far off: the forest draws them there
func (wood) Look(a *world.Atlas, p *forest.Plugin) {
	a.Add(kind.Named[fieldRow](p.World().Kinds(), WoodKind), fieldSide, unseen).Nothing(lod.L4)
}

// body is a tree's body given in crown widths off its foot, across, deep and up, laid in metres
// for a crown so wide
type body struct {
	crown float32
	parts []model.Part
}

// clump adds a clump of leaves r round at (x, y) off the trunk and z up
func (b *body) clump(x, y, z, r float32) {
	c := b.crown
	b.parts = append(b.parts, model.Part{
		Shape: model.Spheroid,
		From:  [3]float32{x * c, y * c, (z - r) * c},
		To:    [3]float32{x * c, y * c, (z + r) * c},
		Wide:  2 * r * c,
		Paint: forest.Leaves,
	})
}

// limb adds a limb of wood from one point to another, wide at its foot and tip at its end
func (b *body) limb(from, to [3]float32, wide, tip float32) {
	c := b.crown
	b.parts = append(b.parts, model.Part{
		Shape: model.Cone,
		From:  [3]float32{from[0] * c, from[1] * c, from[2] * c},
		To:    [3]float32{to[0] * c, to[1] * c, to[2] * c},
		Wide:  wide * c,
		Tip:   tip * c,
		Paint: forest.Wood,
	})
}

// tier adds a tier of boughs, a cone half wide to either side at base, its tip up at tip
func (b *body) tier(base, tip, half float32) {
	c := b.crown
	b.parts = append(b.parts, model.Part{
		Shape: model.Cone,
		From:  [3]float32{0, 0, base * c},
		To:    [3]float32{0, 0, tip * c},
		Wide:  2 * half * c,
		Paint: forest.Leaves,
	})
}

// oak is a tree 9 m tall under a round crown of 6.5 m in clumps, its trunk forking under it
func oak() forest.Spec {
	const (
		height = 9
		crown  = 6.5
	)
	top := float32(height) / crown
	b := &body{crown: crown}
	b.limb([3]float32{}, [3]float32{0, 0, top - 0.8}, 0.15, 0.09)
	b.limb([3]float32{0, 0, top - 1}, [3]float32{-0.2, 0.08, top - 0.7}, 0.06, 0.04)
	b.limb([3]float32{0, 0, top - 1}, [3]float32{0.2, -0.08, top - 0.7}, 0.06, 0.04)
	// four clumps round the trunk under three round it higher, one over them all
	for _, at := range [][2]float32{{-0.19, -0.19}, {0.19, -0.19}, {0.19, 0.19}, {-0.19, 0.19}} {
		b.clump(at[0], at[1], top-0.66, 0.24)
	}
	for _, at := range [][2]float32{{0, -0.2}, {0.18, 0.1}, {-0.18, 0.1}} {
		b.clump(at[0], at[1], top-0.42, 0.27)
	}
	b.clump(0, 0, top-0.28, 0.28)
	return forest.Spec{
		Height: height,
		Crown:  crown,
		Sway:   0.35,
		Colours: forest.Colours{
			Crown:  color.RGBA{R: 44, G: 96, B: 44, A: 255},
			Leaves: color.RGBA{R: 96, G: 142, B: 58, A: 255},
			Trunk:  color.RGBA{R: 84, G: 62, B: 44, A: 255},
		},
		Parts: b.parts,
	}
}

// pine is a tree 11 m tall, its boughs in tiers 4.5 m wide narrowing to its top
func pine() forest.Spec {
	const (
		height = 11
		crown  = 4.5
		tiers  = 4
	)
	top := float32(height) / crown
	foot := top * 0.12
	rise := (top - foot) / tiers
	b := &body{crown: crown}
	// its trunk runs up to its tip under the boughs: no tier stands off it
	b.limb([3]float32{}, [3]float32{0, 0, top - 0.05}, 0.1, 0.02)
	for i := range tiers {
		base := foot + rise*float32(i)
		b.tier(base, min(base+rise*1.3, top), 0.5*(1-float32(i)/tiers))
	}
	return forest.Spec{
		Height: height,
		Crown:  crown,
		Sway:   0.3,
		Colours: forest.Colours{
			Crown:  color.RGBA{R: 30, G: 76, B: 52, A: 255},
			Leaves: color.RGBA{R: 62, G: 112, B: 70, A: 255},
			Trunk:  color.RGBA{R: 96, G: 66, B: 46, A: 255},
		},
		Parts: b.parts,
	}
}
