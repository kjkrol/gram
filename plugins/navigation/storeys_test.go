package navigation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/look"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/gravity"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/navigation/internal/pathfind"
	ownerpkg "github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/underground"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// decked is the mosaic's level of decks baked, its bridge split where a second leaves it east
// onto a road of its own: a junction off the ground over a lane in a valley, and a tube under a
// ridge; north up, so its places' y run the other way
func decked(t testing.TB) (grid.Mapped, *image.Gray16) {
	t.Helper()
	over := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", f))
		if err != nil {
			t.Fatal(err)
		}
		over[f] = &fstest.MapFile{Data: raw}
	}
	var c map[string]any
	if err := json.Unmarshal(over["features.geojson"].Data, &c); err != nil {
		t.Fatal(err)
	}
	road := func(id string, tags map[string]any, line ...[2]float64) map[string]any {
		return map[string]any{"type": "Feature", "id": id, "properties": tags,
			"geometry": map[string]any{"type": "LineString", "coordinates": line}}
	}
	bridge := map[string]any{"highway": "secondary", "bridge": "yes", "layer": "1"}
	var kept []any
	for _, f := range c["features"].([]any) {
		if f.(map[string]any)["id"] != "way/3" {
			kept = append(kept, f)
		}
	}
	c["features"] = append(kept,
		road("way/3", bridge, [2]float64{200, 240}, [2]float64{200, 320}),
		road("way/30", bridge, [2]float64{200, 320}, [2]float64{200, 352}),
		road("way/31", bridge, [2]float64{200, 320}, [2]float64{260, 340},
			[2]float64{320, 380}),
		road("way/32", map[string]any{"highway": "residential"}, [2]float64{320, 380},
			[2]float64{320, 552}))
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over["features.geojson"] = &fstest.MapFile{Data: out}
	raw := reshaped(t, over["heights.png"].Data)
	over["heights.png"] = &fstest.MapFile{Data: raw}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return bakeDecked(t, over), img.(*image.Gray16)
}

