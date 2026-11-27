package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/mosaic/plane"
)

// coastBucket is the side of the squares a coast's tile files its edges by, metres
const coastBucket float32 = 64

// coast is the land within a level's coastlines (mapfile.Coast), read a tile of the level's
// coarsest tier at a time: the sea lies outside every one
type coast struct {
	side       float32
	cols, rows int
	tiles      []*coastTile
	// the least height of the land within a coastline, metres: what the heights put at zero or
	// under there is land all the same, a step over the sea
	least float32
}

// coastTile is a tile's coasts: their outlines' edges, filed by square, the cuts the tile made
// of an outline wider than it among them, and whether each square's middle is land
type coastTile struct {
	box        geom.AABB
	cols, rows int
	in         []bool
	start      []int32
	filed      []int32
	a, b       []geom.Vec
	cut        []bool
	// each edge's neighbours along its outline, and whether the outline is an islet's
	prev, next []int32
	small      []bool
}

// coastOf is the coasts a level holds, nil where it holds none
func coastOf(l *mapfile.File) (*coast, error) {
	c := &coast{}
	lying := func(box geom.AABB) ([]mapfile.Feature, error) { return l.Features, nil }
	tier := 0
	side, tiled := l.Tiled()
	if tiled {
		if l.Tier(mapfile.Overview) {
			tier = mapfile.Overview
		}
		c.side = side * float32(int(1)<<tier)
		lying = func(box geom.AABB) ([]mapfile.Feature, error) { return l.Within(box, tier) }
	} else {
		c.side = max(l.Width, l.Height)
	}
	c.cols = int(math.Ceil(float64(l.Width / c.side)))
	c.rows = int(math.Ceil(float64(l.Height / c.side)))
	c.tiles = make([]*coastTile, c.cols*c.rows)
	held := false
	margin := l.Margin()
	for row := range c.rows {
		for col := range c.cols {
			lo := geom.NewVec(float32(col)*c.side, float32(row)*c.side)
			hi := geom.NewVec(min(lo.X+c.side, l.Width), min(lo.Y+c.side, l.Height))
			mid := geom.NewVec((lo.X+hi.X)/2, (lo.Y+hi.Y)/2)
			all, err := lying(geom.NewAABB(mid, mid))
			if err != nil {
				return nil, err
			}
			var rings [][]geom.Vec
			for _, f := range all {
				if f.Kind() == mapfile.Coast {
					rings = append(append(rings, f.Path), f.Holes...)
				}
			}
			if len(rings) == 0 {
				continue
			}
			held = true
			// a level in one piece cuts nothing
			clipped := geom.NewAABB(geom.NewVec(-1, -1), geom.NewVec(-1, -1))
			if tiled {
				clipped = geom.NewAABB(geom.NewVec(lo.X-margin, lo.Y-margin),
					geom.NewVec(hi.X+margin, hi.Y+margin))
			}
			c.tiles[row*c.cols+col] = newCoastTile(geom.NewAABB(lo, hi), clipped, rings)
		}
	}
	if !held {
		return nil, nil
	}
	return c, nil
}

func newCoastTile(box, clipped geom.AABB, rings [][]geom.Vec) *coastTile {
	t := &coastTile{box: box}
	t.cols = max(int(math.Ceil(float64((box.BottomRight.X-box.TopLeft.X)/coastBucket))), 1)
	t.rows = max(int(math.Ceil(float64((box.BottomRight.Y-box.TopLeft.Y)/coastBucket))), 1)
	on := func(v float32, side float32) bool { return math.Abs(float64(v-side)) < 1e-3 }
	for _, r := range rings {
		first, length := len(t.a), 0.0
		for j, u := range r {
			v := r[(j+1)%len(r)]
			if u == v {
				continue
			}
			cut := on(u.X, clipped.TopLeft.X) && on(v.X, clipped.TopLeft.X) ||
				on(u.X, clipped.BottomRight.X) && on(v.X, clipped.BottomRight.X) ||
				on(u.Y, clipped.TopLeft.Y) && on(v.Y, clipped.TopLeft.Y) ||
				on(u.Y, clipped.BottomRight.Y) && on(v.Y, clipped.BottomRight.Y)
			t.a, t.b, t.cut = append(t.a, u), append(t.b, v), append(t.cut, cut)
			d := v.Sub(u)
			length += math.Hypot(float64(d.X), float64(d.Y))
		}
		last := len(t.a)
		for e := first; e < last; e++ {
			prev, next := e-1, e+1
			if e == first {
				prev = last - 1
			}
			if e == last-1 {
				next = first
			}
			t.prev, t.next = append(t.prev, int32(prev)), append(t.next, int32(next))
			t.small = append(t.small, length < shoreIslet)
		}
	}
	// each square's edges, by the box round them
	n := t.cols * t.rows
	count := make([]int32, n+1)
	each := func(e int, fn func(sq int)) {
		u, v := t.a[e], t.b[e]
		c0, r0 := t.square(geom.NewVec(min(u.X, v.X), min(u.Y, v.Y)))
		c1, r1 := t.square(geom.NewVec(max(u.X, v.X), max(u.Y, v.Y)))
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				fn(r*t.cols + c)
			}
		}
	}
	for e := range t.a {
		each(e, func(sq int) { count[sq+1]++ })
	}
	for i := range n {
		count[i+1] += count[i]
	}
	t.start = count
	t.filed = make([]int32, count[n])
	next := slices.Clone(count[:n])
	for e := range t.a {
		each(e, func(sq int) {
			t.filed[next[sq]] = int32(e)
			next[sq]++
		})
	}
	// each square's middle, by the crossings of its row's line to the east
	t.in = make([]bool, n)
	var xs []float32
	for r := range t.rows {
		y := t.box.TopLeft.Y + (float32(r)+0.5)*coastBucket
		xs = xs[:0]
		for e := range t.a {
			u, v := t.a[e], t.b[e]
			if (u.Y > y) != (v.Y > y) {
				xs = append(xs, u.X+(y-u.Y)*(v.X-u.X)/(v.Y-u.Y))
			}
		}
		slices.Sort(xs)
		for c := range t.cols {
			x := t.box.TopLeft.X + (float32(c)+0.5)*coastBucket
			east := len(xs) - sortSearch(xs, x)
			t.in[r*t.cols+c] = east%2 == 1
		}
	}
	return t
}

