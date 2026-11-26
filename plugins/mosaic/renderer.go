package mosaic

import (
	"embed"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/render"
)

//go:embed shaders
var shaders embed.FS

var groundShader = render.NewMeshShaderWith("mosaic ground",
	render.Files(shaders, "shaders/ground.wgsl"),
	[]render.Uniform{
		{Name: "MosaicViewProj", Size: 16},
		{Name: "MosaicEye", Size: 3},
		{Name: "MosaicBend", Size: 1},
		{Name: "MosaicHazeWay", Size: 3},
		{Name: "MosaicHazeUp", Size: 1},
		{Name: "MosaicParts", Size: 4},
	}).Instanced(6)

// renderer draws the sectors' triangles, each sector's kept on the GPU till laid anew
type renderer struct {
	p     *Plugin
	shown map[int]*laid
	next  map[int]*laid
	// a batch's sectors laid, till the batch is whole
	staged map[int]*laid
	seen   []int
	opts   render.DrawMeshOptions
	own    map[string]any
	proj   []float32
	eye    []float32
	bend   []float32
	// how far one sees through the air, and from above how high it hazes and along which way
	seeing []float32
	hazeUp []float32
	way    []float32
	// whether the air hazes the ground, as the ticks left it and as the frame drawn has it
	hazes, hazed bool
	// the ground told from afar, made and drawn, and the chunks of it drawn
	farMade, farShown *farTriangles
	spans             []render.InstanceRange
	// the parts' word to the shaders (ground.held) as the ticks left it and as the frame drawn
	// has it, whether it waits to be written into the image, and whether any part is seen with
	// the plane standing in none of it
	heldMade, heldShown []byte
	told, written       bool
	afarMade, afar      bool
	held                *render.Image
	parts               []float32
}

// farTriangles is the ground told from afar kept on the GPU, and its chunks
type farTriangles struct {
	kept   *render.Instances
	chunks []farPiece
}

// laid is a sector's triangles and what they cover: its cells reach past its rectangle
type laid struct {
	kept      *render.Instances
	box       geom.AABB
	low, high float32
}

func covering(triangles []float32) *laid {
	l := &laid{kept: render.NewInstances(triangles)}
	lo, hi := geom.NewVec(triangles[0], triangles[1]), geom.NewVec(triangles[0], triangles[1])
	l.low, l.high = triangles[2], triangles[2]
	for t := 0; t < len(triangles); t += triangleFloats {
		for v := t; v < t+12; v += 4 {
			x, y, z := triangles[v], triangles[v+1], triangles[v+2]
			lo, hi = geom.NewVec(min(lo.X, x), min(lo.Y, y)), geom.NewVec(max(hi.X, x), max(hi.Y, y))
			l.low, l.high = min(l.low, z), max(l.high, z)
		}
	}
	l.box = geom.NewAABB(lo, hi)
	return l
}

var (
	_ render.Direct    = (*renderer)(nil)
	_ plugin.Publisher = (*renderer)(nil)
)

// Publish follows the sectors' levels and lays the triangles of those that changed, shown
// together once all of a batch are laid.
func (r *renderer) Publish() {
	r.hazes = r.p.Res.Settings.Haze
	g := r.p.ground
	if !g.farLaid {
		g.farLaid = true
		f := g.makeFar()
		if r.farMade != nil {
			r.farMade.kept.Release()
		}
		r.farMade = &farTriangles{kept: render.NewInstances(f.triangles), chunks: f.chunks}
	}
	g.step(r.p.worldPlugin.Read(0), func(i int, triangles []float32) {
		l := &laid{}
		if len(triangles) > 0 {
			l = covering(triangles)
		}
		r.staged[i] = l
	}, func() {
		for i, l := range r.staged {
			if old := r.next[i]; old != nil && old.kept != nil {
				old.kept.Release()
			}
			r.next[i] = l
			delete(r.staged, i)
		}
	})
	if g.marked {
		g.marked = false
		r.heldMade, r.afarMade, r.told = g.held(), g.afar(), true
	}
}

