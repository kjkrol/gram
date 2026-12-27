package addresses

import (
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/control"
)

// Streets has the streets' names written along them or not (Settings.Streets). The settings
// screen alone.
type Streets struct{ Shown bool }

func (Streets) Command() {}

// Numbers has the houses' numbers written by their doors or not (Settings.Numbers). The
// settings screen alone.
type Numbers struct{ Shown bool }

func (Numbers) Command() {}

var (
	_ command.Command = Streets{}
	_ command.Command = Numbers{}
)

// Settings is what the addresses let the players adjust, saved with the game.
type Settings struct {
	Streets bool
	Numbers bool
}

// Resources is what the addresses publish: their Settings.
type Resources struct {
	Settings Settings
}

// Queues are where Streets and Numbers land.
func (p *Plugin) Queues() []command.CommandQueue {
	return []command.CommandQueue{&p.streets, &p.numbers}
}

// DefaultBindings are none: both are the settings screen's.
func (p *Plugin) DefaultBindings() []control.Binding { return nil }

// Settings are the two switches, the streets' names and the houses' numbers (plugin.Tunable).
func (p *Plugin) Settings() []control.Setting {
	return []control.Setting{
		control.Switch{
			Label: "Street names",
			Get:   func() bool { return p.Res.Settings.Streets },
			Set:   func(on bool) command.Command { return Streets{Shown: on} },
		},
		control.Switch{
			Label: "House numbers",
			Get:   func() bool { return p.Res.Settings.Numbers },
			Set:   func(on bool) command.Command { return Numbers{Shown: on} },
		},
	}
}

func (p *Plugin) carryOut() {
	p.streets.Drain(func(i command.Issued[Streets]) {
		p.Res.Settings.Streets = i.Command.Shown
	})
	p.numbers.Drain(func(i command.Issued[Numbers]) {
		p.Res.Settings.Numbers = i.Command.Shown
	})
}
