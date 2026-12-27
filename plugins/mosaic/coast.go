package mosaic

import (
	"cmp"
	"maps"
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
	// the last place within the level, its edges' far corner a hair in
	last geom.Vec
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
	// each edge's neighbours along its outline
	prev, next []int32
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
	c.last = geom.NewVec(math.Nextafter32(l.Width, 0), math.Nextafter32(l.Height, 0))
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
		first := len(t.a)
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
// at zero outside every one, past the level's edge as at the edge: a level cut out of the land
// meets its edge on the land, and a road ending there is graded by the ground round its end
func (c *coast) ground(heights func(geom.Vec) float32) func(geom.Vec) float32 {
	return func(at geom.Vec) float32 {
		at = geom.NewVec(min(max(at.X, 0), c.last.X), min(max(at.Y, 0), c.last.Y))
		if !c.land(at) {
			return 0
		}
		return max(heights(at), c.least)
	}
}

// shore is the picture's shore over an area: along every coastline, at its corners, either side
// of a sharp one, and between them no farther apart than shoreMost, shoreCrowded where crowded
// says a point of the land's not a pair's stands near, a pair of points across it, as a cut's
// mirrored rows hold an edge, the land's at the heights there and the sea's (wet) at zero a
// step apart, standing at every tolerance: their cells meet on the line. A pair stands whole
// within the world and either side of the line or not at all; behind those shoreMost apart the
// row's point of the sea stands shoreRow out where no coastline lies nearer it, so the sea's
// cells on the line reach a band out.
func (c *coast) shore(area, world geom.AABB, height func(geom.Vec) float32,
	crowded func(geom.Vec) bool) (land, wet, row []plane.Point) {
	c0, r0 := int(area.TopLeft.X/c.side), int(area.TopLeft.Y/c.side)
	c1, r1 := int(area.BottomRight.X/c.side), int(area.BottomRight.Y/c.side)
	for tr := max(r0, 0); tr <= min(r1, c.rows-1); tr++ {
		for tc := max(c0, 0); tc <= min(c1, c.cols-1); tc++ {
			t := c.tiles[tr*c.cols+tc]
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
				// by a sharp corner a pair across either edge stands off it: one on it, across
				// one edge, would hold the other's line no more, and a cell of the land's beside
				// it reach out along that line
				from, to := 0.0, length
				if p := t.prev[e]; !t.cut[p] && t.turns(int(p), e) {
					from = shoreApart
				}
				end := !t.cut[t.next[e]] && t.turns(e, int(t.next[e]))
				if end {
					to = length - shoreApart
				}
				if to < from {
					from, to = length/2, length/2
				}
				span := to - from
				n := max(int(math.Ceil(span/shoreMost)), 1)
				fine := max(int(math.Ceil(span/shoreCrowded)), n)
				last := fine - 1
				if end && span > 0 {
					last = fine
				}
				for j := 0; j <= last; j++ {
					f := float32((from + span*float64(j)/float64(fine)) / length)
					at := geom.NewVec(u.X+d.X*f, u.Y+d.Y*f)
					coarse := j == 0 || j == fine || j*n/fine != (j-1)*n/fine
					// a point of the land's not a pair's, under a board's mask where the pair's is
					// hidden or of the game's, reaches out between pairs shoreMost apart
					if !inSquare(at, area) || c.tileOf(at) != t ||
						!coarse && (crowded == nil || !crowded(at)) {
						continue
					}
					sea, dry, ok := c.across(at, d, length)
					if !ok || !inSquare(sea, world) || !inSquare(dry, world) {
						continue
					}
					wet = append(wet, plane.Point{At: sea, Keep: float32(math.Inf(1)),
						Drawn: true, Step: seaStep})
					land = append(land, plane.Point{At: dry, Height: height(dry),
						Keep: float32(math.Inf(1)), Drawn: true})
					if !coarse {
						continue
					}
					away := sea.Sub(dry)
					l := float32(math.Hypot(float64(away.X), float64(away.Y)))
					out := at.Add(geom.NewVec(away.X/l*shoreRow, away.Y/l*shoreRow))
					// an inlet narrower than two rows keeps none: its sea's cells meet amid it
					if inSquare(out, world) && !c.land(out) && !c.near(out, shoreRow-shoreApart) {
						row = append(row, plane.Point{At: out, Keep: float32(math.Inf(1)),
							Drawn: true, Step: seaStep})
					}
				}
				// round a sharp corner the row turns from one edge's way out to the next's, so
				// the sea's cells there reach no farther out than along the edges
				if f := int(t.next[e]); end && inSquare(v, area) && c.tileOf(v) == t {
					row = c.rounding(row, v, d, t.b[f].Sub(t.a[f]), world)
				}
			}
		}
	}
	return land, wet, row
}

