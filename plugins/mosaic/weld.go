package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	lib "github.com/kjkrol/mosaic"
)

// how near two places of a surface are one, in a level file's units of a place
const weldReach = 2

// corner is a vertex of a surface as a level keeps it: its place, its height and the way up
// off the ground there
type corner struct {
	at     geom.Vec
	height float32
	up     [3]float32
}

// welded are a surface's corners, three a triangle in its order, as one mesh: places nearer
// than weldReach units of a file one, the least of them; the way up at a place and height of
// the ground's the sum of every face of the ground meeting there, each by the ground it
// covers, so the cells it lies in shade alike and a sliver tips nothing; a step's face upright
// across its edge, facing the side of it whose ground is the lower, whichever cell drew it
func welded(s lib.Mesh, step float32) []corner {
	n := 3 * s.Triangles()
	at := placesOf(s)
	walls := make([]bool, s.Triangles())
	for t := range walls {
		walls[t] = stepFace(s.Positions[9*t : 9*t+9])
	}
	heights := make([]int64, n)
	for v := range n {
		heights[v] = int64(math.Round(float64(s.Positions[3*v+2]) / float64(step)))
	}
	ups := groundUps(s, at, heights, walls)
	sides := stepSides(s, at, heights, walls)
	out := make([]corner, n)
	for v := range n {
		out[v] = corner{at: at[v].vec(), height: s.Positions[3*v+2]}
		if t := v / 3; walls[t] {
			out[v].up = sides[t]
		} else {
			out[v].up = ups[v]
		}
	}
	return out
}

// place is a place in a level file's units
type place struct{ x, y int32 }

func (p place) before(o place) bool { return p.x < o.x || p.x == o.x && p.y < o.y }

func (p place) vec() geom.Vec {
	return geom.NewVec(float32(p.x)*mapfile.PlaceUnit, float32(p.y)*mapfile.PlaceUnit)
}

// a place as a number sorting as places do, x first
func keyOf(p place) uint64 {
	return uint64(uint32(p.x)^1<<31)<<32 | uint64(uint32(p.y)^1<<31)
}

func placeOf(k uint64) place {
	return place{int32(uint32(k>>32) ^ 1<<31), int32(uint32(k) ^ 1<<31)}
}

// placesOf is each vertex's place welded: the places within weldReach of one another, one
// after another, one place, the least
func placesOf(s lib.Mesh) []place {
	n := 3 * s.Triangles()
	raw := make([]uint64, n)
	for v := range n {
		raw[v] = keyOf(place{
			int32(math.Round(float64(s.Positions[3*v]) / mapfile.PlaceUnit)),
			int32(math.Round(float64(s.Positions[3*v+1]) / mapfile.PlaceUnit)),
		})
	}
	keys := slices.Clone(raw)
	slices.Sort(keys)
	keys = slices.Compact(keys)
	ps := make([]place, len(keys))
	for k, key := range keys {
		ps[k] = placeOf(key)
	}
	// a place's root is the least of those welded to it: the sorted order's first
	root := make([]int32, len(ps))
	for k := range root {
		root[k] = int32(k)
	}
	find := func(k int32) int32 {
		for root[k] != k {
			root[k] = root[root[k]]
			k = root[k]
		}
		return k
	}
	for k, p := range ps {
		for j := k + 1; j < len(ps) && ps[j].x <= p.x+weldReach; j++ {
			if d := ps[j].y - p.y; d < -weldReach || d > weldReach {
				continue
			}
			a, b := find(int32(k)), find(int32(j))
			root[max(a, b)] = min(a, b)
		}
	}
	out := make([]place, n)
	for v, key := range raw {
		k, _ := slices.BinarySearch(keys, key)
		out[v] = ps[find(int32(k))]
	}
	return out
}

// stepFace reports whether a triangle is a step's face: two of its corners at one place
func stepFace(p []float32) bool {
	same := func(a, b int) bool { return p[3*a] == p[3*b] && p[3*a+1] == p[3*b+1] }
	return same(0, 1) || same(1, 2) || same(0, 2)
}

