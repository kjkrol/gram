package main

import (
	"image/color"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/ui"
)

type mainScene struct {
	arena *arena
}

// groundLook is how a kind of ground looks from afar: its colour, near its photographs' mean,
// how softly it runs into its neighbours, and from how steep, in degrees, it turns to the
// rock's colour (0 never).
type groundLook struct {
	color  color.RGBA
	spread float32
	steep  float32
}

var groundLooks = map[string]groundLook{
	MeadowCell: {
		color:  color.RGBA{R: 104, G: 100, B: 40, A: 255},
		spread: 0.3,
		steep:  30,
	},
	PloughedCell: {
		color:  color.RGBA{R: 106, G: 82, B: 60, A: 255},
		spread: 0.25,
	},
	SandCell: {
		color:  color.RGBA{R: 152, G: 133, B: 104, A: 255},
		spread: 0.35,
	},
	RoadCell: {
		color:  color.RGBA{R: 138, G: 124, B: 104, A: 255},
		spread: 0.15,
	},
	RockCell: {
		color:  color.RGBA{R: 118, G: 104, B: 84, A: 255},
		spread: 0.3,
	},
	WoodCell: {
		color:  color.RGBA{R: 122, G: 96, B: 64, A: 255},
		spread: 0.3,
	},
}

func (m *mainScene) screen() *ui.Element {
	a := m.arena
	d := details()
	for _, g := range grounds {
		look := groundLooks[g.name]
		s := painter.Style{Spread: look.spread, Detail: d[g.name]}
		if look.steep > 0 {
			s.Steep, s.SteepFrom = groundLooks[RockCell].color, look.steep
		}
		a.topography.Style(g.name, s)
	}
	a.topography.WithAtmosphere(a.atmosphere.Read(0))
	cam := a.cameras.Write().New(cameras.Isometrically,
		camera.Config{Zoom: StartZoom, Follow: HeroName})
	return ui.Layers(
		ui.Image(render.NewFeed(cam, a.world.Read(0).Picture())).
			Input(a.players.Through(a.player)),
		ui.Drawer(a.world.Read(0).Clock().HUD()),
		ui.TopMiddle(a.atmosphere.Bar()).Margin(8),
	)
}
