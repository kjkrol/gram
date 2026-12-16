package world

import (
	"fmt"
	"math"

	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/render"
)

// BodyViews is how many sides a kind's body is seen from as a card.
const BodyViews = 8

// bodyElevation is how high over the level a body's cards look down at it from, radians: the
// 2:1 view's (card.wgsl's shapeElevation, the same).
const bodyElevation = math.Pi / 6

// what a photograph of a body takes (body_shot.wgsl): the body in its tones under the
// photograph's own light, its paint alone, the ways out of it, its depth alone, or its shining
// paints alone where nothing nearer of it hides them
const (
	shotLit = iota
	shotPaint
	shotWays
	shotDepth
	shotGlow
)

// the WGSL of the bodies' parts, paints and tones and of the models' vertices (model's), and
// of their cards (card.wgsl), registered for every shader: the photograph's calls it and so
// does a Look's that stands the bodies (BodyLook)
var (
	_ = render.RegisterMaterials(model.WGSL(), nil)
	_ = render.RegisterMaterials(render.Files(shaders, "shaders/card.wgsl"), nil)
)

var shotShader = render.NewMeshShaderWith("world's body shot",
	render.Files(shaders, "shaders/shot.wgsl", "shaders/body_shot.wgsl"),
	[]render.Uniform{
		{Name: "ShotBody", Size: 4},
		{Name: "ShotFrom", Size: 4},
	})

// Bodied is a kind's body as a Look stands it: its Row of the bodies' Table and how many Parts
// it has, or its Mesh, how Wide and Tall it is, its cards and Above, it seen from straight
// above in the photograph's own light. A card (Card) is its paint with the ways out of it
// (body_shot.wgsl): Views and Ways from BodyViews sides round it, the first looking along its
// x and each next an eighth of a turn on towards its y, from Elevation over the level and
// reaching Margin under its foot and over its top, leaning back about TopAt over its foot for an
// eye looking steeper (card.wgsl's shapeRow); Top and TopWays from straight above, held to the
// eye there.
type Bodied struct {
	Table     *render.Image
	Row       int
	Parts     int
	Wide      float32
	Tall      float32
	Views     [BodyViews]render.SpriteID
	Ways      [BodyViews]render.SpriteID
	Top       render.SpriteID
	TopWays   render.SpriteID
	Above     render.SpriteID
	Elevation float32
	Margin    float32
	TopAt     float32
	// Stretched stands it as tall as its entity (model.Body.Stretched).
	Stretched bool
	// Shines says a paint of it shines, and Glow is then those paints alone photographed from
	// straight above, where nothing else of it hides them, to lay unlit over Above.
	Shines bool
	Glow   render.SpriteID
	// Mesh is the body of a kind added as a model.Mesh, which stands whole as its triangles; nil,
	// the Parts of its Row.
	Mesh *Meshed
	// Coarse is its Mesh in fewer triangles, which it stands whole as at L3 (BodyCoarse); nil
	// of one too plain to have one.
	Coarse *Meshed
	// Foot is its outline seen from above (model.Mesh.Footprint), which its patch of a shadow
	// has the shape of.
	Foot [][2]float32
	// Lain says it lies (Slot.Lying of a mesh): drawn out from Long along its front and Broad
	// across, as it was made about its origin, over the rectangle its entity lies over (Lie).
	Lain        bool
	Long, Broad float32
	// Paces are its cards in the poses of the clip it goes round in (Slot.Clip), none of a
	// body that goes round in none.
	Paces []Paced
	plays *playing
	// how steeply an eye looks down for the card from above (steep); 0 never
	steep float32
}

