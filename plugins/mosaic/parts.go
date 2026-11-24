package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/mosaic/plane"
)

// state is how much of a part of the ground is laid
type state uint8

const (
	bare state = iota
	outlined
	full
)

const (
	// the rung the outline's points begin at: eight times as far apart as the finest, as the
	// map's overview has its heights
	outlineFrom = 3
	// a stretch of a road no longer than this goes with the one beside it
	shortest = 4 * lead
)

// part is a square of the ground laid on its own: what stands of it, what is wanted, what is
// being worked out, and how long it has stood finer than wanted
type part struct {
	box      geom.AABB
	state    state
	want     state
	building state
	origins  []plane.Origin
	sectors  []int
	idle     int
	stretch  []stretch
	hubs     []int
}

// stretch is a road's path within a part, a lead at each end where it stands across a junction
// or the next stretch
type stretch struct {
	path       []geom.Vec
	head, tail float32
}

type built struct {
	part  int
	state state
	l     *laying
}

// cut lays out the parts: the ground's squares of the map's tile, each road's stretches and
// the junctions in theirs
func (g *ground) cut() {
	g.tile = g.m.Tile
	g.pcols = int(math.Ceil(float64(g.width / g.tile)))
	g.prows = int(math.Ceil(float64(g.height / g.tile)))
	g.parts = make([]part, g.pcols*g.prows)
	for i := range g.parts {
		x, y := float32(i%g.pcols)*g.tile, float32(i/g.pcols)*g.tile
		g.parts[i].box = geom.NewAABB(geom.NewVec(x, y),
			geom.NewVec(min(x+g.tile, g.width), min(y+g.tile, g.height)))
	}
	b := builder{s: g.m.Section}
	g.meetings = make([]plane.Meeting, len(g.m.Junctions))
	for k, j := range g.m.Junctions {
		arms := make([]plane.Arm, len(j.Ways))
		for i, way := range j.Ways {
			arms[i] = plane.Arm{Away: unit(way), Half: b.half()}
		}
		g.meetings[k] = plane.Meet(j.At, arms, j.Radius, lead)
		at := g.partAt(j.At)
		g.parts[at].hubs = append(g.parts[at].hubs, k)
	}
	for _, r := range g.m.Roads {
		path, head, tail := trimmed(r.Path, g.m.Junctions, g.meetings)
		for _, s := range g.stretches(path, head, tail) {
			at := g.partAt(along(s.path, length(s.path)/2))
			g.parts[at].stretch = append(g.parts[at].stretch, s)
		}
	}
}

func (g *ground) partAt(at geom.Vec) int {
	x := min(max(int(at.X/g.tile), 0), g.pcols-1)
	y := min(max(int(at.Y/g.tile), 0), g.prows-1)
	return y*g.pcols + x
}

// stretches cuts a road's path where it crosses from a part into the next, a lead either
// side of each cut; a stretch too short to stand goes with the one before it
func (g *ground) stretches(path []geom.Vec, head, tail float32) []stretch {
	var cuts []float32
	var run float32
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		d := b.Sub(a)
		seg := f32.Sqrt(d.X*d.X + d.Y*d.Y)
		var ts []float32
		for axis := 0; axis < 2; axis++ {
			from, to := a.X, b.X
			if axis == 1 {
				from, to = a.Y, b.Y
			}
			lo, hi := min(from, to), max(from, to)
			for line := (f32.Floor(lo/g.tile) + 1) * g.tile; line < hi; line += g.tile {
				if line > lo {
					ts = append(ts, (line-from)/(to-from))
				}
			}
		}
		slices.Sort(ts)
		for _, t := range ts {
			cuts = append(cuts, run+t*seg)
		}
		run += seg
	}
	total := run
	// the cuts that leave a stretch long enough either side
	kept := cuts[:0]
	last := float32(0)
	for _, c := range cuts {
		if c-last >= shortest && total-c >= shortest {
			kept = append(kept, c)
			last = c
		}
	}
	var out []stretch
	from, lead0 := float32(0), head
	for _, c := range append(kept, total) {
		s := stretch{path: between(path, from, c), head: lead0, tail: lead}
		if c == total {
			s.tail = tail
		}
		out = append(out, s)
		from, lead0 = c, lead
	}
	return out
}

func length(path []geom.Vec) float32 {
	var l float32
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		l += f32.Sqrt(d.X*d.X + d.Y*d.Y)
	}
	return l
}

