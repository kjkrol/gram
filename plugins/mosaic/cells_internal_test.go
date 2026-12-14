package mosaic

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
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

// storeysKept are the storeys a level's tiles keep, by cell, then level
func storeysKept(t *testing.T, l *mapfile.File) []mapfile.Storey {
	t.Helper()
	side, _ := l.Tiled()
	over := side * (1 << mapfile.Overview)
	var out []mapfile.Storey
	for row := range int(f32.Ceil(l.Height / over)) {
		for col := range int(f32.Ceil(l.Width / over)) {
			ss, err := l.StoreysOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, ss...)
		}
	}
	byCell(out)
	return out
}

func byCell(ss []mapfile.Storey) {
	slices.SortStableFunc(ss, func(a, b mapfile.Storey) int {
		return cmp.Or(cmp.Compare(a.Cell, b.Cell), cmp.Compare(a.Level, b.Level))
	})
}

func TestTheStoreysLaidAnewAreTheLevelsOverItsOwnRoadsAndABridgeAddedIsStoreysMore(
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
	own, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	kept := storeysKept(t, m.level)
	if len(kept) == 0 {
		t.Fatal("the level keeps no storeys")
	}
	r := NewRegrounding(Baking{})
	cells, err := r.Cells(own, own.Roads)
	if err != nil {
		t.Fatal(err)
	}
	laid, err := r.Storeys(own, own.Roads, cells)
	if err != nil {
		t.Fatal(err)
	}
	byCell(laid)
	if len(laid) != len(kept) {
		t.Fatalf("%d storeys laid anew over the level's own roads, the level keeps %d",
			len(laid), len(kept))
	}
	for i := range laid {
		if !reflect.DeepEqual(laid[i], kept[i]) {
			t.Errorf("the storey of the cell %d at the level %d differs from the level's",
				kept[i].Cell, kept[i].Level)
		}
	}
	line := []geom.Vec{geom.NewVec(40, 100), geom.NewVec(150, 170)}
	more, err := m.Retold(append(slices.Clone(features), mapfile.Feature{
		Tags:  map[string]string{"highway": "residential", "bridge": roads.Standing},
		Shape: mapfile.Line,
		Path:  line,
	}))
	if err != nil {
		t.Fatal(err)
	}
	added, err := r.Cells(more, more.Roads)
	if err != nil {
		t.Fatal(err)
	}
	bridged, err := r.Storeys(more, more.Roads, added)
	if err != nil {
		t.Fatal(err)
	}
	if len(bridged) <= len(kept) {
		t.Fatalf("%d storeys with a bridge added, %d without", len(bridged), len(kept))
	}
	along := lengthAlong(line)
	for s := 4.0; s < along-4; s += 4 {
		p := placeAlong(line, s)
		if !slices.ContainsFunc(bridged, func(st mapfile.Storey) bool {
			_, off, on := st.At(p)
			return on && off < 1
		}) {
			t.Errorf("no storey holds the bridge's line at %v", p)
		}
	}
	// its ends stand on the ground with no road beyond them: each leads onto a cell's ground
	for _, end := range line {
		if !slices.ContainsFunc(bridged, func(st mapfile.Storey) bool {
			return slices.ContainsFunc(st.Nodes, func(n mapfile.StoreyNode) bool {
				return n.Kind == mapfile.NodeCrossing && n.Level == 0 && n.Neighbour >= 0 &&
					dist64(n.At, end) < 0.5
			})
		}) {
			t.Errorf("the bridge's end at %v leads onto no cell's ground", end)
		}
	}
}

