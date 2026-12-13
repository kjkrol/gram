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
	skyColor   = color.RGBA{R: 150, G: 178, B: 204, A: 255}
	panelColor = color.RGBA{R: 20, G: 24, B: 30, A: 200}
)

// a green ground under grey roads: lanes of asphalt, a junction's middle and a roundabout's
// sectors the same, pavements, footways and squares of pale stones, verges, islands, the
// land between roads and the green strips greener than the ground, a road's bank the ground's
// own green, tracks of earth, the
// crossings white, steps and car parks greys of their own, the sea as the ground
var cellColors = map[string]color.RGBA{
	GroundCell:     {R: 96, G: 142, B: 78, A: 255},
	SeaCell:        {R: 96, G: 142, B: 78, A: 255},
	LaneCell:       {R: 78, G: 80, B: 84, A: 255},
	PavementCell:   {R: 176, G: 170, B: 158, A: 255},
	VergeCell:      {R: 120, G: 150, B: 84, A: 255},
	IslandCell:     {R: 120, G: 150, B: 84, A: 255},
	BankCell:       {R: 96, G: 142, B: 78, A: 255},
	MiddleCell:     {R: 78, G: 80, B: 84, A: 255},
	SectorCell:     {R: 78, G: 80, B: 84, A: 255},
	SquareCell:     {R: 188, G: 178, B: 156, A: 255},
	PedestrianCell: {R: 188, G: 178, B: 156, A: 255},
	SeparatorCell:  {R: 110, G: 146, B: 80, A: 255},
	IsletCell:      {R: 110, G: 146, B: 80, A: 255},
	FootwayCell:    {R: 168, G: 162, B: 150, A: 255},
	GreenCell:      {R: 108, G: 156, B: 74, A: 255},
	TrackCell:      {R: 138, G: 118, B: 92, A: 255},
	CrossingCell:   {R: 206, G: 206, B: 200, A: 255},
	StepsCell:      {R: 150, G: 140, B: 128, A: 255},
	CarParkCell:    {R: 112, G: 112, B: 116, A: 255},
	BuildingCell:   {R: 150, G: 132, B: 110, A: 255},
}

func (m *mainScene) screen() *ui.Element {
	a := m.arena
	cam := a.cameras.Write().New(cameras.Isometrically, camera.Config{Zoom: StartZoom})
	if a.fresh {
		cam.CenterOn(StartX, StartY, 0)
	}
	return ui.Layers(
		ui.Blank().Fill(skyColor),
		ui.Image(render.NewFeed(cam, a.world.Read(0).Picture())).
			Input(a.players.Through(a.player)),
		ui.MiddleLeft(a.roads.Kinds()).Margin(16),
		ui.TopMiddle(a.roads.Bending()).Margin(16),
		ui.BottomMiddle(a.roads.Reason().Padding(6).Fill(panelColor)).Margin(40),
		ui.Center(a.roads.Window()),
		ui.Center(a.roads.RazeWindow()),
	)
}
