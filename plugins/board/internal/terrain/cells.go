package terrain

import (
	"encoding/binary"
	"hash/fnv"
	"hash/maphash"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/uid"
)

// Cells is a board's cells' terrain: its seed until the ECS is set up, then the cells' entities,
// with the counts of changes to them. Not safe for concurrent use.
type Cells struct {
	// Edge, where set, is how high the ground lies where a band of c comes out on it towards
	// its neighbour n; else n's level.
	Edge      func(c, n cell.ID) float32
	grid      grid.Grid
	lattice   grid.Lattice // the grid's directions shared by its cells, nil for a map's own
	mapped    grid.Mapped  // a map's own cells, whose storeys it tells; nil for a lattice
	roomed    grid.Roomed  // a lattice rooms hang on, nil for any other grid
	square    uint64       // a square grid's cell count; 0 for any other grid
	seed      *cell.TerrainMap
	store     *store // nil before Setup
	version   uint64
	stamps    []uint64 // by ordinal: the count of changes when the cell last changed
	changes   uint64
	everyone  uint64   // the count when every cell last changed at once
	passage   []uint64 // by ordinal: the hash of the cell's passage as it last counted
	passed    []uint64 // by ordinal: the count of passages when the cell's last changed
	passages  uint64
	allPassed uint64 // the count when every cell's passage last changed at once
	hashing   maphash.Seed
	built     int // a board of none seeks none
	railed    int
	bands     int
	rooms     int // the floors with a room over them
	dug       int // the rooms dug under the ground
	housed    int // the rooms standing on the ground
	storeyed  int // the floors raised, sunk or roomed: the levels beside the ground
	narrowest float32
	thinnest  float32
	reached   []bool // by ordinal: a neighbour's band reaches into the cell
	limits    []bool // by ordinal: a floor's Load or a wall's Gap limits whom the cell takes
	limited   []int  // the ordinals limits holds true
	bridges   Bridges
	fresh     bool // made afresh, not found after a load
	outline   []geom.Vec
	standing  *builtSystem
	read      Read
	forks     []*Read
	changed   func(c cell.ID) // after c changed
	all       func()          // after every cell changed

	// the floors come onto by a flight of steps, a board of none reading no flight; by ordinal,
	// 1 + where flights holds the cell's flights, 0 for none, made with the first; the flights
	// by storey of the cells flightAt names, and those cells in flights' order
	stairs      int
	flightAt    []int32
	flights     [][cell.Storeys]cell.Stair
	flightCells []cell.ID
	// the rooms telling the doorways they open by, kept as the flights are
	doored    int
	doorAt    []int32
	doors     [][cell.Storeys]cell.Doorways
	doorCells []cell.ID
}

// New is the terrain of g's cells, every one of the zero kind until it is set.
func New(g grid.Grid) *Cells {
	n := g.CellCount()
	t := &Cells{grid: g, seed: cell.NewTerrainMap(), stamps: make([]uint64, n),
		passage: make([]uint64, n), passed: make([]uint64, n), hashing: maphash.MakeSeed()}
	t.read.t = t
	t.lattice, _ = grid.LatticeOf(g)
	t.mapped, _ = grid.MappedOf(g)
	t.roomed, _ = grid.RoomedOf(g)
	// a square grid's numbers are its ordinals, and so are those of the rooms hung on one
	if _, ok := grids.SquareOf(g); ok {
		t.square = uint64(g.CellCount())
	}
	bare := maphash.Comparable(t.hashing, passage{})
	for i := range t.passage {
		t.passage[i] = bare
	}
	return t
}

// System makes an entity for every cell at Setup, each with what roster asks of template, or finds
// those a save brought back. It counts the changes effects make to them.
func (t *Cells) System(roster *kind.Roster, template *kind.Template,
	mattering func() tag.Tags[effect.States]) goke.System {
	return &entitySystem{cells: t, roster: roster, template: template, mattering: mattering}
}

// Notify has changed called after a cell changes, all after every cell does at once.
func (t *Cells) Notify(changed func(c cell.ID), all func()) { t.changed, t.all = changed, all }

// hung reports whether c is a number past a lattice's, a room hung there or one kept free
func (t *Cells) hung(c cell.ID) bool { return t.roomed != nil && t.roomed.Hung(c) }

// Made reports whether the cells are entities yet.
func (t *Cells) Made() bool { return t.store != nil }

