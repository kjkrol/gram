package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// a half of the village's street as it lies in the world: the ring round its cells, the effect
// of the world's that shuts it, and its outline while it lies
type stretch struct {
	shut string
	ring []geom.Vec
	lot  outline.Lot
}

func cells(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{
		geom.NewVec(x0*CellSize, y0*CellSize),
		geom.NewVec(x1*CellSize, y0*CellSize),
		geom.NewVec(x1*CellSize, y1*CellSize),
		geom.NewVec(x0*CellSize, y1*CellSize),
	}
}

// the street west of the tenth column and east of it, as the map lays its cells
func stretches() []*stretch {
	return []*stretch{
		{shut: WestShutEf, ring: cells(1, 10, 10, 11)},
		{shut: EastShutEf, ring: cells(10, 10, 31, 11)},
	}
}

// pave has each half of the street lie in the world by its outline unless the world is under
// the effect shutting it: worked out of the effects, which are saved, and so again after a load
func (a *arena) pave() {
	w := a.world
	for _, s := range a.street {
		shut := w.Read(0).Effects().Has(w.Read(0).Clock().Entity(), a.effect(s.shut))
		switch {
		case shut && s.lot != 0:
			w.Write().Outlines().Lift(s.lot)
			s.lot = 0
		case !shut && s.lot == 0:
			s.lot = w.Write().Outlines().Lay(outline.Outline{Kind: StreetOutline, Ring: s.ring})
		}
	}
}

func (a *arena) effect(name string) effect.Effect {
	return a.world.Write().Effects().Named(name)
}
