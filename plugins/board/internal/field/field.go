package field

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/gram/plugins/board/internal/terrain"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

var (
	_ ground.Cover    = (*Field)(nil)
	_ collision.Field = (*Field)(nil)
)

// Field is a board's ground for the others: what holds sight back (Walk) and what collision
// pushes colliders out of and never over (Solid, Overhang), read from the cells' terrain, for one
// goroutine at a time.
type Field struct {
	grid     grid.Grid
	lattice  grid.Lattice  // nil for a map's own cells: no bands or rooms are walled there
	square   *grids.Square // nil for any other grid
	cells    *terrain.Read
	altitude func(c cell.ID) float32
	veils    *[]veil // by ordinal, the board's: kept by Veil and Veils as the cells change
	boxes    []geom.AABB
	ring     []geom.Vec
	gaps     [][2]float32
	decks    []terrain.Deck
	seen     []storey
	// a map's own cells, walled along their storeys alone, and what is found of them by
	// methods bound once
	mapped grid.Mapped
	// the cells walled round, a map's buildings' or the rooms hung on a lattice; nil for none
	walled walledGrid
	// a lattice with rooms hung on it; nil for any other
	roomed  grid.Roomed
	near    []storey
	nearing func(c cell.ID, level uint8) bool
	high    float32
	met     bool
	meets   func(c cell.ID, level uint8, height, off float32) bool
}

type storey struct {
	cell cell.ID
	k    uint8
}

// New is the ground of the board over g read through cells, its levels as altitude says.
func New(g grid.Grid, cells *terrain.Read, altitude func(c cell.ID) float32) *Field {
	sq, _ := grids.SquareOf(g)
	l, _ := grid.LatticeOf(g)
	veils := make([]veil, g.CellCount())
	m, _ := grid.MappedOf(g)
	f := &Field{grid: g, lattice: l, square: sq, cells: cells, altitude: altitude,
		veils: &veils, mapped: m}
	f.walls()
	return f
}

// walled are the cells walled round a field reads: entered across the stretches they share
// with their neighbours alone
type walledGrid interface{ Walled(c cell.ID) bool }

// walls finds what of f's grid is walled round
func (f *Field) walls() {
	f.roomed, _ = grid.RoomedOf(f.grid)
	switch {
	case f.mapped != nil:
		f.walled = f.mapped
	case f.roomed != nil:
		f.walled = f.roomed
	}
}

// Fork is the same ground read through cells and altitude of another goroutine, with scratch of
// its own.
func (f *Field) Fork(cells *terrain.Read, altitude func(c cell.ID) float32) *Field {
	fork := &Field{grid: f.grid, lattice: f.lattice, square: f.square, cells: cells,
		altitude: altitude, veils: f.veils, mapped: f.mapped}
	fork.walls()
	return fork
}

// Version and Changes are the cells' counts: the cover's copies are kept by them.
func (f *Field) Version() uint64 { return f.cells.Version() }
func (f *Field) Changes() uint64 { return f.cells.Changes() }

// Walk is the cover of the board along a ray, the Cover contract: every cell whose kind has a
// Veil that dims an observer on blockers, in order, with the stretch of the ray inside it, its
// band (±Inf for a kind of no Height) and τ = 1 − Veil.
func (f *Field) Walk(
	origin, dir geom.Vec,
	length float32,
	blockers world.Layers,
	visit func(near, far, bottom, top, tau float32) bool,
) {
	if f.square != nil {
		f.walkSquare(origin, dir, length, blockers, visit)
		return
	}
	f.walkSteps(origin, dir, length, blockers, visit)
}

func (f *Field) covers(c cell.ID, blockers world.Layers) (bottom, top, tau float32, ok bool) {
	i, ok := f.cells.Ordinal(c)
	if !ok {
		return 0, 0, 0, false
	}
	v := &(*f.veils)[i]
	if !v.ok || !v.veils.Meets(blockers) {
		return 0, 0, 0, false
	}
	return v.bottom, v.top, v.tau, true
}

type veil struct {
	bottom, top, tau float32
	veils            world.Layers
	ok               bool
}

