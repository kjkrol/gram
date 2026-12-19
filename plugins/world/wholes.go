package world

import (
	"cmp"
	"slices"
	"time"
	"unsafe"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

// Aggregate marks the kind of an entity standing for parts, an army's soldiers: they are the truth
// finer than Strategic, spawned by its rules at its Unfold, and it alone from Strategic on, as they
// are summed into it at its Fold. Strength is how many units it stands for folded, counted so in
// its banner (zero, one); the world sets a Strength declared to the parts folded in at each Fold.
type Aggregate struct{ Strength int }

// Field marks an aggregate standing over a field: the box of Size round its centre, each sector of
// it unfolding and folding apart. Its own box, within the world's sizes, is where it stands.
type Field struct{ Size geom.Vec }

// PartOf is a part's aggregate, the Whole it is summed into as that folds; SpawnPart puts it on
// the part it spawns.
type PartOf struct{ Whole uid.UID64 }

// Unfolded marks an aggregate some stretch of which is unfolded, from its first Unfold to its
// last Fold: its parts stand for it there, and it is neither drawn nor moved for itself, a point
// aggregate kept by the world at the middle of its parts.
type Unfolded struct{}

// a stretch of an aggregate unfolded: its sector, the aggregate within it (a point aggregate's one
// stretch following its centre) and the clock's time it folds at, zero while that sector is finer
// than L4; Folded once its Fold is told, kept the step its parts go so none draws it beside them
type stretch struct {
	Whole  uid.UID64
	Sector int
	Box    geom.AABB
	Folds  time.Duration
	Folded bool
}

// two aggregates on the abstract graph whose boxes overlapped at the last step, A the lesser
type meeting struct{ A, B uid.UID64 }

// past so many aggregates on the abstract graph a world not wrapping in x sweeps them by x, not
// pairing each with every other
const sweepPast = 64

// the stretches unfolding a step at most where the ladder's Unfolds is zero
const unfoldsPerStep = 16

// tells the aggregates their Unfold and Fold as the sectors of their stretches cross between L3
// and L4, their parts a Folding, and those on the abstract graph whom they Met
type wholes struct {
	w *module

	unfolds  host.Rules[Unfold]
	folds    host.Rules[Fold]
	foldings host.Rules[Folding]
	meets    host.PairRules[Met]

	all        *goke.Query
	cols       *cgoke.Columns
	base       goke.Comp[Base]
	aggregate  goke.Comp[Aggregate]
	field      goke.OptComp[Field]
	unfolded   goke.OptComp[Unfolded]
	look       goke.OptComp[render.Appearance]
	unfoldedID goke.CompID
	stretches  *goke.Query
	stretch    goke.Comp[stretch]
	// the fields, the blocks' marks of the levels nothing comes of a field at, where the world has
	// sectors, and by block the fields of it covering a sector besides their own
	fields    *goke.Query
	fieldBase goke.Comp[Base]
	fieldOf   goke.Comp[Field]
	fieldLook goke.OptComp[render.Appearance]
	atL4      goke.OptComp[sector.L4]
	atL5      goke.OptComp[sector.L5]
	atL6      goke.OptComp[sector.L6]
	marked    bool
	blocks    map[*uid.UID64]*fieldBlock
	blockStep uint32
	// how many fields the last step walked
	walked int
	// the aggregates carrying Unfolded
	unfoldedAll *goke.Query
	unfoldedOf  goke.Comp[Base]
	opening     *goke.Factory
	opened      goke.Comp[stretch]
	// the point aggregates unfolded and the parts not standing for good, asleep too: a part may
	// walk where its whole is not; those found a step, by whole their place among them
	points     *goke.Query
	pointBase  goke.Comp[Base]
	loose      *goke.Query
	looseOf    goke.Comp[PartOf]
	looseBase  goke.Comp[Base]
	following  []follow
	byFollowed map[uid.UID64]int
	// asleep too: a fold finds them by their whole
	parts    *goke.Query
	partCols *cgoke.Columns
	partOf   goke.Comp[PartOf]
	partBase goke.Comp[Base]
	partZ    goke.OptComp[Z]
	partLie  goke.OptComp[Lie]
	partLook goke.OptComp[render.Appearance]
	// whether the part stands for good
	partFixed goke.OptComp[Fixed]

	abstract *goke.Query
	absCols  *cgoke.Columns
	absBase  goke.Comp[Base]
	meetings *goke.Query
	met      goke.Comp[meeting]
	making   *goke.Factory
	made     goke.Comp[meeting]

	// a step's stretches standing, by whole and sector, those to make as they unfold, those to
	// preview and those told their Unfold, by place
	holding    []holding
	unfolding  []piece
	previewing []piece
	telling    []piece
	cover      []sector.Part
	// the most stretches unfolding a step; the observers' viewpoints, by stretch unfolding the
	// square of its middle's distance from the nearest, and the budget nearest by their places
	budget int
	eyes   []geom.Vec
	near   []float32
	best   []int
	// by id, the previews told their Unfold at a step, whose parts the spawning of the next one
	// photographs and hands the sheets: a preview lives two steps and is never saved
	previews []preview
	// the last preview's id among the world's own
	previewed uid.UID64
	// the aggregates Unfolded comes off this step
	marking []uid.UID64
	// a step's stretches folding, by whole and sector, found by a field's place or a point's whole
	folding []folding
	// by stretch folding, its parts as the sheets photograph them where they keep them, nil where
	// they do not, and whether a part of it moves: one whose parts all stand for good is kept as
	// its rules give it, previewed anew, not as it stood
	shots   [][]shot
	moves   []bool
	byPlace map[place]int
	byWhole map[uid.UID64]int
	bodies  []body
	pairs   []pair
	walk    struct {
		ids   []uid.UID64
		bases []Base
		// whether the sheets are photographed, and the world's atlas they are of
		sheets bool
		atlas  *Atlas
		// by the i-th walked: where its moments begin, how many, and which of them is told now
		from, n []int
		round   int
		// by the i-th part walked: the stretch it folds with, -1 none
		with []int
	}
	// bound once, so a step allocates no method value
	unfoldAt   func(i int) Unfold
	unfoldsAt  func(i int) bool
	foldAt     func(i int) Fold
	foldsAt    func(i int) bool
	foldingAt  func(i int) Folding
	foldedInAt func(i int) bool
	byIDs      func(p, q pair) int
	toMeeting  func(p pair, m meeting) int
}

// a stretch standing as a step finds it: walked where its aggregate was, its sector at L3 or finer
// where fine, its place there as the walk found it; folded, told its Fold the step before
type holding struct {
	id     uid.UID64
	st     *stretch
	whole  uid.UID64
	sector int
	box    geom.AABB
	field  bool
	walked bool
	fine   bool
	folded bool
}

// a block of fields as a step last found it, the places in it of those covering a sector besides
// their own, and the step it was found at
type fieldBlock struct {
	n      int
	arch   uint32
	ver    uint32
	spread []int32
	step   uint32
}

// a point aggregate unfolded as a step finds it: its box, its centre, and the box round its
// parts' boxes laid the shorter way round from that centre, lo past hi while none is found
type follow struct {
	base   *Base
	at     geom.Vec
	lo, hi geom.Vec
}

// a stretch unfolding, and the entity made for it
type piece struct {
	whole   uid.UID64
	sector  int
	box     geom.AABB
	stretch uid.UID64
}

// a stretch folding, with the parts the step finds in it and, a point aggregate's, the sum of the
// ways from its centre to theirs
type folding struct {
	whole  uid.UID64
	sector int
	box    geom.AABB
	field  bool
	parts  int
	ways   geom.Vec
}

type place struct {
	whole  uid.UID64
	sector int
}

// an aggregate on the abstract graph as a step finds it
type body struct {
	id    uid.UID64
	box   plane.AABB
	marks host.Marks
}

// two bodies overlapping, by their places in the step's bodies, a the one of the lesser id
type pair struct {
	a, b  int
	known bool
}

var _ goke.System = (*wholes)(nil)

func newWholes(w *module) *wholes {
	s := &wholes{w: w, byPlace: map[place]int{}, byWhole: map[uid.UID64]int{},
		byFollowed: map[uid.UID64]int{}, budget: w.config.LOD.Unfolds,
		blocks: map[*uid.UID64]*fieldBlock{}}
	if s.budget == 0 {
		s.budget = unfoldsPerStep
	}
	s.unfoldAt, s.unfoldsAt = s.unfoldOf, s.told
	s.foldAt, s.foldsAt = s.foldOf, s.told
	s.foldingAt, s.foldedInAt = s.foldingOf, s.foldsWith
	s.byIDs, s.toMeeting = s.pairsByIDs, s.pairToMeeting
	return s
}

func (s *wholes) Init(si *goke.SysInit) {
	si.RegComp[Aggregate]()
	si.RegComp[Field]()
	si.RegComp[PartOf]()
	s.unfoldedID = si.RegComp[Unfolded]()
	steady := s.w.p.Pace(lod.Steady)
	qb := si.NewQueryBuilder(&s.base, &s.aggregate).Optional(&s.field).
		Optional(&s.unfolded).Optional(&s.look)
	s.cols = cgoke.NewColumns(qb)
	s.unfolds.Bind(s.cols)
	s.folds.Bind(s.cols)
	s.all = qb.With(steady).Build()
	fb := si.NewQueryBuilder(&s.fieldBase, &s.fieldOf).Include(goke.Include[Aggregate]()).
		Optional(&s.fieldLook)
	if s.marked = s.w.sectors.grid != nil; s.marked {
		fb = fb.Optional(&s.atL4).Optional(&s.atL5).Optional(&s.atL6)
	}
	s.fields = fb.Build()
	s.stretches = si.NewQueryBuilder(&s.stretch).Build()
	s.unfoldedAll = si.NewQueryBuilder(&s.unfoldedOf).
		Include(goke.Include[Aggregate](), goke.Include[Unfolded]()).Build()
	s.opening = si.NewFactory(&s.opened)
	s.points = si.NewQueryBuilder(&s.pointBase).
		Include(goke.Include[Aggregate](), goke.Include[Unfolded]()).
		Exclude(goke.Exclude[Field]()).Build()
	s.loose = si.NewQueryBuilder(&s.looseOf, &s.looseBase).Exclude(goke.Exclude[Fixed]()).Build()
	pb := si.NewQueryBuilder(&s.partOf, &s.partBase).Optional(&s.partZ).Optional(&s.partLie).
		Optional(&s.partLook).Optional(&s.partFixed)
	s.partCols = cgoke.NewColumns(pb)
	s.foldings.Bind(s.partCols)
	s.parts = pb.Build()
	ab := si.NewQueryBuilder(&s.absBase).
		Include(goke.Include[Aggregate](), goke.Include[sector.Abstract]())
	s.absCols = cgoke.NewColumns(ab)
	s.meets.Bind(s.absCols)
	s.abstract = ab.With(steady).Build()
	s.meetings = si.NewQueryBuilder(&s.met).Build()
	s.making = si.NewFactory(&s.made)
}

func (s *wholes) Update(cb *goke.CmdBuf, d time.Duration) {
	t := s.w.tick(d)
	s.follow()
	s.unfold(cb, d, t)
	if len(s.folding) > 0 {
		s.fold(t)
	}
	if len(s.w.p.renderer.sheet.folded) > 0 {
		s.forget()
	}
	if !s.meets.Empty() {
		s.meet(cb, d, t)
	}
}

// finds the stretches of the aggregates, waits out those standing at L4 or coarser, noting for fold
// those whose wait is over, and tells Unfold of those come down to L3 or finer with none standing
// yet, the budget nearest an observer, and of those the sheets wait for, previewed; the wait
// begins with the step, the sectors laid as the tick began
func (s *wholes) unfold(cb *goke.CmdBuf, d time.Duration, t host.Tick) {
	s.holding, s.unfolding, s.folding = s.holding[:0], s.unfolding[:0], s.folding[:0]
	s.previewing = s.previewing[:0]
	s.sheeting()
	for s.stretches.All(); s.stretches.Next(); {
		cur := s.stretches.Cursor()
		sts := s.stretch.Slice(cur)
		for j := range sts {
			st := &sts[j]
			s.holding = append(s.holding, holding{id: cur.IDs[j], st: st, whole: st.Whole,
				sector: st.Sector, box: st.Box, folded: st.Folded})
		}
	}
	slices.SortFunc(s.holding, holdingByPlace)
	// a point aggregate goes at its own sector's pace
	for s.all.Paced(d); s.all.Next(); {
		if cur := s.all.Cursor(); !s.field.Present(cur) {
			s.find(cur)
		}
	}
	s.findFields()
	s.wait(cb, d, t)
	s.open(t)
	s.mark(cb)
}

// finds the stretch of each point aggregate of the block cur, in the sector of its centre: one
// standing is walked, one come to L3 or finer with none standing but one folded the step before
// unfolds
func (s *wholes) find(cur *goke.Cursor) {
	sectors := s.w.sectors
	for i, b := range s.base.Slice(cur) {
		id := cur.IDs[i]
		if _, gone := s.w.despawned[id]; gone {
			continue
		}
		c := b.Pos.Center()
		lo, hi := s.holdingOf(id)
		at := sectors.of(c.X, c.Y)
		box := geom.NewAABB(b.Pos.TopLeft, b.Pos.TopLeft.Add(b.Pos.Size))
		fine := sectors.levelOf(at) < lod.Strategic
		if lo < hi && !s.holding[lo].folded {
			h := &s.holding[lo]
			h.walked, h.fine, h.sector, h.box = true, fine, at, box
		} else if fine {
			s.unfolding = append(s.unfolding, piece{whole: id, sector: at, box: box})
		}
	}
}

// finds the stretches of the fields of each block something may come of: one marked finer than
// Strategic or not yet, at L4 or L5 where the sheets are photographed, one some field of which
// covers a sector besides its own whatever its mark; then of each field of a stretch standing
// that no block walked. A field standing in one sector at the strategic scale or omitted costs
// a block's look a step.
func (s *wholes) findFields() {
	s.walked = 0
	s.blockStep++
	for s.fields.All(); s.fields.Next(); {
		cur := s.fields.Cursor()
		bases, fields := s.fieldBase.Slice(cur), s.fieldOf.Slice(cur)
		var looks []render.Appearance
		if s.walk.sheets {
			looks = s.fieldLook.Slice(cur)
		}
		if s.quiet(cur) {
			for _, i := range s.spread(cur) {
				kept := s.walk.sheets && s.keptBy(looks, int(i))
				s.findField(cur.IDs[i], &bases[i], fields[i], kept)
			}
			continue
		}
		for i, id := range cur.IDs {
			s.findField(id, &bases[i], fields[i], s.walk.sheets && s.keptBy(looks, i))
		}
	}
	for key, b := range s.blocks {
		if b.step != s.blockStep {
			delete(s.blocks, key)
		}
	}
	for k := range s.holding {
		if h := &s.holding[k]; !h.walked && s.fields.Seek(h.whole) {
			cur := s.fields.Cursor()
			s.findField(h.whole, s.fieldBase.At(cur), *s.fieldOf.At(cur),
				s.walk.sheets && s.kept(s.fieldLook.At(cur)))
		}
	}
}

// the places in the block under cur of the fields covering a sector besides their own, found
// anew where the block changed since the last step
func (s *wholes) spread(cur *goke.Cursor) []int32 {
	key, snap := unsafe.SliceData(cur.IDs), s.fields.ChunkSnapshot()
	b := s.blocks[key]
	if b == nil {
		b = &fieldBlock{}
		s.blocks[key] = b
	}
	b.step = s.blockStep
	if b.n == len(cur.IDs) && b.arch == uint32(snap.ArchID) && b.ver == snap.TableVer {
		return b.spread
	}
	b.n, b.arch, b.ver, b.spread = len(cur.IDs), uint32(snap.ArchID), snap.TableVer, b.spread[:0]
	bases, fields := s.fieldBase.Slice(cur), s.fieldOf.Slice(cur)
	for i := range bases {
		s.cover = s.w.sectors.cover(fieldOver(&bases[i], fields[i]), s.cover[:0])
		if len(s.cover) > 1 {
			b.spread = append(b.spread, int32(i))
		}
	}
	return b.spread
}

// whether nothing comes this step of the fields of the block under cur standing each in one
// sector: marked omitted, or at the strategic scale where the sheets are not photographed
func (s *wholes) quiet(cur *goke.Cursor) bool {
	switch {
	case !s.marked:
		return false
	case s.atL6.Present(cur):
		return true
	case s.atL4.Present(cur) || s.atL5.Present(cur):
		return !s.walk.sheets
	}
	return false
}

// finds the stretches of the field id standing over b, of the size f gives, in each sector it
// covers: those standing are walked, those come to L3 or finer with none standing but one folded
// the step before unfold, those coarser with none standing or one folded the step before are bare
// to the sheets where kept
func (s *wholes) findField(id uid.UID64, b *Base, f Field, kept bool) {
	if _, gone := s.w.despawned[id]; gone {
		return
	}
	s.walked++
	sectors := s.w.sectors
	lo, hi := s.holdingOf(id)
	for k := lo; k < hi; k++ {
		s.holding[k].walked, s.holding[k].field = true, true
	}
	s.cover = sectors.cover(fieldOver(b, f), s.cover[:0])
	for _, p := range s.cover {
		fine := sectors.levelOf(p.Sector) < lod.Strategic
		switch k := s.holdingIn(lo, hi, p.Sector); {
		case k >= 0 && !s.holding[k].folded:
			s.holding[k].fine, s.holding[k].box = fine, p.Box
		case fine:
			s.unfolding = append(s.unfolding, piece{whole: id, sector: p.Sector, box: p.Box})
		case kept:
			// none standing, or one folded the step before keeping none of its parts
			s.bare(id, p)
		}
	}
}

// the field f standing over b
func fieldOver(b *Base, f Field) geom.AABB {
	c, half := b.Pos.Center(), geom.NewVec(f.Size.X/2, f.Size.Y/2)
	return geom.NewAABB(c.Sub(half), c.Add(half))
}

// where the stretches standing of whole lie among the step's
func (s *wholes) holdingOf(whole uid.UID64) (lo, hi int) {
	if len(s.holding) == 0 {
		return 0, 0
	}
	lo, _ = slices.BinarySearchFunc(s.holding, place{whole: whole, sector: -1}, holdingToPlace)
	for hi = lo; hi < len(s.holding) && s.holding[hi].whole == whole; hi++ {
	}
	return lo, hi
}

// the stretch among [lo, hi), a field's, standing in sector; -1 for none
func (s *wholes) holdingIn(lo, hi, sector int) int {
	if lo == hi {
		return -1
	}
	k, ok := slices.BinarySearchFunc(s.holding[lo:hi], place{whole: s.holding[lo].whole,
		sector: sector}, holdingToPlace)
	if !ok {
		return -1
	}
	return lo + k
}

// walks the stretches standing: one fine waits no more, one coarse or past its field begins its
// wait or, the wait over, folds; one folded the step before goes with its parts, as does one
// whose aggregate is gone; a point aggregate's asleep waits on
func (s *wholes) wait(cb *goke.CmdBuf, d time.Duration, t host.Tick) {
	begun, wait := t.Time-d, s.w.config.LOD.FoldAfter()
	for k := range s.holding {
		h := &s.holding[k]
		if h.folded {
			cb.RemoveOne(h.id)
			continue
		}
		if !h.walked {
			if _, gone := s.w.despawned[h.whole]; gone || !s.all.Seek(h.whole) {
				cb.RemoveOne(h.id)
			}
			continue
		}
		st := h.st
		st.Sector, st.Box = h.sector, h.box
		switch {
		case h.fine:
			st.Folds = 0
		case st.Folds == 0:
			st.Folds = begun + wait
		case t.Time >= st.Folds:
			s.folding = append(s.folding, folding{whole: h.whole, sector: h.sector, box: h.box,
				field: h.field})
			st.Folded = true
		}
	}
}

// puts Unfolded on each aggregate a stretch of which unfolds this step, and takes it off each that
// had none standing as the step began, the step after its last folded, as its parts go
func (s *wholes) mark(cb *goke.CmdBuf) {
	for _, p := range s.unfolding {
		if s.all.Seek(p.whole) && !s.unfolded.Present(s.all.Cursor()) {
			cb.AddOne(p.whole, s.unfoldedID, Unfolded{})
		}
	}
	s.marking = s.marking[:0]
	for s.unfoldedAll.All(); s.unfoldedAll.Next(); {
		for _, id := range s.unfoldedAll.Cursor().IDs {
			if !s.stands(id) && !s.unfoldingOf(id) {
				s.marking = append(s.marking, id)
			}
		}
	}
	for _, id := range s.marking {
		if _, gone := s.w.despawned[id]; !gone {
			cb.RemoveCompOne(id, s.unfoldedID)
		}
	}
}

// whether a stretch of whole stood as the step began, but one folded the step before
func (s *wholes) stands(whole uid.UID64) bool {
	lo, hi := s.holdingOf(whole)
	for k := lo; k < hi; k++ {
		if !s.holding[k].folded {
			return true
		}
	}
	return false
}

// whether a stretch of whole unfolds this step
func (s *wholes) unfoldingOf(whole uid.UID64) bool {
	for _, p := range s.unfolding {
		if p.whole == whole {
			return true
		}
	}
	return false
}

// makes a stretch for each unfolding, the budget nearest an observer at most, the sheets letting go
// of its parts, and a preview for each previewing, then tells their aggregates their Unfold; those
// left out stay folded, found again at the next step while their sectors stay finer than L4
func (s *wholes) open(t host.Tick) {
	if len(s.unfolding) > s.budget {
		s.nearest()
	}
	if len(s.unfolding) > 0 {
		s.openStretches()
	}
	if len(s.previewing) > 0 {
		s.preview()
	}
	if s.unfolds.Empty() || len(s.unfolding)+len(s.previewing) == 0 {
		return
	}
	s.telling = append(append(s.telling[:0], s.unfolding...), s.previewing...)
	slices.SortFunc(s.telling, piecesByPlace)
	for s.all.All(); s.all.Next(); {
		cur := s.all.Cursor()
		s.walk.bases = s.base.Slice(cur)
		most := s.unfoldsOf(cur.IDs)
		for s.walk.round = 0; s.walk.round < most; s.walk.round++ {
			s.unfolds.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.unfoldsAt, s.unfoldAt)
		}
	}
}

