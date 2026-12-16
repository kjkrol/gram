package world

import (
	"fmt"

	"github.com/kjkrol/gram/entity"
	"github.com/kjkrol/gram/model"
)

// What an entity carries, as package entity has it, under the world's own names.
type (
	Base     = entity.Base
	Position = entity.Position
	Velocity = entity.Velocity
	Z        = entity.Z
	Layers   = entity.Layers
	Eye      = entity.Eye
	Lie      = entity.Lie
	Stand    = entity.Stand
	Rest     = entity.Rest
)

// RestOn is the Rest of an entity drawn as the model that rests so (model.Mesh.Rests): stood
// by the ground's plugin on the ground under its points, leaning with it, its hung part let
// down on its tip. It panics on more points than entity.MaxRests.
func RestOn(r model.Rests) Rest {
	if len(r.Points) > entity.MaxRests {
		panic(fmt.Sprintf("world: a model rests by %d points, at most %d", len(r.Points),
			entity.MaxRests))
	}
	out := Rest{
		Count: uint8(len(r.Points)),
		Hung:  r.Hung,
		Hinge: r.Hinge,
		Tip:   r.Tip,
		Reach: model.BendReach,
	}
	copy(out.Points[:], r.Points)
	return out
}

// StepReach is how far an entity may travel in one tick, as a share of its own shorter side.
const StepReach = entity.StepReach

// LayersOf is the Layers an entity carries, every plane for one carrying none.
func LayersOf(p *Layers) Layers { return entity.LayersOf(p) }