// Veil reads c's cover anew, the cell changed; on the goroutine writing the cells.
func (f *Field) Veil(c cell.ID) {
	i, ok := f.cells.Ordinal(c)
	if !ok {
		return
	}
	v := &(*f.veils)[i]
	k := f.cells.KindOf(c)
	if k == nil || k.Veil <= 0 {
		*v = veil{}
		return
	}
	*v = veil{
		bottom: f32.Inf(-1),
		top:    f32.Inf(1),
		tau:    1 - min(k.Veil, 1),
		veils:  world.Layers(k.Veils),
		ok:     true,
	}
	// a veil of no height stands at every height, as a wall of none does
	if k.Height > 0 {
		v.bottom = f.altitude(c)
		v.top = v.bottom + k.Height
	}
}

// Veils reads every cell's cover anew, all of them changed; on the goroutine writing the cells.
func (f *Field) Veils() { f.grid.EachCell(f.Veil) }

// the walk sums t cell after cell, so in float64
func (f *Field) walkSquare(
	origin, dir geom.Vec,
	length float32,
	blockers world.Layers,
	visit func(near, far, bottom, top, tau float32) bool,
) {
	sq := f.square
	size := float64(sq.CellSize)
	if size == 0 {
		return
	}
	ox, oy, end := float64(origin.X), float64(origin.Y), float64(length)
	cx, cy := int64(math.Floor(ox/size)), int64(math.Floor(oy/size))
	sx, nx, dx := ddaAxis(ox, float64(dir.X), cx, size)
	sy, ny, dy := ddaAxis(oy, float64(dir.Y), cy, size)
	for t := 0.0; t < end; {
		exit := min(nx, ny, end)
		if c, ok := sq.Fold(cx, cy); ok {
			if bottom, top, tau, ok := f.covers(c, blockers); ok &&
				!visit(float32(t), float32(exit), bottom, top, tau) {
				return
			}
		}
		if nx < ny {
			cx, t, nx = cx+sx, nx, nx+dx
		} else {
			cy, t, ny = cy+sy, ny, ny+dy
		}
	}
}

func ddaAxis(o, d float64, c int64, size float64) (step int64, next, delta float64) {
	switch {
	case d > 0:
		return 1, (float64(c+1)*size - o) / d, size / d
	case d < 0:
		return -1, (float64(c)*size - o) / d, -size / d
	}
	return 0, math.Inf(1), math.Inf(1)
}

func (f *Field) walkSteps(
	origin, dir geom.Vec,
	length float32,
	blockers world.Layers,
	visit func(near, far, bottom, top, tau float32) bool,
) {
	w, h := f.grid.CellBounds()
	step := float64(min(w, h)) / 4
	if step <= 0 {
		return
	}
	var cur cell.ID
	have, start := false, float32(0)
	emit := func(end float32) bool {
		if !have {
			return true
		}
		bottom, top, tau, ok := f.covers(cur, blockers)
		return !ok || visit(start, end, bottom, top, tau)
	}
	ox, oy, end := float64(origin.X), float64(origin.Y), float64(length)
	for t := 0.0; ; t = min(t+step, end) {
		at := geom.NewVec(float32(ox+float64(dir.X)*t), float32(oy+float64(dir.Y)*t))
		c, ok := f.grid.CellAt(at)
		if !ok || !have || c != cur {
			if !emit(float32(t)) {
				return
			}
			cur, have, start = c, ok, float32(t)
		}
		if t >= end {
			emit(length)
			return
		}
	}
}

// Solid is the solid ground of the board round box, an entity's on layers spanning band, the
// collision.Field contract: every cell that stops it, a wall's not where box fits through its gap,
// and every raised deck's slab over its step, as boxes. A side is open where the neighbour across
// it does not stop the entity; on a wrapping square grid the boxes lie in box's frame.
func (f *Field) Solid(
	layers world.Layers,
	band collision.Band,
	box geom.AABB,
	visit func(collide.FieldBox) bool,
) {
	sq := f.square
	body := sizeOf(box)
	if sq == nil {
		f.solidCells(layers, band, box, body, visit)
		return
	}
	size := float32(sq.CellSize)
	if size == 0 {
		return
	}
	x0, y0 := int64(f32.Floor(box.TopLeft.X/size)), int64(f32.Floor(box.TopLeft.Y/size))
	x1, y1 := int64(f32.Ceil(box.BottomRight.X/size)), int64(f32.Ceil(box.BottomRight.Y/size))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c, ok := f.square.Fold(x, y)
			if !ok || !f.stops(c, layers, band, body) {
				continue
			}
			var open collide.Sides
			for _, n := range [4]struct {
				dx, dy int64
				side   collide.Sides
			}{{-1, 0, collide.Left}, {1, 0, collide.Right}, {0, -1, collide.Top}, {0, 1,
				collide.Bottom}} {
				nc, ok := f.square.Fold(x+n.dx, y+n.dy)
				if !ok || !f.stops(nc, layers, band, body) {
					open |= n.side
				}
			}
			fb := collide.FieldBox{
				Box:  geom.NewAABBAt(geom.NewVec(float32(x)*size, float32(y)*size), size, size),
				Cell: uint64(c),
				Open: open,
			}
			if !visit(fb) {
				return
			}
		}
	}
}

