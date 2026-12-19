package world

import (
	"fmt"
	"github.com/kjkrol/gram/internal/f32"
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/effect"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/render"
)

// Meshed is a model as a Look stands it whole: its Vertices, model.VertexWords words each, the
// Indices of its Triangles and the Image they are painted from; a draw's other images are the
// table of its Poses, its Surface and its Glow (model.Buffers), nil what its file has none of.
type Meshed struct {
	Vertices  *render.Vertices
	Indices   *render.Indices
	Triangles int
	// Tall is how tall the model stands, as its file tells it.
	Tall    float32
	Image   *render.Image
	Poses   *render.Image
	Surface *render.Image
	Glow    *render.Image
	// Lamps is the row of its Poses the lamps of its plan begin at (model.Buffers.Lamps), 0 of
	// a model with none.
	Lamps int
	clips []model.Posed
	bent  model.Bent
}

// Bent is the row of the model's poses its hung part is in raised by radians (model.Bent), for
// whatever draws the model to pose that part by (the WGSL's modelRow).
func (m *Meshed) Bent(by float32) float32 { return m.bent.Row(by) }

// Clip is the clip of that name of the model's file as its poses hold it (model.Posed), for
// whatever draws the model itself to pose it by.
func (m *Meshed) Clip(name string) (model.Posed, bool) {
	for _, c := range m.clips {
		if c.Name == name {
			return c, true
		}
	}
	return model.Posed{}, false
}

// BodyForm is how a body stands in relief at a level: as a card of itself, whole, or, whole at
// L3, in its coarser mesh (Bodied.Coarse).
type BodyForm uint8

const (
	BodyCard BodyForm = iota
	BodyWhole
	BodyCoarse
)

// what a model's coarser mesh is folded to (model.Mesh.Coarser): a share of its triangles, no
// vertex moved by more than so many shown pixels where L3 is nearest; and the share of its
// triangles past which it is not worth a mesh of its own
const (
	coarseShare  = 1.0 / 16
	coarsePixels = 1
	coarseWorth  = 0.8
)

// how many times smaller a side the images a model is painted from at L3 are: a pixel there
// spans texels of them whole, which shimmered as the camera moved
const coarseImage = 4

// Pose is how a body that moves stands: the Row of its mesh's poses it is in, between that row
// and the next by the part past a whole number, and which of its cards shows it (Bodied.Card),
// one of its Paces counted from 1, 0 its card as it is made. Of an entity resting on the
// ground (Rest), Lean is the rise a unit of what it rests on and Bend how far its hung part
// is raised, radians.
type Pose struct {
	Row  float32
	Pace int
	Lean geom.Vec
	Bend float32
	// Drawn is how many times as long and as broad as it was made a mesh lying over its
	// entity's rectangle is drawn (Bodied.Lain); zero, as made.
	Drawn geom.Vec
}

// ClipPaces is how many poses of the clip a kind goes round in (Slot.Clip) its cards show.
const ClipPaces = 4

// Paced is a body in one pose of a clip: its cards, Views and Ways as a Bodied's (those of
// the body as made in a clip played under an effect), the sprite of its Own its shadow is cast
// in and the one it is seen in from Above.
type Paced struct {
	Views [BodyViews]render.SpriteID
	Ways  [BodyViews]render.SpriteID
	Own   render.SpriteID
	Above render.SpriteID
}

// the ways a clip is played under an effect: round and round, once along the effect's course,
// or held in its last pose
const (
	clipRound = iota
	clipAlong
	clipHeld
)

// playing is how a kind's mesh is posed: the clip it goes round in, always or only while its
// entity moves, and its clips under effects, the later declared holding first
type playing struct {
	round  *model.Posed
	moving bool
	// how far its entity goes as the clip goes round once; 0, by the clock
	stride float32
	// where the clip's poses begin among its body's Paces
	paces int
	under []clipUnder
}

type clipUnder struct {
	effect effect.Effect
	clip   model.Posed
	how    int
	lasts  time.Duration
	paces  int
}

// lasting is what an entity is under: what is left of each effect on it
type lasting interface {
	Left(effect.Effect) (time.Duration, bool)
}

var _ lasting = (*cgoke.Active)(nil)

