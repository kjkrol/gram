package bodies

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
	"github.com/kjkrol/gram/plugins/navigation/internal/pathfind"
	"github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/uid"
)

// Member is a unit as a tick of navigation sees it.
type Member struct {
	ID     uid.UID64
	Cell   cell.ID
	From   cell.ID // where a new route sets off: its cell, or where its step ends
	Leg    order.Leg
	Domain cell.Domain
	Pos    world.Position
	Round  bool     // the circle inscribed in its box, as collision meets it
	Vel    geom.Vec // world units a second
	Facing geom.Vec // the way it faces, standing too
	// the way off the units it touches, an axis at a time: -1, 0 or 1, and 0 between two
	Touching geom.Vec
	Z        world.Z
	Lift     float32
	Weight   float32 // kg
	Brake    float32 // world units a second²
	Share    float32 // of its top speed, what the ground leaves it this tick: 1 without a Pace
	MaxSpeed float32 // world units a second
	Order    *order.MoveOrder
	// Field is the field of its group's goal this ask, nil for none; Hierarchy the hierarchy
	// serving its class this ask, nil for none.
	Field     *pathfind.Field
	Hierarchy *pathfind.Hierarchy
	// who came at m last tick, a step into m's cell refused
	PressedBy uid.UID64
	Pressed   bool
	Owners    tag.Tags[owner.Family]
	// Level is the level its sector is ticked at, read off its marks.
	Level lod.Level
}

// Centre is the middle of m's box.
func (m Member) Centre() geom.Vec { return m.Pos.Center() }

// BodyOf is the body a search for a route takes standing as z says over size, its box on the
// ground, zero fitting any lane, round the circle inscribed in it, weighing weight kg.
func BodyOf(z world.Z, size geom.Vec, round bool, weight float32) pathfind.Body {
	return pathfind.Body{Feet: z.Altitude, Step: z.Reach(), Height: z.Height, Size: size,
		Round: round, Weight: weight}
}

// Body is m as a search for its route takes it.
func (m Member) Body() pathfind.Body { return BodyOf(m.Z, m.Pos.Size, m.Round, m.Weight) }

// Levels reads the level a unit's sector is ticked at off its marks, optional columns of a query.
type Levels struct {
	l0 goke.OptComp[sector.L0]
	l1 goke.OptComp[sector.L1]
	l3 goke.OptComp[sector.L3]
	l4 goke.OptComp[sector.L4]
	l5 goke.OptComp[sector.L5]
	l6 goke.OptComp[sector.L6]
}

// Bind adds the marks to qb.
func (l *Levels) Bind(qb *goke.QueryBuilder) *goke.QueryBuilder {
	return qb.Optional(&l.l0, &l.l1, &l.l3, &l.l4, &l.l5, &l.l6)
}

// Of is the level of the chunk or the entity cur stands at, Standard marked so or unmarked.
func (l *Levels) Of(cur *goke.Cursor) lod.Level {
	switch {
	case l.l0.Present(cur):
		return lod.L0
	case l.l1.Present(cur):
		return lod.L1
	case l.l3.Present(cur):
		return lod.L3
	case l.l4.Present(cur):
		return lod.L4
	case l.l5.Present(cur):
		return lod.L5
	case l.l6.Present(cur):
		return lod.L6
	}
	return lod.Standard
}