// keeps of the stretches unfolding the budget whose middles lie nearest an observer's viewpoint, in
// the order found, ties to the one found first; with no viewpoint, the first found
func (s *wholes) nearest() {
	s.eyes = s.eyes[:0]
	for _, cam := range s.w.sectors.cams {
		if x, y, ok := camera.Viewpoint(cam); ok {
			s.eyes = append(s.eyes, geom.NewVec(x, y))
		}
	}
	k := s.budget
	if len(s.eyes) > 0 {
		s.near = s.near[:0]
		for i := range s.unfolding {
			s.near = append(s.near, s.reach(middle(s.unfolding[i].box)))
		}
		s.best = s.best[:0]
		for i, d := range s.near {
			n := len(s.best)
			if n == k {
				if d >= s.near[s.best[n-1]] {
					continue
				}
				n--
			} else {
				s.best = append(s.best, 0)
			}
			for ; n > 0 && d < s.near[s.best[n-1]]; n-- {
				s.best[n] = s.best[n-1]
			}
			s.best[n] = i
		}
		slices.Sort(s.best)
		for j, i := range s.best {
			s.unfolding[j] = s.unfolding[i]
		}
	}
	s.unfolding = s.unfolding[:k]
}

// the square of the distance from at to the nearest of the eyes, the shorter way round an axis
// that wraps
func (s *wholes) reach(at geom.Vec) float32 {
	nearest := f32.Inf(1)
	for _, eye := range s.eyes {
		d := s.w.toward(at, eye)
		nearest = min(nearest, d.X*d.X+d.Y*d.Y)
	}
	return nearest
}

