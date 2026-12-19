package mosaic

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// twoRooms is buildings' house of two rooms (16 m by 8, a metre a unit): its rooms side by side
// along its y, a door between them on the line y 0 from x -1.5 to -0.5, its door out of the
// room at +y on its face x 4, from y 3.5 to 4.5
func twoRooms(t *testing.T) model.Mesh {
	t.Helper()
	glb, err := os.ReadFile("../buildings/testdata/rooms.glb")
	if err != nil {
		t.Fatal(err)
	}
	return model.Must(glb)
}

// turned30 is the house of two rooms standing turned so its length runs 30 degrees off the
// world's x, its door looking north-east to the decks' residential road, about (300, 318) of the
// world: where a place of its frame lies, and its outline as the map draws it, its y north
func turned30() (func([2]float32) geom.Vec, string) {
	mid := geom.NewVec(300, 318)
	// the model's x, its front, 60 degrees off the world's x towards its -y
	sin, cos := f32.Sincos(-60 * math.Pi / 180)
	at := func(p [2]float32) geom.Vec {
		return geom.NewVec(mid.X+cos*p[0]-sin*p[1], mid.Y+sin*p[0]+cos*p[1])
	}
	mapped := func(p geom.Vec) string { return fmt.Sprintf("[%.4f, %.4f]", p.X, 592-p.Y) }
	var ring []string
	for _, c := range [][2]float32{{-4, -8}, {-4, 8}, {4, 8}, {4, -8}, {-4, -8}} {
		ring = append(ring, mapped(at(c)))
	}
	door := at([2]float32{4, 4})
	told := fmt.Sprintf(`{"type": "Feature", "id": "lodge", "properties": {"building": "lodge"},
		"geometry": {"type": "Polygon", "coordinates": [[%s, %s, %s, %s, %s]]}},
	{"type": "Feature", "id": "lodge door", "properties": {"entrance": "yes", "width": "1"},
		"geometry": {"type": "Point", "coordinates": %s}},
	`, ring[0], ring[1], ring[2], ring[3], ring[4], mapped(door))
	return at, told
}

func TestAModelsRoomsAreACellEachTurnedAsItStandsJoinedByItsDoors(t *testing.T) {
	at, told := turned30()
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		i := bytes.Index(data, []byte(`{"type":"Feature"`))
		if i < 0 {
			t.Fatal("the level's features begin with none")
		}
		return slices.Concat(data[:i], []byte(told), data[i:])
	})
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	built, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	laid := func(b Baking) []mapfile.Cell {
		cells, err := NewRegrounding(b).Cells(built, built.Roads)
		if err != nil {
			t.Fatal(err)
		}
		var walled []mapfile.Cell
		for _, c := range cells {
			if c.Kind == uint8(site.Building) && c.Walled {
				walled = append(walled, c)
			}
		}
		return walled
	}
	if plain := laid(Baking{}); len(plain) != 1 || !plain[0].Walled {
		t.Fatalf("a building of no model is %d cells, want its one walled cell", len(plain))
	}
	cells := laid(Baking{Models: map[string]model.Mesh{"lodge": twoRooms(t)}})
	if len(cells) != 2 {
		t.Fatalf("the house of two rooms is %d cells, want a room each", len(cells))
	}
	near := func(a, b geom.Vec, by float32) bool { return f32.Hypot(a.X-b.X, a.Y-b.Y) <= by }
	// its rooms' middles, the plan's room.east at y -3.9 and room.west at 3.9 of its frame
	east, west := cells[0], cells[1]
	if near(east.Middle, at([2]float32{0, 3.925}), 0.01) {
		east, west = west, east
	}
	if !near(east.Middle, at([2]float32{0, -3.925}), 0.01) ||
		!near(west.Middle, at([2]float32{0, 3.925}), 0.01) {
		t.Fatalf("the rooms' cells stand round %v and %v, want the rooms' middles %v and %v",
			east.Middle, west.Middle, at([2]float32{0, -3.925}), at([2]float32{0, 3.925}))
	}
	var covered float64
	for _, c := range cells {
		if !c.Walled {
			t.Errorf("the room's cell %d is not walled", c.ID)
		}
		ring := make([]geom.Vec, len(c.Rings[0]))
		for i, corner := range c.Rings[0] {
			ring[i] = corner.At
		}
		covered += math.Abs(area2(ring))
		// each half of the house, cut along its y 0
		for _, p := range ring {
			x := (p.X-300)*0.5 - (p.Y-318)*0.8660254
			y := (p.X-300)*0.8660254 + (p.Y-318)*0.5
			if f32.Abs(x) > 4.01 || f32.Abs(y) > 8.01 || c.ID == west.ID && y < -0.01 ||
				c.ID == east.ID && y > 0.01 {
				t.Errorf("the cell %d has a corner at %v, (%.2f, %.2f) of the house's frame",
					c.ID, p, x, y)
			}
		}
	}
	if math.Abs(covered-128) > 0.2 {
		t.Errorf("the rooms' cells cover %.2f m², the house 128", covered)
	}
	// the doorway between them on the line they share, its door out of the west room alone
	between := func(c mapfile.Cell, other uint32) (mapfile.Neighbour, bool) {
		for _, n := range c.Neighbours {
			if n.ID == other {
				return n, true
			}
		}
		return mapfile.Neighbour{}, false
	}
	in, ok := between(east, west.ID)
	back, okBack := between(west, east.ID)
	mid := at([2]float32{-1, 0})
	if !ok || !okBack || f32.Abs(in.Width-1) > 0.01 ||
		!near(mul(in.Portal[0].Add(in.Portal[1]), 0.5), mid, 0.01) {
		t.Errorf("the rooms meet across %+v and back %+v (%v %v), want the doorway 1 m wide "+
			"about %v", in, back, ok, okBack, mid)
	}
	if len(east.Neighbours) != 1 || len(west.Neighbours) != 2 {
		t.Fatalf("the east room meets %d cells, the west %d, want the other room and the west "+
			"its door's too", len(east.Neighbours), len(west.Neighbours))
	}
	door := west.Neighbours[0]
	if door.ID == east.ID {
		door = west.Neighbours[1]
	}
	if sill := at([2]float32{4, 4}); f32.Abs(door.Width-1) > 0.01 ||
		!near(mul(door.Portal[0].Add(door.Portal[1]), 0.5), sill, 0.02) {
		t.Errorf("the west room meets %d across %v, %.2f m wide, want its door about %v",
			door.ID, door.Portal, door.Width, sill)
	}
}

