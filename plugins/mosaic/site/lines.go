package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// xy is a place worked out in float64, inside a computation alone
type xy struct{ x, y float64 }

func (a xy) add(b xy) xy        { return xy{a.x + b.x, a.y + b.y} }
func (a xy) sub(b xy) xy        { return xy{a.x - b.x, a.y - b.y} }
func (a xy) mul(k float64) xy   { return xy{a.x * k, a.y * k} }
func (a xy) len() float64       { return math.Hypot(a.x, a.y) }
func (a xy) left() xy           { return xy{-a.y, a.x} }
func (a xy) cross(b xy) float64 { return a.x*b.y - a.y*b.x }
func (a xy) dot(b xy) float64   { return a.x*b.x + a.y*b.y }
func (a xy) vec() geom.Vec      { return geom.NewVec(float32(a.x), float32(a.y)) }

// grain is the grid a place the board works out is kept on, in metres: as fine as a float32
// holds 65 km from the world's corner, so the place is the same wherever the map lies
const grain = 1.0 / 256

// placed is a place worked out as the board keeps it
func (a xy) placed() geom.Vec {
	return geom.NewVec(float32(math.Floor(a.x/grain+0.5)*grain),
		float32(math.Floor(a.y/grain+0.5)*grain))
}

func (a xy) unit() xy {
	if l := a.len(); l > 0 {
		return a.mul(1 / l)
	}
	return a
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

// pointsOf is a line's points laid where its path lies
func pointsOf(l plane.Line) []plane.Point {
	pts, o := laidAt(l)
	for i := range pts {
		pts[i].At = xyOf(pts[i].At).add(o).placed()
	}
	return pts
}

// laidAt is a line's points laid in the frame of its path's start, and that start: the plane
// lays them the same wherever the map lies
func laidAt(l plane.Line) ([]plane.Point, xy) {
	if len(l.Path) == 0 {
		return l.Points(), xy{}
	}
	o := l.Path[0]
	path := make([]geom.Vec, len(l.Path))
	for i, v := range l.Path {
		path[i] = v.Sub(o)
	}
	l.Path = path
	if h := l.Height; h != nil {
		l.Height = func(at geom.Vec) float32 { return h(at.Add(o)) }
	}
	return l.Points(), xyOf(o)
}

// line is a path with how far along it each of its points lies
type line struct {
	pts   []xy
	at    []float64
	total float64
}

func lineOf(path []xy) *line {
	l := &line{}
	for _, p := range path {
		if n := len(l.pts); n > 0 && p.sub(l.pts[n-1]).len() < 1e-9 {
			continue
		}
		if n := len(l.pts); n > 0 {
			l.total += p.sub(l.pts[n-1]).len()
		}
		l.pts = append(l.pts, p)
		l.at = append(l.at, l.total)
	}
	return l
}

// point is the place s along the line, held to its ends
func (l *line) point(s float64) xy {
	if len(l.pts) == 1 || s <= 0 {
		return l.pts[0]
	}
	k := 1
	for k < len(l.pts)-1 && l.at[k] < s {
		k++
	}
	a, b := l.pts[k-1], l.pts[k]
	t := math.Min(1, (s-l.at[k-1])/(l.at[k]-l.at[k-1]))
	return a.add(b.sub(a).mul(t))
}

// frame is the place s along the line and the way it runs there, read over a metre as the
// mosaic's lines read it
func (l *line) frame(s float64) (at, dir xy) {
	return l.point(s), l.point(s + 0.5).sub(l.point(s - 0.5)).unit()
}

// between is the line from s0 along it to s1
func (l *line) between(s0, s1 float64) []xy {
	out := []xy{l.point(s0)}
	for k, a := range l.at {
		if a > s0+1e-6 && a < s1-1e-6 {
			out = append(out, l.pts[k])
		}
	}
	return append(out, l.point(s1))
}

// foot is how far along the line the place nearest p lies, unbounded past its ends along their
// own way, and how far off p lies, to its left where positive
func (l *line) foot(p xy) (s, off float64) {
	best := math.Inf(1)
	n := len(l.pts)
	for k := 1; k < n; k++ {
		a, b := l.pts[k-1], l.pts[k]
		ab := b.sub(a)
		seg := ab.len()
		t := p.sub(a).dot(ab) / (seg * seg)
		lo, hi := 0.0, 1.0
		if k == 1 {
			lo = math.Inf(-1)
		}
		if k == n-1 {
			hi = math.Inf(1)
		}
		t = math.Max(lo, math.Min(hi, t))
		q := a.add(ab.mul(t))
		if d := p.sub(q).len(); d < best {
			best = d
			s = l.at[k-1] + t*seg
			off = d
			if ab.cross(p.sub(a)) < 0 {
				off = -d
			}
		}
	}
	return s, off
}

func reverse[T any](p []T) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

// inside reports whether p lies within a polygon, either way round
func inside(poly []xy, p xy) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

// segDist is how far p lies from the segment ab
func segDist(p, a, b xy) float64 {
	ab := b.sub(a)
	t := 0.0
	if l2 := ab.dot(ab); l2 > 0 {
		t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
	}
	return p.sub(a.add(ab.mul(t))).len()
}

// edgeDist is how far p lies from a polygon's edge
func edgeDist(poly []xy, p xy) float64 {
	best := math.Inf(1)
	for i := range poly {
		best = math.Min(best, segDist(p, poly[i], poly[(i+1)%len(poly)]))
	}
	return best
}

// area is a polygon's area, positive where it turns left
func area(poly []xy) float64 {
	var a float64
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		a += p.x*q.y - q.x*p.y
	}
	return a / 2
}