// Ordinal is the grid's, straight from the id on a square grid.
func (t *Cells) Ordinal(c cell.ID) (int, bool) {
	if t.square != 0 {
		return int(c), uint64(c) < t.square
	}
	return t.grid.Ordinal(c)
}

// Entity is c's entity; false off the board or before the cells are made.
func (r *Read) Entity(c cell.ID) (uid.UID64, bool) {
	t := r.t
	i, ok := t.Ordinal(c)
	if !ok || r.store == nil {
		return 0, false
	}
	return r.store.ids[i], true
}

// Kind is c's kind as whoever crosses it meets it: the ground's under its Way and what is built
// over it; off the board, the zero kind.
func (r *Read) Kind(c cell.ID) cell.Kind {
	t := r.t
	if r.store == nil {
		return t.seed.Ways[c].Over(t.seed.Kind(c))
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return cell.Kind{}
	}
	k := r.store.wayOf(i).Over(r.store.groundOf(i).Kind)
	if t.built > 0 {
		if b := r.store.builtOf(i); b != nil {
			k = b.Over(k)
		}
	}
	return k
}

// KindAt is c's kind on level where a raised Floor gives it more than one; on a cell of one
// level, Kind.
func (r *Read) KindAt(c cell.ID, on cell.Level) cell.Kind {
	t := r.t
	b := r.builtIn(c)
	if !b.Levelled() {
		return r.Kind(c)
	}
	i, _ := t.Ordinal(c)
	return level(r.store.wayOf(i).Over(r.store.groundOf(i).Kind), b, on)
}

// KindFor is c's kind at p for whoever stands with its feet at feet and steps reach high: a Floor
// over p within its reach, else the ground under the decks. ground gives a cell's level.
func (r *Read) KindFor(c cell.ID, p geom.Vec, feet, reach float32,
	ground func(cell.ID) float32) cell.Kind {
	k, _ := r.KindOn(c, p, feet, reach, ground)
	return k
}

// KindOn is KindFor and the level the kind is on: OnDeck where a raised Floor over p is within
// reach.
func (r *Read) KindOn(c cell.ID, p geom.Vec, feet, reach float32,
	ground func(cell.ID) float32) (cell.Kind, cell.Level) {
	t := r.t
	if r.store == nil {
		return t.seed.Ways[c].Over(t.seed.Kind(c)), cell.OnGround
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return cell.Kind{}, cell.OnGround
	}
	k := r.store.wayOf(i).Over(r.store.groundOf(i).Kind)
	if t.built == 0 {
		return k, cell.OnGround
	}
	b := r.store.builtOf(i)
	switch {
	case t.mapped != nil && b == nil:
		// a storey over p is another cell's
		b = &NoBuilt
	case b == nil:
		return k, cell.OnGround
	case t.mapped == nil && b.Floor.Allows|b.More[0].Allows|b.More[1].Allows == 0 &&
		(t.bands == 0 || !t.reached[i]):
		return b.Over(k), cell.OnGround
	}
	// the ground beside the floors: a floor lying on it counts where p is on it
	kind, on, top := cell.Built{Wall: b.Wall, Rail: b.Rail}.Over(k), cell.OnGround, f32.Inf(-1)
	if housed(b) {
		kind = closed(kind)
	}
	r.DecksOver(c, p, func(d Deck) bool {
		f := d.Built.Floor
		h, ok := r.stoodOn(d, feet, reach, ground)
		if !ok || h <= top {
			return true
		}
		top = h
		if built := (cell.Built{Floor: f, Wall: b.Wall}); f.Level() != cell.OnGround &&
			(ground != nil || f.Room()) {
			kind, on = levelled(k, built), f.Level()
		} else {
			kind, on = built.Over(k), cell.OnGround
		}
		return true
	})
	return kind, on
}

// CellFor is the cell whoever stands at p with its feet at feet and steps reach high is on: the
// highest Floor over p within its reach, else the cell under p. ground gives a cell's level.
func (r *Read) CellFor(p geom.Vec, feet, reach float32,
	ground func(cell.ID) float32) (cell.ID, bool) {
	c, _, ok := r.LevelFor(p, feet, reach, ground)
	return c, ok
}

// LevelFor is CellFor and the level whoever stands there stands on.
func (r *Read) LevelFor(p geom.Vec, feet, reach float32,
	ground func(cell.ID) float32) (cell.ID, cell.Level, bool) {
	return r.LevelHeld(p, feet, reach, ground, Held{})
}

