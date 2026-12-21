// Package terrain draws a relief on the GPU as a mesh, every lattice corner a vertex at its
// height, in place of the board's tiles: a [Renderer] ([New]) is a render.Direct source in the
// opaque pass over a [Ground] (the relief), looking as its [Surface] says ([Painted]: the board
// painted flat, its water, the shores, the grid) under a [Sky], lit by the sun and the lamps the
// frame holds and shaded as the light baked it (render.GroundShade). What stands on the ground
// is tested against the depth it leaves, and the frame reads the ground's heights from it
// (render.GroundHeights).
package terrain

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	ipainter "github.com/kjkrol/gram/plugins/topography/internal/painter"
	"github.com/kjkrol/gram/plugins/topography/internal/water"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
)

//go:embed shaders/*.wgsl
var shaders embed.FS

// The forms the ground's grain is drawn in (GrainForms): the middle tier of the kinds' details
// alone, their close tier over it, and the close tier in relief.
const (
	MiddleGrain uint8 = 1
	CloseGrain  uint8 = 2
	ReliefGrain uint8 = 3
)

// GrainForms is the form the ground's grain is drawn in at each level: the close tier over the
// middle one at the close scale, in relief at its finest level, the middle one at the standard
// scale, none past it.
var GrainForms = lod.Shown(lod.UpTo(lod.L0, ReliefGrain), lod.UpTo(lod.L1, CloseGrain),
	lod.UpTo(lod.L3, MiddleGrain))

// the ground's shader for each level it draws and each form of the grain it draws there, at
// most the finest GrainForms has at a level drawn so, mesh.wgsl's LEVEL and GRAIN; the close
// levels drawn as Standard
var byLevel [lod.Omitted][ReliefGrain + 1]*render.Shader

func init() {
	for l := lod.Standard; l < lod.Omitted; l++ {
		finest := GrainForms[l]
		if l == lod.Standard {
			for c := range lod.Standard {
				finest = max(finest, GrainForms[c])
			}
		}
		for g := range finest + 1 {
			byLevel[l][g] = leveled(l, g)
		}
	}
	for l := range lod.Standard {
		byLevel[l] = byLevel[lod.Standard]
	}
}

// shaderFor is the ground's shader for level with the grain in form, or in the finest form
// coarser than it drawn there
func shaderFor(level lod.Level, form uint8) *render.Shader {
	for g := min(form, ReliefGrain); ; g-- {
		if s := byLevel[level][g]; s != nil || g == 0 {
			return s
		}
	}
}

// the sea's shader for each level it draws at, sea.wgsl's LEVEL, the close levels drawn as
// Standard, none past Strategic
var seaByLevel [lod.Omitted]*render.Shader

func init() {
	for l := lod.Standard; l <= lod.Strategic; l++ {
		seaByLevel[l] = sea(l)
	}
	for l := range lod.Standard {
		seaByLevel[l] = seaByLevel[lod.Standard]
	}
}

var uniforms = []render.Uniform{
	{Name: "ViewProj", Size: 16}, {Name: "Eye", Size: 3}, {Name: "Bend", Size: 1},
	{Name: "Cell", Size: 1}, {Name: "Corners", Size: 2}, {Name: "Low", Size: 1},
	{Name: "Span", Size: 1}, {Name: "ShoreReach", Size: 1}, {Name: "Px", Size: 1},
	{Name: "AlbedoSize", Size: 2}, {Name: "WaterPx", Size: 1}, {Name: "FlowSpan", Size: 1},
	{Name: "Shadows", Size: 1}, {Name: "GridFrom", Size: 1},
	// in the alignment the vec4 GridLine leaves free
	{Name: "AlbedoPx", Size: 1},
	{Name: "GridLine", Size: 4}, {Name: "GridWidth", Size: 1},
	{Name: "Skirt", Size: 2}, {Name: "Perspective", Size: 1},
	{Name: "HazeUp", Size: 1}, {Name: "HazeWay", Size: 3},
	{Name: "Sight", Size: 4}, {Name: "DetailSide", Size: 1},
	{Name: "Bands", Size: 1}, {Name: "ShadowTint", Size: 3}, {Name: "Warmth", Size: 1},
	{Name: "Mouths", Size: 1}, {Name: "PxShown", Size: 1},
}