// face is a triangle's way up as long as the ground it covers: an upright sliver, two
// corners of a place told at heights apart, none
func face(p []float32) [3]float64 {
	ax, ay, az := float64(p[3]-p[0]), float64(p[4]-p[1]), float64(p[5]-p[2])
	bx, by, bz := float64(p[6]-p[0]), float64(p[7]-p[1]), float64(p[8]-p[2])
	f := [3]float64{ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx}
	d := math.Sqrt(f[0]*f[0] + f[1]*f[1] + f[2]*f[2])
	if d == 0 {
		return f
	}
	by2 := math.Abs(f[2]) / d / 2
	return [3]float64{f[0] * by2, f[1] * by2, math.Abs(f[2]) * by2}
}

func unit(f [3]float64) [3]float32 {
	d := math.Sqrt(f[0]*f[0] + f[1]*f[1] + f[2]*f[2])
	if d == 0 {
		return [3]float32{0, 0, 1}
	}
	return [3]float32{float32(f[0] / d), float32(f[1] / d), float32(f[2] / d)}
}

// groundUps is the way up of each vertex of the ground's: the faces of the ground meeting at
// its place and height, each by the ground it covers
func groundUps(s lib.Mesh, at []place, heights []int64, walls []bool) [][3]float32 {
	type key struct {
		at place
		h  int64
	}
	n := 3 * s.Triangles()
	of := make([]int32, n)
	index := map[key]int32{}
	var sums [][3]float64
	for t, wall := range walls {
		if wall {
			continue
		}
		f := face(s.Positions[9*t : 9*t+9])
		for v := 3 * t; v < 3*t+3; v++ {
			k := key{at[v], heights[v]}
			i, ok := index[k]
			if !ok {
				i = int32(len(sums))
				index[k] = i
				sums = append(sums, [3]float64{})
			}
			of[v] = i
			for a := range 3 {
				sums[i][a] += f[a]
			}
		}
	}
	out := make([][3]float32, n)
	for t, wall := range walls {
		if wall {
			continue
		}
		for v := 3 * t; v < 3*t+3; v++ {
			out[v] = unit(sums[of[v]])
		}
	}
	return out
}

// an edge between two places, the lesser first
type edge struct{ a, b place }

func edgeOf(p, q place) edge {
	if q.before(p) {
		return edge{q, p}
	}
	return edge{p, q}
}

// side is which side of an edge, from its lesser place to the other, a place lies on: 1 to
// the left, -1 to the right, 0 on it
func (e edge) side(x, y float64) int {
	ax, ay := float64(e.a.x)*mapfile.PlaceUnit, float64(e.a.y)*mapfile.PlaceUnit
	bx, by := float64(e.b.x)*mapfile.PlaceUnit, float64(e.b.y)*mapfile.PlaceUnit
	c := (bx-ax)*(y-ay) - (by-ay)*(x-ax)
	switch {
	case c > 0:
		return 1
	case c < 0:
		return -1
	}
	return 0
}

