package board_test

import (
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

func TestRelaid_AWholeOfTheSamePiecesStaysOneOfOthersGoesAndAComplexWithNoneIsFresh(
	t *testing.T) {
	piece := func(c, complex uint32, height float32) board.StoreyPiece {
		return board.StoreyPiece{Cell: cell.ID(100 + c), Complex: complex, Height: height,
			Width: 8}
	}
	wanted := board.Complexes([]board.StoreyPiece{
		piece(3, 7, 4), piece(1, 2, 4), piece(2, 2, 4), piece(4, 7, 4), piece(5, 9, -6),
	})
	if len(wanted) != 3 || len(wanted[0]) != 2 || wanted[0][0].Complex != 2 ||
		len(wanted[2]) != 1 {
		t.Fatalf("the complexes are %v, want those numbered 2, 7 and 9 in turn", wanted)
	}
	keys := func(ps ...board.StoreyPiece) []board.StoreyKey {
		var out []board.StoreyKey
		for _, p := range ps {
			out = append(out, p.Key())
		}
		return out
	}
	standing := map[string][]board.StoreyKey{
		// the same pieces told in another order, of a complex numbered otherwise before
		"kept": keys(piece(2, 0, 4), piece(1, 0, 4)),
		// a piece of it stands higher now
		"moved": keys(piece(3, 1, 4), piece(4, 1, 5)),
		"razed": keys(piece(8, 3, 4)),
	}
	gone, fresh := board.Relaid(standing, wanted)
	slices.Sort(gone)
	if !slices.Equal(gone, []string{"moved", "razed"}) {
		t.Errorf("the wholes gone are %v, want the one moved and the one razed", gone)
	}
	if len(fresh) != 2 || fresh[0][0].Complex != 7 || fresh[1][0].Complex != 9 {
		t.Errorf("the complexes fresh are %v, want those numbered 7 and 9", fresh)
	}
}

// TestStoreyPieces_AStoreyCrossingIntoNoNeighbourStandsNoPiece bakes a stretch of Funchal whose
// tertiary road crosses a junction on a bridge 7.4 m long, both its heads in the ground's cell
// under it: the level keeps that storey, crossing into no neighbour, and no piece stands for it
// (the board refuses a band running nowhere), every piece crossing into one at least.
func TestStoreyPieces_AStoreyCrossingIntoNoNeighbourStandsNoPiece(t *testing.T) {
	const side = 256
	dir := t.TempDir()
	err := mosaic.Cut(os.DirFS("../mosaic/testdata/short-deck"), "level.yaml", dir,
		mosaic.Cutting{Tile: side})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	laid, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	err = mosaic.Bake(laid, worked.Roads, side, side, dir, "level.yaml", mosaic.Baking{})
	if err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	stranded := 0
	g.EachCell(func(c cell.ID) {
		for _, s := range g.Storeys(c) {
			if !slices.ContainsFunc(s.Nodes, func(n mapfile.StoreyNode) bool {
				return n.Kind == mapfile.NodeCrossing && n.Neighbour >= 0
			}) {
				stranded++
			}
		}
	})
	if stranded != 1 {
		t.Fatalf("the level keeps %d storeys crossing into no neighbour, want the bridge's one",
			stranded)
	}
	for _, p := range board.StoreyPieces(g) {
		if p.Links == 0 {
			t.Errorf("a piece of cell %d's storey %d crosses into no neighbour", p.Cell, p.Storey)
		}
	}
}