// reshaped is the level's heights, pixels of 16 m, with a valley 8 m deep along the lane under
// the bridge, its sides walked down, and a ridge 12 m high over the tube, the heads and the
// portals on the plane
func reshaped(t testing.TB, raw []byte) []byte {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := img.(*image.Gray16)
	if !ok {
		t.Fatalf("heights of %T", img)
	}
	for row := 17; row <= 20; row++ {
		for col := 3; col <= 21; col++ {
			px := g.Gray16At(col, row)
			px.Y -= uint16(200 * min(col-2, 22-col, 4))
			g.SetGray16(col, row, px)
		}
		for col := 23; col <= 29; col++ {
			px := g.Gray16At(col, row)
			px.Y += 1200
			g.SetGray16(col, row, px)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, g); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func bakeDecked(t testing.TB, level fstest.MapFS) grid.Mapped {
	t.Helper()
	const side = 592
	dir := t.TempDir()
	if err := mosaic.Cut(level, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mosaic.Bake(m, worked.Roads, side, side, dir, "level.yaml",
		mosaic.Baking{}); err != nil {
		t.Fatal(err)
	}
	return readFunchal(t, dir)
}

// the places of the decked level: the bridge's heads, the one over the lane, the east arm's
// head, the tube's portals and a place in it under the lane
var (
	southHead = geom.NewVec(200, 352)
	northHead = geom.NewVec(200, 240)
	overLane  = geom.NewVec(200, 296)
	eastHead  = geom.NewVec(320, 212)
	tubeSouth = geom.NewVec(420, 356)
	tubeNorth = geom.NewVec(420, 236)
	underLane = geom.NewVec(420, 296)
)

// storeyRelief is the decked level's ground as its heights have it, a metre's hundredths a
// pixel of 16 m, and no higher than a deck over it: the ground drawn near a camera
type storeyRelief struct {
	g   grid.Mapped
	img *image.Gray16
}

var _ board.Map = storeyRelief{}

func (storeyRelief) Look() look.Look           { return look.Flat }
func (r storeyRelief) Heights() ground.Heights { return r }
func (storeyRelief) Dressing() look.Dressing   { return nil }
func (storeyRelief) Step() float32             { return 1 }

func (r storeyRelief) Top(c cell.ID, height float32) (corners [4]float32, level float32) {
	h := r.g.HeightOf(c)
	return [4]float32{h + height, h + height, h + height, h + height}, h
}

func (r storeyRelief) At(p geom.Vec) float32 {
	// the levels are 592 m a side, their heights told at the pixels' corners
	pixel := 592 / float32(r.img.Bounds().Dx()-1)
	x, y := p.X/pixel, p.Y/pixel
	x0, y0 := int(x), int(y)
	fx, fy := x-float32(x0), y-float32(y0)
	at := func(c, r0 int) float32 {
		b := r.img.Bounds()
		c, r0 = min(max(c, 0), b.Dx()-1), min(max(r0, 0), b.Dy()-1)
		return float32(r.img.Gray16At(c, r0).Y) * 0.01
	}
	h := (at(x0, y0)*(1-fx)+at(x0+1, y0)*fx)*(1-fy) + (at(x0, y0+1)*(1-fx)+at(x0+1, y0+1)*fx)*fy
	r.g.StoreysOn(p, func(c cell.ID, level uint8, height, _ float32) bool {
		if top, _ := r.g.StoreyTop(c, level); top > r.g.HeightOf(c) {
			h = min(h, height)
		}
		return true
	})
	return h
}

func (r storeyRelief) Rise(from, to cell.ID) float64 {
	run := r.g.Distance(from, to)
	if run <= 0 {
		return 0
	}
	return float64(r.g.HeightOf(to)-r.g.HeightOf(from)) / run
}

// storeyWorld is a world over the decked level as the island's game makes one: walkers under
// gravity over the board, the bridges and the tunnels laying the map's storeys, each walker its
// own player's, selected
type storeyWorld struct {
	*mappedWorld
	w      *world.Plugin
	relief storeyRelief
	z      goke.OptComp[world.Z]
	// the pieces standing on the cells and the wholes
	pieces, wholes *goke.Query
	floor          goke.Comp[cell.Floor]
	on             goke.Comp[cell.On]
	of             goke.OptComp[world.PieceOf]
	wbase          goke.Comp[world.Base]
}

// a walker of storeyWorld, where it starts
type storeyWalker struct{ At geom.Vec }

// newStoreyWorld is a storeyWorld of walkers starting at starts, the bridges' kind keeping rail
func newStoreyWorld(t testing.TB, g grid.Mapped, img *image.Gray16, starts []geom.Vec,
	rail cell.Rail) *storeyWorld {
	t.Helper()
	mw := &mappedWorld{grid: g}
	sw := &storeyWorld{mappedWorld: mw, relief: storeyRelief{g, img}}
	width, height := g.(interface{ Size() (float32, float32) }).Size()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: uint32(width), Height: uint32(height)},
		Entities: world.EntitiesCfg{MaxCount: 64, MinSize: 0, MaxSize: 16},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
	})
	sw.w = w
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m)
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
		WithMotion(m, cell.DefaultHiking).WithCollision(c).WithMap(sw.relief)
	grav := gravity.NewPlugin(w, m, gravity.Config{}).WithSurfaces(brd.Read(0).Footing)
	brs := bridges.NewPlugin(w, brd, bridges.Config{})
	under := underground.NewPlugin(w, brd, underground.Config{})
	sel := selection.NewPlugin(w)
	drv := driving.NewPlugin(w, m, sel).WithGround(brd)
	mw.brd = brd
	mw.nav = NewPlugin(brd, w, m, sel, drv).WithCollision(c).WithSpacing(BodySpacing)
	if err := w.Carry(mw.nav); err != nil {
		t.Fatal(err)
	}
	if err := w.Carry(drv); err != nil {
		t.Fatal(err)
	}
	brs.Types().Define("bridge", bridges.Spec{Allows: cell.Land, Width: 8, Thickness: 1.2,
		Pace: 1, Rail: rail})
	under.Types().Define("tunnel", underground.Spec{Allows: cell.Land, Width: 8, Clear: 5,
		Pace: 1})
	file := "geography:\n  board: {"
	for k, mk := range mappedKinds {
		allows := cell.Land
		if mk.name == "sea" {
			allows = cell.Water
		}
		brd.Read(0).CellKinds().Define(mk.name, cell.Kind{Pace: mk.pace, Allows: allows})
		file += fmt.Sprintf("%d: %s, ", k, mk.name)
	}
	file += "}\nboard:\n  entities:\n    - {kind: bridge, storeys: true}\n" +
		"    - {kind: tunnel, storeys: true}\n"
	level, err := brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(file)}}, "board.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := brs.Write().Spawn(level); err != nil {
		t.Fatal(err)
	}
	if err := under.Write().Spawn(level); err != nil {
		t.Fatal(err)
	}
	if err := brd.Populate(); err != nil {
		t.Fatal(err)
	}
	ctx := &stubInstallCtx{ecs: goke.New()}
	for _, install := range []func() error{
		func() error { return w.Install(ctx) }, func() error { return m.Install(ctx) },
		func() error { return c.Install(ctx) }, func() error { return brd.Install(ctx) },
		func() error { return grav.Install(ctx) },
		func() error { return brs.Install(ctx) }, func() error { return under.Install(ctx) },
		func() error { return sel.Install(ctx) },
		func() error { return mw.nav.Install(ctx) }, func() error { return drv.Install(ctx) },
	} {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	kinds := make([]kind.ID, len(starts))
	for i, at := range starts {
		name := fmt.Sprintf("walker%d", i)
		units := board.NewUnits(brd, board.Shape{Size: walkerSide, Height: 1.8},
			func(r storeyWalker) geom.Vec { return r.At })
		units.Define(name, unit.Mover{Domain: cell.Land}, bodysWalk,
			comp.Const(gravity.Body{}),
			comp.Tagged(sel.Tags().Selectable, sel.Tags().Selected),
			comp.Tagged(ownerpkg.Of(command.Issuer(1+i))))
		k := units.Named(name)
		kinds[i] = k.ID()
		w.Write().Seed(k.Entry(storeyWalker{at}))
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	systems = append(systems, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		mw.q = si.NewQueryBuilder(&mw.base, &mw.at).Optional(&mw.order).Optional(&sw.z).
			Build()
		sw.pieces = si.NewQueryBuilder(&sw.floor, &sw.on).Optional(&sw.of).Build()
		sw.wholes = si.NewQueryBuilder(&sw.wbase).Include(goke.Include[world.Whole]()).Build()
	}})
	ctx.ecs.Setup(systems...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, d time.Duration) {
		w.RunPlan(rc, d)
		m.RunPlan(rc, d)
		c.RunPlan(rc, d)
		brd.RunPlan(rc, d)
		grav.RunPlan(rc, d)
		brs.RunPlan(rc, d)
		under.RunPlan(rc, d)
		mw.nav.RunPlan(rc, d)
		drv.RunPlan(rc, d)
		rc.Sync()
		w.Write().Clock().Replay(rc, d)
	})
	mw.ecs = ctx.ecs
	mw.ids = make([]uid.UID64, len(starts))
	for mw.q.All(); mw.q.Next(); {
		cur := mw.q.Cursor()
		bases := mw.base.Slice(cur)
		for i, id := range cur.IDs {
			for k, kd := range kinds {
				if bases[i].TypeID == kd {
					mw.ids[k] = id
				}
			}
		}
	}
	return sw
}

