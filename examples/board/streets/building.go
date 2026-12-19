package main

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/buildings"
)

// homes is the kinds of the level's buildings, each as large and as tall as the map tells it:
// a house under a gabled roof and a barn with a gate, each entered where its entrance is, and
// a shed with no way in.
type homes struct{}

var _ buildings.Figure = homes{}

func (homes) Define(p *buildings.Plugin) {
	p.Types().Define(HouseKind, buildings.Spec{
		Storey: 3,
		Floors: 1,
		Size:   geom.NewVec(10, 7),
		Walls:  limeColor,
		Washes: []buildings.Wash{
			{Colour: limeColor, Share: 50},
			{Colour: creamColor, Share: 30},
			{Colour: ochreColor, Share: 20},
		},
		Stone: stoneColor,
		Tiles: tileColor,
		Bay:   2.5,
		Parts: []buildings.Part{{Roof: buildings.Gable, Pitch: 0.45}},
		// as wide as the map's entrances
		Door: cell.Gap{Width: 1.2, Height: 2.1},
		// joined to a pavement or a path as far before its door
		Reach: 2,
		// a house fronts its street's pavement: a leaf swung out would bar it
		Inward: true,
	})
	p.Types().Define(BarnKind, buildings.Spec{
		Storey: 3.6,
		Floors: 1,
		Size:   geom.NewVec(10, 7),
		Walls:  plankColor,
		Stone:  stoneColor,
		Tiles:  slateColor,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 0.5}},
		// a walker's box does not turn: a gate turned from the axes is as much wider than it
		Door:  cell.Gap{Width: 2, Height: 2.6},
		Reach: 4,
	})
	// a cabin of one room, a farmhouse of two storeys, two rooms on each and its stairs straight
	// inside, and a tower of two storeys, its stairs winding: models made in Blender, a room
	// each of the level's cells, their doors swinging in
	for _, house := range [][2]string{
		{CabinKind, CabinModel},
		{FarmhouseKind, FarmhouseModel},
		{TowerKind, TowerModel},
	} {
		marked := []string{"lime"}
		if house[0] != TowerKind {
			marked = append(marked, "chimney")
		}
		p.Types().Define(house[0], buildings.Spec{
			Mesh:   modelOf(house[1]).Marked(marked...).Glazed("glass"),
			Clear:  2,
			Stone:  stoneColor,
			Stairs: 1.5,
			Reach:  2,
			Inward: true,
			Washes: []buildings.Wash{
				{Colour: limeColor, Share: 1},
				{Colour: creamColor, Share: 1},
				{Colour: ochreColor, Share: 1},
			},
		})
	}
	p.Types().Define(ShedKind, buildings.Spec{
		Storey: 2.4,
		Floors: 1,
		Size:   geom.NewVec(6, 5),
		Walls:  plankColor,
		Tiles:  slateColor,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 0.4}},
	})
}
