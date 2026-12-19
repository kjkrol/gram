package board

import (
	"errors"
	"fmt"

	"github.com/kjkrol/gram/plugin/parallel"
	"github.com/kjkrol/gram/plugin/section"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// Read reads the board's state on one goroutine at a time: Plugin.Read(w), worker w's.
type Read struct {
	p     *Plugin
	board *BoardRead
}

var _ parallel.Forkable[*Read] = (*Read)(nil)

// Fork reads the same state through queries and scratch of its own, for another goroutine.
func (r *Read) Fork() *Read { return &Read{p: r.p, board: r.board.Fork()} }

// Board reads the board: its grid and its terrain.
func (r *Read) Board() *BoardRead { return r.board }

// Drawn is the board as the frame drawn reads it: its cells as last published, the live board
// before any was.
func (r *Read) Drawn() Drawn { return r.p.board.drawnBoard() }

// World is the world the board lies over: its registers, for a figure defined over the board.
func (r *Read) World() *world.Plugin { return r.p.worldPlugin }

// CellKinds are the kinds of cells registered.
func (r *Read) CellKinds() cell.Kinds { return r.p.kinds }

// Heights is the board's ground heights, its Map's; nil on a flat map.
func (r *Read) Heights() ground.Heights { return r.p.board.mapping.Heights() }

// DrawnHeights is the height of the ground as the frame drawn holds it, for what draws: the
// Map's DrawnHeights where it has them, its Heights else; nil on a flat map.
func (r *Read) DrawnHeights() ground.Heights {
	if d, ok := r.p.board.mapping.(interface{ DrawnHeights() ground.Heights }); ok {
		return d.DrawnHeights()
	}
	return r.p.board.mapping.Heights()
}

// Footing is where whoever moves over the board stands, the ground or a deck; nil on a flat map.
func (r *Read) Footing() ground.Surfaces {
	if r.Heights() == nil {
		return nil
	}
	return surfaces{r.board}
}

// Cover is what stands on the board and holds sight back.
func (r *Read) Cover() ground.Cover { return r.board.cover }

// Occupancy is who holds the cells: the occupancy the plugin was built with.
func (r *Read) Occupancy() cell.OccupancyRead { return r.p.occupancy }

// Mobility is what the board's units move by, given with WithMotion; nil on a board without
// units.
func (r *Read) Mobility() cell.Mobility { return r.p.mobility }

// Pace is the share of its top speed a unit moving in d keeps on the step from from onto to's
// kind k on level, the step's slope the Map's on the ground and the floors' own over it or
// under it; 0 refuses the step.
func (r *Read) Pace(from, to cell.ID, k cell.Kind, level cell.Level, d cell.Domain) float64 {
	s := cell.Step{From: from, To: to, Level: level, Kind: k, Domain: d}
	if !k.Graded && from != to {
		s.Slope = r.board.rise(from, to, level)
	}
	return cell.PaceOf(r.p.mobility, s)
}

// Climb is the share of its top speed a unit moving in d keeps on a flight of steps of c onto
// its kind k on level, rising slope: the pace on a slope that steep, however graded the kind.
func (r *Read) Climb(c cell.ID, k cell.Kind, level cell.Level, d cell.Domain,
	slope float64) float64 {
	k.Graded = false
	return cell.PaceOf(r.p.mobility, cell.Step{From: c, To: c, Level: level, Kind: k, Domain: d,
		Slope: slope})
}

// Flat is Pace with no slope: the share on to's kind k on level, on the level.
func (r *Read) Flat(to cell.ID, k cell.Kind, level cell.Level, d cell.Domain) float64 {
	return cell.PaceOf(r.p.mobility, cell.Step{From: to, To: to, Level: level, Kind: k, Domain: d})
}

// Sloped reports whether the Map has heights, so a step's pace may depend on its slope.
func (r *Read) Sloped() bool { return r.p.board.mapping.Heights() != nil }

// Atlas is the sprite sheet the board's renderer draws the cells from; nil before it is closed.
func (r *Read) Atlas() render.AtlasSource { return r.p.atlas }

// Surface is the kind of cell the ground of the map maker's kind k is drawn as, as the
// geography of a level laid over a grid a map laid names it; false where it names none.
func (r *Read) Surface(k uint8) (string, bool) {
	name, ok := r.p.Res.Laid.Surfaces[k]
	return name, ok
}

// GridShown reports whether the grid is drawn.
func (r *Read) GridShown() bool { return r.p.Res.Settings.Grid }

// HoldsShown reports whether the cells held are drawn.
func (r *Read) HoldsShown() bool { return r.p.Res.Settings.Holds }

// Write changes the board's state, on the game's goroutine.
type Write struct{ p *Plugin }

// Board writes the board's terrain.
func (w *Write) Board() *BoardWrite { return &w.p.board.write }

// Occupancy is who holds the cells, to take and let go of them.
func (w *Write) Occupancy() cell.Occupancy { return w.p.occupancy }

// Retell lays the cells of the roads of a level whose roads' cells lie over the ground's own
// anew with the storeys of the roads off the ground (grid.Mapped.Retell), each cell of the
// kind the level's geography lays its kind as: whoever crosses the board finds its way by
// them from the next step on.
func (w *Write) Retell(cells []mapfile.Cell, storeys []mapfile.Storey) error {
	p := w.p
	m := p.board.mapped
	if m == nil {
		return errors.New("board: the cells of a lattice are laid once")
	}
	kinds := map[uint8]cell.Kind{}
	for i := range cells {
		k := cells[i].Kind
		if _, ok := kinds[k]; ok {
			continue
		}
		name, ok := p.Res.Laid.Board[k]
		if !ok {
			return fmt.Errorf("board: the level's geography lays nothing of the map's kind %d", k)
		}
		if kinds[k], ok = p.kinds.Get(name); !ok {
			return fmt.Errorf("board: the map's kind %d is laid as %q, no kind of cell", k, name)
		}
	}
	// by cell, the map's kind it was of, -1 where none lay there
	n := m.CellCount()
	was := make([]int16, n)
	for c := range n {
		was[c] = -1
		if k, ok := m.KindOf(cell.ID(c)); ok {
			was[c] = int16(k)
		}
	}
	changed, err := m.Retell(cells, storeys)
	if err != nil {
		return err
	}
	for _, c := range changed {
		k, ok := m.KindOf(c)
		switch {
		case !ok && was[c] >= 0:
			p.board.cells.Set(c, cell.Kind{})
		case ok && int16(k) != was[c]:
			p.board.cells.Set(c, kinds[k])
		}
	}
	p.board.cells.TouchAll()
	return nil
}

// Seed sets the terrain applied when the Stage starts fresh.
func (w *Write) Seed(layout Layout) {
	if err := w.p.worldPlugin.InSection("the board's layout seeded", section.Spawn); err != nil {
		panic("board: " + err.Error())
	}
	w.p.seeded = &layout
}

// SetAtlas takes atlas as the board's looks for the board's renderer; a *Atlas's Close calls it,
// a foreign render.AtlasSource is given by hand. nil panics.
func (w *Write) SetAtlas(atlas render.AtlasSource) {
	p := w.p
	if atlas == nil {
		panic("board: SetAtlas needs the game's atlas of the cell kinds (board.Plugin.NewAtlas)")
	}
	p.atlas = atlas
	p.renderer.SetAtlas(atlas)
	p.renderer.Shade(nil)
	if ba, ok := atlas.(*Atlas); ok {
		p.renderer.Shade(ba.shaded)
	}
	line, holds := DefaultGridLine(p.board.Grid), float32(DefaultHoldWidth)
	if ba, ok := atlas.(*Atlas); ok {
		line, holds = ba.grid, ba.holds
	}
	p.Res.Render = p.renderer.State()
	p.Res.Render.ShowGridLines = p.Res.Settings.Grid
	p.Res.Render.GridLine = line.Color
	p.Res.Render.GridWidth = line.Width
	p.holdsView.Width(holds)
}

// ShowGrid draws the grid over the board, or not, as the Grid command switches it
// (Settings.Grid); shown from the start.
func (w *Write) ShowGrid(shown bool) {
	p := w.p
	p.Res.Settings.Grid = shown
	if p.Res.Render != nil {
		p.Res.Render.ShowGridLines = shown
	}
}

// ShowHolds shows the cells the occupancy holds, each an outline in its holder's colour, or
// hides them (Settings.Holds).
func (w *Write) ShowHolds(shown bool) {
	w.p.Res.Settings.Holds = shown
	w.p.holdsView.Show(shown)
}
