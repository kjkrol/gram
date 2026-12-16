package main

import (
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render"
)

type grass struct{}

var _ board.Tile = grass{}

func (grass) Define(b *board.Plugin) {
	b.Read(0).CellKinds().Define(GrassCell, cell.Kind{Pace: 1, Allows: cell.Land})
}

func (grass) Look(a *board.Atlas, _ *board.Plugin) { a.Add(GrassCell, turf) }

func turf(dst *render.Canvas, size int) {
	dst.Fill(grassColor)
	for i := 0; i < size; i += 7 {
		dst.FillRect(float32(i), float32((i*5)%size), 2, 4, bladeColor)
	}
}

type path struct{}

var _ board.Tile = path{}

func (path) Define(b *board.Plugin) {
	b.Read(0).CellKinds().Define(PathCell, cell.Kind{Pace: 1, Allows: cell.Land, Graded: true})
}

func (path) Look(a *board.Atlas, _ *board.Plugin) {
	a.Add(PathCell, func(dst *render.Canvas, size int) {
		dst.Fill(earthColor)
		for i := 0; i < size; i += 6 {
			dst.FillCircle(float32((i*7)%size), float32((i*11)%size), 1.5, pebbleColor)
		}
	})
}

// stood is the grass something heavy stands on: no villager is sent over it, and the hero
// walking onto it is stopped by what stands there, at its outline
type stood struct{}

var _ board.Tile = stood{}

func (stood) Define(b *board.Plugin) {
	b.Read(0).CellKinds().Define(StoodCell, cell.Kind{Pace: 1, Allows: upClose})
}

func (stood) Look(a *board.Atlas, _ *board.Plugin) { a.Add(StoodCell, turf) }
