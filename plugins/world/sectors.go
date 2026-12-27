package world

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/uid"
)

// the world cut into sectors, each ticked at the fullest level an observer sees it at or a Keen
// entity keeps it at, the marks moved with them
type sectors struct {
	w         *module
	grid      *sector.Grid
	ladder    lod.Ladder
	observers []sector.Observers
	// the observers' cameras as of this tick, gathered by gather
	cams   []camera.Camera
	gather func(cam camera.Camera)
	// by observer, row j kept for the camera owners[j]: the level it sees every sector at, held
	// (lod.Ladder.Hold), and those levels graded among the sectors drawn
	owners []camera.Camera
	raw    [][]lod.Level
	graded [][]lod.Level
	// by row, what its camera showed when the row was last held and what grading it gave then
	held []heldRow
	// by row and sector: the row's travel up to which the sector's level stands whatever its
	// distance, and the band of scales over which it stands
	until  [][]float64
	lo, hi [][]float32
	// by row and sector, the scale its level was last held at
	scales [][]float32
	// the scales at which a level may change, the ladder's thresholds and each over Hysteresis
	cuts []float32
	// the sectors graded finer than their raw levels at the last pass, over every observer
	lifts int
	// the sector an observer's viewpoint lies in and the eight round it, as hold walks a row
	round []int
	// the distances at which a level may change, as hold walks a row
	dists []float32
	// the ground's height under a world point (Write.SetGround), nil for none; by corner of the
	// sectors, Cols()+1 a row, the ground there as last read, the scale at a sector's point worked
	// out on it; the corner read again next, and the sectors round those whose ground moved this
	// tick
	ground     func(at geom.Vec) float32
	floor      []float32
	floorNext  int
	regrounded []int
	// the observer seenBy last found, looked at first: the views refresh one after another, and a
	// drawer asks on the frame's goroutine meanwhile
	last atomic.Int32
	// by sector: the fullest level a Keen entity in it or round it keeps it at, Omitted for none
	keen     []lod.Level
	keens    *goke.Query
	keenBase goke.Comp[Base]
	keenOf   goke.Comp[sector.Keen]
	// by sector: the level it is ticked at, every one Omitted as a game begins
	level []lod.Level
	// by sector: whether it is held at the close scale, and the clock's time a sector held but
	// ticked coarser leaves it at, zero while ticked at it; the sectors held, in order
	close  []bool
	leaves []time.Duration
	closes []int
	// the levels switched off: every sector ticked at Standard
	unbanded bool
	// the close scale's two levels one rung of the grading and of the paces (Settings.CloseAsOne)
	closeAsOne bool
	// the level every sector is ticked at with no observer, the ladder's Unobserved
	unobserved lod.Level
	// the finest level any observer sees a sector at, a Keen entity's none, and by the level
	// ticked how many levels coarser than it that is, Omitted's none
	finest lod.Level
	far    [lod.Levels]uint8
	// by level
	marks [lod.Levels]goke.CompID
	// by how many levels coarser than the finest seen: none's none
	fars [lod.Omitted]goke.CompID
	// by level but Omitted, and those spawned since the last pass, carrying no level's mark yet
	walks  [lod.Omitted]levelWalk
	fresh  levelWalk
	lookup *goke.Query
	base   goke.Comp[Base]
	off    goke.OptComp[sector.L6]
	// those at Omitted by the sector they sleep in, the space not holding them
	sleep     [][]uid.UID64
	sleepers  *goke.Query
	sleepBase goke.Comp[Base]
	asleep    bool
	woke      []int
	ids       []uid.UID64
	// entities at each level at the last pass, Omitted's but those it holds since
	counts [lod.Levels]int
}