// storeyAt is the map's storey of c on level
func storeyAt(g grid.Mapped, c cell.ID, level uint8) (mapfile.Storey, bool) {
	for _, s := range g.Storeys(c) {
		if s.Level == level {
			return s, true
		}
	}
	return mapfile.Storey{}, false
}

func TestStoreys_TheMapsDecksAndTubesStandAsPiecesOfTheBridgesAndTheTunnels(t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, nil, cell.Rail{})
	sw.ecs.Tick(50 * time.Millisecond)
	read := sw.brd.Read(0).Board()
	var floors, wholes, pieces, decks, tubes int
	byWhole := map[uid.UID64]int{}
	for sw.wholes.All(); sw.wholes.Next(); {
		wholes += len(sw.wholes.Cursor().IDs)
	}
	for sw.pieces.All(); sw.pieces.Next(); {
		cur := sw.pieces.Cursor()
		fs, ons, ofs := sw.floor.Slice(cur), sw.on.Slice(cur), sw.of.Slice(cur)
		for i := range cur.IDs {
			floors++
			f, c := fs[i], ons[i].Cell
			s, ok := storeyAt(g, c, f.Storey+1)
			if !ok {
				t.Errorf("a piece on %d's storey %d, which the map has not", c, f.Storey)
				continue
			}
			var links cell.Links
			for _, n := range s.Nodes {
				if n.Kind == mapfile.NodeCrossing {
					links |= 1 << n.Neighbour
				}
			}
			if f.Links != links {
				t.Errorf("%d's storey %d links %b, its crossings %b", c, s.Level, f.Links, links)
			}
			switch {
			case f.Height > 0 && f.Thickness > 0 && f.Clear == 0:
				decks++
			case f.Height < 0 && f.Clear > 0 && f.Dug():
				tubes++
			default:
				t.Errorf("%d's storey %d is neither a deck nor a tube: %+v", c, s.Level, f)
			}
			if b := read.Built(c); b.Storey(f.Storey).Allows == 0 {
				t.Errorf("%d's storey %d is not built", c, s.Level)
			}
			if ofs != nil {
				pieces++
				byWhole[ofs[i].Whole]++
			}
		}
	}
	storeys, complexes := 0, map[uint32]bool{}
	g.EachCell(func(c cell.ID) {
		for _, s := range g.Storeys(c) {
			storeys++
			complexes[s.Complex] = true
		}
	})
	if floors != storeys || pieces != storeys || decks == 0 || tubes == 0 {
		t.Errorf("%d floors, %d pieces of a whole, %d decks and %d tubes of %d storeys", floors,
			pieces, decks, tubes, storeys)
	}
	if wholes != len(complexes) || len(byWhole) != wholes {
		t.Errorf("%d wholes, %d holding pieces, of %d complexes", wholes, len(byWhole),
			len(complexes))
	}
}

