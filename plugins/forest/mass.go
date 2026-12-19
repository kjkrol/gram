package forest

import (
	"cmp"
	"slices"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// massing keeps, by stretch of a forest, which trees of its massed stands stand within it, the
// forest's massed trees growing all round them, and which stretches have those standing as
// entities, seen at the close scale
type massing struct {
	p  *Plugin
	at map[place]*massed
	// the stretch an Unfold was last asked of, whether one was, and whether it is a preview for
	// the sheets
	asked          uid.UID64
	known, preview bool
	// the steps the plugin took, and a count of the stretches worked out
	step, gens uint64
	// how far round a sector the outlines change what stands within it, worked out once
	round float32
	// a load restored the entities: which stand within the forest is read off them anew
	restored bool
	// how the cells stand to the plantings, as a stretch's trees are worked out
	cells map[cellKey]uint8
}

// place is a stretch of a forest: the forest and the sector
type place struct {
	whole  uid.UID64
	sector int
}

// massed is a stretch of a forest's trees within it, by planting a bit a plot, as worked out
// with the outlines' count round it at stamp, gen telling it from those worked out before; was
// those within it before, till the stretch's entities follow; laid whether they stand as
// entities, since the step laidAt; cast the gen whose shadows the light holds, 0 for none
type massed struct {
	at     place
	box    geom.AABB
	roles  tag.Tags[cond.Roles]
	centre geom.Vec
	stamp  uint64
	gen    uint64
	within map[*planting][]uint64
	was    map[*planting][]uint64
	used   uint64
	laid   bool
	laidAt uint64
	cast   uint64
}

// standing reports whether the trees within e stand as entities at the step now, spawned before
func (e *massed) standing(now uint64) bool { return e.laid && now > e.laidAt }

// the eight ways round a tree the forest's massed trees are asked for
var around = [8][2]float32{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}

// any reports whether a stand is massed
func (m *massing) any() bool {
	for _, pl := range m.p.stands.made {
		if pl.massed {
			return true
		}
	}
	return false
}

// playedBy reports whether a forest playing roles plants a massed stand
func (m *massing) playedBy(roles tag.Tags[cond.Roles]) bool {
	for _, pl := range m.p.stands.made {
		if pl.massed && roles.Has(pl.role) {
			return true
		}
	}
	return false
}

// previewing reports whether the stretch the Unfold u tells of is a preview for the sheets
func (m *massing) previewing(u world.Unfold) bool {
	if id, _ := u.Subject(); id != m.asked || !m.known {
		st, ok := m.p.worldPlugin.Read(0).Unfolding(id)
		m.asked, m.known, m.preview = id, true, ok && st.Preview
	}
	return m.preview
}

// deep reports whether the tree on the k-th plot of pl in the forest whole's part box of sector
// stands within the forest
func (m *massing) deep(pl *planting, whole uid.UID64, sector int, box geom.AABB, k int) bool {
	return m.of(whole, sector, box).has(m, pl, k)
}

// of is the stretch of whole in sector over box, worked out anew where the outlines round it
// changed since
func (m *massing) of(whole uid.UID64, sector int, box geom.AABB) *massed {
	if m.at == nil {
		m.at = map[place]*massed{}
	}
	at := place{whole: whole, sector: sector}
	e := m.at[at]
	stamp := m.p.worldPlugin.Read(0).Outlines().Changes().Round(sector, m.reach())
	if e != nil && e.stamp == stamp && e.box == box {
		e.used = m.step
		return e
	}
	if e == nil {
		e = &massed{at: at}
		if pt, ok := m.p.farTrees.part(whole, sector); ok {
			e.roles, e.centre = pt.roles, pt.centre
		}
		m.at[at] = e
	} else if e.was == nil {
		e.was = e.within
	}
	m.gens++
	e.box, e.stamp, e.gen, e.used = box, stamp, m.gens, m.step
	e.within = map[*planting][]uint64{}
	return e
}

// has reports whether e holds the tree on pl's k-th plot within the forest, those of pl worked
// out as first asked
func (e *massed) has(m *massing, pl *planting, k int) bool {
	bits, ok := e.within[pl]
	if !ok {
		bits = m.work(pl, e)
		e.within[pl] = bits
	}
	return bits != nil && bits[k/64]&(1<<(k%64)) != 0
}

// work is the trees of pl within the forest's stretch e, a bit a plot
func (m *massing) work(pl *planting, e *massed) []uint64 {
	whole, sector := e.at.whole, e.at.sector
	clear(m.cells)
	bits := make([]uint64, (len(pl.plots)+63)/64)
	for k := range pl.plots {
		if !pl.sown(whole, sector, e.box, k) || pl.drawn(whole, sector, e.box, k) < 0 {
			continue
		}
		if m.surrounded(pl, whole, e.roles, pl.spot(e.box, k)) {
			bits[k/64] |= 1 << (k % 64)
		}
	}
	return bits
}

// surrounded reports whether a tree of pl at spot has the forest whole's massed trees growing
// all round it, the forest playing roles
func (m *massing) surrounded(pl *planting, whole uid.UID64, roles tag.Tags[cond.Roles],
	spot geom.Vec) bool {
	d := pl.reach()
	for _, u := range around {
		if !m.grown(whole, roles, geom.NewVec(spot.X+u[0]*d, spot.Y+u[1]*d)) {
			return false
		}
	}
	return true
}

// grown reports whether a tree of one of the massed stands of the forest whole, playing roles,
// grows at q: within the forest, on a cell it grows on, clear of ways, decks and outlines, on
// ground one of its kinds grows at
func (m *massing) grown(whole uid.UID64, roles tag.Tags[cond.Roles], q geom.Vec) bool {
	if !m.p.farTrees.holds(whole, q) {
		return false
	}
	bd := m.p.board.Read(0).Board()
	c, ok := bd.Grid.CellAt(q)
	if !ok {
		return false
	}
	for _, pl := range m.p.stands.made {
		if !pl.massed || !roles.Has(pl.role) {
			continue
		}
		switch m.cellOf(bd, pl, c) {
		case cellBare:
		case cellClear:
			if pl.grownAt(q) {
				return true
			}
		default:
			if pl.grows(q) && pl.grownAt(q) {
				return true
			}
		}
	}
	return false
}

// how a cell stands to a planting: none of it grows a tree of it, all of it does, or a tree
// grows on some of it
const (
	cellMixed uint8 = 1 + iota
	cellBare
	cellClear
)

// cellKey is a cell as a planting asks it
type cellKey struct {
	c  cell.ID
	pl *planting
}

// cellOf is how the cell c stands to pl: bare of its kinds of cells, clear where no way runs
// across it or a neighbour, no deck lies over it and no outline within pl's widest crown of it,
// on a lattice; mixed otherwise
func (m *massing) cellOf(bd *board.BoardRead, pl *planting, c cell.ID) uint8 {
	if m.cells == nil {
		m.cells = map[cellKey]uint8{}
	}
	key := cellKey{c: c, pl: pl}
	if got, ok := m.cells[key]; ok {
		return got
	}
	got := cellMixed
	if _, lattice := grid.LatticeOf(bd.Grid); lattice {
		got = pl.clearOn(bd, c)
	}
	m.cells[key] = got
	return got
}

// clearOn is how the lattice's cell c stands to pl: cellBare where pl grows nothing on its kind,
// cellClear where it grows a tree anywhere on it
func (pl *planting) clearOn(bd *board.BoardRead, c cell.ID) uint8 {
	if len(pl.cells) > 0 && !slices.Contains(pl.cells, bd.Bare(c).Name) {
		return cellBare
	}
	if bd.Way(c).Runs() || bd.NearDeck(bd.Grid.CellCenter(c)) {
		return cellMixed
	}
	for j := range bd.Grid.Degree(c) {
		if n, ok := bd.Grid.Toward(c, j); ok && bd.Way(n).Runs() {
			return cellMixed
		}
	}
	w, h := bd.Grid.CellBounds()
	mid := bd.Grid.CellCenter(c)
	grown := crownBox(mid, max(w, h)+pl.widest())
	if pl.p.covers(grown) {
		return cellMixed
	}
	return cellClear
}

// reach is how far round a sector the outlines change which trees stand within it: the
// farthest a massed tree is asked round and the widest crown asked of the outlines there
func (m *massing) reach() float32 {
	if m.round == 0 {
		for _, pl := range m.p.stands.made {
			if pl.massed {
				m.round = max(m.round, pl.reach()+pl.spacing+pl.widest())
			}
		}
	}
	return m.round
}

// standing reports whether the trees within the forest's part pt of sector stand as entities,
// spawned before the last step
func (m *massing) standing(pt farPart, sector int) bool {
	e := m.at[place{whole: pt.whole, sector: sector}]
	return e != nil && e.standing(m.step)
}

// massSystem has the trees within a forest's massed stands stand as entities where their
// sector is seen at the close scale and no entity at the standard one, and has a stretch's
// entities follow which of its trees stand within it as the outlines change
type massSystem struct {
	p     *Plugin
	trees *goke.Query
	base  goke.Comp[world.Base]
	of    goke.Comp[world.PartOf]
	// the outlines' changes as the stretches were last asked about
	outlines uint64
	blocks   []light.Block
}

func (s *massSystem) Init(si *goke.SysInit) {
	s.trees = si.NewQueryBuilder(&s.base, &s.of).Build()
}

func (s *massSystem) Update(cb *goke.CmdBuf, _ time.Duration) {
	m := &s.p.mass
	m.step++
	if !m.any() {
		return
	}
	s.p.farTrees.cut()
	read := s.p.worldPlugin.Read(0)
	if m.restored {
		m.restored = false
		s.uncast()
		clear(m.at)
		s.relay()
	}
	near := read.CloseSectors()
	var leaving []place
	for at, e := range m.at {
		switch {
		case !e.laid:
		case !read.Unfolded(at.whole, at.sector):
			e.laid = false
		case !held(near, at.sector):
			leaving = append(leaving, at)
		}
	}
	if len(leaving) > 0 {
		slices.SortFunc(leaving, byPlace)
		s.takeIn(cb, leaving)
	}
	for _, i := range near {
		for _, pt := range s.p.farTrees.partsIn(i) {
			if !m.playedBy(pt.roles) || !read.Unfolded(pt.whole, i) {
				continue
			}
			e := m.of(pt.whole, i, pt.box)
			if e.laid {
				continue
			}
			s.stand(e, func(pl *planting, k int) bool { return e.has(m, pl, k) })
			e.laid, e.laidAt = true, m.step
		}
	}
	if changes := read.Outlines().Changes(); changes.Any() != s.outlines {
		s.outlines = changes.Any()
		for at, e := range m.at {
			if !e.laid && read.Unfolded(at.whole, at.sector) {
				m.of(at.whole, at.sector, e.box)
			}
		}
	}
	s.follow(cb)
	s.cast()
	if m.step%60 == 0 {
		for at, e := range m.at {
			if !e.laid && m.step-e.used > 600 && !read.Unfolded(at.whole, at.sector) {
				delete(m.at, at)
			}
		}
	}
}

// follow has each stretch unfolded whose trees within it were worked out anew stand those come
// to its edge as entities and take those gone within it in
func (s *massSystem) follow(cb *goke.CmdBuf) {
	m := &s.p.mass
	read := s.p.worldPlugin.Read(0)
	var changed, in []place
	for at, e := range m.at {
		if e.was != nil {
			changed = append(changed, at)
		}
	}
	// in one order, as the entities spawned are told their identities
	slices.SortFunc(changed, byPlace)
	for _, at := range changed {
		e := m.at[at]
		was := e.was
		e.was = nil
		if e.laid || !read.Unfolded(at.whole, at.sector) {
			continue
		}
		// what was within and stands at the edge now, still sown
		s.stand(e, func(pl *planting, k int) bool {
			bits := was[pl]
			return bits != nil && bits[k/64]&(1<<(k%64)) != 0 && !e.has(m, pl, k) &&
				pl.sown(at.whole, at.sector, e.box, k)
		})
		in = append(in, at)
	}
	if len(in) > 0 {
		s.takeIn(cb, in)
	}
}

// cast keeps in the light the baked shadows of the trees within each stretch unfolded whose trees
// stand as no entity, given anew as the stretch is worked out anew, and takes the others' away
func (s *massSystem) cast() {
	if s.p.light == nil {
		return
	}
	m := &s.p.mass
	read := s.p.worldPlugin.Read(0)
	for at, e := range m.at {
		var want uint64
		if !e.standing(m.step) && read.Unfolded(at.whole, at.sector) {
			want = e.gen
		}
		if e.cast == want {
			continue
		}
		e.cast = want
		s.blocks = s.blocks[:0]
		if want != 0 {
			s.blocks = m.shadows(at, e, s.blocks)
		}
		s.p.light.Write().Casts(at.whole, at.sector, s.blocks)
	}
}

// uncast takes away from the light every shadow the stretches cast
func (s *massSystem) uncast() {
	if s.p.light == nil {
		return
	}
	for at, e := range s.p.mass.at {
		if e.cast != 0 {
			e.cast = 0
			s.p.light.Write().Casts(at.whole, at.sector, nil)
		}
	}
}

// stand spawns, in its forest's name, the trees of the stretch e that pick says, each where an
// Unfold there would stand it
func (s *massSystem) stand(e *massed, pick func(pl *planting, k int) bool) {
	carrier := s.p.worldPlugin.Write().Carrier()
	whole, sector := e.at.whole, e.at.sector
	for _, pl := range s.p.stands.made {
		if !pl.massed || !e.roles.Has(pl.role) {
			continue
		}
		for k := range pl.plots {
			if !pick(pl, k) {
				continue
			}
			d := pl.drawn(whole, sector, e.box, k)
			if d < 0 {
				continue
			}
			spot := pl.spot(e.box, k)
			carrier.PutFrom(whole, world.SpawnPart{
				Entry: kind.EntryOf(pl.mix[d].Tree, treeRow{}),
				At:    spot.Sub(e.centre),
			})
		}
	}
}

// takeIn takes away the entities of the trees standing within the forest in the stretches at,
// as their places say
func (s *massSystem) takeIn(cb *goke.CmdBuf, at []place) {
	m := &s.p.mass
	within := map[uid.UID64]spots{}
	for _, a := range at {
		e := m.of(a.whole, a.sector, m.at[a].box)
		// its entities were all of its trees: none comes to its edge
		e.was, e.laid = nil, false
		in := within[a.whole]
		if in == nil {
			in = spots{}
			within[a.whole] = in
		}
		m.each(a, e, in.add)
	}
	for s.trees.All(); s.trees.Next(); {
		cur := s.trees.Cursor()
		of := s.of.Slice(cur)
		for i, b := range s.base.Slice(cur) {
			if in := within[of[i].Whole]; in != nil && in.has(b.Pos.Center()) {
				s.p.worldPlugin.Write().Despawn(cb, cur.IDs[i])
			}
		}
	}
}

// relay finds, of the entities a load restored, the stretches whose trees within the forest
// stand as entities
func (s *massSystem) relay() {
	m := &s.p.mass
	read := s.p.worldPlugin.Read(0)
	stood := map[uid.UID64]spots{}
	for s.trees.All(); s.trees.Next(); {
		cur := s.trees.Cursor()
		of := s.of.Slice(cur)
		for i, b := range s.base.Slice(cur) {
			if stood[of[i].Whole] == nil {
				stood[of[i].Whole] = spots{}
			}
			stood[of[i].Whole].add(b.Pos.Center())
		}
	}
	for i, parts := range s.p.farTrees.parts {
		for _, pt := range parts {
			if stood[pt.whole] == nil || !m.playedBy(pt.roles) || !read.Unfolded(pt.whole, i) {
				continue
			}
			at := place{whole: pt.whole, sector: i}
			e := m.of(pt.whole, i, pt.box)
			m.each(at, e, func(c geom.Vec) {
				if stood[pt.whole].has(c) {
					e.laid, e.laidAt = true, m.step-1
				}
			})
		}
	}
}

// spots are places of trees, kept by the square of a sixteenth of a unit they lie in: a tree
// spawned off its forest's middle stands a bit or two off where an Unfold stands it
type spots map[[2]int32][]geom.Vec

// the most two places of one tree lie apart, world units
const spotSlack = 0.02

func spotKey(at geom.Vec) [2]int32 {
	return [2]int32{int32(f32.Floor(at.X * 16)), int32(f32.Floor(at.Y * 16))}
}

func (s spots) add(at geom.Vec) {
	k := spotKey(at)
	s[k] = append(s[k], at)
}

// has reports whether a tree stands within spotSlack of at
func (s spots) has(at geom.Vec) bool {
	k := spotKey(at)
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			for _, p := range s[[2]int32{k[0] + dx, k[1] + dy}] {
				if f32.Abs(p.X-at.X) <= spotSlack && f32.Abs(p.Y-at.Y) <= spotSlack {
					return true
				}
			}
		}
	}
	return false
}

