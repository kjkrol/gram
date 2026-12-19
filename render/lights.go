package render

import (
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/render/internal/light"
)

// Illumination is the light a thing is drawn in (light.Illumination).
type Illumination = light.Illumination

// Distant is a light from far off, the same everywhere (light.Distant).
type Distant = light.Distant

// Beam is a Distant ready to light many surfaces (light.Beam).
type Beam = light.Beam

// Umbra is where a shadow lies on the ground (light.Umbra).
type Umbra = light.Umbra

// Lamp is a lamp in the world (light.Lamp).
type Lamp = light.Lamp

// MaxLamps is how many lamps at most light a picture, of those reaching what its camera sees;
// MaxLampsAt how many of them light one place.
const (
	MaxLamps   = light.GridLamps
	MaxLampsAt = light.GridSlots
)

// Casting is how a thing casts its shadow on the ground (light.Casting).
type Casting = light.Casting

// The ways a thing casts its shadow (light.Patch…).
const (
	Patch      = light.Patch
	Silhouette = light.Silhouette
	Baked      = light.Baked
	NoShadow   = light.NoShadow
)

// ShadowReach is how many times its caster's height any shadow reaches at most (light.ShadowReach).
const ShadowReach = light.ShadowReach

// Lights are a scene's lights for a frame, which a Composer lights its frames by
// (Composer.Light; light.Lights).
type Lights = light.Lights

// Block is a solid whose shadow the ground bakes (light.Block).
type Block = light.Block

// Shape is the triangles a Block casts its shadow by in place of its box (light.Shape).
type Shape = light.Shape

// BlockSet is the blocks standing in one part of the world, versioned (light.BlockSet).
type BlockSet = light.BlockSet

// Lattice is the ground a shade is baked over (light.Lattice).
type Lattice = light.Lattice

// Shadowing is how a thing casts its shadow and which shade it takes (light.Shadowing).
type Shadowing = light.Shadowing

// Shelter is a roof over part of the world, the distant light getting in by its openings
// (light.Shelter).
type Shelter = light.Shelter

// Opening is where a shelter's wall lets the distant light in (light.Opening).
type Opening = light.Opening

// MaxOpenings is how many of a shelter's openings let the distant light in.
const MaxOpenings = light.MaxOpenings

// MaxShelters is how many shelters a frame lights under them at the most (light.MaxShelters).
const MaxShelters = light.MaxShelters

// LampsSeen are the lamps shining before a camera and those of them casting shadows
// (light.LampsSeen).
type LampsSeen = light.LampsSeen

// WhiteLight is a thing drawn as it is, taking every shade: a world without a light plugin.
var WhiteLight = Illumination{Light: Light{1, 1, 1}, Takes: TakesAll}

// Even is a white Shade of v at every corner; Even(1) draws a sprite as it is.
func Even(v float32) Shade { return Lit(Light{v, v, v}) }

// Lit is a Shade of l at every corner.
func Lit(l Light) Shade { return Shade{l, l, l, l} }

// Box is the World of the world box (x0, y0)-(x1, y1).
func Box(x0, y0, x1, y1 float32) World { return World{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} }

// ProjectCorners is the four corners of the world box (x0, y0)-(x1, y1) at height z through cam.
func ProjectCorners(cam camera.Camera, x0, y0, x1, y1, z float32) Corners {
	var out Corners
	for i, p := range [4][2]float32{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		out[i][0], out[i][1] = cam.Project(p[0], p[1], z)
	}
	return out
}
