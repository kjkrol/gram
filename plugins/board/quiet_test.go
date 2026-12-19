package board_test

import (
	"os"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// a town of small houses, a house of a room a storey turned off whole cells on each cell of a
// lattice, its rooms hung, laid where its sectors are at the close scale
type hamlet struct{}

const (
	hutKind     = "hut"
	hamletSide  = 100
	hamletCell  = 32
	hamletFolds = 50 * time.Millisecond
)

var _ buildings.Figure = hamlet{}

func (hamlet) Define(p *buildings.Plugin) {
	glb, err := os.ReadFile("../buildings/testdata/house.glb")
	if err != nil {
		panic(err)
	}
	p.Types().Define(hutKind, buildings.Spec{Mesh: model.Must(glb).Scaled(4)})
}

// quietTown is a world of hamletSide by hamletSide cells, a hut on each, seen by its camera or
// by none
type quietTown struct {
	ecs *goke.ECS
	w   *world.Plugin
	b   *board.Plugin
	p   *buildings.Plugin
	in  *interiors.Plugin
	cam camera.Camera

	rooms  *goke.Query
	pieces *goke.Query
}

func (q *quietTown) Observers(each func(cam camera.Camera)) {
	if q.cam != nil {
		each(q.cam)
	}
}

func (q *quietTown) SetupSystems() []goke.System {
	return []goke.System{goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q.rooms = si.NewQueryBuilder().With(goke.Include[interiors.Room]()).Build()
		q.pieces = si.NewQueryBuilder().With(goke.Include[cell.On]()).Build()
	}}}
}

func count(q *goke.Query) int {
	n := 0
	for q.All(); q.Next(); {
		n += len(q.Cursor().IDs)
	}
	return n
}

func newQuietTown(t *testing.T) *quietTown {
	t.Helper()
	const side = hamletSide * hamletCell
	q := &quietTown{cam: cameratest.Showing(cameratest.NewFromSpace(side, side, 0))}
	q.cam.SetViewport(100, 100)
	q.far()
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(hamletSide, hamletSide,
		hamletCell), 2*hamletSide*hamletSide)
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("quiet town").
		World(world.Config{
			Space:    world.SpaceCfg{Width: side, Height: side},
			Entities: world.EntitiesCfg{MaxCount: 1 << 17, MinSize: 1, MaxSize: 64},
			Heights:  true,
			Sectors:  world.SectorsCfg{Buckets: 4},
			LOD: lod.Ladder{Scales: [lod.Levels - 1]float32{16, 8, 2, 1},
				Fold: float32(hamletFolds.Seconds())},
		}).
		Plugins(func(w *world.Plugin) {
			q.w = w
			w.Write().Observe(q)
			b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
			b.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			q.b = b
			topo := topography.NewPlugin(w, b, nil, topography.Config{})
			topo.Write().Relief().SetHeights(func(geom.Vec) float32 { return 0 })
			q.in = interiors.NewPlugin(w, b)
			q.p = buildings.NewPlugin(w, b).WithRooms(q.in)
			update = func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				q.p.RunPlan(rc, d)
				b.RunPlan(rc, d)
				q.in.RunPlan(rc, d)
				topo.RunPlan(rc, d)
				rc.Sync()
			}
		}).
		Figures(func() { q.p.Figures(hamlet{}) }).
		Effects(func(ctx game.Initializer) {
			q.ecs = ctx.ECS()
			ctx.Setup(q)
		}).
		Spawn(func() {
			for k := range hamletSide * hamletSide {
				x := float32(k%hamletSide)*hamletCell + hamletCell/2
				y := float32(k/hamletSide)*hamletCell + hamletCell/2
				q.p.Write().Stand(hutKind, buildings.Row{Mid: [2]float32{x, y}, Turn: 30})
			}
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	if err := engine.NewEngine(oneStage{stage: st}).Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return q
}

// far has the camera see the whole world, every sector far off
func (q *quietTown) far() {
	q.cam.ZoomIn(0.01/q.cam.Zoom(), 0, 0)
	q.cam.CenterOn(hamletSide*hamletCell/2, hamletSide*hamletCell/2, 0)
}

// near has the camera see the world's corner near, the sectors there at the close scale
func (q *quietTown) near() {
	q.cam.ZoomIn(64/q.cam.Zoom(), 0, 0)
	q.cam.CenterOn(4*hamletCell, 4*hamletCell, 0)
}

func (q *quietTown) run(d time.Duration) {
	for range int(d / (time.Second / 60)) {
		q.ecs.Tick(time.Second / 60)
	}
}

func TestQuiet_TenThousandHousesHungNoneLaidCostAQuietStepNoWalkOfTheirRoomsAndSoDoTheLaid(
	t *testing.T) {
	q := newQuietTown(t)
	q.run(time.Second)
	r, _ := grid.RoomedOf(q.b.Read(0).Board().Grid)
	hung := 0
	r.EachCell(func(c cell.ID) {
		if r.Walled(c) {
			hung++
		}
	})
	if hung != hamletSide*hamletSide || len(q.p.Res.Laid) != 0 || count(q.rooms) != 0 ||
		count(q.pieces) != 0 {
		t.Fatalf("seen far off, %d rooms hang, %d sectors laid, %d rooms and %d pieces stand; "+
			"want every house's room hung, none laid", hung, len(q.p.Res.Laid), count(q.rooms),
			count(q.pieces))
	}
	walks, relit, version := q.b.BuiltWalks(), q.in.Read(0).Relit(), q.b.Read(0).Board().Version()
	q.run(time.Second)
	if q.b.BuiltWalks() != walks || q.in.Read(0).Relit() != relit ||
		q.b.Read(0).Board().Version() != version {
		t.Fatalf("quiet, the board walked what stands %d times and the rooms' lamps were read %d "+
			"times, the board changed %d times; want none", q.b.BuiltWalks()-walks,
			q.in.Read(0).Relit()-relit, q.b.Read(0).Board().Version()-version)
	}
	q.near()
	q.run(time.Second)
	laid := count(q.rooms)
	if len(q.p.Res.Laid) == 0 || laid == 0 || laid == hamletSide*hamletSide {
		t.Fatalf("seen near in a corner, %d sectors laid and %d rooms stand; want some, the "+
			"corner's", len(q.p.Res.Laid), laid)
	}
	walks, relit = q.b.BuiltWalks(), q.in.Read(0).Relit()
	q.run(time.Second)
	if q.b.BuiltWalks() != walks || q.in.Read(0).Relit() != relit || count(q.rooms) != laid {
		t.Errorf("quiet with %d rooms laid, the board walked what stands %d times and the "+
			"rooms' lamps were read %d times; want none", laid, q.b.BuiltWalks()-walks,
			q.in.Read(0).Relit()-relit)
	}
}

type oneStage struct{ stage game.Stage }

func (oneStage) Props() game.Props { return game.Props{} }

func (g oneStage) Stages() (map[string]game.Stage, string) {
	return map[string]game.Stage{g.stage.Name(): g.stage}, g.stage.Name()
}
