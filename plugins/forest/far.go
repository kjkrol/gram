package forest

import (
	"embed"
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

//go:embed shaders
var shaders embed.FS

var farShader = render.NewMeshShaderWith("forest far", render.Files(shaders, "shaders/far.wgsl"),
	[]render.Uniform{
		{Name: "FarViewProj", Size: 16},
		{Name: "FarEye", Size: 3},
		{Name: "FarBend", Size: 1},
		{Name: "FarRight", Size: 3},
		{Name: "FarLook", Size: 3},
		{Name: "FarPerspective", Size: 1},
		{Name: "FarLight", Size: 3},
		{Name: "FarHaze", Size: 4},
		{Name: "FarHazeWay", Size: 3},
		{Name: "FarSight", Size: 4},
		{Name: "FarViewport", Size: 2},
		{Name: "FarUncovering", Size: 1},
		{Name: "FarUncoveredIn", Size: 4},
	}).Instanced(2)

// the mean colour of each of the kinds' photographs, a texel each, laid once
var meanShader = render.NewMeshShaderWith("forest far means",
	render.Files(shaders, "shaders/mean.wgsl"), nil)

// a tree's instance as drawn: where its foot stands, its kind's row and turn, then how many
// times its size it is drawn
const drawnFloats = 8

// the kinds' table: a kind a row, its body's width, height, the height its card leans about
// and how steeply an eye looks down for the one from above, then the rectangles on the world's
// atlas of its eight sides and of the one from above
const (
	tableSides = world.BodyViews + 1
	tableWide  = 4 + 4*tableSides
)

// how many plots the board is asked of a publish at most, as the sectors' trees are laid, the
// nearest first, a sector begun laid whole; how many publishes after its ground is drawn finer a
// sector's trees are set on it again, its finer meshes read by then; how many sectors' trees
// are kept laid at most, those wanted least lately let go past it; and every how many publishes
// the trees kept are counted for the panel
const (
	farPlots   = 16384
	farFeet    = 60
	farKept    = 8192
	farCounted = 32
)

// how finely a sector's share of its trees is told: steps of an eighth of a halving, so a camera
// moving a little keeps what it draws; and the fade's steps
const (
	shareSteps = 8
	fadeSteps  = 16
)

var (
	_ render.Direct    = (*far)(nil)
	_ render.Overlying = (*far)(nil)
	_ plugin.Bound     = (*far)(nil)
	_ plugin.Publisher = (*far)(nil)
	_ render.Reporter  = (*far)(nil)
)

// far draws the forests' trees past their entities where no sheet of the world stands in for
// them: the trees their stands plant, kept by sector, as cards of the trees' bodies, every one
// at the strategic scale's first level, a share of them drawn larger at its second as Far says
type far struct {
	p *Plugin

	fields *goke.Query
	base   goke.Comp[world.Base]
	field  goke.Comp[world.Field]
	roles  goke.OptComp[tag.Tags[cond.Roles]]
	// the fields' parts by sector, and the fields they were cut of: how many, their ids mixed
	parts   [][]farPart
	nFields int
	idsMix  uint64
	// the outlines' changes as the trees laid were last asked about
	outlines uint64
	cover    []sector.Part

	// by sector the share and the growth of its trees a scale thins them to, as last worked out
	thin []farThin

	// the sectors' trees laid, by sector, how many sectors' are and how many trees they hold as
	// last counted, a count of those laid and of the publishes
	laid    []*farLaid
	kept    int
	counted int
	gens    uint64
	publish uint64
	ranks   []rankedTree
	queue   []farWant

	// the world's atlas the cards are read off, the kinds' table and each kind's row by name
	atlas *world.Atlas
	table *render.Image
	means *render.Image
	rows  map[string]int

	// what each camera draws, as published and as drawn, and the sectors each view wants
	next, shown map[camera.Camera]*farDrawn
	wants       [][]farWant
	hazes       bool
	hazed       bool
	// whether the world's sheets stand for the trees far off, as last published
	sheets bool

	// what the first camera made draws and what is kept, as last published
	counts farCounts

	// what the camera composed last draws, the frame's light on it, and whether the trees give
	// way to what the world uncovers before it
	drawing *farDrawn
	light   render.Light
	gives   bool
	opts    render.DrawMeshOptions
	own     map[string][]float32
	boxed   map[string]any
}

// farThin is what thinned made of a scale, thinning from from on
type farThin struct{ scale, from, share, grow float32 }

// farWant is a sector a camera draws far trees of: its share of them, how many times their size
// they are drawn, which of its parts' trees (every one's, or a bit a part, the trees within a
// massed stand alone of those deep says), and the scale it is seen at
type farWant struct {
	sector int
	share  float32
	grow   float32
	every  bool
	parts  uint64
	deep   uint64
	scale  float32
	level  lod.Level
}

// upto is the rank the trees of the share w asks of lie under
func (w farWant) upto() uint32 { return uint32(min(math.Ceil(float64(w.share)*ranks), ranks)) }

// farCounts is how many trees the first camera made draws and of how many sectors, and how
// many sectors' trees are kept laid and how many trees they hold
type farCounts struct{ drawn, sectors, kept, trees, worked, waiting int }

// farDrawn is the trees a camera draws, kept on the GPU, and what they were gathered of
type farDrawn struct {
	sum  uint64
	inst *render.Instances
	n    int
}

func newFar(p *Plugin) *far {
	return &far{p: p,
		next: map[camera.Camera]*farDrawn{}, shown: map[camera.Camera]*farDrawn{},
		own: map[string][]float32{}, boxed: map[string]any{}}
}

func (r *far) Init(si *goke.SysInit) {
	r.fields = si.NewQueryBuilder(&r.base, &r.field).Include(goke.Include[world.Aggregate]()).
		Optional(&r.roles).Build()
}

// Overlies: drawn among the figures, over the ground's layers.
func (*far) Overlies() {}

// Publish works out what each camera draws next: the sectors its view sees whose trees no
// entity and no sheet stands for, their trees laid as they are first wanted.
func (r *far) Publish() {
	r.publish++
	clear(r.next)
	r.hazes = r.p.ground != nil && r.p.ground.Hazes()
	if len(r.p.stands.made) == 0 || !r.looked() {
		return
	}
	albedo, _, _, _, perUnit := r.p.worldPlugin.Read(0).Sheet()
	// over the world's sheets the trees within a massed stand alone, which no entity stands for
	if r.sheets = albedo != nil || perUnit > 0; r.sheets && !r.p.mass.any() {
		return
	}
	r.refield()
	views := r.p.worldPlugin.Read(0).Views()
	r.wants = slices.Grow(r.wants[:0], len(views))[:len(views)]
	r.queue = r.queue[:0]
	for k, v := range views {
		r.wants[k] = r.wants[k][:0]
		if cam := v.Camera(); cam != nil && seeing(cam) {
			r.wants[k] = r.want(v, r.wants[k])
		}
	}
	slices.SortFunc(r.queue, func(a, b farWant) int { return cmpScale(a.scale, b.scale) })
	worked, waiting := 0, 0
	for _, w := range r.queue {
		l := r.laid[w.sector]
		if worked >= farPlots {
			waiting++
			continue
		}
		fresh := l == nil
		if fresh {
			// its feet set again once the meshes of the level it is drawn at are read
			l = r.newLaid(r.parts[w.sector])
			l.level, l.again = w.level, r.publish+farFeet
			l.outlines = r.p.worldPlugin.Read(0).Outlines().Changes().
				Round(w.sector, r.p.widestCrown()/2)
			r.laid[w.sector] = l
			r.kept++
		}
		l.used = r.publish
		worked += r.lay(w.sector, r.parts[w.sector], l, w.upto())
		// the feet set anew where the ground is drawn finer than they were set at, and again
		// once its finer meshes are read
		if !fresh && (w.level < l.level || l.due(r.publish)) {
			worked += r.foot(l)
			l.again = 0
			if w.level < l.level {
				l.level, l.again = w.level, r.publish+farFeet
			}
		}
	}
	r.counts = farCounts{worked: worked, waiting: waiting}
	for k, v := range views {
		if cam := v.Camera(); cam != nil && len(r.wants[k]) > 0 {
			d := r.gather(camera.OriginOf(cam), r.wants[k])
			r.next[camera.OriginOf(cam)] = d
			if k == 0 {
				r.counts.drawn, r.counts.sectors = d.n, len(r.wants[k])
			}
		}
	}
	r.forget()
	// the trees kept are counted now and then: the panel alone reads them
	if r.publish%farCounted == 1 {
		r.counted = 0
		for _, l := range r.laid {
			if l == nil {
				continue
			}
			for _, part := range l.parts {
				r.counted += len(part.trees)
			}
		}
	}
	r.counts.kept, r.counts.trees = r.kept, r.counted
}

// Report is the far trees' part of the telemetry panel: what the first camera made draws, and
// what is kept laid.
func (r *far) Report(line func(label, value string)) {
	c := r.counts
	line("Far trees", fmt.Sprintf("%d drawn of %d sectors, one draw\n%d sectors kept, %d trees"+
		"\n%d plots worked, %d sectors waiting", c.drawn, c.sectors, c.kept, c.trees, c.worked,
		c.waiting))
}

// looked reports whether the world's looks are closed, the kinds' table read off them
func (r *far) looked() bool {
	if r.atlas == nil {
		wa, _ := r.p.worldPlugin.Read(0).Atlas().(*world.Atlas)
		if wa == nil {
			return false
		}
		r.atlas = wa
		if r.table = r.tableOf(wa); r.table != nil {
			r.means = render.NewImage(tableSides, len(r.p.types.names))
			r.means.Defer(func(dst *render.Image) {
				dst.DrawMesh(nil, meanShader, &render.DrawMeshOptions{Vertices: 6,
					Images: [4]*render.Image{wa.Atlas(), r.table}, Uniforms: map[string]any{}})
			})
		}
	}
	return r.table != nil
}

// tableOf is the kinds' table read off the world's atlas, each kind's row in rows
func (r *far) tableOf(wa *world.Atlas) *render.Image {
	names := r.p.types.names
	if len(names) == 0 {
		return nil
	}
	pix := make([]byte, 0, 4*tableWide*len(names))
	put := func(v float32) { pix = binary.LittleEndian.AppendUint32(pix, math.Float32bits(v)) }
	for _, name := range names {
		t := r.p.types.Named(name)
		spec := t.spec
		var sides [tableSides]render.SpriteID
		wide, tall, top, steep := spec.Crown, spec.Height, spec.Height/2, float32(0)
		if b := wa.BodyOf(t.kind); b != nil {
			wide, tall, top, steep = b.Wide, b.Tall, b.TopAt, b.Steep()
			copy(sides[:], b.Views[:])
			sides[world.BodyViews] = b.Top
		} else {
			for k := range sides {
				sides[k] = t.kind.SpriteID()
			}
		}
		put(wide)
		put(tall)
		put(top)
		put(steep)
		for _, id := range sides {
			u0, v0, u1, v1 := wa.UV(id)
			put(u0)
			put(v0)
			put(u1)
			put(v1)
		}
	}
	img := render.NewImage(tableWide, len(names))
	img.WritePixels(pix)
	return img
}

// refield cuts the fields anew by sector where they changed, letting go of the trees laid of
// them, else of the sectors the outlines changed round
func (r *far) refield() {
	if !r.cut() {
		r.replant()
	}
}

// cut cuts the fields anew by sector where they changed, letting go of the trees laid of them,
// and reports whether they did
func (r *far) cut() bool {
	read := r.p.worldPlugin.Read(0)
	n, mix := 0, uint64(0)
	for r.fields.All(); r.fields.Next(); {
		for _, id := range r.fields.Cursor().IDs {
			n++
			mix += uint64(id) * 0x9E3779B97F4A7C15
		}
	}
	if n == r.nFields && mix == r.idsMix {
		return false
	}
	r.nFields, r.idsMix = n, mix
	clear(r.parts)
	clear(r.laid)
	r.kept = 0
	for r.fields.All(); r.fields.Next(); {
		cur := r.fields.Cursor()
		bases, fields := r.base.Slice(cur), r.field.Slice(cur)
		var roles []tag.Tags[cond.Roles]
		if r.roles.Present(cur) {
			roles = r.roles.Slice(cur)
		}
		for i, id := range cur.IDs {
			var plays tag.Tags[cond.Roles]
			if roles != nil {
				plays = roles[i]
			}
			r.cover = read.FieldParts(&bases[i], fields[i], r.cover[:0])
			for _, pt := range r.cover {
				if pt.Sector >= len(r.parts) {
					r.parts = append(r.parts, make([][]farPart, pt.Sector+1-len(r.parts))...)
				}
				r.parts[pt.Sector] = append(r.parts[pt.Sector], farPart{whole: id, box: pt.Box,
					roles: plays, centre: bases[i].Pos.Center()})
			}
		}
	}
	if len(r.laid) < len(r.parts) {
		r.laid = append(r.laid, make([]*farLaid, len(r.parts)-len(r.laid))...)
	}
	if len(r.thin) < len(r.parts) {
		r.thin = append(r.thin, make([]farThin, len(r.parts)-len(r.thin))...)
	}
	return true
}

// partsIn are the fields' parts in sector i
func (r *far) partsIn(i int) []farPart {
	if i < 0 || i >= len(r.parts) {
		return nil
	}
	return r.parts[i]
}

// part is the forest whole's part in sector, the fields cut anew where they changed
func (r *far) part(whole uid.UID64, sector int) (farPart, bool) {
	r.cut()
	for _, pt := range r.partsIn(sector) {
		if pt.whole == whole {
			return pt, true
		}
	}
	return farPart{}, false
}

// holds reports whether the forest whole stands over the world point at
func (r *far) holds(whole uid.UID64, at geom.Vec) bool {
	for _, pt := range r.partsIn(r.p.worldPlugin.Read(0).SectorOf(at.X, at.Y)) {
		if pt.whole == whole && within(pt.box, at) {
			return true
		}
	}
	return false
}

// replant lets go of the trees laid of the sectors the outlines changed round, within a crown's
// reach: they are planted anew as they are wanted
func (r *far) replant() {
	changes := r.p.worldPlugin.Read(0).Outlines().Changes()
	if changes.Any() == r.outlines {
		return
	}
	r.outlines = changes.Any()
	reach := r.p.widestCrown() / 2
	for i, l := range r.laid {
		if l != nil && l.outlines != changes.Round(i, reach) {
			r.laid[i] = nil
			r.kept--
		}
	}
}

// want appends to dst the sectors v sees far trees of, and queues those not laid yet
func (r *far) want(v *view.View, dst []farWant) []farWant {
	if v.Grid() == nil {
		return dst
	}
	read := r.p.worldPlugin.Read(0)
	ladder := v.Grid().Ladder()
	from := r.p.far.From
	if from == 0 {
		from = ladder.Scales[lod.L4]
	}
	least := r.p.far.Least
	if least == 0 {
		least = 0.25
	}
	r.p.shown.Seen(v, func(at world.Showing) {
		i, level := at.Sector, at.Level
		if i >= len(r.parts) || len(r.parts[i]) == 0 {
			return
		}
		parts := r.parts[i]
		w := farWant{sector: i, share: 1, grow: 1, scale: v.Scale(i), level: level}
		standing := at.Form == standingForm
		if !standing && !r.sheets {
			w.every = true
		} else if len(parts) > 64 {
			return
		}
		for k, pt := range parts {
			unfolded := read.Unfolded(pt.whole, i)
			switch {
			case w.every:
			case unfolded && r.p.mass.playedBy(pt.roles) && !r.p.mass.standing(pt, i):
				// its massed stands' trees within it, which no entity stands for: at the
				// strategic scale over the sheets only till it folds and they are previewed
				w.deep |= 1 << k
			case standing && !unfolded && !r.sheets:
				// the entities' but where the parts are not unfolded yet
				w.parts |= 1 << k
			}
		}
		if !w.every && w.parts == 0 && w.deep == 0 {
			return
		}
		if at.Form == thinnedForm && from > 0 && w.scale < from {
			// worked out anew only as the scale it is seen at moves: every sector, every publish
			t := &r.thin[i]
			if t.scale != w.scale || t.from != from {
				*t = farThin{scale: w.scale, from: from}
				t.share, t.grow = thinned(w.scale, from, least)
			}
			if w.share, w.grow = t.share, t.grow; w.share == 0 {
				return
			}
		}
		if l := r.laid[i]; l != nil && !l.short(w.upto()) && w.level >= l.level &&
			!l.due(r.publish) {
			l.used = r.publish
		} else {
			r.queue = append(r.queue, w)
		}
		dst = append(dst, w)
	})
	return dst
}

// thinned is the share of a sector's trees drawn where a world unit spans scale shown pixels,
// thinning from from on and none under least of it, and how many times their size they are
// drawn so they cover as much; over the last eighth of the range they shrink to nothing
func thinned(scale, from, least float32) (share, grow float32) {
	low := least * from
	if scale < low {
		return 0, 0
	}
	// halvings of the share, in steps, so a camera moving a little keeps what it draws
	halvings := math.Round(2*math.Log2(float64(from/scale))*shareSteps) / shareSteps
	share = float32(math.Exp2(-halvings))
	grow = float32(math.Exp2(halvings / 2))
	if fade := (scale - low) / ((from - low) / 8); fade < 1 {
		grow *= f32.Round(fade*fadeSteps) / fadeSteps
	}
	return share, grow
}

// due reports whether l's feet are to be set again at the publish now
func (l *farLaid) due(now uint64) bool { return l.again != 0 && now >= l.again }

// short reports whether some part of l is laid short of the rank upto
func (l *farLaid) short(upto uint32) bool { return l.least < upto }

func cmpScale(a, b float32) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}

