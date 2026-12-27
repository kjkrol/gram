package mosaic

import (
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	lib "github.com/kjkrol/mosaic"
)

// soup is a surface as a plane draws it, a triangle at a time
type soup struct{ lib.Mesh }

func (s *soup) tri(a, b, c [3]float32) {
	for _, v := range [][3]float32{a, b, c} {
		s.Positions = append(s.Positions, v[:]...)
		s.Normals = append(s.Normals, 0, 0, 1)
	}
	s.Tags = append(s.Tags, 0)
}

// step is a step's face along u to v as a plane draws it, of the cell it numbers first: its
// heights hu, hv there, the other's ju, jv
func (s *soup) step(u, v [2]float32, hu, hv, ju, jv float32) {
	s.tri([3]float32{u[0], u[1], hu}, [3]float32{u[0], u[1], ju}, [3]float32{v[0], v[1], jv})
	s.tri([3]float32{u[0], u[1], hu}, [3]float32{v[0], v[1], jv}, [3]float32{v[0], v[1], hv})
}

func near3(a, b [3]float32, by float64) bool {
	for i := range 3 {
		if math.Abs(float64(a[i]-b[i])) > by {
			return false
		}
	}
	return true
}

func TestTheCornersOfASurfaceAreWelded(t *testing.T) {
	const one = mapfile.PlaceUnit
	t.Run("a corner told apart by a unit or two is one", func(t *testing.T) {
		var s soup
		// two cells either side of x = 10 on a plane rising 0.1 a metre east, each telling its
		// corners at y = 0 and y = 10 a unit or two from the other's
		h := func(x float32) float32 { return 0.1 * x }
		s.tri([3]float32{5, 5, h(5)}, [3]float32{10, 0, h(10)}, [3]float32{10, 10, h(10)})
		s.tri([3]float32{15, 5, h(15)}, [3]float32{10 + 2*one, 10 - one, h(10)},
			[3]float32{10 + one, 0, h(10)})
		cs := welded(s.Mesh, 0.05)
		if cs[1].at != cs[5].at || cs[2].at != cs[4].at {
			t.Errorf("the corners at %v and %v, %v and %v, not welded", cs[1].at, cs[5].at,
				cs[2].at, cs[4].at)
		}
		if cs[1].at != geom.NewVec(10, 0) || cs[2].at != geom.NewVec(10, 10) {
			t.Errorf("the corners welded at %v and %v, not the least of each", cs[1].at, cs[2].at)
		}
		// the second cell's corners told a centimetre off tilt its face by a ten-thousandth
		want := unit3(-0.1, 0, 1)
		for v, c := range cs {
			if !near3(c.up, want, 1e-3) {
				t.Errorf("the corner %d's way up %v, the plane's %v", v, c.up, want)
			}
		}
	})
	t.Run("a corner's way up is its faces' by their areas", func(t *testing.T) {
		var s soup
		// a ridge along x = 10: a face of 50 m² falling west, one of 25 m² falling east, and a
		// sliver of a centimetre standing nearly upright
		s.tri([3]float32{0, 5, 0}, [3]float32{10, 0, 10}, [3]float32{10, 10, 10})
		s.tri([3]float32{15, 5, 5}, [3]float32{10, 10, 10}, [3]float32{10, 0, 10})
		s.tri([3]float32{10, 0, 10}, [3]float32{10.01, 0, 0}, [3]float32{10, -0.01, 10})
		cs := welded(s.Mesh, 0.05)
		// each face's way up by the ground it covers: 50 m² west, 25 m² east
		w, e := unit3(-1, 0, 1), unit3(1, 0, 1)
		want := unit([3]float64{50*float64(w[0]) + 25*float64(e[0]), 0,
			50*float64(w[2]) + 25*float64(e[2])})
		if !near3(cs[2].up, want, 1e-4) {
			t.Errorf("the ridge's corner faces %v, its faces by their areas %v", cs[2].up, want)
		}
		if !near3(cs[1].up, want, 1e-3) {
			t.Errorf("the corner the sliver meets faces %v, the ridge's own %v", cs[1].up, want)
		}
	})
	t.Run("a step stays sharp, facing its lower side", func(t *testing.T) {
		u, v := [2]float32{10, 0}, [2]float32{10, 10}
		for _, first := range []string{"high", "low"} {
			var s soup
			// the high cell west of x = 10 at 1 m, the low one east at 0.85 m
			s.tri([3]float32{5, 5, 1}, [3]float32{10, 0, 1}, [3]float32{10, 10, 1})
			s.tri([3]float32{15, 5, 0.85}, [3]float32{10, 10, 0.85}, [3]float32{10, 0, 0.85})
			if first == "high" {
				s.step(u, v, 1, 1, 0.85, 0.85)
			} else {
				s.step(v, u, 0.85, 0.85, 1, 1)
			}
			cs := welded(s.Mesh, 0.05)
			for k := 6; k < 12; k++ {
				if !near3(cs[k].up, [3]float32{1, 0, 0}, 1e-6) {
					t.Errorf("drawn by the %s cell, the step's face at %v, %g high, faces %v, not "+
						"east", first, cs[k].at, cs[k].height, cs[k].up)
				}
			}
			for k := range 6 {
				if !near3(cs[k].up, [3]float32{0, 0, 1}, 1e-6) {
					t.Errorf("drawn by the %s cell, the ground at %v, %g high, faces %v: the "+
						"step's face tips it", first, cs[k].at, cs[k].height, cs[k].up)
				}
			}
		}
	})
	t.Run("the face of a step evened away goes with the ground", func(t *testing.T) {
		var s soup
		// west of x = 10 at 1 m, east 3 cm lower at y = 0 and 15 cm lower at y = 10
		s.tri([3]float32{5, 5, 1}, [3]float32{10, 0, 1}, [3]float32{10, 10, 1})
		s.tri([3]float32{15, 5, 0.9}, [3]float32{10, 10, 0.85}, [3]float32{10, 0, 0.97})
		s.step([2]float32{10, 0}, [2]float32{10, 10}, 1, 1, 0.97, 0.85)
		for t := range s.Tags {
			s.Tags[t] = uint64(laidOn) | uint64(Pavement)
		}
		cs := welded(s.Mesh, 0.01)
		for k, c := range cs {
			want := c.height
			switch {
			case c.at == geom.NewVec(10, 0):
				want = 0.97
			case c.at == geom.NewVec(10, 10) && k >= 6:
				want = s.Positions[3*k+2]
			}
			if c.height != want {
				t.Errorf("the corner %d at %v stands %g high, want %g", k, c.at, c.height, want)
			}
		}
	})
	t.Run("a painted line's corner at a corner of its road keeps its paint", func(t *testing.T) {
		var s soup
		s.tri([3]float32{0, 0, 1}, [3]float32{10, 0, 1}, [3]float32{10, 10, 1})
		s.tri([3]float32{0, 0, 1.05}, [3]float32{10, 0, 1.05}, [3]float32{10, 1, 1.05})
		s.Tags[0] = uint64(laidOn) | uint64(Carriageway)
		s.Tags[1] = uint64(laidOn) | uint64(laidLine) | uint64(Crossing)
		cs := welded(s.Mesh, 0.05)
		for k := range 6 {
			if want := float32(1) + 0.05*float32(k/3); cs[k].height != want {
				t.Errorf("the corner %d stands %g high, laid %g high", k, cs[k].height, want)
			}
		}
	})
}

