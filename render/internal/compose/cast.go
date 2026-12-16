package compose

// The live shadows of what stands, laid on whatever ground the frame drew: patches and
// silhouettes, read off the ground's depth, so the ground may rise and fall under them or lie
// flat.

import (
	"math"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/render/internal/gfx"
)

var castShading = gfx.NewMeshShaderWith("casts", shaderFiles("cast.wgsl"),
	[]gfx.Uniform{
		{Name: "Unproject", Size: 16},
		{Name: "ViewSize", Size: 2},
		{Name: "ViewAt", Size: 2},
	}).Instanced(4)

// a cast's floats as Caster.Draw takes them: a light.Umbra and the corners of the sprite whose
// shape it has, all 0 for a patch's own
const castFloats = 12

var outlineShading = gfx.NewMeshShaderWith("outlines' casts", shaderFiles("cast_outline.wgsl"),
	[]gfx.Uniform{
		{Name: "Unproject", Size: 16},
		{Name: "ViewSize", Size: 2},
		{Name: "ViewAt", Size: 2},
	}).Instanced(7)

// OutlineCorners is how many corners the outline a thing casts its patch over has at the most
// (Frame.CastOver).
const OutlineCorners = 8

// a cast in an outline's shape as Caster.DrawOutlines takes it: its middle and its light.Sweep,
// how far in it fades, then its corners
const outlineFloats = 8 + 2*OutlineCorners

// the share of an outline's reach off its middle its cast fades in over from its edge
const outlineFade = 0.25

// world units over the ground's highest a shadow may lie, on what stands there
const castHeadroom = 64

// Caster draws casts over the ground's depth.
type Caster struct {
	opts      gfx.DrawMeshOptions
	own       map[string]any
	instances []float32
	outlined  []float32
}

// DrawOutlines lays the casts in outlines' shapes, outlineFloats each, as Draw lays the others.
func (c *Caster) DrawOutlines(t Target, cam camera.Camera, casts []float32, low, high float32) {
	if t.Screen == nil || t.Ground == nil || len(casts) == 0 {
		return
	}
	tr, unproject, w, h, ok := unprojecting(cam)
	if !ok {
		return
	}
	c.outlined = c.outlined[:0]
	for k := 0; k+outlineFloats <= len(casts); k += outlineFloats {
		in := casts[k : k+outlineFloats]
		var reach float32
		for p := 8; p < outlineFloats; p += 2 {
			reach = max(reach, float32(math.Hypot(float64(in[p]), float64(in[p+1]))))
		}
		mid := in[4] + in[5]/2
		rect, ok := castCovers(tr, in[0]+in[2]*mid, in[1]+in[3]*mid, in[2], in[3],
			in[5]/2+reach, reach, low, high+castHeadroom, w, h)
		if !ok {
			continue
		}
		c.outlined = append(c.outlined, in[:8]...)
		c.outlined = append(c.outlined, rect[0], rect[1], rect[2], rect[3])
		c.outlined = append(c.outlined, in[8:]...)
	}
	if len(c.outlined) == 0 {
		return
	}
	c.ready(t, unproject, w, h)
	c.opts.Instances = c.outlined
	c.opts.Images = [4]*Image{}
	t.Screen.DrawMesh(nil, outlineShading, &c.opts)
}

// unprojecting is cam's transform, what takes a pixel of its viewport back to the world and the
// viewport's size; false of a camera that tells no rays
func unprojecting(cam camera.Camera) (tr camera.Transform, back [16]float32, w, h float32,
	ok bool) {
	rays, ok := cam.(camera.Rays)
	if !ok {
		return tr, back, 0, 0, false
	}
	f, ok := rays.Rays()
	if !ok {
		return tr, back, 0, 0, false
	}
	w, h = cam.Viewport()
	if tr, ok = camera.SceneTransform(f, w, h); !ok {
		return tr, back, 0, 0, false
	}
	back, ok = tr.Unproject()
	return tr, back, w, h, ok
}

// ready sets the draw of the instances gathered up: the uniforms, the six vertices an instance
// and the depths
func (c *Caster) ready(t Target, unproject [16]float32, w, h float32) {
	if c.own == nil {
		c.own, c.opts.Uniforms = map[string]any{}, map[string]any{}
	}
	at := t.Screen.Bounds().Min
	c.set("Unproject", unproject[:]...)
	c.set("ViewSize", w, h)
	c.set("ViewAt", float32(at.X), float32(at.Y))
	c.opts.Vertices, c.opts.Instances = 6, c.instances
	c.opts.Depth, c.opts.ReadDepth = t.Depth, t.Ground
}

// Draw lays casts, castFloats each, the sprites' shapes from atlas, on the ground drawn through cam
// between low and high, read from the target's Ground depth: nothing without one.
func (c *Caster) Draw(
	t Target, cam camera.Camera, atlas AtlasSource, casts []float32,
	low, high float32,
) {
	if t.Screen == nil || t.Ground == nil || len(casts) == 0 {
		return
	}
	tr, unproject, w, h, ok := unprojecting(cam)
	if !ok {
		return
	}
	c.instances = c.instances[:0]
	for k := 0; k+castFloats <= len(casts); k += castFloats {
		in := casts[k : k+castFloats]
		rect, ok := castCovers(
			tr,
			in[0],
			in[1],
			in[2],
			in[3],
			in[4],
			in[5],
			low,
			high+castHeadroom,
			w,
			h,
		)
		if !ok {
			continue
		}
		c.instances = append(c.instances, in...)
		c.instances = append(c.instances, rect[0], rect[1], rect[2], rect[3])
	}
	if len(c.instances) == 0 {
		return
	}
	c.ready(t, unproject, w, h)
	c.opts.Images = [4]*Image{}
	if atlas != nil {
		c.opts.Images[0] = atlas.Atlas()
	}
	t.Screen.DrawMesh(nil, castShading, &c.opts)
}

// the screen rectangle the cast's corners cover standing anywhere from low up to high: the whole
// viewport where a corner lies behind the eye; false off the viewport
func castCovers(tr camera.Transform, x, y, ux, uy, along, wide, low, high, w, h float32) (
	[4]float32, bool,
) {
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
	corners := [4][2]float32{{-along, -wide}, {along, -wide}, {-along, wide}, {along, wide}}
	for _, c := range corners {
		px, py := x+ux*c[0]-uy*c[1], y+uy*c[0]+ux*c[1]
		for _, z := range [2]float32{low, high} {
			sx, sy, _, ok := tr.Apply(px, py, z, w, h)
			if !ok {
				return [4]float32{0, 0, w, h}, true
			}
			x0, y0, x1, y1 = min(x0, sx), min(y0, sy), max(x1, sx), max(y1, sy)
		}
	}
	r := [4]float32{max(x0-2, 0), max(y0-2, 0), min(x1+2, w), min(y1+2, h)}
	return r, r[0] < r[2] && r[1] < r[3]
}

// kept between frames and boxed once
func (c *Caster) set(name string, v ...float32) {
	u, ok := c.own[name]
	if s, _ := u.([]float32); !ok || len(s) != len(v) {
		u = make([]float32, len(v))
		c.own[name] = u
	}
	copy(u.([]float32), v)
	c.opts.Uniforms[name] = u
}