// gather is what cam draws of the sectors it wants: kept as it was where nothing changed,
// else gathered anew, the nearest sectors first
func (r *far) gather(cam camera.Camera, wants []farWant) *farDrawn {
	sum := uint64(14695981039346656037)
	mixIn := func(v uint64) { sum = (sum ^ v) * 1099511628211 }
	for _, w := range wants {
		mixIn(uint64(w.sector))
		mixIn(uint64(math.Float32bits(w.share)))
		mixIn(uint64(math.Float32bits(w.grow)))
		mixIn(w.parts)
		mixIn(w.deep)
		if w.every {
			mixIn(1)
		}
		if l := r.laid[w.sector]; l != nil {
			mixIn(l.gen)
		}
		for k, pt := range r.partsIn(w.sector) {
			if w.deep&(1<<k) != 0 {
				mixIn(r.p.mass.of(pt.whole, w.sector, pt.box).gen)
			}
		}
	}
	if was := r.shown[cam]; was != nil && was.sum == sum {
		return was
	}
	d := &farDrawn{sum: sum}
	if data := r.gathered(wants); len(data) > 0 {
		d.n, d.inst = len(data)/drawnFloats, render.NewInstances(data)
	}
	return d
}

// gathered is the instances of the trees of the sectors wanted, the nearest sectors first
func (r *far) gathered(wants []farWant) []float32 {
	slices.SortStableFunc(wants, func(a, b farWant) int { return cmpScale(a.scale, b.scale) })
	var data []float32
	for _, w := range wants {
		l := r.laid[w.sector]
		if l == nil {
			continue
		}
		for k, part := range l.parts {
			deep := !w.every && w.parts&(1<<k) == 0
			if deep && w.deep&(1<<k) == 0 {
				continue
			}
			var e *massed
			if deep {
				pt := r.parts[w.sector][k]
				e = r.p.mass.of(pt.whole, w.sector, pt.box)
			}
			for _, t := range part.trees[:part.within(w.upto())] {
				if deep && !e.has(&r.p.mass, r.p.stands.made[t.stand()], t.plot()) {
					continue
				}
				data = append(data, t.tree[:]...)
				data = append(data, w.grow, 0, 0, 0)
			}
		}
	}
	return data
}