// sortSearch is the number of xs at x or west of it
func sortSearch(xs []float32, x float32) int {
	lo, hi := 0, len(xs)
	for lo < hi {
		m := (lo + hi) / 2
		if xs[m] <= x {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

func (t *coastTile) square(at geom.Vec) (int, int) {
	c := int((at.X - t.box.TopLeft.X) / coastBucket)
	r := int((at.Y - t.box.TopLeft.Y) / coastBucket)
	return min(max(c, 0), t.cols-1), min(max(r, 0), t.rows-1)
}

func (c *coast) tileOf(at geom.Vec) *coastTile {
	col, row := int(at.X/c.side), int(at.Y/c.side)
	if at.X < 0 || at.Y < 0 || col >= c.cols || row >= c.rows {
		return nil
	}
	return c.tiles[row*c.cols+col]
}

// land reports whether a place lies within a coast
func (c *coast) land(at geom.Vec) bool {
	t := c.tileOf(at)
	if t == nil {
		return false
	}
	col, row := t.square(at)
	sq := row*t.cols + col
	in := t.in[sq]
	mid := geom.NewVec(t.box.TopLeft.X+(float32(col)+0.5)*coastBucket,
		t.box.TopLeft.Y+(float32(row)+0.5)*coastBucket)
	for _, e := range t.filed[t.start[sq]:t.start[sq+1]] {
		if crossing(at, mid, t.a[e], t.b[e]) {
			in = !in
		}
	}
	return in
}

// crossing reports whether the stretch from p to q crosses the edge from a to b, a corner on
// either line counted to one side of it
func crossing(p, q, a, b geom.Vec) bool {
	side := func(o, u, v geom.Vec) bool {
		return float64(u.X-o.X)*float64(v.Y-o.Y)-float64(u.Y-o.Y)*float64(v.X-o.X) > 0
	}
	return side(a, b, p) != side(a, b, q) && side(p, q, a) != side(p, q, b)
}

// coasted is the map with its heights told by coasts, the land within them never under least,
// the heights before them kept to choose the ground's points by
func (m Map) coasted(c *coast, least float32) Map {
	c.least = least
	heights := func(geom.Vec) float32 { return 0 }
	if m.Ground != nil {
		heights = m.Ground
	}
	far := heights
	if m.Far != nil {
		far = m.Far
	}
	m.coast, m.heights = c, heights
	m.Ground, m.Far = c.ground(heights), c.ground(far)
	return m
}

// ground is a level's heights told by its coasts: within one never under the least, the sea
// at zero outside every one
func (c *coast) ground(heights func(geom.Vec) float32) func(geom.Vec) float32 {
	return func(at geom.Vec) float32 {
		if !c.land(at) {
			return 0
		}
		return max(heights(at), c.least)
	}
}

// shore is the picture's shore over an area: along every coastline, at its corners and between
// them no farther apart than shoreMost, a pair of points across it, as a cut's mirrored rows
// hold an edge, the land's at the heights there and the sea's at zero a step apart, standing
// at every tolerance: their cells meet on the line. A pair stands whole within the world and
// either side of the line or not at all.
func (c *coast) shore(area, world geom.AABB, height func(geom.Vec) float32) []plane.Point {
	var out []plane.Point
	c0, r0 := int(area.TopLeft.X/c.side), int(area.TopLeft.Y/c.side)
	c1, r1 := int(area.BottomRight.X/c.side), int(area.BottomRight.Y/c.side)
	for row := max(r0, 0); row <= min(r1, c.rows-1); row++ {
		for col := max(c0, 0); col <= min(c1, c.cols-1); col++ {
			t := c.tiles[row*c.cols+col]
			if t == nil {
				continue
			}
			for e := range t.a {
				if t.cut[e] {
					continue
				}
				u, v := t.a[e], t.b[e]
				if max(u.X, v.X) < area.TopLeft.X || min(u.X, v.X) > area.BottomRight.X ||
					max(u.Y, v.Y) < area.TopLeft.Y || min(u.Y, v.Y) > area.BottomRight.Y {
					continue
				}
				d := v.Sub(u)
				length := math.Hypot(float64(d.X), float64(d.Y))
				n := max(int(math.Ceil(length/shoreMost)), 1)
				for k := range n {
					f := float32(k) / float32(n)
					at := geom.NewVec(u.X+d.X*f, u.Y+d.Y*f)
					if !inSquare(at, area) || c.tileOf(at) != t {
						continue
					}
					wet, dry, ok := c.across(at, d, length)
					if !ok || !inSquare(wet, world) || !inSquare(dry, world) {
						continue
					}
					out = append(out,
						plane.Point{At: wet, Keep: float32(math.Inf(1)), Drawn: true,
							Step: seaStep},
						plane.Point{At: dry, Height: height(dry), Keep: float32(math.Inf(1)),
							Drawn: true})
					// by a corner and round an islet the land's cells beside a pair would reach
					// out between the sea's until the next of its points, far off on a flat sea
					sharp := t.small[e] || k == 0 && t.turns(int(t.prev[e]), e) ||
						k == n-1 && t.turns(e, int(t.next[e]))
					if !sharp {
						continue
					}
					away := wet.Sub(dry)
					l := float32(math.Hypot(float64(away.X), float64(away.Y)))
					guard := wet.Add(geom.NewVec(away.X/l*shoreGuard, away.Y/l*shoreGuard))
					if inSquare(guard, world) && !c.land(guard) && !c.near(guard, 1) {
						out = append(out, plane.Point{At: guard, Keep: float32(math.Inf(1)),
							Drawn: true, Step: seaStep})
					}
				}
			}
		}
	}
	return out
}

// near reports whether a place lies within r of a coastline
func (c *coast) near(at geom.Vec, r float32) bool {
	t := c.tileOf(at)
	if t == nil {
		return false
	}
	c0, r0 := t.square(geom.NewVec(at.X-r, at.Y-r))
	c1, r1 := t.square(geom.NewVec(at.X+r, at.Y+r))
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			sq := row*t.cols + col
			for _, e := range t.filed[t.start[sq]:t.start[sq+1]] {
				if !t.cut[e] && apart(at, t.a[e], t.b[e]) < r {
					return true
				}
			}
		}
	}
	return false
}

// apart is how far a place lies from the edge from a to b
func apart(p, a, b geom.Vec) float32 {
	d, q := b.Sub(a), p.Sub(a)
	f := float32(0)
	if l := d.X*d.X + d.Y*d.Y; l > 0 {
		f = min(max((q.X*d.X+q.Y*d.Y)/l, 0), 1)
	}
	e := q.Sub(geom.NewVec(d.X*f, d.Y*f))
	return float32(math.Hypot(float64(e.X), float64(e.Y)))
}

// across is a pair's places either side of a coastline at a place on its edge along d: across
// the edge, else, by a corner, turned until one lies in the sea and the other on land
func (c *coast) across(at, d geom.Vec, length float64) (wet, dry geom.Vec, ok bool) {
	for _, turn := range [...]float64{0, 0.5, -0.5, 1, -1} {
		sin, cos := math.Sincos(math.Pi/2 + turn)
		x := (float64(d.X)*cos - float64(d.Y)*sin) / length * shoreApart / 2
		y := (float64(d.X)*sin + float64(d.Y)*cos) / length * shoreApart / 2
		off := geom.NewVec(float32(x), float32(y))
		wet, dry = at.Sub(off), at.Add(off)
		if c.land(wet) {
			wet, dry = dry, wet
		}
		if !c.land(wet) && c.land(dry) {
			return wet, dry, true
		}
	}
	return wet, dry, false
}

// turns reports whether the outline turns sharply from edge e to edge f
func (t *coastTile) turns(e, f int) bool {
	u, v := t.b[e].Sub(t.a[e]), t.b[f].Sub(t.a[f])
	dot := float64(u.X)*float64(v.X) + float64(u.Y)*float64(v.Y)
	l := math.Hypot(float64(u.X), float64(u.Y)) * math.Hypot(float64(v.X), float64(v.Y))
	return l > 0 && dot < l*math.Cos(shoreTurn)
}
