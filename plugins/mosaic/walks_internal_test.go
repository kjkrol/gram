package mosaic

import (
	"maps"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// TestTheIslandsCrossingsStepsAndCarParksAreLaid lays small cuts of Madeira's level, roads/site's
// testdata/cases (© OpenStreetMap contributors, under the ODbL), where they lie on the island:
// the crossings at Funchal's junctions, the steps of its old town and a car park, each laid,
// a crossing costing the board no more than its census says, none of the board's cells in
// pieces or of more than 32 neighbours.
func TestTheIslandsCrossingsStepsAndCarParksAreLaid(t *testing.T) {
	for _, c := range []struct {
		name string
		// at is the cut's corner on the island
		at geom.Vec
		// the crossings by the sides they reach a walkable cell on, the flights' ends meeting
		// something and the car parks' cells
		crossings [3]int
		flights   int
		parks     int
	}{
		{"crossings", geom.NewVec(39600, 30704), [3]int{0, 2, 8}, 1, 1},
		{"steps", geom.NewVec(39776, 30896), [3]int{0, 0, 2}, 1, 3},
		{"car-park", geom.NewVec(39952, 30864), [3]int{0, 0, 1}, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("../roads/site/testdata/cases/"+c.name),
				"level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			census, _ := ringsAt(t, f, c.at, 208)
			if census.Pieces != 0 || census.Over32 != 0 || census.Unlaid != 0 ||
				census.Strays != 0 {
				t.Errorf("%d cells in pieces, %d of more than 32 neighbours, %d junctions not "+
					"laid, %d straying", census.Pieces, census.Over32, census.Unlaid,
					census.Strays)
			}
			n := census.Kinds[site.Crossing]
			if n == 0 || census.Cost > 2*n || census.Costliest > 2 {
				t.Errorf("%d crossings cost %d cells, the most %d", n, census.Cost,
					census.Costliest)
			}
			if census.Crossings != c.crossings || census.Flights != c.flights ||
				census.FlightsShort+census.FlightsPointed > 0 ||
				census.Kinds[site.CarPark] != c.parks {
				t.Errorf("crossings by the sides they reach a walkable cell on %v, flights' ends "+
					"%d (%d short, %d at a point), car parks' cells %d", census.Crossings,
					census.Flights, census.FlightsShort, census.FlightsPointed,
					census.Kinds[site.CarPark])
			}
			bare := *f
			bare.Sections = maps.Clone(f.Sections)
			delete(bare.Sections, "crossing")
			without, _ := ringsAt(t, &bare, c.at, 208)
			if more := cells(census) - cells(without); more > census.Cost {
				t.Errorf("the crossings cost the board %d cells, their census %d", more,
					census.Cost)
			}
		})
	}
}

func cells(c Census) int {
	n := 0
	for _, k := range c.Kinds {
		n += k
	}
	return n
}