// Held is the cell and the level whoever is asked about holds, and how high the ground under it
// lies, where it is known: on a map's own cells it keeps to the ground while the ground and a
// storey of the map's there both take its feet.
type Held struct {
	Cell   cell.ID
	Level  cell.Level
	Ground float32
	Known  bool
}

// LevelHeld is LevelFor for whoever holds held: on a map's own cells, of the storeys taking its
// feet within a step of the highest, the one whose way it stands nearest, but the ground it
// holds while that takes its feet too, on a cell no floor of a game's is laid over.
func (r *Read) LevelHeld(p geom.Vec, feet, reach float32, ground func(cell.ID) float32,
	held Held) (cell.ID, cell.Level, bool) {
	t := r.t
	c, ok := t.grid.CellAt(p)
	if !ok || t.built == 0 || r.store == nil {
		return c, cell.OnGround, ok
	}
	if t.mapped != nil {
		// a walled cell's ground is shut, whatever ground was held coming in, and a floor laid
		// over a cell, a landing come up to by steps, takes whoever stands on it
		if held.Known && held.Level == cell.OnGround && !t.mapped.Walled(c) &&
			f32.Abs(feet-held.Ground) <= reach && !r.laidOver(c) {
			return c, cell.OnGround, true
		}
		return r.mappedLevel(c, p, feet, reach, ground)
	}
	best, top, on := c, f32.Inf(-1), cell.OnGround
	r.DecksOver(c, p, func(d Deck) bool {
		f := d.Built.Floor
		if h, ok := r.stoodOn(d, feet, reach, ground); ok && h > top {
			best, top, on = d.Cell, h, levelOf(f)
		}
		return true
	})
	if f32.IsInf(top, -1) && ground != nil {
		// the ground under a room standing on it is cut: whoever is left on it, the room laid
		// round it, is in the room of its lowest floor, which the board's surface lifts it onto
		low := f32.Inf(1)
		r.DecksOver(c, p, func(d Deck) bool {
			f := d.Built.Floor
			if h := ground(c) + f.Height; d.Cell == c && !d.Told && f.Standing && f.Room() &&
				f.Width == 0 && feet < h && h < low {
				low, on = h, levelOf(f)
			}
			return true
		})
	}
	return best, on, true
}

// laidOver reports whether c, a map's own cell, has a floor of a game's laid over it, one the
// map tells none of
func (r *Read) laidOver(c cell.ID) bool {
	i, ok := r.t.Ordinal(c)
	if !ok {
		return false
	}
	b := r.store.builtOf(i)
	if b == nil {
		return false
	}
	for k := range uint8(cell.Storeys) {
		if b.Storey(k).Allows != 0 && !r.t.told(c, k) {
			return true
		}
	}
	return false
}

// mappedLevel is the level whoever stands at p in c is on over a map's own cells: of the floors
// taking its feet, those within a step of the highest, the one whose way it stands nearest; in
// a walled cell none of whose floors takes them, its room
func (r *Read) mappedLevel(c cell.ID, p geom.Vec, feet, reach float32,
	ground func(cell.ID) float32) (cell.ID, cell.Level, bool) {
	var found [cell.Levels * 4]Deck
	var tops [cell.Levels * 4]float32
	n, top := 0, f32.Inf(-1)
	r.DecksOver(c, p, func(d Deck) bool {
		if h, ok := r.stoodOn(d, feet, reach, ground); ok && n < len(found) {
			found[n], tops[n] = d, h
			n++
			top = max(top, h)
		}
		return true
	})
	best, near, on := c, f32.Inf(1), cell.OnGround
	for k := range n {
		d := found[k]
		off := d.Near
		if !d.Told {
			off = 0 // a floor of its own cell's whole
		}
		if tops[k] >= top-reach && off < near {
			best, near, on = d.Cell, off, levelOf(d.Built.Floor)
		}
	}
	if n == 0 && r.t.mapped.Walled(c) {
		// a walled cell's ground is shut: picked by its roof, its room is meant
		r.DecksOver(c, p, func(d Deck) bool {
			if f := d.Built.Floor; !d.Told && f.Standing && f.Room() {
				on = levelOf(f)
				return false
			}
			return true
		})
	}
	return best, on, true
}