// forget lets go of the trees laid of the sectors wanted least lately past farKept
func (r *far) forget() {
	if r.kept <= farKept+farKept/8 {
		return
	}
	used := make([]uint64, 0, r.kept)
	for _, l := range r.laid {
		if l != nil {
			used = append(used, l.used)
		}
	}
	slices.Sort(used)
	last := used[len(used)-farKept]
	for i, l := range r.laid {
		if l != nil && l.used < last {
			r.laid[i] = nil
			r.kept--
		}
	}
}

// Swap has what was published last drawn, letting go of what no camera draws any more.
func (r *far) Swap() {
	r.hazed = r.hazes
	for cam, d := range r.shown {
		if n := r.next[cam]; (n == nil || n.inst != d.inst) && d.inst != nil {
			d.inst.Release()
		}
	}
	r.shown, r.next = r.next, r.shown
	clear(r.next)
}

// Compose has the trees cam draws drawn in the cutout pass.
func (r *far) Compose(f *render.Frame, cam camera.Camera) {
	r.drawing = r.shown[camera.OriginOf(cam)]
	if r.drawing == nil || r.drawing.n == 0 || !seeing(cam) {
		r.drawing = nil
		return
	}
	r.light = f.Lit(0, 0, 0, render.TakesAll&^render.TakesLamps).Light
	r.gives = r.p.worldPlugin.Read(0).GivesWayDrawn(cam)
	f.DrawCutout()
}

