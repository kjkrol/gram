package spacing

import (
	"slices"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation/internal/bodies"
	"github.com/kjkrol/gram/plugins/navigation/internal/order"
	"github.com/kjkrol/uid"
)

// StallAfter is how long a unit comes no nearer its next cell, at the pace the ground lawfully
// leaves it, before it counts as held.
const StallAfter = time.Second

// TrailMemory is how long a unit goes on trailing one it last touched or had within a body's reach
// ahead.
const TrailMemory = 500 * time.Millisecond

// the longest a wait on one trailed is no stall: a dead queue unwinds by the trails lapsing,
// this is the safety
const maxTrailWait = 30 * time.Second

// whether o waits on the one it trails, among x's bodies, while they are under way
func trailing(x *bodies.Index, o *order.MoveOrder) bool {
	if o.TrailFor <= 0 || o.Trailed >= maxTrailWait {
		return false
	}
	b, ok := x.Of(o.Trailing)
	return ok && b.Alive()
}

// Room is how far behind the one ahead of it, middle to middle, a member of formation f keeps:
// its body and the gap beside it, as many times as f's spacing.
func Room(m bodies.Member, f order.Formation) float32 {
	h := half(m)
	return f.Apart() * (2*max(h.X, h.Y) + gapFor(h))
}

// the one ahead of o's unit m in its formation, among x's bodies, whose pace it keeps: under
// their order still, within two rooms of them, or so near that shedding its lawful speed down to
// theirs takes the way left to its room; not while they wait for a cell m holds, met where two
// ways merge
func pacer(x *bodies.Index, m bodies.Member, o *order.MoveOrder) (bodies.Body, bool) {
	room := Room(m, o.Formation)
	if o.Place < 2 || o.Lag >= max(2*room, room+braking(m, m.MaxSpeed*m.Share)) ||
		m.Pressed && m.PressedBy == o.AheadOf {
		return bodies.Body{}, false
	}
	b, ok := x.Of(o.AheadOf)
	return b, ok && b.Moving
}

// how much way m takes to shed a ground speed v: the steering brakes the speed asked, which the
// ground's share scales
func braking(m bodies.Member, v float32) float32 {
	if m.Brake <= 0 || m.Share <= 0 {
		return 0
	}
	return v * v / (2 * m.Brake * m.Share)
}

// no faster than b, the one ahead of m in its formation, goes its way, but for what m's braking
// sheds over the way left to its room behind them: braking as they brake, it stops a room short
func keepPace(m bodies.Member, o *order.MoveOrder, b bodies.Body, dir geom.Vec,
	speed float32) float32 {
	v, ok := speedAlong(b, dir, m.Facing)
	if !ok || m.Share <= 0 {
		return speed
	}
	if left := o.Lag - Room(m, o.Formation); left > 0 && m.Brake > 0 {
		v = f32.Sqrt(v*v + 2*m.Brake*m.Share*left)
	}
	return min(speed, v/m.Share)
}

// the cosine of the eighth of a turn either side of a unit's way within which another lies ahead
// of it, as a trail takes ahead
const quarterTurn = 0.7

// whether d, leading from a unit to another, leads ahead of it within a quarter turn about dir,
// or its facing with none: one beside it in a crowd keeps no pace of it
func ahead(d, dir, facing geom.Vec) bool {
	if dir == (geom.Vec{}) {
		dir = facing
	}
	return d.X*dir.X+d.Y*dir.Y > quarterTurn*f32.Hypot(d.X, d.Y)*f32.Hypot(dir.X, dir.Y)
}

// b's ground speed along dir, or along facing with none, none against it; false with neither
func speedAlong(b bodies.Body, dir, facing geom.Vec) (float32, bool) {
	if dir == (geom.Vec{}) {
		dir = facing
	}
	n := f32.Hypot(dir.X, dir.Y)
	if n == 0 {
		return 0, false
	}
	return max(0, (b.Vel.X*dir.X+b.Vel.Y*dir.Y)/n), true
}

const maxStalls = 5

const asideTime = 400 * time.Millisecond

