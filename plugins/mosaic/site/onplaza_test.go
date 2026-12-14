package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// a ground rising a metre in fifty to the east and one in a hundred to the south
func gentle(at geom.Vec) float32 { return 0.02*at.X + 0.01*at.Y }

var plazaTable = roads.Table{Sections: map[string]mapfile.Section{
	"residential": {Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5},
	"pedestrian":  {Lanes: 1, Lane: 5, Verge: 0.5},
	"parking":     {},
}, Corner: 5}

func ring(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
		geom.NewVec(x0, y1), geom.NewVec(x0, y0)}
}

// plazaOn lays a street along y = 100, an area beside it and what more is given
func plazaOn(t *testing.T, tags map[string]string, more ...mapfile.Feature) *site.On {
	t.Helper()
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	fs := append([]mapfile.Feature{street.feature(),
		{Tags: tags, Shape: mapfile.Area, Path: ring(250, 105, 290, 145)}}, more...)
	n, err := roads.NewNetwork(fs, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, gentle, nil)
	if len(on.Plazas) != 1 {
		t.Fatalf("%d plazas of one area; squares %d, car parks %d, aside %+v", len(on.Plazas),
			len(n.Squares), len(n.Parks), n.Aside)
	}
	return on
}

func TestASquareBesideAStreetStandsAsHighAsItsPavementThereAndNoSteeperThanASquareMay(
	t *testing.T) {
	p := &plazaOn(t, map[string]string{"highway": "pedestrian"}).Plazas[0]
	if p.Kind != site.Square || p.Square != 0 || p.Park != -1 {
		t.Fatalf("a square laid as %v, square %d, car park %d", p.Kind, p.Square, p.Park)
	}
	met := 0
	for k, at := range p.Outline {
		if at.Y > 105.01 {
			continue
		}
		met++
		// the pavement stands 12 cm over the street's lanes, level across
		want := gentle(geom.NewVec(at.X, 100)) + 0.12
		if math.Abs(float64(p.Heights[k]-want)) > 0.02 {
			t.Fatalf("the square's corner at %v stands %g high, the pavement %g", at,
				p.Heights[k], want)
		}
	}
	if met < 40/4 {
		t.Fatalf("%d corners of the square along 40 m of the pavement's edge", met)
	}
	for i, tr := range p.Middle {
		for e := range 3 {
			a, b := tr[e], tr[(e+1)%3]
			run := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
			rise := math.Abs(float64(p.Highs[i][(e+1)%3] - p.Highs[i][e]))
			if run > 1 && rise/run > 0.04+0.005 {
				t.Fatalf("the square climbs %g m over %g m from %v to %v", rise, run, a, b)
			}
		}
	}
}

func TestAStreetRunningOntoASquareStandsOnItsGroundThere(t *testing.T) {
	walk := line{"pedestrian", nil, []geom.Vec{geom.NewVec(270, 125), geom.NewVec(270, 145),
		geom.NewVec(270, 260)}}
	on := plazaOn(t, map[string]string{"highway": "pedestrian"}, walk.feature())
	p := &on.Plazas[0]
	seen := 0
	for i := range on.Beds {
		b := &on.Beds[i]
		if b.Footway >= 0 || b.Sections[0].At[0].X < 260 || b.Sections[0].At[0].X > 280 {
			continue
		}
		for _, s := range b.Sections {
			if s.At[0].Y > 144 {
				continue
			}
			seen++
			// its way's two edges, the places either side of the band in the middle
			j := len(b.Bands) / 2
			lift := b.Bands[j].Lift
			if j < len(s.Lifts) {
				lift = s.Lifts[j]
			}
			for _, k := range []int{j, j + 1} {
				if got, want := s.Height+lift+s.Tilt(k), p.Height(s.At[k]); math.Abs(
					float64(got-want)) > 0.03 {
					t.Fatalf("the street at %v stands %g high, the square there %g", s.At[k],
						got, want)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatalf("no section of the street on the square among %d beds", len(on.Beds))
	}
}

func TestACarParksBaysAreLinesWithinItABayApart(t *testing.T) {
	p := &plazaOn(t, map[string]string{"amenity": "parking"}).Plazas[0]
	if p.Kind != site.CarPark || p.Park != 0 || p.Square != -1 {
		t.Fatalf("a car park laid as %v, square %d, car park %d", p.Kind, p.Square, p.Park)
	}
	if len(p.Bays) < 2*(40/3) {
		t.Fatalf("%d lines between the bays of a car park 40 m by 40 m", len(p.Bays))
	}
	for _, l := range p.Bays {
		for _, at := range site.BayPieces(l) {
			if at.X < 250 || at.X > 290 || at.Y < 105 || at.Y > 145 {
				t.Fatalf("a bay's line from %v to %v leaves the car park at %v", l[0], l[1], at)
			}
		}
		if long := math.Hypot(float64(l[1].X-l[0].X), float64(l[1].Y-l[0].Y)); long > 5.01 {
			t.Fatalf("a bay's line from %v to %v is %g m long", l[0], l[1], long)
		}
	}
}
