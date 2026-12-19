package collision

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world"
)

// Field is the solid ground of a world, as the board gives it (Plugin.WithField). Solid and
// Walls visit every solid box and wall an entity on layers spanning band may overlap within box
// (false from visit ends the walk); Overhang is how much of box, as area, lies over ground that
// does not take the entity.
type Field interface {
	Solid(layers world.Layers, band Band, box geom.AABB, visit func(FieldBox) bool)
	Walls(layers world.Layers, band Band, box geom.AABB, visit func(collide.FieldWall) bool)
	Overhang(layers world.Layers, box geom.AABB) float32
}

// FieldBox is one solid box of a Field.
type FieldBox = collide.FieldBox

// Walled gives walls besides a Field's, standing or moving (Plugin.WithWalls): a door's leaf.
// Walls visits every wall an entity on layers spanning band may overlap within box.
type Walled interface {
	Walls(layers world.Layers, band Band, box geom.AABB, visit func(collide.FieldWall) bool)
}

// rested gives a body where it stands, no path behind it, the walls it is pushed out by where
// they are other than those it would meet on a path, round the circle inscribed in box.
type rested interface {
	rest(layers world.Layers, band Band, box geom.AABB, round bool,
		visit func(collide.FieldWall) bool)
}

// a field with walls besides its own; no field, the walls alone
type walled struct {
	field Field
	walls []Walled
}

var (
	_ Field  = walled{}
	_ rested = walled{}
)

func (w walled) Solid(layers world.Layers, band Band, box geom.AABB,
	visit func(FieldBox) bool) {
	if w.field != nil {
		w.field.Solid(layers, band, box, visit)
	}
}

func (w walled) Walls(layers world.Layers, band Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	w.visit(layers, band, box, visit, false, false)
}

func (w walled) rest(layers world.Layers, band Band, box geom.AABB, round bool,
	visit func(collide.FieldWall) bool) {
	w.visit(layers, band, box, visit, true, round)
}

func (w walled) visit(layers world.Layers, band Band, box geom.AABB,
	visit func(collide.FieldWall) bool, resting, round bool) {
	more := true
	each := func(wall collide.FieldWall) bool {
		more = visit(wall)
		return more
	}
	if w.field != nil {
		w.field.Walls(layers, band, box, each)
	}
	for _, src := range w.walls {
		if !more {
			return
		}
		if r, ok := src.(rested); ok && resting {
			r.rest(layers, band, box, round, each)
			continue
		}
		src.Walls(layers, band, box, each)
	}
}

func (w walled) Overhang(layers world.Layers, box geom.AABB) float32 {
	if w.field == nil {
		return 0
	}
	return w.field.Overhang(layers, box)
}
