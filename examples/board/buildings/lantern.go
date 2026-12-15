package main

import (
	"image/color"

	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/solid"
)

// a street lamp as in life, metres: its post, how high its glass hangs under its shade, how far
// its light reaches, and half the angle of the cone its shade lets it out by, radians
const (
	lanternTall   = 5
	lanternGlass  = 4.45
	lanternReach  = 20
	lanternSpread = 1.2
)

var (
	lanternIron  = color.RGBA{R: 52, G: 56, B: 60, A: 255}
	lanternGlow  = color.RGBA{R: 255, G: 226, B: 160, A: 255}
	lanternLight = [3]float32{1, 0.82, 0.55}
)

type lanternRow struct {
	At cell.ID `yaml:"at"`
}

// lantern is a street lamp by the road: from dusk its light falls from under its shade onto the
// ground round it, none of it going up.
type lantern struct{}

var _ board.Figure = lantern{}

func (lantern) Define(b *board.Plugin) {
	shape := board.Shape{Size: scale.Units(0.6), Height: scale.Units(lanternTall)}
	lanterns := board.NewEntities(b, shape, func(r lanternRow) cell.ID { return r.At })
	lanterns.Define(LanternKind,
		comp.Const(light.Source{
			Color:    lanternLight,
			Strength: 1.3,
			Reach:    scale.Units(lanternReach),
			Raised:   scale.Units(lanternGlass - lanternTall/2.0),
			Way:      [3]float32{0, 0, -1},
			Spread:   lanternSpread,
			AtDusk:   true,
		}),
		comp.Const(light.Shadow{Cast: light.NoShadow}))
}

func (lantern) Look(a *world.Atlas, w *world.Plugin) {
	m := scale.Units
	a.AddBody(kind.Named[lanternRow](w.Kinds(), LanternKind), 16, solid.Body{
		Wide: m(1.2),
		Tall: m(lanternTall),
		Parts: []solid.Part{
			{Shape: solid.Box, To: [3]float32{0, 0, m(0.5)}, Wide: m(0.34), Tip: m(0.22)},
			{Shape: solid.Box, From: [3]float32{0, 0, m(0.5)}, To: [3]float32{0, 0, m(4.3)},
				Wide: m(0.14), Tip: m(0.1)},
			{Shape: solid.Spheroid, From: [3]float32{0, 0, m(4.25)},
				To: [3]float32{0, 0, m(4.65)}, Wide: m(0.5), Paint: 1},
			{Shape: solid.Cone, From: [3]float32{0, 0, m(4.5)}, To: [3]float32{0, 0, m(4.9)},
				Wide: m(1.1), Tip: m(0.12)},
			{Shape: solid.Spheroid, From: [3]float32{0, 0, m(4.88)}, To: [3]float32{0, 0, m(5)},
				Wide: m(0.14)},
		},
		Paints: []solid.Paint{
			{Colour: lanternIron},
			{Colour: lanternGlow, Shines: true},
		},
	})
}
