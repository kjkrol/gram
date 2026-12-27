package buildings

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// a roof's triangle as the shader takes it: its three corners with its colour, the ground its
// building's storeys are counted from, whether it slopes, its building's seed and a storey
const (
	roofFloats   = 16
	roofVertices = 3
)

// which of a kit's bays a model's stock is of, after its kind's name
const (
	kitWall   = "\x00wall"
	kitGround = "\x00ground"
	kitDoor   = "\x00door"
)

// the shortest wall a bay of a model fills, a share of the kit's bay, and how near a wall a door
// lies to stand in it, world units
const (
	bayLeast = 0.6
	doorNear = 1.5
)

// how far a hip's eaves hang out past the walls, a share of a storey, how many times a hip's
// reach in is halved to find the furthest the outline lets it, and how far past a corner a
// mitre may reach, in the distances its walls are moved by
const (
	hipEaves   = 0.14
	hipHalves  = 10
	mitreLimit = 4
)

// a wall of a building assembled: its ends, the way it runs and the way out of it, its length,
// the lowest ground at its ends, and whether another building stands against it
type wall struct {
	a, b     geom.Vec
	dir, out geom.Vec
	long     float32
	low      float32
	party    bool
}

// assembled is a building of a kit as it stands: its outline, its walls, the level its storeys
// are counted from, its eaves, and which bay of which wall a door stands in
type assembled struct {
	ring          []geom.Vec
	walls         []wall
	ground, eaves float32
	doors         map[[2]int]bool
}

// assemble is the building b of spec as it stands on the ground at, a wall another building's
// outline lies before taking no bay
func (p *Plugin) assemble(spec Spec, b standing, at func(geom.Vec) float32) assembled {
	read := p.worldPlugin.Read(0).Outlines()
	return assembleOn(spec, b, at, func(before, behind geom.Vec) bool {
		party := false
		read.At(before, 0, func(l outline.Laid) bool {
			// its own outline too lies there where the wall is in a nook narrower than the gap
			party = party || l.Kind == p.outlineKind && !ringHolds(l.Ring, behind)
			return !party
		})
		return party
	})
}

// inside is a place within the building's outline, its middle where that lies in it
func (b standing) inside() geom.Vec {
	if len(b.foot) < 3 {
		return b.mid
	}
	ring := cleaned(b.ring())
	if ringHolds(ring, b.mid) {
		return b.mid
	}
	t := triangles(ring)
	if len(t) == 0 {
		return b.mid
	}
	p, q, r := ring[t[0][0]], ring[t[0][1]], ring[t[0][2]]
	return geom.NewVec((p.X+q.X+r.X)/3, (p.Y+q.Y+r.Y)/3)
}

// assembleOn is the building b of spec as it stands on the ground at: party tells whether
// another building stands at the place before a wall, behind the place as far behind it
func assembleOn(spec Spec, b standing, at func(geom.Vec) float32,
	party func(before, behind geom.Vec) bool) assembled {
	a := assembled{ring: cleaned(b.ring()), ground: at(b.mid), doors: map[[2]int]bool{}}
	for _, c := range a.ring {
		a.ground = max(a.ground, at(c))
	}
	if b.based {
		a.ground = b.base
	}
	a.eaves = a.ground + b.walls
	for i, c := range a.ring {
		d := a.ring[(i+1)%len(a.ring)]
		w := wall{a: c, b: d, long: f32.Hypot(d.X-c.X, d.Y-c.Y)}
		w.dir = geom.NewVec((d.X-c.X)/w.long, (d.Y-c.Y)/w.long)
		w.out = geom.NewVec(w.dir.Y, -w.dir.X)
		w.low = min(at(c), at(d), a.ground)
		mid := geom.NewVec((c.X+d.X)/2, (c.Y+d.Y)/2)
		gap := scaled(w.out, partyGap)
		w.party = party != nil && party(mid.Add(gap), mid.Sub(gap))
		a.walls = append(a.walls, w)
	}
	for _, d := range b.doors {
		best, near := [2]int{-1, 0}, float32(doorNear)
		for i, w := range a.walls {
			along := (d.X-w.a.X)*w.dir.X + (d.Y-w.a.Y)*w.dir.Y
			off := f32.Abs((d.X-w.a.X)*w.out.X + (d.Y-w.a.Y)*w.out.Y)
			if n := w.bays(spec.Kit); along >= 0 && along <= w.long && off < near && n > 0 {
				best, near = [2]int{i, min(int(along/w.long*float32(n)), n-1)}, off
			}
		}
		if best[0] >= 0 {
			a.doors[best] = true
		}
	}
	return a
}

