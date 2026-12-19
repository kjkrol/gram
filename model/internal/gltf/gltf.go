// Package gltf reads the meshes of a glTF 2.0 file, one .glb or a .gltf with what it keeps
// beside itself: its default scene's triangles in the file's own frame, with the colours, the
// images and the surfaces of their materials, and what moves them: its skins, its nodes and
// its animations.
package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the formats a glTF's images come in
	_ "image/png"
	"math"
	"net/url"
	"strings"
)

// Mesh is a file's triangles, three Indices each into its Vertices, and the Images their
// vertices are painted from, each with what its Surfaces say of it beside its colours. A file
// with skins or animations moves them (Clips, Pose).
type Mesh struct {
	Vertices []Vertex
	Indices  []uint32
	Images   []image.Image
	Surfaces []Surface
	// Materials are the names of the file's materials, as a vertex's Material numbers them.
	Materials []string
	// Rests are the points the file rests on the ground by, and Hung its part let down on a
	// hinge till it rests too, nil of a file with none.
	Rests [][3]float32
	Hung  *Hung
	// Plan is what the file says of its inside, empty of a file that says nothing.
	Plan Plan
	rig  *rig
}

// Surface is what a surface painted from an image is beside its colours, nil what it has none
// of: the Normal map its ways out are bent by, Bend times as far; how Rough it is by the green
// and of what metal by the blue of an image, shares of what its vertices' Gloss leaves rough
// and of their Metal; and the Glow it shines with of itself, GlowBy times as bright.
type Surface struct {
	Normal image.Image
	Bend   float32
	Rough  image.Image
	Glow   image.Image
	GlowBy [3]float32
}

// Plain is whether the surface is its image's colours alone.
func (s Surface) Plain() bool { return s.Normal == nil && s.Rough == nil && s.Glow == nil }

// Vertex is a corner of a triangle in the file's frame, metres, y up and its front toward z:
// where it lies, the way Out of the surface there, its Colour, straight, and where on the
// Image of that number its paint is read, none at -1, by the nearest pixel where Nearest and
// blended between pixels where not. One that Emits shines of itself, and one with a Cut is
// left out where its alpha falls under it; it has that Gloss, none matt and 1 a mirror, and is
// of Metal by that share. It hangs on up to four Joints by its Weights, which
// sum to one, or on none where they are all zero: a pose moves it as each joint is put
// (Mesh.Pose), by the joint's weight. A vertex bound in another pose than the file's own is
// moved off the file's own. It is of the file's Material of that number, none at -1, and
// Marked where whatever draws it paints that material a colour of its own. It is Hung where it
// is of the file's part let down on a hinge (Mesh.Hung).
type Vertex struct {
	At       [3]float32
	Out      [3]float32
	UV       [2]float32
	Colour   [4]float32
	Image    int
	Nearest  bool
	Emits    bool
	Cut      float32
	Gloss    float32
	Metal    float32
	Joints   [4]uint8
	Weights  [4]float32
	Material int
	Marked   bool
	Hung     bool
	// Glazed, it is of a pane: left out where the mesh is drawn open, painted where it is not.
	Glazed bool
	// Room is the number, from 1, of the room of the file's plan its node hangs on, at any
	// depth: of that room wherever it lies; 0 of a node hung on none.
	Room int
}

const (
	magic     = 0x46546C67
	chunkJSON = 0x4E4F534A
	chunkBIN  = 0x004E4942
)

type document struct {
	Scene      *int `json:"scene"`
	Scenes     []struct{ Nodes []int }
	Nodes      []node
	Meshes     []struct{ Primitives []primitive }
	Materials  []material
	Textures   []struct{ Source, Sampler *int }
	Samplers   []struct{ MagFilter int }
	Images     []picture
	Accessors  []accessor
	Skins      []skin
	Animations []animation
	BufferView []bufferView `json:"bufferViews"`
	Buffers    []struct {
		URI        string `json:"uri"`
		ByteLength int
	}
	Required []string `json:"extensionsRequired"`
}

type node struct {
	Name        string
	Children    []int
	Mesh        *int
	Skin        *int
	Matrix      []float64
	Translation []float64
	Rotation    []float64
	Scale       []float64
}

type primitive struct {
	Attributes map[string]int
	Indices    *int
	Material   *int
	Mode       *int
}