// makes a stretch for each unfolding, the sheets letting go of its parts
func (s *wholes) openStretches() {
	for _, p := range s.unfolding {
		s.w.p.renderer.sheet.unfold(place{whole: p.whole, sector: p.sector})
	}
	s.opening.Create(len(s.unfolding))
	n := 0
	for s.opening.Next() {
		made := s.opened.Slice(&s.opening.Cursor)
		for i, id := range s.opening.IDs {
			p := &s.unfolding[n]
			p.stretch = id
			made[i] = stretch{Whole: p.whole, Sector: p.sector, Box: p.box}
			n++
		}
	}
}

// counts the parts of the stretches folding, telling each a Folding, the sheets keeping a
// field's parts where its kind declares no look of its own at L4, moves each point aggregate to
// its parts' centroid, then tells the aggregates their Fold
func (s *wholes) fold(t host.Tick) {
	slices.SortFunc(s.folding, foldingsByPlace)
	clear(s.byPlace)
	clear(s.byWhole)
	s.snapping()
	for k, f := range s.folding {
		if f.field {
			s.byPlace[place{whole: f.whole, sector: f.sector}] = k
		} else {
			s.byWhole[f.whole] = k
		}
	}
	for s.parts.All(); s.parts.Next(); {
		cur := s.parts.Cursor()
		of, bases := s.partOf.Slice(cur), s.partBase.Slice(cur)
		fixed := s.partFixed.Present(cur)
		s.walk.ids, s.walk.with = cur.IDs, s.walk.with[:0]
		told := false
		for i, id := range cur.IDs {
			c := bases[i].Pos.Center()
			k := s.foldsWithin(id, of[i].Whole, c)
			s.walk.with = append(s.walk.with, k)
			if k >= 0 {
				f := &s.folding[k]
				f.parts++
				if !f.field {
					f.ways = f.ways.Add(s.w.toward(middle(f.box), c))
				}
				if s.shots[k] != nil {
					s.snap(k, cur, i)
					s.moves[k] = s.moves[k] || !fixed
				}
				told = true
			}
		}
		if told && !s.foldings.Empty() {
			s.foldings.RunWhere(t, s.partCols.Row(cur), len(cur.IDs), s.foldedInAt, s.foldingAt)
		}
	}
	for k, f := range s.folding {
		at := place{whole: f.whole, sector: f.sector}
		switch {
		case s.shots[k] == nil:
		case s.moves[k]:
			s.w.p.renderer.sheet.fold(at, s.shots[k])
		default:
			s.w.p.renderer.sheet.again(at)
		}
	}
	s.gather()
	if s.folds.Empty() {
		return
	}
	for s.all.All(); s.all.Next(); {
		cur := s.all.Cursor()
		most := s.foldsOf(cur.IDs)
		for s.walk.round = 0; s.walk.round < most; s.walk.round++ {
			s.folds.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.foldsAt, s.foldAt)
		}
	}
}

