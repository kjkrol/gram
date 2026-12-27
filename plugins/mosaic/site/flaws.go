package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

const (
	flawDeck     = "a bridge or a tunnel leaves the ground at another height than the ground's"
	flawJoint    = "two roads end to end stand at two heights"
	flawGap      = "two roads end to end do not meet edge to edge"
	flawArm      = "a road enters a junction at another height than the junction's"
	flawBuilding = "a building stands on a carriageway or a bridge"
	flawDoor     = "a door fronts nothing walked"
	flawSill     = "a door's sill stands off the end of the footway leading to it"
	flawEdge     = "a road by a square stands off the square's ground"
	flawUnder    = "a building by a square stands under the square's ground"
	flawPlinth   = "a building by a square stands over the square's ground"
	flawClimb    = "a road comes to a square steeper than a road climbs"
	flawUneven   = "a road or a footway by a square stands off the square's plane"
)

// How far two heights that should be one differ to be a flaw, how far two edges that should
// meet stand apart, metres, how much of a carriageway a building covers, square metres, and
// how far apart along a bridge's deck it is told in pieces.
const (
	flawStep     = 0.05
	flawApart    = 0.1
	flawOver     = 0.25
	flawDeckStep = 4
	// how far apart before a door what is walked is looked for, and how far off the nearest of
	// it is told of a door fronting none
	flawDoorStep = 0.25
	flawDoorFar  = 48.0
	// how far under a square's ground and over it a building's floor by the square stands to
	// be a flaw, how far along a road from a square its climb is the square's matter, and
	// how much steeper than a bed's own that climb is to be one
	flawFloorUnder = 0.6
	flawFloorOver  = 1.0
	flawClimbFar   = 40.0
	flawClimbOver  = 0.03
)

// Flaws are the places where the roads as they lie on the ground break their rules: a bridge
// or a tunnel leaving the ground at another height, two roads end to end at two heights or
// not edge to edge, a road entering a junction at another height, a building on a
// carriageway or on a bridge's deck, a door with nothing walked before it or a riser off the
// end of the footway leading to it, a road or a building by a square off the square's ground,
// a band folded in a bend, a bed lying on itself and two roads' grounds meeting at two
// heights where no junction joins them. None where they hold them all; off is what of the
// network lies off the ground.
func (o *On) Flaws(n *roads.Network, off *Off) []roads.Flaw {
	var out []roads.Flaw
	beds := map[int][]int{}
	hubs := map[int]int{}
	for bi := range o.Beds {
		if b := &o.Beds[bi]; b.Stretch >= 0 && b.Footway < 0 && len(b.Sections) > 1 {
			beds[b.Stretch] = append(beds[b.Stretch], bi)
		}
	}
	for hi := range o.Hubs {
		hubs[o.Hubs[hi].Junction] = hi
	}
	// the section a stretch's bed ends on at a place
	ended := func(e roads.End, at geom.Vec) (*Section, bool) {
		var best *Section
		near := math.Inf(1)
		for _, bi := range beds[e.Stretch] {
			b := &o.Beds[bi]
			for _, s := range [2]*Section{&b.Sections[0], &b.Sections[len(b.Sections)-1]} {
				mid := s.At[len(s.At)/2]
				if d := xyOf(mid).sub(xyOf(at)).len(); d < near {
					near, best = d, s
				}
			}
		}
		return best, best != nil
	}
	if off != nil {
		for di := range off.Decks {
			out = append(out, o.deckFlaws(n, &off.Decks[di], hubs, ended)...)
		}
	}
	for pi := range n.Places {
		p := &n.Places[pi]
		if p.Level != 0 || p.Junction >= 0 || len(p.Ends) != 2 {
			continue
		}
		a, okA := ended(p.Ends[0], p.At)
		b, okB := ended(p.Ends[1], p.At)
		if !okA || !okB {
			continue
		}
		if d := math.Abs(float64(a.Height - b.Height)); d > flawStep {
			out = append(out, roads.Flaw{What: flawJoint, At: p.At, By: float32(d)})
		}
		if d := apart(a, b); d > flawApart {
			out = append(out, roads.Flaw{What: flawGap, At: p.At, By: float32(d)})
		}
	}
	for ji := range n.Junctions {
		hi, ok := hubs[ji]
		if !ok {
			continue
		}
		h := &o.Hubs[hi]
		for _, a := range n.Junctions[ji].Arms {
			mid := geom.NewVec((a.Line[0].X+a.Line[1].X)/2, (a.Line[0].Y+a.Line[1].Y)/2)
			s, ok := ended(a.End, mid)
			if !ok {
				continue
			}
			if d := math.Abs(float64(s.Height - h.Height(mid))); d > flawStep {
				out = append(out, roads.Flaw{What: flawArm, At: mid, By: float32(d)})
			}
		}
	}
	out = append(out, o.builtOn(off)...)
	out = append(out, o.unsilled()...)
	out = append(out, o.unfronted()...)
	out = append(out, o.unlevel()...)
	return append(out, o.unmet(n)...)
}