// Draw draws the trees composed, cut at half their alpha.
func (r *far) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	if r.drawing == nil || t.Pass != render.Cutout || t.Screen == nil || t.Depth == nil {
		return
	}
	rays, _ := cam.(camera.Rays)
	field, ok := rays.Rays()
	if !ok {
		return
	}
	w, h := cam.Viewport()
	tr, ok := camera.SceneTransform(field, w, h)
	if !ok {
		return
	}
	right, persp := field.DX, float32(0)
	if field.DDX != ([3]float32{}) || field.DDY != ([3]float32{}) {
		right, persp = field.DDX, 1
	}
	// level, so a card across it stands upright
	if l := f32.Hypot(right[0], right[1]); l > 0 {
		right = [3]float32{right[0] / l, right[1] / l, 0}
	}
	if r.opts.Uniforms == nil {
		r.opts.Uniforms = map[string]any{}
	}
	u.Into(r.opts.Uniforms)
	r.set("FarViewProj", tr.M[:]...)
	r.set("FarEye", tr.Eye[:]...)
	r.set("FarBend", tr.Bend)
	r.set("FarRight", right[:]...)
	r.set("FarLook", field.Dir[:]...)
	r.set("FarPerspective", persp)
	r.set("FarLight", r.light[:]...)
	var seeing, up float32
	var way [3]float32
	if r.p.sky != nil {
		seeing, up, way = r.p.sky.Air().Seen(cam, r.hazed)
	}
	r.set("FarHaze", seeing, up, 0, 0)
	r.set("FarHazeWay", way[:]...)
	var fog [4]float32
	if v := r.p.worldPlugin.Read(0).ViewFor(cam); v != nil {
		fog = v.Fogging()
	}
	r.set("FarSight", fog[:]...)
	r.set("FarViewport", w, h)
	r.set("FarUncovering", 0)
	r.set("FarUncoveredIn", 0, 0, 0, 0)
	r.opts.ReadDepth = nil
	if r.gives && t.Uncovered != nil {
		x0, y0, x1, y1 := uncoveredIn(t, w, h)
		r.set("FarUncovering", 1)
		r.set("FarUncoveredIn", x0, y0, x1, y1)
		r.opts.ReadDepth = t.Uncovered
	}
	r.opts.Depth, r.opts.WriteDepth = t.Depth, true
	r.opts.Images[0], r.opts.Images[1], r.opts.Images[2] = r.atlas.Atlas(), r.table, r.means
	r.opts.Kept, r.opts.Vertices = r.drawing.inst, 6
	t.Screen.DrawMesh(nil, farShader, &r.opts)
}

