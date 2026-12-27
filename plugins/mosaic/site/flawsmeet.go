package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

const (
	flawFolded  = "a road's band turns back on itself in a bend tighter than it is wide"
	flawUpon    = "a road's bed lies on itself"
	flawStepped = "two roads' grounds meet at two heights"
)

// How little of the plan a triangle covers to be no ground, how much of a bed lies turned
// over between two sections to count, how much of it in a bend to be folded and how much of
// another's ground a road's covers to lie on it, square metres; how far past a bed's edge
// what it meets is looked for, how far apart two heights a level apart stand at the least,
// the side of the squares the grounds are found by and of those a flaw is told once in,
// metres; and how many sections apart two pieces of one bed lie to be two grounds.
const (
	groundLeast = 1e-4
	foldBack    = 0.02
	foldLeast   = 0.1
	uponLeast   = 0.5
	meetOut     = 0.15
	meetLevels  = 1.5
	meetSide    = 4.0
	meetOnce    = 8.0
	meetApart   = 4
)

// ground is a triangle of a road's ground: whose, its kind and rank, and its corners
type ground struct {
	at      [3]xy
	z       [3]float64
	kind    Kind
	owner   int
	rank    int
	section int
}

// height is the ground's height at a place of its plane
func (g *ground) height(p xy) float64 {
	a, b, c := g.at[0], g.at[1], g.at[2]
	d := b.sub(a).cross(c.sub(a))
	if d == 0 {
		return g.z[0]
	}
	u, v := p.sub(a).cross(c.sub(a))/d, b.sub(a).cross(p.sub(a))/d
	return g.z[0] + u*(g.z[1]-g.z[0]) + v*(g.z[2]-g.z[0])
}

func (g *ground) holds(p xy) bool {
	a, b, c := g.at[0], g.at[1], g.at[2]
	d := b.sub(a).cross(c.sub(a))
	if d == 0 {
		return false
	}
	u, v := p.sub(a).cross(c.sub(a))/d, b.sub(a).cross(p.sub(a))/d
	return u >= 0 && v >= 0 && u+v <= 1
}

// meeting is a place two grounds no rule joins meet at wrongly: the kinds, whose they are,
// how much of the one lies on the other and how far apart their heights stand there
type meeting struct {
	at     xy
	kinds  [2]Kind
	owners [2]int
	upon   float64
	step   float64
	edge   bool
}

// grounds are the roads' grounds as they lie, by square
type grounds struct {
	of  []ground
	by  map[[2]int32][]int32
	kin [][]int64
}

func meetAt(p xy) [2]int32 {
	return [2]int32{int32(math.Floor(p.x / meetSide)), int32(math.Floor(p.y / meetSide))}
}

func (gs *grounds) add(g ground) {
	wound := g.at[1].sub(g.at[0]).cross(g.at[2].sub(g.at[0]))
	if math.Abs(wound) < 2*groundLeast {
		return
	}
	if wound < 0 {
		g.at[1], g.at[2] = g.at[2], g.at[1]
		g.z[1], g.z[2] = g.z[2], g.z[1]
	}
	lo, hi := g.at[0], g.at[0]
	for _, p := range g.at {
		lo = xy{min(lo.x, p.x), min(lo.y, p.y)}
		hi = xy{max(hi.x, p.x), max(hi.y, p.y)}
	}
	a, b := meetAt(lo), meetAt(hi)
	for x := a[0]; x <= b[0]; x++ {
		for y := a[1]; y <= b[1]; y++ {
			gs.by[[2]int32{x, y}] = append(gs.by[[2]int32{x, y}], int32(len(gs.of)))
		}
	}
	gs.of = append(gs.of, g)
}

// The kins two grounds are joined by: a place, a junction, a stretch, a footway, a square and
// a car park of the network.
const (
	kinPlace int64 = iota << 32
	kinJunction
	kinStretch
	kinFootway
	kinSquare
	kinPark
)

// joined reports whether a rule of the network joins two owners: they share a place, a
// junction or a stretch, or the one is a footway ending on the other
func (gs *grounds) joined(a, b int) bool {
	for _, k := range gs.kin[a] {
		for _, q := range gs.kin[b] {
			if k == q {
				return true
			}
		}
	}
	return false
}

// yields reports whether the first ground gives way under the second where the roads are
// drawn, whatever their heights: a verge and a green strip under a ground of a higher rank
func yields(a, b *ground) bool {
	return (a.kind == Verge || a.kind == Green) && b.rank > a.rank
}