// unlevel are the places a square and what stands by it are not one ground: a road's
// carriageway on a square off its plane, a building by one whose floor stands under its
// ground or high over it, and a road climbing to one steeper than a road does, each once a
// road and a building, by the most
func (o *On) unlevel() []roads.Flaw {
	var out []roads.Flaw
	for bi := range o.Beds {
		b := &o.Beds[bi]
		n, last := len(b.Sections), len(b.Bands)
		if n < 2 || last == 0 {
			continue
		}
		var edge, climb, uneven roads.Flaw
		seats := make([]bool, n)
		for i := range b.Sections {
			s := &b.Sections[i]
			seats[i] = b.Footway < 0 && b.Junction < 0 && o.seat(b, i) != nil
			for j := range b.Bands {
				if b.Flight() || len(s.At) <= last {
					break
				}
				for _, k := range [2]int{j, j + 1} {
					at := xyOf(s.At[k])
					p, _ := o.by(at, plazaFlat)
					if p == nil {
						continue
					}
					z := float64(s.Height + s.Tilt(k) + lifted(b, i, j))
					if d := math.Abs(z - p.plane.at(at)); d > float64(uneven.By) {
						uneven = roads.Flaw{What: flawUneven, At: s.At[k], By: float32(d),
							Open: true}
					}
				}
			}
			for j, band := range b.Bands {
				if !within(band.Kind) || b.Footway >= 0 {
					continue
				}
				for _, k := range [2]int{j, j + 1} {
					p, _ := o.by(xyOf(s.At[k]), plazaNear)
					if p == nil {
						continue
					}
					z := float64(s.Height + s.Tilt(k) + lifted(b, i, j))
					if d := math.Abs(z - p.plane.at(xyOf(s.At[k]))); d > float64(edge.By) {
						edge = roads.Flaw{What: flawEdge, At: s.At[k], By: float32(d)}
					}
				}
			}
		}
		if edge.By > flawStep {
			out = append(out, edge)
		}
		if uneven.By > flawStep {
			out = append(out, uneven)
		}
		mid := func(i int) xy {
			s := &b.Sections[i]
			return xyOf(s.At[0]).add(xyOf(s.At[last])).mul(0.5)
		}
		// how far along the bed each section stands from the nearest on a square
		far := make([]float64, n)
		for i := range far {
			far[i] = math.Inf(1)
			if seats[i] {
				far[i] = 0
			}
		}
		for i := 1; i < n; i++ {
			far[i] = math.Min(far[i], far[i-1]+mid(i).sub(mid(i-1)).len())
		}
		for i := n - 2; i >= 0; i-- {
			far[i] = math.Min(far[i], far[i+1]+mid(i).sub(mid(i+1)).len())
		}
		for i := 1; i < n; i++ {
			run := mid(i).sub(mid(i - 1)).len()
			if seats[i] && seats[i-1] || math.Min(far[i], far[i-1]) > flawClimbFar ||
				run < bedLeast {
				continue
			}
			rise := math.Abs(float64(b.Sections[i].Height - b.Sections[i-1].Height))
			if g := rise / run; g > float64(climb.By) {
				climb = roads.Flaw{What: flawClimb, At: mid(i).placed(), By: float32(g),
					Open: true}
			}
		}
		if climb.By > bedGrade+flawClimbOver {
			out = append(out, climb)
		}
	}
	for pi := range o.Plazas {
		p := &o.Plazas[pi]
		if p.Kind != Building || len(p.Heights) == 0 {
			continue
		}
		floor := float64(p.Heights[0] + mapfile.FloorOver)
		var under, over roads.Flaw
		ring := xys(p.Outline)
		for i, a := range ring {
			d := ring[(i+1)%len(ring)].sub(a)
			parts := max(int(math.Ceil(d.len()/plazaApart)), 1)
			for k := range parts {
				at := a.add(d.mul(float64(k) / float64(parts)))
				q, _ := o.by(at, frontMost)
				if q == nil {
					continue
				}
				_, to := q.nearest(at)
				off := q.plane.at(to) - floor
				if off > float64(under.By) {
					under = roads.Flaw{What: flawUnder, At: at.placed(), By: float32(off)}
				}
				if -off > float64(over.By) {
					over = roads.Flaw{What: flawPlinth, At: at.placed(), By: float32(-off)}
				}
			}
		}
		if under.By > flawFloorUnder {
			out = append(out, under)
		}
		if over.By > flawFloorOver {
			out = append(out, over)
		}
	}
	return out
}

