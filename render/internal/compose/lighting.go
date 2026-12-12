package compose

import (
	"image"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/render/internal/gfx"
	"github.com/kjkrol/gram/render/internal/light"
)

// how far over the ground the live shadows lie among what lies on it: under the board's grid
const castLift = 0.05

// lighting is the composer's light over a frame through a camera: the scene's lights in the
// frame's uniforms, the lamps reaching what the camera sees in its Lamps image, the light on what
// the sources draw
// (Frame.Lit), the shadows of what they say casts (Frame.Cast) laid once they have all composed,
// and the ground's shade baked before the ground is drawn. It draws as a Direct of the composer.
type lighting struct {
	lights func() *light.Lights
	index  int32 // the composer's Direct it draws as
	now    *light.Lights
	beam   light.Beam
	near   []light.Lamp   // the lamps casting shadows: the nearest the camera
	lamps  []*lightsImage // the lamps and shelters laid of late, the last used first
	grid   *light.Grid    // the frame's
	burn   []light.Lamp   // the lamps as they burn in the frame's light: those AtDusk by the sky
	at     [2]float32     // the camera's viewpoint
	eye    [3]float32
	eyed   bool
	right  [2]float32 // the camera's way across, whose side a silhouette is seen from

	up light.Illumination // the distant light's on a surface facing up

	casters []caster
	casts   []float32
	atlas   AtlasSource
	baker   Baker
	caster  Caster
}

// a thing casting a live shadow, as a source said (Frame.Cast)
type caster struct {
	box         geom.AABB
	alt, height float32
	cast        light.Casting
	atlas       AtlasSource
	sprite      SpriteID
}

// begin readies the light for the frame f through cam, its ground's shade planned unless p is the
// part over the ground
func (l *lighting) begin(f *Frame, cam camera.Camera, p part) {
	l.casters, l.casts, l.now = l.casters[:0], l.casts[:0], nil
	if l.lights != nil {
		l.now = l.lights()
	}
	if l.now == nil {
		return
	}
	f.lighting = l
	l.now.Sun.Frame(f)
	l.beam = l.now.Sun.Beam()
	l.up = light.Illumination{Light: l.beam.Shaded(0, 0, 1, 1)}
	if sum := l.up.Light[0] + l.up.Light[1] + l.up.Light[2]; sum > 0 {
		sky := l.beam.Shaded(0, 0, 1, 0)
		l.up.Direct = 1 - (sky[0]+sky[1]+sky[2])/sum
	}
	l.burning()
	l.look(cam)
	l.lamp(f, cam)
	if p != overPart {
		l.plan(f)
	}
}

// look takes the camera's eye, its way across and the lamps nearest it, wgsl.Lamps at most
func (l *lighting) look(cam camera.Camera) {
	l.eyed, l.right = false, [2]float32{1, 0}
	if e, ok := cam.(camera.Eyed); ok {
		var x, y, z float32
		if x, y, z, l.eyed = e.Eye(); l.eyed {
			l.eye = [3]float32{x, y, z}
		}
	}
	if r, ok := cam.(camera.Rays); ok {
		if field, ok := r.Rays(); ok {
			right := field.DX
			if field.DDX != ([3]float32{}) || field.DDY != ([3]float32{}) {
				right = field.DDX
			}
			l.right = [2]float32{right[0], right[1]}
		}
	}
	x, y, ok := camera.Viewpoint(cam)
	if !ok {
		b := cam.Bounds()
		x, y = (b.TopLeft.X+b.BottomRight.X)/2, (b.TopLeft.Y+b.BottomRight.Y)/2
	}
	l.at = [2]float32{x, y}
	l.nearest()
}

// burning takes the lamps as they burn in the frame's light: one AtDusk as dim as the sky's
// light leaves it, none of it by day
func (l *lighting) burning() {
	l.burn = l.burn[:0]
	sun := l.now.Sun
	sky := sun.AmbientColor
	if sky == (light.Light{}) {
		sky = light.Light{1, 1, 1}
	}
	dusk := light.Shelter{}.Burns(light.Light{sun.Ambient * sky[0], sun.Ambient * sky[1],
		sun.Ambient * sky[2]})
	for _, lamp := range l.now.Lamps {
		if lamp.AtDusk {
			if dusk <= 0 {
				continue
			}
			lamp.Color = light.Light{lamp.Color[0] * dusk, lamp.Color[1] * dusk,
				lamp.Color[2] * dusk}
		}
		l.burn = append(l.burn, lamp)
	}
}

