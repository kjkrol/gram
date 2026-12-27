package forest

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/kjkrol/aabbworld/geom"

	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/render"
)

// TreeRole is the role every tree plays, the plugin's own: a tree goes as its sector folds.
const TreeRole = "forest.tree"

// Plugin plants forests over the board: the kinds of trees a game defines on its Types, planted
// by the rules its Stands make as a forest's sectors come near and gone as they fold, and drawn
// past them where no sheet of the world stands in for them.
type Plugin struct {
	*world.Self

	worldPlugin *world.Plugin
	board       *board.Plugin
	types       Types
	stands      Stands
	far         Far
	farTrees    *far
	// which trees stand within the forests' massed stands
	mass massing
	// its trees as the level shows them
	shown  *world.Feature
	module *module
	// how far off an outline a tree's trunk stands, zero half a crown; and the kinds of
	// outlines the trees on a kind of cell stand within
	clear  float32
	within map[cell.Name][]string
	// the square round a tree's place asked of the board's outlines
	reach  outline.Outline
	sky    Sky
	ground Ground
	// what the trees within the massed stands cast their baked shadows through, none where nil
	light *light.Plugin
}

var _ plugin.Plugin = (*Plugin)(nil)

// Config is how the forest plugin draws its trees past its entities, Far, and how near what
// lies in the world they stand.
type Config struct {
	Far Far
	// Clear is how far off what lies in the world by an outline a tree's trunk stands, and off
	// the edge of its cells one standing within an outline, world units: a town's trees by its
	// walls and kerbs. Zero, half the widest crown of its stand, a wood's.
	Clear float32
}

// Far is how the trees of the forests are drawn past their entities, from the strategic scale
// on, where no sheet of the world stands in for them: every one at its first level and, from the
// scale From on, a share of them as the square of the scale's part of From, drawn larger to
// cover as much, none under Least of From.
type Far struct {
	// From is the shown pixels a world unit spans where the trees begin to thin, the threshold
	// of lod.L4 on the world's ladder where it is zero.
	From float32
	// Least is the share of From under which no tree is drawn far off, a quarter where it is
	// zero.
	Least float32
}

// Sky is the sky over the trees drawn far off: its air hazes them.
type Sky interface{ Air() air.Weather }

// Ground says whether the air hazes what stands on it, the topography's Read.
type Ground interface{ Hazes() bool }

// NewPlugin builds the forest plugin over w and the board brd, which a forest's cells and heights
// are read off, drawing its trees far off as a zero Config says.
func NewPlugin(w *world.Plugin, brd *board.Plugin) *Plugin {
	return NewPluginWith(w, brd, Config{})
}

// NewPluginWith is NewPlugin drawing the trees far off as cfg says.
func NewPluginWith(w *world.Plugin, brd *board.Plugin, cfg Config) *Plugin {
	if cfg.Far.From < 0 || cfg.Far.Least < 0 || cfg.Far.Least > 1 {
		panic(fmt.Sprintf("forest: far trees thin from %v pixels a unit to %v of it",
			cfg.Far.From, cfg.Far.Least))
	}
	if cfg.Clear < 0 {
		panic(fmt.Sprintf("forest: trees stand %v clear of what lies in the world", cfg.Clear))
	}
	p := &Plugin{worldPlugin: w, board: brd, far: cfg.Far, clear: cfg.Clear}
	p.shown = w.Feature(lod.Feature{
		Name: "Trees",
		Shows: lod.Shown(lod.UpTo(lod.L3, standingForm), lod.UpTo(lod.L4, farForm),
			lod.UpTo(lod.L5, thinnedForm)),
	})
	p.types.p, p.stands.p, p.mass.p = p, p, p
	p.Self = world.NewSelf(w, p)
	p.farTrees = newFar(p)
	w.Figures(trees{p: p})
	return p
}

// WithAir has the trees drawn far off hazed by the air of sky where ground is hazed, and clear
// where it is not.
func (p *Plugin) WithAir(sky Sky, ground Ground) *Plugin {
	p.sky, p.ground = sky, ground
	return p
}

// WithLight has the trees within the forests' massed stands, standing as no entity, cast through
// l the baked shadows their entities would (light.Write.Casts).
func (p *Plugin) WithLight(l *light.Plugin) *Plugin {
	p.light = l
	return p
}

// Reporter is the plugin's part of the telemetry panel: the trees the first camera made draws far
// off, of how many sectors, and how many sectors' trees are kept.
func (p *Plugin) Reporter() render.Reporter { return p.farTrees }

// Types is the plugin's register of the kinds of trees.
func (p *Plugin) Types() *Types { return &p.types }

