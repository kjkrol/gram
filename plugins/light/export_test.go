package light

import "github.com/kjkrol/gram/plugins/world"

// Lighting is what the world asks of the light as it publishes its entities.
func Lighting(p *Plugin) world.Lighting { return lighting{p} }

// Gathers is how many times the plugin gathered the Baked blocks anew.
func Gathers(p *Plugin) int { return p.gathers }

// Spilt is the lamp s shines out with by its opening o, its floor at floor.
func Spilt(s Shelter, o Opening, floor float32) (Lamp, bool) { return s.spilt(o, floor) }

// ShelterWalks is how many times the plugin walked every shelter.
func ShelterWalks(p *Plugin) uint64 { return p.sheltering.walks }
