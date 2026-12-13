package site

import (
	"math"
	"sort"

	"github.com/kjkrol/aabbworld/geom"
)

// xy is a place in metres as a computation that sums keeps it
type xy struct{ x, y float64 }

func (a xy) add(b xy) xy        { return xy{a.x + b.x, a.y + b.y} }
func (a xy) sub(b xy) xy        { return xy{a.x - b.x, a.y - b.y} }
func (a xy) mul(k float64) xy   { return xy{a.x * k, a.y * k} }
func (a xy) len() float64       { return math.Hypot(a.x, a.y) }
func (a xy) left() xy           { return xy{-a.y, a.x} }
func (a xy) cross(b xy) float64 { return a.x*b.y - a.y*b.x }
func (a xy) dot(b xy) float64   { return a.x*b.x + a.y*b.y }
func (a xy) vec() geom.Vec      { return geom.NewVec(float32(a.x), float32(a.y)) }

// grain is the grid a place the network works out is kept on, in metres: as fine as a float32
// holds 65 km from the world's corner, so the place is the same wherever the map lies
const grain = 1.0 / 256

// placed is a place worked out as the network keeps it
func (a xy) placed() geom.Vec {
	return geom.NewVec(float32(math.Floor(a.x/grain+0.5)*grain),
		float32(math.Floor(a.y/grain+0.5)*grain))
}

func (a xy) unit() xy {
	if l := a.len(); l > 0 {
		return a.mul(1 / l)
	}
	return xy{1, 0}
}

func xyOf(v geom.Vec) xy { return xy{float64(v.X), float64(v.Y)} }

func xys(path []geom.Vec) []xy {
	out := make([]xy, len(path))
	for i, v := range path {
		out[i] = xyOf(v)
	}
	return out
}

func vecs(path []xy) []geom.Vec {
	out := make([]geom.Vec, len(path))
	for i, p := range path {
		out[i] = p.placed()
	}
	return out
}

// line is a path measured along
type line struct {
	pts   []xy
	at    []float64
	total float64
}

func lineOf(path []xy) *line {
	l := &line{}
	for _, p := range path {
		if n := len(l.pts); n == 0 || p.sub(l.pts[n-1]).len() > 1e-6 {
			l.pts = append(l.pts, p)
		}
	}
	l.at = make([]float64, len(l.pts))
	for k := 1; k < len(l.pts); k++ {
		l.at[k] = l.at[k-1] + l.pts[k].sub(l.pts[k-1]).len()
	}
	l.total = l.at[len(l.at)-1]
	return l
}

// point is the line s along it, running straight on past its ends
func (l *line) point(s float64) xy {
	n := len(l.pts)
	switch {
	case n == 1:
		return l.pts[0]
	case s <= 0:
		return l.pts[0].add(l.pts[1].sub(l.pts[0]).unit().mul(s))
	case s >= l.total:
		return l.pts[n-1].add(l.pts[n-1].sub(l.pts[n-2]).unit().mul(s - l.total))
	}
	k := sort.SearchFloat64s(l.at, s)
	t := (s - l.at[k-1]) / (l.at[k] - l.at[k-1])
	return l.pts[k-1].add(l.pts[k].sub(l.pts[k-1]).mul(t))
}

// frame is the line s along it and the way it runs there, read over a metre as the mosaic's
// meetings read it
func (l *line) frame(s float64) (at, dir xy) {
	return l.point(s), l.point(s + 0.5).sub(l.point(s - 0.5)).unit()
}

// edge is a side of a road half wide along the line, s along it: its left where side is positive
func (l *line) edge(side, half, s float64) xy {
	at, dir := l.frame(s)
	return at.add(dir.left().mul(side * half))
}

// onward is the line run on straight past its end as far as the mosaic's meetings end arms that
// do not part: a short road's ends are met as though it ran on, never cut short by its length
func (l *line) onward() *line {
	if len(l.pts) < 2 {
		return l
	}
	return lineOf(append(append([]xy(nil), l.pts...), l.point(l.total+unparted)))
}