// each calls fn with the middle of every tree within the forest in its stretch e at, where the
// world lays it
func (m *massing) each(at place, e *massed, fn func(c geom.Vec)) {
	space := m.p.worldPlugin.Write().Space()
	for _, pl := range m.p.stands.made {
		if !pl.massed || !e.roles.Has(pl.role) {
			continue
		}
		for k := range pl.plots {
			if !e.has(m, pl, k) {
				continue
			}
			if pos, ok := laidAt(space, pl, pl.mix[pl.drawn(at.whole, at.sector, e.box, k)].Tree,
				pl.spot(e.box, k)); ok {
				fn(pos.Center())
			}
		}
	}
}

// shadows appends to dst the blocks of the trees within the forest in its stretch e at, each
// where the world lays it and as its kind casts a baked shadow, none of a kind casting otherwise
func (m *massing) shadows(at place, e *massed, dst []light.Block) []light.Block {
	space, read := m.p.worldPlugin.Write().Space(), m.p.worldPlugin.Read(0)
	for _, pl := range m.p.stands.made {
		if !pl.massed || !e.roles.Has(pl.role) {
			continue
		}
		for k := range pl.plots {
			if !e.has(m, pl, k) {
				continue
			}
			tree := pl.mix[pl.drawn(at.whole, at.sector, e.box, k)].Tree
			spec := m.p.types.specs[tree]
			// a kind declaring none casts as the board's standing template says
			shadow := spec.Shadow
			if shadow == (light.Shadow{}) {
				shadow.Cast = light.Baked
			}
			if shadow.Cast != light.Baked || !m.p.farTrees.fits(spec) {
				continue
			}
			pos, ok := laidAt(space, pl, tree, pl.spot(e.box, k))
			if !ok {
				continue
			}
			dst = append(dst, light.Block{
				Box:      pos.AABB.AABB,
				Altitude: read.GroundAt(pos.Center()),
				Height:   spec.Height,
				Shape:    shadow.Shape,
			})
		}
	}
	return dst
}

// laidAt is the box of a tree of the kind named tree of pl standing at spot as the world lays it,
// and whether the space takes it
func laidAt(space interface{ Place(*plane.AABB) bool }, pl *planting, tree string,
	spot geom.Vec) (world.Position, bool) {
	crown := pl.p.types.specs[tree].Crown
	half := crown / 2
	box := plane.NewAABB(geom.NewVec(-half+spot.X, -half+spot.Y), crown, crown)
	if !space.Place(&box) {
		return world.Position{}, false
	}
	return world.Position{AABB: box}, true
}

func byPlace(a, b place) int {
	if a.whole != b.whole {
		return cmp.Compare(a.whole, b.whole)
	}
	return cmp.Compare(a.sector, b.sector)
}

func held(sorted []int, i int) bool {
	_, ok := slices.BinarySearch(sorted, i)
	return ok
}