// pose is the pose of an entity at the game's time now, moving or not, under the effects
// under, nil for none; gone is how far round a clip paced by its stride it has gone, 0 to 1
func (p *playing) pose(now time.Duration, moving bool, under lasting, gone float32) Pose {
	if under != nil {
		for k := len(p.under) - 1; k >= 0; k-- {
			u := p.under[k]
			left, on := under.Left(u.effect)
			if !on {
				continue
			}
			first, steps := float32(u.clip.First), float32(u.clip.Steps)
			switch u.how {
			case clipHeld:
				return Pose{Row: first + steps, Pace: u.paces + 1}
			case clipAlong:
				share := min(max(1-float32(left)/float32(u.lasts), 0), 1)
				return Pose{
					Row:  first + steps*share,
					Pace: u.paces + 1 + int(share*(ClipPaces-1)+0.5),
				}
			}
			share := round(now, u.clip.Lasts)
			return Pose{
				Row:  first + steps*share,
				Pace: u.paces + 1 + int(share*ClipPaces+0.5)%ClipPaces,
			}
		}
	}
	if p.round == nil || p.moving && !moving {
		return Pose{}
	}
	share := round(now, p.round.Lasts)
	if p.stride > 0 {
		share = gone
	}
	return Pose{
		Row:  float32(p.round.First) + float32(p.round.Steps)*share,
		Pace: p.paces + 1 + int(share*ClipPaces+0.5)%ClipPaces,
	}
}

// round is how far round a clip lasting lasts the time now is, 0 to 1
func round(now, lasts time.Duration) float32 {
	if lasts <= 0 {
		return 0
	}
	return float32(now%lasts) / float32(lasts)
}

// clip is the clip of that name of the mesh the slot's kind was added with; it panics for a
// kind without a mesh or a mesh without the clip.
func (s Slot) clip(name string) (*Bodied, model.Posed) {
	b := s.a.bodied[s.id]
	if b == nil || b.Mesh == nil {
		panic(fmt.Sprintf("world: sprite %d plays the clip %q with no mesh: AddMesh comes first",
			s.id, name))
	}
	for _, c := range b.Mesh.clips {
		if c.Name == name {
			if b.plays == nil {
				b.plays = &playing{}
			}
			return b, c
		}
	}
	names := make([]string, len(b.Mesh.clips))
	for i, c := range b.Mesh.clips {
		names[i] = c.Name
	}
	panic(fmt.Sprintf("world: sprite %d plays the clip %q, its mesh has %q", s.id, name, names))
}

// Stretched has the kind's mesh stand as tall as its entity, as a model.Body's Stretched has a
// body: a pier under a deck.
func (s Slot) Stretched() Slot {
	b := s.a.bodied[s.id]
	if b == nil || b.Mesh == nil {
		panic(fmt.Sprintf("world: sprite %d is stretched, and is no mesh (Atlas.AddMesh)", s.id))
	}
	b.Stretched = true
	return s
}

// Clip has the kind's mesh go round and round in the clip of that name of its file, by the
// game's clock: WhileMoving after it, only while its entity moves. Beyond where it stands
// whole its cards show it in ClipPaces poses of the clip, and its shadow is cast in them.
func (s Slot) Clip(name string) Slot {
	b, c := s.clip(name)
	if b.plays.round != nil {
		panic(fmt.Sprintf("world: sprite %d goes round in two clips, %q and %q", s.id,
			b.plays.round.Name, name))
	}
	b.plays.round = &c
	b.plays.paces = len(b.Paces)
	for p := range ClipPaces {
		row := float32(c.First) + float32(c.Steps)*float32(p)/ClipPaces
		at := s.paced(b, row)
		s.a.cards(b, s.size, row, &at.Views, &at.Ways)
	}
	return s
}

// paced adds to b's Paces the body in the pose of the row row of its poses: the sprite its
// shadow is cast in and the one it is seen in from above, its cards those of it as made
func (s Slot) paced(b *Bodied, row float32) *Paced {
	b.Paces = append(b.Paces, Paced{
		Views: b.Views,
		Ways:  b.Ways,
		Own:   s.a.p.Kinds().NewSprite(),
		Above: s.a.p.Kinds().NewSprite(),
	})
	at := &b.Paces[len(b.Paces)-1]
	s.a.atlas.AddShot(at.Own, s.size, s.a.shotIn(b, 0, 0, shotLit, false, row))
	s.a.atlas.AddShot(at.Above, s.size, s.a.shotIn(b, 0, 0, shotLit, true, row))
	return at
}

// pacedUnder adds to b's Paces the clip c as it is played under an effect: ClipPaces poses of
// it evenly round it or, where along, from its first to its last
func (s Slot) pacedUnder(b *Bodied, c model.Posed, along bool) int {
	first := len(b.Paces)
	for p := range ClipPaces {
		share := float32(p) / ClipPaces
		if along {
			share = float32(p) / (ClipPaces - 1)
		}
		s.paced(b, float32(c.First)+float32(c.Steps)*share)
	}
	return first
}