// unsilled are the doors whose floor stands more than a riser off the end of the footway
// leading to them, each by how far
func (o *On) unsilled() []roads.Flaw {
	floors := map[int]float32{}
	for pi := range o.Plazas {
		if p := &o.Plazas[pi]; p.Kind == Building && len(p.Heights) > 0 {
			floors[p.Building] = p.Heights[0] + mapfile.FloorOver
		}
	}
	doors := doorsOf(o.Buildings)
	var out []roads.Flaw
	for bi := range o.Beds {
		b := &o.Beds[bi]
		w := walkOf(b.Bands)
		if b.Footway < 0 || w < 0 || len(b.Sections) < 2 {
			continue
		}
		for _, i := range [2]int{0, len(b.Sections) - 1} {
			s := &b.Sections[i]
			end := xyOf(s.At[w]).add(xyOf(s.At[w+1])).mul(0.5).vec()
			for _, fi := range doors.near(end) {
				floor, laid := floors[fi]
				if d := math.Abs(float64(floor) - top(b, i)); laid && d > riserHigh {
					out = append(out, roads.Flaw{What: flawSill, At: o.Buildings[fi].Door,
						By: float32(d)})
				}
			}
		}
	}
	return out
}

// apart is how far the outer edges of two sections that end two beds at one place stand from
// each other, whichever way either bed runs
func apart(a, b *Section) float64 {
	a0, a1 := xyOf(a.At[0]), xyOf(a.At[len(a.At)-1])
	b0, b1 := xyOf(b.At[0]), xyOf(b.At[len(b.At)-1])
	same := math.Max(a0.sub(b0).len(), a1.sub(b1).len())
	turned := math.Max(a0.sub(b1).len(), a1.sub(b0).len())
	return math.Min(same, turned)
}

