package terrain

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/uid"
)

var _ goke.System = (*builtSystem)(nil)

type builtSystem struct {
	cells *Cells
	space func() *aabbworld.Space

	query *goke.Query
	on    goke.Comp[cell.On]
	floor goke.OptComp[cell.Floor]
	wall  goke.OptComp[cell.Wall]
	rail  goke.OptComp[cell.Rail]
	base  goke.OptComp[entity.Base]
	lie   goke.OptComp[entity.Lie]

	now, last []site
	raw       []site // as the entities have it, before the rules
	walked    []site // as the entities were last walked, in the walk's order
	checked   uint64
	laid      bool // after the first gathering a broken bridge no longer panics
}

type site struct {
	cell  cell.ID
	built cell.Built
}

// BuiltSystem gathers what the entities standing on the cells build onto the cells' entities
// every step; space is the world's, where Standing finds them.
func (t *Cells) BuiltSystem(space func() *aabbworld.Space) goke.System {
	return &builtSystem{cells: t, space: space}
}

func (s *builtSystem) Init(si *goke.SysInit) {
	s.query = si.NewQueryBuilder(&s.on).
		Optional(&s.floor).Optional(&s.wall).Optional(&s.rail).
		Optional(&s.base).Optional(&s.lie).
		Build()
	st := s.cells.store
	for st.builts.All(); st.builts.Next(); {
		cur := st.builts.Cursor()
		plots, builts := st.plot.Slice(cur), st.built.Slice(cur)
		for i := range builts {
			if builts[i] != (cell.Built{}) {
				s.last = append(s.last, site{plots[i].Cell, builts[i]})
			}
		}
	}
	slices.SortFunc(s.last, bySite)
	s.cells.built, s.cells.railed = len(s.last), railed(s.last)
	s.cells.decked(s.last)
	s.cells.limit(s.last)
	s.cells.standing = s
}

func (s *builtSystem) Update(*goke.CmdBuf, time.Duration) {
	s.now = s.now[:0]
	for s.query.All(); s.query.Next(); {
		cur := s.query.Cursor()
		ons, floors, walls := s.on.Slice(cur), s.floor.Slice(cur), s.wall.Slice(cur)
		rails := s.rail.Slice(cur)
		if floors == nil && walls == nil && rails == nil {
			continue
		}
		s.lay(floors, rails, s.base.Slice(cur), s.lie.Slice(cur))
		for i := range ons {
			var b cell.Built
			if floors != nil {
				s.storeyed(cur.IDs[i], floors[i])
				*b.Storey(floors[i].Storey) = floors[i]
			}
			if walls != nil {
				b.Wall = walls[i]
			}
			if rails != nil {
				b.Rail = rails[i]
			}
			s.refuse(cur.IDs[i], b)
			for k := range uint8(cell.Storeys) {
				if f := b.Storey(k); f.Allows == 0 {
					*f = cell.Floor{}
				}
			}
			if b.Wall.Keeps == 0 {
				b.Wall = cell.Wall{}
			}
			if b.Rail.Keeps == 0 {
				b.Rail = cell.Rail{}
			}
			if b != (cell.Built{}) {
				s.now = append(s.now, site{ons[i].Cell, b})
			}
		}
	}
	// the same pieces walked in the same order over the same cells gather to the same: with
	// thousands standing for good (a map's bridges and tunnels) the sort was most of a step
	if s.laid && s.cells.version == s.checked && slices.Equal(s.now, s.walked) {
		return
	}
	s.walked = append(s.walked[:0], s.now...)
	if !slices.IsSortedFunc(s.now, bySite) {
		slices.SortFunc(s.now, bySite)
	}
	s.now = gather(s.now)
	for k := range s.now {
		b := &s.now[k].built
		if b.Rail.Keeps == 0 {
			continue
		}
		if s.cells.mapped != nil {
			continue // a map's storey is railed along its ways, wherever they lead
		}
		if _, through, _ := s.cells.run(b.Floor); !through || !band(b.Floor) {
			b.Rail = cell.Rail{} // a railing stands along a band carrying someone through alone
		}
	}
	if s.laid && s.cells.version == s.checked && slices.Equal(s.now, s.raw) {
		return
	}
	s.raw = append(s.raw[:0], s.now...)
	s.cells.keepBridges(s.now, !s.laid && s.cells.fresh)
	s.laid = true
	if slices.Equal(s.now, s.last) {
		s.checked = s.cells.version
		return
	}
	changed := false
	set := func(c cell.ID, b cell.Built) {
		i, ok := s.cells.Ordinal(c)
		if !ok {
			return
		}
		if p := s.cells.store.builtOf(i); p != nil && *p != b {
			*p = b
			s.cells.touch(c)
			changed = true
		}
	}
	j := 0
	for _, l := range s.last {
		for j < len(s.now) && s.now[j].cell < l.cell {
			j++
		}
		if j == len(s.now) || s.now[j].cell != l.cell {
			set(l.cell, cell.Built{})
		}
	}
	for _, n := range s.now {
		set(n.cell, n.built)
	}
	if changed {
		s.cells.version++
	}
	s.cells.built, s.cells.railed = len(s.now), railed(s.now)
	s.cells.decked(s.now)
	s.cells.limit(s.now)
	s.now, s.last = s.last, s.now
	s.checked = s.cells.version
}

