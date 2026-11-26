package mosaic

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/render"
)

// Map is a ground: its heights and the roads laid over it.
type Map struct {
	// Ground is the height at a place, world units, and Far the same told from afar, cheaper
	// to ask; nil, level and Ground.
	Ground func(at geom.Vec) float32
	Far    func(at geom.Vec) float32
	// Tile is the side of the squares the ground is laid and let go in as the cameras move;
	// zero, 512.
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

// Kind is a kind of the ground's surface.
type Kind uint8

// The kinds: the ground itself, a road's lanes, its pavement, its verge and a junction's
// island, the ground a road keeps beside it, and a junction's carriageway; a square's or a
// pedestrian street's ground, the land between roads, a footway, the green strip between a
// footway and a carriageway, and a track's way; a pedestrian crossing, a flight of steps and a
// car park.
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
	Kinds
)

// Look is the colour each kind of surface is drawn in, and which shade each takes and whether
// the lamps light it (render.Taking): zero all, render.Shines none.
type Look struct {
	Colors [Kinds]color.RGBA
	Takes  [Kinds]render.Taking
}

// DefaultLook is a green ground under grey roads.
var DefaultLook = Look{Colors: [Kinds]color.RGBA{
	Ground:      {R: 96, G: 142, B: 78, A: 255},
	Carriageway: {R: 78, G: 80, B: 84, A: 255},
	Pavement:    {R: 176, G: 170, B: 158, A: 255},
	Verge:       {R: 120, G: 150, B: 84, A: 255},
	Roadside:    {R: 104, G: 144, B: 80, A: 255},
	Middle:      {R: 84, G: 86, B: 90, A: 255},
	Square:      {R: 188, G: 178, B: 156, A: 255},
	Separator:   {R: 110, G: 146, B: 80, A: 255},
	Footway:     {R: 168, G: 162, B: 150, A: 255},
	Green:       {R: 108, G: 156, B: 74, A: 255},
	Track:       {R: 138, G: 118, B: 92, A: 255},
	Crossing:    {R: 206, G: 206, B: 200, A: 255},
	Steps:       {R: 150, G: 140, B: 128, A: 255},
	CarPark:     {R: 112, G: 112, B: 116, A: 255},
}}
