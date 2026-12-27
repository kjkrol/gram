package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
)

// how near two places of a surface are one, in a level file's units of a place
const weldReach = 2

// weldApart is how far apart in height two corners of the ground at one place are one, and
// how far off an edge a corner stands to be put in it, metres
const weldApart = 0.05

// apartIn is weldApart in steps of a level's heights, one at the least
func apartIn(step float32) int64 {
	return max(1, int64(math.Round(weldApart/float64(step))))
}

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
	roadsOn := false
	for _, tag := range s.Tags {
		roadsOn = roadsOn || plane.Origin(tag)&laidOn != 0
	}
	level := make([]float32, n)
	for v := range n {
		level[v] = s.Positions[3*v+2]
	}
	if roadsOn {
		// a painted line lies its paint over the ground, a step of the heights at the least
		apart := slices.Clone(walls)
		for t, tag := range s.Tags {
			apart[t] = apart[t] || plane.Origin(tag)&laidLine != 0
		}
		was := slices.Clone(heights)
		evenTwins(at, heights, level, apart, apartIn(step))
		followed(at, was, heights, level, apart, walls)
	}
	ups := groundUps(s, at, heights, walls)
	sides := stepSides(s, at, heights, walls)
	told := len(s.Normals) == len(s.Positions)
	out := make([]corner, n)
	for v := range n {
		out[v] = corner{at: at[v].vec(), height: level[v]}
		switch t := v / 3; {
		case told && plane.Origin(s.Tags[t])&laidLine != 0:
			out[v].up = [3]float32(s.Normals[3*v : 3*v+3])
		case walls[t]:
			out[v].up = sides[t]
		default:
			out[v].up = ups[v]
		}
	}
	return out
}

// evenTwins has the ground's corners at one place no more than most steps of the heights
// apart stand at one height, the lowest: cut twice, a corner comes out either side of a
// step's half; apart are the triangles that take no part
func evenTwins(at []place, heights []int64, level []float32, apart []bool, most int64) {
	by := map[place][]int{}
	for v := range at {
		if !apart[v/3] {
			by[at[v]] = append(by[at[v]], v)
		}
	}
	for _, vs := range by {
		if len(vs) < 2 {
			continue
		}
		slices.SortFunc(vs, func(a, b int) int { return int(heights[a] - heights[b]) })
		low := vs[0]
		for k := 1; k < len(vs); k++ {
			if v := vs[k]; heights[v]-heights[vs[k-1]] <= most {
				was := heights[v]
				heights[v], level[v] = heights[low], level[low]
				// the run goes on from the height this corner stood at
				if k+1 < len(vs) && heights[vs[k+1]]-was <= most {
					heights[vs[k+1]] = min(heights[vs[k+1]], was+most)
				}
			} else {
				low = v
			}
		}
	}
}

// followed has a step's face go with the ground it stands between: each of its corners takes
// the height the ground's corner there, as high as it was, was evened to, so the face of a
// step evened away stands no fin over the ground
func followed(at []place, was, heights []int64, level []float32, apart, walls []bool) {
	type stood struct {
		at     place
		height int64
	}
	to := map[stood]int{}
	for v := range at {
		if !apart[v/3] && heights[v] != was[v] {
			to[stood{at[v], was[v]}] = v
		}
	}
	for v := range at {
		if !walls[v/3] {
			continue
		}
		if e, ok := to[stood{at[v], was[v]}]; ok {
			heights[v], level[v] = heights[e], level[e]
		}
	}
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
		of uint8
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
		// a road's own surfaces and its banks shade apart from the ground beside them
		var group uint8
		if tag := plane.Origin(s.Tags[t]); tag&laidOn != 0 {
			group = 2
			if kindOf(s.Tags[t]) == Roadside {
				group = 1
			}
		}
		for v := 3 * t; v < 3*t+3; v++ {
			k := key{at[v], heights[v], group}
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
		far := plane.Origin(s.Tags[t])&laidFar != 0
		for v := 3 * t; v < 3*t+3; v++ {
			out[v] = unit(sums[of[v]])
			if far {
				// a bank told from afar is shaded nearly as level ground: its lean drawn in
				// triangles as coarse as the ground's there shows as shards
				out[v] = unit([3]float64{float64(out[v][0]), float64(out[v][1]),
					float64(out[v][2]) + farLevel})
			}
		}
	}
	return out
}

