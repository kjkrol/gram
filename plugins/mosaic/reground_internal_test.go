package mosaic

import (
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// TestTheGroundOfAnAreaBakedAnewIsTheLevelsOverItsOwnRoads bakes testdata/decks with its roads
// laid as bands, then the ground of two windows anew in memory: over the level's own network
// their tiles are the level's to the word; over the network with a road of the ground added in
// the first window, its tile differs where the road lies and the second's does not; over the
// level's own again, both are the level's to the word.
func TestTheGroundOfAnAreaBakedAnewIsTheLevelsOverItsOwnRoads(t *testing.T) {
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
	area := geom.NewAABB(geom.NewVec(40, 100), geom.NewVec(300, 170))
	// unlike are the tiles of the area baked over the roads m tells whose meshes differ from
	// the level's
	unlike := func(m Map) [][2]int {
		t.Helper()
		tiles, err := Reground(m, m.Roads, area, Baking{})
		if err != nil {
			t.Fatal(err)
		}
		if len(tiles) != 2 {
			t.Fatalf("%d tiles baked anew, want the two windows'", len(tiles))
		}
		var out [][2]int
		for at, g := range tiles {
			was, err := level.GroundOf(0, at[0], at[1])
			if err != nil {
				t.Fatal(err)
			}
			same := len(was.Meshes) == len(g.Meshes) && was.Origin == g.Origin &&
				was.Step == g.Step
			for i := 0; same && i < len(was.Meshes); i++ {
				if err := was.Read(i); err != nil {
					t.Fatal(err)
				}
				a, b := &was.Meshes[i], &g.Meshes[i]
				same = a.Square == b.Square && a.Finest == b.Finest &&
					a.Coarsest == b.Coarsest && a.Base == b.Base &&
					slices.Equal(a.Vertices, b.Vertices) && slices.Equal(a.Indices, b.Indices)
			}
			if !same {
				out = append(out, at)
			}
		}
		return out
	}
	if got := unlike(own); len(got) != 0 {
		t.Errorf("over the level's own roads the tiles %v differ from the level's", got)
	}
	if got := unlike(more); !slices.Equal(got, [][2]int{{0, 0}}) {
		t.Errorf("with a road added in the first tile the tiles %v differ, want the first's", got)
	}
	if got := unlike(own); len(got) != 0 {
		t.Errorf("over the level's own roads again the tiles %v differ from the level's", got)
	}
}