type textureRef struct {
	Index    int
	TexCoord int `json:"texCoord"`
	// how far a normal map bends
	Scale      *float64
	Extensions struct {
		Transform *struct {
			Offset   []float64
			Rotation float64
			Scale    []float64
			TexCoord *int `json:"texCoord"`
		} `json:"KHR_texture_transform"`
	}
}

type material struct {
	Name string
	PBR  *struct {
		BaseColorFactor          []float64   `json:"baseColorFactor"`
		BaseColorTexture         *textureRef `json:"baseColorTexture"`
		MetallicFactor           *float64    `json:"metallicFactor"`
		RoughnessFactor          *float64    `json:"roughnessFactor"`
		MetallicRoughnessTexture *textureRef `json:"metallicRoughnessTexture"`
	} `json:"pbrMetallicRoughness"`
	NormalTexture   *textureRef `json:"normalTexture"`
	EmissiveTexture *textureRef `json:"emissiveTexture"`
	EmissiveFactor  []float64   `json:"emissiveFactor"`
	AlphaMode       string      `json:"alphaMode"`
	AlphaCutoff     *float64    `json:"alphaCutoff"`
	Extensions      struct {
		Strength *struct {
			By *float64 `json:"emissiveStrength"`
		} `json:"KHR_materials_emissive_strength"`
	}
}

type picture struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
}

type accessor struct {
	BufferView    *int `json:"bufferView"`
	ByteOffset    int
	ComponentType int
	Normalized    bool
	Count         int
	Type          string
	Sparse        json.RawMessage
}

type bufferView struct {
	Buffer     int
	ByteOffset int
	ByteLength int
	ByteStride int
}

type reader struct {
	doc  document
	bufs [][]byte
	out  Mesh
	// what the file keeps beside itself, by the name it gives; nil of a file read alone
	file func(uri string) ([]byte, error)
	// a document's images as read, and the sets of them the materials paint from, where each
	// lies among the mesh's
	pictures map[int]image.Image
	sets     map[set]int
	// what each node hangs on and where it lies as the file is made, and the node hung on a
	// hinge, none at -1
	hangs []int
	rest  []mat4
	hinge int
	// the number, from 1, of the plan's room each node drawn in nothing told as one is
	rooms map[int]int
	// of a file that moves: its rig, which nodes a clip or a hinge moves and the joints made so
	// far, by skin and its joint or by node
	rig     *rig
	moving  []bool
	jointed map[[2]int]uint8
}

// the extensions a file may need and be read
var read = map[string]bool{
	"KHR_texture_transform":           true,
	"KHR_materials_emissive_strength": true,
}

// Read is the mesh of the file data holds, a .glb or a .gltf's JSON; file gives what the file
// keeps beside itself by the name it gives, nil for a file whole in data.
func Read(data []byte, file func(uri string) ([]byte, error)) (*Mesh, error) {
	r := &reader{file: file, pictures: map[int]image.Image{}, sets: map[set]int{}}
	if err := r.open(data); err != nil {
		return nil, err
	}
	var unread []string
	for _, name := range r.doc.Required {
		if !read[name] {
			unread = append(unread, name)
		}
	}
	if len(unread) > 0 {
		return nil, fmt.Errorf("gltf: the file needs %s, which is not read",
			strings.Join(unread, ", "))
	}
	roots, err := r.roots()
	if err != nil {
		return nil, err
	}
	if err := r.places(); err != nil {
		return nil, err
	}
	if err := r.rests(); err != nil {
		return nil, err
	}
	if err := r.plan(); err != nil {
		return nil, err
	}
	if len(r.doc.Skins) > 0 || len(r.doc.Animations) > 0 || r.hinge >= 0 {
		if err := r.rigged(); err != nil {
			return nil, err
		}
	}
	seen := make([]bool, len(r.doc.Nodes))
	for _, n := range roots {
		if err := r.walk(n, identity(), seen); err != nil {
			return nil, err
		}
	}
	for _, m := range r.doc.Materials {
		r.out.Materials = append(r.out.Materials, m.Name)
	}
	if len(r.out.Indices) == 0 {
		return nil, errors.New("gltf: the file's scene holds no triangle")
	}
	if r.rig != nil && len(r.rig.joints) > 0 {
		r.out.rig = r.rig
	}
	return &r.out, nil
}

