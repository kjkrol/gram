package buildings_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/game"
	"github.com/kjkrol/gram/game/stage"
	"github.com/kjkrol/gram/internal/engine"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/sector"
)

// the house of two storeys (testdata/storeys.glb) standing on a board of a map's cells, a metre a
// unit: mosaic's level of decks with the house turned so its front, the model's x, looks 60
// degrees off the world's x towards its -y, its middle at (300, 318), north-east to the level's
// residential road along y 296
const (
	storeysTag  = "storeys"
	downhillTag = "downhill"
	mappedSide  = 592
	mappedWalk  = "mapped walker"
	upperMapped = float32(2.9)
)

// downhillAt is where a place of the frame of the house of two storeys standing with its door
// looking south, down the decks' slope, lies in the world: its middle at (300, 360), its front,
// the model's x, the world's y
func downhillAt(p [2]float32) geom.Vec { return geom.NewVec(300-p[1], 360+p[0]) }

// mappedAt is where a place of the house of two storeys' own frame lies in the world
func mappedAt(p [2]float32) geom.Vec {
	sin, cos := f32.Sincos(-60 * math.Pi / 180)
	return geom.NewVec(300+cos*p[0]-sin*p[1], 318+sin*p[0]+cos*p[1])
}

// the level of decks baked with the house of two storeys standing in it, once
var mappedFiles fs.FS

func storeysMesh(t *testing.T) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("testdata/storeys.glb")
	if err != nil {
		t.Fatal(err)
	}
	return model.Must(glb)
}

// a house of a model standing on a level of decks: its tag, its model's file, where a place of
// its frame lies in the world, half its outline along its x and y, metres, and its entrance
type bakedHouse struct {
	tag   string
	file  string
	at    func([2]float32) geom.Vec
	half  [2]float32
	enter [2]float32
}

// the houses of two storeys on the level of decks mappedLevel bakes
var storeysHouses = []bakedHouse{
	{storeysTag, "storeys.glb", mappedAt, [2]float32{4, 8}, [2]float32{4, 4}},
	{downhillTag, "storeys.glb", downhillAt, [2]float32{4, 8}, [2]float32{4, 4}},
}

// mappedLevel is mosaic's level of decks with the house of two storeys standing in it, its door
// at its entrance, baked with its rooms a cell each
func mappedLevel(t *testing.T) fs.FS { return bakedLevel(t, &mappedFiles, storeysHouses) }

// bakedLevel is mosaic's level of decks with houses standing in it, their doors at their
// entrances, baked with their rooms a cell each, once into kept
func bakedLevel(t *testing.T, kept *fs.FS, houses []bakedHouse) fs.FS {
	t.Helper()
	if *kept != nil {
		return *kept
	}
	src := fstest.MapFS{}
	for _, name := range []string{"level.yaml", "heights.png", "features.geojson"} {
		data, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", name))
		if err != nil {
			t.Fatal(err)
		}
		src[name] = &fstest.MapFile{Data: data}
	}
	mapped := func(p geom.Vec) string { return fmt.Sprintf("[%.4f, %.4f]", p.X, mappedSide-p.Y) }
	told := ""
	for _, h := range houses {
		var ring []string
		x, y := h.half[0], h.half[1]
		for _, c := range [][2]float32{{-x, -y}, {-x, y}, {x, y}, {x, -y}, {-x, -y}} {
			ring = append(ring, mapped(h.at(c)))
		}
		told += fmt.Sprintf(`{"type": "Feature", "id": "%s", "properties": {"building": %q},
		"geometry": {"type": "Polygon", "coordinates": [[%s, %s, %s, %s, %s]]}},
	{"type": "Feature", "id": "%s door", "properties": {"entrance": "yes", "width": "1"},
		"geometry": {"type": "Point", "coordinates": %s}},
	`, h.tag, h.tag, ring[0], ring[1], ring[2], ring[3], ring[4], h.tag,
			mapped(h.at(h.enter)))
	}
	data := src["features.geojson"].Data
	at := bytes.Index(data, []byte(`{"type":"Feature"`))
	if at < 0 {
		t.Fatal("the level's features begin with none")
	}
	src["features.geojson"] = &fstest.MapFile{Data: slices.Concat(data[:at], []byte(told),
		data[at:])}
	src["level.yaml"] = &fstest.MapFile{
		Data: append(slices.Clone(src["level.yaml"].Data), "\nmosaic:\n  roads: bands\n"...),
	}
	dir := t.TempDir()
	if err := mosaic.Cut(src, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	brd := worked.Lay(mappedSide, mappedSide)
	if brd == nil {
		brd = &site.Board{}
	}
	if err := mapfile.CutBoard(dir, "level.yaml", brd.Kept()); err != nil {
		t.Fatal(err)
	}
	laid, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	baking := mosaic.Baking{Models: map[string]model.Mesh{}}
	for _, h := range houses {
		glb, err := os.ReadFile(filepath.Join("testdata", h.file))
		if err != nil {
			t.Fatal(err)
		}
		baking.Models[h.tag] = model.Must(glb)
	}
	if err := mosaic.Bake(laid, worked.Roads, mappedSide, mappedSide, dir, "level.yaml",
		baking); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	err = fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(dir, path))
		files[path] = &fstest.MapFile{Data: raw}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	*kept = files
	return files
}

