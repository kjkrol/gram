package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// pave has the village's street lie in the world by its outline, the ring round its cells as
// the map lays them: what a door's socket is joined to
func (a *arena) pave() {
	outlines := a.world.Write().Outlines()
	outlines.Lay(outline.Outline{Kind: outlines.Named(StreetOutline), Ring: []geom.Vec{
		geom.NewVec(1*CellSize, 10*CellSize),
		geom.NewVec(31*CellSize, 10*CellSize),
		geom.NewVec(31*CellSize, 11*CellSize),
		geom.NewVec(1*CellSize, 11*CellSize),
	}})
}