// Swap has the triangles laid last drawn, hazed as the settings were.
func (r *renderer) Swap() {
	r.hazed = r.hazes
	if r.told {
		r.heldShown, r.afar, r.told, r.written = r.heldMade, r.afarMade, false, false
	}
	if r.farMade != nil {
		if r.farShown != nil {
			r.farShown.kept.Release()
		}
		r.farShown, r.farMade = r.farMade, nil
	}
	for i, l := range r.next {
		if old := r.shown[i]; old != nil && old.kept != nil {
			old.kept.Release()
		}
		r.shown[i] = l
		delete(r.next, i)
	}
}

// Compose asks for the ground's pass while any sector is laid or any is drawn from afar.
func (r *renderer) Compose(f *render.Frame, _ camera.Camera) {
	r.seen = r.seen[:0]
	for i, l := range r.shown {
		if l.kept != nil {
			r.seen = append(r.seen, i)
		}
	}
	g := r.p.ground
	if !r.written && r.heldShown != nil {
		if r.held == nil {
			r.held = render.NewImage(g.pcols, g.prows)
		}
		r.held.WritePixels(r.heldShown)
		r.written = true
	}
	if len(r.seen) > 0 || r.afar && r.farShown != nil {
		f.DrawOpaque()
	}
}

// Draw draws the sectors whose triangles cam shows into the target, under the frame's
// uniforms u.
func (r *renderer) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	afar := r.afar && r.farShown != nil
	if t.Screen == nil || t.Depth == nil || len(r.seen) == 0 && !afar {
		return
	}
	rays, ok := cam.(camera.Rays)
	if !ok {
		return
	}
	field, ok := rays.Rays()
	if !ok {
		return
	}
	w, h := cam.Viewport()
	tr, ok := camera.SceneTransform(field, w, h)
	if !ok {
		return
	}
	if r.own == nil {
		r.proj, r.eye, r.bend = make([]float32, 16), make([]float32, 3), make([]float32, 1)
		r.seeing, r.hazeUp, r.way = make([]float32, 1), make([]float32, 1), make([]float32, 3)
		r.parts = make([]float32, 4)
		r.own = map[string]any{
			"MosaicViewProj": r.proj,
			"MosaicEye":      r.eye,
			"MosaicBend":     r.bend,
			"Visibility":     r.seeing,
			"MosaicHazeUp":   r.hazeUp,
			"MosaicHazeWay":  r.way,
			"MosaicParts":    r.parts,
		}
		r.opts.Uniforms = map[string]any{}
	}
	u.Into(r.opts.Uniforms)
	copy(r.proj, tr.M[:])
	copy(r.eye, tr.Eye[:])
	r.bend[0] = tr.Bend
	var way [3]float32
	r.seeing[0], r.hazeUp[0] = 0, 0
	if r.p.sky != nil {
		r.seeing[0], r.hazeUp[0], way = r.p.sky.DrawnAir().Seen(cam, r.hazed)
	}
	copy(r.way, way[:])
	for name, v := range r.own {
		r.opts.Uniforms[name] = v
	}
	// the parts' word read only once the image holds it: till then the plane is drawn whole
	g := r.p.ground
	r.parts[0], r.parts[1], r.parts[2], r.parts[3] = 0, 0, 0, 0
	r.opts.Images[0] = nil
	if r.held != nil && r.written {
		r.parts[0], r.parts[1], r.parts[2] = float32(g.pcols), float32(g.prows), g.tile
		r.opts.Images[0] = r.held
	}
	hole, holed := camera.Inner(cam)
	r.opts.Depth, r.opts.WriteDepth, r.opts.Vertices = t.Depth, true, 3
	for _, i := range r.seen {
		l := r.shown[i]
		if !tr.Shows(l.box, 0, l.low-1, l.high+1, w, h, hole, holed) {
			continue
		}
		r.opts.Kept = l.kept
		t.Screen.DrawMesh(nil, groundShader, &r.opts)
	}
	if !afar || r.opts.Images[0] == nil {
		return
	}
	r.spans = r.spans[:0]
	for _, c := range r.farShown.chunks {
		if tr.Shows(c.box, 0, c.low-1, c.high+1, w, h, hole, holed) {
			r.spans = render.JoinSpan(r.spans, render.InstanceRange{First: c.first, Count: c.count})
		}
	}
	if len(r.spans) == 0 {
		return
	}
	r.parts[3] = 1
	r.opts.Kept, r.opts.Spans = r.farShown.kept, r.spans
	t.Screen.DrawMesh(nil, groundShader, &r.opts)
	r.opts.Spans = nil
}
