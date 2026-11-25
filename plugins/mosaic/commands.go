package mosaic

import (
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/control"
)

// Haze has the air haze the ground through any camera, as thick as the weather makes it, or
// clear (Settings.Haze). The settings screen alone.
type Haze struct{ On bool }

func (Haze) Command() {}

var _ command.Command = Haze{}

// Settings is what the ground lets the players adjust, saved with the game.
type Settings struct {
	Haze bool
}

// Resources is what the ground keeps: its Settings.
type Resources struct {
	Settings Settings
}

// Queues are where the haze's command lands.
func (p *Plugin) Queues() []command.CommandQueue {
	return []command.CommandQueue{&p.hazing}
}

// DefaultBindings are none: the haze is the settings screen's.
func (p *Plugin) DefaultBindings() []control.Binding { return nil }

// Settings are the haze (plugin.Tunable).
func (p *Plugin) Settings() []control.Setting {
	return []control.Setting{control.Switch{
		Label:   "Haze over the ground",
		Section: control.Graphics,
		Get:     p.read.Hazes,
		Set:     func(on bool) command.Command { return Haze{On: on} },
	}}
}
