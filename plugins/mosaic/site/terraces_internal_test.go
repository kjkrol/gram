package site

import (
	"bytes"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func houseAt(x, y float32) mapfile.Footprint {
	return mapfile.Footprint{Mid: geom.NewVec(x, y), Size: geom.NewVec(10, 8)}
}

func laidOf(b []mapfile.Footprint, bands []terraceTri, g func(geom.Vec) float32) terraced {
	return terracesOf(b, bands, g, terraceRuleOf(TerraceRule{}))
}

func slopeOf(p terracePlane) float64 {
	return math.Atan(math.Hypot(float64(p.dx), float64(p.dy))) * 180 / math.Pi
}

func runsAcross(t terrace, side terraceSide) (n int, step float64) {
	for _, runs := range t.runs {
		for _, r := range runs {
			if r.side == side {
				n++
				for _, s := range r.steps {
					step = max(step, math.Abs(float64(s)))
				}
			}
		}
	}
	return n, step
}

// stripOf is a band from x0 to x1 between y0 and y1, as high as z says
func stripOf(x0, x1, y0, y1 float64, z func(xy) float64) []terraceTri {
	a, b, c, d := xy{x0, y0}, xy{x1, y0}, xy{x1, y1}, xy{x0, y1}
	return []terraceTri{
		{at: [3]xy{a, b, c}, z: [3]float64{z(a), z(b), z(c)}},
		{at: [3]xy{a, c, d}, z: [3]float64{z(a), z(c), z(d)}},
	}
}

func TestTerracesApartOnASlopeStepBetween(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	got := laidOf([]mapfile.Footprint{houseAt(50, 0), houseAt(66, 0)}, nil, g)
	if len(got.platforms) != 2 {
		t.Fatalf("%d platforms, want 2", len(got.platforms))
	}
	for _, p := range got.platforms {
		if s := slopeOf(p.plane); math.Abs(s-5) > 0.01 {
			t.Errorf("a platform %.2f° steep, want the cap", s)
		}
		if n, step := runsAcross(p, acrossPlatform); n != 1 || step < 2 {
			t.Errorf("%d runs across to the other, a step of %.2f m, want one of over 2", n, step)
		}
	}
}

func TestTerracesOnOneGentlePlaneShareIt(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.02*at.X + 0.01*at.Y }
	got := laidOf([]mapfile.Footprint{houseAt(0, 0), houseAt(18, 0)}, nil, g)
	if len(got.plots) != 2 || len(got.platforms) != 1 || len(got.platforms[0].plots) != 2 {
		t.Fatalf("%d plots on %d platforms, want two on one", len(got.plots),
			len(got.platforms))
	}
	p := got.platforms[0].plane
	if math.Abs(float64(p.dx)-0.02) > 1e-3 || math.Abs(float64(p.dy)-0.01) > 1e-3 {
		t.Errorf("the plane rises %v, %v, want the ground's", p.dx, p.dy)
	}
	if n, _ := runsAcross(got.platforms[0], acrossPlatform); n != 0 {
		t.Errorf("%d runs across to another platform, want none", n)
	}
}

func TestTerracesTouchingOnLevelGroundShareOne(t *testing.T) {
	g := func(geom.Vec) float32 { return 0 }
	got := laidOf([]mapfile.Footprint{houseAt(0, 0), houseAt(10.1, 0)}, nil, g)
	if len(got.plots) != 2 || len(got.platforms) != 1 {
		t.Fatalf("%d plots on %d platforms, want two on one", len(got.plots),
			len(got.platforms))
	}
	if r := got.platforms[0].rings; len(r) != 1 {
		t.Errorf("the platform in %d rings, want one", len(r))
	}
}

func TestTerracesTouchingDownASteepSlopeStep(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	got := laidOf([]mapfile.Footprint{houseAt(0, 0), houseAt(10.1, 0)}, nil, g)
	if len(got.platforms) != 2 {
		t.Fatalf("%d platforms, want one a building", len(got.platforms))
	}
	if n, step := runsAcross(got.platforms[0], acrossPlatform); n != 1 || step < 1 {
		t.Errorf("%d runs across to the other, a step of %.2f m, want one of over 1", n, step)
	}
}

