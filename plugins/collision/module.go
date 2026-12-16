package collision

import (
	"log"
	"time"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/uid"
)

var _ goke.Module = (*module)(nil)

type module struct {
	space *aabbworld.Space
	ecs   *goke.ECS

	pairs    *host.PairRules[Meeting]
	entities *host.Rules[Struck]

	system  goke.Runnable
	fieldOf func() Field
	// the rings of what stands with an Outline, nil unless the game asked (Plugin.WithOutlines)
	outlines *outlined
	heights  bool
	stats    *ContactStats
	log      *log.Logger
	clock    *clock.Clock
	step     clock.Block // bound once, so a tick allocates no method value
	tick     host.TickSource
	pace     goke.Opt
	leave    func(cb *goke.CmdBuf, id uid.UID64)
	restill  func()
	built    bool
}

func newModule(
	space *aabbworld.Space,
	ecs *goke.ECS,
	pairs *host.PairRules[Meeting],
	entities *host.Rules[Struck],
) *module {
	m := &module{space: space, ecs: ecs, pairs: pairs, entities: entities}
	m.step = m.simulate
	return m
}

func (m *module) RegSystems(ecs *goke.ECS) {
	if !m.built {
		m.build()
	}
}

func (m *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	clock.Simulate(m.clock, ctx, d, m.step)
}

func (m *module) simulate(ctx goke.RunCtx, step time.Duration) {
	ctx.Run(m.system, step)
	ctx.Sync()
}

func (m *module) SetupSystems() []goke.System { return nil }

func (m *module) LoadComps() []goke.CompToken {
	return []goke.CompToken{
		goke.LoadComp[Collider](),
		goke.LoadComp[Physics](),
		goke.LoadComp[Sweep](),
		goke.LoadComp[Outline](),
	}
}

func (m *module) build() {
	s := newCollisionSystem(m.space, m.pairs, m.entities, m.fieldOf)
	s.stats, s.log, s.heights = m.stats, m.log, m.heights
	s.outlines = m.outlines
	s.tickOf, s.pace = m.tick, m.pace
	s.leave, s.restill = m.leave, m.restill
	m.system = m.ecs.RegSys(s)
	m.built = true
}
