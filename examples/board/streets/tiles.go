package main

import (
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render"
)

// ground is a kind of the level's cells, of its land or of the sea
type ground struct {
	name string
	kind cell.Kind
}

var _ board.Tile = ground{}

var (
	dry = cell.Land | cell.Air
	wet = cell.Water | cell.Air
)

var grounds = []ground{
	{name: LaneCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: PavementCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: VergeCell, kind: cell.Kind{Pace: 0.6, Allows: dry}},
	{name: MiddleCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: SectorCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: IslandCell, kind: cell.Kind{Pace: 0.6, Allows: dry}},
	{name: BankCell, kind: cell.Kind{Pace: 0.5, Allows: dry}},
	{name: SeparatorCell, kind: cell.Kind{Pace: 0.6, Allows: dry}},
	{name: IsletCell, kind: cell.Kind{Pace: 0.6, Allows: dry}},
	{name: SquareCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: PedestrianCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: FootwayCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: GreenCell, kind: cell.Kind{Pace: 0.6, Allows: dry}},
	{name: TrackCell, kind: cell.Kind{Pace: 0.8, Allows: dry}},
	{name: CrossingCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: StepsCell, kind: cell.Kind{Pace: 0.5, Allows: dry}},
	{name: CarParkCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: BuildingCell, kind: cell.Kind{Pace: 1, Allows: dry}},
	{name: GroundCell, kind: cell.Kind{Pace: 0.4, Allows: dry}},
	{name: SeaCell, kind: cell.Kind{Pace: 1, Allows: wet}},
}

func (g ground) Define(b *board.Plugin) { b.Read(0).CellKinds().Define(g.name, g.kind) }

func (g ground) Look(a *board.Atlas, _ *board.Plugin) {
	a.Add(g.name, render.Solid(cellColors[g.name]))
}

func tiles() []board.Tile {
	all := make([]board.Tile, 0, len(grounds))
	for _, g := range grounds {
		all = append(all, g)
	}
	return all
}