func leveled(level lod.Level, grain uint8) *render.Shader {
	src := render.Files(shaders, "shaders/lattice.wgsl", "shaders/light.wgsl",
		"shaders/surface.wgsl", "shaders/detail.wgsl", "shaders/sway.wgsl", "shaders/grid.wgsl",
		"shaders/ground.wgsl", "shaders/mesh.wgsl")
	head := fmt.Sprintf("const LEVEL: u32 = %du;\nconst GRAIN: u32 = %du;\n", level, grain)
	src = append(append([]byte(head), src...), ipainter.Grounds()...)
	src = append(src, ipainter.Sheet()...)
	return render.NewMeshShaderWith(fmt.Sprintf("terrain-level%d-grain%d", level, grain), src,
		uniforms)
}

func sea(level lod.Level) *render.Shader {
	src := render.Files(shaders, "shaders/lattice.wgsl", "shaders/light.wgsl",
		"shaders/surface.wgsl", "shaders/ground.wgsl", "shaders/sea.wgsl")
	src = append(append([]byte(fmt.Sprintf("const LEVEL: u32 = %du;\n", level)), src...),
		ipainter.Grounds()...)
	own := append(slices.Clone(uniforms), render.Uniform{Name: "SeaClear", Size: 1},
		render.Uniform{Name: "SeaShoal", Size: 1}, render.Uniform{Name: "SeaShallows", Size: 3})
	return render.NewMeshShaderWith(fmt.Sprintf("sea-level%d", level), src, own)
}

// how deep the sea is, in metres, along the eye's way through it, as it hides all but 1/e of the
// ground under it where the game says none: a harbour's water
const seaClear = 1.0

// enough rings for the world's curve to bend the skirt under the horizon smoothly
const skirtRings = 12

// Ground is the relief as the renderer reads it: its heights as a lattice over a square grid,
// false off one, and a count of its changes.
type Ground interface {
	Lattice() (cols, rows int, cell float32, heights []float32, ok bool)
	Version() uint64
}

// Surface is what the ground looks like beyond its heights, brought up to date as it is asked
// for.
type Surface interface {
	Surface() Painted
}

// Painted is the ground's look: the board painted flat, its water in quadrants of water.Layers,
// the way to the shore from every lattice corner, the grid and where water may lie. A nil Albedo
// is plain grey, a nil Water none, a Grid of 0 none, a Wetness of 0 water anywhere, a nil
// Details no detail.
type Painted struct {
	Albedo, Water *render.Image
	Px, WaterPx   int // pixels a cell
	// AlbedoHalf and AlbedoQuarter are the Albedo at half and a quarter its size, which L4 and
	// L5 read; nil, the Albedo
	AlbedoHalf, AlbedoQuarter *render.Image
	// Kinds is the detail each pixel's kind carries, Px pixels a cell as the Albedo; Details
	// the kinds' details baked (painter.Details), nil without one, DetailSide the longest side
	// of their tiles in world units; CellDetails by cell the detail of its kind, or Dressed
	// where Kinds must be read, CellDetailsAt counting its changes
	Kinds, Details *render.Image
	DetailSide     float32
	CellDetails    []byte
	CellDetailsAt  uint64
	// Shores is the way to the shore from every corner of the lattice as the lattice holds it
	// ((way + 1) / 2 in red and green, the distance over Reach in blue), nil for open water;
	// Reach the farthest a shore is seen from
	Shores    *render.Image
	Reach     float32
	Coast     uint64     // counts the shores' changes
	Grid      float32    // screen pixels a cell spans from which the grid is drawn
	GridLine  [4]float32 // premultiplied
	GridWidth float32    // screen pixels
	Wet       []bool
	Wetness   uint64 // counts the changes of Wet
	// Takes is, by cell row by row, the shade the cell takes (render.Taking), nil for all, and
	// Sway how much what stands on it bends in the wind, nil for none; Styled counts their
	// changes
	Takes  []render.Taking
	Sway   []float32
	Styled uint64
	// Mouths are where floors sunk under the ground open to the sky and rooms stand on it, the
	// ground in each cut away; MouthsAt counts their changes
	Mouths   []Mouth
	MouthsAt uint64
}