// roundTime is how long a unit steps round one standing on a map's own cells: its walk runs on
// through the other within the cell, no route round it, and turning at a crawl spends asideTime
const roundTime = 3 * asideTime

// how much of the way to its goal a unit keeps while it steps round someone
const asideGoal = 0.5

// OpenOccupancy holds no cell for anyone: a search blind to the others.
type OpenOccupancy struct{}

func (OpenOccupancy) CanEnter(cell.ID, cell.Level, uid.UID64, cell.Domain) bool { return true }
func (OpenOccupancy) Enter(cell.ID, cell.Level, uid.UID64, cell.Domain)         {}
func (OpenOccupancy) Leave(cell.ID, uid.UID64)                                  {}
func (OpenOccupancy) Holders(cell.ID, func(uid.UID64, cell.Domain, cell.Level)) {}
func (OpenOccupancy) Release(func(uid.UID64) bool)                              {}

// BodyKeeping keeps units apart by their boxes, several standing in one cell (BodySpacing).
type BodyKeeping struct {
	finder  *Finder
	grid    grid.Grid
	terrain cell.Terrain
	space   *aabbworld.Space      // nil: flat and open
	ground  func() ground.Heights // nil, or giving nil: level
	index   bodies.Index
	avoid   avoiding
	// the one takes asks about and whether every cell so far takes it
	taker bodies.Member
	taken bool
	take  func(cell.ID) // the method value, bound once
	// over a map's own cells the ground's share is priced from whichever neighbour the unit
	// faces, so a share of 0 is no sign its own step is refused
	mapped bool
}

var _ Keeping = (*BodyKeeping)(nil)

// NewBodyKeeping keeps the bodies apart over finder's board and space, on ground's heights.
func NewBodyKeeping(
	finder *Finder,
	space *aabbworld.Space,
	ground func() ground.Heights,
) *BodyKeeping {
	k := &BodyKeeping{
		finder:  finder,
		grid:    finder.grid,
		terrain: finder.Terrain,
		space:   space,
		ground:  ground,
		index:   bodies.NewIndex(finder.grid),
	}
	_, k.mapped = grid.MappedOf(finder.grid)
	k.take = k.takeCell
	k.avoid.bind(finder, &Answers{})
	return k
}

// WithAnswers has k keep its searches' answers in a, which other keepings may share.
func (k *BodyKeeping) WithAnswers(a *Answers) *BodyKeeping {
	k.avoid.bind(k.finder, a)
	return k
}

func (k *BodyKeeping) Occupancy() cell.Occupancy { return k.finder.Occupancy }

func (k *BodyKeeping) Begin(gather func([]bodies.Body) []bodies.Body) {
	k.index.Build(gather(k.index.Bodies[:0]))
}

// the short way round on a wrapping axis
func (k *BodyKeeping) delta(a, b geom.Vec) geom.Vec {
	if k.space == nil {
		return geom.NewVec(b.X-a.X, b.Y-a.Y)
	}
	w, h, e := k.space.Bounds()
	return geom.NewVec(
		ShortestAxisDelta(a.X, b.X, w, e.WrapsX()),
		ShortestAxisDelta(a.Y, b.Y, h, e.WrapsY()),
	)
}

func (k *BodyKeeping) fold(p geom.Vec) geom.Vec {
	if k.space == nil {
		return p
	}
	w, h, e := k.space.Bounds()
	if e.WrapsX() {
		p = geom.NewVec(wrapAxis(p.X, float32(w)), p.Y)
	}
	if e.WrapsY() {
		p = geom.NewVec(p.X, wrapAxis(p.Y, float32(h)))
	}
	return p
}

func wrapAxis(v, size float32) float32 {
	v = f32.Mod(v, size)
	if v < 0 {
		v += size
	}
	return v
}

func half(m bodies.Member) geom.Vec { return geom.NewVec(m.Pos.Size.X/2, m.Pos.Size.Y/2) }