// nearest keeps in near the lamps nearest the camera that cast shadows, as many as the lights
// say
func (l *lighting) nearest() {
	l.near = l.near[:0]
	n := min(l.now.LampShadows, len(l.burn))
	if n <= 0 {
		return
	}
	far := func(lamp light.Lamp) float32 {
		dx, dy := lamp.X-l.at[0], lamp.Y-l.at[1]
		return dx*dx + dy*dy
	}
	for _, lamp := range l.burn {
		if lamp.Reach <= 0 {
			continue
		}
		k := len(l.near)
		if k < n {
			l.near = append(l.near, lamp)
		} else if far(lamp) < far(l.near[k-1]) {
			k--
		} else {
			continue
		}
		for ; k > 0 && far(lamp) < far(l.near[k-1]); k-- {
			l.near[k] = l.near[k-1]
		}
		l.near[k] = lamp
	}
}

// the lamps over a camera's window and the shelters' rows under them, with their image (the
// frame's Lights)
type lightsImage struct {
	grid light.Grid
	img  *gfx.Image
	// the lamps' pixels and the shelters', and which of them wait to be written
	pix, rows         []byte
	lampsDue, rowsDue bool
	shelters          int
	sheltersAt        uint64 // the shelters' version it holds, and one more
}

// how many are kept: a window each of the cameras a composer draws through in a frame
const lightsImages = 4

// lamp hands f the lamps reaching what cam sees, their grid over its window, and the shelters'
// rows: laid anew where the window or a lamp moved, and where the shelters changed
func (l *lighting) lamp(f *Frame, cam camera.Camera) {
	l.grid = nil
	n := len(l.now.Shelters)
	if len(l.burn) == 0 && n == 0 {
		return
	}
	b := cam.Bounds()
	box := [4]float32{b.TopLeft.X, b.TopLeft.Y, b.BottomRight.X, b.BottomRight.Y}
	x0, y0, cell := light.GridOver(box)
	at := slices.IndexFunc(l.lamps, func(g *lightsImage) bool {
		return g.grid.X0 == x0 && g.grid.Y0 == y0 && g.grid.Cell == cell
	})
	var g *lightsImage
	switch {
	case at >= 0:
		g = l.lamps[at]
		copy(l.lamps[1:at+1], l.lamps[:at])
	case len(l.lamps) < lightsImages:
		g = &lightsImage{}
		l.lamps = append(l.lamps, nil)
		copy(l.lamps[1:], l.lamps)
	default:
		g = l.lamps[len(l.lamps)-1]
		copy(l.lamps[1:], l.lamps)
	}
	l.lamps[0] = g
	if g.img == nil || g.shelters != n {
		if g.img != nil {
			g.img.Deallocate()
		}
		g.img = gfx.NewImage(light.GridWide, light.GridHigh+n)
		g.shelters, g.sheltersAt, g.lampsDue = n, 0, true
	}
	if g.grid.Lay(l.burn, box) || g.pix == nil {
		g.pix = g.grid.Pixels(g.pix[:0])
		g.lampsDue = true
	}
	if n > 0 && g.sheltersAt != l.now.SheltersVersion+1 {
		g.sheltersAt = l.now.SheltersVersion + 1
		g.rows = light.ShelterRows(g.rows[:0], l.now.Shelters)
		g.rowsDue = true
	}
	if g.lampsDue || g.rowsDue {
		g.img.Defer(g.write)
	}
	l.grid = &g.grid
	f.Image("Lights", g.img)
	f.Uniform("LampGrid", x0, y0, cell, float32(len(g.grid.Lamps)))
	f.Uniform("LampLow", g.grid.Low)
}

// write writes into dst what of g waits
func (g *lightsImage) write(dst *gfx.Image) {
	if g.lampsDue {
		dst.SubImage(image.Rect(0, 0, light.GridWide, light.GridHigh)).WritePixels(g.pix)
	}
	if g.rowsDue {
		dst.SubImage(image.Rect(0, light.GridHigh, light.ShelterTexels,
			light.GridHigh+g.shelters)).WritePixels(g.rows)
	}
	g.lampsDue, g.rowsDue = false, false
}

// plan has the ground's shade baked as the lights say, drawn first of the opaque pass
func (l *lighting) plan(f *Frame) {
	l.baker.Coarse(l.now.Coarse)
	if lat := l.now.Ground; lat.Cols <= 0 || l.now.Sun.Strength <= 0 {
		l.baker.Drop()
		return
	}
	if shade, shown := l.baker.Plan(l.now.Ground, l.now.Sun.Dir, l.now.Casts); shown {
		f.GroundShade(shade)
	}
	if l.baker.Pending() {
		f.source = l.index
		f.DrawOpaque()
		f.source = 0
	}
}

