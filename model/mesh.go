package model

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io/fs"
	"math"
	"path"
	"slices"
	"time"

	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model/internal/gltf"
)

// Mesh is a shape as the triangles read from a glTF file (Read), in world units off the middle
// of its foot: X the way it heads, Y deep and Z up. A file's skins and animations move it (Clips).
type Mesh struct {
	mesh gltf.Mesh
	// what takes a place in the file's frame to the mesh's
	frame frame
}

// Clip is an animation of a mesh's file: its Name there and how long it Lasts.
type Clip struct {
	Name  string
	Lasts time.Duration
}

// Posed is where a clip's poses lie in a Buffers' Poses: Steps+1 rows from First, evenly from
// its start to its end.
type Posed struct {
	Clip
	First int
	Steps int
}

// Bent is where the poses of a mesh's hung part (Rests, a Plan's leaf) lie in a Buffers' Poses:
// Steps+1 rows from First, evenly from the part turned back by Reach radians to it turned on
// by as much: let down and raised, a leaf swung either way.
type Bent struct {
	First int
	Steps int
	Reach float32
}

// Row is the row of the poses the part is in raised by radians, let down under none: held at
// the Reach either way, the mesh as it is made of a mesh with no part hung.
func (b Bent) Row(by float32) float32 {
	if b.Steps == 0 {
		return 0
	}
	share := (min(max(by, -b.Reach), b.Reach) + b.Reach) / (2 * b.Reach)
	return float32(b.First) + float32(b.Steps)*share
}

// BendReach is how far a mesh's hung part turns about its hinge either way, radians; bendSteps
// the poses it is told in from one end to the other.
const (
	BendReach = math.Pi / 3
	bendSteps = 32
)

// Rests is how a mesh rests on the ground: the Points of it that touch the ground, and, of one
// with a part Hung on a hinge, where the Hinge lies and the Tip the part comes down on.
type Rests struct {
	Points [][3]float32
	Hung   bool
	Hinge  [3]float32
	Tip    [3]float32
}

// Rests is what the mesh's file says it rests by, none of a file that says nothing: its nodes
// drawn in nothing and named from "rest" (Blender's empties), the mesh's own where they hang
// on its root or on nothing, the tip of a part hung on its own origin where one hangs on a part.
func (m Mesh) Rests() Rests {
	var out Rests
	for _, at := range m.mesh.Rests {
		out.Points = append(out.Points, m.frame.point(at))
	}
	if h := m.mesh.Hung; h != nil && !h.Upright {
		out.Hung, out.Hinge, out.Tip = true, m.frame.point(h.Hinge), m.frame.point(h.Tip)
	}
	return out
}

// Buffers is a Mesh as a GPU keeps it: its Vertices, VertexWords words each as its WGSL reads
// them (WGSL), its triangles' Indices into them and the Pixels of the image they are painted
// from, Width by Height of four bytes, the alpha apart from the colours, and Surface and Glow,
// images as large, nil of a mesh whose file has none: how its ways out are bent with how rough
// and of what metal it is, and what it shines with of itself. Of a mesh that moves or hangs
// lamps, Poses is the table it is posed by, a row a pose and PoseNumbers float32 a joint, each in
// four bytes, PoseNumbers*Joints wide and Rows tall: the first row the mesh as it is made, then
// its Clips', those its hung part is Bent in and its rooms' Lamps.
type Buffers struct {
	Vertices []uint32
	Indices  []uint32
	Pixels   []byte
	Surface  []byte
	Glow     []byte
	Width    int
	Height   int
	Poses    []byte
	Joints   int
	Rows     int
	Clips    []Posed
	Bent     Bent
	// Lamps is the row of Poses the lamps of the mesh's plan begin at, a row a room in the
	// plan's order: where the lamp hanging in it lies and how high over the room's floor, or
	// zeros of a room with none.
	Lamps int
}

// VertexWords is how many 32-bit words a vertex of a Buffers is; PoseNumbers how many numbers
// a joint is put by in a pose, and PoseRate how many poses a second a clip is told in.
const (
	VertexWords = 10
	PoseNumbers = 12
	PoseRate    = 30
)

// frame takes a place to lin of it and off on
type frame struct {
	lin [3][3]float32
	off [3]float32
}

func (f frame) point(p [3]float32) [3]float32 {
	var out [3]float32
	for r := range 3 {
		out[r] = f.lin[r][0]*p[0] + f.lin[r][1]*p[1] + f.lin[r][2]*p[2] + f.off[r]
	}
	return out
}

