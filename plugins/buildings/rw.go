package buildings

import (
	"errors"
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Write changes the buildings standing, on the game's goroutine.
type Write struct{ p *Plugin }

// Write changes the buildings standing, on the game's goroutine.
func (p *Plugin) Write() *Write { return &p.write }

// Spawn stands every building a level's file has, a line `{kind: <a kind of building>,
// mid: [x, y], size: [length, width], turn: degrees, floors: n, door: [x, y]}`: drawn from then
// on, an entity where its settlement's sector unfolds; one with a door stands its room too. On
// a board of a map's own cells a line `{kind: <a kind of building>, footprints: <tag>}` stands
// the map's buildings tagged building=<tag> as that kind, one with an entrance by its door.
func (w *Write) Spawn(level *board.Level) error {
	type told struct {
		name, at string
		row      Row
	}
	var all []told
	if err := board.Each(level, func(name string, row Row, at string) error {
		if row.Footprints == "" {
			all = append(all, told{name, at, row})
			return nil
		}
		rows, err := w.p.footprints(row.Footprints)
		for _, r := range rows {
			all = append(all, told{name, at, r})
		}
		return err
	}); err != nil {
		return err
	}
	// every outline first: a house's windows are left out of the walls it shares with another
	for _, t := range all {
		w.p.outline(w.p.types.Named(t.name).of(t.row))
	}
	ground := level.Heights()
	if m, ok := grid.MappedOf(w.p.board.Read(0).Board().Grid); ok && ground == nil {
		// a map's own heights, a level over its cells keeping none
		if file := m.File(); file != nil && file.Grounded() {
			ground = func(p geom.Vec) float32 { return file.HeightAt(p.X, p.Y) }
		}
	}
	for _, t := range all {
		if err := w.stand(t.name, t.row, ground, true); err != nil {
			return fmt.Errorf("%s: a %s at %v: %w", t.at, t.name, t.row.Mid, err)
		}
	}
	return nil
}

// footprints are the buildings the board's map tags building=tag, a row each
func (p *Plugin) footprints(tag string) ([]Row, error) {
	m, ok := grid.MappedOf(p.board.Read(0).Board().Grid)
	if !ok || m.File() == nil {
		return nil, errors.New("buildings: footprints of a board of no map's own cells")
	}
	file := m.File()
	features, err := file.Within(
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(file.Width, file.Height)), 0)
	if err != nil {
		return nil, err
	}
	var rows []Row
	for _, f := range mapfile.Footprints(features) {
		if f.Tag != tag {
			continue
		}
		row := Row{
			Mid:    [2]float32{f.Mid.X, f.Mid.Y},
			Size:   [2]float32{f.Size.X, f.Size.Y},
			Turn:   f.Turn,
			Floors: f.Levels,
		}
		// a door the map's cell is met across alone: one of too many onto one cell is none
		if c, ok := m.CellAt(f.Mid); f.Wide > 0 && ok && m.Walled(c) && m.Degree(c) > 0 {
			row.Door = [2]float32{f.Door.X, f.Door.Y}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Stand stands a building of the kind named name as row says, as a line of a level's file does;
// one with a door, in the Spawn section, on the ground its level's file seeds (Spawn) or the
// board's heights.
func (w *Write) Stand(name string, row Row) {
	var ground func(geom.Vec) float32
	if heights := w.p.board.Read(0).Heights(); heights != nil {
		ground = heights.At
	}
	if err := w.stand(name, row, ground, false); err != nil {
		panic(fmt.Sprintf("buildings: a %s at %v: %v", name, row.Mid, err))
	}
}

// outlined: its outline lies already
func (w *Write) stand(name string, row Row, ground func(geom.Vec) float32,
	outlined bool) error {
	p := w.p
	spec := p.types.Named(name)
	if row.Door != [2]float32{} {
		if ground == nil {
			return fmt.Errorf("a building with a door stands on the ground's heights, none yet")
		}
		h, err := p.houseOf(spec, row, ground)
		if err != nil {
			return err
		}
		p.lay(name, h, ground)
	}
	b := spec.of(row)
	k := p.worldPlugin.Read(0).SectorOf(b.mid.X, b.mid.Y)
	p.Res.Stood[k] = append(p.Res.Stood[k], Stood{Kind: name, Row: row})
	if !outlined {
		p.outline(b)
	}
	p.solids.stale, p.cage.stale = true, true
	return nil
}

// OpenRooms has a house a unit stands in open round its room before a camera of the tactical
// view, loose or centred on a unit, or stand whole there (Settings.Shut).
func (w *Write) OpenRooms(on bool) { w.p.Res.Settings.Shut = !on }

// OpenRoomsBehind has a house a unit stands in open round its room before a camera behind a unit,
// or stand whole there (Settings.ShutBehind).
func (w *Write) OpenRoomsBehind(on bool) { w.p.Res.Settings.ShutBehind = !on }
