package buildings_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// the house of two rooms side by side (testdata/rooms.glb), a metre 4 units on cells of 8 m:
// standing at (80, 96) unturned its west room lies on the cell (2, 3), its east one on (2, 2),
// its door in the middle of the first's eastern edge, at (96, 112), a door between the two
const (
	twoRoomsKind = "two rooms"
	walkerKind   = "walker"
)

var twoRoomsAt = [2]float32{80, 96}

// the models' folder, wherever a test saving a game works
var testdata, _ = filepath.Abs("testdata")

type twoRooms struct {
	shut   bool
	stairs float32
	// the ring of a path its door's socket is joined to; none, nothing is
	path []geom.Vec
	// the model's file under testdata; none, the house of two rooms'
	file string
	// the rings of what else stands round it for good
	blocks [][]geom.Vec
	// how many numbers the board keeps for rooms hung on its lattice; none, it hangs none
	hung int
	// how many units a metre of its model stands; none, 4
	scale float32
	// its door's leaf opening into the room
	inward bool
	// standing in no settlement, so never an entity
	alone bool
	// its lodge's work done by one goroutine: no pool's goroutine keeps it alive once let go, a
	// sweep making thousands
	lone bool
	// how far across the lodge's world's entities reach at the most; none, 64
	reach uint32
}

// what a path lies in the world as, the door's socket joined to it, and what else stands
const (
	pathOutline  = "path"
	blockOutline = "block"
)

var _ buildings.Figure = twoRooms{}

func (r twoRooms) Define(p *buildings.Plugin) {
	file := r.file
	if file == "" {
		file = "rooms.glb"
	}
	glb, err := os.ReadFile(filepath.Join(testdata, file))
	if err != nil {
		panic(err)
	}
	scale := r.scale
	if scale == 0 {
		scale = 4
	}
	p.Types().Define(twoRoomsKind, buildings.Spec{
		Mesh:   model.Must(glb).Scaled(scale).Glazed("glass"),
		Shut:   r.shut,
		Stairs: r.stairs,
		Inward: r.inward,
	})
}

type walkerRow struct {
	At     geom.Vec
	Target cell.ID
	// the level of the target's cell it is sent to; zero, either
	On navigation.Level
	// then, where Back, it goes on to Out on the ground
	Back bool
	Out  cell.ID
	// walked north by hand, or the way Face where it says, sent nowhere
	Driven bool
	Face   geom.Vec
	// as tall as 2.4 m
	Tall bool
	// half a metre across, through a door a metre wide turned 30 degrees off its box's sides
	Slim bool
}

// a walker as tall as 2.4 m walked by hand
const tallDrivenKind = "tall driven"

type walkers struct{}

var _ board.Figure = walkers{}

// a walker walked north by hand, and a walker 2.4 m tall
const (
	drivenKind = "driven"
	tallKind   = "tall"
	slimKind   = "slim"
)

func (walkers) Define(b *board.Plugin) {
	steer := steering.Steering{MaxSpeed: 24, Accel: 48, Brake: 96, V0: 12, TurnRate: 0.15}
	board.NewUnits(b, board.Shape{Size: 3, Height: 7},
		func(r walkerRow) geom.Vec { return r.At }).Define(drivenKind,
		unit.Mover{Domain: cell.Land}, steer,
		comp.Load(func(r walkerRow) steering.Driven {
			face := r.Face
			if face == (geom.Vec{}) {
				face = geom.NewVec(0, -1)
			}
			return steering.Driven{Ahead: 1, Face: face, Held: time.Hour}
		}))
	board.NewUnits(b, board.Shape{Size: 3, Height: 9.6},
		func(r walkerRow) geom.Vec { return r.At }).Define(tallDrivenKind,
		unit.Mover{Domain: cell.Land}, steer,
		comp.Load(func(r walkerRow) steering.Driven {
			return steering.Driven{Ahead: 1, Face: r.Face, Held: time.Hour}
		}))
	sent := comp.Load(func(r walkerRow) navigation.MoveOrder {
		o := navigation.MoveOrder{Target: r.Target, Level: r.On}
		if r.Back {
			o.Enqueue(navigation.Goal{Cell: r.Out, Level: navigation.OnGround})
		}
		return o
	})
	board.NewUnits(b, board.Shape{Size: 3, Height: 7},
		func(r walkerRow) geom.Vec { return r.At }).Define(walkerKind,
		unit.Mover{Domain: cell.Land},
		steering.Steering{MaxSpeed: 24, Accel: 48, Brake: 96, V0: 12, TurnRate: 0.15}, sent)
	board.NewUnits(b, board.Shape{Size: 3, Height: 9.6},
		func(r walkerRow) geom.Vec { return r.At }).Define(tallKind,
		unit.Mover{Domain: cell.Land}, steer, sent)
	board.NewUnits(b, board.Shape{Size: 2, Height: 7},
		func(r walkerRow) geom.Vec { return r.At }).Define(slimKind,
		unit.Mover{Domain: cell.Land}, steer, sent)
}