// cleaned is ring without the corners lying on the one before
func cleaned(ring []geom.Vec) []geom.Vec {
	out := make([]geom.Vec, 0, len(ring))
	for i, c := range ring {
		if d := ring[(i+1)%len(ring)]; f32.Hypot(d.X-c.X, d.Y-c.Y) > 0.05 {
			out = append(out, c)
		}
	}
	return out
}

// ringHolds reports whether p lies in ring
func ringHolds(ring []geom.Vec, p geom.Vec) bool {
	in := false
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y) {
			in = !in
		}
	}
	return in
}

// bays is how many bays of the kit's models the wall takes: none against another building or
// too short for one, where its wall is painted
func (w wall) bays(k Kit) int {
	if w.party || k.Wall.Triangles() == 0 || w.long < bayLeast*k.Bay {
		return 0
	}
	return max(int(w.long/k.Bay+0.5), 1)
}

// slabs appends to dst the walls of a as the solids' shader takes them, each a slab as thick as
// the kind's walls under no roof: painted, every wall with its windows, or bayed those alone
// the bays of a model stand in; else those none stands in, and under the others the footing
// down to the ground
func (a assembled) slabs(dst []float32, spec Spec, b standing, seed float32,
	painted, bayed bool) []float32 {
	thick := spec.Wall
	if thick <= 0 {
		thick = spec.Storey / 12
	}
	bay := spec.Bay
	if bay <= 0 {
		bay = spec.Kit.Bay
	}
	top := a.eaves
	if spec.Kit.Roof == Flat {
		top += spec.Kit.Parapet
	}
	wr, wg, wb := straight(spec.washOf(b), spec.Walls)
	sr, sg, sb := straight(spec.Stone, spec.Stone)
	var dressed float32
	if spec.Stone != (color.RGBA{}) {
		dressed = 1
	}
	for _, w := range a.walls {
		if bayed && (w.party || w.bays(spec.Kit) == 0) {
			continue
		}
		foot, eaves := w.low, top
		// every face blind but the one out of the wall, that too against another building
		given := bayOf(bay, 0b1101)
		switch {
		case w.party:
			given = 0
		case painted || w.bays(spec.Kit) == 0:
		case a.ground-w.low < footingLeast*spec.Storey:
			continue
		default:
			eaves, given = a.ground, 0
		}
		mid := geom.NewVec((w.a.X+w.b.X)/2, (w.a.Y+w.b.Y)/2).Sub(scaled(w.out, thick/2))
		dst = append(dst,
			mid.X, mid.Y, foot, eaves,
			w.long/2, thick/2, w.dir.X, w.dir.Y,
			0, 0, spec.Storey, given,
			wr, wg, wb, seed,
			wr, wg, wb, a.ground,
			0, 0, 0, 0,
			sr, sg, sb, dressed,
			0, 0, 0, 0)
	}
	return dst
}