// storeyHeight is the height of the map's storeys at p, the highest
func storeyHeight(g grid.Mapped, p geom.Vec) (float32, bool) {
	h, ok := float32(0), false
	g.StoreysOn(p, func(_ cell.ID, _ uint8, height, _ float32) bool {
		if !ok || height > h {
			h, ok = height, true
		}
		return true
	})
	return h, ok
}

func TestStoreys_WhoeverIsOnAStoreyStandsAtItsWaysHeightAndWhoeverIsUnderItOnTheGround(
	t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, nil, cell.Rail{})
	sw.ecs.Tick(50 * time.Millisecond)
	read := sw.brd.Read(0)
	surfaces, brd := read.Footing(), read.Board()
	heights := read.Heights()
	for _, p := range []geom.Vec{
		geom.NewVec(200, 330), overLane, geom.NewVec(203, 299), geom.NewVec(200, 260),
		geom.NewVec(240, 258),
	} {
		deck, ok := storeyHeight(g, p)
		if !ok {
			t.Fatalf("no storey over %v", p)
		}
		floor, _ := surfaces.Surface(p, cell.Land, deck, 0.45)
		if f32.Abs(floor-deck) > 0.01 {
			t.Errorf("on the deck at %v: stands at %.2f m, the deck at %.2f m", p, floor, deck)
		}
		c, level, _ := brd.LevelFor(p, deck, 0.45)
		if level == cell.OnGround {
			t.Errorf("on the deck at %v: on %d's ground", p, c)
		} else if _, ok := storeyAt(g, c, uint8(level)); !ok {
			t.Errorf("on the deck at %v: on %d's level %d, which the map has not", p, c, level)
		}
	}
	under := heights.At(overLane)
	deck, _ := storeyHeight(g, overLane)
	floor, ceiling := surfaces.Surface(overLane, cell.Land, under, 0.45)
	if f32.Abs(floor-under) > 0.01 || f32.Abs(ceiling-(deck-1.2)) > 0.01 {
		t.Errorf("on the lane under the bridge: floor %.2f, ceiling %.2f; the ground %.2f, the "+
			"deck %.2f", floor, ceiling, under, deck)
	}
	if c, level, _ := brd.LevelFor(overLane, under, 0.45); level != cell.OnGround {
		t.Errorf("on the lane under the bridge: on %d's level %d", c, level)
	}
	tube, _ := storeyHeight(g, underLane)
	floor, _ = surfaces.Surface(underLane, cell.Land, tube, 0.45)
	if f32.Abs(floor-tube) > 0.01 {
		t.Errorf("in the tube under the lane: stands at %.2f m, its floor at %.2f m", floor, tube)
	}
	if _, level, _ := brd.LevelFor(underLane, tube, 0.45); level == cell.OnGround {
		t.Error("in the tube under the lane: on the ground")
	}
	over := heights.At(underLane)
	if floor, _ = surfaces.Surface(underLane, cell.Land, over, 0.45); f32.Abs(floor-over) > 0.01 {
		t.Errorf("on the ridge over the tube: stands at %.2f m, the ground at %.2f", floor, over)
	}
}