func unit3(x, y, z float64) [3]float32 { return unit([3]float64{x, y, z}) }

// TestABakedLevelsMeshesAreWelded holds every mesh a level's tiles keep to the weld: no two
// places within weldReach units of one another, one vertex of the ground a place and height
// but where a triangle's first tells another kind, no edge within the square one triangle's
// alone, and every step's face facing the side whose ground meets it lower.
func TestABakedLevelsMeshesAreWelded(t *testing.T) {
	_, _, dir := bakedFunchal(t)
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	meshes, faces := 0, 0
	for _, tile := range [][3]int{{0, 0, 0}, {0, 1, 0}, {0, 2, 0}, {0, 0, 1}, {0, 1, 1},
		{0, 2, 1}, {0, 0, 2}, {0, 1, 2}, {0, 2, 2}, {mapfile.Overview, 0, 0}} {
		g, err := read.GroundOf(tile[0], tile[1], tile[2])
		if err != nil || g == nil {
			t.Fatalf("the tile %v's ground: %v, %v", tile, g, err)
		}
		for i := range g.Meshes {
			if err := g.Read(i); err != nil {
				t.Fatal(err)
			}
			meshes++
			faces += holdWelded(t, g, &g.Meshes[i])
		}
	}
	if meshes == 0 || faces == 0 {
		t.Errorf("%d meshes, %d steps' faces", meshes, faces)
	}
}