// bays tells each bay of a model the walls of a take: the kit's bay it is of (kitWall,
// kitGround, kitDoor) and its instance as the models' shader takes one, stretched along its
// wall to fill it
func (a assembled) bays(spec Spec, b standing, seed float32, each func(which string,
	floats [modelFloats]float32)) {
	wr, wg, wb := straight(spec.washOf(b), spec.Walls)
	floors := int(b.walls/spec.Storey + 0.5)
	for i, w := range a.walls {
		n := w.bays(spec.Kit)
		wide := w.long / float32(max(n, 1))
		for j := range n {
			at := w.a.Add(scaled(w.dir, (float32(j)+0.5)*wide))
			for f := range floors {
				which := kitWall
				switch {
				case f > 0:
				case a.doors[[2]int{i, j}] && spec.Kit.Door.Triangles() > 0:
					which = kitDoor
				case spec.Kit.Ground.Triangles() > 0:
					which = kitGround
				}
				var burns float32
				if chance(geom.NewVec(at.X+float32(f)*7.3, at.Y+seed)) < litShare {
					burns = 1
				}
				lamps := lampsOf([]float32{burns})
				floats := [modelFloats]float32{
					at.X, at.Y, a.ground + float32(f)*spec.Storey, b.walls,
					w.dir.X, w.dir.Y, 0, wide / spec.Kit.Bay,
					wr, wg, wb, 0}
				copy(floats[modelLamps:], lamps[:])
				each(which, floats)
			}
		}
	}
}

// roof appends to dst the roof over a as the roofs' shader takes it, a triangle an instance:
// level at the eaves, or a hip's slopes as far in as the outline lets them and level over the
// rest
func (a assembled) roof(dst []float32, spec Spec, seed float32) []float32 {
	if len(a.ring) < 3 {
		return dst
	}
	tr, tg, tb := straight(spec.Tiles, spec.Tiles)
	add := func(p, q, r geom.Vec, zp, zq, zr, slope float32) {
		dst = append(dst,
			p.X, p.Y, zp, tr,
			q.X, q.Y, zq, tg,
			r.X, r.Y, zr, tb,
			a.ground, slope, seed, spec.Storey)
	}
	level := func(ring []geom.Vec, z float32) {
		for _, t := range triangles(ring) {
			add(ring[t[0]], ring[t[1]], ring[t[2]], z, z, z, 0)
		}
	}
	if spec.Kit.Roof == Flat || spec.Kit.Pitch <= 0 {
		level(a.ring, a.eaves)
		return dst
	}
	n := len(a.ring)
	out, in := make([]float32, n), make([]float32, n)
	for i, w := range a.walls {
		if !w.party {
			out[i] = -hipEaves * spec.Storey
		}
	}
	eaves, ok := moved(a.ring, out)
	if !ok {
		// an outline its eaves would cross keeps them on its walls
		eaves = a.ring
		clear(out)
	}
	// as far in as the outline lets every wall's slope run
	lo, hi := geom.NewVec(f32.Inf(1), f32.Inf(1)), geom.NewVec(f32.Inf(-1), f32.Inf(-1))
	for _, c := range a.ring {
		lo, hi = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y)), geom.NewVec(max(hi.X, c.X),
			max(hi.Y, c.Y))
	}
	reach, step := float32(0), min(hi.X-lo.X, hi.Y-lo.Y)/2
	var top []geom.Vec
	for range hipHalves {
		for i := range in {
			in[i] = reach + step
		}
		if ring, ok := moved(a.ring, in); ok {
			reach, top = reach+step, ring
		}
		step /= 2
	}
	if top == nil {
		level(a.ring, a.eaves)
		return dst
	}
	rise := reach * spec.Kit.Pitch
	for i := range n {
		j := (i + 1) % n
		low := a.eaves + out[i]*spec.Kit.Pitch
		add(eaves[i], eaves[j], top[j], low, low, a.eaves+rise, 1)
		add(eaves[i], top[j], top[i], low, a.eaves+rise, a.eaves+rise, 1)
	}
	level(top, a.eaves+rise)
	return dst
}