// then is f and then g
func (f frame) then(g frame) frame {
	var out frame
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				out.lin[r][c] += g.lin[r][k] * f.lin[k][c]
			}
		}
	}
	out.off = g.point(f.off)
	return out
}

// undone is what takes back what f takes, a frame that turns and scales evenly
func (f frame) undone() frame {
	var scale float32
	for c := range 3 {
		scale += f.lin[0][c] * f.lin[0][c]
	}
	var out frame
	for r := range 3 {
		for c := range 3 {
			out.lin[r][c] = f.lin[c][r] / scale
		}
	}
	for r := range 3 {
		out.off[r] = -(out.lin[r][0]*f.off[0] + out.lin[r][1]*f.off[1] + out.lin[r][2]*f.off[2])
	}
	return out
}

// pose is where a pose puts what hangs on each joint, in the mesh's frame
type pose []frame

// put is where the pose puts the vertex v
func (p pose) put(v gltf.Vertex) [3]float32 {
	if v.Weights == [4]float32{} {
		return v.At
	}
	var out [3]float32
	for k, w := range v.Weights {
		if w == 0 {
			continue
		}
		at := p[v.Joints[k]].point(v.At)
		for c := range 3 {
			out[c] += w * at[c]
		}
	}
	return out
}

// Clips are the animations of the mesh's file, in its order; none of a file that moves nothing.
func (m Mesh) Clips() []Clip {
	in := m.mesh.Clips()
	out := make([]Clip, len(in))
	for i, c := range in {
		out[i] = Clip{Name: c.Name, Lasts: time.Duration(c.Lasts * float64(time.Second))}
	}
	return out
}

// poses are the poses a mesh that moves is told in, the first as it is made, then each clip's
// from its start to its end, PoseRate a second, then those of its hung part from let down to
// raised, and where each clip's and the hung part's lie among them
func (m Mesh) poses() ([]pose, []Posed, Bent) {
	joints := m.mesh.Joints()
	if joints == 0 {
		return nil, nil, Bent{}
	}
	back := m.frame.undone()
	told := func(placed []gltf.Placed) pose {
		out := make(pose, joints)
		for j, p := range placed {
			f := frame{off: [3]float32{p[3], p[7], p[11]}}
			for r := range 3 {
				copy(f.lin[r][:], p[4*r:4*r+3])
			}
			out[j] = back.then(f).then(m.frame)
		}
		return out
	}
	in := func(clip int, at float64) pose { return told(m.mesh.Pose(clip, at)) }
	rows := []pose{in(-1, 0)}
	var clips []Posed
	for i, c := range m.mesh.Clips() {
		steps := max(int(math.Ceil(c.Lasts*PoseRate)), 1)
		clips = append(clips, Posed{
			Clip:  Clip{Name: c.Name, Lasts: time.Duration(c.Lasts * float64(time.Second))},
			First: len(rows),
			Steps: steps,
		})
		for s := 0; s <= steps; s++ {
			rows = append(rows, in(i, c.Lasts*float64(s)/float64(steps)))
		}
	}
	var bent Bent
	if h := m.mesh.Hung; h != nil {
		reach := float64(BendReach)
		if h.Upright {
			reach = LeafReach
		}
		bent = Bent{First: len(rows), Steps: bendSteps, Reach: float32(reach)}
		for s := 0; s <= bendSteps; s++ {
			by := reach * (2*float64(s)/bendSteps - 1)
			rows = append(rows, told(m.mesh.Bent(by)))
		}
	}
	return rows, clips, bent
}

// modelImage is the most pixels a side an image a mesh is painted from keeps; modelSlabs the
// levels a mesh is told in to say how it lies under an eye looking down
const (
	modelImage = 1024
	modelSlabs = 8
)

// the bits over a vertex's colour (model.wgsl): it shines, it is painted from the image, from
// the image's nearest pixel, and from the fourth up the alpha it is cut out under, in 31sts
const (
	modelEmits    = 1
	modelTextured = 2
	modelNearest  = 4
	modelCutShift = 3
	modelCuts     = 31
)

// the bits over a vertex's gloss and metal (model.wgsl): its image has a surface of its own,
// and a glow, its material is marked, it is of the mesh's hung part, and of a pane
const (
	modelSurfaced = 1
	modelGlows    = 2
	modelMarked   = 4
	modelHung     = 8
	modelGlazed   = 16
)

// where a vertex's last word keeps the number of the room of the plan it lies in, from 1
const modelRoomShift = 16

// Read is the mesh of a glTF 2.0 file kept whole in one .glb, as Blender exports it: a metre
// of the file a world unit, its front, which looks out of Blender's front view, the way the
// model heads, its up up, and its origin the middle of its foot.
func Read(glb []byte) (Mesh, error) { return read(glb, nil) }

