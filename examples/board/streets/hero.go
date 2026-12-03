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
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// the hero, metres: its box across (the least the world holds), its height, its run and its
// leap; and its sprite, pixels
const (
	heroWide   = 1
	heroTall   = 1.8
	heroSpeed  = 6
	heroLeap   = 1
	heroSprite = 16
)

var heroColor = color.RGBA{R: 230, G: 80, B: 80, A: 255}

type heroRow struct {
	Start cell.ID `yaml:"start"`
	// At is where in its start it stands as it is made, metres
	At geom.Vec `yaml:"at"`
}

// hero walks the roads on WSAD, over the bridge and through the tunnel, and casts the
// silhouette of its sprite.
type hero struct{}

var _ board.Figure = hero{}

func (hero) Define(b *board.Plugin) {
	shape := board.Shape{Size: heroWide, Height: heroTall}
	units := board.NewUnits[heroRow](b, shape, func(u heroRow) geom.Vec {
		if u.At != (geom.Vec{}) {
			return u.At
		}
		return b.Read(0).Board().CellCenter(u.Start)
	})
	profile := steering.Steering{
		MaxSpeed: heroSpeed,
		Sprint:   3,
		Accel:    heroSpeed * 4,
		Brake:    heroSpeed * 6,
	}
	units.Define(HeroKind, unit.Mover{Domain: cell.Land}, profile,
		comp.Const(world.Velocity{Dir: geom.NewVec(1, 0)}),
		comp.Const(gravity.Body{Leap: heroLeap}),
		comp.Const(light.Shadow{Cast: light.Silhouette}))
}

func (hero) Look(a *world.Atlas, w *world.Plugin) {
	a.Add(kind.Named[heroRow](w.Kinds(), HeroKind), heroSprite, func(dst *render.Canvas, size int) {
		s := float32(size)
		dst.FillCircle(s/2, s*0.25, s*0.2, heroColor)
		dst.FillRect(s*0.3, s*0.45, s*0.4, s*0.5, heroColor)
		dst.FillRect(s*0.15, s*0.5, s*0.15, s*0.3, heroColor)
		dst.FillRect(s*0.7, s*0.5, s*0.15, s*0.3, heroColor)
	}).Upright().Uncovered()
}