// mappedLodge is a world over a map's cells as a game wires it, the house of two storeys
// standing as its map tells and walkers of a man's size sent off
type mappedLodge struct {
	ecs *goke.ECS
	g   grid.Mapped
	w   *world.Plugin
	b   *board.Plugin
	p   *buildings.Plugin

	walkers *goke.Query
	base    goke.Comp[world.Base]
	z       goke.Comp[world.Z]
	order   goke.OptComp[navigation.MoveOrder]
	inside  goke.OptComp[interiors.Inside]
	pieces  *goke.Query
	piece   goke.Comp[world.PieceOf]
	on      goke.Comp[cell.On]
	floor   goke.Comp[cell.Floor]
	stair   goke.OptComp[cell.Stair]
	// the landings before doors, no rooms' pieces
	landings  *goke.Query
	landOn    goke.Comp[cell.On]
	landFloor goke.Comp[cell.Floor]
	landStair goke.Comp[cell.Stair]
	// the camera seeing the world cut into sectors
	cam camera.Camera
	// the parts of the settlement standing
	parted *goke.Query
}

var _ sector.Observers = (*mappedLodge)(nil)

// Observers is the lodge's camera.
func (l *mappedLodge) Observers(each func(cam camera.Camera)) { each(l.cam) }

// how near the mapped lodge's camera sees its world over the house, at the close scale of
// mappedLadder, and at the standard one past it
const (
	mappedNear     = 16
	mappedStandard = 3
)

// mappedLadder is a mapped lodge's ladder: the close scale from 6 shown pixels a metre, the
// standard one from 2, a sector leaving the close scale and a settlement folding a few steps
// after
var mappedLadder = lod.Ladder{Scales: [lod.Levels - 1]float32{12, 6, 2, 1}, Fold: 0.05}

// zoom has the mapped lodge's camera show the world at zoom about the house
func (l *mappedLodge) zoom(zoom float32) {
	l.cam.ZoomIn(zoom/l.cam.Zoom(), 0, 0)
	at := mappedAt([2]float32{0, 0})
	l.cam.CenterOn(at.X, at.Y, 0)
}

func (l *mappedLodge) run(d time.Duration) {
	for range int(d / frame) {
		l.ecs.Tick(frame)
	}
}

func (l *mappedLodge) laidOut() map[int]bool { return l.p.Res.Laid }

func (l *mappedLodge) SetupSystems() []goke.System {
	return []goke.System{goke.SystemFn{OnInit: func(si *goke.SysInit) {
		l.walkers = si.NewQueryBuilder(&l.base, &l.z).Optional(&l.order).Optional(&l.inside).
			Include(goke.Include[unit.Mover]()).Build()
		l.pieces = si.NewQueryBuilder(&l.piece, &l.on, &l.floor).Optional(&l.stair).Build()
		l.landings = si.NewQueryBuilder(&l.landOn, &l.landFloor, &l.landStair).
			Exclude(goke.Exclude[world.PieceOf]()).Build()
		l.parted = si.NewQueryBuilder().With(goke.Include[world.PartOf]()).Build()
	}}}
}