// has the step's shots ready for the parts of each field folding whose kind declares no look of
// its own at L4, where the sheets are photographed: nil for the others
func (s *wholes) snapping() {
	for len(s.shots) < len(s.folding) {
		s.shots = append(s.shots, nil)
		s.moves = append(s.moves, false)
	}
	for k, f := range s.folding {
		s.shots[k], s.moves[k] = nil, false
		if !f.field || !s.walk.sheets || !s.all.Seek(f.whole) ||
			!s.kept(s.look.At(s.all.Cursor())) {
			continue
		}
		s.shots[k] = make([]shot, 0, 8)
	}
}

// has the shots of the stretch folding k hold the part i of the block cur, in its look at L3
func (s *wholes) snap(k int, cur *goke.Cursor, i int) {
	r := s.w.p.renderer
	look := s.partLook.Slice(cur)
	if look == nil {
		return
	}
	var levels byLevel
	wa, _ := r.atlas.(*Atlas)
	if wa != nil {
		levels = wa.levels
	}
	l3, ok := levels.at(look[i].SpriteID, lod.L3)
	if !ok || !r.photographable(wa, l3) {
		return
	}
	var z Z
	if zs := s.partZ.Slice(cur); zs != nil {
		z = zs[i]
	}
	var lie *Lie
	if lies := s.partLie.Slice(cur); lies != nil && lies[i].Length > 0 {
		lie = &lies[i]
	}
	b := &s.partBase.Slice(cur)[i]
	var at shot
	r.photographed(&at, b.Pos.AABB, b.Vel.Dir, lie, z, l3)
	s.shots[k] = append(s.shots[k], at)
}