// Mouth is where a floor sunk under the ground comes out: under the cell X, Y, across the edge
// towards its neighbour Dx, Dy, Half its width either side of its line, its roof Clear over the
// ground at that edge; the ground lower than the roof is not drawn over it. A Dx and Dy of 0 is
// a room standing on the whole cell, its Floor that high: the ground in it is not drawn.
type Mouth struct {
	X, Y        int
	Dx, Dy      int8
	Half, Clear float32
	Floor       float32
}

// Sky is the air over the ground, for how far one sees through it.
type Sky interface {
	Air() air.Weather
}

// Config is how the ground is drawn: the world's Scale for how far one sees through the air.
type Config struct {
	Scale world.Scale
	// what a camera sees of the world's sectors, the ground drawn of those alone; nil, all of it
	Seen func(camera.Camera) *view.View
	// whether the frame drawn hazes the ground; nil, as Haze sets
	Hazed func() bool
	// the sheets of what stands, drawn over the ground at L4 and L5 in a relief of their own
	// (world's Read.Sheet); nil, none
	Sheet func() (albedo, relief, albedoL5, reliefL5 *render.Image, perUnit float32)
	// the version of the photograph of something standing in sector i its sheet holds, 0 for
	// none (world's Read.Painted), the sheets drawn over those alone; nil, none
	Painted func(i int) uint32
	// the form the grain is drawn in at a level (world.Feature.Form of GrainForms); nil,
	// GrainForms as it is
	Grain func(lod.Level) uint8
}

// Renderer draws the ground as a mesh: a render.Direct source in the opaque pass.
type Renderer struct {
	ground  Ground
	surface Surface
	sky     Sky
	cfg     Config
	hazed   bool
	shading painter.Shading
	sea     painter.Sea

	// quadrants: heights, normals, wet cells, shores
	lattice   *render.Image
	heightsAt uint64 // one more than the ground's version the heights hold; 0 none
	mouthsAt  uint64 // one more than the mouths' count the lattice holds; 0 none
	mouthed   []Mouth
	texel     [4]byte
	coastAt   uint64
	wetAt     [3]uint64
	low, span float32
	buf       []byte
	mesh      *render.Indices
	tris      []uint32
	// the sectors the triangles are laid by, nil for none, each one's runs, the skirt's, and the
	// runs a frame draws, by level, with how many sectors it drew at each
	grid    view.Grid
	spans   []sectorSpans
	skirted span
	drawn   []span
	ranges  [lod.Omitted][]render.IndexRange
	counts  [lod.Levels]int
	plain   *render.Image
	painted Painted

	opts     render.DrawMeshOptions
	uniforms map[string][]float32
	boxed    map[string]any
	photo    photoMesh

	// the sea's surface over the cells it lies on deeper than their ground: its triangles, by
	// sector where the world has them, the heights' version and the wetness they were laid at,
	// and the runs a frame draws
	seaTris  []uint32
	seaSpans []span
	seaMesh  *render.Indices
	seaAt    [2]uint64
	seaGrid  view.Grid
	seaDrawn []span
	seaOpts  render.DrawMeshOptions
}

var _ render.Direct = (*Renderer)(nil)

// New is a renderer of ground looking as surface says under sky, as cfg says.
func New(ground Ground, surface Surface, sky Sky, cfg Config) *Renderer {
	r := &Renderer{
		ground:   ground,
		surface:  surface,
		sky:      sky,
		cfg:      cfg,
		uniforms: map[string][]float32{},
		boxed:    map[string]any{},
	}
	r.opts = render.DrawMeshOptions{WriteDepth: true, Primed: true, Uniforms: map[string]any{}}
	r.seaOpts = render.DrawMeshOptions{Uniforms: r.opts.Uniforms}
	r.photo.init(cfg.Painted)
	return r
}

// Shaders are the ground's shaders, by the level they draw at from Standard to L5 and the form
// of the grain they draw, for a test to compile.
func Shaders() []*render.Shader {
	var all []*render.Shader
	for _, forms := range byLevel[lod.Standard:] {
		for _, s := range forms {
			if s != nil {
				all = append(all, s)
			}
		}
	}
	return all
}