// Card is the card of the body, turned by turn about its foot, for an eye looking at it along
// way: the view of its side nearest and the ways out of it there, in the pace of its Paces
// counted from 1 or, at 0, as it is made. Looking down so steeply that the one from above
// shows the body's parts truer, or no card stands, it is that one, which lies.
func (b *Bodied) Card(way [3]float32, turn float32, pace int) (view, ways render.SpriteID,
	lies bool) {
	if b.steep > 0 && way[2] < 0 && way[2]*way[2] > b.steep*(way[0]*way[0]+way[1]*way[1]) {
		return b.Top, b.TopWays, true
	}
	const eighth = 2 * math.Pi / BodyViews
	k := int(f32.Floor(eighths(way[0], way[1])-turn/eighth+0.5)) % BodyViews
	if k < 0 {
		k += BodyViews
	}
	if pace > 0 && pace <= len(b.Paces) {
		return b.Paces[pace-1].Views[k], b.Paces[pace-1].Ways[k], false
	}
	return b.Views[k], b.Ways[k], false
}

// Steep is how steeply an eye must look down for the body's card to be the one from above: the
// square of the slope past which it is (Card), 0 for never.
func (b *Bodied) Steep() float32 { return b.steep }

// eighths is the angle of (x, y) in eighths of a whole turn, 0 to 8 from x towards y, within a
// two-hundredth of one: enough to pick a card's side by, where an arc tangent a card, thousands
// of them in view, was a fifth of the frame's composing
func eighths(x, y float32) float32 {
	ax, ay := f32.Abs(x), f32.Abs(y)
	lo, hi := min(ax, ay), max(ax, ay)
	if hi == 0 {
		return 0
	}
	z := lo / hi
	a := z * (1 + 0.3477*(1-z))
	if ay > ax {
		a = 2 - a
	}
	if x < 0 {
		a = 4 - a
	}
	if y < 0 {
		a = 8 - a
	}
	return a
}

// steepest is how steeply an eye looks down at a body for its card to lie whatever it shows,
// radians: a standing card follows the eye no further (card.wgsl's shapeSteepest, the slope).
const steepest = 70 * math.Pi / 180

// steep is how steeply an eye looks down at the body for its card from above to show it truer
// than a standing one photographed from elevation (untrue), the drop of its way a step along
// the level, squared; steepest at the most.
func steep(b model.Body, elevation float64) float32 {
	const step = math.Pi / 180
	e := elevation + step
	for ; e < steepest; e += step {
		if standing, lying := untrue(b, elevation, e); lying < standing {
			break
		}
	}
	slope := math.Tan(min(e, steepest))
	return float32(slope * slope)
}

// untrue is how far off the body's own outline its cards show it to an eye looking down from
// e: each part's reach up the picture against where the body itself shows it, by how wide the
// part is, over the sides the standing cards are taken from. A standing card, photographed
// from elevation, stands grown about its TopAt; the one from above is held up there, facing the
// eye; neither shows what of it lies under the ground.
func untrue(b model.Body, elevation, e float64) (standing, lying float64) {
	top := float64(b.TopAt())
	stretch := grown(b, elevation, e)
	s0, c0 := math.Sincos(elevation)
	se, ce := math.Sincos(e)
	stood := func(reach float64) float64 { return max(top+(reach/c0-top)*stretch, 0) * ce }
	lain := func(reach float64) float64 { return max(top*ce+reach, -top*se*se/ce) }
	for k := range BodyViews {
		sh, ch := math.Sincos(float64(k) * 2 * math.Pi / BodyViews)
		for _, p := range b.Parts {
			from, to := p.Reach([3]float64{ch * se, sh * se, ce})
			sfrom, sto := p.Reach([3]float64{ch * s0, sh * s0, c0})
			lfrom, lto := p.Reach([3]float64{ch, sh, 0})
			wide := float64(p.Wide)
			if p.Shape != model.Spheroid {
				wide = float64(p.Wide+p.Tip) / 2
			}
			standing += wide * (math.Abs(stood(sfrom)-from) + math.Abs(stood(sto)-to))
			lying += wide * (math.Abs(lain(lfrom)-from) + math.Abs(lain(lto)-to))
		}
	}
	return standing, lying
}

