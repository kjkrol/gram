package buildings

import (
	"fmt"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/render"
)

// BuildingRole is the role every building plays, the plugin's own: a building goes as its
// sector folds.
const BuildingRole = "buildings.building"

// Sky is the air between the eye and a building far off, the atmosphere's.
type Sky interface{ Air() air.Weather }

// Ground says whether the air hazes what stands on it, the topography's Read.
type Ground interface{ Hazes() bool }

// Plugin stands the buildings of a level's file: the kinds a game defines on its Types, drawn
// as solids at every level, entities where their settlement's sectors come near.
type Plugin struct {
	*world.Self

	Res Resources

	worldPlugin *world.Plugin
	board       *board.Plugin
	sky         Sky
	ground      Ground
	rooms       *interiors.Plugin
	types       Types
	module      *module
	solids      *solids
	// the walls' grain, an image made as a draw first asks for it
	grain *render.Image
	// the kind of the outlines its buildings lie by
	outlineKind outline.Kind
	// its buildings as the level shows them
	shown *world.Feature
	near  *near
	read  Read
	write Write
	cage  cage

	raises       command.Queue[Raise]
	opened       command.Queue[OpenRooms]
	openedBehind command.Queue[OpenRoomsBehind]
	kept         *plugin.Kept[Resources]
	// the outlines the buildings standing lie in the world by
	lots []outline.Lot
	// derived of the doors' entities each step: how far open the door of that key (hinge.Key)
	// has swung, 0 shut to 1, and how many times one changed
	turn  map[uint64]float32
	turns uint64
	// those of them neither shut nor open, for the frame's leaves
	swinging map[uint64]float32
	// the leaves swung off their walls, as bodies are pushed out of them
	leaves *leaves
	// the walls of the models standing their rooms beyond their floors
	fences *fences
	// whether a collision plugin stops bodies by the models' outlines
	collides bool
	// the light a model's shadow is cast by its shape in; nil, by its box
	light *light.Plugin
	// the models of the kinds standing as one, readied as the looks are declared
	models map[string]*stoodModel
	// a game was loaded since the last step: whether a laid sector is held close is asked from
	// the next on, once the world has held its sectors anew
	restored bool
	// the buildings standing by the sector their middles lie in, in the order they were stood:
	// an index of their entities (Stood), made anew of them after a load
	built map[int][]building
	// the order the next building stood takes
	order uint32
	// the names of the kinds by the numbers a game saved carries them by (Stood.Kind)
	saved []string
}

// Resources is the state of buildings, saved with the game whole beside their entities (Stood,
// Hung): the settings; the buildings whose rooms hang on a lattice at the next step, by their
// order (Stood.Order), and the cells of the rooms of those taken down, let go then; and the
// sectors whose buildings' insides are laid, held at the close scale (world.Read.CloseSectors).
type Resources struct {
	Settings Settings
	Hanging  []uint32
	Down     []cell.ID
	Laid     map[int]bool
	// Rings and Doors are the outlines and the doors of the buildings standing on an outline
	// of their own, by Stood.Ring less one.
	Rings [][][2]float32
	Doors [][][2]float32
}

// Settings are the buildings' settings: whether a house a unit stands in stays whole before a
// camera of the tactical view (Shut) and before one behind a unit (ShutBehind), rather than open
// round its room, letting the cursor and the eye in; before one inside a unit it always does.
type Settings struct {
	Shut, ShutBehind bool
}

// Stood is a building standing, an entity of its own: its kind (Types.Name), where and how it
// stands as its line says (Row) and the order it was stood in, which a sector's are told in.
type Stood struct {
	Floors int
	Mid    [2]float32
	Size   [2]float32
	Door   [2]float32
	Turn   float32
	Order  uint32
	Kind   uint8
	// Ring is one more than where its outline is kept among the Resources' Rings; zero, it
	// stands on its rectangle.
	Ring uint32
}

// Row is the line the building s stands as, without the outline of one standing on its own.
func (s Stood) Row() Row {
	return Row{Mid: s.Mid, Size: s.Size, Turn: s.Turn, Floors: s.Floors, Door: s.Door}
}