func TestTerracesEndAtAStreet(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.05 * at.Y }
	street := stripOf(-60, 60, -4, 4, func(p xy) float64 { return 0.05 * p.y })
	got := laidOf([]mapfile.Footprint{houseAt(0, -12), houseAt(0, 12)}, street, g)
	if len(got.platforms) != 2 {
		t.Fatalf("%d platforms, want 2", len(got.platforms))
	}
	for _, p := range got.platforms {
		for _, ring := range p.rings {
			for _, v := range ring {
				if math.Abs(float64(v.Y)) < 4-1e-3 {
					t.Errorf("a platform's corner %v on the street", v)
				}
			}
		}
		if n, _ := runsAcross(p, acrossBand); n != 1 {
			t.Errorf("%d runs along the street, want one", n)
		}
		if n, _ := runsAcross(p, acrossPlatform); n != 0 {
			t.Errorf("%d runs across to the other platform over the street, want none", n)
		}
	}
}

func TestTerracesMeetTheStreetTheyFront(t *testing.T) {
	// the street climbs gently along x, cut into a hill rising steeply across it
	g := func(at geom.Vec) float32 { return 0.04*at.X + 0.2*at.Y }
	street := stripOf(-60, 60, -4, 4, func(p xy) float64 { return 0.04 * p.x })
	got := laidOf([]mapfile.Footprint{houseAt(0, 12)}, street, g)
	if len(got.platforms) != 1 {
		t.Fatalf("%d platforms, want 1", len(got.platforms))
	}
	p := got.platforms[0]
	if n, step := runsAcross(p, acrossBand); n != 1 || step > 0.2 {
		t.Errorf("%d runs along the street, stepping %.2f m at most, want one of under 0.2",
			n, step)
	}
	if math.Abs(float64(p.plane.dx)-0.04) > 0.005 {
		t.Errorf("the plane climbs %.3f along the street, want the street's 0.04", p.plane.dx)
	}
}

func TestTerracesPastTheCapLieCapped(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.2 * at.X }
	got := laidOf([]mapfile.Footprint{houseAt(0, 0)}, nil, g)
	if len(got.platforms) != 1 {
		t.Fatalf("%d platforms, want 1", len(got.platforms))
	}
	p := got.platforms[0]
	if math.Abs(float64(p.plane.dx)-terraceSlope) > 1e-4 || math.Abs(float64(p.plane.dy)) > 1e-4 {
		t.Errorf("the plane rises %v, %v, want %v along x", p.plane.dx, p.plane.dy, terraceSlope)
	}
	if h := p.plane.height(xy{}); math.Abs(h) > 0.05 {
		t.Errorf("the plane stands %.3f m over the house's middle, want the ground's 0", h)
	}
	// the house grown by the reach, its corners rounded
	r := terraceReach
	want := (10+2*r)*(8+2*r) - (4-math.Pi)*r*r
	if got := area(xys(p.rings[0])); math.Abs(got-want) > 0.02*want {
		t.Errorf("the plot covers %.1f m², want about %.1f", got, want)
	}
	if n, step := runsAcross(p, acrossOpen); n != 1 || step < 1 {
		t.Errorf("%d runs to the open ground, the highest step %.2f m", n, step)
	}
}

func TestTerracesReachNarrowsOnSteepGround(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.5 * at.X }
	got := laidOf([]mapfile.Footprint{houseAt(0, 0)}, nil, g)
	if r := got.plots[0].reach; r != 2 {
		t.Errorf("the plot reaches %v m, want the apron's 2", r)
	}
	if _, step := runsAcross(got.platforms[0], acrossOpen); step > terraceWall {
		t.Errorf("a step of %.2f m to the open ground, want none over %v", step, terraceWall)
	}
}

func TestTerracesKeepOutOfANarrowGapBetweenBands(t *testing.T) {
	g := func(geom.Vec) float32 { return 0 }
	z := func(xy) float64 { return 0 }
	street := append(stripOf(-50, -0.15, -4, 4, z), stripOf(0.15, 50, -4, 4, z)...)
	got := laidOf([]mapfile.Footprint{houseAt(0, 10)}, street, g)
	for _, ring := range got.platforms[0].rings {
		for _, v := range ring {
			if v.Y < 4-1e-3 {
				t.Errorf("a platform's corner %v in the gap", v)
			}
		}
	}
}

