package navigation

import (
	"slices"
	"testing"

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
