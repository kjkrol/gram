package mosaic

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/mosaic/plane"
)

// ground is the plane and how each of the world's sectors shows it: at what tolerance, and
// whether its triangles wait to be laid anew
type ground struct {
	plane     *plane.Plane
	cfg       Config
	width     float32
	height    float32
	low, high float32
	look      Look
	sectors   []sector
	cols      int
	side      float32
	waiting   []int
	triangles int
	settled   bool
	// the sectors waiting to be laid anew, and whether some laid wait for the rest
	stale  int
	staged bool

	// the map, its roads laid as the board, and the parts it is laid in, a part a square of
	// its tile
	m            Map
	board        *site.Board
	tile         float32
	pcols, prows int
	parts        []part
	full         int
	serial       uint64
	within       float32
	// the parts worked out and waiting to be laid, the one being laid, and the worker's ends
	ready    []built
	applying *applying
	jobs     chan built
	done     chan built
	asked    int
	// whether the ground told from afar is laid for the look, and whether the parts' word to
	// the shaders changed since the renderer took it
	farLaid bool
	marked  bool
}

// levels is where the world's sectors lie and how finely each is seen
type levels interface {
	SectorsLen() int
	SectorSide() float32
	LevelAt(x, y float32) lod.Level
}

type sector struct {
	box       geom.AABB
	part      int
	tolerance float32
	wanted    float32
	shown     bool
	stale     bool
	triangles int
}

// floats a triangle: its three corners, a colour's channel riding with each, and the way up
// off the ground at each, the shade its kind takes riding with them
const triangleFloats = 24

func newGround(m Map, width, height float32, cfg Config) *ground {
	m = m.filled()
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height))
	g := &ground{plane: plane.New(edge, bucket, fullUpTo), cfg: cfg, width: width,
		height: height, look: DefaultLook, m: m, within: within}
	g.plane.Show(edge, float32(math.Inf(1)))
	g.cut()
	// the span from afar, widened by what is laid
	g.low, g.high = float32(math.Inf(1)), float32(math.Inf(-1))
	for x := float32(0); x <= width; x += g.tile / 8 {
		for y := float32(0); y <= height; y += g.tile / 8 {
			h := m.Far(geom.NewVec(x, y))
			g.low, g.high = min(g.low, h), max(g.high, h)
		}
	}
	return g
}

func (g *ground) paint(look Look) {
	g.look = look
	g.farLaid = false
	for i := range g.sectors {
		g.sectors[i].stale = true
	}
	g.stale = len(g.sectors)
}

// lay cuts the ground into the world's sectors, once they are known
func (g *ground) lay(r levels) bool {
	if g.sectors != nil {
		return true
	}
	n, side := r.SectorsLen(), r.SectorSide()
	if n == 0 || side <= 0 {
		return false
	}
	g.side, g.cols = side, int(math.Ceil(float64(g.width/side)))
	g.sectors = make([]sector, n)
	for i := range g.sectors {
		x, y := float32(i%g.cols)*side, float32(i/g.cols)*side
		box := geom.NewAABB(geom.NewVec(x, y),
			geom.NewVec(min(x+side, g.width), min(y+side, g.height)))
		at := g.partAt(middle(box))
		g.sectors[i] = sector{box: box, part: at}
		g.parts[at].sectors = append(g.parts[at].sectors, i)
	}
	return true
}