func newSectors(w *module) *sectors {
	s := &sectors{w: w, closeAsOne: w.config.CloseAsOne}
	s.gather = func(cam camera.Camera) { s.cams = append(s.cams, cam) }
	cfg := w.config
	if cfg.Sectors.Buckets <= 0 {
		if cfg.LOD != (lod.Ladder{}) {
			panic("world: a ladder needs sectors, Config.Sectors.Buckets")
		}
		return s
	}
	cfg.LOD.Check()
	s.ladder = cfg.LOD
	s.unobserved = cfg.LOD.Unobserved.Level()
	side := float32(cfg.Sectors.Buckets) * float32(w.space.BucketSize)
	space := cfg.Space
	s.grid = sector.NewGrid(space.Width, space.Height, space.Edges.WrapsX(), space.Edges.WrapsY(),
		side)
	s.level = make([]lod.Level, s.grid.Len())
	s.close = make([]bool, s.grid.Len())
	s.leaves = make([]time.Duration, s.grid.Len())
	s.keen = make([]lod.Level, s.grid.Len())
	s.sleep = make([][]uid.UID64, s.grid.Len())
	s.restart()
	return s
}

func (s *sectors) Init(si *goke.SysInit) {
	if s.grid == nil {
		return
	}
	s.marks = [lod.Levels]goke.CompID{si.RegComp[sector.L0](), si.RegComp[sector.L1](),
		si.RegComp[sector.L2](), si.RegComp[sector.L3](), si.RegComp[sector.L4](),
		si.RegComp[sector.L5](), si.RegComp[sector.L6]()}
	s.fars = [lod.Omitted]goke.CompID{0, si.RegComp[sector.Far1](), si.RegComp[sector.Far2](),
		si.RegComp[sector.Far3](), si.RegComp[sector.Far4](), si.RegComp[sector.Far5]()}
	si.RegComp[sector.Abstract]()
	for k := range lod.Omitted {
		s.walks[k].build(si, markOf(k))
	}
	s.fresh.build(si, excludeMarks()...)
	s.lookup = si.NewQueryBuilder(&s.base).Optional(&s.off).Build()
	s.sleepers = si.NewQueryBuilder(&s.sleepBase).Include(goke.Include[sector.L6]()).Build()
	s.keens = si.NewQueryBuilder(&s.keenBase, &s.keenOf).Build()
}

// heldRow is what a row was last held for: its camera showing the same holds it as it is, its
// levels a fixed point of lod.Ladder.Hold and the grading for the same inputs; one that only
// moved holds again the sectors its move may change
type heldRow struct {
	shown  shownKey
	keyed  bool
	lifts  int
	finest lod.Level
	// whether the close scale's two levels were one rung of the grading it gave
	closeAsOne bool
	// how far the viewpoint went since the row was held whole, and its sector then
	travel float64
	home   int
	// whether the lines of sight run parallel, the whole picture at one scale, and that scale
	parallel bool
	scale    float32
}

// shownKey is all a camera's row is held by: its lines of sight, the picture's bounds (the layer
// its tests reach), its viewport and resolution, how far it sees and its viewpoint
type shownKey struct {
	rays      camera.RayField
	bounds    geom.AABB
	w, h, res float32
	sight     float32
	x, y      float32
	viewpoint bool
}

// keyOf is cam's shownKey, false for a camera that cannot say its lines of sight
func keyOf(cam camera.Camera) (shownKey, bool) {
	r, ok := cam.(camera.Rays)
	if !ok {
		return shownKey{}, false
	}
	rays, ok := r.Rays()
	if !ok {
		return shownKey{}, false
	}
	k := shownKey{rays: rays, bounds: cam.Bounds(), res: camera.ResolutionOf(cam),
		sight: camera.SightOf(cam)}
	k.w, k.h = cam.Viewport()
	k.x, k.y, k.viewpoint = camera.Viewpoint(cam)
	return k, true
}

// the level a fresh entity is taken to be marked at: none of them
const unmarked = lod.Level(lod.Levels)

// the filter of the entities carrying level's mark, of those below Omitted
func markOf(level lod.Level) goke.Opt {
	switch level {
	case lod.L0:
		return goke.Include[sector.L0]()
	case lod.L1:
		return goke.Include[sector.L1]()
	case lod.L2:
		return goke.Include[sector.L2]()
	case lod.L3:
		return goke.Include[sector.L3]()
	case lod.L4:
		return goke.Include[sector.L4]()
	}
	return goke.Include[sector.L5]()
}