// ReadFS is Read of the file name of fsys, a .glb or a .gltf with the buffers and the images
// it keeps beside itself, read from its folder.
func ReadFS(fsys fs.FS, name string) (Mesh, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Mesh{}, err
	}
	return read(data, func(uri string) ([]byte, error) {
		return fs.ReadFile(fsys, path.Join(path.Dir(name), uri))
	})
}

func read(data []byte, file func(uri string) ([]byte, error)) (Mesh, error) {
	mesh, err := gltf.Read(data, file)
	if err != nil {
		return Mesh{}, err
	}
	// the file's y is up and its z its front; the world's y runs south, so its frame is the
	// other hand's
	turned := frame{lin: [3][3]float32{{0, 0, 1}, {-1, 0, 0}, {0, 1, 0}}}
	for i, v := range mesh.Vertices {
		mesh.Vertices[i].At, mesh.Vertices[i].Out = turned.point(v.At), turned.point(v.Out)
	}
	return Mesh{mesh: *mesh, frame: turned}, nil
}

// Must is Read for a file a game ships: it panics where the file is not read.
func Must(glb []byte) Mesh {
	m, err := Read(glb)
	if err != nil {
		panic(err)
	}
	return m
}

// MustFS is ReadFS for a file a game ships: it panics where the file is not read.
func MustFS(fsys fs.FS, name string) Mesh {
	m, err := ReadFS(fsys, name)
	if err != nil {
		panic(err)
	}
	return m
}

// Scaled is the mesh by times as large: a game's world units a metre.
func (m Mesh) Scaled(by float32) Mesh {
	return m.moved(frame{lin: [3][3]float32{{by, 0, 0}, {0, by, 0}, {0, 0, by}}})
}

// Footed is the mesh stood on the middle of its foot: its lowest point on the level, the
// middle of what it covers at its origin. For a mesh whose maker put its origin elsewhere.
func (m Mesh) Footed() Mesh {
	low, high := m.bounds()
	return m.moved(frame{
		lin: [3][3]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		off: [3]float32{-(low[0] + high[0]) / 2, -(low[1] + high[1]) / 2, -low[2]},
	})
}

// Size is how wide a box about the mesh's foot holds it turned any way, and how tall it
// stands over its foot, in every pose of its clips.
func (m Mesh) Size() (wide, tall float32) {
	rows, _, bent := m.poses()
	if bent.Steps > 0 {
		rows = rows[:bent.First]
	}
	for _, v := range m.mesh.Vertices {
		wide = max(wide, 2*f32.Hypot(v.At[0], v.At[1]))
		tall = max(tall, v.At[2])
		if v.Weights == [4]float32{} {
			continue
		}
		for _, p := range rows[1:] {
			at := p.put(v)
			wide = max(wide, 2*f32.Hypot(at[0], at[1]))
			tall = max(tall, at[2])
		}
	}
	return wide, tall
}

// Triangles is how many triangles the mesh is drawn in, whole.
func (m Mesh) Triangles() int { return len(m.mesh.Indices) / 3 }

// Corners are the corners of the mesh's triangles at rest, x, y and z a corner, three corners a
// triangle: its bare shape, for what casts a shadow by it.
func (m Mesh) Corners() []float32 {
	out := make([]float32, 0, 3*len(m.mesh.Indices))
	for _, i := range m.mesh.Indices {
		at := m.mesh.Vertices[i].At
		out = append(out, at[0], at[1], at[2])
	}
	return out
}

// Ways are the ways out of the mesh's surface at the corners Corners tells, x, y and z each: for
// what lights a shape laid of its bare triangles.
func (m Mesh) Ways() []float32 {
	out := make([]float32, 0, 3*len(m.mesh.Indices))
	for _, i := range m.mesh.Indices {
		way := m.mesh.Vertices[i].Out
		out = append(out, way[0], way[1], way[2])
	}
	return out
}

// Shines says something of the mesh shines: a material of its file emits light.
func (m Mesh) Shines() bool {
	for _, i := range m.mesh.Indices {
		v := m.mesh.Vertices[i]
		if v.Emits || m.surface(v.Image).Glow != nil {
			return true
		}
	}
	return false
}

