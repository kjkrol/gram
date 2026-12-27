package buildings

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/vision"
	"github.com/kjkrol/gram/plugins/world"
)

// planned reports whether a building of the kind stands as a model whose plan has rooms and a
// door hung with a leaf: one standing square on whole cells stands those rooms on the board
func (s Spec) planned() bool { return s.meshed() && s.hung.leaf && len(s.plan.Rooms) > 0 }

// how far in of its cells' edges a model's room may stand, its walls, a share of a cell; and how
// far a place may lie off an edge of the cells and still be on it, a share of a cell
const (
	roomInset = 0.125
	edgeSlack = 1e-3
)

// storeysOf are the storeys of a plan's rooms, the ground floor's 0, by the rooms' order, and
// how many there are (model.Plan.Storeys)
func storeysOf(rooms []model.Span) ([]int, int) { return model.Plan{Rooms: rooms}.Storeys() }

// layout is how the plan of a model standing as b lies on the board's cells: its rooms each a
// room of the board, a storey of their cells by the storey of the plan they are on, the door out
// of the one it opens from, the doors between them and its flights of stairs within its cells
type layout struct {
	b standing
	// how far off a room's face one of its panes may lie
	panes float32
	rooms []planRoom
	// how many storeys its rooms stand on
	storeys int
	// the room the building's door opens from, its cell, the way out of that cell by it, the
	// middle of the edge it opens across and the way out there
	front       int
	door        cell.ID
	way         int
	doorAt, out geom.Vec
	between     []passage
	flights     []laidFlight
	// on a board of a map's own cells, the walls between two of its rooms of one storey whose
	// cells meet, through which no door of that storey leads: its own to bodies; and the porch
	// the map maker baked before its door for its steps, if porched
	shut    []passage
	porch   cell.ID
	porched bool
}

// planRoom is a room of a model's plan lying on the board: its box in the plan, its number among
// the plan's rooms, its cells, how thick its walls stand inside them and its box in the world;
// the storey of the plan it is on, the ground floor's 0, and how high over the model's foot its
// floor lies, the threshold of its door on the ground floor
type planRoom struct {
	span   model.Span
	index  int
	cells  []cell.ID
	walls  float32
	lo, hi geom.Vec
	storey int
	floor  float32
}

// passage is a door of a model's plan between two of its rooms of one storey: the cells either
// side of it, the way from the first to the second and back, and across, the middle of the edge
// they share, half how long that edge is and the door's ends on it, running from the one to the
// other, and how tall it is
type passage struct {
	a, b      int
	ca, cb    cell.ID
	way, back int
	across    geom.Vec
	edge      geom.Vec
	reach     float32
	from, to  geom.Vec
	tall      float32
}

// laidFlight is a flight of stairs of a model's plan within a cell: the room it leads up into and
// the one it climbs from, the cell, its line from its foot to its head in the world, how wide it
// is, and as the floor it leads onto is come onto by it
type laidFlight struct {
	room, from int
	cell       cell.ID
	line       []geom.Vec
	wide       float32
	stair      cell.Stair
}

// boardStorey is the storey of the board's cells the storey of a model's plan standing as l is
// laid on: its last on RoomStorey, those under it on the storeys before
func (l *layout) boardStorey(storey int) uint8 {
	return uint8(RoomStorey - (l.storeys - 1) + storey)
}

// laidOut is how the plan of a building of spec standing as row says lies on the board's cells:
// on a square lattice turned by quarters with each room of its ground floor on whole cells; on
// a board of a map's own cells, or on the rooms it hung on a lattice, as laidOn has it; false
// where it stands none of its rooms there: a room over none of the ground floor's, its door in
// no middle of an outer edge, or a flight of its stairs out of a cell of the rooms it joins
func (p *Plugin) laidOut(spec Spec, row Row) (layout, bool) {
	var l layout
	if !spec.planned() {
		return l, false
	}
	brd := p.board.Read(0).Board()
	if m, mapped := grid.MappedOf(brd.Grid); mapped {
		return p.laidOn(m, spec, row)
	}
	if l, ok := p.squared(spec, row); ok {
		return l, true
	}
	if r, ok := p.roomed(); ok {
		return p.laidOn(r, spec, row)
	}
	return l, false
}

