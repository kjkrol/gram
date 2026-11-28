package mosaic

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
)

// ground is a map's ground on a plane laid in full a few parts at a time, as the census counts
// it and a level is baked: the parts, squares of the map's tile, and the board in them
type ground struct {
	plane         *plane.Plane
	width, height float32
	m             Map
	board         *site.Board
	tile          float32
	pcols, prows  int
	parts         []part
	serial        uint64
	within        float32
	// the beds of the level's streams and channels the picture's own points give way to, nil
	// none
	beds *beds
}

// part is a square of the ground: whether it stands on the plane, under which origins, and
// the board's points, plain roads' points and masks that are its
type part struct {
	box     geom.AABB
	laid    bool
	origins []plane.Origin
	points  []int
	plain   []int
	masks   []int
	// the game's points and the board's within a bed, which stand as posts there
	posts []geom.Vec
}

func newGround(m Map, width, height float32) *ground {
	m = m.filled()
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height))
	g := &ground{plane: plane.New(edge, bucket, fullUpTo), width: width, height: height, m: m,
		within: within}
	g.plane.Show(edge, float32(math.Inf(1)))
	g.cut()
	return g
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

// stand has the parts want names stand on the plane and the others not: those no longer
// wanted taken away first, then those wanted worked out on every processor and laid in turn
func (g *ground) stand(want func(i int) bool) {
	var made []int
	for i := range g.parts {
		switch p := &g.parts[i]; {
		case want(i) == p.laid:
		case p.laid:
			g.clear(i)
		default:
			made = append(made, i)
		}
	}
	lays := make([]*laying, len(made))
	var all sync.WaitGroup
	var next atomic.Int64
	for range runtime.GOMAXPROCS(0) {
		all.Go(func() {
			for k := int(next.Add(1)) - 1; k < len(made); k = int(next.Add(1)) - 1 {
				lays[k] = g.make(made[k])
			}
		})
	}
	all.Wait()
	for k, i := range made {
		g.put(i, lays[k])
	}
}

// make works a part out in full apart from the plane: any goroutine may
func (g *ground) make(i int) *laying {
	b := g.boardOf(i)
	l := &laying{terrain: plane.Relief(g.parts[i].box, g.m.Apart, g.m.Seed, g.m.choosing(),
		g.m.Rungs)}
	// the points the heights ask for more finely than a board needs are the picture's
	for k := range l.terrain {
		l.terrain[k].Drawn = l.terrain[k].Keep < g.within
	}
	g.flatten(i, l.terrain, b)
	if bd := g.beds; bd != nil {
		kept := l.terrain[:0]
		for _, p := range l.terrain {
			if p.Drawn && bd.clears(p.At) {
				continue
			}
			if !p.Drawn && bd.clears(p.At) {
				l.posts = append(l.posts, p.At)
			}
			kept = append(kept, p)
		}
		l.terrain = kept
		// the picture's own points of the land beside a road give way too, but those holding
		// the edge of a road's strip
		strips := map[[2]int32][]geom.Vec{}
		for _, p := range b.points {
			if !open(p.Kind) {
				sq := [2]int32{int32(p.At.X / bedRoom), int32(p.At.Y / bedRoom)}
				strips[sq] = append(strips[sq], p.At)
			}
		}
		holds := func(at geom.Vec) bool {
			x, y := int32(at.X/bedRoom), int32(at.Y/bedRoom)
			for j := y - 1; j <= y+1; j++ {
				for i := x - 1; i <= x+1; i++ {
					for _, q := range strips[[2]int32{i, j}] {
						if d := q.Sub(at); d.X*d.X+d.Y*d.Y < bedRoom*bedRoom {
							return true
						}
					}
				}
			}
			return false
		}
		for _, pts := range []*[]site.Point{&b.points, &b.plain} {
			kept := (*pts)[:0]
			for _, p := range *pts {
				if bd.clears(p.At) {
					if p.Drawn && open(p.Kind) && !holds(p.At) {
						continue
					}
					l.posts = append(l.posts, p.At)
				}
				kept = append(kept, p)
			}
			*pts = kept
		}
	}
	if c := g.m.coast; c != nil {
		// the sea is a step of its own, no corner of it reading the land's heights; the
		// picture's own points give way to the shore's pairs, whose cells alone meet on the line
		kept := l.terrain[:0]
		for _, p := range l.terrain {
			if p.Drawn && c.near(p.At, shoreMost/2) {
				continue
			}
			if p.Height = g.m.Ground(p.At); !c.land(p.At) {
				p.Step = seaStep
			}
			kept = append(kept, p)
		}
		l.terrain = append(kept, c.shore(g.parts[i].box,
			geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height)), g.m.Ground)...)
	}
	l.steps = stepsOf(b)
	return l
}

// put lays a part worked out on the plane: its masks first, so its terrain never stands under
// them, then its terrain's points and the board's
func (g *ground) put(i int, l *laying) {
	p := &g.parts[i]
	g.serial++
	terrain := plane.TerrainPart(g.serial << kindBits)
	g.serial++
	origins := make([]plane.Origin, Kinds)
	for k := range Kinds {
		origins[k] = originOf(g.serial, k)
	}
	p.origins = append(append(p.origins[:0], terrain), origins...)
	for _, s := range l.steps {
		if s.mask {
			g.plane.Mask(origins[Ground], s.outline)
		}
	}
	if len(l.terrain) > 0 {
		g.plane.Put(terrain, l.terrain...)
	}
	for _, s := range l.steps {
		if !s.mask {
			g.plane.Put(origins[s.kind], s.points...)
		}
	}
	p.posts = l.posts
	p.laid = true
}

// clear takes what of a part stands off the plane
func (g *ground) clear(i int) {
	p := &g.parts[i]
	for _, o := range p.origins {
		g.plane.Remove(o)
	}
	p.origins, p.laid, p.posts = p.origins[:0], false, nil
}

// fresh has the ground laid anew on an empty plane, no part standing
func (g *ground) fresh() {
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height))
	g.plane = plane.New(edge, bucket, fullUpTo)
	g.plane.Show(edge, float32(math.Inf(1)))
	for i := range g.parts {
		g.parts[i].laid, g.parts[i].origins = false, nil
	}
}

func updated(p *plane.Plane) {
	for p.Pending() {
		p.Update(math.MaxInt)
	}
}
