package moments

import (
	"log"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/terrain"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/uid"
)

// Rules are the rules of a board's moments: of a unit.Standing, run for every unit on it, and of
// a cell.Now, run for every cell, every step there is one.
type Rules struct {
	grid     grid.Grid
	cells    *terrain.Cells
	tick     host.TickSource
	standing host.Rules[unit.Standing]
	now      host.Rules[cell.Now]
	rings    rings
	rise     func(from, to cell.ID, on cell.Level) float64
	level    func(c cell.ID) float32

	// Mobility, when set, paces every unit by the ground under it and the slope the way it goes;
	// without it a unit keeps its kind's own share.
	Mobility cell.Mobility
	// Log, when set, has a line written once for each unit fallen where its domain may not be.
	Log  *log.Logger
	told map[uid.UID64]bool
	// Climb, when set, is the slope whoever at p, its feet at feet and stepping reach high,
	// meets going the way dir on the flight of steps it stands on; false where it stands on none.
	Climb func(p geom.Vec, feet, reach float32, dir geom.Vec) (float64, bool)
}

// New is the rules of the board over g with its cells, run in the Ticks tick makes. rise is how
// steep a step from a cell to its neighbour is for whoever stands on a level of the first, and
// level a cell's ground level.
func New(g grid.Grid, cells *terrain.Cells, tick host.TickSource,
	rise func(from, to cell.ID, on cell.Level) float64, level func(c cell.ID) float32) *Rules {
	return &Rules{grid: g, cells: cells, tick: tick, rise: rise, level: level}
}

// Hosts take the rules of a unit.Standing and of a cell.Now.
func (r *Rules) Hosts() []host.Host { return []host.Host{&r.standing, &r.now} }

// StandingSystem walks every unit on the board every step as pace says, an option of its query
// (nil, every unit): its Pace, a fall logged, the rules of a unit.Standing.
func (r *Rules) StandingSystem(pace goke.Opt) goke.System {
	s := newStandingSystem(r)
	s.paced = pace
	return s
}

// CellSystem runs the rules of a cell.Now over every cell.
func (r *Rules) CellSystem() goke.System { return newCellSystem(r) }
