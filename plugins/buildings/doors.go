package buildings

import (
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// a door's place in its house and how it hangs: the room's cell it opens off by which of its
// links, the jamb its leaf hangs on at its floor, the way the leaf runs shut and the way it opens,
// how wide and tall it is, how many seconds it swings, how far open it has swung, 0 shut to 1,
// and whether nobody passes it, as it is under half open
type hinge struct {
	Cell  cell.ID
	Way   uint8
	Jamb  geom.Vec
	Run   geom.Vec
	Out   geom.Vec
	Floor float32
	Wide  float32
	Tall  float32
	Swing float32
	Turn  float32
	Shut  bool
}

// hinged hangs the door of a building of the kind, its middle at on its wall's outer face over
// floor and out the way out of it: opening out before its wall, or off the wall's inner face
// into its room where the kind's doors swing inward
func (s Spec) hinged(at, out geom.Vec, floor, wide, tall float32) hinge {
	if !s.Inward {
		return hingeOf(at, out, floor, wide, tall)
	}
	return hingeOf(at.Sub(scaled(out, s.wall())), scaled(out, -1), floor, wide, tall)
}

// hingeOf hangs a door wide by tall, its middle at over floor, opening the way out
func hingeOf(at, out geom.Vec, floor, wide, tall float32) hinge {
	run := geom.NewVec(out.Y, -out.X)
	return hinge{
		Jamb:  at.Sub(scaled(run, wide/2)).Add(scaled(out, leafOff*wide)),
		Run:   run,
		Out:   out,
		Floor: floor,
		Wide:  wide,
		Tall:  tall,
	}
}

// swung is the way the leaf runs off its jamb as far open as it has swung
func (h *hinge) swung() geom.Vec { return swungBy(h.Run, h.Out, h.Turn) }

// swungBy is the way a leaf running run shut and opening the way out runs turn open, a quarter
// turn at 1
func swungBy(run, out geom.Vec, turn float32) geom.Vec {
	sin, cos := f32.Sincos(turn * math.Pi / 2)
	return scaled(run, cos).Add(scaled(out, sin))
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
	s.hung = si.NewQueryBuilder(&s.leaf, &s.hinge, &s.joint, &s.piece).
		With(s.p.shown.Pace()).Build()
	s.floors = si.NewQueryBuilder(&s.on, &s.floor).Build()
	s.rooms = si.NewQueryBuilder(&s.roof).With(goke.Include[interiors.Room]()).Build()
	s.turned, s.houses = map[cell.ID]hinge{}, map[uid.UID64]hinge{}
}

func (s *doors) Update(_ *goke.CmdBuf, d time.Duration) {
	p := s.p
	clear(p.swinging)
	clear(s.turned)
	clear(s.houses)
	for s.hung.Paced(d); s.hung.Next(); {
		cur := s.hung.Cursor()
		leaves, hinges := s.leaf.Slice(cur), s.hinge.Slice(cur)
		joints, pieces := s.joint.Slice(cur), s.piece.Slice(cur)
		took := float32(s.hung.Dt().Seconds())
		for i := range hinges {
			h := &hinges[i]
			step := took / h.Swing
			if leaves[i].Shut || joints[i].Barred {
				h.Turn = max(h.Turn-step, 0)
			} else {
				h.Turn = min(h.Turn+step, 1)
			}
			if was, known := p.turn[h.Cell]; !known || was != h.Turn {
				p.turn[h.Cell] = h.Turn
				p.leaves.hang(h)
			}
			if h.Turn > 0 && h.Turn < 1 {
				p.swinging[h.Cell] = h.Turn
			}
			if shut := h.Turn < 0.5; shut != h.Shut {
				h.Shut = shut
				s.turned[h.Cell], s.houses[pieces[i].Whole] = *h, *h
			}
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