// squared is how the plan of a building of spec standing as row lies on a square lattice's
// cells, turned by quarters, each room of its ground floor on whole cells; false where it does
// not lie so
func (p *Plugin) squared(spec Spec, row Row) (layout, bool) {
	var l layout
	brd := p.board.Read(0).Board()
	shape, ok := grid.ShapeOf(brd.Grid)
	g, lattice := brd.Lattice()
	if !ok || !lattice || shape.Hex {
		return l, false
	}
	turn := float32(math.Mod(float64(row.Turn), 90))
	if f32.Abs(turn) > 1e-3 && f32.Abs(f32.Abs(turn)-90) > 1e-3 {
		return l, false
	}
	l.b = spec.of(row)
	size := shape.Cell
	l.panes = roomInset * size
	storeys, count := storeysOf(spec.plan.Rooms)
	l.storeys = count
	owner := make([]map[cell.ID]int, count)
	for k := range owner {
		owner[k] = map[cell.ID]int{}
	}
	for i, r := range spec.plan.Rooms {
		a := l.b.placed([2]float32{r.Min[0], r.Min[1]})
		c := l.b.placed([2]float32{r.Max[0], r.Max[1]})
		room := planRoom{span: r, index: i, storey: storeys[i], floor: r.Min[2],
			lo: geom.NewVec(min(a.X, c.X), min(a.Y, c.Y)),
			hi: geom.NewVec(max(a.X, c.X), max(a.Y, c.Y))}
		if room.storey == 0 {
			room.floor = spec.hung.floor
		}
		x0, y0 := f32.Floor(room.lo.X/size+edgeSlack), f32.Floor(room.lo.Y/size+edgeSlack)
		x1, y1 := f32.Ceil(room.hi.X/size-edgeSlack), f32.Ceil(room.hi.Y/size-edgeSlack)
		for _, in := range [4]float32{room.lo.X - x0*size, room.lo.Y - y0*size,
			x1*size - room.hi.X, y1*size - room.hi.Y} {
			if in < -edgeSlack*size || in > roomInset*size {
				return l, false
			}
			room.walls = max(room.walls, in)
		}
		if x0 < 0 || y0 < 0 || x1 > float32(shape.Cols) || y1 > float32(shape.Rows) {
			return l, false
		}
		for y := int(y0); y < int(y1); y++ {
			for x := int(x0); x < int(x1); x++ {
				c := g.At(uint32(x), uint32(y))
				if _, taken := owner[room.storey][c]; taken {
					return l, false
				}
				owner[room.storey][c] = len(l.rooms)
				room.cells = append(room.cells, c)
			}
		}
		l.rooms = append(l.rooms, room)
	}
	for k := 1; k < count; k++ {
		for c := range owner[k] {
			if _, under := owner[0][c]; !under {
				return l, false
			}
		}
	}
	if !l.opens(spec, g, brd.CellAt, owner[0], size) {
		return l, false
	}
	l.passages(spec, g, brd.CellAt, owner, size)
	return l, l.flown(spec, brd.Grid, owner)
}

// wayOf is the way of the lattice g's straight neighbours out along v, -1 of none
func wayOf(g grid.Lattice, v geom.Vec) int {
	for way := range g.Directions() {
		if dx, dy := g.Offset(way); !g.Corner(way) && float32(dx) == v.X && float32(dy) == v.Y {
			return way
		}
	}
	return -1
}

// opens finds the door of the building, its plan's, in the middle of an outer edge of one of the
// cells its rooms lie on
func (l *layout) opens(spec Spec, g grid.Lattice, cellAt func(geom.Vec) (cell.ID, bool),
	owner map[cell.ID]int, size float32) bool {
	d := spec.hung
	at, out := l.b.placed(d.at), l.b.turned(d.out)
	out = geom.NewVec(f32.Round(out.X), f32.Round(out.Y))
	c, ok := cellAt(at.Sub(scaled(out, size/4)))
	k, mine := owner[c]
	if !ok || !mine {
		return false
	}
	way := wayOf(g, out)
	if way < 0 {
		return false
	}
	if n, ok := g.Toward(c, way); !ok {
		return false
	} else if _, inside := owner[n]; inside {
		return false
	}
	edge := g.CellCenter(c).Add(scaled(out, size/2))
	q, along := at.Sub(edge), geom.NewVec(-out.Y, out.X)
	if f32.Abs(q.X*along.X+q.Y*along.Y) > d.wide/4 ||
		f32.Abs(q.X*out.X+q.Y*out.Y) > roomInset*size {
		return false
	}
	l.front, l.door, l.way, l.doorAt, l.out = k, c, way, edge, out
	return true
}

