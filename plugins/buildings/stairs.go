package buildings

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// a model's steps before its door, in the door's widths: its landing's depth and the steps'
// width, a step's tread and its riser; how many steps lead straight out before a turn and how
// many winders take the turn
const (
	stairLanding = 1
	stairWide    = 1.5
	stairTread   = 0.28
	stairRiser   = 0.18
	stairOut     = 2
	stairWinders = 3
)

// the rails of a model's steps, in the door's widths: how far a flight falls to its foot to have
// them, how high over its nosings they run, how thick they and their posts are; and how many
// steps a post stands apart at the most
const (
	stairRailed = 1
	railHigh    = 1
	railThick   = 0.1
	railPost    = 0.14
	railEvery   = 4
)

// stairShape is the way a model's steps lead off its door: straight out, along its wall to the
// right or to the left as one walks out, or a few steps out and round a quarter turn of winders
// to run on along its wall either way.
type stairShape uint8

const (
	straightStairs stairShape = iota
	rightStairs
	leftStairs
	rightWinding
	leftWinding
)

// flight is a model's steps before its door as they stand: their shape, the solids of their
// landing and steps and those of their rails, where they end and the way out of them there, the
// ground there, how many steps lead down off the landing, and where the first of them meets the
// landing, in the middle of its width; of winding ones, where the lines of their steps out and
// along the wall meet in the middle of the turn
type flight struct {
	shape        stairShape
	steps, rails []solid
	foot, way    geom.Vec
	ground       float32
	treads       int
	head, turn   geom.Vec
}

// surround is what lies round a model's steps as their shape is chosen.
type surround interface {
	// taken reports whether the ring lies over anything standing for good but the building's own
	taken(ring []geom.Vec) bool
	// wet reports whether the place is water or a hole, of no ground a step stands on
	wet(at geom.Vec) bool
	// joined is how near what the door's socket standing as s is joined to lies, false where
	// nothing is; barred reports whether something bars it there
	joined(s outline.Socket) (float32, bool)
	barred(s outline.Socket) bool
}

// stairs are the steps before the door of the building b of spec, a model, standing with its
// foot at foot on the ground at, round them what round says: none where the ground before its
// door lies within a riser of its threshold. Of the shapes the ground lets fall no farther than
// the kind's Stairs, lying over nothing that stands for good and ending on dry ground before
// nothing barring the door, the one ending nearest what the door is joined to wins, else the
// one of the fewest steps, straight out where they are alike; they wind only where no straight
// flight may stand. Where keep is given, only the shapes it keeps stand.
func (s Spec) stairs(b standing, foot float32, at func(geom.Vec) float32,
	round surround, keep func(flight) bool) flight {
	d := s.hung
	w := stairway{
		sill:  b.placed(d.at),
		out:   b.turned(d.out),
		floor: foot + d.floor,
		riser: stairRiser * d.wide,
		tread: stairTread * d.wide,
		wide:  stairWide * d.wide,
		deep:  stairLanding * d.wide,
		door:  d.wide,
		at:    at,
	}
	w.side = geom.NewVec(-w.out.Y, w.out.X)
	none := flight{foot: w.sill, way: w.out, ground: w.floor}
	if !d.leaf || s.Stairs <= 0 || w.floor-at(w.pt(w.deep, 0)) < w.riser {
		return none
	}
	var best flight
	var near float32
	found, joined := false, false
	for _, shape := range [...]stairShape{straightStairs, rightStairs, leftStairs,
		rightWinding, leftWinding} {
		if found && shape >= rightWinding {
			break
		}
		f, ok := w.flight(shape, s.Stairs)
		if !ok || keep != nil && !keep(f) || w.taken(f, round) || round.wet(f.foot) {
			continue
		}
		socket := outline.Socket{At: f.foot, Way: f.way, Height: f.ground, Width: d.wide}
		if round.barred(socket) {
			continue
		}
		n, j := round.joined(socket)
		switch {
		case !found:
		case j != joined:
			if !j {
				continue
			}
		case j && n != near:
			if n > near {
				continue
			}
		case f.treads >= best.treads:
			continue
		}
		best, near, found, joined = f, n, true, j
	}
	if !found {
		return none
	}
	if w.floor-best.ground > stairRailed*w.door {
		best.rails = w.railed(best)
	}
	return best
}