var (
	_ plugin.Plugin         = (*Plugin)(nil)
	_ plugin.CommandHandler = (*Plugin)(nil)
	_ plugin.Restorer       = (*Plugin)(nil)
)

// NewPlugin builds the plugin of buildings over w, a world with heights, and the board brd,
// which their ground is read off.
func NewPlugin(w *world.Plugin, brd *board.Plugin) *Plugin {
	if !w.Res.Config.Heights {
		panic("buildings: the world has no heights (world.Config.Heights): a solid stands " +
			"on a ground in relief")
	}
	p := &Plugin{worldPlugin: w, board: brd,
		Res:  Resources{Laid: map[int]bool{}},
		turn: map[uint64]float32{}, swinging: map[uint64]float32{}, built: map[int][]building{}}
	p.leaves = &leaves{span: 4 * brd.Read(0).Board().Grid.CellSpan(),
		walls: map[uint64]leafWall{}, at: map[[2]int32][]uint64{}}
	p.fences = &fences{p: p, stale: true, span: 4 * brd.Read(0).Board().Grid.CellSpan(),
		at: map[[2]int32][]int32{}, bySector: map[int][]fence{}, due: map[int]bool{}}
	p.kept = plugin.Keep(&p.Res)
	p.types.p, p.read.p, p.write.p = p, p, p
	p.cage.stale = true
	w.Write().Outlines().Kind(Outline)
	p.outlineKind = w.Write().Outlines().Named(Outline)
	p.shown = w.Feature(lod.Feature{
		Name: "Buildings",
		// a leaf's turn opens and shuts its room: a fact, kept at every level
		Goes: lod.Steady,
		Shows: lod.Shown(lod.UpTo(lod.L2, wholeForm), lod.UpTo(lod.L3, plainForm),
			lod.UpTo(lod.L5, bodyForm)),
	})
	w.Write().Outlines().SocketKind(Door)
	w.Write().Outlines().Bars(Door, Outline)
	p.solids = &solids{p: p}
	p.near = &near{s: p.solids}
	p.Self = world.NewSelf(w, p)
	// what of a building lies over something uncovered gives way to it
	w.Write().GivesWay()
	w.Figures(own{p: p})
	return p
}

// WithRooms has the buildings' rooms lit and bared as rooms says who stands in them: whatever lies
// over a room an uncovered entity stands in gives way to it whole.
func (p *Plugin) WithRooms(rooms *interiors.Plugin) *Plugin {
	p.rooms = rooms
	return p
}

// WithCollision has c push bodies out of the leaves of the doors swung off their walls and out
// of the buildings standing as models, by their outlines (collision.Outline), or by the walls of
// the rooms they stand on the board and the sides of the steps before them.
func (p *Plugin) WithCollision(c *collision.Plugin) *Plugin {
	c.WithWalls(p.leaves)
	c.WithWalls(p.fences)
	c.WithOutlines()
	p.collides = true
	return p
}

// WithLight has a building standing as a model cast its baked shadow by the model's own shape
// (light.Shapes, its kind's name the shape's), in place of the box round it, and the light take
// a room's shelter anew as its door swings shut or open.
func (p *Plugin) WithLight(l *light.Plugin) *Plugin {
	p.light = l
	return p
}

// WithAir has the buildings hazed by the air of sky where ground is hazed, and clear where it
// is not.
func (p *Plugin) WithAir(sky Sky, ground Ground) *Plugin {
	p.sky = sky
	p.ground = ground
	return p
}

// Types is the plugin's register of the kinds of buildings.
func (p *Plugin) Types() *Types { return &p.types }

func (p *Plugin) Name() string { return "gram.buildings" }

func (p *Plugin) Install(ctx plugin.Installer) error {
	p.module = &module{p: p}
	ctx.UseModule(p.module)
	ctx.Draws(p.solids, p.near)
	return nil
}

// RunPlan stands the buildings of the stretches told to Raise in the simulation.
func (p *Plugin) RunPlan(ctx goke.RunCtx, d time.Duration) {
	p.solids.ticked = p.worldPlugin.Read(0).Clock().Time()
	p.module.RunPlan(ctx, d)
}

