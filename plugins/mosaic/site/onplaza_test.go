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

func apart(a, b geom.Vec) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }

// planar reports how far off one plane a plaza's corners and its triangles' stand at the most,
// and how steep the plane is
func planar(p *site.Plaza) (off, steep float64) {
	var at []geom.Vec
	var high []float32
	at, high = append(at, p.Outline...), append(high, p.Heights...)
	for i, tr := range p.Middle {
		at, high = append(at, tr[:]...), append(high, p.Highs[i][:]...)
	}
	// the plane through three corners far apart: the first, the farthest from it, and the
	// farthest from the line between them
	a, b, c := 0, 0, 0
	for k := range at {
		if apart(at[k], at[a]) > apart(at[b], at[a]) {
			b = k
		}
	}
	across := func(k int) float64 {
		d, e := at[b].Sub(at[a]), at[k].Sub(at[a])
		return math.Abs(float64(d.X*e.Y - d.Y*e.X))
	}
	for k := range at {
		if across(k) > across(c) {
			c = k
		}
	}
	ux, uy, uz := float64(at[b].X-at[a].X), float64(at[b].Y-at[a].Y), float64(high[b]-high[a])
	vx, vy, vz := float64(at[c].X-at[a].X), float64(at[c].Y-at[a].Y), float64(high[c]-high[a])
	det := ux*vy - uy*vx
	gx, gy := (uz*vy-vz*uy)/det, (ux*vz-vx*uz)/det
	for k := range at {
		want := float64(high[a]) + gx*float64(at[k].X-at[a].X) + gy*float64(at[k].Y-at[a].Y)
		off = math.Max(off, math.Abs(float64(high[k])-want))
	}
	return off, math.Hypot(gx, gy)
}

func TestASquareLiesOnOnePlaneAndAStreetBesideItStandsAsHighAsItsEdge(t *testing.T) {
	on := plazaOn(t, map[string]string{"highway": "pedestrian"})
	p := &on.Plazas[0]
	if p.Kind != site.Square || p.Square != 0 || p.Park != -1 {
		t.Fatalf("a square laid as %v, square %d, car park %d", p.Kind, p.Square, p.Park)
	}
	if off, steep := planar(p); off > 0.005 || steep > 0.03+0.001 {
		t.Fatalf("the square stands %g m off one plane, the plane %g steep", off, steep)
	}
	met := 0
	for _, at := range p.Outline {
		if at.Y < 105.01 {
			met++
		}
	}
	if met < 40/4 {
		t.Fatalf("%d corners of the square along 40 m of the pavement's edge", met)
	}
	// the street's pavement ends at y = 105, level with its lanes there, which stand as the
	// square
	beside := 0
	for i := range on.Beds {
		b := &on.Beds[i]
		for _, s := range b.Sections {
			for j, band := range b.Bands {
				at := s.At[j+1]
				if band.Kind != site.Pavement || math.Abs(float64(at.Y-105)) > 0.01 ||
					at.X < 250 || at.X > 290 {
					continue
				}
				beside++
				lift := band.Lift
				if j < len(s.Lifts) {
					lift = s.Lifts[j]
				}
				got, want := s.Height+s.Tilt(j+1), p.Height(at)
				if math.Abs(float64(got-want)) > 0.02 || lift > 0.001 {
					t.Fatalf("the street at %v stands %g high, the square's edge there %g, its "+
						"pavement %g over it", at, got, want, lift)
				}
			}
		}
	}
	if beside < 3 {
		t.Fatalf("%d sections of the street along the square", beside)
	}
}