// Levels is how many sectors the last frame drew at each level.
func (r *Renderer) Levels() [lod.Levels]int { return r.counts }

// Compose has the ground drawn Direct, in the opaque pass, and the sea's surface over it among
// what is seen through, and hands the frame its heights (render.GroundHeights), as the image
// holds them from this frame on.
func (r *Renderer) Compose(f *render.Frame, cam camera.Camera) {
	f.DrawOpaque()
	cols, rows, cell, _, _ := r.ground.Lattice()
	if !r.heightsOf(cam) {
		return
	}
	if r.seaMesh != nil && r.painted.Water != nil {
		f.DrawAt(f.OnGround(0))
	}
	f.GroundHeights(render.GroundHeights{Image: r.lattice, Corners: [2]int{cols, rows}, Cell: cell,
		Low: r.low, Span: r.span})
}

// Draw draws the ground into the target through cam under the frame's uniforms u, each sector
// seen at its level, or among what is seen through the sea's surface over it. It draws nothing
// through a camera without Rays, or off a square grid.
func (r *Renderer) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	if t.Screen == nil || t.Depth == nil || !r.prepare(cam, u) {
		return
	}
	if t.Pass == render.SeeThrough {
		r.drawSea(t, cam)
		return
	}
	albedo := r.albedo()
	r.opts.Images = [4]*render.Image{r.lattice, nil, r.painted.Water, r.painted.Kinds}
	r.opts.Depth = t.Depth
	r.drawn = r.runs(cam, r.drawn[:0])
	r.eachLevel(r.drawn, func(level lod.Level, ranges []render.IndexRange) {
		r.opts.Ranges = ranges
		shrunk, apx := r.albedoAt(level, albedo)
		r.opts.Images[1] = shrunk
		r.set("AlbedoPx", apx)
		t.Screen.DrawMesh(r.mesh, shaderFor(level, r.grain(level)), &r.opts)
	})
	r.drawPhotos(t, cam)
}

// drawSea draws the sea's surface into the target through cam, over the sectors cam sees short
// of L5, each at its level, tested against the depth the frame holds and leaving it
func (r *Renderer) drawSea(t render.Target, cam camera.Camera) {
	if r.seaMesh == nil || r.painted.Water == nil {
		return
	}
	albedo := r.albedo()
	r.seaOpts.Images = [4]*render.Image{r.lattice, nil, r.painted.Water, r.painted.Kinds}
	r.seaOpts.Depth = t.Depth
	r.seaDrawn = r.seaRuns(cam, r.seaDrawn[:0])
	r.eachLevel(r.seaDrawn, func(level lod.Level, ranges []render.IndexRange) {
		r.seaOpts.Ranges = ranges
		shrunk, apx := r.albedoAt(level, albedo)
		r.seaOpts.Images[1] = shrunk
		r.set("AlbedoPx", apx)
		t.Screen.DrawMesh(r.seaMesh, seaByLevel[level], &r.seaOpts)
	})
}

// the form the grain is drawn in at level
func (r *Renderer) grain(level lod.Level) uint8 {
	if r.cfg.Grain == nil {
		return GrainForms[level]
	}
	return r.cfg.Grain(level)
}

// the board painted flat, plain grey where the surface has none
func (r *Renderer) albedo() *render.Image {
	if r.painted.Albedo != nil {
		return r.painted.Albedo
	}
	if r.plain == nil {
		r.plain = render.NewImage(1, 1)
		r.plain.Fill(color.RGBA{128, 128, 128, 255})
	}
	return r.plain
}

// the board painted flat as level reads it, whole short of Strategic, halved at it and quartered
// beyond, where the surface has it so, and its pixels a cell
func (r *Renderer) albedoAt(level lod.Level, whole *render.Image) (*render.Image, float32) {
	if r.painted.Albedo == nil {
		return whole, 1
	}
	px := float32(r.painted.Px)
	switch {
	case level > lod.Strategic && r.painted.AlbedoQuarter != nil:
		return r.painted.AlbedoQuarter, px / 4
	case level >= lod.Strategic && r.painted.AlbedoHalf != nil:
		return r.painted.AlbedoHalf, px / 2
	}
	return whole, px
}