// has the sheets let go of the parts they keep of aggregates gone
func (s *wholes) forget() {
	sheet := &s.w.p.renderer.sheet
	for at := range sheet.folded {
		if _, gone := s.w.despawned[at.whole]; gone || !s.all.Seek(at.whole) {
			sheet.unfold(at)
		}
	}
}

// moves each point aggregate unfolded to the middle of the box round its parts, its own size kept,
// the space gathering its runs anew, so its stretch, its sector and whoever follows it go with
// them; one with none left stays
func (s *wholes) follow() {
	s.following = s.following[:0]
	clear(s.byFollowed)
	for s.points.All(); s.points.Next(); {
		cur := s.points.Cursor()
		bases := s.pointBase.Slice(cur)
		for i, id := range cur.IDs {
			if _, gone := s.w.despawned[id]; !gone {
				s.byFollowed[id] = len(s.following)
				s.following = append(s.following, follow{base: &bases[i],
					at: bases[i].Pos.Center(), lo: geom.NewVec(f32.Inf(1), f32.Inf(1)),
					hi: geom.NewVec(f32.Inf(-1), f32.Inf(-1))})
			}
		}
	}
	if len(s.following) == 0 {
		return
	}
	for s.loose.All(); s.loose.Next(); {
		cur := s.loose.Cursor()
		of, bases := s.looseOf.Slice(cur), s.looseBase.Slice(cur)
		for i := range of {
			k, ok := s.byFollowed[of[i].Whole]
			if !ok {
				continue
			}
			if _, gone := s.w.despawned[cur.IDs[i]]; gone {
				continue
			}
			f, pos := &s.following[k], &bases[i].Pos
			c := s.w.toward(f.at, pos.Center())
			hx, hy := pos.Size.X/2, pos.Size.Y/2
			f.lo = geom.NewVec(min(f.lo.X, c.X-hx), min(f.lo.Y, c.Y-hy))
			f.hi = geom.NewVec(max(f.hi.X, c.X+hx), max(f.hi.Y, c.Y+hy))
		}
	}
	moved := false
	for k := range s.following {
		f := &s.following[k]
		by := geom.NewVec((f.lo.X+f.hi.X)/2, (f.lo.Y+f.hi.Y)/2)
		if f.lo.X > f.hi.X || f32.Abs(by.X) <= f32.Eps(f.at.X) && f32.Abs(by.Y) <= f32.Eps(f.at.Y) {
			continue
		}
		s.w.space.Move(&f.base.Pos.AABB, by)
		moved = true
	}
	if moved {
		s.w.index(s.w.indexer.query, &s.w.indexer.base)
	}
}