// places works out what each node hangs on and where it lies as the file is made
func (r *reader) places() error {
	parents, err := r.parents()
	if err != nil {
		return err
	}
	local := make([]mat4, len(r.doc.Nodes))
	for i, n := range r.doc.Nodes {
		if local[i], err = n.matrix(); err != nil {
			return fmt.Errorf("gltf: the node %d: %w", i, err)
		}
	}
	r.hangs, r.rest = parents, make([]mat4, len(local))
	for i := range local {
		m := local[i]
		for p, hops := parents[i], 0; p >= 0; p, hops = parents[p], hops+1 {
			if hops > len(local) {
				return fmt.Errorf("gltf: the node %d hangs on itself", i)
			}
			m = local[p].mul(m)
		}
		r.rest[i] = m
	}
	return nil
}

// rigged readies the reading of a file that moves: which of its nodes a clip or a hinge moves,
// and its clips
func (r *reader) rigged() error {
	r.rig = &rig{nodes: r.doc.Nodes, parents: r.hangs, hinge: r.hinge}
	if h := r.out.Hung; h != nil {
		r.rig.pivot, r.rig.axis = h.pivot()
	}
	r.jointed = map[[2]int]uint8{}
	r.moving = r.moves(r.hangs)
	return r.clips()
}

func (r *reader) open(data []byte) error {
	if len(data) < 20 || binary.LittleEndian.Uint32(data) != magic {
		if err := json.Unmarshal(data, &r.doc); err != nil {
			return errors.New("gltf: neither a .glb, which begins with glTF, nor a .gltf")
		}
		return r.buffers(nil)
	}
	if v := binary.LittleEndian.Uint32(data[4:]); v != 2 {
		return fmt.Errorf("gltf: a .glb of version %d, 2 is read", v)
	}
	if n := int(binary.LittleEndian.Uint32(data[8:])); n < len(data) {
		data = data[:n]
	}
	var doc, bin []byte
	for at := 12; at+8 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[at:]))
		kind := binary.LittleEndian.Uint32(data[at+4:])
		at += 8
		if n < 0 || at+n > len(data) {
			return errors.New("gltf: a chunk runs past the file's end")
		}
		switch kind {
		case chunkJSON:
			doc = data[at : at+n]
		case chunkBIN:
			if bin == nil {
				bin = data[at : at+n]
			}
		}
		at += n + (4-n%4)%4
	}
	if doc == nil {
		return errors.New("gltf: the .glb holds no JSON")
	}
	if err := json.Unmarshal(doc, &r.doc); err != nil {
		return fmt.Errorf("gltf: its JSON: %w", err)
	}
	return r.buffers(bin)
}

// buffers reads the file's buffers: bin the one a .glb holds, the others by their names
func (r *reader) buffers(bin []byte) error {
	r.bufs = make([][]byte, max(len(r.doc.Buffers), 1))
	r.bufs[0] = bin
	for i, b := range r.doc.Buffers {
		if b.URI == "" {
			if i > 0 || bin == nil {
				return fmt.Errorf("gltf: the buffer %d has neither data nor a name", i)
			}
			continue
		}
		data, err := r.kept(b.URI)
		if err != nil {
			return fmt.Errorf("gltf: the buffer %d: %w", i, err)
		}
		r.bufs[i] = data
	}
	return nil
}

// kept is what the file keeps under uri: in the name itself, or beside the file
func (r *reader) kept(uri string) ([]byte, error) {
	if strings.HasPrefix(uri, "data:") {
		_, coded, found := strings.Cut(uri, ";base64,")
		if !found {
			return nil, errors.New("its data is not base64")
		}
		return base64.StdEncoding.DecodeString(coded)
	}
	if r.file == nil {
		return nil, fmt.Errorf("%q is kept beside the file: read the file from its folder, "+
			"or export one file", uri)
	}
	name, err := url.PathUnescape(uri)
	if err != nil {
		return nil, fmt.Errorf("the name %q: %w", uri, err)
	}
	return r.file(name)
}

