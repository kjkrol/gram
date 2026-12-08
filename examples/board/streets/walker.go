package main

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/gravity"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// a walker, metres: its box across (the least the world holds), its height, its run and its
// leap; and its sprite, pixels
const (
	walkerWide   = 1
	walkerTall   = 1.8
	walkerSpeed  = 6
	walkerLeap   = 1
	walkerSprite = 16
)

var walkerColor = color.RGBA{R: 230, G: 80, B: 80, A: 255}

type unitRow struct {
	Start cell.ID `yaml:"start"`
	// At is where in its start it stands as it is made, metres
	At geom.Vec `yaml:"at"`
}

// walker goes where it is sent and, ridden, where WSAD lead it, over the bridge and through
// the tunnel, and casts the silhouette of its sprite.
type walker struct{}

var _ board.Figure = walker{}

func (walker) Define(b *board.Plugin) {
	shape := board.Shape{Size: walkerWide, Height: walkerTall}
	units := board.NewUnits[unitRow](b, shape, func(u unitRow) geom.Vec {
		if u.At != (geom.Vec{}) {
			return u.At
		}
		return b.Read(0).Board().CellCenter(u.Start)
	})
	profile := steering.Steering{
		MaxSpeed: walkerSpeed,
		Sprint:   3,
		Accel:    walkerSpeed * 4,
		Brake:    walkerSpeed * 6,
		V0:       walkerSpeed / 2,
		TurnRate: 0.15,
	}
	units.Define(WalkerKind, unit.Mover{Domain: cell.Land}, profile,
		comp.Const(world.Velocity{Dir: geom.NewVec(1, 0)}),
		comp.Const(gravity.Body{Leap: walkerLeap}),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (walker) Look(a *world.Atlas, w *world.Plugin) {
	draw := func(dst *render.Canvas, size int) {
		s := float32(size)
		dst.FillCircle(s/2, s*0.25, s*0.2, walkerColor)
		dst.FillRect(s*0.3, s*0.45, s*0.4, s*0.5, walkerColor)
		dst.FillRect(s*0.15, s*0.5, s*0.15, s*0.3, walkerColor)
		dst.FillRect(s*0.7, s*0.5, s*0.15, s*0.3, walkerColor)
	}
	a.Add(kind.Named[unitRow](w.Kinds(), WalkerKind), walkerSprite, draw).
		Upright().
		Uncovered().
		Styled(selection.Highlight{Line: walkerColor, Width: 2})
}