func (k *BodyKeeping) Orders(members []bodies.Member, cmd order.MoveTo, issue func(bodies.Member,
	order.MoveOrder)) {
	at := cmd.At
	var spots []placed
	if at == (geom.Vec{}) {
		at = k.middleOf(cmd.Cell, cmd.Level)
		spots = k.toldPlace(members, cmd.Cell, cmd.Level)
	}
	if spots == nil {
		spots, _ = k.place(members, at, cmd.Cell, cmd.Level)
	}
	for i, p := range spots {
		m := members[i]
		if !p.ok {
			continue
		}
		if cmd.Append && m.Order != nil {
			m.Order.Enqueue(order.Goal{Cell: p.cell, Spot: p.spot, At: at, Level: p.level})
			continue
		}
		issue(m, order.MoveOrder{Target: p.cell, Level: p.level, Spot: p.spot, At: at, Leg: m.Leg})
	}
}

func (k *BodyKeeping) On(m bodies.Member, c cell.ID, level order.Level) bool {
	return k.finder.on(m, c, level)
}

func (k *BodyKeeping) Look(m bodies.Member, at geom.Vec) order.MoveOrder {
	here := m.Centre()
	stop := here
	if v := f32.Hypot(m.Vel.X, m.Vel.Y); v > 0 && m.Brake > 0 {
		d := v / (2 * m.Brake)
		stop = k.fold(geom.NewVec(here.X+m.Vel.X*d, here.Y+m.Vel.Y*d))
	}
	if !k.fits(m, stop, m.Z, nil) {
		stop = here
	}
	cell, ok := CellOf(k.grid, k.terrain, stop, &m.Z)
	if !ok {
		cell = m.Cell
	}
	return order.MoveOrder{Target: cell, Spot: stop, At: stop, Face: at}
}

func (k *BodyKeeping) Ready(m bodies.Member, o *order.MoveOrder) {
	if o.Spot != (geom.Vec{}) {
		return
	}
	k.placeAgain(m, o, nil)
}

func (k *BodyKeeping) placeAgain(m bodies.Member, o *order.MoveOrder, struck []bodies.Body) {
	at := o.At
	var spots []placed
	if at == (geom.Vec{}) {
		at = k.middleOf(o.Target, o.Level)
		if struck == nil {
			spots = k.toldPlace([]bodies.Member{m}, o.Target, o.Level)
		}
	}
	if spots == nil {
		spots, _ = k.placeClearOf([]bodies.Member{m}, at, o.Target, o.Level, struck)
	}
	p := spots[0]
	if !p.ok {
		p = placed{spot: k.middleOf(o.Target, o.Level), cell: o.Target, level: o.Level}
	}
	if p.cell != o.Target || p.level != o.Level {
		o.Path, o.Leg = order.Path{}, order.Leg{}
		order.Found(o)
	}
	o.Target, o.Spot, o.At, o.Level = p.cell, p.spot, at, p.level
}

func (k *BodyKeeping) Route(m bodies.Member, from cell.ID, o *order.MoveOrder) (order.Path, bool) {
	return k.avoid.route(k.finder, m, from, o)
}

func (k *BodyKeeping) Lost(
	m bodies.Member,
	from cell.ID,
	o *order.MoveOrder,
	waited time.Duration,
) (cell.ID, order.Path, bool, bool) {
	if waited < TargetWaitTimeout {
		return 0, order.Path{}, true, false
	}
	body, failed := k.finder.bodyOf(m), false
	for _, c := range k.finder.tilesRound(o.Target, m.Domain, m.Domain) {
		if c == from {
			o.Level = order.EitherLevel
			return c, order.Path{}, false, true
		}
		// a search for a tile no route reaches runs over every cell the unit reaches: once one
		// found none, the hierarchy serving its class says which tiles are as far out of reach
		if failed && m.Hierarchy != nil &&
			!k.finder.Reaches(m.Hierarchy, m.Domain, body, from, c) {
			continue
		}
		if p, ok := k.finder.FindPath(m.ID, m.Domain, body, from, c, order.EitherLevel); ok {
			o.Spot, o.Level = geom.Vec{}, order.EitherLevel
			return c, p, false, true
		}
		failed = true
	}
	return 0, order.Path{}, false, false
}