// how much of the way up is added to a bank's own told from afar
const farLevel = 3.0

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
func mended(tris []packed) []packed { return mendedBy(tris, mendChain, 1) }

// how many corners at the most stand on one edge to be put in it, and where roads lie on the
// ground, whose cuts stand along an edge of the ground's every few metres of a road
const (
	mendChain     = 64
	mendChainRoad = 4096
	// how far off an edge a corner stands to be put in it where roads lie, units of a file:
	// a weld moves a corner up to weldReach across and as far along, so far in all
	mendReach = 3
)

// leant are corners put in an edge from a to b, each how far along it at says, with the way
// up the edge has there: a corner of another surface's, or of a sliver's, shades its own way
func leant(cs [][mapfile.VertexWords]uint32, a, b [mapfile.VertexWords]uint32,
	at func([mapfile.VertexWords]uint32) float64) [][mapfile.VertexWords]uint32 {
	// the two bytes of a way up lie on a plane the ways up lie on evenly: between two they
	// are told amid theirs
	amid := func(shift uint, t float64) uint32 {
		p, q := float64(a[2]>>shift&0xff), float64(b[2]>>shift&0xff)
		return uint32(math.Round(p+(q-p)*t)) << shift
	}
	for i := range cs {
		t := at(cs[i])
		cs[i][2] = cs[i][2]&0xffff | amid(16, t) | amid(24, t)
	}
	return cs
}

