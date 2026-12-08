package forest

import (
	"time"

	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/gram/plugins/world"
)

var _ goke.Module = (*module)(nil)

type module struct {
	p      *Plugin
	felled goke.Runnable
	step   clock.Block
	built  bool
}

func (m *module) RegSystems(ecs *goke.ECS) {
	if m.built {
		return
	}
	m.felled = ecs.RegSys(&fellSystem{p: m.p})
	m.step = m.simulate
	m.built = true
}

func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	clock.Simulate(m.p.worldPlugin.Write().Clock(), ctx, d, m.step)
}

func (m *module) simulate(ctx goke.RunCtx, step time.Duration) { ctx.Run(m.felled, step) }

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
	seen  uint64
}

func (s *fellSystem) Init(si *goke.SysInit) {
	s.trees = si.NewQueryBuilder(&s.base, &s.roles).Include(goke.Include[world.PartOf]()).Build()
}

func (s *fellSystem) Update(cb *goke.CmdBuf, _ time.Duration) {
	now := s.p.worldPlugin.Read(0).Outlines().ChangedAnywhere()
	if now == s.seen {
		return
	}
	s.seen = now
	if !s.named {
		s.tree, s.named = s.p.worldPlugin.Roles().Named(TreeRole).Tag(), true
	}
	for s.trees.All(); s.trees.Next(); {
		cur := s.trees.Cursor()
		bases, roles := s.base.Slice(cur), s.roles.Slice(cur)
		for i, id := range cur.IDs {
			box := bases[i].Pos.AABB
			wide := box.BottomRight.X - box.TopLeft.X
			if roles[i].Has(s.tree) && s.p.covered(bases[i].Pos.Center(), wide) {
				cb.RemoveOne(id)
			}
		}
	}
}