// while m steps round someone it struck, or touches someone, it never moves into them; trailing
// someone, it goes no faster than they go its way, nor near the one ahead of it in its formation
// but for closing on its room behind them
func (k *BodyKeeping) Steer(m bodies.Member, st steering.Helm, dir geom.Vec, speed float32) {
	if o := m.Order; o != nil && o.TrailFor > 0 {
		speed = k.trail(m, o.Trailing, dir, speed)
	}
	if o := m.Order; o != nil {
		if b, ok := pacer(&k.index, m, o); ok && ahead(k.delta(m.Centre(), b.At), dir, m.Facing) {
			speed, o.Kept = keepPace(m, o, b, dir, speed), true
		}
	}
	if o := m.Order; o != nil && o.AsideFor > 0 {
		if o.Aside == (geom.Vec{}) {
			speed = 0
		}
		d := o.Aside
		if n := f32.Hypot(dir.X, dir.Y); n > 0 {
			d = geom.NewVec(d.X+dir.X/n*asideGoal, d.Y+dir.Y/n*asideGoal)
		}
		if into := -(d.X*o.Struck.X + d.Y*o.Struck.Y); into > 0 {
			d = geom.NewVec(d.X+o.Struck.X*into, d.Y+o.Struck.Y*into)
		}
		n := f32.Hypot(d.X, d.Y)
		if n > f32.Eps(asideGoal) && k.takes(m, geom.NewVec(d.X/n, d.Y/n)) {
			dir = geom.NewVec(d.X/n, d.Y/n)
		}
		dir, speed = clearOf(m.Facing, dir, speed, o.Struck)
	}
	if m.Touching.X != 0 {
		dir, speed = clearOf(m.Facing, dir, speed, geom.NewVec(m.Touching.X, 0))
	}
	if m.Touching.Y != 0 {
		dir, speed = clearOf(m.Facing, dir, speed, geom.NewVec(0, m.Touching.Y))
	}
	if dir != (geom.Vec{}) {
		st.Request(dir)
	}
	st.RequestSpeed(speed)
}

// no more than the ground speed of whom m trails along dir, or along its facing with none: a
// speed is asked before the ground's share, which motion scales it by
func (k *BodyKeeping) trail(m bodies.Member, whom uid.UID64, dir geom.Vec, speed float32) float32 {
	b, ok := k.index.Of(whom)
	if !ok || m.Share <= 0 {
		return speed
	}
	if v, ok := speedAlong(b, dir, m.Facing); ok {
		return min(speed, v/m.Share)
	}
	return speed
}

// the way and speed that keep clear of one touched, n leading off them: facing into them it turns
// on the spot, a way straight through them is none, and a turn that would swing it through them
// sets off round their far side
func clearOf(facing, dir geom.Vec, speed float32, n geom.Vec) (geom.Vec, float32) {
	facingInto := facing.X*n.X+facing.Y*n.Y < -0.01
	if facingInto {
		speed = 0
	}
	l := f32.Hypot(dir.X, dir.Y)
	if l == 0 {
		return dir, speed
	}
	if into := -(dir.X*n.X + dir.Y*n.Y); into > 0 {
		dir = geom.NewVec(dir.X+n.X*into, dir.Y+n.Y*into)
	}
	along := f32.Hypot(dir.X, dir.Y)
	if along < 0.01*l {
		return geom.Vec{}, 0
	}
	dir = geom.NewVec(dir.X/along, dir.Y/along)
	if facingInto || facing == (geom.Vec{}) {
		return dir, speed
	}
	// the steering turns the short way, which half round runs through them
	mid := geom.NewVec(facing.X+dir.X, facing.Y+dir.Y)
	if w := f32.Hypot(mid.X, mid.Y); w < 1e-3 || mid.X*n.X+mid.Y*n.Y < -0.01*w {
		return n, speed
	}
	return dir, speed
}