// passages finds the doors of the plan between two of its rooms of one storey, owner the room
// each cell of each storey is of
func (l *layout) passages(spec Spec, g grid.Lattice, cellAt func(geom.Vec) (cell.ID, bool),
	owner []map[cell.ID]int, size float32) {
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
		across := [2]float32{0, 1}
		if door.Max[0]-door.Min[0] < door.Max[1]-door.Min[1] {
			across = [2]float32{1, 0}
		}
		at := l.b.placed([2]float32{mid[0], mid[1]})
		n := l.b.turned(across)
		n = geom.NewVec(f32.Round(n.X), f32.Round(n.Y))
		ca, oka := cellAt(at.Sub(scaled(n, size/4)))
		cb, okb := cellAt(at.Add(scaled(n, size/4)))
		ra, ina := owner[storey][ca]
		rb, inb := owner[storey][cb]
		if !oka || !okb || !ina || !inb || ra == rb {
			continue
		}
		way := wayOf(g, n)
		if next, ok := g.Toward(ca, way); way < 0 || !ok || next != cb {
			continue
		}
		edge := g.CellCenter(ca).Add(scaled(n, size/2))
		along := geom.NewVec(-n.Y, n.X)
		t0, t1 := f32.Inf(1), f32.Inf(-1)
		for _, corner := range [2][2]float32{{door.Min[0], door.Min[1]},
			{door.Max[0], door.Max[1]}} {
			q := l.b.placed(corner).Sub(edge)
			t := q.X*along.X + q.Y*along.Y
			t0, t1 = min(t0, t), max(t1, t)
		}
		l.between = append(l.between, passage{a: ra, b: rb, ca: ca, cb: cb, way: way,
			back: g.Opposite(way), across: n, edge: edge, reach: size / 2,
			from: edge.Add(scaled(along, t0)), to: edge.Add(scaled(along, t1)),
			tall: door.Max[2] - door.Min[2]})
	}
}

// flown lays the plan's flights of stairs, each within a cell of a room of a storey over the
// ground floor and of one of the storey under it, its head at the floor it leads onto; false
// where one lies otherwise or is no flight a board's floor is come onto by (cell.Stair.Check)
func (l *layout) flown(spec Spec, g grid.Grid, owner []map[cell.ID]int) bool {
	half := g.CellSpan() / 2
	walled, _ := g.(walledGrid)
	within := func(c cell.ID, q, m geom.Vec) bool {
		if walled != nil && walled.Walled(c) {
			at, ok := g.CellAt(q)
			return ok && at == c
		}
		return f32.Abs(q.X-m.X) <= half+edgeSlack*half && f32.Abs(q.Y-m.Y) <= half+edgeSlack*half
	}
	for _, f := range spec.plan.Stairs {
		if len(f.Line) < 2 || len(f.Line) > cell.StairPoints {
			return false
		}
		// the storey whose floor its head reaches
		up, best := 0, f32.Inf(1)
		for _, r := range l.rooms {
			if d := f32.Abs(r.floor - f.Max[2]); r.storey > 0 && d < best {
				up, best = r.storey, d
			}
		}
		if up == 0 {
			return false
		}
		line := make([]geom.Vec, len(f.Line))
		for k, q := range f.Line {
			line[k] = l.b.placed(q)
		}
		c, ok := g.CellAt(line[0])
		room, over := owner[up][c]
		from, under := owner[up-1][c]
		if !ok || !over || !under {
			return false
		}
		m := g.CellCenter(c)
		lf := laidFlight{room: room, from: from, cell: c, line: line, wide: f.Wide,
			stair: cell.Stair{Width: f.Wide, Points: uint8(len(line))}}
		for k, q := range line {
			if !within(c, q, m) {
				return false
			}
			lf.stair.Line[k] = q.Sub(m)
			if k < len(f.Landing) && f.Landing[k] {
				lf.stair.Landings |= 1 << k
			}
		}
		if lf.stair.Check() != nil {
			return false
		}
		l.flights = append(l.flights, lf)
	}
	return true
}