func (walkers) Look(*world.Atlas, *world.Plugin) {}

// settled is a settlement over the whole of a square world side wide: its buildings raised as
// its sectors unfold
type settled struct{ side float32 }

type settledRow struct{}

const (
	settledKind = "settled"
	settledRole = "settled"
)

var (
	_ buildings.Figure = settled{}
	_ buildings.Ruled  = settled{}
)

func (settled) Rules(p *buildings.Plugin) {
	p.World().Roles().Define(settledRole, act.Branch[world.Unfold]{
		Name: "its buildings stand",
		When: cond.Self.If(cond.Always),
		Then: act.Self.Do(buildings.Raise{}),
	})
}

func (s settled) Define(p *buildings.Plugin) {
	w := p.World()
	kind.Define[settledRow](w.Kinds(), settledKind, kind.Spec{
		comp.Const(world.Position{
			AABB: plane.NewAABB(geom.NewVec(s.side/2-8, s.side/2-8), 16, 16),
		}),
		comp.Const(world.Velocity{}),
		comp.Const(world.Aggregate{}),
		comp.Const(world.Field{Size: geom.NewVec(s.side, s.side)}),
		ceremony.Plays(w.Roles().Named(settledRole)),
	})
}

// settle seeds the settlement over a world side wide
func settle(w *world.Plugin) {
	w.Write().Seed(kind.Named[settledRow](w.Kinds(), settledKind).Entry(settledRow{}))
}

// lodge is a board of 8 by 8 cells of 32 on ground as heights has it, the house of two rooms
// standing as rows say and walkers sent off; it is every one of a world's plugins a walker
// needs, wired as a game wires them
type lodge struct {
	ecs *goke.ECS
	w   *world.Plugin
	b   *board.Plugin
	p   *buildings.Plugin
	g   grid.Lattice
	// the walkers sent once the house's rooms are laid
	sending []walkerRow
	// the camera seeing the world cut into sectors
	cam camera.Camera

	walkers *goke.Query
	base    goke.Comp[world.Base]
	z       goke.Comp[world.Z]
	order   goke.OptComp[navigation.MoveOrder]
	inside  goke.OptComp[interiors.Inside]

	wholes  *goke.Query
	roof    goke.Comp[light.Shelter]
	wholeZ  goke.Comp[world.Z]
	pieces  *goke.Query
	piece   goke.Comp[world.PieceOf]
	on      goke.Comp[cell.On]
	floor   goke.Comp[cell.Floor]
	doors   *goke.Query
	socket  goke.Comp[world.Socket]
	leaf    goke.Comp[buildings.Leaf]
	landing *goke.Query
	landOn  goke.Comp[cell.On]
	stair   goke.Comp[cell.Stair]
	driven  *goke.Query
	hand    goke.Comp[steering.Driven]
	// the parts of the settlement standing
	parted *goke.Query
}

