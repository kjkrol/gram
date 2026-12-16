// Package gltf reads the meshes of a glTF 2.0 file kept whole in one .glb: its default scene's
// triangles in the file's own frame, with the colours, the images and what shines of their
// materials, and what moves them: its skins, its nodes and its animations.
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
	"strings"
)

// Mesh is a file's triangles, three Indices each into its Vertices, and the Images their
// vertices are painted from. A file with skins or animations moves them (Clips, Pose).
type Mesh struct {
	Vertices []Vertex
	Indices  []uint32
	Images   []image.Image
	rig      *rig
}

// Vertex is a corner of a triangle in the file's frame, metres, y up and its front toward z:
// where it lies, the way Out of the surface there, its Colour, straight, and where on the
// Image of that number its paint is read, none at -1, by the nearest pixel where Nearest and
// blended between pixels where not. One that Emits shines of itself, and one with a Cut is
// left out where its alpha falls under it. It hangs on up to four Joints by its Weights, which
// sum to one, or on none where they are all zero: a pose moves it as each joint is put
// (Mesh.Pose), by the joint's weight. A vertex bound in another pose than the file's own is
// moved off the file's own.
type Vertex struct {
	At      [3]float32
	Out     [3]float32
	UV      [2]float32
	Colour  [4]float32
	Image   int
	Nearest bool
	Emits   bool
	Cut     float32
	Joints  [4]uint8
	Weights [4]float32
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
}

