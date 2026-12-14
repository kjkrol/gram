package navigation

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/navigation/internal/pathfind"
)

// corner is the grid of a level of 256 x 64 m, its roads laid over its ground: a square at the
// left, a long strip along the foot to its right, a small square over the strip's start and a
// long strip over the rest of it, the strips' middles far along them; a road's cell lies over
// the upper strip's far end
func corner(t *testing.T) (g grid.Mapped, start, strip, small, goal cell.ID) {
	t.Helper()
	const lane = 0
	cells := []mapfile.Cell{
		{ID: 0, Kind: lane, Anchor: geom.NewVec(20, 20), Middle: geom.NewVec(20, 20),
			Box:   boxOf(0, 0, 40, 40),
			Rings: ringOf(0, 0, 0, 40, 0, 0, 40, 20, 0, 40, 40, 0, 0, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 40, 0, 40, 20),
				edgeTo(2, 40, 20, 40, 40)}},
		{ID: 1, Kind: lane, Anchor: geom.NewVec(120, 10), Middle: geom.NewVec(120, 10),
			Box:   boxOf(40, 0, 200, 20),
			Rings: ringOf(40, 0, 0, 200, 0, 0, 200, 20, 0, 60, 20, 0, 40, 20, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 40, 0, 40, 20),
				edgeTo(3, 60, 20, 200, 20), edgeTo(2, 40, 20, 60, 20)}},
		{ID: 2, Kind: lane, Anchor: geom.NewVec(50, 30), Middle: geom.NewVec(50, 30),
			Box:   boxOf(40, 20, 60, 40),
			Rings: ringOf(40, 20, 0, 60, 20, 0, 60, 40, 0, 40, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 40, 20, 40, 40),
				edgeTo(1, 40, 20, 60, 20), edgeTo(3, 60, 20, 60, 40)}},
		{ID: 3, Kind: lane, Anchor: geom.NewVec(130, 30), Middle: geom.NewVec(130, 30),
			Box:   boxOf(60, 20, 200, 40),
			Rings: ringOf(60, 20, 0, 200, 20, 0, 200, 40, 0, 60, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 60, 20, 200, 20),
				edgeTo(2, 60, 20, 60, 40)}},
		{ID: 4, Kind: lane, Stretch: 0, Junction: -1, Anchor: geom.NewVec(185, 30),
			Middle: geom.NewVec(185, 30), Box: boxOf(180, 25, 190, 35),
			Rings: ringOf(180, 25, 0, 190, 25, 0, 190, 35, 0, 180, 35, 0)},
	}
	for i := range 4 {
		cells[i].Stretch, cells[i].Junction = -1, -1
	}
	return levelOf(t, 256, 64, cells), 0, 1, 2, 3
}

// a route over a map's own cells placed where it sets off and ends crosses each cell from where
// it is come into: by the strip whose edge lies beside the start's place and beside the goal's,
// not by the small square the cells' middles lie nearer
func TestNavigation_ARoutePlacedOverAMapsOwnCellsCrossesThemFromWhereItComesIn(t *testing.T) {
	g, start, strip, small, goal := corner(t)
	mw := newClimbWorldOver(t, g, Hierarchy{Off: true}, Cache{}, levelRelief{g})
	f := mw.nav.finder
	var found [16]cell.ID
	route := func() []cell.ID {
		n, ok := f.Find(1, cell.Land, pathfind.Body{}, start, goal, pathfind.Either, found[:])
		if !ok {
			t.Fatal("no route")
		}
		return slices.Clone(found[:n])
	}
	if got := route(); !slices.Equal(got, []cell.ID{small, goal}) {
		t.Errorf("from middle to middle the route is %v, want by the small square %v", got,
			[]cell.ID{small, goal})
	}
	f.Placed(geom.NewVec(38, 2), geom.NewVec(62, 22), true)
	if got := route(); !slices.Equal(got, []cell.ID{strip, goal}) {
		t.Errorf("placed the route is %v, want along the strip %v", got,
			[]cell.ID{strip, goal})
	}
	f.Placed(geom.Vec{}, geom.Vec{}, false)
	if got := route(); !slices.Equal(got, []cell.ID{small, goal}) {
		t.Errorf("placed no more the route is %v, want by the small square again", got)
	}
}