// end lays the shadows of what the sources said casts, once they have all composed
func (l *lighting) end(f *Frame) {
	if l.now == nil {
		return
	}
	for i := range l.casters {
		l.cast(&l.casters[i])
	}
	if len(l.casts) > 0 {
		f.ReadGround()
		f.source = l.index
		f.DrawAt(f.OnGround(castLift))
		f.source = 0
	}
}

// Compose is nothing: the composer readies the light itself (begin, end).
func (*lighting) Compose(*Frame, camera.Camera) {}

// Draw bakes the shade planned in the opaque pass, and lays the casts after the ground is drawn.
func (l *lighting) Draw(t Target, cam camera.Camera, u Uniforms) {
	switch t.Pass {
	case Opaque:
		l.baker.Bake(u)
	case SeeThrough:
		if l.now != nil {
			lat := l.now.Ground
			l.caster.Draw(t, cam, l.atlas, l.casts, lat.Low, lat.Low+lat.Span)
		}
	}
}

// on is the light on what stands at (x, y, z) taking takes: the distant light's on a surface
// facing up and the lamps nearest the camera's, the share of it the distant light's; none taken,
// drawn as it is
func (l *lighting) on(x, y, z float32, takes light.Taking) light.Illumination {
	if takes == 0 {
		return light.Illumination{Light: light.Light{1, 1, 1}}
	}
	lit := l.up
	lit.Takes = takes
	if takes&light.TakesLamps == 0 || l.grid == nil {
		return lit
	}
	lit.Lamps = l.grid.Light(x, y, z, 0, true)
	if sum := lit.Light[0] + lit.Light[1] + lit.Light[2]; sum > 0 {
		lit.Direct *= sum / (sum + lit.Lamps[0] + lit.Lamps[1] + lit.Lamps[2])
	}
	for k := range lit.Light {
		lit.Light[k] += lit.Lamps[k]
	}
	return lit
}

// under is the light on what stands at (x, y, z) under the shelter s (Shadowing.Shelter): of the
// lamps burning under it alone, the shaders adding what of the sky's light gets in
func (l *lighting) under(x, y, z float32, s uint16) light.Illumination {
	lit := light.Illumination{Takes: light.TakesLamps, Shelter: s}
	if l.grid != nil {
		lit.Lamps = l.grid.Light(x, y, z, s, false)
		lit.Light = lit.Lamps
	}
	return lit
}

// cast gathers the live shadow of c through the policy: the distant light's, and on level ground
// the casting lamps' too
func (l *lighting) cast(c *caster) {
	casting := c.cast
	if l.now.Policy != nil {
		casting = l.now.Policy(c.cast, l.distance(c))
	}
	if casting == light.Baked || casting == light.NoShadow {
		return
	}
	shape := casting == light.Silhouette
	sun, groundAt := l.now.Sun, l.now.GroundAt
	if u, ok := sun.ShadowOf(c.box, c.alt, c.height, groundAt); ok {
		if shape {
			u, _ = sun.SilhouetteOf(c.box, c.alt, c.height, groundAt)
		}
		l.gather(u, c, shape)
	}
	if groundAt != nil {
		return
	}
	for _, lamp := range l.near {
		if u, ok := lamp.ShadowOf(c.box, c.alt, c.height, shape); ok {
			l.gather(u, c, shape)
		}
	}
}

// gather adds the cast u, in the shape of c's sprite where shape says, seen from the side the
// sprite faces: its left on the left of the eye's way across
func (l *lighting) gather(u light.Umbra, c *caster, shape bool) {
	var u0, v0, u1, v1 float32
	if shape && c.atlas != nil {
		u0, v0, u1, v1 = c.atlas.UV(c.sprite)
		if -u.UY*l.right[0]+u.UX*l.right[1] < 0 {
			u0, u1 = u1, u0
		}
	}
	if c.atlas != nil {
		l.atlas = c.atlas
	}
	l.casts = append(l.casts, u.X, u.Y, u.UX, u.UY, u.Along, u.Wide, u.Fade, u.Veil,
		u0, v0, u1, v1)
}

// how far from the eye c's box's middle stands, 0 through a camera without one
func (l *lighting) distance(c *caster) float32 {
	if !l.eyed {
		return 0
	}
	dx := (c.box.TopLeft.X+c.box.BottomRight.X)/2 - l.eye[0]
	dy := (c.box.TopLeft.Y+c.box.BottomRight.Y)/2 - l.eye[1]
	dz := c.alt - l.eye[2]
	return float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
}

// taken is the shade t takes: all for a zero one, none for Shines
func taken(t light.Taking) light.Taking {
	switch {
	case t == 0:
		return light.TakesAll
	case t&light.Shines != 0:
		return 0
	}
	return t
}