// surface is what the image of that number is beside its colours
// Marked is the mesh with its materials of those names marked: where one's image is clear,
// cut out no longer, and all over one of no image, whatever draws the mesh paints a colour of
// its own into it (a building its wash). It panics on a name the file has no material of.
func (m Mesh) Marked(materials ...string) Mesh {
	marked := make([]bool, len(m.mesh.Materials))
	for _, name := range materials {
		at := slices.Index(m.mesh.Materials, name)
		if at < 0 {
			panic(fmt.Sprintf("model: Marked: no material %q among the file's %q", name,
				m.mesh.Materials))
		}
		marked[at] = true
	}
	out := m
	out.mesh.Vertices = slices.Clone(m.mesh.Vertices)
	for i := range out.mesh.Vertices {
		v := &out.mesh.Vertices[i]
		if v.Material >= 0 && marked[v.Material] {
			v.Marked, v.Cut = true, 0
		}
	}
	return out
}

// Glazed is the mesh with its materials of those names its panes: left out where whatever
// draws the mesh draws it open, to be seen into, and painted where it does not. It panics on a
// name the file has no material of.
func (m Mesh) Glazed(materials ...string) Mesh {
	glazed := make([]bool, len(m.mesh.Materials))
	for _, name := range materials {
		at := slices.Index(m.mesh.Materials, name)
		if at < 0 {
			panic(fmt.Sprintf("model: Glazed: no material %q among the file's %q", name,
				m.mesh.Materials))
		}
		glazed[at] = true
	}
	out := m
	out.mesh.Vertices = slices.Clone(m.mesh.Vertices)
	for i := range out.mesh.Vertices {
		v := &out.mesh.Vertices[i]
		v.Glazed = v.Material >= 0 && glazed[v.Material]
	}
	return out
}

// Marks says a material of the mesh is marked: its images' alpha is then what takes the
// drawer's colour, not how much of a pixel is painted.
func (m Mesh) Marks() bool {
	for _, i := range m.mesh.Indices {
		if m.mesh.Vertices[i].Marked {
			return true
		}
	}
	return false
}

func (m Mesh) surface(image int) gltf.Surface {
	if image < 0 || image >= len(m.mesh.Surfaces) {
		return gltf.Surface{}
	}
	return m.mesh.Surfaces[image]
}

func (m Mesh) moved(to frame) Mesh {
	out := m
	out.frame = m.frame.then(to)
	out.mesh.Vertices = make([]gltf.Vertex, len(m.mesh.Vertices))
	for i, v := range m.mesh.Vertices {
		v.At = to.point(v.At)
		out.mesh.Vertices[i] = v
	}
	return out
}

