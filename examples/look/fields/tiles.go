package main

import (
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render"
)

// ground is a kind of the valley's ground, walked at its pace.
type ground struct {
	name string
	kind cell.Kind
}

var _ board.Tile = ground{}

var grounds = []ground{
	{name: MeadowCell, kind: cell.Kind{Pace: 1, Allows: cell.Land}},
	{name: PloughedCell, kind: cell.Kind{Pace: 0.6, Allows: cell.Land}},
	{name: SandCell, kind: cell.Kind{Pace: 0.5, Allows: cell.Land}},
	{name: RoadCell, kind: cell.Kind{Pace: 1, Allows: cell.Land}},
	{name: RockCell, kind: cell.Kind{Pace: 0.4, Allows: cell.Land}},
	{name: WoodCell, kind: cell.Kind{Pace: 0.8, Allows: cell.Land}},
}

func (g ground) Define(b *board.Plugin) { b.Read(0).CellKinds().Define(g.name, g.kind) }

func (g ground) Look(a *board.Atlas, _ *board.Plugin) {
	a.Add(g.name, render.Solid(groundLooks[g.name].color))
}

func tiles() []board.Tile {
	all := make([]board.Tile, len(grounds))
	for i, g := range grounds {
		all[i] = g
	}
	return all
}
