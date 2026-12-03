package main

import (
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// bridge is a road's bridge as the level's map lays it over its cells, a railing a metre high
// keeping a walker on it; the ground's own drawing shows its deck.
type bridge struct{}

var _ bridges.Figure = bridge{}

func (bridge) Define(p *bridges.Plugin) {
	p.Types().Define(BridgeKind, bridges.Spec{
		Allows:    cell.Land,
		Width:     18,
		Thickness: 1.2,
		Pace:      1,
		Rail:      cell.Rail{Keeps: cell.Land, Height: 1},
	})
}

func (bridge) Look(a *world.Atlas, p *bridges.Plugin) {
	t := p.Types().Named(BridgeKind)
	a.Add(t.Deck(), 1, unseen)
	a.Add(t.Pier(), 1, unseen)
}

// unseen is the look of what the ground's drawing shows for it
func unseen(*render.Canvas, int) {}
