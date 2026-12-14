package mesh

import (
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func TestATilesLinesFromAfarToldAnewAreDrawnFromTheNextFrameTheOthersAsTheyWere(t *testing.T) {
	piece := func(x float32, rank uint8) mapfile.LinePiece {
		return mapfile.LinePiece{From: geom.NewVec(x, 10), To: geom.NewVec(x+50, 10),
			Heights: [2]float32{4, 6}, Half: 3, Rank: rank}
	}
	l := &afarLines{cols: 2, told: make([][]float32, 4), spans: make([]afarTile, 4)}
	g := &Ground{lined: l}
	g.PatchLines(0, 0, []mapfile.LinePiece{piece(10, 1), piece(20, 3)})
	g.PatchLines(1, 1, []mapfile.LinePiece{piece(300, 2)})
	if len(l.tiles) != 0 {
		t.Fatalf("%d tiles drawn before a frame began", len(l.tiles))
	}
	g.retire()
	if len(l.tiles) != 2 || l.kept == nil {
		t.Fatalf("%d tiles drawn of the two told, kept %v", len(l.tiles), l.kept)
	}
	// the third rank first, then none of the second, one of the first
	if first := l.tiles[0]; first.first != 0 || first.ranked != [mapfile.LineRanks]int{1, 0, 1} {
		t.Errorf("the first tile from %d, ranked %v", first.first, first.ranked)
	}
	if l.told[0][0] != 20 {
		t.Errorf("the first tile's first piece from x %v, want the higher rank's 20", l.told[0][0])
	}
	if last := l.tiles[1]; last.first != 2 || last.low != 4 || last.high != 6 {
		t.Errorf("the last tile from %d between %v and %v", last.first, last.low, last.high)
	}
	other := slices.Clone(l.told[3])
	g.PatchLines(0, 0, []mapfile.LinePiece{piece(10, 1), piece(20, 3), piece(30, 1)})
	g.retire()
	if len(l.tiles) != 2 || l.tiles[1].first != 3 || !slices.Equal(l.told[3], other) {
		t.Errorf("the other tile from %d after one before it grew, its pieces the same %v",
			l.tiles[1].first, slices.Equal(l.told[3], other))
	}
	g.PatchLines(0, 0, nil)
	g.PatchLines(5, 0, []mapfile.LinePiece{piece(10, 1)})
	g.retire()
	if len(l.tiles) != 1 || l.tiles[0].first != 0 || l.tiles[0].ranked[1] != 1 {
		t.Errorf("the tiles drawn once the first keeps no line: %+v", l.tiles)
	}
	g.PatchLines(1, 1, nil)
	g.retire()
	if len(l.tiles) != 0 || l.kept != nil {
		t.Errorf("%d tiles drawn once none keeps a line, kept %v", len(l.tiles), l.kept)
	}
}
