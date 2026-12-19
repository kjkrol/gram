package model

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/gram/model/internal/gltf"
)

// Span is a box of a mesh's plan, square to the mesh: from Min to Max, world units off the
// middle of its foot, under the Name its node has in the file.
type Span struct {
	Name     string
	Min, Max [3]float32
}

// Holds reports whether p lies in the span, within by of it.
func (b Span) Holds(p [3]float32, by float32) bool {
	for k := range 3 {
		if p[k] < b.Min[k]-by || p[k] > b.Max[k]+by {
			return false
		}
	}
	return true
}

// Flight is a flight of stairs of a mesh's plan: the box it spans, from its foot at the box's
// bottom to its head at the top, and the Way its first leg climbs, a unit along the mesh's x or
// y. Its Line runs from its foot through where it turns to its head, Wide wide, turning on a
// landing where Landing says so of a point.
type Flight struct {
	Span
	Way     [2]float32
	Line    [][2]float32
	Wide    float32
	Landing []bool
}

// Plan is what a mesh's file says of its inside: its Rooms, the Doors between them and out of
// them (the openings), its flights of Stairs and where its Lamps hang. Leaf reports a door's
// leaf, the part of the mesh that turns about the upright line through Hinge (Bent).
type Plan struct {
	Rooms  []Span
	Doors  []Span
	Stairs []Flight
	Lamps  [][3]float32
	Leaf   bool
	Hinge  [3]float32
}

// LeafReach is how far a mesh's leaf turns about its hinge either way, radians.
const LeafReach = 0.55 * math.Pi

// Entrance is the number of the door among Doors its leaf hangs in, the one nearest its Hinge;
// -1 where it has no leaf or no door.
func (p Plan) Entrance() int {
	if !p.Leaf || len(p.Doors) == 0 {
		return -1
	}
	far := func(d Span) float32 {
		x := max(d.Min[0]-p.Hinge[0], p.Hinge[0]-d.Max[0], 0)
		y := max(d.Min[1]-p.Hinge[1], p.Hinge[1]-d.Max[1], 0)
		return float32(math.Hypot(float64(x), float64(y)))
	}
	best := 0
	for i, d := range p.Doors[1:] {
		if far(d) < far(p.Doors[best]) {
			best = i + 1
		}
	}
	return best
}

// Storeys are the storeys its Rooms stand on, the ground floor's 0, a room's by its own number,
// and how many there are: a room whose floor lies over the lowest of the storey below by more
// than half that room's height is of the next.
func (p Plan) Storeys() ([]int, int) {
	order := make([]int, len(p.Rooms))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(p.Rooms[a].Min[2], p.Rooms[b].Min[2])
	})
	out := make([]int, len(p.Rooms))
	storey, floor, tall := -1, float32(math.Inf(-1)), float32(0)
	for _, i := range order {
		r := p.Rooms[i]
		if storey < 0 || r.Min[2] > floor+tall/2 {
			storey, floor, tall = storey+1, r.Min[2], r.Max[2]-r.Min[2]
		}
		out[i] = storey
	}
	return out, storey + 1
}

// Plan is what the mesh's file says of its inside, empty of a file that says nothing: its
// nodes drawn in nothing and named from "room", "door" and "stairs", each the box of a cube
// empty, and from "lamp", a point; its part named from "leaf" is a door's, hung on its origin.
// A flight's cube is its first leg, climbing along its x, the points hung on it, by their names,
// where its line turns and its head, a turn on a landing where its name holds "landing"; a part
// hung on a room's cube is that room's wherever it lies.
func (m Mesh) Plan() Plan {
	var out Plan
	told := m.mesh.Plan
	for _, b := range told.Rooms {
		out.Rooms = append(out.Rooms, m.spanOf(b))
	}
	for _, b := range told.Doors {
		out.Doors = append(out.Doors, m.spanOf(b))
	}
	for _, b := range told.Stairs {
		out.Stairs = append(out.Stairs, m.flightOf(b))
	}
	for _, at := range told.Lamps {
		out.Lamps = append(out.Lamps, m.frame.point(at))
	}
	if h := m.mesh.Hung; h != nil && h.Upright {
		out.Leaf, out.Hinge = true, m.frame.point(h.Hinge)
	}
	return out
}

