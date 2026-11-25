package mosaic

import (
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/world"
)

// Plugin is the ground of a Stage laid as a mosaic and drawn by the world's levels.
type Plugin struct {
	*world.Self

	Res Resources

	worldPlugin *world.Plugin
	cfg         Config
	ground      *ground
	renderer    *renderer
	sky         Atmosphere
	read        Read
	write       Write
	hazing      command.Queue[Haze]
	kept        *plugin.Kept[Settings]
}

// Atmosphere is the weather over the ground as the frame drawn reads it, whose air hazes the
// far off: plugins/atmosphere's Read.
type Atmosphere interface {
	DrawnAir() air.Weather
}

var (
	_ plugin.Plugin         = (*Plugin)(nil)
	_ plugin.CommandHandler = (*Plugin)(nil)
	_ plugin.Tunable        = (*Plugin)(nil)
	_ plugin.Restorer       = (*Plugin)(nil)
)

// NewPlugin is the ground m says over w's world, which must have heights.
func NewPlugin(w *world.Plugin, m Map, cfg Config) *Plugin {
	if !w.Res.Config.Heights {
		panic("mosaic: the world has no heights (world.Config.Heights): a ground in relief")
	}
	p := &Plugin{worldPlugin: w, cfg: cfg.filled()}
	space := w.Res.Config.Space
	p.ground = newGround(m, float32(space.Width), float32(space.Height), p.cfg)
	p.renderer = &renderer{p: p, shown: map[int]*laid{}, next: map[int]*laid{},
		staged: map[int]*laid{}}
	p.read.p, p.write.p = p, p
	p.kept = plugin.Keep(&p.Res.Settings)
	p.Self = world.NewSelf(w, p)
	w.Write().SetGround(func(at geom.Vec) float32 { return p.read.HeightAt(at.X, at.Y) })
	return p
}

// SetLook has the ground drawn in look's colours, each kind taking the shade look says.
func (p *Plugin) SetLook(look Look) { p.ground.paint(look) }

// WithAtmosphere puts the ground under a, whose air hazes it far off where the settings say
// (Write.SetHaze). Call it before the first frame is drawn.
func (p *Plugin) WithAtmosphere(a Atmosphere) *Plugin {
	p.sky = a
	return p
}

// Read is the ground as its readers see it; one view serves every reader.
func (p *Plugin) Read(int) *Read { return &p.read }

// Write changes the ground's settings, on the game's goroutine.
func (p *Plugin) Write() *Write { return &p.write }

func (p *Plugin) Name() string { return "gram.mosaic" }

func (p *Plugin) Install(ctx plugin.Installer) error {
	ctx.Draws(p.renderer)
	return nil
}

// RunPlan carries out the haze's command, in the tactical pause too.
func (p *Plugin) RunPlan(goke.RunCtx, time.Duration) {
	p.hazing.Drain(func(i command.Issued[Haze]) { p.write.SetHaze(i.Command.On) })
}

func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is the ground's Settings, kept whole.
func (p *Plugin) Serializable() plugin.Serializable { return p.kept }

// Restore takes the Settings loaded.
func (p *Plugin) Restore() { p.kept.Restore() }
