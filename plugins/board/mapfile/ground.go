package mapfile

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"github.com/kjkrol/aabbworld/geom"
	"go.yaml.in/yaml/v3"
)

// Ground is what a tile keeps of its ground drawn ahead: meshes of triangles in the layout a
// GPU draws them in, each over a square of the tile at some levels of a world's ladder.
type Ground struct {
	// Origin is the tile's north-west corner, the level's metres, its vertices' places told
	// from it; Step the metres a step of their heights.
	Origin geom.Vec
	Step   float32
	Meshes []GroundMesh
	// each mesh's stream, read as asked
	streams [][]byte
}

// GroundMesh is the ground over a square drawn at the levels from Finest to Coarsest: three of
// its Vertices a triangle, by their numbers in Indices, a vertex VertexWords words
// (PackVertex). Base is the height, in steps, its vertices' own are told from.
type GroundMesh struct {
	Square           geom.AABB
	Finest, Coarsest uint8
	Base             int32
	Vertices         []uint32
	Indices          []uint32
	// the counts the file tells, before the mesh is read
	vertices, indices uint32
}

// GroundVertex is a vertex of a mesh: its place and height, the level's metres, the way up
// off the ground there, its surface's kind, a number of the map maker's, the shade it takes
// (render.Taking), whether it stands on the shore: at zero or below, a corner of a triangle
// with a corner above zero or the sea's point of a pair across a coastline; and whether it lies
// under the ground, a road's floor in a tunnel, where neither the sun nor a cloud reaches.
type GroundVertex struct {
	At     geom.Vec
	Height float32
	// Up at a vertex of a running water's kind tells the way its water runs where the map maker
	// knows it: normalize(w.x/2, w.y/2, 1), w the unit way downstream in the level's plane. A
	// picture takes its level part, where longer than 0.2, as the water's way, and lights the
	// water as level.
	Up    [3]float32
	Kind  uint8
	Takes uint8
	Shore bool
	Under bool
	// Line says the vertex stands on the edge of a line painted on a surface, Up its level way
	// out across the line: a picture draws the edge so far out that the line is never lost
	// between its pixels.
	Line bool
}

// the bits of a vertex's shade byte telling it stands on the shore, that it lies under the
// ground and that it stands on a painted line's edge, ones a render.Taking leaves free
const (
	shoreBit = 1 << 4
	underBit = 1 << 5
	lineBit  = 1 << 6
)

// VertexWords is how many 32-bit words a vertex of a mesh is.
const VertexWords = 3

// PlaceUnit is the metres a vertex's place is told in: to 1/128 m within 64 km of its tile's
// corner.
const PlaceUnit = 1.0 / 128

const (
	groundFile = "ground.bin"
	// the version of ground.bin's layout, and of what the tiles keep of the ground as the
	// manifest says it: format 4 keeps the ground told from afar in steps, a tier each
	meshesFormat = 3
	groundFormat = 4
	placeMost    = 1<<23 - 1
)

var groundMagic = [4]byte{'G', 'R', 'G', 'D'}

// PackVertex is a vertex in a mesh's words, told from a tile's origin, its heights from base
// in steps of step: false where it lies too far from the origin or the base to be told.
func PackVertex(v GroundVertex, origin geom.Vec, base int32, step float32) ([VertexWords]uint32,
	bool) {
	x := math.Round(float64(v.At.X-origin.X) / PlaceUnit)
	y := math.Round(float64(v.At.Y-origin.Y) / PlaceUnit)
	h := int64(math.Round(float64(v.Height)/float64(step))) - int64(base)
	if math.Abs(x) > placeMost || math.Abs(y) > placeMost || h < 0 || h > math.MaxUint16 {
		return [VertexWords]uint32{}, false
	}
	u, w := upOf(v.Up)
	takes := v.Takes
	if v.Shore {
		takes |= shoreBit
	}
	if v.Under {
		takes |= underBit
	}
	if v.Line {
		takes |= lineBit
	}
	return [VertexWords]uint32{
		uint32(int32(x))&0xffffff | uint32(v.Kind)<<24,
		uint32(int32(y))&0xffffff | uint32(takes)<<24,
		uint32(h) | uint32(u)<<16 | uint32(w)<<24,
	}, true
}

// StepOf is a height in steps of step, as PackVertex tells it.
func StepOf(height, step float32) int32 {
	return int32(math.Round(float64(height) / float64(step)))
}

// Vertex is the i-th vertex of a mesh of g.
func (g *Ground) Vertex(m *GroundMesh, i int) GroundVertex {
	w := m.Vertices[VertexWords*i : VertexWords*i+VertexWords]
	// the places' 24 bits signed, by a shift up and back
	x, y := int32(w[0]<<8)>>8, int32(w[1]<<8)>>8
	return GroundVertex{
		At: geom.NewVec(g.Origin.X+float32(float64(x)*PlaceUnit),
			g.Origin.Y+float32(float64(y)*PlaceUnit)),
		Height: float32(float64(int64(m.Base)+int64(w[2]&0xffff)) * float64(g.Step)),
		Up:     upFrom(uint8(w[2]>>16), uint8(w[2]>>24)),
		Kind:   uint8(w[0] >> 24),
		Takes:  uint8(w[1]>>24) &^ (shoreBit | underBit | lineBit),
		Shore:  w[1]>>24&shoreBit != 0,
		Under:  w[1]>>24&underBit != 0,
		Line:   w[1]>>24&lineBit != 0,
	}
}