// Striding has the clip the kind's mesh goes round in (Clip) go round once as its entity
// covers length, however fast it goes, in place of the time the clip lasts: a walk's two steps.
func (s Slot) Striding(length float32) Slot {
	b := s.a.bodied[s.id]
	if b == nil || b.plays == nil || b.plays.round == nil || length <= 0 {
		panic(fmt.Sprintf("world: sprite %d strides %v with no clip to go round in: Clip comes "+
			"first", s.id, length))
	}
	b.plays.stride = length
	return s
}

// ClipUnder has the kind's mesh go round in the clip of that name while the effect e is on
// its entity, in place of the clip it goes round in. Under two effects at once the clip of
// the effect declared later holds.
func (s Slot) ClipUnder(e effect.Effect, name string) Slot {
	b, c := s.clip(name)
	b.plays.under = append(b.plays.under,
		clipUnder{effect: e, clip: c, how: clipRound, paces: s.pacedUnder(b, c, false)})
	return s
}

// ClipAlong has the kind's mesh run the clip of that name once along the course of the effect
// e, which must Last.
func (s Slot) ClipAlong(e effect.Effect, name string) Slot {
	b, c := s.clip(name)
	lasts := s.a.p.write.Effects().Lasts(e)
	if lasts == effect.Forever {
		panic(fmt.Sprintf("world: sprite %d runs the clip %q along effect %d, which never "+
			"runs out", s.id, name, e.Mark()))
	}
	b.plays.under = append(b.plays.under, clipUnder{effect: e, clip: c, how: clipAlong,
		lasts: lasts, paces: s.pacedUnder(b, c, true)})
	return s
}

// ClipHeld has the kind's mesh stand in the last pose of the clip of that name while the
// effect e is on its entity: as ClipAlong left it.
func (s Slot) ClipHeld(e effect.Effect, name string) Slot {
	b, c := s.clip(name)
	held := len(b.Paces)
	s.paced(b, float32(c.First+c.Steps))
	b.plays.under = append(b.plays.under,
		clipUnder{effect: e, clip: c, how: clipHeld, paces: held})
	return s
}

var modelShotShader = render.NewMeshShaderWith("world's model shot",
	render.Files(shaders, "shaders/shot.wgsl", "shaders/model_shot.wgsl"), []render.Uniform{
		{Name: "ShotBody", Size: 4},
		{Name: "ShotFrom", Size: 4},
		{Name: "ShotPose", Size: 4},
	}).Vertexed(model.VertexWords)

// coarse is the model m as it stands at L3 beside whole, whose poses it shares: in its coarser
// mesh, painted from images smaller a side; nil in a world whose ladder has no L3 apart, or of
// a model too plain for the one and too small for the other
func (a *Atlas) coarse(m model.Mesh, whole *Meshed, painted model.Buffers) *Meshed {
	nearest := a.p.Res.Config.LOD.Scales[lod.L2]
	if nearest <= 0 {
		return nil
	}
	c := &Meshed{
		Vertices:  whole.Vertices,
		Indices:   whole.Indices,
		Triangles: whole.Triangles,
		Tall:      whole.Tall,
		Image:     whole.Image,
		Poses:     whole.Poses,
		Surface:   whole.Surface,
		Glow:      whole.Glow,
		bent:      whole.bent,
		Lamps:     whole.Lamps,
	}
	folded := false
	if f := m.Coarser(coarseShare, coarsePixels/nearest); float32(f.Triangles()) <=
		coarseWorth*float32(m.Triangles()) {
		if mesh, err := f.Buffers(); err == nil {
			c.Vertices = render.NewVertices(mesh.Vertices)
			c.Indices = render.NewIndices(mesh.Indices)
			c.Triangles = len(mesh.Indices) / 3
			folded = true
		}
	}
	w, h := painted.Width/coarseImage, painted.Height/coarseImage
	if w < 2 || h < 2 {
		if !folded {
			return nil
		}
		return c
	}
	covered := !m.Marks()
	c.Image = sheetOf(smaller(painted.Pixels, painted.Width, painted.Height, w, h, covered), w,
		h)
	c.Surface = sheetOf(smaller(painted.Surface, painted.Width, painted.Height, w, h, false),
		w, h)
	c.Glow = sheetOf(smaller(painted.Glow, painted.Width, painted.Height, w, h, false), w, h)
	return c
}

