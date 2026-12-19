package board

import "github.com/kjkrol/gram/render"

// HoldsView is what draws the cells held.
func (p *Plugin) HoldsView() render.Source { return p.holdsView }

// BuiltWalks is how many times what stands on the board's cells was walked.
func (p *Plugin) BuiltWalks() uint64 { return p.board.cells.Walks() }