// stepSides is the way off each step's face: level, across its edge, towards the side whose
// ground meets the edge lower; the face's own where no ground meets it
func stepSides(s lib.Mesh, at []place, heights []int64, walls []bool) [][3]float32 {
	// each face's edge along the ground, and the heights it stands between
	type rise struct{ low, high int64 }
	faces := map[edge]rise{}
	edgeOfFace := make([]edge, len(walls))
	for t, wall := range walls {
		if !wall {
			continue
		}
		// the corner at a place of its own and one of the two at the other
		lone := 2
		if !(at[3*t] == at[3*t+1]) {
			lone = 0
			if at[3*t+1] != at[3*t+2] {
				lone = 1
			}
		}
		e := edgeOf(at[3*t+lone], at[3*t+(lone+1)%3])
		edgeOfFace[t] = e
		r, ok := faces[e]
		if !ok {
			r = rise{math.MaxInt64, math.MinInt64}
		}
		for v := 3 * t; v < 3*t+3; v++ {
			r.low, r.high = min(r.low, heights[v]), max(r.high, heights[v])
		}
		faces[e] = r
	}
	// the ground meeting each face's edge either side: its heights there summed, how often
	type met struct {
		sum [2]int64
		n   [2]int
	}
	sides := map[edge]*met{}
	for e := range faces {
		sides[e] = &met{}
	}
	for t, wall := range walls {
		if wall {
			continue
		}
		for k := range 3 {
			p, q, r := 3*t+k, 3*t+(k+1)%3, 3*t+(k+2)%3
			e := edgeOf(at[p], at[q])
			m := sides[e]
			if m == nil {
				continue
			}
			side := e.side(float64(s.Positions[3*r]), float64(s.Positions[3*r+1]))
			if side == 0 {
				continue
			}
			i := (1 - side) / 2
			m.sum[i] += heights[p] + heights[q]
			m.n[i]++
		}
	}
	out := make([][3]float32, len(walls))
	for t, wall := range walls {
		if !wall {
			continue
		}
		e := edgeOfFace[t]
		dx := float64(e.b.x - e.a.x)
		dy := float64(e.b.y - e.a.y)
		if dx == 0 && dy == 0 {
			out[t] = [3]float32{0, 0, 1}
			continue
		}
		lower := 0
		m, r := sides[e], faces[e]
		// the face's middle as the ground's heights at the edge are told: two heights summed
		mid := r.low + r.high
		switch left, right := m.n[0] > 0, m.n[1] > 0; {
		case left && right:
			l, rt := m.sum[0]*int64(m.n[1]), m.sum[1]*int64(m.n[0])
			if l < rt {
				lower = 1
			} else if rt < l {
				lower = -1
			}
		case left:
			lower = -1
			if m.sum[0] < mid*int64(m.n[0]) {
				lower = 1
			}
		case right:
			lower = 1
			if m.sum[1] < mid*int64(m.n[1]) {
				lower = -1
			}
		}
		if lower == 0 {
			n := s.Normals[9*t : 9*t+3]
			out[t] = [3]float32{n[0], n[1], n[2]}
			continue
		}
		// the left of the edge is (-dy, dx)
		d := math.Hypot(dx, dy) * float64(lower)
		out[t] = [3]float32{float32(-dy / d), float32(dx / d), 0}
	}
	return out
}

// coversNothing reports whether a triangle in a mesh's words covers no ground: two of its
// corners one place and height, or all three one place
func coversNothing(ws [3][mapfile.VertexWords]uint32) bool {
	at := func(v int) [2]uint32 { return [2]uint32{ws[v][0] & 0xffffff, ws[v][1] & 0xffffff} }
	one := func(a, b int) bool { return at(a) == at(b) && ws[a][2]&0xffff == ws[b][2]&0xffff }
	return one(0, 1) || one(1, 2) || one(0, 2) || at(0) == at(1) && at(1) == at(2)
}

// vertices are a mesh's vertices as its triangles are added: one a place, height and way up,
// but a triangle's first, whose kind and shade it is drawn in, one of its own where another's
// tells others
type vertices struct {
	ms            *mapfile.GroundMesh
	exact, shared map[[mapfile.VertexWords]uint32]uint32
}

func (vs *vertices) add(ws [3][mapfile.VertexWords]uint32) {
	if vs.exact == nil {
		vs.exact = map[[mapfile.VertexWords]uint32]uint32{}
		vs.shared = map[[mapfile.VertexWords]uint32]uint32{}
	}
	for v, w := range ws {
		bare := [mapfile.VertexWords]uint32{w[0] & 0xffffff, w[1] & 0xffffff, w[2]}
		n, ok := vs.shared[bare]
		if v == 0 {
			n, ok = vs.exact[w]
		}
		if !ok {
			n = uint32(len(vs.ms.Vertices) / mapfile.VertexWords)
			vs.ms.Vertices = append(vs.ms.Vertices, w[:]...)
			vs.exact[w] = n
			if _, ok := vs.shared[bare]; !ok {
				vs.shared[bare] = n
			}
		}
		vs.ms.Indices = append(vs.ms.Indices, n)
	}
}

