package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// state is how much of a part of the ground is laid
type state uint8

const (
	bare state = iota
	outlined
	full
)

// the rung the outline's points begin at: eight times as far apart as the finest, as the
// map's overview has its heights
const outlineFrom = 3

// part is a square of the ground laid on its own: what stands of it, what is wanted, what is
// being worked out, how long it has stood finer than wanted, whether any camera sees it and
// whether the picture shown has the plane standing in it, and the board's points, plain roads'
// points and masks that are its
type part struct {
	box      geom.AABB
	state    state
	want     state
	building state
	origins  []plane.Origin
	sectors  []int
	idle     int
	seen     bool
	drawn    bool
	points   []int
	plain    []int
	masks    []int
}

type built struct {
	part  int
	state state
	l     *laying
}

// cut lays out the parts, the ground's squares of the map's tile, and the board in them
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
	g.layBoard()
}

func (g *ground) partAt(at geom.Vec) int {
	x := min(max(int(at.X/g.tile), 0), g.pcols-1)
	y := min(max(int(at.Y/g.tile), 0), g.prows-1)
	return y*g.pcols + x
}

// make works a part out at a state, apart from the plane: any goroutine may
func (g *ground) make(i int, s state) *laying {
	p := &g.parts[i]
	l := &laying{}
	b := g.boardOf(i)
	if s == outlined {
		l.terrain = plane.Coarse(p.box, g.m.Apart, g.m.Seed, g.m.Far, g.m.Rungs,
			min(outlineFrom, g.m.Rungs-1))
		// an outline is seen and no more: the game's cells are the full parts' alone
		for i := range l.terrain {
			l.terrain[i].Drawn = true
		}
	} else {
		l.terrain = plane.Relief(p.box, g.m.Apart, g.m.Seed, g.m.Ground, g.m.Rungs)
		// the points the heights ask for more finely than a board needs are the picture's
		for k := range l.terrain {
			l.terrain[k].Drawn = l.terrain[k].Keep < g.within
		}
		g.flatten(i, l.terrain, b)
	}
	l.steps = stepsOf(b, s)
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
	a.ground = plane.TerrainPart(g.serial << kindBits)
	g.serial++
	a.origins = make([]plane.Origin, Kinds)
	for k := range Kinds {
		a.origins[k] = originOf(g.serial, k)
	}
	p.origins = append(append(p.origins, a.ground), a.origins...)
	for _, s := range b.l.steps {
		if s.mask {
			g.plane.Mask(a.origins[Ground], s.outline)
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
		g.plane.Put(a.origins[s.kind], s.points...)
		points -= len(s.points)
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