// houses are the rooms of the building of spec laid out as l, on the ground ground gives: each
// on its cells and on its storey of theirs, its floor at its door's threshold on the ground
// floor and its plan's over it, as much room over it as its plan's, linked to the others of its
// storey by the doors between them and come onto by the flights leading up into it, lit by the
// panes on its walls and by its door
func (p *Plugin) houses(spec Spec, l layout, ground func(geom.Vec) float32) []house {
	d := spec.hung
	g := p.board.Read(0).Board().Grid
	foot := p.footOf(spec, l.b, ground)
	out := make([]house, len(l.rooms))
	for k, r := range l.rooms {
		h := house{
			spec:   spec,
			at:     l.b,
			lo:     r.lo,
			hi:     r.hi,
			cells:  r.cells,
			storey: l.boardStorey(r.storey),
			floor:  foot + r.floor,
			lamp:   1,
			clear:  r.span.Max[2] - r.floor,
			walls:  r.walls,
			inner:  make([]cell.Links, len(r.cells)),
		}
		if k == l.front {
			h.door, h.way, h.doorAt, h.out = l.door, l.way, l.doorAt, l.out
			h.gap = cell.Gap{Width: d.wide, Height: d.tall}
		}
		for _, pass := range l.between {
			for i, c := range r.cells {
				var way int
				var a, b geom.Vec
				switch {
				case pass.a == k && c == pass.ca:
					way, a, b = pass.way, pass.from, pass.to
				case pass.b == k && c == pass.cb:
					way, a, b = pass.back, pass.to, pass.from
				default:
					continue
				}
				h.inner[i] |= 1 << way
				if h.doorways == nil {
					h.doorways = make([]cell.Doorways, len(r.cells))
				}
				m := g.CellCenter(c)
				h.doorways[i].Add(cell.Doorway{A: a.Sub(m), B: b.Sub(m), Way: uint8(way)})
			}
		}
		for _, f := range l.flights {
			if f.room == k {
				if h.stairs == nil {
					h.stairs = map[cell.ID]cell.Stair{}
				}
				h.stairs[f.cell] = f.stair
			}
		}
		h.shelter = spec.lit(l, r, h, ground)
		out[k] = h
	}
	return out
}

// lit is what of the sky's light gets into the room r of a model laid out as l, its room on the
// board h: by its door, the first, by the panes on its walls where the ground outside lies under
// their sills, and the light of the lamp its plan hangs in it
func (s Spec) lit(l layout, r planRoom, h house, ground func(geom.Vec) float32) light.Shelter {
	room := light.Shelter{Sky: indoorSky, Bounce: indoorBounce}
	d := s.hung
	if h.doored() {
		run := geom.NewVec(-h.out.Y, h.out.X)
		at := l.b.placed(d.at)
		opening := light.Opening{A: at.Sub(scaled(run, d.wide/2)),
			B: at.Add(scaled(run, d.wide/2))}.Facing(h.out)
		if !s.Shut {
			opening.Top = d.tall
		}
		room.Opens(opening)
	}
	reach := l.panes
	for _, pane := range s.panes {
		k, j := 0, 1
		if pane.Max[1]-pane.Min[1] < pane.Max[0]-pane.Min[0] {
			k, j = 1, 0
		}
		c := (pane.Min[k] + pane.Max[k]) / 2
		side := float32(0)
		switch {
		case c < r.span.Min[k] && r.span.Min[k]-c <= reach:
			side = -1
		case c > r.span.Max[k] && c-r.span.Max[k] <= reach:
			side = 1
		}
		if side == 0 || pane.Min[j] >= r.span.Max[j] || pane.Max[j] <= r.span.Min[j] ||
			pane.Min[2] >= r.span.Max[2] || pane.Max[2] <= r.span.Min[2] {
			continue
		}
		var a, b, way [2]float32
		a[k], b[k], way[k] = c, c, side
		a[j], b[j] = pane.Min[j], pane.Max[j]
		out := l.b.turned(way)
		o := light.Opening{A: l.b.placed(a), B: l.b.placed(b), Bottom: pane.Min[2] - r.floor,
			Top: pane.Max[2] - r.floor}.Facing(out)
		mid := geom.NewVec((o.A.X+o.B.X)/2, (o.A.Y+o.B.Y)/2)
		if ground(mid.Add(scaled(out, 0.5))) >= h.floor+o.Bottom {
			continue
		}
		room.Opens(o)
	}
	for _, at := range s.plan.Lamps {
		if r.span.Holds(at, 0) {
			room.Lamp, room.LampAt, room.LampOver = roomLamp, l.b.placed([2]float32{at[0], at[1]}),
				at[2]-r.floor
			break
		}
	}
	return room
}