// grown is how many times as tall a card of the body photographed from elevation shows on an
// upright plane, about its TopAt, for an eye looking down from e (card.wgsl's shapeRow, the same).
func grown(b model.Body, elevation, e float64) float64 {
	across := float64(b.Wide) * float64(b.Wide) / 4
	half := float64(b.Tall) - float64(b.TopAt())
	up := max(half*half, 1e-3)
	was := math.Tan(elevation)
	steep := math.Tan(min(max(e, elevation), steepest))
	return math.Sqrt((up + across*steep*steep) / (up + across*was*was))
}

// AddBody takes body on as of's own and hands back a Slot to chain the rest of its look on: a
// view in relief stands it whole near the camera and as a card of it beyond (BodyLook), a view
// from above draws it photographed from above, turned as it stands. Its sprite, size x size, is
// the body photographed from the side, and it is whole, a cutout (Slot.Cutout).
func (a *Atlas) AddBody(of render.Sprited, size int, body model.Body) Slot {
	id := of.SpriteID()
	body.Check(fmt.Sprintf("sprite %d", id))
	b := &Bodied{
		Row:       len(a.bodies),
		Parts:     len(body.Parts),
		Wide:      body.Wide,
		Tall:      body.Tall,
		Elevation: bodyElevation,
		Margin:    body.Wide / 2 * float32(math.Tan(bodyElevation)),
		TopAt:     body.TopAt(),
		Stretched: body.Stretched,
		Foot:      body.Footprint(),
		steep:     steep(body, bodyElevation),
	}
	a.bodies = append(a.bodies, body)
	a.bodied[id] = b
	a.cutout[id] = true
	for _, p := range body.Paints {
		b.Shines = b.Shines || p.Shines
	}
	a.photographs(of, size, b)
	// its sprite has no pixels before the GPU: far off it is a blob of its paints' mean
	a.owns = append(a.owns, owned{id: id, size: size, draw: render.Diamond(body.Mean())})
	return Slot{a: a, id: id, size: size}
}

// photographs has the body b photographed into of's own sprite, size x size, from the side,
// and into sprites of b's own: from above, its cards with the ways out of them, and what of it
// shines
func (a *Atlas) photographs(of render.Sprited, size int, b *Bodied) {
	a.atlas.AddShot(of, size, a.shot(b, 0, 0, shotLit, false))
	b.Above = a.p.Kinds().NewSprite()
	b.Top = a.p.Kinds().NewSprite()
	b.TopWays = a.p.Kinds().NewSprite()
	a.atlas.AddShot(b.Above, size, a.shot(b, 0, 0, shotLit, true))
	a.atlas.AddShot(b.Top, size, a.shot(b, 0, 0, shotPaint, true))
	a.atlas.AddShot(b.TopWays, size, a.shot(b, 0, 0, shotWays, true))
	if b.Shines {
		b.Glow = a.p.Kinds().NewSprite()
		depth, glow := a.shot(b, 0, 0, shotDepth, true), a.shot(b, 0, 0, shotGlow, true)
		a.atlas.AddShot(b.Glow, size, func(dst *render.Image) {
			depth(dst)
			glow(dst)
		})
	}
	a.cards(b, size, 0, &b.Views, &b.Ways)
}

// cards has the body b photographed from its sides into sprites of its own, size x size: its
// paint and the ways out of it, in the pose of the row pose of its mesh's poses
func (a *Atlas) cards(b *Bodied, size int, pose float32, views, ways *[BodyViews]render.SpriteID) {
	for k := range BodyViews {
		heading := float32(k) * 2 * math.Pi / BodyViews
		view, way := a.p.Kinds().NewSprite(), a.p.Kinds().NewSprite()
		a.atlas.AddShot(view, size, a.shotIn(b, heading, bodyElevation, shotPaint, false, pose))
		a.atlas.AddShot(way, size, a.shotIn(b, heading, bodyElevation, shotWays, false, pose))
		views[k], ways[k] = view, way
	}
}

