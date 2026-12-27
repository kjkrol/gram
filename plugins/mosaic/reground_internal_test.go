package mosaic

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	lib "github.com/kjkrol/mosaic"
)

// TestTheGroundOfSquaresBakedAnewIsTheLevelsOverItsOwnRoadsAndTheWholesOverMore bakes
// testdata/decks with its roads laid as bands, then the squares an area reaches anew in memory,
// across the borders of squares, tiles and windows: over the level's own network each square's
// meshes are the level's to the word; over the network with a road of the ground added they are
// what a bake of the whole level over it keeps, the road's lanes among them; over the level's
// own again, the level's; each window it reaches laid once, the road passing under no deck.
func TestTheGroundOfSquaresBakedAnewIsTheLevelsOverItsOwnRoadsAndTheWholesOverMore(
	t *testing.T) {
	_, dir := bakedBands(t, false)
	side, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 256, 256
	t.Cleanup(func() { bakeSide, bakeReach = side, reach })
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	level := m.level
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential"},
		Shape: mapfile.Line,
		Path:  []geom.Vec{geom.NewVec(40, 100), geom.NewVec(150, 170)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	// across the squares' borders at 128 and 256, the tiles' and the windows' at 256
	area := geom.NewAABB(geom.NewVec(40, 100), geom.NewVec(300, 280))
	levels := map[string]*mapfile.Ground{}
	levelsOwn := func(at [2]int) *mapfile.Ground {
		key := fmt.Sprint(at)
		if g, ok := levels[key]; ok {
			return g
		}
		g, err := level.GroundOf(0, at[0], at[1])
		if err != nil {
			t.Fatal(err)
		}
		for i := range g.Meshes {
			if err := g.Read(i); err != nil {
				t.Fatal(err)
			}
		}
		levels[key] = g
		return g
	}
	r := NewRegrounding(Baking{})
	// unlike are the meshes baked anew over m's roads, by square and level, that differ from
	// those of tiles or that they lack
	unlike := func(m Map, tiles func([2]int) *mapfile.Ground) []string {
		t.Helper()
		baked, err := r.Reground(m, m.Roads, area)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		squares := 0
		for at, g := range baked {
			was := tiles(at)
			if g.Origin != was.Origin || g.Step != was.Step {
				t.Fatalf("the tile %v baked anew from %v by %g, the level's from %v by %g", at,
					g.Origin, g.Step, was.Origin, was.Step)
			}
			for i := range g.Meshes {
				b := &g.Meshes[i]
				squares++
				k := slices.IndexFunc(was.Meshes, func(a mapfile.GroundMesh) bool {
					return a.Square == b.Square && a.Finest == b.Finest
				})
				if k < 0 {
					out = append(out, fmt.Sprintf("%v at %d", b.Square.TopLeft, b.Finest))
					continue
				}
				a := &was.Meshes[k]
				if a.Coarsest != b.Coarsest || a.Base != b.Base ||
					!slices.Equal(a.Vertices, b.Vertices) || !slices.Equal(a.Indices, b.Indices) {
					out = append(out, fmt.Sprintf("%v at %d", b.Square.TopLeft, b.Finest))
				}
			}
		}
		if squares == 0 {
			t.Fatal("no square baked anew")
		}
		return out
	}
	if got := unlike(own, levelsOwn); len(got) != 0 {
		t.Errorf("over the level's own roads the squares %v differ from the level's", got)
	}
	whole, err := NewRegrounding(Baking{}).Reground(more, more.Roads,
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(level.Width, level.Height)))
	if err != nil {
		t.Fatal(err)
	}
	if got := unlike(more, func(at [2]int) *mapfile.Ground { return whole[at] }); len(got) != 0 {
		t.Errorf("with a road added the squares %v differ from the whole level's bake", got)
	}
	if got := unlike(more, levelsOwn); len(got) == 0 {
		t.Error("with a road added every square is the level's, want the road's laid in some")
	}
	if got := unlike(own, levelsOwn); len(got) != 0 {
		t.Errorf("over the level's own roads again the squares %v differ from the level's", got)
	}
	// the ground lies by the roads' edges, and the added road within reach of all four: each
	// is laid as the roads change, over the level's own, with the road and without it again,
	// and kept between the two bakes with it
	if r.stood != 12 {
		t.Errorf("the windows laid %d times, want the four the area reaches thrice each",
			r.stood)
	}
}

