package addresses

import (
	"time"

	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/world"
)

// Plugin writes the addresses of a level's map over the Stage's world.
type Plugin struct {
	*world.Self

	Res Resources

	streets command.Queue[Streets]
	numbers command.Queue[Numbers]
	written *renderer
	places  *places
	kept    *plugin.Kept[Settings]
}

var _ plugin.Plugin = (*Plugin)(nil)
var _ plugin.CommandHandler = (*Plugin)(nil)
var _ plugin.Tunable = (*Plugin)(nil)
var _ plugin.Restorer = (*Plugin)(nil)

// NewPlugin builds the addresses of the map's features over w: its streets named and its
// houses numbered.
func NewPlugin(w *world.Plugin, features []mapfile.Feature) *Plugin {
	p := &Plugin{}
	p.Self = world.NewSelf(w, p)
	p.written = &renderer{
		w:        w,
		settings: &p.Res.Settings,
		signs:    signsOf(features),
		plates:   platesOf(features),
		named: w.Feature(lod.Feature{
			Name:  "Street names",
			Shows: lod.Shown(lod.UpTo(lod.L3, 1)),
		}),
		numbered: w.Feature(lod.Feature{
			Name:  "House numbers",
			Shows: lod.Shown(lod.UpTo(lod.L2, 1)),
		}),
	}
	p.places = placesOf(features, p.written.plates)
	p.kept = plugin.Keep(&p.Res.Settings)
	return p
}

// ShowStreets has the streets' names written from the start; call before Use.
func (p *Plugin) ShowStreets() *Plugin {
	p.Res.Settings.Streets = true
	return p
}

// ShowNumbers has the houses' numbers written from the start; call before Use.
func (p *Plugin) ShowNumbers() *Plugin {
	p.Res.Settings.Numbers = true
	return p
}

func (p *Plugin) Name() string { return "gram.addresses" }

func (p *Plugin) Install(ctx plugin.Installer) error {
	ctx.Draws(p.written)
	return nil
}

// RunPlan takes the players' word on what is written.
func (p *Plugin) RunPlan(goke.RunCtx, time.Duration) { p.carryOut() }

// EventHandler is nil: the addresses read no input.
func (p *Plugin) EventHandler() control.EventHandler { return nil }

// Serializable is the addresses' Settings, kept whole.
func (p *Plugin) Serializable() plugin.Serializable { return p.kept }

// Restore takes the Settings loaded.
func (p *Plugin) Restore() { p.kept.Restore() }
