package buildings

import (
	"maps"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
)

// how far a model's room may reach past the cell baked under it, world units
const cellSlack = 0.01

// laidOn is how the plan of a building of spec standing as row lies on walled cells a room of
// its ground floor each, a map's own the map maker baked under it (mosaic's Baking.Models) or
// those it hung on a lattice: each room on the walled cell under its middle, on the storey of
// the cell its storey of the plan is, its door out of the room it opens from across the stretch
// that cell shares with the one before it, a door between two rooms where their cells meet
// across it and a flight within the cell it climbs in; false where it lies otherwise
func (p *Plugin) laidOn(m walledGrid, spec Spec, row Row) (layout, bool) {
	l := layout{b: p.stood(spec, spec.of(row))}
	storeys, count := storeysOf(spec.plan.Rooms)
	l.storeys = count
	owner := make([]map[cell.ID]int, count)
	for k := range owner {
		owner[k] = map[cell.ID]int{}
	}
	boxes := map[cell.ID][2][2]float32{}
	for storey := range count {
		for i, r := range spec.plan.Rooms {
			if storeys[i] != storey {
				continue
			}
			c, ok := m.CellAt(l.b.placed([2]float32{(r.Min[0] + r.Max[0]) / 2,
				(r.Min[1] + r.Max[1]) / 2}))
			if !ok || !m.Walled(c) {
				return l, false
			}
			if _, taken := owner[storey][c]; taken {
				return l, false
			}
			if _, under := owner[0][c]; storey > 0 && !under {
				return l, false
			}
			box, known := boxes[c]
			if !known {
				box = l.frameBox(m, c)
				boxes[c] = box
			}
			room := planRoom{span: r, index: i, storey: storey, floor: r.Min[2],
				cells: []cell.ID{c}}
			if storey == 0 {
				room.floor = spec.hung.floor
			}
			for _, in := range [4]float32{r.Min[0] - box[0][0], r.Min[1] - box[0][1],
				box[1][0] - r.Max[0], box[1][1] - r.Max[1]} {
				if in < -cellSlack {
					return l, false
				}
				room.walls = max(room.walls, in)
			}
			room.lo, room.hi = l.b.placed([2]float32{r.Min[0], r.Min[1]}), room.lo
			for _, q := range [4][2]float32{{r.Min[0], r.Min[1]}, {r.Max[0], r.Min[1]},
				{r.Min[0], r.Max[1]}, {r.Max[0], r.Max[1]}} {
				at := l.b.placed(q)
				room.lo = geom.NewVec(min(room.lo.X, at.X), min(room.lo.Y, at.Y))
				room.hi = geom.NewVec(max(room.hi.X, at.X), max(room.hi.Y, at.Y))
			}
			owner[storey][c] = len(l.rooms)
			l.rooms = append(l.rooms, room)
			l.panes = max(l.panes, 2*room.walls)
		}
	}
	if !l.opensOn(m, spec, owner[0]) {
		return l, false
	}
	// a porch is the building's own: a cell of its kind before its door, no wall round it; or
	// the one it hung before its door on a lattice
	if c, ok := m.Toward(l.door, l.way); ok && !m.Walled(c) {
		switch g := m.(type) {
		case grid.Mapped:
			kp, okp := g.KindOf(c)
			kd, okd := g.KindOf(l.door)
			l.porch, l.porched = c, okp && okd && kp == kd
		case grid.Roomed:
			l.porch, l.porched = c, g.Hung(c)
		}
	}
	l.passagesOn(m, spec, owner, boxes)
	l.shutOn(m, owner, boxes)
	return l, l.flown(spec, m, owner)
}

// shutOn finds the walls between two rooms of one storey whose cells meet across a door of
// another storey: whole, the building standing them, the cells' own walls left out there
func (l *layout) shutOn(m walledGrid, owner []map[cell.ID]int,
	boxes map[cell.ID][2][2]float32) {
	for _, rooms := range owner {
		for _, ca := range slices.Sorted(maps.Keys(rooms)) {
			ra := rooms[ca]
			for way := range m.Degree(ca) {
				cb, ok := m.Toward(ca, way)
				rb, both := rooms[cb]
				if !ok || !both || cb < ca || l.passing(ra, rb) {
					continue
				}
				ba, bb := boxes[ca], boxes[cb]
				// k the axis of the model's frame the two cells meet across
				k, j := 0, 1
				if min(ba[1][1], bb[1][1])-max(ba[0][1], bb[0][1]) <
					min(ba[1][0], bb[1][0])-max(ba[0][0], bb[0][0]) {
					k, j = 1, 0
				}
				var edge, across [2]float32
				if ba[1][k] <= bb[0][k]+cellSlack {
					edge[k], across[k] = (ba[1][k]+bb[0][k])/2, 1
				} else {
					edge[k], across[k] = (bb[1][k]+ba[0][k])/2, -1
				}
				lo, hi := max(ba[0][j], bb[0][j]), min(ba[1][j], bb[1][j])
				edge[j] = (lo + hi) / 2
				at := l.b.placed(edge)
				l.shut = append(l.shut, passage{a: ra, b: rb, ca: ca, cb: cb, way: way,
					back: m.Back(ca, way), across: l.b.turned(across), edge: at,
					reach: (hi - lo) / 2, from: at, to: at})
			}
		}
	}
}