// stoodOn is how high d's floor lies and whether whoever has its feet at feet and steps reach
// high stands on it: a floor with a room where its feet are in the room, a pick from above in a
// room standing on the ground alone, a raised floor within its reach, as low as it runs at its
// edges, a floor lying on the ground whatever its feet; a map's storey at its way's height
func (r *Read) stoodOn(d Deck, feet, reach float32,
	ground func(cell.ID) float32) (h float32, ok bool) {
	f, c := d.Built.Floor, d.Cell
	h = f.Height
	if ground != nil {
		h += ground(c)
	}
	if d.Told {
		h = d.Top
	}
	switch {
	case f.Room() && f32.IsInf(feet, 1):
		return h, f.Standing
	case f.Room():
		dip := float32(0)
		if ground != nil && !d.Told {
			dip = r.Dip(f, c, ground)
		}
		return h, feet >= h-reach-dip && feet < h+f.Clear
	case ground == nil:
		return h, !f.Sunk()
	case f.Height > 0 && d.Told:
		return h, feet >= h-reach
	case f.Height > 0:
		return h, feet >= h-reach || feet >= h-reach-r.Dip(f, c, ground)
	}
	return h, true
}

// housed reports whether a room standing on the ground is built over b's cell: none stands on
// its ground, under the room's floor or cut away
func housed(b *cell.Built) bool {
	return b.Floor.Standing || b.More[0].Standing || b.More[1].Standing
}

// closed is k admitting nobody
func closed(k cell.Kind) cell.Kind {
	k.Allows = 0
	return k
}

// Dip is how far under its middle the band f of c, raised or sunk, lies at its lowest edge: on
// the way to each neighbour its links name it runs to the mean of the two floors, or to the
// ground it comes out on. ground gives a cell's level.
func (r *Read) Dip(f cell.Floor, c cell.ID, ground func(cell.ID) float32) float32 {
	// a map's storey is told its height where it is asked, a porch's band before a door hung
	// on a lattice lies level
	if f.Height == 0 || f.Width <= 0 || f.Links == 0 || r.t.mapped != nil || r.t.hung(c) {
		return 0
	}
	g := r.t.grid
	level := ground(c) + f.Height
	dip := float32(0)
	for way := range g.Directions() {
		if !f.Links.Has(way) {
			continue
		}
		n, ok := g.Toward(c, way)
		if !ok {
			continue
		}
		nb := r.builtIn(n)
		var edge float32
		switch nf := nb.Storey(f.Storey); {
		case nf.Height != 0 && nf.Sunk() == f.Sunk():
			edge = (level + ground(n) + nf.Height) / 2
		case r.t.Edge != nil:
			edge = r.t.Edge(c, n)
		default:
			edge = ground(n)
		}
		dip = max(dip, level-edge)
	}
	return dip
}

// level is k as whoever crosses b's cell on l meets it: on the ground with the floors lying on
// it alone, on a storey with its floor
func level(k cell.Kind, b *cell.Built, l cell.Level) cell.Kind {
	if l == cell.OnGround {
		on := cell.Built{Wall: b.Wall, Rail: b.Rail}
		if b.Floor.Level() == cell.OnGround {
			on.Floor = b.Floor
		}
		if housed(b) {
			return closed(on.Over(k))
		}
		return on.Over(k)
	}
	return levelled(k, cell.Built{Floor: b.On(l), Wall: b.Wall})
}

// levelled is k on b's floor, raised or sunk: a room keeps out of the cell's wall, which stands
// on its ground
func levelled(k cell.Kind, b cell.Built) cell.Kind {
	floor := b.Floor
	b.Floor = cell.Floor{}
	if floor.Room() {
		b.Wall = cell.Wall{}
	}
	on := cell.Kind{Name: k.Name, Pace: k.Pace, SpriteID: k.SpriteID}
	if floor.Pace > 0 {
		on.Pace = floor.Pace
	} else {
		on.Paces = k.Paces
	}
	on.Allows, on.Graded = floor.Allows, floor.Graded
	return b.Over(on)
}

// Standing calls each with every entity standing on c (cell.On); none before the cells are made.
func (t *Cells) Standing(c cell.ID, each func(uid.UID64)) {
	if t.standing != nil {
		t.standing.standing(c, each)
	}
}

// Built is what the entities standing on c build over it; none off the board or before the cells
// are made.
func (r *Read) Built(c cell.ID) cell.Built {
	if b := r.BuiltOf(c); b != nil {
		return *b
	}
	return cell.Built{}
}