// smaller is the image pix, w by h, as one sw by sh: each pixel the mean of those it lies over,
// its colours by their alpha where the alpha is how much of the pixel is painted (covered);
// nil of none
func smaller(pix []byte, w, h, sw, sh int, covered bool) []byte {
	if pix == nil {
		return nil
	}
	out := make([]byte, 4*sw*sh)
	for y := range sh {
		y0, y1 := y*h/sh, (y+1)*h/sh
		for x := range sw {
			x0, x1 := x*w/sw, (x+1)*w/sw
			var sum [4]float32
			var weight, n float32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					at := pix[4*(sy*w+sx):]
					by := float32(1)
					if covered {
						by = float32(at[3])
					}
					for k := range 3 {
						sum[k] += float32(at[k]) * by
					}
					sum[3] += float32(at[3])
					weight += by
					n++
				}
			}
			to := out[4*(y*sw+x):]
			if weight > 0 {
				for k := range 3 {
					to[k] = uint8(sum[k]/weight + 0.5)
				}
			}
			to[3] = uint8(sum[3]/n + 0.5)
		}
	}
	return out
}

// Mesh readies m for a plugin that draws it itself: whole, and as AddMesh stands a model at
// L3, in its coarser mesh and painted from smaller images, nil of one that has neither.
func (a *Atlas) Mesh(m model.Mesh) (whole, coarse *Meshed, err error) {
	mesh, err := m.Buffers()
	if err != nil {
		return nil, nil, err
	}
	img := render.NewImage(mesh.Width, mesh.Height)
	img.WritePixels(mesh.Pixels)
	var poses *render.Image
	if mesh.Rows > 0 {
		poses = render.NewImage(model.PoseNumbers*mesh.Joints, mesh.Rows)
		poses.WritePixels(mesh.Poses)
	}
	whole = &Meshed{
		Vertices:  render.NewVertices(mesh.Vertices),
		Indices:   render.NewIndices(mesh.Indices),
		Triangles: len(mesh.Indices) / 3,
		Image:     img,
		Poses:     poses,
		Surface:   sheetOf(mesh.Surface, mesh.Width, mesh.Height),
		Glow:      sheetOf(mesh.Glow, mesh.Width, mesh.Height),
		clips:     mesh.Clips,
		bent:      mesh.Bent,
		Lamps:     mesh.Lamps,
	}
	_, whole.Tall = m.Size()
	return whole, a.coarse(m, whole, mesh), nil
}

// sheetOf is an image of the pixels pix, nil of none
func sheetOf(pix []byte, w, h int) *render.Image {
	if pix == nil {
		return nil
	}
	img := render.NewImage(w, h)
	img.WritePixels(pix)
	return img
}

// Images are the model's images as a draw takes them, in the places model's WGSL reads them at.
func (m *Meshed) Images() [4]*render.Image {
	return [4]*render.Image{m.Image, m.Poses, m.Surface, m.Glow}
}

// AddMesh takes m on as of's own, as AddBody takes a model.Body: a view in relief stands it
// whole near the camera and as a card of it beyond, a view from above draws it photographed
// from above. Its sprite, size x size, is the model photographed from the side, a cutout.
func (a *Atlas) AddMesh(of render.Sprited, size int, m model.Mesh) Slot {
	id := of.SpriteID()
	wide, tall := m.Size()
	if m.Triangles() == 0 || wide <= 0 || tall <= 0 {
		panic(fmt.Sprintf("world: the model of sprite %d has no triangle over its foot", id))
	}
	whole, coarse, err := a.Mesh(m)
	if err != nil {
		panic(fmt.Sprintf("world: the model of sprite %d: %v", id, err))
	}
	// what tells how the model lies under an eye looking down, as a body's parts tell of it
	stand := m.Boxes()
	b := &Bodied{
		Row:       -1,
		Wide:      wide,
		Tall:      tall,
		Elevation: bodyElevation,
		Margin:    wide / 2 * float32(math.Tan(bodyElevation)),
		TopAt:     stand.TopAt(),
		Shines:    m.Shines(),
		Foot:      m.Footprint(),
		Mesh:      whole,
		Coarse:    coarse,
		steep:     steep(stand, bodyElevation),
	}
	for _, c := range b.Foot {
		b.Long = max(b.Long, 2*f32.Abs(c[0]))
		b.Broad = max(b.Broad, 2*f32.Abs(c[1]))
	}
	a.bodied[id] = b
	a.cutout[id] = true
	a.photographs(of, size, b)
	a.owns = append(a.owns, owned{id: id, size: size, draw: render.Diamond(m.Mean())})
	return Slot{a: a, id: id, size: size}
}