// both is the line run on straight past either end as onward runs it past its last
func (l *line) both() *line {
	if len(l.pts) < 2 {
		return l
	}
	out := append([]xy{l.point(-unparted)}, l.pts...)
	return lineOf(append(out, l.point(l.total+unparted)))
}

// away is the way the line leaves its start, read as far along it as the mosaic's meetings read
// an arm's
func (l *line) away() xy { return l.point(math.Min(wayRead, l.total)).sub(l.pts[0]).unit() }

// folded reports whether a side of a road half wide lies in the road itself s along it: inside
// a bend tighter than that the side loops back over the road
func (l *line) folded(side, half, s float64) bool {
	p, near := l.edge(side, half, s), 3*half+2
	a := l.point(s - near)
	for x := s - near + 1; x < s+near+1; x++ {
		b := l.point(x)
		if dist(p, a, b) < half-folding {
			return true
		}
		a = b
	}
	return false
}

// foot is where a place lies by the line: how far along its nearest point stands and how far
// to the left the place lies of it
func (l *line) foot(p xy) (s, off float64) {
	best := math.Inf(1)
	for k := 1; k < len(l.pts); k++ {
		a, b := l.pts[k-1], l.pts[k]
		ab := b.sub(a)
		t := 0.0
		if l2 := ab.dot(ab); l2 > 0 {
			t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
		}
		q := a.add(ab.mul(t))
		if d := p.sub(q).len(); d < best {
			best, s = d, l.at[k-1]+t*(l.at[k]-l.at[k-1])
			off = math.Copysign(d, ab.cross(p.sub(a)))
		}
	}
	return s, off
}

// depth is how far inside a road half wide along the line a place lies
func (l *line) depth(p xy, half float64) float64 {
	_, off := l.foot(p)
	return half - math.Abs(off)
}

// between is the line from s0 to s1 along it, backwards where s1 is the nearer
func (l *line) between(s0, s1 float64) []xy {
	lo, hi := math.Min(s0, s1), math.Max(s0, s1)
	out := []xy{l.point(lo)}
	for k, s := range l.at {
		if s > lo+1e-6 && s < hi-1e-6 {
			out = append(out, l.pts[k])
		}
	}
	out = append(out, l.point(hi))
	if s0 > s1 {
		reverse(out)
	}
	return out
}

// side appends a side of a road half wide along the line from one place along it to another, a
// point every metre between where the side does not loop back over the road
func (l *line) side(path []xy, side, half, from, to float64) []xy {
	path = append(path, l.edge(side, half, from))
	lo, hi := math.Min(from, to), math.Max(from, to)
	var at []float64
	for s := math.Ceil(lo); s < hi; s++ {
		if s-lo > atEnd && hi-s > atEnd && !l.folded(side, half, s) {
			at = append(at, s)
		}
	}
	if from > to {
		for i, j := 0, len(at)-1; i < j; i, j = i+1, j-1 {
			at[i], at[j] = at[j], at[i]
		}
	}
	for _, s := range at {
		path = append(path, l.edge(side, half, s))
	}
	return append(path, l.edge(side, half, to))
}

func reverse[T any](p []T) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

func lengthOf(p []xy) float64 {
	var l float64
	for k := 1; k < len(p); k++ {
		l += p[k].sub(p[k-1]).len()
	}
	return l
}

// dist is how far a place lies from the segment between two others
func dist(p, a, b xy) float64 {
	ab := b.sub(a)
	t := 0.0
	if l2 := ab.dot(ab); l2 > 0 {
		t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
	}
	return p.sub(a.add(ab.mul(t))).len()
}

// smoothed is a path with its corners rounded at a radius, as far as its stretches let them be
func smoothed(p []xy, radius float64) []xy { return smoothedBut(p, radius, nil) }