// holdOf is how firmly a kind of ground holds its place where another road's lies on it: what
// is driven on over what is walked on, that over a square's ground and that over a verge. It
// is the twin of the table the roads' mesh cuts one ground to another's edge by.
func holdOf(k Kind) int {
	switch k {
	case Lane, Middle, Sector, Crossing, Separator, Islet:
		return 4
	case Pavement, Footway, Steps:
		return 3
	case Square, Pedestrian, CarPark, Track:
		return 2
	case Verge, Island, Green:
		return 1
	}
	return 0
}

// cedes reports whether the first ground is cut to the edge of the second, another road's:
// one of a firmer kind, or of two as firm the one laid first, two verges only where of one
// rank
func cedes(a, b *ground) bool {
	ha, hb := holdOf(a.kind), holdOf(b.kind)
	if a.owner == b.owner || ha == 0 {
		return false
	}
	return hb > ha || hb == ha && b.owner < a.owner && (ha > 1 || a.rank == b.rank)
}

// flush reports whether a ground of a hold cut to the edge of another's meets it at the
// other's height, standing by apart from it there, as the roads' mesh has it: a verge within
// meetLevels, a way walked meeting another within half a metre, a carriageway another within
// a kerb's height, a square's ground never
func flush(hold, over int, by float64) bool {
	switch {
	case hold == 1:
		return by <= meetLevels
	case hold == 2 || hold != over:
		return false
	case hold == 3:
		return by <= 0.5
	}
	return by <= 0.3
}

// groundsOf gathers the grounds of the beds, the junctions, the squares and the car parks
func (o *On) groundsOf(n *roads.Network) *grounds {
	gs := &grounds{by: map[[2]int32][]int32{}}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		var kin []int64
		rank := 0
		switch {
		case b.Footway >= 0:
			rank = 1
			kin = append(kin, kinFootway|int64(b.Footway))
			if b.Footway < len(n.Footways) {
				for _, e := range n.Footways[b.Footway].Ends {
					for _, k := range [...][2]int64{{kinStretch, int64(e.Stretch)},
						{kinJunction, int64(e.Junction)}, {kinFootway, int64(e.Footway)},
						{kinSquare, int64(e.Square)}} {
						if k[1] >= 0 {
							kin = append(kin, k[0]|k[1])
						}
					}
				}
			}
		case b.Stretch >= 0:
			kin = append(kin, kinStretch|int64(b.Stretch))
			for _, p := range n.Stretches[b.Stretch].Places {
				kin = append(kin, kinPlace|int64(p))
				if j := n.Places[p].Junction; j >= 0 {
					kin = append(kin, kinJunction|int64(j))
				}
			}
		default:
			kin = append(kin, kinJunction|int64(b.Junction))
		}
		gs.kin = append(gs.kin, kin)
		last := len(b.Bands)
		for i := 1; i < len(b.Sections); i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			if len(a.At) <= last || len(c.At) <= last {
				continue
			}
			for j, band := range b.Bands {
				la, lc := float64(lifted(b, i-1, j)), float64(lifted(b, i, j))
				p := [4]xy{xyOf(a.At[j]), xyOf(c.At[j]), xyOf(c.At[j+1]), xyOf(a.At[j+1])}
				z := [4]float64{float64(a.Height+a.Tilt(j)) + la, float64(c.Height+c.Tilt(j)) + lc,
					float64(c.Height+c.Tilt(j+1)) + lc, float64(a.Height+a.Tilt(j+1)) + la}
				for _, t := range [2][3]int{{0, 1, 2}, {0, 2, 3}} {
					gs.add(ground{at: [3]xy{p[t[0]], p[t[1]], p[t[2]]},
						z: [3]float64{z[t[0]], z[t[1]], z[t[2]]}, kind: band.Kind, owner: bi,
						rank: rank, section: i})
				}
			}
		}
	}
	for hi := range o.Hubs {
		h := &o.Hubs[hi]
		owner := len(gs.kin)
		gs.kin = append(gs.kin, []int64{kinJunction | int64(h.Junction)})
		if h.Tube {
			continue
		}
		for _, tr := range h.Middle {
			g := ground{kind: Middle, owner: owner}
			for q, v := range tr {
				g.at[q], g.z[q] = xyOf(v), float64(h.Height(v))
			}
			gs.add(g)
		}
	}
	for pi := range o.Plazas {
		p := &o.Plazas[pi]
		owner := len(gs.kin)
		switch {
		case p.Square >= 0:
			gs.kin = append(gs.kin, []int64{kinSquare | int64(p.Square)})
		case p.Park >= 0:
			gs.kin = append(gs.kin, []int64{kinPark | int64(p.Park)})
		default:
			gs.kin = append(gs.kin, nil)
			continue
		}
		for q, tr := range p.Middle {
			g := ground{kind: p.Kind, owner: owner, rank: 1}
			for c, v := range tr {
				g.at[c], g.z[c] = xyOf(v), float64(p.Highs[q][c])
			}
			gs.add(g)
		}
	}
	return gs
}