func TestSquaresThatTouchLieOnOnePlane(t *testing.T) {
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	walked := map[string]string{"highway": "pedestrian"}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(),
		{Tags: walked, Shape: mapfile.Area, Path: ring(250, 105, 290, 145)},
		{Tags: walked, Shape: mapfile.Area, Path: ring(290, 115, 330, 185)},
		{Tags: walked, Shape: mapfile.Area, Path: ring(400, 105, 440, 145)}}, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	// a fold a metre high along x: each square alone would lean its own way
	on := site.OnGround(n, func(at geom.Vec) float32 {
		return 0.01*at.Y + float32(math.Sin(float64(at.X)/25))
	}, nil)
	if len(on.Plazas) != 3 {
		t.Fatalf("%d plazas of three areas", len(on.Plazas))
	}
	joint := site.Plaza{Outline: append(append([]geom.Vec{}, on.Plazas[0].Outline...),
		on.Plazas[1].Outline...), Heights: append(append([]float32{}, on.Plazas[0].Heights...),
		on.Plazas[1].Heights...)}
	if off, _ := planar(&joint); off > 0.005 {
		t.Fatalf("two squares that touch stand %g m off one plane", off)
	}
	apart := site.Plaza{Outline: append(append([]geom.Vec{}, on.Plazas[0].Outline...),
		on.Plazas[2].Outline...), Heights: append(append([]float32{}, on.Plazas[0].Heights...),
		on.Plazas[2].Heights...)}
	if off, _ := planar(&apart); off < 0.05 {
		t.Fatalf("two squares apart stand %g m off one plane, each on its own", off)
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

func TestASquareOnSteepGroundLiesNoSteeperThanASquareMayAndAStreetComesToItGently(
	t *testing.T) {
	// six in a hundred to the south
	steady := func(at geom.Vec) float32 { return 0.06 * at.Y }
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	walk := line{"pedestrian", nil, []geom.Vec{geom.NewVec(270, 165), geom.NewVec(270, 185),
		geom.NewVec(270, 400)}}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(), walk.feature(),
		{Tags: map[string]string{"highway": "pedestrian"}, Shape: mapfile.Area,
			Path: ring(250, 105, 290, 185)}}, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, steady, nil)
	if len(on.Plazas) != 1 {
		t.Fatalf("%d plazas of one area", len(on.Plazas))
	}
	p := &on.Plazas[0]
	if off, steep := planar(p); off > 0.005 || math.Abs(steep-0.03) > 0.001 {
		t.Fatalf("the square on ground 0.06 steep stands %g m off one plane, the plane %g steep",
			off, steep)
	}
	// the street leaves the square more than a metre under the ground and climbs back to it
	seen := false
	for i := range on.Beds {
		b := &on.Beds[i]
		if b.Sections[0].At[0].X < 260 || b.Sections[0].At[0].X > 280 || len(b.Sections) < 4 {
			continue
		}
		seen = true
		last := len(b.Bands)
		mid := func(s *site.Section) geom.Vec {
			return geom.NewVec((s.At[0].X+s.At[last].X)/2, (s.At[0].Y+s.At[last].Y)/2)
		}
		for k := 1; k < len(b.Sections); k++ {
			a, c := &b.Sections[k-1], &b.Sections[k]
			run := apart(mid(c), mid(a))
			if rise := math.Abs(float64(c.Height - a.Height)); run > 1 && rise/run > 0.12+0.005 {
				t.Fatalf("the street climbs %g m over %g m from %v", rise, run, mid(a))
			}
		}
		end := &b.Sections[len(b.Sections)-1]
		if got, want := end.Height, steady(mid(end)); math.Abs(float64(got-want)) > 0.05 {
			t.Fatalf("the street's far end stands %g high, the ground there %g", got, want)
		}
	}
	if !seen {
		t.Fatalf("no bed of the street leaving the square among %d", len(on.Beds))
	}
}

// squared lays a network on a ground levelled under its squares, as a map lays it
func squared(n *roads.Network, ground func(geom.Vec) float32) *site.On {
	e := site.EstatesOf(n, nil, ground)
	return site.OnGround(n, func(at geom.Vec) float32 { return e.Level(at, ground(at)) }, nil)
}