// holdWelded holds a mesh to the weld and tells how many steps' faces it has
func holdWelded(t *testing.T, g *mapfile.Ground, m *mapfile.GroundMesh) int {
	t.Helper()
	type at [2]int32
	type ah [3]int32
	n := len(m.Vertices) / mapfile.VertexWords
	place := func(v uint32) at {
		w := m.Vertices[mapfile.VertexWords*v:]
		return at{int32(w[0]<<8) >> 8, int32(w[1]<<8) >> 8}
	}
	high := func(v uint32) int32 { return int32(m.Vertices[mapfile.VertexWords*v+2] & 0xffff) }
	var ps []at
	for v := range uint32(n) {
		ps = append(ps, place(v))
	}
	slices.SortFunc(ps, func(a, b at) int { return int(cmpAt(a, b)) })
	ps = slices.Compact(ps)
	for k, p := range ps {
		for j := k + 1; j < len(ps) && ps[j][0] <= p[0]+weldReach; j++ {
			if d := ps[j][1] - p[1]; d >= -weldReach && d <= weldReach {
				t.Errorf("the mesh of %v at L%d keeps places %v and %v a unit or two apart",
					m.Square, m.Finest, p, ps[j])
			}
		}
	}
	// a step's face is upright and faces level; an upright sliver of the ground, a corner
	// told at heights apart welded, faces up
	wall := func(k int) bool {
		a, b, c := place(m.Indices[k]), place(m.Indices[k+1]), place(m.Indices[k+2])
		return (a == b || b == c || a == c) &&
			math.Abs(float64(g.Vertex(m, int(m.Indices[k])).Up[2])) < 0.05
	}
	// the ground's vertices by place and height, and the steps' faces
	ground := map[ah]map[uint32]bool{}
	firsts := map[uint32]bool{}
	edges := map[[2]at]int{}
	var walls, grounds []int
	for k := 0; k < len(m.Indices); k += 3 {
		if wall(k) {
			walls = append(walls, k)
			continue
		}
		grounds = append(grounds, k)
		firsts[m.Indices[k]] = true
		for e := range 3 {
			v := m.Indices[k+e]
			key := ah{place(v)[0], place(v)[1], high(v)}
			if ground[key] == nil {
				ground[key] = map[uint32]bool{}
			}
			ground[key][v] = true
			p, q := place(v), place(m.Indices[k+(e+1)%3])
			if p == q {
				continue
			}
			if cmpAt(q, p) < 0 {
				p, q = q, p
			}
			edges[[2]at{p, q}]++
		}
	}
	for key, vs := range ground {
		if len(vs) > 1 {
			// all but one a triangle's first, of a kind its own
			others := 0
			for v := range vs {
				if !firsts[v] {
					others++
				}
			}
			if others > 1 {
				t.Errorf("the mesh of %v at L%d keeps %d vertices of the ground at %v", m.Square,
					m.Finest, len(vs), key)
			}
		}
	}
	inner := grown(m.Square, -20)
	in := func(p at) bool {
		return inSquare(geom.NewVec(g.Origin.X+float32(p[0])*mapfile.PlaceUnit,
			g.Origin.Y+float32(p[1])*mapfile.PlaceUnit), inner)
	}
	for e, count := range edges {
		if count == 1 && in(e[0]) && in(e[1]) {
			t.Errorf("the mesh of %v at L%d keeps an edge %v of one triangle alone", m.Square,
				m.Finest, e)
		}
	}
	if len(walls) > 0 {
		on := locatorOf(g, m, grounds)
		for _, k := range walls {
			holdFacing(t, g, m, k, on)
		}
	}
	return len(walls)
}

func cmpAt(a, b [2]int32) int32 {
	if a[0] != b[0] {
		return a[0] - b[0]
	}
	return a[1] - b[1]
}

