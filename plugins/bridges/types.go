package bridges

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/vision"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// Spec is what a kind of bridge is: whom its deck carries (Allows, at Pace; 0 the ground's) and
// how heavy they may be (Load, kg; 0 any), how wide and thick its deck is, its railings and how
// wide a pier is.
type Spec struct {
	Allows    cell.Domain
	Load      float32
	Width     float32
	Thickness float32
	Pace      float64
	Rail      cell.Rail
	Pier      float32
}

// Row is a bridge as a level's file writes it: from the head From to the head To; or, on a
// board of a map's own cells, Storeys: the map's decks are of its kind.
type Row struct {
	From    cell.ID `yaml:"from"`
	To      cell.ID `yaml:"to"`
	Storeys bool    `yaml:"storeys"`
}

// a deck's piece on its cell: its storey, and its width where not the kind's
type deckRow struct {
	At     cell.ID
	Links  cell.Links
	Height float32
	Dir    geom.Vec
	Storey uint8
	Width  float32
}

// a pier: where it stands, from its foot to under the deck, facing along its bridge
type pierRow struct {
	At          geom.Vec
	Bottom, Top float32
	Dir         geom.Vec
}

// a bridge whole: its heads' middles, the way from the first to the second, its deck's level,
// and how wide it lies where not its kind's
type wholeRow struct {
	From, To geom.Vec
	Dir      geom.Vec
	Deck     float32
	Across   float32
}

func (r wholeRow) lie(wide float32) world.Lie {
	if r.Across > 0 {
		wide = r.Across
	}
	return world.Lie{Length: f32.Hypot(r.To.X-r.From.X, r.To.Y-r.From.Y), Width: wide}
}

