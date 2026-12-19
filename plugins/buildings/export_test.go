package buildings

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// FreeDoor is the key of the door of the building standing n-th in the sector.
var FreeDoor = freeDoor

// Swung is how far open the door of that key has swung, and whether one hangs.
func (p *Plugin) Swung(key uint64) (float32, bool) {
	turn, ok := p.turn[key]
	return turn, ok
}

// LeafWall is the wall the leaf of the door of that key is to a body, none of one shut.
func (p *Plugin) LeafWall(key uint64) (collide.FieldWall, bool) {
	w, ok := p.leaves.walls[key]
	return w.wall, ok
}

// DrawnTreads is how many steps the renderer lays before the door of the first model of the kind
// name standing, as it lays them on the board's heights.
func (p *Plugin) DrawnTreads(name string) int {
	heights := p.board.Read(0).Heights()
	for _, all := range p.built {
		for _, b := range all {
			spec := p.types.specs[b.Kind]
			if b.Kind != name || !spec.meshed() || !spec.hung.leaf {
				continue
			}
			at := p.stood(spec, spec.of(b.Row))
			foot := solidsOf(spec, at, heights.At, nil)[0].foot
			var laid *layout
			if l, ok := p.laidOut(spec, b.Row); ok {
				laid = &l
			}
			return p.steps(spec, at, foot, heights.At, laid).treads
		}
	}
	return 0
}

// TakeDown takes the building of the kind name standing as row down, its rooms hung on a
// lattice let go at the next step.
func (p *Plugin) TakeDown(name string, row Row) bool { return p.takeDown(name, row) }

// Standing are the buildings standing as the plugin keeps them, by sector in their order.
func (p *Plugin) Standing() map[int][]Stood {
	out := map[int][]Stood{}
	for k, all := range p.built {
		for _, b := range all {
			out[k] = append(out[k], p.types.entity(b))
		}
	}
	return out
}

// HungAt are the cells the rooms of each building standing hang at on a lattice, the buildings
// in the order of their sectors and of theirs.
func (p *Plugin) HungAt() [][]cell.ID {
	var out [][]cell.ID
	for _, k := range sortedKeys(p.built) {
		for _, b := range p.built[k] {
			out = append(out, b.hung)
		}
	}
	return out
}

// Walks is how many times the buildings' entities or their rooms' were walked.
func (p *Plugin) Walks() uint64 { return p.module.raise.walks }

// Entities is how many buildings standing and rooms hung on a lattice the ECS holds.
func (p *Plugin) Entities() (stood, hung int) {
	s := p.module.raise
	for s.stoods.All(); s.stoods.Next(); {
		stood += len(s.stoods.Cursor().IDs)
	}
	for s.hungs.All(); s.hungs.Next(); {
		hung += len(s.hungs.Cursor().IDs)
	}
	return stood, hung
}
