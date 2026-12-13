package main

import (
	"image/color"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/cameras"
	"github.com/kjkrol/gram/plugins/roads"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/ui"
)

type mainScene struct {
	arena *arena
}

var (
	walkerColor = color.RGBA{R: 230, G: 80, B: 80, A: 255}
	panelColor  = color.RGBA{R: 20, G: 24, B: 30, A: 200}

	grassColor    = color.RGBA{R: 96, G: 142, B: 78, A: 255}
	grassLitColor = color.RGBA{R: 106, G: 154, B: 84, A: 255}
	waterColor    = color.RGBA{R: 50, G: 100, B: 180, A: 255}
	waterLitColor = color.RGBA{R: 80, G: 130, B: 205, A: 255}
	woodColor     = color.RGBA{R: 62, G: 110, B: 58, A: 255}
	woodDimColor  = color.RGBA{R: 34, G: 84, B: 42, A: 255}
	laneColor     = color.RGBA{R: 78, G: 80, B: 84, A: 255}
	trackColor    = color.RGBA{R: 150, G: 126, B: 92, A: 255}
	pavedColor    = color.RGBA{R: 176, G: 170, B: 158, A: 255}
	gridColor     = color.RGBA{R: 20, G: 30, B: 20, A: 70}

	roadsLook = roads.Look{
		Lane:     laneColor,
		Pavement: pavedColor,
		Verge:    color.RGBA{R: 120, G: 150, B: 84, A: 255},
		Green:    color.RGBA{R: 108, G: 156, B: 74, A: 255},
		Track:    trackColor,
		Paint:    color.RGBA{R: 232, G: 232, B: 226, A: 255},
	}
)

func (m *mainScene) screen() *ui.Element {
	a := m.arena
	a.roads.WithLook(roadsLook)
	feed := render.NewFeed(a.cameras.Write().New(cameras.FromAbove,
		camera.Config{Zoom: StartZoom}), a.world.Read(0).Picture())
	return ui.Layers(
		ui.Image(feed).Input(a.players.Through(a.player)),
		ui.MiddleLeft(a.roads.Kinds()).Margin(16),
		ui.TopMiddle(a.roads.Bending()).Margin(16),
		ui.BottomMiddle(a.roads.Reason().Padding(6).Fill(panelColor)).Margin(40),
		ui.Center(a.roads.Window()),
		ui.Center(a.roads.RazeWindow()),
	)
}
