package buildings

import (
	"fmt"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/vision"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// RoomStorey is the storey of the board's cells a building's room is laid on, the top one's of a
// model of storeys, those under it on the storeys before: the last, the first left to bridges
// and those between to what is dug under the ground.
const RoomStorey = cell.Storeys - 1

// a room's piece on a cell: its floor as high over the cell's level as the room's on its storey
// of the cell, its links into the room's other cells and out by its door, how much room it has
// over it, how thick its walls stand inside the cell and its door; of a model's, the flight of
// stairs it is come onto by from the storey under it, if any
type roomRow struct {
	At           cell.ID
	Links        cell.Links
	Height       float32
	Clear, Walls float32
	Door         cell.Gap
	Storey       uint8
	Stair        cell.Stair
	Doorways     cell.Doorways
}

// a house's room whole: the box over its cells from its corner At, its floor, how much room it
// has over it and the light that gets into it by its door and its windows; the sector of its
// building, held at the close scale as it is laid
type houseRow struct {
	At, Size geom.Vec
	Floor    float32
	Clear    float32
	Shelter  light.Shelter
	Sector   int32
}

// laid is the sector an entity of a building's rooms is laid with, taken down as the sector
// leaves the close scale: a room's whole, its pieces going with it, and a landing
type laid struct{ Sector int32 }

// a house's door: the middle of the edge it opens across with the way out, the room's floor
// there, and the cell of the room it opens off by which of its links
type doorRow struct {
	At, Out geom.Vec
	Floor   float32
	Cell    cell.ID
	Way     uint8
}

func roomName(name string) string { return name + ".room" }

// flightName is the kind of a piece of a model's room come onto by a flight of stairs
func flightName(name string) string { return name + ".flight" }
func houseName(name string) string  { return name + ".house" }
func doorName(name string) string   { return name + ".door" }

// roomsOf defines the kinds of the rooms of a building of the kind name standing them: their
// pieces, a floor a cell, and their handles; of a kind with a door (Spec.Door), its door too
func (t *Types) roomsOf(name string, spec Spec) {
	w, brd := t.p.worldPlugin, t.p.board
	span := brd.Read(0).Board().Grid.CellSpan()
	shape := board.Shape{Size: span, Height: spec.Storey}
	if _, mapped := grid.MappedOf(brd.Read(0).Board().Grid); mapped {
		// unseen, standing for a room as wide as its cell: as small as the world lets
		shape.Size = max(float32(w.Res.Config.Entities.MinSize), 1)
	}
	pieces := board.NewEntities(brd, shape, func(r roomRow) cell.ID { return r.At })
	piece := []comp.Comp{
		comp.Load(func(r roomRow) cell.Floor {
			f := roomFloor(r)
			f.Inward = spec.Inward && f.Door.Width > 0
			return f
		}),
		comp.Const(light.Shadow{Cast: light.NoShadow}),
		// the building cuts sight, its room nothing more
		comp.Const(vision.Transparency{Value: 1}),
		// the plugin draws it with its building
		comp.Const(world.Unseen{}),
	}
	if spec.meshed() {
		piece = append(piece, comp.Load(func(r roomRow) cell.Doorways { return r.Doorways }))
	}
	pieces.Define(roomName(name), piece...)
	if spec.meshed() {
		pieces.Define(flightName(name), append(piece,
			comp.Load(func(r roomRow) cell.Stair { return r.Stair }))...)
	}
	kind.Define[houseRow](w.Kinds(), houseName(name), kind.Spec{
		comp.Load(func(r houseRow) world.Position {
			return world.Position{AABB: plane.NewAABB(r.At, r.Size.X, r.Size.Y)}
		}),
		comp.Const(world.Velocity{}),
		comp.Load(func(r houseRow) world.Z {
			return world.Z{Altitude: r.Floor, Height: r.Clear}
		}),
		comp.Const(interiors.Room{}),
		comp.Load(func(r houseRow) light.Shelter { return r.Shelter }),
		comp.Load(func(r houseRow) laid { return laid{Sector: r.Sector} }),
		comp.Const(light.Shadow{Cast: light.NoShadow}),
		comp.Const(vision.Transparency{Value: 1}),
		comp.Const(world.Fixed{}),
		comp.Const(world.Whole{}),
		// the plugin draws it with its building
		comp.Const(world.Unseen{}),
	})
	if spec.meshed() {
		t.landingOf(name, spec)
		return
	}
	door := spec.doorway()
	socket := w.Write().Outlines().SocketNamed(Door)
	reach := spec.Reach
	if reach <= 0 {
		reach = span / 2
	}
	kind.Define[doorRow](w.Kinds(), doorName(name), append(kind.Spec{
		// three doors wide and two deep either side of it: whoever comes up to it, out or in,
		// and whoever its leaf has pushed out of its way
		comp.Load(func(r doorRow) world.Position {
			along := geom.NewVec(f32.Abs(r.Out.Y), f32.Abs(r.Out.X))
			half := geom.NewVec(along.X*1.5*door.Width+f32.Abs(r.Out.X)*2*door.Width,
				along.Y*1.5*door.Width+f32.Abs(r.Out.Y)*2*door.Width)
			return world.Position{AABB: plane.NewAABB(r.At.Sub(half), 2*half.X, 2*half.Y)}
		}),
		comp.Const(world.Velocity{}),
		comp.Load(func(r doorRow) world.Z {
			return world.Z{Altitude: r.Floor, Height: door.Height}
		}),
		comp.Load(func(r doorRow) world.Socket {
			return world.Socket{
				Socket: outline.Socket{
					At:     r.At,
					Way:    r.Out,
					Height: r.Floor,
					Width:  door.Width,
					Reach:  reach,
					Kind:   socket,
				},
				Step: spec.Step,
			}
		}),
		comp.Const(Leaf{Shut: spec.Shut}),
		comp.Load(func(r doorRow) hinge {
			h := spec.hinged(r.At, r.Out, r.Floor, door.Width, spec.doorTall())
			h.Key, h.Cell, h.Way, h.Swing = uint64(r.Cell), r.Cell, r.Way, spec.swing()
			if spec.Shut {
				h.Shut = true
			} else {
				h.Turn = 1
			}
			return h
		}),
		comp.Const(light.Shadow{Cast: light.NoShadow}),
		comp.Const(vision.Transparency{Value: 1}),
		comp.Const(world.Fixed{}),
		comp.Const(world.Unseen{}),
	}, spec.Doorway...))
}

// roomFloor is the floor of the piece r of a room: its walls as thick as its building's, so they
// stop a body where they are drawn
func roomFloor(r roomRow) cell.Floor {
	return cell.Floor{
		Allows:   cell.Land,
		Height:   r.Height,
		Pace:     1,
		Graded:   true,
		Links:    r.Links,
		Clear:    r.Clear,
		Walls:    r.Walls,
		Standing: true,
		Door:     r.Door,
		Storey:   r.Storey,
	}
}

// doorway is the door of a building of the kind with one, as a room's floor takes it: no taller
// than a storey
func (s Spec) doorway() cell.Gap {
	door := s.Door
	if door.Height <= 0 || door.Height > s.Storey {
		door.Height = s.Storey
	}
	return door
}

// house is the room of the building b of the kind name, its line row, on the board: its cells
// and the storey of theirs it is on, the edge its door opens across and its floor, as high as
// the ground in the middle of that edge
type house struct {
	spec   Spec
	at     standing
	cells  []cell.ID
	storey uint8
	door   cell.ID
	way    int
	doorAt geom.Vec // the middle of the edge it opens across
	out    geom.Vec // the way out by it
	floor  float32
	// how strongly its room's lamp burns, against the plugin's own
	lamp float32
	// how much room it has over its floor, how thick its walls stand inside its cells and its
	// door, none where its building's opens out of another room
	clear, walls float32
	gap          cell.Gap
	// of a model's room: the box round it in the world, the links of its cells into the rooms of
	// its building beside it, by their order among its cells, the light that gets into it and the
	// flights of stairs it is come onto by, by their cells
	lo, hi  geom.Vec
	inner   []cell.Links
	shelter light.Shelter
	stairs  map[cell.ID]cell.Stair
	// of a model's room, where its cells open into the rooms beside them, by their order
	doorways []cell.Doorways
}

// doored reports whether its building's door opens out of the room h
func (h house) doored() bool { return h.gap.Width > 0 }

// opening is the door of h of a building of spec, as the shaders take it: its middle, half its
// width and its height
func (h house) opening(spec Spec) [4]float32 {
	return [4]float32{h.doorAt.X, h.doorAt.Y, spec.Door.Width / 2, spec.doorTall()}
}

// doorTall is how tall the door of a building of the kind is: a storey where it says none
func (s Spec) doorTall() float32 {
	if tall := s.Door.Height; tall > 0 && tall <= s.Storey {
		return tall
	}
	return s.Storey
}

// houseOn is where the building of the kind spec on row stands its room on a board of a map's
// own cells, or why it may not: on the walled cell the map keeps under it, its door the stretch
// that cell shares with the one before it, its floor mapfile.FloorOver over the cell
func (p *Plugin) houseOn(m grid.Mapped, spec Spec, row Row) (house, error) {
	var h house
	if spec.Door.Width <= 0 {
		return h, fmt.Errorf("its kind has no door (Spec.Door)")
	}
	b := spec.of(row)
	h.spec, h.at, h.storey = spec, b, RoomStorey
	h.clear, h.walls, h.gap = spec.Storey, spec.wall(), spec.doorway()
	c, ok := m.CellAt(b.mid)
	if !ok || !m.Walled(c) {
		return h, fmt.Errorf("a building with a door stands on a walled cell of the map's, " +
			"none under it")
	}
	at := geom.NewVec(row.Door[0], row.Door[1])
	best := f32.Inf(1)
	for way := range m.Degree(c) {
		a, z := m.Portal(c, way)
		mid := geom.NewVec((a.X+z.X)/2, (a.Y+z.Y)/2)
		if d := f32.Hypot(mid.X-at.X, mid.Y-at.Y); d < best {
			best, h.way, h.doorAt = d, way, mid
			l := f32.Hypot(z.X-a.X, z.Y-a.Y)
			h.out = geom.NewVec((z.Y-a.Y)/l, (a.X-z.X)/l)
		}
	}
	if best > spec.Door.Width {
		return h, fmt.Errorf("its door at %v is none of its cell's", at)
	}
	if away := h.doorAt.Sub(b.mid); away.X*h.out.X+away.Y*h.out.Y < 0 {
		h.out = geom.NewVec(-h.out.X, -h.out.Y)
	}
	h.cells, h.door = []cell.ID{c}, c
	h.floor = m.HeightOf(c) + mapfile.FloorOver
	return h, nil
}

// houseOf is where the building of the kind spec on row stands its room on the ground ground
// gives, or why it may not: square to the board's square grid on whole cells, its door in the
// middle of one of its outer edges; on a board of a map's own cells, as houseOn has it
func (p *Plugin) houseOf(spec Spec, row Row, ground func(geom.Vec) float32) (house, error) {
	var h house
	brd := p.board.Read(0).Board()
	if m, ok := grid.MappedOf(brd.Grid); ok {
		return p.houseOn(m, spec, row)
	}
	shape, ok := grid.ShapeOf(brd.Grid)
	g, lattice := brd.Lattice()
	switch {
	case spec.Door.Width <= 0:
		return h, fmt.Errorf("its kind has no door (Spec.Door)")
	case !ok || !lattice || shape.Hex:
		return h, fmt.Errorf("a building with a door stands on a square grid")
	}
	turn := float32(math.Mod(float64(row.Turn), 90))
	if f32.Abs(turn) > 1e-3 && f32.Abs(f32.Abs(turn)-90) > 1e-3 {
		return h, fmt.Errorf("a building with a door stands square to the grid, turned %v",
			row.Turn)
	}
	b := spec.of(row)
	h.spec, h.at, h.storey = spec, b, RoomStorey
	h.clear, h.walls, h.gap = spec.Storey, spec.wall(), spec.doorway()
	hx, hy := b.reach()
	size := shape.Cell
	x0, y0 := (b.mid.X-hx)/size, (b.mid.Y-hy)/size
	x1, y1 := (b.mid.X+hx)/size, (b.mid.Y+hy)/size
	for _, v := range [4]float32{x0, y0, x1, y1} {
		if f32.Abs(v-f32.Round(v)) > 1e-3 {
			return h, fmt.Errorf("a building with a door stands on whole cells: it spans %v to "+
				"%v cells across", [2]float32{x0, y0}, [2]float32{x1, y1})
		}
	}
	at := geom.NewVec(row.Door[0], row.Door[1])
	best := f32.Inf(1)
	for y := int(f32.Round(y0)); y < int(f32.Round(y1)); y++ {
		for x := int(f32.Round(x0)); x < int(f32.Round(x1)); x++ {
			c := g.At(uint32(x), uint32(y))
			h.cells = append(h.cells, c)
			m := g.CellCenter(c)
			for way := range g.Directions() {
				dx, dy := g.Offset(way)
				out := geom.NewVec(float32(x+dx)+0.5, float32(y+dy)+0.5)
				if g.Corner(way) || out.X > x0 && out.X < x1 && out.Y > y0 && out.Y < y1 {
					continue
				}
				edge := geom.NewVec(m.X+float32(dx)*size/2, m.Y+float32(dy)*size/2)
				if d := f32.Hypot(edge.X-at.X, edge.Y-at.Y); d < best {
					best, h.door, h.way = d, c, way
				}
			}
		}
	}
	if best > size/2 {
		return h, fmt.Errorf("its door at %v lies on none of its walls", at)
	}
	m := g.CellCenter(h.door)
	dx, dy := g.Offset(h.way)
	h.doorAt = geom.NewVec(m.X+float32(dx)*size/2, m.Y+float32(dy)*size/2)
	h.out = geom.NewVec(float32(dx), float32(dy))
	h.floor = ground(h.doorAt)
	return h, nil
}

// plafondOver is how high over a room's floor its lamp hangs, in storeys: a plafond on the
// ceiling (interior.wgsl)
const plafondOver = 0.94

// openings are the room h of the building b of spec as the sky's light gets into it: by the
// windows of its storey where the ground outside lies under their sills, as its shaders draw
// them (paneOf), and by its door; as much of the sky's and of the sun's thrown round as they
// light it with (interior.wgsl), and its lamp
func openings(spec Spec, b standing, h house, ground func(geom.Vec) float32,
	blind uint8) light.Shelter {
	room := light.Shelter{
		Sky:      indoorSky,
		Bounce:   indoorBounce,
		Lamp:     roomLamp,
		LampAt:   b.mid,
		LampOver: plafondOver * spec.Storey,
	}
	along := b.dir
	side := geom.NewVec(-b.dir.Y, b.dir.X)
	hx, hy := b.size.X/2, b.size.Y/2
	sill, head := paneFrom*spec.Storey, paneTo*spec.Storey
	door := h.opening(spec)
	// its door first: a hinge shuts and opens it there
	run := geom.NewVec(-(door[1] - b.mid.Y), door[0]-b.mid.X)
	if f32.Abs(run.X) > f32.Abs(run.Y) {
		run = geom.NewVec(f32.Copysign(1, run.X), 0)
	} else {
		run = geom.NewVec(0, f32.Copysign(1, run.Y))
	}
	at := geom.NewVec(door[0], door[1])
	opening := light.Opening{A: at.Sub(scaled(run, door[2])), B: at.Add(scaled(run, door[2]))}.
		Facing(at.Sub(b.mid))
	if !spec.Shut {
		opening.Top = door[3]
	}
	room.Opens(opening)
	if spec.Bay > 0 && !spec.Parts[0].Blind {
		for k, w := range [4]struct {
			mid, run, out geom.Vec
			wide          float32
		}{
			{off(b.mid, along, side, 0, hy), along, side, hx},
			{off(b.mid, along, side, 0, -hy), along, scaled(side, -1), hx},
			{off(b.mid, along, side, hx, 0), side, along, hy},
			{off(b.mid, along, side, -hx, 0), side, scaled(along, -1), hy},
		} {
			if blind&(1<<k) != 0 {
				continue
			}
			bays := max(f32.Floor(2*w.wide/spec.Bay), 1)
			step := 2 * w.wide / bays
			for k := float32(0); k < bays; k++ {
				at := -w.wide + (k+0.5)*step
				mid := off(w.mid, w.run, w.out, at, 0)
				half := paneWide * step / 2
				if ground(off(mid, w.run, w.out, 0, 0.5)) >= h.floor+sill ||
					byDoor(door, w.mid, w.run, w.out, at, half, step) {
					continue
				}
				room.Opens(light.Opening{A: off(mid, w.run, w.out, -half, 0),
					B: off(mid, w.run, w.out, half, 0), Bottom: sill, Top: head}.Facing(w.out))
			}
		}
	}
	return room
}

// byDoor reports whether the pane at along the wall of middle mid, running run and facing out,
// half wide either side in a bay step long, comes nearer the door than half the pier the panes
// keep apart, as the shaders leave such a window out (byDoor)
func byDoor(door [4]float32, mid, run, out geom.Vec, at, half, step float32) bool {
	q := geom.NewVec(door[0]-mid.X, door[1]-mid.Y)
	if door[2] <= 0 || f32.Abs(q.X*out.X+q.Y*out.Y) > 0.5 {
		return false
	}
	return f32.Abs(at-(q.X*run.X+q.Y*run.Y))-half-door[2] < (1-paneWide)*step/2
}

// swing is how long a door of the kind takes to swing open or shut
func (s Spec) swing() float32 {
	if s.Swing <= 0 {
		return 0.5
	}
	return float32(s.Swing.Seconds())
}

// shutOf reports whether the door of the house h hangs under half open, as its kind starts it
// where no step has hung it yet
func (p *Plugin) shutOf(h *house) bool {
	if h == nil {
		return false
	}
	if t, ok := p.turn[uint64(h.door)]; ok {
		return t < 0.5
	}
	return h.spec.Shut
}

func scaled(v geom.Vec, k float32) geom.Vec { return geom.NewVec(v.X*k, v.Y*k) }

// lay lays the room h of the building of the kind name, of the sector, on the ground ground
// gives: a floor on each of its cells as high as its door's ground, over the cell's level, the
// mean of its corners', into its other cells along the grid and out by its door
func (p *Plugin) lay(name string, h house, ground func(geom.Vec) float32, sector int) {
	brd := p.board.Read(0).Board()
	if _, mapped := grid.MappedOf(brd.Grid); mapped {
		p.layOn(name, h, ground, sector)
		return
	}
	g, ok := brd.Lattice() // a house stands on a square grid, or on a map's cell (houseOf)
	if !ok {
		return
	}
	whole, pieces := roomOf(name, g, h, p.levels(ground))
	whole.Shelter = openings(h.spec, h.at, h, ground, p.blind(h.at))
	whole.Sector = int32(sector)
	pieces = append(pieces, kind.EntryOf(doorName(name), doorRow{
		At:    h.doorAt,
		Out:   h.out,
		Floor: h.floor,
		Cell:  h.door,
		Way:   uint8(h.way),
	}))
	p.worldPlugin.Write().SpawnWhole(kind.EntryOf(houseName(name), whole), pieces...)
}

// roomOf is the room h of a building of the kind name on the grid g, its cells' levels as level
// gives them, as its whole and its pieces: a floor on each of its cells as high as its door's
// ground, over the cell's level, into its other cells along a lattice, into the rooms beside it
// its building says and out by its door
func roomOf(name string, g grid.Grid, h house, level func(cell.ID) float32) (houseRow,
	[]kind.Entry) {
	in := make(map[cell.ID]bool, len(h.cells))
	for _, c := range h.cells {
		in[c] = true
	}
	var pieces []kind.Entry
	half := g.CellSpan() / 2
	lo, hi := g.CellCenter(h.cells[0]), g.CellCenter(h.cells[0])
	lattice, isLattice := grid.LatticeOf(g)
	for k, c := range h.cells {
		var links cell.Links
		for way := range g.Directions() {
			if !isLattice {
				break
			}
			if n, ok := g.Toward(c, way); ok && in[n] && !lattice.Corner(way) {
				links |= 1 << way
			}
		}
		if k < len(h.inner) {
			links |= h.inner[k]
		}
		if c == h.door && h.doored() && !h.spec.Shut {
			links |= 1 << h.way
		}
		m := g.CellCenter(c)
		piece := roomName(name)
		if _, flown := h.stairs[c]; flown {
			piece = flightName(name)
		}
		row := roomRow{
			At:     c,
			Links:  links,
			Height: h.floor - level(c),
			Clear:  h.clear,
			Walls:  h.walls,
			Door:   h.gap,
			Storey: h.storey,
			Stair:  h.stairs[c],
		}
		if k < len(h.doorways) {
			row.Doorways = h.doorways[k]
		}
		pieces = append(pieces, kind.EntryOf(piece, row))
		lo = geom.NewVec(min(lo.X, m.X), min(lo.Y, m.Y))
		hi = geom.NewVec(max(hi.X, m.X), max(hi.Y, m.Y))
	}
	row := houseRow{
		At:    geom.NewVec(lo.X-half, lo.Y-half),
		Size:  geom.NewVec(hi.X-lo.X+2*half, hi.Y-lo.Y+2*half),
		Floor: h.floor,
		Clear: h.clear,
	}
	if r, roomed := grid.RoomedOf(g); !isLattice || roomed && r.Hung(h.cells[0]) {
		row.At, row.Size = h.lo, h.hi.Sub(h.lo)
	}
	return row, pieces
}

// levels are the levels of the board's cells a floor's height is counted over, on the ground
// ground gives: a lattice's cell's the mean of its corners', a map's cell's the level's own
func (p *Plugin) levels(ground func(geom.Vec) float32) func(cell.ID) float32 {
	g := p.board.Read(0).Board().Grid
	if m, ok := grid.MappedOf(g); ok {
		return m.HeightOf
	}
	lattice, _ := grid.LatticeOf(g)
	r, roomed := grid.RoomedOf(g)
	return func(c cell.ID) float32 {
		// a room hung on the lattice has no level of its own: its floor is as high as it is
		if roomed && r.Hung(c) {
			return 0
		}
		return levelOf(lattice, c, ground)
	}
}

// levelOf is the level of c on the lattice g, the mean of the ground at its corners, as the board
// counts a floor's height over it
func levelOf(g grid.Lattice, c cell.ID, ground func(geom.Vec) float32) float32 {
	m, half := g.CellCenter(c), g.CellSpan()/2
	level := float32(0)
	for _, corner := range [4][2]float32{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		level += ground(geom.NewVec(m.X+corner[0]*half, m.Y+corner[1]*half)) / 4
	}
	return level
}

// layOn lays the room h of the building of the kind name, of the sector, on the map's walled cell
// under it: a floor over the cell's whole, out by its door
func (p *Plugin) layOn(name string, h house, ground func(geom.Vec) float32, sector int) {
	var links cell.Links
	if !h.spec.Shut {
		links = 1 << h.way
	}
	hx, hy := h.at.reach()
	whole := houseRow{
		At:      geom.NewVec(h.at.mid.X-hx, h.at.mid.Y-hy),
		Size:    geom.NewVec(2*hx, 2*hy),
		Floor:   h.floor,
		Clear:   h.clear,
		Shelter: openings(h.spec, h.at, h, ground, p.blind(h.at)),
		Sector:  int32(sector),
	}
	p.worldPlugin.Write().SpawnWhole(kind.EntryOf(houseName(name), whole),
		kind.EntryOf(roomName(name), roomRow{
			At:     h.door,
			Links:  links,
			Height: mapfile.FloorOver,
			Clear:  h.clear,
			Walls:  h.walls,
			Door:   h.gap,
			Storey: RoomStorey,
		}),
		kind.EntryOf(doorName(name), doorRow{
			At:    h.doorAt,
			Out:   h.out,
			Floor: h.floor,
			Cell:  h.door,
			Way:   uint8(h.way),
		}))
}
