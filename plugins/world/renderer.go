package world

import (
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	ilook "github.com/kjkrol/gram/plugins/world/internal/look"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

var _ render.Direct = (*renderer)(nil)
var _ render.Overlying = (*renderer)(nil)

type renderer struct {
	// what Publish reads (publisher.go)
	renderQuery *goke.Query
	base        goke.Comp[Base]
	appearance  goke.Comp[render.Appearance]
	z           goke.OptComp[Z]
	lies        goke.OptComp[Lie]
	active      goke.OptComp[cgoke.Active]
	keen        goke.OptComp[sector.Keen]
	asleep      goke.OptComp[sector.L6]
	field       goke.OptComp[Field]
	aggregate   goke.OptComp[Aggregate]
	unfolded    goke.OptComp[Unfolded]
	fixed       goke.OptComp[Fixed]
	pieceOf     goke.OptComp[PieceOf]
	whole       goke.OptComp[Whole]
	unseen      goke.OptComp[Unseen]
	rules       *Rules
	layers      [][]render.Appearance
	shown       []bool
	actives     []cgoke.Active
	rest        goke.OptComp[Rest]
	rests       []Rest
	phased      map[render.SpriteID]phase // a material's effect, for how far it has run
	views       func() map[camera.Camera]*view.View
	seeing      []*view.View // the views published
	// the stretches unfolded, by whole and sector those Publish found, and whether it has yet
	stretches  *goke.Query
	stretch    goke.Comp[stretch]
	unfoldedIn []place
	found      bool
	// the Wholes' handles, by identity the slot of the cell of the tiers each lives in, as Publish
	// meets its first piece, whether it has yet, and the one found last
	handles    *goke.Query
	handleBase goke.Comp[Base]
	homes      []home
	homed      bool
	last       home
	// the sectors a box covers, nil in a world of none; a field's parts, and those recorded; the
	// sectors round a thing fixed, as Publish and as Compose read its level by a seam
	covers  func(box geom.AABB, dst []sector.Part) []sector.Part
	parts   []sector.Part
	pieces  []plane.AABB
	reach   []sector.Part
	reached []sector.Part
	// by view published, what it keeps of each level's entities; thinned, whether any thins
	keeps   []keeping
	thinned bool
	// nil, the composer's own
	clock func() time.Duration
	// the game's time this publish, and whether any body is posed by it
	now   time.Duration
	posed bool
	// the time since the publish before, and how far round its striding clip each entity
	// published then had gone, and each published now has
	since             time.Duration
	strides, striding map[uid.UID64]float32

	figures render.Buffered[figures]

	lighting Lighting
	atlas    render.AtlasSource
	look     func() Look
	fog      *[3]float32 // the fog's colour where nothing else gives it
	shaded   map[render.SpriteID]render.MaterialID
	lying    map[render.SpriteID]bool
	standing map[render.SpriteID]bool
	cutout   map[render.SpriteID]bool
	bodied   map[render.SpriteID]*Bodied
	sway     map[render.SpriteID]float32
	edges    map[render.SpriteID]render.SpriteID
	// the sprites uncovered and those giving way to them, and whether a plugin's source gives way
	// to them too (Write.GivesWay)
	bared      map[render.SpriteID]bool
	giving     map[render.SpriteID]bool
	othersGive bool
	// these by sprite, for the frame's loop: a map a layer an entity was a fifth of Compose
	flags    []spriteFlag
	shadedOf []render.MaterialID
	edgeOf   []render.SpriteID
	swayOf   []float32
	bodyOf   []*Bodied
	// how far the bodies stand whole, nil in a world without the setting
	bodiesReach func() lod.Level
	// whether what gives way does before a camera loose and before one riding a unit; nil, as
	// the settings start: before the loose one alone
	givesWay func() (loose, riding bool)
	quads    []camera.Quad
	// by sprite, whether it is a material: shaded's keys
	materials []bool
	// whether a camera with an eye saw the last publish
	eyedSeen bool
	// what stands at L4, a point a figure, and the light they are drawn in; the counts by them
	points render.Sprites
	litFor pointLight
	labels render.Labels
	// the world's size and edges, for the sector an entity at a picture's edge is drawn by
	space SpaceCfg
	// the photographs of what stands, Read.Sheet's, none without sectors, and how a frame's are
	// developed as a draw first reads them
	sheet      sheets
	developing func(*render.Image)
	// what stands for good as last walked, and the world's Restills, nil where none counts them
	standers standers
	restills func() uint64
	// how the loose units are gathered at the strategic scale, in banners and counted
	far farring
}

func newRenderer(atlas render.AtlasSource, views func() map[camera.Camera]*view.View,
	rules *Rules, look func() Look) *renderer {
	s := &renderer{atlas: atlas, views: views, rules: rules, look: look}
	s.developing = s.develop
	return s
}

// develop develops the photographs of the frame drawn into the sheets.
func (s *renderer) develop(*render.Image) { s.sheet.develop(&s.figures.Front().sheet, s.atlas) }

func (s *renderer) shade(shaded map[render.SpriteID]render.MaterialID,
	phased map[render.SpriteID]phase) {
	s.shaded, s.phased = shaded, phased
	s.materials = s.materials[:0]
	for id := range shaded {
		for int(id) >= len(s.materials) {
			s.materials = append(s.materials, false)
		}
		s.materials[id] = true
	}
	s.table()
}

func (s *renderer) lie(lying map[render.SpriteID]bool, edges map[render.SpriteID]render.SpriteID,
	standing map[render.SpriteID]bool) {
	s.lying, s.edges, s.standing = lying, edges, standing
	s.table()
}

// mark names the sprites drawn as cutouts
func (s *renderer) mark(cutout map[render.SpriteID]bool) {
	s.cutout = cutout
	s.table()
}

// ways names the sprites uncovered and those giving way to them
func (s *renderer) ways(bared, giving map[render.SpriteID]bool) {
	s.bared, s.giving = bared, giving
	s.table()
}

// sways names the sprites whose entities sway, and by how much
func (s *renderer) sways(sway map[render.SpriteID]float32) {
	s.sway = sway
	s.table()
}

// bodies names the sprites of the kinds with a body, each with it
func (s *renderer) bodies(bodied map[render.SpriteID]*Bodied) {
	s.bodied = bodied
	s.table()
}

type spriteFlag uint16

const (
	flagShaded spriteFlag = 1 << iota
	flagLying
	flagStanding
	flagEdged
	flagCutout
	flagSways
	flagBodied
	flagUncovered
	flagGivesWay
)

// table lays shaded, lying, standing, cutout, sway, bodies, edges and the ways given out by
// sprite
func (s *renderer) table() {
	clear(s.flags)
	clear(s.shadedOf)
	clear(s.edgeOf)
	clear(s.swayOf)
	clear(s.bodyOf)
	for id, m := range s.shaded {
		s.flag(id, flagShaded)
		s.shadedOf[id] = m
	}
	for id, on := range s.lying {
		if on {
			s.flag(id, flagLying)
		}
	}
	for id, on := range s.standing {
		if on {
			s.flag(id, flagStanding)
		}
	}
	for id, on := range s.bared {
		if on {
			s.flag(id, flagUncovered)
		}
	}
	for id, on := range s.giving {
		if on {
			s.flag(id, flagGivesWay)
		}
	}
	for id, on := range s.cutout {
		if on {
			s.flag(id, flagCutout)
		}
	}
	for id, e := range s.edges {
		s.flag(id, flagEdged)
		s.edgeOf[id] = e
	}
	for id, amount := range s.sway {
		s.flag(id, flagSways)
		s.swayOf[id] = amount
	}
	s.posed = false
	for id, b := range s.bodied {
		s.flag(id, flagBodied)
		s.bodyOf[id] = b
		s.posed = s.posed || b.plays != nil
	}
}

func (s *renderer) flag(id render.SpriteID, f spriteFlag) {
	for int(id) >= len(s.flags) {
		s.flags = append(s.flags, 0)
		s.shadedOf = append(s.shadedOf, 0)
		s.edgeOf = append(s.edgeOf, 0)
		s.swayOf = append(s.swayOf, 0)
		s.bodyOf = append(s.bodyOf, nil)
	}
	s.flags[id] |= f
}

// of is what the tables say of the sprite id, nothing of one past them
func (s *renderer) of(id render.SpriteID) spriteFlag {
	if int(id) < len(s.flags) {
		return s.flags[id]
	}
	return 0
}

// formAt is the form a body stands in at level, the bodies standing whole out to reach
func formAt(level, reach lod.Level) BodyForm {
	switch {
	case level > reach:
		return BodyCard
	case level >= lod.L3:
		return BodyCoarse
	}
	return BodyWhole
}

// lain reports whether the sprite id is a mesh lying (Bodied.Lain) and e lies over a rectangle
// it is drawn out over
func (s *renderer) lain(id render.SpriteID, e *figure) bool {
	if e.lie == 0 || s.of(id)&flagBodied == 0 {
		return false
	}
	b := s.bodyOf[id]
	return b.Lain && b.Long > 0 && b.Broad > 0
}

// paced is the sprite the kind own, drawn as id, casts its shadow in at the pace of its clip
// counted from 1: its own in that pose, where it is drawn as itself and goes round in one
func (s *renderer) paced(own, id render.SpriteID, pace int) render.SpriteID {
	if pace == 0 || id != own || int(own) >= len(s.bodyOf) {
		return id
	}
	if b := s.bodyOf[own]; b != nil && pace <= len(b.Paces) {
		return b.Paces[pace-1].Own
	}
	return id
}

// TurnOf is how a body is turned about its foot, radians: the way dir its entity is headed, or,
// standing with no heading, each its own way by mid, where it stands, the same every time.
func TurnOf(dir, mid geom.Vec) float32 {
	if dir.X != 0 || dir.Y != 0 {
		return f32.Atan2(dir.Y, dir.X)
	}
	h := math.Float32bits(mid.X)*2654435761 ^ math.Float32bits(mid.Y)*2246822519
	h ^= h >> 15
	return float32(h%6283) / 1000
}

// Clock is the game time the frame's animations go by, the tactical clock's as shown.
func (s *renderer) Clock() (time.Duration, bool) {
	f := s.figures.Front()
	return f.shown, f.clocked
}

func (*renderer) Overlies() {}

// Compose hands f every entity published in sight of cam in its kind's look at the level cam sees
// it at, as the world's Look lays it, lit as the Lighting says, in white light without one: the
// Look knows what leans them, the world its entities. What it sees at L4, and at L5 in no look
// declared there, it draws itself, a point each; a field over each sector of it, at that sector's
// level, casting nothing; what cam rides in, fastened Inside, it leaves out but for its shadow;
// what a sheet holding a photograph of it stands in the place of from L4 on, it leaves out there;
// what stands by a seam it draws at the finer side's level, what lives in a cell of the tiers at
// the cell's; the units cam drew in banners, it draws as their banners' badges, their counts in
// them; the counts of points by them.
func (s *renderer) Compose(f *render.Frame, cam camera.Camera) {
	s.points.Reset()
	s.labels.Reset()
	if s.atlas == nil {
		return
	}
	figs := s.figures.Front()
	if s.fog != nil && !f.Uniformed("Fog") {
		f.Uniform("Fog", s.fog[:]...)
	}
	look := s.look()
	d, direct := look.(DirectLook)
	if direct {
		d.Begin(f, cam)
	}
	sp := s.space
	s.points.Wrap(float32(sp.Width), float32(sp.Height), sp.Edges.WrapsX(), sp.Edges.WrapsY())
	s.labels.Wrap(float32(sp.Width), float32(sp.Height), sp.Edges.WrapsX(), sp.Edges.WrapsY())
	s.litFor.ok = false
	lies, _ := look.(LyingLook)
	uprights, _ := look.(UprightLook)
	foggy, _ := look.(FoggyLook)
	uncovering, _ := look.(UncoveringLook)
	cutouts, _ := look.(CutoutLook)
	bodies, _ := look.(BodyLook)
	cutAny := false
	// only where a kind's look declares either, and what gives way does before this camera, is
	// a figure's way told to the look, and only as it changes from the figure before
	if len(s.bared) == 0 || len(s.giving) == 0 && !s.othersGive || !figs.givesWay(cam) {
		uncovering = nil
	}
	bare, gives := false, false
	held := figs.sheet.held
	v := figs.views[camera.OriginOf(cam)]
	tiered := figs.sheet.tiersOf(v)
	var levels byLevel
	wa, _ := s.atlas.(*Atlas)
	if wa != nil {
		levels = wa.levels
	}
	// a view sorting by height alone has the frame asked where a figure lies only when it is lower
	sorts := cam.Projection().Sorts()
	// a camera with an eye sees no sheet: what a sheet stands in for is a point of its blob to it
	eyed := hasEye(cam)
	rider, inside := ridden(cam)
	// the most a figure casts of a live shadow at each level, the lighting's to say
	var casts [lod.Levels]render.Casting
	if s.lighting != nil {
		for l := range casts {
			casts[l] = s.lighting.Casting(lod.Level(l))
		}
	}
	lowest, low, any, drew := render.Nearest, float32(0), false, false
	for k := range figs.all {
		e := &figs.all[k]
		if v == nil {
			continue
		}
		box, z, wide := e.box, e.z, e.piece
		var level lod.Level
		if !wide {
			if !v.Contains(e.id) {
				continue
			}
			level = s.level(v, box.AABB, Position{AABB: box}.Center())
			switch {
			case e.ringed && e.tier == 0:
				level = s.drawn(v, box.AABB, level, &s.reached)
			case e.ringed && tiered != nil:
				if l := tiered.at(e.tier); l != lod.Omitted {
					level = l
				}
			}
		} else {
			var seen bool
			if level, seen = s.pieceAt(v, box); !seen {
				continue
			}
		}
		if e.sheet > 0 && level >= lod.Strategic && held[e.sheet-1] != 0 {
			if eyed && wa != nil {
				mid := Position{AABB: box}.Center()
				if !any || sorts || z.Altitude < low {
					if at := f.Lifted(mid.X, mid.Y, z.Altitude, lifted(e)); !any ||
						at.Before(lowest) {
						lowest, low, any = at, z.Altitude, true
					}
				}
				drew = s.standIn(f, e, box, figs.layers[e.from], levels, level, wa,
					v.Fog(mid.X, mid.Y)) || drew
			}
			continue
		}
		if e.banner && bannerAt(wa, figs.layers[e.from].SpriteID, level) {
			continue
		}
		mid := Position{AABB: box}.Center()
		layers := figs.layers[e.from : e.from+int32(e.n)]
		if !levels.anyAt(layers, level) {
			continue
		}
		pointing := drawnAsPoint(wa, layers[0].SpriteID, level)
		if id, ok := levels.at(layers[0].SpriteID, level); ok && !pointing && !wide {
			own := layers[0].SpriteID
			id = s.paced(own, id, layers[0].pose.Pace)
			shadow := cast(e.shadow, casts[level])
			if s.of(own)&flagBodied != 0 {
				f.CastOver(s.bodyOf[own].Foot, TurnOf(e.dir, mid), box.AABB, z.Altitude,
					z.Height, shadow, s.atlas, id)
			} else {
				f.Cast(box.AABB, z.Altitude, z.Height, shadow, s.atlas, id)
			}
		}
		if inside && e.id == rider {
			continue
		}
		// coarsely: no edges, flat where it would stand
		coarse := level > lod.Standard
		// in relief a kind with a body stands as it, whole as far as the bodies reach
		bodied := bodies != nil && sorts && !pointing && !wide
		whole := bodied && s.of(layers[0].SpriteID)&flagBodied != 0 &&
			(level <= figs.reach || s.lain(layers[0].SpriteID, e))
		// a figure whole in every layer is a cutout: it takes no place among what is seen through
		cut := cutouts != nil && !pointing && !wide && (!coarse || whole) &&
			s.allCut(layers, levels, level)
		if cut {
			cutAny = true
		} else if !any || sorts || z.Altitude < low {
			if at := f.Lifted(mid.X, mid.Y, z.Altitude, lifted(e)); !any || at.Before(lowest) {
				lowest, low, any = at, z.Altitude, true
			}
		}
		if pointing {
			drew = s.point(f, cam, e, box, layers, levels, level, v.Fog(mid.X, mid.Y)) || drew
			continue
		}
		if foggy != nil {
			foggy.Fog(v.Fog(mid.X, mid.Y))
		}
		if cut {
			cutouts.Cutout(true)
		}
		lit := f.Lit(mid.X, mid.Y, z.Altitude, e.shadow.Take)
		// guarded: Compose is past what the compiler inlines a call into
		if e.shadow.Shelter != 0 {
			lit = f.LitUnder(mid.X, mid.Y, z.Altitude, e.shadow.Shelter)
		}
		for _, l := range layers {
			id, ok := levels.at(l.SpriteID, level)
			if !ok {
				continue
			}
			a := l.Appearance
			a.SpriteID = id
			fl := s.of(id)
			if fl&flagSways != 0 && a.Sway == 0 {
				a.Sway = s.swayOf[id]
			}
			if uncovering != nil {
				if on := fl&flagUncovered != 0; on != bare {
					bare = on
					uncovering.Uncover(on)
				}
				if on := fl&flagGivesWay != 0; on != gives {
					gives = on
					uncovering.GiveWay(on)
				}
			}
			if bodied && fl&flagBodied != 0 {
				b, pose, form := s.bodyOf[id], l.pose, formAt(level, figs.reach)
				if s.lain(id, e) {
					// whole over its rectangle, from its entity's Height under its Altitude
					lie := figs.lies[e.lie-1]
					pose.Drawn = geom.NewVec(lie.Length/b.Long, lie.Width/b.Broad)
					over := plane.NewAABB(geom.NewVec(box.TopLeft.X+e.dir.X*lie.Ahead,
						box.TopLeft.Y+e.dir.Y*lie.Ahead), box.Size.X, box.Size.Y)
					under := z
					under.Altitude -= z.Height
					if form == BodyCard {
						form = BodyCoarse
					}
					bodies.Body(f, cam, over, under, s.atlas, b, TurnOf(e.dir, mid), pose, form,
						a, lit)
					continue
				}
				// a card is the body as made, level and its hung part as hung
				if form == BodyCard && (pose.Lean != geom.Vec{} || pose.Bend != 0) {
					form = BodyCoarse
				}
				bodies.Body(f, cam, box, z, s.atlas, b, TurnOf(e.dir, mid), pose, form, a, lit)
				continue
			}
			// from above a body is seen from above, turned as it stands: an Angle runs
			// against the clock, a turn from x towards y
			var glows *Bodied
			if !sorts && fl&flagBodied != 0 && !wide {
				b := s.bodyOf[id]
				a.SpriteID = b.Above
				if p := l.pose.Pace; p > 0 && p <= len(b.Paces) {
					a.SpriteID = b.Paces[p-1].Above
				}
				// what lies is laid over its rectangle, headed as its entity is
				if !s.lain(id, e) {
					a.Angle = -TurnOf(e.dir, mid) * 180 / math.Pi
				}
				if b.Shines {
					glows = b
				}
			}
			if fl&flagShaded != 0 {
				s.material(f, cam, e, box, s.shadedOf[id], l.progress)
				continue
			}
			if lies != nil && fl&flagLying != 0 && e.lie > 0 && !wide {
				lain := figs.lies[e.lie-1]
				lain.Edged = lain.Edged && fl&flagEdged != 0 && !coarse
				lies.Lay(f, cam, box, e.dir, lain, z, s.atlas, a, s.edgeOf[id], lit)
				continue
			}
			// a field's piece lies on its ground, under what stands there
			if lies != nil && (fl&flagLying != 0 || wide) {
				lies.Lie(f, cam, box, z, s.atlas, a, lit)
				continue
			}
			if uprights != nil && fl&flagStanding != 0 && !coarse && !wide {
				uprights.Upright(f, cam, box, z, s.atlas, a, lit)
				continue
			}
			look.Sprite(f, cam, box, z, s.atlas, a, lit)
			if glows != nil {
				// its shining paints over it, as they are whatever the light
				a.SpriteID = glows.Glow
				look.Sprite(f, cam, box, z, s.atlas, a, f.Lit(mid.X, mid.Y, z.Altitude,
					render.Shines))
			}
		}
		if cut {
			cutouts.Cutout(false)
		}
	}
	// the pass of the uncovered only where the look took one uncovered and something gives way
	bared := false
	if uncovering != nil {
		uncovering.Uncover(false)
		uncovering.GiveWay(false)
		bared = uncovering.Uncovers() && (uncovering.GivesWay() || s.othersGive)
	}
	if v != nil && len(figs.far.groups) > 0 {
		drew = s.drawBanners(f, figs, v, sorts, &lowest, &low, &any) || drew
		drew = s.drawCounts(f, figs, v, sorts, &lowest, &low, &any) || drew
	}
	if foggy != nil {
		foggy.Fog(0)
	}
	if bared && direct {
		f.DrawUncovered()
	}
	if cutAny && direct {
		f.DrawCutout()
	}
	if any && (direct || drew) {
		f.DrawAt(lowest) // the figures come after what lies beneath the lowest of them
	}
}

// allCut reports whether every layer drawn at level is a cutout
func (s *renderer) allCut(layers []layer, levels byLevel, level lod.Level) bool {
	for _, l := range layers {
		if id, ok := levels.at(l.SpriteID, level); ok && s.of(id)&flagCutout == 0 {
			return false
		}
	}
	return true
}

// drawnAsPoint reports whether a figure of the sprite id seen at level is drawn as a point: at
// L4, and at L5 in no look its kind declared there (wa's)
func drawnAsPoint(wa *Atlas, id render.SpriteID, level lod.Level) bool {
	return level == lod.Strategic || level == lod.L5 && (wa == nil || !wa.declares(id, level))
}

// lifted is how far over its Altitude e lies among what is drawn back to front: a field's piece
// under the figures
func lifted(e *figure) float32 {
	if e.piece {
		return ilook.PieceLift
	}
	return FigureLift
}

// ridden is the entity cam is fastened Inside, whose figure an eye in it does not see
func ridden(cam camera.Camera) (uid.UID64, bool) {
	if c, ok := cam.(camera.Fastenable); ok {
		if at := c.Fastening(); at.How == camera.Inside {
			return at.Entity, true
		}
	}
	return 0, false
}

// point draws e at level over box as one point of the first of its layers drawn there, fogged by
// fog, a material among them as it is; no Look, no light of its own and no shadow. It reports
// whether it drew a point.
func (s *renderer) point(f *render.Frame, cam camera.Camera, e *figure, box plane.AABB,
	layers []layer, levels byLevel, level lod.Level, fog float32) bool {
	pointed := false
	mid := Position{AABB: box}.Center()
	for _, l := range layers {
		id, ok := levels.at(l.SpriteID, level)
		switch {
		case !ok:
		case int(id) < len(s.materials) && s.materials[id]:
			s.material(f, cam, e, box, s.shaded[id], l.progress)
		case !pointed:
			pointed = true
			lit := s.pointLit(f, e.shadow.Take)
			s.points.Fog(fog)
			s.points.Take(lit.Takes)
			s.points.Direct(lit.Direct)
			z := e.z
			// seen at its middle, lying for the depth where a figure's sprite would; a field's
			// piece on its ground, under every figure
			seen, deep := z.Altitude+z.Height/2, z.Top()+FigureLift
			if e.piece {
				seen, deep = z.Altitude, z.Altitude+ilook.PieceLift
			}
			s.points.Point(s.atlas, id, mid.X, mid.Y, box.Size.X, box.Size.Y, seen, deep,
				lit.Light)
		}
	}
	return pointed
}

// standIn draws the thing fixed e, which a sheet stands in for from above, as a point of its
// kind's look at level, or of its blob where it declares none drawn there, for a camera with an
// eye, which sees no sheet; false for a kind of neither
func (s *renderer) standIn(f *render.Frame, e *figure, box plane.AABB, first layer,
	levels byLevel, level lod.Level, wa *Atlas, fog float32) bool {
	id, ok := levels.at(first.SpriteID, level)
	if !ok {
		id, ok = wa.blob(first.SpriteID)
	}
	if !ok {
		return false
	}
	lit := s.pointLit(f, e.shadow.Take)
	s.points.Fog(fog)
	s.points.Take(lit.Takes)
	s.points.Direct(lit.Direct)
	mid := Position{AABB: box}.Center()
	z := e.z
	s.points.Point(s.atlas, id, mid.X, mid.Y, box.Size.X, box.Size.Y, z.Altitude+z.Height/2,
		z.Top()+FigureLift, lit.Light)
	return true
}

// pointLight is the light the points taking take are drawn in this frame, while ok
type pointLight struct {
	lit  render.Illumination
	take render.Taking
	ok   bool
}

// pointLit is the light a point taking take is drawn in: the distant light's alone, the lamps
// left to the finer levels, so the frame is asked once for a run of points taking alike
func (s *renderer) pointLit(f *render.Frame, take render.Taking) *render.Illumination {
	if !s.litFor.ok || s.litFor.take != take {
		s.relight(f, take)
	}
	return &s.litFor.lit
}

func (s *renderer) relight(f *render.Frame, take render.Taking) {
	s.litFor = pointLight{lit: f.Lit(0, 0, 0, lampless(take)), take: take, ok: true}
}

// lampless is take without the lamps' light, which hangs on where a thing stands; the lamps' alone
// becomes the clouds' shade, which no point takes, so the distant light still lights it
func lampless(take render.Taking) render.Taking {
	switch {
	case take&render.Shines != 0:
		return take
	case take == 0:
		take = render.TakesAll
	}
	if take &^= render.TakesLamps; take == 0 {
		return render.TakesClouds
	}
	return take
}

// level is how fully v draws what stands over box: as its middle's sector, the middle held within
// the view's bounds so what the view found at the picture's edge is drawn by a sector on it, or,
// that sector off a picture turned on the world and the middle within the sight, as the finest
// sector under the box's corners held so
func (s *renderer) level(v *view.View, box geom.AABB, mid geom.Vec) lod.Level {
	if v.Grid() == nil || !v.Culled {
		return v.Level(mid.X, mid.Y)
	}
	b := v.Bounds
	if b.TopLeft.X <= mid.X && mid.X <= b.BottomRight.X && b.TopLeft.Y <= mid.Y &&
		mid.Y <= b.BottomRight.Y {
		if level := v.Level(mid.X, mid.Y); level != lod.Omitted {
			return level
		}
	}
	w, h := float32(s.space.Width), float32(s.space.Height)
	wx, wy := s.space.Edges.WrapsX(), s.space.Edges.WrapsY()
	level := v.Level(held(mid.X, b.TopLeft.X, b.BottomRight.X, w, wx),
		held(mid.Y, b.TopLeft.Y, b.BottomRight.Y, h, wy))
	if level != lod.Omitted {
		return level
	}
	if f := v.Fogging(); f[3] > 0 {
		dx, dy := apart(mid.X, f[0], w, wx), apart(mid.Y, f[1], h, wy)
		if f32.Hypot(dx, dy) > f[3] {
			return level
		}
	}
	for _, x := range [2]float32{box.TopLeft.X, box.BottomRight.X} {
		for _, y := range [2]float32{box.TopLeft.Y, box.BottomRight.Y} {
			level = min(level, v.Level(held(x, b.TopLeft.X, b.BottomRight.X, w, wx),
				held(y, b.TopLeft.Y, b.BottomRight.Y, h, wy)))
		}
	}
	return level
}

// held is the world coordinate x held within [lo, hi]: x where it lies there, on an axis wrapping
// round size where a copy of it does, else the end nearest to the nearest copy
func held(x, lo, hi, size float32, wraps bool) float32 {
	at := min(max(x, lo), hi)
	if !wraps || size <= 0 || at == x {
		return at
	}
	gap := f32.Abs(x - at)
	for _, c := range [2]float32{x - size, x + size} {
		if n := min(max(c, lo), hi); f32.Abs(c-n) < gap {
			gap, at = f32.Abs(c-n), n
		}
	}
	// the bounds may run past the world's edge, the grid's sectors not
	if at = f32.Mod(at, size); at < 0 {
		at += size
	}
	return at
}

// fieldBox is the box of size round own's middle
func fieldBox(own plane.AABB, size geom.Vec) plane.AABB {
	c := Position{AABB: own}.Center()
	return plane.NewAABB(geom.NewVec(c.X-size.X/2, c.Y-size.Y/2), size.X, size.Y)
}

// meets reports whether box meets v's bounds, round an axis of the world that wraps
func (s *renderer) meets(v *view.View, box geom.AABB) bool {
	if !v.Culled {
		return true
	}
	b, sp := v.Bounds, s.space
	return across(b.TopLeft.X, b.BottomRight.X, box.TopLeft.X, box.BottomRight.X,
		float32(sp.Width), sp.Edges.WrapsX()) &&
		across(b.TopLeft.Y, b.BottomRight.Y, box.TopLeft.Y, box.BottomRight.Y,
			float32(sp.Height), sp.Edges.WrapsY())
}

// across reports whether [a0, a1] and [b0, b1] overlap along an axis, round size where it wraps
func across(a0, a1, b0, b1, size float32, wraps bool) bool {
	switch {
	case !wraps || size <= 0:
		return a0 < b1 && b0 < a1
	case a1-a0 >= size || b1-b0 >= size:
		return true
	}
	// the copy of b beginning within a world past a0
	from := f32.Mod(b0-a0, size)
	if from < 0 {
		from += size
	}
	from += a0
	return from < a1 || from+(b1-b0)-size > a0
}

// apart is how far a lies from b, the shorter way round an axis wrapping round size
func apart(a, b, size float32, wraps bool) float32 {
	d := f32.Abs(a - b)
	if wraps && size > 0 {
		d = f32.Mod(d, size)
		d = min(d, size-d)
	}
	return d
}

// anyAt says whether any of layers is drawn at level
func (b byLevel) anyAt(layers []layer, level lod.Level) bool {
	for _, l := range layers {
		if _, ok := b.at(l.SpriteID, level); ok {
			return true
		}
	}
	return false
}

// Draw has a DirectLook draw the sprites Compose handed it, and draws the points and the counts
// after them.
func (s *renderer) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	if d, ok := s.look().(DirectLook); ok {
		d.DrawSprites(t, cam, u)
	}
	if t.Pass == render.Cutout || t.Pass == render.Uncovered {
		return
	}
	s.points.Draw(t, cam, u)
	s.labels.Draw(t, cam, u)
}