// moves each point aggregate folding with parts to their centroid, the space gathering its runs
// anew, and has its Strength, where declared, their number; a field stays
func (s *wholes) gather() {
	moved := false
	for k := range s.folding {
		f := &s.folding[k]
		if f.field || f.parts == 0 || !s.all.Seek(f.whole) {
			continue
		}
		cur := s.all.Cursor()
		if a := s.aggregate.At(cur); a.Strength > 0 {
			a.Strength = f.parts
		}
		n := float32(f.parts)
		s.w.space.Move(&s.base.At(cur).Pos.AABB, geom.NewVec(f.ways.X/n, f.ways.Y/n))
		moved = true
	}
	if moved {
		s.w.index(s.w.indexer.query, &s.w.indexer.base)
	}
}

// the stretch folding that the part id of whole, its centre at c, folds with: a point
// aggregate's wherever the part is, a field's holding c; -1 for none or a part gone
func (s *wholes) foldsWithin(id, whole uid.UID64, c geom.Vec) int {
	if _, gone := s.w.despawned[id]; gone {
		return -1
	}
	if k, ok := s.byWhole[whole]; ok {
		return k
	}
	if k, ok := s.byPlace[place{whole: whole, sector: s.w.sectors.of(c.X, c.Y)}]; ok {
		return k
	}
	return -1
}