// mappedHouses are the houses of a level of decks as they were made, a metre a unit, and walkers
// 0.6 m wide and 1.75 m tall going 5 m/s
type mappedHouses []bakedHouse

func (houses mappedHouses) Define(p *buildings.Plugin) {
	for _, h := range houses {
		glb, err := os.ReadFile(filepath.Join("testdata", h.file))
		if err != nil {
			panic(err)
		}
		p.Types().Define(h.tag, buildings.Spec{Mesh: model.Must(glb).Glazed("glass"),
			Inward: true, Stairs: 1.5})
	}
}

type mappedWalkers struct{}

func (mappedWalkers) Define(b *board.Plugin) {
	board.NewUnits(b, board.Shape{Size: 0.6, Height: 1.75},
		func(r walkerRow) geom.Vec { return r.At }).Define(mappedWalk,
		unit.Mover{Domain: cell.Land},
		steering.Steering{MaxSpeed: 5, Accel: 10, Brake: 20, V0: 2.5, TurnRate: 0.15},
		comp.Load(func(r walkerRow) navigation.MoveOrder {
			o := navigation.MoveOrder{Target: r.Target, Level: r.On}
			if r.Back {
				o.Enqueue(navigation.Goal{Cell: r.Out, Level: navigation.OnGround})
			}
			return o
		}))
}

func (mappedWalkers) Look(*world.Atlas, *world.Plugin) {}

// the kinds of the map's cells, by the map's numbers, a walker going on all but the sea
var mappedKinds = []string{"lane", "pavement", "verge", "middle", "sector", "island", "bank",
	"separator", "islet", "square", "pedestrian", "footway", "green", "track", "crossing", "steps",
	"car park", "building", "ground", "sea"}

func newMappedLodge(t *testing.T, sent ...walkerRow) *mappedLodge {
	t.Helper()
	return newBakedLodge(t, mappedLevel(t), storeysHouses, sent...)
}

// newBakedLodge is the world over the level of decks baked with houses standing in it, cut into
// sectors a bucket each and seen near the house by a camera
func newBakedLodge(t *testing.T, baked fs.FS, houses []bakedHouse,
	sent ...walkerRow) *mappedLodge {
	t.Helper()
	return newBakedLodgeAt(t, baked, houses, mappedNear, sent...)
}