// uncoveredIn is the rectangle the uncovered lie in (render.Target.UncoveredIn, the pixels of a
// viewport w by h), in the pixels of the target's texture; the whole of it where none is told
func uncoveredIn(t render.Target, w, h float32) (x0, y0, x1, y1 float32) {
	b := t.Screen.Bounds()
	x, y := float32(b.Min.X), float32(b.Min.Y)
	sx, sy := float32(b.Dx())/w, float32(b.Dy())/h
	in := [4]float32{0, 0, w, h}
	if t.UncoveredIn != nil {
		in = *t.UncoveredIn
	}
	return x + in[0]*sx, y + in[1]*sy, x + in[2]*sx, y + in[3]*sy
}

// set puts the uniform name, boxed once
func (r *far) set(name string, v ...float32) {
	u, ok := r.own[name]
	if !ok || len(u) != len(v) {
		u = make([]float32, len(v))
		r.own[name], r.boxed[name] = u, u
	}
	copy(u, v)
	r.opts.Uniforms[name] = r.boxed[name]
}

// seeing reports whether cam lays the world by its lines of sight, as the cards are laid
func seeing(cam camera.Camera) bool {
	_, rays := cam.(camera.Rays)
	return rays
}

// the forms a sector's trees are drawn in by its level: standing as entities, the far trees
// drawn where a part is not unfolded yet; the far trees, every one; the far trees thinned
const (
	standingForm = 1 + iota
	farForm
	thinnedForm
)