// has the walk say where the stretches told their Unfold of each of ids begin and how many; it is
// the most any has, each told in a round of its own
func (s *wholes) unfoldsOf(ids []uid.UID64) (most int) {
	s.walk.from, s.walk.n = s.walk.from[:0], s.walk.n[:0]
	for _, id := range ids {
		k, _ := slices.BinarySearchFunc(s.telling, id, pieceToWhole)
		n := 0
		for k+n < len(s.telling) && s.telling[k+n].whole == id {
			n++
		}
		s.walk.from, s.walk.n = append(s.walk.from, k), append(s.walk.n, n)
		most = max(most, n)
	}
	return most
}

// has the walk say where the stretches folding of each of ids begin and how many; it is the most
// any has
func (s *wholes) foldsOf(ids []uid.UID64) (most int) {
	s.walk.from, s.walk.n = s.walk.from[:0], s.walk.n[:0]
	for _, id := range ids {
		k, _ := slices.BinarySearchFunc(s.folding, id, foldingToWhole)
		n := 0
		for k+n < len(s.folding) && s.folding[k+n].whole == id {
			n++
		}
		s.walk.from, s.walk.n = append(s.walk.from, k), append(s.walk.n, n)
		most = max(most, n)
	}
	return most
}

// whether the i-th walked is told a moment this round
func (s *wholes) told(i int) bool { return s.walk.round < s.walk.n[i] }

func (s *wholes) unfoldOf(i int) Unfold {
	p := &s.telling[s.walk.from[i]+s.walk.round]
	return Unfold{ID: p.whole, At: s.walk.bases[i].Pos.Center(), Sector: p.sector, Box: p.box,
		stretch: p.stretch}
}

func (s *wholes) foldOf(i int) Fold {
	f := &s.folding[s.walk.from[i]+s.walk.round]
	return Fold{ID: f.whole, Parts: f.parts, Sector: f.sector, Box: f.box}
}

func (s *wholes) foldingOf(i int) Folding {
	f := &s.folding[s.walk.with[i]]
	return Folding{ID: s.walk.ids[i], Whole: f.whole, Sector: f.sector, Box: f.box}
}