// mendedBy is mended with as many corners on an edge as most, each no more than apart steps of
// the heights off it
func mendedBy(tris []packed, most int, apart int64) []packed {
	type at [2]int32
	place := func(w [mapfile.VertexWords]uint32) at {
		return at{int32(w[0]<<8) >> 8, int32(w[1]<<8) >> 8}
	}
	reach := float64(weldReach)
	if most > mendChain {
		reach = mendReach
	}
	// on reports how far along a to b a place lies, where it lies within reach of it
	on := func(a, b, c at) (float64, bool) {
		dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
		cx, cy := float64(c[0]-a[0]), float64(c[1]-a[1])
		l := dx*dx + dy*dy
		s := (cx*dx + cy*dy) / l
		off := math.Abs(cx*dy-cy*dx) / math.Sqrt(l)
		return s, s > 0 && s < 1 && off <= reach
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
	// where roads lie on the ground a cut leaves slivers that weld to nothing, a gap in the
	// run of edges along another's: every corner at the end of an edge of one triangle alone
	// that stands on the edge from a to b is put in it, found by the squares it lies in
	type cell [2]int32
	cellOf := func(p at) cell { return cell{p[0] >> 8, p[1] >> 8} }
	var held map[cell][][mapfile.VertexWords]uint32
	if most > mendChain {
		held = map[cell][][mapfile.VertexWords]uint32{}
		seen := map[[mapfile.VertexWords]uint32]bool{}
		for p, ws := range lone {
			for _, w := range ws {
				bare := w
				bare[0], bare[1] = w[0]&0xffffff, w[1]&0xffffff
				if q := place(w); !seen[bare] && q != p {
					seen[bare] = true
					held[cellOf(q)] = append(held[cellOf(q)], w)
				}
			}
		}
	}
	standing := func(wa, wb [mapfile.VertexWords]uint32, apex at) [][mapfile.VertexWords]uint32 {
		a, b := place(wa), place(wb)
		ha, hb := float64(wa[2]&0xffff), float64(wb[2]&0xffff)
		// a corner off the edge may lie in the square beside the edge's
		r := int32(math.Ceil(reach))
		lo := cell{(min(a[0], b[0]) - r) >> 8, (min(a[1], b[1]) - r) >> 8}
		hi := cell{(max(a[0], b[0]) + r) >> 8, (max(a[1], b[1]) + r) >> 8}
		if int(hi[0]-lo[0]+1)*int(hi[1]-lo[1]+1) > 1<<16 {
			return nil
		}
		type found struct {
			w [mapfile.VertexWords]uint32
			t float64
		}
		var out []found
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for _, w := range held[cell{x, y}] {
					// on the edge in height too, to a step: a corner of another surface
					// standing over or under it is none of its own
					t, ok := on(a, b, place(w))
					if ok && place(w) != apex &&
						math.Abs(ha+(hb-ha)*t-float64(w[2]&0xffff)) <= float64(apart) {
						out = append(out, found{w, t})
					}
				}
			}
		}
		slices.SortFunc(out, func(p, q found) int {
			switch {
			case p.t < q.t:
				return -1
			case p.t > q.t:
				return 1
			}
			if d := int(p.w[2]&0xffff) - int(q.w[2]&0xffff); d != 0 {
				return d
			}
			// whichever way the corners were met: the same one of two at a place
			return slices.Compare(p.w[:], q.w[:])
		})
		var ws [][mapfile.VertexWords]uint32
		for k, f := range out {
			if k > 0 && place(out[k-1].w) == place(f.w) {
				continue
			}
			ws = append(ws, f.w)
		}
		return ws
	}
	// the corners standing on an edge from a to b, in order, as edges of one triangle alone
	// lead from a to b along it
	along := func(a, b at) [][mapfile.VertexWords]uint32 {
		var out [][mapfile.VertexWords]uint32
		from, s := a, 0.0
		for range most {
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
	// a triangle as a fan across an edge from the corner over it, each piece keeping the
	// triangle's first corner's kind and shade; the pieces holding its two other edges whole
	fan := func(tr packed, e int, cs [][mapfile.VertexWords]uint32) (first, last packed) {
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
			if k == 1 {
				first = piece
			}
			if last = piece; k > 1 && k < len(ends)-1 {
				out = append(out, piece)
			}
		}
		return first, last
	}
	for _, tr := range tris {
		var cs [3][][mapfile.VertexWords]uint32
		some := false
		for e := range 3 {
			a, b := place(tr[e]), place(tr[(e+1)%3])
			if a == b || some && held == nil {
				continue
			}
			cs[e] = along(a, b)
			if held != nil {
				cs[e] = leant(standing(tr[e], tr[(e+1)%3], place(tr[(e+2)%3])), tr[e],
					tr[(e+1)%3], func(w [mapfile.VertexWords]uint32) float64 {
						t, _ := on(a, b, place(w))
						return t
					})
			}
			some = some || len(cs[e]) > 0
		}
		if !some {
			out = append(out, tr)
			continue
		}
		// across each edge in turn: the piece left holding the edges to come is cut next, the
		// edge before a triangle's corner e its edge (e+2)%3 and the one after it its edge e
		pieces := []packed{tr}
		for e := range 3 {
			if len(cs[e]) == 0 {
				continue
			}
			// the piece holding edge e whole: the one with both its ends
			at := -1
			for q, piece := range pieces {
				if piece[e] == tr[e] && piece[(e+1)%3] == tr[(e+1)%3] {
					at = q
				}
			}
			if at < 0 {
				continue
			}
			first, last := fan(pieces[at], e, cs[e])
			pieces = append(append(pieces[:at], pieces[at+1:]...), first, last)
		}
		out = append(out, pieces...)
	}
	if held == nil {
		return out
	}
	// a sliver cut at every corner along it is cut into the same pieces as the slivers beside
	// it: each piece once
	type same struct {
		at   [3][3]uint32
		kind [2]uint32
	}
	seen := make(map[same]bool, len(out))
	return slices.DeleteFunc(out, func(tr packed) bool {
		k := same{kind: [2]uint32{tr[0][0] & 0xff000000, tr[0][1] & 0xff000000}}
		for v := range 3 {
			k.at[v] = [3]uint32{tr[v][0] & 0xffffff, tr[v][1] & 0xffffff, tr[v][2] & 0xffff}
		}
		slices.SortFunc(k.at[:], func(p, q [3]uint32) int { return slices.Compare(p[:], q[:]) })
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}