// upOf is a way up, z no less than zero, on the octahedron unfolded over a square turned by an
// eighth, a byte a side
func upOf(n [3]float32) (uint8, uint8) {
	s := math.Abs(float64(n[0])) + math.Abs(float64(n[1])) + math.Max(float64(n[2]), 0)
	if s == 0 {
		return 128, 128
	}
	px, py := float64(n[0])/s, float64(n[1])/s
	q := func(v float64) uint8 { return uint8(math.Round((v + 1) / 2 * 255)) }
	return q(px + py), q(px - py)
}

func upFrom(u, w uint8) [3]float32 {
	a, b := float64(u)/255*2-1, float64(w)/255*2-1
	px, py := (a+b)/2, (a-b)/2
	z := math.Max(1-math.Abs(px)-math.Abs(py), 0)
	l := math.Sqrt(px*px + py*py + z*z)
	return [3]float32{float32(px / l), float32(py / l), float32(z / l)}
}

func (g *Ground) encode() ([]byte, error) {
	var out bytes.Buffer
	out.Write(groundMagic[:])
	head := []any{uint32(meshesFormat), uint32(len(g.Meshes)), g.Origin.X, g.Origin.Y, g.Step}
	streams := make([][]byte, len(g.Meshes))
	for i := range g.Meshes {
		m := &g.Meshes[i]
		if len(m.Vertices)%VertexWords != 0 || len(m.Indices)%3 != 0 {
			return nil, fmt.Errorf("a mesh of %d words and %d indices", len(m.Vertices),
				len(m.Indices))
		}
		var s bytes.Buffer
		z, err := zlib.NewWriterLevel(&s, zlib.BestCompression)
		if err != nil {
			return nil, err
		}
		if _, err := z.Write(planes(m.Vertices, m.Indices)); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
		streams[i] = s.Bytes()
	}
	w := &writer{w: &out}
	w.put(head...)
	for i, m := range g.Meshes {
		w.put(m.Square.TopLeft.X, m.Square.TopLeft.Y, m.Square.BottomRight.X,
			m.Square.BottomRight.Y, m.Finest, m.Coarsest, uint16(0), m.Base,
			uint32(len(m.Vertices)/VertexWords), uint32(len(m.Indices)), uint32(len(streams[i])))
	}
	for _, s := range streams {
		w.put(s)
	}
	return out.Bytes(), w.err
}

// decodeGround reads a ground's file, its meshes' table alone: each mesh is read by Read
func decodeGround(raw []byte) (*Ground, error) {
	if len(raw) < 24 || !bytes.Equal(raw[:4], groundMagic[:]) {
		return nil, errors.New("no ground's file")
	}
	r := &reader{r: bytes.NewReader(raw[4:])}
	var format, count uint32
	g := &Ground{}
	r.get(&format)
	if r.err == nil && format != meshesFormat {
		return nil, fmt.Errorf("a ground of format %d, where this reader reads %d", format,
			meshesFormat)
	}
	r.get(&count)
	if count > boardMost {
		return nil, fmt.Errorf("a ground of %d meshes", count)
	}
	r.get(&g.Origin.X)
	r.get(&g.Origin.Y)
	r.get(&g.Step)
	at := 24 + 36*int(count)
	g.Meshes = make([]GroundMesh, count)
	g.streams = make([][]byte, count)
	for i := range g.Meshes {
		m := &g.Meshes[i]
		var pad uint16
		var size uint32
		r.get(&m.Square.TopLeft.X)
		r.get(&m.Square.TopLeft.Y)
		r.get(&m.Square.BottomRight.X)
		r.get(&m.Square.BottomRight.Y)
		r.get(&m.Finest)
		r.get(&m.Coarsest)
		r.get(&pad)
		r.get(&m.Base)
		r.get(&m.vertices)
		r.get(&m.indices)
		r.get(&size)
		if r.err != nil {
			return nil, r.err
		}
		if m.vertices > boardMost || m.indices > 3*boardMost || at+int(size) > len(raw) {
			return nil, fmt.Errorf("a mesh of %d vertices, %d indices and %d bytes", m.vertices,
				m.indices, size)
		}
		g.streams[i] = raw[at : at+int(size)]
		at += int(size)
	}
	if r.err != nil {
		return nil, r.err
	}
	if at != len(raw) {
		return nil, fmt.Errorf("a ground of %d bytes past its meshes", len(raw)-at)
	}
	return g, nil
}