// passing reports whether a door of the plan leads between the rooms a and b
func (l *layout) passing(a, b int) bool {
	for _, p := range l.between {
		if p.a == a && p.b == b || p.a == b && p.b == a {
			return true
		}
	}
	return false
}

// frameBox is the box round c's outline in the frame of the model standing as l.b
func (l *layout) frameBox(m walledGrid, c cell.ID) [2][2]float32 {
	side := geom.NewVec(-l.b.dir.Y, l.b.dir.X)
	box := [2][2]float32{{f32.Inf(1), f32.Inf(1)}, {f32.Inf(-1), f32.Inf(-1)}}
	m.Rings(c, func(ring []geom.Vec) {
		for _, q := range ring {
			d := q.Sub(l.b.mid)
			x, y := d.X*l.b.dir.X+d.Y*l.b.dir.Y, d.X*side.X+d.Y*side.Y
			box[0] = [2]float32{min(box[0][0], x), min(box[0][1], y)}
			box[1] = [2]float32{max(box[1][0], x), max(box[1][1], y)}
		}
	})
	return box
}

// opensOn finds the door of the building, its plan's, on a map's cells: across the stretch the
// cell of the room just in from its threshold shares with a cell of none of its rooms, the
// nearest its threshold's middle within its width
func (l *layout) opensOn(m walledGrid, spec Spec, owner map[cell.ID]int) bool {
	d := spec.hung
	at, out := l.b.placed(d.at), l.b.turned(d.out)
	c, ok := m.CellAt(at.Sub(scaled(out, d.wide/4)))
	k, mine := owner[c]
	if !ok || !mine {
		return false
	}
	best := d.wide
	for way := range m.Degree(c) {
		n, ok := m.Toward(c, way)
		if _, inside := owner[n]; !ok || inside {
			continue
		}
		a, z := m.Portal(c, way)
		mid := geom.NewVec((a.X+z.X)/2, (a.Y+z.Y)/2)
		if dist := f32.Hypot(mid.X-at.X, mid.Y-at.Y); dist < best {
			best, l.front, l.door, l.way, l.doorAt = dist, k, c, way, mid
			length := f32.Hypot(z.X-a.X, z.Y-a.Y)
			l.out = geom.NewVec((z.Y-a.Y)/length, (a.X-z.X)/length)
		}
	}
	if best >= d.wide {
		return false
	}
	if q := l.doorAt.Sub(l.b.mid); q.X*l.out.X+q.Y*l.out.Y < 0 {
		l.out = scaled(l.out, -1)
	}
	return true
}