// eachLevel calls draw with the runs of each level drawn, the finest first: every call primes its
// depth against what is drawn, so the far ground the near hills hide is never shaded
func (r *Renderer) eachLevel(runs []span, draw func(level lod.Level, ranges []render.IndexRange)) {
	for l := range r.ranges {
		r.ranges[l] = r.ranges[l][:0]
	}
	for _, s := range runs {
		r.ranges[s.level] = append(r.ranges[s.level],
			render.IndexRange{First: s.first, Count: s.count})
	}
	for l, ranges := range r.ranges {
		if len(ranges) > 0 {
			draw(lod.Level(l), ranges)
		}
	}
}

func (r *Renderer) prepare(cam camera.Camera, u render.Uniforms) bool {
	rays, ok := cam.(camera.Rays)
	if !ok {
		return false
	}
	field, ok := rays.Rays()
	if !ok || !r.refresh(cam) {
		return false
	}
	w, h := cam.Viewport()
	t, ok := camera.SceneTransform(field, w, h)
	if !ok {
		return false
	}
	u.Into(r.opts.Uniforms)
	if r.painted.Details != nil {
		r.opts.Uniforms["GroundDetail"] = r.painted.Details
	} else {
		delete(r.opts.Uniforms, "GroundDetail")
	}
	r.setUniforms(t, cam)
	r.set("Perspective", flag(perspective(field)))
	// the picture's pixels a shown pixel, a layer's of a picture drawn in layers: the grain's
	// fades go by shown pixels, the same in every layer
	r.set("PxShown", camera.ResolutionOf(cam))
	return true
}

func perspective(f camera.RayField) bool {
	return f.DDX != ([3]float32{}) || f.DDY != ([3]float32{})
}