func (m Mesh) bounds() (low, high [3]float32) {
	low = [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	high = [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, v := range m.mesh.Vertices {
		for k := range 3 {
			low[k], high[k] = min(low[k], v.At[k]), max(high[k], v.At[k])
		}
	}
	return low, high
}

// Boxes is the mesh told coarsely: a Body of boxes in no paint standing where it does, a box a
// level of it. What asks how a body lies asks it of a mesh so.
func (m Mesh) Boxes() Body {
	wide, tall := m.Size()
	type slab struct {
		low, high [2]float32
		any       bool
	}
	var slabs [modelSlabs]slab
	in := func(z float32) int {
		return min(max(int(z/tall*modelSlabs), 0), modelSlabs-1)
	}
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		var c [3][3]float32
		for k := range 3 {
			c[k] = m.mesh.Vertices[m.mesh.Indices[t+k]].At
		}
		from := in(min(c[0][2], c[1][2], c[2][2]))
		to := in(max(c[0][2], c[1][2], c[2][2]))
		for s := from; s <= to; s++ {
			for _, at := range c {
				for k := range 2 {
					if !slabs[s].any {
						slabs[s].low[k], slabs[s].high[k] = at[k], at[k]
						continue
					}
					slabs[s].low[k] = min(slabs[s].low[k], at[k])
					slabs[s].high[k] = max(slabs[s].high[k], at[k])
				}
				slabs[s].any = true
			}
		}
	}
	out := Body{Wide: wide, Tall: tall}
	for s, sl := range slabs {
		if !sl.any {
			continue
		}
		x, y := (sl.low[0]+sl.high[0])/2, (sl.low[1]+sl.high[1])/2
		thin := f32.Eps(wide)
		out.Parts = append(out.Parts, Part{
			Shape: Box,
			From:  [3]float32{x, y, tall * float32(s) / modelSlabs},
			To:    [3]float32{x, y, tall * float32(s+1) / modelSlabs},
			Wide:  max(sl.high[0]-sl.low[0], thin),
			Tip:   max(sl.high[1]-sl.low[1], thin),
		})
	}
	return out
}

// Mean is the colour the mesh is far off: its triangles' colours, each by how large it is and
// by what its image holds.
func (m Mesh) Mean() color.RGBA { return m.MeanIn(color.RGBA{R: 255, G: 255, B: 255, A: 255}) }

// MeanIn is Mean of the mesh with what of it is marked (Marked) painted the colour mark.
func (m Mesh) MeanIn(mark color.RGBA) color.RGBA {
	into := [3]float64{float64(mark.R) / 255, float64(mark.G) / 255, float64(mark.B) / 255}
	marked := make([]bool, len(m.mesh.Images))
	for _, v := range m.mesh.Vertices {
		if v.Marked && v.Image >= 0 {
			marked[v.Image] = true
		}
	}
	tints := make([][3]float64, len(m.mesh.Images))
	for i, img := range m.mesh.Images {
		pix := straight(img, modelImage)
		var sum [3]float64
		var all float64
		for p := 0; p < len(pix.Pix); p += 4 {
			alpha := float64(pix.Pix[p+3])
			for k := range 3 {
				c := float64(pix.Pix[p+k]) / 255
				if marked[i] {
					// a marked image's alpha: how much of the pixel is its own colour
					sum[k] += c*alpha + c*into[k]*(255-alpha)
				} else {
					sum[k] += c * alpha
				}
			}
			if marked[i] {
				alpha = 255
			}
			all += alpha
		}
		tints[i] = [3]float64{1, 1, 1}
		if all > 0 {
			tints[i] = [3]float64{sum[0] / all, sum[1] / all, sum[2] / all}
		}
	}
	var sum [3]float64
	var all float64
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		a := m.mesh.Vertices[m.mesh.Indices[t]]
		b := m.mesh.Vertices[m.mesh.Indices[t+1]]
		c := m.mesh.Vertices[m.mesh.Indices[t+2]]
		u := [3]float64{float64(b.At[0] - a.At[0]), float64(b.At[1] - a.At[1]),
			float64(b.At[2] - a.At[2])}
		v := [3]float64{float64(c.At[0] - a.At[0]), float64(c.At[1] - a.At[1]),
			float64(c.At[2] - a.At[2])}
		area := math.Sqrt(sq(u[1]*v[2]-u[2]*v[1])+sq(u[2]*v[0]-u[0]*v[2])+
			sq(u[0]*v[1]-u[1]*v[0])) / 2
		for k := range 3 {
			shade := float64(encoded(a.Colour[k])) / 255
			if a.Image >= 0 {
				shade *= tints[a.Image][k]
			} else if a.Marked {
				shade *= into[k]
			}
			sum[k] += area * shade
		}
		all += area
	}
	if all == 0 {
		return color.RGBA{}
	}
	return color.RGBA{R: uint8(sum[0] / all * 255), G: uint8(sum[1] / all * 255),
		B: uint8(sum[2] / all * 255), A: 255}
}

func sq(v float64) float64 { return v * v }

// encoded is a share of light as a colour's byte holds it: a file's colours count light, a
// picture's bytes what the eye takes as even steps (sRGB)
func encoded(share float32) uint8 {
	c := float64(min(max(share, 0), 1))
	if c <= 0.0031308 {
		c *= 12.92
	} else {
		c = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(c*255 + 0.5)
}

// straight is img with its alpha apart from its colours, no more than most pixels a side: a
// larger one is told in means of squares of its pixels
func straight(img image.Image, most int) *image.NRGBA {
	b := img.Bounds()
	full := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(full, full.Bounds(), img, b.Min, draw.Src)
	by := (max(b.Dx(), b.Dy()) + most - 1) / most
	if by <= 1 {
		return full
	}
	out := image.NewNRGBA(image.Rect(0, 0, max(b.Dx()/by, 1), max(b.Dy()/by, 1)))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [4]int
			var n int
			for sy := y * by; sy < min((y+1)*by, b.Dy()); sy++ {
				for sx := x * by; sx < min((x+1)*by, b.Dx()); sx++ {
					at := full.PixOffset(sx, sy)
					for k := range 4 {
						sum[k] += int(full.Pix[at+k])
					}
					n++
				}
			}
			at := out.PixOffset(x, y)
			for k := range 4 {
				out.Pix[at+k] = uint8(sum[k] / n)
			}
		}
	}
	return out
}

// modelPad is how many pixels of its own edge lie round an image laid among others on a
// model's sheet, so none is blended into its neighbour
const modelPad = 2

