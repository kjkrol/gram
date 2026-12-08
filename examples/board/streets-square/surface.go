package main

import "github.com/kjkrol/gram/plugins/board"

type surface struct{}

var _ board.Surface = surface{}

func (surface) Look(a *board.Atlas, b *board.Plugin) {
	a.Grid(board.Line{Color: gridColor, Width: 1})
	a.Holds(board.DefaultHoldWidth)
}