// roadsRound are four strips enclosing a pocket gap metres wide and 40 long, at z
func roadsRound(gap float64, z func(xy) float64) []terraceTri {
	return slices.Concat(stripOf(-21, 21, -4, -1, z), stripOf(-21, 21, gap-1, gap+2, z),
		stripOf(-21, -20, -1, gap-1, z), stripOf(20, 21, -1, gap-1, z))
}

func TestANarrowPocketBetweenRoadsIsAnApronAWideOneNot(t *testing.T) {
	g := func(geom.Vec) float32 { return 0 }
	z := func(p xy) float64 { return 0.05 * p.x }
	for _, c := range []struct {
		gap  float64
		want int
	}{{1, 1}, {10, 0}} {
		bands := roadsRound(c.gap, z)
		got, _ := apronsOf(bands, trisOf(bands), nil, nil, g)
		if len(got) != c.want {
			t.Fatalf("%d aprons in a pocket %v m wide, want %d", len(got), c.gap, c.want)
		}
		for _, a := range got {
			for i, tr := range a.Middle {
				for k, v := range tr {
					if want := z(xyOf(v)); math.Abs(float64(a.Highs[i][k])-want) > 1e-3 {
						t.Errorf("an apron's corner %v at %v, want the road's %v", v,
							a.Highs[i][k], want)
					}
				}
			}
		}
	}
}

func TestAnApronAlongACarriagewayStandsOnItsKerb(t *testing.T) {
	g := func(geom.Vec) float32 { return 0 }
	bands := roadsRound(1, func(xy) float64 { return 0 })
	// the south strip a carriageway, its kerb at its north edge
	for i := range 2 {
		for k := range 3 {
			if bands[i].at[k].y == -1 {
				bands[i].kerb[k] = terraceKerb
			}
		}
	}
	got, _ := apronsOf(bands, trisOf(bands), nil, nil, g)
	if len(got) != 1 {
		t.Fatalf("%d aprons, want 1", len(got))
	}
	if h := got[0].Height(geom.NewVec(0, -0.99)); math.Abs(float64(h)-terraceKerb) > 0.02 {
		t.Errorf("the apron stands at %v by the carriageway, want its kerb's %v", h, terraceKerb)
	}
	kerbs := 0
	for _, w := range got[0].Walls {
		if w.Out && math.Abs(float64(w.High[0]-w.Low[0])-terraceKerb) < 0.01 {
			kerbs++
		}
	}
	if kerbs == 0 {
		t.Error("no kerb down from the apron to the carriageway")
	}
}

func TestAFootwayBesideAStreetTakesItsHeights(t *testing.T) {
	s := &streets{by: map[[2]int32][]streetEdge{}}
	for x := 0.0; x < 60; x += 10 {
		s.put(streetEdge{a: xy{x, 0}, b: xy{x + 10, 0}, za: 10, zb: 10, kerb: terraceKerb})
	}
	// along the street 2 m off it, then away from it
	l := lineOf([]xy{{0, 2}, {30, 2}, {30, 40}})
	var along []float64
	for a := 0.0; a <= l.total; a += 2 {
		along = append(along, a)
	}
	heights := make([]float64, len(along))
	for i := range heights {
		heights[i] = 9
	}
	sides, _ := alongStreet(l, along, heights, []float64{-1.5, -1, 1, 1.5}, 1, 0.12, s,
		func(int) bool { return true })
	for i, a := range along {
		switch {
		case a < 25:
			if math.Abs(heights[i]-10) > 1e-6 || sides[i] != 0 {
				t.Errorf("at %v along the walk stands at %v beside the street on side %d, "+
					"want 10.12 with its lift on its right", a, heights[i]+0.12, sides[i])
			}
		case a > 30+streetJoin+streetBlend+2:
			if heights[i] != 9 || sides[i] != -1 {
				t.Errorf("at %v along, away from the street, at %v, want its own 9", a, heights[i])
			}
		}
	}
}