// folded is how much of the bed between two sections lies turned over, square metres: the
// triangles of its bands wound against the way the bed's middle is
func folded(a, c *Section) float64 {
	last := len(a.At) - 1
	if last < 1 || len(c.At) != len(a.At) {
		return 0
	}
	wound := func(p, q, r xy) float64 { return q.sub(p).cross(r.sub(p)) / 2 }
	whole := wound(xyOf(a.At[0]), xyOf(c.At[0]), xyOf(c.At[last])) +
		wound(xyOf(a.At[0]), xyOf(c.At[last]), xyOf(a.At[last]))
	over := 0.0
	for j := range last {
		p := [4]xy{xyOf(a.At[j]), xyOf(c.At[j]), xyOf(c.At[j+1]), xyOf(a.At[j+1])}
		for _, t := range [2][3]int{{0, 1, 2}, {0, 2, 3}} {
			if w := wound(p[t[0]], p[t[1]], p[t[2]]); w*whole < 0 {
				over += math.Abs(w)
			}
		}
	}
	return over
}

// cut is a convex ring wound to the left cut to the left of a line
func cut(ring []xy, a, b xy) []xy {
	if len(ring) == 0 {
		return nil
	}
	d := b.sub(a)
	side := func(p xy) float64 { return d.cross(p.sub(a)) }
	var out []xy
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		sp, sq := side(p), side(q)
		if sp >= 0 {
			out = append(out, p)
		}
		if sp > 0 && sq < 0 || sp < 0 && sq > 0 {
			out = append(out, p.add(q.sub(p).mul(sp/(sp-sq))))
		}
	}
	return out
}

// shared is what of the plane two grounds both cover: its area and its middle
func shared(a, b *ground) (float64, xy) {
	ring := a.at[:]
	for i := range 3 {
		ring = cut(ring, b.at[i], b.at[(i+1)%3])
	}
	if len(ring) < 3 {
		return 0, xy{}
	}
	var mid xy
	for _, p := range ring {
		mid = mid.add(p)
	}
	return math.Abs(area(ring)), mid.mul(1 / float64(len(ring)))
}