func (k *BodyKeeping) Watch(
	m bodies.Member,
	o *order.MoveOrder,
	toward cell.ID,
	want geom.Vec,
	d time.Duration,
) {
	if o.AsideFor = max(o.AsideFor-d, 0); o.AsideFor == 0 {
		o.Aside, o.Struck = geom.Vec{}, geom.Vec{}
	}
	c := m.Centre()
	dist := f32.Hypot(want.X-c.X, want.Y-c.Y)
	if m.Cell == o.Toward && toward != o.Toward {
		o.Stalls = 0
	}
	if toward != o.Toward || o.Closest == 0 && o.Stalled == 0 {
		o.Toward, o.Closest, o.Stalled, o.Trailed = toward, dist, 0, 0
		return
	}
	// headway is a quarter of the way the ground lawfully lets it make in StallAfter, no more than
	// the one it trails, or keeps the pace of, lawfully makes, and at most a quarter of its body
	pace := m.MaxSpeed * m.Share
	if o.TrailFor > 0 {
		pace = min(pace, o.TrailPace)
	}
	b, paced := pacer(&k.index, m, o)
	if paced {
		pace = min(pace, b.MaxSpeed*b.Share)
	}
	need := min(min(m.Pos.Size.X, m.Pos.Size.Y)/4, pace*float32(StallAfter.Seconds())/4)
	if dist < o.Closest-need {
		o.Closest, o.Stalled, o.Trailed = dist, 0, 0
		return
	}
	if m.Share == 0 && !k.mapped { // the ground refusing the step is no stall of the unit's
		return
	}
	if trailing(&k.index, o) {
		o.Trailed += d
		return
	}
	if paced || o.HeadWaits { // the formation waits as one
		return
	}
	if o.Stalled += d; o.Stalled >= StallAfter {
		o.Bumped, o.Stalled, o.Struck, o.Hit, o.HitUnit, o.AsideFor = true, 0, geom.Vec{}, 0, false,
			0
	}
}

func (k *BodyKeeping) Bump(m bodies.Member, o *order.MoveOrder) BumpAnswer {
	if o.Struck == (geom.Vec{}) {
		if o.Stalls++; o.Stalls > maxStalls {
			return GiveUp
		}
		if t := m.Touching; k.mapped && t != (geom.Vec{}) {
			// pressed against one standing on its walk, which runs on through it within the
			// cell: no route round it to plan, it steps round it
			l := f32.Hypot(t.X, t.Y)
			k.stepRound(m, o, geom.NewVec(t.X/l, t.Y/l), true)
			return CarryOn
		}
		o.Path, o.Leg, o.Closest = order.Path{}, order.Leg{}, f32.Inf(1)
		return CarryOn
	}
	k.stepRound(m, o, o.Struck, true)
	return CarryOn
}

// going round again one it knew stands there, the last step round over, is no headway: a stall
func (k *BodyKeeping) Detour(m bodies.Member, o *order.MoveOrder, other bodies.Body) BumpAnswer {
	if !other.Moving && other.Domain&m.Domain != 0 {
		if slices.Contains(o.Met[:o.Mets], other.ID) && o.AsideFor == 0 {
			if o.Stalls++; o.Stalls > maxStalls {
				return GiveUp
			}
		}
		order.Meet(o, other.ID)
		if c, ok := k.grid.CellAt(other.At); ok && c != o.Target && c != m.Cell {
			order.Learn(o, c)
			if o.Path.Index < o.Path.Length &&
				slices.Contains(o.Path.Steps[o.Path.Index:o.Path.Length], c) ||
				o.Leg.Active && o.Leg.To == c {
				o.Path, o.Leg = order.Path{}, order.Leg{}
			}
		}
	}
	if n := k.wayOff(m, other); n != (geom.Vec{}) {
		k.stepRound(m, o, n, !other.Moving || !k.mapped)
	}
	return CarryOn
}

func (k *BodyKeeping) Pass(m bodies.Member, o *order.MoveOrder, other bodies.Body) {
	if n := k.wayOff(m, other); n != (geom.Vec{}) {
		k.stepRound(m, o, n, !k.mapped)
	}
}

