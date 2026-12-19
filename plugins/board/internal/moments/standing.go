package moments

import (
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/uid"
)

var _ goke.System = (*standingSystem)(nil)

// takes unit.Entered off: whoever moves a unit into another cell puts it on after this pass
type standingSystem struct {
	r     *Rules
	paced goke.Opt

	query    *goke.Query
	base     goke.Comp[world.Base]
	at       goke.Comp[unit.At]
	mover    goke.OptComp[unit.Mover]
	pace     goke.OptComp[steering.Pace]
	marks    goke.OptComp[tag.Tags[unit.States]]
	z        goke.OptComp[world.Z]
	abstract goke.OptComp[sector.Abstract]
	unfolded goke.OptComp[world.Unfolded]

	ids    []uid.UID64
	bases  []world.Base
	ats    []unit.At
	movers []unit.Mover
	zs     []world.Z
	states []tag.Tags[unit.States]
	about  func(i int) unit.Standing // bound once
	cols   *cgoke.Columns
	dirs   []geom.Vec  // a lattice's directions, each of length 1; nil on a map's own cells
	roomed grid.Roomed // a lattice rooms hang on, whose rooms' ways are their own
	walk   []geom.Vec  // the places of a walk the grid tells, kept for the next
	span   float32     // a cell's, past which a unit's footprint may be laid off its middle
}

func newStandingSystem(r *Rules) *standingSystem {
	s := &standingSystem{r: r, span: r.grid.CellSpan()}
	s.about = s.standing
	s.roomed, _ = grid.RoomedOf(r.grid)
	if l, ok := grid.LatticeOf(r.grid); ok {
		for i := range l.Directions() {
			step := l.Step(i)
			length := f32.Hypot(step.X, step.Y)
			s.dirs = append(s.dirs, geom.NewVec(step.X/length, step.Y/length))
		}
	}
	return s
}

// the neighbour of c nearest the way v points, as grid.Nearest finds it, over a lattice's unit
// vectors kept
func (s *standingSystem) nearest(c cell.ID, v geom.Vec) int {
	if s.dirs == nil || s.roomed != nil && s.roomed.Hung(c) {
		return grid.Nearest(s.r.grid, c, v)
	}
	best, most := 0, f32.Inf(-1)
	for i, d := range s.dirs {
		if dot := d.X*v.X + d.Y*v.Y; dot > most {
			best, most = i, dot
		}
	}
	return best
}

func (s *standingSystem) Init(si *goke.SysInit) {
	qb := si.NewQueryBuilder(&s.base, &s.at)
	s.cols = cgoke.NewColumns(qb)
	s.cols.Own(&s.mover)
	s.cols.Own(&s.pace)
	s.cols.Own(&s.marks)
	s.cols.Own(&s.z)
	s.cols.Own(&s.abstract)
	s.cols.Own(&s.unfolded)
	s.r.standing.Bind(s.cols)
	if s.paced != nil {
		qb.With(s.paced)
	}
	s.query = qb.Build()
}

func (s *standingSystem) Update(cb *goke.CmdBuf, d time.Duration) {
	hosted := !s.r.standing.Empty()
	var tick host.Tick
	if hosted {
		tick = s.r.tick.Of(d)
		tick.Places = s.r.places
	}
	for s.query.Paced(d); s.query.Next(); {
		cursor := s.query.Cursor()
		s.ids, s.bases, s.ats, s.movers = cursor.IDs, s.base.Slice(
			cursor,
		), s.at.Slice(
			cursor,
		), s.mover.Slice(
			cursor,
		)
		s.zs = s.z.Slice(cursor)
		s.states = s.marks.Slice(cursor)
		for i := range s.states {
			s.states[i] = s.states[i].Without(unit.Entered)
		}
		abstract := s.abstract.Present(cursor)
		switch paces := s.pace.Slice(cursor); {
		case paces == nil || s.movers == nil:
		case abstract: // travelling the abstract graph, slowed by nothing
			for i := range paces {
				paces[i].Share = 1
			}
		default:
			for i := range paces {
				paces[i].Share = s.share(i)
			}
		}
		// on no cell: off the cells on the abstract graph, or an aggregate its parts stand for
		if abstract || s.unfolded.Present(cursor) {
			continue
		}
		if s.r.Log != nil {
			for i := range s.ids {
				s.logFall(i)
			}
		}
		if hosted {
			s.r.standing.Run(tick, s.cols.Row(cursor), len(cursor.IDs), s.about)
		}
	}
}

