package mosaic

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// Map is a ground: its heights and the roads laid over it.
type Map struct {
	// Ground is the height at a place, world units, and Far the same told from afar, cheaper
	// to ask; nil, level and Ground.
	Ground func(at geom.Vec) float32
	Far    func(at geom.Vec) float32
	// Tile is the side of the squares the ground is laid in, a window of them at a time; zero,
	// 512.
	Tile float32
	// Apart is how far apart the ground's points lie at their finest, thinned over Rungs rungs
	// where the heights let them; zero, 2 and 6.
	Apart float32
	Rungs int
	Seed  uint64
	// Roads is the ground's roads in metres, laid as the mosaic's board; nil, none.
	Roads *roads.Network
	// the level whose tiles carry the board laid already, read a part at a time, and the level
	// in tiles the heights are read from
	level *mapfile.File
	tiles *mapfile.File
	// the level's coasts, which Ground and Far are told by, and the shore drawn along; the
	// heights before them, which the ground's points are chosen by: a coast moves no cell
	coast   *coast
	heights func(at geom.Vec) float32
	// the roads off the ground holding Ground and Far, and the heights before they hold them
	off *site.Off
	// whether the roads of the ground are laid as bands of their own, the board's points the
	// ground's alone, and those roads as they are drawn
	bands         bool
	on            *site.On
	estates       *site.Estates
	bare, bareFar func(at geom.Vec) float32
	// tied, the ground lies by the roads as their edges do
	tied bool
	// the stretches of its tunnels' lines the ground does not cover, laid as roads in cuttings,
	// and whether they were told with the roads, not to be found in the level's own features
	opens  []opening
	opened bool
	// the buildings its features tell, the ground laid level under each where its roads lie as
	// bands, and whether they were told with the roads, not to be read of the level's own
	buildings []mapfile.Footprint
	built     bool
	// the terraces the ground round its buildings lies on, nil none, and those a bake worked
	// out, laid anew from where the roads changed
	terraces *terraceIndex
	kept     *site.Terraced
}

// Banded reports whether the map lays its roads of the ground as bands of their own over the
// ground's cells, the level's manifest saying mosaic: {roads: bands}.
func (m Map) Banded() bool { return m.bands }

// choosing is the heights the ground's points are chosen by: the level's own, its coasts aside
func (m Map) choosing() func(at geom.Vec) float32 {
	if m.heights != nil {
		return m.heights
	}
	return m.Ground
}

func (m Map) filled() Map {
	if m.Apart == 0 {
		m.Apart = 2
	}
	if m.Rungs == 0 {
		m.Rungs = 6
	}
	if m.Tile == 0 {
		m.Tile = 512
	}
	if m.Ground == nil {
		m.Ground = func(geom.Vec) float32 { return 0 }
	}
	if m.Far == nil {
		m.Far = m.Ground
	}
	return m
}

// Kind is a kind of the ground's surface, as a level's meshes draw it.
type Kind uint8

// The kinds: the ground itself, a road's lanes, its pavement, its verge and a junction's
// island, the ground a road keeps beside it, and a junction's carriageway; a square's or a
// pedestrian street's ground, the land between roads, a footway, the green strip between a
// footway and a carriageway, and a track's way; a pedestrian crossing, a flight of steps and a
// car park; the sea, the ground's own lying at zero or under, drawn so where a map maker tells
// covers (Baking.Cover); a stream's water and a channel's (Baking.Water); and a tunnel's mouth
// on its portal, which no bake lays any more: a level baked before keeps it.
const (
	Ground Kind = iota
	Carriageway
	Pavement
	Verge
	Roadside
	Middle
	Square
	Separator
	Footway
	Green
	Track
	Crossing
	Steps
	CarPark
	Sea
	Stream
	Channel
	Mouth
	Kinds
)
