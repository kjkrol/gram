package board

import (
	"encoding/binary"
	"hash/fnv"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/internal/field"
	"github.com/kjkrol/gram/plugins/board/internal/terrain"
	"github.com/kjkrol/uid"
)

// board is a Grid and its terrain, written through its BoardWrite on the game's goroutine and read
// through a BoardRead on any, a BoardRead to a goroutine
type board struct {
	grid.Grid
	// the grid as a map laid it: its steps' slopes are its own; nil for a lattice
	mapped grid.Mapped
	// the grid as a lattice with rooms hung on it; nil for any other
	roomed grid.Roomed
	// who holds the cells, the plugin's, where a unit's level is read by its hold
	occupancy cell.OccupancyRead

	cells   *terrain.Cells
	field   *field.Field // the main read's
	mapping Map
	read    BoardRead
	write   BoardWrite
	drawn   *drawn
}

// NewBoard is a board over g with no plugin, every cell of the zero kind until it is set: what
// reads it and what writes it.
func NewBoard(g grid.Grid) (*BoardRead, *BoardWrite) {
	b := newBoard(g)
	return &b.read, &b.write
}

func newBoard(g grid.Grid) *board {
	b := &board{Grid: g, cells: terrain.New(g)}
	b.mapped, _ = grid.MappedOf(g)
	b.roomed, _ = grid.RoomedOf(g)
	b.read = BoardRead{Grid: g, b: b, cells: b.cells.Read()}
	b.cells.Edge = b.read.edge
	b.write.b = b
	b.drawn = newDrawn(b)
	b.mapping = newSimpleMap(b.drawnBoard())
	b.field = field.New(g, b.read.cells, b.read.altitude)
	b.read.cover = b.field
	b.cells.Notify(b.field.Veil, b.field.Veils)
	return b
}

// hung reports whether c is a number past a lattice's, a room hung there or one kept free
func (b *board) hung(c cell.ID) bool { return b.roomed != nil && b.roomed.Hung(c) }

// drawnBoard is the board as the frame drawn reads it.
func (b *board) drawnBoard() drawnBoard { return drawnBoard{Grid: b.Grid, d: b.drawn} }

// BoardRead reads a board, its grid and its terrain, on one goroutine at a time: the main one's
// through the board's own queries, a Fork's through queries of its own.
type BoardRead struct {
	grid.Grid

	b     *board
	cells *terrain.Read
	cover *field.Field

	// the level an entity holds a cell on, found by a method bound once
	holding func(uid.UID64, cell.Domain, cell.Level)
	holder  uid.UID64
	heldOn  cell.Level
	heldBy  bool

	// where one stands on a level of a cell its flights cover the middle of, as worked out
	// since the cells' version standsFor
	stands    map[standAt]stand
	standsFor uint64
	// what of a level of a cell is reached by whoever reaches so far from its middle, as worked
	// out since standsFor too
	reaches map[reachAt]reach
}

var _ cell.Terrain = (*BoardRead)(nil)

// Fork reads the same board through queries and scratch of its own, for another goroutine.
func (r *BoardRead) Fork() *BoardRead {
	f := &BoardRead{Grid: r.Grid, b: r.b, cells: r.cells.Fork()}
	f.cover = r.b.field.Fork(f.cells, f.altitude)
	return f
}

// Shape is the board's grid's shape when it is one of grid.DefaultGrids; false for any other.
func (r *BoardRead) Shape() (grid.Shape, bool) { return grid.ShapeOf(r.Grid) }

// Lattice is the board's grid as a lattice, its cells in columns and rows sharing their
// directions; false for a grid of a map's own cells.
func (r *BoardRead) Lattice() (grid.Lattice, bool) { return grid.LatticeOf(r.Grid) }

// Roomed is the board's grid as a lattice with rooms hung on it; false for any other.
func (r *BoardRead) Roomed() (grid.Roomed, bool) {
	m, ok := r.Grid.(grid.Roomed)
	return m, ok
}

