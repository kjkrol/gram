package world

import (
	"fmt"
	"log"
	"math"
	"math/bits"
	"time"

	cgoke "github.com/kjkrol/ceremony/goke"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/ceremony/plan"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/clock"
	"github.com/kjkrol/gram/entity/kind"
	ikinds "github.com/kjkrol/gram/plugins/world/internal/kinds"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/sector"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

type module struct {
	p      *Plugin // the plugin over the module, for its Settings
	config Config
	space  *aabbworld.Space

	spawnedCount int
	seeds        []goke.System
	telemetry    Telemetry

	despawned map[uid.UID64]struct{}
	moving    spaceLayer
	still     spaceLayer
	stills    uint64 // how many times what stands for good was taken anew in place (Restill)

	kinds *Kinds
	// the ground's height under a point, the topography's; nil, the ground lies at 0
	ground func(at geom.Vec) float32

	drawing Rules

	indexer *indexer

	views []*view.View
	// the camera each of views was made for
	viewers      []camera.Camera
	viewRunnable goke.Runnable

	sectors         *sectors
	outlines        *outline.Register
	grounds         *sector.Counts
	sectorsRunnable goke.Runnable

	clock           *clock.Clock
	step            clock.Block // bound once, so a tick allocates no method value
	moments         moments
	effects         *cgoke.Effects
	clockRunnable   goke.Runnable
	momentsRunnable goke.Runnable
	wholes          *wholes
	sockets         *sockets
	socketsRunnable goke.Runnable
	wholesRunnable  goke.Runnable

	selves selves

	effectCmds         effectCommands
	effectCmdsRunnable goke.Runnable
	rolesOf            func(uid.UID64) uint64 // bound once, so a tick allocates no method value

	plans         *plan.Plans
	plansSys      *cgoke.Plans
	plansRunnable goke.Runnable

	commands     command.Carrier
	pauses       command.Queue[Pause]
	fasters      command.Queue[Faster]
	slowers      command.Queue[Slower]
	tempos       command.Queue[Tempo]
	bandSwitches command.Queue[SwitchBands]
	farLooks     command.Queue[ShowFar]
	counts       command.Queue[ShowCounts]
	bodies       command.Queue[Coarsen]
	bodyAdapts   command.Queue[FollowBudget]
	ways         command.Queue[GiveWay]
	waysRiding   command.Queue[GiveWayRiding]
	closeAsOnes  command.Queue[CloseAsOne]
	// what is drawn of the sectors, switched by sectorSwitches
	sectorsShown   SectorsShown
	sectorSwitches command.Queue[SwitchSectors]
	socketSwitches command.Queue[ShowSockets]
	spawns         command.Queue[Spawn]
	spawnParts     command.Queue[SpawnPart]
	spawnWholes    command.Queue[SpawnWhole]
	despawns       command.Queue[Despawn]
	keens          command.Queue[Keen]
	calms          command.Queue[Calm]

	spawnRunnable   goke.Runnable
	despawner       *despawnSystem
	despawnRunnable goke.Runnable
}

var _ goke.Module = (*module)(nil)

func newModule(cfg Config) *module {
	clk := clock.New(cfg.Clock)
	w := &module{config: cfg, space: buildSpace(cfg), despawned: make(map[uid.UID64]struct{}),
		clock: clk}
	w.step = w.simulate
	w.rolesOf = w.effectCmds.RolesOf
	w.moments = moments{clock: clk, tick: w.tick}
	w.sectors = newSectors(w)
	w.outlines = outline.NewRegister(w.sectors.grid)
	w.grounds = sector.NewCounts(w.sectors.grid)
	w.wholes = newWholes(w)
	w.sockets = newSockets(w)
	w.despawner = newDespawnSystem(w)
	return w
}

func (w *module) tick(d time.Duration) host.Tick {
	clk := w.clock.Read()
	return host.Tick{Now: time.Now(), Dt: d, Commands: &w.commands, Effects: w.effects,
		Time: clk.Time() + d, Seed: w.config.Seed, World: clk.Entity(), Roles: w.rolesOf}
}

func (w *module) groundAt(at geom.Vec) float32 {
	if w.ground == nil {
		return 0
	}
	return w.ground(at)
}

func (w *module) RegSystems(ecs *goke.ECS) {
	if w.spawnRunnable != nil {
		return
	}
	ecs.RegComp[Fixed]()
	ecs.RegComp[Whole]()
	ecs.RegComp[PieceOf]()
	// before the clock's, which finds its State on the world's own entity
	ecs.RegSys(w.selves.system())
	// first in a step, so its commands land with the step's effects
	w.effectCmdsRunnable = ecs.RegSys(w.effectCmds.system())
	w.spawnRunnable = ecs.RegSys(newSpawnSystem(w))
	w.despawnRunnable = ecs.RegSys(w.despawner)
	w.indexer = &indexer{w: w}
	ecs.RegSys(goke.SystemFn{OnInit: w.indexer.init})
	w.clock.OnSync(w.indexer.settle)
	w.viewRunnable = ecs.RegSys(
		view.NewSystem(w.space, &w.views, w.config.Space.Width, w.config.Space.Height),
	)
	w.sectorsRunnable = ecs.RegSys(w.sectors)
	w.clockRunnable = ecs.RegSys(w.clock.System())
	w.plansRunnable = ecs.RegSys(w.plansSys)
	w.momentsRunnable = ecs.RegSys(w.moments.system())
	w.wholesRunnable = ecs.RegSys(w.wholes)
	w.socketsRunnable = ecs.RegSys(w.sockets)
	w.effects.Module().RegSystems(ecs)
}

func (w *module) RunPlan(ctx goke.RunCtx, d time.Duration) {
	w.pauses.Drain(func(command.Issued[Pause]) { w.clock.TogglePause() })
	w.fasters.Drain(func(command.Issued[Faster]) { w.clock.Faster() })
	w.slowers.Drain(func(command.Issued[Slower]) { w.clock.Slower() })
	w.tempos.Drain(func(i command.Issued[Tempo]) { w.clock.SetTempo(i.Command.X) })
	w.bandSwitches.Drain(func(i command.Issued[SwitchBands]) { w.p.write.SetBanded(i.Command.On) })
	w.farLooks.Drain(func(i command.Issued[ShowFar]) { w.p.write.ShowFar(i.Command.Look) })
	w.counts.Drain(func(i command.Issued[ShowCounts]) { w.p.write.ShowCounts(i.Command.On) })
	w.bodies.Drain(func(i command.Issued[Coarsen]) {
		w.p.write.Coarsen(i.Command.Feature, i.Command.By)
	})
	w.bodyAdapts.Drain(func(i command.Issued[FollowBudget]) {
		w.p.write.FollowBudget(i.Command.Feature, i.Command.On)
	})
	w.ways.Drain(func(i command.Issued[GiveWay]) { w.p.write.GiveWay(i.Command.On) })
	w.waysRiding.Drain(func(i command.Issued[GiveWayRiding]) {
		w.p.write.GiveWayRiding(i.Command.On)
	})
	w.closeAsOnes.Drain(func(i command.Issued[CloseAsOne]) { w.p.write.CloseAsOne(i.Command.On) })
	w.switchSectors()
	w.socketSwitches.Drain(func(i command.Issued[ShowSockets]) {
		w.p.write.ShowSockets(i.Command.On)
	})
	ctx.Run(w.clockRunnable, d)
	ctx.Run(w.sectorsRunnable, d)
	// a plugin run before the world may have synced since the last tick
	w.indexer.settle()
	ctx.Run(w.viewRunnable, d)
	ctx.Sync()
	w.indexer.settle()
	w.clock.Simulate(ctx, w.step)
}

func (w *module) simulate(ctx goke.RunCtx, step time.Duration) {
	clear(w.despawned)
	ctx.Run(w.plansRunnable, step)
	ctx.Sync()
	ctx.Run(w.spawnRunnable, step)
	ctx.Run(w.despawnRunnable, step)
	ctx.Run(w.effectCmdsRunnable, step)
	ctx.Run(w.momentsRunnable, step)
	ctx.Run(w.wholesRunnable, step)
	ctx.Run(w.socketsRunnable, step)
	// lands the spawns and despawns, the clock settling the space after it
	ctx.Sync()
	w.effects.Module().RunPlan(ctx, step)
}

func (w *module) SetupSystems() []goke.System { return w.seeds }

func (w *module) LoadComps() []goke.CompToken {
	tokens := append([]goke.CompToken{
		goke.LoadComp[Base](),
		goke.LoadComp[render.Appearance](),
		goke.LoadComp[Layers](),
		goke.LoadComp[Z](),
		goke.LoadComp[Eye](),
		goke.LoadComp[Lie](),
		goke.LoadComp[Stand](),
		goke.LoadComp[Rest](),
		goke.LoadComp[tag.Tags[clock.Phase]](),
		goke.LoadComp[ceremony.Label](),
		goke.LoadComp[tag.Tags[cond.Roles]](),
		goke.LoadComp[sector.L0](),
		goke.LoadComp[sector.L1](),
		goke.LoadComp[sector.L2](),
		goke.LoadComp[sector.L3](),
		goke.LoadComp[sector.L4](),
		goke.LoadComp[sector.L5](),
		goke.LoadComp[sector.L6](),
		goke.LoadComp[sector.Far1](),
		goke.LoadComp[sector.Far2](),
		goke.LoadComp[sector.Far3](),
		goke.LoadComp[sector.Far4](),
		goke.LoadComp[sector.Far5](),
		goke.LoadComp[sector.Keen](),
		goke.LoadComp[sector.Abstract](),
		goke.LoadComp[Aggregate](),
		goke.LoadComp[Field](),
		goke.LoadComp[PartOf](),
		goke.LoadComp[Whole](),
		goke.LoadComp[Unseen](),
		goke.LoadComp[PieceOf](),
		goke.LoadComp[Unfolded](),
		goke.LoadComp[Fixed](),
		goke.LoadComp[stretch](),
		goke.LoadComp[meeting](),
		goke.LoadComp[Socket](),
		goke.LoadComp[Joint](),
	}, w.effects.Module().LoadComps()...)
	tokens = append(tokens, w.selves.tokens()...)
	return append(tokens, w.plansSys.LoadComps()...)
}

func (w *module) PostLoad() goke.System {
	return goke.SystemFn{OnInit: func(si *goke.SysInit) {
		w.kinds.r.RemapTypes(si)
		w.kinds.r.RemapTags(si)
		w.spawnedCount = w.count(si)
		w.telemetry.Count = w.spawnedCount
		w.reindex(si)
		w.sectors.restart()
	}}
}

func (w *module) reindex(si *goke.SysInit) {
	var base, stillBase goke.Comp[Base]
	moving, still := heldQueries(si, &base, &stillBase)
	w.index(moving, &base)
	w.indexStill(still, &stillBase)
}

func (w *module) count(si *goke.SysInit) int {
	var base goke.Comp[Base]
	n := 0
	q := si.NewQueryBuilder(&base).Build()
	for q.All(); q.Next(); {
		n += len(q.Cursor().IDs)
	}
	return n
}

func (w *module) despawn(cb *goke.CmdBuf, id uid.UID64) {
	if _, gone := w.despawned[id]; gone {
		return
	}
	w.despawned[id] = struct{}{}
	cb.RemoveOne(id)
	w.spawnedCount--
	w.telemetry.Count--
	w.despawner.cascade(cb, id)
}

func (w *module) populate(k ikinds.Kind, rows []any) { w.populateEntries(k, rows, nil) }

// entries, each row's own, may be nil
func (w *module) populateEntries(k ikinds.Kind, rows []any, entries []kind.Entry) {
	count := len(rows)
	w.seeds = append(w.seeds, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		for i, row := range rows {
			if err := w.sizeOf(k.Position.Resolve(row)); err != nil {
				panic(fmt.Sprintf("world: kind %q, entry %d: %v", k.Name, i, err))
			}
		}
		w.reserve(count)
		w.telemetry.Count += count
		w.spawnRows(newSpawner(si, k, false), rows, entries, nil, nil, 0, 0)
		w.reindex(si)
	}})
}