// routeOf is the route the walker's finder finds from a to b and the level of each step
func (sw *storeyWorld) routeOf(t *testing.T, a, b geom.Vec) ([]cell.ID, []uint8) {
	t.Helper()
	from, _ := sw.grid.CellAt(a)
	to, _ := sw.grid.CellAt(b)
	f := sw.nav.finder
	body := pathfind.Body{Feet: sw.relief.At(a), Step: 0.45, Height: 1.8,
		Size: geom.NewVec(walkerSide, walkerSide)}
	var dst [64]cell.ID
	n, ok := f.Find(1, cell.Land, body, from, to, pathfind.Either, dst[:])
	if !ok {
		t.Fatalf("no route from %v to %v", a, b)
	}
	lo, hi := f.Levels()
	levels := make([]uint8, n)
	for k := range n {
		levels[k] = uint8(lo>>k&1 | hi>>k&1<<1)
	}
	return append([]cell.ID{from}, dst[:n]...), append([]uint8{0}, levels...)
}

func TestStoreys_ARouteOverTheBridgeOrThroughTheTubeStepsAlongTheirStoreys(t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, nil, cell.Rail{})
	sw.ecs.Tick(50 * time.Millisecond)
	toHead := func(c cell.ID, h geom.Vec) float32 {
		m := g.CellCenter(c)
		return walkedAlong(m, g.Through(c, m, -1, h, nil))
	}
	for _, c := range []struct {
		name     string
		from, to geom.Vec
		heads    [2]geom.Vec
		along    float32
	}{
		{"over the bridge", geom.NewVec(200, 380), geom.NewVec(200, 212),
			[2]geom.Vec{southHead, northHead}, 112},
		{"through the tube", geom.NewVec(420, 384), geom.NewVec(420, 208),
			[2]geom.Vec{tubeSouth, tubeNorth}, 120},
	} {
		cells, levels := sw.routeOf(t, c.from, c.to)
		first, last := -1, -1
		for k := range levels {
			if levels[k] != 0 {
				if first < 0 {
					first = k - 1
				}
				last = k + 1
			}
		}
		if first < 0 || last >= len(cells) || levels[last] != 0 {
			t.Errorf("%s: the route %v on levels %v keeps off the storeys", c.name, cells, levels)
			continue
		}
		var priced float32
		for k := first + 1; k <= last; k++ {
			i, _ := grid.Way(g, cells[k-1], cells[k])
			l, _, _, ok := g.StoreyLeg(cells[k-1], levels[k-1], i, levels[k])
			if !ok {
				t.Fatalf("%s: step %d onto %d's level %d is no storey's", c.name, k, cells[k],
					levels[k])
			}
			priced += l
		}
		want := toHead(cells[first], c.heads[0]) + c.along + toHead(cells[last], c.heads[1])
		if f32.Abs(priced-want) > 0.1*want {
			t.Errorf("%s: over its storeys priced %.1f m, the walk %.1f m", c.name, priced, want)
		}
	}
	// the lane, its west cell under the bridge, is walked on its ground
	cells, levels := sw.routeOf(t, geom.NewVec(140, 296), geom.NewVec(330, 297))
	for k := range levels {
		if levels[k] != 0 {
			t.Errorf("along the lane under the bridge, %d on level %d", cells[k], levels[k])
		}
	}
}

