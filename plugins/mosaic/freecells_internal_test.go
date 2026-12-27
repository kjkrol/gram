package mosaic

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// freeLevel is the decks level baked with houses of a map's outlines, x and y running east and
// north, the first with a door at door where it is not the zero place; and its cells
func freeLevel(t *testing.T, door [2]float32, houses ...[4]float32) []*mapfile.Cell {
	t.Helper()
	var features string
	for i, h := range houses {
		features += fmt.Sprintf(`{"type": "Feature", "id": "house%d", "properties": `+
			`{"building": "house"}, "geometry": {"type": "Polygon", "coordinates": `+
			`[[[%g, %g], [%g, %g], [%g, %g], [%g, %g], [%g, %g]]]}},`, i, h[0], h[1], h[2], h[1],
			h[2], h[3], h[0], h[3], h[0], h[1])
	}
	if door != [2]float32{} {
		features += fmt.Sprintf(`{"type": "Feature", "id": "door", "properties": `+
			`{"entrance": "yes"}, "geometry": {"type": "Point", "coordinates": [%g, %g]}},`,
			door[0], door[1])
	}
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		at := bytes.Index(data, []byte(`{"type":"Feature"`))
		if at < 0 {
			t.Fatal("the level's features begin with none")
		}
		return slices.Concat(data[:at], []byte(features), data[at:])
	})
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	side, _ := m.level.Tiled()
	cells, err := cellsRead(m.level, side)
	if err != nil {
		t.Fatal(err)
	}
	return cells
}

// a map's y runs north, the world's south, the decks level 592 m tall
func freeWorld(x, y float32) geom.Vec { return geom.NewVec(x, 592-y) }

func freeGroundOwn(c *mapfile.Cell) bool { return c.Stretch < 0 && c.Junction < 0 && !c.Walled }

func freeCellAt(cells []*mapfile.Cell, at geom.Vec, ok func(*mapfile.Cell) bool) *mapfile.Cell {
	for _, c := range cells {
		if ok(c) && inCell(c, at) {
			return c
		}
	}
	return nil
}

// freeReached reports whether a walk from one cell over neighbours ok says reaches another
func freeReached(cells []*mapfile.Cell, from, to *mapfile.Cell, ok func(*mapfile.Cell) bool) bool {
	byID := map[uint32]*mapfile.Cell{}
	for _, c := range cells {
		byID[c.ID] = c
	}
	seen := map[uint32]bool{from.ID: true}
	for q := []*mapfile.Cell{from}; len(q) > 0; q = q[1:] {
		if q[0].ID == to.ID {
			return true
		}
		for _, nb := range q[0].Neighbours {
			if o := byID[nb.ID]; o != nil && !seen[o.ID] && ok(o) {
				seen[o.ID] = true
				q = append(q, o)
			}
		}
	}
	return false
}

func TestAHouseInTheGroundsCellsLeavesPiecesRoundItWalkedRound(t *testing.T) {
	house := [4]float32{100, 380, 112, 388}
	cells := freeLevel(t, [2]float32{}, house)
	for x := house[0] + 0.05; x < house[2]; x += 0.5 {
		for y := house[1] + 0.05; y < house[3]; y += 0.5 {
			if c := freeCellAt(cells, freeWorld(x, y), freeGroundOwn); c != nil {
				t.Fatalf("the ground's cell %d holds %v, within the house", c.ID, freeWorld(x, y))
			}
		}
	}
	west := freeCellAt(cells, freeWorld(98.5, 384), freeGroundOwn)
	east := freeCellAt(cells, freeWorld(113.5, 384), freeGroundOwn)
	if west == nil || east == nil {
		t.Fatalf("the ground beside the house: west %v, east %v", west, east)
	}
	if !freeReached(cells, west, east, freeGroundOwn) {
		t.Error("no walk over the ground's cells leads round the house")
	}
	freePaired(t, cells)
}

func TestAHousesDoorMeetsThePieceOfTheGroundBeforeItsSill(t *testing.T) {
	house := [4]float32{100, 380, 112, 388}
	cells := freeLevel(t, [2]float32{106, 388}, house)
	var walled *mapfile.Cell
	for _, c := range cells {
		if c.Walled {
			walled = c
		}
	}
	if walled == nil || len(walled.Neighbours) != 1 {
		t.Fatalf("the house's cell %+v", walled)
	}
	before := freeCellAt(cells, freeWorld(106, 388.75), freeGroundOwn)
	if before == nil || walled.Neighbours[0].ID != before.ID {
		t.Fatalf("the house meets %d, the piece before its sill is %v", walled.Neighbours[0].ID,
			before)
	}
	if inCell(before, freeWorld(106, 384)) {
		t.Error("the cell before the sill holds the house")
	}
}