func (r *reader) roots() ([]int, error) {
	at := 0
	if r.doc.Scene != nil {
		at = *r.doc.Scene
	}
	if at >= 0 && at < len(r.doc.Scenes) {
		return r.doc.Scenes[at].Nodes, nil
	}
	if len(r.doc.Scenes) > 0 {
		return nil, fmt.Errorf("gltf: the scene %d of %d", at, len(r.doc.Scenes))
	}
	child := make([]bool, len(r.doc.Nodes))
	for _, n := range r.doc.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(child) {
				child[c] = true
			}
		}
	}
	var roots []int
	for i, c := range child {
		if !c {
			roots = append(roots, i)
		}
	}
	return roots, nil
}

func (r *reader) walk(at int, parent mat4, seen []bool) error {
	if at < 0 || at >= len(r.doc.Nodes) {
		return fmt.Errorf("gltf: the node %d of %d", at, len(r.doc.Nodes))
	}
	if seen[at] {
		return fmt.Errorf("gltf: the node %d is reached twice", at)
	}
	seen[at] = true
	n := r.doc.Nodes[at]
	local, err := n.matrix()
	if err != nil {
		return fmt.Errorf("gltf: the node %d: %w", at, err)
	}
	m := parent.mul(local)
	if n.Mesh != nil {
		if *n.Mesh < 0 || *n.Mesh >= len(r.doc.Meshes) {
			return fmt.Errorf("gltf: the mesh %d of %d", *n.Mesh, len(r.doc.Meshes))
		}
		for k, p := range r.doc.Meshes[*n.Mesh].Primitives {
			if err := r.primitive(p, m, at); err != nil {
				return fmt.Errorf("gltf: the mesh %d, primitive %d: %w", *n.Mesh, k, err)
			}
		}
	}
	for _, c := range n.Children {
		if err := r.walk(c, m, seen); err != nil {
			return err
		}
	}
	return nil
}

// the modes of a primitive that are triangles
const (
	triangles = 4
	strip     = 5
	fan       = 6
)

// bound is how the vertices of a primitive hang on the file's joints: each vertex's joints and
// weights and, of each joint of its skin, where it puts a vertex as the file is made
type bound struct {
	joints  []float64
	weights []float32
	nodes   []int
	inverse []mat4
	rest    []mat4
	skin    int
}

// skin is how the primitive p of the node at hangs on that node's skin, nothing where it has
// none
func (r *reader) skin(p primitive, at, count int) (*bound, error) {
	n := r.doc.Nodes[at]
	ja, hasJ := p.Attributes["JOINTS_0"]
	wa, hasW := p.Attributes["WEIGHTS_0"]
	if r.rig == nil || n.Skin == nil || !hasJ || !hasW {
		return nil, nil
	}
	b := &bound{skin: *n.Skin}
	var err error
	if b.nodes, b.inverse, err = r.skinned(*n.Skin); err != nil {
		return nil, err
	}
	if b.joints, _, err = r.numbers(ja, 4, false); err != nil {
		return nil, fmt.Errorf("JOINTS_0: %w", err)
	}
	if b.weights, _, err = r.floats(wa, 4); err != nil {
		return nil, fmt.Errorf("WEIGHTS_0: %w", err)
	}
	if len(b.joints) != 4*count || len(b.weights) != 4*count {
		return nil, errors.New("its attributes count different vertices")
	}
	b.rest = make([]mat4, len(b.nodes))
	for k, node := range b.nodes {
		b.rest[k] = r.rest[node].mul(b.inverse[k])
	}
	return b, nil
}

// hung is the vertex i of what b binds: v where its joints put it as the file is made, hanging
// on them by its weights; false where it hangs on none
func (r *reader) hung(b *bound, i int, v *Vertex, at, out [3]float32) (bool, error) {
	var sum float32
	for k := range 4 {
		j := int(b.joints[4*i+k])
		if w := b.weights[4*i+k]; w > 0 {
			if j < 0 || j >= len(b.nodes) {
				return false, fmt.Errorf("the joint %d of %d", j, len(b.nodes))
			}
			sum += w
		}
	}
	if sum <= 0 {
		return false, nil
	}
	v.At, v.Out = [3]float32{}, [3]float32{}
	for k := range 4 {
		w := b.weights[4*i+k] / sum
		if w <= 0 {
			continue
		}
		j := int(b.joints[4*i+k])
		undo, err := b.rest[j].inverse()
		if err != nil {
			return false, err
		}
		joint, err := r.jointOf([2]int{b.skin + 1, j}, b.nodes[j], b.inverse[j].mul(undo))
		if err != nil {
			return false, err
		}
		v.Joints[k], v.Weights[k] = joint, w
		p, n := b.rest[j].point(at), b.rest[j].normal().turn(out)
		for c := range 3 {
			v.At[c] += w * p[c]
			v.Out[c] += w * n[c]
		}
	}
	v.Out = unit(v.Out)
	return true, nil
}