func TestABuildingIsAWalledCellOnLevelGroundMetAcrossItsDoorAlone(t *testing.T) {
	const buildings = `{"type": "Feature", "id": "house", "properties": {"building": "house"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[100, 278], [112, 278], [112, 286], [100, 286], [100, 278]]]}},
	{"type": "Feature", "id": "door", "properties": {"entrance": "yes"},
		"geometry": {"type": "Point", "coordinates": [106, 286]}},
	{"type": "Feature", "id": "shed", "properties": {"building": "shed"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[140, 270], [146, 270], [146, 276], [140, 276], [140, 270]]]}},
	{"type": "Feature", "id": "spur", "properties": {"highway": "residential"},
		"geometry": {"type": "LineString", "coordinates": [[300, 296], [300, 440]]}},
	`
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		at := bytes.Index(data, []byte(`{"type":"Feature"`))
		if at < 0 {
			t.Fatal("the level's features begin with none")
		}
		return slices.Concat(data[:at], []byte(buildings), data[at:])
	})
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	// a map's y runs north, the world's south, the level 592 m tall
	door := geom.NewVec(106, 592-286)
	built, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	// the level's own buildings stand under a map no roads were told anew of, too
	if n, err := RoadsOf(m); err != nil || len(m.held(n).on.Buildings) != 2 {
		t.Fatalf("%d buildings stand on the level as it was loaded (%v)",
			len(m.held(n).on.Buildings), err)
	}
	cells, err := NewRegrounding(Baking{}).Cells(built, built.Roads)
	if err != nil {
		t.Fatal(err)
	}
	// the spur's junction's cells are numbered before the buildings', the beds' after them
	side, _ := m.level.Tiled()
	kept, err := cellsRead(m.level, side)
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != len(kept) {
		t.Fatalf("%d cells laid anew over the level's own roads, the level keeps %d",
			len(cells), len(kept))
	}
	// as printed: a cell of no neighbour keeps none either way
	for i := range cells {
		if fmt.Sprintf("%+v", cells[i]) != fmt.Sprintf("%+v", *kept[i]) {
			t.Fatalf("over the level's own roads the cell %d differs from the level's",
				kept[i].ID)
		}
	}
	byID := map[uint32]*mapfile.Cell{}
	var house, shed *mapfile.Cell
	for i := range cells {
		c := &cells[i]
		byID[c.ID] = c
		switch {
		case c.Kind != uint8(site.Building):
			if c.Walled {
				t.Errorf("the cell %d of the kind %d is walled", c.ID, c.Kind)
			}
		case c.Box.TopLeft.X < 120:
			house = c
		default:
			shed = c
		}
	}
	if house == nil || shed == nil {
		t.Fatalf("the house's cell %v, the shed's %v", house, shed)
	}
	ground, _ := built.unheld()
	floor := ground(door)
	for _, c := range house.Rings[0] {
		if f32.Abs(c.Height-(floor-mapfile.FloorOver)) > 0.011 {
			t.Errorf("the house's corner at %v lies %.2f high, its floor %.2f", c.At, c.Height,
				floor)
		}
	}
	if !house.Walled || len(house.Neighbours) != 1 {
		t.Fatalf("the house's cell is walled %v with the neighbours %+v", house.Walled,
			house.Neighbours)
	}
	nb := house.Neighbours[0]
	mid := mul(nb.Portal[0].Add(nb.Portal[1]), 0.5)
	if dist64(mid, door) > 0.02 || f32.Abs(nb.Width-1.2) > 0.02 || f32.Abs(nb.Kerb) > 0.5 {
		t.Errorf("the house meets %d across %v, %.2f m wide, a kerb of %.2f; its door at %v",
			nb.ID, nb.Portal, nb.Width, nb.Kerb, door)
	}
	if !shed.Walled || len(shed.Neighbours) != 0 {
		t.Errorf("the shed, of no door, is walled %v with the neighbours %+v", shed.Walled,
			shed.Neighbours)
	}
	// the level's own cells are the ground's: its roads' alone are told
	for _, c := range cells {
		for _, n := range c.Neighbours {
			if (n.ID == house.ID || n.ID == shed.ID) && c.ID != nb.ID {
				t.Errorf("the cell %d of the kind %d meets a building's cell", c.ID, c.Kind)
			}
		}
	}
	if before := byID[nb.ID]; before != nil {
		if !slices.ContainsFunc(before.Neighbours, func(n mapfile.Neighbour) bool {
			return n.ID == house.ID
		}) {
			t.Errorf("the cell %d before the door does not meet the house back", nb.ID)
		}
	}
}