func (s *builtSystem) lay(floors []cell.Floor, rails []cell.Rail, bases []entity.Base,
	lies []entity.Lie) {
	if floors == nil || lies == nil {
		return
	}
	for i := range floors {
		f := &floors[i]
		if f.Width <= 0 || f.Links == 0 {
			lies[i] = entity.Lie{}
			continue
		}
		d, through, ok := s.cells.run(*f)
		if !ok {
			lies[i] = entity.Lie{}
			continue
		}
		step := s.cells.lattice.Step(d)
		l := f32.Hypot(step.X, step.Y)
		lie := entity.Lie{Length: l, Width: f.Width}
		switch {
		case !through: // a head: from the middle into the bridge
			lie.Length, lie.Ahead = l/2, l/4
		case rails != nil && rails[i].Keeps != 0 && f.Allows != 0:
			lie.Edged, lie.Edge = true, rails[i].Height
		}
		lies[i] = lie
		if bases != nil {
			bases[i].Vel.Dir = geom.NewVec(step.X/l, step.Y/l)
		}
	}
}

func (s *builtSystem) storeyed(id uid.UID64, f cell.Floor) {
	if f.Storey >= cell.Storeys {
		panic(fmt.Sprintf("board: entity %d's floor is storey %d, a cell has %d", id, f.Storey,
			cell.Storeys))
	}
}

func (s *builtSystem) refuse(id uid.UID64, b cell.Built) {
	f, gap := b.Floor, b.Wall.Gap
	for k := range uint8(cell.Storeys) {
		if g := b.Storey(k); g.Allows != 0 {
			f = *g
		}
	}
	switch {
	case f.Sunk() && f.Clear <= 0:
		panic(fmt.Sprintf("board: entity %d's floor is sunk %v with no room over it: give it "+
			"Clear", id, -f.Height))
	case f.Standing && f.Clear <= 0:
		panic(fmt.Sprintf("board: entity %d's floor stands a room of no height: give it Clear",
			id))
	case f.Door.Width < 0 || f.Door.Height < 0:
		panic(fmt.Sprintf("board: entity %d's floor has a door %v wide and %v tall", id,
			f.Door.Width, f.Door.Height))
	case f.Load < 0:
		panic(fmt.Sprintf("board: entity %d's floor bears %v kg", id, f.Load))
	case f.Walls < 0:
		panic(fmt.Sprintf("board: entity %d's floor has walls %v thick", id, f.Walls))
	case gap.Width < 0 || gap.Height < 0:
		panic(fmt.Sprintf("board: entity %d's wall has a gap %v wide and %v tall", id,
			gap.Width, gap.Height))
	case f.Width < 0:
		panic(fmt.Sprintf("board: entity %d's floor is %v wide", id, f.Width))
	case f.Width > 0 && f.Links == 0:
		panic(fmt.Sprintf("board: entity %d's floor is a band running nowhere: give it Links", id))
	case f.Width > 0 && f.Width > s.widest(f.Links):
		panic(fmt.Sprintf("board: entity %d's floor is %v wide, its cell lets it be %v", id,
			f.Width, s.widest(f.Links)))
	}
}