// newBakedLodgeAt is newBakedLodge, its camera seeing the house at zoom from the first
func newBakedLodgeAt(t *testing.T, baked fs.FS, houses []bakedHouse, zoom float32,
	sent ...walkerRow) *mappedLodge {
	t.Helper()
	level, err := mapfile.Load(baked, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	l := &mappedLodge{g: g}
	cfg := world.Config{
		Space:    world.SpaceCfg{Width: mappedSide, Height: mappedSide},
		Entities: world.EntitiesCfg{MaxCount: 256, MinSize: 0, MaxSize: 32},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
		Sectors:  world.SectorsCfg{Buckets: 1},
		LOD:      mappedLadder,
	}
	l.cam = cameratest.Showing(cameratest.NewFromSpace(mappedSide, mappedSide, 0))
	l.cam.SetViewport(100, 100)
	l.zoom(zoom)
	var p *buildings.Plugin
	var update func(goke.RunCtx, time.Duration)
	st := stage.New("mapped lodge").
		World(cfg).
		Plugins(func(w *world.Plugin) {
			l.w = w
			w.Write().Observe(l)
			m := motion.NewPlugin(w)
			c := collision.NewPlugin(w, m)
			b := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
				WithMotion(m, cell.DefaultHiking).WithCollision(c)
			l.b = b
			topo := topography.NewPlugin(w, b, nil, topography.Config{})
			rooms := interiors.NewPlugin(w, b)
			p = buildings.NewPlugin(w, b).WithRooms(rooms).WithCollision(c)
			l.p = p
			sel := selection.NewPlugin(w)
			drive := driving.NewPlugin(w, m, sel).WithGround(b)
			nav := navigation.NewPlugin(b, w, m, sel, drive).WithCollision(c).
				WithSpacing(navigation.BodySpacing)
			update = func(rc goke.RunCtx, d time.Duration) {
				p.RunPlan(rc, d)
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
			for _, name := range mappedKinds {
				allows := cell.Land
				if name == "sea" {
					allows = cell.Water
				}
				l.b.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: allows})
			}
			p.Figures(mappedHouses(houses), settled{side: mappedSide})
			l.b.Figures(mappedWalkers{})
		}).
		Effects(func(ctx game.Initializer) {
			l.ecs = ctx.ECS()
			ctx.Setup(l)
		}).
		Spawn(func() {
			told := "geography:\n  board: {"
			for k, name := range mappedKinds {
				told += fmt.Sprintf("%d: %s, ", k, name)
			}
			told += "}\nboard:\n  entities:\n"
			for _, h := range houses {
				told += "    - {kind: " + h.tag + ", footprints: " + h.tag + "}\n"
			}
			laid, err := l.b.Lay(fstest.MapFS{"board.yaml": {Data: []byte(told)}}, "board.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Write().Spawn(laid); err != nil {
				t.Fatal(err)
			}
			settle(l.w)
		}).
		Update(func(rc goke.RunCtx, d time.Duration) { update(rc, d) })
	eng := engine.NewEngine(oneStageGame{stage: st})
	if err := eng.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	// the walkers sent once the settlement has unfolded and the houses' rooms are laid
	for range int(settling / frame) {
		l.ecs.Tick(frame)
	}
	units := board.NewUnits(l.b, board.Shape{}, func(r walkerRow) geom.Vec { return r.At })
	for _, r := range sent {
		l.w.Write().Spawn(units.Named(mappedWalk).Entry(r))
	}
	l.ecs.Tick(frame)
	return l
}

// at is where the walker stands and how high, the last of those walking
func (l *mappedLodge) at() (geom.Vec, float32) {
	var at geom.Vec
	var z float32
	for l.walkers.All(); l.walkers.Next(); {
		cur := l.walkers.Cursor()
		zs := l.z.Slice(cur)
		for i, b := range l.base.Slice(cur) {
			at, z = b.Pos.Center(), zs[i].Altitude
		}
	}
	return at, z
}

// rooms are the floors of the house's rooms by their cells and storeys, and the flights onto
// them
func (l *mappedLodge) rooms() (map[[2]int]cell.Floor, map[[2]int]cell.Stair) {
	floors, stairs := map[[2]int]cell.Floor{}, map[[2]int]cell.Stair{}
	for l.pieces.All(); l.pieces.Next(); {
		cur := l.pieces.Cursor()
		ons, fls, sts := l.on.Slice(cur), l.floor.Slice(cur), l.stair.Slice(cur)
		for i := range ons {
			key := [2]int{int(ons[i].Cell), int(fls[i].Storey)}
			floors[key] = fls[i]
			if sts != nil && sts[i].Points > 0 {
				stairs[key] = sts[i]
			}
		}
	}
	return floors, stairs
}