func (r *reader) primitive(p primitive, m mat4, node int) error {
	mode := triangles
	if p.Mode != nil {
		mode = *p.Mode
	}
	if mode < triangles || mode > fan {
		return fmt.Errorf("points and lines (mode %d) are not read: export faces alone", mode)
	}
	places, ok := p.Attributes["POSITION"]
	if !ok {
		return errors.New("it has no POSITION")
	}
	at, _, err := r.floats(places, 3)
	if err != nil {
		return fmt.Errorf("POSITION: %w", err)
	}
	count := len(at) / 3
	mat, err := r.material(p.Material)
	if err != nil {
		return err
	}
	of := -1
	if p.Material != nil {
		of = *p.Material
	}
	var outs, uvs, colours []float32
	colourWide := 0
	if a, ok := p.Attributes["NORMAL"]; ok {
		if outs, _, err = r.floats(a, 3); err != nil {
			return fmt.Errorf("NORMAL: %w", err)
		}
	}
	if a, ok := p.Attributes[fmt.Sprintf("TEXCOORD_%d", mat.coord)]; ok && mat.image >= 0 {
		if uvs, _, err = r.floats(a, 2); err != nil {
			return fmt.Errorf("TEXCOORD: %w", err)
		}
		if mat.laid != (laid{}) {
			for i := 0; i+1 < len(uvs); i += 2 {
				uvs[i], uvs[i+1] = mat.laid.at(uvs[i], uvs[i+1])
			}
		}
	}
	if a, ok := p.Attributes["COLOR_0"]; ok {
		if colours, colourWide, err = r.floats(a, 0); err != nil {
			return fmt.Errorf("COLOR_0: %w", err)
		}
		if colourWide != 3 && colourWide != 4 {
			return fmt.Errorf("COLOR_0 of %d numbers a vertex", colourWide)
		}
	}
	if len(outs) != 0 && len(outs) != 3*count || len(uvs) != 0 && len(uvs) != 2*count ||
		len(colours) != 0 && len(colours) != colourWide*count {
		return errors.New("its attributes count different vertices")
	}
	indices, err := r.indices(p.Indices, count, mode)
	if err != nil {
		return err
	}
	image := mat.image
	if uvs == nil {
		image = -1
	}
	skin, err := r.skin(p, node, count)
	if err != nil {
		return err
	}
	// what hangs on no skin hangs on its node whole, where a clip moves it
	var own uint8
	moves := r.rig != nil && r.moving[node]
	if moves {
		undo, err := m.inverse()
		if err != nil {
			return err
		}
		if own, err = r.jointOf([2]int{0, node}, node, undo); err != nil {
			return err
		}
	}
	normal := m.normal()
	room := r.roomOf(node)
	first := uint32(len(r.out.Vertices))
	for i := range count {
		raw := [3]float32{at[3*i], at[3*i+1], at[3*i+2]}
		v := Vertex{
			At:       m.point(raw),
			Colour:   mat.colour,
			Image:    image,
			Nearest:  mat.nearest,
			Emits:    mat.emits,
			Cut:      mat.cut,
			Gloss:    1 - mat.rough,
			Metal:    mat.metal,
			Material: of,
			Hung:     r.hinge >= 0 && r.under(node, r.hinge),
			Room:     room,
		}
		var out [3]float32
		if outs != nil {
			out = [3]float32{outs[3*i], outs[3*i+1], outs[3*i+2]}
			v.Out = unit(normal.turn(out))
		}
		hangs := false
		if skin != nil {
			if hangs, err = r.hung(skin, i, &v, raw, out); err != nil {
				return err
			}
			if hangs && outs == nil {
				v.Out = [3]float32{}
			}
		}
		if !hangs && moves {
			v.Joints[0], v.Weights[0] = own, 1
		}
		if uvs != nil {
			v.UV = [2]float32{uvs[2*i], uvs[2*i+1]}
		}
		for k := 0; k < colourWide; k++ {
			v.Colour[k] *= colours[colourWide*i+k]
		}
		r.out.Vertices = append(r.out.Vertices, v)
	}
	if outs != nil {
		for _, i := range indices {
			r.out.Indices = append(r.out.Indices, first+i)
		}
		return nil
	}
	// without normals a triangle is flat: its corners are its own, facing the way it winds
	for t := 0; t+2 < len(indices); t += 3 {
		a := r.out.Vertices[first+indices[t]]
		b := r.out.Vertices[first+indices[t+1]]
		c := r.out.Vertices[first+indices[t+2]]
		out := unit(cross(sub(b.At, a.At), sub(c.At, a.At)))
		for _, v := range []Vertex{a, b, c} {
			v.Out = out
			r.out.Indices = append(r.out.Indices, uint32(len(r.out.Vertices)))
			r.out.Vertices = append(r.out.Vertices, v)
		}
	}
	return nil
}

