package bridges

import (
	"time"

	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

var _ goke.Module = (*module)(nil)

type module struct {
	p           *Plugin
	hands, done goke.Runnable
	storeys     goke.Runnable
	step        clock.Block // bound once, so a tick allocates no method value
	built       bool
}

func newModule(p *Plugin) *module {
	m := &module{p: p}
	m.step = m.simulate
	return m
}

func (m *module) RegSystems(ecs *goke.ECS) {
	if m.built {
		return
	}
	m.hands = ecs.RegSys(handSystem{m.p})
	m.done = ecs.RegSys(buildSystem{m.p})
	m.storeys = ecs.RegSys(&storeySystem{p: m.p})
	m.built = true
}

func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	ctx.Run(m.hands, d)
	clock.Simulate(m.p.worldPlugin.Write().Clock(), ctx, d, m.step)
}

func (m *module) simulate(ctx goke.RunCtx, step time.Duration) {
	ctx.Run(m.done, step)
	ctx.Run(m.storeys, step)
}

func (m *module) SetupSystems() []goke.System { return nil }

func (m *module) LoadComps() []goke.CompToken { return nil }

type handSystem struct{ p *Plugin }

func (handSystem) Init(*goke.SysInit) {}

func (s handSystem) Update(*goke.CmdBuf, time.Duration) { s.p.carryOut() }

type buildSystem struct{ p *Plugin }

func (buildSystem) Init(*goke.SysInit) {}

func (s buildSystem) Update(*goke.CmdBuf, time.Duration) {
	res := &s.p.Res
	for _, o := range res.Orders {
		s.p.build(o)
	}
	res.Orders = res.Orders[:0]
}

// storeySystem keeps the wholes standing for a map's decks as its grid tells its storeys: once
// they are laid anew, a whole of pieces told no more goes and a complex with none gets one
type storeySystem struct {
	p      *Plugin
	query  *goke.Query
	floor  goke.Comp[cell.Floor]
	on     goke.Comp[cell.On]
	piece  goke.Comp[world.PieceOf]
	retold uint64
}

func (s *storeySystem) Init(si *goke.SysInit) {
	s.query = si.NewQueryBuilder(&s.floor, &s.on, &s.piece).Build()
}

func (s *storeySystem) Update(cb *goke.CmdBuf, _ time.Duration) {
	p := s.p
	g := p.board.Read(0).Board().Grid
	m, ok := grid.MappedOf(g)
	if !ok || p.Res.Storeys == "" || m.Retold() == s.retold {
		return
	}
	s.retold = m.Retold()
	standing := map[uid.UID64][]board.StoreyKey{}
	for s.query.All(); s.query.Next(); {
		cur := s.query.Cursor()
		floors, ons, pieces := s.floor.Slice(cur), s.on.Slice(cur), s.piece.Slice(cur)
		for i, f := range floors {
			// a room's floor, dug or standing, is no deck: a tunnel's, a house's
			if f.Room() {
				continue
			}
			whole := pieces[i].Whole
			standing[whole] = append(standing[whole], board.StoreyKey{Cell: ons[i].Cell,
				Storey: f.Storey, Links: f.Links, Height: f.Height, Width: f.Width})
		}
	}
	gone, fresh := board.Relaid(standing, board.Complexes(decked(board.StoreyPieces(g))))
	for _, whole := range gone {
		p.worldPlugin.Write().Despawn(cb, whole)
	}
	t := p.types.Named(p.Res.Storeys)
	for _, complex := range fresh {
		whole, parts := complexOf(t, complex)
		p.worldPlugin.Write().SpawnWhole(whole, parts...)
	}
}
