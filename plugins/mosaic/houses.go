package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// A building standing as a model of rooms, metres: how far past a door's box either side lies
// the room it joins, how much of the building's outline its rooms' cells may leave uncovered or
// cover twice, a share, how finely a cut's places are kept, as the board keeps its own, and how
// far into each other two rooms' boxes may reach and still lie side by side.
const (
	houseBeyond  = 0.05
	houseCovers  = 0.005
	houseGrain   = 1.0 / 256
	houseFaceGap = 1e-3
)

// roomCut is a room of a model's ground floor as its building's outline is cut into cells: the
// plan's room, its cell's box in the model's frame, each side the outline's where no room lies
// past it, and where one stands in the room
type roomCut struct {
	room   int
	lo, hi [2]float32
	mid    [2]float32
}

// holds reports whether p of the model's frame lies within c's box
func (c roomCut) holds(p [2]float32) bool {
	return p[0] > c.lo[0] && p[0] < c.hi[0] && p[1] > c.lo[1] && p[1] < c.hi[1]
}

// housed is a building of the map standing as a model of rooms: its middle, the way the
// model's x runs, its plan and the cuts of its ground floor
type housed struct {
	mid, dir geom.Vec
	plan     model.Plan
	cuts     []roomCut
}

// placed is where p of the model's frame lies in the world
func (h *housed) placed(p [2]float32) geom.Vec {
	return geom.NewVec(h.mid.X+h.dir.X*p[0]-h.dir.Y*p[1], h.mid.Y+h.dir.Y*p[0]+h.dir.X*p[1])
}

// along is how far p of the world lies off the model's middle along its axis
func (h *housed) along(p geom.Vec, axis int) float32 {
	d := p.Sub(h.mid)
	if axis == 0 {
		return d.X*h.dir.X + d.Y*h.dir.Y
	}
	return -d.X*h.dir.Y + d.Y*h.dir.X
}

// cutsOf are the cells a plan's ground floor is cut into, a room each: a room's cell reaches
// half way to the face of the room nearest past each of its sides, else to the outline; false
// of a plan with no room or no door its leaf hangs in
func cutsOf(plan model.Plan) ([]roomCut, bool) {
	if len(plan.Rooms) == 0 || plan.Entrance() < 0 {
		return nil, false
	}
	storeys, _ := plan.Storeys()
	inf := f32.Inf(1)
	var cuts []roomCut
	for i, r := range plan.Rooms {
		if storeys[i] != 0 {
			continue
		}
		c := roomCut{room: i, lo: [2]float32{-inf, -inf}, hi: [2]float32{inf, inf},
			mid: [2]float32{(r.Min[0] + r.Max[0]) / 2, (r.Min[1] + r.Max[1]) / 2}}
		for axis := range 2 {
			other := 1 - axis
			below, above := -inf, inf
			for j, o := range plan.Rooms {
				if j == i || storeys[j] != 0 || o.Max[other] <= r.Min[other]+houseFaceGap ||
					o.Min[other] >= r.Max[other]-houseFaceGap {
					continue
				}
				if o.Max[axis] <= r.Min[axis]+houseFaceGap {
					below = max(below, o.Max[axis])
				}
				if o.Min[axis] >= r.Max[axis]-houseFaceGap {
					above = min(above, o.Min[axis])
				}
			}
			if below > -inf {
				c.lo[axis] = (below + r.Min[axis]) / 2
			}
			if above < inf {
				c.hi[axis] = (above + r.Max[axis]) / 2
			}
		}
		cuts = append(cuts, c)
	}
	return cuts, len(cuts) > 0
}

// housedOf is the building b as the model the level's buildings tagged as it stand as, where
// that model's plan has rooms: turned as it stands (mapfile.Footprint.Facing); false where none
// does
func (r *roading) housedOf(b *mapfile.Footprint) (*housed, bool) {
	mesh, ok := r.k.b.Models[b.Tag]
	if !ok {
		return nil, false
	}
	if r.plans == nil {
		r.plans = map[string]*housed{}
	}
	h, known := r.plans[b.Tag]
	if !known {
		plan := mesh.Plan()
		if cuts, ok := cutsOf(plan); ok {
			h = &housed{plan: plan, cuts: cuts}
		}
		r.plans[b.Tag] = h
	}
	if h == nil {
		return nil, false
	}
	door := h.plan.Doors[h.plan.Entrance()]
	turn := b.Facing([2]float32{(door.Min[0] + door.Max[0]) / 2,
		(door.Min[1] + door.Max[1]) / 2})
	sin, cos := f32.Sincos(turn * math.Pi / 180)
	placed := *h
	placed.mid, placed.dir = b.Mid, geom.NewVec(cos, sin)
	return &placed, true
}