// deckFlaws are a deck's ends that stand at another height than the junction or the road of
// the ground they go on to
func (o *On) deckFlaws(n *roads.Network, d *Deck, hubs map[int]int,
	ended func(roads.End, geom.Vec) (*Section, bool)) []roads.Flaw {
	var out []roads.Flaw
	st := &n.Stretches[d.Stretch]
	for _, s := range [2]float32{0, d.Length()} {
		at, left := d.Along(s)
		place := st.Places[0]
		if xyOf(n.Places[st.Places[1]].At).sub(xyOf(at)).len() <
			xyOf(n.Places[place].At).sub(xyOf(at)).len() {
			place = st.Places[1]
		}
		step := 0.0
		for _, q := range n.Places[place].Onward {
			p := &n.Places[q]
			if p.Level != 0 {
				continue
			}
			if hi, ok := hubs[p.Junction]; ok && p.Junction >= 0 {
				for _, across := range [3]float32{-d.Half, 0, d.Half} {
					on := geom.NewVec(at.X+left.X*across, at.Y+left.Y*across)
					step = math.Max(step,
						math.Abs(float64(o.Hubs[hi].Height(on)-d.Height(s, across))))
				}
				continue
			}
			for _, e := range p.Ends {
				if sec, ok := ended(e, at); ok {
					step = math.Max(step, math.Abs(float64(sec.Height-d.Height(s, 0))))
				}
			}
		}
		if step > flawStep {
			out = append(out, roads.Flaw{What: flawDeck, At: at, By: float32(step), Open: true})
		}
	}
	return out
}

// builtOn are the buildings standing on a carriageway, a junction or a bridge's deck, each by
// how much of it they cover
func (o *On) builtOn(off *Off) []roads.Flaw {
	const cell = 16.0
	type quad [4]xy
	var quads []quad
	grid := map[[2]int][]int{}
	add := func(q quad) {
		lo, hi := q[0], q[0]
		for _, v := range q {
			lo = xy{math.Min(lo.x, v.x), math.Min(lo.y, v.y)}
			hi = xy{math.Max(hi.x, v.x), math.Max(hi.y, v.y)}
		}
		for x := int(lo.x / cell); x <= int(hi.x/cell); x++ {
			for y := int(lo.y / cell); y <= int(hi.y/cell); y++ {
				grid[[2]int{x, y}] = append(grid[[2]int{x, y}], len(quads))
			}
		}
		quads = append(quads, q)
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Footway >= 0 {
			continue
		}
		for i := 1; i < len(b.Sections); i++ {
			p, q := b.Sections[i-1].At, b.Sections[i].At
			for j, band := range b.Bands {
				if within(band.Kind) && j+1 < len(p) && j+1 < len(q) {
					add(quad{xyOf(p[j]), xyOf(p[j+1]), xyOf(q[j+1]), xyOf(q[j])})
				}
			}
		}
	}
	for hi := range o.Hubs {
		for _, t := range o.Hubs[hi].Middle {
			add(quad{xyOf(t[0]), xyOf(t[1]), xyOf(t[2]), xyOf(t[2])})
		}
	}
	// a bridge's deck whole: its kerbs and its railings stand on it too
	for di := 0; off != nil && di < len(off.Decks); di++ {
		d := &off.Decks[di]
		if d.Tube || len(d.Bands) == 0 {
			continue
		}
		edges := func(s float32) (xy, xy) {
			at, left := d.Along(s)
			from, to := d.Bands[0].From, d.Bands[len(d.Bands)-1].To
			return xyOf(at.Add(geom.NewVec(left.X*from, left.Y*from))),
				xyOf(at.Add(geom.NewVec(left.X*to, left.Y*to)))
		}
		long := d.Length()
		steps := max(1, int(long/flawDeckStep))
		a0, a1 := edges(0)
		for i := 1; i <= steps; i++ {
			b0, b1 := edges(long * float32(i) / float32(steps))
			add(quad{a0, a1, b1, b0})
			a0, a1 = b0, b1
		}
	}
	var out []roads.Flaw
	for _, f := range o.Buildings {
		// its box sampled, of an outline of its own what lies in it
		box := f
		box.Ring = nil
		c := box.Outline()
		var ring []xy
		if f.Ring != nil {
			ring = xys(f.Ring)
		}
		ux, uy := xyOf(c[1]).sub(xyOf(c[0])), xyOf(c[3]).sub(xyOf(c[0]))
		nx, ny := max(int(ux.len()/0.5), 1), max(int(uy.len()/0.5), 1)
		each := ux.len() / float64(nx) * uy.len() / float64(ny)
		over := 0.0
		for i := range nx {
			for j := range ny {
				at := xyOf(c[0]).add(ux.mul((float64(i) + 0.5) / float64(nx))).
					add(uy.mul((float64(j) + 0.5) / float64(ny)))
				if ring != nil && !inside(ring, at) {
					continue
				}
				for _, qi := range grid[[2]int{int(at.x / cell), int(at.y / cell)}] {
					if inside(quads[qi][:], at) {
						over += each
						break
					}
				}
			}
		}
		if over > flawOver {
			out = append(out, roads.Flaw{What: flawBuilding, At: f.Mid, By: float32(over)})
		}
	}
	return out
}

