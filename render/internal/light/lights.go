package light

import "github.com/kjkrol/gram/camera"

// Lights are a scene's lights for a frame: the distant light, the lamps and those picked for
// each camera, whether the ground's shade is baked coarse, the blocks whose shadows the ground
// bakes in sets by the part of the world they stand in, the ground they are baked over (one of
// under two corners a side: none), and the height of the ground under a point (nil: level at 0,
// where the lamps cast shadows too).
type Lights struct {
	Sun   Distant
	Lamps []Lamp
	// Seen are the lamps picked for each camera; one with none picked is lit by every lamp,
	// none casting a shadow.
	Seen     []LampsSeen
	Coarse   bool
	Casts    []BlockSet
	Ground   Lattice
	GroundAt func(x, y float32) float32
	// Shelters are the roofs over the world, a Shadowing's Shelter naming one; their Version is
	// raised whenever they change.
	Shelters        []Shelter
	SheltersVersion uint64
}

// LampsSeen are the lamps shining before a camera and those of them casting shadows there, by
// their places in Lights.Lamps, rising.
type LampsSeen struct {
	Camera camera.Camera
	Shine  []uint32
	Cast   []uint32
}

// BlockSet is the blocks standing in one part of the world, their joint rectangle Box (origin and
// size) and the highest of their tops, so the shade is baked anew only where a set changed. Its
// Version is raised whenever its blocks stand other than before, and a set at the same place in
// Lights.Casts is the same part from frame to frame.
type BlockSet struct {
	Box     [4]float32
	Top     float32
	Version uint64
	Blocks  []Block
}

// Block is a solid whose shadow the ground bakes: a rectangle round (X, Y) running (UX, UY),
// Along from its middle that way and Wide across, standing from Bottom up to Top. Of a Shape,
// the shape's triangles cast it, stood on Bottom at the middle and turned the same, within it.
type Block struct {
	X, Y, UX, UY, Along, Wide, Bottom, Top float32
	Shape                                  *Shape
}

// Shape is the triangles a Block casts its shadow by in place of its box: x, y and how high over
// its foot a corner, three corners a triangle. One is made once and shared by its blocks.
type Shape struct{ Corners []float32 }

// Lattice is the ground the shade is baked over: Cols by Rows corners Cell world units apart from
// the origin, the lowest Low high and the highest Low+Span; Version counts the changes to the
// heights. Level ground is a Lattice of no Span.
type Lattice struct {
	Cols, Rows int
	Cell       float32
	Low, Span  float32
	Version    uint64
}
