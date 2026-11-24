package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/mosaic/plane"
)

const (
	// the tolerances a road lies in full up to, with its own fine points up to detailed, and as
	// a ribbon from
	fullUpTo = 1
	detailed = 0.25
	plainly  = 1.5
	// how far apart a road's cells lie along it at the most, in full and as a ribbon: on a
	// straight a lane's cell is as long as that, and a board has few of them; how near its
	// lines keep to a bend's curve for the game and in the picture, which is what brings the
	// cells closer there; and how long its last stretch before a junction is
	fullApart   = 96
	ribbonApart = 24
	strays      = 0.5
	smooth      = 0.05
	lead        = 3.5
	// how far the ground between the game's cells may lie from the map's heights: a board
	// needs few cells, and the picture has its own points for the hills
	within = 4
	// how far past a road's outer row the ground's own points give way
	margin = 6.5
	// the side of the plane's own buckets, a road's cell at the most
	bucket = 10
)

// originOf is the plane's origin of the n-th thing laid, of a kind: the kind in its low bits
func originOf(n uint64, k Kind) plane.Origin { return plane.Origin(n+1)<<3 | plane.Origin(k) }

func kindOf(tag uint64) Kind { return Kind(tag & 7) }

// laying is what a part of the ground is made of, worked out apart from the plane and put
// into it step by step: the terrain's points, then each thing's masks and rows in their order
type laying struct {
	terrain []plane.Point
	steps   []step
	things  int
}

// step is a thing's mask, its points, or its points that fit inside an outline as the plane
// stands when they are put
type step struct {
	thing   int
	kind    Kind
	outline []geom.Vec
	points  []plane.Point
	within  float32
	mask    bool
}

func (l *laying) points() int {
	n := len(l.terrain)
	for _, s := range l.steps {
		n += len(s.points)
	}
	return n
}

type builder struct {
	into  *laying
	s     Section
	grade func(geom.Vec) float32
	seed  uint64
	full  bool
	thing int
}

func (b *builder) mask(outline []geom.Vec) {
	b.into.steps = append(b.into.steps, step{thing: b.thing, outline: outline, mask: true})
}

func (b *builder) lay(k Kind, l plane.Line) {
	b.into.steps = append(b.into.steps, step{thing: b.thing, kind: k, points: l.Points()})
}

func (b *builder) put(k Kind, points ...plane.Point) {
	b.into.steps = append(b.into.steps, step{thing: b.thing, kind: k, points: points})
}

func (b *builder) inside(k Kind, outline []geom.Vec, points []plane.Point, within float32) {
	b.into.steps = append(b.into.steps,
		step{thing: b.thing, kind: k, outline: outline, points: points, within: within})
}

func (b *builder) half() float32 { return float32(b.s.Lanes) * b.s.Lane / 2 }

// verge is how far from the kerb the verge's row lies: as far past the pavement's outer line
// as the pavement's own row lies short of it
func (b *builder) verge() float32 { return 2*b.s.Walk - b.s.Lane/2 }

// bank is how far from the kerb the row closing the verge lies, the ground's own again: as far
// past the verge's outer line as the verge's row lies short of it
func (b *builder) bank() float32 { return 2*(b.s.Walk+b.s.Verge) - b.verge() }

// road lays a stretch of a road: in full for the fine tolerances where the part is full, and
// as a ribbon for the coarse
func (b *builder) road(path []geom.Vec, head, tail float32) {
	half := b.half()
	b.mask(corridor(path, half+b.bank()+margin))
	if b.full {
		full := plane.Line{
			Path: path, Spacing: fullApart, Fine: b.s.Lane, Within: strays, Smooth: smooth,
			Reach: half + b.bank(), Head: head, Tail: tail, Height: b.grade,
			Keep: fullUpTo, Detail: detailed,
		}
		full.Step = 1
		for i := 0; i < b.s.Lanes; i++ {
			full.Offsets = append(full.Offsets, (float32(i)+0.5)*b.s.Lane-half)
		}
		b.lay(Carriageway, full)
		full.Step, full.Lift = 0, b.s.Kerb
		full.Offsets = []float32{-half - b.s.Lane/2, half + b.s.Lane/2}
		b.lay(Pavement, full)
		// the verge's row is the game's too: it closes the pavement's outer edge, and without
		// it a pavement's cell reaches over the ground beside the road
		full.Offsets = []float32{-half - b.verge(), half + b.verge()}
		b.lay(Verge, full)
		full.Offsets, full.Lift, full.Drawn = []float32{-half - b.bank(), half + b.bank()}, 0, true
		b.lay(Roadside, full)
	}
	plain := plane.Line{
		Path: path, Spacing: ribbonApart, Within: strays, Reach: 1.5 * half,
		Head: head, Tail: tail, Height: b.grade, From: plainly,
	}
	plain.Offsets = []float32{-half / 2, half / 2}
	b.lay(Carriageway, plain)
	plain.Offsets = []float32{-1.5 * half, 1.5 * half}
	b.lay(Roadside, plain)
	b.thing++
}

