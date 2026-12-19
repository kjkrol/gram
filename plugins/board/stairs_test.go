package board_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
)

type flightRow struct {
	At    cell.ID
	Floor cell.Floor
	Stair cell.Stair
}

// a flight through points, width wide
func flightOf(width float32, points ...geom.Vec) cell.Stair {
	s := cell.Stair{Width: width, Points: uint8(len(points))}
	copy(s.Line[:], points)
	return s
}

// a floor raised 6 over its whole cell, half a unit thick
var landing = cell.Floor{Allows: cell.Land, Height: 6, Thickness: 0.5, Pace: 1}

// up the western side of a cell 32 wide, from its south to its north, 4 wide
var westward = flightOf(4, geom.NewVec(-12, 12), geom.NewVec(-12, -12))

// flown is a board of 6 by 6 cells 32 wide on level ground with the floors rows build, each
// with its flight
func flown(t *testing.T, rows ...flightRow) (*board.Read, grid.Lattice) {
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
	floors := board.NewEntities(p, board.Shape{Size: 32}, func(r flightRow) cell.ID { return r.At })
	floors.Define("floor", comp.Load(func(r flightRow) cell.Floor { return r.Floor }),
		comp.Load(func(r flightRow) cell.Stair { return r.Stair }))
	for _, r := range rows {
		wd.Write().Seed(floors.Named("floor").Entry(r))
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
	return p.Read(0), g
}

func TestStair_WhoeverClimbsAStraightFlightStandsOnItStepByStepUpToTheFloor(t *testing.T) {
	r, g := flown(t, flightRow{At: grid.DefaultGrids{}.Square(6, 6, 32).At(2, 2),
		Floor: landing, Stair: westward})
	brd, footing := r.Board(), r.Footing()
	c := g.At(2, 2)
	st, under, foot, head, ok := brd.Stair(c, 0)
	if !ok || st != westward || under != cell.OnGround || foot != 0 || head != 6 {
		t.Fatalf("the flight onto the floor is %v from %v, %v to %v (%v); want %v from the "+
			"ground, 0 to 6", st, under, foot, head, ok, westward)
	}
	if !brd.Stairs() {
		t.Error("a board with a flight says it has none")
	}
	// the band runs along x 68 from y 92 up to y 68
	feet := float32(0)
	for k := range 49 {
		p := geom.NewVec(68, 92-float32(k)/2)
		want := float32(k) / 8
		floor, ceiling := footing.Surface(p, cell.Land, feet, 0.5)
		if f32.Abs(floor-want) > 1e-4 {
			t.Fatalf("at %v, the feet at %v, the floor lies at %v, want the flight's %v", p, feet,
				floor, want)
		}
		if !f32.IsInf(ceiling, 1) {
			t.Errorf("at %v over the flight the floor it leads onto stands overhead at %v", p,
				ceiling)
		}
		feet = floor
	}
	if _, level, _ := brd.LevelFor(geom.NewVec(68, 70), 5.5, 0.5); level != cell.OnDeck {
		t.Errorf("by the flight's head whoever stands on it is on %v, want the floor's", level)
	}
	if _, level, _ := brd.LevelFor(geom.NewVec(68, 80), 3, 0.5); level != cell.OnGround {
		t.Errorf("halfway up whoever stands on the flight is on %v, want the ground's", level)
	}
	for _, c := range []struct {
		name          string
		at            geom.Vec
		feet          float32
		floor, cover  float32
		coveredByNone bool
	}{
		{"over the flight from the floor, a hole", geom.NewVec(68, 80), 6, 3, 0, true},
		{"on the floor beside the flight", geom.NewVec(90, 80), 6, 6, 0, true},
		{"on the ground beside the flight", geom.NewVec(90, 80), 0, 0, 5.5, false},
		{"on the floor past the flight's head", geom.NewVec(68, 67), 6, 6, 0, true},
	} {
		floor, ceiling := footing.Surface(c.at, cell.Land, c.feet, 0.5)
		if floor != c.floor || c.coveredByNone != f32.IsInf(ceiling, 1) ||
			!c.coveredByNone && ceiling != c.cover {
			t.Errorf("%s: the floor %v, the cover %v; want %v and %v (none: %v)", c.name, floor,
				ceiling, c.floor, c.cover, c.coveredByNone)
		}
	}
}

func TestStair_AFlightTurningRoundItsWindersRisesEvenlyWithNoLandingAndNoStep(t *testing.T) {
	turning := flightOf(4, geom.NewVec(-12, 12), geom.NewVec(-12, -12), geom.NewVec(12, -12))
	r, g := flown(t, flightRow{At: grid.DefaultGrids{}.Square(6, 6, 32).At(3, 2),
		Floor: landing, Stair: turning})
	footing := r.Footing()
	mid := g.CellCenter(g.At(3, 2))
	feet, length := float32(0), turning.Length()
	for k := range 193 {
		along := length * float32(k) / 192
		q := turning.At(along)
		p := geom.NewVec(mid.X+q.X, mid.Y+q.Y)
		floor, _ := footing.Surface(p, cell.Land, feet, 0.5)
		if k > 0 && !(floor > feet) || floor-feet > 0.2 {
			t.Fatalf("%v along the flight, at %v, the floor lies at %v after %v: want it a "+
				"little higher", along, p, floor, feet)
		}
		feet = floor
	}
	if f32.Abs(feet-6) > 1e-4 {
		t.Errorf("at the flight's head the floor lies at %v, want the floor's 6", feet)
	}
}

// a house of two rooms one over the other, the upper come onto from the lower by a flight: on
// it, whoever climbs stands on the flight, never on the lower room's floor under it
func TestStair_OnAFlightBetweenTwoRoomsTheFlightCarriesWhoeverClimbsIt(t *testing.T) {
	c := grid.DefaultGrids{}.Square(6, 6, 32).At(2, 2)
	lower := cell.Floor{Allows: cell.Land, Height: 0.5, Pace: 1, Clear: 4, Standing: true}
	upper := cell.Floor{Allows: cell.Land, Height: 4.5, Thickness: 0.3, Pace: 1, Clear: 4,
		Standing: true, Storey: 1}
	r, _ := flown(t, flightRow{At: c, Floor: lower},
		flightRow{At: c, Floor: upper, Stair: westward})
	brd, footing := r.Board(), r.Footing()
	_, under, foot, head, ok := brd.Stair(c, 1)
	if !ok || under != cell.OnDeck || foot != 0.5 || head != 4.5 {
		t.Fatalf("the flight climbs from %v, %v to %v (%v); want from the lower room, 0.5 to "+
			"4.5", under, foot, head, ok)
	}
	if _, _, _, _, ok := brd.Stair(c, 0); ok {
		t.Error("the lower room is come onto by a flight")
	}
	p := geom.NewVec(68, 80) // halfway up
	floor, ceiling := footing.Surface(p, cell.Land, 2.5, 0.5)
	if floor != 2.5 || ceiling != 8.5 {
		t.Errorf("halfway up the flight the floor %v and the roof %v, want the flight's 2.5 and "+
			"the upper room's 8.5", floor, ceiling)
	}
	if _, level, _ := brd.LevelFor(p, 2.5, 0.5); level != cell.OnDeck {
		t.Errorf("halfway up whoever stands on the flight is on %v, want the lower room's",
			level)
	}
	if floor, _ := footing.Surface(geom.NewVec(90, 80), cell.Land, 0.5, 0.5); floor != 0.5 {
		t.Errorf("beside the flight the lower room's floor lies at %v, want 0.5", floor)
	}
}

func TestStair_TheGroundRisesNoStepWhereNoFlightLeadsAndAFlightMovesItsCellsPassage(t *testing.T) {
	c := grid.DefaultGrids{}.Square(6, 6, 32).At(2, 2)
	flat, _ := flown(t, flightRow{At: c, Floor: landing})
	stepped, _ := flown(t, flightRow{At: c, Floor: landing, Stair: westward})
	if flat.Board().Stairs() {
		t.Error("a board of no flight says it has one")
	}
	if _, _, _, _, ok := flat.Board().Stair(c, 0); ok {
		t.Error("a floor of no flight is come onto by one")
	}
	if floor, _ := flat.Footing().Surface(geom.NewVec(68, 80), cell.Land, 0, 0.5); floor != 0 {
		t.Errorf("where no flight leads the ground lies at %v under the floor, want 0", floor)
	}
	if flat.Board().CellFingerprint(c) == stepped.Board().CellFingerprint(c) {
		t.Error("a cell's fingerprint is the same with a flight onto its floor and without")
	}
	other := grid.DefaultGrids{}.Square(6, 6, 32).At(4, 4)
	if flat.Board().CellFingerprint(other) != stepped.Board().CellFingerprint(other) {
		t.Error("a flight in one cell moves another's fingerprint")
	}
}

// stairEngine is an engine of one Stage of a board, its Spawn standing a floor in (2, 2) come
// onto by a flight, the ECS it runs on put into ecs
func stairEngine(b **board.Plugin, ecs **goke.ECS) *engine.Engine {
	g := grid.DefaultGrids{}.Square(6, 6, 32)
	var w *world.Plugin
	var floors *board.Entities[flightRow]
	st := stage.New("stairs").
		World(world.Config{
			Space:    world.SpaceCfg{Width: 192, Height: 192},
			Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 32},
			Heights:  true,
		}).
		Plugins(func(wp *world.Plugin) {
			w = wp
			*b = board.NewPlugin(g, &cell.MultipleOccupancy{}, wp)
		}).
		Effects(func(ctx game.Initializer) { *ecs = ctx.ECS() }).
		Kinds(func() {
			floors = board.NewEntities(*b, board.Shape{Size: 32},
				func(r flightRow) cell.ID { return r.At })
			floors.Define("floor", comp.Load(func(r flightRow) cell.Floor { return r.Floor }),
				comp.Load(func(r flightRow) cell.Stair { return r.Stair }))
		}).
		Spawn(func() error {
			w.Write().Seed(floors.Named("floor").Entry(flightRow{At: g.At(2, 2),
				Floor: landing, Stair: westward}))
			return nil
		}).
		Update(func(ctx goke.RunCtx, d time.Duration) {
			w.RunPlan(ctx, d)
			(*b).RunPlan(ctx, d)
		})
	return engine.NewEngine(boardtest.OneStageGame{Stage: st})
}

