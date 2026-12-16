package model

import (
	"math"
	"testing"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// quads is a mesh of quads, each of four corners running round it as seen from outside, a
// triangle of one whose two corners lie together
func quads(corners ...[4]gltf.Vertex) Mesh {
	var m Mesh
	m.frame.lin = [3][3]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for _, q := range corners {
		n := uint32(len(m.mesh.Vertices))
		m.mesh.Vertices = append(m.mesh.Vertices, q[:]...)
		for _, t := range [2][3]uint32{{0, 1, 2}, {0, 2, 3}} {
			if q[t[0]].At != q[t[1]].At && q[t[1]].At != q[t[2]].At && q[t[2]].At != q[t[0]].At {
				m.mesh.Indices = append(m.mesh.Indices, n+t[0], n+t[1], n+t[2])
			}
		}
	}
	return m
}

// globe is a ball a unit about the origin in segments by rings quads, smooth, of one paint
func globe(segments, rings int) Mesh {
	at := func(s, r int) gltf.Vertex {
		lon := 2 * math.Pi * float64(s%segments) / float64(segments)
		lat := math.Pi * float64(r) / float64(rings)
		p := [3]float32{
			float32(math.Sin(lat) * math.Cos(lon)),
			float32(math.Sin(lat) * math.Sin(lon)),
			float32(math.Cos(lat)),
		}
		switch r {
		case 0:
			p = [3]float32{0, 0, 1}
		case rings:
			p = [3]float32{0, 0, -1}
		}
		return gltf.Vertex{At: p, Out: p, Colour: [4]float32{0, 1, 0, 1}, Image: -1}
	}
	var all [][4]gltf.Vertex
	for r := range rings {
		for s := range segments {
			all = append(all, [4]gltf.Vertex{at(s, r), at(s, r+1), at(s+1, r+1), at(s+1, r)})
		}
	}
	return quads(all...)
}

// plate is a square of n by n quads lying level from -1 to 1, each painted as paint says of
// its middle and from the image 0 at its place
func plate(n int, paint func(x float32) [4]float32) Mesh {
	at := func(i, j int, c [4]float32) gltf.Vertex {
		x, y := 2*float32(i)/float32(n)-1, 2*float32(j)/float32(n)-1
		return gltf.Vertex{
			At:     [3]float32{x, y, 0},
			Out:    [3]float32{0, 0, 1},
			UV:     [2]float32{(x + 1) / 2, (y + 1) / 2},
			Colour: c,
			Image:  0,
		}
	}
	var all [][4]gltf.Vertex
	for j := range n {
		for i := range n {
			c := paint((2*float32(i)+1)/float32(n) - 1)
			all = append(all, [4]gltf.Vertex{at(i, j, c), at(i+1, j, c), at(i+1, j+1, c),
				at(i, j+1, c)})
		}
	}
	return quads(all...)
}

// post is a square post side thick from the level to tall, in rings quads up each side, flat
func post(side, tall float32, rings int) Mesh {
	h := side / 2
	ring := [4][2]float32{{-h, -h}, {h, -h}, {h, h}, {-h, h}}
	corner := func(k, r int, out [3]float32) gltf.Vertex {
		c := ring[k%4]
		return gltf.Vertex{
			At:     [3]float32{c[0], c[1], tall * float32(r) / float32(rings)},
			Out:    out,
			Colour: [4]float32{1, 1, 1, 1},
			Image:  -1,
		}
	}
	outs := [4][3]float32{{0, -1, 0}, {1, 0, 0}, {0, 1, 0}, {-1, 0, 0}}
	var all [][4]gltf.Vertex
	for r := range rings {
		for k := range 4 {
			all = append(all, [4]gltf.Vertex{corner(k, r, outs[k]), corner(k+1, r, outs[k]),
				corner(k+1, r+1, outs[k]), corner(k, r+1, outs[k])})
		}
	}
	down, up := [3]float32{0, 0, -1}, [3]float32{0, 0, 1}
	all = append(all,
		[4]gltf.Vertex{corner(3, 0, down), corner(2, 0, down), corner(1, 0, down),
			corner(0, 0, down)},
		[4]gltf.Vertex{corner(0, rings, up), corner(1, rings, up), corner(2, rings, up),
			corner(3, rings, up)})
	return quads(all...)
}

// open is how many edges of the mesh are not between two triangles exactly, by where their
// ends lie
func open(m Mesh) int {
	type edge [2][3]float32
	count := map[edge]int{}
	less := func(a, b [3]float32) bool {
		for k := range 3 {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	}
	ix := m.mesh.Indices
	for t := 0; t+2 < len(ix); t += 3 {
		for k := range 3 {
			a, b := m.mesh.Vertices[ix[t+k]].At, m.mesh.Vertices[ix[t+(k+1)%3]].At
			if less(b, a) {
				a, b = b, a
			}
			count[edge{a, b}]++
		}
	}
	n := 0
	for _, c := range count {
		if c != 2 {
			n++
		}
	}
	return n
}

// room is the room the mesh holds, its triangles facing out, and covered is the area of its
// triangles whose first corner is is
func room(m Mesh) float64 {
	sum, ix := 0.0, m.mesh.Indices
	for t := 0; t+2 < len(ix); t += 3 {
		a, b, c := wide(m.mesh.Vertices[ix[t]].At), wide(m.mesh.Vertices[ix[t+1]].At),
			wide(m.mesh.Vertices[ix[t+2]].At)
		sum += dot(a, cross(b, c)) / 6
	}
	return sum
}

func covered(m Mesh, is func(gltf.Vertex) bool) float64 {
	sum, ix := 0.0, m.mesh.Indices
	for t := 0; t+2 < len(ix); t += 3 {
		v := m.mesh.Vertices[ix[t]]
		if !is(v) {
			continue
		}
		_, twice := facing(wide(v.At), wide(m.mesh.Vertices[ix[t+1]].At),
			wide(m.mesh.Vertices[ix[t+2]].At))
		sum += twice / 2
	}
	return sum
}

func TestCoarser_ABallOfManyFacesIsFoldedIntoFewWithinItsBoundAndStaysWhole(t *testing.T) {
	ball := globe(32, 16)
	const within = 0.05
	coarse := ball.Coarser(0, within)
	if was, is := ball.Triangles(), coarse.Triangles(); is*2 > was || is < 20 {
		t.Fatalf("%d triangles folded into %d; want under a half and a ball still", was, is)
	}
	if n := open(coarse); n != 0 {
		t.Errorf("%d of its edges are not between two triangles; want it whole", n)
	}
	if was, is := room(ball), room(coarse); is < 0.8*was || is > was {
		t.Errorf("it holds %.3f, the ball %.3f; want a little less", is, was)
	}
	for _, v := range coarse.mesh.Vertices {
		if r := math.Sqrt(dot(wide(v.At), wide(v.At))); math.Abs(r-1) > 1e-5 || v.Out != v.At {
			t.Fatalf("a corner at %v, %v off the middle, its way out %v; want it where a "+
				"corner of the ball was, its way out with it", v.At, r, v.Out)
		}
	}
	ix := coarse.mesh.Indices
	for i := 0; i+2 < len(ix); i += 3 {
		a, b, c := wide(coarse.mesh.Vertices[ix[i]].At), wide(coarse.mesh.Vertices[ix[i+1]].At),
			wide(coarse.mesh.Vertices[ix[i+2]].At)
		n, _ := facing(a, b, c)
		if off := 1 - dot(n, a); off > 4*within || dot(n, a) <= 0 {
			t.Fatalf("a face lies %.3f inside the ball; want within a few of %v", off, within)
		}
	}
	if half := ball.Coarser(0.5, 1); half.Triangles() < ball.Triangles()/2 {
		t.Errorf("told to keep half, %d of %d triangles are left", half.Triangles(),
			ball.Triangles())
	}
	if same := ball.Coarser(0, 0); same.Triangles() != ball.Triangles() {
		t.Errorf("within nothing, %d of %d triangles are left; want all", same.Triangles(),
			ball.Triangles())
	}
}

func TestCoarser_AThinPartStaysASolidAsTallAsItWas(t *testing.T) {
	thin := post(0.1, 2, 8)
	coarse := thin.Coarser(0, 0.5)
	if was, is := thin.Triangles(), coarse.Triangles(); is >= was || is < 4 {
		t.Fatalf("%d triangles folded into %d; want fewer, and a solid has four", was, is)
	}
	if n := open(coarse); n != 0 {
		t.Errorf("%d of its edges are not between two triangles; want it whole", n)
	}
	if was, is := room(thin), room(coarse); is < was/8 {
		t.Errorf("it holds %.4f of the post's %.4f; want a solid, not a post folded flat", is,
			was)
	}
	low, high := coarse.bounds()
	if low[2] != 0 || high[2] != 2 {
		t.Errorf("it stands from %v to %v; want from the level to 2", low[2], high[2])
	}
	for _, v := range coarse.mesh.Vertices {
		if l := dot(wide(v.Out), wide(v.Out)); math.Abs(l-1) > 1e-4 {
			t.Fatalf("a corner's way out %v is %v long; want a unit", v.Out, math.Sqrt(l))
		}
	}
}

func TestCoarser_AnEdgeOfTheMeshAndOneBetweenItsPaintsStayWhereTheyWere(t *testing.T) {
	red, green := [4]float32{1, 0, 0, 1}, [4]float32{0, 1, 0, 1}
	sheet := plate(8, func(x float32) [4]float32 {
		if x < -0.5 {
			return red
		}
		return green
	})
	coarse := sheet.Coarser(0, 0.1)
	if was, is := sheet.Triangles(), coarse.Triangles(); is > was/8 {
		t.Fatalf("%d triangles of a level sheet folded into %d; want a handful", was, is)
	}
	reds := covered(coarse, func(v gltf.Vertex) bool { return v.Colour == red })
	greens := covered(coarse, func(v gltf.Vertex) bool { return v.Colour == green })
	if math.Abs(reds-1) > 1e-5 || math.Abs(greens-3) > 1e-5 {
		t.Errorf("the red covers %.4f and the green %.4f; want 1 and 3 as before", reds, greens)
	}
	for _, v := range coarse.mesh.Vertices {
		want := [2]float32{(v.At[0] + 1) / 2, (v.At[1] + 1) / 2}
		if v.UV != want || v.Out != [3]float32{0, 0, 1} {
			t.Fatalf("the corner at %v is painted from %v, its way out %v; want from %v, up",
				v.At, v.UV, v.Out, want)
		}
	}
}

func TestCoarser_AMeshThatMovesHangsOnItsJointsAsItDid(t *testing.T) {
	arm := modelOf(t, "arm.glb")
	type hangs struct {
		at      [3]float32
		joints  [4]uint8
		weights [4]float32
	}
	was := map[hangs]bool{}
	for _, v := range arm.mesh.Vertices {
		was[hangs{v.At, v.Joints, v.Weights}] = true
	}
	coarse := arm.Coarser(0, 0.2)
	if coarse.Triangles() >= arm.Triangles() {
		t.Fatalf("%d triangles of %d are left; want fewer", coarse.Triangles(), arm.Triangles())
	}
	for _, v := range coarse.mesh.Vertices {
		if !was[hangs{v.At, v.Joints, v.Weights}] {
			t.Fatalf("the corner at %v hangs on %v by %v, as none of the arm's did there", v.At,
				v.Joints, v.Weights)
		}
	}
	whole, err := arm.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	folded, err := coarse.Buffers()
	if err != nil {
		t.Fatal(err)
	}
	if len(folded.Poses) != len(whole.Poses) || folded.Joints != whole.Joints ||
		len(coarse.Clips()) != len(arm.Clips()) {
		t.Errorf("it has %d bytes of poses on %d joints and %d clips, the arm %d, %d and %d",
			len(folded.Poses), folded.Joints, len(coarse.Clips()), len(whole.Poses),
			whole.Joints, len(arm.Clips()))
	}
}