// along is the place a way along a path
func along(path []geom.Vec, way float32) geom.Vec {
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		seg := f32.Sqrt(d.X*d.X + d.Y*d.Y)
		if way <= seg || k == len(path)-1 {
			t := min(max(way/seg, 0), 1)
			return geom.NewVec(path[k-1].X+d.X*t, path[k-1].Y+d.Y*t)
		}
		way -= seg
	}
	return path[0]
}

// between is a path from one way along it to another
func between(path []geom.Vec, from, to float32) []geom.Vec {
	out := []geom.Vec{along(path, from)}
	var run float32
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		run += f32.Sqrt(d.X*d.X + d.Y*d.Y)
		if run > from+1e-3 && run < to-1e-3 {
			out = append(out, path[k])
		}
	}
	return append(out, along(path, to))
}

// make works a part out at a state, apart from the plane: any goroutine may
func (g *ground) make(i int, s state) *laying {
	p := &g.parts[i]
	l := &laying{}
	height := g.m.Ground
	if s == outlined {
		height = g.m.Far
		l.terrain = plane.Coarse(p.box, g.m.Apart, g.m.Seed, height, g.m.Rungs,
			min(outlineFrom, g.m.Rungs-1))
		// an outline is seen and no more: the game's cells are the full parts' alone
		for i := range l.terrain {
			l.terrain[i].Drawn = true
		}
	} else {
		l.terrain = plane.Relief(p.box, g.m.Apart, g.m.Seed, height, g.m.Rungs)
		// the points the heights ask for more finely than a board needs are the picture's
		for i := range l.terrain {
			l.terrain[i].Drawn = l.terrain[i].Keep < g.within
		}
	}
	b := builder{into: l, s: g.m.Section, grade: graded(height), seed: g.m.Seed, full: s == full}
	for _, st := range p.stretch {
		b.road(st.path, st.head, st.tail)
	}
	for _, k := range p.hubs {
		b.junction(g.m.Junctions[k], g.meetings[k])
	}
	l.things = b.thing
	return l
}

// applying is a part being laid, a few points a step
type applying struct {
	built
	origins []plane.Origin
	ground  plane.Origin
	terrain int
	step    int
}

// begin takes what stands of a part away and starts laying what was built of it: its masks
// at once, so its terrain never shows under them
func (g *ground) begin(b built) {
	p := &g.parts[b.part]
	for _, o := range p.origins {
		g.plane.Remove(o)
	}
	p.origins = p.origins[:0]
	if p.state == full {
		g.full--
	}
	p.state = bare
	if b.l == nil {
		return
	}
	a := &applying{built: b}
	g.serial++
	a.ground = plane.TerrainPart(g.serial << 3)
	a.origins = make([]plane.Origin, b.l.things*int(Kinds))
	for t := 0; t < b.l.things; t++ {
		g.serial++
		for k := Kind(0); k < Kinds; k++ {
			a.origins[t*int(Kinds)+int(k)] = originOf(g.serial, k)
		}
	}
	p.origins = append(append(p.origins, a.ground), a.origins...)
	for _, s := range b.l.steps {
		if s.mask {
			g.plane.Mask(a.origins[s.thing*int(Kinds)], s.outline)
		}
	}
	g.applying = a
}

// carry puts up to points of the part being laid into the plane and reports whether it is
// all there
func (g *ground) carry(points int) bool {
	a := g.applying
	l := a.l
	for a.terrain < len(l.terrain) && points > 0 {
		n := min(points, len(l.terrain)-a.terrain)
		chunk := l.terrain[a.terrain : a.terrain+n]
		g.plane.Put(a.ground, chunk...)
		for _, pt := range chunk {
			g.low, g.high = min(g.low, pt.Height), max(g.high, pt.Height)
		}
		a.terrain += n
		points -= n
	}
	if a.terrain < len(l.terrain) {
		return false
	}
	for ; a.step < len(l.steps) && points > 0; a.step++ {
		s := l.steps[a.step]
		if s.mask {
			continue
		}
		pts := s.points
		if s.outline != nil {
			pts = g.plane.Inside(s.outline, pts, s.within)
		}
		g.plane.Put(a.origins[s.thing*int(Kinds)+int(s.kind)], pts...)
		points -= len(pts)
	}
	if a.step < len(l.steps) {
		return false
	}
	p := &g.parts[a.part]
	p.state = a.state
	if p.state == full {
		g.full++
	}
	g.applying = nil
	return true
}