func (r *reader) indices(a *int, count, mode int) ([]uint32, error) {
	var in []uint32
	if a == nil {
		in = make([]uint32, count)
		for i := range in {
			in[i] = uint32(i)
		}
	} else {
		f, _, err := r.numbers(*a, 1, false)
		if err != nil {
			return nil, fmt.Errorf("indices: %w", err)
		}
		in = make([]uint32, len(f))
		for i, v := range f {
			if v < 0 || int(v) >= count {
				return nil, fmt.Errorf("the index %v of %d vertices", v, count)
			}
			in[i] = uint32(v)
		}
	}
	if mode == triangles {
		return in[:len(in)/3*3], nil
	}
	var out []uint32
	for i := 2; i < len(in); i++ {
		switch {
		case mode == fan:
			out = append(out, in[0], in[i-1], in[i])
		case i%2 == 0:
			out = append(out, in[i-2], in[i-1], in[i])
		default:
			out = append(out, in[i-1], in[i-2], in[i])
		}
	}
	return out, nil
}

type paint struct {
	colour  [4]float32
	image   int
	coord   int
	laid    laid
	nearest bool
	emits   bool
	cut     float32
	rough   float32
	metal   float32
}

// laid is where a material's images lie over its vertices' own places on them
// (KHR_texture_transform): the zero value as the vertices say
type laid struct {
	lin [2][2]float32
	off [2]float32
}

func (p laid) at(u, v float32) (float32, float32) {
	return p.lin[0][0]*u + p.lin[0][1]*v + p.off[0], p.lin[1][0]*u + p.lin[1][1]*v + p.off[1]
}

// lies is the vertices' places a texture reads and where it lies over them
func (t *textureRef) lies() (int, laid) {
	coord := t.TexCoord
	tr := t.Extensions.Transform
	if tr == nil {
		return coord, laid{}
	}
	if tr.TexCoord != nil {
		coord = *tr.TexCoord
	}
	sx, sy := float32(1), float32(1)
	if len(tr.Scale) == 2 {
		sx, sy = float32(tr.Scale[0]), float32(tr.Scale[1])
	}
	sin, cos := math.Sincos(tr.Rotation)
	p := laid{lin: [2][2]float32{
		{float32(cos) * sx, float32(sin) * sy},
		{-float32(sin) * sx, float32(cos) * sy},
	}}
	if len(tr.Offset) == 2 {
		p.off = [2]float32{float32(tr.Offset[0]), float32(tr.Offset[1])}
	}
	if p == (laid{lin: [2][2]float32{{1, 0}, {0, 1}}}) {
		return coord, laid{}
	}
	return coord, p
}

// set is the images a material paints from, each a document's image or -1, with how far its
// normal map bends and how bright its glow is
type set struct {
	colour, normal, rough, glow int
	bend                        float32
	glowBy                      [3]float32
}

// the filter of a sampler that reads the nearest pixel
const nearestFilter = 9728

