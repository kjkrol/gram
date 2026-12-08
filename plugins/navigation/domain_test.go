package navigation

import (
	"testing"
	"time"

	"github.com/kjkrol/gram/plugins/navigation/internal/routing"
	"github.com/kjkrol/gram/plugins/navigation/internal/spacing"

	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/navigation/internal/pathfind"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// water across the middle row, a ford at column 4
func riverBoard() (grid.Lattice, *cell.TerrainMap) {
	grid := grid.DefaultGrids{}.Square(5, 3, 10)
	terrain := cell.NewTerrainMap()
	terrain.SetAll(cell.Kind{Name: cell.Named("grass"), Pace: 1, Allows: cell.Land})
	for x := uint32(0); x < 4; x++ {
		c := grid.At(x, 1)
		terrain.Set(c, cell.Kind{Name: cell.Named("water"), Pace: 1, Allows: cell.Water})
	}
	return grid, terrain
}

func TestFindPath_KeepsEachDomainToItsOwnGround(t *testing.T) {
	grid, terrain := riverBoard()
	pf := spacing.NewFinder(grid, terrain, nil, &cell.MultipleOccupancy{})
	at := func(x, y uint32) cell.ID { c := grid.At(x, y); return c }

	path, ok := pf.FindPath(uid.UID64(1), cell.Land, pathfind.Body{},
		at(0, 0), at(0, 2), EitherLevel)
	if !ok {
		t.Fatal("a land unit found no way round the river")
	}
	for _, step := range path.Steps[:path.Length] {
		if terrain.Kind(step).Name.String() == "water" {
			t.Fatalf("a land unit's route crosses water at %v", step)
		}
	}
	if path.Length < 4 {
		t.Errorf("route of %d steps, want the detour through the ford", path.Length)
	}

	boat, ok := pf.FindPath(uid.UID64(2), cell.Water, pathfind.Body{},
		at(0, 1), at(3, 1), EitherLevel)
	if !ok || boat.Length != 3 {
		t.Fatalf("a boat along the river: ok=%v, %d steps, want 3 straight", ok, boat.Length)
	}
	_, ok = pf.FindPath(uid.UID64(2), cell.Water, pathfind.Body{}, at(0, 1), at(0, 0), EitherLevel)
	if ok {
		t.Error("a boat found a route onto grass")
	}

	amphibious := cell.Land | cell.Water
	direct, ok := pf.FindPath(uid.UID64(3), amphibious, pathfind.Body{},
		at(0, 0), at(0, 2), EitherLevel)
	if !ok || direct.Length != 2 {
		t.Errorf("an amphibious unit: ok=%v, %d steps, want 2 straight across", ok, direct.Length)
	}
}

func TestCommandSystem_Update_IgnoresATargetTheUnitsDomainMayNotEnter(t *testing.T) {
	grid := grid.DefaultGrids{}.Square(10, 1, 10)
	terrain := cell.NewTerrainMap()
	terrain.SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
	start := grid.At(0, 0)
	lake := grid.At(8, 0)
	terrain.Set(lake, cell.Kind{Name: cell.Named("water"), Pace: 1, Allows: cell.Water})

	moves := &command.Queue[MoveTo]{}
	cmds := routing.NewSystem(
		spacing.NewFinder(grid, terrain, nil, &cell.SingleOccupancy{}),
		moves,
		&command.Queue[LookAt]{},
		selTags.Selected,
	)

	var at goke.Comp[unit.At]
	var pos goke.Comp[world.Base]
	var mover goke.Comp[unit.Mover]
	var selected goke.Comp[tag.Tags[selection.Family]]
	var orderComp goke.OptComp[MoveOrder]
	var readQuery *goke.Query

	ecs := goke.New()
	ecs.Setup(goke.SystemFn{OnInit: func(si *goke.SysInit) {
		f := si.NewFactory(&at, &pos, &mover, &selected)
		f.Create(1)
		f.Next()
		selected.Slice(&f.Cursor)[0] = selectedMarks
		at.Slice(&f.Cursor)[0] = unit.At{Cell: start}
		pos.Slice(&f.Cursor)[0].Pos = world.Position{AABB: cellBox(grid, start, 8)}
		mover.Slice(&f.Cursor)[0] = unit.Mover{Domain: cell.Land}
		readQuery = si.NewQueryBuilder().Optional(&orderComp).Build()
		cmds.Init(si)
	}})
	handle := ecs.RegSys(cmds)
	ecs.SetPlan(func(ctx goke.RunCtx, d time.Duration) {
		ctx.Run(handle, d)
		ctx.Sync()
	})

	moves.Add(command.Nobody, MoveTo{Cell: lake})
	ecs.Tick(time.Second)

	for readQuery.All(); readQuery.Next(); {
		if orderComp.Present(readQuery.Cursor()) {
			t.Fatal("a land unit was ordered onto water")
		}
	}
}

func TestFindPath_PricesTheRouteForTheUnitsDomain(t *testing.T) {
	const frost = cell.Domain(1 << 3)
	grid := grid.DefaultGrids{}.Square(3, 3, 10)
	terrain := cell.NewTerrainMap()
	terrain.SetAll(cell.Kind{Name: cell.Named("grass"), Pace: 0.25, Allows: cell.Land | frost})
	at := func(x, y uint32) cell.ID { c := grid.At(x, y); return c }
	// the middle row is snow: slow on foot, a highway for the frost-born
	for x := range uint32(3) {
		terrain.Set(at(x, 1), cell.Kind{Name: cell.Named("snow"), Pace: 0.05,
			Allows: cell.Land | frost}.Paced(frost, 1))
	}
	pf := spacing.NewFinder(grid, terrain, nil, &cell.MultipleOccupancy{})

	walker, _ := pf.FindPath(uid.UID64(1), cell.Land, pathfind.Body{},
		at(0, 0), at(2, 0), EitherLevel)
	for _, step := range walker.Steps[:walker.Length] {
		if terrain.Kind(step).Name.String() == "snow" {
			t.Fatalf("a walker's route dips into the snow at %v", step)
		}
	}
	witch, _ := pf.FindPath(uid.UID64(2), cell.Land|frost, pathfind.Body{}, at(0, 0), at(2, 0),
		EitherLevel)
	onSnow := 0
	for _, step := range witch.Steps[:witch.Length] {
		if terrain.Kind(step).Name.String() == "snow" {
			onSnow++
		}
	}
	if onSnow == 0 {
		t.Error("the witch's route never takes the snow she is fast on")
	}
}