// passagesOn finds the doors of the plan between two of its rooms of one storey on a map's
// cells, those lying over the stretch the two rooms' cells share; owner is the room each cell
// of each storey is of, boxes the cells' boxes in the model's frame
func (l *layout) passagesOn(m walledGrid, spec Spec, owner []map[cell.ID]int,
	boxes map[cell.ID][2][2]float32) {
	for i, door := range spec.plan.Doors {
		if i == spec.hung.index {
			continue
		}
		storey := -1
		mid := [3]float32{(door.Min[0] + door.Max[0]) / 2, (door.Min[1] + door.Max[1]) / 2,
			(door.Min[2] + door.Max[2]) / 2}
		for _, r := range l.rooms {
			if mid[2] >= r.span.Min[2] && mid[2] <= r.span.Max[2] {
				storey = r.storey
				break
			}
		}
		if storey < 0 {
			continue
		}
		// k the axis of the model's frame the door opens across, j the one it runs along
		k, j := 0, 1
		if door.Max[0]-door.Min[0] >= door.Max[1]-door.Min[1] {
			k, j = 1, 0
		}
		var across [2]float32
		across[k] = 1
		n := l.b.turned(across)
		depth := (door.Max[k]-door.Min[k])/2 + 2*cellSlack
		at := l.b.placed([2]float32{mid[0], mid[1]})
		ca, oka := m.CellAt(at.Sub(scaled(n, depth)))
		cb, okb := m.CellAt(at.Add(scaled(n, depth)))
		ra, ina := owner[storey][ca]
		rb, inb := owner[storey][cb]
		if !oka || !okb || !ina || !inb || ra == rb {
			continue
		}
		way := -1
		for w := range m.Degree(ca) {
			if next, ok := m.Toward(ca, w); ok && next == cb {
				way = w
			}
		}
		if way < 0 {
			continue
		}
		ba, bb := boxes[ca], boxes[cb]
		var edge [2]float32
		edge[k] = (ba[1][k] + bb[0][k]) / 2
		lo, hi := max(ba[0][j], bb[0][j]), min(ba[1][j], bb[1][j])
		edge[j] = (lo + hi) / 2
		pass := passage{a: ra, b: rb, ca: ca, cb: cb, way: way, back: m.Back(ca, way),
			across: n, edge: l.b.placed(edge), reach: (hi - lo) / 2,
			tall: door.Max[2] - door.Min[2]}
		along := geom.NewVec(-n.Y, n.X)
		t0, t1 := f32.Inf(1), f32.Inf(-1)
		for _, corner := range [2][2]float32{{door.Min[0], door.Min[1]},
			{door.Max[0], door.Max[1]}} {
			q := l.b.placed(corner).Sub(pass.edge)
			t := q.X*along.X + q.Y*along.Y
			t0, t1 = min(t0, t), max(t1, t)
		}
		// the stretch the cells share holds the door, else its way across is no door's: on the
		// ground floor the one the board tells, which is its door's, upstairs the edge between
		// their boxes, a doorway of its own told where it lies
		p0, p1 := -pass.reach, pass.reach
		if storey == 0 {
			a, z := m.Portal(ca, way)
			sa, sz := a.Sub(pass.edge), z.Sub(pass.edge)
			p0, p1 = sa.X*along.X+sa.Y*along.Y, sz.X*along.X+sz.Y*along.Y
		}
		if min(t1, max(p0, p1))-max(t0, min(p0, p1)) <= 0 {
			continue
		}
		pass.from, pass.to = pass.edge.Add(scaled(along, t0)), pass.edge.Add(scaled(along, t1))
		l.between = append(l.between, pass)
	}
}

// stood is b of spec as it stands on the board: a model's or one assembled on a board of a
// map's own cells on the level of the walled cells the map maker baked under it, its footing
// down to the ground
func (p *Plugin) stood(spec Spec, b standing) standing {
	if !spec.meshed() && !spec.kitted() {
		return b
	}
	m, ok := grid.MappedOf(p.board.Read(0).Board().Grid)
	if !ok {
		return b
	}
	c, ok := m.CellAt(b.inside())
	if !ok || !m.Walled(c) {
		return b
	}
	b.based, b.base = true, m.HeightOf(c)
	return b
}

// mapGround is the map's own heights on a board of its cells, nil on another board or a map
// without them: the ground a model's porch is baked by, whichever of its tiles the board reads
func (p *Plugin) mapGround() func(geom.Vec) float32 {
	m, ok := grid.MappedOf(p.board.Read(0).Board().Grid)
	if !ok {
		return nil
	}
	file := m.File()
	if file == nil || !file.Grounded() {
		return nil
	}
	return func(q geom.Vec) float32 { return file.HeightAt(q.X, q.Y) }
}

// footOf is how high the foot of a building of spec standing as b lies, at giving the board's
// ground
func (p *Plugin) footOf(spec Spec, b standing, at func(geom.Vec) float32) float32 {
	return solidsOf(spec, p.stood(spec, b), at, nil)[0].foot
}

// walksOn reports whether the steps f before the door of the building laid out as l on walled
// cells m, a map's own or rooms hung on a lattice, are walked: on the porch before its door,
// each step and the place a walk comes onto their flight from within it, clear of its leaf
// (clearOfLeaf)
func (l *layout) walksOn(f flight, m walledGrid, spec Spec) bool {
	if !l.porched {
		return false
	}
	d := spec.hung
	in := func(q geom.Vec) bool {
		c, ok := m.CellAt(q)
		return ok && c == l.porch
	}
	ring := make([]geom.Vec, 0, 4)
	for _, st := range f.steps {
		for _, q := range st.ring(ring[:0], stepInset*d.wide) {
			if !in(q) {
				return false
			}
		}
	}
	return spec.clearOfLeaf(f, l.b) && in(f.foot.Add(scaled(f.way, (stairTread+stairWide)*d.wide)))
}

// clearOfLeaf reports whether the steps f before the door of a building of the kind standing as
// b lead off it straight out, or away from the hinge of a leaf swinging out over the landing,
// which would stand across the walk off their head
func (s Spec) clearOfLeaf(f flight, b standing) bool {
	if f.shape == straightStairs || s.Inward {
		return true
	}
	hinge := b.placed(s.hung.jamb).Sub(b.placed(s.hung.at))
	return hinge.X*f.way.X+hinge.Y*f.way.Y < 0
}

// how far in of its edges a step's corner is asked where it lies, in its door's widths: its edge
// against the wall lies on the porch's
const stepInset = 0.02
