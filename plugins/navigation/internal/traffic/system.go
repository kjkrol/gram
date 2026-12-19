package traffic

import (
	"slices"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/ceremony/store"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation/internal/bodies"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
	"github.com/kjkrol/gram/plugins/navigation/internal/spacing"
	"github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/uid"
)

// System moves the units along their orders' routes, step by step, among the others.
type System struct {
	Pace       goke.Opt
	grid       grid.Grid
	lattice    grid.Lattice // nil for a map's own cells: no step there cuts a corner
	mapped     grid.Mapped  // a map's own cells, whose storeys are walked along their ways
	roomed     grid.Roomed  // a lattice rooms hang on, nil for any other grid
	terrain    cell.Terrain
	occupancy  cell.Occupancy
	space      *aabbworld.Space
	pathFinder *spacing.Finder
	keep       spacing.Keeping
	gathering  func([]bodies.Body) []bodies.Body // the method value, bound once
	finished   []uid.UID64                       // a chunk's ids whose order is over
	// who came at each unit last tick and this tick, swapped at the tick's end, so two coming at
	// each other's cells know it whatever order the chunks come in
	wanted, wanting map[uid.UID64]uid.UID64

	query   *goke.Query
	outside *goke.Query // a fork of query, for what is asked between the system's Updates
	cell    goke.Comp[unit.At]
	base    goke.Comp[world.Base]
	steer   goke.Comp[steering.Steering]
	course  goke.Comp[steering.Course]
	order   goke.OptComp[order.MoveOrder]
	mover   goke.OptComp[unit.Mover]
	z       goke.OptComp[world.Z]
	coll    goke.OptComp[collision.Collider]
	hand    goke.OptComp[steering.Driven]
	pace    goke.OptComp[steering.Pace]
	levels  bodies.Levels
	route   []geom.Vec
	walked  []geom.Vec // a walk the grid tells, apart from route
	sill    []geom.Vec // a walk through a door, apart from route
	squared []geom.Vec // a walk's places past a door, as it is led squarely through
	rounds  rounds

	owners      goke.OptComp[tag.Tags[owner.Family]]
	lastOrder   goke.OptComp[order.LastOrder]
	lastOrderID goke.CompID
	lastLacking []order.LastOrder
	lastIDs     []uid.UID64
	mind        goke.OptComp[store.Mind]
	blocked     goke.OptComp[order.Blocked]
	arrived     goke.OptComp[order.Arrived]
	blockedID   goke.CompID
	arrivedID   goke.CompID
	blocking    map[uid.UID64]order.Blocked
	arrivals    []arrival

	Given     *GivenQueues
	told      map[uid.UID64]told
	touched   []touching
	felt      map[[2]uid.UID64]bool // the pairs touching this tick, each once; refused, one way
	Touches   *host.PairRules[order.Touch]
	marksCols *cgoke.Columns
	Bumps     Bumps
	marks     *goke.Query
	markCell  goke.Comp[unit.At]
	Tick      host.TickSource

	orderID goke.CompID

	arrivedEditor *goke.Editor

	states   goke.OptComp[tag.Tags[unit.States]]
	statesID goke.CompID
	lacking  []uid.UID64 // the ids whose chunk had no States family, to get it

	// Routing answers the asks of the orders (MoveOrder.Ask) between an Update's two passes
	Routing goke.System
	asked   []uid.UID64 // the units that asked, in the first pass
	askedIn []bool      // whether each had entered a cell before it asked
	// Formations lays out the formations the units under orders march in, before they move
	Formations interface{ Form(ids []uid.UID64) }
	formed     []uid.UID64 // the units marching in one, as the bodies are gathered

	terrainSeen uint64
	span        float32 // a cell's, past which a unit's footprint may be laid off its middle
	// whether a room hung on the lattice lies under a box (indoors), bound once
	near     func(c cell.ID)
	nearHung bool
	// where the board has whoever goes to a level of a cell stand off its flights, nil while it
	// has none
	stands stands
	// how many times the map's cells were laid anew when last seen
	retold uint64

	abstract    goke.OptComp[sector.Abstract]
	whole       goke.OptComp[world.Aggregate]
	unfolded    goke.OptComp[world.Unfolded]
	abstractID  goke.CompID
	abstracting []toggled          // the marks put on and taken off this Update, in order
	marked      map[uid.UID64]bool // by entity, whether it was left marked
	abstracts   uint64
	snaps       uint64
	// whom taken answers for, through the method value bound once
	taker   uid.UID64
	takerIn cell.Domain
	taken   func(c cell.ID, level cell.Level) bool

	heirs heirs
}

// the mark of the far mode put on an entity, or taken off
type toggled struct {
	id uid.UID64
	on bool
}

var _ goke.System = (*System)(nil)

const bumpInterval = 500 * time.Millisecond

// NewSystem moves the units over grid's terrain, holding their steps in occupancy.
func NewSystem(
	pathFinder *spacing.Finder,
	grid grid.Grid,
	terrain cell.Terrain,
	occupancy cell.Occupancy,
) *System {
	s := &System{
		grid:       grid,
		lattice:    latticeOf(grid),
		mapped:     mappedOf(grid),
		roomed:     roomedOf(grid),
		span:       grid.CellSpan(),
		terrain:    terrain,
		occupancy:  occupancy,
		pathFinder: pathFinder,
		keep:       spacing.NewCellKeeping(pathFinder, occupancy),
	}
	s.gathering, s.taken = s.gather, s.isTaken
	if s.rounds.roomed = s.roomed; s.roomed != nil {
		s.rounds.take, s.rounds.meet, s.near = s.rounds.ring, s.rounds.meeting, s.nearing
	}
	return s
}

// latticeOf is g's lattice, nil for a map's own cells: NewSystem's grid shadows the package
func latticeOf(g grid.Grid) grid.Lattice {
	l, _ := grid.LatticeOf(g)
	return l
}

// keepHeld has w keep, on a map's own cells, to the ground it holds while that takes its feet,
// as the board's keep has it: a storey's head as high as the ground is either
func (s *System) keepHeld(w *walker, at geom.Vec, z *world.Z) {
	h, ok := s.terrain.(interface {
		LevelHeld(p geom.Vec, feet, reach float32, entity uid.UID64,
			held cell.ID) (cell.ID, cell.Level, bool)
	})
	if s.mapped == nil || z == nil || !ok {
		return
	}
	if c, on, ok := h.LevelHeld(at, z.Altitude, z.Reach(), w.id, w.at.Cell); ok {
		w.actual, w.on = c, on
	}
}

func mappedOf(g grid.Grid) grid.Mapped {
	m, _ := grid.MappedOf(g)
	return m
}

func roomedOf(g grid.Grid) grid.Roomed {
	r, _ := grid.RoomedOf(g)
	return r
}

// indoors has w, near a room hung on the lattice, walked as on a map's own cells, by the walk the
// grid tells and passing a cell as it walks into it: a lattice's cell a door opens onto may have
// its middle in the house. It returns the lattice to walk the next unit by.
func (s *System) indoors(w *walker) grid.Lattice {
	l := s.lattice
	s.rounds.on, s.rounds.climbs = w.on, false
	if p := &w.o.Path; s.rounds.flights != nil {
		// the cell whose flight its route climbs or comes down next is not led round
		for k := max(int(p.Index)-1, 0); k+1 < min(int(p.Length), int(p.Index)+maxAhead); k++ {
			if p.Steps[k] == p.Steps[k+1] {
				s.rounds.climb, s.rounds.climbs = p.Steps[k], true
				break
			}
		}
	}
	s.rounds.skip, s.rounds.gate, s.rounds.aim = s.rounds.skip[:0], -1, -1
	if s.roomed == nil || w.far {
		return l
	}
	r := s.roomed
	p, leg := &w.o.Path, &w.o.Leg
	// the houses it stands in, which it is not led round; the one its walk goes into is led
	// round up to the place before its way in (walkInto)
	for _, c := range [2]cell.ID{w.actual, w.at.Cell} {
		if h, ok := r.House(c); ok && !slices.Contains(s.rounds.skip, h) {
			s.rounds.skip = append(s.rounds.skip, h)
		}
	}
	if h, ok := r.House(w.o.Target); ok {
		s.rounds.aim = h
	}
	near := len(s.rounds.skip) > 0 || s.rounds.aim >= 0 ||
		leg.Active && (r.Hung(leg.From) || r.Hung(leg.To))
	for k := max(int(p.Index)-1, 0); k < min(int(p.Length), int(p.Index)+maxAhead) && !near; k++ {
		near = r.Hung(p.Steps[k])
	}
	if !near {
		// by a house, its walk leads round it: a lattice's cell's middle may lie in it
		at, half := w.base.Pos.Center(), s.span/2
		s.nearHung = false
		r.CellsUnder(geom.NewAABB(geom.NewVec(at.X-half, at.Y-half),
			geom.NewVec(at.X+half, at.Y+half)), s.near)
		near = s.nearHung
	}
	if near {
		s.lattice = nil
	}
	return l
}