// stairway is what a model's steps are laid by: the middle of its threshold, the way out of it
// and the way to the right, how high its threshold stands, a step's riser and tread, the steps'
// width, the landing's depth, the door's width, and the ground
type stairway struct {
	sill, out, side  geom.Vec
	floor            float32
	riser, tread     float32
	wide, deep, door float32
	at               func(geom.Vec) float32
}

// pt is the place along units out of the threshold's middle and across units to the right
func (w *stairway) pt(along, across float32) geom.Vec {
	return off(w.sill, w.out, w.side, along, across)
}

// slab is a step out of the threshold from a0 to a1 and to the right of it from c0 to c1, its
// top at top, standing on the lowest ground under it
func (w *stairway) slab(a0, a1, c0, c1, top float32) solid {
	st := solid{
		mid:    w.pt((a0+a1)/2, (c0+c1)/2),
		half:   geom.NewVec((a1-a0)/2, (c1-c0)/2),
		dir:    w.out,
		foot:   top,
		eaves:  top,
		ground: top,
	}
	for _, a := range [2]float32{a0, a1} {
		for _, c := range [2]float32{c0, c1} {
			st.foot = min(st.foot, w.at(w.pt(a, c)))
		}
	}
	return st
}

// wedge is a winder pointed at apex, between the ways from and to as far as the steps are wide,
// its top at top, standing on the lowest ground under it
func (w *stairway) wedge(apex, from, to geom.Vec, top float32) solid {
	mid := from.Add(to)
	l := f32.Hypot(mid.X, mid.Y)
	way := geom.NewVec(mid.X/l, mid.Y/l)
	cos := from.X*way.X + from.Y*way.Y
	sin := f32.Abs(from.X*way.Y - from.Y*way.X)
	long := w.wide * cos
	st := solid{
		mid:    apex.Add(scaled(way, long/2)),
		half:   geom.NewVec(long/2, w.wide*sin/2),
		dir:    way,
		taper:  1,
		foot:   top,
		eaves:  top,
		ground: top,
	}
	for _, p := range [3]geom.Vec{apex, apex.Add(scaled(from, w.wide)),
		apex.Add(scaled(to, w.wide))} {
		st.foot = min(st.foot, w.at(p))
	}
	return st
}

// turning is the way off the inner corner of a turn of winders the turn has come round to by
// angle, from straight across the steps (0) to straight out (a quarter turn); sign the way the
// turn goes, 1 to the right
func (w *stairway) turning(angle, sign float32) geom.Vec {
	sin, cos := f32.Sincos(angle)
	return scaled(w.out, sin).Sub(scaled(w.side, sign*cos))
}

// a step as a flight lays it: its solid, where the ground is read before it is laid, where the
// flight ends and the way out there where it ends before it
type stepAt struct {
	step       solid
	ahead      geom.Vec
	foot, way  geom.Vec
	turnsStill bool
}