func flag(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// heightsOf has the lattice hold the ground's heights and their normals, and the triangles laid
// by the sectors cam sees, as they stand; false off a lattice the renderer draws
func (r *Renderer) heightsOf(cam camera.Camera) bool {
	cols, rows, cell, heights, ok := r.ground.Lattice()
	if !ok || cols < 2 || rows < 2 || 2*cols > maxLattice || 2*rows > maxLattice {
		return false
	}
	if r.lattice == nil || r.lattice.Bounds().Dx() != 2*cols || r.lattice.Bounds().Dy() != 2*rows {
		r.lattice = render.NewImage(2*cols, 2*rows)
		r.heightsAt, r.coastAt, r.wetAt = 0, 0, [3]uint64{}
	}
	if v := r.ground.Version() + 1; r.heightsAt != v {
		r.heightsAt, r.mouthsAt, r.mouthed = v, 0, r.mouthed[:0]
		r.low, r.span, r.buf = encode(heights, r.buf[:0])
		r.write(0, 0, cols, rows)
		r.relay(cam, cols, rows, cell)
		r.buf = normals(cols, rows, cell, heights, r.buf[:0])
		r.write(cols, 0, cols, rows)
	} else if r.seenGrid(cam) != r.grid {
		r.buf = r.buf[:0]
		_, _, r.buf = encode(heights, r.buf)
		r.relay(cam, cols, rows, cell)
	}
	return true
}

func (r *Renderer) refresh(cam camera.Camera) bool {
	if !r.heightsOf(cam) {
		return false
	}
	cols, rows, cell, heights, _ := r.ground.Lattice()
	r.painted = r.surface.Surface()
	if v := r.painted.MouthsAt + 1; r.mouthsAt != v {
		r.mouthsAt = v
		r.cut(cols, rows, cell, heights)
	}
	if v := r.painted.Coast + 1; r.coastAt != v {
		r.coastAt = v
		if s := r.painted.Shores; s != nil {
			r.lattice.SubImage(image.Rect(cols, rows, 2*cols, 2*rows)).CopyFrom(s)
		} else {
			r.buf = openWater(cols, rows, r.buf[:0])
			r.write(cols, rows, cols, rows)
		}
	}
	v := [3]uint64{r.painted.Wetness + 1, r.painted.Styled + 1, r.painted.CellDetailsAt + 1}
	if r.wetAt != v {
		r.wetAt = v
		r.buf = flags(cols, rows, r.painted.Wet, r.painted.Wetness == 0, r.painted.Takes,
			r.painted.Sway, r.painted.CellDetails, r.buf[:0])
		r.write(0, rows, cols, rows)
	}
	if k := [2]uint64{r.heightsAt, r.painted.Wetness + 1}; r.seaAt != k || r.seaGrid != r.grid {
		r.seaAt, r.seaGrid = k, r.grid
		r.laySea(cols, rows, cell, heights)
	}
	return true
}

// the sectors cam's View sees, nil for none: a camera of no View, or a world of no sectors
func (r *Renderer) seenGrid(cam camera.Camera) view.Grid {
	if r.cfg.Seen == nil {
		return nil
	}
	if v := r.cfg.Seen(cam); v != nil {
		return v.Grid()
	}
	return nil
}

// the triangles laid anew by the sectors cam's View sees, from the heights encoded in r.buf
func (r *Renderer) relay(cam camera.Camera, cols, rows int, cell float32) {
	r.grid = r.seenGrid(cam)
	r.lay(cols, rows, cell, r.buf)
	if r.mesh != nil {
		r.mesh.Release()
	}
	r.mesh = render.NewIndices(r.tris)
}

// a cell's flags at its top-left corner: whether water may lie on it in red, the shade it takes
// in green, how much what stands on it sways in blue, the detail of its kind in alpha
// (painter.Dressed where its pixels differ, as they do where no kinds are given)
func flags(cols, rows int, wet []bool, all bool, takes []render.Taking, sway []float32,
	kinds []byte, dst []byte) []byte {
	for y := range rows {
		for x := range cols {
			i := y*(cols-1) + x
			inside := x < cols-1 && y < rows-1
			v := byte(0)
			if all || inside && i < len(wet) && wet[i] {
				v = 255
			}
			t := render.TakesAll
			if inside && i < len(takes) {
				t = takesOf(takes[i])
			}
			s := byte(0)
			if inside && i < len(sway) {
				s = byte(min(max(sway[i], 0), 1)*255 + 0.5)
			}
			k := byte(painter.Dressed)
			if inside && i < len(kinds) {
				k = kinds[i]
			}
			dst = append(dst, v, byte(t), s, k)
		}
	}
	return dst
}

// the shade a cell takes, every bit for a kind saying none, no bit for one that Shines
func takesOf(t render.Taking) render.Taking {
	switch {
	case t == 0:
		return render.TakesAll
	case t&render.Shines != 0:
		return 0
	}
	return t
}

// the rings' vertices are counted past the lattice's corners, ring after ring round the edge as
// rim goes (mesh.wgsl's vs_main)
func skirt(cols, rows int, dst []uint32) []uint32 {
	n := 2*(cols-1) + 2*(rows-1)
	at := func(ring, j int) uint32 {
		j %= n
		if ring == 0 {
			x, y := rim(cols, rows, j)
			return uint32(y*cols + x)
		}
		return uint32(cols*rows + (ring-1)*n + j)
	}
	for ring := range skirtRings {
		for j := range n {
			a, b, c, d := at(ring, j), at(ring, j+1), at(ring+1, j), at(ring+1, j+1)
			dst = append(dst, a, b, c, b, d, c)
		}
	}
	return dst
}

// clockwise from the top-left
func rim(cols, rows, j int) (x, y int) {
	a, b := cols-1, rows-1
	switch {
	case j < a:
		return j, 0
	case j < a+b:
		return a, j - a
	case j < 2*a+b:
		return a - (j - a - b), b
	}
	return 0, b - (j - 2*a - b)
}

const maxLattice = 4096

func (r *Renderer) write(x, y, w, h int) {
	r.lattice.SubImage(image.Rect(x, y, x+w, y+h)).WritePixels(r.buf)
}

// open water at every corner: no way to a shore, the whole reach off, as Shores holds it
func openWater(cols, rows int, dst []byte) []byte {
	for range cols * rows {
		dst = append(dst, 128, 128, 255, 255)
	}
	return dst
}

// cut marks the lattice with the mouths the surface has, the marks of those it had last taken
// off: at the corner a mouth's cell begins at, in the blue the heights leave free the edge it
// opens across (1 to 9, by its neighbour's column then its row, 5 a room's whole cell) and in
// their alpha half its width over a cell's, a room's floor off the corner (roomFloor), in the
// alpha the normals leave free its room over a cell's
func (r *Renderer) cut(cols, rows int, cell float32, heights []float32) {
	mark := func(m Mouth, on bool) {
		if m.X < 0 || m.Y < 0 || m.X >= cols-1 || m.Y >= rows-1 {
			return
		}
		v := uint32(min(max((heights[m.Y*cols+m.X]-r.low)/r.span, 0), 1)*65535 + 0.5)
		r.texel = [4]byte{byte(v >> 8), byte(v & 255), 0, 255}
		n := normalAt(cols, rows, cell, heights, m.X, m.Y)
		room := byte(255)
		if on {
			r.texel[2] = byte(int(m.Dx)+1+3*(int(m.Dy)+1)) + 1
			r.texel[3] = byte(min(m.Half/cell, 1)*255 + 0.5)
			if m.Dx == 0 && m.Dy == 0 {
				r.texel[3] = roomFloor(m.Floor-heights[m.Y*cols+m.X], cell)
			}
			room = byte(min(m.Clear/cell, 1)*255 + 0.5)
		}
		r.lattice.SubImage(image.Rect(m.X, m.Y, m.X+1, m.Y+1)).WritePixels(r.texel[:])
		r.texel = [4]byte{n[0], n[1], n[2], room}
		r.lattice.SubImage(image.Rect(cols+m.X, m.Y, cols+m.X+1, m.Y+1)).WritePixels(r.texel[:])
	}
	for _, m := range r.mouthed {
		mark(m, false)
	}
	r.mouthed = append(r.mouthed[:0], r.painted.Mouths...)
	for _, m := range r.mouthed {
		mark(m, true)
	}
}

// roomFloor is a room's floor off its cell's corner, a cell either way at most, in a byte: half
// way for none
func roomFloor(off, cell float32) byte {
	return byte(min(max(0.5+off/(2*cell), 0), 1)*255 + 0.5)
}

// (n+1)/2 in red, green and blue; one-sided at the edge
func normals(cols, rows int, cell float32, heights []float32, dst []byte) []byte {
	for y := range rows {
		for x := range cols {
			n := normalAt(cols, rows, cell, heights, x, y)
			dst = append(dst, n[0], n[1], n[2], 255)
		}
	}
	return dst
}

func normalAt(cols, rows int, cell float32, heights []float32, x, y int) [3]byte {
	at := func(x, y int) float32 { return heights[y*cols+x] }
	rise := func(x, y, dx, dy int) float32 {
		x0, y0, x1, y1 := x-dx, y-dy, x+dx, y+dy
		steps := float32(2)
		if x0 < 0 || y0 < 0 {
			x0, y0, steps = x, y, 1
		}
		if x1 >= cols || y1 >= rows {
			x1, y1, steps = x, y, steps-1
		}
		if steps <= 0 {
			return 0
		}
		return (at(x1, y1) - at(x0, y0)) / (steps * cell)
	}
	n := [3]float32{-rise(x, y, 1, 0), -rise(x, y, 0, 1), 1}
	l := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + 1)))
	var out [3]byte
	for k := range n {
		out[k] = byte((n[k]/l+1)/2*255 + 0.5)
	}
	return out
}

