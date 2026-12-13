package roads

import (
	"fmt"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/ui"
)

// Tool is a road in a player's hand, for control.Take; BridgeTool one laid as a bridge and
// TunnelTool one laid as a tunnel, over a level whose roads lie as bands of their own.
const (
	Tool       control.Tool = "road"
	BridgeTool control.Tool = "road bridge"
	TunnelTool control.Tool = "road tunnel"
)

// Config is what the game allows a road (Rules), the kind of road the Tool lays (Kind, a kind
// of cell defined on the board, Graded or a track) and how wide (a fifth of a cell for none),
// the Tariff pricing a plan (nil shows its quantities alone), whether the tool starts levelling
// the ground (Levelling) and whether taking it holds the game in the tactical pause (InPause).
// Over a level whose roads lie as bands of their own Kind is the highway the Tool lays first and
// Kinds those it may lay, in order, sections of the level's table (all of them by name for
// none).
type Config struct {
	Kind      string
	Width     float32
	Rules     site.Rules
	Tariff    func(e site.Estimate) float32
	Levelling bool
	// MaxStep is the topography's Shaping.MaxStep, so a plan levels the ground as the shaping
	// has it follow; 0 has nothing follow.
	MaxStep float32
	InPause bool
	Kinds   []string
	// Table, over a board of squares or hexes, has roads laid as lines of their own, a network
	// drawn as bands over the tiles: what lies across each kind of road, by its name. Roads are
	// the level's own, lines in metres tagged highway and the areas of its squares and car
	// parks; Cells the board's kind of cell each section is walked as.
	Table site.Table
	Roads []mapfile.Feature
	Cells map[string]string
	// Baking is how the ground of a level whose roads lie as bands was baked: what a road built
	// or razed on it reaches is baked anew alike (mosaic.Regrounding).
	Baking mosaic.Baking
}

// Settings is what roads lets the players adjust, saved with the game: whether the tool levels
// the ground under the roads it lays.
type Settings struct{ Levelling bool }

// Resources is the state of roads, saved with the game whole: its Settings, the roads ordered and
// not yet built, and the receipts of those built that Read.Built has not handed out yet. Over a
// level whose roads lie as bands of their own Edits are the roads built and razed on it, in
// turn: its roads as the game has left them.
type Resources struct {
	Settings Settings
	Orders   []Order
	Receipts []Receipt
	Edits    []site.Edit
}

// Order is a road its player confirmed (Build), laid at the next step of the simulation: whose
// hand laid it out, what it takes and what it costs.
type Order struct {
	Issuer   command.Issuer
	Estimate site.Estimate
	Price    float32
}

// Receipt is a road built: whose hand laid it, what it took and what it cost.
type Receipt struct {
	Issuer   command.Issuer
	Estimate site.Estimate
	Price    float32
}

// Plugin lays roads by one set of rules, package site's, with a road in a player's hand.
type Plugin struct {
	*world.Self
	Res Resources

	worldPlugin *world.Plugin
	board       *board.Plugin
	cfg         Config
	shaper      ground.Shaper
	module      *module
	renderer    *renderer
	kept        *plugin.Kept[Resources]
	read        Read
	newRouter   routing
	router      router
	levelled    bool // the levelling the router was made for
	plan        planning
	ground      boardGround
	// the roads laid as lines of their own and how they come to lie on the board; nil where
	// roads are laid cell by cell. mapped is the bed over a level whose roads lie as bands
	net    *network
	bed    bed
	mapped *mapped
	// the bed over a board of squares or hexes, nil on any other
	lattice *lattice

	estimated host.StepRules[Estimated]
	built     host.StepRules[Built]
	razed     host.StepRules[Razed]

	hands   []*hand
	tick    uint64
	paused  uint64 // the tick the tool last asked for the tactical pause
	leg     []cell.ID
	outline []geom.Vec
	heights []float32

	aims     command.Queue[Aim]
	marks    command.Queue[Mark]
	pieces   command.Queue[Piece]
	builds   command.Queue[Build]
	cancels  command.Queue[Cancel]
	dones    command.Queue[Done]
	helds    command.Queue[Held]
	refusals command.Queue[Refuse]
	levels   command.Queue[Levelling]
	kinds    command.Queue[Kind]
	razes    command.Queue[Raze]
}

// router routes a road's legs one by one: site's Planner, or a test's in its place
type router interface {
	Route(from, to cell.ID, dst []cell.ID) ([]cell.ID, error)
}