// the share of its top speed the i-th unit keeps: the ground under it, on its level, at the
// slope of the step ahead: the one it is led into, when that lies within a quarter turn of the
// way it goes, else the neighbour the way it goes
func (s *standingSystem) share(i int) float32 {
	b := &s.bases[i]
	at := b.Pos.Center()
	if max(b.Pos.Size.X, b.Pos.Size.Y) > s.span {
		at = s.laid(&b.Pos)
	}
	c, ok := s.r.grid.CellAt(at)
	if !ok {
		return 1
	}
	feet, reach := s.feet(i)
	kind, level := s.r.cells.Read().KindOn(c, at, feet, reach, s.r.level)
	if level != cell.OnGround {
		// on a band across a corner of the cell under it: the step is the band's own cell's
		if on, _, ok := s.r.cells.Read().LevelFor(at, feet, reach, s.r.level); ok {
			c = on
		}
	}
	step := cell.Step{From: c, To: c, Level: level, Kind: kind, Domain: unit.DomainAt(s.movers, i)}
	dir := b.Vel.Dir
	if b.Vel.Value < 0 { // backing away: up or down the way it goes, not the way it faces
		dir = geom.NewVec(-dir.X, -dir.Y)
	}
	if s.r.Climb != nil && s.r.cells.Read().Flights() {
		// on a flight of steps its own slope, however graded the floor it leads onto, from as
		// its front comes onto it, and off a landing as its front leaves it: a step's rise at a
		// run would lift it in a tick
		half := max(b.Pos.Size.X, b.Pos.Size.Y) / 2
		on := false
		for _, p := range [2]geom.Vec{at, geom.NewVec(at.X+dir.X*half, at.Y+dir.Y*half)} {
			if slope, ok := s.r.Climb(p, feet, reach, dir); ok &&
				(!on || math.Abs(slope) > math.Abs(step.Slope)) {
				step.Kind.Graded, step.Slope, on = false, slope, true
			}
		}
		if on {
			return float32(cell.PaceOf(s.r.Mobility, step))
		}
	}
	if !kind.Graded && s.r.rise != nil {
		n, led := s.led(i, c, dir)
		if !led {
			n, led = s.r.grid.Toward(c, s.nearest(c, dir))
		}
		if led && n != c {
			step.Slope = s.r.rise(c, n, level)
		}
	}
	return float32(cell.PaceOf(s.r.Mobility, step))
}

// the cell the i-th unit is led into from c: c itself for a step within it, on the level as the
// planner prices it, or a neighbour it goes the way of: within a quarter turn of the step on a
// lattice, of the walk the grid tells from where it stands on a map's own cells
func (s *standingSystem) led(i int, c cell.ID, dir geom.Vec) (cell.ID, bool) {
	next := s.ats[i].Next
	switch next {
	case 0:
		return 0, false
	case c:
		return c, true
	}
	k, ok := grid.Way(s.r.grid, c, next)
	if !ok {
		return 0, false
	}
	// a door or a doorway of a room hung on the lattice is walked as the grid tells it
	if s.dirs == nil || k >= len(s.dirs) || s.roomed != nil && s.roomed.Hung(c) {
		return next, s.walks(i, c, k, next, dir)
	}
	d := s.dirOf(c, k)
	if d.X*dir.X+d.Y*dir.Y <= 0 {
		return 0, false
	}
	return next, true
}

// walks reports whether the way dir points lies within a quarter turn of the walk from the i-th
// unit's place in c into its k-th neighbour next: of the way to one of the walk's first places
// past where it stands, the line it keeps to among them
func (s *standingSystem) walks(i int, c cell.ID, k int, next cell.ID, dir geom.Vec) bool {
	at := s.bases[i].Pos.Center()
	s.walk = s.r.grid.Into(c, at, k, s.walk[:0])
	tried := 0
	for _, p := range s.walk {
		d := p.Sub(at)
		if d.X*d.X+d.Y*d.Y < walkNear*walkNear {
			continue
		}
		if d.X*dir.X+d.Y*dir.Y > 0 {
			return true
		}
		if tried++; tried == walkAhead {
			break
		}
	}
	return len(s.walk) > 0 && tried == 0
}

// how many of a walk's places a unit may go the way of and be led along it: the first may lie
// across the line from where it stands
const walkAhead = 2

// how near a place of the walk lies to the unit, world units, to tell no way: the place of the
// line it stands on
const walkNear = 0.5

// the way from c to its k-th neighbour, of length 1
func (s *standingSystem) dirOf(c cell.ID, k int) geom.Vec {
	if s.dirs != nil {
		return s.dirs[k]
	}
	step := s.r.grid.StepOf(c, k)
	length := f32.Hypot(step.X, step.Y)
	return geom.NewVec(step.X/length, step.Y/length)
}

func (s *standingSystem) logFall(i int) {
	st := s.standing(i)
	if !unit.Fallen().Holds(st) || s.r.told[st.ID] {
		return
	}
	if s.r.told == nil {
		s.r.told = map[uid.UID64]bool{}
	}
	s.r.told[st.ID] = true
	s.r.Log.Printf("entity %d fell into the %s at cell %d", st.ID, st.Kind.Name, st.Cell)
}

func (s *standingSystem) standing(i int) unit.Standing {
	pos := &s.bases[i].Pos
	at := pos.Center()
	if max(pos.Size.X, pos.Size.Y) > s.span {
		at = s.laid(pos)
	}
	c, ok := s.r.grid.CellAt(at)
	if !ok {
		c = s.ats[i].Cell
	}
	cells := s.r.cells.Read()
	feet, reach := s.feet(i)
	level := float32(0)
	if s.r.level != nil {
		level = s.r.level(c)
	}
	return unit.Standing{ID: s.ids[i], Cell: c, Kind: cells.KindFor(c, at, feet, reach, s.r.level),
		States: cells.States(c), Box: s.bases[i].Pos.AABB.AABB, Heading: s.bases[i].Vel.Dir,
		Domain:   unit.DomainAt(s.movers, i),
		Airborne: s.states != nil && s.states[i].Has(unit.Airborne), Feet: feet, Level: level,
		Reach: reach}
}

// laid is a point of the cell the footprint of a unit bigger than a cell at pos is laid from; a
// unit within a cell's is its middle, read inline
func (s *standingSystem) laid(pos *world.Position) geom.Vec {
	return unit.LaidFrom(s.r.grid, pos.Size, pos.Center())
}

func (s *standingSystem) feet(i int) (float32, float32) {
	if s.zs == nil {
		return f32.Inf(-1), 0
	}
	return s.zs[i].Altitude, s.zs[i].Reach()
}
