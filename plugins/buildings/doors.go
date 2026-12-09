package buildings

import (
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// a door's place in its house and how it was last hung: the room's cell it opens off by which
// of its links, how tall it is, and whether it is shut there
type hinge struct {
	Cell cell.ID
	Way  uint8
	Tall float32
	Shut bool
}

// hangs every door as its Leaf and its socket say: shut, its room's cell no longer leads out by
// it and its room's shelter is open by it no more
type doors struct {
	p *Plugin

	hung   *goke.Query
	leaf   goke.Comp[Leaf]
	hinge  goke.Comp[hinge]
	joint  goke.Comp[world.Joint]
	piece  goke.Comp[world.PieceOf]
	floors *goke.Query
	on     goke.Comp[cell.On]
	floor  goke.Comp[cell.Floor]
	rooms  *goke.Query
	roof   goke.Comp[light.Shelter]

	turned map[cell.ID]hinge
	houses map[uid.UID64]hinge
}

func (s *doors) Init(si *goke.SysInit) {
	s.hung = si.NewQueryBuilder(&s.leaf, &s.hinge, &s.joint, &s.piece).Build()
	s.floors = si.NewQueryBuilder(&s.on, &s.floor).Build()
	s.rooms = si.NewQueryBuilder(&s.roof).With(goke.Include[interiors.Room]()).Build()
	s.turned, s.houses = map[cell.ID]hinge{}, map[uid.UID64]hinge{}
}

func (s *doors) Update(*goke.CmdBuf, time.Duration) {
	p := s.p
	clear(s.turned)
	clear(s.houses)
	for s.hung.All(); s.hung.Next(); {
		cur := s.hung.Cursor()
		leaves, hinges := s.leaf.Slice(cur), s.hinge.Slice(cur)
		joints, pieces := s.joint.Slice(cur), s.piece.Slice(cur)
		for i := range hinges {
			h := &hinges[i]
			shut := leaves[i].Shut || joints[i].Barred
			if was, known := p.shut[h.Cell]; !known || was != shut {
				p.shut[h.Cell] = shut
			}
			if shut == h.Shut {
				continue
			}
			h.Shut = shut
			s.turned[h.Cell], s.houses[pieces[i].Whole] = *h, *h
		}
	}
	if len(s.turned) == 0 {
		return
	}
	for s.floors.All(); s.floors.Next(); {
		cur := s.floors.Cursor()
		floors := s.floor.Slice(cur)
		for i, on := range s.on.Slice(cur) {
			h, ok := s.turned[on.Cell]
			if f := &floors[i]; ok && f.Standing && f.Storey == RoomStorey {
				f.Links &^= 1 << h.Way
				if !h.Shut {
					f.Links |= 1 << h.Way
				}
			}
		}
	}
	for s.rooms.All(); s.rooms.Next(); {
		cur := s.rooms.Cursor()
		roofs := s.roof.Slice(cur)
		for i, id := range cur.IDs {
			h, ok := s.houses[id]
			if !ok || roofs[i].Open == 0 {
				continue
			}
			// its door is the first of its openings (openings)
			door := &roofs[i].Openings[0]
			door.Top = door.Bottom
			if !h.Shut {
				door.Top = door.Bottom + h.Tall
			}
		}
	}
}