func (r *reader) material(at *int) (paint, error) {
	p := paint{colour: [4]float32{1, 1, 1, 1}, image: -1, rough: 1}
	if at == nil {
		return p, nil
	}
	if *at < 0 || *at >= len(r.doc.Materials) {
		return p, fmt.Errorf("the material %d of %d", *at, len(r.doc.Materials))
	}
	m := r.doc.Materials[*at]
	p.metal = 1
	refs := [4]*textureRef{nil, m.NormalTexture, nil, m.EmissiveTexture}
	if pbr := m.PBR; pbr != nil {
		if len(pbr.BaseColorFactor) == 4 {
			for k, v := range pbr.BaseColorFactor {
				p.colour[k] = float32(v)
			}
		}
		if pbr.RoughnessFactor != nil {
			p.rough = float32(min(max(*pbr.RoughnessFactor, 0), 1))
		}
		if pbr.MetallicFactor != nil {
			p.metal = float32(min(max(*pbr.MetallicFactor, 0), 1))
		}
		refs[0], refs[2] = pbr.BaseColorTexture, pbr.MetallicRoughnessTexture
	}
	switch m.AlphaMode {
	case "MASK":
		p.cut = 0.5
		if m.AlphaCutoff != nil {
			p.cut = float32(*m.AlphaCutoff)
		}
	case "BLEND":
		p.cut = 0.5
	}
	key := set{colour: -1, normal: -1, rough: -1, glow: -1}
	srcs := [4]*int{&key.colour, &key.normal, &key.rough, &key.glow}
	first := true
	for k, t := range refs {
		if t == nil {
			continue
		}
		src, err := r.source(t.Index)
		if err != nil {
			return p, fmt.Errorf("the material %q: %w", m.Name, err)
		}
		*srcs[k] = src
		coord, lies := t.lies()
		if !first && (coord != p.coord || lies != p.laid) {
			return p, fmt.Errorf("the material %q: its images lie differently over it "+
				"(texCoord, KHR_texture_transform), one way a material is read", m.Name)
		}
		p.coord, p.laid = coord, lies
		if s := r.doc.Textures[t.Index].Sampler; first && s != nil && *s >= 0 &&
			*s < len(r.doc.Samplers) {
			p.nearest = r.doc.Samplers[*s].MagFilter == nearestFilter
		}
		first = false
	}
	if key.normal >= 0 {
		key.bend = 1
		if m.NormalTexture.Scale != nil {
			key.bend = float32(*m.NormalTexture.Scale)
		}
	}
	by := 1.0
	if s := m.Extensions.Strength; s != nil && s.By != nil {
		by = *s.By
	}
	for k, v := range m.EmissiveFactor {
		if key.glow < 0 {
			p.emits = p.emits || v > 0
		} else if k < 3 {
			key.glowBy[k] = float32(min(max(v*by, 0), 1))
		}
	}
	if first {
		return p, nil
	}
	var err error
	if p.image, err = r.set(key); err != nil {
		return p, fmt.Errorf("the material %q: %w", m.Name, err)
	}
	return p, nil
}

// set is where the images of key lie among the mesh's, read the first time they are asked for
func (r *reader) set(key set) (int, error) {
	if kept, ok := r.sets[key]; ok {
		return kept, nil
	}
	var colour image.Image
	var s Surface
	for _, of := range []struct {
		src int
		to  *image.Image
	}{{key.colour, &colour}, {key.normal, &s.Normal}, {key.rough, &s.Rough}, {key.glow, &s.Glow}} {
		if of.src < 0 {
			continue
		}
		img, err := r.picture(of.src)
		if err != nil {
			return -1, err
		}
		*of.to = img
	}
	if key.colour < 0 {
		colour = white(s)
	}
	s.Bend, s.GlowBy = key.bend, key.glowBy
	r.sets[key] = len(r.out.Images)
	r.out.Images = append(r.out.Images, colour)
	r.out.Surfaces = append(r.out.Surfaces, s)
	return r.sets[key], nil
}

// white is a white image as large as the largest of s's
func white(s Surface) image.Image {
	var size image.Point
	for _, img := range []image.Image{s.Normal, s.Rough, s.Glow} {
		if img != nil {
			size.X, size.Y = max(size.X, img.Bounds().Dx()), max(size.Y, img.Bounds().Dy())
		}
	}
	out := image.NewNRGBA(image.Rectangle{Max: size})
	for i := range out.Pix {
		out.Pix[i] = 255
	}
	return out
}