// nearing notes whether c is a room hung on the lattice (nearHung)
func (s *System) nearing(c cell.ID) { s.nearHung = s.nearHung || s.roomed.Hung(c) }

// WithKeeping has k keep the units apart.
func (s *System) WithKeeping(k spacing.Keeping) *System {
	s.keep, s.occupancy = k, k.Occupancy()
	return s
}

// BindSpace has the units found in space.
func (s *System) BindSpace(space *aabbworld.Space) { s.space = space }

func (s *System) Init(si *goke.SysInit) {
	qb := si.NewQueryBuilder(&s.cell, &s.base, &s.steer, &s.course).
		Optional(&s.order).
		Optional(&s.mover).
		Optional(&s.z).
		Optional(&s.coll).
		Optional(&s.hand).
		Optional(&s.pace).
		Optional(&s.owners, &s.lastOrder).
		Optional(&s.mind, &s.blocked, &s.arrived).
		Optional(&s.states).
		Optional(&s.abstract, &s.whole, &s.unfolded)
	s.levels.Bind(qb)
	if s.Pace != nil {
		qb.With(s.Pace)
	}
	s.query = qb.Build()
	s.outside = s.query.Fork()
	s.orderID = si.RegComp[order.MoveOrder]()
	s.blockedID, s.arrivedID, s.lastOrderID = si.RegComp[order.Blocked](),
		si.RegComp[order.Arrived](), si.RegComp[order.LastOrder]()
	s.arrivedEditor = s.query.NewEditorBuilder().Remove(goke.Remove[order.MoveOrder]()).Build()
	s.statesID = si.RegComp[tag.Tags[unit.States]]()
	s.abstractID = si.RegComp[sector.Abstract]()
	s.heirs.init(si)
	if s.Routing != nil {
		s.Routing.Init(si)
	}
	s.seedLegs()
	if s.Touches != nil {
		marks := si.NewQueryBuilder(&s.markCell)
		s.marksCols = cgoke.NewColumns(marks)
		s.Touches.Bind(s.marksCols)
		s.marks = marks.Build()
	}
}

func (s *System) Update(cb *goke.CmdBuf, d time.Duration) {
	s.inherit(cb)
	s.stands, s.rounds.flights = nil, nil
	if b, ok := s.terrain.(stairs); ok && b.Stairs() {
		s.stands, _ = s.terrain.(stands)
		s.rounds.flights, _ = s.terrain.(banded)
		s.rounds.grid = s.grid
	}
	changed := false
	if v, ok := s.terrain.(interface{ Passage() uint64 }); ok && v.Passage() != s.terrainSeen {
		s.terrainSeen, changed = v.Passage(), true
	}
	if s.mapped != nil && s.mapped.Retold() != s.retold {
		s.retold = s.mapped.Retold()
		s.headAnew()
	}
	s.keep.Begin(s.gathering)
	if len(s.formed) > 0 && s.Formations != nil {
		s.Formations.Form(s.formed)
	}
	s.bump()
	s.touched = s.touched[:0]
	if s.felt == nil {
		s.felt = map[[2]uid.UID64]bool{}
	}
	if s.keep.ByContact() {
		// the rules' commands for the boxes that met are carried out this very tick
		s.feel()
		s.touch(cb, d)
		s.touched = s.touched[:0]
	}
	if s.Given != nil {
		if s.told == nil {
			s.told = map[uid.UID64]told{}
		}
		s.Given.drain(s.told)
	}

	s.asked, s.askedIn = s.asked[:0], s.askedIn[:0]
	for s.query.Paced(d); s.query.Next(); {
		cursor := s.query.Cursor()
		orders := s.order.Slice(cursor)
		if orders == nil {
			if s.abstract.Present(cursor) { // its order taken away by another
				for _, id := range cursor.IDs {
					s.toggled(id, false)
				}
			}
			s.standing(cb, cursor)
			continue
		}

		cells, bases, states := s.cell.Slice(cursor), s.base.Slice(cursor), s.states.Slice(cursor)
		steers, courses := s.steer.Slice(cursor), s.course.Slice(cursor)
		movers, zs := s.mover.Slice(cursor), s.z.Slice(cursor)
		minds, owned := s.mind.Slice(cursor), s.owners.Slice(cursor)
		arrived, lasts := s.arrived.Slice(cursor), s.lastOrder.Slice(cursor)
		hands, colls, paces := s.hand.Slice(cursor), s.coll.Slice(cursor), s.pace.Slice(cursor)
		level, marked := s.levels.Of(cursor), s.abstract.Present(cursor)
		aggregate := s.whole.Present(cursor)
		whole := aggregate && (level < lod.Strategic || s.unfolded.Present(cursor))
		arrivedIDs := s.finished[:0]

		for i, id := range cursor.IDs {
			w := walker{id: id, o: &orders[i], at: &cells[i], base: &bases[i],
				st:    steering.Helm{Steering: &steers[i], Course: &courses[i]},
				state: ref(states, i), last: ref(lasts, i), minded: minds != nil, level: level,
				far: marked, aggregate: aggregate, whole: whole}
			s.begin(&w, ref(zs, i), ref(movers, i), ref(owned, i), ref(colls, i), ref(paces, i))
			if hands != nil && hands[i].Steers() {
				if w.o.Leg.Active {
					s.releaseLeg(w.o.Leg, id)
					s.occupancy.Enter(cells[i].Cell, w.on, id, w.domain)
				}
				if w.far {
					s.occupancy.Enter(w.actual, w.on, id, w.domain)
					s.moveTo(&w, w.actual)
					s.unmark(&w)
				}
				cells[i].Next = 0
				cb.RemoveCompOne(id, s.orderID)
				continue
			}
			if arrived != nil {
				cb.RemoveCompOne(id, s.arrivedID)
			}
			lattice := s.indoors(&w)
			switch s.head(&w, changed, d) {
			case asking:
				s.asked, s.askedIn = append(s.asked, id), append(s.askedIn, w.entered)
			case onward:
				s.tail(&w, d)
			}
			s.lattice = lattice
			if w.arrived {
				arrivedIDs = append(arrivedIDs, id)
			}
		}

		if len(arrivedIDs) > 0 {
			buf := s.query.BeginMigrate(cb)
			for _, id := range arrivedIDs {
				buf.Add(id)
			}
			buf.Commit(s.arrivedEditor)
		}
		s.finished = arrivedIDs
		s.supply(cb)
	}
	s.walkOn(cb, d)
	s.toggle(cb)
	s.touch(cb, d)
	s.tell(cb, d)
	for _, a := range s.arrivals {
		cb.AddOne(a.id, s.arrivedID, order.Arrived{Cell: a.cell})
	}
	s.arrivals = s.arrivals[:0]
	clear(s.told)
	s.wanted, s.wanting = s.wanting, s.wanted
	clear(s.wanting)
}

// a unit with an order, as an Update moves it
type walker struct {
	id              uid.UID64
	o               *order.MoveOrder
	at              *unit.At
	base            *world.Base
	st              steering.Helm
	state           *tag.Tags[unit.States] // nil: its chunk has none, the id goes to lacking
	last            *order.LastOrder       // nil: its chunk has none, the id goes to lastIDs
	coll            *collision.Collider    // nil: it touches nobody
	minded          bool
	domain          cell.Domain
	current, actual cell.ID
	on              cell.Level
	// the cell and the level its feet stand on by the floors alone, the ground it holds aside:
	// a storey's head as high as the ground is either
	stoodAt   cell.ID
	stood     cell.Level
	m         bodies.Member
	entered   bool
	arrived   bool
	off       geom.Vec // how far off its cells' middles it stands
	level     lod.Level
	far       bool // marked in the far mode, as the Update left it so far
	aggregate bool
	whole     bool // an aggregate its parts stand for: unfolded, or ticked finer than L4
}