func (l *lodge) SetupSystems() []goke.System {
	return []goke.System{goke.SystemFn{OnInit: func(si *goke.SysInit) {
		l.walkers = si.NewQueryBuilder(&l.base, &l.z).Optional(&l.order).Optional(&l.inside).
			Include(goke.Include[unit.Mover]()).Build()
		l.wholes = si.NewQueryBuilder(&l.roof, &l.wholeZ).
			Include(goke.Include[interiors.Room]()).Build()
		l.pieces = si.NewQueryBuilder(&l.piece, &l.on, &l.floor).Build()
		l.doors = si.NewQueryBuilder(&l.socket, &l.leaf).Build()
		l.landing = si.NewQueryBuilder(&l.landOn, &l.stair).Build()
		l.driven = si.NewQueryBuilder(&l.hand).Build()
		l.parted = si.NewQueryBuilder().With(goke.Include[world.PartOf]()).Build()
	}}}
}

// LoadComps lists the players' owner family, which selection reads and the players plugin lists
// in a game: a lodge saved loads
func (l *lodge) LoadComps() []goke.CompToken {
	return []goke.CompToken{goke.LoadComp[tag.Tags[owner.Family]]()}
}

var _ sector.Observers = (*lodge)(nil)

// Observers is the lodge's camera.
func (l *lodge) Observers(each func(cam camera.Camera)) { each(l.cam) }

// how near the lodge's camera sees its world, at the close scale (closeLadder), at the standard
// one past it, and far off, every settlement folded
const (
	near     = 8
	standard = 3
	far      = 0.01
)

// closeLadder is a lodge's ladder: the close scale from 4 shown pixels a unit, the standard one
// from 2, a sector leaving the close scale and a settlement folding a few steps after
var closeLadder = lod.Ladder{Scales: [lod.Levels - 1]float32{6, 4, 2, 1}, Fold: 0.05}

// zoom has the lodge's camera show the world at zoom about its middle
func (l *lodge) zoom(zoom float32) {
	l.cam.ZoomIn(zoom/l.cam.Zoom(), 0, 0)
	l.cam.CenterOn(128, 128, 0)
}

// face has every walker walked by hand walk the way face from now on
func (l *lodge) face(face geom.Vec) {
	for l.driven.All(); l.driven.Next(); {
		hands := l.hand.Slice(l.driven.Cursor())
		for i := range hands {
			hands[i].Face = face
		}
	}
}

func newLodge(t *testing.T, kind twoRooms, heights func(geom.Vec) float32,
	rows []buildings.Row, sent ...walkerRow) *lodge {
	t.Helper()
	l, eng := lodgeOf(kind, heights, rows, sent...)
	if err := l.init(eng); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return l
}

// init sets the lodge off fresh: its settlement unfolded and the house's rooms laid near, then
// the walkers sent
func (l *lodge) init(eng *engine.Engine) error {
	if err := eng.Init(); err != nil {
		return err
	}
	l.run(settling)
	units := board.NewUnits(l.b, board.Shape{}, func(r walkerRow) geom.Vec { return r.At })
	for _, r := range l.sending {
		name := walkerKind
		switch {
		case r.Driven && r.Tall:
			name = tallDrivenKind
		case r.Driven:
			name = drivenKind
		case r.Tall:
			name = tallKind
		case r.Slim:
			name = slimKind
		}
		l.w.Write().Spawn(units.Named(name).Entry(r))
	}
	l.run(frame)
	return nil
}

// how long a world takes to hold its sectors near, its settlement to unfold and its buildings'
// rooms to be laid
const settling = 3 * frame