// downhill is the house of two rooms standing with its door looking south, down the decks'
// slope, its middle at (300, 360) of the world: its front, the model's x, the world's y
func downhill() (func([2]float32) geom.Vec, string) {
	at := func(p [2]float32) geom.Vec { return geom.NewVec(300-p[1], 360+p[0]) }
	mapped := func(p geom.Vec) string { return fmt.Sprintf("[%.4f, %.4f]", p.X, 592-p.Y) }
	var ring []string
	for _, c := range [][2]float32{{-4, -8}, {-4, 8}, {4, 8}, {4, -8}, {-4, -8}} {
		ring = append(ring, mapped(at(c)))
	}
	told := fmt.Sprintf(`{"type": "Feature", "id": "downhill", "properties": {"building": "lodge"},
		"geometry": {"type": "Polygon", "coordinates": [[%s, %s, %s, %s, %s]]}},
	{"type": "Feature", "id": "downhill door", "properties": {"entrance": "yes", "width": "1"},
		"geometry": {"type": "Point", "coordinates": %s}},
	`, ring[0], ring[1], ring[2], ring[3], ring[4], mapped(at([2]float32{4, 4})))
	return at, told
}

func TestAModelsDoorOverTheGroundBeforeItOpensOntoAPorchItsGroundRaisedToItsHighestCorner(
	t *testing.T) {
	_, uphill := turned30()
	at, told := downhill()
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		i := bytes.Index(data, []byte(`{"type":"Feature"`))
		if i < 0 {
			t.Fatal("the level's features begin with none")
		}
		return slices.Concat(data[:i], []byte(uphill+told), data[i:])
	})
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	built, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := NewRegrounding(Baking{Models: map[string]model.Mesh{"lodge": twoRooms(t)}}).
		Cells(built, built.Roads)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[uint32]mapfile.Cell{}
	for _, c := range cells {
		byID[c.ID] = c
	}
	near := func(a, b geom.Vec, by float32) bool { return f32.Hypot(a.X-b.X, a.Y-b.Y) <= by }
	var front mapfile.Cell
	for _, c := range cells {
		if c.Walled && near(c.Middle, at([2]float32{0, 3.925}), 0.01) {
			front = c
		}
	}
	var porch mapfile.Cell
	for _, n := range front.Neighbours {
		if o := byID[n.ID]; !o.Walled {
			porch = o
		}
	}
	if front.ID == 0 || porch.Kind != uint8(site.Building) {
		t.Fatalf("the downhill house's front room %d meets %+v out of the house, want its "+
			"porch", front.ID, porch)
	}
	ground, _ := built.unheld()
	// its rooms on its highest ground, its north corners
	high := max(ground(at([2]float32{-4, -8})), ground(at([2]float32{-4, 8})))
	if f32.Abs(front.Height-high) > 0.01 {
		t.Errorf("the house's rooms lie %.2f high, its highest corner %.2f", front.Height, high)
	}
	sill := at([2]float32{4, 4})
	if porch.Middle.Y <= sill.Y || f32.Abs(porch.Middle.X-sill.X) > 0.01 || porch.Junction < 0 {
		t.Errorf("the porch stands about %v, a junction %d, want before the door at %v",
			porch.Middle, porch.Junction, sill)
	}
	// the front room meets the world through the porch alone, across its door
	var out []mapfile.Neighbour
	for _, n := range front.Neighbours {
		if !byID[n.ID].Walled {
			out = append(out, n)
		}
	}
	if len(out) != 1 || out[0].ID != porch.ID ||
		!near(mul(out[0].Portal[0].Add(out[0].Portal[1]), 0.5), sill, 0.02) {
		t.Fatalf("the front room meets %+v out of the house, want the porch %d across its door "+
			"at %v", out, porch.ID, sill)
	}
	// and the porch the ground round it, each told back
	grounds := 0
	for _, n := range porch.Neighbours {
		if n.ID == front.ID {
			continue
		}
		o := byID[n.ID]
		if o.Walled {
			t.Errorf("the porch meets the walled cell %d", o.ID)
		}
		if !slices.ContainsFunc(o.Neighbours, func(b mapfile.Neighbour) bool {
			return b.ID == porch.ID
		}) {
			t.Errorf("the porch's neighbour %d does not meet it back", o.ID)
		}
		grounds++
	}
	if grounds == 0 {
		t.Error("the porch meets nothing but its house")
	}
}