// BodyOf is the body of's kind was added with, as a Look stands it; nil without one.
func (a *Atlas) BodyOf(of render.Sprited) *Bodied {
	a.bodyTable()
	return a.bodied[of.SpriteID()]
}

// Above has the kind's look from level on to the next level declared be its body photographed
// from straight above, as the sheets take it, in place of every look it has under its effects,
// ways and frames; a kind without a body panics.
func (s Slot) Above(level lod.Level) Slot {
	b := s.a.bodied[s.id]
	if b == nil {
		panic(fmt.Sprintf("world: sprite %d seen from above at level %d has no body", s.id,
			level))
	}
	s.mayDeclare(level)
	s.a.declared[s.id] = append(s.a.declared[s.id],
		leveled{from: level, version: version{id: b.Above, drawn: true}})
	return s
}

// shot is the photograph of the body b taken on the GPU into a sprite's place on the sheet:
// looking along heading, radians off its x, from elevation over the level, or from straight
// above
func (a *Atlas) shot(b *Bodied, heading, elevation float32, takes int,
	above bool) func(dst *render.Image) {
	return a.shotIn(b, heading, elevation, takes, above, 0)
}

// shotIn is shot of a body in the pose of the row pose of its mesh's poses
func (a *Atlas) shotIn(b *Bodied, heading, elevation float32, takes int, above bool,
	pose float32) func(dst *render.Image) {
	a.shots++
	return func(dst *render.Image) {
		opts := render.DrawMeshOptions{
			Depth:      a.shotDepth,
			WriteDepth: true,
			Uniforms: map[string]any{
				"ShotBody": []float32{float32(b.Row), b.Wide, b.Tall, float32(b.Parts)},
				"ShotFrom": []float32{heading, elevation, float32(takes), 0},
			},
		}
		if above {
			// what lies is photographed over its own rectangle, which it is laid over
			var long, broad float32
			if b.Lain {
				long, broad = b.Long, b.Broad
			}
			opts.Uniforms["ShotFrom"] = []float32{long, broad, float32(takes), 1}
		}
		// the photographs lie apart on the sheet: one depth buffer, cleared before the first
		if a.shotDepth == nil {
			a.shotDepth = render.NewDepth()
			opts.Depth, opts.ClearDepth = a.shotDepth, true
		}
		if b.Mesh != nil {
			opts.Mesh, opts.Images = b.Mesh.Vertices, b.Mesh.Images()
			opts.Uniforms["ShotPose"] = []float32{pose, 0, 0, 0}
			dst.DrawMesh(b.Mesh.Indices, modelShotShader, &opts)
		} else {
			opts.Vertices, opts.Images[0] = 6*model.MaxParts, a.bodyTable()
			dst.DrawMesh(nil, shotShader, &opts)
		}
		if a.shots--; a.shots == 0 {
			a.shotDepth.Release()
			a.shotDepth = nil
		}
	}
}

// bodyTable is the table the bodies' shaders read, a row a body (model.Body.Row), made the first
// time it is asked for
func (a *Atlas) bodyTable() *render.Image {
	if a.table == nil && len(a.bodies) > 0 {
		pix := make([]byte, 0, 4*model.TableWide*len(a.bodies))
		for _, b := range a.bodies {
			pix = append(pix, b.Row()...)
		}
		a.table = render.NewImage(model.TableWide, len(a.bodies))
		a.table.WritePixels(pix)
		for _, b := range a.bodied {
			b.Table = a.table
		}
	}
	return a.table
}

// BodiesFeature is the name of the feature the kinds with a body stand whole by: declared
// whole to L3, yielding two levels to the player's word and the frame budget (Detail).
const BodiesFeature = "Bodies"