// Panes are the boxes round the mesh's panes (Glazed) as it stands, square to it, each under its
// material's name: one a run of pane triangles joined by their corners.
func (m Mesh) Panes() []Span {
	vs, ids := m.mesh.Vertices, m.mesh.Indices
	// a pane triangle's run, joined by the places their corners share
	runOf := make([]int, len(ids)/3)
	find := func(t int) int {
		for runOf[t] != t {
			runOf[t] = runOf[runOf[t]]
			t = runOf[t]
		}
		return t
	}
	glazed := func(t int) bool {
		return vs[ids[3*t]].Glazed && vs[ids[3*t+1]].Glazed && vs[ids[3*t+2]].Glazed
	}
	first := map[[3]int64]int{}
	for t := range runOf {
		runOf[t] = t
		if !glazed(t) {
			continue
		}
		for _, i := range ids[3*t : 3*t+3] {
			at := vs[i].At
			key := [3]int64{int64(math.Round(float64(at[0]) * paneGrain)),
				int64(math.Round(float64(at[1]) * paneGrain)),
				int64(math.Round(float64(at[2]) * paneGrain))}
			if o, ok := first[key]; ok {
				runOf[find(t)] = find(o)
			} else {
				first[key] = t
			}
		}
	}
	var out []Span
	at := map[int]int{}
	for t := range runOf {
		if !glazed(t) {
			continue
		}
		r := find(t)
		k, ok := at[r]
		if !ok {
			k = len(out)
			at[r] = k
			v := vs[ids[3*t]]
			s := Span{Min: v.At, Max: v.At}
			if v.Material >= 0 && v.Material < len(m.mesh.Materials) {
				s.Name = m.mesh.Materials[v.Material]
			}
			out = append(out, s)
		}
		for _, i := range ids[3*t : 3*t+3] {
			p := vs[i].At
			for axis := range 3 {
				out[k].Min[axis] = min(out[k].Min[axis], p[axis])
				out[k].Max[axis] = max(out[k].Max[axis], p[axis])
			}
		}
	}
	return out
}

// flightOf is the flight of the box b as the mesh stands: its line from the middle of the box's
// foot end through the points hung on it, or to the middle of its head end, and the box round it
func (m Mesh) flightOf(b gltf.Box) Flight {
	// a corner's lowest bit is its node's x: the way the flight climbs; of the corners one bit
	// of the others off the first, the one level with it lies across
	var c [8][3]float32
	for k := range c {
		c[k] = m.frame.point(b.Corners[k])
	}
	across := 2
	if abs32(c[4][2]-c[0][2]) < abs32(c[2][2]-c[0][2]) {
		across = 4
	}
	way := [2]float32{c[1][0] - c[0][0], c[1][1] - c[0][1]}
	if abs32(way[0]) >= abs32(way[1]) {
		way = [2]float32{sign32(way[0]), 0}
	} else {
		way = [2]float32{0, sign32(way[1])}
	}
	a, z := c[across], c[1+across]
	f := Flight{Span: m.spanOf(b), Way: way,
		Wide: float32(math.Hypot(float64(a[0]-c[0][0]), float64(a[1]-c[0][1])))}
	f.Line = append(f.Line, [2]float32{(c[0][0] + a[0]) / 2, (c[0][1] + a[1]) / 2})
	f.Landing = append(f.Landing, false)
	for k, p := range b.Points {
		q := m.frame.point(p)
		f.Line = append(f.Line, [2]float32{q[0], q[1]})
		f.Landing = append(f.Landing, k < len(b.Landing) && b.Landing[k])
	}
	if len(b.Points) == 0 {
		f.Line = append(f.Line, [2]float32{(c[1][0] + z[0]) / 2, (c[1][1] + z[1]) / 2})
		f.Landing = append(f.Landing, false)
	}
	// the box round its band: each leg as wide as the flight, reaching past a turn by half that
	half := f.Wide / 2
	for j := range len(f.Line) - 1 {
		a, z := f.Line[j], f.Line[j+1]
		l := float32(math.Hypot(float64(z[0]-a[0]), float64(z[1]-a[1])))
		if l == 0 {
			continue
		}
		u := [2]float32{(z[0] - a[0]) / l, (z[1] - a[1]) / l}
		var back, on float32
		if j > 0 {
			back = half
		}
		if j < len(f.Line)-2 {
			on = half
		}
		for _, along := range [2]float32{-back, l + on} {
			for _, across := range [2]float32{-half, half} {
				x, y := a[0]+u[0]*along-u[1]*across, a[1]+u[1]*along+u[0]*across
				f.Min[0], f.Max[0] = min(f.Min[0], x), max(f.Max[0], x)
				f.Min[1], f.Max[1] = min(f.Min[1], y), max(f.Max[1], y)
			}
		}
	}
	return f
}

// how finely the corners of two pane triangles are told to be one place, a unit's parts
const paneGrain = 1e4

// spanOf is b as the mesh stands: the box square to the mesh round its corners
func (m Mesh) spanOf(b gltf.Box) Span {
	out := Span{Name: b.Name}
	for k, c := range b.Corners {
		p := m.frame.point(c)
		if k == 0 {
			out.Min, out.Max = p, p
		}
		for axis := range 3 {
			out.Min[axis] = min(out.Min[axis], p[axis])
			out.Max[axis] = max(out.Max[axis], p[axis])
		}
	}
	return out
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

func sign32(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}