func ref[T any](s []T, i int) *T {
	if s == nil {
		return nil
	}
	return &s[i]
}

func (s *System) begin(w *walker, z *world.Z, mover *unit.Mover, owners *tag.Tags[owner.Family],
	coll *collision.Collider, pace *steering.Pace,
) {
	w.domain, w.current = unit.DomainAt(nil, 0), w.at.Cell
	if mover != nil {
		w.domain = mover.Domain
	}
	var ok bool
	w.off = s.offOf(w.base.Pos.Size)
	at := s.from(w.base.Pos.Center(), w.off)
	if w.actual, w.on, ok = spacing.LevelOf(s.grid, s.terrain, at, z); !ok {
		w.actual = w.current
	}
	w.stoodAt, w.stood = w.actual, w.on
	s.keepHeld(w, at, z)
	w.m = bodies.Member{ID: w.id, Cell: w.current, From: w.current, Leg: w.o.Leg, Domain: w.domain,
		Pos: w.base.Pos, Round: w.base.Caps&aabbworld.Round != 0, Vel: w.base.Vel.Delta(),
		Facing: w.base.Vel.Dir, Order: w.o,
		Brake: w.st.Braking(), Share: 1, MaxSpeed: w.st.MaxSpeed, Level: w.level}
	if pace != nil {
		w.m.Share = pace.Share
	}
	if z != nil {
		w.m.Z = *z
	}
	if mover != nil {
		w.m.Lift, w.m.Weight = mover.Lift, mover.Weight
	}
	if by, ok := s.wanted[w.id]; ok {
		w.m.PressedBy, w.m.Pressed = by, true
	}
	if owners != nil {
		w.m.Owners = *owners
	}
	if w.coll = coll; coll != nil {
		w.m.Touching = waysOff(coll.Contacts())
	}
}

// two boxes part, or rest, along one axis, so each contact's way off lies along it
func waysOff(contacts []collision.Contact) geom.Vec {
	var lo, hi [2]bool
	for _, c := range contacts {
		if c.Terrain || c.Sensed || c.Other == 0 {
			continue
		}
		lo[0], hi[0] = lo[0] || c.Normal.X < 0, hi[0] || c.Normal.X > 0
		lo[1], hi[1] = lo[1] || c.Normal.Y < 0, hi[1] || c.Normal.Y > 0
	}
	return geom.NewVec(side(lo[0], hi[0]), side(lo[1], hi[1]))
}

func side(lo, hi bool) float32 {
	switch {
	case lo && !hi:
		return -1
	case hi && !lo:
		return 1
	}
	return 0
}

type stepped uint8

const (
	stood stepped = iota
	asking
	onward
)

// head brings w's order up to where w stands and what it was told, up to its route
func (s *System) head(w *walker, changed bool, d time.Duration) stepped {
	o, st := w.o, w.st
	p, leg := &o.Path, &o.Leg
	if w.whole {
		return s.standFor(w)
	}
	if w.far {
		if w.level >= lod.Strategic {
			return s.headFar(w, changed, d)
		}
		if s.descend(w) == asking {
			return asking
		}
	} else if w.level >= lod.Strategic && w.at.Cell != o.Target && (w.aggregate ||
		!leg.Active && (p.Index >= p.Length || w.actual != order.At(p))) {
		// going up is lazy, a route of cells walked out first, so the L3|L4 border never flaps;
		// an aggregate, folded, goes at once
		s.goFar(w)
		return s.headFar(w, changed, d)
	}
	w.at.Next = 0 // led nowhere unless its route leads it below
	o.Kept = false
	if changed && p.Index < p.Length && !s.admitsAll(p.Steps[p.Index:p.Length], w.domain) {
		p.Length = 0
	}
	if !leg.Active && p.Index < p.Length && w.actual != order.At(p) && !s.onRoute(w) &&
		!s.beside(w.actual, w.base.Pos.Center(), order.At(p), p.Steps[p.Index]) {
		p.Length = 0 // moved off its route by another, the board following it
	}

	o.Cooldown = max(o.Cooldown-d, 0)
	o.Retry = max(o.Retry-d, 0)
	o.TrailFor = max(o.TrailFor-d, 0)
	if o.TrailFor > 0 && s.against(w, o.Trailing) {
		o.TrailFor = spacing.TrailMemory
	}
	if o.Bumped {
		o.Bumped = false
		answer := s.keep.Bump(w.m, o)
		if answer == spacing.GiveUp {
			st.RequestSpeed(0)
			s.arrive(w)
			return stood
		}
		if answer == spacing.StopAndPlan {
			o.Cooldown = bumpInterval
			if leg.Active {
				s.releaseLeg(*leg, w.id)
				s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
			} else if w.actual != w.current {
				s.occupancy.Leave(w.current, w.id)
				s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
			}
			s.moveTo(w, w.actual)
			*leg = order.Leg{}
			p.Length = 0
			st.RequestSpeed(0)
			return stood
		}
	}

	switch {
	case leg.Active && w.actual == leg.From && !s.admitsLeg(*leg, w.domain):
		s.releaseLeg(*leg, w.id)
		s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
		*leg = order.Leg{}
		p.Length = 0
		st.RequestSpeed(0)
	case leg.Active && !order.Covers(*leg, w.actual) && !s.onRoute(w) &&
		!s.beside(w.actual, w.base.Pos.Center(), leg.From, leg.To):
		s.releaseLeg(*leg, w.id)
		s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
		s.moveTo(w, w.actual)
		*leg = order.Leg{}
		p.Length = 0
	case leg.Active && (w.actual == leg.From || w.actual == leg.To):
		s.moveTo(w, w.actual)
	case !leg.Active && w.actual != w.current:
		s.occupancy.Leave(w.current, w.id)
		s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
		s.moveTo(w, w.actual)
		p.Length = 0
	}
	w.m.Cell, w.m.From, w.m.Leg = w.at.Cell, w.at.Cell, *leg

	if !leg.Active && !s.terrain.Kind(w.at.Cell).Admits(w.domain) {
		// frozen in, say: the order waits for the ground to change
		st.RequestSpeed(0)
		p.Length = 0
		return stood
	}

	stop, held := s.carryOut(w.m, o, st, d)
	if stop {
		st.RequestSpeed(0)
		if leg.Active {
			s.releaseLeg(*leg, w.id)
			s.occupancy.Enter(w.actual, w.on, w.id, w.domain)
			s.moveTo(w, w.actual)
			*leg = order.Leg{}
		}
		s.arrive(w)
		return stood
	}
	if held {
		return stood
	}
	if s.awaits(w, d) {
		st.RequestSpeed(0)
		o.Stalled = 0
		return stood
	}

	s.keep.Ready(w.m, o)
	if !leg.Active && (p.Length == 0 || p.Index >= p.Length) &&
		(w.at.Cell != o.Target || !s.keep.On(w.m, o.Target, o.Level)) {
		// waiting on a search that found nothing: the same answer till its Retry ends or the
		// board changes under it, a house's rooms laid
		if o.Waited == 0 || o.Retry == 0 || changed {
			o.Ask = order.AskRoute
			return asking
		}
		st.RequestSpeed(0)
		if o.Waited += d; o.Waited < spacing.TargetWaitTimeout {
			return stood
		}
		o.Ask = order.AskNearest
		return asking
	}
	return onward
}

// how long the head of a closed formation waits on a gap that has stopped closing: a Hold's
// while
const patience = spacing.StallAfter

// whether w heads a closed formation a member of which lags more than the slack lets it: waiting
// while the gap closes, by an eighth of a room on the narrowest it was, and for patience more
// once it stops; so never for good, nor in the way of one refused its cell
func (s *System) awaits(w *walker, d time.Duration) bool {
	o, f := w.o, w.o.Formation
	o.Closing = false
	if !f.Closed || o.Place != 1 || w.m.Pressed {
		return false
	}
	room := spacing.Room(w.m, f)
	switch {
	case o.Gap <= float32(int(f.Slack)+1)*room:
		o.Patience, o.Narrowest = patience, 0
		return false
	case o.Narrowest == 0 || o.Gap < o.Narrowest-room/8:
		o.Patience, o.Narrowest, o.Closing = patience, o.Gap, true
	default:
		o.Patience = max(o.Patience-d, 0)
	}
	o.Kept = o.Patience > 0
	return o.Kept
}