// Walls are the railings and the slabs of the decks running as bands round box, and the walls of
// what lies sunk under it, for an entity on layers spanning band, the collision.Field contract.
// A deck's ends are free where the bridge ends or a head takes over.
func (f *Field) Walls(layers world.Layers, band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	if f.mapped != nil {
		on := true
		f.storeyWalls(layers, band, box, func(w collide.FieldWall) bool {
			on = visit(w)
			return on
		})
		if on {
			f.walledCells(band, box, visit)
		}
		return
	}
	if !f.cells.Banded() && !f.cells.Rooms() {
		return
	}
	if f.roomed != nil && !f.walledCells(band, box, visit) {
		return
	}
	f.seen = f.seen[:0]
	if sq := f.square; sq != nil {
		size := float32(sq.CellSize)
		x0 := int64(f32.Floor(box.TopLeft.X / size))
		y0 := int64(f32.Floor(box.TopLeft.Y / size))
		x1 := int64(f32.Ceil(box.BottomRight.X / size))
		y1 := int64(f32.Ceil(box.BottomRight.Y / size))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c, ok := sq.Fold(x, y)
				m := geom.NewVec((float32(x)+0.5)*size, (float32(y)+0.5)*size)
				if ok && !f.wallsOf(c, m, layers, band, visit) {
					return
				}
			}
		}
		return
	}
	done := false
	f.grid.CellsUnder(box, func(c cell.ID) {
		// a room hung on the lattice is walled round its outline
		if f.roomed != nil && f.roomed.Hung(c) {
			return
		}
		done = done || !f.wallsOf(c, f.grid.CellCenter(c), layers, band, visit)
	})
}

func (f *Field) wallsOf(c cell.ID, m geom.Vec, layers world.Layers, band collision.Band,
	visit func(collide.FieldWall) bool) bool {
	if f.cells.Rooms() && !f.rooms(c, m, band, visit) {
		return false
	}
	f.decks = f.cells.Bands(c, f.decks[:0])
	for _, d := range f.decks {
		at := storey{cell: d.Cell, k: d.Built.Floor.Storey}
		if slices.Contains(f.seen, at) {
			continue
		}
		f.seen = append(f.seen, at)
		fl, top := d.Built.Floor, f.altitude(d.Cell)+d.Built.Floor.Height
		mid := geom.NewVec(m.X+d.Off.X, m.Y+d.Off.Y)
		if fl.Room() {
			if !f.bore(d.Cell, fl, mid, band, visit) {
				return false
			}
			continue
		}
		a, b, freeA, freeB, ok := f.cells.Ends(d.Cell, fl, mid)
		if !ok {
			continue
		}
		open := ends(freeA, freeB)
		if fl.Height > 0 && fl.Thickness > 0 &&
			(collision.Band{Bottom: top - fl.Thickness, Top: top}).Meets(band.Above()) {
			slab := collide.FieldWall{
				A:    a,
				B:    b,
				Half: fl.Width / 2,
				Cell: uint64(d.Cell),
				Open: open,
			}
			if !visit(slab) {
				return false
			}
		}
		r := d.Built.Rail
		railing := collision.Band{Bottom: top, Top: top + r.Height}
		if r.Keeps == 0 || !world.Layers(r.Keeps).Meets(layers) ||
			r.Height > 0 && !railing.Meets(band) {
			continue
		}
		half := terrain.RailHalf(f.grid.CellSpan())
		nx, ny := b.Y-a.Y, a.X-b.X
		l := f32.Hypot(nx, ny)
		nx, ny = nx/l*fl.Width/2, ny/l*fl.Width/2
		for _, side := range [2]float32{-1, 1} {
			w := collide.FieldWall{
				A:    geom.NewVec(a.X+side*nx, a.Y+side*ny),
				B:    geom.NewVec(b.X+side*nx, b.Y+side*ny),
				Half: half,
				Cell: uint64(d.Cell),
				Open: open,
			}
			if !visit(w) {
				return false
			}
		}
	}
	return true
}