// lodgeOf is the lodge newLodge makes and its engine, not yet set off: to set off fresh (init)
// or from a save
func lodgeOf(kind twoRooms, heights func(geom.Vec) float32, rows []buildings.Row,
	sent ...walkerRow) (*lodge, *engine.Engine) {
	l := &lodge{g: grid.DefaultGrids{}.Square(8, 8, 32), sending: sent}
	if kind.hung > 0 {
		l.g = grid.DefaultGrids{}.Roomed(l.g, kind.hung)
	}
	// 2 by 2 sectors of 4 cells, a bucket each
	reach := kind.reach
	if reach == 0 {
		reach = 64
	}
	cfg := world.Config{
		Space:    world.SpaceCfg{Width: 256, Height: 256},
		Entities: world.EntitiesCfg{MaxCount: 256, MinSize: 1, MaxSize: reach},
		Heights:  true,
		Sectors:  world.SectorsCfg{Buckets: 1},
		LOD:      closeLadder,
	}
	l.cam = cameratest.Showing(cameratest.NewFromSpace(256, 256, 0))
	l.cam.SetViewport(100, 100)
	l.zoom(near)
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("lodge").
		World(cfg).
		Plugins(func(w *world.Plugin) {
			l.w = w
			w.Write().Observe(l)
			m := motion.NewPlugin(w)
			c := collision.NewPlugin(w, m)
			b := board.NewPlugin(l.g, &cell.MultipleOccupancy{}, w).
				WithMotion(m, cell.DefaultHiking).WithCollision(c)
			b.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			l.b = b
			topo := topography.NewPlugin(w, b, nil, topography.Config{})
			topo.Write().Relief().SetHeights(heights)
			rooms := interiors.NewPlugin(w, b)
			l.p = buildings.NewPlugin(w, b).WithRooms(rooms).WithCollision(c)
			w.Write().Outlines().Kind(pathOutline)
			w.Write().Outlines().Kind(blockOutline)
			w.Write().Outlines().Fits(buildings.Door, pathOutline)
			sel := selection.NewPlugin(w)
			drive := driving.NewPlugin(w, m, sel).WithGround(b)
			nav := navigation.NewPlugin(b, w, m, sel, drive).WithCollision(c).
				WithSpacing(navigation.BodySpacing)
			update = func(rc goke.RunCtx, d time.Duration) {
				l.p.RunPlan(rc, d)
				w.RunPlan(rc, d)
				m.RunPlan(rc, d)
				c.RunPlan(rc, d)
				b.RunPlan(rc, d)
				rooms.RunPlan(rc, d)
				topo.RunPlan(rc, d)
				nav.RunPlan(rc, d)
				drive.RunPlan(rc, d)
				rc.Sync()
			}
		}).
		Figures(func() {
			l.p.Figures(kind, settled{side: 256})
			l.b.Figures(walkers{})
		}).
		Effects(func(ctx game.Initializer) {
			l.ecs = ctx.ECS()
			ctx.Setup(l)
		}).
		Spawn(func() {
			if !kind.alone {
				settle(l.w)
			}
			if outlines := l.w.Write().Outlines(); len(kind.path) > 0 {
				outlines.Lay(outline.Outline{Kind: outlines.Named(pathOutline), Ring: kind.path})
			}
			for _, ring := range kind.blocks {
				outlines := l.w.Write().Outlines()
				outlines.Lay(outline.Outline{Kind: outlines.Named(blockOutline), Ring: ring})
			}
			for _, r := range rows {
				l.p.Write().Stand(twoRoomsKind, r)
			}
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	workers := 0
	if kind.lone {
		workers = 1
	}
	return l, engine.NewEngine(oneStageGame{stage: st, workers: workers})
}

func flat(geom.Vec) float32 { return 0 }

// a room of the board as the lodge holds it: its whole's floor, room and shelter, and its cells'
// floors on the storey of rooms
type boardRoom struct {
	z       world.Z
	shelter light.Shelter
	floors  map[cell.ID]cell.Floor
}

func (l *lodge) rooms() []boardRoom {
	at := map[uint64]int{}
	var out []boardRoom
	for l.wholes.All(); l.wholes.Next(); {
		cur := l.wholes.Cursor()
		zs, roofs := l.wholeZ.Slice(cur), l.roof.Slice(cur)
		for i, id := range cur.IDs {
			at[uint64(id)] = len(out)
			out = append(out, boardRoom{z: zs[i], shelter: roofs[i],
				floors: map[cell.ID]cell.Floor{}})
		}
	}
	for l.pieces.All(); l.pieces.Next(); {
		cur := l.pieces.Cursor()
		ons, floors := l.on.Slice(cur), l.floor.Slice(cur)
		for i, p := range l.piece.Slice(cur) {
			if k, ok := at[uint64(p.Whole)]; ok && floors[i].Storey == buildings.RoomStorey {
				out[k].floors[ons[i].Cell] = floors[i]
			}
		}
	}
	return out
}

func (l *lodge) run(d time.Duration) {
	for range int(d / frame) {
		l.ecs.Tick(frame)
	}
}

func TestRooms_AModelSquareOnWholeCellsStandsARoomOfTheBoardAPlansRoomLinkedByItsDoors(
	t *testing.T) {
	l := newLodge(t, twoRooms{}, flat, []buildings.Row{{Mid: twoRoomsAt}})
	l.run(100 * time.Millisecond)
	rooms := l.rooms()
	if len(rooms) != 2 {
		t.Fatalf("the house of two rooms stands %d rooms on the board, want its two", len(rooms))
	}
	west, east := l.g.At(2, 3), l.g.At(2, 2)
	out, _ := grid.Direction(l.g, 1, 0)
	north, _ := grid.Direction(l.g, 0, -1)
	south, _ := grid.Direction(l.g, 0, 1)
	for _, r := range rooms {
		if len(r.floors) != 1 {
			t.Fatalf("a room stands on %d cells, want one: %+v", len(r.floors), r.floors)
		}
		// its walls a quarter of a metre thick, its room 2.9 m high over its threshold
		for c, f := range r.floors {
			if !f.Standing || f32.Abs(f.Walls-1) > 1e-3 || f32.Abs(f.Clear-11.6) > 1e-2 ||
				f.Height != 0 {
				t.Errorf("the room on %v stands %+v, want walls 1 thick and 11.6 of room "+
					"on the ground", c, f)
			}
			switch c {
			case west:
				if f.Links != 1<<out|1<<north || f.Door != (cell.Gap{Width: 4, Height: 8}) {
					t.Errorf("the west room links %b by a door %+v, want out east by its door "+
						"4 wide and 8 tall and north into the east room", f.Links, f.Door)
				}
				// its door, its pane, its lamp hung 2.6 m up
				sh := r.shelter
				if sh.Open != 2 || sh.Lamp == ([3]float32{}) || sh.LampOver != 10.4 ||
					sh.LampAt != geom.NewVec(80, 112) {
					t.Errorf("the west room is lit by %d openings and a lamp %v at %v, %v up; "+
						"want its door and its pane and a lamp at (80, 112), 10.4 up", sh.Open,
						sh.Lamp, sh.LampAt, sh.LampOver)
				}
				if d := sh.Openings[0]; d.Top != 8 || d.A.X != 96 || d.B.X != 96 {
					t.Errorf("the west room's first opening is %+v, want its door", d)
				}
			case east:
				if f.Links != 1<<south || f.Door.Width != 0 {
					t.Errorf("the east room links %b by a door %+v, want south into the west "+
						"room alone, no door out", f.Links, f.Door)
				}
				if r.shelter.Open != 1 || r.shelter.Lamp == ([3]float32{}) {
					t.Errorf("the east room is lit by %d openings and a lamp %v, want its pane "+
						"and a lamp", r.shelter.Open, r.shelter.Lamp)
				}
			default:
				t.Errorf("a room stands on %v, off the house", c)
			}
		}
	}
	var keys int
	for l.doors.All(); l.doors.Next(); {
		keys += len(l.doors.Cursor().IDs)
	}
	if turn, known := l.p.Swung(uint64(west)); keys != 1 || !known || turn != 1 {
		t.Errorf("%d doors stand, the one of the west room's cell swung %v (%v), want one, "+
			"hung open by its room's key", keys, turn, known)
	}
}

func TestRooms_AModelAskewOrOffWholeCellsStandsNone(t *testing.T) {
	for name, row := range map[string]buildings.Row{
		"turned":          {Mid: twoRoomsAt, Turn: 10},
		"off whole cells": {Mid: [2]float32{twoRoomsAt[0] + 8, twoRoomsAt[1]}},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, twoRooms{}, flat, []buildings.Row{row})
			l.run(100 * time.Millisecond)
			if rooms := l.rooms(); len(rooms) != 0 {
				t.Errorf("the house stands %d rooms on the board, want none", len(rooms))
			}
		})
	}
}

