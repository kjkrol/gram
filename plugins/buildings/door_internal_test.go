package buildings

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/control"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/sector"
)

const (
	cottageKind = "cottage"
	cottageRole = "cottage"
	lodgeKind   = "lodge"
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

// cottages is the kind of a house with a door that says what its socket is told, and of a lodge
// whose door hangs shut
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
		},
		act.Branch[world.Barred]{
			Name: "barred",
			When: cond.Self.If(cond.Always),
			Then: act.Self.Do(heard{Rule: "barred"}),
		},
		act.Branch[world.Cleared]{
			Name: "cleared",
			When: cond.Self.If(cond.Always),
			Then: act.Self.Do(heard{Rule: "cleared"}),
		})
}

func (cottages) Define(p *Plugin) {
	p.Types().Define(cottageKind, Spec{
		Storey:  12,
		Floors:  1,
		Door:    cell.Gap{Width: 4, Height: 8},
		Doorway: kind.Spec{ceremony.Plays(p.World().Roles().Named(cottageRole))},
	})
	p.Types().Define(lodgeKind, Spec{
		Storey: 12,
		Floors: 1,
		Door:   cell.Gap{Width: 4, Height: 8},
		Shut:   true,
	})
}

// nearSight is a camera seeing a world at the close scale of its ladder, its rooms laid
type nearSight struct{ cam camera.Camera }

var _ sector.Observers = nearSight{}

func (n nearSight) Observers(each func(cam camera.Camera)) { each(n.cam) }

