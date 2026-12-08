package mosaic

import (
	"cmp"
	"container/heap"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// wayIn is a strip's line as a level keeps it, within the cell's outline: its places past the
// outline at either end left out, a stretch leaving it led round it (bentIn), then thinned to a
// tolerance with no stretch leaving the outline; none where fewer than two places are left
func wayIn(way []geom.Vec, rings [][]geom.Vec, tolerance float32) []geom.Vec {
	from, to := 0, len(way)
	for from < to && !inRings(rings, way[from]) {
		from++
	}
	for to > from && !inRings(rings, way[to-1]) {
		to--
	}
	if to-from < 2 {
		return nil
	}
	way = bentIn(way[from:to], rings)
	keep := make([]bool, len(way))
	keep[0], keep[len(way)-1] = true, true
	var thin func(i, j int)
	thin = func(i, j int) {
		if j <= i+1 {
			return
		}
		far, d := i+1, -1.0
		for k := i + 1; k < j; k++ {
			if e := segOff(way[k], way[i], way[j]); e > d {
				far, d = k, e
			}
		}
		if d <= float64(tolerance) && !crosses(rings, way[i], way[j]) {
			return
		}
		keep[far] = true
		thin(i, far)
		thin(far, j)
	}
	thin(0, len(way)-1)
	var out []geom.Vec
	for k, u := range way {
		if keep[k] {
			out = append(out, u)
		}
	}
	return unfoldedIn(out, rings)
}

// how far a line is read back and ahead of a place to tell whether it turns back there, and how
// near an end a place it turns back at cuts the line there, metres
const (
	foldReach = 1.0
	foldEnd   = 2.0
)

// unfoldedIn is a line within a cell that turns back by more than a right angle within
// foldReach nowhere but where going straight on would leave the cell: cut at such a place within
// foldEnd of an end, without the place elsewhere
func unfoldedIn(way []geom.Vec, rings [][]geom.Vec) []geom.Vec {
	for from := 1; len(way) >= 3; {
		k := foldIn(way, from)
		if k < 0 {
			break
		}
		at, length := lengthAlong(way[:k+1]), lengthAlong(way)
		// a place gone, the places before it read the way on over another metre: look again
		// from the first
		switch {
		case at <= foldEnd:
			way, from = way[k:], 1
		case length-at <= foldEnd:
			way, from = way[:k+1], 1
		case !crosses(rings, way[k-1], way[k+1]):
			way, from = append(way[:k:k], way[k+1:]...), 1
		default:
			from = k + 1
		}
	}
	return way
}

// foldIn is the first place of a line from the from-th where it turns back by more than a
// right angle, the way it comes over foldReach before against the way it goes over foldReach
// after; -1 none
func foldIn(way []geom.Vec, from int) int {
	length := lengthAlong(way)
	at := lengthAlong(way[:from+1])
	for k := from; k+1 < len(way); k++ {
		back := placeAlong(way, math.Max(at-foldReach, 0))
		ahead := placeAlong(way, math.Min(at+foldReach, length))
		in, out := way[k].Sub(back), ahead.Sub(way[k])
		if in.X*out.X+in.Y*out.Y < 0 {
			return k
		}
		at += dist64(way[k], way[k+1])
	}
	return -1
}

const (
	// how far within a cell's outline a place put to keep its line within stands, metres, nearer
	// down to withinLeast where the cell is narrower there: a float32 holds a place to 4 mm at
	// an island's 48 km
	withinBy    = 0.05
	withinLeast = 0.005
	// how many times a stretch leaving a cell is bent in at the most
	bends = 12
)

// withins are how far within a cell's outline a place put in is tried at, the nearer after
func withins(yield func(float64) bool) {
	for by := withinBy; by >= withinLeast; by /= 2 {
		if !yield(by) {
			return
		}
	}
}

// bentIn is a line within a cell's outline: a place of it outside moved within, and a stretch
// of it leaving the outline led round the outline's corners between where it leaves and comes
// back, the shorter way, each a hair within
func bentIn(way []geom.Vec, rings [][]geom.Vec) []geom.Vec {
	out := []geom.Vec{keptIn(rings, way[0])}
	for k := 1; k < len(way); k++ {
		b := keptIn(rings, way[k])
		out = append(bend(out, out[len(out)-1], b, rings, 0), b)
	}
	return out
}

func bend(out []geom.Vec, a, b geom.Vec, rings [][]geom.Vec, n int) []geom.Vec {
	if n >= bends {
		return out
	}
	round := roundOutside(rings, a, b)
	if len(round) == 0 {
		return out
	}
	from := a
	for _, q := range round {
		out = append(bend(out, from, q, rings, n+1), q)
		from = q
	}
	return bend(out, from, b, rings, n+1)
}

// roundOutside is the way round the first piece of the stretch from a to b lying outside a
// cell's outline: the corners of the ring it leaves and comes back by between the two edges,
// the shorter way, each withinBy within; none where the stretch stays within
func roundOutside(rings [][]geom.Vec, a, b geom.Vec) []geom.Vec {
	ms := meetings(rings, a, b)
	for i := 0; i+1 < len(ms); i++ {
		m0, m1 := ms[i], ms[i+1]
		if m0.ring < 0 || m1.ring != m0.ring ||
			inRings(rings, between(a, b, (m0.t+m1.t)/2)) {
			continue
		}
		r := rings[m0.ring]
		n := len(r)
		var ahead, back []geom.Vec
		la, lb := 0.0, 0.0
		for k := (m0.edge + 1) % n; ; k = (k + 1) % n {
			ahead = append(ahead, r[k])
			if k == m1.edge {
				break
			}
		}
		for k := m0.edge; ; k = (k + n - 1) % n {
			back = append(back, r[k])
			if k == (m1.edge+1)%n {
				break
			}
		}
		if m0.edge == m1.edge {
			ahead, back = nil, nil
		}
		la, lb = lengthAlong(ahead), lengthAlong(back)
		way := ahead
		if len(back) > 0 && (len(ahead) == 0 || lb < la) {
			way = back
		}
		var out []geom.Vec
		for _, u := range way {
			if q, ok := cornerIn(rings, u); ok {
				out = append(out, q)
			}
		}
		if len(out) == 0 {
			out = append(out, keptIn(rings, farthestOut(rings, a, b)))
		}
		return out
	}
	return nil
}

// edgeMeet is where along a stretch, 0 to 1, it meets an edge of a cell's rings: the ring and
// the edge from its corner of that number, -1 at the stretch's ends
type edgeMeet struct {
	t          float64
	ring, edge int
}

// meetings are where the stretch from a to b meets a cell's edges, its ends among them, in order
func meetings(rings [][]geom.Vec, a, b geom.Vec) []edgeMeet {
	ax, ay := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-ax, float64(b.Y)-ay
	ms := []edgeMeet{{0, -1, -1}, {1, -1, -1}}
	for ri, r := range rings {
		for k := range r {
			p, q := r[k], r[(k+1)%len(r)]
			px, py := float64(p.X), float64(p.Y)
			ex, ey := float64(q.X)-px, float64(q.Y)-py
			den := dx*ey - dy*ex
			if den == 0 {
				continue
			}
			t := ((px-ax)*ey - (py-ay)*ex) / den
			u := ((px-ax)*dy - (py-ay)*dx) / den
			if t > 0 && t < 1 && u >= 0 && u <= 1 {
				ms = append(ms, edgeMeet{t, ri, k})
			}
		}
	}
	slices.SortFunc(ms, func(x, y edgeMeet) int { return cmp.Compare(x.t, y.t) })
	return ms
}

// cornerIn is a corner of a cell's outline moved withinBy within it, or nearer where the cell is
// narrower there, along the way between its two edges; false where neither side is within
func cornerIn(rings [][]geom.Vec, u geom.Vec) (geom.Vec, bool) {
	for _, r := range rings {
		for k, c := range r {
			if c != u {
				continue
			}
			prev, next := r[(k+len(r)-1)%len(r)], r[(k+1)%len(r)]
			ux, uy := float64(u.X), float64(u.Y)
			ix, iy := ux-float64(prev.X), uy-float64(prev.Y)
			ox, oy := float64(next.X)-ux, float64(next.Y)-uy
			li, lo := math.Hypot(ix, iy), math.Hypot(ox, oy)
			if li == 0 || lo == 0 {
				continue
			}
			// the edges' left sides summed, the corner's bisector
			wx, wy := -iy/li-oy/lo, ix/li+ox/lo
			if l := math.Hypot(wx, wy); l > 0 {
				wx, wy = wx/l, wy/l
			} else {
				wx, wy = ix/li, iy/li
			}
			for by := range withins {
				for _, side := range [2]float64{1, -1} {
					q := geom.NewVec(float32(ux+side*wx*by), float32(uy+side*wy*by))
					if inRings(rings, q) {
						return q, true
					}
				}
			}
		}
	}
	return u, false
}

// keptIn is a place of a cell's outline: itself where it lies within, else withinBy within the
// outline from its edge's place nearest it, nearer where the cell is narrower there, farther
// where the nearest edge is no way in
func keptIn(rings [][]geom.Vec, p geom.Vec) geom.Vec {
	if inRings(rings, p) {
		return p
	}
	best, near := math.Inf(1), p
	for _, r := range rings {
		for k := range r {
			if q := nearestOn(p, r[k], r[(k+1)%len(r)]); dist64(p, q) < best {
				best, near = dist64(p, q), q
			}
		}
	}
	if best == 0 {
		return p
	}
	for by := range keptBy {
		f := 1 + by/best
		q := geom.NewVec(float32(float64(p.X)+(float64(near.X)-float64(p.X))*f),
			float32(float64(p.Y)+(float64(near.Y)-float64(p.Y))*f))
		if inRings(rings, q) {
			return q
		}
	}
	return p
}

// farthestOut is the place of the stretch from a to b farthest outside a cell's outline: its
// pieces outside, between where it meets the outline, looked along
func farthestOut(rings [][]geom.Vec, a, b geom.Vec) geom.Vec {
	ms := meetings(rings, a, b)
	length := dist64(a, b)
	worst, where := 0.0, between(a, b, 0.5)
	for i := 0; i+1 < len(ms); i++ {
		t0, t1 := ms[i].t, ms[i+1].t
		if inRings(rings, between(a, b, (t0+t1)/2)) {
			continue
		}
		n := min(max(2, int(math.Ceil((t1-t0)*length/0.02))), 64)
		for s := 0; s <= n; s++ {
			p := between(a, b, t0+(t1-t0)*float64(s)/float64(n))
			if d := -depth(rings, p); d > worst {
				worst, where = d, p
			}
		}
	}
	return where
}

// nearestOn is the place of the stretch from a to b nearest p
func nearestOn(p, a, b geom.Vec) geom.Vec {
	ax, ay := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-ax, float64(b.Y)-ay
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, ((float64(p.X)-ax)*dx+(float64(p.Y)-ay)*dy)/l))
	}
	return geom.NewVec(float32(ax+t*dx), float32(ay+t*dy))
}