// Stands makes the roles that plant a game's forests.
func (p *Plugin) Stands() *Stands { return &p.stands }

func (p *Plugin) Name() string { return "gram.forest" }

// Install gives the Stage's picture the trees drawn far off: the trees grow and fold by the
// world's moments.
func (p *Plugin) Install(ctx plugin.Installer) error {
	p.module = &module{p: p}
	ctx.UseModule(p.module)
	ctx.Draws(p.farTrees)
	return nil
}

// RunPlan takes away the trees standing where something has come to lie on the board.
func (p *Plugin) RunPlan(ctx goke.RunCtx, d time.Duration) { p.module.RunPlan(ctx, d) }

// covered reports whether anything lies in the world, by its outline, within a crown's reach
// of a place: no tree grows there
func (p *Plugin) covered(at geom.Vec, crown float32) bool { return p.covers(crownBox(at, crown)) }

// crowded reports whether a tree with a crown so wide may not stand at at for what lies in
// the world there: within Clear of its trunk where that is told, else under its crown, the
// outlines its cell's stand has it within left out
func (p *Plugin) crowded(at geom.Vec, crown float32) bool {
	var among []string
	if len(p.within) > 0 {
		bd := p.board.Read(0).Board()
		if c, ok := bd.Grid.CellAt(at); ok {
			among = p.within[bd.Bare(c).Name]
		}
	}
	if p.clear > 0 {
		crown = 2 * p.clear
	}
	return p.covers(crownBox(at, crown), among...)
}

// the ways round a trunk its ground is asked along
var round = func() (ways [8]geom.Vec) {
	for k := range ways {
		sin, cos := math.Sincos(float64(k) * math.Pi / 4)
		ways[k] = geom.NewVec(float32(cos), float32(sin))
	}
	return ways
}()

// amid reports whether a tree standing within outlines at a place stands Clear off the edge
// of the cells such trees grow on: not on a kerb, nor on the edge of its road
func (p *Plugin) amid(bd *board.BoardRead, at geom.Vec) bool {
	if p.clear == 0 {
		return true
	}
	for _, way := range round {
		c, ok := bd.Grid.CellAt(at.Add(geom.NewVec(way.X*p.clear, way.Y*p.clear)))
		if !ok {
			return false
		}
		if _, grown := p.within[bd.Bare(c).Name]; !grown {
			return false
		}
	}
	return true
}

// covers reports whether anything lies in the world, by its outline, over the box b, but of
// the kinds among
func (p *Plugin) covers(b geom.AABB, among ...string) bool {
	p.reach.Ring = append(p.reach.Ring[:0], b.TopLeft,
		geom.NewVec(b.BottomRight.X, b.TopLeft.Y), b.BottomRight,
		geom.NewVec(b.TopLeft.X, b.BottomRight.Y))
	met := false
	outlines := p.worldPlugin.Read(0).Outlines()
	outlines.Meeting(p.reach, func(l outline.Laid) bool {
		met = !slices.Contains(among, outlines.Name(l.Kind))
		return !met
	})
	return met
}

// crownBox is the ground a crown wide round a place is asked about
func crownBox(at geom.Vec, crown float32) geom.AABB {
	h := crown / 2
	return geom.NewAABB(geom.NewVec(at.X-h, at.Y-h), geom.NewVec(at.X+h, at.Y+h))
}

// widestCrown is the widest crown among the kinds of trees defined
func (p *Plugin) widestCrown() float32 {
	var widest float32
	for _, spec := range p.types.specs {
		widest = max(widest, spec.Crown)
	}
	return widest
}

// EventHandler is nil: the forest reads no input.
func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is nil: a tree is an entity, saved as any, and a forest's state its effects.
func (p *Plugin) Serializable() plugin.Serializable { return nil }

func (p *Plugin) String() string { return fmt.Sprintf("forest %v", p.types.names) }

// the plugin's own part of the world's figures: the trees' role, and each kind of tree's look
type trees struct{ p *Plugin }

func (trees) Define(*world.Plugin) {}

func (trees) Rules(w *world.Plugin) {
	w.Roles().Define(TreeRole, act.Branch[world.Folding]{
		Name: "fold in",
		When: cond.Self.If(cond.Always),
		Then: act.Self.Do(world.Despawn{}),
	})
}

// the stands' mixes and the entries asked are checked here, the first moment every kind of
// tree is defined
func (t trees) Look(a *world.Atlas, _ *world.Plugin) {
	t.p.stands.check(&t.p.types)
	t.p.types.check()
	for _, name := range t.p.types.names {
		t.p.types.Named(name).look(a)
	}
}