// walked is whether a band of the kind is ground a door opens onto: a road's way on the
// ground, its pavement, a footway, a flight of steps
func walked(k Kind) bool {
	switch k {
	case Lane, Track, Middle, Sector, Crossing, Pavement, Footway, Steps, Pedestrian:
		return true
	}
	return false
}

// unfronted are the doors with nothing walked within frontMost before their sills: no road's
// way or pavement on the ground, no footway, no flight of steps, no square and no car park;
// each by how far off the nearest of these lies. A rule not yet held.
func (o *On) unfronted() []roads.Flaw {
	const cell = 16.0
	var polys [][]xy
	grid := map[[2]int][]int{}
	add := func(poly ...xy) {
		lo, hi := boxOf(poly)
		for x := int(math.Floor(lo.x / cell)); x <= int(math.Floor(hi.x/cell)); x++ {
			for y := int(math.Floor(lo.y / cell)); y <= int(math.Floor(hi.y/cell)); y++ {
				grid[[2]int{x, y}] = append(grid[[2]int{x, y}], len(polys))
			}
		}
		polys = append(polys, poly)
	}
	for bi := range o.Beds {
		b := &o.Beds[bi]
		for i := 1; i < len(b.Sections); i++ {
			p, q := b.Sections[i-1].At, b.Sections[i].At
			for j, band := range b.Bands {
				if walked(band.Kind) && j+1 < len(p) && j+1 < len(q) {
					add(xyOf(p[j]), xyOf(p[j+1]), xyOf(q[j+1]), xyOf(q[j]))
				}
			}
		}
	}
	for hi := range o.Hubs {
		for _, t := range o.Hubs[hi].Middle {
			add(xyOf(t[0]), xyOf(t[1]), xyOf(t[2]))
		}
	}
	for pi := range o.Plazas {
		p := &o.Plazas[pi]
		if p.Kind != Square && p.Kind != Pedestrian && p.Kind != CarPark {
			continue
		}
		for _, t := range p.Middle {
			add(xyOf(t[0]), xyOf(t[1]), xyOf(t[2]))
		}
	}
	on := func(at xy) bool {
		for _, pi := range grid[[2]int{int(math.Floor(at.x / cell)),
			int(math.Floor(at.y / cell))}] {
			if inside(polys[pi], at) {
				return true
			}
		}
		return false
	}
	far := func(at xy) float64 {
		best := flawDoorFar
		reach := int(flawDoorFar/cell) + 1
		x0, y0 := int(math.Floor(at.x/cell)), int(math.Floor(at.y/cell))
		for x := x0 - reach; x <= x0+reach; x++ {
			for y := y0 - reach; y <= y0+reach; y++ {
				for _, pi := range grid[[2]int{x, y}] {
					best = math.Min(best, edgeDist(polys[pi], at))
				}
			}
		}
		return best
	}
	var out []roads.Flaw
	for _, f := range o.Buildings {
		ends, way, ok := f.Sill()
		if !ok {
			continue
		}
		a, b, w := xyOf(ends[0]), xyOf(ends[1]), xyOf(way)
		fronts := false
		for d := flawDoorStep; d <= frontMost+1e-9 && !fronts; d += flawDoorStep {
			for _, k := range [3]float64{0, 0.5, 1} {
				fronts = fronts || on(a.add(b.sub(a).mul(k)).add(w.mul(d)))
			}
		}
		if !fronts {
			out = append(out, roads.Flaw{What: flawDoor, At: f.Door, By: float32(far(xyOf(f.Door))),
				Open: true})
		}
	}
	return out
}