// walk ticks l for as long as d, reporting where the walker stood last, how high, and the first
// place it stood in a cell of in
func (l *lodge) walk(d time.Duration, in ...cell.ID) (last geom.Vec, z float32, first geom.Vec,
	entered bool) {
	for range int(d / frame) {
		l.ecs.Tick(frame)
		for l.walkers.All(); l.walkers.Next(); {
			cur := l.walkers.Cursor()
			zs := l.z.Slice(cur)
			for i, b := range l.base.Slice(cur) {
				last, z = b.Pos.Center(), zs[i].Altitude
				c, _ := l.g.CellAt(last)
				for _, room := range in {
					if c == room && !entered {
						first, entered = last, true
					}
				}
			}
		}
	}
	return last, z, first, entered
}

func TestRooms_AWalkerGoesInByTheOpenDoorAndOnByTheOneBetweenTheRoomsAndNotByAShutOne(
	t *testing.T) {
	start := walkerRow{At: geom.NewVec(176, 112), Target: grid.DefaultGrids{}.Square(8, 8, 32).
		At(2, 2)}
	l := newLodge(t, twoRooms{}, flat, []buildings.Row{{Mid: twoRoomsAt}}, start)
	west, east := l.g.At(2, 3), l.g.At(2, 2)
	last, _, first, entered := l.walk(30*time.Second, west, east)
	switch c, _ := l.g.CellAt(last); {
	case !entered:
		t.Fatalf("sent into the east room the walker stands at %v, never in the house", last)
	case f32.Abs(first.Y-112) > 2 || first.X < 94:
		t.Errorf("the walker came in at %v, want by the door at (96, 112)", first)
	case c != east:
		t.Errorf("the walker stands at %v, want in the east room", last)
	}
	l = newLodge(t, twoRooms{shut: true}, flat, []buildings.Row{{Mid: twoRoomsAt}}, start)
	if last, _, first, entered := l.walk(20*time.Second, west, east); entered {
		t.Errorf("the walker came in by a shut door at %v, stands at %v", first, last)
	}
}

