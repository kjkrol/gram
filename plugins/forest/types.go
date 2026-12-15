package forest

import (
	"fmt"
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/solid"
)

// Spec is what a kind of tree is: how tall it stands and how wide its crown, in world units, how
// it looks, casts its shade and bends in the wind, whether it stops what collides, and the game's
// roles it plays.
type Spec struct {
	Height float32
	// Crown is the side of the tree's box.
	Crown float32
	// Trunk is the share of its Height under its crown where its Side is drawn of its Colours.
	Trunk   float32
	Colours Colours
	// Top is its crown seen from above, at L3 and in the world's sheets; drawn of its Colours
	// where it is nil.
	Top render.SpriteDrawer
	// Side is its trunk and crown seen from the side, at L2; drawn of its Colours where it is nil.
	Side render.SpriteDrawer
	// Shadow is how it casts and takes shade, Baked taking all where it is zero.
	Shadow light.Shadow
	// Solid has it a post nothing walks through, which what collides meets.
	Solid bool
	// Body has it drawn at L2 as a body, its Side on the four faces and over the top of its box;
	// a billboard of its Side unless set.
	Body bool
	// Sway is how much it bends in the wind, 0 not at all to 1 as far as the wind blows it.
	Sway float32
	// Parts are its body, each in the paint Leaves or Wood, solid.MaxParts at most: whole in
	// relief near the camera, a card of it beyond, its Side photographed of it and its Top where
	// that is nil (world.Atlas.AddBody); none, the billboards of its Side and its Top.
	Parts []solid.Part
	// Model is its body read from a file (solid.Read) in place of Parts, stood as Parts
	// are; its Height and its Crown are the model's own where they are zero.
	Model solid.Model
	// Roles are the game's roles it plays besides TreeRole.
	Roles []string
}

// Colours are what a tree's looks are drawn in where its Spec gives no drawer of its own, and
// its body is painted in: a dark green crown on a brown trunk where they are zero.
type Colours struct {
	Crown  color.RGBA
	Leaves color.RGBA
	Trunk  color.RGBA
	// Bears is its blossom or its fruit, dotted over its body's leaves; nothing where zero.
	Bears color.RGBA
}

var defaultColours = Colours{
	Crown:  color.RGBA{R: 30, G: 95, B: 45, A: 255},
	Leaves: color.RGBA{R: 70, G: 135, B: 60, A: 255},
	Trunk:  color.RGBA{R: 95, G: 70, B: 45, A: 255},
}

// the side of a tree's sprites in the atlas, and of a tall tree's at most: its side is drawn
// on a square stretched to its height, so one taller than wide is drawn finer
const (
	spritePx     = 48
	tallSpritePx = 192
)

type treeRow struct{}

// Types is the register of the kinds of trees, defined on the Stage's kinds.
type Types struct {
	p     *Plugin
	specs map[string]Spec
	names []string
	asked []string // the kinds entries were asked of
}

