package main

import (
	"image/color"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

// homes is the kinds of buildings of the village, their sizes in metres as in life: a cottage
// under a hipped roof, a shed, a house of a street under a gabled one, a hall under a flat one
// with a room on it, each with a door where its line gives it one, a chapel with its tower
// under a pyramid, and a mill, a well, a fountain, cabins, a house of two rooms, a farmhouse
// and a tower of two storeys, huts and a house of flats standing as their models.
type homes struct{}

var (
	_ buildings.Figure   = homes{}
	_ buildings.Stateful = homes{}
	_ buildings.Ruled    = homes{}
)

// a house's door is joined to a street lying within a front yard's depth of it, 10 m
var yard = scale.Units(10)

// the ground before a door may lie a metre over or under its floor
var doorstep = scale.Units(1)

// a door swings as long, turned again only once it rests
const swing = 500 * time.Millisecond

// a door swung open hangs open; one something stands before is barred
func (homes) Effects(p *buildings.Plugin) {
	fx := p.World().Write().Effects()
	fx.Define(OpenEf, effect.Spec{
		effect.Alter(func(l *buildings.Leaf) { l.Shut = false }),
	})
	fx.Define(SwingingEf, effect.Spec{effect.Lasts(swing)})
	fx.Define(BarredEf, effect.Spec{})
}

// a door is told as something comes to stand before it and goes
func (homes) Rules(p *buildings.Plugin) {
	barred := p.World().Write().Effects().Named(BarredEf)
	p.World().Roles().Define(DoorRole,
		act.Branch[world.Barred]{
			Name: "something before it",
			When: cond.Self.If(cond.Always),
			Then: act.Self.Put(barred),
		},
		act.Branch[world.Cleared]{
			Name: "nothing before it",
			When: cond.Self.If(cond.Always),
			Then: act.Self.Take(barred),
		})
}

// a door of the village, 1.1 m wide and 2.2 m tall
var doorway = cell.Gap{Width: scale.Units(1.1), Height: scale.Units(2.2)}

func (homes) Define(p *buildings.Plugin) {
	m := scale.Units
	// a door hangs shut till the hero opens it, met by whoever comes up to it
	door := kind.Spec{
		comp.Const(collision.Collider{}),
		ceremony.Plays(p.World().Roles().Named(DoorRole)),
	}
	p.Types().Define(CottageKind, buildings.Spec{
		Storey: m(3),
		Floors: 1,
		Size:   geom.NewVec(m(7), m(5.5)),
		Walls:  limeColor,
		Washes: []buildings.Wash{
			{Colour: limeColor, Share: 55},
			{Colour: creamColor, Share: 25},
			{Colour: ochreColor, Share: 12},
			{Colour: pinkColor, Share: 8},
		},
		Stone:   stoneColor,
		Tiles:   tileColor,
		Bay:     m(2),
		Parts:   []buildings.Part{{Roof: buildings.Hip, Pitch: 0.5}},
		Door:    doorway,
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Doorway: door,
	})
	p.Types().Define(TownhouseKind, buildings.Spec{
		Storey:  m(3),
		Floors:  3,
		Size:    geom.NewVec(m(7.5), m(6)),
		Walls:   ochreColor,
		Stone:   stoneColor,
		Tiles:   tileColor,
		Bay:     m(1.5),
		Parts:   []buildings.Part{{Roof: buildings.Gable, Pitch: 0.45}},
		Door:    doorway,
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Doorway: door,
	})
	p.Types().Define(HallKind, buildings.Spec{
		Storey: m(4),
		Floors: 1,
		Size:   geom.NewVec(m(14), m(7)),
		Walls:  brickColor,
		Tiles:  gravelColor,
		Bay:    m(2.5),
		Parts: []buildings.Part{
			{Roof: buildings.Flat},
			{
				Roof:  buildings.Flat,
				Size:  geom.NewVec(m(4), m(3)),
				Off:   geom.NewVec(0.5, 0),
				Above: m(2.5),
				Blind: true,
			},
		},
		Door:    doorway,
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Doorway: door,
	})
	p.Types().Define(ShedKind, buildings.Spec{
		Storey: m(2.4),
		Floors: 1,
		Size:   geom.NewVec(m(6), m(4)),
		Walls:  brickColor,
		Tiles:  slateColor,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 0.4}},
	})
	p.Types().Define(ChapelKind, buildings.Spec{
		Storey: m(4.5),
		Floors: 1,
		Size:   geom.NewVec(m(12), m(6)),
		Walls:  limeColor,
		Stone:  stoneColor,
		Tiles:  tileColor,
		Bay:    m(3),
		Parts: []buildings.Part{
			{Roof: buildings.Gable, Pitch: 0.8},
			{
				Roof:  buildings.Pyramid,
				Pitch: 1.4,
				Size:  geom.NewVec(m(2.6), m(2.6)),
				Off:   geom.NewVec(-0.75, 0),
				Above: m(4),
				Tiles: slateColor,
				Blind: true,
			},
		},
	})
	// assembled along its outline, whatever corners that has: its walls of bays made in
	// Blender, a hip over it as far in as the outline lets
	p.Types().Define(TenementKind, buildings.Spec{
		Storey: m(3),
		Floors: 2,
		Walls:  limeColor,
		Stone:  stoneColor,
		Tiles:  tileColor,
		Washes: []buildings.Wash{
			{Colour: limeColor, Share: 50},
			{Colour: creamColor, Share: 30},
			{Colour: pinkColor, Share: 20},
		},
		Kit: buildings.Kit{
			Bay:    m(3.2),
			Wall:   mesh("bay-wall").Marked("lime").Glazed("glass"),
			Ground: mesh("bay-ground").Marked("lime").Glazed("glass"),
			Door:   mesh("bay-door").Marked("lime").Glazed("glass"),
			Roof:   buildings.Hip,
			Pitch:  0.55,
		},
	})
	// what stands as a model made in Blender: in the way as high as a walker is tall
	p.Types().Define(MillKind, buildings.Spec{
		Mesh:  mesh(MillKind),
		Clip:  TurnClip,
		Clear: m(2),
	})
	p.Types().Define(WellKind, buildings.Spec{Mesh: mesh(WellKind), Clear: m(2)})
	p.Types().Define(FountainKind, buildings.Spec{Mesh: mesh(FountainKind), Clear: m(2)})
	// one model, each cabin's lime and chimney washed a colour of its own, seen into by its
	// panes, its door the model's own leaf, swinging into its room
	p.Types().Define(CabinKind, buildings.Spec{
		Mesh:    mesh(CabinKind).Marked("lime", "chimney").Glazed("glass"),
		Clear:   m(2),
		Stone:   stoneColor,
		Stairs:  m(1.5),
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Inward:  true,
		Doorway: door,
		Washes: []buildings.Wash{
			{Colour: limeColor, Share: 1},
			{Colour: creamColor, Share: 1},
			{Colour: ochreColor, Share: 1},
			{Colour: pinkColor, Share: 1},
		},
	})
	// a farmhouse of two storeys on two cells, two rooms on each, its stairs inside straight, and a
	// tower of two storeys on one, too high a storey for straight stairs: they wind round a corner
	for name, wash := range map[string]color.RGBA{FarmhouseKind: creamColor, TowerKind: limeColor} {
		marked := []string{"lime"}
		if name == FarmhouseKind {
			marked = append(marked, "chimney")
		}
		p.Types().Define(name, buildings.Spec{
			Mesh:    mesh(name).Marked(marked...).Glazed("glass"),
			Clear:   m(2),
			Stone:   stoneColor,
			Stairs:  m(1.5),
			Reach:   yard,
			Step:    doorstep,
			Shut:    true,
			Swing:   swing,
			Inward:  true,
			Doorway: door,
			Washes:  []buildings.Wash{{Colour: wash, Share: 1}},
		})
	}
	// a hut of one room, two to a cell, its door open from the start for whoever is sent in
	p.Types().Define(HutKind, buildings.Spec{
		Mesh:    mesh(HutKind).Marked("lime").Glazed("glass"),
		Clear:   m(2),
		Stone:   stoneColor,
		Stairs:  m(1.5),
		Reach:   yard,
		Step:    doorstep,
		Swing:   swing,
		Inward:  true,
		Doorway: door,
		Washes: []buildings.Wash{
			{Colour: pinkColor, Share: 1},
			{Colour: creamColor, Share: 1},
		},
	})
	// a house of flats, two storeys of a stair hall and two flats of two rooms, up a stair of two
	// flights over a landing
	p.Types().Define(FlatsKind, buildings.Spec{
		Mesh:    mesh(FlatsKind).Marked("lime", "chimney").Glazed("glass"),
		Clear:   m(2),
		Stone:   stoneColor,
		Stairs:  m(1.5),
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Inward:  true,
		Doorway: door,
		Washes:  []buildings.Wash{{Colour: creamColor, Share: 1}},
	})
	// a house of two rooms on two cells, entered by its door into one and a doorway between them
	p.Types().Define(LodgeKind, buildings.Spec{
		Mesh:    mesh(LodgeKind).Marked("lime", "chimney").Glazed("glass"),
		Clear:   m(2),
		Stone:   stoneColor,
		Stairs:  m(1.5),
		Reach:   yard,
		Step:    doorstep,
		Shut:    true,
		Swing:   swing,
		Inward:  true,
		Doorway: door,
		Washes: []buildings.Wash{
			{Colour: ochreColor, Share: 1},
		},
	})
}