// sheets are the images the mesh is painted from, each w by h: its colours, their alpha apart;
// what its surface is beside them and what it glows with (model.wgsl), nil where no image of
// its file says; and where each of its images lies on them, in shares: origin and size. One
// image is the sheet whole; several lie side by side in rows.
func (m Mesh) sheets() (sheets [3][]byte, w, h int, at [][4]float32) {
	n := len(m.mesh.Images)
	if n == 0 {
		return [3][]byte{{255, 255, 255, 255}}, 1, 1, nil
	}
	parts := make([][3]*image.NRGBA, n)
	var has [3]bool
	var area, widest int
	for i, img := range m.mesh.Images {
		parts[i][0] = straight(img, modelImage)
		pw, ph := parts[i][0].Rect.Dx(), parts[i][0].Rect.Dy()
		parts[i][1], parts[i][2] = pixels(m.surface(i), pw, ph)
		has[1], has[2] = has[1] || parts[i][1] != nil, has[2] || parts[i][2] != nil
		area += (pw + 2*modelPad) * (ph + 2*modelPad)
		widest = max(widest, pw+2*modelPad)
	}
	has[0] = true
	places := []image.Point{{}}
	w, h = parts[0][0].Rect.Dx(), parts[0][0].Rect.Dy()
	pad := 0
	if n > 1 {
		pad = modelPad
		w = max(widest, int(math.Ceil(math.Sqrt(float64(area)))))
		places = places[:0]
		var x, y, row int
		for _, p := range parts {
			pw, ph := p[0].Rect.Dx()+2*pad, p[0].Rect.Dy()+2*pad
			if x+pw > w {
				x, y, row = 0, y+row, 0
			}
			places = append(places, image.Pt(x+pad, y+pad))
			x, row = x+pw, max(row, ph)
		}
		h = y + row
	}
	at = make([][4]float32, n)
	for i, p := range parts {
		at[i] = [4]float32{float32(places[i].X) / float32(w), float32(places[i].Y) / float32(h),
			float32(p[0].Rect.Dx()) / float32(w), float32(p[0].Rect.Dy()) / float32(h)}
	}
	for k := range sheets {
		if !has[k] {
			continue
		}
		sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(sheet.Pix); i += 4 {
			copy(sheet.Pix[i:i+4], unlaid[k][:])
		}
		for i, p := range parts {
			if p[k] == nil {
				continue
			}
			pw, ph := p[k].Rect.Dx(), p[k].Rect.Dy()
			for dy := -pad; dy < ph+pad; dy++ {
				for dx := -pad; dx < pw+pad; dx++ {
					from := p[k].PixOffset(min(max(dx, 0), pw-1), min(max(dy, 0), ph-1))
					to := sheet.PixOffset(places[i].X+dx, places[i].Y+dy)
					copy(sheet.Pix[to:to+4], p[k].Pix[from:from+4])
				}
			}
		}
		sheets[k] = sheet.Pix
	}
	return sheets, w, h, at
}

// pixels are s as a mesh's sheets hold it, w by h, nil what it has none of: of its surface the
// way out bent across and down its image in the red and the green, 128 unbent, how rough it
// is in the blue and of what metal in the alpha; and its glow
func pixels(s gltf.Surface, w, h int) (surface, glow *image.NRGBA) {
	if s.Normal != nil || s.Rough != nil {
		surface = image.NewNRGBA(image.Rect(0, 0, w, h))
		normal, rough := fitted(s.Normal, w, h), fitted(s.Rough, w, h)
		for i := 0; i < len(surface.Pix); i += 4 {
			px := unlaid[1]
			if normal != nil {
				var n [3]float32
				for k := range 3 {
					// 128 a map's own nought
					n[k] = max(float32(normal.Pix[i+k])-128, -127) / 127
				}
				n[0], n[1] = n[0]*s.Bend, n[1]*s.Bend
				long := f32.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
				for k := range 2 {
					px[k] = uint8(n[k]/max(long, 1e-6)*127 + 128.5)
				}
			}
			if rough != nil {
				px[2], px[3] = rough.Pix[i+1], rough.Pix[i+2]
			}
			copy(surface.Pix[i:i+4], px[:])
		}
	}
	if s.Glow != nil {
		from := fitted(s.Glow, w, h)
		glow = image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(glow.Pix); i += 4 {
			for k := range 3 {
				by := float32(encoded(s.GlowBy[k])) / 255
				glow.Pix[i+k] = uint8(float32(from.Pix[i+k])*by + 0.5)
			}
			glow.Pix[i+3] = 255
		}
	}
	return surface, glow
}

