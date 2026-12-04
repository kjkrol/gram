package mosaic

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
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
	if r.stood != 4 {
		t.Errorf("the windows laid %d times, want the four the area reaches once each", r.stood)
	}
}
