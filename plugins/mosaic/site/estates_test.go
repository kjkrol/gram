package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// houses are buildings ten metres square with their middles at places
func houses(at ...geom.Vec) []mapfile.Footprint {
	out := make([]mapfile.Footprint, len(at))
	for i, mid := range at {
		out[i] = mapfile.Footprint{Mid: mid, Size: geom.NewVec(10, 10)}
	}
	return out
}

// rolling is a ground rising three metres in a hundred to the east and two to the south, in
// folds a fifth of a metre high
func rolling(at geom.Vec) float32 {
	fold := math.Sin(float64(at.X)/7) * math.Sin(float64(at.Y)/7)
	return 20 + 0.03*at.X + 0.02*at.Y + 0.2*float32(fold)
}

// bent is how far off the line through its neighbours the ground levelled stands midway of
// three places a step apart
func bent(e *site.Estates, ground func(geom.Vec) float32, at, step geom.Vec) float64 {
	level := func(p geom.Vec) float64 { return float64(e.Level(p, ground(p))) }
	return math.Abs(level(at.Sub(step)) + level(at.Add(step)) - 2*level(at))
}

func TestEstates_BuildingsNearEachOtherOnGroundAPlaneLiesAlongStandOnThePlane(t *testing.T) {
	built := houses(geom.NewVec(100, 100), geom.NewVec(118, 100), geom.NewVec(136, 100),
		geom.NewVec(100, 120), geom.NewVec(118, 120))
	e := site.EstatesOf(nil, built, rolling)
	if estates, in := e.Count(); estates != 1 || in != len(built) {
		t.Fatalf("%d estates of %d buildings, want one of all %d", estates, in, len(built))
	}
	for _, at := range []geom.Vec{geom.NewVec(109, 100), geom.NewVec(118, 110),
		geom.NewVec(100, 100), geom.NewVec(127, 126), geom.NewVec(140, 108)} {
		for _, step := range []geom.Vec{geom.NewVec(3, 0), geom.NewVec(0, 3)} {
			if b := bent(e, rolling, at, step); b > 1e-3 {
				t.Errorf("the ground levelled at %v bends %g m in %v, want a plane", at, b, step)
			}
		}
		if off := math.Abs(float64(e.Level(at, rolling(at)) - rolling(at))); off > 0.5 {
			t.Errorf("the ground at %v moved %g m", at, off)
		}
	}
	far := geom.NewVec(118, 200)
	if h := rolling(far); e.Level(far, h) != h {
		t.Errorf("the ground at %v, far off the estate, stands %g, its own %g", far,
			e.Level(far, h), h)
	}
}

func TestEstates_GroundSteeperThanAGentleStreetLiesAsItLay(t *testing.T) {
	steep := func(at geom.Vec) float32 { return 0.12 * at.X }
	e := site.EstatesOf(nil, houses(geom.NewVec(100, 100), geom.NewVec(118, 100)), steep)
	if estates, _ := e.Count(); estates != 0 {
		t.Fatalf("%d estates on a ground rising twelve in a hundred, want none", estates)
	}
	at := geom.NewVec(109, 100)
	if h := steep(at); e.Level(at, h) != h {
		t.Fatalf("the ground at %v stands %g, its own %g", at, e.Level(at, h), h)
	}
}

func TestEstates_AnEstateEndsWhereTheGroundTurnsAndTheGroundRunsOnUnbroken(t *testing.T) {
	// two in a hundred up to x = 195, eight past it
	turning := func(at geom.Vec) float32 {
		if at.X < 195 {
			return 20 + 0.02*at.X
		}
		return 23.9 + 0.08*(at.X-195)
	}
	var mids []geom.Vec
	for _, x := range []float32{110, 128, 146, 164, 182, 205, 223, 241, 259} {
		mids = append(mids, geom.NewVec(x, 100))
	}
	e := site.EstatesOf(nil, houses(mids...), turning)
	if estates, in := e.Count(); estates != 2 || in != len(mids) {
		t.Fatalf("%d estates of %d buildings, want two of all %d", estates, in, len(mids))
	}
	level := func(x float32) float32 {
		at := geom.NewVec(x, 100)
		return e.Level(at, turning(at))
	}
	for x := float32(60); x < 320; x += 0.25 {
		if d := math.Abs(float64(level(x+0.25) - level(x))); d > 0.03 {
			t.Fatalf("the ground levelled steps %g m at x = %g", d, x)
		}
	}
	for _, x := range []float32{120, 150, 180, 215, 250} {
		if off := math.Abs(float64(level(x) - turning(geom.NewVec(x, 100)))); off > 0.05 {
			t.Errorf("the ground at x = %g, on its estate's own plane, moved %g m", x, off)
		}
	}
}

