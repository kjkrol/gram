package buildings_test

import (
	"os"
	"path/filepath"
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
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// a hamlet of small houses, a hut of a room turned off whole cells on each cell of a lattice of
// hamletSide by hamletSide, its rooms hung
const (
	hutKind    = "hut"
	hamletSide = 100
	hamletCell = 32
)

type hamlet struct{}

var _ buildings.Figure = hamlet{}

func (hamlet) Define(p *buildings.Plugin) {
	glb, err := os.ReadFile(filepath.Join(testdata, "house.glb"))
	if err != nil {
		panic(err)
	}
	p.Types().Define(hutKind, buildings.Spec{Mesh: model.Must(glb).Scaled(4)})
}

// quietHamlet is the hamlet seen whole from afar, its houses' entities, their rooms' and what
// carries the world's base found by queries of their own
type quietHamlet struct {
	ecs *goke.ECS
	p   *buildings.Plugin
	cam camera.Camera

	stood   *goke.Query
	stoodAt goke.Comp[buildings.Stood]
	stoodIn goke.OptComp[world.Base]
	hung    *goke.Query
	hungAt  goke.Comp[buildings.Hung]
	hungIn  goke.OptComp[world.Base]
	cells   goke.OptComp[cell.Plot]
	bases   *goke.Query
	base    goke.Comp[world.Base]
}

func (q *quietHamlet) Observers(each func(cam camera.Camera)) { each(q.cam) }

func (q *quietHamlet) SetupSystems() []goke.System {
	return []goke.System{goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q.stood = si.NewQueryBuilder(&q.stoodAt).Optional(&q.stoodIn).Build()
		q.hung = si.NewQueryBuilder(&q.hungAt).Optional(&q.hungIn, &q.cells).Build()
		q.bases = si.NewQueryBuilder(&q.base).Build()
	}}}
}

func newQuietHamlet(t *testing.T) *quietHamlet {
	t.Helper()
	const side = hamletSide * hamletCell
	q := &quietHamlet{cam: cameratest.Showing(cameratest.NewFromSpace(side, side, 0))}
	q.cam.SetViewport(100, 100)
	q.cam.ZoomIn(0.01/q.cam.Zoom(), 0, 0)
	q.cam.CenterOn(side/2, side/2, 0)
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(hamletSide, hamletSide,
		hamletCell), 2*hamletSide*hamletSide)
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("quiet hamlet").
		World(world.Config{
			Space:    world.SpaceCfg{Width: side, Height: side},
			Entities: world.EntitiesCfg{MaxCount: 1 << 17, MinSize: 1, MaxSize: 64},
			Heights:  true,
			Sectors:  world.SectorsCfg{Buckets: 4},
			LOD:      lod.Ladder{Scales: [lod.Levels - 1]float32{16, 8, 2, 1}},
		}).
		Plugins(func(w *world.Plugin) {
			w.Write().Observe(q)
			b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w)
			b.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			topo := topography.NewPlugin(w, b, nil, topography.Config{})
			topo.Write().Relief().SetHeights(func(geom.Vec) float32 { return 0 })
			q.p = buildings.NewPlugin(w, b)
			update = func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				q.p.RunPlan(rc, d)
				b.RunPlan(rc, d)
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
	if err := engine.NewEngine(oneStageGame{stage: st}).Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return q
}

func (q *quietHamlet) run(d time.Duration) {
	for range int(d / frame) {
		q.ecs.Tick(frame)
	}
}

// counted is how many entities q finds and how many of them carry the optional column opt
func counted(q *goke.Query, opt interface{ Present(*goke.Cursor) bool }) (n, with int) {
	for q.All(); q.Next(); {
		cur := q.Cursor()
		n += len(cur.IDs)
		if opt != nil && opt.Present(cur) {
			with += len(cur.IDs)
		}
	}
	return n, with
}

func TestQuiet_TenThousandHousesStandAndHangTheirRoomsAsEntitiesNoQuietStepWalks(t *testing.T) {
	q := newQuietHamlet(t)
	q.run(time.Second)
	stood, based := counted(q.stood, &q.stoodIn)
	hung, hungBased := counted(q.hung, &q.hungIn)
	_, cells := counted(q.hung, &q.cells)
	worldly, _ := counted(q.bases, nil)
	if stood != hamletSide*hamletSide || hung < stood || based+hungBased+cells != 0 {
		t.Fatalf("%d houses and %d rooms hung stand as entities, %d of them the world's and %d "+
			"the board's cells; want every house's and its rooms, none of the world nor a cell",
			stood, hung, based+hungBased, cells)
	}
	if worldly >= stood {
		t.Fatalf("the world holds %d entities of its base beside %d houses, want the houses none "+
			"of them", worldly, stood)
	}
	walks := q.p.Walks()
	q.run(time.Second)
	if q.p.Walks() != walks {
		t.Errorf("quiet, the houses' entities or their rooms' were walked %d times, want none",
			q.p.Walks()-walks)
	}
}