func (b *builder) junction(j Junction, m plane.Meeting) {
	half := b.half()
	// across each road's end from its lanes that run beside no kerb
	if b.full {
		for k, way := range j.Ways {
			d := unit(way)
			for i := 1; i < b.s.Lanes-1; i++ {
				aside := (float32(i)+0.5)*b.s.Lane - half
				forth := m.Ends[k] - lead/2
				at := geom.NewVec(j.At.X+d.X*forth-d.Y*aside, j.At.Y+d.Y*forth+d.X*aside)
				b.put(Crossing, plane.Point{At: at, Height: b.grade(at), Keep: fullUpTo, Step: 1})
			}
		}
	}
	for k, path := range m.Corners {
		b.mask(m.Block(k, b.bank()+margin))
		if b.full {
			full := plane.Line{
				Path: path, Spacing: fullApart, Fine: b.s.Lane, Within: strays, Smooth: smooth,
				Reach: b.bank(), Head: lead, Tail: lead, Height: b.grade,
				Keep: fullUpTo, Detail: detailed,
			}
			full.Offsets, full.Step = []float32{b.s.Lane / 2}, 1
			b.lay(Crossing, full)
			full.Step, full.Lift = 0, b.s.Kerb
			full.Offsets = []float32{-b.s.Lane / 2}
			b.lay(Pavement, full)
			full.Offsets = []float32{-b.verge()}
			b.lay(Verge, full)
			full.Offsets, full.Lift, full.Drawn = []float32{-b.bank()}, 0, true
			b.lay(Roadside, full)
		}
		plain := plane.Line{
			Path: path, Spacing: ribbonApart, Within: strays, Reach: half / 2,
			Head: lead, Tail: lead, Height: b.grade, From: plainly,
		}
		plain.Offsets = []float32{half / 2}
		b.lay(Crossing, plain)
		plain.Offsets = []float32{-half / 2}
		b.lay(Roadside, plain)
	}
	outline := m.Outline()
	lo, hi := outline[0], outline[0]
	for _, v := range outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	box := geom.NewAABB(lo, hi)
	if b.full {
		fine := plane.Fill(box, 2.5, b.seed+11, b.grade, 0, fullUpTo)
		for i := range fine {
			fine[i].Step, fine[i].Keep = 1, min(fine[i].Keep, fullUpTo)
		}
		b.inside(Crossing, outline, fine, fullUpTo)
	}
	coarse := plane.Fill(box, 6, b.seed+12, b.grade)
	for i := range coarse {
		coarse[i].From, coarse[i].Keep = plainly, float32(math.Inf(1))
	}
	b.inside(Crossing, outline, coarse, 2*plainly)
	b.thing++
}

// graded is a road's height where it passes at: the ground's, evened over a stretch round it
func graded(ground func(geom.Vec) float32) func(geom.Vec) float32 {
	return func(at geom.Vec) float32 {
		var sum float32
		n := 0
		for dx := float32(-12); dx <= 12; dx += 6 {
			for dy := float32(-12); dy <= 12; dy += 6 {
				sum += ground(geom.NewVec(at.X+dx, at.Y+dy))
				n++
			}
		}
		return sum / float32(n)
	}
}

func unit(v geom.Vec) geom.Vec {
	l := f32.Sqrt(v.X*v.X + v.Y*v.Y)
	return geom.NewVec(v.X/l, v.Y/l)
}

// trimmed is a road's path short of the junctions its ends stand at, and how long its first
// and last stretch must be to stand across a junction's end
func trimmed(
	path []geom.Vec, js []Junction, ms []plane.Meeting,
) (out []geom.Vec, head, tail float32) {
	out = append(out, path...)
	cut := func(end, next geom.Vec) (geom.Vec, bool) {
		for k, j := range js {
			if f32.Abs(j.At.X-end.X) > 1 || f32.Abs(j.At.Y-end.Y) > 1 {
				continue
			}
			d := unit(next.Sub(end))
			for i, way := range j.Ways {
				w := unit(way)
				if w.X*d.X+w.Y*d.Y > 0.99 {
					by := ms[k].Ends[i]
					return geom.NewVec(j.At.X+w.X*by, j.At.Y+w.Y*by), true
				}
			}
		}
		return end, false
	}
	// the path's points the junction takes go, its end put where the junction's begins
	shorten := func(pts []geom.Vec) ([]geom.Vec, bool) {
		at, ok := cut(pts[0], pts[1])
		if !ok {
			return pts, false
		}
		reach := at.Sub(pts[0])
		far := reach.X*reach.X + reach.Y*reach.Y
		k := 1
		for k < len(pts)-1 {
			d := pts[k].Sub(pts[0])
			if d.X*d.X+d.Y*d.Y > far {
				break
			}
			k++
		}
		return append([]geom.Vec{at}, pts[k:]...), true
	}
	var ok bool
	if out, ok = shorten(out); ok {
		head = lead
	}
	reverse(out)
	if out, ok = shorten(out); ok {
		tail = lead
	}
	reverse(out)
	return out, head, tail
}

func reverse(pts []geom.Vec) {
	for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
		pts[i], pts[j] = pts[j], pts[i]
	}
}

// corridor is the outline of the ground within half of a path
func corridor(path []geom.Vec, half float32) []geom.Vec {
	var left, right []geom.Vec
	for k := range path {
		a, b := path[max(k-1, 0)], path[min(k+1, len(path)-1)]
		d := unit(b.Sub(a))
		left = append(left, geom.NewVec(path[k].X-d.Y*half, path[k].Y+d.X*half))
		right = append(right, geom.NewVec(path[k].X+d.Y*half, path[k].Y-d.X*half))
	}
	reverse(right)
	return append(left, right...)
}