func TestAJunctionByASquareLiesOnItsPlane(t *testing.T) {
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(240, 100),
		geom.NewVec(500, 100)}}
	side := line{"residential", nil, []geom.Vec{geom.NewVec(240, 20), geom.NewVec(240, 100)}}
	n, err := roads.NewNetwork([]mapfile.Feature{street.feature(), side.feature(),
		{Tags: map[string]string{"highway": "pedestrian"}, Shape: mapfile.Area,
			Path: ring(250, 105, 290, 145)}}, plazaTable)
	if err != nil {
		t.Fatal(err)
	}
	on := squared(n, sloping)
	if len(on.Hubs) != 1 || len(on.Plazas) != 1 {
		t.Fatalf("%d junctions and %d plazas of a street, a side street and a square",
			len(on.Hubs), len(on.Plazas))
	}
	p, h := &on.Plazas[0], &on.Hubs[0]
	if _, steep := planar(p); steep > 0.03+0.001 {
		t.Fatalf("the square lies %g steep on ground 0.11 steep", steep)
	}
	for _, at := range h.Outline {
		if got, want := h.Height(at), p.Height(at); math.Abs(float64(got-want)) > 0.03 {
			t.Fatalf("the junction at %v stands %g high, the square's plane there %g", at, got,
				want)
		}
	}
}

func TestABuildingByASquareStandsAsHighAsTheSquare(t *testing.T) {
	on := plazaOn(t, map[string]string{"highway": "pedestrian"})
	want := on.Plazas[0].Height(geom.NewVec(270, 145))
	// its door a metre off the square's far edge, the ground under it higher than the square
	on.Stand([]mapfile.Footprint{{
		Mid:  geom.NewVec(270, 150),
		Size: geom.NewVec(10, 8),
		Door: geom.NewVec(270, 146),
		Wide: 1.2,
	}}, gentle)
	if got := stood(t, on) + mapfile.FloorOver; math.Abs(float64(got-want)) > 0.02 {
		t.Fatalf("the floor at %.2f, the square before its door at %.2f", got, want)
	}
}

func TestByASquareAFootwayAndAPavementLieFlatAsItsPlane(t *testing.T) {
	// a footway along the square's far side, 5 m from it, and one 45 m from it
	walk := func(y float32) mapfile.Feature { return walkLine(240, y, 300, y) }
	street := line{"residential", nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}
	fs := []mapfile.Feature{
		street.feature(),
		{Tags: map[string]string{"highway": "pedestrian"}, Shape: mapfile.Area,
			Path: ring(250, 105, 290, 145)},
		walk(150), walk(190),
	}
	table := plazaTable
	table.Sections = map[string]mapfile.Section{
		"residential": plazaTable.Sections["residential"],
		"pedestrian":  plazaTable.Sections["pedestrian"],
		"footway":     {Lane: 2, Kerb: 0.12, Verge: 0.5},
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	e := site.EstatesOf(n, nil, gentle)
	ground := func(at geom.Vec) float32 { return e.Level(at, gentle(at)) }
	on := site.OnGround(n, ground, nil)
	if len(on.Plazas) != 1 {
		t.Fatalf("%d plazas of one square", len(on.Plazas))
	}
	p := &on.Plazas[0]
	near, far := 0, 0
	for i := range on.Beds {
		b := &on.Beds[i]
		if b.Footway < 0 {
			continue
		}
		for _, s := range b.Sections {
			mid := s.At[0].Add(s.At[len(s.At)-1])
			mid = geom.NewVec(mid.X/2, mid.Y/2)
			if mid.X < 255 || mid.X > 285 {
				continue
			}
			lifts := float32(0)
			for j := range b.Bands {
				lift := b.Bands[j].Lift
				if j < len(s.Lifts) {
					lift = s.Lifts[j]
				}
				lifts = max(lifts, lift)
			}
			switch {
			case mid.Y < 160:
				near++
				for j, at := range s.At {
					got, want := s.Height+s.Tilt(j), ground(at)
					if math.Abs(float64(got-want)) > 0.01 || lifts > 0.001 {
						t.Fatalf("a footway 5 m from the square stands %g at %v, the ground %g, "+
							"its way %g over its verge; the square's plane there %g", got, at,
							want, lifts, p.Height(at))
					}
				}
			default:
				far++
				if lifts < 0.1 {
					t.Fatalf("a footway 45 m from the square has its way %g over its verge",
						lifts)
				}
			}
		}
	}
	if near == 0 || far == 0 {
		t.Fatalf("%d sections of the footway by the square, %d of the one far off", near, far)
	}
}