// Mapped is the board's grid as a map laid it, its cells a level's own; false for a lattice.
func (r *BoardRead) Mapped() (grid.Mapped, bool) {
	m, ok := r.Grid.(grid.Mapped)
	return m, ok
}

// Ordinal is c's slot in a table of one per cell.
func (r *BoardRead) Ordinal(c cell.ID) (int, bool) { return r.cells.Ordinal(c) }

// CellEntity is the entity of cell c; false off the board or before the ECS is set up.
func (r *BoardRead) CellEntity(c cell.ID) (uid.UID64, bool) { return r.cells.Entity(c) }

// Kind is c's terrain kind as whoever crosses it meets it, its Way and what is built over it
// included; off the board, the zero kind admitting nobody.
func (r *BoardRead) Kind(c cell.ID) cell.Kind { return r.cells.Kind(c) }

// KindAt is c's kind on level; Kind on a cell of one level.
func (r *BoardRead) KindAt(c cell.ID, level cell.Level) cell.Kind {
	return r.cells.KindAt(c, level)
}

// KindFor is c's kind at p, a point in c, on the level of whoever has its feet at feet and steps
// reach high: a deck over p within reach, else what lies under.
func (r *BoardRead) KindFor(c cell.ID, p geom.Vec, feet, reach float32) cell.Kind {
	return r.cells.KindFor(c, p, feet, reach, r.altitude)
}

// CellFor is the cell whoever stands at p with its feet at feet and steps reach high is on: the
// cell of the highest deck over p within reach, else the cell under p. Feet at +Inf stand on any
// deck.
func (r *BoardRead) CellFor(p geom.Vec, feet, reach float32) (cell.ID, bool) {
	return r.cells.CellFor(p, feet, reach, r.altitude)
}

// LevelFor is CellFor and the level whoever stands there stands on.
func (r *BoardRead) LevelFor(p geom.Vec, feet, reach float32) (c cell.ID, level cell.Level,
	ok bool) {
	return r.cells.LevelFor(p, feet, reach, r.altitude)
}

// LevelHeld is LevelFor for entity holding the cell held: over a map's own cells it keeps to a
// ground it holds while the ground takes its feet, as the board's keep does, but in a walled
// cell and on one a game's floor is laid over.
func (r *BoardRead) LevelHeld(p geom.Vec, feet, reach float32, entity uid.UID64,
	held cell.ID) (cell.ID, cell.Level, bool) {
	r.holder, r.heldBy = entity, false
	if r.b.occupancy != nil {
		if r.holding == nil {
			r.holding = r.isHolding
		}
		r.b.occupancy.Holders(held, r.holding)
	}
	c, level, _, ok := r.footing(p, feet, reach, held, r.heldOn, r.heldBy)
	return c, level, ok
}

func (r *BoardRead) isHolding(e uid.UID64, _ cell.Domain, level cell.Level) {
	if e == r.holder {
		r.heldBy, r.heldOn = true, level
	}
}

func (r *BoardRead) footing(p geom.Vec, feet, reach float32, held cell.ID, on cell.Level,
	holding bool) (c cell.ID, level cell.Level, raised, ok bool) {
	h := terrain.Held{Cell: held, Level: on, Known: holding}
	if heights := r.b.mapping.Heights(); holding && heights != nil {
		h.Ground = heights.At(p)
	} else {
		h.Known = false
	}
	if c, level, ok = r.cells.LevelHeld(p, feet, reach, r.altitude, h); !ok {
		return c, cell.OnGround, false, false
	}
	return c, level, r.built(c).Levelled(), true
}

// DecksOver calls visit with every Floor over p and the cell it is built on, a neighbour's band
// reaching over p too.
func (r *BoardRead) DecksOver(p geom.Vec, visit func(c cell.ID, f cell.Floor)) {
	c, ok := r.CellAt(p)
	if !ok {
		return
	}
	r.cells.DecksOver(c, p, func(d terrain.Deck) bool {
		visit(d.Cell, d.Built.Floor)
		return true
	})
}