// clipped is the ring kept of ring on the side of the model's line along axis at v that keeps
// sign: each place on that side as it is, each crossing of an edge with the line worked out
// from the edge's lesser end, so two cells cut by one line share its places to the bit
func (h *housed) clipped(ring []geom.Vec, axis int, v, sign float32) []geom.Vec {
	if math.IsInf(float64(v), 0) || len(ring) == 0 {
		return ring
	}
	in := func(p geom.Vec) bool { return sign*(h.along(p, axis)-v) <= 0 }
	var out []geom.Vec
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		pin, qin := in(p), in(q)
		if pin {
			out = append(out, p)
		}
		if pin == qin {
			continue
		}
		a, b := p, q
		if b.X < a.X || b.X == a.X && b.Y < a.Y {
			a, b = b, a
		}
		sa, sb := float64(h.along(a, axis)-v), float64(h.along(b, axis)-v)
		t := sa / (sa - sb)
		at := between(a, b, t)
		out = append(out, geom.NewVec(
			float32(math.Floor(float64(at.X)/houseGrain+0.5)*houseGrain),
			float32(math.Floor(float64(at.Y)/houseGrain+0.5)*houseGrain)))
	}
	return slices.CompactFunc(out, func(a, b geom.Vec) bool { return a == b })
}

// house lays the cells of a building standing as a model of rooms, its plaza p: a cell of its
// outline a room of its ground floor, each walled, the rooms either side of a door between two
// of them neighbours across it; the cell its door opens out of, its sill on the outline and the
// way out there; nil where its rooms do not cover its outline once
func (r *roading) house(p *site.Plaza, h *housed) (*roadCell, [2]geom.Vec, geom.Vec) {
	var sill [2]geom.Vec
	rings := make([][]geom.Vec, len(h.cuts))
	whole, covered := math.Abs(area2(p.Outline)), 0.0
	for k, c := range h.cuts {
		ring := p.Outline
		for axis := range 2 {
			ring = h.clipped(ring, axis, c.lo[axis], -1)
			ring = h.clipped(ring, axis, c.hi[axis], 1)
		}
		a := math.Abs(area2(ring))
		if len(ring) < 3 || a < roadCellCovers {
			return nil, sill, geom.Vec{}
		}
		rings[k] = ring
		covered += a
	}
	if math.Abs(covered-whole) > houseCovers*whole {
		return nil, sill, geom.Vec{}
	}
	cells := make([]*roadCell, len(h.cuts))
	for k, c := range h.cuts {
		zs := make([]float32, len(rings[k]))
		for i := range zs {
			zs[i] = p.Heights[0]
		}
		rc := r.add(mapfile.Cell{Kind: uint8(site.Building), Stretch: -1, Strip: -1,
			Junction: -1, Piece: int32(p.Building), Walled: true},
			[][]geom.Vec{rings[k]}, [][]float32{zs}, nil, -1)
		if rc == nil {
			return nil, sill, geom.Vec{}
		}
		rc.walled = true
		rc.b.cell.Middle = h.placed(c.mid)
		rc.b.cell.Anchor = rc.b.cell.Middle
		cells[k] = rc
	}
	entrance := h.plan.Entrance()
	front := -1
	// the doors of the ground floor first, then those upstairs between rooms no door below joins:
	// the partition is the ground floor's on every storey, each storey's doorways told apart
	linked := map[[2]int]bool{}
	order := make([]int, 0, len(h.plan.Doors))
	for _, upper := range [2]bool{false, true} {
		for i, d := range h.plan.Doors {
			if (d.Min[2] >= h.ceiling()) == upper {
				order = append(order, i)
			}
		}
	}
	for _, i := range order {
		d := h.plan.Doors[i]
		k, j := doorAxes(d)
		mid := [2]float32{(d.Min[0] + d.Max[0]) / 2, (d.Min[1] + d.Max[1]) / 2}
		if i == entrance {
			// the room just in from its threshold
			out := float32(1)
			if mid[k] < 0 {
				out = -1
			}
			in := mid
			in[k] -= out * ((d.Max[k]-d.Min[k])/2 + houseBeyond)
			for q, c := range h.cuts {
				if c.holds(in) {
					front = q
				}
			}
			var at [2]float32
			at[k], at[j] = d.Max[k], mid[j]
			if out < 0 {
				at[k] = d.Min[k]
			}
			sill = h.sillOf(p.Outline, h.placed(at), d.Max[j]-d.Min[j])
			continue
		}
		var a, b [2]float32
		a, b = mid, mid
		a[k] -= (d.Max[k]-d.Min[k])/2 + houseBeyond
		b[k] += (d.Max[k]-d.Min[k])/2 + houseBeyond
		ca, cb := -1, -1
		for q, c := range h.cuts {
			switch {
			case c.holds(a):
				ca = q
			case c.holds(b):
				cb = q
			}
		}
		if ca < 0 || cb < 0 || h.cuts[ca].hi[k] != h.cuts[cb].lo[k] {
			continue
		}
		if pair := [2]int{min(ca, cb), max(ca, cb)}; d.Min[2] >= h.ceiling() && linked[pair] {
			continue
		} else {
			linked[pair] = true
		}
		var from, to [2]float32
		from[k], to[k] = h.cuts[ca].hi[k], h.cuts[ca].hi[k]
		from[j], to[j] = d.Min[j], d.Max[j]
		r.link(cells[ca].b, cells[cb].b, []geom.Vec{h.placed(from), h.placed(to)})
	}
	if front < 0 {
		return cells[0], sill, geom.Vec{}
	}
	out := geom.NewVec(sill[1].Y-sill[0].Y, sill[0].X-sill[1].X)
	l := f32.Hypot(out.X, out.Y)
	if l == 0 {
		return cells[front], sill, geom.Vec{}
	}
	out = mul(out, 1/l)
	if m := h.mid.Sub(sill[0]); out.X*m.X+out.Y*m.Y > 0 {
		out = mul(out, -1)
	}
	return cells[front], sill, out
}

