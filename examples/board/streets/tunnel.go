package main

import (
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/underground"
)

// tunnel is a road's tunnel as the level's map lays it under its cells, as high as the map
// keeps its room.
type tunnel struct{}

var _ underground.Figure = tunnel{}

func (tunnel) Define(p *underground.Plugin) {
	p.Types().Define(TunnelKind, underground.Spec{
		Allows: cell.Land,
		Width:  13,
		Clear:  5,
		Pace:   1,
	})
}
