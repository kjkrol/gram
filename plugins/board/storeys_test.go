package board_test

import (
	"slices"
	"testing"

	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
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