// whether w touches whom or has them within a body's reach, who are under way and ahead of it
// still: a queue, packed or loose, trails on with no strike, and a trail it has turned round lapses
func (s *System) against(w *walker, whom uid.UID64) bool {
	b, ok := s.keep.Other(whom)
	self, known := s.keep.Other(w.id)
	if !ok || !known || !b.Alive() || behind(w.o, b) {
		return false
	}
	to := s.unwrap(self.At, b.At)
	d := geom.NewVec(to.X-self.At.X, to.Y-self.At.Y)
	if ahead, _, _ := s.bearing(self, b, geom.NewVec(-d.X, -d.Y)); !ahead {
		return false
	}
	return touches(w.coll, whom) || withinReach(self, b, d)
}

// whether other marches behind o's unit in its formation: a unit trails none behind it there, so
// the order the formation gives has no loop of trails
func behind(o *order.MoveOrder, other bodies.Body) bool {
	return o.Place > 0 && other.Place > o.Place && other.Group == o.Group
}

func touches(coll *collision.Collider, whom uid.UID64) bool {
	if coll == nil {
		return false
	}
	for _, c := range coll.Contacts() {
		if !c.Terrain && !c.Sensed && c.Other == whom {
			return true
		}
	}
	return false
}

// whether other's box lies no more than a body's width past self's along the way self's route
// leads it, or its facing with none, d leading from self to other
func withinReach(self, other bodies.Body, d geom.Vec) bool {
	u := self.Way
	if u == (geom.Vec{}) {
		u = self.Facing
	}
	gap := d.X*u.X + d.Y*u.Y - self.Extent(u) - other.Extent(u)
	// a body's width, the gap the spacing keeps beside a body (spacing's gapFor)
	return gap <= 2*max(self.Half.X, self.Half.Y)*spacing.SpacingGap
}

// walkOn has the units that asked the Routing go on with its answers, the same step
func (s *System) walkOn(cb *goke.CmdBuf, d time.Duration) {
	if s.Routing != nil {
		s.Routing.Update(cb, d)
	}
	for k, id := range s.asked {
		if !s.outside.Seek(id) {
			continue
		}
		cur := s.outside.Cursor()
		w := walker{id: id, o: s.order.At(cur), at: s.cell.At(cur), base: s.base.At(cur),
			st:    steering.Helm{Steering: s.steer.At(cur), Course: s.course.At(cur)},
			state: s.states.At(cur), last: s.lastOrder.At(cur), minded: s.mind.Present(cur),
			entered: s.askedIn[k], level: s.levels.Of(cur),
			far: s.markedNow(id, s.abstract.Present(cur))}
		s.begin(&w, s.z.At(cur), s.mover.At(cur), s.owners.At(cur), s.coll.At(cur),
			s.pace.At(cur))
		ask := w.o.Ask
		w.o.Ask = order.AskNone
		switch ask {
		case order.AskNone:
			lattice := s.indoors(&w)
			s.tail(&w, d)
			s.lattice = lattice
		case order.NoPlace:
			w.st.RequestSpeed(0)
			s.arrive(&w)
		default:
			w.st.RequestSpeed(0)
		}
		if w.arrived {
			cb.RemoveCompOne(id, s.orderID)
		}
	}
	s.supply(cb)
}