// a hex's side is its step over √3
const sqrt3 = 1.7320508

// roomOf is the room over the floor fl of c, from its floor up to its roof
func (f *Field) roomOf(c cell.ID, fl cell.Floor) collision.Band {
	floor := f.altitude(c) + fl.Height
	return collision.Band{Bottom: floor, Top: floor + fl.Clear}
}

// bore visits the walls either side of the band fl of c with a room, its middle at mid, for a
// body in its room; where it turns, along each of its links from behind the middle out to the
// cell's edge, less what would stand across the other, so the turn is closed outside and open
// inside
func (f *Field) bore(c cell.ID, fl cell.Floor, mid geom.Vec, band collision.Band,
	visit func(collide.FieldWall) bool) bool {
	if !f.roomOf(c, fl).Meets(band) {
		return true
	}
	half := terrain.RailHalf(f.grid.CellSpan())
	off := fl.Width/2 + half
	if a, b, _, _, ok := f.cells.Ends(c, fl, mid); ok {
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		nx, ny := (a.Y-b.Y)/l*off, (b.X-a.X)/l*off
		for _, side := range [2]float32{-1, 1} {
			w := collide.FieldWall{
				A:    geom.NewVec(a.X+side*nx, a.Y+side*ny),
				B:    geom.NewVec(b.X+side*nx, b.Y+side*ny),
				Half: half,
				Cell: uint64(c),
			}
			if !visit(w) {
				return false
			}
		}
		return true
	}
	if f.lattice == nil {
		return true
	}
	for i := range f.lattice.Directions() {
		if !fl.Links.Has(i) {
			continue
		}
		s := f.lattice.Step(i)
		l := f32.Hypot(s.X, s.Y)
		u := geom.NewVec(s.X/l, s.Y/l)
		for _, side := range [2]float32{-1, 1} {
			from := geom.NewVec(mid.X-side*u.Y*off, mid.Y+side*u.X*off)
			// what is left of the wall, in two pieces at most
			spans := [2][2]float32{{-off, l / 2}, {1, 0}}
			for j := range f.lattice.Directions() {
				if j == i || !fl.Links.Has(j) {
					continue
				}
				sj := f.lattice.Step(j)
				lj := f32.Hypot(sj.X, sj.Y)
				v := geom.NewVec(sj.X/lj, sj.Y/lj)
				lo, hi := within(geom.NewVec(from.X-mid.X, from.Y-mid.Y), u, v, off)
				if lo >= hi {
					continue
				}
				whole := spans[0]
				spans[0] = [2]float32{whole[0], min(whole[1], lo)}
				spans[1] = [2]float32{max(whole[0], hi), whole[1]}
			}
			for _, sp := range spans {
				if sp[1]-sp[0] <= f32.Eps(l) {
					continue
				}
				w := collide.FieldWall{
					A:    geom.NewVec(from.X+u.X*sp[0], from.Y+u.Y*sp[0]),
					B:    geom.NewVec(from.X+u.X*sp[1], from.Y+u.Y*sp[1]),
					Half: half,
					Cell: uint64(c),
				}
				if !visit(w) {
					return false
				}
			}
		}
	}
	return true
}