// fitted is img as straight has it, told in w by h pixels, each its nearest; nil of none
func fitted(img image.Image, w, h int) *image.NRGBA {
	if img == nil {
		return nil
	}
	in := straight(img, modelImage)
	iw, ih := in.Rect.Dx(), in.Rect.Dy()
	if iw == w && ih == h {
		return in
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			from := in.PixOffset(x*iw/w, y*ih/h)
			to := out.PixOffset(x, y)
			copy(out.Pix[to:to+4], in.Pix[from:from+4])
		}
	}
	return out
}

// unlaid is a pixel of each of a mesh's sheets where no image of it lies: nothing painted, a
// surface as its vertices say and no glow
var unlaid = [3][4]byte{{}, {128, 128, 255, 255}, {0, 0, 0, 255}}

// Buffers is the mesh as a GPU keeps it; an error where a triangle of a mesh of several
// images is painted across more than its image whole, or nothing of it shows.
func (m Mesh) Buffers() (Buffers, error) {
	sheets, w, h, at := m.sheets()
	words, indices, err := m.words(at)
	if err != nil {
		return Buffers{}, err
	}
	out := Buffers{
		Vertices: words,
		Indices:  indices,
		Pixels:   sheets[0],
		Surface:  sheets[1],
		Glow:     sheets[2],
		Width:    w,
		Height:   h,
	}
	rows, clips, bent := m.poses()
	rows, out.Lamps = m.lamps(rows)
	if len(rows) == 0 {
		return out, nil
	}
	out.Joints, out.Rows, out.Clips, out.Bent = len(rows[0]), len(rows), clips, bent
	out.Poses = make([]byte, 0, 4*PoseNumbers*out.Joints*out.Rows)
	for _, row := range rows {
		for _, j := range row {
			for r := range 3 {
				for _, v := range [4]float32{j.lin[r][0], j.lin[r][1], j.lin[r][2], j.off[r]} {
					out.Poses = binary.LittleEndian.AppendUint32(out.Poses, math.Float32bits(v))
				}
			}
		}
	}
	return out, nil
}

// words are the mesh's vertices as its shaders read them and its triangles' indices into
// them, its images lying on its sheet as at says. On a sheet of several images a triangle is
// read within its image's own square: one painted from past it is moved in whole, and a
// vertex two triangles read a square apart is told twice.
func (m Mesh) words(at [][4]float32) ([]uint32, []uint32, error) {
	type told struct {
		vertex uint32
		shift  [2]float32
		room   uint32
	}
	var words, indices []uint32
	kept := map[told]uint32{}
	rooms := m.Plan().Rooms
	put := func(v gltf.Vertex, shift [2]float32, i uint32, room uint32) uint32 {
		key := told{vertex: i, shift: shift, room: room}
		if n, ok := kept[key]; ok {
			return n
		}
		uv := v.UV
		flags := uint32(0)
		if v.Emits {
			flags |= modelEmits
		}
		if v.Image >= 0 {
			flags |= modelTextured
			cut := v.Cut
			if v.Colour[3] > 0 {
				cut /= v.Colour[3]
			}
			flags |= uint32(min(max(cut, 0), 1)*modelCuts+0.5) << modelCutShift
			if v.Nearest {
				flags |= modelNearest
			}
			if len(at) > 1 {
				r := at[v.Image]
				uv = [2]float32{r[0] + (uv[0]-shift[0])*r[2], r[1] + (uv[1]-shift[1])*r[3]}
			}
		}
		n := uint32(len(words) / VertexWords)
		joints, weights := hung(v)
		surface := uint32(0)
		if s := m.surface(v.Image); s.Normal != nil || s.Rough != nil {
			surface |= modelSurfaced
		}
		if m.surface(v.Image).Glow != nil {
			surface |= modelGlows
		}
		if v.Marked {
			surface |= modelMarked
		}
		if v.Hung {
			surface |= modelHung
		}
		if v.Glazed {
			surface |= modelGlazed
		}
		words = append(words,
			math.Float32bits(v.At[0]), math.Float32bits(v.At[1]), math.Float32bits(v.At[2]),
			folded(v.Out),
			math.Float32bits(uv[0]), math.Float32bits(uv[1]),
			uint32(encoded(v.Colour[0]))|uint32(encoded(v.Colour[1]))<<8|
				uint32(encoded(v.Colour[2]))<<16|flags<<24,
			joints, weights,
			share(v.Gloss)|share(v.Metal)<<8|room<<modelRoomShift|surface<<24)
		kept[key] = n
		return n
	}
	for t := 0; t+2 < len(m.mesh.Indices); t += 3 {
		var c [3]gltf.Vertex
		for k := range 3 {
			c[k] = m.mesh.Vertices[m.mesh.Indices[t+k]]
		}
		// unpainted from an image and under its cut, a triangle shows nowhere
		if c[0].Image < 0 && c[0].Cut > 0 && c[0].Colour[3] < c[0].Cut {
			continue
		}
		var shift [2]float32
		if c[0].Image >= 0 && len(at) > 1 {
			for k := range 2 {
				low := min(c[0].UV[k], c[1].UV[k], c[2].UV[k])
				high := max(c[0].UV[k], c[1].UV[k], c[2].UV[k])
				shift[k] = f32.Floor(low + f32.Eps(1))
				if high-shift[k] > 1+1e-3 {
					return nil, nil, errors.New("a triangle is painted across more than its " +
						"image whole, which a model of several images cannot be: paint it " +
						"from one image, or within each")
				}
			}
		}
		room := roomOf(rooms, c)
		for k := range 3 {
			indices = append(indices, put(c[k], shift, m.mesh.Indices[t+k], room))
		}
	}
	if len(indices) == 0 {
		return nil, nil, errors.New("nothing of it shows")
	}
	return words, indices, nil
}