// tail drives w along its route
func (s *System) tail(w *walker, d time.Duration) {
	if w.far {
		s.tailFar(w, d)
		return
	}
	o, st := w.o, w.st
	p, leg := &o.Path, &o.Leg
	target := o.Target
	dt := float32(d.Seconds())

	if leg.Active && p.Index < p.Length && p.Steps[p.Index] == leg.From {
		// the route goes back the way the leg came: the same cells held
		leg.From, leg.To = leg.To, leg.From
		leg.FromOn, leg.ToOn = leg.ToOn, leg.FromOn
	}
	// a step up or down a flight within its cell is walked whole before it is passed
	if s.flightEnds(w); s.flightStep(w, d) {
		return
	}

	if s.lattice == nil {
		if s.catchUp(w); s.flightStep(w, d) {
			return
		}
		if !leg.Active && p.Length > 0 && p.Index >= p.Length && w.actual != target {
			return // its route spent short of the goal: the next head asks the rest
		}
	}
	waypoint, aloft := target, cell.OnGround
	switch {
	case leg.Active:
		waypoint = leg.To
	case p.Length > 0 && p.Index < p.Length:
		waypoint, aloft = p.Steps[p.Index], order.LevelAt(p, p.Index)
	}

	if !leg.Active && waypoint != w.at.Cell {
		reserved, why := s.reserveLeg(order.Spot{C: w.at.Cell, On: w.on},
			order.Spot{C: waypoint, On: aloft}, w.id, w.domain)
		if !reserved.Active {
			st.RequestSpeed(0)
			switch {
			case !why.held:
				p.Length = 0
			case why.corner:
				// a held corner of a slantwise step is gone round square, not through
				order.Learn(o, why.cell)
				p.Length = 0
			default:
				if holder, known := s.keep.Blocked(w.m, o, why.cell, why.on, d); known {
					s.touched = append(s.touched, touching{self: w.id, other: holder,
						way: s.wayBetween(why.cell, w.at.Cell), cell: why.cell, from: w.at.Cell,
						headOn: w.m.Pressed && w.m.PressedBy == holder, refused: true})
					if s.wanting == nil {
						s.wanting = map[uid.UID64]uid.UID64{}
					}
					s.wanting[holder] = w.id
				}
			}
			return
		}
		*leg = reserved
		o.Holding, o.WaitedOut, o.Cornered = 0, false, false
	}
	w.at.Next = waypoint
	if leg.Active && leg.Diagonal && (w.actual == leg.C1 || w.actual == leg.C2) {
		// a corner the step cuts is crossed as within it, on the level: the board would price
		// the straight step from it into the waypoint, which the planner never priced
		w.at.Next = w.actual
	}

	have := w.base.Pos.Center()
	end := s.goal(target, targetLevel(o, w.on), o.Spot, w.off)
	want := s.unwrap(have, s.placeOn(waypoint, stepLevel(p, waypoint, w.on), w.off))
	// the goal's cell met on the way, its deck over the goal under it, is a waypoint
	final := waypoint == target && !order.Through(p, waypoint)
	if final {
		end = s.clearOf(&w.m, have, end)
		want = s.unwrap(have, end)
	}
	reach := lookaheadReach(st, dt)
	var route []geom.Vec // on a map's own cells, the walk on
	if s.lattice == nil {
		to, at := target, end
		if leg.Active && p.Index >= p.Length && waypoint != target {
			// a step held with no route planned yet, given anew mid-step, is walked out first
			to, at = waypoint, want
		}
		var first int
		route, first = s.walkInto(have, s.walkFrom(w), w.on, p, to, at, reach,
			bodyOf(w.base), &o.SteppedOut, &o.SteppedOff)
		if !final {
			want = route[first]
		}
	}
	dx, dy := want.X-have.X, want.Y-have.Y
	dist := f32.Hypot(dx, dy)
	if dist > 0 {
		o.Way = geom.NewVec(dx/dist, dy/dist)
	}
	watched := want
	var bent []geom.Vec // the walk led round what stands, while nothing else is led round
	// near its goal's place a unit goes straight at it: the walk might lead it along a line
	// away and back; never through a wall
	if s.lattice == nil && dist > 0 &&
		(!final || dist > 2*reach+aheadSlack || s.walledOff(w.actual, have, target, end) ||
			s.ledRound(&w.m, have, end)) {
		// led round what stands, a room's flights among it, as its walk is driven, its headway
		// told along the way it is led: going round a house it comes no nearer along the walk
		bent = s.roundWalk(&w.m, have, route)
		o.Way, watched = wayOf(have, bent, reach), s.walkedTo(have, bent, want)
	}
	s.keep.Watch(w.m, o, waypoint, watched, d)

	if final && o.Queued > 0 && o.Linger > 0 {
		if within := s.keep.Within(w.m); dist > within {
			dir := s.heading(s.straight(&w.m, have, want), o.Way)
			s.keep.Steer(w.m, st, dir, approach(st, dist, within)*turnFactor(w.base.Vel.Dir, dir))
			return
		}
		st.RequestSpeed(0)
		if leg.Active {
			s.releaseLeg(*leg, w.id)
			s.occupancy.Enter(leg.To, leg.ToOn, w.id, w.domain)
			s.moveTo(w, leg.To)
			*leg = order.Leg{}
		}
		if o.Linger = max(o.Linger-d, 0); o.Linger > 0 {
			return
		}
	}
	if final && o.Queued > 0 {
		from := w.at.Cell
		if leg.Active {
			from = leg.From
		}
		if !passed(have, want, s.planeFrom(have, from, waypoint, want, w.off), reach) {
			if s.lattice != nil {
				route, _ = s.ahead(have, want, p, waypoint, target, end, w.off)
				route = s.throughDoor(w, from, waypoint, have, route)
			}
			s.driveWalk(w.m, st, w.base.Vel.Dir, have, route, s.steering(reach), st.MaxSpeed)
			return
		}
		if leg.Active && w.actual != leg.To {
			// passed by the lookahead, not yet entered: the leg held, the next goal aimed
			// at
			next := o.Waypoints[0]
			s.route = append(s.route[:0], s.unwrap(have, s.goal(next.Cell,
				goalLevel(next.Level, w.on), next.Spot, w.off)))
			s.drive(w.m, st, w.base.Vel.Dir, have, s.route, reach, st.MaxSpeed)
			return
		}
		if leg.Active {
			s.releaseLeg(*leg, w.id)
			s.occupancy.Enter(leg.To, leg.ToOn, w.id, w.domain)
			s.moveTo(w, leg.To)
			*leg = order.Leg{}
		}
		order.Advance(o)
		s.route = append(s.route[:0], s.unwrap(have, s.goal(o.Target, targetLevel(o, w.on),
			o.Spot, w.off)))
		s.drive(w.m, st, w.base.Vel.Dir, have, s.route, reach, st.MaxSpeed)
		return
	}

	if !final && s.lattice == nil {
		// a waypoint is passed as the unit walks into its cell (catchUp); the walk led round
		// once a tick
		if bent != nil {
			s.driveAlong(w.m, st, w.base.Vel.Dir, have, bent, s.steering(reach), st.MaxSpeed)
			return
		}
		s.driveWalk(w.m, st, w.base.Vel.Dir, have, route, s.steering(reach), st.MaxSpeed)
		return
	}
	if !final {
		from := w.at.Cell
		if leg.Active {
			from = leg.From
		}
		if !passed(have, want, s.unwrap(have, s.placeOn(from, w.on, w.off)), reach) {
			route, _ := s.ahead(have, want, p, waypoint, target, end, w.off)
			s.drive(w.m, st, w.base.Vel.Dir, have, s.throughDoor(w, from, waypoint, have,
				route), reach, st.MaxSpeed)
			return
		}
		if leg.Active && w.actual != leg.To {
			// passed by the lookahead, not yet entered: a wide turner looks further ahead
			// than half a cell, and let go the next tick finds it short of its cell and
			// plans again
			route, past := s.ahead(have, want, p, waypoint, target, end, w.off)
			s.drive(w.m, st, w.base.Vel.Dir, have, route[past+1:], reach, st.MaxSpeed)
			return
		}
		if leg.Active {
			s.releaseLeg(*leg, w.id)
			s.occupancy.Enter(leg.To, leg.ToOn, w.id, w.domain)
			s.moveTo(w, leg.To)
			*leg = order.Leg{}
		}
		if p.Index < p.Length && p.Steps[p.Index] == waypoint {
			p.Index++
		}
		// the next waypoint is aimed at now, reserved next tick
		if p.Index < p.Length {
			w.at.Next = p.Steps[p.Index]
		}
		route, past := s.ahead(have, want, p, waypoint, target, end, w.off)
		s.drive(w.m, st, w.base.Vel.Dir, have, route[past+1:], reach, st.MaxSpeed)
		return
	}

	if within := s.keep.Within(w.m); dist > within {
		if s.lattice != nil {
			// into the goal's cell by the door of a room standing on either, squarely
			from := w.at.Cell
			if leg.Active {
				from = leg.From
			}
			s.route = append(s.route[:0], want)
			if route := s.throughDoor(w, from, waypoint, have, s.route); len(route) > 1 {
				s.drive(w.m, st, w.base.Vel.Dir, have, route, reach, st.MaxSpeed)
				return
			}
		}
		dir := s.heading(s.straight(&w.m, have, want), o.Way)
		s.keep.Steer(w.m, st, dir, approach(st, dist, within)*turnFactor(w.base.Vel.Dir, dir))
		return
	}

	st.RequestSpeed(0)
	st.Speed = 0
	if face := o.Face; face != (geom.Vec{}) {
		st.Request(geom.NewVec(face.X-want.X, face.Y-want.Y))
	}

	if s.space != nil && (f32.Abs(dx) > f32.Eps(want.X) || f32.Abs(dy) > f32.Eps(want.Y)) {
		s.space.Move(&w.base.Pos.AABB, geom.NewVec(dx, dy))
	}

	if leg.Active {
		s.releaseLeg(*leg, w.id)
		s.occupancy.Enter(leg.To, leg.ToOn, w.id, w.domain)
		s.moveTo(w, leg.To)
		*leg = order.Leg{}
	}
	if at, level, ok := spacing.LevelOf(s.grid, s.terrain, s.from(want, w.off), &w.m.Z); ok &&
		at != w.at.Cell {
		s.occupancy.Leave(w.at.Cell, w.id)
		s.occupancy.Enter(at, level, w.id, w.domain)
		s.moveTo(w, at)
	}

	if p.Index < p.Length && p.Steps[p.Index] == waypoint {
		p.Index++
	}

	s.arrive(w)
}

func (s *System) arrive(w *walker) {
	s.unmark(w)
	w.arrived = true
	w.at.Next, w.o.Way = 0, geom.Vec{}
	switch {
	case w.o.Group == 0: // giving way, or looking: the group stays
	case w.last != nil:
		w.last.Group = w.o.Group
	default:
		s.lastIDs = append(s.lastIDs, w.id)
		s.lastLacking = append(s.lastLacking, order.LastOrder{Group: w.o.Group})
	}
	if w.minded {
		s.arrivals = append(s.arrivals, arrival{id: w.id, cell: w.at.Cell})
	}
}

func (s *System) moveTo(w *walker, c cell.ID) {
	if c == w.at.Cell {
		return
	}
	w.at.Cell, w.at.Next = c, 0
	w.o.Retry = 0 // from another cell, another search
	w.o.SteppedOut, w.o.SteppedOff = false, false
	if w.entered {
		return
	}
	w.entered = true
	if w.state != nil {
		*w.state = w.state.With(unit.Entered)
	} else {
		s.lacking = append(s.lacking, w.id)
	}
}

// the States and LastOrders their chunks lack, after the chunks' own changes: they move the entity
func (s *System) supply(cb *goke.CmdBuf) {
	for _, id := range s.lacking {
		cb.AddOne(id, s.statesID, tag.Tags[unit.States](0).With(unit.Entered))
	}
	s.lacking = s.lacking[:0]
	for k, id := range s.lastIDs {
		cb.AddOne(id, s.lastOrderID, s.lastLacking[k])
	}
	s.lastIDs, s.lastLacking = s.lastIDs[:0], s.lastLacking[:0]
}

type arrival struct {
	id   uid.UID64
	cell cell.ID
}

// a unit vector, the short way round: along the walk from a's middle on a map's own cells
func (s *System) wayBetween(a, b cell.ID) geom.Vec {
	from := s.grid.CellCenter(a)
	to := s.unwrap(from, s.grid.CellCenter(b))
	if s.lattice == nil {
		return s.wayAlong(from, a, b, to, 0)
	}
	d := geom.NewVec(to.X-from.X, to.Y-from.Y)
	if l := f32.Hypot(d.X, d.Y); l > 0 {
		d = geom.NewVec(d.X/l, d.Y/l)
	}
	return d
}