// steps are the steps before the door of the building of spec, a model standing as b with its
// foot at foot on the ground ground gives, on a board of a map's own cells on the map's own
// heights, laid out as l where it stands its rooms on the board: then those alone a walk on the
// board takes
func (p *Plugin) steps(spec Spec, b standing, foot float32, ground func(geom.Vec) float32,
	l *layout) flight {
	if g := p.mapGround(); g != nil && spec.meshed() {
		ground = g
	}
	var keep func(flight) bool
	r, roomed := p.roomed()
	switch {
	case l != nil && roomed && r.Hung(l.door) && l.porched:
		// before a door hung on a lattice, on its porch
		keep = func(f flight) bool { return l.walksOn(f, r, spec) }
	case l != nil && roomed && r.Hung(l.door):
		// no porch hung before it, no steps a walk takes: none stand
		keep = func(flight) bool { return false }
	case l != nil:
		brd := p.board.Read(0).Board()
		g, lattice := brd.Lattice()
		m, mapped := grid.MappedOf(brd.Grid)
		keep = func(f flight) bool {
			return lattice && l.walks(f, g, spec) || mapped && l.walksOn(f, m, spec)
		}
	}
	return spec.stairs(b, foot, ground, p.round(spec, b), keep)
}

// layModel lays the rooms of the building of the kind name, a model of spec laid out as l, of
// the sector, on the ground ground gives: each its whole and its pieces, the door its leaf hangs
// by a piece of the one it opens from, and the landing its steps lead onto before it
func (p *Plugin) layModel(name string, spec Spec, l layout, ground func(geom.Vec) float32,
	sector int) {
	g := p.board.Read(0).Board().Grid
	rooms := p.houses(spec, l, ground)
	foot := p.footOf(spec, l.b, ground)
	steps := p.steps(spec, l.b, foot, ground, &l)
	door := spec.hungAt(l.b, foot, steps, 0, 0)
	door.Key, door.Cell, door.Way, door.Mid = uint64(l.door), l.door, uint8(l.way), door.At
	level := p.levels(ground)
	w := p.worldPlugin.Write()
	for k, h := range rooms {
		whole, pieces := roomOf(name, g, h, level)
		whole.Shelter, whole.Sector = h.shelter, int32(sector)
		if k == l.front {
			pieces = append(pieces, kind.EntryOf(doorName(name), door))
		}
		w.SpawnWhole(kind.EntryOf(houseName(name), whole), pieces...)
	}
	if land, ok := spec.landing(l, rooms, g, steps, level); ok {
		land.Sector = int32(sector)
		w.Spawn(kind.EntryOf(landingName(name), land))
	}
}

// how many rooms a model's plan stands at the most, each with its lamp told by the floats of its
// instance, a nibble each, as many as a float holds whole; and how many shares of its full light
// a lamp burns with at the most (model.wgsl's lampShare)
const (
	lampRooms  = 32
	lampNibble = 6
	lampLevels = 15
)

// lampsOf is how strongly the lamps of a model's rooms burn as the floats of its instance from
// modelLamps tell it, a room a nibble in the plan's order: shares the burning of each, 1 where it
// says none
func lampsOf(shares []float32) [modelFloats - modelLamps]float32 {
	var packed [modelFloats - modelLamps]uint32
	for k := range lampRooms {
		share := float32(1)
		if k < len(shares) {
			share = min(max(shares[k], 0), 1)
		}
		packed[k/lampNibble] |= uint32(share*lampLevels+0.5) << (4 * (k % lampNibble))
	}
	var out [modelFloats - modelLamps]float32
	for i, p := range packed {
		out[i] = float32(p)
	}
	return out
}

func landingName(name string) string { return name + ".landing" }

// a model's landing before its door on the board: the cell before the door, the floor its
// steps lead onto there and the flight they are; the sector of its building
type landingRow struct {
	At     cell.ID
	Floor  cell.Floor
	Stair  cell.Stair
	Sector int32
}