func TestAFootwayTurningAwayKeepsTheStreetsHeightWhileNearIt(t *testing.T) {
	s := &streets{by: map[[2]int32][]streetEdge{}}
	for x := 0.0; x < 60; x += 10 {
		s.put(streetEdge{a: xy{x, 0}, b: xy{x + 10, 0}, za: 10, zb: 10, kerb: terraceKerb})
	}
	l := lineOf([]xy{{0, 2}, {30, 2}, {30, 40}})
	var along []float64
	for a := 0.0; a <= l.total; a += 0.5 {
		along = append(along, a)
	}
	heights := make([]float64, len(along))
	for i := range heights {
		heights[i] = 9
	}
	_, gaps := alongStreet(l, along, heights, []float64{-1.5, -1, 1, 1.5}, 1, 0.12, s,
		func(int) bool { return true })
	for i, a := range along {
		if a < 25 && math.Abs(gaps[i]-1) > 1e-6 {
			t.Errorf("at %v along the street's edge %v from the walk's, want 1", a, gaps[i])
		}
		// turned away, its walk's edges still within streetJoin of the street's
		if a > 30 && a < 31 && math.Abs(heights[i]-10) > 1e-6 {
			t.Errorf("at %v along, turned away within reach, at %v, want the street's 10", a,
				heights[i])
		}
	}
}

func TestAnApronsCornerOffItsRoadsKeepsNearTheStreetsHeight(t *testing.T) {
	street := xy{0, 0}
	near, far := xy{0.6, 0}, xy{12, 0}
	high := map[geom.Vec]float32{street.vec(): 10, near.vec(): 12, far.vec(): 11}
	streetwards(high, []xy{street})
	if h := high[near.vec()]; math.Abs(float64(h)-(10+0.6*apronRamp)) > 1e-4 {
		t.Errorf("a terrace's corner 0.6 m off the street at %v, want %v", h, 10+0.6*apronRamp)
	}
	if h := high[far.vec()]; h != 11 {
		t.Errorf("a corner 12 m off at %v, want its own 11 within the ramp", h)
	}
	if high[street.vec()] != 10 {
		t.Error("the street's corner moved")
	}
}

func TestAStreetsVergeGivesWayToAFootwayAlongIt(t *testing.T) {
	at := func(x, y float64) geom.Vec { return xy{x, y}.vec() }
	street := Bed{Stretch: 0, Junction: -1, Footway: -1,
		Bands:  []Band{{Kind: Verge}, {Kind: Lane}, {Kind: Lane}, {Kind: Verge}},
		Banked: [2]bool{true, true}}
	foot := Bed{Stretch: -1, Junction: -1, Footway: 0,
		Bands: []Band{{Kind: Verge}, {Kind: Footway, Lift: 0.12}, {Kind: Verge}}}
	for x := 0.0; x <= 40; x += 8 {
		street.Sections = append(street.Sections, Section{Height: 10,
			At: []geom.Vec{at(x, -4.5), at(x, -3), at(x, 0), at(x, 3), at(x, 4.5)}})
		// the footway 1 m past the street's kerb on its left, running the other way
		foot.Sections = append(foot.Sections, Section{Height: 10,
			At: []geom.Vec{at(40-x, 6.5), at(40-x, 6), at(40-x, 4), at(40-x, 3.5)}})
		foot.alongside = append(foot.alongside, 1)
	}
	o := &On{Beds: []Bed{street, foot}}
	o.besideFootways()
	for i, s := range o.Beds[0].Sections {
		if s.At[4] != s.At[3] {
			t.Errorf("section %d keeps its verge %v..%v toward the footway", i, s.At[3], s.At[4])
		}
		if s.At[0] == s.At[1] {
			t.Errorf("section %d lost its verge away from the footway", i)
		}
	}
}