// MaxRooms is how many rooms of a mesh's plan its vertices tell apart.
const MaxRooms = 255

// roomOf is the number of the room, from 1, the triangle c is of: the one its part hangs on in
// the file, else the one it lies in whole, within a fiftieth of the room's least side; 0 where
// it lies in none
func roomOf(rooms []Span, c [3]gltf.Vertex) uint32 {
	if n := c[0].Room; n > 0 && n <= min(len(rooms), MaxRooms) && c[1].Room == n &&
		c[2].Room == n {
		return uint32(n)
	}
	for n, r := range rooms[:min(len(rooms), MaxRooms)] {
		by := min(r.Max[0]-r.Min[0], r.Max[1]-r.Min[1], r.Max[2]-r.Min[2]) / 50
		if r.Holds(c[0].At, by) && r.Holds(c[1].At, by) && r.Holds(c[2].At, by) {
			return uint32(n + 1)
		}
	}
	return 0
}

// lamps are rows with a row more a room of the mesh's plan, in the first joint's numbers
// where the room's lamp hangs and how high over its floor, and the row they begin at; rows as
// they are of a plan with no lamp
func (m Mesh) lamps(rows []pose) ([]pose, int) {
	plan := m.Plan()
	if len(plan.Lamps) == 0 || len(plan.Rooms) == 0 {
		return rows, 0
	}
	joints := 1
	if len(rows) > 0 {
		joints = len(rows[0])
	}
	first := len(rows)
	for _, r := range plan.Rooms[:min(len(plan.Rooms), MaxRooms)] {
		row := make(pose, joints)
		for _, at := range plan.Lamps {
			if r.Holds(at, 0) {
				row[0].lin[0] = at
				row[0].off[0] = at[2] - r.Min[2]
				break
			}
		}
		rows = append(rows, row)
	}
	return rows, first
}

// share is a share of one in a byte
func share(v float32) uint32 { return uint32(min(max(v, 0), 1)*255 + 0.5) }

// hung is the joints a vertex hangs on in a word, a byte each, and in another their weights in
// 255ths, summing to 255: both zero for one that hangs on none (model.wgsl's modelPosed)
func hung(v gltf.Vertex) (joints, weights uint32) {
	if v.Weights == [4]float32{} {
		return 0, 0
	}
	var parts [4]int
	left, most := 255, 0
	for k, w := range v.Weights {
		parts[k] = int(w * 255)
		left -= parts[k]
		if v.Weights[k] > v.Weights[most] {
			most = k
		}
	}
	parts[most] += left
	for k := range 4 {
		if parts[k] > 0 {
			joints |= uint32(v.Joints[k]) << (8 * k)
			weights |= uint32(parts[k]) << (8 * k)
		}
	}
	return joints, weights
}

// folded is the way out of a surface in a word (model.wgsl's modelOut): a point of an
// octahedron folded flat, sixteen bits each way
func folded(n [3]float32) uint32 {
	sum := f32.Abs(n[0]) + f32.Abs(n[1]) + f32.Abs(n[2])
	if sum == 0 {
		n, sum = [3]float32{0, 0, 1}, 1
	}
	x, y := n[0]/sum, n[1]/sum
	if n[2] < 0 {
		sign := func(v float32) float32 {
			if v < 0 {
				return -1
			}
			return 1
		}
		x, y = (1-f32.Abs(y))*sign(x), (1-f32.Abs(x))*sign(y)
	}
	word := func(v float32) uint32 { return uint32((v*0.5+0.5)*65535 + 0.5) }
	return word(x) | word(y)<<16
}