func walkedAlong(from geom.Vec, places []geom.Vec) float32 {
	l, last := float32(0), from
	for _, p := range places {
		l += f32.Hypot(p.X-last.X, p.Y-last.Y)
		last = p
	}
	return l
}

// a walker's state at a tick: where it stands, how high, the cell and level it holds
type storeyTick struct {
	at    geom.Vec
	z     float32
	c     cell.ID
	level cell.Level
	order bool
}

// tick ticks sw once and tells each walker's state
func (sw *storeyWorld) tick() []storeyTick {
	sw.ecs.Tick(time.Second / 60)
	out := make([]storeyTick, len(sw.ids))
	occ := sw.brd.Read(0).Occupancy()
	for sw.q.All(); sw.q.Next(); {
		cur := sw.q.Cursor()
		bases, ats, orders, zs := sw.base.Slice(cur), sw.at.Slice(cur), sw.order.Slice(cur),
			sw.z.Slice(cur)
		for i, id := range cur.IDs {
			for k, w := range sw.ids {
				if w != id {
					continue
				}
				s := storeyTick{at: bases[i].Pos.Center(), c: ats[i].Cell, order: orders != nil}
				if zs != nil {
					s.z = zs[i].Altitude
				}
				occ.Holders(s.c, func(e uid.UID64, _ cell.Domain, l cell.Level) {
					if e == id {
						s.level = l
					}
				})
				out[k] = s
			}
		}
	}
	return out
}

// send orders walker k to the cell under to, at to
func (sw *storeyWorld) send(k int, to geom.Vec) {
	c, _ := sw.grid.CellAt(to)
	sw.nav.moves.Add(command.Issuer(1+k), MoveTo{Cell: c, At: to})
}

// walk ticks sw till no walker has an order, at most limit, calling each with every tick
func (sw *storeyWorld) walk(t *testing.T, limit time.Duration, each func([]storeyTick)) {
	t.Helper()
	sw.tick()
	for range int(limit.Seconds() * 60) {
		ticks := sw.tick()
		each(ticks)
		busy := false
		for _, s := range ticks {
			busy = busy || s.order
		}
		if !busy {
			return
		}
	}
	t.Fatalf("the walkers have not arrived in %v", limit)
}

