package board_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

// a room's floor on a cell and the doorways it tells
type doorwayRow struct {
	At       cell.ID
	Floor    cell.Floor
	Doorways cell.Doorways
}

// doored is a board of 6 by 6 cells of 32 with the rooms rows lay, a step taken
func doored(t *testing.T, rows ...doorwayRow) *board.Read {
	t.Helper()
	g := grid.DefaultGrids{}.Square(6, 6, 32)
	wd := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 192, Height: 192},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 32},
		Heights:  true,
	})
	p := board.NewPlugin(g, &cell.MultipleOccupancy{}, wd)
	topo := topography.NewPlugin(wd, p, nil, topography.Config{})
	p.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	rooms := board.NewEntities(p, board.Shape{Size: 32},
		func(r doorwayRow) cell.ID { return r.At })
	rooms.Define("room", comp.Load(func(r doorwayRow) cell.Floor { return r.Floor }),
		comp.Load(func(r doorwayRow) cell.Doorways { return r.Doorways }))
	for _, r := range rows {
		wd.Write().Seed(rooms.Named("room").Entry(r))
	}
	ctx := boardtest.NewInstallCtx()
	for _, install := range []func() error{
		func() error { return wd.Install(ctx) },
		func() error { return p.Install(ctx) },
		func() error { return topo.Install(ctx) },
	} {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	if err := wd.Populate(); err != nil {
		t.Fatal(err)
	}
	ctx.ECS().Setup(ctx.Systems()...)
	ctx.ECS().SetPlan(func(rc goke.RunCtx, d time.Duration) {
		wd.RunPlan(rc, d)
		p.RunPlan(rc, d)
		topo.RunPlan(rc, d)
		rc.Sync()
		wd.Write().Clock().Replay(rc, d)
	})
	ctx.ECS().Tick(time.Second / 60)
	ctx.ECS().Tick(time.Second / 60)
	return p.Read(0)
}

func TestDoorways_ADoorwayMovedOrWidenedMovesItsCellsFingerprintAndNoOther(t *testing.T) {
	g := grid.DefaultGrids{}.Square(6, 6, 32)
	c, other := g.At(2, 2), g.At(4, 4)
	room := cell.Floor{Allows: cell.Land, Height: 0.5, Pace: 1, Clear: 4, Standing: true,
		Links: 1}
	way := func(a, b geom.Vec) cell.Doorways {
		var d cell.Doorways
		d.Add(cell.Doorway{A: a, B: b, Way: 0})
		return d
	}
	at := way(geom.NewVec(-6, -16), geom.NewVec(-2, -16))
	moved := way(geom.NewVec(2, -16), geom.NewVec(6, -16))
	wider := way(geom.NewVec(-7, -16), geom.NewVec(-1, -16))
	prints := map[string]uint64{}
	var beside []uint64
	for name, d := range map[string]cell.Doorways{"none": {}, "told": at, "moved": moved,
		"widened": wider} {
		r := doored(t, doorwayRow{At: c, Floor: room, Doorways: d})
		prints[name] = r.Board().CellFingerprint(c)
		beside = append(beside, r.Board().CellFingerprint(other))
		if name == "told" {
			if a, b, ok := r.Board().Doorway(c, cell.OnDeck, 0); !ok ||
				a != g.CellCenter(c).Add(at.Ways[0].A) || b != g.CellCenter(c).Add(at.Ways[0].B) {
				t.Errorf("the board tells the doorway at %v to %v (%v), want it as laid", a, b,
					ok)
			}
		}
	}
	if again := doored(t, doorwayRow{At: c, Floor: room, Doorways: at}); again.Board().
		CellFingerprint(c) != prints["told"] {
		t.Error("two boards with a doorway told alike fingerprint its cell apart")
	}
	for _, name := range []string{"told", "moved", "widened"} {
		if prints[name] == prints["none"] {
			t.Errorf("a doorway %s leaves its cell's fingerprint as a room telling none", name)
		}
	}
	if prints["moved"] == prints["told"] || prints["widened"] == prints["told"] {
		t.Error("a doorway moved or widened leaves its cell's fingerprint as it was")
	}
	for _, f := range beside[1:] {
		if f != beside[0] {
			t.Error("a doorway of one cell moves another's fingerprint")
		}
	}
}
