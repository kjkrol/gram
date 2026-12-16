package world

import (
	"fmt"
	"math"
	"time"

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
	clips   []model.Posed
}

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

// Pose is how a body that moves stands: the Row of its mesh's poses it is in, between that row
// and the next by the part past a whole number, and which of its cards shows it (Bodied.Card),
// one of its Paces counted from 1, 0 its card as it is made.
type Pose struct {
	Row  float32
	Pace int
}

// ClipPaces is how many poses of the clip a kind goes round in (Slot.Clip) its cards show.
const ClipPaces = 4

// Paced is a body in one pose of the clip it goes round in: its cards, Views and Ways as a
// Bodied's, and the sprite of its Own its shadow is cast in.
type Paced struct {
	Views [BodyViews]render.SpriteID
	Ways  [BodyViews]render.SpriteID
	Own   render.SpriteID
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
	under  []clipUnder
}

type clipUnder struct {
	effect effect.Effect
	clip   model.Posed
	how    int
	lasts  time.Duration
}

// lasting is what an entity is under: what is left of each effect on it
type lasting interface {
	Left(effect.Effect) (time.Duration, bool)
}

var _ lasting = (*cgoke.Active)(nil)

// pose is the pose of an entity at the game's time now, moving or not, under the effects
// under, nil for none
func (p *playing) pose(now time.Duration, moving bool, under lasting) Pose {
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
				return Pose{Row: first + steps}
			case clipAlong:
				share := 1 - float32(left)/float32(u.lasts)
				return Pose{Row: first + steps*min(max(share, 0), 1)}
			}
			return Pose{Row: first + steps*round(now, u.clip.Lasts)}
		}
	}
	if p.round == nil || p.moving && !moving {
		return Pose{}
	}
	share := round(now, p.round.Lasts)
	return Pose{
		Row:  float32(p.round.First) + float32(p.round.Steps)*share,
		Pace: 1 + int(share*ClipPaces+0.5)%ClipPaces,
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
	b.Paces = make([]Paced, ClipPaces)
	for p := range b.Paces {
		row := float32(c.First) + float32(c.Steps)*float32(p)/ClipPaces
		s.a.cards(b, s.size, row, &b.Paces[p].Views, &b.Paces[p].Ways)
		b.Paces[p].Own = s.a.p.Kinds().NewSprite()
		s.a.atlas.AddShot(b.Paces[p].Own, s.size, s.a.shotIn(b, 0, 0, shotLit, false, row))
	}
	return s
}

// ClipUnder has the kind's mesh go round in the clip of that name while the effect e is on
// its entity, in place of the clip it goes round in. Under two effects at once the clip of
// the effect declared later holds.
func (s Slot) ClipUnder(e effect.Effect, name string) Slot {
	b, c := s.clip(name)
	b.plays.under = append(b.plays.under, clipUnder{effect: e, clip: c, how: clipRound})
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
	b.plays.under = append(b.plays.under,
		clipUnder{effect: e, clip: c, how: clipAlong, lasts: lasts})
	return s
}

// ClipHeld has the kind's mesh stand in the last pose of the clip of that name while the
// effect e is on its entity: as ClipAlong left it.
func (s Slot) ClipHeld(e effect.Effect, name string) Slot {
	b, c := s.clip(name)
	b.plays.under = append(b.plays.under, clipUnder{effect: e, clip: c, how: clipHeld})
	return s
}

var modelShotShader = render.NewMeshShaderWith("world's model shot",
	render.Files(shaders, "shaders/shot.wgsl", "shaders/model_shot.wgsl"), []render.Uniform{
		{Name: "ShotBody", Size: 4},
		{Name: "ShotFrom", Size: 4},
		{Name: "ShotPose", Size: 4},
	}).Vertexed(model.VertexWords)

// coarse is the model m in its coarser mesh beside whole, which it shares its paint and its
// poses with; nil in a world whose ladder has no L3 apart, or of a model too plain
func (a *Atlas) coarse(m model.Mesh, whole *Meshed) *Meshed {
	nearest := a.p.Res.Config.LOD.Scales[lod.L2]
	if nearest <= 0 {
		return nil
	}
	c := m.Coarser(coarseShare, coarsePixels/nearest)
	if float32(c.Triangles()) > coarseWorth*float32(m.Triangles()) {
		return nil
	}
	mesh, err := c.Buffers()
	if err != nil {
		return nil
	}
	return &Meshed{
		Vertices:  render.NewVertices(mesh.Vertices),
		Indices:   render.NewIndices(mesh.Indices),
		Triangles: len(mesh.Indices) / 3,
		Tall:      whole.Tall,
		Image:     whole.Image,
		Poses:     whole.Poses,
		Surface:   whole.Surface,
		Glow:      whole.Glow,
	}
}

// Mesh readies m for a plugin that draws it itself: whole, and in the coarser mesh AddMesh
// stands a model in at L3, nil of one it folds none for.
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
	}
	_, whole.Tall = m.Size()
	return whole, a.coarse(m, whole), nil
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
	a.bodied[id] = b
	a.cutout[id] = true
	a.photographs(of, size, b)
	a.owns = append(a.owns, owned{id: id, size: size, draw: render.Diamond(m.Mean())})
	return Slot{a: a, id: id, size: size}
}