// middleOf is where one stands in a cell: halfway along its line, or the nearest place of the
// line to it that lies deeper in the cell than shared; without a line, or with none such, the
// place of its outline deepest within it
func middleOf(way []geom.Vec, rings [][]geom.Vec, box geom.AABB, anchor geom.Vec) geom.Vec {
	if len(way) >= 2 {
		half := lengthAlong(way) / 2
		if at := placeAlong(way, half); depth(rings, at) > shared {
			return at
		}
		best, near := geom.Vec{}, math.Inf(1)
		run := 0.0
		for k, u := range way {
			if k > 0 {
				run += dist64(way[k-1], u)
			}
			if d := math.Abs(run - half); d < near && depth(rings, u) > shared {
				best, near = u, d
			}
		}
		if !math.IsInf(near, 1) {
			return best
		}
	}
	return deepest(rings, box, anchor)
}

// the precision the deepest place of an outline is looked for to, metres
const deepPrecision = 0.05

// junctionMiddle is where one stands in a junction's middle cell, its middle deep the deepest
// place of its outline: the deepest of the junction's places lying within the cell that see
// every stretch it shares with a neighbour, mids their middles, else the place of the cell
// that sees the most of them, the deepest of those; a place sees a stretch where the straight
// way to its middle keeps within the cell but for the tolerance
func junctionMiddle(places, mids []geom.Vec, rings [][]geom.Vec, box geom.AABB, deep geom.Vec,
	tolerance float32) geom.Vec {
	// how many of the stretches a place sees, the count given up once it cannot come to least
	sees := func(at geom.Vec, least int) int {
		n := 0
		for k, m := range mids {
			if n+len(mids)-k < least {
				break
			}
			if !strays(rings, at, m, float64(tolerance)) {
				n++
			}
		}
		return n
	}
	best, deepest := deep, math.Inf(-1)
	for _, at := range places {
		if d := depth(rings, at); d > shared && d > deepest && sees(at, len(mids)) == len(mids) {
			best, deepest = at, d
		}
	}
	if !math.IsInf(deepest, -1) {
		return best
	}
	most := -1
	look := func(at geom.Vec) {
		d := depth(rings, at)
		if d <= shared || most == len(mids) && d <= deepest {
			return
		}
		least := most
		if d <= deepest {
			least++
		}
		if n := sees(at, least); n > most || n == most && d > deepest {
			best, most, deepest = at, n, d
		}
	}
	look(deep)
	if most == len(mids) {
		return best
	}
	for _, at := range places {
		look(at)
	}
	w := box.BottomRight.X - box.TopLeft.X
	h := box.BottomRight.Y - box.TopLeft.Y
	step := max(max(w, h)/middleLooks, 0.25)
	for y := box.TopLeft.Y + step/2; y < box.BottomRight.Y; y += step {
		for x := box.TopLeft.X + step/2; x < box.BottomRight.X; x += step {
			look(geom.NewVec(x, y))
		}
	}
	return best
}

