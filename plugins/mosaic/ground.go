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
	g.m.heldKeep(g.parts[i].box, l.terrain, g.within)
	if count, _ := g.m.estates.Count(); count > 0 {
		for k := range l.terrain {
			l.terrain[k].Height = g.m.estates.Level(l.terrain[k].At, l.terrain[k].Height)
		}
	}
	g.flatten(i, l.terrain, b)
	// a terrace's ground at its plane's heights, the open ground beside it banked to it, the
	// points standing as its heights chose them
	for k := range l.terrain {
		if z, ok := g.m.terraces.at(l.terrain[k].At); ok {
			l.terrain[k].Height = z
		} else {
			l.terrain[k].Height += g.m.terraces.banked(l.terrain[k].At)
		}
	}
	// by a terrace's edge and on its bank every point of the ground stands, so no fan of long
	// triangles meets a wall's foot or crosses a bank
	if t := g.m.terraces; t != nil && (t.feet > 0 || t.bank != nil) {
		finest := math.Nextafter32(g.within, 0)
		for k := range l.terrain {
			if p := &l.terrain[k]; !p.Drawn && (t.feet > 0 && t.nearEdge(p.At, t.feet) ||
				t.banked(p.At) != 0 && t.on(p.At) < 0) {
				p.Drawn, p.Keep = true, min(p.Keep, finest)
			}
		}
	}
	// a row of points just past every edge of a terrace or an apron standing apart from the
	// ground or banked, and along every bank's foot, so the ground beside it stands at its own
	// heights
	choosing := g.m.choosing()
	bankedAt := func(at geom.Vec) float32 { return choosing(at) + g.m.terraces.banked(at) }
	rows := g.m.terraces.edgeRows(g.parts[i].box, bankedAt, math.Nextafter32(g.within, 0))
	l.terrain = append(l.terrain, rows...)
	// a row's point on a terrace or an apron keeps the height of the ground across the edge
	paired := map[geom.Vec]float32{}
	for _, p := range rows {
		if g.m.terraces.on(p.At) >= 0 {
			paired[p.At] = p.Height
		}
	}
	// the ground's own points of the game's left standing in a stream's corridor, which lie on
	// its bank once the sea has told their heights, but those holding a road's strip's edge
	var sloped map[geom.Vec]bool
	var banked func(at geom.Vec, h float32) float32
	if bd := g.beds; bd != nil {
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
		// a road's strip in a stream's corridor on a side, within bedRoom along it, holds the
		// wall there, as lay's rows find it
		held := func(s bedSample, side float32) bool {
			ahead := geom.NewVec(s.across.Y, -s.across.X)
			c := s.clear()
			var lo, hi geom.Vec
			for i, o := range [...]float32{s.edge(), c} {
				for j, a := range [...]float32{-bedRoom, bedRoom} {
					p := geom.NewVec(s.at.X+s.across.X*side*o+ahead.X*a,
						s.at.Y+s.across.Y*side*o+ahead.Y*a)
					if i+j == 0 {
						lo, hi = p, p
					}
					lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
					hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
				}
			}
			for y := int32(lo.Y / bedRoom); y <= int32(hi.Y/bedRoom); y++ {
				for x := int32(lo.X / bedRoom); x <= int32(hi.X/bedRoom); x++ {
					for _, q := range strips[[2]int32{x, y}] {
						d := q.Sub(s.at)
						o := (d.X*s.across.X + d.Y*s.across.Y) * side
						if a := d.X*ahead.X + d.Y*ahead.Y; o > s.edge() && o <= c &&
							a >= -bedRoom && a <= bedRoom {
							return true
						}
					}
				}
			}
			return false
		}
		banked = func(at geom.Vec, h float32) float32 {
			return bd.banked(at, h, g.m.Ground, held)
		}
		sloped = map[geom.Vec]bool{}
		kept := l.terrain[:0]
		for _, p := range l.terrain {
			if bd.clears(p.At) {
				if p.Drawn {
					continue
				}
				l.posts = append(l.posts, p.At)
				if !holds(p.At) {
					sloped[p.At] = true
				}
			}
			kept = append(kept, p)
		}
		l.terrain = kept
		// the picture's own points of the land beside a road give way too, but those holding
		// the edge of a road's strip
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
	var shore []step
	if c := g.m.coast; c != nil {
		// the sea is a step of its own, no corner of it reading the land's heights; the
		// picture's own points give way to the shore's pairs, whose cells alone meet on the line,
		// and in the sea to its row
		kept := l.terrain[:0]
		crowd := map[[2]int32][]geom.Vec{}
		// the points of the land's not the pairs' near the line, which would reach out over it
		// between pairs shoreMost apart
		crowding := func(at geom.Vec) {
			if c.land(at) && c.near(at, shoreMost/2) {
				sq := [2]int32{int32(at.X / shoreMost), int32(at.Y / shoreMost)}
				crowd[sq] = append(crowd[sq], at)
			}
		}
		for _, p := range l.terrain {
			land := c.land(p.At)
			if p.Drawn && (c.near(p.At, shoreMost/2) || !land && c.near(p.At, shoreRow)) {
				continue
			}
			if z, ok := paired[p.At]; ok {
				p.Height = z
			} else {
				p.Height = g.m.Ground(p.At)
			}
			if !land {
				p.Step = seaStep
			}
			if !p.Drawn {
				crowding(p.At)
			}
			kept = append(kept, p)
		}
		// the board's picture alone of the land beside its roads gives way to the sea, and the
		// sea's side of the shore to a road's own strip over the water
		overSea := map[[2]int32][]geom.Vec{}
		for _, pts := range []*[]site.Point{&b.points, &b.plain} {
			kept := (*pts)[:0]
			for _, p := range *pts {
				land := c.land(p.At)
				if !open(p.Kind) && !land {
					sq := [2]int32{int32(p.At.X / shoreMost), int32(p.At.Y / shoreMost)}
					overSea[sq] = append(overSea[sq], p.At)
				}
				if !p.Drawn || !open(p.Kind) || land {
					crowding(p.At)
					kept = append(kept, p)
				}
			}
			*pts = kept
		}
		near := func(by map[[2]int32][]geom.Vec, at geom.Vec, r float32) bool {
			x, y := int32(at.X/shoreMost), int32(at.Y/shoreMost)
			for j := y - 1; j <= y+1; j++ {
				for i := x - 1; i <= x+1; i++ {
					for _, q := range by[[2]int32{i, j}] {
						if d := q.Sub(at); d.X*d.X+d.Y*d.Y < r*r {
							return true
						}
					}
				}
			}
			return false
		}
		within := func(at geom.Vec, r float32) bool { return near(crowd, at, r) }
		dry, wet, row := c.shore(g.parts[i].box,
			geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height)), g.m.Ground,
			func(at geom.Vec) bool { return within(at, shoreMost/2) })
		// the sea's side of the shore stands under the board's masks, its pairs' points laid as
		// the sea's, and so do its pairs' points of the land with no other near them, which
		// alone hold the land there
		masked := func(at geom.Vec) bool {
			for _, m := range b.masks {
				if inRings([][]geom.Vec{m}, at) {
					return true
				}
			}
			return false
		}
		for _, p := range dry {
			if masked(p.At) && !within(p.At, shoreApart) {
				row = append(row, p)
			} else {
				kept = append(kept, p)
			}
		}
		l.terrain = kept
		for _, pts := range []*[]plane.Point{&wet, &row} {
			kept := (*pts)[:0]
			for _, p := range *pts {
				if !near(overSea, p.At, shoreMost/2) {
					kept = append(kept, p)
				}
			}
			*pts = kept
		}
		shore = []step{{kind: Sea, points: wet}, {kind: Ground, points: row}}
	}
	if len(sloped) > 0 {
		for k := range l.terrain {
			if p := &l.terrain[k]; p.Step == 0 && sloped[p.At] {
				p.Height = banked(p.At, p.Height)
			}
		}
	}
	l.steps = append(stepsOf(b), shore...)
	return l
}

// put lays a part worked out on the plane: its masks first, so its terrain never stands under
// them, then its terrain's points, the board's and the sea's side of its shore
func (g *ground) put(i int, l *laying) {
	p := &g.parts[i]
	g.serial++
	terrain := plane.TerrainPart(g.serial << kindBits)
	g.serial++
	origins := make([]plane.Origin, Kinds)
	for k := range Kinds {
		origins[k] = originOf(g.serial, k)
	}
	// the shore's pairs' points of the sea, laid as the sea's, are the ground's own told apart
	origins[Sea] = origins[Ground] | shoreWet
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
