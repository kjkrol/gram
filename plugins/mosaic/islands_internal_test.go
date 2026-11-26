package mosaic

import (
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// TestTheIslandsRoundaboutsCloseWhereverTheyLie lays small cuts of Madeira's level round
// roundabouts its census found open, roads/site's testdata/cases (© OpenStreetMap
// contributors, under the ODbL), at their own corner and where they lie on the island: every
// junction laid and every roundabout's sectors closing round its island, the same middles,
// sectors and islands either way, a sector the board leaves in pieces apart all its cells, a
// ring cut only where the land between two arms is its own.
func TestTheIslandsRoundaboutsCloseWhereverTheyLie(t *testing.T) {
	for _, c := range []struct {
		name string
		side float32
		// at is the cut's corner on the island
		at geom.Vec
	}{
		// its kerbs closed round no island where it lies on the island
		{"faial", 320, geom.NewVec(44210, 15162)},
		// a turning loop round an island too small for the rows along its edge
		{"loop", 320, geom.NewVec(13370, 21437)},
		// a sector left in pieces apart where it lies on the island, opened as its frame moved
		{"long-ring", 416, geom.NewVec(35472, 31357)},
		// its junction running on into a corridor of several places and down an arm, whose
		// kerbs cut sectors that never reached the island
		{"machico", 208, geom.NewVec(52342, 23596)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("../roads/site/testdata/cases/"+c.name),
				"level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			var cells [2][3]int
			for i, at := range []geom.Vec{{}, c.at} {
				census, kinds := ringsAt(t, f, at, c.side)
				if census.Unlaid != 0 || census.Rings != 1 || census.Open != 0 {
					t.Errorf("at %v: %d junctions not laid, %d of %d roundabouts open", at,
						census.Unlaid, census.Open, census.Rings)
				}
				cells[i] = kinds
			}
			if cells[0] != cells[1] {
				t.Errorf("the middles, sectors and islands at the cut's corner %v, on the "+
					"island %v", cells[0], cells[1])
			}
		})
	}
}

// TestTheIslandsCellsAreWholeAndFewNeighbouredWhereTheyLie lays small cuts of Madeira's level
// round cells its census found in pieces or of more than 32 neighbours, roads/site's
// testdata/cases (© OpenStreetMap contributors, under the ODbL; heights the Terrain Tiles),
// where they lie on the island, its ground's blocks falling where they fall there: no cell in
// pieces, none of more than 32 neighbours, the board's and the ground's own alike.
func TestTheIslandsCellsAreWholeAndFewNeighbouredWhereTheyLie(t *testing.T) {
	for _, c := range []struct {
		name string
		side float32
		// at is the cut's corner on the island
		at geom.Vec
	}{
		// a verge cut by the relief's points the board was judged without
		{"terraces", 400, geom.NewVec(29872, 26368)},
		// one land's narrow spots far apart, a cell of its separators which blocks mended apart
		{"serpentine", 1200, geom.NewVec(30240, 11440)},
		{"two-junctions", 1600, geom.NewVec(41392, 17984)},
		{"tracks-tip", 1600, geom.NewVec(55104, 20048)},
		// a mountain road's verge, its far side among the relief's points
		{"mountain-verge", 400, geom.NewVec(16352, 8592)},
		// a lane of 80 neighbours, the median between two carriageways leaving the ground two
		// lands, chopped into dozens of separators
		{"median", 800, geom.NewVec(36496, 30016)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("../roads/site/testdata/cases/"+c.name),
				"level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			census, _ := ringsAt(t, f, c.at, c.side)
			if census.Pieces != 0 || census.Over32 != 0 || census.Most > 32 {
				t.Errorf("%d cells in pieces, %d of more than 32 neighbours, the most %d",
					census.Pieces, census.Over32, census.Most)
			}
		})
	}
}

// ringsAt counts a level's junctions and roundabouts laid at a corner, the windows of the
// census the board lies in alone, and how many middles, sectors and islands the board lays
func ringsAt(t *testing.T, f *mapfile.File, at geom.Vec, side float32) (Census, [3]int) {
	features := make([]mapfile.Feature, len(f.Features))
	for i, ft := range f.Features {
		features[i] = ft
		features[i].Path = make([]geom.Vec, len(ft.Path))
		for k, v := range ft.Path {
			features[i].Path[k] = v.Add(at)
		}
	}
	// no size: a road the cut's border cuts ends alike wherever the cut lies
	n, err := roads.NewNetwork(features, roads.Table{Sections: f.Sections, Corner: f.Corner})
	if err != nil {
		t.Fatal(err)
	}
	ground := func(v geom.Vec) float32 { return f.HeightAt(v.X-at.X, v.Y-at.Y) }
	m := Map{Ground: ground, Roads: n, Seed: f.Seed}
	w, h := at.X+side, at.Y+side
	g := newGround(m, w, h, Config{}.filled())
	var c Census
	k := newCounting(g, g.board, n, w, h)
	k.all(&c)
	for wy := range k.rows {
		for wx := range k.cols {
			if k.busy[wy*k.cols+wx] {
				k.lay(wx, wy)
				if err := k.count(wx, wy, &c); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	c.Walks, c.Joined = k.parts[0].count()
	c.WalksApart, c.JoinedApart = k.parts[1].count()
	c.Parked = float32(k.parked)
	sectors := map[[2]int]bool{}
	var kinds [3]int
	for _, cell := range g.board.Cells {
		switch cell.Kind {
		case site.Middle:
			kinds[0]++
		case site.Sector:
			sectors[[2]int{cell.Junction, cell.Piece}] = true
		case site.Island:
			kinds[2]++
		}
	}
	kinds[1] = len(sectors)
	return c, kinds
}
