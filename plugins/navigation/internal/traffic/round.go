package traffic

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/navigation/internal/bodies"
	"github.com/kjkrol/gram/plugins/world"
)

// Standing gives the rings of what stands for good a body on layers spanning band may meet
// within box, a ring's sides from each A round to its B (collision.Plugin.Standing).
type Standing func(layers world.Layers, band collision.Band, box geom.AABB,
	each func(sides []collide.FieldWall) bool)

const (
	// how many places of a way are led round what stands: those a lookahead reaches
	roundAhead = 3
	// how far off a ring a body's middle keeps, and how far off it is led, in halves of the
	// body: its box does not turn with a side, and a lookahead cuts a corner
	roundTight = 1.2
	roundClear = 2.2
	// a corner is pushed out no further than this many times the sides are
	roundMitre = 2
	// the corners a ring is led round by at the most (collision.OutlineCorners)
	roundCorners = collision.OutlineCorners
)

// rounds are the rings gathered round a way, a walk's scratch: each as it stands, pushed out
// to where a body's middle may not come, and to where it is led
type rounds struct {
	standing Standing
	take     func(sides []collide.FieldWall) bool

	tightBy, clearBy float32
	raw, tight, led  []geom.Vec
	from             []int32
	bent             []geom.Vec
	one              [1]geom.Vec
}

// WithStanding has the units led round what stands for good by its outline.
func (s *System) WithStanding(standing Standing) *System {
	s.rounds.standing = standing
	s.rounds.take = s.rounds.ring
	return s
}

// ring takes a ring's sides into the scratch
func (r *rounds) ring(sides []collide.FieldWall) bool {
	n := len(sides)
	if n < 3 || n > roundCorners {
		return true
	}
	var area float32
	for _, w := range sides {
		area += w.A.X*w.B.Y - w.A.Y*w.B.X
	}
	turn := float32(1)
	if area < 0 {
		turn = -1
	}
	out := func(w collide.FieldWall) geom.Vec {
		dx, dy := w.B.X-w.A.X, w.B.Y-w.A.Y
		l := f32.Hypot(dx, dy)
		if l == 0 {
			return geom.Vec{}
		}
		return geom.NewVec(turn*dy/l, -turn*dx/l)
	}
	r.from = append(r.from, int32(len(r.raw)))
	for k, w := range sides {
		a, b := out(sides[(k+n-1)%n]), out(w)
		m := geom.NewVec(a.X+b.X, a.Y+b.Y)
		if d := 1 + a.X*b.X + a.Y*b.Y; d*roundMitre > 1 {
			m = geom.NewVec(m.X/d, m.Y/d)
		} else if l := f32.Hypot(m.X, m.Y); l > 0 {
			m = geom.NewVec(m.X/l*roundMitre, m.Y/l*roundMitre)
		} else {
			m = b
		}
		r.raw = append(r.raw, w.A)
		r.tight = append(r.tight, geom.NewVec(w.A.X+m.X*r.tightBy, w.A.Y+m.Y*r.tightBy))
		r.led = append(r.led, geom.NewVec(w.A.X+m.X*r.clearBy, w.A.Y+m.Y*r.clearBy))
	}
	return true
}

// gather takes the rings a body m may meet between lo and hi into the scratch and reports
// whether there are any
func (r *rounds) gather(m *bodies.Member, lo, hi geom.Vec) bool {
	box := m.Pos.AABB
	half := max(box.BottomRight.X-box.TopLeft.X, box.BottomRight.Y-box.TopLeft.Y) / 2
	r.tightBy, r.clearBy = half*roundTight, half*roundClear
	r.raw, r.tight, r.led, r.from = r.raw[:0], r.tight[:0], r.led[:0], r.from[:0]
	by := r.clearBy * roundMitre
	// what stands as far off as the box reaches stands on ground as much higher or lower at the
	// most: a way round is chosen the same from wherever on a slope the unit is
	band := collision.BandOf(&m.Z)
	band.Bottom -= max(hi.X-lo.X, hi.Y-lo.Y) + by
	band.Top += max(hi.X-lo.X, hi.Y-lo.Y) + by
	r.standing(0, band,
		geom.NewAABB(geom.NewVec(lo.X-by, lo.Y-by), geom.NewVec(hi.X+by, hi.Y+by)), r.take)
	return len(r.from) > 0
}