func decodeNormal(r, g, b byte) [3]float32 {
	return [3]float32{float32(r)/255*2 - 1, float32(g)/255*2 - 1, float32(b)/255*2 - 1}
}

// 16 bits a corner, red the high byte and green the low, of the way from low to the highest
func encode(heights []float32, dst []byte) (low, span float32, out []byte) {
	low, high := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, h := range heights {
		low, high = min(low, h), max(high, h)
	}
	if len(heights) == 0 {
		low, high = 0, 0
	}
	span = max(high-low, 1)
	for _, h := range heights {
		v := uint32(min(max((h-low)/span, 0), 1)*65535 + 0.5)
		dst = append(dst, byte(v>>8), byte(v&255), 0, 255)
	}
	return low, span, dst
}

func decode(hi, lo byte, low, span float32) float32 {
	return low + float32(uint32(hi)<<8|uint32(lo))/65535*span
}

// Haze says whether the air hazes the ground through any camera; off, it is drawn clear.
func (r *Renderer) Haze(on bool) { r.hazed = on }

// whether the frame drawn hazes the ground
func (r *Renderer) hazing() bool {
	if r.cfg.Hazed != nil {
		return r.cfg.Hazed()
	}
	return r.hazed
}

// SetShading styles the light on the ground as s says.
func (r *Renderer) SetShading(s painter.Shading) { r.shading = s }