func TestATerraceAcrossTheGroundsCellsLeavesNoWayAcrossItButRoundItsEnds(t *testing.T) {
	var terrace [][4]float32
	for x := float32(60); x < 150; x += 14.5 {
		terrace = append(terrace, [4]float32{x, 380, x + 15, 390})
	}
	cells := freeLevel(t, [2]float32{}, terrace...)
	north := freeCellAt(cells, freeWorld(105, 391), freeGroundOwn)
	south := freeCellAt(cells, freeWorld(105, 379), freeGroundOwn)
	if north == nil || south == nil {
		t.Fatalf("the ground beside the terrace: north %v, south %v", north, south)
	}
	along := func(c *mapfile.Cell) bool {
		m := c.Middle
		return freeGroundOwn(c) && m.X > 64 && m.X < 140 && m.Y > 592-400 && m.Y < 592-370
	}
	if freeReached(cells, north, south, along) {
		t.Error("the ground's cells along the terrace lead across it")
	}
	if !freeReached(cells, north, south, func(*mapfile.Cell) bool { return true }) {
		t.Error("no walk leads round the terrace's ends")
	}
	freePaired(t, cells)
}

func TestTheGroundsCellsCutSideBySideMeetAlongTheEdgeTheyShared(t *testing.T) {
	house := [4]float32{100, 380, 112, 388}
	cells := freeLevel(t, [2]float32{}, house)
	near := func(c *mapfile.Cell) bool {
		if !freeGroundOwn(c) {
			return false
		}
		for _, k := range c.Rings[0] {
			if k.At.X > house[0]-0.05 && k.At.X < house[2]+0.05 &&
				k.At.Y > 592-house[3]-0.05 && k.At.Y < 592-house[1]+0.05 {
				return true
			}
		}
		return false
	}
	byID := map[uint32]*mapfile.Cell{}
	for _, c := range cells {
		byID[c.ID] = c
	}
	met := 0
	for _, c := range cells {
		if !near(c) {
			continue
		}
		for _, nb := range c.Neighbours {
			o := byID[nb.ID]
			if o == nil || !near(o) || nb.Width == 0 {
				continue
			}
			met++
			for _, end := range nb.Portal {
				if freeOff(c, end) > 0.01 || freeOff(o, end) > 0.01 {
					t.Errorf("the cells %d and %d meet at %v, off their outlines", c.ID, o.ID, end)
				}
			}
			if d := dist64(nb.Portal[0], nb.Portal[1]); math.Abs(d-float64(nb.Width)) > 0.02 {
				t.Errorf("the cells %d and %d meet %.3f wide along %.3f", c.ID, o.ID, nb.Width, d)
			}
		}
	}
	if met == 0 {
		t.Error("no two cells round the house meet")
	}
}

func TestALevelWithNoBuildingBakesItsCellsAsBefore(t *testing.T) {
	bare := freeLevel(t, [2]float32{})
	freeing = func(*baking, []*baked, uint32) ([]*baked, int, error) { return nil, 0, nil }
	defer func() { freeing = (*baking).freeCells }()
	before := freeLevel(t, [2]float32{})
	if len(bare) != len(before) {
		t.Fatalf("%d cells, %d before", len(bare), len(before))
	}
	for i := range bare {
		if fmt.Sprintf("%+v", *bare[i]) != fmt.Sprintf("%+v", *before[i]) {
			t.Fatalf("the cell %d differs from the one baked before", bare[i].ID)
		}
	}
}

// freePaired holds every two neighbours told so both ways along one stretch
func freePaired(t *testing.T, cells []*mapfile.Cell) {
	t.Helper()
	byID := map[uint32]*mapfile.Cell{}
	for _, c := range cells {
		byID[c.ID] = c
	}
	for _, c := range cells {
		if len(c.Neighbours) > roadNears {
			t.Errorf("the cell %d has %d neighbours", c.ID, len(c.Neighbours))
		}
		for _, nb := range c.Neighbours {
			o := byID[nb.ID]
			back := -1
			if o != nil {
				back = slices.IndexFunc(o.Neighbours, func(n mapfile.Neighbour) bool {
					return n.ID == c.ID
				})
			}
			if back < 0 {
				t.Errorf("the cell %d meets %d, not met back", c.ID, nb.ID)
				continue
			}
			if p := o.Neighbours[back].Portal; p[0] != nb.Portal[1] || p[1] != nb.Portal[0] {
				t.Errorf("the cells %d and %d meet along %v and %v", c.ID, o.ID, nb.Portal, p)
			}
		}
	}
}

func freeOff(c *mapfile.Cell, p geom.Vec) float64 {
	best := math.Inf(1)
	for _, r := range c.Rings {
		ring := make([]geom.Vec, len(r))
		for i, k := range r {
			ring[i] = k.At
		}
		best = min(best, float64(polyDist(ring, p)))
	}
	return best
}