// flight is the steps of the shape before the door, false where the ground does not let them be
// laid: as long as they fall no farther than most, and a turn taken whole
func (w *stairway) flight(shape stairShape, most float32) (flight, bool) {
	sign := float32(1)
	if shape == leftStairs || shape == leftWinding {
		sign = -1
	}
	// out from the threshold, a step's width across
	straight := func(k int, top float32) stepAt {
		from := w.deep + float32(k-1)*w.tread
		return stepAt{
			step:  w.slab(from, from+w.tread, -w.wide/2, w.wide/2, top),
			ahead: w.pt(from+w.tread, 0),
			foot:  w.pt(from, 0),
			way:   w.out,
		}
	}
	// along the wall from a landing its own width deep, its near side out at base
	along := func(base float32, k int, top float32) stepAt {
		from := w.wide/2 + float32(k-1)*w.tread
		c0, c1 := sign*from, sign*(from+w.tread)
		return stepAt{
			step:  w.slab(base, base+w.wide, min(c0, c1), max(c0, c1), top),
			ahead: w.pt(base+w.wide/2, sign*(from+w.tread)),
			foot:  w.pt(base+w.wide/2, sign*from),
			way:   scaled(w.side, sign),
		}
	}
	f := flight{shape: shape, head: w.pt(w.deep, 0)}
	var next func(k int, top float32) stepAt
	least := 0
	switch shape {
	case straightStairs:
		f.steps = []solid{w.slab(0, w.deep, -w.wide/2, w.wide/2, w.floor)}
		next = straight
	case rightStairs, leftStairs:
		f.steps = []solid{w.slab(0, w.wide, -w.wide/2, w.wide/2, w.floor)}
		f.head = w.pt(w.wide/2, sign*w.wide/2)
		next = func(k int, top float32) stepAt { return along(0, k, top) }
		least = 1
	default:
		f.steps = []solid{w.slab(0, w.deep, -w.wide/2, w.wide/2, w.floor)}
		base := w.deep + stairOut*w.tread
		apex := w.pt(base, sign*w.wide/2)
		f.turn = w.pt(base+w.wide/2, 0)
		quarter := float32(math.Pi / 2 / stairWinders)
		next = func(k int, top float32) stepAt {
			switch j := k - stairOut; {
			case j <= 0:
				st := straight(k, top)
				st.turnsStill = true
				return st
			case j <= stairWinders:
				from := w.turning(float32(j-1)*quarter, sign)
				to := w.turning(float32(j)*quarter, sign)
				st := w.wedge(apex, from, to, top)
				return stepAt{step: st, ahead: st.mid.Add(scaled(st.dir, st.half.X)),
					turnsStill: true}
			default:
				return along(base, j-stairWinders, top)
			}
		}
	}
	for k := 1; ; k++ {
		top := w.floor - float32(k)*w.riser
		st := next(k, top)
		if top-w.at(st.ahead) < w.riser/2 {
			if st.turnsStill || k-1 < least {
				return flight{}, false
			}
			f.foot, f.way, f.ground, f.treads = st.foot, st.way, w.at(st.foot), k-1
			return f, true
		}
		if float32(k)*w.riser > most {
			return flight{}, false
		}
		f.steps = append(f.steps, st.step)
	}
}

// taken reports whether a step of f lies over anything standing for good round says, but for
// its edges: asked of the box round them all first, of each step only where that is
func (w *stairway) taken(f flight, round surround) bool {
	in := 0.02 * w.door
	ring := make([]geom.Vec, 0, 4)
	lo := geom.NewVec(f32.Inf(1), f32.Inf(1))
	hi := geom.NewVec(f32.Inf(-1), f32.Inf(-1))
	for _, st := range f.steps {
		for _, c := range st.ring(ring[:0], in) {
			lo = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y))
			hi = geom.NewVec(max(hi.X, c.X), max(hi.Y, c.Y))
		}
	}
	if !round.taken(box(lo.X, lo.Y, hi.X, hi.Y)) {
		return false
	}
	for _, st := range f.steps {
		ring = st.ring(ring[:0], in)
		if round.taken(ring) {
			return true
		}
	}
	return false
}

// box is the ring of the rectangle from x0, y0 to x1, y1
func box(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{
		geom.NewVec(x0, y0),
		geom.NewVec(x1, y0),
		geom.NewVec(x1, y1),
		geom.NewVec(x0, y1),
	}
}

// ring appends the corners of the solid's rectangle, or of its tapered one, in units in of its
// edges
func (s solid) ring(dst []geom.Vec, in float32) []geom.Vec {
	dir := s.dir
	if dir == (geom.Vec{}) {
		dir = geom.NewVec(1, 0)
	}
	side := geom.NewVec(-dir.Y, dir.X)
	hx := max(s.half.X-in, 0)
	near := max(s.half.Y*(1-s.taper)-in, 0)
	far := max(s.half.Y*(1+s.taper)-in, 0)
	return append(dst,
		off(s.mid, dir, side, -hx, -near),
		off(s.mid, dir, side, hx, -far),
		off(s.mid, dir, side, hx, far),
		off(s.mid, dir, side, -hx, near))
}

