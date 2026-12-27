package buildings_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/cond"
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
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/sector"
)

const (
	cellSize = 32
	// 4 by 2 sectors of 16 cells
	cols, rows   = 64, 32
	width        = cols * cellSize
	height       = rows * cellSize
	frame        = time.Second / 60
	foldAfter    = 500 * time.Millisecond
	townKind     = "town"
	townRole     = "town"
	houseKind    = "house"
	tenementKind = "tenement"
	cabinKind    = "cabin"
	lodgeKind    = "lodge"
)

// oneStageGame is a game of stage alone, its work shared by as many goroutines as workers says,
// zero as many as there are CPUs
type oneStageGame struct {
	stage   game.Stage
	workers int
}

func (g oneStageGame) Props() game.Props { return game.Props{Workers: g.workers} }

func (g oneStageGame) Stages() (map[string]game.Stage, string) {
	return map[string]game.Stage{g.stage.Name(): g.stage}, g.stage.Name()
}

type townRow struct{}

// houses is a town over the whole world whose buildings stand as its sectors unfold
type houses struct{}

var (
	_ buildings.Figure = houses{}
	_ buildings.Ruled  = houses{}
)

func (houses) Rules(p *buildings.Plugin) {
	p.World().Roles().Define(townRole, act.Branch[world.Unfold]{
		Name: "its buildings stand",
		When: cond.Self.If(cond.Always),
		Then: act.Self.Do(buildings.Raise{}),
	})
}

func (houses) Define(p *buildings.Plugin) {
	p.Types().Define(houseKind, buildings.Spec{
		Storey: 10,
		Floors: 2,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 1}},
	})
	p.Types().Define(tenementKind, buildings.Spec{
		Storey: 10,
		Floors: 2,
		Kit:    buildings.Kit{Bay: 10, Roof: buildings.Hip, Pitch: 0.5},
	})
	// the model of a house 3 by 4 m, a leaf a metre wide hung in the middle of its front
	glb, err := os.ReadFile(filepath.Join(testdata, "house.glb"))
	if err != nil {
		panic(err)
	}
	cabin := model.Must(glb).Scaled(4)
	p.Types().Define(cabinKind, buildings.Spec{Mesh: cabin})
	p.Types().Define(lodgeKind, buildings.Spec{Mesh: cabin, Shut: true})
	rooms, err := os.ReadFile(filepath.Join(testdata, "rooms.glb"))
	if err != nil {
		panic(err)
	}
	p.Types().Define(twoRoomsKind, buildings.Spec{Mesh: model.Must(rooms).Scaled(4)})
	storeys, err := os.ReadFile(filepath.Join(testdata, "storeys.glb"))
	if err != nil {
		panic(err)
	}
	p.Types().Define(storeysKind, buildings.Spec{Mesh: model.Must(storeys).Scaled(4)})
	w := p.World()
	kind.Define[townRow](w.Kinds(), townKind, kind.Spec{
		comp.Const(world.Position{
			AABB: plane.NewAABB(geom.NewVec(width/2-8, height/2-8), 16, 16),
		}),
		comp.Const(world.Velocity{}),
		comp.Const(world.Aggregate{}),
		comp.Const(world.Field{Size: geom.NewVec(width, height)}),
		ceremony.Plays(w.Roles().Named(townRole)),
	})
}

// town is a world of 4 by 2 sectors, a town over all of it and a camera seeing every sector
type town struct {
	b   *board.Plugin
	ecs *goke.ECS
	w   *world.Plugin
	p   *buildings.Plugin
	cam camera.Camera

	stood *goke.Query
	base  goke.Comp[world.Base]
	z     goke.Comp[world.Z]
	stand goke.Comp[world.Stand]
	of    goke.Comp[world.PartOf]

	doors  *goke.Query
	socket goke.Comp[world.Socket]
	leaf   goke.Comp[buildings.Leaf]
	rooms  *goke.Query
}

var _ sector.Observers = (*town)(nil)

func (g *town) Observers(each func(cam camera.Camera)) { each(g.cam) }

func (g *town) SetupSystems() []goke.System {
	return []goke.System{goke.SystemFn{OnInit: func(si *goke.SysInit) {
		g.stood = si.NewQueryBuilder(&g.base, &g.z, &g.stand, &g.of).Build()
		g.doors = si.NewQueryBuilder(&g.socket, &g.leaf).Build()
		g.rooms = si.NewQueryBuilder().Include(goke.Include[interiors.Room]()).Build()
	}}}
}