func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is the plugin's Resources, kept whole, and the names of its kinds of buildings; a
// building standing, a room it hangs and a building raised are entities, saved as any.
func (p *Plugin) Serializable() plugin.Serializable { return kinds{p} }

// Restore takes the Resources loaded, the buildings of a game left let go, those loaded found
// once the entities are (PostLoad).
func (p *Plugin) Restore() {
	if r, ok := p.roomed(); ok {
		for _, all := range p.built {
			for _, b := range all {
				r.Unhang(b.hung)
			}
		}
	}
	clear(p.built)
	p.order = 0
	p.kept.Restore()
	if p.Res.Laid == nil {
		p.Res.Laid = map[int]bool{}
	}
	p.restored = true
	p.solids.stale, p.cage.stale, p.fences.stale = true, true, true
	clear(p.turn)
	p.turns++
	clear(p.swinging)
	p.leaves.clear()
	p.outlined()
}

// outlined has every building standing lie in the world by its outline, those of a game left
// taken off first
func (p *Plugin) outlined() {
	outlines := p.worldPlugin.Write().Outlines()
	for _, l := range p.lots {
		outlines.Lift(l)
	}
	p.lots = p.lots[:0]
	for _, all := range p.built {
		for _, b := range all {
			spec := p.types.Named(b.Kind)
			p.lots = append(p.lots, outlines.Lay(spec.of(b.Row).outline(p.outlineKind)))
		}
	}
}

func (p *Plugin) outline(b standing) {
	p.lots = append(p.lots, p.worldPlugin.Write().Outlines().Lay(b.outline(p.outlineKind)))
}

func (p *Plugin) DefaultBindings() []control.Binding { return nil }

func (p *Plugin) String() string { return fmt.Sprintf("buildings %v", p.types.names) }

// raise gives the settlement of each Raise the buildings standing in the stretch it was aimed
// at; a preview for the sheets, which hold no building, gets none
func (p *Plugin) raise() {
	r := p.worldPlugin.Read(0)
	carrier := p.worldPlugin.Write().Carrier()
	p.raises.Drain(func(i command.Issued[Raise]) {
		st, ok := r.Unfolding(i.Command.in)
		if !i.ByEntity || !ok || st.Preview || st.Whole != i.Entity {
			return
		}
		mid := geom.NewVec((st.Box.TopLeft.X+st.Box.BottomRight.X)/2,
			(st.Box.TopLeft.Y+st.Box.BottomRight.Y)/2)
		ground := p.boardGround()
		for n, b := range p.built[st.Sector] {
			spec := p.types.specs[b.Kind]
			at := spec.of(b.Row)
			part := world.SpawnPartIn(i.Command.in, kind.EntryOf(b.Kind, b.Row), at.mid.Sub(mid))
			part.Outlined = true
			carrier.PutFrom(i.Entity, part)
			if !spec.hung.leaf {
				continue
			}
			if _, laid := p.laidOut(spec, b.Row); laid {
				// its door is laid with its rooms, near
				continue
			}
			foot := p.footOf(spec, at, ground)
			steps := p.steps(spec, at, foot, ground, nil)
			row := spec.hungAt(at, foot, steps, st.Sector, n)
			door := world.SpawnPartIn(i.Command.in, kind.EntryOf(doorName(b.Kind), row),
				row.At.Sub(mid))
			door.Outlined = true
			carrier.PutFrom(i.Entity, door)
		}
	})
}

// the plugin's own part of the world's figures: the buildings' role
type own struct{ p *Plugin }

func (own) Define(*world.Plugin) {}

func (o own) Look(a *world.Atlas, _ *world.Plugin) { o.p.ready(a) }

func (own) Rules(w *world.Plugin) {
	w.Roles().Define(BuildingRole, act.Branch[world.Folding]{
		Name: "fold in",
		When: cond.Self.If(cond.Always),
		Then: act.Self.Do(world.Despawn{}),
	})
}
