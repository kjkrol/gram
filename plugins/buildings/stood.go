package buildings

import (
	"cmp"
	"slices"

	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/uid"
)

// a building standing as the plugin keeps it by sector, of its entity: its kind, its line and its
// order, its entity, none till the Stage's ECS is set up, and the cells its rooms hang at on a
// lattice, none where they hang none
type building struct {
	Kind  string
	Row   Row
	Order uint32
	id    uid.UID64
	hung  []cell.ID
	// one more than where its outline and its doors are kept (Resources.Rings), zero not yet
	ring uint32
}

// entity is the building b as its entity carries it
func (t *Types) entity(b building) Stood {
	r := b.Row
	return Stood{Floors: r.Floors, Mid: r.Mid, Size: r.Size, Door: r.Door, Turn: r.Turn,
		Order: b.Order, Kind: t.numbers[b.Kind], Ring: b.ring}
}

// keptRing has the outline and the doors of a building standing on its own kept with the game
func (p *Plugin) keptRing(b *building) {
	if b.ring == 0 && (len(b.Row.Ring) > 0 || len(b.Row.Doors) > 0) {
		p.Res.Rings = append(p.Res.Rings, b.Row.Ring)
		p.Res.Doors = append(p.Res.Doors, b.Row.Doors)
		b.ring = uint32(len(p.Res.Rings))
	}
}

// the names of the kinds of buildings by the numbers a game saved carries them by (Stood.Kind),
// saved beside the Resources
type kinds struct{ p *Plugin }

var _ plugin.Serializable = kinds{}

func (k kinds) Persisted() []any {
	k.p.saved = slices.Clone(k.p.types.names)
	return append(k.p.kept.Persisted(), &k.p.saved)
}

// sectorOf is the sector a building standing as row stands in, its middle's
func (p *Plugin) sectorOf(row Row) int {
	return p.worldPlugin.Read(0).SectorOf(row.Mid[0], row.Mid[1])
}

// indexed notes the building b standing in the sector k, its entity made where the Stage's ECS
// is set up, else as it is
func (p *Plugin) indexed(k int, b building) *building {
	if s := p.made(); s != nil {
		p.keptRing(&b)
		b.id = s.makeStood(p.types.entity(b))
	}
	p.built[k] = append(p.built[k], b)
	return &p.built[k][len(p.built[k])-1]
}

// hanging notes the rooms of the building b hung at cells, their entities made
func (p *Plugin) hanging(b *building, r grid.Roomed, cells []cell.ID, rooms []grid.Room) {
	b.hung = cells
	anchor, _ := r.Anchor(cells[0])
	p.made().makeHung(hungOfRooms(b.id, anchor, cells, rooms))
}

// made is the system making the buildings' entities, nil till the Stage's ECS is set up
func (p *Plugin) made() *raiseSystem {
	if p.module == nil {
		return nil
	}
	return p.module.raise
}

// makeStood makes the entity of the building s standing
func (s *raiseSystem) makeStood(st Stood) uid.UID64 {
	s.stoodMaker.Create(1)
	var id uid.UID64
	for s.stoodMaker.Next() {
		s.made.Slice(&s.stoodMaker.Cursor)[0] = st
		id = s.stoodMaker.IDs[0]
	}
	return id
}

// makeHung makes the entities of the rooms hung
func (s *raiseSystem) makeHung(rooms []Hung) {
	s.hungMaker.Create(len(rooms))
	n := 0
	for s.hungMaker.Next() {
		n += copy(s.madeHung.Slice(&s.hungMaker.Cursor), rooms[n:])
	}
}

// unmade makes the entities of the buildings stood before the Stage's ECS was set up, in the
// order of their sectors and of theirs
func (s *raiseSystem) unmade() {
	p := s.p
	for _, k := range sortedKeys(p.built) {
		for n := range p.built[k] {
			if b := &p.built[k][n]; b.id == 0 {
				p.keptRing(b)
				b.id = s.makeStood(p.types.entity(*b))
			}
		}
	}
}

// reindex finds the buildings standing and the rooms they hang of their entities, a game
// loaded: the buildings by sector in their order, their rooms hung anew at their cells and their
// outlines laid
func (s *raiseSystem) reindex() {
	p := s.p
	clear(p.built)
	p.order = 0
	s.walks++
	for s.stoods.All(); s.stoods.Next(); {
		cur := s.stoods.Cursor()
		stood := s.stood.Slice(cur)
		for i := range stood {
			st := &stood[i]
			// numbered as the game saved numbered its kinds, as this one does
			st.Kind = p.types.renumbered(p.saved, st.Kind)
			b := building{Kind: p.types.Name(st.Kind), Row: st.Row(), Order: st.Order,
				id: cur.IDs[i], ring: st.Ring}
			if k := int(st.Ring); k > 0 && k <= len(p.Res.Rings) {
				b.Row.Ring, b.Row.Doors = p.Res.Rings[k-1], p.Res.Doors[k-1]
			}
			k := p.sectorOf(b.Row)
			p.built[k] = append(p.built[k], b)
			p.order = max(p.order, st.Order+1)
		}
	}
	for _, all := range p.built {
		slices.SortFunc(all, func(a, b building) int { return cmp.Compare(a.Order, b.Order) })
	}
	rooms := map[uid.UID64][]Hung{}
	for s.hungs.All(); s.hungs.Next(); {
		for _, h := range s.hung.Slice(s.hungs.Cursor()) {
			rooms[h.Building] = append(rooms[h.Building], h)
		}
	}
	p.rehang(rooms)
	p.outlined()
	p.solids.stale, p.cage.stale, p.fences.stale = true, true, true
}