// DecksAt is DecksOver telling each floor's height at p too: a storey of a map's own cells at
// its ways' there, any other floor at its cell's level and its Height over it.
func (r *BoardRead) DecksAt(p geom.Vec, visit func(c cell.ID, f cell.Floor, height float32)) {
	c, ok := r.CellAt(p)
	if !ok {
		return
	}
	r.cells.DecksOver(c, p, func(d terrain.Deck) bool {
		height := d.Top
		if !d.Told {
			height = r.altitude(d.Cell) + d.Built.Floor.Height
		}
		visit(d.Cell, d.Built.Floor, height)
		return true
	})
}

// FloorDip is how far under its middle the band f of c, raised or sunk, lies at its lowest
// edge: it climbs evenly on to the floors and the ground its links name.
func (r *BoardRead) FloorDip(c cell.ID, f cell.Floor) float32 {
	return r.cells.Dip(f, c, r.altitude)
}

// Storeyed reports whether a floor gives any cell of the board a level beside its ground.
func (r *BoardRead) Storeyed() bool { return r.cells.Storeyed() }

// Rooms reports whether a floor of the board has a room over it, dug or standing.
func (r *BoardRead) Rooms() bool { return r.cells.Rooms() }

// Dug reports whether a room is dug under the ground of any cell of the board.
func (r *BoardRead) Dug() bool { return r.cells.Dug() }

// Housed reports whether a room stands on the ground of any cell of the board.
func (r *BoardRead) Housed() bool { return r.cells.Housed() }

// Stairs reports whether a floor of any cell of the board is come onto by a flight of steps
// (cell.Stair).
func (r *BoardRead) Stairs() bool { return r.cells.Flights() }

// Stair is the flight of steps c's floor of storey s is come onto by, the level of c it climbs
// from (cell.Built.Below) and how high its foot and its head lie; false where none is.
func (r *BoardRead) Stair(c cell.ID, s uint8) (st cell.Stair, under cell.Level, foot,
	head float32, ok bool) {
	f := r.cells.Flight(c, s)
	if f == nil {
		return st, cell.OnGround, 0, 0, false
	}
	b := r.built(c)
	under = b.Below(s)
	foot, head = r.flightEnds(c, f, b, s, under)
	return *f, under, foot, head, true
}

// Doorway is where the room making c's level l opens by its way-th link into the room beside it
// (cell.Doorways), its ends; false where it tells none.
func (r *BoardRead) Doorway(c cell.ID, l cell.Level, way int) (a, b geom.Vec, ok bool) {
	if l < cell.OnDeck || !r.cells.Doorways() {
		return a, b, false
	}
	return r.cells.Doorway(c, uint8(l-cell.OnDeck), way)
}

// flightEnds are how high the foot and the head of st, the flight onto b's storey s of c from
// its level under, lie: at the ground under the foot, or the floors' own heights there
func (r *BoardRead) flightEnds(c cell.ID, st *cell.Stair, b *cell.Built, s uint8,
	under cell.Level) (foot, head float32) {
	m := r.CellCenter(c)
	level := r.altitude(c)
	fp, hp := st.Line[0], st.Line[st.Points-1]
	fp.X, fp.Y, hp.X, hp.Y = fp.X+m.X, fp.Y+m.Y, hp.X+m.X, hp.Y+m.Y
	sf := surfaces{r}
	f := b.Storey(s)
	head = sf.graded(c, *f, hp, level+f.Height)
	if under != cell.OnGround {
		u := b.Storey(uint8(under - cell.OnDeck))
		return sf.graded(c, *u, fp, level+u.Height), head
	}
	if h := r.b.mapping.Heights(); h != nil {
		return h.At(fp), head
	}
	return level, head
}