// routing makes the router of a road over g, planning plans one: site.NewPlanner and site.Plan,
// or what a test plans with in their place
type (
	routing  func(g site.Ground, r site.Rules, graded, levelling bool) router
	planning func(g site.Ground, r site.Rules, cells []cell.ID, kind string, width float32,
		graded, levelling bool, step float32, extra []cell.Links) (site.Estimate, error)
)

func planner(g site.Ground, r site.Rules, graded, levelling bool) router {
	return site.NewPlanner(g, r, graded, levelling, nil)
}

var (
	_ plugin.Plugin         = (*Plugin)(nil)
	_ plugin.CommandHandler = (*Plugin)(nil)
	_ plugin.Tunable        = (*Plugin)(nil)
	_ plugin.Restorer       = (*Plugin)(nil)
)

// NewPlugin lays roads over w and brd as cfg says: over a level whose roads lie as bands of their
// own, the level's roads built on and razed. It panics for such a level whose roads cannot be
// read.
func NewPlugin(w *world.Plugin, brd *board.Plugin, cfg Config) *Plugin {
	p := &Plugin{worldPlugin: w, board: brd, cfg: cfg, newRouter: planner, plan: site.Plan}
	if g, ok := brd.Read(0).Board().Grid.(grid.Mapped); ok {
		var err error
		if p.mapped, err = newMapped(g.File(), cfg.Baking); err != nil {
			panic(fmt.Sprintf("roads: the level's roads: %v", err))
		}
		if p.mapped != nil {
			p.mapped.retell = brd.Write().Retell
			p.net, p.bed = &p.mapped.network, p.mapped
		}
	}
	if p.net == nil && len(cfg.Table.Sections) > 0 {
		p.net, p.lattice = p.latticed()
		p.bed = p.lattice
	}
	w.Write().Outlines().Kind(Outline)
	p.Res.Settings.Levelling = cfg.Levelling
	p.kept = plugin.Keep(&p.Res)
	p.read = Read{p: p}
	p.ground = boardGround{p: p, standing: map[cell.ID]struct{}{}}
	p.renderer = &renderer{p: p}
	p.Self = world.NewSelf(w, p)
	return p
}

// latticed is the network of the Config's roads over a board of squares or hexes and its bed.
// It panics for a kind of road no kind of cell is named for.
func (p *Plugin) latticed() (*network, *lattice) {
	t := p.cfg.Table
	space := p.worldPlugin.Res.Config.Space
	size := geom.NewVec(float32(space.Width), float32(space.Height))
	if t.Size == (geom.Vec{}) {
		t.Size = size
	}
	t.Banded = true
	for name := range t.Sections {
		if _, ok := p.cfg.Cells[name]; !ok {
			panic(fmt.Sprintf("roads: no kind of cell named for the road %q (Config.Cells)", name))
		}
	}
	net := newNetwork(t, p.cfg.Roads, size, nil)
	return &net, newLattice(p, &net)
}

// WithLook has a network's roads over a board of squares or hexes drawn as l says.
func (p *Plugin) WithLook(l Look) *Plugin {
	if p.lattice != nil {
		p.lattice.bands.look = l
		p.lattice.bands.told++
	}
	return p
}

// WithPatcher gives the plugin the ground a level whose roads lie as bands is drawn by, its
// tiles a road built or razed reaches drawn anew there (topography.Write); without it the roads
// change unseen.
func (p *Plugin) WithPatcher(g ground.Patcher) *Plugin {
	if p.mapped != nil {
		p.mapped.patcher = g
	}
	return p
}

// WithShaper gives the plugin the ground a road's levelling grades; without it a road lies only
// where the ground fits it already.
func (p *Plugin) WithShaper(s ground.Shaper) *Plugin {
	p.shaper = s
	return p
}

// Settings is the one setting, the ground levelled under the roads laid (plugin.Tunable).
func (p *Plugin) Settings() []control.Setting {
	return []control.Setting{control.Switch{
		Label: "Level the ground under roads",
		Get:   p.read.Levelling,
		Set:   func(on bool) command.Command { return Levelling{On: on} },
	}}
}

// Window is the window asking a player whether to build the road it planned, with what it takes
// and what it costs, shown while it asks.
func (p *Plugin) Window() *ui.Element {
	return ui.WindowOf(text{p: p, say: p.askText},
		ui.LabelOf(text{p: p, say: estimateText}),
		ui.Columns(
			ui.Share(1, ui.Button("Build", Build{})),
			ui.Share(1, ui.Button("Cancel", Cancel{})),
		),
	).Modal()
}