// square off the side of other m is least into, as collision parts two boxes, or along the line
// between them, as it parts two round ones; zero on top of each other
func (k *BodyKeeping) wayOff(m bodies.Member, other bodies.Body) geom.Vec {
	d := k.delta(other.At, m.Centre())
	if l := f32.Hypot(d.X, d.Y); m.Round && other.Round && l > 0 {
		return geom.NewVec(d.X/l, d.Y/l)
	}
	h := half(m)
	intoX := h.X + other.Half.X - f32.Abs(d.X)
	intoY := h.Y + other.Half.Y - f32.Abs(d.Y)
	switch {
	case d == (geom.Vec{}):
		return geom.Vec{}
	case intoX < intoY:
		return geom.NewVec(f32.Copysign(1, d.X), 0)
	default:
		return geom.NewVec(0, f32.Copysign(1, d.Y))
	}
}

// head on, to the left of the way off, so two meeting head on pass; where round lets it, the
// side its way leads to (its goal's before it was led), or the other where that side is refused,
// else it stands: two meeting on a map's narrow strips, one stepping to the other's side walked
// beside it for good. What its way leads off is no obstacle and is stepped round by none: the
// goal's straight line ran through the walls of a house its way leads out of by its stairs
func (k *BodyKeeping) stepRound(m bodies.Member, o *order.MoveOrder, n geom.Vec, round bool) {
	at := m.Centre()
	goal := o.Way
	if goal == (geom.Vec{}) {
		goal = k.delta(at, k.goalOf(o))
	} else if goal.X*n.X+goal.Y*n.Y >= 0 {
		o.Struck = geom.Vec{}
		return
	}
	aside := geom.NewVec(-n.Y, n.X)
	l := f32.Hypot(goal.X, goal.Y)
	if round && l > f32.Eps(max(f32.Abs(at.X), f32.Abs(at.Y))) &&
		(aside.X*goal.X+aside.Y*goal.Y)/l < -0.2 {
		aside = geom.NewVec(-aside.X, -aside.Y)
	}
	if !k.takes(m, aside) {
		aside = geom.NewVec(-aside.X, -aside.Y)
		if !round || !k.takes(m, aside) {
			aside = geom.Vec{}
		}
	}
	o.Struck, o.Aside, o.AsideFor = n, aside, asideTime
	if k.mapped && round {
		o.AsideFor = roundTime
	}
}

func (k *BodyKeeping) takes(m bodies.Member, dir geom.Vec) bool {
	h := half(m)
	reach := 2*max(h.X, h.Y) + gapFor(h)
	c := m.Centre()
	at := k.fold(geom.NewVec(c.X+dir.X*reach, c.Y+dir.Y*reach))
	k.taker, k.taken = m, true
	k.grid.CellsUnder(bodies.BoxAt(at, h), k.take)
	ok := k.taken
	for _, s := range [4][2]float32{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		if _, in := k.grid.CellAt(k.fold(geom.NewVec(at.X+s[0]*h.X, at.Y+s[1]*h.Y))); !in {
			ok = false
		}
	}
	return ok
}

func (k *BodyKeeping) takeCell(c cell.ID) {
	m := &k.taker
	k.taken = k.taken && k.terrain.Kind(c).Admits(m.Domain) && k.finder.asides(*m, c)
}

func (k *BodyKeeping) met(o *order.MoveOrder) []bodies.Body {
	var out []bodies.Body
	for _, id := range o.Met[:o.Mets] {
		if b, ok := k.index.Of(id); ok {
			out = append(out, b)
		}
	}
	return out
}

func (k *BodyKeeping) goalOf(o *order.MoveOrder) geom.Vec {
	if o.Spot != (geom.Vec{}) {
		return o.Spot
	}
	return k.middleOf(o.Target, o.Level)
}

// flighted is where the board has whoever goes to a level of a cell stand off the flights of
// steps over its middle, and whether a place lies off them (board.BoardRead's), by assertion
type flighted interface {
	Stand(c cell.ID, l cell.Level) (geom.Vec, bool)
	OffFlights(c cell.ID, l cell.Level, p geom.Vec, by float32) bool
}

// middleOf is where a unit sent to c's level stands with no spot of its own: where the board
// has it stand off the flights over c's middle on that level, else on the middle
func (k *BodyKeeping) middleOf(c cell.ID, level order.Level) geom.Vec {
	if at, told := k.standOf(c, level); told {
		return at
	}
	return k.grid.CellCenter(c)
}