// holdFacing holds a step's face to its lower side: the ground just off its edge the way it
// faces lies no higher than the ground as far off the other way
func holdFacing(t *testing.T, g *mapfile.Ground, m *mapfile.GroundMesh, k int, on *locator) {
	t.Helper()
	var vs [3]mapfile.GroundVertex
	for e := range 3 {
		vs[e] = g.Vertex(m, int(m.Indices[k+e]))
	}
	a, b := vs[0].At, vs[2].At
	if a == b {
		a = vs[1].At
	}
	if a == b {
		return
	}
	up := vs[0].Up
	// a millimetre off: a step's face of a few centimetres may stand on a slope of one or two
	mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
	const off = 0.001
	ahead, ok1 := on.at(mid.Add(geom.NewVec(up[0]*off, up[1]*off)))
	behind, ok2 := on.at(mid.Sub(geom.NewVec(up[0]*off, up[1]*off)))
	if ok1 && ok2 && ahead > behind+0.005 {
		t.Errorf("a step's face at %v faces %v, its ground %g high, behind it %g", mid, up,
			ahead, behind)
	}
}

// locator finds the ground's height in a mesh at a place, its triangles by the metre squares
// their boxes meet
type locator struct {
	tris [][3]mapfile.GroundVertex
	by   map[[2]int32][]int32
}

func locatorOf(g *mapfile.Ground, m *mapfile.GroundMesh, ground []int) *locator {
	l := &locator{by: map[[2]int32][]int32{}}
	for _, k := range ground {
		var vs [3]mapfile.GroundVertex
		for e := range 3 {
			vs[e] = g.Vertex(m, int(m.Indices[k+e]))
		}
		i := int32(len(l.tris))
		l.tris = append(l.tris, vs)
		lo := geom.NewVec(min(vs[0].At.X, vs[1].At.X, vs[2].At.X),
			min(vs[0].At.Y, vs[1].At.Y, vs[2].At.Y))
		hi := geom.NewVec(max(vs[0].At.X, vs[1].At.X, vs[2].At.X),
			max(vs[0].At.Y, vs[1].At.Y, vs[2].At.Y))
		for x := int32(math.Floor(float64(lo.X))); x <= int32(math.Floor(float64(hi.X))); x++ {
			for y := int32(math.Floor(float64(lo.Y))); y <= int32(math.Floor(float64(hi.Y))); y++ {
				l.by[[2]int32{x, y}] = append(l.by[[2]int32{x, y}], i)
			}
		}
	}
	return l
}

func (l *locator) at(p geom.Vec) (float32, bool) {
	sq := [2]int32{int32(math.Floor(float64(p.X))), int32(math.Floor(float64(p.Y)))}
	for _, i := range l.by[sq] {
		vs := l.tris[i]
		ax, ay := float64(vs[0].At.X), float64(vs[0].At.Y)
		bx, by := float64(vs[1].At.X), float64(vs[1].At.Y)
		cx, cy := float64(vs[2].At.X), float64(vs[2].At.Y)
		d := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
		if d == 0 {
			continue
		}
		x, y := float64(p.X), float64(p.Y)
		w1 := ((x-ax)*(cy-ay) - (cx-ax)*(y-ay)) / d
		w2 := ((bx-ax)*(y-ay) - (x-ax)*(by-ay)) / d
		if w1 < 0 || w2 < 0 || w1+w2 > 1 {
			continue
		}
		return float32((1-w1-w2)*float64(vs[0].Height) + w1*float64(vs[1].Height) +
			w2*float64(vs[2].Height)), true
	}
	return 0, false
}

