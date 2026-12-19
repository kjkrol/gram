package compose

import (
	"image"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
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
	near   []light.Lamp   // the lamps casting shadows before the camera
	lamps  []*lightsImage // the lamps and shelters laid of late, the last used first
	grid   *light.Grid    // the frame's
	burn   []light.Lamp   // the camera's lamps as they burn in the frame's light
	right  [2]float32     // the camera's way across, whose side a silhouette is seen from

	up light.Illumination // the distant light's on a surface facing up

	casters  []caster
	casts    []float32
	rings    []float32 // the casters' outlines, a corner's x and y off its middle
	outlines []float32 // the casts in an outline's shape, outlineFloats each
	atlas    AtlasSource
	baker    Baker
	caster   Caster
}

// a thing casting a live shadow, as a source said (Frame.Cast), over the outline of corners
// corners from ring in the lighting's rings where it has one (Frame.CastOver)
type caster struct {
	box           geom.AABB
	alt, height   float32
	cast          light.Casting
	atlas         AtlasSource
	sprite        SpriteID
	ring, corners int32
}

// begin readies the light for the frame f through cam, its ground's shade planned unless p is the
// part over the ground
func (l *lighting) begin(f *Frame, cam camera.Camera, p part) {
	l.casters, l.casts, l.now = l.casters[:0], l.casts[:0], nil
	l.rings, l.outlines = l.rings[:0], l.outlines[:0]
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
	l.burning(cam)
	l.look(cam)
	l.lamp(f, cam)
	if p != overPart {
		l.plan(f)
	}
}

// look takes the camera's way across
func (l *lighting) look(cam camera.Camera) {
	l.right = [2]float32{1, 0}
	if r, ok := cam.(camera.Rays); ok {
		if field, ok := r.Rays(); ok {
			right := field.DX
			if field.DDX != ([3]float32{}) || field.DDY != ([3]float32{}) {
				right = field.DDX
			}
			l.right = [2]float32{right[0], right[1]}
		}
	}
}

// burning takes the lamps picked for cam as they burn in the frame's light, every lamp where
// none were, and of them those casting shadows: one AtDusk as dim as the sky's light leaves it,
// none of it by day
func (l *lighting) burning(cam camera.Camera) {
	l.burn, l.near = l.burn[:0], l.near[:0]
	sun := l.now.Sun
	sky := sun.AmbientColor
	if sky == (light.Light{}) {
		sky = light.Light{1, 1, 1}
	}
	dusk := light.Shelter{}.Burns(light.Light{sun.Ambient * sky[0], sun.Ambient * sky[1],
		sun.Ambient * sky[2]})
	var seen *light.LampsSeen
	cam = camera.OriginOf(cam)
	for i := range l.now.Seen {
		if l.now.Seen[i].Camera == cam {
			seen = &l.now.Seen[i]
		}
	}
	burn := func(lamp light.Lamp) (light.Lamp, bool) {
		if lamp.AtDusk {
			if dusk <= 0 {
				return lamp, false
			}
			lamp.Color = light.Light{lamp.Color[0] * dusk, lamp.Color[1] * dusk,
				lamp.Color[2] * dusk}
		}
		return lamp, true
	}
	if seen == nil {
		for _, lamp := range l.now.Lamps {
			if lamp, ok := burn(lamp); ok {
				l.burn = append(l.burn, lamp)
			}
		}
		return
	}
	casts := seen.Cast
	for _, i := range seen.Shine {
		for len(casts) > 0 && casts[0] < i {
			casts = casts[1:]
		}
		lamp, ok := burn(l.now.Lamps[i])
		if !ok {
			continue
		}
		l.burn = append(l.burn, lamp)
		if len(casts) > 0 && casts[0] == i && lamp.Reach > 0 {
			l.near = append(l.near, lamp)
		}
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
	n := min(len(l.now.Shelters), light.MaxShelters)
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
		g.img = gfx.NewImage(light.ShelterWide(n), light.ShelterHigh(n))
		g.shelters, g.sheltersAt, g.lampsDue = n, 0, true
	}
	if g.grid.Lay(l.burn, box) || g.pix == nil {
		g.pix = g.grid.Pixels(g.pix[:0])
		g.lampsDue = true
	}
	if n > 0 && g.sheltersAt != l.now.SheltersVersion+1 {
		g.sheltersAt = l.now.SheltersVersion + 1
		g.rows = light.ShelterRows(g.rows[:0], l.now.Shelters[:n])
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
	// a column of rows at a time, each beside the one before
	for c := 0; g.rowsDue && c < light.ShelterColumns(g.shelters); c++ {
		from, to := c*light.ShelterColumn, min((c+1)*light.ShelterColumn, g.shelters)
		row := 4 * light.ShelterTexels
		dst.SubImage(image.Rect(c*light.ShelterTexels, light.GridHigh,
			(c+1)*light.ShelterTexels, light.GridHigh+to-from)).
			WritePixels(g.rows[from*row : to*row])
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
	if len(l.casts) > 0 || len(l.outlines) > 0 {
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
			l.caster.DrawOutlines(t, cam, l.outlines, lat.Low, lat.Low+lat.Span)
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

// cast gathers the live shadow of c: the distant light's, and on level ground the casting
// lamps' too
func (l *lighting) cast(c *caster) {
	if c.cast == light.Baked || c.cast == light.NoShadow {
		return
	}
	shape := c.cast == light.Silhouette
	sun, groundAt := l.now.Sun, l.now.GroundAt
	if c.corners > 0 {
		if w, ok := sun.SweepOf(c.box, c.alt, c.height, groundAt); ok {
			l.outline(w, c)
		}
	} else if u, ok := sun.ShadowOf(c.box, c.alt, c.height, groundAt); ok {
		if shape {
			u, _ = sun.SilhouetteOf(c.box, c.alt, c.height, groundAt)
		}
		l.gather(u, c, shape)
	}
	if groundAt != nil {
		return
	}
	cx, cy := (c.box.TopLeft.X+c.box.BottomRight.X)/2, (c.box.TopLeft.Y+c.box.BottomRight.Y)/2
	for _, lamp := range l.near {
		if dx, dy := cx-lamp.X, cy-lamp.Y; dx*dx+dy*dy >= lamp.Reach*lamp.Reach {
			continue
		}
		if c.corners > 0 {
			if w, ok := lamp.SweepOf(c.box, c.alt, c.height); ok {
				l.outline(w, c)
			}
		} else if u, ok := lamp.ShadowOf(c.box, c.alt, c.height, shape); ok {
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

// outline adds the cast of c in its outline's shape, drawn out as w says: its middle and the way
// away from the light, where it begins, how long it is, how far in it fades and how dark it is,
// then its corners, the last told again past those it has
func (l *lighting) outline(w light.Sweep, c *caster) {
	cx, cy := (c.box.TopLeft.X+c.box.BottomRight.X)/2, (c.box.TopLeft.Y+c.box.BottomRight.Y)/2
	ring := l.rings[c.ring : c.ring+2*c.corners]
	var reach float32
	for k := 0; k < len(ring); k += 2 {
		reach = max(reach, f32.Hypot(ring[k], ring[k+1]))
	}
	l.outlines = append(l.outlines, cx, cy, w.UX, w.UY, w.Start, w.Length,
		reach*outlineFade, w.Veil)
	for k := range OutlineCorners {
		at := 2 * min(int32(k), c.corners-1)
		l.outlines = append(l.outlines, ring[at], ring[at+1])
	}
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
