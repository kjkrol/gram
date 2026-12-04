package mosaic

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// TestTheCellsLaidAnewAreTheLevelsOverItsOwnRoadsAndLieAlongARoadAdded lays the cells of
// testdata/decks with its roads laid as bands anew in memory: over the level's own network
// they are the level's to the word; with a road of the ground added the ground's own are the
// level's but for their neighbours among the roads', roads' cells hold the road's line all
// along it and every cell is told back by each of its neighbours.
func TestTheCellsLaidAnewAreTheLevelsOverItsOwnRoadsAndLieAlongARoadAdded(t *testing.T) {
	_, dir := bakedBands(t, false)
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	line := []geom.Vec{geom.NewVec(40, 100), geom.NewVec(150, 170)}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential"},
		Shape: mapfile.Line,
		Path:  line,
	}))
	if err != nil {
		t.Fatal(err)
	}
	side, _ := m.level.Tiled()
	kept, err := cellsRead(m.level, side)
	if err != nil {
		t.Fatal(err)
	}
	road := func(c *mapfile.Cell) bool { return c.Stretch >= 0 || c.Junction >= 0 }
	grounds := slices.IndexFunc(kept, road)
	if grounds <= 0 {
		t.Fatalf("the level's first road's cell is its %d-th", grounds)
	}
	r := NewRegrounding(Baking{})
	cells, err := r.Cells(own, own.Roads)
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != len(kept) {
		t.Fatalf("%d cells laid anew over the level's own roads, the level keeps %d",
			len(cells), len(kept))
	}
	var unlike []uint32
	for i := range cells {
		if !reflect.DeepEqual(cells[i], *kept[i]) {
			unlike = append(unlike, kept[i].ID)
		}
	}
	if len(unlike) != 0 {
		t.Errorf("over the level's own roads the cells %v differ from the level's", unlike)
	}
	added, err := r.Cells(more, more.Roads)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) <= len(cells) {
		t.Errorf("%d cells with a road added, %d without", len(added), len(cells))
	}
	for i := range grounds {
		a, b := added[i], *kept[i]
		if road(&a) {
			t.Fatalf("the cell %d is a road's with a road added, the ground's in the level", i)
		}
		ownOf := func(c mapfile.Cell) []mapfile.Neighbour {
			return slices.DeleteFunc(slices.Clone(c.Neighbours),
				func(n mapfile.Neighbour) bool { return int(n.ID) >= grounds })
		}
		if !reflect.DeepEqual(ownOf(a), ownOf(b)) {
			t.Errorf("the ground's cell %d's own neighbours changed with a road added", i)
		}
		a.Neighbours, b.Neighbours = nil, nil
		if !reflect.DeepEqual(a, b) {
			t.Errorf("the ground's cell %d changed with a road added", i)
		}
	}
	rings := func(c *mapfile.Cell) [][]geom.Vec {
		out := make([][]geom.Vec, len(c.Rings))
		for i, ring := range c.Rings {
			for _, k := range ring {
				out[i] = append(out[i], k.At)
			}
		}
		return out
	}
	along := lengthAlong(line)
	for s := 2.0; s < along-2; s += 4 {
		p := placeAlong(line, s)
		if !slices.ContainsFunc(added[grounds:], func(c mapfile.Cell) bool {
			return inRings(rings(&c), p)
		}) {
			t.Errorf("no road's cell holds the road's line at %v", p)
		}
	}
	var untold []string
	for _, c := range added {
		for _, n := range c.Neighbours {
			if int(n.ID) >= len(added) {
				t.Fatalf("the cell %d's neighbour %d is none of the %d", c.ID, n.ID, len(added))
			}
			if !slices.ContainsFunc(added[n.ID].Neighbours,
				func(b mapfile.Neighbour) bool { return b.ID == c.ID }) {
				untold = append(untold, fmt.Sprintf("%d of %d", n.ID, c.ID))
			}
		}
	}
	if len(untold) != 0 {
		t.Errorf("neighbours not told back: %v", untold)
	}
}