// OnStair is the flight of steps whoever has its feet at feet and steps reach high stands on at
// p, the highest it stands on: its cell, the storey it leads onto, how far along its line p lies
// and how high the flight is there; false where it stands on none.
func (r *BoardRead) OnStair(p geom.Vec, feet, reach float32) (c cell.ID, s uint8, along,
	height float32, ok bool) {
	if !r.cells.Flights() {
		return 0, 0, 0, 0, false
	}
	c, in := r.CellAt(p)
	if !in {
		return 0, 0, 0, 0, false
	}
	over, on := r.cells.FlightsOver(c, p)
	height = f32.Inf(-1)
	for k := range uint8(cell.Storeys) {
		if on&(1<<k) == 0 {
			continue
		}
		st, under, foot, head, _ := r.Stair(c, k)
		h := r.stairAt(c, &st, under, foot, head, p, over[k])
		if f32.Abs(h-feet) <= reach+reachSlack && h > height {
			s, along, height, ok = k, over[k], h, true
		}
	}
	return c, s, along, height, ok
}

// stairAt is how high st, the flight of c from its level under, its foot at foot and its head
// at head, lies at p, along along its line: evenly up its line but over its landings, from the
// ground under its foot's edge abreast of p where it climbs from the ground, so whoever steps
// off its foot aside meets the ground as high as it stood
func (r *BoardRead) stairAt(c cell.ID, st *cell.Stair, under cell.Level, foot, head float32,
	p geom.Vec, along float32) float32 {
	if h := r.b.mapping.Heights(); under == cell.OnGround && h != nil {
		m := r.CellCenter(c)
		fp, w := st.Line[0], st.Way(0)
		fp.X, fp.Y = fp.X+m.X, fp.Y+m.Y
		n := geom.NewVec(-w.Y, w.X)
		half := st.Width / 2
		across := min(max((p.X-fp.X)*n.X+(p.Y-fp.Y)*n.Y, -half), half)
		foot = h.At(geom.NewVec(fp.X+n.X*across, fp.Y+n.Y*across))
	}
	return foot + (head-foot)*st.Climbed(along)/st.Climb()
}

// reachSlack is how far past the reach of its step whoever stands on a flight of steps may have
// its feet, the rounding of heights to the centimetre
const reachSlack = 1e-2

// climb is the slope whoever at p, its feet at feet and stepping reach high, meets going the way
// dir on the flight of steps it stands on: rising up its line, falling down it; false where it
// stands on none
func (r *BoardRead) climb(p geom.Vec, feet, reach float32, dir geom.Vec) (float64, bool) {
	c, s, along, _, ok := r.OnStair(p, feet, reach)
	if !ok {
		return 0, false
	}
	st, _, foot, head, _ := r.Stair(c, s)
	if st.Landed(along) {
		return 0, true
	}
	slope := float64((head - foot) / st.Climb())
	if way := st.Way(along); way.X*dir.X+way.Y*dir.Y < 0 {
		slope = -slope
	}
	return slope, true
}

// NearDeck reports whether a Floor lies over any of the cell under p.
func (r *BoardRead) NearDeck(p geom.Vec) bool {
	c, ok := r.CellAt(p)
	return ok && r.cells.NearDeck(c)
}

// NarrowestDeck is how wide the narrowest Floor running as a band is; 0 for none.
func (r *BoardRead) NarrowestDeck() float32 { return r.cells.Narrowest() }

// ThinnestDeck is how thick the thinnest raised band's slab is; 0 for none.
func (r *BoardRead) ThinnestDeck() float32 { return r.cells.Thinnest() }

// LeadsOut reports whether c's Floor runs out towards its neighbour n; through a corner only
// along a link.
func (r *BoardRead) LeadsOut(c, n cell.ID) bool { return r.cells.LeadsOut(c, n) }

// LeadsOutOn is LeadsOut of the floor making c's level.
func (r *BoardRead) LeadsOutOn(c, n cell.ID, level cell.Level) bool {
	return r.cells.LeadsOutOn(c, n, level)
}