// strays reports whether the straight way from a to b leaves a cell's outline by more than
// the tolerance: a piece of it outside is looked along where it is long enough to
func strays(rings [][]geom.Vec, a, b geom.Vec, tolerance float64) bool {
	ms := meetings(rings, a, b)
	length := dist64(a, b)
	for i := 0; i+1 < len(ms); i++ {
		t0, t1 := ms[i].t, ms[i+1].t
		if (t1-t0)*length <= 2*tolerance || inRings(rings, between(a, b, (t0+t1)/2)) {
			continue
		}
		n := min(max(2, int(math.Ceil((t1-t0)*length/0.02))), 64)
		for s := 0; s <= n; s++ {
			if -depth(rings, between(a, b, t0+(t1-t0)*float64(s)/float64(n))) > tolerance {
				return true
			}
		}
	}
	return false
}

// middleLooks is how many places across its box a junction's middle cell is looked at in, along
// its longer side, for the place seeing the most of its stretches
const middleLooks = 24

// deepest is the place of a cell's outline farthest from its edges within it, to
// deepPrecision: squares of its box split where one may hold a place deeper than the deepest
// found yet, from the anchor
func deepest(rings [][]geom.Vec, box geom.AABB, anchor geom.Vec) geom.Vec {
	w := float64(box.BottomRight.X - box.TopLeft.X)
	h := float64(box.BottomRight.Y - box.TopLeft.Y)
	side := math.Min(w, h)
	if side <= 0 {
		return anchor
	}
	best, deep := anchor, depth(rings, anchor)
	var q squares
	for x := float64(box.TopLeft.X); x < float64(box.BottomRight.X); x += side {
		for y := float64(box.TopLeft.Y); y < float64(box.BottomRight.Y); y += side {
			q.add(rings, x+side/2, y+side/2, side/2)
		}
	}
	heap.Init(&q)
	for q.Len() > 0 {
		s := heap.Pop(&q).(looked)
		if s.d > deep {
			best, deep = geom.NewVec(float32(s.x), float32(s.y)), s.d
		}
		if s.most-deep <= deepPrecision {
			break
		}
		h := s.half / 2
		for _, o := range [4][2]float64{{-h, -h}, {h, -h}, {-h, h}, {h, h}} {
			q.push(rings, s.x+o[0], s.y+o[1], h)
		}
	}
	return best
}