// Read reads the i-th mesh's vertices and triangles, as the GPU takes them.
func (g *Ground) Read(i int) error {
	m := &g.Meshes[i]
	z, err := zlib.NewReader(bytes.NewReader(g.streams[i]))
	if err != nil {
		return err
	}
	words := VertexWords*int(m.vertices) + int(m.indices)
	raw := make([]byte, 4*words+1)
	// one byte more than the mesh is: a stream holding more is no mesh's
	n, err := io.ReadFull(z, raw)
	if n != 4*words || err != io.ErrUnexpectedEOF && (n > 0 || err != io.EOF) {
		return fmt.Errorf("a mesh's stream of %d bytes, %d told: %v", n, 4*words, err)
	}
	m.Vertices = make([]uint32, VertexWords*m.vertices)
	m.Indices = make([]uint32, m.indices)
	unplanes(raw[:4*words], m.Vertices, m.Indices)
	for _, v := range m.Indices {
		if v >= m.vertices {
			return fmt.Errorf("a triangle of the vertex %d of %d", v, m.vertices)
		}
	}
	return z.Close()
}

// GroundOf is the ground the tile of a tier at a column and row keeps, its meshes told and
// none read yet (Ground.Read); nil where it keeps none.
func (l *File) GroundOf(tier, col, row int) (*Ground, error) {
	if l.tiles == nil {
		return nil, fmt.Errorf("board: a level in one piece keeps no ground")
	}
	file := l.tiles.file(tileKey{tier, col, row}, groundFile)
	raw, err := fs.ReadFile(l.tiles.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g, err := decodeGround(raw)
	if err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	return g, nil
}

// planes are a mesh's words as the file keeps them: each of a vertex's words and the indices
// a column, each value as its difference from the one before (zigzagged, so a small step back
// is a small number), a column's lowest bytes first and its highest last: what lies alike lies
// together and deflates well
func planes(vertices, indices []uint32) []byte {
	n := len(vertices) / VertexWords
	out := make([]byte, 4*(len(vertices)+len(indices)))
	at := 0
	column := func(count int, get func(int) uint32) {
		var last uint32
		for i := range count {
			v := get(i)
			d := int32(v - last)
			z := uint32(d<<1) ^ uint32(d>>31)
			last = v
			for b := range 4 {
				out[at+b*count+i] = byte(z >> (8 * b))
			}
		}
		at += 4 * count
	}
	for w := range VertexWords {
		column(n, func(i int) uint32 { return vertices[VertexWords*i+w] })
	}
	column(len(indices), func(i int) uint32 { return indices[i] })
	return out
}

// unplanes reads a mesh's words back from what planes made of them
func unplanes(raw []byte, vertices, indices []uint32) {
	n := len(vertices) / VertexWords
	at := 0
	column := func(count int, set func(int, uint32)) {
		var last uint32
		p0, p1, p2, p3 := raw[at:at+count], raw[at+count:at+2*count],
			raw[at+2*count:at+3*count], raw[at+3*count:at+4*count]
		for i := range count {
			z := uint32(p0[i]) | uint32(p1[i])<<8 | uint32(p2[i])<<16 | uint32(p3[i])<<24
			last += z>>1 ^ -(z & 1)
			set(i, last)
		}
		at += 4 * count
	}
	for w := range VertexWords {
		column(n, func(i int, v uint32) { vertices[VertexWords*i+w] = v })
	}
	column(len(indices), func(i int, v uint32) { indices[i] = v })
}

// KeepGround writes a tile's ground into the level in tiles in dir: the tile of a tier at a
// column and row, its folder made where the tile had none (the sea's).
func KeepGround(dir string, tier, col, row int, g *Ground) error {
	data, err := g.encode()
	if err != nil {
		return err
	}
	return keepTileFile(dir, tier, col, row, groundFile, data)
}

func keepTileFile(dir string, tier, col, row int, name string, data []byte) error {
	file := filepath.Join(dir, fmt.Sprint(tier), fmt.Sprintf("%d_%d", col, row), name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// KeepGrounded has the manifest name of the level in tiles in dir say its tiles keep their
// ground, drawn at the tolerances by a level's name, nil those it says already, and told from
// afar in steps, each kept by the tiles of a tier of afar to its tolerance there.
func KeepGrounded(dir, name string, tolerances map[string]float32, afar map[int]float32) error {
	manifest := filepath.Join(dir, filepath.FromSlash(name))
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	if tolerances == nil {
		var said struct {
			Tiles struct {
				Ground *groundPart `yaml:"ground"`
			} `yaml:"tiles"`
		}
		if err := yaml.Unmarshal(raw, &said); err != nil {
			return fmt.Errorf("board: %s: %w", name, err)
		}
		if said.Tiles.Ground == nil {
			return fmt.Errorf("board: %s: its tiles keep no ground to tell from afar", name)
		}
		tolerances = said.Tiles.Ground.Tolerances
	}
	text, err := tilesSaying(raw, "ground", map[string]any{"format": groundFormat,
		"tolerances": tolerances, "afar": afar})
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	return os.WriteFile(manifest, text, 0o644)
}