// falling is ground sloping down eastward 2 a cell: 12 under the house's west wall, 10 under its
// door, 9 in the middle of the cell before it
func falling(p geom.Vec) float32 { return (256 - p.X) / 16 }

// a riser of the steps before the house's door, its door a metre wide
const stepRise = 0.72

// a walk up or down the steps before the house's door: whether it stood halfway along them,
// the most it rose or fell a tick
type stepWalk struct {
	halfway bool
	jump    float32
}

func TestRooms_TheStepsBeforeADoorOverTheGroundAreAFlightAWalkerClimbsInAndComesDown(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	west, before, out := g.At(2, 3), g.At(3, 3), g.At(6, 3)
	l := newLodge(t, twoRooms{stairs: 8}, falling, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: g.CellCenter(out), Target: west, Back: true, Out: out})
	l.run(frame)
	var flights int
	for l.landing.All(); l.landing.Next(); {
		cur := l.landing.Cursor()
		for i, st := range l.stair.Slice(cur) {
			flights++
			if c := l.landOn.Slice(cur)[i].Cell; c != before || st.Points != 2 ||
				st.Check() != nil || st.Line[0].X <= st.Line[1].X {
				t.Errorf("a flight %+v on %v, want one in the cell before the door climbing "+
					"west to it", st, c)
			}
		}
	}
	if flights != 1 {
		t.Fatalf("%d flights stand before the house's door, want its steps'", flights)
	}
	st, under, foot, head, ok := l.b.Read(0).Board().Stair(before, buildings.RoomStorey)
	if !ok || under != cell.OnGround || f32.Abs(head-12) > 1e-2 || foot > 10 {
		t.Fatalf("the board's flight before the door is %+v from %v, %v to %v up (%v); want "+
			"one from the ground to the threshold at 12", st, under, foot, head, ok)
	}
	var up, down stepWalk
	walk := &up
	last, inside := f32.Inf(1), false
	var at geom.Vec
	var z float32
	for range 60 * 60 {
		at, z, _, _ = l.walk(frame)
		if !f32.IsInf(last, 1) {
			walk.jump = max(walk.jump, f32.Abs(z-last))
		}
		last = z
		if f32.Abs(at.Y-112) < 3 && at.X > 98 && at.X < 108 && z > foot+0.5 && z < head-0.5 {
			walk.halfway = true
		}
		if c, _ := g.CellAt(at); c == west && f32.Abs(z-12) < 0.05 {
			inside, walk = true, &down
		}
	}
	switch c, _ := g.CellAt(at); {
	case !inside:
		t.Fatalf("sent into the room up the steps the walker stands at %v, %v up, never in it",
			at, z)
	case !up.halfway || up.jump > stepRise/8:
		t.Errorf("going in the walker stood halfway up the steps %v, rising %v a tick at the "+
			"most; want it up them step by step", up.halfway, up.jump)
	case c != out || f32.Abs(z-falling(at)) > 0.05:
		t.Errorf("sent out again the walker stands at %v, %v up, want on the ground of %v", at,
			z, out)
	case !down.halfway || down.jump > stepRise/8:
		t.Errorf("going out the walker stood halfway down the steps %v, falling %v a tick at "+
			"the most; want it down them step by step", down.halfway, down.jump)
	}
}

