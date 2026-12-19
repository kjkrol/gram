package forest

import (
	"time"

	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
)

var _ goke.Module = (*module)(nil)

type module struct {
	p      *Plugin
	felled goke.Runnable
	fell   *fellSystem
	massed goke.Runnable
	step   clock.Block
	built  bool
}

func (m *module) RegSystems(ecs *goke.ECS) {
	if m.built {
		return
	}
	m.fell = &fellSystem{p: m.p}
	m.felled = ecs.RegSys(m.fell)
	m.massed = ecs.RegSys(&massSystem{p: m.p})
	m.step = m.simulate
	m.built = true
}

func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	clock.Simulate(m.p.worldPlugin.Write().Clock(), ctx, d, m.step)
}

func (m *module) simulate(ctx goke.RunCtx, step time.Duration) {
	ctx.Run(m.felled, step)
	ctx.Run(m.massed, step)
}

// PostLoad has the trees within the massed stands that stand as entities found anew of those a
// game loaded.
func (m *module) PostLoad() goke.System {
	return goke.SystemFn{OnInit: func(*goke.SysInit) { m.p.mass.restored = true }}
}

func (m *module) SetupSystems() []goke.System { return nil }

func (m *module) LoadComps() []goke.CompToken { return nil }

// fellSystem takes away the trees standing where something has come to lie on the board since
// they were planted: a tree stands only where one would be planted (planting.grows)
type fellSystem struct {
	p     *Plugin
	trees *goke.Query
	base  goke.Comp[world.Base]
	roles goke.Comp[tag.Tags[cond.Roles]]
	tree  tag.Tag[cond.Roles]
	named bool
	// the outlines' changes as the trees were last asked about
	seen sector.Seen
	any  uint64
	// how many trees were asked about, ever
	asked uint64
}

func (s *fellSystem) Init(si *goke.SysInit) {
	s.trees = si.NewQueryBuilder(&s.base, &s.roles).Include(goke.Include[world.PartOf]()).Build()
}

func (s *fellSystem) Update(cb *goke.CmdBuf, _ time.Duration) {
	changes := s.p.worldPlugin.Read(0).Outlines().Changes()
	if changes.Any() == s.any {
		return
	}
	s.any = changes.Any()
	if !s.named {
		s.tree, s.named = s.p.worldPlugin.Roles().Named(TreeRole).Tag(), true
	}
	for s.trees.All(); s.trees.Next(); {
		cur := s.trees.Cursor()
		bases, roles := s.base.Slice(cur), s.roles.Slice(cur)
		for i, id := range cur.IDs {
			box := bases[i].Pos.AABB
			wide := box.BottomRight.X - box.TopLeft.X
			at := bases[i].Pos.Center()
			if !roles[i].Has(s.tree) || !s.seen.Moved(changes, crownBox(at, wide)) {
				continue
			}
			s.asked++
			if s.p.covered(at, wide) {
				s.p.worldPlugin.Write().Despawn(cb, id)
			}
		}
	}
	s.seen.Take(changes)
}