func TestTheTerracesWrittenReadBackAsTheyWereWorkedOut(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.3 * at.X }
	o := &On{}
	o.Stand([]mapfile.Footprint{
		{Mid: geom.NewVec(50, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(66, 0), Size: geom.NewVec(10, 8)},
	}, g)
	o.Terrace(g, TerraceRule{})
	var buf bytes.Buffer
	if err := o.Terraced().Write(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := ReadTerraced(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want := o.Terraced()
	if back.rule != want.rule || back.built != want.built || !maps.Equal(back.bands, want.bands) {
		t.Error("the rule, the buildings or the bands read back otherwise")
	}
	if !reflect.DeepEqual(back.state, want.state) {
		t.Error("the terraces read back otherwise than they were worked out")
	}
}

func TestAZebrasStripesReachFromKerbToKerb(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	for _, w := range []float32{6, 7.3, 7.9} {
		b := Bed{Bands: []Band{{Kind: Lane}, {Kind: Lane}},
			Sections: []Section{{At: []geom.Vec{at(0, 0), at(0, w/2), at(0, w)}}}}
		s := b.Stripes(Zebra{})
		if len(s) == 0 || math.Abs(float64(s[0][0]-stripeInset)) > 1e-4 ||
			math.Abs(float64(w-s[len(s)-1][1]-stripeInset)) > 1e-4 {
			t.Errorf("over %v m the stripes %v, want them %v in from either kerb", w, s,
				stripeInset)
		}
		for k := 1; k < len(s); k++ {
			if s[k][0]-s[k-1][0] < stripeEvery-1e-4 {
				t.Errorf("over %v m stripes %v closer than %v", w, s, stripeEvery)
			}
		}
	}
}

// housesOn is an On of three houses in a row on ground rising as g does
func housesOn(g func(geom.Vec) float32) *On {
	o := &On{}
	o.Stand([]mapfile.Footprint{
		{Mid: geom.NewVec(50, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(66, 0), Size: geom.NewVec(10, 8)},
		{Mid: geom.NewVec(82, 0), Size: geom.NewVec(10, 8)},
	}, g)
	return o
}

func TestAPlotNearTheGroundAllOverItStaysOnItPavedNoPlatform(t *testing.T) {
	// a gentle slope a plane fits within a few centimetres
	g := func(at geom.Vec) float32 { return 0.02*at.X + 0.01*at.Y }
	o := housesOn(g)
	o.Terrace(g, TerraceRule{})
	if len(o.Terraces) == 0 {
		t.Fatal("no platform laid with none left on the ground, want the plots' own")
	}
	o = housesOn(g)
	o.Terrace(g, TerraceRule{Natural: 0.5})
	if len(o.Terraces) != 0 {
		t.Errorf("%d platforms on ground a plane fits within 0.5 m, want none", len(o.Terraces))
	}
	paved := 0
	for _, a := range o.Aprons {
		for i, tr := range a.Middle {
			for k := range 3 {
				if math.Abs(float64(a.Highs[i][k]-g(tr[k]))) > 1e-4 {
					t.Errorf("a plot left on the ground paved at %v at %v, the ground %v",
						a.Highs[i][k], tr[k], g(tr[k]))
				}
			}
			paved++
		}
	}
	if paved == 0 {
		t.Error("the plots left on the ground are not paved")
	}
	// a steep slope keeps its platforms
	steep := func(at geom.Vec) float32 { return 0.3 * at.X }
	o = housesOn(steep)
	o.Terrace(steep, TerraceRule{Natural: 0.5})
	if len(o.Terraces) == 0 {
		t.Error("no platform on a slope no plane under the cap fits, want them")
	}
}

func TestAPlatformsOutlineStraightenedHasNoMoreCornersAndCrossesNotItself(t *testing.T) {
	g := func(at geom.Vec) float32 { return 0.3*at.X + 0.05*float32(math.Sin(float64(at.Y))) }
	corners := func(r TerraceRule) int {
		o := housesOn(g)
		o.Terrace(g, r)
		n := 0
		for _, tr := range o.Terraces {
			for _, ring := range tr.Rings {
				n += len(ring)
				if crossesItself(ring) {
					t.Errorf("a ring straightened by %v crosses itself", r.Straight)
				}
			}
		}
		return n
	}
	fine, straight := corners(TerraceRule{}), corners(TerraceRule{Straight: 1})
	if straight == 0 || straight > fine {
		t.Errorf("the outlines straightened by 1 m have %d corners, by 0.1 m %d", straight, fine)
	}
}

func TestAStraightenedOutlinesShortStretchesAreDrawnIntoTheirNeighbours(t *testing.T) {
	path := []xy{{0, 0}, {10, 0}, {10.5, 0.3}, {11, 0}, {20, 0}, {20.4, 5}, {30, 5}}
	got := lengthened(path, 2)
	if got[0] != path[0] || got[len(got)-1] != path[len(path)-1] {
		t.Errorf("the ends moved: %v", got)
	}
	for k := 1; k < len(got); k++ {
		if l := got[k].sub(got[k-1]).len(); l < 2 && k != 1 && k != len(got)-1 {
			t.Errorf("a stretch %v long left inside %v", l, got)
		}
	}
	if len(got) >= len(path) {
		t.Errorf("no corner dropped of %v", path)
	}
}