// BuiltOf is Built read in place, never to be written through: nil where nothing is built.
func (r *Read) BuiltOf(c cell.ID) *cell.Built {
	t := r.t
	if t.built == 0 || r.store == nil {
		return nil
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return nil
	}
	return r.store.builtOf(i)
}

// builtIn is BuiltOf, nothing built where it is nil
func (r *Read) builtIn(c cell.ID) *cell.Built {
	if b := r.BuiltOf(c); b != nil {
		return b
	}
	return &NoBuilt
}

// NoBuilt is nothing built, read where a cell has nothing over it, never written.
var NoBuilt cell.Built

// Bare is c's ground kind, bare of what runs across it — a way, a bridge — with what else is built
// over it; off the board, the zero kind.
func (r *Read) Bare(c cell.ID) cell.Kind {
	k := r.KindOf(c)
	if k == nil {
		return cell.Kind{}
	}
	b := r.Built(c)
	if b.Floor.Graded {
		b.Floor = cell.Floor{} // a bridge runs across as a way does, the ground beside it bare
	}
	return b.Over(*k)
}

// KindOf is c's ground kind without the copy, nil off the board; good until the cells change.
func (r *Read) KindOf(c cell.ID) *cell.Kind {
	t := r.t
	if r.store == nil {
		k := t.seed.Kind(c)
		return &k
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return nil
	}
	return &r.store.groundOf(i).Kind
}

// Set assigns c's ground kind.
func (t *Cells) Set(c cell.ID, kind cell.Kind) {
	if t.store == nil {
		before := t.seed.Version()
		if t.seed.Set(c, kind); t.seed.Version() != before {
			t.touch(c)
			t.version++
		}
		return
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return
	}
	if g := t.store.groundOf(i); g.Kind != kind {
		g.Kind = kind
		t.touch(c)
		t.version++
	}
}

// SetAll assigns kind to every cell's ground.
func (t *Cells) SetAll(kind cell.Kind) {
	if t.store == nil {
		t.seed.SetAll(kind)
	} else {
		t.store.setAll(kind)
		t.version++
	}
	// the numbers kept for rooms hung on a lattice, none hung there yet, are no ground anyone
	// stands on
	if r := t.roomed; r != nil {
		r.EachCell(func(c cell.ID) {
			i, ok := t.Ordinal(c)
			if _, room := r.Anchor(c); !ok || !r.Hung(c) || room {
				return
			}
			if t.store == nil {
				t.seed.Set(c, cell.Kind{})
			} else {
				t.store.groundOf(i).Kind = cell.Kind{}
			}
		})
	}
	t.touchAll()
}

// Way is what runs across c; the zero Way off the board or where nothing does.
func (r *Read) Way(c cell.ID) cell.Way {
	t := r.t
	if r.store == nil {
		return t.seed.Ways[c]
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return cell.Way{}
	}
	return *r.store.wayOf(i)
}

// SetWay lays w across c, the zero Way taking what ran there away.
func (t *Cells) SetWay(c cell.ID, w cell.Way) {
	if t.store == nil {
		before := t.seed.Version()
		if t.seed.SetWay(c, w); t.seed.Version() != before {
			t.touch(c)
			t.version++
		}
		return
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return
	}
	if p := t.store.wayOf(i); *p != w {
		*p = w
		t.touch(c)
		t.version++
	}
}

// States are the markers of the effects on c now; none before the cells are made.
func (r *Read) States(c cell.ID) tag.Tags[effect.States] {
	t := r.t
	if r.store == nil {
		return 0
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return 0
	}
	return r.store.statesOf(i)
}

// Cast has c play roles for good; only the seed takes them, before the cells are made.
func (t *Cells) Cast(c cell.ID, roles tag.Tags[cond.Roles]) {
	if t.store != nil {
		panic("board: a cell's roles are given in the Layout, before the cells are made")
	}
	t.seed.Cast(c, roles)
}

// Label calls c as l says for good; only the seed takes it, before the cells are made.
func (t *Cells) Label(c cell.ID, l ceremony.Label) {
	if t.store != nil {
		panic("board: a cell's name and group are given in the Layout, before the cells are made")
	}
	t.seed.Label(c, l)
}