// within is the stretch of the line from p along u lying strictly inside the strip running
// from the origin along v, half wide either side; lo past hi for none
func within(p, u, v geom.Vec, half float32) (lo, hi float32) {
	lo, hi = f32.Inf(-1), f32.Inf(1)
	slack := f32.Eps(half)
	for _, k := range [3][2]float32{
		{p.X*v.X + p.Y*v.Y - slack, u.X*v.X + u.Y*v.Y},
		{half - slack - (p.X*v.Y - p.Y*v.X), -(u.X*v.Y - u.Y*v.X)},
		{half - slack + (p.X*v.Y - p.Y*v.X), u.X*v.Y - u.Y*v.X},
	} {
		// k[0] + s·k[1] > 0
		switch {
		case k[1] > 0:
			lo = max(lo, -k[0]/k[1])
		case k[1] < 0:
			hi = min(hi, -k[0]/k[1])
		case k[0] <= 0:
			return 1, 0
		}
	}
	return lo, hi
}

// rooms visits the walls of the rooms of whole cells on c, its middle at m, for a body at the
// height of one's room: along every edge but where its links lead on into its storey, a band of
// its storey coming in through it leaving its width of door, or a standing room's own door, its
// own open door its width where it leads out
func (f *Field) rooms(c cell.ID, m geom.Vec, band collision.Band,
	visit func(collide.FieldWall) bool) bool {
	if f.lattice == nil {
		return true
	}
	b := f.cells.Built(c)
	rail := terrain.RailHalf(f.grid.CellSpan())
	for k := range uint8(cell.Storeys) {
		fl := *b.Storey(k)
		if !fl.Room() || fl.Width > 0 || !f.roomOf(c, fl).Meets(band) {
			continue
		}
		// a standing room's walls are built inside its cells, where its house draws them, so a
		// box meets one only over the cell that hands it; a dug room's are the rock outside
		half, off := rail, rail
		if fl.Standing {
			if fl.Walls > 0 {
				half = fl.Walls / 2
			}
			off = -half
		}
		for i := range f.lattice.Directions() {
			if f.lattice.Corner(i) {
				continue
			}
			door, jambs := float32(0), false
			if n, ok := f.grid.Toward(c, i); ok {
				nb := f.cells.Built(n)
				nf := *nb.Storey(k)
				switch {
				case nf.Room() && nf.Width == 0 && fl.Links.Has(i):
					continue
				case nf.Width > 0 && nf.Links.Has(f.lattice.Opposite(i)) && fl.Links.Has(i) &&
					fl.Door.Width > 0 && fl.Standing:
					// a landing before a house's door: the door as wide as it is
					door, jambs = fl.Door.Width/2, true
				case nf.Room() && nf.Width > 0 && nf.Links.Has(f.lattice.Opposite(i)):
					door = nf.Width/2 + rail
				case nf.Allows == 0 && fl.Links.Has(i) && fl.Door.Width > 0 && fl.Standing:
					door, jambs = fl.Door.Width/2, true
				case nf.Allows == 0 && fl.Links.Has(i) && fl.Door.Width > 0:
					door = fl.Door.Width/2 + rail
				}
			}
			s := f.lattice.Step(i)
			l := f32.Hypot(s.X, s.Y)
			u := geom.NewVec(s.X/l, s.Y/l)
			long := l / 2
			if f.square == nil {
				long = l / (2 * sqrt3)
			}
			at := geom.NewVec(m.X+u.X*(l/2+off), m.Y+u.Y*(l/2+off))
			spans := [2][2]float32{{-long, long}, {1, 0}}
			if door > 0 {
				spans = [2][2]float32{{-long, -door}, {door, long}}
			}
			for j, sp := range spans {
				if sp[1]-sp[0] <= f32.Eps(l) {
					continue
				}
				w := collide.FieldWall{
					A:    geom.NewVec(at.X-u.Y*sp[0], at.Y+u.X*sp[0]),
					B:    geom.NewVec(at.X-u.Y*sp[1], at.Y+u.X*sp[1]),
					Half: half,
					Cell: uint64(c),
				}
				// a body clipping a jamb slides on past its end into the door
				if jambs {
					w.Open = [2]collide.Ends{collide.EndB, collide.EndA}[j]
				}
				if !visit(w) {
					return false
				}
			}
		}
	}
	return true
}

func ends(freeA, freeB bool) collide.Ends {
	var e collide.Ends
	if freeA {
		e |= collide.EndA
	}
	if freeB {
		e |= collide.EndB
	}
	return e
}