// looked is a square of an outline's box looked into: its middle, half its side, how deep its
// middle lies and the deepest any place of it may
type looked struct {
	x, y, half, d, most float64
}

// squares are the squares looked into, the one that may hold the deepest place first
type squares []looked

func (q squares) Len() int           { return len(q) }
func (q squares) Less(i, j int) bool { return q[i].most > q[j].most }
func (q squares) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *squares) Push(x any)        { *q = append(*q, x.(looked)) }
func (q *squares) Pop() any {
	old := *q
	s := old[len(old)-1]
	*q = old[:len(old)-1]
	return s
}

func (q *squares) add(rings [][]geom.Vec, x, y, half float64) {
	d := depth(rings, geom.NewVec(float32(x), float32(y)))
	*q = append(*q, looked{x, y, half, d, d + half*math.Sqrt2})
}

func (q *squares) push(rings [][]geom.Vec, x, y, half float64) {
	d := depth(rings, geom.NewVec(float32(x), float32(y)))
	heap.Push(q, looked{x, y, half, d, d + half*math.Sqrt2})
}

// depth is how far within a cell's outline a place lies, below zero outside it
func depth(rings [][]geom.Vec, at geom.Vec) float64 {
	d := math.Inf(1)
	for _, r := range rings {
		for k := range r {
			d = math.Min(d, segOff(at, r[k], r[(k+1)%len(r)]))
		}
	}
	if !inRings(rings, at) {
		return -d
	}
	return d
}