// CellVersion counts the changes to c; it only grows, and changes to other cells leave it as it is.
func (t *Cells) CellVersion(c cell.ID) uint64 {
	i, ok := t.Ordinal(c)
	if !ok || i >= len(t.stamps) {
		return t.everyone
	}
	return max(t.stamps[i], t.everyone)
}

// Changes counts the changes to the cells, one at a time or all at once.
func (t *Cells) Changes() uint64 { return t.changes }

// Version counts the changes to the terrain, written or by an effect; it starts over with a load.
func (t *Cells) Version() uint64 {
	if t.store == nil {
		return t.version + t.seed.Version()
	}
	return t.version
}

// CellPassage is the Passage at which c's passage last changed; it only grows, and changes to
// other cells leave it as it is.
func (t *Cells) CellPassage(c cell.ID) uint64 {
	i, ok := t.Ordinal(c)
	if !ok || i >= len(t.passed) {
		return t.allPassed
	}
	return max(t.passed[i], t.allPassed)
}

// Passage counts the changes to what a step over the cells reads, one cell at a time or all at
// once: while it stays as it was, no cell's passage changed. It only grows.
func (t *Cells) Passage() uint64 { return t.passages }

// CellFingerprint is a number of what a step over c reads of it, the same on every run for the
// same cell.
func (r *Read) CellFingerprint(c cell.ID) uint64 { return r.t.CellFingerprint(c) }

// CellPassage is the Passage at which c's passage last changed; it only grows.
func (r *Read) CellPassage(c cell.ID) uint64 { return r.t.CellPassage(c) }

// Passage counts the changes to what a step over the cells reads: while it stays as it was, no
// cell's passage changed.
func (r *Read) Passage() uint64 { return r.t.passages }

// Touch counts a change to c made beyond the terrain: its heights, which a step reads.
func (t *Cells) Touch(c cell.ID) {
	if i, ok := t.Ordinal(c); ok && i < len(t.stamps) {
		t.pass(i)
		t.stamp(i, c)
	}
	t.version++
}

// TouchAll counts a change to every cell made beyond the terrain: the grid's cells laid anew.
func (t *Cells) TouchAll() {
	t.version++
	t.touchAll()
}

// touch counts a change to c's terrain, and to its passage where what a step reads of c differs
func (t *Cells) touch(c cell.ID) {
	if i, ok := t.Ordinal(c); ok && i < len(t.stamps) {
		if h := t.passageOf(i, c); h != t.passage[i] {
			t.passage[i] = h
			t.pass(i)
		}
		t.stamp(i, c)
	}
}

func (t *Cells) stamp(i int, c cell.ID) {
	t.changes++
	t.stamps[i] = t.changes
	if t.changed != nil {
		t.changed(c)
	}
}

func (t *Cells) pass(i int) {
	t.passages++
	t.passed[i] = t.passages
}

func (t *Cells) touchAll() {
	t.changes++
	t.everyone = t.changes
	t.passages++
	t.allPassed = t.passages
	t.grid.EachCell(func(c cell.ID) {
		if i, ok := t.Ordinal(c); ok && i < len(t.passage) {
			t.passage[i] = t.passageOf(i, c)
		}
	})
	if t.all != nil {
		t.all()
	}
}

// passage is what a step over a cell reads of it beyond its heights: whom its ground and the way
// across it admit and at what pace, how the way runs, what is built over it; the way's kind
// counts by its name too. A kind's Veil, Height, Sway, look and name, and a way's fading, no
// step reads.
type passage struct {
	ground, way stride
	wayName     cell.Name
	width       float32
	links       cell.Links
	built       cell.Built
	flights     [cell.Storeys]cell.Stair
	doors       uint64
}

// stride is a kind as a step meets it
type stride struct {
	allows        cell.Domain
	solid, graded bool
	pace          float64
	paces         [8]float64
}

func strideOf(k *cell.Kind) stride {
	return stride{allows: k.Allows, solid: k.Solid, graded: k.Graded, pace: k.Pace,
		paces: k.Paces}
}

// passageOf hashes the passage of c, of ordinal i, as its parts stand: read whole, not as the
// gathered counts say, which the gathering of what is built sets after it changed the cells
func (t *Cells) passageOf(i int, c cell.ID) uint64 {
	return maphash.Comparable(t.hashing, t.passageAt(i, c))
}

