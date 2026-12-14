package main

import (
	"image/color"

	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render"
)

// tile is a kind of cell: its name, who crosses it at what pace, and its colours
type tile struct {
	name   string
	kind   cell.Kind
	ground color.RGBA
	speck  color.RGBA
}

var _ board.Tile = tile{}

func tiles() []board.Tile {
	return []board.Tile{
		tile{GrassCell, cell.Kind{Pace: 0.4, Allows: cell.Land}, grassColor, grassLitColor},
		tile{WaterCell, cell.Kind{Pace: 1, Allows: cell.Water}, waterColor, waterLitColor},
		tile{WoodCell, cell.Kind{Pace: 0.2, Allows: cell.Land}, woodColor, woodDimColor},
		// what a road's cells are walked as: the board draws none of them, the roads do
		tile{LaneCell, cell.Kind{Pace: 1, Allows: cell.Land}, laneColor, laneColor},
		tile{TrackCell, cell.Kind{Pace: 0.8, Allows: cell.Land}, trackColor, trackColor},
		tile{PavedCell, cell.Kind{Pace: 1, Allows: cell.Land}, pavedColor, pavedColor},
	}
}

func (t tile) Define(b *board.Plugin) { b.Read(0).CellKinds().Define(t.name, t.kind) }

func (t tile) Look(a *board.Atlas, _ *board.Plugin) {
	a.Add(t.name, func(dst *render.Canvas, size int) {
		dst.Fill(t.ground)
		for i := 0; i < size; i += 6 {
			dst.FillRect(float32(i), float32((i*7)%size), 2, 4, t.speck)
		}
	})
}
