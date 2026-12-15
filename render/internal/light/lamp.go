package light

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// Lamp is a lamp in the world: where it stands and how far it reaches, in Color at full strength.
// It shines all round, or within a cone round Way (of length 1), Spread the cosine of half the
// cone's angle; Shelter is the shelter it burns under (Shadowing.Shelter), zero in the open. One
// AtDusk burns as the sky's light goes, as a lit window does (Shelter.Burns).
type Lamp struct {
	X, Y, Z, Reach float32
	Color          Light
	Way            [3]float32
	Spread         float32
	Shelter        uint16
	AtDusk         bool
}

// coneSoft is how far past a cone's edge, in the cosine of the angle, its light fades out
// (light.wgsl's lampCone).
const coneSoft = 0.15

// Light is the lamp's light at (x, y, z), fading by the square of the share of its reach left
// and past its cone's edge; false out of its reach.
func (l Lamp) Light(x, y, z float32) (Light, bool) {
	dx, dy, dz := x-l.X, y-l.Y, z-l.Z
	d2 := dx*dx + dy*dy + dz*dz
	if l.Reach <= 0 || d2 >= l.Reach*l.Reach {
		return Light{}, false
	}
	d := f32.Sqrt(d2)
	left := 1 - d/l.Reach
	k := left * left
	if l.Way != ([3]float32{}) && d > 0 {
		on := (dx*l.Way[0] + dy*l.Way[1] + dz*l.Way[2]) / d
		t := min(max((on-l.Spread+coneSoft)/coneSoft, 0), 1)
		k *= t * t * (3 - 2*t)
	}
	return Light{l.Color[0] * k, l.Color[1] * k, l.Color[2] * k}, true
}

// SweepOf is how the shadow the lamp casts of what stands in box from alt up height is drawn out
// on level ground: away from the lamp, the longer the nearer the lamp and the higher it stands
// against it. It is false where the lamp's light does not reach it.
func (l Lamp) SweepOf(box geom.AABB, alt, height float32) (Sweep, bool) {
	cx, cy := (box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2
	low, top := alt, alt+height
	c, ok := l.Light(cx, cy, low)
	veil := float32(uint8(shadowVeil*min(max(c[0], c[1], c[2])/shadowFull, 1))) / 255
	if !ok || veil <= 0 || low >= l.Z {
		return Sweep{}, false
	}
	dx, dy := cx-l.X, cy-l.Y
	d := f32.Hypot(dx, dy)
	w := Sweep{UX: 1, Veil: veil}
	if d > 0 {
		w.UX, w.UY = dx/d, dy/d
	}
	// a point h high at d from the lamp's foot shadows the ground at d·L/(L−h) from it
	w.Start = d * low / (l.Z - low)
	w.Length = height * ShadowReach
	if top < l.Z {
		w.Length = min(d*top/(l.Z-top)-w.Start, w.Length)
	}
	return w, true
}

// ShadowOf is the shadow the lamp casts of what stands in box from alt up height on level ground,
// drawn out as SweepOf says: a patch, or its own shape where shape says. It is false where the
// lamp's light does not reach it.
func (l Lamp) ShadowOf(box geom.AABB, alt, height float32, shape bool) (Umbra, bool) {
	w, ok := l.SweepOf(box, alt, height)
	if !ok {
		return Umbra{}, false
	}
	cx, cy := (box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2
	ux, uy, start, length, veil := w.UX, w.UY, w.Start, w.Length, w.Veil
	half := max(box.BottomRight.X-box.TopLeft.X, box.BottomRight.Y-box.TopLeft.Y) / 2
	u := Umbra{UX: ux, UY: uy, Along: length/2 + half, Wide: half, Fade: half / 2, Veil: veil}
	if shape {
		length = max(length, 1e-3)
		u.Along, u.Wide, u.Fade = length/2, (box.BottomRight.X-box.TopLeft.X)/2, 0
	}
	mid := start + length/2
	u.X, u.Y = cx+ux*mid, cy+uy*mid
	return u, true
}