// Kinds is the window of the kinds of road the road in a player's hand may lay over a level
// whose roads lie as bands of their own (Config.Kinds), a button choosing each (Kind), the one
// laid marked: shown while a road is in hand, not asked about.
func (p *Plugin) Kinds() *ui.Element {
	var rows []ui.Part
	if p.net != nil {
		for _, name := range p.highways() {
			rows = append(rows, ui.Fit(ui.ButtonOf(text{p: p, say: func(h *hand) (string,
				bool) {
				if p.highwayOf(h) == name {
					return "> " + name, laying(h)
				}
				return name, laying(h)
			}}, Kind{Name: name})))
		}
	}
	return ui.WindowOf(text{p: p, say: func(h *hand) (string, bool) {
		return "Kind of road", p.net != nil && laying(h)
	}}, ui.Rows(rows...))
}

// Bending is the window of the road in a player's hand over a level whose roads lie as bands of
// their own once its ends are marked: what it takes, and OK asking whether to build it (Done).
func (p *Plugin) Bending() *ui.Element {
	return ui.WindowOf(text{p: p, say: p.bendingText},
		ui.LabelOf(text{p: p, say: bentText}),
		ui.LabelOf(text{p: p, say: p.bendingHint}),
		ui.Button("OK", Done{}),
	)
}

// RazeWindow is the window asking a player whether to raze the road it picked, with what it is
// and what it costs, shown while it asks: over a level whose roads lie as bands of their own.
func (p *Plugin) RazeWindow() *ui.Element {
	return ui.WindowOf(text{p: p, say: p.razeText},
		ui.LabelOf(text{p: p, say: razedText}),
		ui.Columns(
			ui.Share(1, ui.Button("Raze", Build{})),
			ui.Share(1, ui.Button("Cancel", Cancel{})),
		),
	).Modal()
}

// Reason is a label saying why the road in a player's hand may not lie or be built as planned.
func (p *Plugin) Reason() *ui.Element {
	return ui.LabelOf(text{p: p, say: reasonText}).Passing()
}

func (p *Plugin) Name() string { return "gram.roads" }

// Install registers what the plugin draws and the hosts of its moments.
func (p *Plugin) Install(ctx plugin.Installer) error {
	p.module = newModule(p)
	ctx.UseModule(p.module)
	ctx.Hosts(&p.estimated, &p.built, &p.razed)
	ctx.Draws(p.renderer)
	if p.lattice != nil {
		ctx.Draws(p.lattice.bands)
	}
	return nil
}

// RunPlan carries out the players' commands at once, the rules of Estimated with them, and has
// the roads confirmed built in the next step of the simulation. Call it after the board's and
// the topography's RunPlan.
func (p *Plugin) RunPlan(ctx goke.RunCtx, d time.Duration) { p.module.RunPlan(ctx, d) }

// EventHandler is nil: a player's bindings issue the plugin's commands.
func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is the plugin's Resources, kept whole; the roads laid are the board's cells,
// those of a level whose roads lie as bands laid anew as its edits are once loaded.
func (p *Plugin) Serializable() plugin.Serializable { return p.kept }

// Restore takes the Resources loaded: over a level whose roads lie as bands, its roads as they
// left them baked anew.
func (p *Plugin) Restore() {
	p.kept.Restore()
	if p.bed != nil {
		p.bed.restored(p.Res.Edits)
		p.net.outlined = -1
	}
}

func (p *Plugin) kind() cell.Kind {
	k, ok := p.board.Read(0).CellKinds().Get(p.cfg.Kind)
	if !ok {
		panic(fmt.Sprintf("roads: a road in a player's hand, but its kind %q is no kind of cell "+
			"defined on the board", p.cfg.Kind))
	}
	return k
}

func (p *Plugin) width() float32 {
	if p.cfg.Width > 0 {
		return p.cfg.Width
	}
	return p.board.Read(0).Board().CellSpan() / 5
}

// levelling reports whether the plans level the ground: the players' setting, where there is
// ground to level
func (p *Plugin) levelling() bool { return p.Res.Settings.Levelling && p.shaper != nil }

// routerOf is what routes the legs of the roads in hand over g, made anew as the levelling is
// switched: the rules and the kind of road stay
func (p *Plugin) routerOf(g *boardGround) router {
	if levelling := p.levelling(); p.router == nil || p.levelled != levelling {
		p.router, p.levelled = p.newRouter(g, p.cfg.Rules, p.kind().Graded, levelling), levelling
	}
	return p.router
}