// smoothedBut is a path smoothed but at the corners sharp tells: those other lines meet it at
func smoothedBut(p []xy, radius float64, sharp func(xy) bool) []xy {
	if len(p) < 3 {
		return p
	}
	out := []xy{p[0]}
	for k := 1; k < len(p)-1; k++ {
		a, b, c := p[k-1], p[k], p[k+1]
		u, v := a.sub(b), c.sub(b)
		lu, lv := u.len(), v.len()
		if lu < 1e-6 || lv < 1e-6 {
			continue
		}
		u, v = u.mul(1/lu), v.mul(1/lv)
		turn := math.Pi - math.Acos(math.Max(-1, math.Min(1, u.dot(v))))
		if turn < smoothLeast || sharp != nil && sharp(b) {
			out = append(out, b)
			continue
		}
		t := math.Min(radius*math.Tan(turn/2), 0.45*math.Min(lu, lv))
		r := t / math.Tan(turn/2)
		if r < 0.5 {
			out = append(out, b)
			continue
		}
		p0, p1 := b.add(u.mul(t)), b.add(v.mul(t))
		centre := b.add(u.add(v).unit().mul(math.Hypot(r, t)))
		a0 := math.Atan2(p0.y-centre.y, p0.x-centre.x)
		a1 := math.Atan2(p1.y-centre.y, p1.x-centre.x)
		da := math.Remainder(a1-a0, 2*math.Pi)
		steps := max(2, int(math.Ceil(math.Abs(da)/smoothStep)))
		for s := 0; s <= steps; s++ {
			ang := a0 + da*float64(s)/float64(steps)
			out = append(out, xy{centre.x + r*math.Cos(ang), centre.y + r*math.Sin(ang)})
		}
	}
	out = append(out, p[len(p)-1])
	clean := []xy{out[0]}
	for _, q := range out[1:] {
		if q.sub(clean[len(clean)-1]).len() > 0.05 {
			clean = append(clean, q)
		}
	}
	if last := p[len(p)-1]; clean[len(clean)-1] != last {
		clean[len(clean)-1] = last
	}
	return clean
}

func areaOf(p []xy) float64 {
	var a float64
	for i := range p {
		a += p[i].cross(p[(i+1)%len(p)])
	}
	return a / 2
}

func centroid(p []xy) xy {
	var c xy
	var a float64
	for i := range p {
		q, r := p[i], p[(i+1)%len(p)]
		k := q.cross(r)
		a += k
		c = c.add(q.add(r).mul(k))
	}
	if math.Abs(a) < 1e-9 {
		for _, q := range p {
			c = c.add(q)
		}
		return c.mul(1 / float64(len(p)))
	}
	return c.mul(1 / (3 * a))
}

// meet is where the segments a–b and c–d cross, how far along each, strictly within both
func meet(a, b, c, d xy) (t, u float64, ok bool) {
	ab, cd := b.sub(a), d.sub(c)
	den := ab.cross(cd)
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	t, u = c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
	return t, u, t > 1e-9 && t < 1-1e-9 && u > 1e-9 && u < 1-1e-9
}

// tangled reports whether a closed path crosses itself, and where first
func tangled(p []xy) (xy, bool) {
	n := len(p)
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			c, d := p[j], p[(j+1)%n]
			if max(c.x, d.x) < min(a.x, b.x) || min(c.x, d.x) > max(a.x, b.x) ||
				max(c.y, d.y) < min(a.y, b.y) || min(c.y, d.y) > max(a.y, b.y) {
				continue
			}
			if t, _, ok := meet(a, b, c, d); ok {
				return a.add(b.sub(a).mul(t)), true
			}
		}
	}
	return xy{}, false
}

// untangled is a path with every loop it closes by crossing itself cut out, as the mosaic's
// meetings cut a corner's: on the junction's side whatever its size, round the ground beyond
// only where it is a crumb
func untangled(p []xy) []xy {
	for range 64 {
		cut := false
		for i := 0; i+3 < len(p) && !cut; i++ {
			for j := len(p) - 2; j >= i+2; j-- {
				t, _, ok := meet(p[i], p[i+1], p[j], p[j+1])
				if !ok {
					continue
				}
				x := p[i].add(p[i+1].sub(p[i]).mul(t))
				loop := append(append([]xy{x}, p[i+1:j+1]...), x)
				if area := areaOf(loop); area < 0 && -area >= loopLand {
					continue
				}
				p = append(append(append([]xy(nil), p[:i+1]...), x), p[j+1:]...)
				cut = true
				break
			}
		}
		if !cut {
			break
		}
	}
	return p
}