// Define registers the kind of tree named name, as spec says: a part of its forest standing for
// good, playing TreeRole and spec's Roles.
func (t *Types) Define(name string, spec Spec) {
	modelled := spec.Model.Triangles() > 0
	if modelled && len(spec.Parts) > 0 {
		panic(fmt.Sprintf("forest: tree %q has Parts and a Model: its body is one of them", name))
	}
	if wide, tall := spec.Model.Size(); modelled {
		if spec.Height == 0 {
			spec.Height = tall
		}
		if spec.Crown == 0 {
			spec.Crown = wide
		}
	}
	if spec.Height <= 0 || spec.Crown <= 0 {
		panic(fmt.Sprintf("forest: tree %q needs a Height and a Crown", name))
	}
	if spec.Trunk < 0 || spec.Trunk >= 1 {
		panic(fmt.Sprintf("forest: tree %q: its Trunk is a share of its Height under 1", name))
	}
	if spec.Sway < 0 || spec.Sway > 1 {
		panic(fmt.Sprintf("forest: tree %q: its Sway is 0 to 1", name))
	}
	if _, ok := t.specs[name]; ok {
		panic(fmt.Sprintf("forest: tree %q is defined twice", name))
	}
	if spec.Colours == (Colours{}) {
		spec.Colours = defaultColours
	}
	if len(spec.Parts) > 0 {
		spec.body().Check(fmt.Sprintf("the tree %q", name))
	}
	w := t.p.worldPlugin
	roles := w.Roles()
	plays := []*ceremony.Part{roles.Named(TreeRole)}
	for _, r := range spec.Roles {
		plays = append(plays, roles.Named(r))
	}
	half := spec.Crown / 2
	own := []comp.Comp{
		// a part: SpawnPart lays its box off the middle of its forest's sector
		comp.Const(world.Position{
			AABB: plane.NewAABB(geom.NewVec(-half, -half), spec.Crown, spec.Crown),
		}),
		comp.Const(world.Z{Height: spec.Height}),
		ceremony.Plays(plays...),
	}
	if spec.Shadow != (light.Shadow{}) {
		own = append(own, comp.Const(spec.Shadow))
	}
	if spec.Solid {
		own = append(own,
			comp.Const(collision.Collider{}),
			comp.Const(collision.Physics{Mass: f32.Inf(1)}))
	}
	kind.Define[treeRow](w.Kinds(), name, w.Roster().Spec(board.StandingTemplate, own...))
	if t.specs == nil {
		t.specs = map[string]Spec{}
	}
	t.specs[name] = spec
	t.names = append(t.names, name)
}

// Named is the kind of tree defined as name; an unknown name panics.
func (t *Types) Named(name string) Type {
	spec, ok := t.specs[name]
	if !ok {
		panic(fmt.Sprintf("forest: no tree is defined as %q", name))
	}
	return Type{name: name, spec: spec, kind: kind.Named[treeRow](t.p.worldPlugin.Kinds(), name)}
}

// Entry is one tree of the kind named name, for a game's own rule to stand where no forest
// plants it (world.SpawnPart); a name no kind of tree is defined as by the time the looks are
// declared panics.
func (t *Types) Entry(name string) kind.Entry {
	t.asked = append(t.asked, name)
	return kind.EntryOf(name, treeRow{})
}

// check panics where an entry was asked of a kind of tree never defined
func (t *Types) check() {
	for _, name := range t.asked {
		if _, ok := t.specs[name]; !ok {
			panic(fmt.Sprintf("forest: an entry of %q, which is no kind of tree", name))
		}
	}
}

// Type is a kind of tree defined.
type Type struct {
	name string
	spec Spec
	kind kind.Of[treeRow]
}

// Name is what the kind of tree is called.
func (t Type) Name() string { return t.name }

// Spec is what the kind of tree is.
func (t Type) Spec() Spec { return t.spec }

// ID is the kind's in the world, its trees' world.Base.TypeID.
func (t Type) ID() kind.ID { return t.kind.ID() }

func (t Type) look(a *world.Atlas) {
	top, side := t.spec.Top, t.spec.Side
	if top == nil {
		top = crown(t.spec.Colours)
	}
	if side == nil {
		side = standing(t.spec.Colours, t.spec.Trunk)
	}
	px := spritePx * min(max(int(t.spec.Height/t.spec.Crown), 1), tallSpritePx/spritePx)
	modelled := t.spec.Model.Triangles() > 0
	bodied := modelled || len(t.spec.Parts) > 0
	var s world.Slot
	switch {
	case modelled:
		s = a.AddModel(t.kind, px, t.spec.Model)
	case bodied:
		s = a.AddBody(t.kind, px, t.spec.body())
	default:
		s = a.Add(t.kind, px, side)
	}
	s = s.GivesWay().Cutout()
	if t.spec.Body {
		s = s.Upright()
	}
	if t.spec.Sway > 0 {
		s = s.Swaying(t.spec.Sway)
	}
	if bodied && t.spec.Top == nil {
		s = s.Above(lod.L3)
	} else {
		s = s.At(lod.L3, top)
	}
	// nothing of its own from L4 out: the sheets photograph it in its L3 look only where its
	// kind declares none there
	s.Nothing(lod.Strategic)
}