// Lane is how wide a body may be across the step from from to its neighbour to in d where a
// deck's band runs along it on level; +Inf where no band narrows the step. The railings keeping
// d off are taken off the band's width.
func (r *BoardRead) Lane(from, to cell.ID, d cell.Domain, level cell.Level) float32 {
	return r.cells.Lane(from, to, d, level)
}

// Fenced reports whether a railing keeping d off stands across the step from from to its
// neighbour to on level.
func (r *BoardRead) Fenced(from, to cell.ID, d cell.Domain, level cell.Level) bool {
	return r.cells.Fenced(from, to, d, level)
}

// Railed reports whether a railing keeping d off runs along c's own band on level: a band
// running on through c, a head carrying none.
func (r *BoardRead) Railed(c cell.ID, d cell.Domain, level cell.Level) bool {
	return r.cells.Railed(c, d, level)
}

// Limited reports whether a floor's Load or a wall's Gap limits whom a cell takes anywhere on the
// board.
func (r *BoardRead) Limited() bool { return r.cells.Limited() }

// Limits are what c limits a body moving in d by beyond its kind on level:
// the Load of the floor carrying it where its ground would not, and the Gap of the wall keeping d
// off; zero where nothing does.
func (r *BoardRead) Limits(c cell.ID, d cell.Domain, level cell.Level) (load float32,
	gap cell.Gap) {
	return r.cells.Limits(c, d, level)
}

// Built is what the entities standing on c build over it as of the board's last step; none off
// the board.
func (r *BoardRead) Built(c cell.ID) cell.Built { return r.cells.Built(c) }

// built is Built read in place, never to be written through
func (r *BoardRead) built(c cell.ID) *cell.Built {
	if b := r.cells.BuiltOf(c); b != nil {
		return b
	}
	return &terrain.NoBuilt
}

// Bare is c's kind bare of what runs across it, a way or a bridge: the ground a step beside them
// crosses; off the board, the zero kind.
func (r *BoardRead) Bare(c cell.ID) cell.Kind { return r.cells.Bare(c) }

// States are the markers of the effects on c now.
func (r *BoardRead) States(c cell.ID) tag.Tags[effect.States] { return r.cells.States(c) }

// Way is what runs across c; the zero Way off the board or where nothing does.
func (r *BoardRead) Way(c cell.ID) cell.Way { return r.cells.Way(c) }

// Along reports whether a way or a Floor's band runs from from to its neighbour to, so a step
// between them goes along it rather than over the ground beside it.
func (r *BoardRead) Along(from, to cell.ID) bool {
	out, ok := grid.Link(r.Grid, from, to)
	if !ok {
		return false
	}
	back, _ := grid.Link(r.Grid, to, from)
	if r.Way(from).Links&out != 0 || r.Way(to).Links&back != 0 {
		return true
	}
	f, t := r.Built(from), r.Built(to)
	for k := range uint8(cell.Storeys) {
		if f, t := f.Storey(k), t.Storey(k); f.Allows != 0 && f.Links&out != 0 ||
			t.Allows != 0 && t.Links&back != 0 {
			return true
		}
	}
	return false
}

// CellVersion counts the changes to c alone; it only grows.
func (r *BoardRead) CellVersion(c cell.ID) uint64 { return r.cells.CellVersion(c) }

// Changes counts the changes to the board's cells: while it stays as it was, no cell has changed.
func (r *BoardRead) Changes() uint64 { return r.cells.Changes() }

// Version counts the changes to the terrain; it starts over with a load.
func (r *BoardRead) Version() uint64 { return r.cells.Version() }

// Passage counts the changes to what a step over the cells reads (who a cell admits and at what
// pace, its way, what is built over it, its heights): while it stays as it was, no cell's
// passage changed. It only grows.
func (r *BoardRead) Passage() uint64 { return r.cells.Passage() }

