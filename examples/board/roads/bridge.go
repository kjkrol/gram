package main

import (
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/bridges/site"
	"github.com/kjkrol/gram/plugins/world"
)

const (
	deckWidth     = 12
	deckThickness = 0.5
	pierWidth     = 2
)

var bridging = site.Rules{
	Longest:   3,
	Under:     3,
	Clearance: 1,
	Reshape:   2,
}

// bridge is a graded deck on piers, railed
type bridge struct{}

var _ bridges.Figure = bridge{}

func (bridge) Define(p *bridges.Plugin) {
	p.Types().Define(BridgeKind, bridges.Spec{
		Allows:    cell.Land,
		Width:     deckWidth,
		Thickness: deckThickness,
		Pace:      1,
		Rail:      cell.Rail{Keeps: cell.Land, Height: 1},
		Pier:      pierWidth,
	})
}

func (bridge) Look(a *world.Atlas, p *bridges.Plugin) {
	t := p.Types().Named(BridgeKind)
	// a stretch of timber planks between railings, drawn out over each cell of the deck
	a.AddMesh(t.Deck(), CellSize, mesh("deck")).Lying()
	// of dressed stone on a footing under a cap across the deck, as tall as it stands from its
	// foot to the deck
	a.AddMesh(t.Pier(), CellSize, mesh("pier")).Stretched()
}
