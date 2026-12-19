package light

import (
	"time"

	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/world/sector"
)

var _ goke.Module = (*module)(nil)

type module struct {
	p    *Plugin
	pace goke.Opt
	own  goke.Runnable
}

func (m *module) RegSystems(ecs *goke.ECS) { m.own = ecs.RegSys(&ownSun{p: m.p, pace: m.pace}) }

func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) { ctx.Run(m.own, d) }

func (m *module) SetupSystems() []goke.System { return nil }

func (m *module) LoadComps() []goke.CompToken {
	return []goke.CompToken{goke.LoadComp[Source](), goke.LoadComp[Shining](),
		goke.LoadComp[Shadow](), goke.LoadComp[Shelter](), goke.LoadComp[Sheltered]()}
}

// ownSun has the plugin's own entity shine the scene's distant light, and readies the plugin's
// queries
type ownSun struct {
	p       *Plugin
	pace    goke.Opt
	q       *goke.Query
	shining goke.Comp[Shining]
}

func (s *ownSun) Init(si *goke.SysInit) {
	p := s.p
	s.q = si.NewQueryBuilder(&s.shining).Build()
	// the sun's own entity has no Base, so no level: it shines whatever the sectors
	p.sources = si.NewQueryBuilder(&p.source).Optional(&p.shining).Optional(&p.base).
		Optional(&p.z).Optional(&p.under).With(s.pace).Build()
	// what lies asleep at L6 is baked by no ground
	p.blocks = si.NewQueryBuilder(&p.blockBase, &p.blockZ, &p.blockOf).Optional(&p.blockLie).
		Optional(&p.blockStand).
		Exclude(goke.Exclude[sector.L6]()).Build()
	p.shelters = si.NewQueryBuilder(&p.shelterOf, &p.shelterZ).Build()
	p.altered = si.NewQueryBuilder(&p.alteredOf, &p.alteredZ).
		With(goke.Include[cgoke.Active]()).Build()
}

func (s *ownSun) Update(*goke.CmdBuf, time.Duration) {
	if s.p.own != nil && s.q.Seek(s.p.Entity()) {
		s.shining.At(s.q.Cursor()).Light = *s.p.own
	}
}