// a point of a rail: where it runs over the ground, how high its middle, and where a post stands
// under it, how low the post's foot is
type railAt struct {
	at   geom.Vec
	z    float32
	post bool
	base float32
}

// railed are the rails of the flight f, along every side of its landing and its steps no wall
// of the house stands by: a bar from post to post a nosing's height over the nosings
func (w *stairway) railed(f flight) []solid {
	high, th := railHigh*w.door, railThick*w.door
	// the top of the k-th step, the landing's the 0th
	top := func(k int) float32 { return w.floor - float32(k)*w.riser }
	// a post at a nosing stands on the step under it, or on the ground past the last
	nosing := func(at geom.Vec, k int, post bool) railAt {
		return railAt{at: at, z: top(k) + high, post: post, base: min(top(k+1), w.at(at))}
	}
	// a post at the last of a run's steps and at as many between, evenly, as keep them apart
	// no farther than railEvery
	every := func(k, last int) bool {
		parts := (last + railEvery - 1) / railEvery
		for i := 1; i <= parts; i++ {
			if k == (i*last+parts/2)/parts {
				return true
			}
		}
		return false
	}
	edge := w.wide/2 - th/2
	var out []solid
	switch f.shape {
	case straightStairs:
		for _, c := range [2]float32{-edge, edge} {
			run := []railAt{nosing(w.pt(th/2, c), 0, false), nosing(w.pt(w.deep, c), 0, true)}
			for k := 1; k <= f.treads; k++ {
				if every(k, f.treads) {
					run = append(run, nosing(w.pt(w.deep+float32(k)*w.tread, c), k, true))
				}
			}
			out = w.rail(out, run)
		}
	case rightStairs, leftStairs:
		sign := float32(1)
		if f.shape == leftStairs {
			sign = -1
		}
		outer := w.wide - th/2
		run := []railAt{
			nosing(w.pt(th/2, -sign*edge), 0, false),
			nosing(w.pt(outer, -sign*edge), 0, true),
			nosing(w.pt(outer, sign*w.wide/2), 0, true),
		}
		for k := 1; k <= f.treads; k++ {
			if every(k, f.treads) {
				across := sign * (w.wide/2 + float32(k)*w.tread)
				run = append(run, nosing(w.pt(outer, across), k, true))
			}
		}
		out = w.rail(out, run)
	default:
		sign := float32(1)
		if f.shape == leftWinding {
			sign = -1
		}
		base := w.deep + stairOut*w.tread
		apex := w.pt(base, sign*w.wide/2)
		f.turn = w.pt(base+w.wide/2, 0)
		quarter := float32(math.Pi / 2 / stairWinders)
		turned, last := stairOut+stairWinders, f.treads
		// the outer: by the landing, the steps out, round the turn and on along the wall
		outer := []railAt{
			nosing(w.pt(th/2, -sign*edge), 0, false),
			nosing(w.pt(w.deep, -sign*edge), 0, true),
			nosing(w.pt(base, -sign*edge), stairOut, true),
		}
		for j := 1; j <= stairWinders; j++ {
			way := w.turning(float32(j)*quarter, sign)
			outer = append(outer, nosing(apex.Add(scaled(way, w.wide-th/2)), stairOut+j, true))
		}
		// the inner: by the landing and the steps out to the newel at the turn's corner, and
		// from it on along the wall
		inner := []railAt{
			nosing(w.pt(th/2, sign*edge), 0, false),
			nosing(w.pt(w.deep, sign*edge), 0, true),
			nosing(w.pt(base, sign*edge), stairOut, true),
		}
		inner[2].base = top(turned)
		on := []railAt{nosing(w.pt(base+th/2, sign*w.wide/2), turned, false)}
		for m := 1; turned+m <= last; m++ {
			if every(m, last-turned) {
				across := sign * (w.wide/2 + float32(m)*w.tread)
				outer = append(outer, nosing(w.pt(base+w.wide-th/2, across), turned+m, true))
				on = append(on, nosing(w.pt(base+th/2, across), turned+m, true))
			}
		}
		out = w.rail(w.rail(w.rail(out, outer), inner), on)
	}
	return out
}