// CellPassage is the Passage at which c's passage last changed; it only grows.
func (r *BoardRead) CellPassage(c cell.ID) uint64 { return r.cells.CellPassage(c) }

// CellFingerprint is a number of what a step over c reads of it, its passage and the height
// under its middle, the same on every run for the same cell whatever ground is drawn round the
// cameras: a file kept of what was worked out over the board, a hierarchy of its routes, is
// good where its cells match.
func (r *BoardRead) CellFingerprint(c cell.ID) uint64 {
	f := r.cells.CellFingerprint(c)
	heights := r.Map().Heights()
	if heights == nil {
		return f
	}
	var buf [12]byte
	binary.LittleEndian.PutUint64(buf[:], f)
	binary.LittleEndian.PutUint32(buf[8:], math.Float32bits(r.middleHeight(heights, c)))
	h := fnv.New64a()
	h.Write(buf[:])
	return h.Sum64()
}

// middleHeight is the height under c's middle a step reads: over a map's own cells the level's
// own, not the ground drawn there, which is read finer near a camera
func (r *BoardRead) middleHeight(heights ground.Heights, c cell.ID) float32 {
	if r.b.mapped != nil {
		return r.b.mapped.HeightOf(c)
	}
	return heights.At(r.CellCenter(c))
}

// rise is how steep the step from from onto to's level is: the ground's, or where a floor
// raised or sunk carries the step, the floors' own heights over the run between the cells'
// middles. A step onto the ground is a floor's where from's floor runs on to to: off a deck
// onto its head.
func (r *BoardRead) rise(from, to cell.ID, level cell.Level) float64 {
	if !r.cells.Storeyed() {
		return r.groundRise(from, to)
	}
	off := r.built(from)
	// the ground of a room or a porch hung on a lattice is the ground under it, no floor's
	if level == cell.OnGround && (!off.Levelled() || r.b.hung(from) || r.b.hung(to)) {
		return r.groundRise(from, to)
	}
	onto := r.built(to)
	f := onto.On(level)
	g := off.On(level)
	if level == cell.OnGround {
		// the floor from carries, if it leads to to
		g = cell.Floor{}
		if way, ok := grid.Link(r.Grid, from, to); ok {
			for s := range uint8(cell.Storeys) {
				if h := off.Storey(s); h.Level() != cell.OnGround && h.Links&way != 0 {
					g = *h
				}
			}
		}
		if g == (cell.Floor{}) {
			return r.groundRise(from, to)
		}
	} else if f == (cell.Floor{}) {
		return r.groundRise(from, to)
	}
	low, high := r.altitude(from), r.altitude(to)
	a, b := r.CellCenter(from), r.CellCenter(to)
	run := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	if run == 0 {
		return 0
	}
	return float64(high+f.Height-low-g.Height) / run
}

// groundRise is how steep the ground's step from from to to is: the Map's, but over a map's own
// cells in relief the grid's at the step's steeper leg, whose ground the relief is (the rise
// over the whole walk between two middles hides an embankment within one of them)
func (r *BoardRead) groundRise(from, to cell.ID) float64 {
	if r.b.hung(from) || r.b.hung(to) {
		return 0
	}
	if r.b.mapped != nil && r.b.mapping.Heights() != nil {
		return float64(r.b.mapped.Rise(from, to))
	}
	return r.b.mapping.Rise(from, to)
}

// ledRise is how steep the step from from to to is for whoever stands on on of from: along
// its floor where that runs on, off it onto the ground where it ends, and from the ground onto
// a floor that begins there, a bridge's deck or a tunnel's, as a route leads.
func (r *BoardRead) ledRise(from, to cell.ID, on cell.Level) float64 {
	if !r.cells.Storeyed() {
		return r.groundRise(from, to)
	}
	onto := r.built(to)
	if on != cell.OnGround {
		if onto.On(on) == (cell.Floor{}) {
			on = cell.OnGround
		}
		return r.rise(from, to, on)
	}
	off := r.built(from)
	if back, ok := grid.Link(r.Grid, to, from); ok {
		for s := range uint8(cell.Storeys) {
			if h := onto.Storey(s); h.Level() != cell.OnGround && h.Links&back != 0 &&
				off.Storey(s).Level() == cell.OnGround {
				return r.rise(from, to, h.Level())
			}
		}
	}
	return r.rise(from, to, cell.OnGround)
}