// SetSea styles the sea over ground lower than its level as s says.
func (r *Renderer) SetSea(s painter.Sea) { r.sea = s }

func (r *Renderer) setUniforms(t camera.Transform, cam camera.Camera) {
	cols, rows, cell, _, _ := r.ground.Lattice()
	r.set("ViewProj", t.M[:]...)
	r.set("Eye", t.Eye[:]...)
	r.set("Bend", t.Bend)
	r.set("Cell", cell)
	r.set("Corners", float32(cols), float32(rows))
	r.set("Low", r.low)
	r.set("Mouths", flag(len(r.mouthed) > 0))
	r.set("Span", r.span)
	r.set("ShoreReach", max(r.painted.Reach, 1e-3))
	albedo := r.painted.Albedo
	px, size := float32(r.painted.Px), [2]float32{1, 1}
	if albedo != nil {
		size = [2]float32{float32(albedo.Bounds().Dx()), float32(albedo.Bounds().Dy())}
	} else {
		px = 1
	}
	r.set("Px", px)
	r.set("AlbedoSize", size[:]...)
	wpx := float32(0)
	if r.painted.Water != nil {
		wpx = float32(r.painted.WaterPx)
	}
	r.set("WaterPx", wpx)
	r.set("FlowSpan", water.FlowSpan)
	r.set("GridFrom", r.painted.Grid)
	r.set("GridLine", r.painted.GridLine[:]...)
	r.set("GridWidth", r.painted.GridWidth)
	r.set("Skirt", skirtReach(cols, rows, cell, r.cfg.Scale), skirtRings)
	var fog [4]float32
	if r.cfg.Seen != nil {
		fog = r.cfg.Seen(cam).Fogging()
	}
	r.set("Sight", fog[:]...)
	var seeing, up float32
	var way [3]float32
	if r.sky != nil {
		seeing, up, way = r.sky.Air().Seen(cam, r.hazing())
	}
	r.set("Visibility", seeing)
	r.set("HazeUp", up)
	r.set("HazeWay", way[:]...)
	detail := float32(0)
	if r.painted.Details != nil && r.painted.Kinds != nil {
		detail = r.painted.DetailSide
	}
	r.set("DetailSide", detail)
	r.set("Bands", float32(r.shading.Bands))
	tint := [3]float32{1, 1, 1}
	if c := r.shading.ShadowTint; c != (color.RGBA{}) {
		tint = [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	}
	r.set("ShadowTint", tint[:]...)
	r.set("Warmth", r.shading.Warmth)
	clear := r.sea.Clear
	if clear <= 0 {
		clear = r.cfg.Scale.Units(seaClear)
	}
	r.set("SeaClear", clear)
	r.set("SeaShoal", r.sea.Shoal)
	c := r.sea.Shallows
	r.set("SeaShallows", float32(c.R)/255, float32(c.G)/255, float32(c.B)/255)
}

// times farther from the world's middle than its edge: to the horizon seen from under the
// clouds, twenty times the world's diagonal at least, two hundred at most
func skirtReach(cols, rows int, cell float32, scale world.Scale) float32 {
	diag := math.Hypot(float64(cols-1), float64(rows-1)) * float64(cell)
	reach := 20 * diag
	if h := float64(scale.Horizon(scale.Units(air.CloudBase))); !math.IsInf(h, 0) && h > reach {
		reach = min(h, 200*diag)
	}
	return float32(reach / (diag / 2))
}

// kept between frames and boxed once, over whatever the frame's uniforms put there
func (r *Renderer) set(name string, v ...float32) {
	u, ok := r.uniforms[name]
	if !ok || len(u) != len(v) {
		u = make([]float32, len(v))
		r.uniforms[name] = u
		r.boxed[name] = u
	}
	copy(u, v)
	r.opts.Uniforms[name] = r.boxed[name]
}