// TestTheLinesFromAfarToldAnewAreTheLevelsOverItsOwnRoadsAndFollowThoseBuiltAndRazed bakes
// testdata/decks with its roads laid as bands: the lines of its overview's tiles told anew in
// memory over its own roads are those the bake kept; over a road more they keep its line, over
// the roads without its residential one none along it.
func TestTheLinesFromAfarToldAnewAreTheLevelsOverItsOwnRoadsAndFollowThoseBuiltAndRazed(
	t *testing.T) {
	_, dir := bakedBands(t, false)
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegrounding(Baking{})
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(decksSide, decksSide))
	lines := func(features []mapfile.Feature, area geom.AABB) map[[2]int][]mapfile.LinePiece {
		t.Helper()
		told, err := m.Retold(features)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Lines(told, told.Roads, area)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// along reports whether a piece of the lines runs along the way from a to b
	along := func(lines map[[2]int][]mapfile.LinePiece, a, b geom.Vec) bool {
		mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
		for _, tile := range lines {
			for _, p := range tile {
				if segDist(mid, p.From, p.To) < 0.5 && segDist(p.From, a, b) < lineStray+0.5 &&
					segDist(p.To, a, b) < lineStray+0.5 {
					return true
				}
			}
		}
		return false
	}
	own := lines(features, world)
	if len(own) == 0 {
		t.Fatal("no tile of the overview told anew")
	}
	pieces := 0
	for at, told := range own {
		kept, err := m.level.LinesOf(mapfile.Overview, at[0], at[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(told) != len(kept) {
			t.Fatalf("the tile %v told anew in %d pieces, the level keeps %d", at, len(told),
				len(kept))
		}
		pieces += len(told)
		for i, p := range told {
			k := kept[i]
			near := func(a, b float32) bool { return f32.Abs(a-b) <= 0.05 }
			if !near(p.From.X, k.From.X) || !near(p.From.Y, k.From.Y) || !near(p.To.X, k.To.X) ||
				!near(p.To.Y, k.To.Y) || !near(p.Heights[0], k.Heights[0]) ||
				!near(p.Heights[1], k.Heights[1]) || !near(p.Half, k.Half) || p.Rank != k.Rank ||
				p.Water != k.Water || p.Under != k.Under || p.Kind != k.Kind ||
				!near(p.Along, k.Along) {
				t.Errorf("the tile %v's piece %d told anew %+v, the level keeps %+v", at, i, p, k)
			}
		}
	}
	if pieces == 0 {
		t.Fatal("the level keeps no lines")
	}
	from, to := geom.NewVec(40, 100), geom.NewVec(150, 170)
	if along(own, from, to) {
		t.Fatal("a line along the road to build before it is built")
	}
	area := geom.NewAABB(from, to)
	built := lines(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential"},
		Shape: mapfile.Line,
		Path:  []geom.Vec{from, to},
	}), area)
	if !along(built, from, to) {
		t.Error("no line along the road built")
	}
	if len(built) >= len(own) && len(own) > 1 {
		t.Errorf("%d tiles told anew of an area in one, of %d", len(built), len(own))
	}
	var fewer []mapfile.Feature
	var razed []geom.Vec
	for _, f := range features {
		if f.Tags["highway"] == "residential" && razed == nil {
			razed = f.Path
			continue
		}
		fewer = append(fewer, f)
	}
	if razed == nil {
		t.Fatal("the level has no residential road")
	}
	a, b := razed[0], razed[1]
	if !along(own, a, b) {
		t.Fatalf("no line along the level's road from %v to %v", a, b)
	}
	if along(lines(fewer, world), a, b) {
		t.Error("a line along the road razed")
	}
}

func TestASquareDrawingATriangleThatReachesAChangedAreaIsBakedAnew(t *testing.T) {
	v := geom.NewVec
	k := &baking{b: Baking{Sector: 128}, width: 512, height: 512}
	// a coarse triangle from by a road in the north down into the square south of it
	w := windowGround{core: geom.NewAABB(v(0, 0), v(512, 512)),
		shown: []lib.Mesh{{Positions: []float32{84, 305, 0, 20, 420, 0, 100, 430, 0}}}}
	road := geom.NewAABB(v(0, 232), v(512, 360))
	north := geom.NewAABB(v(0, 256), v(128, 384))
	south := geom.NewAABB(v(0, 384), v(128, 512))
	got := k.drawing(w, []geom.AABB{road}, []geom.AABB{north})
	if !slices.Equal(got, []geom.AABB{north, south}) {
		t.Fatalf("baked anew %v, want the square the area reaches and the one south of it", got)
	}
	far := geom.NewAABB(v(0, 0), v(512, 100))
	if got := k.drawing(w, []geom.AABB{far}, []geom.AABB{north}); len(got) != 1 {
		t.Fatalf("baked anew %v for an area no triangle reaches, want the square alone", got)
	}
}
