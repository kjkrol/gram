package mosaic

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// squareCells are a level's cells of the ground's own, cols by rows squares of 16 m, numbered
// from 1 a row at a time, each beside those sharing an edge with it
func squareCells(cols, rows int) *baking {
	const side = 16
	k := &baking{cells: map[int][]baked{}, pcols: 1}
	id := func(c, r int) uint32 { return uint32(r*cols + c + 1) }
	for r := range rows {
		for c := range cols {
			x, y := float32(c*side), float32(r*side)
			cl := mapfile.Cell{ID: id(c, r), Kind: GroundCell,
				Anchor: geom.NewVec(x+side/2, y+side/2),
				Box:    geom.NewAABB(geom.NewVec(x, y), geom.NewVec(x+side, y+side)),
				Rings: [][]mapfile.Corner{{{At: geom.NewVec(x, y)}, {At: geom.NewVec(x+side, y)},
					{At: geom.NewVec(x+side, y+side)}, {At: geom.NewVec(x, y+side)}}}}
			for _, d := range [...][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if n, m := c+d[0], r+d[1]; n >= 0 && n < cols && m >= 0 && m < rows {
					cl.Neighbours = append(cl.Neighbours, mapfile.Neighbour{ID: id(n, m)})
				}
			}
			k.cells[0] = append(k.cells[0], baked{cell: cl})
		}
	}
	return k
}

func stream(id string, at ...geom.Vec) mapfile.Feature {
	return mapfile.Feature{ID: id, Tags: map[string]string{"waterway": "stream"},
		Shape: mapfile.Line, Path: at}
}

// downs are the cells a level's water runs on into, by cell, mapfile.NoCell where it ends;
// failing where some cell's water comes back to it
func downs(t *testing.T, k *baking, all ...mapfile.Feature) map[uint32]uint32 {
	t.Helper()
	byTile, _ := k.flowsOf(all)
	out := map[uint32]uint32{}
	for _, w := range byTile[0] {
		out[w.Cell] = w.Down
	}
	for id := range out {
		at := id
		for range len(out) + 1 {
			if at = out[at]; at == mapfile.NoCell {
				break
			}
			if at == id {
				t.Fatalf("the water of cell %d runs down back to it: %v", id, out)
			}
		}
	}
	return out
}

// TestALineWindingOverABorderRunsOnFromItsLastCrossing has a stream wind across the border of
// two cells three times before it runs on south: no cell runs on into one running down to it,
// and every cell it crosses runs down to its last.
func TestALineWindingOverABorderRunsOnFromItsLastCrossing(t *testing.T) {
	got := downs(t, squareCells(2, 3), stream("way/1", geom.NewVec(8, 4), geom.NewVec(20, 6),
		geom.NewVec(12, 8), geom.NewVec(20, 10), geom.NewVec(12, 12), geom.NewVec(12, 20),
		geom.NewVec(12, 36)))
	want := map[uint32]uint32{2: 1, 1: 3, 3: 5, 5: mapfile.NoCell}
	if len(got) != len(want) {
		t.Fatalf("the water runs %v, want %v", got, want)
	}
	for id, d := range want {
		if got[id] != d {
			t.Errorf("cell %d runs on into %d, want %d (%v)", id, got[id], d, got)
		}
	}
}

// TestTwoLinesCrossingTwoCellsEitherWayKeepTheFirstsWay has a stream end in a cell beside the
// one it came from and another cross the two the other way: the second's flow back is never
// told, every cell runs on as the first told it.
func TestTwoLinesCrossingTwoCellsEitherWayKeepTheFirstsWay(t *testing.T) {
	got := downs(t, squareCells(2, 2),
		stream("way/1", geom.NewVec(8, 4), geom.NewVec(24, 4)),
		stream("way/2", geom.NewVec(24, 8), geom.NewVec(8, 8), geom.NewVec(8, 24)))
	want := map[uint32]uint32{1: 2, 2: mapfile.NoCell, 3: mapfile.NoCell}
	if len(got) != len(want) {
		t.Fatalf("the water runs %v, want %v", got, want)
	}
	for id, d := range want {
		if got[id] != d {
			t.Errorf("cell %d runs on into %d, want %d (%v)", id, got[id], d, got)
		}
	}
}