// Overhang is how much of box, an entity's on layers, as area, lies over ground that does not take
// it, a deck or a wall's gap box fits through taking it: the collision.Field contract, a push never
// makes it more. Off the board is none of it.
func (f *Field) Overhang(layers world.Layers, box geom.AABB) float32 {
	sq := f.square
	if sq == nil {
		return f.overhangCells(layers, box)
	}
	size := float32(sq.CellSize)
	if size == 0 {
		return 0
	}
	var area float32
	x0, y0 := int64(f32.Floor(box.TopLeft.X/size)), int64(f32.Floor(box.TopLeft.Y/size))
	x1, y1 := int64(f32.Ceil(box.BottomRight.X/size)), int64(f32.Ceil(box.BottomRight.Y/size))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if c, ok := f.square.Fold(x, y); ok {
				at := geom.NewVec(float32(x)*size, float32(y)*size)
				m := geom.NewVec(at.X+size/2, at.Y+size/2)
				area += f.bare(c, m, layers, box, geom.NewAABBAt(at, size, size))
			}
		}
	}
	return area
}

func (f *Field) overhangCells(layers world.Layers, box geom.AABB) float32 {
	var area float32
	f.grid.CellsUnder(box, func(c cell.ID) {
		m := f.grid.CellCenter(c)
		f.boxes = f.grid.CellBoxes(c, f.boxes[:0])
		for _, cb := range f.boxes {
			area += f.bare(c, m, layers, box, cb)
		}
	})
	return area
}

func (f *Field) bare(c cell.ID, m geom.Vec, layers world.Layers, box, cb geom.AABB) float32 {
	r, ok := meet(box, cb)
	k := f.cells.KindOf(c)
	if !ok || k == nil {
		return 0
	}
	b := f.cells.Built(c)
	allows, keeps := k.Allows, b.Wall.Keeps
	if b.Floor.Width == 0 {
		allows |= b.Floor.Allows
	}
	// whoever is over a room standing on the cell is in the room
	for s := range uint8(cell.Storeys) {
		if fl := b.Storey(s); fl.Room() && fl.Standing && fl.Width == 0 {
			allows |= fl.Allows
		}
	}
	if keeps != 0 && through(b.Wall.Gap, sizeOf(box), collision.Everywhere) {
		keeps = 0
	}
	if admits(allows&^keeps, layers) {
		return 0
	}
	area := (r.BottomRight.X - r.TopLeft.X) * (r.BottomRight.Y - r.TopLeft.Y)
	if !f.cells.Banded() {
		return area
	}
	f.decks = f.cells.Bands(c, f.decks[:0])
	for _, d := range f.decks {
		if admits(d.Built.Floor.Allows&^keeps, layers) {
			area -= f.cells.BandArea(d.Built.Floor, geom.NewVec(m.X+d.Off.X, m.Y+d.Off.Y), r)
		}
	}
	return max(area, 0)
}

// no layers: an entity on every plane
func admits(allows cell.Domain, layers world.Layers) bool {
	return allows&cell.Domain(layers) != 0 || layers == 0 && allows != 0
}

func meet(a, b geom.AABB) (geom.AABB, bool) {
	tl := geom.NewVec(max(a.TopLeft.X, b.TopLeft.X), max(a.TopLeft.Y, b.TopLeft.Y))
	br := geom.NewVec(min(a.BottomRight.X, b.BottomRight.X), min(a.BottomRight.Y, b.BottomRight.Y))
	return geom.NewAABB(tl, br), br.X > tl.X && br.Y > tl.Y
}