// rail appends to dst the bars of a rail through the points of run, from a post to the next
// one or to a turn, and its posts
func (w *stairway) rail(dst []solid, run []railAt) []solid {
	th, post := railThick*w.door, railPost*w.door
	for i, p := range run {
		if p.post {
			dst = append(dst, solid{
				mid:    p.at,
				half:   geom.NewVec(post/2, post/2),
				dir:    w.out,
				foot:   p.base,
				eaves:  p.z + th/2,
				ground: p.base,
			})
		}
		if i == 0 {
			continue
		}
		from := run[i-1]
		d := p.at.Sub(from.at)
		l := f32.Hypot(d.X, d.Y)
		if l < th {
			continue
		}
		z := (from.z + p.z) / 2
		dst = append(dst, solid{
			mid:    geom.NewVec((from.at.X+p.at.X)/2, (from.at.Y+p.at.Y)/2),
			half:   geom.NewVec(l/2, th/2),
			dir:    geom.NewVec(d.X/l, d.Y/l),
			lean:   (p.z - from.z) / l,
			foot:   z - th/2,
			eaves:  z + th/2,
			ground: z - th/2,
		})
	}
	return dst
}

// round is what lies round the steps of a building lying in the world by the ring own, as the
// world and the board tell it: what its door is joined to as far as reach, by its socket's kind
type round struct {
	p     *Plugin
	own   []geom.Vec
	reach float32
	kind  outline.SocketKind
}

var _ surround = round{}

// round is what lies round the steps of the building b of spec
func (p *Plugin) round(spec Spec, b standing) round {
	return round{
		p:     p,
		own:   b.outline(p.outlineKind).Ring,
		reach: p.reachOf(spec),
		kind:  p.worldPlugin.Write().Outlines().SocketNamed(Door),
	}
}

// ours reports whether l is the outline of the building the steps are of
func (r round) ours(l outline.Laid) bool {
	return l.Kind == r.p.outlineKind && slices.Equal(l.Ring, r.own)
}

func (r round) taken(ring []geom.Vec) bool {
	met := false
	r.p.worldPlugin.Read(0).Outlines().Meeting(outline.Outline{Ring: ring},
		func(l outline.Laid) bool {
			met = !r.ours(l)
			return !met
		})
	return met
}

func (r round) wet(at geom.Vec) bool {
	brd := r.p.board.Read(0).Board()
	c, ok := brd.CellAt(at)
	if !ok {
		return true
	}
	// the cells' kinds are told from the board's first step
	return wetKind(brd.Bare(c))
}

// wetKind reports whether the kind is water or a hole: one nobody walks on, of no solid ground
func wetKind(k cell.Kind) bool {
	return k.Name != (cell.Name{}) && !k.Admits(cell.Land) && !k.Solid
}

func (r round) joined(s outline.Socket) (float32, bool) {
	s.Kind, s.Reach = r.kind, r.reach
	near, found := f32.Inf(1), false
	r.p.worldPlugin.Read(0).Outlines().Joined(s, func(l outline.Laid) bool {
		near, found = min(near, distanceTo(s.At, l.Outline)), true
		return true
	})
	return near, found
}

// the building's own outline bars the socket of its door's steps too, as the world reads it
func (r round) barred(s outline.Socket) bool {
	s.Kind, s.Reach = r.kind, r.reach
	barred := false
	r.p.worldPlugin.Read(0).Outlines().Barred(s, func(outline.Laid) bool {
		barred = true
		return false
	})
	return barred
}

// distanceTo is how far the place lies from the outline's ring, none within it
func distanceTo(at geom.Vec, o outline.Outline) float32 {
	if o.Holds(at) {
		return 0
	}
	near := f32.Inf(1)
	for i, a := range o.Ring {
		b := o.Ring[(i+1)%len(o.Ring)]
		ab, ap := b.Sub(a), at.Sub(a)
		t := float32(0)
		if l := ab.X*ab.X + ab.Y*ab.Y; l > 0 {
			t = min(max((ap.X*ab.X+ap.Y*ab.Y)/l, 0), 1)
		}
		near = min(near, f32.Hypot(ap.X-ab.X*t, ap.Y-ab.Y*t))
	}
	return near
}
