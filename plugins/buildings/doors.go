package buildings

import (
	"math"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/vision"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/uid"
)

// a door's place in its house and how it hangs: the room's cell it opens off by which of its
// links, the jamb its leaf hangs on at its floor, the way the leaf runs shut and the way it opens,
// how wide and tall it is, how many seconds it swings, how far open it has swung, 0 shut to 1,
// and whether nobody passes it, as it is under half open
type hinge struct {
	// Key is the door's own among the doors: its room's cell, or freeDoor of a door with no
	// room on the board
	Key   uint64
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

// a model's door standing with its building: the middle of its threshold with the way out, the
// jamb its leaf hangs on with the way the leaf runs shut, its floor, and its key among the
// doors
type hungRow struct {
	At, Out   geom.Vec
	Jamb, Run geom.Vec
	Floor     float32
	Key       uint64
	// where it joins what lies before it, how high and the way out there: its threshold, or
	// the foot of its steps
	Before, Toward geom.Vec
	Ground         float32
	// of one standing with its building's rooms on the board: the cell of the room it opens
	// from by which of its links, and the middle of its box, its own place; zero, its box lies
	// about the place it is spawned at
	Cell cell.ID
	Way  uint8
	Mid  geom.Vec
}

// freeDoor is the key of the door of the building standing n-th in the sector, one with no
// room on the board
func freeDoor(sector, n int) uint64 { return 1<<63 | uint64(sector)<<24 | uint64(n) }

// hungOf defines the kind of the door of a building of the kind name standing as a model: a
// part of its settlement beside its building, going as the building goes
func (t *Types) hungOf(name string, spec Spec) {
	w := t.p.worldPlugin
	door := spec.hung
	socket := w.Write().Outlines().SocketNamed(Door)
	reach := t.p.reachOf(spec)
	own := kind.Spec{
		// two doors either side of it: whoever comes up to it and whoever its leaf has pushed
		comp.Load(func(r hungRow) world.Position {
			return world.Position{AABB: plane.NewAABB(r.Mid.Sub(geom.NewVec(2*door.wide,
				2*door.wide)), 4*door.wide, 4*door.wide)}
		}),
		comp.Const(world.Velocity{}),
		comp.Load(func(r hungRow) world.Z {
			return world.Z{Altitude: r.Floor, Height: door.tall}
		}),
		comp.Load(func(r hungRow) world.Socket {
			return world.Socket{
				Socket: outline.Socket{
					At:     r.Before,
					Way:    r.Toward,
					Height: r.Ground,
					Width:  door.wide,
					Reach:  reach,
					Kind:   socket,
				},
				Step: spec.Step,
			}
		}),
		comp.Const(Leaf{Shut: spec.Shut}),
		comp.Load(func(r hungRow) hinge {
			h := hinge{
				Key:   r.Key,
				Cell:  r.Cell,
				Way:   r.Way,
				Jamb:  r.Jamb,
				Run:   r.Run,
				Out:   r.Out,
				Floor: r.Floor,
				Wide:  door.wide,
				Tall:  door.tall,
				Swing: spec.swing(),
				Shut:  spec.Shut,
			}
			if spec.Inward {
				h.Out = scaled(r.Out, -1)
			}
			if !spec.Shut {
				h.Turn = 1
			}
			return h
		}),
		comp.Const(light.Shadow{Cast: light.NoShadow}),
		comp.Const(vision.Transparency{Value: 1}),
		comp.Const(world.Fixed{}),
		comp.Const(world.Unseen{}),
	}
	kind.Define[hungRow](w.Kinds(), doorName(name),
		playing(append(own, spec.Doorway...), w.Roles().Named(BuildingRole)))
}

// playing is spec playing role beside the roles it plays
func playing(spec kind.Spec, role *ceremony.Part) kind.Spec {
	out := make(kind.Spec, 0, len(spec)+1)
	plays := []*ceremony.Part{role}
	for _, c := range spec {
		if p, ok := c.(ceremony.Played); ok {
			plays = append(plays, p.Parts()...)
			continue
		}
		out = append(out, c)
	}
	return append(out, ceremony.Plays(plays...))
}

// hungAt is the door of the building b of spec, a model, standing n-th in the sector with its
// foot at foot, joined at the foot of its steps steps
func (s Spec) hungAt(b standing, foot float32, steps flight, sector, n int) hungRow {
	d := s.hung
	return hungRow{
		At:     b.placed(d.at),
		Out:    b.turned(d.out),
		Jamb:   b.placed(d.jamb),
		Run:    b.turned(d.run),
		Floor:  foot + d.floor,
		Key:    freeDoor(sector, n),
		Before: steps.foot,
		Toward: steps.way,
		Ground: steps.ground,
	}
}

// reachOf is how far before its door a building of spec is joined to what lies there
func (p *Plugin) reachOf(spec Spec) float32 {
	if spec.Reach > 0 {
		return spec.Reach
	}
	return p.board.Read(0).Board().Grid.CellSpan() / 2
}

// hangs every door as its Leaf and its socket say: shut, its room's cell no longer leads out by
// it and its room's shelter is open by it no more
type doors struct {
	p *Plugin

	hung   *goke.Query
	leaf   goke.Comp[Leaf]
	hinge  goke.Comp[hinge]
	joint  goke.Comp[world.Joint]
	piece  goke.OptComp[world.PieceOf]
	floors *goke.Query
	on     goke.Comp[cell.On]
	floor  goke.Comp[cell.Floor]
	rooms  *goke.Query
	roof   goke.Comp[light.Shelter]

	turned map[cell.ID]hinge
	houses map[uid.UID64]hinge
}

func (s *doors) Init(si *goke.SysInit) {
	s.hung = si.NewQueryBuilder(&s.leaf, &s.hinge, &s.joint).Optional(&s.piece).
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
			if was, known := p.turn[h.Key]; !known || was != h.Turn {
				p.turn[h.Key] = h.Turn
				p.turns++
				p.leaves.hang(h)
			}
			if h.Turn > 0 && h.Turn < 1 {
				p.swinging[h.Key] = h.Turn
			}
			if shut := h.Turn < 0.5; shut != h.Shut {
				h.Shut = shut
				// a door with no room on the board leads nowhere and lets no light in
				if pieces != nil {
					s.turned[h.Cell], s.houses[pieces[i].Whole] = *h, *h
				}
			}
		}
	}
	if len(s.turned) == 0 {
		return
	}
	board := p.board.Write().Board()
	for s.floors.All(); s.floors.Next(); {
		cur := s.floors.Cursor()
		floors := s.floor.Slice(cur)
		for i, on := range s.on.Slice(cur) {
			h, ok := s.turned[on.Cell]
			// the room its door opens from, on the storey of the house's ground floor
			if f := &floors[i]; ok && f.Standing && f.Door.Width > 0 {
				f.Links &^= 1 << h.Way
				if !h.Shut {
					f.Links |= 1 << h.Way
				}
				// turned in place: the board gathers it anew
				board.Touch(on.Cell)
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
			if p.light != nil {
				p.light.Write().Reshelter()
			}
		}
	}
}

// unhinged lets go of how the doors laid with the rooms of the sector k hang: their turns and
// their leaves, which go with them
func (p *Plugin) unhinged(k int) {
	ground := p.boardGround()
	for _, b := range p.built[k] {
		spec := p.types.specs[b.Kind]
		var key uint64
		switch l, ok := p.laidOut(spec, b.Row); {
		case b.Row.Door != [2]float32{}:
			h, err := p.houseOf(spec, b.Row, ground)
			if err != nil {
				continue
			}
			key = uint64(h.door)
		case ok:
			key = uint64(l.door)
		default:
			continue
		}
		delete(p.turn, key)
		delete(p.swinging, key)
		p.leaves.drop(key)
		p.turns++
	}
}