// banked is the grid of a level of 100 x 40 m, its road laid over its ground: two fields side
// by side and a road's strip over both along y 18 to 22, met by the left field where a bank as
// high as bank stands between them, from x 20 to 30, and by the right one where a bank of
// 0.3 m does, from x 70 to 80
func banked(t *testing.T, bank float32) (g grid.Mapped, left, right, road cell.ID) {
	t.Helper()
	const lane = 0
	kerbed := func(n mapfile.Neighbour, kerb float32) mapfile.Neighbour {
		n.Kerb = kerb
		return n
	}
	cells := []mapfile.Cell{
		{ID: 0, Kind: lane, Stretch: -1, Junction: -1, Anchor: geom.NewVec(25, 30),
			Middle: geom.NewVec(25, 30), Box: boxOf(0, 0, 50, 40),
			Rings: ringOf(0, 0, 0, 50, 0, 0, 50, 40, 0, 0, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(1, 50, 0, 50, 40),
				kerbed(edgeTo(2, 20, 22, 30, 22), -bank)}},
		{ID: 1, Kind: lane, Stretch: -1, Junction: -1, Anchor: geom.NewVec(75, 30),
			Middle: geom.NewVec(75, 30), Box: boxOf(50, 0, 100, 40),
			Rings: ringOf(50, 0, 0, 100, 0, 0, 100, 40, 0, 50, 40, 0),
			Neighbours: []mapfile.Neighbour{edgeTo(0, 50, 0, 50, 40),
				kerbed(edgeTo(2, 70, 22, 80, 22), -0.3)}},
		{ID: 2, Kind: lane, Stretch: 0, Junction: -1, Anchor: geom.NewVec(40, 20),
			Middle: geom.NewVec(40, 20), Box: boxOf(0, 18, 100, 22),
			Rings: ringOf(0, 18, 0, 100, 18, 0, 100, 22, 0, 0, 22, 0),
			Way:   []geom.Vec{geom.NewVec(0, 20), geom.NewVec(100, 20)},
			Neighbours: []mapfile.Neighbour{kerbed(edgeTo(0, 20, 22, 30, 22), bank),
				kerbed(edgeTo(1, 70, 22, 80, 22), 0.3)}},
	}
	cells[2].Neighbours[0].Feet = [2]float32{20, 30}
	cells[2].Neighbours[1].Feet = [2]float32{70, 80}
	return levelOf(t, 100, 40, cells), 0, 1, 2
}

// a road over the ground is stepped off and onto where the bank between it and the ground is a
// step high at the most: a bank higher stands in the way, the route going round by a low one
func TestNavigation_ARouteOffARoadOverTheGroundTakesNoBankHigherThanAStep(t *testing.T) {
	for _, bank := range []float32{0.3, 2} {
		g, left, right, road := banked(t, bank)
		if !g.Overlaid() {
			t.Fatal("the road lies over no field")
		}
		mw := newClimbWorldOver(t, g, Hierarchy{Off: true}, Cache{}, levelRelief{g})
		f := mw.nav.finder
		var found [8]cell.ID
		route := func(from, to cell.ID) []cell.ID {
			n, ok := f.Find(1, cell.Land, pathfind.Body{}, from, to, pathfind.Either, found[:])
			if !ok {
				t.Fatalf("no route from %d to %d", from, to)
			}
			return slices.Clone(found[:n])
		}
		off, on := []cell.ID{left}, []cell.ID{road}
		if bank > 1.2 {
			off, on = []cell.ID{right, left}, []cell.ID{right, road}
		}
		if got := route(road, left); !slices.Equal(got, off) {
			t.Errorf("off the road over a bank of %g m the route is %v, want %v", bank, got, off)
		}
		if got := route(left, road); !slices.Equal(got, on) {
			t.Errorf("onto the road over a bank of %g m the route is %v, want %v", bank, got, on)
		}
	}
}

