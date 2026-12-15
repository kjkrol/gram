package main

import (
	"image/color"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/ui"
)

type mainScene struct {
	arena *arena
}

var (
	grassColor  = color.RGBA{R: 104, G: 148, B: 78, A: 255}
	bladeColor  = color.RGBA{R: 84, G: 128, B: 62, A: 255}
	earthColor  = color.RGBA{R: 156, G: 136, B: 104, A: 255}
	pebbleColor = color.RGBA{R: 132, G: 116, B: 92, A: 255}
)

func (m *mainScene) screen() *ui.Element {
	a := m.arena
	a.topography.WithAtmosphere(a.atmosphere.Read(0))
	cam := a.cameras.Write().New(cameras.Isometrically,
		camera.Config{Zoom: StartZoom, Follow: HeroName})
	return ui.Layers(
		ui.Image(render.NewFeed(cam, a.world.Read(0).Picture())).
			Input(a.players.Through(a.player)),
		ui.Drawer(a.world.Read(0).Clock().HUD()),
	)
}