// CellFingerprint is a number of what a step over c reads of it, the same on every run for the
// same cell; 0 off the cells. A file kept of what was worked out over the cells is good where
// they match.
func (t *Cells) CellFingerprint(c cell.ID) uint64 {
	i, ok := t.Ordinal(c)
	if !ok {
		return 0
	}
	p := t.passageAt(i, c)
	var doors *[cell.Storeys]cell.Doorways
	if t.doored > 0 && t.doorAt[i] > 0 {
		doors = &t.doors[t.doorAt[i]-1]
	}
	return p.fingerprint(doors)
}

// fingerprint is p mixed into a number, the same on every run, field by field: a stride's kind
// as a step meets it, the way, what is built, and the doorways told, where any are
func (p *passage) fingerprint(doors *[cell.Storeys]cell.Doorways) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	u64 := func(v uint64) {
		binary.LittleEndian.PutUint64(buf[:], v)
		h.Write(buf[:])
	}
	f64 := func(v float64) { u64(math.Float64bits(v)) }
	f32 := func(v float32) { u64(uint64(math.Float32bits(v))) }
	bits := func(bs ...bool) {
		var v uint64
		for i, b := range bs {
			if b {
				v |= 1 << i
			}
		}
		u64(v)
	}
	for _, s := range [2]*stride{&p.ground, &p.way} {
		u64(uint64(s.allows))
		bits(s.solid, s.graded)
		f64(s.pace)
		for _, v := range s.paces {
			f64(v)
		}
	}
	h.Write(p.wayName[:])
	f32(p.width)
	u64(uint64(p.links))
	b := &p.built
	for k := range uint8(cell.Storeys) {
		f := b.Storey(k)
		if k > 0 && *f == (cell.Floor{}) {
			continue
		}
		u64(uint64(f.Allows) | uint64(f.Links)<<8 | uint64(f.Storey)<<16)
		f32(f.Height)
		f32(f.Thickness)
		f32(f.Load)
		f64(f.Pace)
		bits(f.Graded)
		f32(f.Width)
		if k > 0 || f.Clear != 0 {
			f32(f.Clear)
		}
		// past what a cell was fingerprinted by before rooms stood on the ground
		if f.Standing || f.Door != (cell.Gap{}) {
			bits(f.Standing)
			f32(f.Door.Width)
			f32(f.Door.Height)
		}
	}
	u64(uint64(b.Wall.Keeps))
	f32(b.Wall.Height)
	f32(b.Wall.Gap.Width)
	f32(b.Wall.Gap.Height)
	u64(uint64(b.Rail.Keeps))
	f32(b.Rail.Height)
	// past what a cell was fingerprinted by before flights led onto its floors
	for k := range p.flights {
		st := &p.flights[k]
		if !st.Runs() {
			continue
		}
		u64(uint64(k) | uint64(st.Points)<<8 | uint64(st.Landings)<<16)
		f32(st.Width)
		for _, q := range st.Line[:st.Points] {
			f32(q.X)
			f32(q.Y)
		}
	}
	// past what a cell was fingerprinted by before its rooms told their doorways
	if doors != nil {
		for k := range doors {
			d := &doors[k]
			for _, w := range d.Ways[:min(int(d.Count), cell.MaxDoorways)] {
				u64(uint64(k) | uint64(w.Way)<<8 | 1<<16)
				f32(w.A.X)
				f32(w.A.Y)
				f32(w.B.X)
				f32(w.B.Y)
			}
		}
	}
	return h.Sum64()
}

// passageAt is the passage of c, of ordinal i, as its parts stand
func (t *Cells) passageAt(i int, c cell.ID) passage {
	var p passage
	var ground *cell.Kind
	var way cell.Way
	if t.store == nil {
		k := t.seed.Kind(c)
		ground, way = &k, t.seed.Ways[c]
	} else {
		ground, way = &t.store.groundOf(i).Kind, *t.store.wayOf(i)
		if b := t.store.builtOf(i); b != nil {
			p.built = *b
		}
		if t.stairs > 0 && t.flightAt[i] > 0 {
			p.flights = t.flights[t.flightAt[i]-1]
		}
		p.doors = t.doorsOf(i)
	}
	p.ground, p.way, p.wayName = strideOf(ground), strideOf(&way.Kind), way.Kind.Name
	p.width, p.links = way.Width, way.Links
	return p
}

func (t *Cells) made(st *store) {
	t.version += t.seed.Version()
	t.store, t.seed, t.read.store = st, nil, st
	for _, f := range t.forks {
		f.store = st.fork()
	}
	t.touchAll()
}