// pairs is the shore over an area for a ground whose points stand apart: a pair of points across
// every coastline as shore lays them, its land's at the heights there and its sea's at zero a
// step apart, standing at every tolerance, so their cells meet on the line; of the places along
// the line in each square apart a side, the one nearest its middle, wherever the area ends
func (c *coast) pairs(area, world geom.AABB, apart float32,
	height func(geom.Vec) float32) (land, wet []plane.Point) {
	type place struct {
		at, d  geom.Vec
		length float64
		off    float32
	}
	best := map[[2]int32]place{}
	look := grown(area, apart)
	c0, r0 := int(look.TopLeft.X/c.side), int(look.TopLeft.Y/c.side)
	c1, r1 := int(look.BottomRight.X/c.side), int(look.BottomRight.Y/c.side)
	for tr := max(r0, 0); tr <= min(r1, c.rows-1); tr++ {
		for tc := max(c0, 0); tc <= min(c1, c.cols-1); tc++ {
			t := c.tiles[tr*c.cols+tc]
			if t == nil {
				continue
			}
			for e := range t.a {
				u, v := t.a[e], t.b[e]
				if t.cut[e] || max(u.X, v.X) < look.TopLeft.X ||
					min(u.X, v.X) > look.BottomRight.X || max(u.Y, v.Y) < look.TopLeft.Y ||
					min(u.Y, v.Y) > look.BottomRight.Y {
					continue
				}
				d := v.Sub(u)
				length := math.Hypot(float64(d.X), float64(d.Y))
				n := max(int(math.Ceil(length/float64(apart/4))), 1)
				for j := range n + 1 {
					f := float32(float64(j) / float64(n))
					at := geom.NewVec(u.X+d.X*f, u.Y+d.Y*f)
					if c.tileOf(at) != t {
						continue
					}
					sq := [2]int32{int32(math.Floor(float64(at.X / apart))),
						int32(math.Floor(float64(at.Y / apart)))}
					mid := geom.NewVec((float32(sq[0])+0.5)*apart, (float32(sq[1])+0.5)*apart)
					o := at.Sub(mid)
					off := o.X*o.X + o.Y*o.Y
					if b, ok := best[sq]; !ok || off < b.off || off == b.off && before(at, b.at) {
						best[sq] = place{at, d, length, off}
					}
				}
			}
		}
	}
	squares := slices.SortedFunc(maps.Keys(best), func(a, b [2]int32) int {
		return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]))
	})
	for _, sq := range squares {
		b := best[sq]
		if !inSquare(b.at, area) {
			continue
		}
		sea, dry, ok := c.across(b.at, b.d, b.length)
		if !ok || !inSquare(sea, world) || !inSquare(dry, world) {
			continue
		}
		wet = append(wet, plane.Point{At: sea, Keep: float32(math.Inf(1)), Drawn: true,
			Step: seaStep})
		land = append(land, plane.Point{At: dry, Height: height(dry), Keep: float32(math.Inf(1)),
			Drawn: true})
	}
	return land, wet
}

// rounding is row with the row's points round a corner at v from an edge along d to one along
// f, shoreRow out and no farther apart than shoreMost, where the rule of a row's point lets them
func (c *coast) rounding(row []plane.Point, v, d, f geom.Vec, world geom.AABB) []plane.Point {
	normal := func(w geom.Vec) (float64, float64) {
		l := math.Hypot(float64(w.X), float64(w.Y))
		return -float64(w.Y) / l, float64(w.X) / l
	}
	ax, ay := normal(d)
	bx, by := normal(f)
	if c.land(geom.NewVec(v.X+float32(ax)*shoreApart, v.Y+float32(ay)*shoreApart)) {
		ax, ay, bx, by = -ax, -ay, -bx, -by
	}
	turn := math.Atan2(ax*by-ay*bx, ax*bx+ay*by)
	n := int(math.Ceil(math.Abs(turn) * shoreRow / shoreMost))
	for k := 1; k < n; k++ {
		sin, cos := math.Sincos(turn * float64(k) / float64(n))
		out := geom.NewVec(v.X+float32((ax*cos-ay*sin)*shoreRow),
			v.Y+float32((ax*sin+ay*cos)*shoreRow))
		if inSquare(out, world) && !c.land(out) && !c.near(out, shoreRow-shoreApart) {
			row = append(row, plane.Point{At: out, Keep: float32(math.Inf(1)), Drawn: true,
				Step: seaStep})
		}
	}
	return row
}

// near reports whether a place lies within r of a coastline, whichever tile holds it
func (c *coast) near(at geom.Vec, r float32) bool {
	c0, r0 := max(int((at.X-r)/c.side), 0), max(int((at.Y-r)/c.side), 0)
	c1, r1 := min(int((at.X+r)/c.side), c.cols-1), min(int((at.Y+r)/c.side), c.rows-1)
	for tr := r0; tr <= r1; tr++ {
		for tc := c0; tc <= c1; tc++ {
			t := c.tiles[tr*c.cols+tc]
			if t == nil {
				continue
			}
			s0, q0 := t.square(geom.NewVec(at.X-r, at.Y-r))
			s1, q1 := t.square(geom.NewVec(at.X+r, at.Y+r))
			for row := q0; row <= q1; row++ {
				for col := s0; col <= s1; col++ {
					sq := row*t.cols + col
					for _, e := range t.filed[t.start[sq]:t.start[sq+1]] {
						if !t.cut[e] && apart(at, t.a[e], t.b[e]) < r {
							return true
						}
					}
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