// landingOf defines the kind of the landing before the door of a building of the kind name
// standing as a model, a floor of its rooms' storey come onto by the steps before it
func (t *Types) landingOf(name string, spec Spec) {
	brd := t.p.board
	shape := board.Shape{Size: brd.Read(0).Board().Grid.CellSpan(), Height: spec.Storey}
	if _, mapped := grid.MappedOf(brd.Read(0).Board().Grid); mapped {
		// unseen, standing for a landing on its porch: as small as the world lets
		shape.Size = max(float32(t.p.worldPlugin.Res.Config.Entities.MinSize), 1)
	}
	landings := board.NewEntities(brd, shape, func(r landingRow) cell.ID { return r.At })
	landings.Define(landingName(name),
		comp.Load(func(r landingRow) cell.Floor { return r.Floor }),
		comp.Load(func(r landingRow) cell.Stair { return r.Stair }),
		comp.Load(func(r landingRow) laid { return laid{Sector: r.Sector} }),
		comp.Const(light.Shadow{Cast: light.NoShadow}),
		comp.Const(vision.Transparency{Value: 1}),
		comp.Const(world.Unseen{}),
	)
}

// landing is the landing before the door of the building laid out as l with its rooms rooms on
// the lattice g, its steps steps, on the ground ground gives: a band of the rooms' storey as wide
// as the steps from the middle of the cell before the door to the door, come onto by the steps
// from the ground, straight out or along the wall; false where the steps lead nowhere off the
// ground, or the cell before the door lies as high as the threshold or higher (its ground rising
// along the wall or past the steps): its door is come in at from that cell's own ground
func (s Spec) landing(l layout, rooms []house, g grid.Grid, steps flight,
	level func(cell.ID) float32) (landingRow, bool) {
	c, ok := g.Toward(l.door, l.way)
	if !ok || steps.treads <= 0 {
		return landingRow{}, false
	}
	h := rooms[l.front]
	if h.floor <= level(c) {
		return landingRow{}, false
	}
	d := s.hung
	m := g.CellCenter(c)
	return landingRow{
		At: c,
		Floor: cell.Floor{
			Allows: cell.Land,
			Height: h.floor - level(c),
			Pace:   1,
			Graded: true,
			Width:  stairWide * d.wide,
			Links:  1 << g.Back(l.door, l.way),
			Storey: h.storey,
		},
		Stair: steps.stair(m, d.wide),
	}, true
}

// stair is f as the flight a walk climbs, seen from m, the middle of the cell it lies in, a
// door wide wide: from a tread before its first step, so it is climbed as steeply as the steps
// are, through the middle of its turn where it winds, to its head
func (f flight) stair(m geom.Vec, wide float32) cell.Stair {
	st := cell.Stair{Width: stairWide * wide}
	line := []geom.Vec{f.foot.Add(scaled(f.way, stairTread*wide))}
	if f.shape == rightWinding || f.shape == leftWinding {
		line = append(line, f.turn)
	}
	for _, q := range append(line, f.head) {
		st.Line[st.Points] = q.Sub(m)
		st.Points++
	}
	return st
}

// walks reports whether the steps f before the door of the building laid out as l are walked
// on the board, within the cell before the door, a walk on the lattice crossing its middle:
// straight out of the door, their flight's foot, a tread before the first step, short of that
// middle by half their width; or along the wall, straight or round a turn of winders, the cell
// holding where a walk comes onto their flight past its foot, a tread and their width on, and
// away from the hinge of a leaf swinging out over the landing, which would stand across the walk
// off their head
func (l *layout) walks(f flight, g grid.Lattice, spec Spec) bool {
	c, ok := g.Toward(l.door, l.way)
	if !ok {
		return false
	}
	m, half := g.CellCenter(c), g.CellSpan()/2
	in := func(q geom.Vec) bool {
		return f32.Abs(q.X-m.X) <= half+edgeSlack && f32.Abs(q.Y-m.Y) <= half+edgeSlack
	}
	ring := make([]geom.Vec, 0, 4)
	for _, st := range f.steps {
		for _, q := range st.ring(ring[:0], 0) {
			if !in(q) {
				return false
			}
		}
	}
	if f.shape != straightStairs {
		d := spec.hung
		hinge := l.b.placed(d.jamb).Sub(l.b.placed(d.at))
		return (spec.Inward || hinge.X*f.way.X+hinge.Y*f.way.Y < 0) &&
			in(f.foot.Add(scaled(f.way, (stairTread+stairWide)*d.wide)))
	}
	q := m.Sub(f.foot)
	return q.X*l.out.X+q.Y*l.out.Y > (stairTread+stairWide/2)*spec.hung.wide
}