func TestMapped_AModelsRoomsStandOnTheCellsBakedUnderItTurnedAsItStands(t *testing.T) {
	l := newMappedLodge(t)
	for range 6 {
		l.ecs.Tick(frame)
	}
	west, okW := l.g.CellAt(mappedAt([2]float32{0, 4}))
	east, okE := l.g.CellAt(mappedAt([2]float32{0, -4}))
	if !okW || !okE || west == east || !l.g.Walled(west) || !l.g.Walled(east) {
		t.Fatalf("the house's west room lies on the cell %d, its east on %d: want a walled "+
			"cell each", west, east)
	}
	floors, stairs := l.rooms()
	ground, upper := uint8(buildings.RoomStorey-1), uint8(buildings.RoomStorey)
	toward := func(c, n cell.ID) int {
		for k := range l.g.Degree(c) {
			if m, ok := l.g.Toward(c, k); ok && m == n {
				return k
			}
		}
		return -1
	}
	we, ew := toward(west, east), toward(east, west)
	if we < 0 || ew < 0 {
		t.Fatalf("the rooms' cells meet nowhere: %d to %d is %d, back %d", west, east, we, ew)
	}
	for _, c := range []struct {
		cell   cell.ID
		storey uint8
		links  cell.Links
	}{
		{west, ground, 1 << we},
		{east, ground, 1 << ew},
		{west, upper, 1 << we},
		{east, upper, 1 << ew},
	} {
		f, ok := floors[[2]int{int(c.cell), int(c.storey)}]
		if !ok || !f.Standing || f.Links&c.links == 0 {
			t.Errorf("the room on the cell %d's storey %d is %+v (%v), want one standing "+
				"linked by %b", c.cell, c.storey, f, ok, c.links)
		}
	}
	// its door out of the west room by the cell it meets across the house's front
	if f := floors[[2]int{int(west), int(ground)}]; f.Door.Width <= 0 ||
		bits(f.Links) != 2 {
		t.Errorf("the west room's floor is %+v, want its door and two ways out", f)
	}
	// the flight in the east room's cell onto its upper floor, its line from that cell's middle
	st, ok := stairs[[2]int{int(east), int(upper)}]
	foot := mappedAt([2]float32{-3.25, -1.5}).Sub(l.g.CellCenter(east))
	if !ok || st.Points != 2 || f32.Hypot(st.Line[0].X-foot.X, st.Line[0].Y-foot.Y) > 0.01 {
		t.Errorf("the flight up the east room is %+v (%v), want from its foot %v off its "+
			"cell's middle", st, ok, foot)
	}
}

func bits(l cell.Links) int {
	n := 0
	for ; l != 0; l &= l - 1 {
		n++
	}
	return n
}

func TestMapped_AWalkerGoesInUpTheFlightIntoTheOtherRoomUpstairsAndDownAndOut(t *testing.T) {
	g := mappedGrid(t)
	west, _ := g.CellAt(mappedAt([2]float32{0, 4}))
	east, _ := g.CellAt(mappedAt([2]float32{0, -4}))
	start := mappedAt([2]float32{9, 4})
	out, _ := g.CellAt(start)
	l := newMappedLodge(t, walkerRow{At: start, Target: west,
		On: navigation.On(cell.OnDeck + buildings.RoomStorey), Back: true, Out: out})
	floor := g.HeightOf(west)
	var upWest, upEast, came, halfway bool
	var at geom.Vec
	var z, jump float32
	last := f32.Inf(1)
	for range 120 * 60 {
		l.ecs.Tick(frame)
		at, z = l.at()
		c, _ := g.CellAt(at)
		// the flight along x -3.25 of the house's frame, from y -1.5 up to -6
		d := at.Sub(mappedAt([2]float32{0, 0}))
		x, y := d.X*0.5-d.Y*0.8660254, d.X*0.8660254+d.Y*0.5
		if f32.Abs(x+3.25) < 0.6 && y < -1.5 && y > -6 {
			if !f32.IsInf(last, 1) {
				jump = max(jump, f32.Abs(z-last))
			}
			halfway = halfway || z > floor+0.7 && z < floor+upperMapped-0.7
		}
		last = z
		if f32.Abs(z-(floor+upperMapped)) < 0.1 {
			upEast = upEast || c == east
			upWest = upWest || upEast && c == west
		}
		came = came || upWest && c == out
	}
	ground := l.b.Read(0).Heights().At(at)
	switch c, _ := g.CellAt(at); {
	case !upEast || !upWest:
		t.Fatalf("sent into the west room upstairs the walker stood upstairs in the east room "+
			"%v and then the west %v; it stands at %v, %v up", upEast, upWest, at, z)
	case !halfway || jump > 0.1:
		t.Errorf("on the flight the walker stood halfway up %v, rising or falling %v a tick at "+
			"the most; want it up and down step by step", halfway, jump)
	case !came || c != out || f32.Abs(z-ground) > 0.5:
		t.Errorf("sent out again the walker stands at %v in %d, %v up, want on the ground of %d, "+
			"%v up", at, c, z, out, ground)
	}
}