func TestSave_AFlightOfStepsComesBackWithItsFloor(t *testing.T) {
	t.Chdir(t.TempDir())
	c := grid.DefaultGrids{}.Square(6, 6, 32).At(2, 2)
	var b *board.Plugin
	var ecs *goke.ECS
	eng := stairEngine(&b, &ecs)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	ecs.Tick(time.Second / 60)
	if st, _, _, _, ok := b.Read(0).Board().Stair(c, 0); !ok || st != westward {
		t.Fatalf("before the save the floor is come onto by %v (%v), want %v", st, ok, westward)
	}
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	var loaded *board.Plugin
	again := stairEngine(&loaded, &ecs)
	if err := again.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := again.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	ecs.Tick(time.Second / 60)
	if st, _, _, _, ok := loaded.Read(0).Board().Stair(c, 0); !ok || st != westward {
		t.Errorf("loaded, the floor is come onto by %v (%v), want %v", st, ok, westward)
	}
}

func TestStand_OnALandingPastAFlightsHeadOneStandsHalfwayToTheWallBeforeIt(t *testing.T) {
	g := grid.DefaultGrids{}.Square(6, 6, 32)
	c := g.At(2, 2)
	// a room of walls 1.6 thick over the cell from x 64 to 96, y 64 to 96, its flight 24 wide up
	// its middle from the south to its head at y 68.4: the landing runs on to the wall's face at
	// y 65.6
	room := cell.Floor{Allows: cell.Land, Height: 6, Thickness: 0.5, Pace: 1, Clear: 8,
		Walls: 1.6, Standing: true}
	r, _ := flown(t, flightRow{At: c, Floor: room,
		Stair: flightOf(24, geom.NewVec(0, 12), geom.NewVec(0, -11.6))})
	at, ok := r.Board().Stand(c, cell.OnDeck)
	if !ok {
		t.Fatal("the room's floor a flight lands on has no place to stand told")
	}
	if at.Y != 67 || at.X < 68 || at.X > 92 {
		t.Errorf("whoever comes up stands at %v, want on the landing before the head, at y 67", at)
	}
}