func (s *System) standing(cb *goke.CmdBuf, cursor *goke.Cursor) {
	if len(s.told) == 0 || s.hand.Slice(cursor) != nil {
		return
	}
	cells, bases, movers, zs := s.cell.Slice(
		cursor,
	), s.base.Slice(
		cursor,
	), s.mover.Slice(
		cursor,
	), s.z.Slice(
		cursor,
	)
	level := s.levels.Of(cursor)
	for i, id := range cursor.IDs {
		t, ok := s.told[id]
		if !ok || !t.aside {
			continue
		}
		of, ok := s.keep.Other(t.asideOf)
		if !ok {
			continue
		}
		m := bodies.Member{ID: id, Cell: cells[i].Cell, From: cells[i].Cell,
			Domain: unit.DomainAt(movers, i), Pos: bases[i].Pos,
			Round: bases[i].Caps&aabbworld.Round != 0, Vel: bases[i].Vel.Delta(),
			Facing: bases[i].Vel.Dir, Level: level}
		if zs != nil {
			m.Z = zs[i]
		}
		if movers != nil {
			m.Lift, m.Weight = movers[i].Lift, movers[i].Weight
		}
		if order, ok := s.keep.StepAside(m, of); ok {
			cb.AddOne(id, s.orderID, order)
		}
	}
}

type touching struct {
	self, other uid.UID64
	way         geom.Vec // self leaving other
	cell, from  cell.ID  // refused: the cell other holds, the one self was refused it from
	headOn      bool
	refused     bool
}

// each pair once: collision records a contact on the one that struck, or on both
func (s *System) feel() {
	clear(s.felt)
	for s.query.Paced(0); s.query.Next(); {
		cursor := s.query.Cursor()
		colls := s.coll.Slice(cursor)
		if colls == nil {
			continue
		}
		for i, id := range cursor.IDs {
			for _, c := range colls[i].Contacts() {
				// a unit learns by striking, not by leaning on a neighbour
				if c.Terrain || c.Other == 0 || c.Resting {
					continue
				}
				pair := [2]uid.UID64{min(id, c.Other), max(id, c.Other)}
				if !s.felt[pair] {
					s.felt[pair] = true
					s.touched = append(s.touched, touching{self: id, other: c.Other, way: c.Normal})
				}
			}
		}
	}
}

func (s *System) touch(cb *goke.CmdBuf, d time.Duration) {
	hosted := s.Touches != nil && !s.Touches.Empty()
	tick := s.Tick.Of(d)
	clear(s.felt)
	for _, t := range s.touched {
		if t.refused {
			s.felt[[2]uid.UID64{t.self, t.other}] = true
		}
	}
	for _, t := range s.touched {
		self, ok := s.keep.Other(t.self)
		other, found := s.keep.Other(t.other)
		if !ok || !found || self.Domain&other.Domain == 0 {
			continue
		}
		cell, from := other.Cell, self.Cell
		if t.refused {
			cell, from = t.cell, t.from
		}
		head := t.headOn || t.refused && s.felt[[2]uid.UID64{t.other, t.self}] ||
			!t.refused && headOn(self, other, t.way)
		s.fire(tick, hosted, self, other, t.way, cell, head)
		s.fire(tick, hosted, other, self, geom.NewVec(-t.way.X, -t.way.Y), from, head)
	}
}

func (s *System) fire(
	tick host.Tick,
	hosted bool,
	self, other bodies.Body,
	way geom.Vec,
	cell cell.ID,
	head bool,
) {
	t := order.Touch{
		Self:           self.ID,
		Other:          other.ID,
		Way:            way,
		Moving:         self.Moving,
		OtherMoving:    other.Moving,
		GivingWay:      self.GivingWay,
		OtherGivingWay: other.GivingWay,
		LastGoal:       self.LastGoal,
		Ally: owner.Allies(
			self.Owners,
			other.Owners,
		),
		Groupmate: self.Group != 0 && self.Group == other.Group,
		HeadOn: head && self.Moving &&
			other.Moving,
		WaitedOut: self.WaitedOut,
		Cornered:  self.Cornered,
	}
	t.Ahead, t.Along, t.SameWay = s.bearing(self, other, way)
	t.OtherTrailing = other.Trailing
	if self.Moving {
		t.OnMyGoal = s.keep.OnGoal(self, other)
		t.NearMyGoal = s.grid.Distance(other.Cell, self.Goal) <= nearGoal
		if !other.Moving {
			_, t.Room = s.keep.StepAside(other.Member(), self)
		}
		if self.Minded {
			if s.blocking == nil {
				s.blocking = map[uid.UID64]order.Blocked{}
			}
			s.blocking[self.ID] = blockedOf(t, cell)
		}
	}
	if hosted {
		s.Touches.Dispatch(tick, s.marksOf(self.ID), s.marksOf(other.ID), t)
	}
}

// cells from a unit's goal within which its group gathers
const nearGoal = 2

// the cosine of the eighth of a turn either side of a way, within which another lies ahead on it
// or goes it too
const quarterTurn = 0.7

// how other stands to self's way: ahead within a quarter turn of it, moving along it, its route
// leading that way too; with none, the same by self's facing, way leading self off other
func (s *System) bearing(self, other bodies.Body, way geom.Vec) (ahead, along, same bool) {
	w := self.Way
	if w == (geom.Vec{}) {
		f := self.Facing
		return way.X*f.X+way.Y*f.Y < 0, other.Vel.X*f.X+other.Vel.Y*f.Y > 0,
			other.Facing.X*f.X+other.Facing.Y*f.Y > 0
	}
	at := s.unwrap(self.At, other.At)
	d := geom.NewVec(at.X-self.At.X, at.Y-self.At.Y)
	ahead = d.X*w.X+d.Y*w.Y > quarterTurn*f32.Hypot(d.X, d.Y)
	along = other.Vel.X*w.X+other.Vel.Y*w.Y > 0
	same = other.Way.X*w.X+other.Way.Y*w.Y > quarterTurn
	return ahead, along, same
}

func (s *System) marksOf(id uid.UID64) host.Marks {
	if !s.marks.Seek(id) {
		return host.Marks{}
	}
	return s.Touches.Read(0, s.marksCols.Row(s.marks.Cursor()), int(s.marks.Cursor().Slot))
}

// way is the way a leaves b
func headOn(a, b bodies.Body, way geom.Vec) bool {
	towards := func(v, dir geom.Vec) bool {
		l := f32.Hypot(v.X, v.Y)
		return l > 1e-9 && (v.X*dir.X+v.Y*dir.Y)/l > 0.5
	}
	return a.Moving && b.Moving && towards(a.Vel, geom.NewVec(-way.X, -way.Y)) &&
		towards(b.Vel, way)
}

func (s *System) tell(cb *goke.CmdBuf, d time.Duration) {
	for s.query.Paced(d); s.query.Next(); {
		cursor := s.query.Cursor()
		if s.mind.Slice(cursor) == nil {
			continue
		}
		facts, orders := s.blocked.Slice(cursor), s.order.Slice(cursor)
		for i, id := range cursor.IDs {
			if b, ok := s.blocking[id]; ok && orders != nil {
				cb.AddOne(id, s.blockedID, b)
				continue
			}
			if facts == nil {
				continue
			}
			f := &facts[i]
			if f.Lasts -= d; f.Lasts > 0 && orders != nil {
				continue
			}
			cb.RemoveCompOne(id, s.blockedID)
		}
	}
	clear(s.blocking)
}

func (s *System) carryOut(
	m bodies.Member,
	o *order.MoveOrder,
	st steering.Helm,
	d time.Duration,
) (stop, held bool) {
	if t, ok := s.told[m.ID]; ok {
		switch {
		case t.stop:
			return true, false
		case t.aside:
			s.stepAside(m, o, t.asideOf)
		case t.detour:
			if other, ok := s.keep.Other(t.detourOf); ok &&
				s.keep.Detour(m, o, other) == spacing.GiveUp {
				return true, false
			}
		case t.pass:
			if other, ok := s.keep.Other(t.passOf); ok {
				s.keep.Pass(m, o, other)
			}
		case t.hold:
			if o.Holding <= 0 && !o.WaitedOut {
				o.Holding = spacing.StallAfter
			}
		case t.settle:
			if other, ok := s.keep.Other(t.settleBeside); ok {
				s.keep.Settle(m, o, other)
			}
		case t.trail:
			if other, ok := s.keep.Other(t.trailOf); ok && !behind(o, other) {
				if o.TrailFor == 0 { // a renewal goes on with the wait, a new trail starts it
					o.Trailed = 0
				}
				o.Trailing, o.TrailFor = other.ID, spacing.TrailMemory
				o.TrailPace = other.MaxSpeed * other.Share
				if other.Trailing { // a queue goes at the pace of its head
					o.TrailPace = min(o.TrailPace, other.TrailPace)
				}
			}
		}
	}
	if o.Holding <= 0 {
		return false, false
	}
	next, aloft := o.Target, cell.OnGround
	if o.Path.Index < o.Path.Length {
		next, aloft = o.Path.Steps[o.Path.Index], order.LevelAt(&o.Path, o.Path.Index)
	}
	if s.keep.MayStep(m, next, aloft, s.wayTo(m, next), nil) {
		o.Holding = 0
		return false, false
	}
	st.RequestSpeed(0)
	if o.Holding -= d; o.Holding <= 0 {
		o.Holding, o.WaitedOut = 0, true
	}
	return false, true
}