// mappedGrid is the grid of the level of decks with the house of two storeys standing in it
func mappedGrid(t *testing.T) grid.Mapped {
	t.Helper()
	level, err := mapfile.Load(mappedLevel(t), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// a riser of the steps before the downhill house's door, its door a metre wide
const mappedRiser = 0.18

func TestMapped_AModelsDoorOverTheGroundIsComeUpToByItsStepsOnItsPorchInAndDownAndOut(
	t *testing.T) {
	g := mappedGrid(t)
	front, _ := g.CellAt(downhillAt([2]float32{0, 3.925}))
	sill := downhillAt([2]float32{4, 4})
	var porch cell.ID
	for k := range g.Degree(front) {
		if c, ok := g.Toward(front, k); ok && !g.Walled(c) {
			porch = c
		}
	}
	start := geom.NewVec(sill.X, sill.Y+11)
	out, _ := g.CellAt(start)
	if porch == 0 || porch == out {
		t.Fatalf("the downhill house's front room %d opens onto %d, want a porch of its own",
			front, porch)
	}
	l := newMappedLodge(t, walkerRow{At: start, Target: front,
		On: navigation.On(cell.OnDeck + buildings.RoomStorey - 1), Back: true, Out: out})
	for range 6 {
		l.ecs.Tick(frame)
	}
	var land cell.Floor
	var st cell.Stair
	ok := false
	for l.landings.All(); l.landings.Next(); {
		cur := l.landings.Cursor()
		for i, on := range l.landOn.Slice(cur) {
			if on.Cell == porch {
				land, st, ok = l.landFloor.Slice(cur)[i], l.landStair.Slice(cur)[i], true
			}
		}
	}
	if !ok || land.Width <= 0 || st.Points < 2 ||
		land.Storey != buildings.RoomStorey-1 {
		t.Fatalf("the porch's landing is %+v with the flight %+v (%v), want a band come onto "+
			"by the steps", land, st, ok)
	}
	if n := l.p.DrawnTreads(downhillTag); n <= 0 {
		t.Errorf("before the downhill house's door %d steps are drawn, want those walked up", n)
	}
	floor := g.HeightOf(front)
	ground := l.b.Read(0).Heights().At(start)
	var inside, halfwayUp, halfwayDown, came bool
	var jump float32
	last := f32.Inf(1)
	var at geom.Vec
	var z float32
	for range 90 * 60 {
		l.ecs.Tick(frame)
		at, z = l.at()
		c, _ := g.CellAt(at)
		if c == porch && !f32.IsInf(last, 1) {
			jump = max(jump, f32.Abs(z-last))
		}
		last = z
		mid := c == porch && z > l.b.Read(0).Heights().At(at)+mappedRiser/2 &&
			z < floor-mappedRiser/2
		halfwayUp = halfwayUp || mid && !inside
		halfwayDown = halfwayDown || mid && inside
		inside = inside || c == front && f32.Abs(z-floor) < 0.1
		came = came || inside && c == out
	}
	switch c, _ := g.CellAt(at); {
	case !inside:
		t.Fatalf("sent into the downhill house the walker never stood on its floor, %v up; it "+
			"stands at %v, %v up", floor, at, z)
	case !halfwayUp || !halfwayDown:
		t.Errorf("the walker stood halfway up the steps %v, halfway down %v; want both",
			halfwayUp, halfwayDown)
	case jump > mappedRiser/8:
		t.Errorf("on the porch the walker rose or fell %v a tick at the most, want no more "+
			"than an eighth of a riser", jump)
	case !came || c != out || f32.Abs(z-l.b.Read(0).Heights().At(at)) > 0.3:
		t.Errorf("sent out again the walker stands at %v in %d, %v up, want on the ground of %d "+
			"(%v up at the start)", at, c, z, out, ground)
	}
}