func TestDoor_IsToldOfItsSocketAndHangsShutWhereItIsBarredOrItsLeafSays(t *testing.T) {
	var (
		w      *world.Plugin
		p      *Plugin
		brd    *board.Plugin
		ecs    *goke.ECS
		orders heards
		update func(goke.RunCtx, time.Duration)
	)
	cam := cameratest.Showing(cameratest.NewFromSpace(512, 256, 0))
	cam.SetViewport(100, 100)
	cam.ZoomIn(8, 0, 0)
	st := stage.New("doors").
		World(world.Config{
			Space:    world.SpaceCfg{Width: 512, Height: 256},
			Entities: world.EntitiesCfg{MaxCount: 64, MinSize: 1, MaxSize: 64},
			Heights:  true,
			Sectors:  world.SectorsCfg{Buckets: 1},
			// the close scale from 4 shown pixels a unit
			LOD: lod.Ladder{Scales: [lod.Levels - 1]float32{6, 4, 2, 1}},
		}).
		Plugins(func(wp *world.Plugin) {
			w = wp
			w.Write().Observe(nearSight{cam})
			brd = board.NewPlugin(grid.DefaultGrids{}.Square(16, 8, 32),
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
			// three houses of two cells, their doors in the middle of a south edge at y 128
			for x, name := range map[float32]string{
				128: cottageKind,
				256: lodgeKind,
				384: cottageKind,
			} {
				row := Row{
					Mid:  [2]float32{x, 112},
					Size: [2]float32{64, 32},
					Door: [2]float32{x - 16, 128},
				}
				if err := p.write.stand(name, row, level, false); err != nil {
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
	// whether the door of the house whose first cell is the column x leads out
	leads := func(x uint32) bool {
		g, _ := brd.Read(0).Board().Lattice()
		return brd.Read(0).Board().Along(g.At(x, 3), g.At(x, 4))
	}
	if got := run(4); len(got) != 0 {
		t.Fatalf("no street lying, the houses heard %v", got)
	}
	if !leads(3) || leads(7) || !leads(11) {
		t.Fatalf("the doors lead out: %v, %v, %v; want the lodge's alone shut",
			leads(3), leads(7), leads(11))
	}
	// along the middles of the cells south of the first house alone, 8 wide: 8 short of its wall
	outlines := w.Write().Outlines()
	street := outlines.Lay(outline.Outline{Kind: outlines.Named(streetKind), Ring: outline.Band(
		[]geom.Vec{geom.NewVec(16, 144), geom.NewVec(200, 144)}, 4)})
	if got := run(2); len(got) != 1 || got[0] != "joined" {
		t.Fatalf("a street laid before one house's door, the houses heard %v, want one joined",
			got)
	}
	w.Write().Outlines().Lift(street)
	if got := run(2); len(got) != 1 || got[0] != "parted" {
		t.Fatalf("the street razed, the houses heard %v, want one parted", got)
	}
	// a shed built up to the third house's door
	shed := outlines.Lay(outline.Outline{Kind: p.outlineKind, Ring: []geom.Vec{
		geom.NewVec(352, 129), geom.NewVec(384, 129), geom.NewVec(384, 150),
		geom.NewVec(352, 150)}})
	if got := run(2); len(got) != 1 || got[0] != "barred" {
		t.Fatalf("a building on one house's threshold, the houses heard %v, want one barred",
			got)
	}
	if !leads(11) {
		t.Fatal("barred, the door shut at once, want it swung shut")
	}
	// half a second's swing
	run(40)
	if !leads(3) || leads(11) || p.turn[uint64(cellAt(brd, 11))] != 0 {
		t.Fatalf("the doors lead out: %v, %v; want the barred one's swung shut", leads(3),
			leads(11))
	}
	// the open door's leaf stands out of its wall, a wall to a body, told once to a box over
	// several of the buckets it lies in; the shut one's is none
	open, barred := p.leaves.walls[uint64(cellAt(brd, 3))], p.leaves.walls[uint64(cellAt(brd, 11))]
	if barred.wall.Half != 0 || open.wall.Half == 0 ||
		f32.Abs(open.wall.A.X-open.wall.B.X) > 1e-3 || open.wall.A.Y == open.wall.B.Y {
		t.Fatalf("the leaves stand as walls %v and %v, want the open one's square to its wall "+
			"and none of the shut one's", open.wall, barred.wall)
	}
	told := 0
	p.leaves.Walls(0, collision.Everywhere,
		geom.NewAABBAt(open.wall.A.Sub(geom.NewVec(600, 600)), 1200, 1200),
		func(collide.FieldWall) bool { told++; return true })
	if told != 1 {
		t.Fatalf("a box over every bucket is told %d leaves, want the open one once", told)
	}
	w.Write().Outlines().Lift(shed)
	if got := run(2); len(got) != 1 || got[0] != "cleared" {
		t.Fatalf("the building gone, the houses heard %v, want one cleared", got)
	}
	run(40)
	if !leads(11) || p.turn[uint64(cellAt(brd, 11))] != 1 {
		t.Fatal("cleared, the door stays shut")
	}
}

func cellAt(brd *board.Plugin, x uint32) cell.ID {
	g, _ := brd.Read(0).Board().Lattice()
	return g.At(x, 3)
}

func TestDoor_SwingingInwardHangsOffItsWallsInnerFaceAndNeverStandsBeforeIt(t *testing.T) {
	at, out := geom.NewVec(100, 128), geom.NewVec(0, 1)
	// how far before its wall's outer face the leaf reaches at the most, as far open as turn
	before := func(spec Spec, turn float32) float32 {
		h := spec.hinged(at, out, 0, 4, 8)
		h.Turn = turn
		return max(h.Jamb.Y, h.Jamb.Add(scaled(h.swung(), h.Wide)).Y) - at.Y
	}
	inward, outward := Spec{Storey: 12, Wall: 1, Inward: true}, Spec{Storey: 12, Wall: 1}
	for _, turn := range []float32{0, 0.5, 1} {
		if got := before(inward, turn); got > -inward.wall() {
			t.Fatalf("swung %v open, a door swinging inward reaches %v before its wall's "+
				"outer face, want it behind the inner one, %v", turn, got, -inward.wall())
		}
	}
	if got := before(outward, 1); got < 3.9 {
		t.Fatalf("open, a door swinging out reaches %v before its wall, want its width", got)
	}
}