func (s *System) stepAside(m bodies.Member, o *order.MoveOrder, of uid.UID64) {
	other, ok := s.keep.Other(of)
	if !ok {
		return
	}
	aside, ok := s.keep.StepAside(m, other)
	if !ok {
		return
	}
	aside.Linger, aside.Face, aside.Group = spacing.YieldLinger, o.Face, o.Group
	aside.Party, aside.Formation = o.Party, o.Formation
	aside.Enqueue(order.Goal{Cell: o.Target, Spot: o.Spot, At: o.At})
	for _, g := range o.Waypoints[:o.Queued] {
		aside.Enqueue(g)
	}
	if o.Leg.Active {
		aside.Leg = o.Leg
	}
	*o = aside
}

// a unit vector: along the walk from where m stands on a map's own cells
func (s *System) wayTo(m bodies.Member, c cell.ID) geom.Vec {
	have := m.Centre()
	to := s.unwrap(have, s.place(c, s.offOf(m.Pos.Size)))
	if s.lattice == nil {
		return s.wayAlong(have, m.Cell, c, to, 0)
	}
	d := geom.NewVec(to.X-have.X, to.Y-have.Y)
	if l := f32.Hypot(d.X, d.Y); l > 0 {
		d = geom.NewVec(d.X/l, d.Y/l)
	}
	return d
}

func (s *System) gather(dst []bodies.Body) []bodies.Body {
	s.formed = s.formed[:0]
	for s.query.Paced(0); s.query.Next(); {
		cursor := s.query.Cursor()
		bases, orders, movers := s.base.Slice(cursor), s.order.Slice(cursor), s.mover.Slice(cursor)
		cells, owned, lasts := s.cell.Slice(
			cursor,
		), s.owners.Slice(
			cursor,
		), s.lastOrder.Slice(
			cursor,
		)
		zs, minded := s.z.Slice(cursor), s.mind.Slice(cursor) != nil
		steers, paces := s.steer.Slice(cursor), s.pace.Slice(cursor)
		level := s.levels.Of(cursor)
		if s.whole.Present(cursor) && (level < lod.Strategic || s.unfolded.Present(cursor)) {
			continue // its parts are the bodies there
		}
		for i, id := range cursor.IDs {
			pos := bases[i].Pos
			b := bodies.Body{
				ID:     id,
				At:     pos.Center(),
				Half:   geom.NewVec(pos.Size.X/2, pos.Size.Y/2),
				Round:  bases[i].Caps&aabbworld.Round != 0,
				Vel:    bases[i].Vel.Delta(),
				Domain: unit.DomainAt(movers, i),
				Moving: orders != nil,
				Cell:   cells[i].Cell,
				Minded: minded,
				Facing: bases[i].Vel.Dir,
			}
			b.Share, b.MaxSpeed, b.Level = 1, steers[i].MaxSpeed, level
			if paces != nil {
				b.Share = paces[i].Share
			}
			if zs != nil {
				b.Z = zs[i]
			}
			if movers != nil {
				b.Lift, b.Weight = movers[i].Lift, movers[i].Weight
			}
			if lasts != nil {
				b.Group = lasts[i].Group
			}
			if orders != nil {
				o := &orders[i]
				b.GivingWay, b.Goal, b.LastGoal = o.GivingWay, o.Target, o.Queued == 0
				b.Spot = s.goal(o.Target, targetLevel(o, cell.OnGround), o.Spot,
					s.offOf(pos.Size))
				b.WaitedOut, b.Cornered = o.WaitedOut, o.Cornered
				b.Trailing, b.TrailPace, b.Way = o.TrailFor > 0, o.TrailPace, o.Way
				if o.Kept && !b.Trailing { // kept by its formation, it is one of a queue
					b.Trailing, b.TrailPace = true, b.MaxSpeed*b.Share
				}
				b.Place = o.Place
				if o.Group != 0 {
					b.Group = o.Group
				}
				if o.Formation.Shape != order.NoFormation {
					s.formed = append(s.formed, id)
				}
			}
			if owned != nil {
				b.Owners = owned[i]
			}
			dst = append(dst, b)
		}
	}
	return dst
}

// goal is where a unit off its cells' middles by off stands on its goal c: at spot where it has
// one
func (s *System) goal(c cell.ID, l cell.Level, spot, off geom.Vec) geom.Vec {
	if spot == (geom.Vec{}) {
		if s.stands != nil {
			return s.placeOn(c, l, off)
		}
		// added in place: a call to place or NewVec takes it past the inliner's budget
		spot = s.grid.CellCenter(c)
		spot.X += off.X
		spot.Y += off.Y
	}
	return spot
}

// stands are where the board has whoever goes to a level of a cell stand, off the flights of
// steps over its middle (board.BoardRead's), by assertion
type stands interface {
	Stand(c cell.ID, l cell.Level) (geom.Vec, bool)
}

// placeOn is place on c's level l: where the board has whoever goes there stand, off the
// flights over its middle, else as place has it
func (s *System) placeOn(c cell.ID, l cell.Level, off geom.Vec) geom.Vec {
	if s.stands != nil {
		if at, ok := s.stands.Stand(c, l); ok {
			return geom.NewVec(at.X+off.X, at.Y+off.Y)
		}
	}
	return s.place(c, off)
}

// targetLevel is the level of o's target it is led onto: its route's last step's, else its
// order's, else on, where it stands
func targetLevel(o *order.MoveOrder, on cell.Level) cell.Level {
	if p := &o.Path; p.Length > 0 && p.Steps[p.Length-1] == o.Target {
		return order.LevelAt(p, p.Length-1)
	}
	return goalLevel(o.Level, on)
}

// goalLevel is the cell's level l names, on where it names either
func goalLevel(l order.Level, on cell.Level) cell.Level {
	if l == order.EitherLevel {
		return on
	}
	return cell.Level(l - order.OnGround)
}

// stepLevel is the level of p's step into c next, on where c is no step of it ahead
func stepLevel(p *order.Path, c cell.ID, on cell.Level) cell.Level {
	if p.Index < p.Length && p.Steps[p.Index] == c {
		return order.LevelAt(p, p.Index)
	}
	return on
}

// place is where a unit off its cells' middles by off stands on c: on its middle, the corner of
// the middle cells of an even footprint laid from c
func (s *System) place(c cell.ID, off geom.Vec) geom.Vec {
	m := s.grid.CellCenter(c)
	m.X += off.X // added in place: NewVec takes it past the inliner's budget
	m.Y += off.Y
	return m
}

// from is a point of the cell the footprint of a unit standing at p off by off is laid from
func (s *System) from(p, off geom.Vec) geom.Vec { return geom.NewVec(p.X-off.X, p.Y-off.Y) }

// offOf is how far off its cells' middles a unit of a box of size stands: unit.Offset of its
// footprint, none within a cell
func (s *System) offOf(size geom.Vec) geom.Vec {
	if max(size.X, size.Y) <= s.span {
		return geom.Vec{}
	}
	return s.offPast(size)
}

// offPast is offOf of a unit bigger than a cell, apart for offOf to inline
func (s *System) offPast(size geom.Vec) geom.Vec {
	return unit.Offset(s.grid, unit.Footprint(s.grid, size))
}

// the short way round on a wrapping axis
func (s *System) unwrap(have, to geom.Vec) geom.Vec {
	if s.space == nil {
		return to
	}
	return geom.NewVec(
		have.X+spacing.ShortestAxisDelta(have.X, to.X, s.space.Width, s.space.Edges.WrapsX()),
		have.Y+spacing.ShortestAxisDelta(have.Y, to.Y, s.space.Height, s.space.Edges.WrapsY()),
	)
}

const maxAhead = 8

