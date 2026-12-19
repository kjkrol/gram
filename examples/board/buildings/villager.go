package main

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// a villager as in life, metres: slight enough to pass a door askew, its box square to the
// world; its height and its run
const (
	villagerWide  = 0.6
	villagerTall  = 1.7
	villagerSpeed = 4
)

var villagerColor = color.RGBA{R: 70, G: 110, B: 200, A: 255}

type villagerRow struct {
	Start cell.ID    `yaml:"start"`
	At    [2]float32 `yaml:"at"`
}

// villager goes where it is sent, by a click and a right click, into a house by its door and up
// its stairs, and casts the silhouette of its sprite.
type villager struct{}

var _ board.Figure = villager{}

func (villager) Define(b *board.Plugin) {
	shape := board.Shape{Size: scale.Units(villagerWide), Height: scale.Units(villagerTall)}
	units := board.NewUnits[villagerRow](b, shape,
		func(r villagerRow) geom.Vec { return geom.NewVec(r.At[0], r.At[1]) })
	speed := scale.Units(villagerSpeed)
	profile := steering.Steering{
		MaxSpeed: speed,
		Accel:    speed * 4,
		Brake:    speed * 6,
		V0:       speed / 2,
		TurnRate: 0.15,
	}
	units.Define(VillagerKind, unit.Mover{Domain: cell.Land}, profile,
		comp.Const(world.Velocity{Dir: geom.NewVec(0, 1)}),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (villager) Look(a *world.Atlas, w *world.Plugin) {
	a.Add(kind.Named[villagerRow](w.Kinds(), VillagerKind), heroSprite,
		func(dst *render.Canvas, size int) {
			s := float32(size)
			dst.FillCircle(s/2, s*0.25, s*0.2, villagerColor)
			dst.FillRect(s*0.3, s*0.45, s*0.4, s*0.5, villagerColor)
			dst.FillRect(s*0.15, s*0.5, s*0.15, s*0.3, villagerColor)
			dst.FillRect(s*0.7, s*0.5, s*0.15, s*0.3, villagerColor)
		}).
		Uncovered().
		Styled(selection.Highlight{Line: villagerColor, Width: 2})
}