// box bounds the deck's rectangle wide wide, no side under least: a smaller handle is refused
func (r wholeRow) box(wide, least float32) plane.AABB {
	mid := geom.NewVec((r.From.X+r.To.X)/2, (r.From.Y+r.To.Y)/2)
	c := r.lie(wide).Corners(mid, r.Dir)
	lo, hi := c[0], c[0]
	for _, p := range c[1:] {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	size := geom.NewVec(max(hi.X-lo.X, least), max(hi.Y-lo.Y, least))
	return plane.NewAABB(geom.NewVec(mid.X-size.X/2, mid.Y-size.Y/2), size.X, size.Y)
}

// Types is the register of the kinds of bridges, defined on the Stage's kinds.
type Types struct {
	p     *Plugin
	specs map[string]Spec
	names []string
}

// Define registers the kind of bridge named name, as spec says, with the kinds of its parts,
// "<name>.deck" and "<name>.pier", and of its handle, "<name>.whole".
func (t *Types) Define(name string, spec Spec) {
	if spec.Width <= 0 || spec.Allows == 0 {
		panic(fmt.Sprintf("bridges: bridge %q: its deck needs a Width and a domain it carries",
			name))
	}
	if _, ok := t.specs[name]; ok {
		panic(fmt.Sprintf("bridges: bridge %q is defined twice", name))
	}
	w, brd := t.p.worldPlugin, t.p.board
	span := brd.Read(0).Board().Grid.CellSpan()
	// a map's decks are its ground's to draw and to shade
	_, mapped := grid.MappedOf(brd.Read(0).Board().Grid)
	kind.Define[Row](w.Kinds(), name, kind.Spec{
		comp.Load(func(r Row) world.Position {
			m := brd.Read(0).Board().CellCenter(r.From)
			return world.Position{AABB: plane.NewAABB(geom.NewVec(m.X-span/2, m.Y-span/2), span,
				span)}
		}),
		comp.Const(world.Velocity{}),
	})
	shape := board.Shape{Size: span, Height: spec.Thickness}
	if mapped {
		// unseen, standing for a storey as long as its ways: as small as the world lets
		shape.Size = max(float32(w.Res.Config.Entities.MinSize), 1)
	}
	decks := board.NewEntities(brd, shape, func(r deckRow) cell.ID { return r.At })
	deck := []comp.Comp{
		comp.Load(func(r deckRow) cell.Floor {
			f := cell.Floor{
				Allows:    spec.Allows,
				Height:    r.Height,
				Thickness: spec.Thickness,
				Load:      spec.Load,
				Pace:      spec.Pace,
				Graded:    true,
				Links:     r.Links,
				Width:     spec.Width,
				Storey:    r.Storey,
			}
			if r.Width > 0 {
				f.Width = r.Width
			}
			return f
		}),
		comp.Const(spec.Rail),
		comp.Load(func(r deckRow) world.Velocity { return world.Velocity{Dir: r.Dir} }),
		// the handle casts the deck's shadow whole
		comp.Const(light.Shadow{Cast: light.NoShadow}),
	}
	whole := light.Shadow{Cast: light.Baked}
	if mapped {
		deck = append(deck, comp.Const(world.Unseen{}))
		whole.Cast = light.NoShadow
	}
	decks.Define(deckName(name), deck...)
	half := spec.Pier / 2
	kind.Define[pierRow](w.Kinds(), pierName(name), kind.Spec{
		comp.Load(func(r pierRow) world.Position {
			return world.Position{AABB: plane.NewAABB(geom.NewVec(r.At.X-half, r.At.Y-half),
				spec.Pier, spec.Pier)}
		}),
		comp.Load(func(r pierRow) world.Velocity { return world.Velocity{Dir: r.Dir} }),
		comp.Load(func(r pierRow) world.Z {
			return world.Z{Altitude: r.Bottom, Height: max(r.Top-r.Bottom, 0)}
		}),
		comp.Const(collision.Collider{}),
		comp.Const(collision.Physics{Mass: f32.Inf(1)}),
		comp.Const(light.Shadow{Cast: light.Baked}),
		comp.Const(world.Fixed{}),
	})
	least := float32(w.Res.Config.Entities.MinSize)
	kind.Define[wholeRow](w.Kinds(), wholeName(name), kind.Spec{
		comp.Load(func(r wholeRow) world.Position {
			return world.Position{AABB: r.box(spec.Width, least)}
		}),
		comp.Load(func(r wholeRow) world.Velocity { return world.Velocity{Dir: r.Dir} }),
		// as a deck lies: from its Altitude down its Height
		comp.Load(func(r wholeRow) world.Z {
			return world.Z{Altitude: r.Deck, Height: spec.Thickness}
		}),
		comp.Load(func(r wholeRow) world.Lie { return r.lie(spec.Width) }),
		comp.Const(whole),
		// its pieces cut sight, cell by cell
		comp.Const(vision.Transparency{Value: 1}),
		comp.Const(world.Fixed{}),
		comp.Const(world.Whole{}),
	})
	if t.specs == nil {
		t.specs = map[string]Spec{}
	}
	t.specs[name] = spec
	t.names = append(t.names, name)
}

// Named is the kind of bridge defined as name; an unknown name panics.
func (t *Types) Named(name string) Type {
	spec, ok := t.specs[name]
	if !ok {
		panic(fmt.Sprintf("bridges: no bridge is defined as %q", name))
	}
	w := t.p.worldPlugin
	return Type{
		name:  name,
		spec:  spec,
		deck:  kind.Named[deckRow](w.Kinds(), deckName(name)),
		pier:  kind.Named[pierRow](w.Kinds(), pierName(name)),
		whole: kind.Named[wholeRow](w.Kinds(), wholeName(name)),
	}
}

// Type is a kind of bridge defined.
type Type struct {
	name  string
	spec  Spec
	deck  kind.Of[deckRow]
	pier  kind.Of[pierRow]
	whole kind.Of[wholeRow]
}

// Name is what the kind of bridge is called.
func (t Type) Name() string { return t.name }

// Spec is what the kind of bridge is.
func (t Type) Spec() Spec { return t.spec }

// Deck is the atlas slot its deck's pieces are drawn from, a sprite laid flat.
func (t Type) Deck() render.SpriteID { return t.deck.SpriteID() }

// Pier is the atlas slot its piers are drawn from, standing; a bridge over a map without relief
// stands on none.
func (t Type) Pier() render.SpriteID { return t.pier.SpriteID() }

func deckName(name string) string  { return name + ".deck" }
func pierName(name string) string  { return name + ".pier" }
func wholeName(name string) string { return name + ".whole" }