// the filters leaving out every entity a level's mark is on but those of the levels in keep
func excludeMarks(keep ...lod.Level) []goke.Opt {
	out := make([]goke.Opt, 0, lod.Levels)
	for k := range lod.Level(lod.Levels) {
		if slices.Contains(keep, k) {
			continue
		}
		switch k {
		case lod.L0:
			out = append(out, goke.Exclude[sector.L0]())
		case lod.L1:
			out = append(out, goke.Exclude[sector.L1]())
		case lod.L2:
			out = append(out, goke.Exclude[sector.L2]())
		case lod.L3:
			out = append(out, goke.Exclude[sector.L3]())
		case lod.L4:
			out = append(out, goke.Exclude[sector.L4]())
		case lod.L5:
			out = append(out, goke.Exclude[sector.L5]())
		default:
			out = append(out, goke.Exclude[sector.L6]())
		}
	}
	return out
}

// the entities a level's filters let through, with the pace's mark of each chunk
type levelWalk struct {
	q    *goke.Query
	base goke.Comp[Base]
	far1 goke.OptComp[sector.Far1]
	far2 goke.OptComp[sector.Far2]
	far3 goke.OptComp[sector.Far3]
	far4 goke.OptComp[sector.Far4]
	far5 goke.OptComp[sector.Far5]
}

func (w *levelWalk) build(si *goke.SysInit, filters ...goke.Opt) {
	w.q = si.NewQueryBuilder(&w.base).Optional(&w.far1, &w.far2, &w.far3, &w.far4, &w.far5).
		With(filters...).Build()
}

// how many levels coarser than the finest seen the chunk under cur is marked
func (w *levelWalk) far(cur *goke.Cursor) uint8 {
	switch {
	case w.far1.Present(cur):
		return 1
	case w.far2.Present(cur):
		return 2
	case w.far3.Present(cur):
		return 3
	case w.far4.Present(cur):
		return 4
	case w.far5.Present(cur):
		return 5
	}
	return 0
}

// what an entity carries of its sector: the level ticked there and how many levels coarser than
// the finest seen that is
type mark struct {
	level lod.Level
	far   uint8
}

// Update lays each sector at the fullest level an observer sees it at or a Keen entity keeps it
// at and moves the marks: of the entities asleep in the sectors that came back from Omitted, then
// of every entity awake whose sector's marks are not the ones it carries.
func (s *sectors) Update(cb *goke.CmdBuf, _ time.Duration) {
	if s.grid == nil {
		return
	}
	if !s.asleep {
		s.lull()
	}
	s.observe()
	if !s.unbanded {
		s.keep()
	}
	s.woke = s.woke[:0]
	now, wait := s.w.clock.Read().Time(), s.ladder.FoldAfter()
	held := false
	for i, from := range s.level {
		to := lod.Standard
		if !s.unbanded {
			to = s.ticked(i)
		}
		if to != from {
			s.level[i] = to
			if from == lod.Omitted {
				s.woke = append(s.woke, i)
			}
		}
		switch {
		case to < lod.Standard:
			s.leaves[i] = 0
			held = held || !s.close[i]
			s.close[i] = true
		case !s.close[i]:
		case s.leaves[i] == 0:
			s.leaves[i] = now + wait
		case now >= s.leaves[i]:
			s.close[i], s.leaves[i], held = false, 0, true
		}
	}
	if held {
		s.closes = s.closes[:0]
		for i, c := range s.close {
			if c {
				s.closes = append(s.closes, i)
			}
		}
	}
	from := s.finest
	if s.closeAsOne {
		from = max(from, lod.L1)
	}
	for k := range lod.Omitted {
		s.far[k] = uint8(max(k, from) - from)
	}
	s.ids = s.ids[:0]
	for _, i := range s.woke {
		s.wake(i)
	}
	slices.Sort(s.ids)
	for _, id := range slices.Compact(s.ids) {
		s.lookup.Seek(id)
		c := s.base.At(s.lookup.Cursor()).Pos.Center()
		at := s.grid.Of(c.X, c.Y)
		s.move(cb, id, mark{level: lod.Omitted}, s.markOf(at), at)
	}
	clear(s.counts[:])
	for k := range s.walks {
		s.remark(cb, &s.walks[k], lod.Level(k))
	}
	s.remark(cb, &s.fresh, unmarked)
}