// meetings are the places the roads' grounds meet wrongly where no rule of the network
// joins them: a bed folded in a bend, a bed lying on itself or on another's that is not cut
// to its edge, and two grounds meeting at two heights, each told once a square of meetOnce
func (o *On) meetings(n *roads.Network) (folds []meeting, met []meeting) {
	for bi := range o.Beds {
		b := &o.Beds[bi]
		var worst meeting
		told := xy{math.Inf(1), 0}
		flush := func() {
			if worst.step > foldLeast {
				folds = append(folds, worst)
			}
			worst = meeting{}
		}
		for i := 1; i < len(b.Sections); i++ {
			a, c := &b.Sections[i-1], &b.Sections[i]
			if len(a.At) != len(c.At) || len(a.At) < 2 {
				continue
			}
			back := folded(a, c)
			if back <= foldBack {
				continue
			}
			at := xyOf(c.At[0]).add(xyOf(c.At[len(c.At)-1])).mul(0.5)
			if at.sub(told).len() > meetOnce {
				flush()
				told = at
			}
			worst.owners, worst.step = [2]int{bi, bi}, worst.step+back
			if back > worst.upon {
				worst.at, worst.upon = at, back
			}
		}
		flush()
	}
	gs := o.groundsOf(n)
	type key struct {
		a, b int
		at   [2]int32
		edge bool
	}
	found := map[key]*meeting{}
	var order []key
	note := func(a, b *ground, at xy, upon, step float64, edge bool) {
		k := key{a.owner, b.owner, [2]int32{int32(math.Floor(at.x / meetOnce)),
			int32(math.Floor(at.y / meetOnce))}, edge}
		kinds := [2]Kind{a.kind, b.kind}
		if k.a > k.b {
			k.a, k.b = k.b, k.a
			kinds = [2]Kind{b.kind, a.kind}
		}
		m, ok := found[k]
		if !ok {
			m = &meeting{at: at, kinds: kinds, owners: [2]int{k.a, k.b}, edge: edge}
			found[k] = m
			order = append(order, k)
		}
		m.upon += upon
		if step > m.step {
			m.step, m.at, m.kinds = step, at, kinds
		}
	}
	apart := func(a, b *ground) bool {
		if a.owner != b.owner {
			return !gs.joined(a.owner, b.owner)
		}
		return a.section > 0 && b.section > 0 && absInt(a.section-b.section) >= meetApart
	}
	var seen []int32
	for ai := range gs.of {
		a := &gs.of[ai]
		lo, hi := a.at[0], a.at[0]
		for _, p := range a.at {
			lo = xy{min(lo.x, p.x), min(lo.y, p.y)}
			hi = xy{max(hi.x, p.x), max(hi.y, p.y)}
		}
		seen = seen[:0]
		from, to := meetAt(lo), meetAt(hi)
		for x := from[0]; x <= to[0]; x++ {
			for y := from[1]; y <= to[1]; y++ {
				for _, bi := range gs.by[[2]int32{x, y}] {
					if int(bi) > ai && !containsInt32(seen, bi) {
						seen = append(seen, bi)
					}
				}
			}
		}
		for _, bi := range seen {
			b := &gs.of[bi]
			if !apart(a, b) || yields(a, b) || yields(b, a) {
				continue
			}
			size, at := shared(a, b)
			if size < 1e-4 {
				continue
			}
			step := math.Abs(a.height(at) - b.height(at))
			if step > meetLevels {
				continue
			}
			// what is cut to the other's edge lies on it no more, and meets it as high as it
			// stood there
			switch {
			case cedes(a, b):
				size = 0
				if flush(holdOf(a.kind), holdOf(b.kind), step) {
					step = 0
				}
			case cedes(b, a):
				size = 0
				if flush(holdOf(b.kind), holdOf(a.kind), step) {
					step = 0
				}
			}
			if size == 0 && step == 0 {
				continue
			}
			note(a, b, at, size, step, false)
		}
	}
	// what lies just past a bed's edge at another height
	for bi := range o.Beds {
		b := &o.Beds[bi]
		for i := range b.Sections {
			s := &b.Sections[i]
			for e := range 2 {
				band, j, ok := b.outer(i, e)
				if !ok {
					continue
				}
				p := xyOf(s.At[j]).add(xyOf(s.Out[e]).mul(meetOut))
				z := float64(s.Height+s.Tilt(j)) + float64(lifted(b, i, band))
				own := ground{kind: b.Bands[band].Kind, owner: bi, section: i}
				if b.Footway >= 0 {
					own.rank = 1
				}
				for _, gi := range gs.by[meetAt(p)] {
					g := &gs.of[gi]
					if g.owner == bi || gs.joined(bi, g.owner) || !g.holds(p) {
						continue
					}
					step := math.Abs(g.height(p) - z)
					// of two grounds one is cut to the other's edge, and meets it at its
					// height where it may
					if cedes(g, &own) && flush(holdOf(g.kind), holdOf(own.kind), step) ||
						cedes(&own, g) && flush(holdOf(own.kind), holdOf(g.kind), step) {
						continue
					}
					if step <= meetLevels {
						note(&own, g, p, 0, step, true)
					}
				}
			}
		}
	}
	for _, k := range order {
		m := found[k]
		if m.upon >= uponLeast || m.step > flawStep {
			met = append(met, *m)
		}
	}
	return folds, met
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func containsInt32(s []int32, v int32) bool {
	for _, q := range s {
		if q == v {
			return true
		}
	}
	return false
}

// unmet are the flaws of the roads' grounds meeting wrongly: a band folded in a bend by how
// much of it lies turned over, a bed on itself by how much of it, and two grounds at two
// heights by how far apart
func (o *On) unmet(n *roads.Network) []roads.Flaw {
	folds, met := o.meetings(n)
	var out []roads.Flaw
	for _, m := range folds {
		out = append(out, roads.Flaw{What: flawFolded, At: m.at.vec(), By: float32(m.step),
			Open: true})
	}
	for _, m := range met {
		at := geom.NewVec(float32(m.at.x), float32(m.at.y))
		if m.upon >= uponLeast {
			out = append(out, roads.Flaw{What: flawUpon, At: at, By: float32(m.upon), Open: true})
		}
		if m.step > flawStep {
			out = append(out, roads.Flaw{What: flawStepped, At: at, By: float32(m.step),
				Open: true})
		}
	}
	return out
}
