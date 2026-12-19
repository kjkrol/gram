package model

import (
	"container/heap"
	"math"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// Coarser is the mesh in fewer triangles, share of them at the least: its edges folded into
// one of their ends, the one that changes the shape least first, none where a vertex would
// leave the faces it lay on by more than within, world units. Every part of it stays a solid,
// its sharp edges, those it ends at and those between its paints stay edges, and it moves by
// the same clips.
func (m Mesh) Coarser(share, within float32) Mesh {
	f := newFolding(m.mesh.Vertices, m.mesh.Indices)
	f.fold(int(math.Ceil(float64(share)*float64(f.left))), float64(within))
	out := m
	out.mesh.Vertices, out.mesh.Indices = f.mesh()
	return out
}

// quadric is planes as the sum of their squares, a symmetric 4x4 in ten numbers, and of their
// weights: what a place is off them all comes of it at once
type quadric [11]float64

func (q *quadric) plane(n [3]float64, d, w float64) {
	p := [4]float64{n[0], n[1], n[2], d}
	k := 0
	for i := range 4 {
		for j := i; j < 4; j++ {
			q[k] += w * p[i] * p[j]
			k++
		}
	}
	q[10] += w
}

// off is how far p lies off q's planes and r's, the root of the weighted mean of the squares
func (q *quadric) off(r *quadric, p [3]float64) float64 {
	v := [4]float64{p[0], p[1], p[2], 1}
	sum, k := 0.0, 0
	for i := range 4 {
		for j := i; j < 4; j++ {
			term := (q[k] + r[k]) * v[i] * v[j]
			if i != j {
				term *= 2
			}
			sum += term
			k++
		}
	}
	if w := q[10] + r[10]; w > 0 && sum > 0 {
		return math.Sqrt(sum / w)
	}
	return 0
}

// face is a triangle being folded: the points of its corners and each corner as it is drawn;
// flat marks a corner whose way out is its face's, by its sign
type face struct {
	p    [3]int
	c    [3]gltf.Vertex
	flat [3]int8
	gone bool
	// a corner of it moved: its flat corners' ways out are worked out anew
	moved bool
}

// folding is a mesh as points, the corners at one place hanging alike, and the faces at each
type folding struct {
	at    [][3]float64
	as    []gltf.Vertex
	faces []face
	of    [][]int
	q     []quadric
	stamp []int
	left  int
	near  []int
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit is v a unit long and how long it was
func unit(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(dot(v, v))
	if l == 0 {
		return v, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func wide(v [3]float32) [3]float64 {
	return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
}

// facing is the way out of the triangle a, b, c and twice its area
func facing(a, b, c [3]float64) ([3]float64, float64) {
	return unit(cross(sub(b, a), sub(c, a)))
}

func newFolding(vertices []gltf.Vertex, indices []uint32) *folding {
	type placed struct {
		at      [3]float32
		joints  [4]uint8
		weights [4]float32
	}
	f := &folding{}
	points := map[placed]int{}
	point := func(v gltf.Vertex) int {
		key := placed{at: v.At, joints: v.Joints, weights: v.Weights}
		if p, ok := points[key]; ok {
			return p
		}
		points[key] = len(f.at)
		f.at = append(f.at, wide(v.At))
		f.as = append(f.as, v)
		return len(f.at) - 1
	}
	for t := 0; t+2 < len(indices); t += 3 {
		var fc face
		for k := range 3 {
			fc.c[k] = vertices[indices[t+k]]
			fc.p[k] = point(fc.c[k])
		}
		n, twice := facing(f.at[fc.p[0]], f.at[fc.p[1]], f.at[fc.p[2]])
		if twice == 0 {
			continue
		}
		for k := range 3 {
			switch along := dot(wide(fc.c[k].Out), n); {
			case along > 0.9999:
				fc.flat[k] = 1
			case along < -0.9999:
				fc.flat[k] = -1
			}
		}
		f.faces = append(f.faces, fc)
	}
	f.of = make([][]int, len(f.at))
	f.q = make([]quadric, len(f.at))
	f.stamp = make([]int, len(f.at))
	for i, fc := range f.faces {
		for _, p := range fc.p {
			f.of[p] = append(f.of[p], i)
		}
	}
	f.left = len(f.faces)
	for _, fc := range f.faces {
		a, b, c := f.at[fc.p[0]], f.at[fc.p[1]], f.at[fc.p[2]]
		n, twice := facing(a, b, c)
		for _, p := range fc.p {
			f.q[p].plane(n, -dot(n, a), twice/2)
		}
		// an edge that stays one holds its ends to the plane standing on it
		for k := range 3 {
			u, v := fc.p[k], fc.p[(k+1)%3]
			if !f.edge(u, v) {
				continue
			}
			along := sub(f.at[v], f.at[u])
			side, _ := unit(cross(along, n))
			w := 2 * dot(along, along)
			f.q[u].plane(side, -dot(side, f.at[u]), w)
			f.q[v].plane(side, -dot(side, f.at[u]), w)
		}
	}
	return f
}

// corner is where the point p is among the face's
func (fc *face) corner(p int) int {
	for k, q := range fc.p {
		if q == p {
			return k
		}
	}
	return -1
}

// shared are the faces the points u and v both are corners of, into into
func (f *folding) shared(u, v int, into []int) []int {
	for _, i := range f.of[u] {
		if fc := &f.faces[i]; !fc.gone && fc.corner(v) >= 0 {
			into = append(into, i)
		}
	}
	return into
}

func alike(a, b gltf.Vertex) bool {
	return a.Colour == b.Colour && a.Image == b.Image && a.Nearest == b.Nearest &&
		a.Emits == b.Emits && a.Cut == b.Cut && a.Gloss == b.Gloss && a.Metal == b.Metal &&
		a.Marked == b.Marked && a.Hung == b.Hung && a.Glazed == b.Glazed
}

// creased is the most two faces either side of an edge may face alike, the cosine, for the
// edge to be one of the shape's own
const creased = 0.5

// edge is whether the mesh ends between u and v, changes its paint there or turns sharply:
// such an edge stays
func (f *folding) edge(u, v int) bool {
	var both [4]int
	on := f.shared(u, v, both[:0])
	if len(on) != 2 {
		return true
	}
	a, b := &f.faces[on[0]], &f.faces[on[1]]
	for _, p := range [2]int{u, v} {
		ca, cb := a.c[a.corner(p)], b.c[b.corner(p)]
		if !alike(ca, cb) || ca.Image >= 0 && ca.UV != cb.UV {
			return true
		}
	}
	na, _ := facing(f.at[a.p[0]], f.at[a.p[1]], f.at[a.p[2]])
	nb, _ := facing(f.at[b.p[0]], f.at[b.p[1]], f.at[b.p[2]])
	return dot(na, nb) < creased
}

// round are the points joined to u by a face, kept till the next call
func (f *folding) round(u int) []int {
	f.near = f.near[:0]
	for _, i := range f.of[u] {
		fc := &f.faces[i]
		if fc.gone {
			continue
		}
	next:
		for _, p := range fc.p {
			if p == u {
				continue
			}
			for _, q := range f.near {
				if q == p {
					continue next
				}
			}
			f.near = append(f.near, p)
		}
	}
	return f.near
}

// waiting is a fold to come: u into v, as far off its faces as it was counted at their stamps
type waiting struct {
	off    float64
	u, v   int
	su, sv int
}

type folds []waiting

func (h folds) Len() int           { return len(h) }
func (h folds) Less(i, j int) bool { return h[i].off < h[j].off }
func (h folds) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *folds) Push(x any)        { *h = append(*h, x.(waiting)) }
func (h *folds) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

func (f *folding) wait(h *folds, u, v int) {
	heap.Push(h, waiting{
		off: f.q[u].off(&f.q[v], f.at[v]),
		u:   u,
		v:   v,
		su:  f.stamp[u],
		sv:  f.stamp[v],
	})
}

// fold folds edges, the one changing least first, till goal faces are left or the next would
// take a point further than within off the faces it lay on
func (f *folding) fold(goal int, within float64) {
	h := &folds{}
	for u := range f.at {
		for _, v := range f.round(u) {
			f.wait(h, u, v)
		}
	}
	for f.left > goal && h.Len() > 0 {
		e := heap.Pop(h).(waiting)
		if f.stamp[e.u] != e.su || f.stamp[e.v] != e.sv {
			continue
		}
		if e.off > within {
			break
		}
		if !f.into(e.u, e.v, within) {
			continue
		}
		for _, n := range f.round(e.v) {
			f.wait(h, e.v, n)
			f.wait(h, n, e.v)
		}
	}
}

// turned is the least a face may keep of the way it faced, the cosine, as a corner moves
const turned = 0.3

// into folds the point u into v where the mesh stays a surface of the same edges, no face turns
// over and v lies within within of every face at u, and says whether it did
func (f *folding) into(u, v int, within float64) bool {
	var both [4]int
	gone := f.shared(u, v, both[:0])
	if len(gone) == 0 || len(gone) > 2 {
		return false
	}
	// what a surface is: the ends of an edge have in common the points across its faces alone
	common := 0
	roundV := append([]int(nil), f.round(v)...)
	for _, p := range f.round(u) {
		for _, q := range roundV {
			if p == q {
				common++
			}
		}
	}
	if common != len(gone) {
		return false
	}
	// a point on an edge that stays slides along it alone, the edge left within within of
	// where it ran, and one where such edges meet stays
	lines, other := 0, -1
	for _, p := range f.round(u) {
		if f.edge(u, p) {
			lines++
			if p != v {
				other = p
			}
		}
	}
	if lines > 0 {
		if lines != 2 || other < 0 || !f.edge(u, v) {
			return false
		}
		along, long := unit(sub(f.at[v], f.at[other]))
		off := sub(f.at[u], f.at[other])
		side := sub(off, [3]float64{along[0] * dot(off, along), along[1] * dot(off, along),
			along[2] * dot(off, along)})
		if long == 0 || dot(side, side) > within*within {
			return false
		}
	}
	type moved struct {
		face, k int
		as      gltf.Vertex
	}
	var moves []moved
	for _, i := range f.of[u] {
		fc := &f.faces[i]
		if fc.gone || fc.corner(v) >= 0 {
			continue
		}
		k := fc.corner(u)
		p := [3][3]float64{f.at[fc.p[0]], f.at[fc.p[1]], f.at[fc.p[2]]}
		was, _ := facing(p[0], p[1], p[2])
		// the quadrics weigh a small face little: a thin part's end is held by this
		if math.Abs(dot(was, sub(f.at[v], f.at[u]))) > within {
			return false
		}
		p[k] = f.at[v]
		is, twice := facing(p[0], p[1], p[2])
		if twice == 0 || dot(was, is) < turned {
			return false
		}
		// a face laid on another back to back is a solid folded flat
		a, b := fc.p[(k+1)%3], fc.p[(k+2)%3]
		for _, j := range f.of[v] {
			if g := &f.faces[j]; !g.gone && g.corner(a) >= 0 && g.corner(b) >= 0 &&
				g.corner(u) < 0 {
				return false
			}
		}
		as := fc.c[k]
		as.At, as.Joints, as.Weights = f.as[v].At, f.as[v].Joints, f.as[v].Weights
		// its paint and its way out are those the corner at v has across the edge
		found := as.Image < 0
		for _, j := range gone {
			g := &f.faces[j]
			from, to := g.c[g.corner(u)], g.c[g.corner(v)]
			if as.Image >= 0 && !found && from.Image == as.Image && from.UV == as.UV {
				as.UV, found = to.UV, true
			}
			if fc.flat[k] == 0 && from.Out == fc.c[k].Out {
				as.Out = to.Out
			}
		}
		if !found {
			return false
		}
		moves = append(moves, moved{face: i, k: k, as: as})
	}
	for _, j := range gone {
		f.faces[j].gone = true
		f.left--
	}
	for _, m := range moves {
		fc := &f.faces[m.face]
		fc.p[m.k], fc.c[m.k], fc.moved = v, m.as, true
		f.of[v] = append(f.of[v], m.face)
	}
	for k, w := range f.q[u] {
		f.q[v][k] += w
	}
	f.of[u] = nil
	f.stamp[u] = -1
	f.stamp[v]++
	return true
}

// mesh is the faces left as vertices and the triangles' indices into them
func (f *folding) mesh() ([]gltf.Vertex, []uint32) {
	var vertices []gltf.Vertex
	var indices []uint32
	kept := map[gltf.Vertex]uint32{}
	for i := range f.faces {
		fc := &f.faces[i]
		if fc.gone {
			continue
		}
		n, _ := facing(f.at[fc.p[0]], f.at[fc.p[1]], f.at[fc.p[2]])
		for k, c := range fc.c {
			if s := float64(fc.flat[k]); s != 0 && fc.moved {
				c.Out = [3]float32{float32(s * n[0]), float32(s * n[1]), float32(s * n[2])}
			}
			at, ok := kept[c]
			if !ok {
				at = uint32(len(vertices))
				kept[c] = at
				vertices = append(vertices, c)
			}
			indices = append(indices, at)
		}
	}
	return vertices, indices
}