// moves the marks of every entity w walks, marked at level, whose sector's are not the ones it
// carries
func (s *sectors) remark(cb *goke.CmdBuf, w *levelWalk, level lod.Level) {
	for w.q.All(); w.q.Next(); {
		cur := w.q.Cursor()
		from := mark{level, w.far(cur)}
		bases := w.base.Slice(cur)
		for j, id := range cur.IDs {
			c := bases[j].Pos.Center()
			at := s.grid.Of(c.X, c.Y)
			to := s.markOf(at)
			if to != from {
				s.move(cb, id, from, to, at)
			}
			s.counts[to.level]++
		}
	}
}

// the marks of the entities in sector i
func (s *sectors) markOf(i int) mark {
	level := s.level[i]
	return mark{level, s.far[level]}
}

// the level each observer sees every sector at, held and graded
func (s *sectors) observe() {
	s.cams = s.cams[:0]
	for _, o := range s.observers {
		o.Observers(s.gather)
	}
	for len(s.raw) < len(s.cams) {
		s.owners = append(s.owners, nil)
		s.raw = append(s.raw, make([]lod.Level, s.grid.Len()))
		s.graded = append(s.graded, make([]lod.Level, s.grid.Len()))
		s.held = append(s.held, heldRow{})
		s.until = append(s.until, make([]float64, s.grid.Len()))
		s.lo = append(s.lo, make([]float32, s.grid.Len()))
		s.hi = append(s.hi, make([]float32, s.grid.Len()))
		s.scales = append(s.scales, make([]float32, s.grid.Len()))
	}
	s.lifts = 0
	s.finest = s.unobserved
	if len(s.cams) > 0 {
		s.finest = lod.Omitted
	}
	s.reground()
	for j, cam := range s.cams {
		s.take(j, cam)
		key, keyed := keyOf(cam)
		h := &s.held[j]
		if h.closeAsOne != s.closeAsOne {
			h.closeAsOne = s.closeAsOne
			h.lifts, h.finest = s.grade(s.raw[j], s.graded[j])
		}
		switch {
		case keyed && h.keyed && h.shown == key:
			if len(s.regrounded) > 0 && !h.parallel && s.refloor(j, cam) {
				h.lifts, h.finest = s.grade(s.raw[j], s.graded[j])
			}
		case keyed && h.keyed && h.moved(cam, key):
			if s.rehold(j, cam) {
				h.lifts, h.finest = s.grade(s.raw[j], s.graded[j])
			}
		default:
			*h = heldRow{shown: key, keyed: keyed, closeAsOne: s.closeAsOne}
			s.hold(j, cam)
			h.lifts, h.finest = s.grade(s.raw[j], s.graded[j])
		}
		s.lifts += s.held[j].lifts
		s.finest = min(s.finest, s.held[j].finest)
	}
}

// has row j kept for cam: the row it had, else one at Omitted everywhere, which the first pass lays
// at once
func (s *sectors) take(j int, cam camera.Camera) {
	if s.owners[j] == cam {
		return
	}
	if k := slices.Index(s.owners[j+1:], cam); k >= 0 {
		k += j + 1
		s.owners[j], s.owners[k] = s.owners[k], s.owners[j]
		s.raw[j], s.raw[k] = s.raw[k], s.raw[j]
		s.graded[j], s.graded[k] = s.graded[k], s.graded[j]
		s.held[j], s.held[k] = s.held[k], s.held[j]
		s.until[j], s.until[k] = s.until[k], s.until[j]
		s.lo[j], s.lo[k] = s.lo[k], s.lo[j]
		s.hi[j], s.hi[k] = s.hi[k], s.hi[j]
		s.scales[j], s.scales[k] = s.scales[k], s.scales[j]
		return
	}
	s.owners[j] = cam
	s.held[j] = heldRow{}
	for i := range s.raw[j] {
		s.raw[j][i] = lod.Omitted
	}
}

// rowHold is how a row is held: by its camera, the ladder as far as it sees, the margin of the
// hysteresis and of the picture, and its viewpoint
type rowHold struct {
	cam    camera.Camera
	ladder lod.Ladder
	margin float32
	x, y   float32
	ok     bool
	// the distances from the viewpoint at which a level may change: the sight and the rings, and
	// each a margin further
	dists []float32
}