func (w *module) reserve(count int) {
	if w.spawnedCount+count > w.config.Entities.MaxCount {
		panic(
			fmt.Sprintf(
				"world: spawning %d more would exceed Config.Entities.MaxCount %d (already "+
					"spawned %d)",
				count,
				w.config.Entities.MaxCount,
				w.spawnedCount,
			),
		)
	}
	w.spawnedCount += count
}

func buildSpace(cfg Config) *aabbworld.Space {
	const minCapacity, maxCapacity = 2.0, 8.0

	worldArea := uint64(cfg.Space.Width) * uint64(cfg.Space.Height)
	entityArea := uint64(cfg.Entities.MaxSize) * uint64(cfg.Entities.MaxSize)
	density := float64(uint64(cfg.Entities.MaxCount)*entityArea) / float64(worldArea)

	raw := math.Round(1.0 / math.Sqrt(density))
	capacity := uint32(math.Max(minCapacity, math.Min(maxCapacity, raw)))
	bucketSide := uint32(1) << bits.Len32(cfg.Entities.MaxSize*capacity-1)

	log.Printf("[world] maxEntities=%d, density=%.2f%%, capacity=%d → bucket=%dx%d",
		cfg.Entities.MaxCount, density*100, capacity, bucketSide, bucketSide)

	space, err := aabbworld.NewSpace(aabbworld.Config{
		Width:      cfg.Space.Width,
		Height:     cfg.Space.Height,
		Edges:      cfg.Space.Edges,
		BucketSize: bucketSide,
	})
	if err != nil {
		panic(fmt.Sprintf("world: invalid space configuration: %v", err))
	}
	return space
}