type material struct {
	Name string
	PBR  struct {
		BaseColorFactor  []float64   `json:"baseColorFactor"`
		BaseColorTexture *textureRef `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
	EmissiveFactor []float64 `json:"emissiveFactor"`
	AlphaMode      string    `json:"alphaMode"`
	AlphaCutoff    *float64  `json:"alphaCutoff"`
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
	doc    document
	bin    []byte
	out    Mesh
	images map[int]int // a document's image, where it lies among the mesh's
	// of a file that moves: its rig, where each node lies as the file is made, which nodes a
	// clip moves and the joints made so far, by skin and its joint or by node
	rig     *rig
	rest    []mat4
	moving  []bool
	jointed map[[2]int]uint8
}

// Read is the mesh of the .glb file data holds.
func Read(data []byte) (*Mesh, error) {
	r := &reader{images: map[int]int{}}
	if err := r.open(data); err != nil {
		return nil, err
	}
	if len(r.doc.Required) > 0 {
		return nil, fmt.Errorf("gltf: the file needs %s, which is not read",
			strings.Join(r.doc.Required, ", "))
	}
	roots, err := r.roots()
	if err != nil {
		return nil, err
	}
	if len(r.doc.Skins) > 0 || len(r.doc.Animations) > 0 {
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
	if len(r.out.Indices) == 0 {
		return nil, errors.New("gltf: the file's scene holds no triangle")
	}
	if r.rig != nil && len(r.rig.joints) > 0 {
		r.out.rig = r.rig
	}
	return &r.out, nil
}

// rigged readies the reading of a file that moves: what its nodes hang on, where each lies as
// the file is made, which of them a clip moves, and its clips
func (r *reader) rigged() error {
	parents, err := r.parents()
	if err != nil {
		return err
	}
	r.rig = &rig{nodes: r.doc.Nodes, parents: parents}
	r.jointed = map[[2]int]uint8{}
	r.moving = r.moves(parents)
	local := make([]mat4, len(r.doc.Nodes))
	for i, n := range r.doc.Nodes {
		if local[i], err = n.matrix(); err != nil {
			return fmt.Errorf("gltf: the node %d: %w", i, err)
		}
	}
	r.rest = make([]mat4, len(local))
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
	return r.clips()
}

func (r *reader) open(data []byte) error {
	if len(data) < 20 || binary.LittleEndian.Uint32(data) != magic {
		return errors.New("gltf: no .glb file: it does not begin with glTF")
	}
	if v := binary.LittleEndian.Uint32(data[4:]); v != 2 {
		return fmt.Errorf("gltf: a .glb of version %d, 2 is read", v)
	}
	if n := int(binary.LittleEndian.Uint32(data[8:])); n < len(data) {
		data = data[:n]
	}
	var doc []byte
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
			if r.bin == nil {
				r.bin = data[at : at+n]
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
	for i, b := range r.doc.Buffers {
		if b.URI != "" || i > 0 {
			return errors.New("gltf: a buffer kept outside the .glb is not read: export one file")
		}
	}
	return nil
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
	first := uint32(len(r.out.Vertices))
	for i := range count {
		raw := [3]float32{at[3*i], at[3*i+1], at[3*i+2]}
		v := Vertex{
			At:      m.point(raw),
			Colour:  mat.colour,
			Image:   image,
			Nearest: mat.nearest,
			Emits:   mat.emits,
			Cut:     mat.cut,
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
	nearest bool
	emits   bool
	cut     float32
}

// the filter of a sampler that reads the nearest pixel
const nearestFilter = 9728

func (r *reader) material(at *int) (paint, error) {
	p := paint{colour: [4]float32{1, 1, 1, 1}, image: -1}
	if at == nil {
		return p, nil
	}
	if *at < 0 || *at >= len(r.doc.Materials) {
		return p, fmt.Errorf("the material %d of %d", *at, len(r.doc.Materials))
	}
	m := r.doc.Materials[*at]
	if len(m.PBR.BaseColorFactor) == 4 {
		for k, v := range m.PBR.BaseColorFactor {
			p.colour[k] = float32(v)
		}
	}
	for _, v := range m.EmissiveFactor {
		p.emits = p.emits || v > 0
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
	if t := m.PBR.BaseColorTexture; t != nil {
		image, err := r.texture(t.Index)
		if err != nil {
			return p, fmt.Errorf("the material %q: %w", m.Name, err)
		}
		p.image, p.coord = image, t.TexCoord
		if s := r.doc.Textures[t.Index].Sampler; s != nil && *s >= 0 && *s < len(r.doc.Samplers) {
			p.nearest = r.doc.Samplers[*s].MagFilter == nearestFilter
		}
	}
	return p, nil
}

func (r *reader) texture(at int) (int, error) {
	if at < 0 || at >= len(r.doc.Textures) || r.doc.Textures[at].Source == nil {
		return -1, fmt.Errorf("the texture %d has no image read here", at)
	}
	src := *r.doc.Textures[at].Source
	if kept, ok := r.images[src]; ok {
		return kept, nil
	}
	if src < 0 || src >= len(r.doc.Images) {
		return -1, fmt.Errorf("the image %d of %d", src, len(r.doc.Images))
	}
	var raw []byte
	switch pic := r.doc.Images[src]; {
	case pic.BufferView != nil:
		view, err := r.view(*pic.BufferView)
		if err != nil {
			return -1, err
		}
		raw = view
	case strings.HasPrefix(pic.URI, "data:"):
		_, coded, found := strings.Cut(pic.URI, ";base64,")
		if !found {
			return -1, fmt.Errorf("the image %d's data is not base64", src)
		}
		var err error
		if raw, err = base64.StdEncoding.DecodeString(coded); err != nil {
			return -1, fmt.Errorf("the image %d: %w", src, err)
		}
	default:
		return -1, fmt.Errorf("the image %d is kept outside the .glb: export one file", src)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return -1, fmt.Errorf("the image %d, PNG and JPEG are read: %w", src, err)
	}
	r.images[src] = len(r.out.Images)
	r.out.Images = append(r.out.Images, img)
	return r.images[src], nil
}

func (r *reader) view(at int) ([]byte, error) {
	if at < 0 || at >= len(r.doc.BufferView) {
		return nil, fmt.Errorf("the buffer view %d of %d", at, len(r.doc.BufferView))
	}
	v := r.doc.BufferView[at]
	if v.Buffer != 0 || v.ByteOffset < 0 || v.ByteLength < 0 ||
		v.ByteOffset+v.ByteLength > len(r.bin) {
		return nil, fmt.Errorf("the buffer view %d runs past the file's data", at)
	}
	return r.bin[v.ByteOffset : v.ByteOffset+v.ByteLength], nil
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