// moved is ring with each wall moved in by its distance of by, out where that is under zero,
// its corners where the walls moved meet; false where a wall is turned round by it or two
// cross
func moved(ring []geom.Vec, by []float32) ([]geom.Vec, bool) {
	n := len(ring)
	type line struct{ p, d geom.Vec }
	lines := make([]line, n)
	for i, a := range ring {
		b := ring[(i+1)%n]
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		d := geom.NewVec((b.X-a.X)/l, (b.Y-a.Y)/l)
		in := geom.NewVec(-d.Y, d.X)
		lines[i] = line{a.Add(scaled(in, by[i])), d}
	}
	out := make([]geom.Vec, n)
	for i := range n {
		prev, next := lines[(i+n-1)%n], lines[i]
		cross := prev.d.X*next.d.Y - prev.d.Y*next.d.X
		most := mitreLimit * max(f32.Abs(by[i]), f32.Abs(by[(i+n-1)%n]))
		q := next.p.Sub(prev.p)
		t := float32(0)
		if f32.Abs(cross) > 1e-3 {
			t = (q.X*next.d.Y - q.Y*next.d.X) / cross
		}
		at := prev.p.Add(scaled(prev.d, t))
		// walls running on, or meeting too sharply: the corner moved as its walls are
		if f32.Abs(cross) <= 1e-3 || f32.Hypot(at.X-ring[i].X, at.Y-ring[i].Y) > most {
			in := geom.NewVec(-(prev.d.Y+next.d.Y)/2, (prev.d.X+next.d.X)/2)
			at = ring[i].Add(scaled(in, (by[i]+by[(i+n-1)%n])/2))
		}
		out[i] = at
	}
	for i := range n {
		a, b := out[i], out[(i+1)%n]
		if d := lines[i].d; (b.X-a.X)*d.X+(b.Y-a.Y)*d.Y <= 1e-3 {
			return nil, false
		}
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if crosses(a, b, out[j], out[(j+1)%n]) {
				return nil, false
			}
		}
	}
	return out, true
}

// crosses reports whether the stretches ab and cd cross
func crosses(a, b, c, d geom.Vec) bool {
	side := func(p, q, r geom.Vec) float32 { return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X) }
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}

// triangles are the triangles ring is cut into, ears clipped one after another, each the places
// of its corners in ring
func triangles(ring []geom.Vec) [][3]int {
	left := make([]int, len(ring))
	for i := range left {
		left[i] = i
	}
	side := func(p, q, r geom.Vec) float32 { return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X) }
	var out [][3]int
	for len(left) > 3 {
		clipped := false
		for i := range left {
			n := len(left)
			ia, ib, ic := left[(i+n-1)%n], left[i], left[(i+1)%n]
			a, b, c := ring[ia], ring[ib], ring[ic]
			if side(a, b, c) <= 0 {
				continue
			}
			ear := true
			for _, k := range left {
				if k == ia || k == ib || k == ic {
					continue
				}
				if p := ring[k]; side(a, b, p) >= 0 && side(b, c, p) >= 0 && side(c, a, p) >= 0 {
					ear = false
					break
				}
			}
			if !ear {
				continue
			}
			out = append(out, [3]int{ia, ib, ic})
			left = append(left[:i], left[i+1:]...)
			clipped = true
			break
		}
		if !clipped {
			// an outline crossing itself: what is left as a fan
			for i := 1; i+1 < len(left); i++ {
				out = append(out, [3]int{left[0], left[i], left[i+1]})
			}
			return out
		}
	}
	return append(out, [3]int{left[0], left[1], left[2]})
}

// kitMeshes are the models a kit's bays are of, by which they are
func kitMeshes(k Kit) map[string]model.Mesh {
	out := map[string]model.Mesh{}
	for which, m := range map[string]model.Mesh{kitWall: k.Wall, kitGround: k.Ground,
		kitDoor: k.Door} {
		if m.Triangles() > 0 {
			out[which] = m
		}
	}
	return out
}