func TestStoreys_AWalkerCrossesTheBridgeOnItsDeckAndOneWalksTheLaneUnderIt(t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, []geom.Vec{geom.NewVec(200, 390),
		geom.NewVec(150, 297)}, cell.Rail{})
	sw.send(0, geom.NewVec(200, 205))
	sw.send(1, geom.NewVec(250, 297))
	var worst, under float32
	var on, changes int
	last := cell.OnGround
	sw.walk(t, 2*time.Minute, func(ticks []storeyTick) {
		w := ticks[0]
		if deck, ok := storeyHeight(g, w.at); ok && w.at.Y > 245 && w.at.Y < 347 {
			want := max(deck, sw.relief.At(w.at))
			worst = max(worst, f32.Abs(w.z-want))
			under = max(under, deck-w.z)
			if w.level != cell.OnGround {
				on++
			}
		}
		if w.level != last {
			changes++
			last = w.level
		}
		lane := ticks[1]
		if d := f32.Abs(lane.z - sw.relief.At(lane.at)); d > 0.05 || lane.level != 0 {
			t.Fatalf("the walker on the lane at %v stands %.2f m off the ground on level %d",
				lane.at, d, lane.level)
		}
	})
	end := sw.tick()
	if f32.Hypot(end[0].at.X-200, end[0].at.Y-205) > 3 || worst > 0.05 || under > 0.05 ||
		on == 0 {
		t.Errorf("across the bridge: ends at %v, at most %.2f m off the deck, %.2f m under it, "+
			"%d ticks on a storey", end[0].at, worst, under, on)
	}
	if changes > 2 {
		t.Errorf("across the bridge its level changed %d times, want onto it and off", changes)
	}
}

func TestStoreys_AWalkerGoesThroughTheTubeOnItsFloor(t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, []geom.Vec{geom.NewVec(420, 390)}, cell.Rail{})
	sw.send(0, geom.NewVec(420, 205))
	var worst float32
	in := 0
	sw.walk(t, 2*time.Minute, func(ticks []storeyTick) {
		w := ticks[0]
		if w.at.Y < 330 && w.at.Y > 280 {
			floor, _ := storeyHeight(g, w.at)
			worst = max(worst, f32.Abs(w.z-floor))
			in++
		}
	})
	end := sw.tick()
	if f32.Hypot(end[0].at.X-420, end[0].at.Y-205) > 3 || worst > 0.05 || in == 0 {
		t.Errorf("through the tube: ends at %v, at most %.2f m off its floor under the ridge "+
			"over %d ticks", end[0].at, worst, in)
	}
}

// railing is a deck's railing keeping walkers on it, a metre high
var railing = cell.Rail{Keeps: cell.Land, Height: 1}

// sendOn orders walker k to to, on the level whoever stands there at z is on
func (sw *storeyWorld) sendOn(k int, to geom.Vec, z float32) {
	c, level, _ := sw.brd.Read(0).Board().LevelFor(to, z, 0.45)
	sw.nav.moves.Add(command.Issuer(1+k), MoveTo{Cell: c, At: to, Level: On(level)})
}

func TestStoreys_ARailingKeepsAWalkerOnTheDeckAndWithoutOneItStepsOffAndFalls(t *testing.T) {
	g, img := decked(t)
	mid := geom.NewVec(200, 300)
	deck, _ := storeyHeight(g, mid)
	for _, rail := range []cell.Rail{railing, {}} {
		sw := newStoreyWorld(t, g, img, []geom.Vec{geom.NewVec(200, 390)}, rail)
		sw.tick() // the board's storeys built, the goal's level told
		sw.sendOn(0, mid, deck)
		sw.walk(t, 2*time.Minute, func([]storeyTick) {})
		// its player walks it off the deck's side: a route never leads off it
		var w storeyTick
		for range 10 * 60 {
			if !sw.w.Write().Carrier().Put(1, driving.Toward{Way: geom.NewVec(1, 0)}) {
				t.Fatal("the world carries no Toward")
			}
			w = sw.tick()[0]
		}
		on, off := w.z > deck-0.5, f32.Abs(w.at.X-200)
		switch {
		case rail.Keeps != 0 && (!on || off > 6.5+0.3):
			t.Errorf("railed, told off the deck's side: at %v, %.2f m up, the deck %.2f m",
				w.at, w.z, deck)
		case rail.Keeps == 0 && on:
			t.Errorf("not railed, told off the deck's side: at %v, %.2f m up, the deck %.2f m",
				w.at, w.z, deck)
		}
	}
}

