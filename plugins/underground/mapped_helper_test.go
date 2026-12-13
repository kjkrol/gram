package underground_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/topography"
	"github.com/kjkrol/gram/plugins/underground"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

const deckedSide = 592

// decked is the mosaic's level of decks baked (mosaic's testdata), a ridge 12 m high raised over
// the middle of its tube, the heads and the portals on the plane, its features as features says
func decked(t testing.TB, features func(string) string) grid.Mapped {
	return deckedOver(t, features, 17, 20, 1200)
}

// deckedOver is decked, its ridge over the rows of 16 m from first to last, rise hundredths of a
// metre high
func deckedOver(t testing.TB, features func(string) string, first, last int,
	rise uint16) grid.Mapped {
	t.Helper()
	return deckedLaid(t, features, false, first, last, rise)
}

// deckedLaid is deckedOver, its roads of the ground laid as bands of their own where banded
func deckedLaid(t testing.TB, features func(string) string, banded bool, first, last int,
	rise uint16) grid.Mapped {
	t.Helper()
	over := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../mosaic/testdata/decks", f))
		if err != nil {
			t.Fatal(err)
		}
		over[f] = &fstest.MapFile{Data: raw}
	}
	if features != nil {
		over["features.geojson"].Data = []byte(features(string(over["features.geojson"].Data)))
	}
	over["heights.png"].Data = ridged(t, over["heights.png"].Data, first, last, rise)
	if banded {
		over["level.yaml"].Data = append(over["level.yaml"].Data,
			"\nmosaic:\n  roads: bands\n"...)
	}
	dir := t.TempDir()
	if err := mosaic.Cut(over, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(deckedSide, deckedSide)
	if board == nil {
		board = &site.Board{}
	}
	if err := mapfile.CutBoard(dir, "level.yaml", board.Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mosaic.Bake(m, worked.Roads, deckedSide, deckedSide, dir, "level.yaml",
		mosaic.Baking{}); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// bent has the decked level's tube turn east on its way north, the road beyond it with it: north
// up in the features, so its places' y run the other way
func bent(features string) string {
	features = strings.Replace(features, `"coordinates":[[420,236],[420,356]]`,
		`"coordinates":[[420,236],[420,290],[450,330],[450,356]]`, 1)
	return strings.Replace(features, `"coordinates":[[420,356],[420,552]]`,
		`"coordinates":[[450,356],[450,552]]`, 1)
}

// ridged is the level's heights, pixels of 16 m, with a ridge rise hundredths of a metre high
// over the tube from the row first to last
func ridged(t testing.TB, raw []byte, first, last int, rise uint16) []byte {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := img.(*image.Gray16)
	if !ok {
		t.Fatalf("heights of %T", img)
	}
	for row := first; row <= last; row++ {
		for col := 23; col <= 29; col++ {
			px := g.Gray16At(col, row)
			px.Y += rise
			g.SetGray16(col, row, px)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, g); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// the kinds of the decked level's cells by the map's numbers, and of its surfaces, all of the
// land but the sea, the mouth's look clear
var (
	mappedCells = []string{"lane", "pavement", "verge", "middle", "sector", "island", "bank",
		"separator", "islet", "square", "pedestrian", "footway", "green", "track", "crossing",
		"steps", "car park", "building", "ground", "sea"}
	mappedSurfaces = map[uint8]string{0: "ground", 1: "lane", 2: "pavement", 3: "verge",
		4: "bank", 5: "middle", 6: "square", 7: "separator", 8: "footway", 9: "green",
		10: "track", 11: "crossing", 12: "steps", 13: "car park", 14: "sea", 17: "mouth"}
)

// clearLooks are the kinds the mapped world's ground is left out where it is of
var clearLooks = map[string]bool{"mouth": true}

// mapped is a world over a decked level as the island's game makes one: the topography over its
// meshes, the map's tubes laid by the underground, the interiors keeping who is in them, and a
// walker
type mapped struct {
	t     *testing.T
	g     grid.Mapped
	w     *world.Plugin
	board *board.Plugin
	topo  *topography.Plugin
	under *underground.Plugin
	ecs   *goke.ECS
	drawn []render.Source
	tube  render.Source
	// the plugins and the sources publishing once a frame, as the engine has them publish
	publishers []plugin.Publisher
	walker     uid.UID64

	units     *goke.Query
	base      goke.Comp[world.Base]
	z         goke.Comp[world.Z]
	inside    goke.OptComp[interiors.Inside]
	sheltered goke.OptComp[light.Sheltered]
	wholes    *goke.Query
	shelter   goke.Comp[light.Shelter]
}

// a walker of the mapped world, where it starts
type mappedWalker struct{ At geom.Vec }

// newMapped is a mapped world over g, a walker standing at walker
func newMapped(t *testing.T, g grid.Mapped, walker geom.Vec) *mapped {
	t.Helper()
	d := &mapped{t: t, g: g}
	d.w = world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: deckedSide, Height: deckedSide},
		Entities: world.EntitiesCfg{MaxCount: 128, MinSize: 0, MaxSize: 16},
		Heights:  true,
		Scale:    world.Scale{Metres: 1},
		Sectors:  world.SectorsCfg{Buckets: 2},
		LOD:      lod.Ladder{Scales: [lod.Levels - 1]float32{0, 0, 0.5, 0.2, 0.05, 0}},
	})
	m := motion.NewPlugin(d.w)
	col := collision.NewPlugin(d.w, m)
	lt := light.NewPlugin(d.w, light.Config{}).
		WithDistant(light.Distant{Dir: [3]float32{0.4, 0.3, 0.87}, Strength: 0.8, Ambient: 0.4})
	d.board = board.NewPlugin(g, &cell.MultipleOccupancy{}, d.w).
		WithMotion(m, cell.DefaultHiking).WithCollision(col)
	d.topo = topography.NewPlugin(d.w, d.board, lt, topography.Config{})
	d.under = underground.NewPlugin(d.w, d.board, underground.Config{})
	in := interiors.NewPlugin(d.w, d.board)
	d.under.Types().Define("tunnel", underground.Spec{Allows: cell.Land, Width: 8, Clear: 5,
		Pace: 1})
	kinds := d.board.Read(0).CellKinds()
	all := append(append([]string(nil), mappedCells...), "mouth")
	for _, name := range all {
		allows := cell.Land
		if name == "sea" {
			allows = cell.Water
		}
		kinds.Define(name, cell.Kind{Pace: 1, Allows: allows})
	}
	a := d.board.NewAtlas(8)
	for _, name := range all {
		look := color.RGBA{R: 110, G: 150, B: 75, A: 255}
		if clearLooks[name] {
			look = color.RGBA{}
		}
		a.Add(name, render.Solid(look))
	}
	a.Close()
	units := board.NewUnits(d.board, board.Shape{Size: 0.6, Height: 1.8},
		func(r mappedWalker) geom.Vec { return r.At })
	units.Define("walker", unit.Mover{Domain: cell.Land},
		steering.Steering{MaxSpeed: 5, Accel: 10, Brake: 20, V0: 2.5, TurnRate: 0.15})
	file := "geography:\n  board: {"
	for k, name := range mappedCells {
		file += fmt.Sprintf("%d: %s, ", k, name)
	}
	file += "}\n  surfaces: {"
	for k, name := range mappedSurfaces {
		file += fmt.Sprintf("%d: %s, ", k, name)
	}
	file += "}\nboard:\n  entities:\n    - {kind: tunnel, storeys: true}\n"
	level, err := d.board.Lay(fstest.MapFS{"board.yaml": {Data: []byte(file)}}, "board.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.under.Write().Spawn(level); err != nil {
		t.Fatal(err)
	}
	d.w.Write().Seed(units.Named("walker").Entry(mappedWalker{walker}))
	ctx := &installer{ecs: goke.New()}
	for _, p := range []plugin.Plugin{d.w, m, col, lt, d.board, d.topo, d.under, in} {
		before := len(ctx.drawn)
		if err := p.Install(ctx); err != nil {
			t.Fatal(err)
		}
		if p == plugin.Plugin(d.under) {
			d.tube = ctx.drawn[before]
		}
	}
	for _, populate := range []func() error{d.w.Populate, d.board.Populate, d.topo.Populate,
		d.under.Populate} {
		if err := populate(); err != nil {
			t.Fatal(err)
		}
	}
	d.drawn = ctx.drawn
	for _, v := range []any{d.w, m, col, lt, d.board, d.topo, d.under, in} {
		if p, ok := v.(plugin.Publisher); ok {
			d.publishers = append(d.publishers, p)
		}
	}
	for _, s := range d.drawn {
		if p, ok := s.(plugin.Publisher); ok {
			d.publishers = append(d.publishers, p)
		}
	}
	var systems []goke.System
	for _, produce := range ctx.pending {
		systems = append(systems, produce()...)
	}
	for _, s := range d.drawn {
		if b, ok := s.(plugin.Bound); ok {
			systems = append(systems, goke.SystemFn{OnInit: b.Init})
		}
	}
	systems = append(systems, goke.SystemFn{OnInit: func(si *goke.SysInit) {
		d.units = si.NewQueryBuilder(&d.base, &d.z).Include(goke.Include[unit.Mover]()).
			Optional(&d.inside).Optional(&d.sheltered).Build()
		d.wholes = si.NewQueryBuilder(&d.shelter).Build()
	}})
	ctx.ecs.Setup(systems...)
	ctx.ecs.SetPlan(func(rc goke.RunCtx, dt time.Duration) {
		d.under.RunPlan(rc, dt)
		d.w.RunPlan(rc, dt)
		lt.RunPlan(rc, dt)
		m.RunPlan(rc, dt)
		col.RunPlan(rc, dt)
		d.board.RunPlan(rc, dt)
		in.RunPlan(rc, dt)
		d.topo.RunPlan(rc, dt)
		rc.Sync()
		d.w.Write().Clock().Replay(rc, dt)
	})
	d.ecs = ctx.ecs
	for range 3 {
		d.ecs.Tick(time.Second / 60)
	}
	for d.units.All(); d.units.Next(); {
		d.walker = d.units.Cursor().IDs[0]
	}
	return d
}

// place has the walker stand at at with its feet at feet, and the world tick a second
func (d *mapped) place(at geom.Vec, feet float32) {
	for d.units.All(); d.units.Next(); {
		cur := d.units.Cursor()
		bases, zs := d.base.Slice(cur), d.z.Slice(cur)
		for i := range cur.IDs {
			bases[i].Pos = world.Position{AABB: plane.NewAABB(geom.NewVec(at.X-0.3, at.Y-0.3),
				0.6, 0.6)}
			zs[i].Altitude = feet
		}
	}
	for range 60 {
		d.ecs.Tick(time.Second / 60)
	}
}

// composer composes the world's sources in its light
func (d *mapped) composer(sources ...render.Source) *render.Composer {
	if sources == nil {
		sources = d.drawn
	}
	c := render.NewComposer(sources...)
	c.Light(d.w.Read(0).Lights)
	return c
}

// frame ticks the world, has it publish as the engine does and draws it onto screen through cam
// as composer composes it
func (d *mapped) frame(composer *render.Composer, screen *render.Image, cam camera.Camera) {
	d.ecs.Tick(time.Second / 60)
	for _, p := range d.publishers {
		p.Publish()
	}
	for _, p := range d.publishers {
		p.Swap()
	}
	composer.DrawWorld(screen, cam)
}

// observing is a camera the world's sectors are seen by
type observing struct{ cam camera.Camera }

func (o observing) Observers(each func(camera.Camera)) { each(o.cam) }