// a deck between two fields over a pit, a road going round it: who stands by the deck's head
// walks onto it there, the field's middle no place it goes by
func TestNavigation_ARoutePlacedByAStoreysHeadStepsOntoItThere(t *testing.T) {
	const lane = 0
	kerbed := func(n mapfile.Neighbour, kerb float32) mapfile.Neighbour {
		n.Kerb = kerb
		return n
	}
	const (
		west = iota
		pit
		east
		road
	)
	cells := []mapfile.Cell{
		{ID: west, Kind: lane, Stretch: -1, Junction: -1, Anchor: geom.NewVec(40, 50),
			Middle: geom.NewVec(40, 50), Box: boxOf(0, 0, 80, 100),
			Rings: ringOf(0, 0, 0, 80, 0, 0, 80, 100, 0, 0, 100, 0),
			Neighbours: []mapfile.Neighbour{kerbed(edgeTo(pit, 80, 0, 80, 100), -4),
				edgeTo(road, 70, 10, 80, 10)}},
		{ID: pit, Kind: lane, Stretch: -1, Junction: -1, Anchor: geom.NewVec(120, 50),
			Middle: geom.NewVec(120, 50), Box: boxOf(80, 0, 160, 100),
			Rings: ringOf(80, 0, -4, 160, 0, -4, 160, 100, -4, 80, 100, -4),
			Neighbours: []mapfile.Neighbour{kerbed(edgeTo(west, 80, 0, 80, 100), 4),
				kerbed(edgeTo(east, 160, 0, 160, 100), 4)}},
		{ID: east, Kind: lane, Stretch: -1, Junction: -1, Anchor: geom.NewVec(200, 50),
			Middle: geom.NewVec(200, 50), Box: boxOf(160, 0, 240, 100),
			Rings: ringOf(160, 0, 0, 240, 0, 0, 240, 100, 0, 160, 100, 0),
			Neighbours: []mapfile.Neighbour{kerbed(edgeTo(pit, 160, 0, 160, 100), -4),
				edgeTo(road, 160, 10, 170, 10)}},
		{ID: road, Kind: lane, Stretch: 0, Junction: -1, Anchor: geom.NewVec(120, 5),
			Middle: geom.NewVec(120, 5), Box: boxOf(0, 0, 240, 10),
			Rings: ringOf(0, 0, 0, 240, 0, 0, 240, 10, 0, 0, 10, 0),
			Way:   []geom.Vec{geom.NewVec(0, 5), geom.NewVec(240, 5)},
			Neighbours: []mapfile.Neighbour{edgeTo(west, 70, 10, 80, 10),
				edgeTo(east, 160, 10, 170, 10)}},
	}
	cells[road].Neighbours[0].Feet = [2]float32{70, 80}
	cells[road].Neighbours[1].Feet = [2]float32{160, 170}
	heads := [2]geom.Vec{geom.NewVec(80, 50), geom.NewVec(160, 50)}
	deck := mapfile.Storey{Cell: pit, Level: 1, Thickness: 0.5,
		Nodes: []mapfile.StoreyNode{
			{At: heads[0], Kind: mapfile.NodeCrossing, Neighbour: 0},
			{At: heads[1], Kind: mapfile.NodeCrossing, Neighbour: 1},
		},
		Ways: []mapfile.StoreyWay{{From: 0, To: 1, Half: 3,
			Stations: []mapfile.Station{{At: heads[0]}, {At: heads[1]}}}},
	}
	g := storeyedLevelOf(t, 240, 100, []mapfile.Storey{deck}, cells)
	if !g.Overlaid() {
		t.Fatal("the road lies over no field")
	}
	sw := newStoreyWorld(t, g, image.NewGray16(image.Rect(0, 0, 2, 2)), nil, cell.Rail{})
	sw.ecs.Tick(50 * time.Millisecond)
	from, to := geom.NewVec(75, 50), geom.NewVec(165, 50)
	sw.nav.finder.Placed(from, to, true)
	got, levels := sw.routeOf(t, from, to)
	if !slices.Equal(got, []cell.ID{west, pit, east}) || !slices.Equal(levels, []uint8{0, 1, 0}) {
		t.Errorf("by the heads the route is %v on the levels %v, want over the deck", got,
			levels)
	}
	from, to = geom.NewVec(75, 12), geom.NewVec(165, 12)
	sw.nav.finder.Placed(from, to, true)
	if got, _ := sw.routeOf(t, from, to); !slices.Equal(got, []cell.ID{west, road, east}) {
		t.Errorf("by the road the route is %v, want along it", got)
	}
}