// the material's inputs: Custom the box's middle, half its side and its heading in radians,
// Red how fast it moves in its own lengths a second up to 1, the fraction how far the effect it
// is under has run
func (s *renderer) material(f *render.Frame, cam camera.Camera, e *figure, box plane.AABB,
	m render.MaterialID, progress float32) {
	x0, y0 := box.TopLeft.X, box.TopLeft.Y
	x1, y1 := box.BottomRight.X, box.BottomRight.Y
	mid := Position{AABB: box}.Center()
	at := f.Lifted(mid.X, mid.Y, e.z.Altitude, lifted(e))
	angle := float32(0)
	if e.dir != (geom.Vec{}) {
		angle = angleOf(e.dir) * math.Pi / 180
	}
	speed := float32(0)
	if side := x1 - x0; side > 0 {
		speed = min(e.speed/side, 1)
	}
	custom := [4]float32{(x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2, angle}
	o := render.Overlay{
		Material: m,
		World:    render.Box(x0, y0, x1, y1),
		Red:      [4]float32{speed, speed, speed, speed},
		Fraction: [4]float32{progress, progress, progress, progress},
		Custom:   [4][4]float32{custom, custom, custom, custom},
	}
	s.quads = cam.ToScreenQuads(x0, y0, x1, y1, s.quads[:0])
	for _, q := range s.quads {
		f.Material(at, render.Corners{{q.X0, q.Y0}, {q.X1, q.Y0}, {q.X0, q.Y1}, {q.X1, q.Y1}}, &o)
	}
}

// cast is how a thing marked s casts its live shadow where the most cast is most: its own shape
// a patch where a patch is, nothing where nothing is; a baked shadow is the ground's
func cast(s render.Shadowing, most render.Casting) render.Shadowing {
	switch {
	case s.Cast == render.Baked || s.Cast == render.NoShadow || most == render.Silhouette:
	case most == render.Patch:
		s.Cast = render.Patch
	default:
		s.Cast = render.NoShadow
	}
	return s
}