// inRings reports whether a place lies within a cell's rings, each crossed by a ray towards +x
func inRings(rings [][]geom.Vec, p geom.Vec) bool {
	in := false
	px, py := float64(p.X), float64(p.Y)
	for _, r := range rings {
		for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
			ax, ay := float64(r[i].X), float64(r[i].Y)
			bx, by := float64(r[j].X), float64(r[j].Y)
			if (ay > py) != (by > py) && px < (bx-ax)*(py-ay)/(by-ay)+ax {
				in = !in
			}
		}
	}
	return in
}

// crosses reports whether the stretch from a to b leaves a cell's outline: a piece of it
// between two places where it meets an edge lies outside
func crosses(rings [][]geom.Vec, a, b geom.Vec) bool {
	ms := meetings(rings, a, b)
	for i := 0; i+1 < len(ms); i++ {
		if !inRings(rings, between(a, b, (ms[i].t+ms[i+1].t)/2)) {
			return true
		}
	}
	return false
}

// between is the place a share t of the way from a to b
func between(a, b geom.Vec, t float64) geom.Vec {
	return geom.NewVec(float32(float64(a.X)+t*(float64(b.X)-float64(a.X))),
		float32(float64(a.Y)+t*(float64(b.Y)-float64(a.Y))))
}

// segOff is how far p lies from the stretch from a to b, in float64
func segOff(p, a, b geom.Vec) float64 {
	ax, ay := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-ax, float64(b.Y)-ay
	px, py := float64(p.X)-ax, float64(p.Y)-ay
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, (px*dx+py*dy)/l))
	}
	return math.Hypot(px-t*dx, py-t*dy)
}

func dist64(a, b geom.Vec) float64 {
	return math.Hypot(float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y))
}

// lengthAlong is a line's length
func lengthAlong(way []geom.Vec) float64 {
	l := 0.0
	for k := 1; k < len(way); k++ {
		l += dist64(way[k-1], way[k])
	}
	return l
}

// placeAlong is the place a distance along a line from its start
func placeAlong(way []geom.Vec, s float64) geom.Vec {
	for k := 1; k < len(way); k++ {
		l := dist64(way[k-1], way[k])
		if s <= l || k == len(way)-1 {
			t := 0.0
			if l > 0 {
				t = math.Max(0, math.Min(1, s/l))
			}
			a, b := way[k-1], way[k]
			return geom.NewVec(float32(float64(a.X)+t*(float64(b.X)-float64(a.X))),
				float32(float64(a.Y)+t*(float64(b.Y)-float64(a.Y))))
		}
		s -= l
	}
	return way[0]
}

// footAlong is how far along a line from its start the place of it nearest p lies
func footAlong(way []geom.Vec, p geom.Vec) float64 {
	s, _ := footWithin(way, p, math.Inf(-1), math.Inf(1))
	return s
}