// Map is what the board is drawn and priced by, its cells' kinds read through r: the plugin's,
// or the simple map on a board no plugin runs.
func (r *BoardRead) Map() MapRead { return readMap{r} }

// altitude is c's ground's level, whatever stands on it: none of a room hung, whose floors
// stand as high as they are
func (r *BoardRead) altitude(c cell.ID) float32 {
	if r.b.hung(c) {
		return 0
	}
	_, level := r.b.mapping.Top(c, 0)
	return level
}

// surfaces is where whoever moves over the board stands, the ground or a deck, read through r
type surfaces struct{ r *BoardRead }

var _ ground.Surfaces = surfaces{}

func (s surfaces) Surface(p geom.Vec, d cell.Domain, feet, step float32) (floor, ceiling float32) {
	if h := s.r.b.mapping.Heights(); h != nil {
		floor = h.At(p)
	}
	ceiling = f32.Inf(1)
	if d == 0 {
		d = cell.Land
	}
	room := f32.Inf(-1)
	c, ok := s.r.CellAt(p)
	if !ok {
		return floor, ceiling
	}
	// over a flight of steps the floor it leads onto is open, and so is the roof of a room it
	// climbs out of
	var holes, opens uint8
	stair := f32.Inf(-1)
	cut, cutRoof := f32.Inf(1), f32.Inf(1)
	if s.r.cells.Flights() {
		stair, holes, opens = s.stairs(c, p, d, feet, step)
	}
	s.r.cells.DecksOver(c, p, func(dk terrain.Deck) bool {
		dc, f := dk.Cell, dk.Built.Floor
		walled := true
		deck := dk.Top
		if !dk.Told {
			deck = s.graded(dc, f, p, s.r.altitude(dc)+f.Height)
		}
		if holes != 0 && dc == c && !dk.Told {
			if holes&(1<<f.Storey) != 0 {
				// no floor, but the roof of the room whoever climbs comes up into
				if roof := deck + f.Clear; f.Room() && !f32.IsInf(stair, -1) && feet < roof {
					ceiling = min(ceiling, roof)
				}
				return true
			}
			walled = opens&(1<<f.Storey) == 0
		}
		if f.Room() {
			// whoever has its feet in a room stands on its floor, whatever the ground does
			if roof := deck + f.Clear; f.Allows&d != 0 && deck <= feet+step && feet < roof &&
				deck > room {
				room = deck
				if walled {
					ceiling = min(ceiling, roof)
				}
			}
			// the ground under a room standing on it is cut: whoever is left on it, the room laid
			// round it, stands on the lowest floor
			if f.Standing && f.Width == 0 && f.Allows&d != 0 && dc == c && !dk.Told &&
				feet < deck && deck < cut {
				cut, cutRoof = deck, deck+f.Clear
			}
			return true
		}
		if f.Allows&d != 0 && deck <= feet+step {
			floor = max(floor, deck)
		}
		if under := deck - f.Thickness; f.Thickness > 0 && under > feet {
			ceiling = min(ceiling, under)
		}
		return true
	})
	switch {
	case !f32.IsInf(room, -1):
		floor = room
	case !f32.IsInf(cut, 1) && floor < cut && f32.IsInf(stair, -1):
		floor, ceiling = cut, min(ceiling, cutRoof)
	}
	return max(floor, stair), ceiling
}