func overlap(a, b geom.AABB) float32 {
	w := min(a.BottomRight.X, b.BottomRight.X) - max(a.TopLeft.X, b.TopLeft.X)
	h := min(a.BottomRight.Y, b.BottomRight.Y) - max(a.TopLeft.Y, b.TopLeft.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func (f *Field) solidCells(layers world.Layers, band collision.Band, box geom.AABB, body geom.Vec,
	visit func(collide.FieldBox) bool) {
	const all = collide.Left | collide.Right | collide.Top | collide.Bottom
	done := false
	f.grid.CellsUnder(box, func(c cell.ID) {
		if done || !f.stops(c, layers, band, body) {
			return
		}
		f.boxes = f.grid.CellBoxes(c, f.boxes[:0])
		for _, cb := range f.boxes {
			if !visit(collide.FieldBox{Box: cb, Cell: uint64(c), Open: all}) {
				done = true
				return
			}
		}
	})
}

// body is the size of the entity's box
func (f *Field) stops(c cell.ID, layers world.Layers, band collision.Band, body geom.Vec) bool {
	k := f.cells.KindOf(c)
	// under a room standing on the cell its foundation stands in place of the ground's kind
	housed := f.cells.Housed() && f.housed(c)
	if solidFor(k, layers) && !housed &&
		f.underDecks(c, f.solidBand(c, k.Height)).Meets(band) {
		return true
	}
	if housed && f.footed(c, band) {
		return true
	}
	b := f.cells.Built(c)
	keeps := world.Layers(b.Wall.Keeps)
	if keeps != 0 && keeps.Meets(layers) && f.solidBand(c, b.Wall.Height).Meets(band) &&
		!through(b.Wall.Gap, body, band) {
		return true
	}
	fl := b.Floor
	if fl.Thickness <= 0 || fl.Height <= 0 || fl.Width > 0 {
		return false
	}
	deck := f.altitude(c) + fl.Height
	return collision.Band{Bottom: deck - fl.Thickness, Top: deck}.Meets(band.Above())
}

// housed says whether a room of whole cells stands on c's ground
func (f *Field) housed(c cell.ID) bool {
	b := f.cells.Built(c)
	for k := range uint8(cell.Storeys) {
		if fl := b.Storey(k); fl.Room() && fl.Standing && fl.Width == 0 {
			return true
		}
	}
	return false
}

// footed says whether c stands a room on the ground whose foundation, from below up to its floor,
// a body on band meets over its step
func (f *Field) footed(c cell.ID, band collision.Band) bool {
	b := f.cells.Built(c)
	// up to its lowest room alone: a room over another, come onto by a flight, stands on it
	floor := f32.Inf(1)
	for k := range uint8(cell.Storeys) {
		if fl := b.Storey(k); fl.Room() && fl.Standing && fl.Width == 0 {
			floor = min(floor, f.altitude(c)+fl.Height)
		}
	}
	return !f32.IsInf(floor, 1) &&
		(collision.Band{Bottom: f32.Inf(-1), Top: floor}).Meets(band.Above())
}

// underDecks is the solid band of c's ground no higher than the underside of the lowest deck
// raised over it: what stands on the ground stops nobody crossing on a bridge over it
func (f *Field) underDecks(c cell.ID, solid collision.Band) collision.Band {
	if !f.cells.Banded() {
		return solid
	}
	f.decks = f.cells.Bands(c, f.decks[:0])
	for _, d := range f.decks {
		if fl := d.Built.Floor; fl.Height > 0 {
			solid.Top = min(solid.Top, f.altitude(d.Cell)+fl.Height-fl.Thickness)
		}
	}
	return solid
}

// from below up, so nothing passes under a wall on a slope; a wall of no height stands at every
// height
func (f *Field) solidBand(c cell.ID, height float32) collision.Band {
	if height <= 0 {
		return collision.Everywhere
	}
	return collision.Band{Bottom: f32.Inf(-1), Top: f.altitude(c) + height}
}

func solidFor(k *cell.Kind, layers world.Layers) bool {
	return k != nil && k.Solid && world.Layers(^uint8(k.Allows)).Meets(layers)
}

// through says whether a body of size spanning band passes through gap as navigation lets it: no
// step's width across it is less than its narrower side, and a body of no height fits any
func through(gap cell.Gap, size geom.Vec, band collision.Band) bool {
	switch {
	case gap.Width <= 0 || min(size.X, size.Y) > gap.Width:
		return false
	case gap.Height <= 0 || f32.IsInf(band.Top, 1) || f32.IsInf(band.Bottom, -1):
		return true
	}
	return band.Top-band.Bottom-f32.Eps(band.Top) <= gap.Height
}

// the size of box less what float32 rounds off where it lies: a body as wide as a gap fits it
func sizeOf(box geom.AABB) geom.Vec {
	slack := f32.Eps(max(f32.Abs(box.TopLeft.X), f32.Abs(box.TopLeft.Y),
		f32.Abs(box.BottomRight.X), f32.Abs(box.BottomRight.Y)))
	return geom.NewVec(box.BottomRight.X-box.TopLeft.X-slack,
		box.BottomRight.Y-box.TopLeft.Y-slack)
}