// toldPlace is the place the board has one unit alone sent to c's level stand on, taken as it
// is; nil for more units or none told: sought round on a grid, it lay past a flight, reached
// from nowhere on that level
func (k *BodyKeeping) toldPlace(units []bodies.Member, c cell.ID, level order.Level) []placed {
	at, told := k.standOf(c, level)
	if !told || len(units) != 1 {
		return nil
	}
	return []placed{{spot: at, cell: c, level: level, ok: true}}
}

// standOf is where the board has a unit sent to c's level stand off the flights over c's
// middle; false where it tells none
func (k *BodyKeeping) standOf(c cell.ID, level order.Level) (geom.Vec, bool) {
	if f, ok := k.terrain.(flighted); ok && level != order.EitherLevel {
		return f.Stand(c, cell.Level(level-order.OnGround))
	}
	return geom.Vec{}, false
}

// wholeFloor reports whether c's level is a room's floor over the whole cell: every place of the
// cell lies on it, another storey over it or not
func (k *BodyKeeping) wholeFloor(c cell.ID, level order.Level) bool {
	b, ok := k.terrain.(interface{ Built(c cell.ID) cell.Built })
	if !ok || level == order.EitherLevel || level == order.OnGround {
		return false
	}
	built := b.Built(c)
	f := built.On(cell.Level(level - order.OnGround))
	return f.Room() && f.Width == 0
}

// reaching is whether the ways into a level of a cell lead to a place round its flights of
// steps (board.BoardRead's), by assertion
type reaching interface {
	LeadsIn(c cell.ID, l cell.Level, p geom.Vec, by float32) bool
}

// reached reports whether a box half across comes to p on c's level from the ways into it,
// where its level is told
func (k *BodyKeeping) reached(c cell.ID, level order.Level, p, half geom.Vec) bool {
	f, ok := k.terrain.(reaching)
	if !ok || level == order.EitherLevel {
		return true
	}
	return f.LeadsIn(c, cell.Level(level-order.OnGround), p, max(half.X, half.Y))
}

// offFlights reports whether a box half across at p lies off the flights of steps of c's
// level, where its level is told
func (k *BodyKeeping) offFlights(c cell.ID, level order.Level, p, half geom.Vec) bool {
	f, ok := k.terrain.(flighted)
	if !ok || level == order.EitherLevel {
		return true
	}
	return f.OffFlights(c, cell.Level(level-order.OnGround), p, max(half.X, half.Y))
}

// YieldLinger is how long a unit stands where it stepped aside before it goes on.
const YieldLinger = time.Second

// never called: the open occupancy refuses nobody
func (k *BodyKeeping) Blocked(bodies.Member, *order.MoveOrder, cell.ID, cell.Level,
	time.Duration) (uid.UID64, bool) {
	return 0, false
}

func (k *BodyKeeping) ByContact() bool { return true }

func (k *BodyKeeping) Within(m bodies.Member) float32 {
	return min(ArrivalEpsilon, min(m.Pos.Size.X, m.Pos.Size.Y)/4)
}

func (k *BodyKeeping) MayStep(m bodies.Member, _ cell.ID, _ cell.Level, heading geom.Vec,
	near *bodies.Nearby) bool {
	if near == nil {
		near = &k.index.Own
	}
	c, h := m.Centre(), half(m)
	feel := gapFor(h) / 4
	ahead := geom.NewVec(c.X+heading.X*feel, c.Y+heading.Y*feel)
	for _, i := range near.Near(&k.index, bodies.BoxAt(ahead, k.nearHalf(h))) {
		b := &k.index.Bodies[i]
		if b.ID == m.ID || b.Domain&m.Domain == 0 {
			continue
		}
		d := k.delta(c, b.At)
		if d.X*heading.X+d.Y*heading.Y > 0 &&
			!bodies.Apart(k.delta(ahead, b.At), h, b.Half, m.Round && b.Round, 0) {
			return false
		}
	}
	return true
}

func (k *BodyKeeping) nearHalf(h geom.Vec) geom.Vec {
	return geom.NewVec(h.X+k.index.Largest, h.Y+k.index.Largest)
}