// footWithin is how far along a line from its start the place of its part from lo to hi along
// it nearest p lies, and how far p lies from it
func footWithin(way []geom.Vec, p geom.Vec, lo, hi float64) (float64, float64) {
	best, at, run := math.Inf(1), math.Max(lo, 0), 0.0
	for k := 1; k < len(way); k++ {
		a, b := way[k-1], way[k]
		ax, ay := float64(a.X), float64(a.Y)
		dx, dy := float64(b.X)-ax, float64(b.Y)-ay
		l := math.Hypot(dx, dy)
		if run > hi || run+l < lo {
			run += l
			continue
		}
		t := 0.0
		if l > 0 {
			t0, t1 := math.Max((lo-run)/l, 0), math.Min((hi-run)/l, 1)
			t = math.Max(t0, math.Min(t1, ((float64(p.X)-ax)*dx+(float64(p.Y)-ay)*dy)/(l*l)))
		}
		if d := math.Hypot(float64(p.X)-ax-t*dx, float64(p.Y)-ay-t*dy); d < best {
			best, at = d, run+t*l
		}
		run += l
	}
	return at, best
}

// feetOf is the span of a cell's line a stretch of its edge lies beside: the least and the
// greatest of the places of the line nearest the stretch's corners within reach of the place
// nearest its middle, so a line passing the stretch on two sides, or come round to its start
// beside it, gives the span on its middle's side; zeros with no line
func feetOf(way, run []geom.Vec) [2]float32 {
	if len(way) < 2 || len(run) == 0 {
		return [2]float32{}
	}
	m, off := footWithin(way, placeAlong(run, lengthAlong(run)/2), math.Inf(-1), math.Inf(1))
	reach := lengthAlong(run)/2 + 2*off + footSlack
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, u := range run {
		s, _ := footWithin(way, u, m-reach, m+reach)
		lo, hi = math.Min(lo, s), math.Max(hi, s)
	}
	var length float32
	for k := 1; k < len(way); k++ {
		d := way[k].Sub(way[k-1])
		length += f32.Hypot(d.X, d.Y)
	}
	end := math.Max(float64(length)-footShort, 0)
	return [2]float32{float32(math.Min(lo, end)), float32(math.Min(hi, end))}
}

// how much farther along its line than half the stretch, and twice the line's way off it, a
// stretch's corners are looked for from its middle's place, metres
const footSlack = 2.0

// how far short of its line's end a foot keeps, metres: a reader summing the line in float32
// finds it a hair shorter than the bake does in float64, and a foot past the end it reads lies
// on no piece of it
const footShort = 0.001

// pair has each pair of neighbours share the portal the lesser of the two worked out: the other
// tells its ends the other way round, as long and its kerb the other way up, and each its feet
// along its own line. A neighbour byID has none of, a cell found elsewhere, is left as its
// cell told it.
func pair(cells []*baked, byID func(uint32) *baked) {
	for _, b := range cells {
		c := &b.cell
		for j := range c.Neighbours {
			nb := &c.Neighbours[j]
			if nb.ID > c.ID {
				continue
			}
			o := byID(nb.ID)
			if o == nil {
				continue
			}
			for jj := range o.cell.Neighbours {
				if on := o.cell.Neighbours[jj]; on.ID == c.ID {
					nb.Portal = [2]geom.Vec{on.Portal[1], on.Portal[0]}
					nb.Width, nb.Kerb = on.Width, -on.Kerb
					b.runs[j] = reversedRun(o.runs[jj])
					break
				}
			}
		}
	}
	for _, b := range cells {
		for j := range b.cell.Neighbours {
			b.cell.Neighbours[j].Feet = feetOf(b.cell.Way, b.runs[j])
		}
	}
}

func reversedRun(run []geom.Vec) []geom.Vec {
	out := make([]geom.Vec, len(run))
	for k, u := range run {
		out[len(run)-1-k] = u
	}
	return out
}

// keptBy are how far within a cell's outline a place outside it is tried at: withins, then
// farther up to a metre
func keptBy(yield func(float64) bool) {
	for by := range withins {
		if !yield(by) {
			return
		}
	}
	for by := 2 * withinBy; by <= 1; by *= 2 {
		if !yield(by) {
			return
		}
	}
}