// inmost is the place within a polygon farthest from its edge
func inmost(poly []xy) xy {
	lo, hi := box(poly, 0)
	step := math.Max(0.1, math.Min(1.5, math.Sqrt(math.Abs(area(poly)))/30))
	deep, at := -1.0, centroidOf(poly)
	for x := lo.x; x <= hi.x; x += step {
		for y := lo.y; y <= hi.y; y += step {
			if p := (xy{x, y}); inside(poly, p) {
				if d := edgeDist(poly, p); d > deep {
					deep, at = d, p
				}
			}
		}
	}
	return at
}

func centroidOf(poly []xy) xy {
	var c xy
	for _, p := range poly {
		c = c.add(p)
	}
	return c.mul(1 / float64(len(poly)))
}

// box is a polygon's bounding box, grown by g
func box(poly []xy, g float64) (lo, hi xy) {
	lo, hi = poly[0], poly[0]
	for _, p := range poly {
		lo = xy{math.Min(lo.x, p.x), math.Min(lo.y, p.y)}
		hi = xy{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
	}
	return lo.sub(xy{g, g}), hi.add(xy{g, g})
}

// corridor is the outline of the ground within half of a path either side
func corridor(path []xy, half float64) []geom.Vec {
	var left, right []xy
	for k := range path {
		a, b := path[max(k-1, 0)], path[min(k+1, len(path)-1)]
		d := b.sub(a).unit().left()
		left = append(left, path[k].add(d.mul(half)))
		right = append(right, path[k].sub(d.mul(half)))
	}
	reverse(right)
	return vecs(append(left, right...))
}

// hull is the convex hull of places, turning left
func hull(pts []xy) []xy {
	if len(pts) < 3 {
		return nil
	}
	ps := append([]xy(nil), pts...)
	slices.SortFunc(ps, func(a, b xy) int {
		if c := cmp.Compare(a.x, b.x); c != 0 {
			return c
		}
		return cmp.Compare(a.y, b.y)
	})
	var lower, upper []xy
	for _, p := range ps {
		for len(lower) >= 2 && lower[len(lower)-1].sub(lower[len(lower)-2]).cross(
			p.sub(lower[len(lower)-2])) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	for i := len(ps) - 1; i >= 0; i-- {
		p := ps[i]
		for len(upper) >= 2 && upper[len(upper)-1].sub(upper[len(upper)-2]).cross(
			p.sub(upper[len(upper)-2])) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}