// source is the document's image the texture at reads
func (r *reader) source(at int) (int, error) {
	if at < 0 || at >= len(r.doc.Textures) || r.doc.Textures[at].Source == nil {
		return -1, fmt.Errorf("the texture %d has no image read here", at)
	}
	src := *r.doc.Textures[at].Source
	if src < 0 || src >= len(r.doc.Images) {
		return -1, fmt.Errorf("the image %d of %d", src, len(r.doc.Images))
	}
	return src, nil
}

func (r *reader) picture(src int) (image.Image, error) {
	if kept, ok := r.pictures[src]; ok {
		return kept, nil
	}
	var raw []byte
	var err error
	if pic := r.doc.Images[src]; pic.BufferView != nil {
		raw, err = r.view(*pic.BufferView)
	} else {
		raw, err = r.kept(pic.URI)
	}
	if err != nil {
		return nil, fmt.Errorf("the image %d: %w", src, err)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("the image %d, PNG and JPEG are read: %w", src, err)
	}
	r.pictures[src] = img
	return img, nil
}

func (r *reader) view(at int) ([]byte, error) {
	if at < 0 || at >= len(r.doc.BufferView) {
		return nil, fmt.Errorf("the buffer view %d of %d", at, len(r.doc.BufferView))
	}
	v := r.doc.BufferView[at]
	if v.Buffer < 0 || v.Buffer >= len(r.bufs) || v.ByteOffset < 0 || v.ByteLength < 0 ||
		v.ByteOffset+v.ByteLength > len(r.bufs[v.Buffer]) {
		return nil, fmt.Errorf("the buffer view %d runs past the file's data", at)
	}
	return r.bufs[v.Buffer][v.ByteOffset : v.ByteOffset+v.ByteLength], nil
}

var wides = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}

// the bytes of a number of each component type
var sizes = map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}

// floats are the accessor's numbers, wide a vertex, whole numbers as shares of one where
// the accessor says they are; wide 0 takes whatever it has.
func (r *reader) floats(at, wide int) ([]float32, int, error) {
	in, has, err := r.numbers(at, wide, true)
	out := make([]float32, len(in))
	for i, v := range in {
		out[i] = float32(v)
	}
	return out, has, err
}

func (r *reader) numbers(at, wide int, shares bool) ([]float64, int, error) {
	if at < 0 || at >= len(r.doc.Accessors) {
		return nil, 0, fmt.Errorf("the accessor %d of %d", at, len(r.doc.Accessors))
	}
	a := r.doc.Accessors[at]
	if len(a.Sparse) > 0 {
		return nil, 0, errors.New("a sparse accessor is not read")
	}
	has, ok := wides[a.Type]
	if !ok || wide != 0 && has != wide {
		return nil, 0, fmt.Errorf("it is %s, %d numbers a vertex are needed", a.Type, wide)
	}
	size, ok := sizes[a.ComponentType]
	if !ok {
		return nil, 0, fmt.Errorf("numbers of the type %d", a.ComponentType)
	}
	out := make([]float64, has*a.Count)
	if a.BufferView == nil {
		return out, has, nil
	}
	view, err := r.view(*a.BufferView)
	if err != nil {
		return nil, 0, err
	}
	stride := r.doc.BufferView[*a.BufferView].ByteStride
	if stride == 0 {
		stride = has * size
	}
	if a.Count > 0 && a.ByteOffset+(a.Count-1)*stride+has*size > len(view) {
		return nil, 0, errors.New("it runs past its buffer view")
	}
	for i := range a.Count {
		for k := range has {
			b := view[a.ByteOffset+i*stride+k*size:]
			var v float64
			switch a.ComponentType {
			case 5120:
				v = float64(int8(b[0]))
				if shares && a.Normalized {
					v = max(v/127, -1)
				}
			case 5121:
				v = float64(b[0])
				if shares && a.Normalized {
					v /= 255
				}
			case 5122:
				v = float64(int16(binary.LittleEndian.Uint16(b)))
				if shares && a.Normalized {
					v = max(v/32767, -1)
				}
			case 5123:
				v = float64(binary.LittleEndian.Uint16(b))
				if shares && a.Normalized {
					v /= 65535
				}
			case 5125:
				v = float64(binary.LittleEndian.Uint32(b))
			case 5126:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
			}
			out[has*i+k] = v
		}
	}
	return out, has, nil
}