func (s *builtSystem) widest(links cell.Links) float32 {
	g := s.cells.lattice
	if s.cells.mapped != nil {
		return f32.Inf(1) // a map's storey is as wide as its ways
	}
	if g == nil {
		return s.cells.grid.CellSpan()
	}
	most := f32.Inf(1)
	for i := range g.Directions() {
		if !links.Has(i) {
			continue
		}
		if !g.Corner(i) {
			return g.CellSpan()
		}
		st := g.Step(i)
		most = min(most, f32.Hypot(st.X, st.Y))
	}
	return most
}

func railed(sites []site) int {
	n := 0
	for _, s := range sites {
		if s.built.Rail.Keeps != 0 {
			n++
		}
	}
	return n
}

// whatever stands on a cell lies at its middle
func (s *builtSystem) standing(c cell.ID, each func(uid.UID64)) {
	space := s.space()
	if space == nil {
		return
	}
	middle := s.cells.grid.CellCenter(c)
	box := geom.NewAABBAt(geom.NewVec(middle.X-0.5, middle.Y-0.5), 1, 1)
	space.Query(box, aabbworld.AnyCapability, func(id uid.UID64) {
		if !s.query.SeekH(id) && !s.query.Seek(id) {
			return
		}
		if s.on.At(s.query.Cursor()).Cell == c {
			each(id)
		}
	})
}

func bySite(a, b site) int { return cmp.Compare(a.cell, b.cell) }

func gather(sites []site) []site {
	out := sites[:0]
	for _, s := range sites {
		if n := len(out); n > 0 && out[n-1].cell == s.cell {
			o := &out[n-1].built
			for k := range uint8(cell.Storeys) {
				join(o.Storey(k), s.built.Storey(k))
			}
			if s.built.Wall.Keeps != 0 {
				o.Wall.Height = tallest(o.Wall, s.built.Wall)
				o.Wall.Gap = narrowest(o.Wall, s.built.Wall)
				o.Wall.Keeps |= s.built.Wall.Keeps
			}
			o.Rail.Keeps |= s.built.Rail.Keeps
			o.Rail.Height = max(o.Rail.Height, s.built.Rail.Height)
			continue
		}
		out = append(out, s)
	}
	return out
}

// join has a carry what b carries too, two floors of one storey on a cell
func join(a, b *cell.Floor) {
	switch {
	case b.Allows == 0:
		return
	case a.Allows == 0:
		*a = *b
		return
	}
	a.Width, a.Load = widest(*a, *b), strongest(*a, *b)
	a.Allows |= b.Allows
	if a.Height < 0 || b.Height < 0 {
		a.Height = min(a.Height, b.Height)
	} else {
		a.Height = max(a.Height, b.Height)
	}
	a.Graded = a.Graded || b.Graded
	a.Thickness, a.Clear = max(a.Thickness, b.Thickness), max(a.Clear, b.Clear)
	a.Walls = max(a.Walls, b.Walls)
	a.Pace = max(a.Pace, b.Pace)
	a.Links |= b.Links
	a.Standing = a.Standing || b.Standing
	if b.Door.Width > a.Door.Width {
		a.Door = b.Door
	}
}

func widest(a, b cell.Floor) float32 {
	switch {
	case b.Allows == 0:
		return a.Width
	case a.Allows == 0:
		return b.Width
	case a.Width == 0 || b.Width == 0:
		return 0
	}
	return max(a.Width, b.Width)
}

// a Load of 0 bears anyone: two floors bear whom the stronger does
func strongest(a, b cell.Floor) float32 {
	switch {
	case b.Allows == 0:
		return a.Load
	case a.Allows == 0:
		return b.Load
	case a.Load == 0 || b.Load == 0:
		return 0
	}
	return max(a.Load, b.Load)
}

// a Height of 0 stands at every height
func tallest(a, b cell.Wall) float32 {
	switch {
	case a.Keeps == 0:
		return b.Height
	case a.Height == 0 || b.Height == 0:
		return 0
	}
	return max(a.Height, b.Height)
}

// whoever passes two walls fits both their gaps: none where either has none
func narrowest(a, b cell.Wall) cell.Gap {
	switch {
	case a.Keeps == 0:
		return b.Gap
	case a.Gap.Width <= 0 || b.Gap.Width <= 0:
		return cell.Gap{}
	}
	height := min(a.Gap.Height, b.Gap.Height)
	if a.Gap.Height == 0 || b.Gap.Height == 0 {
		height = max(a.Gap.Height, b.Gap.Height) // a gap of no height is open at every height
	}
	return cell.Gap{Width: min(a.Gap.Width, b.Gap.Width), Height: height}
}