// holdOf is how cam's row is held, s.round the viewpoint's sector and the eight round it
func (s *sectors) holdOf(cam camera.Camera, dists []float32) rowHold {
	hd := rowHold{cam: cam, ladder: s.ladder.Widened(camera.SightOf(cam)),
		margin: s.grid.Side() / 2}
	hd.x, hd.y, hd.ok = camera.Viewpoint(cam)
	s.round = s.round[:0]
	if hd.ok {
		home := s.grid.Of(hd.x, hd.y)
		s.round = append(s.round, home)
		s.grid.Neighbours(home, func(j int) { s.round = append(s.round, j) })
	}
	dists = dists[:0]
	for _, r := range hd.ladder.Rings {
		if r > 0 {
			dists = append(dists, r, r+hd.margin)
		}
	}
	if r := hd.ladder.Sight; r > 0 {
		dists = append(dists, r, r+hd.margin)
	}
	hd.dists = dists
	if s.cuts == nil {
		for _, c := range s.ladder.Scales {
			if c > 0 {
				s.cuts = append(s.cuts, c, c*lod.Hysteresis)
			}
		}
		slices.Sort(s.cuts)
	}
	return hd
}

// the level cam sees every sector at, from the scale shown at the sector's point nearest its
// viewpoint and how far that lies, a coarser one than row j had only half a sector past it; a
// sector the picture does not show, grown by that margin, no finer than Strategic, but for the
// viewpoint's sector and the eight round it, which go on whole whichever way the camera looks
func (s *sectors) hold(j int, cam camera.Camera) {
	h := &s.held[j]
	hd := s.holdOf(cam, s.dists[:0])
	s.dists = hd.dists
	h.home = -1
	if hd.ok {
		h.home = s.round[0]
	}
	if h.parallel = h.keyed && oneWay(h.shown.rays); h.parallel {
		h.scale = camera.ScaleShown(cam, hd.x, hd.y, 0)
	}
	for i, from := range s.raw[j] {
		nx, ny, dist := s.grid.Nearest(i, hd.x, hd.y)
		if !hd.ok {
			box := s.grid.Box(i)
			nx, ny = (box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2
			dist = 0
		}
		z := float32(0)
		if !h.parallel {
			z = s.floorAt(i, nx, ny)
		}
		s.raw[j][i] = s.at(&hd, j, i, from, camera.ScaleShown(cam, nx, ny, z), dist)
	}
}

// moved is whether a level of h's row cam, showing key now, may have changed only where rehold
// looks: its sight the same and a viewpoint before and now, and lines of sight running parallel
// still showing the picture at the scale they did; the viewpoint's way counted to h's travel
func (h *heldRow) moved(cam camera.Camera, key shownKey) bool {
	was := h.shown
	if was.sight != key.sight || !was.viewpoint || !key.viewpoint ||
		oneWay(key.rays) != h.parallel ||
		h.parallel && camera.ScaleShown(cam, key.x, key.y, 0) != h.scale {
		return false
	}
	h.travel += math.Hypot(float64(key.x-was.x), float64(key.y-was.y))
	h.shown = key
	return true
}

// oneWay is whether rays run all one way, which shows the whole picture at one scale
func oneWay(rays camera.RayField) bool {
	return rays.DDX == [3]float32{} && rays.DDY == [3]float32{}
}

// rehold holds again the sectors of row j its camera's move may have changed: those whose
// distance the viewpoint's travel may have taken past a ring or the sight, those whose picture
// decides them, those round the viewpoint it left or came to, and where the lines of sight do
// not run parallel those whose scale left its band; true where a level changed
func (s *sectors) rehold(j int, cam camera.Camera) bool {
	h := &s.held[j]
	hd := s.holdOf(cam, s.dists[:0])
	s.dists = hd.dists
	until, lo, hi := s.until[j], s.lo[j], s.hi[j]
	if home := s.round[0]; home != h.home {
		until[home] = math.Inf(-1)
		s.grid.Neighbours(home, func(i int) { until[i] = math.Inf(-1) })
		if h.home >= 0 {
			until[h.home] = math.Inf(-1)
			s.grid.Neighbours(h.home, func(i int) { until[i] = math.Inf(-1) })
		}
		h.home = home
	}
	// camera.ScaleShown, its camera's scaler and resolution looked up once
	scaler, scales := cam.(camera.Scaler)
	res := camera.ResolutionOf(cam)
	changed := false
	for i, from := range s.raw[j] {
		used := h.travel >= until[i]
		if !used && h.parallel {
			continue
		}
		nx, ny, dist := s.grid.Nearest(i, hd.x, hd.y)
		scale := h.scale
		if !h.parallel {
			if scales {
				scale = scaler.ScaleAt(nx, ny, s.floorAt(i, nx, ny)) / res
			} else {
				scale = cam.Zoom() / res
			}
			if !used && scale >= lo[i] && scale < hi[i] {
				s.scales[j][i] = scale
				continue
			}
		}
		if level := s.at(&hd, j, i, from, scale, dist); level != from {
			s.raw[j][i] = level
			changed = true
		}
	}
	return changed
}

// at is sector i's level in row j held from from at scale, dist from the viewpoint, its bounds
// noted: the travel up to which no distance it may lie at changes it, none where the picture
// decides it, and the band of scales over which it stands
func (s *sectors) at(hd *rowHold, j, i int, from lod.Level, scale, dist float32) lod.Level {
	level := hd.ladder.Hold(from, scale, dist, hd.margin)
	s.scales[j][i] = scale
	reach := float32(math.Inf(1))
	for _, d := range hd.dists {
		// a margin for the rounding of the distances worked out and compared
		reach = min(reach, f32.Abs(dist-d)-1e-5*(dist+d))
	}
	if level < lod.Strategic && !slices.Contains(s.round, i) {
		reach = 0
		if !s.shown(hd.cam, i, hd.margin) {
			level = lod.Strategic
		}
	}
	h := &s.held[j]
	s.until[j][i] = h.travel + float64(reach)
	if !h.parallel {
		s.lo[j][i], s.hi[j][i] = s.band(scale)
	}
	return level
}

// band is the scales round scale no cut falls among, each end a hair within its cut
func (s *sectors) band(scale float32) (lo, hi float32) {
	lo, hi = f32.Inf(-1), f32.Inf(1)
	for _, c := range s.cuts {
		if c > scale {
			return lo, c * (1 - 1e-5)
		}
		lo = c * (1 + 1e-5)
	}
	return lo, hi
}

// whether cam's picture shows the sector i grown by margin
func (s *sectors) shown(cam camera.Camera, i int, margin float32) bool {
	box := s.grid.Box(i)
	m := geom.NewVec(margin, margin)
	return cam.Visible(geom.NewAABB(box.TopLeft.Sub(m), box.BottomRight.Add(m)))
}

// has graded raw with no sector drawn more than a level coarser than one drawn beside it, or with
// closeAsOne a rung, the close scale's two levels one (L0 beside L2), each level lifting the
// sectors round it in turn from the finest; one at Omitted stays so and lifts none.
// It is how many were lifted and the finest level graded.
func (s *sectors) grade(raw, graded []lod.Level) (lifts int, finest lod.Level) {
	copy(graded, raw)
	for k := lod.L0; k+1 < lod.Omitted; k++ {
		to := k + 1
		if s.closeAsOne {
			to = max(to, lod.Standard)
		}
		for i, l := range graded {
			if l != k {
				continue
			}
			s.grid.Neighbours(i, func(j int) {
				if l := graded[j]; l > to && l < lod.Omitted {
					graded[j] = to
				}
			})
		}
	}
	finest = lod.Omitted
	for i, l := range graded {
		if l < raw[i] {
			lifts++
		}
		finest = min(finest, l)
	}
	return lifts, finest
}

// the fullest level each sector is kept at by the Keen entities in it and round it, those asleep
// too
func (s *sectors) keep() {
	for i := range s.keen {
		s.keen[i] = lod.Omitted
	}
	for s.keens.All(); s.keens.Next(); {
		cur := s.keens.Cursor()
		bases, keens := s.keenBase.Slice(cur), s.keenOf.Slice(cur)
		for j := range bases {
			c := bases[j].Pos.Center()
			at, level := s.grid.Of(c.X, c.Y), keens[j].Level
			s.keen[at] = min(s.keen[at], level)
			s.grid.Neighbours(at, func(i int) { s.keen[i] = min(s.keen[i], level) })
		}
	}
}

// the level sector i is ticked at: the fullest an observer draws it at, or the ladder's
// Unobserved with no observer, or a Keen entity keeps it at
func (s *sectors) ticked(i int) lod.Level {
	level := s.keen[i]
	if len(s.cams) == 0 {
		return min(level, s.unobserved)
	}
	for j := range s.cams {
		level = min(level, s.graded[j][i])
	}
	return level
}

// the level the sector holding (x, y) is ticked at; Standard without sectors or with the levels
// off
func (s *sectors) levelAt(x, y float32) lod.Level { return s.levelOf(s.of(x, y)) }

// the level sector i is ticked at; Standard without sectors or with the levels off
func (s *sectors) levelOf(i int) lod.Level {
	if s.grid == nil || s.unbanded {
		return lod.Standard
	}
	return s.level[i]
}

// the level a thing standing for good over box is ticked at, the finest of the sectors under the
// cell it lives in; Standard without sectors or with the levels off
func (s *sectors) levelOver(box geom.AABB, small float32) lod.Level {
	if s.grid == nil || s.unbanded {
		return lod.Standard
	}
	level := lod.Omitted
	tier, cell := s.grid.Fit(box, small)
	s.grid.Under(tier, cell, func(i int) { level = min(level, s.level[i]) })
	return level
}

// the sector holding (x, y); a world of no sectors is one, 0
func (s *sectors) of(x, y float32) int {
	if s.grid == nil {
		return 0
	}
	return s.grid.Of(x, y)
}

// appends to dst the sectors box covers with the part of it in each; a world of no sectors is
// one, 0, holding the whole of it
func (s *sectors) cover(box geom.AABB, dst []sector.Part) []sector.Part {
	if s.grid == nil {
		return append(dst, sector.Part{Box: box})
	}
	return s.grid.Cover(box, dst)
}

// the level cam draws sector i at as an observer, a copy of one as it; the level ticked for a
// camera that is none
func (s *sectors) seenBy(cam camera.Camera, i int) lod.Level {
	cam, cams := camera.OriginOf(cam), s.cams
	k := int(s.last.Load())
	if k >= len(cams) || cams[k] != cam {
		if k = slices.Index(cams, cam); k < 0 {
			return s.level[i]
		}
		s.last.Store(int32(k))
	}
	return s.graded[k][i]
}

// the scale cam's level of sector i was held at as an observer, a copy of one as it; for a
// camera that is none, the scale it shows at the sector's middle
func (s *sectors) scaleBy(cam camera.Camera, i int) float32 {
	cam, cams := camera.OriginOf(cam), s.cams
	k := int(s.last.Load())
	if k >= len(cams) || cams[k] != cam {
		if k = slices.Index(cams, cam); k < 0 {
			box := s.grid.Box(i)
			return camera.ScaleShown(cam, (box.TopLeft.X+box.BottomRight.X)/2,
				(box.TopLeft.Y+box.BottomRight.Y)/2, 0)
		}
	}
	return s.scales[k][i]
}

// lays every entity marked Omitted in the sector it sleeps in, as a game begins or after a load
func (s *sectors) lull() {
	for i := range s.sleep {
		s.sleep[i] = s.sleep[i][:0]
	}
	for s.sleepers.All(); s.sleepers.Next(); {
		cur := s.sleepers.Cursor()
		for j, b := range s.sleepBase.Slice(cur) {
			c := b.Pos.Center()
			i := s.grid.Of(c.X, c.Y)
			s.sleep[i] = append(s.sleep[i], cur.IDs[j])
		}
	}
	s.asleep = true
}

// gathers the entities asleep in sector i still marked Omitted; one moved off sleeps on where it
// is if that sector is Omitted too
func (s *sectors) wake(i int) {
	for _, id := range s.sleep[i] {
		if !s.lookup.Seek(id) || !s.off.Present(s.lookup.Cursor()) {
			continue
		}
		c := s.base.At(s.lookup.Cursor()).Pos.Center()
		if at := s.grid.Of(c.X, c.Y); at != i && s.level[at] == lod.Omitted {
			s.sleep[at] = append(s.sleep[at], id)
			continue
		}
		s.ids = append(s.ids, id)
	}
	s.sleep[i] = s.sleep[i][:0]
}

// every sector Omitted again, its sleepers laid anew and every observer's levels begun afresh: as a
// game begins and after a load
func (s *sectors) restart() {
	if s.grid != nil {
		for i := range s.level {
			s.level[i] = lod.Omitted
		}
		clear(s.close)
		clear(s.leaves)
		s.closes = s.closes[:0]
		clear(s.owners)
		s.asleep = false
	}
}

// to the marks of sector at, sleeping in it at Omitted
func (s *sectors) move(cb *goke.CmdBuf, id uid.UID64, from, to mark, at int) {
	if from.far != to.far {
		if from.far != 0 {
			cb.RemoveCompOne(id, s.fars[from.far])
		}
		switch to.far {
		case 1:
			cb.AddOne(id, s.fars[to.far], sector.Far1{})
		case 2:
			cb.AddOne(id, s.fars[to.far], sector.Far2{})
		case 3:
			cb.AddOne(id, s.fars[to.far], sector.Far3{})
		case 4:
			cb.AddOne(id, s.fars[to.far], sector.Far4{})
		case 5:
			cb.AddOne(id, s.fars[to.far], sector.Far5{})
		}
	}
	if from.level == to.level {
		return
	}
	if from.level != unmarked {
		cb.RemoveCompOne(id, s.marks[from.level])
	}
	switch to.level {
	case lod.L0:
		cb.AddOne(id, s.marks[to.level], sector.L0{})
	case lod.L1:
		cb.AddOne(id, s.marks[to.level], sector.L1{})
	case lod.L2:
		cb.AddOne(id, s.marks[to.level], sector.L2{})
	case lod.L3:
		cb.AddOne(id, s.marks[to.level], sector.L3{})
	case lod.L4:
		cb.AddOne(id, s.marks[to.level], sector.L4{})
	case lod.L5:
		cb.AddOne(id, s.marks[to.level], sector.L5{})
	default:
		s.sleep[at] = append(s.sleep[at], id)
		cb.AddOne(id, s.marks[to.level], sector.L6{})
	}
}

// the sectors as a camera's view sees them
type seenSectors struct{ s *sectors }

var (
	_ view.Sectors = seenSectors{}
	_ view.Scaled  = seenSectors{}
)

func (s seenSectors) Len() int            { return s.s.grid.Len() }
func (s seenSectors) Cols() int           { return s.s.grid.Cols() }
func (s seenSectors) Box(i int) geom.AABB { return s.s.grid.Box(i) }
func (s seenSectors) Of(x, y float32) int { return s.s.grid.Of(x, y) }
func (s seenSectors) Ladder() lod.Ladder  { return s.s.ladder }

func (s seenSectors) Level(cam camera.Camera, i int) lod.Level { return s.s.seenBy(cam, i) }

func (s seenSectors) Scale(cam camera.Camera, i int) float32 { return s.s.scaleBy(cam, i) }

type seenReport struct{ w *module }

func (r seenReport) Report(line func(label, value string)) {
	if r.w.sectors.grid == nil || len(r.w.views) == 0 {
		return
	}
	var n [lod.Levels]int
	r.w.views[0].Sectors(func(_ int, _ geom.AABB, l lod.Level) { n[l]++ })
	line("Sectors seen", levelsOf(n[:lod.Omitted]))
	r.w.p.reportFeatures(r.w.views[0], line)
}

type sectorsReport struct{ w *module }

func (r sectorsReport) Report(line func(label, value string)) {
	s := r.w.sectors
	if s.grid == nil {
		return
	}
	var in [lod.Levels]int
	for _, l := range s.level {
		in[l]++
	}
	if s.unbanded {
		line("Sectors", levelsOf(in[:])+"\nlevels off")
	} else {
		line("Sectors", levelsOf(in[:]))
	}
	line("Sectors lifted", strconv.Itoa(s.lifts))
	counts := s.counts
	awake := 0
	for _, n := range counts[:lod.Omitted] {
		awake += n
	}
	counts[lod.Omitted] = max(r.w.telemetry.Count-awake, 0)
	line("Entities by level", levelsOf(counts[:]))
}

// the levels' numbers a line each, L0 first
func levelsOf(n []int) string {
	var b strings.Builder
	for k, v := range n {
		if k > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "L%d %d", k, v)
	}
	return b.String()
}