func middle(box geom.AABB) geom.Vec {
	return geom.NewVec((box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2)
}

// survey says what each part is wanted as, by the finest any of its sectors is seen: full
// where one is seen finer than a road's ribbon, outlined where one is seen at all short of the
// config's Afar, bare where none is (drawn from afar where one is seen). A part stands finer
// than wanted a while, and of the full ones no more than the config holds.
func (g *ground) survey(r levels) {
	for i := range g.parts {
		p := &g.parts[i]
		want, seen := bare, false
		for _, k := range p.sectors {
			mid := middle(g.sectors[k].box)
			level := min(r.LevelAt(mid.X, mid.Y), lod.Omitted)
			seen = seen || level < lod.Omitted
			switch {
			case level >= g.cfg.Afar:
			case g.cfg.Tolerances[level] < plainly:
				want = full
			case level < lod.Omitted && want < outlined:
				want = outlined
			}
		}
		if seen != p.seen {
			p.seen, g.marked = seen, true
		}
		switch {
		case want >= p.want:
			p.want, p.idle = want, 0
		case p.idle < g.cfg.Linger:
			p.idle++
		default:
			p.want = want
		}
	}
	// over the full ones the config holds, those idle longest go down to an outline
	for over := g.wanted(full) - g.cfg.Full; over > 0; over-- {
		worst := -1
		for i := range g.parts {
			p := &g.parts[i]
			if p.want == full && p.idle > 0 && (worst < 0 || p.idle > g.parts[worst].idle) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		g.parts[worst].want = outlined
	}
}

func (g *ground) wanted(s state) (n int) {
	for i := range g.parts {
		if g.parts[i].want == s {
			n++
		}
	}
	return n
}

// order has every part not as wanted worked out: on the worker, or here and now, on every
// processor, where wait is set. What the worker has done since is taken in.
func (g *ground) order(wait bool) {
	var now []built
	for i := range g.parts {
		p := &g.parts[i]
		if p.building == p.want {
			continue
		}
		p.building = p.want
		switch {
		case p.want == p.state:
		case p.want == bare:
			g.ready = append(g.ready, built{part: i, state: bare})
		case wait:
			now = append(now, built{part: i, state: p.want})
		default:
			if g.jobs == nil {
				g.jobs, g.done = make(chan built, len(g.parts)), make(chan built, len(g.parts))
				go func(jobs, done chan built) {
					for b := range jobs {
						b.l = g.make(b.part, b.state)
						done <- b
					}
				}(g.jobs, g.done)
			}
			g.asked++
			g.jobs <- built{part: i, state: p.want}
		}
	}
	if len(now) > 0 {
		var all sync.WaitGroup
		next := atomic.Int64{}
		for range runtime.GOMAXPROCS(0) {
			all.Go(func() {
				for k := int(next.Add(1)) - 1; k < len(now); k = int(next.Add(1)) - 1 {
					now[k].l = g.make(now[k].part, now[k].state)
				}
			})
		}
		all.Wait()
		g.ready = append(g.ready, now...)
	}
	for g.asked > 0 {
		select {
		case b := <-g.done:
			g.asked--
			g.ready = append(g.ready, b)
			continue
		default:
		}
		break
	}
}

// turn lays the parts worked out, up to points of them a step, and reports whether the plane
// is whole: no part half laid
func (g *ground) turn(points int) bool {
	for points > 0 {
		if g.applying == nil {
			if len(g.ready) == 0 {
				return true
			}
			b := g.ready[0]
			g.ready = g.ready[1:]
			// worked out for a state no longer wanted: let go
			if p := &g.parts[b.part]; b.state != p.want || b.state == p.state {
				continue
			}
			g.begin(b)
			if g.applying == nil {
				continue
			}
		}
		n := g.applying.l.points()
		if !g.carry(points) {
			return false
		}
		points -= n
	}
	return g.applying == nil
}

// step follows the sectors' levels a batch at a time, so the picture is ever of one state of
// the plane: lays the parts wanted anew, shows a few sectors at their levels' tolerances, works
// out the cells that changes within the frame's share, then lays anew the triangles of every
// sector whose ground changed, a few a frame, calling laid with each one's and swap once the
// batch is whole.
func (g *ground) step(r levels, laid func(i int, triangles []float32), swap func()) {
	if !g.lay(r) {
		return
	}
	// the first time everything, before a frame is shown
	shown, cells, triangles, points := g.cfg.Shown, g.cfg.Cells, g.cfg.Triangles, g.cfg.Points
	first := !g.settled
	if first {
		g.settled = true
		shown, cells, triangles, points = len(g.sectors), math.MaxInt, math.MaxInt, math.MaxInt
		for i := range g.sectors {
			g.sectors[i].stale = true
		}
		g.stale = len(g.sectors)
	}
	calm := g.applying == nil && !g.plane.Pending() && g.stale == 0 && !g.staged
	if first || calm {
		g.survey(r)
		g.order(first)
	}
	if (first || calm || g.applying != nil) && !g.turn(points) {
		return
	}
	if first || calm {
		g.waiting = g.waiting[:0]
		for i := range g.sectors {
			s := &g.sectors[i]
			mid := middle(s.box)
			s.wanted = g.cfg.Tolerances[min(r.LevelAt(mid.X, mid.Y), lod.Omitted)]
			// a part not full yet has its roads as ribbons alone
			if g.parts[s.part].state != full {
				s.wanted = max(s.wanted, g.coarse())
			}
			if !s.shown || s.wanted != s.tolerance {
				g.waiting = append(g.waiting, i)
			}
		}
		// those wanted finest first
		slices.SortFunc(g.waiting, func(a, b int) int {
			switch wa, wb := g.sectors[a].wanted, g.sectors[b].wanted; {
			case wa < wb:
				return -1
			case wa > wb:
				return 1
			}
			return a - b
		})
		for _, i := range g.waiting[:min(len(g.waiting), shown)] {
			s := &g.sectors[i]
			s.tolerance, s.shown = s.wanted, true
			g.plane.Show(s.box, s.tolerance)
		}
	}
	ch := g.plane.Update(cells)
	for _, box := range ch.Redrawn {
		x0, x1 := g.colOf(box.TopLeft.X), g.colOf(box.BottomRight.X)
		y0, y1 := g.colOf(box.TopLeft.Y), g.colOf(box.BottomRight.Y)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if i := y*g.cols + x; i < len(g.sectors) && !g.sectors[i].stale {
					g.sectors[i].stale = true
					g.stale++
				}
			}
		}
	}
	// triangles of a plane still changing would be of a state never whole
	if g.plane.Pending() {
		return
	}
	for i := range g.sectors {
		if triangles <= 0 || g.stale == 0 {
			break
		}
		s := &g.sectors[i]
		if !s.stale {
			continue
		}
		s.stale = false
		g.stale--
		tris := g.surface(s.box)
		triangles -= len(tris) / triangleFloats
		g.triangles += len(tris)/triangleFloats - s.triangles
		s.triangles = len(tris) / triangleFloats
		laid(i, tris)
		g.staged = true
	}
	if g.stale == 0 && g.staged {
		g.staged = false
		for i := range g.parts {
			if p := &g.parts[i]; p.drawn != (p.state != bare) {
				p.drawn, g.marked = p.state != bare, true
			}
		}
		swap()
	}
}