// ceiling is the lowest of the tops of the ground floor's rooms, under which a door is of it
func (h *housed) ceiling() float32 {
	top := f32.Inf(1)
	for _, c := range h.cuts {
		top = min(top, h.plan.Rooms[c.room].Max[2])
	}
	return top
}

// doorAxes are the axes of the model's frame a door of its plan opens across, its thinner side,
// and runs along
func doorAxes(d model.Span) (across, along int) {
	if d.Max[0]-d.Min[0] > d.Max[1]-d.Min[1] {
		return 1, 0
	}
	return 0, 1
}

// sillOf is the stretch of the outline ring a door wide wide lies across, its middle at put on
// the edge nearest it
func (h *housed) sillOf(ring []geom.Vec, at geom.Vec, wide float32) [2]geom.Vec {
	best, on, u := math.Inf(1), at, geom.Vec{}
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		if off := segOff(at, a, b); off < best {
			e := geom.NewVec(d.X/l, d.Y/l)
			t := min(max((at.X-a.X)*e.X+(at.Y-a.Y)*e.Y, 0), l)
			best, on, u = off, a.Add(mul(e, t)), e
		}
	}
	half := mul(u, wide/2)
	return [2]geom.Vec{on.Sub(half), on.Add(half)}
}

// A porch before the door of a building standing as a model of rooms, metres but the shares: how
// far its threshold stands over the ground before its door for one to be laid, how far out of
// the wall and either way along it it reaches, in its door's widths and in how high the threshold
// stands, as room for the steps a game lays before such a door, the place one stands in it, out
// of the door in its widths, how finely what lies round it is looked for, and how many times it
// is drawn in to keep clear of what stands there before none is laid.
const (
	porchRise          = 0.02
	porchOut           = 4.5
	porchAlong         = 2.25
	porchClimb         = 1.6
	porchStand         = 0.75
	porchStep  float32 = 0.5
	porchTries         = 3
)

// raised is the map with the ground under each building standing as a model of rooms level with
// its floor as site.On.Stand tells it, or with its terrace at its door where it stands
// on one, the model's foot as it stands, and the numbers of
// those buildings' plazas, laid with no bank: the model's footing stands round them down to the
// ground as it lies
func (m Map) raised(b Baking) (Map, map[int]bool) {
	relief, _ := m.unheld()
	if m.on == nil || len(b.Models) == 0 || relief == nil {
		return m, nil
	}
	planned := map[string]bool{}
	on := *m.on
	on.Plazas = slices.Clone(on.Plazas)
	var raised map[int]bool
	for i := range on.Plazas {
		p := &on.Plazas[i]
		if p.Building < 0 {
			continue
		}
		fp := on.Buildings[p.Building]
		ok, known := planned[fp.Tag]
		if !known {
			if mesh, has := b.Models[fp.Tag]; has {
				_, ok = cutsOf(mesh.Plan())
			}
			planned[fp.Tag] = ok
		}
		if !ok {
			continue
		}
		pad := f32.Inf(-1)
		door := fp.Mid
		if fp.Wide > 0 {
			door = fp.Door
		}
		if z, ok := m.terraces.at(door); ok {
			pad = z
		} else {
			pad = p.Heights[0] + mapfile.FloorOver
		}
		p.Heights = slices.Repeat([]float32{pad}, len(p.Heights))
		p.Highs = slices.Repeat([][3]float32{{pad, pad, pad}}, len(p.Highs))
		if raised == nil {
			raised = map[int]bool{}
		}
		raised[i] = true
	}
	m.on = &on
	return m, raised
}