func (k *BodyKeeping) Other(id uid.UID64) (bodies.Body, bool) { return k.index.Of(id) }

// square to the line between them, the side m stands on first
func (k *BodyKeeping) asides(m bodies.Member, asker bodies.Body) [2]geom.Vec {
	here, h := m.Centre(), half(m)
	way := k.delta(asker.At, here)
	if l := f32.Hypot(way.X, way.Y); l > f32.Eps(max(f32.Abs(here.X), f32.Abs(here.Y))) {
		way = geom.NewVec(way.X/l, way.Y/l)
	} else {
		way = geom.NewVec(1, 0)
	}
	across := geom.NewVec(-way.Y, way.X)
	off := k.delta(asker.At, here)
	side := off.X*across.X + off.Y*across.Y
	sign := float32(1)
	if side < 0 {
		sign = -1
	}
	reach := spanAcross(h, across)
	if m.Round {
		reach = min(h.X, h.Y)
	}
	clear := asker.Extent(across) + reach + gapFor(h)/4
	var out [2]geom.Vec
	for i, step := range [2]float32{sign * (clear - f32.Abs(side)), -sign * (clear +
		f32.Abs(side))} {
		if f32.Abs(step) < gapFor(h)/4 {
			step = f32.Copysign(gapFor(h)/4, step)
		}
		out[i] = k.fold(geom.NewVec(here.X+across.X*step, here.Y+across.Y*step))
	}
	return out
}

func spanAcross(h, a geom.Vec) float32 { return h.X*f32.Abs(a.X) + h.Y*f32.Abs(a.Y) }

func (k *BodyKeeping) open(m bodies.Member, p geom.Vec) (ground bool, in uid.UID64, taken bool) {
	cell, ok := CellOf(k.grid, k.terrain, p, &m.Z)
	if !ok || !k.fits(m, p, m.Z, nil) || !k.finder.asides(m, cell) || k.drops(m, p) {
		return false, 0, false
	}
	h := half(m)
	for _, i := range k.index.Near(bodies.BoxAt(p, k.nearHalf(h))) {
		b := &k.index.Bodies[i]
		if b.ID != m.ID && b.Domain&m.Domain != 0 &&
			!bodies.Apart(k.delta(p, b.At), h, b.Half, m.Round && b.Round, 0) {
			return true, b.ID, true
		}
	}
	return true, 0, false
}

func (k *BodyKeeping) StepAside(m bodies.Member, of bodies.Body) (order.MoveOrder, bool) {
	for _, p := range k.asides(m, of) {
		if ground, _, taken := k.open(m, p); !ground || taken {
			continue
		}
		cell, _ := CellOf(k.grid, k.terrain, p, &m.Z)
		o := order.MoveOrder{Target: cell, Spot: p, At: p, GivingWay: true}
		if m.Facing != (geom.Vec{}) {
			here := m.Centre()
			o.Face = geom.NewVec(here.X+m.Facing.X*16, here.Y+m.Facing.Y*16)
		}
		return o, true
	}
	return order.MoveOrder{}, false
}

func (k *BodyKeeping) OnGoal(self, other bodies.Body) bool {
	return !bodies.Apart(k.delta(self.Spot, other.At), self.Half, other.Half,
		self.Round && other.Round, gapFor(self.Half))
}

func (k *BodyKeeping) Settle(m bodies.Member, o *order.MoveOrder, other bodies.Body) bool {
	k.placeAgain(m, o, append(k.met(o), other))
	return true
}

// drops reports whether m would step aside off a map's storey, its railing or not: it stands at
// p half its height or more under or over where it stands
func (k *BodyKeeping) drops(m bodies.Member, p geom.Vec) bool {
	if _, mapped := grid.MappedOf(k.grid); !mapped || m.Lift > 0 || k.ground == nil {
		return false
	}
	surfaces, ok := k.ground().(ground.Surfaces)
	if !ok {
		return false
	}
	floor, _ := surfaces.Surface(p, m.Domain, m.Z.Altitude, m.Z.Reach())
	return f32.Abs(floor-m.Z.Altitude) > m.Z.Height/2
}