func TestStoreys_TwoWalkersMeetingOnTheDeckHoldItsCellsOnItsLevel(t *testing.T) {
	g, img := decked(t)
	sw := newStoreyWorld(t, g, img, []geom.Vec{geom.NewVec(200, 390),
		geom.NewVec(201, 205)}, railing)
	sw.send(0, geom.NewVec(200, 205))
	sw.send(1, geom.NewVec(201, 390))
	both := 0
	sw.walk(t, 3*time.Minute, func(ticks []storeyTick) {
		a, b := ticks[0], ticks[1]
		if f32.Hypot(a.at.X-b.at.X, a.at.Y-b.at.Y) < 10 && a.at.Y > 272 && a.at.Y < 336 {
			if a.level == cell.OnGround || b.level == cell.OnGround {
				t.Fatalf("meeting over the valley, they hold %d on %d and %d on %d", a.c,
					a.level, b.c, b.level)
			}
			both++
		}
	})
	end := sw.tick()
	if f32.Hypot(end[0].at.X-200, end[0].at.Y-205) > 3 ||
		f32.Hypot(end[1].at.X-201, end[1].at.Y-390) > 3 || both == 0 {
		t.Errorf("crossing on the deck: end at %v and %v, met over %d ticks", end[0].at,
			end[1].at, both)
	}
}

func TestStoreys_AWalkerOnTheRoadAlongTheHeadKeepsToTheGround(t *testing.T) {
	g, img := decked(t)
	from, to := geom.NewVec(196, 362), geom.NewVec(196, 342)
	sw := newStoreyWorld(t, g, img, []geom.Vec{from}, railing)
	sw.send(0, to)
	changes, last := 0, cell.OnGround
	sw.walk(t, time.Minute, func(ticks []storeyTick) {
		if w := ticks[0]; w.level != last {
			changes++
			last = w.level
		}
	})
	end := sw.tick()[0]
	if f32.Hypot(end.at.X-to.X, end.at.Y-to.Y) > 3 || changes != 0 {
		t.Errorf("along the road past the south head: ends at %v, its level changed %d times",
			end.at, changes)
	}
}

// valleyed is the mosaic's level of a bridge over a valley, its roads of the ground laid as
// bands: a secondary road west to east along y 296, on a bridge from x 200 to 392 over a valley
// 12 m deep, along which a residential road runs by x 300
func valleyed(t testing.TB) (grid.Mapped, *image.Gray16) {
	t.Helper()
	over := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../mosaic/testdata/valley", f))
		if err != nil {
			t.Fatal(err)
		}
		over[f] = &fstest.MapFile{Data: raw}
	}
	img, err := png.Decode(bytes.NewReader(over["heights.png"].Data))
	if err != nil {
		t.Fatal(err)
	}
	return bakeDecked(t, over), img.(*image.Gray16)
}

// a walker on the road in the valley under the bridge sent onto its deck goes up by a head and
// along it, the ground under the deck no more the deck than the cells the two share say
func TestStoreys_AWalkerUnderTheBridgeSentOntoItsDeckGoesUpByAHead(t *testing.T) {
	g, img := valleyed(t)
	under, to := geom.NewVec(298, 340), geom.NewVec(300, 296)
	deck, ok := storeyHeight(g, to)
	if !ok {
		t.Fatal("no deck over the valley")
	}
	sw := newStoreyWorld(t, g, img, []geom.Vec{under}, railing)
	sw.tick() // the board's storeys built, the goal's level told
	sw.sendOn(0, to, deck)
	sw.walk(t, 3*time.Minute, func([]storeyTick) {})
	end := sw.tick()[0]
	if f32.Hypot(end.at.X-to.X, end.at.Y-to.Y) > 3 || end.level == cell.OnGround ||
		f32.Abs(end.z-deck) > 0.1 {
		t.Errorf("sent onto the deck from under it: ends at %v, %.2f m up on level %d, the deck "+
			"%.2f m", end.at, end.z, end.level, deck)
	}
}
