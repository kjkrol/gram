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
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/driving"
	"github.com/kjkrol/gram/plugins/gravity"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	ownerpkg "github.com/kjkrol/gram/plugins/players/owner"
	"github.com/kjkrol/gram/plugins/selection"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/underground"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// decked is the mosaic's level of decks baked, its bridge split where a second leaves it east
// onto a road of its own: a junction off the ground over a lane in a valley, and a tube under a
// ridge; north up, so its places' y run the other way
func decked(t testing.TB) grid.Mapped {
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
	over["heights.png"] = &fstest.MapFile{Data: reshaped(t, over["heights.png"].Data)}
	return bakeDecked(t, over)
}

// reshaped is the level's heights, pixels of 16 m, with a valley 8 m deep along the lane under
// the bridge and a ridge 12 m high over the tube, the heads and the portals on the plane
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
		for col := 7; col <= 17; col++ {
			px := g.Gray16At(col, row)
			px.Y -= 800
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

// storeyWorld is a world over the decked level as the island's game makes one: gravity and the
// topography over the board, the bridges and the tunnels laying the map's storeys, walkers
// each its own player's, selected
type storeyWorld struct {
	*mappedWorld
	z goke.OptComp[world.Z]
	// the pieces standing on the cells and the wholes
	pieces, wholes *goke.Query
	floor          goke.Comp[cell.Floor]
	on             goke.Comp[cell.On]
	of             goke.OptComp[world.PieceOf]
	wbase          goke.Comp[world.Base]
}

// a walker of storeyWorld: where it starts and how high
type storeyWalker struct {
	At       geom.Vec
	Altitude float32
}

// storeyRail is the rail of the bridges' kind: none keeps no one on its decks
func newStoreyWorld(t testing.TB, g grid.Mapped, starts []storeyWalker,
	rail cell.Rail) *storeyWorld {
	t.Helper()
	mw := &mappedWorld{grid: g}
	sw := &storeyWorld{mappedWorld: mw}
	width, height := g.(interface{ Size() (float32, float32) }).Size()
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: uint32(width), Height: uint32(height)},
		Entities: world.EntitiesCfg{MaxCount: 64, MinSize: 0, MaxSize: 16},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
	})
	m := motion.NewPlugin(w)
	c := collision.NewPlugin(w, m)
	brd := board.NewPlugin(g, &cell.MultipleOccupancy{}, w).
		WithMotion(m, cell.DefaultHiking).WithCollision(c)
	grav := gravity.NewPlugin(w, m, gravity.Config{}).WithSurfaces(brd.Read(0).Footing)
	topo := topography.NewPlugin(w, brd, nil, topography.Config{})
	brs := bridges.NewPlugin(w, brd, bridges.Config{})
	under := underground.NewPlugin(w, brd, underground.Config{})
	sel := selection.NewPlugin(w)
	drv := driving.NewPlugin(w, m, sel).WithGround(brd)
	mw.brd = brd
	mw.nav = NewPlugin(brd, w, m, sel, drv).WithCollision(c).WithSpacing(BodySpacing)
	if err := w.Carry(mw.nav); err != nil {
		t.Fatal(err)
	}
	brs.Types().Define("bridge", bridges.Spec{Allows: cell.Land, Width: 8, Thickness: 1.2,
		Pace: 1, Rail: rail})
	under.Types().Define("tunnel", underground.Spec{Allows: cell.Land, Width: 8, Clear: 5,
		Pace: 1})
	for _, mk := range mappedKinds {
		allows := cell.Land
		if mk.name == "sea" {
			allows = cell.Water
		}
		brd.Read(0).CellKinds().Define(mk.name, cell.Kind{Pace: mk.pace, Allows: allows})
	}
	file := "geography:\n  board: {"
	for k, mk := range mappedKinds {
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
		func() error { return grav.Install(ctx) }, func() error { return topo.Install(ctx) },
		func() error { return brs.Install(ctx) }, func() error { return under.Install(ctx) },
		func() error { return sel.Install(ctx) },
		func() error { return mw.nav.Install(ctx) }, func() error { return drv.Install(ctx) },
	} {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	kinds := make([]kind.ID, len(starts))
	for i, s := range starts {
		owner := command.Issuer(1 + i)
		spec := kind.Spec{
			comp.Load(func(s storeyWalker) world.Position {
				return world.Position{AABB: plane.NewAABB(geom.NewVec(s.At.X-walkerSide/2,
					s.At.Y-walkerSide/2), walkerSide, walkerSide)}
			}),
			comp.Const(world.Velocity{}),
			comp.Load(func(s storeyWalker) world.Z {
				return world.Z{Altitude: s.Altitude, Height: 1.8}
			}),
			comp.Const(bodysWalk),
			comp.Load(func(s storeyWalker) unit.At {
				c, _ := g.CellAt(s.At)
				return unit.At{Cell: c}
			}),
			comp.Const(collision.Collider{}),
			comp.Const(world.Layers(cell.Land)),
			comp.Const(collision.Physics{}),
			comp.Const(unit.Mover{Domain: cell.Land}),
			comp.Const(steering.Pace{Share: 1}),
			comp.Tagged(sel.Tags().Selectable, sel.Tags().Selected),
			comp.Tagged(ownerpkg.Of(owner)),
		}
		name := fmt.Sprintf("walker%d", i)
		kind.Define[storeyWalker](w.Kinds(), name, spec)
		k := kind.Named[storeyWalker](w.Kinds(), name)
		kinds[i] = k.ID()
		w.Write().Seed(k.Entry(s))
	}
	if err := w.Populate(); err != nil {
		t.Fatal(err)
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	systems = append(systems, asKinds(mw.nav), goke.SystemFn{OnInit: func(si *goke.SysInit) {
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
		topo.RunPlan(rc, d)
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
	g := decked(t)
	sw := newStoreyWorld(t, g, nil, cell.Rail{})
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
