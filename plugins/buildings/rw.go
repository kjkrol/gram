package buildings

import (
	"errors"
	"fmt"
	"log"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugin/section"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Write changes the buildings standing, on the game's goroutine.
type Write struct{ p *Plugin }

// Write changes the buildings standing, on the game's goroutine.
func (p *Plugin) Write() *Write { return &p.write }

// Spawn stands every building a level's file has, a line `{kind: <a kind of building>,
// mid: [x, y], size: [length, width], turn: degrees, floors: n, door: [x, y]}`: drawn from then
// on, an entity where its settlement's sector unfolds (Raise), its room, a model's the rooms of
// its plan, laid where its sector is at the close scale. On a board of a map's own cells a line
// `{kind: <a kind of building>, footprints: <tag>}` stands the map's buildings tagged
// building=<tag> as that kind, one with an entrance by its door, a model turned to open its own
// there.
func (w *Write) Spawn(level *board.Level) error {
	type told struct {
		name, at string
		row      Row
	}
	var all []told
	// the map's footprints, worked out once whatever number of kinds stand on them
	var fps []mapfile.Footprint
	if err := board.Each(level, func(name string, row Row, at string) error {
		if row.Footprints == "" {
			all = append(all, told{name, at, boxed(row)})
			return nil
		}
		if fps == nil {
			var err error
			if fps, err = w.p.mapFootprints(); err != nil {
				return err
			}
		}
		rows, err := w.p.footprints(w.p.types.Named(name), row.Footprints, fps)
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
	if ground == nil {
		// a map's own heights, a level over its cells keeping none
		ground = w.p.mapGround()
	}
	for _, t := range all {
		if err := w.stand(t.name, t.row, ground, true); err != nil {
			return fmt.Errorf("%s: a %s at %v: %w", t.at, t.name, t.row.Mid, err)
		}
	}
	return nil
}

// mapFootprints are the buildings of the board's map, its own cells'
func (p *Plugin) mapFootprints() ([]mapfile.Footprint, error) {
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
	return mapfile.Footprints(features), nil
}

// footprints are the buildings of fps the board's map tags building=tag, a row each, standing
// as spec: a model turned to open its door at the map's entrance
func (p *Plugin) footprints(spec Spec, tag string, fps []mapfile.Footprint) ([]Row, error) {
	m, ok := grid.MappedOf(p.board.Read(0).Board().Grid)
	if !ok {
		return nil, errors.New("buildings: footprints of a board of no map's own cells")
	}
	var rows []Row
	for _, f := range fps {
		if f.Tag != tag {
			continue
		}
		row := Row{
			Mid:    [2]float32{f.Mid.X, f.Mid.Y},
			Size:   [2]float32{f.Size.X, f.Size.Y},
			Turn:   f.Turn,
			Floors: f.Levels,
		}
		if spec.kitted() {
			for _, c := range f.Ring {
				row.Ring = append(row.Ring, [2]float32{c.X, c.Y})
			}
			for _, d := range f.Doors {
				row.Doors = append(row.Doors, [2]float32{d.X, d.Y})
			}
			if f.Ring == nil && f.Wide > 0 {
				row.Doors = [][2]float32{{f.Door.X, f.Door.Y}}
			}
			rows = append(rows, row)
			continue
		}
		if spec.hung.leaf {
			// its door is its plan's
			door := spec.plan.Doors[spec.hung.index]
			row.Turn = f.Facing([2]float32{(door.Min[0] + door.Max[0]) / 2,
				(door.Min[1] + door.Max[1]) / 2})
			rows = append(rows, row)
			continue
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
// one with a door or a model's rooms, in the Spawn section, on the ground its level's file seeds
// (Spawn) or the board's heights, its rooms laid at once where its sector is at the close scale.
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
	if spec.kitted() {
		// assembled, it is seen from outside
		row.Door = [2]float32{}
		row = boxed(row)
	}
	if row.Door != [2]float32{} {
		if ground == nil {
			return fmt.Errorf("a building with a door stands on the ground's heights, none yet")
		}
		if _, err := p.houseOf(spec, row, ground); err != nil {
			return err
		}
	}
	// a line of a level's file tells its footprints, never a building standing
	row.Footprints = ""
	stood := building{Kind: name, Row: row, Order: p.order}
	var hung []cell.ID
	var rooms []grid.Room
	hangs := p.hangs(spec, row)
	switch {
	case hangs && spec.unhung != nil:
		return spec.unhung
	case hangs && (p.made() == nil ||
		p.worldPlugin.InSection("rooms hung", section.Spawn) == nil):
		// hung at the first step, on the ground the board draws and walks
		p.Res.Hanging = append(p.Res.Hanging, stood.Order)
	case hangs:
		var err error
		if hung, rooms, err = p.hangRooms(spec, row, ground); err != nil {
			return err
		}
	}
	p.order++
	b := spec.of(row)
	k := p.sectorOf(row)
	at := p.indexed(k, stood)
	if r, ok := p.roomed(); ok && len(hung) > 0 {
		p.hanging(at, r, hung, rooms)
	}
	if !outlined {
		p.outline(b)
	}
	if p.Res.Laid[k] {
		p.layBuilding(stood, k, p.boardGround())
	}
	p.solids.stale, p.cage.stale, p.fences.stale = true, true, true
	return nil
}

// boxed is row with the box round its outline for its middle and its size, where it tells an
// outline and no size
func boxed(row Row) Row {
	if len(row.Ring) < 3 || row.Size != [2]float32{} {
		return row
	}
	sin, cos := f32.Sincos(row.Turn * math.Pi / 180)
	lo, hi := [2]float32{f32.Inf(1), f32.Inf(1)}, [2]float32{f32.Inf(-1), f32.Inf(-1)}
	for _, c := range row.Ring {
		u, v := c[0]*cos+c[1]*sin, -c[0]*sin+c[1]*cos
		lo, hi = [2]float32{min(lo[0], u), min(lo[1], v)}, [2]float32{max(hi[0], u), max(hi[1], v)}
	}
	u, v := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
	row.Mid = [2]float32{u*cos - v*sin, u*sin + v*cos}
	row.Size = [2]float32{hi[0] - lo[0], hi[1] - lo[1]}
	return row
}

// hangRooms hangs the rooms of the ground floor of a building, a model of spec standing as row,
// on the board's lattice, a porch before its door where the ground ground gives lays steps
// there: the cells and the rooms hung, none where its plan lies on them no way the board takes
func (p *Plugin) hangRooms(spec Spec, row Row, ground func(geom.Vec) float32) ([]cell.ID,
	[]grid.Room, error) {
	hung, rooms, err := p.hang(spec, row, ground)
	if err != nil {
		return nil, nil, err
	}
	if _, ok := p.laidOut(spec, row); ok {
		return hung, rooms, nil
	}
	if r, roomed := p.roomed(); roomed && len(hung) > 0 {
		p.unporched(r, hung)
		r.Unhang(hung)
		p.touchHung(r, hung)
	}
	return nil, nil, nil
}

// boardGround is the ground the board has, level where it has none
func (p *Plugin) boardGround() func(geom.Vec) float32 {
	if heights := p.board.Read(0).Heights(); heights != nil {
		return heights.At
	}
	return func(geom.Vec) float32 { return 0 }
}

// layBuilding lays the rooms of the building b standing in the sector, on the ground ground
// gives: a house's room, a model's rooms its plan lays out on the board
func (p *Plugin) layBuilding(b building, sector int, ground func(geom.Vec) float32) {
	spec := p.types.specs[b.Kind]
	if b.Row.Door != [2]float32{} {
		if h, err := p.houseOf(spec, b.Row, ground); err == nil {
			p.lay(b.Kind, h, ground, sector)
		}
		return
	}
	if l, ok := p.laidOut(spec, b.Row); ok {
		p.layModel(b.Kind, spec, l, ground, sector)
	}
}

// hangPending hangs the rooms of the buildings stood in the Spawn section that hang them on
// the board's lattice, on the ground the board has now
func (p *Plugin) hangPending() {
	if len(p.Res.Hanging) == 0 {
		return
	}
	defer func() {
		p.Res.Hanging = p.Res.Hanging[:0]
		p.solids.stale, p.cage.stale, p.fences.stale = true, true, true
	}()
	r, ok := p.roomed()
	if !ok {
		return
	}
	var ground func(geom.Vec) float32
	if heights := p.board.Read(0).Heights(); heights != nil {
		ground = heights.At
	}
	// where each building waiting stands, by its order
	waiting := map[uint32][2]int{}
	for k, all := range p.built {
		for n, b := range all {
			if b.hung == nil {
				waiting[b.Order] = [2]int{k, n}
			}
		}
	}
	type hanging struct {
		at   [2]int
		spec Spec
		row  Row
		kind string
	}
	var all []hanging
	var houses [][]grid.Room
	for _, order := range p.Res.Hanging {
		at, ok := waiting[order]
		if !ok {
			continue
		}
		delete(waiting, order)
		b := p.built[at[0]][at[1]]
		spec := p.types.Named(b.Kind)
		rooms, ok := p.hungRooms(spec, b.Row, ground)
		if !ok {
			continue
		}
		if err := fitsHung(rooms); err != nil {
			log.Printf("buildings: a %s at %v hangs no rooms: %v", b.Kind, b.Row.Mid, err)
			continue
		}
		all = append(all, hanging{at: at, spec: spec, row: b.Row, kind: b.Kind})
		houses = append(houses, rooms)
	}
	// every house hung at once: one at a time, each copied the whole table of rooms hung
	cells, errs := r.HangAll(houses, nil)
	var refused []cell.ID
	for i, h := range all {
		if errs[i] != nil {
			log.Printf("buildings: a %s at %v hangs no rooms: %v", h.kind, h.row.Mid, errs[i])
			continue
		}
		p.touchHung(r, cells[i])
		p.porched(r, cells[i])
		if _, ok := p.laidOut(h.spec, h.row); !ok {
			refused = append(refused, cells[i]...)
			continue
		}
		b := &p.built[h.at[0]][h.at[1]]
		p.hanging(b, r, cells[i], houses[i])
		if p.Res.Laid[h.at[0]] {
			p.layBuilding(*b, h.at[0], p.boardGround())
		}
	}
	if len(refused) > 0 {
		p.unporched(r, refused)
		r.Unhang(refused)
		p.touchHung(r, refused)
	}
}

// takeDown takes the building of the kind name standing as row down, the first so standing:
// its entity, its rooms laid and those hung on a lattice let go at the next step; false where
// none stands so
func (p *Plugin) takeDown(name string, row Row) bool {
	for _, k := range sortedKeys(p.built) {
		for n, b := range p.built[k] {
			if b.Kind != name || !b.Row.same(row) {
				continue
			}
			if p.Res.Laid[k] && len(b.hung) == 0 {
				// its rooms laid on the board's own cells go with it, their cells as they stand
				if l, ok := p.laidOut(p.types.specs[b.Kind], b.Row); ok {
					for _, room := range l.rooms {
						p.Res.Down = append(p.Res.Down, room.cells...)
					}
				}
			}
			p.built[k] = slices.Delete(p.built[k], n, n+1)
			p.Res.Down = append(p.Res.Down, b.hung...)
			if b.id != 0 {
				p.module.despawn(b.id)
			}
			p.outlined()
			p.solids.stale, p.cage.stale, p.fences.stale = true, true, true
			return true
		}
	}
	return false
}

// OpenRooms has a house a unit stands in open round its room before a camera of the tactical
// view, loose or centred on a unit, or stand whole there (Settings.Shut).
func (w *Write) OpenRooms(on bool) { w.p.Res.Settings.Shut = !on }

// OpenRoomsBehind has a house a unit stands in open round its room before a camera behind a unit,
// or stand whole there (Settings.ShutBehind).
func (w *Write) OpenRoomsBehind(on bool) { w.p.Res.Settings.ShutBehind = !on }