func TestAModelOnLevelGroundBakesNoPorchItsDoorMeetingTheGroundBeforeIt(t *testing.T) {
	at, told := turned30()
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		switch name {
		case "features.geojson":
			i := bytes.Index(data, []byte(`{"type":"Feature"`))
			if i < 0 {
				t.Fatal("the level's features begin with none")
			}
			return slices.Concat(data[:i], []byte(told), data[i:])
		case "heights.png":
			// the decks' heights all as high as at the house
			flat := image.NewGray16(image.Rect(0, 0, 38, 38))
			for y := range 38 {
				for x := range 38 {
					flat.SetGray16(x, y, color.Gray16{Y: 4960})
				}
			}
			var out bytes.Buffer
			if err := png.Encode(&out, flat); err != nil {
				t.Fatal(err)
			}
			return out.Bytes()
		}
		return data
	})
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	built, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := NewRegrounding(Baking{Models: map[string]model.Mesh{"lodge": twoRooms(t)}}).
		Cells(built, built.Roads)
	if err != nil {
		t.Fatal(err)
	}
	var house []mapfile.Cell
	for _, c := range cells {
		if c.Kind == uint8(site.Building) {
			house = append(house, c)
		}
	}
	if len(house) != 2 || !house[0].Walled || !house[1].Walled {
		t.Fatalf("on level ground the house of two rooms is %d cells, want its two rooms, walled",
			len(house))
	}
	west := house[1]
	if f32.Hypot(west.Middle.X-at([2]float32{0, 3.925}).X,
		west.Middle.Y-at([2]float32{0, 3.925}).Y) > 0.01 {
		west = house[0]
	}
	sill := at([2]float32{4, 4})
	found := false
	for _, n := range west.Neighbours {
		mid := mul(n.Portal[0].Add(n.Portal[1]), 0.5)
		found = found || f32.Hypot(mid.X-sill.X, mid.Y-sill.Y) < 0.02
	}
	if !found || len(west.Neighbours) != 2 {
		t.Errorf("the west room meets %+v, want the east room and the ground across its door at "+
			"%v", west.Neighbours, sill)
	}
}