// TestACornerMendedIntoAnEdgeWhereRoadsLieTakesTheEdgesWayUp holds a triangle of the ground
// split at a corner another surface tells on its edge to its own shade: the corner's way up
// is the edge's there, a sliver's or a bank's own tipping nothing of the ground beside it.
func TestACornerMendedIntoAnEdgeWhereRoadsLieTakesTheEdgesWayUp(t *testing.T) {
	const step = 0.002
	word := func(x, y float32, up [3]float32) [mapfile.VertexWords]uint32 {
		w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: geom.NewVec(x, y), Height: 1, Up: up},
			geom.NewVec(0, 0), 0, step)
		if !ok {
			t.Fatalf("the vertex at %g, %g not packed", x, y)
		}
		return w
	}
	flat, tipped := [3]float32{0, 0, 1}, unit3(-0.99, 0.04, 0.16)
	a, b, c := word(0, 0, flat), word(10, 0, flat), word(5, 10, flat)
	m, d := word(5, 0, tipped), word(5, -10, flat)
	tris := []packed{{a, b, c}, {a, d, m}, {m, d, b}}
	ups := func(w [mapfile.VertexWords]uint32) uint32 { return w[2] >> 16 }
	amid := func(got []packed) (found []uint32) {
		for _, tr := range got {
			// the big triangle's pieces: those with its far corner
			if !slices.Contains(tr[:], c) {
				continue
			}
			for _, w := range tr {
				if w[0]&0xffffff == m[0]&0xffffff && w[1]&0xffffff == m[1]&0xffffff {
					found = append(found, ups(w))
				}
			}
		}
		return found
	}
	got := amid(mendedBy(tris, mendChainRoad, 1))
	if len(got) != 2 || got[0] != ups(a) || got[1] != ups(a) {
		t.Fatalf("the corner mended into the edge told ways up %x, the edge's %x", got, ups(a))
	}
	if got := amid(mended(tris)); len(got) != 2 || got[0] != ups(m) || got[1] != ups(m) {
		t.Fatalf("with no road on the ground the corner told ways up %x, its own %x", got,
			ups(m))
	}
}

// flatWord is a level corner of a test's ground, a metre high
func flatWord(t *testing.T, x, y float32) [mapfile.VertexWords]uint32 {
	t.Helper()
	w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: geom.NewVec(x, y), Height: 1,
		Up: [3]float32{0, 0, 1}}, geom.NewVec(0, 0), 0, 0.002)
	if !ok {
		t.Fatalf("the vertex at %g, %g not packed", x, y)
	}
	return w
}

func TestATriangleWithCornersOnTwoOfItsEdgesWhereRoadsLieTakesBothAtOnceEachPieceOnce(
	t *testing.T) {
	a, b, c := flatWord(t, 0, 0), flatWord(t, 10, 0), flatWord(t, 5, 10)
	m, d := flatWord(t, 5, 0), flatWord(t, 5, -10)
	n, e := flatWord(t, 7.5, 5), flatWord(t, 15, 5)
	// the big triangle twice, as a sliver beside it cut alike would leave its pieces
	tris := []packed{{a, b, c}, {a, b, c}, {a, d, m}, {m, d, b}, {b, e, n}, {n, e, c}}
	got := mendedBy(tris, mendChainRoad, 1)
	if len(got) != 7 {
		t.Fatalf("%d triangles of a triangle cut at two corners and four beside it", len(got))
	}
	for _, tr := range got {
		if slices.Contains(tr[:], a) && slices.Contains(tr[:], b) ||
			slices.Contains(tr[:], b) && slices.Contains(tr[:], c) {
			t.Fatalf("a triangle keeps an edge whole a corner stands on: %v", tr)
		}
	}
	if got := mended(tris[1:]); len(got) != 6 {
		t.Fatalf("with no road on the ground %d triangles, the triangle cut at one edge a pass",
			len(got))
	}
}

func TestACornerAWeldsMoveOffAnEdgeIsPutInItWhereRoadsLie(t *testing.T) {
	a, b, c := flatWord(t, 0, 0), flatWord(t, 10, 0), flatWord(t, 5, 10)
	// three units of a file under the edge: farther than a weld reaches
	m, d := flatWord(t, 5, -3*mapfile.PlaceUnit), flatWord(t, 5, -10)
	tris := []packed{{a, b, c}, {a, d, m}, {m, d, b}}
	holds := func(got []packed) int {
		n := 0
		for _, tr := range got {
			if slices.Contains(tr[:], c) && slices.Contains(tr[:], m) {
				n++
			}
		}
		return n
	}
	if n := holds(mendedBy(tris, mendChainRoad, 1)); n != 2 {
		t.Fatalf("%d pieces of the triangle over the edge hold the corner under it", n)
	}
	if n := holds(mended(tris)); n != 0 {
		t.Fatalf("with no road on the ground %d pieces hold a corner off the edge", n)
	}
}
