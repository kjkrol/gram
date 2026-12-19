package buildings

import (
	"slices"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/vision"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

var (
	_ goke.Module       = (*module)(nil)
	_ plugin.PostLoader = (*module)(nil)
)

type module struct {
	p      *Plugin
	ecs    *goke.ECS
	raise  *raiseSystem
	raised goke.Runnable
	doors  goke.Runnable
	step   clock.Block
	built  bool
}

func (m *module) RegSystems(ecs *goke.ECS) {
	if m.built {
		return
	}
	m.ecs = ecs
	m.raise = &raiseSystem{p: m.p}
	m.raised = ecs.RegSys(m.raise)
	m.doors = ecs.RegSys(&doors{p: m.p})
	m.step = m.simulate
	m.built = true
}

// PostLoad finds the buildings standing and the rooms they hang of the entities a game loaded.
func (m *module) PostLoad() goke.System {
	return goke.SystemFn{OnInit: func(*goke.SysInit) { m.raise.reindex() }}
}

// despawn takes the entity id out at the next step's end
func (m *module) despawn(id uid.UID64) { m.ecs.CmdBuf(m.raised).RemoveOne(id) }

// RunPlan carries out the players' settings at once and raises the buildings in the simulation.
func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	p := m.p
	p.opened.Drain(func(i command.Issued[OpenRooms]) { p.write.OpenRooms(i.Command.On) })
	p.openedBehind.Drain(func(i command.Issued[OpenRoomsBehind]) {
		p.write.OpenRoomsBehind(i.Command.On)
	})
	clock.Simulate(p.worldPlugin.Write().Clock(), ctx, d, m.step)
}

func (m *module) simulate(ctx goke.RunCtx, step time.Duration) {
	ctx.Run(m.raised, step)
	ctx.Run(m.doors, step)
}

func (m *module) SetupSystems() []goke.System { return nil }

// LoadComps lists, beside its own, what its kinds carry of plugins a world may lack: the light's
// and the sight's, so a game of none loads.
func (m *module) LoadComps() []goke.CompToken {
	return []goke.CompToken{goke.LoadComp[Stood](), goke.LoadComp[Hung](), goke.LoadComp[Leaf](),
		goke.LoadComp[hinge](), goke.LoadComp[laid](), goke.LoadComp[light.Shadow](),
		goke.LoadComp[light.Shelter](), goke.LoadComp[vision.Transparency]()}
}

// raiseSystem makes the entities of the buildings standing and of the rooms they hang, lets go of
// the rooms of the buildings taken down, hangs those stood in the Spawn section, lays the insides
// of the buildings of the sectors come to the close scale and takes down those of the sectors gone
// from it, and raises the buildings of the stretches unfolding
type raiseSystem struct {
	p *Plugin

	pieces *goke.Query
	piece  goke.Comp[world.PieceOf]
	on     goke.Comp[cell.On]
	laid   *goke.Query
	laidIn goke.Comp[laid]
	laidOn goke.OptComp[cell.On]

	// the buildings' entities and their rooms', walked only as they change (walks counts it)
	stoods     *goke.Query
	stood      goke.Comp[Stood]
	hungs      *goke.Query
	hung       goke.Comp[Hung]
	stoodMaker *goke.Factory
	made       goke.Comp[Stood]
	hungMaker  *goke.Factory
	madeHung   goke.Comp[Hung]
	walks      uint64
}

func (s *raiseSystem) Init(si *goke.SysInit) {
	s.pieces = si.NewQueryBuilder(&s.piece, &s.on).Build()
	s.laid = si.NewQueryBuilder(&s.laidIn).Optional(&s.laidOn).Build()
	s.stoods = si.NewQueryBuilder(&s.stood).Build()
	s.hungs = si.NewQueryBuilder(&s.hung).Build()
	s.stoodMaker = si.NewFactory(&s.made)
	s.hungMaker = si.NewFactory(&s.madeHung)
	s.unmade()
}

func (s *raiseSystem) Update(cb *goke.CmdBuf, _ time.Duration) {
	s.down(cb)
	s.p.hangPending()
	s.near(cb)
	s.p.raise()
}

// down lets go of the rooms of the buildings taken down: their wholes, the door with them, their
// landings, and the cells hung of them, the board counting the change to them and to those their
// doors opened onto
func (s *raiseSystem) down(cb *goke.CmdBuf) {
	p := s.p
	if len(p.Res.Down) == 0 {
		return
	}
	gone := map[uid.UID64]bool{}
	carrier := p.worldPlugin.Write().Carrier()
	for s.pieces.All(); s.pieces.Next(); {
		cur := s.pieces.Cursor()
		pieces := s.piece.Slice(cur)
		for i, on := range s.on.Slice(cur) {
			if slices.Contains(p.Res.Down, on.Cell) && !gone[pieces[i].Whole] {
				gone[pieces[i].Whole] = true
				carrier.PutFrom(pieces[i].Whole, world.Despawn{})
			}
		}
	}
	for s.laid.All(); s.laid.Next(); {
		cur := s.laid.Cursor()
		if ons := s.laidOn.Slice(cur); ons != nil {
			for i, on := range ons {
				if slices.Contains(p.Res.Down, on.Cell) {
					carrier.PutFrom(cur.IDs[i], world.Despawn{})
				}
			}
		}
	}
	s.walks++
	for s.hungs.All(); s.hungs.Next(); {
		cur := s.hungs.Cursor()
		for i, h := range s.hung.Slice(cur) {
			if slices.Contains(p.Res.Down, h.Cell) {
				cb.RemoveOne(cur.IDs[i])
			}
		}
	}
	if r, ok := p.roomed(); ok {
		var hung, onto []cell.ID
		for _, c := range p.Res.Down {
			if !r.Hung(c) {
				continue
			}
			hung = append(hung, c)
			for i := range r.Degree(c) {
				if n, ok := r.Toward(c, i); ok && !r.Hung(n) {
					onto = append(onto, n)
				}
			}
		}
		p.unporched(r, hung)
		r.Unhang(hung)
		w := p.board.Write().Board()
		for _, c := range append(onto, hung...) {
			w.Touch(c)
		}
	}
	p.Res.Down = p.Res.Down[:0]
}

// near lays the insides of the buildings of the sectors come to the close scale and takes down
// whatever was laid with the sectors gone from it, the doors' leaves and turns with them
func (s *raiseSystem) near(cb *goke.CmdBuf) {
	p := s.p
	if p.restored {
		p.restored = false
		return
	}
	near := p.worldPlugin.Read(0).CloseSectors()
	var gone []int32
	for k := range p.Res.Laid {
		if _, held := slices.BinarySearch(near, k); !held {
			gone = append(gone, int32(k))
		}
	}
	for _, k := range gone {
		delete(p.Res.Laid, int(k))
		p.unhinged(int(k))
		p.fences.dirty(int(k))
	}
	if len(gone) > 0 {
		for s.laid.All(); s.laid.Next(); {
			cur := s.laid.Cursor()
			for i, l := range s.laidIn.Slice(cur) {
				if slices.Contains(gone, l.Sector) {
					p.worldPlugin.Write().Despawn(cb, cur.IDs[i])
				}
			}
		}
	}
	var ground func(geom.Vec) float32
	for _, k := range near {
		if p.Res.Laid[k] {
			continue
		}
		if ground == nil {
			ground = p.boardGround()
		}
		p.Res.Laid[k] = true
		for _, b := range p.built[k] {
			p.layBuilding(b, k, ground)
		}
		p.fences.dirty(k)
	}
}