// coarse is the finest tolerance a road shows as a ribbon at
func (g *ground) coarse() float32 {
	best := float32(math.Inf(1))
	for _, t := range g.cfg.Tolerances {
		if t >= plainly {
			best = min(best, t)
		}
	}
	return best
}

func (g *ground) colOf(x float32) int {
	return min(max(int(x/g.side), 0), g.cols-1)
}

// surface is the ground over a box as the renderer takes it
func (g *ground) surface(box geom.AABB) []float32 {
	m := g.plane.Surface(box, nil)
	out := make([]float32, 0, len(m.Tags)*triangleFloats)
	for t, tag := range m.Tags {
		k := kindOf(tag)
		c := g.look.Colors[k]
		rgb := [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
		taken := float32(takenOf(g.look.Takes[k]))
		for v := 0; v < 3; v++ {
			p := m.Positions[9*t+3*v:]
			out = append(out, p[0], p[1], p[2], rgb[v])
		}
		for v := 0; v < 3; v++ {
			n := m.Normals[9*t+3*v:]
			out = append(out, n[0], n[1], n[2], taken)
		}
	}
	return out
}

// takenOf is the shade a kind taking t takes: every bit for none said, no bit for one that
// Shines
func takenOf(t render.Taking) render.Taking {
	switch {
	case t == 0:
		return render.TakesAll
	case t&render.Shines != 0:
		return 0
	}
	return t
}
