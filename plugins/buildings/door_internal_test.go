package buildings

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

const (
	cottageKind = "cottage"
	cottageRole = "cottage"
	streetKind  = "street"
)

type oneStage struct{ stage game.Stage }

func (oneStage) Props() game.Props { return game.Props{} }

func (g oneStage) Stages() (map[string]game.Stage, string) {
	return map[string]game.Stage{g.stage.Name(): g.stage}, g.stage.Name()
}

type heard struct{ Rule string }

func (heard) Command() {}

var _ command.Command = heard{}

type heards struct{ command.Queue[heard] }

func (h *heards) Queues() []command.CommandQueue     { return []command.CommandQueue{&h.Queue} }
func (h *heards) DefaultBindings() []control.Binding { return nil }

// cottages is the kind of a house with a door whose room says what its door is told
type cottages struct{}

var (
	_ Figure = cottages{}
	_ Ruled  = cottages{}
)

func (cottages) Rules(p *Plugin) {
	p.World().Roles().Define(cottageRole,
		act.Branch[world.Joined]{
			Name: "joined",
			When: cond.Self.If(world.JoinedTo(streetKind)),
			Then: act.Self.Do(heard{Rule: "joined"}),
		},
		act.Branch[world.Parted]{
			Name: "parted",
			When: cond.Self.If(cond.Always),
			Then: act.Self.Do(heard{Rule: "parted"}),
		})
}

func (cottages) Define(p *Plugin) {
	p.Types().Define(cottageKind, Spec{
		Storey:    12,
		Floors:    1,
		Door:      cell.Gap{Width: 4, Height: 8},
		RoomRoles: []string{cottageRole},
	})
}

func TestDoor_AHousesRoomIsToldAsAStreetComesToLieBeforeItsDoorAndGoes(t *testing.T) {
	var (
		w      *world.Plugin
		p      *Plugin
		ecs    *goke.ECS
		orders heards
		update func(goke.RunCtx, time.Duration)
	)
	st := stage.New("doors").
		World(world.Config{
			Space:    world.SpaceCfg{Width: 512, Height: 256},
			Entities: world.EntitiesCfg{MaxCount: 64, MinSize: 1, MaxSize: 64},
			Heights:  true,
		}).
		Plugins(func(wp *world.Plugin) {
			w = wp
			brd := board.NewPlugin(grid.DefaultGrids{}.Square(16, 8, 32),
				&cell.MultipleOccupancy{}, w)
			brd.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			p = NewPlugin(w, brd)
			if err := w.Carry(&orders); err != nil {
				t.Fatal(err)
			}
			w.Write().Outlines().Kind(streetKind)
			w.Write().Outlines().Fits(Door, streetKind)
			update = func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				p.RunPlan(rc, d)
				brd.RunPlan(rc, d)
				rc.Sync()
			}
		}).
		Figures(func() { p.Figures(cottages{}) }).
		Effects(func(ctx game.Initializer) { ecs = ctx.ECS() }).
		Spawn(func() {
			level := func(geom.Vec) float32 { return 0 }
			// two houses of two cells, their doors in the middle of a south edge at y 128
			for _, x := range []float32{128, 384} {
				row := Row{
					Mid:  [2]float32{x, 112},
					Size: [2]float32{64, 32},
					Door: [2]float32{x - 16, 128},
				}
				if err := p.write.stand(cottageKind, row, level, false); err != nil {
					t.Fatal(err)
				}
			}
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	if err := engine.NewEngine(oneStage{stage: st}).Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	run := func(ticks int) []string {
		var said []string
		for range ticks {
			ecs.Tick(time.Second / 60)
			orders.Drain(func(i command.Issued[heard]) { said = append(said, i.Command.Rule) })
		}
		return said
	}
	if got := run(4); len(got) != 0 {
		t.Fatalf("no street lying, the houses heard %v", got)
	}
	// along the middles of the cells south of the first house alone, 8 wide: 8 short of its wall
	street := w.Write().Outlines().Lay(outline.Outline{Kind: streetKind, Ring: outline.Band(
		[]geom.Vec{geom.NewVec(16, 144), geom.NewVec(240, 144)}, 4)})
	if got := run(2); len(got) != 1 || got[0] != "joined" {
		t.Fatalf("a street laid before one house's door, the houses heard %v, want one joined",
			got)
	}
	w.Write().Outlines().Lift(street)
	if got := run(2); len(got) != 1 || got[0] != "parted" {
		t.Fatalf("the street razed, the houses heard %v, want one parted", got)
	}
}