func (s *wholes) foldsWith(i int) bool { return s.walk.with[i] >= 0 }

func holdingByPlace(a, b holding) int {
	return cmp.Or(cmp.Compare(a.whole, b.whole), cmp.Compare(a.sector, b.sector))
}

func holdingToPlace(h holding, at place) int {
	return cmp.Or(cmp.Compare(h.whole, at.whole), cmp.Compare(h.sector, at.sector))
}

func piecesByPlace(a, b piece) int {
	return cmp.Or(cmp.Compare(a.whole, b.whole), cmp.Compare(a.sector, b.sector))
}

func pieceToWhole(p piece, whole uid.UID64) int { return cmp.Compare(p.whole, whole) }

func foldingsByPlace(a, b folding) int {
	return cmp.Or(cmp.Compare(a.whole, b.whole), cmp.Compare(a.sector, b.sector))
}

func foldingToWhole(f folding, whole uid.UID64) int { return cmp.Compare(f.whole, whole) }

// the middle of box
func middle(box geom.AABB) geom.Vec {
	return geom.NewVec((box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2)
}

// the way from a to b, the shorter way round an axis of the world that wraps
func (w *module) toward(a, b geom.Vec) geom.Vec {
	d := b.Sub(a)
	sp := w.config.Space
	if sp.Edges.WrapsX() {
		d.X = f32.Remainder(d.X, float32(sp.Width))
	}
	if sp.Edges.WrapsY() {
		d.Y = f32.Remainder(d.Y, float32(sp.Height))
	}
	return d
}

// tells Met to the pairs of aggregates on the abstract graph overlapping now and not at the last
// step, a meeting entity remembering each such pair while they overlap, a save too
func (s *wholes) meet(cb *goke.CmdBuf, d time.Duration, t host.Tick) {
	s.bodies = s.bodies[:0]
	for s.abstract.Paced(d); s.abstract.Next(); {
		cur := s.abstract.Cursor()
		bases, row := s.absBase.Slice(cur), s.absCols.Row(cur)
		for i, id := range cur.IDs {
			if _, gone := s.w.despawned[id]; !gone {
				s.bodies = append(s.bodies,
					body{id: id, box: bases[i].Pos.AABB, marks: s.meets.Read(0, row, i)})
			}
		}
	}
	s.overlapping()
	for s.meetings.All(); s.meetings.Next(); {
		cur := s.meetings.Cursor()
		for i, m := range s.met.Slice(cur) {
			if k, ok := slices.BinarySearchFunc(s.pairs, m, s.toMeeting); ok {
				s.pairs[k].known = true
			} else {
				cb.RemoveOne(cur.IDs[i])
			}
		}
	}
	fresh := 0
	for _, p := range s.pairs {
		if !p.known {
			a, b := &s.bodies[p.a], &s.bodies[p.b]
			s.meets.DispatchEitherWay(t, a.marks, b.marks, Met{A: a.id, B: b.id},
				Met{A: b.id, B: a.id})
			fresh++
		}
	}
	if fresh == 0 {
		return
	}
	s.making.Create(fresh)
	k := 0
	for s.making.Next() {
		made := s.made.Slice(&s.making.Cursor)
		for i := range s.making.IDs {
			for s.pairs[k].known {
				k++
			}
			made[i] = meeting{A: s.bodies[s.pairs[k].a].id, B: s.bodies[s.pairs[k].b].id}
			k++
		}
	}
}

// has the step's pairs of bodies overlapping, sorted by their ids
func (s *wholes) overlapping() {
	s.pairs = s.pairs[:0]
	n := len(s.bodies)
	sweep := n > sweepPast && !s.w.config.Space.Edges.WrapsX()
	if sweep {
		slices.SortFunc(s.bodies, byLeft)
	}
	for i := range n {
		for j := i + 1; j < n; j++ {
			if sweep && s.bodies[j].box.TopLeft.X > s.bodies[i].box.BottomRight.X {
				break
			}
			if _, ok := s.bodies[i].box.DeepestOverlapWith(&s.bodies[j].box); !ok {
				continue
			}
			if s.bodies[i].id < s.bodies[j].id {
				s.pairs = append(s.pairs, pair{a: i, b: j})
			} else {
				s.pairs = append(s.pairs, pair{a: j, b: i})
			}
		}
	}
	slices.SortFunc(s.pairs, s.byIDs)
}

func byLeft(a, b body) int { return cmp.Compare(a.box.TopLeft.X, b.box.TopLeft.X) }

func (s *wholes) pairsByIDs(p, q pair) int {
	return cmp.Or(cmp.Compare(s.bodies[p.a].id, s.bodies[q.a].id),
		cmp.Compare(s.bodies[p.b].id, s.bodies[q.b].id))
}

func (s *wholes) pairToMeeting(p pair, m meeting) int {
	return cmp.Or(cmp.Compare(s.bodies[p.a].id, m.A), cmp.Compare(s.bodies[p.b].id, m.B))
}