// porch lays the cell before the door of a building standing as a model of rooms h, its plaza p
// the q-th, its door across sill the way out: where its threshold stands over the ground before
// it, a rectangle out of its wall with room for the steps a game lays there, over the ground's
// own cells as a road's, numbered after the network's junctions as a square is; nil where the
// threshold stands on the ground or what stands round the door leaves no room
func (r *roading) porch(p *site.Plaza, q int, h *housed, sill [2]geom.Vec,
	out geom.Vec) *roadCell {
	door := h.plan.Doors[h.plan.Entrance()]
	wide := f32.Hypot(sill[1].X-sill[0].X, sill[1].Y-sill[0].Y)
	mid := mul(sill[0].Add(sill[1]), 0.5)
	rise := p.Heights[0] + door.Min[2] - r.relief(mid.Add(mul(out, wide)))
	if rise <= porchRise || out == (geom.Vec{}) {
		return nil
	}
	side := geom.NewVec(-out.Y, out.X)
	deep, half := porchOut*wide+porchClimb*rise, porchAlong*wide+porchClimb*rise
	var ring []geom.Vec
	for try := 0; ; try++ {
		if try == porchTries {
			return nil
		}
		ring = []geom.Vec{mid.Sub(mul(side, half)), mid.Add(mul(side, half)),
			mid.Add(mul(side, half)).Add(mul(out, deep)),
			mid.Sub(mul(side, half)).Add(mul(out, deep))}
		// clear of its building's own wall it stands against
		clear := slices.Clone(ring)
		clear[0], clear[1] = clear[0].Add(mul(out, porchStep)), clear[1].Add(mul(out, porchStep))
		if !r.crowded(clear) {
			break
		}
		deep, half = deep*0.8, half*0.8
	}
	zs := make([]float32, len(ring))
	for i, c := range ring {
		zs[i] = r.relief(c)
	}
	junction := int32(q)
	if r.k.n != nil {
		junction += int32(len(r.k.n.Junctions))
	}
	c := r.add(mapfile.Cell{Kind: uint8(site.Building), Stretch: -1, Strip: -1,
		Junction: junction, Piece: int32(p.Building)}, [][]geom.Vec{ring}, [][]float32{zs},
		nil, -1)
	if c != nil {
		c.b.cell.Middle = mid.Add(mul(out, porchStand*wide))
		c.b.cell.Anchor = c.b.cell.Middle
	}
	return c
}

// crowded reports whether a road's cell or a building's lies within the ring, or it reaches
// off the world, looked for every porchStep
func (r *roading) crowded(ring []geom.Vec) bool {
	lo, hi := ring[0], ring[0]
	for _, c := range ring {
		lo = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y))
		hi = geom.NewVec(max(hi.X, c.X), max(hi.Y, c.Y))
	}
	if lo.X < 0 || lo.Y < 0 || hi.X > r.k.width || hi.Y > r.k.height {
		return true
	}
	rings := [][]geom.Vec{ring}
	for x := lo.X; x <= hi.X; x += porchStep {
		for y := lo.Y; y <= hi.Y; y += porchStep {
			at := geom.NewVec(x, y)
			if !inRings(rings, at) {
				continue
			}
			for _, c := range r.index[squareAt(at)] {
				if inRings(c.rings, at) {
					return true
				}
			}
		}
	}
	return false
}

// surround makes the porch c a neighbour of what lies past its edges but for its building's
// own walls, a run a cell, each piece of its edges porchStep long told by its middle
func (r *roading) surround(c *roadCell) {
	ring := c.rings[0]
	var centre geom.Vec
	for _, p := range ring {
		centre = centre.Add(mul(p, 1/float32(len(ring))))
	}
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		u := mul(d, 1/l)
		n := geom.NewVec(u.Y, -u.X)
		if q := centre.Sub(a); q.X*n.X+q.Y*n.Y > 0 {
			n = mul(n, -1)
		}
		pieces := max(int(l/porchStep), 1)
		var last *baked
		var from geom.Vec
		flush := func(to geom.Vec) {
			if last != nil {
				r.link(c.b, last, []geom.Vec{from, to})
			}
		}
		for k := range pieces {
			s0 := a.Add(mul(u, l*float32(k)/float32(pieces)))
			s1 := a.Add(mul(u, l*float32(k+1)/float32(pieces)))
			past := mul(s0.Add(s1), 0.5).Add(mul(n, roadBeside))
			var next *baked
			if o := r.at(past, c); o != nil {
				next = o.b
			} else if !r.walledAt(past) {
				next = r.under(past)
			}
			if next != last {
				flush(s0)
				last, from = next, s0
			}
		}
		flush(b)
	}
}

// walledAt reports whether a building's walled cell holds the place
func (r *roading) walledAt(at geom.Vec) bool {
	for _, c := range r.index[squareAt(at)] {
		if c.walled && inRings(c.rings, at) {
			return true
		}
	}
	return false
}