func TestRooms_AWalkerIsStoppedByTheWallBetweenTheRoomsButAtItsDoorAndByTheStepsSides(
	t *testing.T) {
	// the door between the rooms spans x 74 to 78 of the edge at y 96 they share
	for name, c := range map[string]struct {
		x      float32
		passes bool
	}{"by the door": {76, true}, "off it": {88, false}} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, twoRooms{}, flat, []buildings.Row{{Mid: twoRoomsAt}},
				walkerRow{At: geom.NewVec(c.x, 108), Driven: true})
			at, _, _, _ := l.walk(3 * time.Second)
			if through := at.Y < 94; through != c.passes {
				t.Errorf("walked north from the west room at x %v the walker stands at %v, "+
					"through the wall between the rooms %v, want %v", c.x, at, through, c.passes)
			}
		})
	}
	// the steps lie from x 96 to 103.4 along y 112, 6 wide
	l := newLodge(t, twoRooms{stairs: 8}, falling, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: geom.NewVec(100, 124), Driven: true})
	at, z, _, _ := l.walk(3 * time.Second)
	if at.Y < 115+1.5-0.1 || f32.Abs(z-falling(at)) > 0.05 {
		t.Errorf("walked north into the steps' side the walker stands at %v, %v up, want "+
			"stopped by it on the ground", at, z)
	}
}

func TestRooms_AreLaidWithTheirHouseAtTheCloseScaleAloneAndTakenDownPastIt(t *testing.T) {
	g := newTownOf(t, built{kind: twoRoomsKind, row: buildings.Row{Mid: twoRoomsAt}})
	for _, s := range nearAndPast(2) {
		g.zoom(s.zoom)
		g.run(s.d)
		// the door of a house of rooms is laid with them
		if n, doors, stood := countOf(g.rooms), countOf(g.doors), len(g.standing()); n != s.rooms ||
			doors != s.rooms/2 || stood != s.stood {
			t.Fatalf("seen at %v, the house stands as %d buildings, its rooms %d and its doors "+
				"%d; want %d, %d and %d", s.zoom, stood, n, doors, s.stood, s.rooms, s.rooms/2)
		}
	}
}

func TestRooms_AHouseOfTwoRoomsTurnedAsTheDemosIsEnteredByItsDoorIntoOneAndOnByTheDoorway(
	t *testing.T) {
	// turned 270 its front looks north: its west room of the plan on (3, 3), its door in the
	// middle of that cell's northern edge at (112, 96), its east room on (2, 3) past a doorway
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	front, second, out := g.At(3, 3), g.At(2, 3), g.At(3, 1)
	l := newLodge(t, twoRooms{}, flat, []buildings.Row{{Mid: [2]float32{96, 112}, Turn: 270}},
		walkerRow{At: g.CellCenter(out), Target: second})
	l.run(frame)
	north, _ := grid.Direction(g, 0, -1)
	west, _ := grid.Direction(g, -1, 0)
	east, _ := grid.Direction(g, 1, 0)
	links := map[cell.ID]cell.Links{}
	for _, r := range l.rooms() {
		for c, f := range r.floors {
			links[c] = f.Links
			if c == front && f.Door.Width != 4 || c != front && f.Door.Width != 0 {
				t.Errorf("the room on %v has a door %+v, want the front room's alone", c, f.Door)
			}
		}
	}
	if len(links) != 2 || links[front] != 1<<north|1<<west || links[second] != 1<<east {
		t.Fatalf("the house stands rooms linked %v, want the front room on %v out north and "+
			"west into the second on %v, and that back east", links, front, second)
	}
	last, _, first, entered := l.walk(30*time.Second, front, second)
	switch c, _ := g.CellAt(last); {
	case !entered:
		t.Fatalf("sent into the second room the walker stands at %v, never in the house", last)
	case f32.Abs(first.X-112) > 2 || first.Y > 99:
		t.Errorf("the walker came in at %v, want by the door at (112, 96)", first)
	case c != second:
		t.Errorf("the walker stands at %v, want in the second room", last)
	}
}