func TestEstates_ASquaresGroundLiesOnOnePlane(t *testing.T) {
	built := houses(geom.NewVec(100, 100), geom.NewVec(118, 100), geom.NewVec(136, 100))
	square := []geom.Vec{geom.NewVec(95, 110), geom.NewVec(95, 170), geom.NewVec(141, 170),
		geom.NewVec(141, 110)}
	n := &roads.Network{Squares: []roads.Square{{Outline: square}}}
	amid := geom.NewVec(118, 140)
	step := geom.NewVec(3, 0)
	if b := bent(site.EstatesOf(nil, built, rolling), rolling, amid, step); b < 0.01 {
		t.Fatalf("the ground at %v with no square bends %g m, want its own folds", amid, b)
	}
	if b := bent(site.EstatesOf(n, built, rolling), rolling, amid, step); b > 1e-3 {
		t.Fatalf("the ground at %v amid the square bends %g m, want one plane", amid, b)
	}
}

func TestEstates_ASquareOnASlopeIsAPlateauTheGroundComesBackFromGently(t *testing.T) {
	steep := func(at geom.Vec) float32 { return 0.12 * at.Y }
	square := []geom.Vec{geom.NewVec(500, 500), geom.NewVec(500, 540), geom.NewVec(540, 540),
		geom.NewVec(540, 500)}
	e := site.EstatesOf(&roads.Network{Squares: []roads.Square{{Outline: square}}}, nil, steep)
	level := func(x, y float32) float32 {
		return e.Level(geom.NewVec(x, y), steep(geom.NewVec(x, y)))
	}
	// on the square and for some metres round it one plane, no steeper than a square lies
	mid := level(520, 520)
	if math.Abs(float64(mid-steep(geom.NewVec(520, 520)))) > 0.01 {
		t.Fatalf("the square's middle stands %g high, want the ground's %g", mid, 0.12*520.0)
	}
	for _, at := range [][2]float32{{500, 500}, {540, 540}, {520, 490}, {520, 552}, {490, 520}} {
		want := mid + 0.03*(at[1]-520)
		if got := level(at[0], at[1]); math.Abs(float64(got-want)) > 0.01 {
			t.Fatalf("the ground at %v stands %g high, want %g of the square's plane", at, got,
				want)
		}
	}
	// its own again far off, and never a step on the way
	if got, want := level(520, 800), steep(geom.NewVec(520, 800)); got != want {
		t.Fatalf("the ground far off the square stands %g high, want its own %g", got, want)
	}
	for y := float32(400); y < 700; y++ {
		if d := level(520, y+1) - level(520, y); d < 0 || d > 0.25 {
			t.Fatalf("the ground climbs %g in a metre at y = %g, want none steeper than 0.25", d,
				y)
		}
	}
}

func TestEstates_SquaresTheGroundCouldNotComeBetweenGentlyLieOnOnePlane(t *testing.T) {
	steep := func(at geom.Vec) float32 { return 0.2 * at.Y }
	square := func(y float32) roads.Square {
		return roads.Square{Outline: []geom.Vec{geom.NewVec(500, y), geom.NewVec(500, y+40),
			geom.NewVec(540, y+40), geom.NewVec(540, y)}}
	}
	// their middles 60 m apart: 12 m of the ground's height, 1.8 m of one square's plane
	rise := func(gap float32) float32 {
		e := site.EstatesOf(&roads.Network{Squares: []roads.Square{square(500),
			square(540 + gap)}}, nil, steep)
		lower, upper := geom.NewVec(520, 520), geom.NewVec(520, 560+gap)
		return e.Level(upper, steep(upper)) - e.Level(lower, steep(lower))
	}
	if got := rise(20); math.Abs(float64(got-0.03*60)) > 0.01 {
		t.Fatalf("two squares 20 m apart down ground 0.2 steep stand %g m apart, want 1.8", got)
	}
	if got := rise(200); math.Abs(float64(got-0.2*240)) > 0.01 {
		t.Fatalf("two squares 200 m apart stand %g m apart, want the ground's 48", got)
	}
}

func TestEstates_AJunctionByASquareLiesOnItsPlateau(t *testing.T) {
	lines := []mapfile.Feature{
		{Tags: map[string]string{"highway": "residential"}, Shape: mapfile.Line,
			Path: []geom.Vec{geom.NewVec(100, 100), geom.NewVec(240, 100),
				geom.NewVec(500, 100)}},
		{Tags: map[string]string{"highway": "residential"}, Shape: mapfile.Line,
			Path: []geom.Vec{geom.NewVec(240, 20), geom.NewVec(240, 100)}},
	}
	square := mapfile.Feature{Tags: map[string]string{"highway": "pedestrian"},
		Shape: mapfile.Area, Path: ring(250, 105, 290, 145)}
	// in the junction, farther off the square than its plane reaches of its own
	amid := geom.NewVec(236, 98)
	step := geom.NewVec(3, 0)
	for _, with := range []bool{false, true} {
		fs := lines
		if with {
			fs = append(fs, square)
		}
		n, err := roads.NewNetwork(fs, plazaTable)
		if err != nil {
			t.Fatal(err)
		}
		b := bent(site.EstatesOf(n, nil, rolling), rolling, amid, step)
		if with && b > 1e-3 {
			t.Fatalf("the ground amid a junction by a square bends %g m, want its plane", b)
		}
		if !with && b < 0.01 {
			t.Fatalf("the ground amid a junction by no square bends %g m, want its folds", b)
		}
	}
}