// stairs is the highest of c's flights of steps whoever moving in d with its feet at feet and
// stepping step high stands on at p, -Inf for none; the storeys whose flights p lies on, a bit a
// storey, and the storeys they climb from, a bit a storey
func (s surfaces) stairs(c cell.ID, p geom.Vec, d cell.Domain, feet,
	step float32) (stair float32, holes, opens uint8) {
	stair = f32.Inf(-1)
	over, on := s.r.cells.FlightsOver(c, p)
	if on == 0 {
		return stair, 0, 0
	}
	b := s.r.built(c)
	for k := range uint8(cell.Storeys) {
		if on&(1<<k) == 0 {
			continue
		}
		st := s.r.cells.Flight(c, k)
		under := b.Below(k)
		foot, head := s.r.flightEnds(c, st, b, k, under)
		if h := s.r.stairAt(c, st, under, foot, head, p, over[k]); b.Storey(k).Allows&d != 0 &&
			h <= feet+step {
			stair = max(stair, h)
		}
		holes |= 1 << k
		if under != cell.OnGround {
			opens |= 1 << (under - cell.OnDeck)
		}
	}
	return stair, holes, opens
}

// graded is how high the band f of c, raised or sunk, its floor at level at c's middle, lies at
// p: on the way out to each neighbour its links name it runs to the mean of the two floors at
// their edge, and to the ground of a neighbour it comes out on, so a tunnel and a bridge climb
// evenly from piece to piece and meet the ground at their ends
func (s surfaces) graded(c cell.ID, f cell.Floor, p geom.Vec, level float32) float32 {
	if f.Height == 0 || f.Width <= 0 || f.Links == 0 {
		return level
	}
	r := s.r
	m := r.CellCenter(c)
	q := geom.NewVec(p.X-m.X, p.Y-m.Y)
	for way := range r.Degree(c) {
		if !f.Links.Has(way) {
			continue
		}
		st := r.StepOf(c, way)
		l := f32.Hypot(st.X, st.Y)
		along := (q.X*st.X + q.Y*st.Y) / l
		if along <= 0 {
			continue
		}
		n, ok := r.Toward(c, way)
		if !ok {
			return level
		}
		nb := r.built(n)
		// at its end it comes out on the ground before it, or onto a floor there: a room's lies
		// at its cell's level where its threshold does
		edge := r.edge(c, n)
		if nf := nb.Storey(f.Storey); (nf.Height != 0 || nf.Room()) && nf.Sunk() == f.Sunk() {
			edge = (level + r.altitude(n) + nf.Height) / 2
		}
		return level + (edge-level)*min(2*along/l, 1)
	}
	return level
}

// edge is how high the ground lies where a band of c comes out on it towards its neighbour n:
// at the middle of the edge or the corner between them, n's level on a board without heights
func (r *BoardRead) edge(c, n cell.ID) float32 {
	h := r.b.mapping.Heights()
	if h == nil {
		return r.altitude(n)
	}
	a, b := r.CellCenter(c), r.CellCenter(n)
	if span := 2 * r.CellSpan(); f32.Abs(b.X-a.X) > span || f32.Abs(b.Y-a.Y) > span {
		return r.altitude(n) // across the world's seam
	}
	return h.At(geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2))
}

// BoardWrite writes a board's terrain, on the game's goroutine.
type BoardWrite struct{ b *board }

// Set assigns c's terrain kind, taking effect immediately.
func (w *BoardWrite) Set(c cell.ID, kind cell.Kind) { w.b.cells.Set(c, kind) }

// SetAll resets every cell's terrain kind to kind.
func (w *BoardWrite) SetAll(kind cell.Kind) { w.b.cells.SetAll(kind) }

// SetWay lays w across c, the zero Way taking what ran there away; it takes effect immediately.
func (w *BoardWrite) SetWay(c cell.ID, way cell.Way) { w.b.cells.SetWay(c, way) }

// Touch counts a change to c made beyond the board, its heights shaped by a topography.
func (w *BoardWrite) Touch(c cell.ID) { w.b.cells.Touch(c) }
