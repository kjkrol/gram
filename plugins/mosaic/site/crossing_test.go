package site_test

import (
	"maps"
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// walkTable is the tests' table with sections for footways, steps, crossings and car parks, and
// a dual carriageway's road
var walkTable = func() roads.Table {
	t := footTable
	t.Sections = maps.Clone(footTable.Sections)
	t.Sections["steps"] = mapfile.Section{Lane: 2, Kerb: 0.12, Verge: 0.5}
	t.Sections["crossing"] = mapfile.Section{Lane: 4}
	t.Sections["parking"] = mapfile.Section{}
	t.Sections["trunk"] = mapfile.Section{Lanes: 2, Lane: 3.5, Walk: 2, Kerb: 0.12, Verge: 1}
	return t
}()

// walkBoard lays a network of features under walkTable and puts the board's points into a plane
// of their own
func walkBoard(t *testing.T, fs ...mapfile.Feature) (*roads.Network, *site.Board, laid) {
	t.Helper()
	n, err := roads.NewNetwork(fs, walkTable)
	if err != nil {
		t.Fatal(err)
	}
	b := site.Lay(n, site.Config{})
	area := geom.NewAABB(geom.NewVec(-200, -200), geom.NewVec(1400, 1400))
	p := laid{plane.New(area, 10, 1), map[uid.UID64]plane.Group{}}
	p.Show(area, float32(math.NaN()))
	for _, pt := range b.Points {
		if !pt.Drawn {
			p.group[p.Put(8, pt.Point)[0]] = pt.Group
		}
	}
	for p.Pending() {
		p.Update(math.MaxInt)
	}
	return n, b, p
}

func crossWay(xy ...float32) mapfile.Feature {
	return line{"footway", map[string]string{"footway": "crossing"}, vecs(xy...)}.feature()
}

func crossNode(x, y float32) mapfile.Feature {
	return mapfile.Feature{Tags: map[string]string{"highway": "crossing"}, Shape: mapfile.Point,
		Path: vecs(x, y)}
}

// kindAt is the kind of the board's cell at a place, and the cell
func kindAt(t *testing.T, b *site.Board, p laid, x, y float32) (site.Kind, site.Cell) {
	t.Helper()
	c, ok := cellAt(b, p, geom.NewVec(x, y))
	if !ok {
		t.Fatalf("no board's cell at %g,%g", x, y)
	}
	return c.Kind, c
}

func TestACrossingIsOneCellAcrossItsCarriagewayThePavementsGoOn(t *testing.T) {
	// a side road south off a street, its kerbs at x 147 and 153, the crossing at its arm's end
	// line
	n, b, p := walkBoard(t, line{"residential", nil, vecs(0, 100, 150, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(150, 100, 150, 250)}.feature(), crossNode(150, 116))
	if len(n.Crossings) != 1 {
		t.Fatalf("crossings %+v", n.Crossings)
	}
	end := n.Stretches[n.Crossings[0].Stretch].Laid()[0]
	_, west := kindAt(t, b, p, 148.5, end.Y+2)
	_, east := kindAt(t, b, p, 151.5, end.Y+2)
	if west.Kind != site.Crossing || west != east {
		t.Errorf("across the carriageway %+v and %+v, want one crossing", west, east)
	}
	for _, x := range []float32{148.5, 151.5} {
		if k, _ := kindAt(t, b, p, x, end.Y+4.6); k != site.Lane {
			t.Errorf("past the crossing at x %g a %v", x, k)
		}
	}
	for _, x := range []float32{146, 154} {
		_, a := kindAt(t, b, p, x, end.Y+2)
		_, c := kindAt(t, b, p, x, end.Y+12)
		if a.Kind != site.Pavement || a != c {
			t.Errorf("the pavement at x %g beside the crossing and past it: %+v, %+v", x, a, c)
		}
	}
}

func TestACrossingCostingMoreThanTwoCellsIsNone(t *testing.T) {
	// amid a street of two lanes it would cut both in two
	n, _, _ := walkBoard(t, line{"residential", nil, vecs(0, 100, 300, 100)}.feature(),
		crossWay(150, 90, 150, 110))
	if len(n.Crossings) != 0 || n.Crossed.Dear != 1 {
		t.Errorf("crossings %+v, too dear %d", n.Crossings, n.Crossed.Dear)
	}
}

func TestACrossingNearAJunctionStandsAtTheArmsEndLine(t *testing.T) {
	n, b, p := walkBoard(t, line{"residential", nil, vecs(0, 100, 150, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(150, 100, 150, 250)}.feature(), crossNode(150, 116))
	if len(n.Crossings) != 1 || n.Crossings[0].Placed != roads.AtEnd {
		t.Fatalf("crossings %+v", n.Crossings)
	}
	c := n.Crossings[0]
	s := n.Stretches[c.Stretch]
	laid := s.Laid()
	end := laid[0]
	if c.From != 0 || s.Places[0] < 0 {
		t.Fatalf("the crossing from %g, want at the end line at %v", c.From, end)
	}
	// across the end line: the junction's middle, then the crossing, no lane between
	for _, x := range []float32{148.5, 151.5} {
		k0, _ := kindAt(t, b, p, x, end.Y-0.2)
		k1, _ := kindAt(t, b, p, x, end.Y+0.2)
		if k0 != site.Middle || k1 != site.Crossing {
			t.Errorf("across the end line at x %g: a %v then a %v", x, k0, k1)
		}
	}
}

func TestACrossingOnAJunctionsInnerRoadStandsAtTheNearestEndLineOfItsRoad(t *testing.T) {
	// two side roads 10 m apart along the street: one junction, the street between its inner
	// road
	n, _, _ := walkBoard(t,
		line{"residential", nil, vecs(0, 100, 150, 100, 160, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(150, 100, 150, 250)}.feature(),
		line{"residential", nil, vecs(160, 100, 160, -50)}.feature(), crossNode(158, 100))
	if len(n.Crossings) != 1 || n.Crossings[0].Placed != roads.FromInner {
		t.Fatalf("crossings %+v", n.Crossings)
	}
	c := n.Crossings[0]
	s := n.Stretches[c.Stretch]
	laid := s.Laid()
	start := laid[0]
	if c.From != 0 || start.X < 160 || math.Abs(float64(start.Y)-100) > 0.5 {
		t.Errorf("the crossing on the stretch from %v at %g, want the east arm's end line",
			start, c.From)
	}
}

func TestAStretchTooShortForACrossingAndRoadEitherSideIsOneWhole(t *testing.T) {
	// a crossing 5 m wide between two junctions whose shapes leave less than 7.5 m between
	n, b, p := walkBoard(t,
		line{"residential", nil, vecs(0, 100, 150, 100, 174, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(150, 100, 150, 250)}.feature(),
		line{"residential", nil, vecs(174, 100, 174, 250)}.feature(),
		mapfile.Feature{Tags: map[string]string{"highway": "crossing", "width": "5"},
			Shape: mapfile.Point, Path: vecs(162, 100)})
	if len(n.Crossings) != 1 || n.Crossings[0].Placed != roads.Whole {
		t.Fatalf("crossings %+v", n.Crossings)
	}
	c := n.Crossings[0]
	laid := n.Stretches[c.Stretch].Laid()
	length := float32(0)
	for k := 1; k < len(laid); k++ {
		d := laid[k].Sub(laid[k-1])
		length += float32(math.Hypot(float64(d.X), float64(d.Y)))
	}
	if c.From != 0 || math.Abs(float64(c.To-length)) > 0.01 {
		t.Errorf("the crossing from %g to %g of a stretch of %g", c.From, c.To, length)
	}
	for _, c := range b.Cells {
		if c.Kind == site.Lane && c.Stretch == n.Crossings[0].Stretch {
			t.Errorf("a lane's cell %+v left on the stretch a crossing whole", c)
		}
	}
	if k, _ := kindAt(t, b, p, 162, 98.5); k != site.Crossing {
		t.Errorf("a %v amid the stretch, want a crossing", k)
	}
}

func TestACrossingsLinkGoesThroughTheGreenStripToTheFootway(t *testing.T) {
	// the street's kerb 3 m north of its line, the footway's inner edge 4 m past it: the green
	// strip from y 93 to 97, cut by the link; south of it the street's own pavement; a side
	// road south at x 140, the crossing at the east arm's end line
	n, b, p := walkBoard(t,
		line{"residential", map[string]string{"sidewalk:left": "separate"},
			vecs(0, 100, 140, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(140, 100, 140, 250)}.feature(),
		walkLine(0, 92, 300, 92), crossWay(152, 85, 152, 110))
	if len(n.Crossings) != 1 {
		t.Fatalf("crossings %+v, idle %v, too dear %d", n.Crossings, n.Crossed.Idle,
			n.Crossed.Dear)
	}
	c := n.Crossings[0]
	k := 0
	if c.Sides[1] == roads.ToLink {
		k = 1
	}
	if c.Sides[k] != roads.ToLink || c.Sides[1-k] != roads.ToPavement {
		t.Fatalf("the crossing's sides %v, footways %v", c.Sides, c.Footway)
	}
	start := n.Stretches[c.Stretch].Laid()[0]
	mid := (c.From + c.To) / 2
	x := start.X + mid
	_, link := kindAt(t, b, p, x, 95)
	_, west := kindAt(t, b, p, x-8, 95)
	_, east := kindAt(t, b, p, x+12, 95)
	_, foot := kindAt(t, b, p, x, 92)
	if link != foot || west.Kind != site.Green || east.Kind != site.Green || west == east ||
		foot.Kind != site.Footway {
		t.Errorf("across the green strip: %+v, west %+v, east %+v, then %+v", link, west, east,
			foot)
	}
}

func TestACrossingOfADualCarriagewayGoesOnThroughTheSeparator(t *testing.T) {
	// two one-way carriageways 3.5 m wide whose kerbs stand 2.5 m apart, from y 101.75 to
	// 104.25, meeting a cross street at x 200, and a crossing way across both near it
	n, b, p := walkBoard(t,
		line{"trunk", map[string]string{"oneway": "yes", "lanes": "1"},
			vecs(0, 100, 200, 100)}.feature(),
		line{"trunk", map[string]string{"oneway": "yes", "lanes": "1"},
			vecs(200, 106, 0, 106)}.feature(),
		line{"residential", nil, vecs(200, 0, 200, 100, 200, 106, 200, 250)}.feature(),
		crossWay(192, 90, 192, 116))
	if len(n.Crossings) != 2 {
		t.Fatalf("crossings %+v, idle %v, too dear %d", n.Crossings, n.Crossed.Idle,
			n.Crossed.Dear)
	}
	refuges := 0
	for ci, c := range n.Crossings {
		for k, s := range c.Sides {
			if s == roads.ToRefuge {
				refuges++
				if c.Across[k] != 1-ci {
					t.Errorf("the crossing %d's refuge faces %d", ci, c.Across[k])
				}
			}
		}
	}
	if refuges != 2 {
		t.Fatalf("the crossings' sides %v and %v", n.Crossings[0].Sides, n.Crossings[1].Sides)
	}
	c := n.Crossings[0]
	at, _ := frame(n.Stretches[c.Stretch].Laid(), (c.From+c.To)/2)
	_, refuge := kindAt(t, b, p, at.X, 103)
	_, west := kindAt(t, b, p, at.X-12, 103)
	_, north := kindAt(t, b, p, at.X, 101)
	_, south := kindAt(t, b, p, at.X, 105)
	if refuge.Kind != site.Crossing || west.Kind != site.Separator || north.Kind != site.Crossing ||
		south.Kind != site.Crossing || north == south || refuge != north && refuge != south {
		t.Errorf("across the separator: %+v west of the refuge %+v, either side %+v, %+v", west,
			refuge, north, south)
	}
}

// frame is the place s along a path and the way it runs there
func frame(path []geom.Vec, s float32) (geom.Vec, geom.Vec) {
	var run float32
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if run+l >= s || k == len(path)-1 {
			f := (s - run) / l
			return geom.NewVec(path[k-1].X+f*d.X, path[k-1].Y+f*d.Y), geom.NewVec(d.X/l, d.Y/l)
		}
		run += l
	}
	return path[0], geom.NewVec(1, 0)
}

func TestAFlightOfStepsBetweenTwoStreetsMeetsTheirPavements(t *testing.T) {
	// the streets' pavements' outer edges at y 105 and 155
	n, b, p := walkBoard(t, line{"residential", nil, vecs(0, 100, 300, 100)}.feature(),
		line{"residential", nil, vecs(0, 160, 300, 160)}.feature(),
		line{"steps", nil, vecs(150, 100, 150, 160)}.feature())
	if len(n.Footways) != 1 || !n.Footways[0].Flight() {
		t.Fatalf("footways %+v", n.Footways)
	}
	f := n.Footways[0]
	if f.Ends[0].Meets != roads.OnKerb || f.Ends[1].Meets != roads.OnKerb {
		t.Errorf("the flight's ends meet %v and %v", f.Ends[0].Meets, f.Ends[1].Meets)
	}
	if k, _ := kindAt(t, b, p, 150, 130); k != site.Steps {
		t.Errorf("a %v amid the flight", k)
	}
	for x := float32(149.2); x <= 150.81; x += 0.4 {
		for _, y := range [][2]float32{{104.8, 105.2}, {155.2, 154.8}} {
			k0, _ := kindAt(t, b, p, x, y[0])
			k1, _ := kindAt(t, b, p, x, y[1])
			if k0 != site.Pavement || k1 != site.Steps {
				t.Errorf("across the flight's end at %g, %g: a %v then a %v", x, y[1], k0, k1)
			}
		}
	}
}

func TestACarParkLiesPastItsStreetsLandItsAisleItsOwnGround(t *testing.T) {
	// the street's verge from y 105 to 106.5; the car park drawn from its kerb, its aisle a
	// service road from the street
	park := mapfile.Feature{Tags: map[string]string{"amenity": "parking", "parking": "surface"},
		Shape: mapfile.Area, Path: vecs(100, 103, 200, 103, 200, 140, 100, 140)}
	n, b, p := walkBoard(t, line{"residential", nil, vecs(0, 100, 150, 100, 300, 100)}.feature(),
		line{"service", map[string]string{"service": "parking_aisle"},
			vecs(150, 100, 150, 130)}.feature(), park)
	if len(n.Parks) != 1 || n.Aside.Aisles != 1 {
		t.Fatalf("car parks %d, aisles taken in %d", len(n.Parks), n.Aside.Aisles)
	}
	_, aisle := kindAt(t, b, p, 150, 120)
	_, west := kindAt(t, b, p, 120, 120)
	_, east := kindAt(t, b, p, 180, 120)
	if aisle.Kind != site.CarPark || aisle != west || aisle != east {
		t.Errorf("across the car park: %+v, %+v, %+v", west, aisle, east)
	}
	// the street's pavement and verge stand, the car park's edge straight past the verge
	for x := float32(105); x <= 195; x += 2.5 {
		pv, _ := kindAt(t, b, p, x, 104)
		vg, _ := kindAt(t, b, p, x, 106.2)
		pk, _ := kindAt(t, b, p, x, 106.8)
		if pv != site.Pavement || vg != site.Verge || pk != site.CarPark {
			t.Errorf("across the street's side at x %g: %v, %v, %v", x, pv, vg, pk)
		}
	}
}