func (s *System) drive(
	m bodies.Member,
	st steering.Helm,
	heading, have geom.Vec,
	route []geom.Vec,
	reach, speed float32,
) {
	at := lookahead(have, s.round(&m, have, route), reach)
	if at == have {
		s.keep.Steer(m, st, geom.Vec{}, speed)
		return
	}
	dir := geom.NewVec(at.X-have.X, at.Y-have.Y)
	s.keep.Steer(m, st, dir, speed*turnFactor(heading, dir))
}

// driveWalk is drive along the walk walkInto told last (roundWalk)
func (s *System) driveWalk(m bodies.Member, st steering.Helm, heading, have geom.Vec,
	route []geom.Vec, reach, speed float32) {
	s.rounds.walked = true
	s.drive(m, st, heading, have, route, reach, speed)
	s.rounds.walked = false
}

// driveAlong is drive along route as it is, led round nothing
func (s *System) driveAlong(m bodies.Member, st steering.Helm, heading, have geom.Vec,
	route []geom.Vec, reach, speed float32) {
	at := lookahead(have, route, reach)
	if at == have {
		s.keep.Steer(m, st, geom.Vec{}, speed)
		return
	}
	dir := geom.NewVec(at.X-have.X, at.Y-have.Y)
	s.keep.Steer(m, st, dir, speed*turnFactor(heading, dir))
}

// the turning radius at the current speed
func lookaheadReach(st steering.Helm, dt float32) float32 {
	if st.TurnRate <= 0 {
		return 0
	}
	return f32.Abs(st.Speed) * dt / st.TurnRate
}

// TurnCrawl is the share of speed kept through the sharpest turn.
const TurnCrawl = 0.2

func turnFactor(heading, dir geom.Vec) float32 {
	h, d := f32.Hypot(heading.X, heading.Y), f32.Hypot(dir.X, dir.Y)
	if h == 0 || d == 0 {
		return 1
	}
	return min(max((heading.X*dir.X+heading.Y*dir.Y)/(h*d), TurnCrawl), 1)
}

// the point reach along the polyline have → route[0] → route[1] …, or its end
func lookahead(have geom.Vec, route []geom.Vec, reach float32) geom.Vec {
	if len(route) == 0 {
		return have
	}
	if reach <= 0 {
		return route[0]
	}
	at := have
	for _, p := range route {
		dx, dy := p.X-at.X, p.Y-at.Y
		d := f32.Hypot(dx, dy)
		if d >= reach {
			if d == 0 {
				return p
			}
			return geom.NewVec(at.X+dx/d*reach, at.Y+dy/d*reach)
		}
		reach -= d
		at = p
	}
	return at
}

// beyond the plane through w perpendicular to from → w, or within reach of w
func passed(have, w, from geom.Vec, reach float32) bool {
	if f32.Hypot(have.X-w.X, have.Y-w.Y) <= max(reach, spacing.ArrivalEpsilon) {
		return true
	}
	ax, ay := w.X-from.X, w.Y-from.Y
	if ax == 0 && ay == 0 {
		return false
	}
	return (have.X-w.X)*ax+(have.Y-w.Y)*ay >= 0
}

// never below the speed braking would leave it at the arrival radius within
func approach(st steering.Helm, dist, within float32) float32 {
	brake := st.Braking()
	if brake <= 0 {
		return st.MaxSpeed
	}
	v := max(f32.Sqrt(2*brake*dist), f32.Sqrt(2*brake*within))
	return min(v, st.MaxSpeed)
}

type refusal struct {
	cell         cell.ID
	on           cell.Level
	held, corner bool
}

// every cell of the step is claimed, or none: an inactive Leg and why
func (s *System) reserveLeg(from, to order.Spot, id uid.UID64,
	domain cell.Domain) (order.Leg, refusal) {
	leg := order.Leg{From: from.C, To: to.C, FromOn: from.On, ToOn: to.On, Active: true}
	if s.lattice != nil {
		if c1, c2, diag := s.lattice.DiagonalNeighbors(from.C, to.C); diag {
			leg.C1, leg.C2, leg.Diagonal, leg.Decked = c1, c2, true, s.decked(from.C, to.C)
		}
	}
	held, n := order.Held(leg)
	for _, h := range held[1:n] {
		if !s.terrain.Kind(h.C).Admits(domain) {
			return order.Leg{}, refusal{cell: h.C, on: h.On}
		}
		if !s.occupancy.CanEnter(h.C, h.On, id, domain) {
			return order.Leg{}, refusal{cell: h.C, on: h.On, held: true, corner: h.C != to.C}
		}
	}
	for _, h := range held[:n] {
		s.occupancy.Enter(h.C, h.On, id, domain)
	}
	return leg, refusal{}
}

func (s *System) decked(from, to cell.ID) bool {
	r, ok := s.terrain.(interface{ LeadsOut(c, n cell.ID) bool })
	return ok && (r.LeadsOut(from, to) || r.LeadsOut(to, from))
}

// headAnew has every unit under orders, however its sector is ticked, go for its goals anew once
// the map's cells were laid anew: the step it takes let go where it stands, a goal whose cell
// lies no more in the cell now at the spot it stops on or at the place it was given for, its
// route searched again and what it learnt of the cells round it let go
func (s *System) headAnew() {
	for s.query.All(); s.query.Next(); {
		cur := s.query.Cursor()
		orders := s.order.Slice(cur)
		if orders == nil {
			continue
		}
		cells, movers, far := s.cell.Slice(cur), s.mover.Slice(cur), s.abstract.Present(cur)
		for i, id := range cur.IDs {
			o := &orders[i]
			if leg := &o.Leg; leg.Active && !far {
				on := leg.FromOn
				if cells[i].Cell == leg.To {
					on = leg.ToOn
				}
				s.releaseLeg(*leg, id)
				s.occupancy.Enter(cells[i].Cell, on, id, unit.DomainAt(movers, i))
				*leg = order.Leg{}
			}
			o.Target = s.found(o.Target, o.Spot, o.At)
			for k := range int(o.Queued) {
				g := &o.Waypoints[k]
				g.Cell = s.found(g.Cell, g.Spot, g.At)
			}
			o.Path.Length, o.Ask, o.Waited = 0, order.AskNone, 0
			o.Avoids, o.Toward, o.Stalled, o.Stalls = 0, 0, 0, 0
			order.Found(o)
		}
	}
}

// found is c where a cell lies there, else the cell at spot or at, the first of them given
func (s *System) found(c cell.ID, spot, at geom.Vec) cell.ID {
	if _, ok := s.mapped.KindOf(c); ok {
		return c
	}
	for _, p := range [2]geom.Vec{spot, at} {
		if p == (geom.Vec{}) {
			continue
		}
		if n, ok := s.grid.CellAt(p); ok {
			return n
		}
	}
	return c
}

func (s *System) admitsAll(cells []cell.ID, domain cell.Domain) bool {
	for _, c := range cells {
		if !s.terrain.Kind(c).Admits(domain) {
			return false
		}
	}
	return true
}

func (s *System) admitsLeg(leg order.Leg, domain cell.Domain) bool {
	held, n := order.Held(leg)
	for _, h := range held[1:n] {
		if !s.terrain.Kind(h.C).Admits(domain) {
			return false
		}
	}
	return true
}

func (s *System) releaseLeg(leg order.Leg, id uid.UID64) {
	held, n := order.Held(leg)
	for _, h := range held[:n] {
		s.occupancy.Leave(h.C, id)
	}
}

// the level id's sector is ticked at, Standard for a unit the system does not move
func (s *System) levelOf(id uid.UID64) lod.Level {
	if !s.outside.Seek(id) {
		return lod.Standard
	}
	return s.levels.Of(s.outside.Cursor())
}

func (s *System) ordered(id uid.UID64) bool {
	return s.outside.Seek(id) && s.order.At(s.outside.Cursor()) != nil
}

// after a Populate as after a Load; the cells the units stand on the board holds itself
func (s *System) seedLegs() {
	for s.query.All(); s.query.Next(); {
		cursor := s.query.Cursor()
		orders, movers := s.order.Slice(cursor), s.mover.Slice(cursor)
		if orders == nil {
			continue
		}
		for i, id := range cursor.IDs {
			if orders[i].Leg.Active {
				held, n := order.Held(orders[i].Leg)
				for _, h := range held[:n] {
					s.occupancy.Enter(h.C, h.On, id, unit.DomainAt(movers, i))
				}
			}
		}
	}
}