// a triangle in a mesh's words
type packed = [3][mapfile.VertexWords]uint32

// mended are a mesh's triangles with every corner standing on an edge of others' put in it
// there: a cell telling a corner where its neighbour's outline runs straight by (two sites at
// one place cut a diagram so) leaves a crack along that edge otherwise
func mended(tris []packed) []packed {
	type at [2]int32
	place := func(w [mapfile.VertexWords]uint32) at {
		return at{int32(w[0]<<8) >> 8, int32(w[1]<<8) >> 8}
	}
	type side struct{ a, b at }
	sideOf := func(p, q at) side {
		if q[0] < p[0] || q[0] == p[0] && q[1] < p[1] {
			return side{q, p}
		}
		return side{p, q}
	}
	count := map[side]int{}
	for _, tr := range tris {
		for e := range 3 {
			if p, q := place(tr[e]), place(tr[(e+1)%3]); p != q {
				count[sideOf(p, q)]++
			}
		}
	}
	// the corners at the far ends of the edges of one triangle alone
	lone := map[at][][mapfile.VertexWords]uint32{}
	for _, tr := range tris {
		for e := range 3 {
			p, q := tr[e], tr[(e+1)%3]
			if place(p) != place(q) && count[sideOf(place(p), place(q))] == 1 {
				lone[place(p)] = append(lone[place(p)], q)
				lone[place(q)] = append(lone[place(q)], p)
			}
		}
	}
	if len(lone) == 0 {
		return tris
	}
	// on reports how far along a to b a place lies, where it lies within weldReach of it
	on := func(a, b, c at) (float64, bool) {
		dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
		cx, cy := float64(c[0]-a[0]), float64(c[1]-a[1])
		l := dx*dx + dy*dy
		s := (cx*dx + cy*dy) / l
		off := math.Abs(cx*dy-cy*dx) / math.Sqrt(l)
		return s, s > 0 && s < 1 && off <= weldReach
	}
	// the corners standing on an edge from a to b, in order, as edges of one triangle alone
	// lead from a to b along it
	along := func(a, b at) [][mapfile.VertexWords]uint32 {
		var out [][mapfile.VertexWords]uint32
		from, s := a, 0.0
		for range 64 {
			next, best := -1, 2.0
			for i, w := range lone[from] {
				if place(w) == b && len(out) > 0 {
					return out
				}
				if t, ok := on(a, b, place(w)); ok && t > s && t < best {
					next, best = i, t
				}
			}
			if next < 0 {
				return nil
			}
			out = append(out, lone[from][next])
			from, s = place(lone[from][next]), best
		}
		return nil
	}
	out := make([]packed, 0, len(tris))
	for _, tr := range tris {
		split := false
		for e := range 3 {
			a, b := place(tr[e]), place(tr[(e+1)%3])
			if a == b {
				continue
			}
			cs := along(a, b)
			if len(cs) == 0 {
				continue
			}
			// the triangle as a fan from its corner across the edge, each piece keeping its
			// first corner's kind and shade
			kind := [2]uint32{tr[0][0] & 0xff000000, tr[0][1] & 0xff000000}
			ends := append(append([][mapfile.VertexWords]uint32{tr[e]}, cs...), tr[(e+1)%3])
			for k := 1; k < len(ends); k++ {
				piece := tr
				piece[e], piece[(e+1)%3] = ends[k-1], ends[k]
				for v := range 3 {
					if piece[v] != tr[v] {
						piece[v][0] = piece[v][0]&0xffffff | kind[0]
						piece[v][1] = piece[v][1]&0xffffff | kind[1]
					}
				}
				out = append(out, piece)
			}
			split = true
			break
		}
		if !split {
			out = append(out, tr)
		}
	}
	return out
}