// of is ring k of pts, the corners of every ring gathered
func (r *rounds) of(pts []geom.Vec, k int) []geom.Vec {
	end := len(pts)
	if k+1 < len(r.from) {
		end = int(r.from[k+1])
	}
	return pts[r.from[k]:end]
}

// held is the ring whose tight outline holds p, -1 for none
func (r *rounds) held(p geom.Vec) int {
	for k := range r.from {
		if within(p, r.of(r.tight, k)) {
			return k
		}
	}
	return -1
}

// round is the way have → route led round what stands for good near its first places: a place
// within a ring, but the way's last, is left out, and a stretch through one goes by the ring's
// corners, the shorter way round
func (s *System) round(m *bodies.Member, have geom.Vec, route []geom.Vec) []geom.Vec {
	r := &s.rounds
	if r.standing == nil || len(route) == 0 {
		return route
	}
	n := min(len(route), roundAhead)
	lo, hi := have, have
	for _, p := range route[:n] {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	if !r.gather(m, lo, hi) {
		return route
	}
	// a way round a ring is chosen knowing all that stands by it, wherever the unit is
	if at, to, met := r.reach(have, route[:n], lo, hi); met {
		r.gather(m, at, to)
	}
	out, from := r.bent[:0], have
	for i, p := range route[:n] {
		if i < len(route)-1 && r.held(p) >= 0 {
			continue
		}
		out = r.pass(from, p, out)
		out = append(out, p)
		from = p
	}
	r.bent = append(out, route[n:]...)
	return r.bent
}

// reach is the box from lo to hi grown to hold the led outlines of the rings the way have →
// route runs through, and whether it runs through any
func (r *rounds) reach(have geom.Vec, route []geom.Vec, lo, hi geom.Vec) (at, to geom.Vec,
	met bool) {
	from := have
	for _, p := range route {
		for k := range r.from {
			if !through(from, p, r.of(r.tight, k)) {
				continue
			}
			met = true
			for _, c := range r.of(r.led, k) {
				lo = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y))
				hi = geom.NewVec(max(hi.X, c.X), max(hi.Y, c.Y))
			}
		}
		from = p
	}
	return lo, hi, met
}

// straight is the way from have to want, or as far towards the first place of the way round
// what stands between them
func (s *System) straight(m *bodies.Member, have, want geom.Vec) geom.Vec {
	way := geom.NewVec(want.X-have.X, want.Y-have.Y)
	s.rounds.one[0] = want
	bent := s.round(m, have, s.rounds.one[:])
	if len(bent) < 2 {
		return way
	}
	to := geom.NewVec(bent[0].X-have.X, bent[0].Y-have.Y)
	l := f32.Hypot(to.X, to.Y)
	if l == 0 {
		return way
	}
	dist := f32.Hypot(way.X, way.Y)
	return geom.NewVec(to.X/l*dist, to.Y/l*dist)
}

// clearOf is a goal's place end, or, with what stands for good over it, where a unit at have
// coming straight at it meets the ring it is led round by: nobody arrives within one
func (s *System) clearOf(m *bodies.Member, have, end geom.Vec) geom.Vec {
	r := &s.rounds
	if r.standing == nil || !r.gather(m, end, end) {
		return end
	}
	k := r.held(end)
	if k < 0 {
		return end
	}
	led := r.of(r.led, k)
	if within(have, led) {
		return have
	}
	dx, dy := end.X-have.X, end.Y-have.Y
	first := float32(1)
	for i, a := range led {
		b := led[(i+1)%len(led)]
		ex, ey := b.X-a.X, b.Y-a.Y
		d := dx*ey - dy*ex
		if d == 0 {
			continue
		}
		t := ((a.X-have.X)*ey - (a.Y-have.Y)*ex) / d
		u := ((a.X-have.X)*dy - (a.Y-have.Y)*dx) / d
		if t >= 0 && t < first && u >= 0 && u <= 1 {
			first = t
		}
	}
	return geom.NewVec(have.X+dx*first, have.Y+dy*first)
}