func newTown(t *testing.T, rows ...buildings.Row) *town {
	t.Helper()
	stood := make([]built, len(rows))
	for i, r := range rows {
		stood[i] = built{kind: houseKind, row: r}
	}
	return newTownOf(t, stood...)
}

// built is a building a town stands: its kind and its line
type built struct {
	kind string
	row  buildings.Row
}

func newTownOf(t *testing.T, stood ...built) *town {
	t.Helper()
	g, eng := townOf(stood...)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return g
}

// townOf is a town of the buildings stood and its engine, to be set up afresh or from a save
func townOf(stood ...built) (*town, *engine.Engine) {
	g := &town{}
	g.cam = cameratest.Showing(cameratest.NewFromSpace(width, height, 0))
	g.cam.SetViewport(100, 100)
	g.zoom(townStandard)
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("town").
		World(world.Config{
			Space:    world.SpaceCfg{Width: width, Height: height},
			Entities: world.EntitiesCfg{MaxCount: 1024, MinSize: 1, MaxSize: 64},
			Heights:  true,
			Sectors:  world.SectorsCfg{Buckets: 4},
			LOD: lod.Ladder{
				Scales: [lod.Levels - 1]float32{3.2, 1.6, 0.8, 0.4},
				Fold:   float32(foldAfter.Seconds()),
			},
		}).
		Plugins(func(w *world.Plugin) {
			g.w = w
			m := motion.NewPlugin(w)
			gr := grid.DefaultGrids{}.Square(cols, rows, cellSize)
			b := board.NewPlugin(gr, &cell.MultipleOccupancy{}, w).
				WithMotion(m, cell.DefaultHiking)
			b.Write().Board().SetAll(cell.Kind{Pace: 1, Allows: cell.Land})
			g.b = b
			g.p = buildings.NewPlugin(w, b)
			w.Write().Observe(g)
			update = func(rc goke.RunCtx, d time.Duration) {
				w.RunPlan(rc, d)
				g.p.RunPlan(rc, d)
				m.RunPlan(rc, d)
				b.RunPlan(rc, d)
				rc.Sync()
			}
		}).
		Figures(func() { g.p.Figures(houses{}) }).
		Effects(func(ctx game.Initializer) {
			g.ecs = ctx.ECS()
			ctx.Setup(g)
		}).
		Spawn(func() {
			g.w.Write().Seed(kind.Named[townRow](g.w.Kinds(), townKind).Entry(townRow{}))
			for _, b := range stood {
				g.p.Write().Stand(b.kind, b.row)
			}
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	return g, engine.NewEngine(oneStageGame{stage: st})
}

func (g *town) zoom(zoom float32) {
	g.cam.ZoomIn(zoom/g.cam.Zoom(), 0, 0)
	g.cam.CenterOn(width/2, height/2, 0)
}

// how the town's camera sees it: at the close scale, at the standard one, from afar
const (
	townNear     = 2
	townStandard = 0.5
	townFar      = 0.05
)

// seenSo is how a town is seen in turn and for how long, and what stands of a house there: its
// buildings and its rooms
type seenSo struct {
	zoom         float32
	d            time.Duration
	stood, rooms int
}

// nearAndPast are a town seen near, at the standard scale, from afar and near again, what of a
// house of rooms stands at each: rooms only near, the building wherever its settlement unfolds
func nearAndPast(rooms int) []seenSo {
	return []seenSo{
		{townNear, 200 * time.Millisecond, 1, rooms},
		{townStandard, foldAfter + time.Second, 1, 0},
		{townFar, foldAfter + time.Second, 0, 0},
		{townNear, 200 * time.Millisecond, 1, rooms},
	}
}

func (g *town) run(d time.Duration) {
	for range int(d / frame) {
		g.ecs.Tick(frame)
	}
}

type standing struct {
	box   plane.AABB
	z     world.Z
	stand world.Stand
}

func (g *town) standing() []standing {
	var out []standing
	for g.stood.All(); g.stood.Next(); {
		cur := g.stood.Cursor()
		zs, stands := g.z.Slice(cur), g.stand.Slice(cur)
		for i, b := range g.base.Slice(cur) {
			out = append(out, standing{box: b.Pos.AABB, z: zs[i], stand: stands[i]})
		}
	}
	return out
}

func TestRaise_StandsTheBuildingsOfASectorAsItUnfoldsAndTheyGoAsItFolds(t *testing.T) {
	g := newTown(t,
		buildings.Row{Mid: [2]float32{300, 200}, Size: [2]float32{40, 20}, Turn: 90, Floors: 3},
		buildings.Row{Mid: [2]float32{1500, 800}, Size: [2]float32{30, 30}},
	)
	g.run(200 * time.Millisecond)
	got := g.standing()
	if len(got) != 2 {
		t.Fatalf("%d buildings stand in a town seen near, want its two", len(got))
	}
	for _, b := range got {
		mid := world.Position{AABB: b.box}.Center()
		switch {
		case f32.Abs(mid.X-300) < 1 && f32.Abs(mid.Y-200) < 1:
			// turned a quarter its box is 20 by 40; three storeys of 10 and half its roof of 10
			if f32.Abs(b.box.Size.X-20) > 1e-3 || f32.Abs(b.box.Size.Y-40) > 1e-3 ||
				b.z.Height != 35 || b.stand != (world.Stand{Length: 40, Width: 20}) {
				t.Errorf("the house turned stands %v, %v high over %v", b.box, b.z.Height, b.stand)
			}
		case f32.Abs(mid.X-1500) < 1 && f32.Abs(mid.Y-800) < 1:
			if b.z.Height != 27.5 {
				t.Errorf("a house of no word stands %v high, want the kind's two storeys and "+
					"half its roof", b.z.Height)
			}
		default:
			t.Errorf("a building stands at %v, where the town has none", mid)
		}
	}
	g.zoom(townFar)
	g.run(foldAfter + time.Second)
	if n := len(g.standing()); n != 0 {
		t.Errorf("%d buildings stand in a town seen from afar, want them folded", n)
	}
}

func TestResources_TheBuildingsStandingComeBackWithALoad(t *testing.T) {
	t.Chdir(t.TempDir())
	rows := []buildings.Row{
		{Mid: [2]float32{300, 200}, Size: [2]float32{40, 20}, Turn: 90, Floors: 3},
		{Mid: [2]float32{1500, 800}, Size: [2]float32{30, 30}},
	}
	var stood []built
	for _, r := range rows {
		stood = append(stood, built{kind: houseKind, row: r})
	}
	g, eng := townOf(stood...)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	g.p.Write().OpenRoomsBehind(false)
	g.run(frame)
	saved := g.p.Standing()
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, loaded := townOf(stood...)
	if err := loaded.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := loaded.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	if got := again.p.Standing(); !reflect.DeepEqual(got, saved) || len(saved) != 2 {
		t.Errorf("loaded %v, saved %v", got, saved)
	}
	if want := (buildings.Settings{ShutBehind: true}); again.p.Res.Settings != want {
		t.Errorf("the settings loaded %+v, saved %+v", again.p.Res.Settings, want)
	}
}

func TestResources_ABuildingOnAnOutlineOfItsOwnComesBackOnItWithALoad(t *testing.T) {
	t.Chdir(t.TempDir())
	ell := buildings.Row{
		Ring:   [][2]float32{{280, 180}, {340, 180}, {340, 200}, {310, 200}, {310, 230}, {280, 230}},
		Doors:  [][2]float32{{310, 180}},
		Floors: 3,
	}
	stood := []built{
		{kind: houseKind, row: buildings.Row{Mid: [2]float32{1500, 800}, Size: [2]float32{30, 30}}},
		{kind: tenementKind, row: ell},
	}
	g, eng := townOf(stood...)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	g.run(frame)
	saved := g.p.Standing()
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, loaded := townOf(stood...)
	if err := loaded.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := loaded.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	if got := again.p.Standing(); !reflect.DeepEqual(got, saved) {
		t.Errorf("loaded %v, saved %v", got, saved)
	}
	rings := again.p.Res.Rings
	if len(rings) != 1 || !reflect.DeepEqual(rings[0], ell.Ring) ||
		!reflect.DeepEqual(again.p.Res.Doors, [][][2]float32{ell.Doors}) {
		t.Fatalf("loaded the outlines %v and the doors %v, want the L's alone", rings,
			again.p.Res.Doors)
	}
	// the box round it, by which it lies in the world: 60 by 50 round (310, 205)
	if n := again.lying(335, 225); n != 0 {
		t.Errorf("%d buildings lie in the L's notch, want none: it lies by its outline", n)
	}
	if n := again.lying(295, 220); n != 1 {
		t.Errorf("%d buildings lie in the L's wing, want it", n)
	}
}

func (g *town) lying(x, y float32) int {
	n := 0
	outlines := g.b.Read(0).World().Read(0).Outlines()
	outlines.At(geom.NewVec(x, y), uint8(cell.OnGround), func(l outline.Laid) bool {
		if outlines.Name(l.Kind) == buildings.Outline {
			n++
		}
		return true
	})
	return n
}

func TestOutline_ABuildingStandingLiesOnTheBoardByItsWallsTurnedAsItIs(t *testing.T) {
	t.Chdir(t.TempDir())
	house := built{kind: houseKind, row: buildings.Row{Mid: [2]float32{300, 200},
		Size: [2]float32{40, 20}, Turn: 90, Floors: 3}}
	g, eng := townOf(house)
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	for _, c := range []struct {
		x, y float32
		want int
	}{{300, 200, 1}, {300, 215, 1}, {315, 200, 0}, {600, 600, 0}} {
		if got := g.lying(c.x, c.y); got != c.want {
			t.Errorf("at %v, %v lie %d buildings, want %d", c.x, c.y, got, c.want)
		}
	}
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, loaded := townOf(house)
	if err := loaded.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := loaded.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	if got := again.lying(300, 200); got != 1 {
		t.Errorf("after a load %d buildings lie where one stands", got)
	}
}

func TestRaise_AModelsDoorStandsWithItsBuildingItsLeafHungAsItsKindSaysAndGoesWithIt(t *testing.T) {
	g := newTownOf(t,
		built{kind: cabinKind, row: buildings.Row{Mid: [2]float32{300, 200}, Turn: 90}},
		built{kind: lodgeKind, row: buildings.Row{Mid: [2]float32{1500, 800}}},
	)
	g.run(200 * time.Millisecond)
	var sockets []world.Socket
	for g.doors.All(); g.doors.Next(); {
		sockets = append(sockets, g.socket.Slice(g.doors.Cursor())...)
	}
	if len(sockets) != 2 {
		t.Fatalf("%d doors stand in a town seen near, want one a model", len(sockets))
	}
	near := func(a geom.Vec, x, y float32) bool {
		return f32.Abs(a.X-x) < 1e-2 && f32.Abs(a.Y-y) < 1e-2
	}
	for _, s := range sockets {
		// the model's front 6.4 before its middle, the way it is turned
		turned := near(s.At, 300, 206.4) && near(s.Way, 0, 1)
		straight := near(s.At, 1506.4, 800) && near(s.Way, 1, 0)
		if !turned && !straight || s.Width != 4 {
			t.Errorf("a door %v wide opens at %v the way %v", s.Width, s.At, s.Way)
		}
	}
	// open, the first's leaf stands out of its wall from its jamb, a wall to a body
	r := g.w.Read(0)
	open := buildings.FreeDoor(r.SectorOf(300, 200), 0)
	shut := buildings.FreeDoor(r.SectorOf(1500, 800), 0)
	wall, hangs := g.p.LeafWall(open)
	if turn, _ := g.p.Swung(open); turn != 1 || !hangs || !near(wall.A, 298, 206) ||
		!near(wall.B, 298, 210) {
		t.Errorf("the open door's leaf stands as the wall %v to %v, want it out of its jamb",
			wall.A, wall.B)
	}
	if turn, known := g.p.Swung(shut); !known || turn != 0 {
		t.Errorf("the lodge's door has swung %v open, want it hung shut", turn)
	}
	if _, hangs := g.p.LeafWall(shut); hangs {
		t.Error("a shut door's leaf is a wall to a body, want none")
	}
	g.zoom(townFar)
	g.run(foldAfter + time.Second)
	n := 0
	for g.doors.All(); g.doors.Next(); {
		n += len(g.doors.Cursor().IDs)
	}
	if n != 0 {
		t.Errorf("%d doors stand in a town seen from afar, want them gone with their buildings", n)
	}
}