func TestRooms_TheStepsAlongTheWallTowardAPathAreAFlightAWalkerClimbsInAndComesDown(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	west, before := g.At(2, 3), g.At(3, 3)
	// a path lying north of the cell before the door, on the side away from the hinge of its
	// leaf, which swings out: the steps run down along the house's wall to it, not straight out
	path := []geom.Vec{
		geom.NewVec(97, 40),
		geom.NewVec(128, 40),
		geom.NewVec(128, 103),
		geom.NewVec(97, 103),
	}
	// a walker coming from the path and one from the other side
	for name, out := range map[string]cell.ID{"from the path": g.At(3, 0),
		"from the other side": g.At(3, 6)} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, twoRooms{stairs: 8, path: path}, falling,
				[]buildings.Row{{Mid: twoRoomsAt}},
				walkerRow{At: g.CellCenter(out), Target: west, Back: true, Out: out})
			l.run(frame)
			st, under, foot, head, ok := l.b.Read(0).Board().Stair(before,
				buildings.RoomStorey)
			// the house's wall at x 96, the steps 6 wide along it, their line 3 off it
			if !ok || under != cell.OnGround || st.Points != 2 || st.Check() != nil ||
				f32.Abs(st.Line[0].X-st.Line[1].X) > 1e-3 || f32.Abs(st.Line[0].X+13) > 1e-2 ||
				st.Line[0].Y >= st.Line[1].Y || f32.Abs(head-12) > 1e-2 || foot > 11 {
				t.Fatalf("the board's flight before the door is %+v from %v, %v to %v up "+
					"(%v); want one along the wall from the north climbing to the threshold "+
					"at 12", st, under, foot, head, ok)
			}
			m := g.CellCenter(before)
			x := m.X + st.Line[0].X
			y0, y1 := m.Y+st.Line[0].Y, m.Y+st.Line[1].Y
			var up, down stepWalk
			walk := &up
			last, inside := f32.Inf(1), false
			var at geom.Vec
			var z float32
			for range 60 * 60 {
				at, z, _, _ = l.walk(frame)
				if !f32.IsInf(last, 1) {
					walk.jump = max(walk.jump, f32.Abs(z-last))
				}
				last = z
				if f32.Abs(at.X-x) < 2 && at.Y > y0 && at.Y < y1 && z > foot+0.3 &&
					z < head-0.3 {
					walk.halfway = true
				}
				if c, _ := g.CellAt(at); c == west && f32.Abs(z-12) < 0.05 {
					inside, walk = true, &down
				}
			}
			switch c, _ := g.CellAt(at); {
			case !inside:
				t.Fatalf("sent into the room up the steps the walker stands at %v, %v up, "+
					"never in it", at, z)
			case !up.halfway || up.jump > stepRise/8:
				t.Errorf("going in the walker stood halfway up the steps %v, rising %v a tick "+
					"at the most; want it up them step by step", up.halfway, up.jump)
			case c != out || f32.Abs(z-falling(at)) > 0.05:
				t.Errorf("sent out again the walker stands at %v, %v up, want on the ground "+
					"of %v", at, z, out)
			case !down.halfway || down.jump > stepRise/8:
				t.Errorf("going out the walker stood halfway down the steps %v, falling %v a "+
					"tick at the most; want it down them step by step", down.halfway,
					down.jump)
			}
		})
	}
}