// pass appends to dst the corners the stretch from a to b goes by round the rings it runs
// through, a ring after another
func (r *rounds) pass(a, b geom.Vec, dst []geom.Vec) []geom.Vec {
	for range len(r.from) {
		k := r.across(a, b)
		if k < 0 {
			return dst
		}
		n := len(dst)
		dst = r.detour(k, a, b, dst)
		if len(dst) == n {
			return dst
		}
		a = dst[len(dst)-1]
	}
	return dst
}

// across is the ring the stretch from a to b runs through first, -1 for none
func (r *rounds) across(a, b geom.Vec) int {
	first, nearest := -1, f32.Inf(1)
	for k := range r.from {
		ring := r.of(r.tight, k)
		if within(a, ring) {
			ring = r.of(r.raw, k)
		}
		if !through(a, b, ring) {
			continue
		}
		mid := r.of(r.raw, k)[0]
		if d := f32.Hypot(mid.X-a.X, mid.Y-a.Y); d < nearest {
			first, nearest = k, d
		}
	}
	return first
}

// detour appends to dst the corners of ring k's led outline on the shortest way from a to b
// that runs through no ring gathered, or through ring k alone where the others leave none;
// nothing where there is none
func (r *rounds) detour(k int, a, b geom.Vec, dst []geom.Vec) []geom.Vec {
	if n := len(dst); len(r.from) > 1 {
		if dst = r.way(k, a, b, false, dst); len(dst) > n {
			return dst
		}
	}
	return r.way(k, a, b, true, dst)
}

// barred reports whether the stretch from u to v runs through a ring gathered, ring k alone
// where alone; an end of the way within a ring's tight outline is left and come to past the
// ring itself
func (r *rounds) barred(k int, u, v geom.Vec, ends, alone bool) bool {
	for j := range r.from {
		if alone && j != k {
			continue
		}
		ring := r.of(r.tight, j)
		if ends && (within(u, ring) || within(v, ring)) {
			ring = r.of(r.raw, j)
		}
		if through(u, v, ring) {
			return true
		}
	}
	return false
}

func (r *rounds) way(k int, a, b geom.Vec, alone bool, dst []geom.Vec) []geom.Vec {
	led := r.of(r.led, k)
	n := len(led)
	var (
		at   [roundCorners + 2]geom.Vec
		cost [roundCorners + 2]float32
		prev [roundCorners + 2]int8
		done [roundCorners + 2]bool
	)
	at[0] = a
	copy(at[1:], led)
	at[n+1] = b
	for i := range cost[:n+2] {
		cost[i], prev[i] = f32.Inf(1), -1
	}
	// a corner within another ring is no place to go by
	for i := 1; i <= n && !alone; i++ {
		done[i] = r.held(at[i]) >= 0
	}
	cost[0] = 0
	for {
		u := -1
		for i := range n + 2 {
			if !done[i] && cost[i] < f32.Inf(1) && (u < 0 || cost[i] < cost[u]) {
				u = i
			}
		}
		if u < 0 || u == n+1 {
			break
		}
		done[u] = true
		for v := 1; v < n+2; v++ {
			if done[v] || r.barred(k, at[u], at[v], u == 0 || v == n+1, alone) {
				continue
			}
			if c := cost[u] + f32.Hypot(at[v].X-at[u].X, at[v].Y-at[u].Y); c < cost[v] {
				cost[v], prev[v] = c, int8(u)
			}
		}
	}
	if prev[n+1] < 0 {
		return dst
	}
	from := len(dst)
	for v := prev[n+1]; v > 0; v = prev[v] {
		dst = append(dst, at[v])
	}
	for i, j := from, len(dst)-1; i < j; i, j = i+1, j-1 {
		dst[i], dst[j] = dst[j], dst[i]
	}
	return dst
}

// within reports whether p lies inside ring
func within(p geom.Vec, ring []geom.Vec) bool {
	in := false
	n := len(ring)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// through reports whether the stretch from a to b runs inside ring: across a side of it, or
// with its middle within
func through(a, b geom.Vec, ring []geom.Vec) bool {
	side := func(p, q, r geom.Vec) float32 {
		return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X)
	}
	n := len(ring)
	for i := range n {
		c, d := ring[i], ring[(i+1)%n]
		if side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0 {
			return true
		}
	}
	return within(geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2), ring)
}
