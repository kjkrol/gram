package roads_test

import (
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/motion"
	"github.com/kjkrol/gram/plugins/roads"
	"github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

const laneCell = "lane"

// latticeField is a board of g, 400 by 300 m, with a street of the level's own west to east
// along y 150, its roads a network of lines
func latticeField(t *testing.T, g grid.Lattice) *field {
	t.Helper()
	return latticeFieldOf(t, g, roads.Config{
		Kind:  "street",
		Table: site.Table{Sections: map[string]mapfile.Section{"street": {Lanes: 2, Lane: 3}}},
		Cells: map[string]string{"street": laneCell},
		Roads: []mapfile.Feature{{
			Shape: mapfile.Line,
			Tags:  map[string]string{"highway": "street"},
			Path:  []geom.Vec{geom.NewVec(20, 150), geom.NewVec(380, 150)},
		}},
	})
}

// latticeFieldOf is a board of g, 400 by 300 m, with the roads cfg tells, a network of lines
func latticeFieldOf(t *testing.T, g grid.Lattice, cfg roads.Config) *field {
	t.Helper()
	f := &field{t: t, g: g}
	f.w = world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 400, Height: 300},
		Entities: world.EntitiesCfg{MaxCount: 16, MinSize: 1, MaxSize: 10},
		Heights:  true,
	})
	f.m = motion.NewPlugin(f.w)
	f.col = collision.NewPlugin(f.w, f.m)
	f.board = board.NewPlugin(f.g, &cell.MultipleOccupancy{}, f.w).
		WithMotion(f.m, cell.DefaultHiking).
		WithCollision(f.col)
	f.board.Write().Board().SetAll(cell.Kind{Pace: 0.5, Allows: cell.Land})
	f.board.Read(0).CellKinds().Define(laneCell, cell.Kind{Pace: 1, Allows: cell.Land})
	f.roads = roads.NewPlugin(f.w, f.board, cfg)
	if err := f.w.Carry(f.roads); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *field) wayAt(at geom.Vec) cell.Way {
	c, _ := f.g.CellAt(at)
	return f.board.Read(0).Board().Way(c)
}

func (f *field) walked(at geom.Vec, want bool) {
	f.t.Helper()
	w := f.wayAt(at)
	switch {
	case want && (!w.Runs() || w.Fade != 1 || w.Links == 0 || w.Kind.Pace != 1):
		f.t.Errorf("the cell at %v carries the way %+v, want a road's, faded whole", at, w)
	case !want && w.Runs():
		f.t.Errorf("the cell at %v carries a way, want none", at)
	}
}

func lattices() map[string]grid.Lattice {
	return map[string]grid.Lattice{
		"square": grid.DefaultGrids{}.Square(40, 30, 10),
		"hex":    grid.DefaultGrids{}.Hex(48, 42, 5),
	}
}

func TestLattice_TheLevelsRoadsAreWalkedAndDrawnAsBands(t *testing.T) {
	for name, g := range lattices() {
		t.Run(name, func(t *testing.T) {
			f := latticeField(t, g)
			f.start()
			f.ticks(1)
			for _, x := range []float32{30, 200, 370} {
				f.walked(geom.NewVec(x, 150), true)
			}
			f.walked(geom.NewVec(200, 60), false)
			if n := f.roads.BandWords(); n < 2*2*9 {
				t.Errorf("the street drawn in %d words, want its two lanes' triangles", n)
			}
		})
	}
}

func TestLattice_ARoadBuiltIsWalkedAtOnceAndRazedIsNoMore(t *testing.T) {
	for name, g := range lattices() {
		t.Run(name, func(t *testing.T) {
			f := latticeField(t, g)
			f.start()
			f.ticks(1)
			words := f.roads.BandWords()
			passage := f.board.Read(0).Board().Passage()
			f.give(roads.Mark{At: geom.NewVec(200, 40)})
			f.give(roads.Mark{At: geom.NewVec(200, 151)})
			e, _, ok := f.roads.Read(0).Estimate(1)
			if !ok || len(e.Line) != 2 || e.Line[1] != geom.NewVec(200, 150) {
				t.Fatalf("the road planned %v, want one onto the street's line", e)
			}
			f.give(roads.Done{})
			f.give(roads.Build{})
			f.ticks(2)
			f.walked(geom.NewVec(200, 90), true)
			f.walked(geom.NewVec(200, 150), true)
			if f.board.Read(0).Board().Passage() == passage {
				t.Error("the board's passage stands as it was, want it told of the road")
			}
			if f.roads.BandWords() <= words {
				t.Error("the road built is drawn in no more triangles than before it")
			}

			loaded := latticeField(t, g)
			loaded.start()
			loaded.load(f)
			loaded.ticks(1)
			loaded.walked(geom.NewVec(200, 90), true)

			f.give(roads.Raze{At: geom.NewVec(200, 90), Pick: true})
			f.give(roads.Build{})
			f.ticks(2)
			f.walked(geom.NewVec(200, 90), false)
			f.walked(geom.NewVec(200, 150), true)
			f.walked(geom.NewVec(60, 150), true)
		})
	}
}

func TestLattice_ABoardWithNoTableLaysRoadsCellByCell(t *testing.T) {
	f := newField(t, roads.Config{})
	f.start()
	f.give(roads.Mark{At: f.at(1, 2)})
	f.give(roads.Mark{At: f.at(3, 2)})
	if e, _, ok := f.roads.Read(0).Estimate(1); !ok || e.Line != nil || len(e.Cells) == 0 {
		t.Fatalf("the road planned %v, want one of cells", e)
	}
}

func (f *field) lyingAt(at geom.Vec) []string {
	var kinds []string
	outlines := f.board.Read(0).World().Read(0).Outlines()
	outlines.At(at, uint8(cell.OnGround), func(l outline.Laid) bool {
		kinds = append(kinds, outlines.Name(l.Kind))
		return true
	})
	return kinds
}

func TestLattice_TheRoadsLieByTheirOutlinesAndAPlanTellsWhatItWouldLieOver(t *testing.T) {
	f := latticeField(t, grid.DefaultGrids{}.Square(40, 30, 10))
	outlines := f.board.Read(0).World().Write().Outlines()
	outlines.Kind("house")
	outlines.Lay(outline.Outline{Kind: outlines.Named("house"), Ring: []geom.Vec{
		geom.NewVec(190, 80), geom.NewVec(210, 80), geom.NewVec(210, 100),
		geom.NewVec(190, 100)}})
	f.start()
	f.ticks(1)
	if got := f.lyingAt(geom.NewVec(120, 151)); len(got) != 1 || got[0] != roads.Outline {
		t.Fatalf("on the street lies %v, want the road's outline", got)
	}
	f.give(roads.Mark{At: geom.NewVec(300, 40)})
	f.give(roads.Mark{At: geom.NewVec(300, 151)})
	f.give(roads.Done{})
	f.give(roads.Build{})
	f.ticks(2)
	if got := f.lyingAt(geom.NewVec(301, 90)); len(got) != 1 || got[0] != roads.Outline {
		t.Errorf("on the road built lies %v, want its outline", got)
	}
	f.give(roads.Raze{At: geom.NewVec(300, 90), Pick: true})
	f.give(roads.Build{})
	f.ticks(2)
	if got := f.lyingAt(geom.NewVec(301, 90)); len(got) != 0 {
		t.Errorf("where the road was razed lies %v, want nothing", got)
		f.give(roads.Mark{At: geom.NewVec(200, 40)})
		f.give(roads.Mark{At: geom.NewVec(200, 151)})
		e, _, ok := f.roads.Read(0).Estimate(1)
		if !ok || len(e.Over) != 1 || e.Over[0] != "house" {
			t.Fatalf("the road planned through the house would lie over %v, want the house", e.Over)
		}
		if !roads.Over("house").Holds(roads.Estimated{Estimate: e}) ||
			roads.Over("wood").Holds(roads.Estimated{Estimate: e}) {
			t.Error("the word over tells the plan wrongly")
		}
	}
}

// walksFile is a street with pavements and what is walked beside it: a footway north off its
// pavement, a crossing, a square north of it and a car park south
const walksFile = `
sections:
  street: {lanes: 2, lane: 3, walk: 2, kerb: 0.12}
  footway: {lane: 2}
  pedestrian: {lanes: 1, lane: 5}
  parking: {}
  crossing: {lanes: 1, lane: 4}
roads:
  - highway: street
    path: [[20, 150], [380, 150]]
  - highway: footway
    tags: {footway: sidewalk}
    path: [[60, 145], [60, 60]]
  - highway: footway
    tags: {footway: crossing}
    path: [[190, 143], [190, 157]]
squares:
  - [[200, 105], [260, 105], [260, 145], [200, 145]]
parks:
  - [[100, 155], [160, 155], [160, 195], [100, 195]]
`

// walkPaces is the pace of the kind of cell each section walked is walked as
var walkPaces = map[string]float64{"footway": 0.9, "pedestrian": 0.85, "parking": 0.7,
	"crossing": 0.8}

// walksField is latticeFieldOf with the table of walksFile and its roads, a kind of cell for
// each section walked, the tool laying every kind
func walksField(t *testing.T, g grid.Lattice, table site.Table,
	lines []mapfile.Feature) *field {
	t.Helper()
	cells := map[string]string{"street": laneCell}
	for section := range walkPaces {
		cells[section] = section
	}
	f := latticeFieldOf(t, g, roads.Config{Kind: "street", Table: table, Roads: lines,
		Cells: cells, Kinds: []string{"street", site.AsFootway, site.AsSquare,
			site.AsParking, site.AsCrossing}})
	for section, pace := range walkPaces {
		f.board.Read(0).CellKinds().Define(section, cell.Kind{Pace: pace, Allows: cell.Land})
	}
	return f
}

// paced reports the pace of the way the cell at a place carries, 0 for none
func (f *field) paced(at geom.Vec) float64 {
	w := f.wayAt(at)
	if !w.Runs() {
		return 0
	}
	return w.Kind.Pace
}

// TestLattice_WhatIsWalkedBesideTheRoadsLiesInCellsOfItsKindAndIsDrawn holds a footway, a
// square, a car park and a crossing of a level's file over a lattice: the cells under each a
// way of the kind its section names, a crossing's the road's cells across, all drawn.
func TestLattice_WhatIsWalkedBesideTheRoadsLiesInCellsOfItsKindAndIsDrawn(t *testing.T) {
	table, lines, err := roads.Lines(fstest.MapFS{"roads.yaml": {Data: []byte(walksFile)}},
		"roads.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for name, g := range lattices() {
		t.Run(name, func(t *testing.T) {
			f := walksField(t, g, table, lines)
			f.start()
			f.ticks(1)
			for _, c := range []struct {
				what string
				at   geom.Vec
				pace float64
			}{
				{"the street", geom.NewVec(300, 150), 1},
				{"the footway", geom.NewVec(60, 100), 0.9},
				{"the square", geom.NewVec(230, 125), 0.85},
				{"the car park", geom.NewVec(130, 175), 0.7},
				{"the crossing", geom.NewVec(190, 150), 0.8},
			} {
				if w := f.wayAt(c.at); !w.Runs() || w.Fade != 1 || w.Kind.Pace != c.pace {
					t.Errorf("%s at %v is walked as %+v, want a way of pace %g faded whole",
						c.what, c.at, w, c.pace)
				}
			}
			if w := f.wayAt(geom.NewVec(230, 125)); w.Links == 0 {
				t.Error("a cell amid the square runs on to none of its neighbours")
			}
			f.walked(geom.NewVec(300, 60), false)
			bare := walksField(t, g, table, lines[:1])
			bare.start()
			bare.ticks(1)
			// the footway's band, the square's and the car park's ground, the bays' lines and
			// the crossing's stripes
			if n, street := f.roads.BandWords(), bare.roads.BandWords(); n < street+9*40 {
				t.Errorf("drawn in %d words, the street alone in %d", n, street)
			}
		})
	}
}

// TestLattice_WhatIsWalkedIsBuiltWithTheToolAndRazed lays a square and a car park by their
// corners, a footway by its ends and a crossing by one point with the tool, and razes each:
// its cells walked as its kind at once and as before it once razed, a square over the street
// refused.
func TestLattice_WhatIsWalkedIsBuiltWithTheToolAndRazed(t *testing.T) {
	table, lines, err := roads.Lines(fstest.MapFS{"roads.yaml": {Data: []byte(walksFile)}},
		"roads.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for name, g := range lattices() {
		t.Run(name, func(t *testing.T) {
			f := walksField(t, g, table, lines[:1])
			f.start()
			f.ticks(1)
			lay := func(kind string, done bool, marks ...geom.Vec) site.Estimate {
				t.Helper()
				f.give(roads.Kind{Name: kind})
				for _, at := range marks {
					f.give(roads.Mark{At: at})
				}
				if done {
					f.give(roads.Done{})
				}
				e, _, ok := f.roads.Read(0).Estimate(1)
				if ask, _, reason := f.roads.Says(); !ok || ask == "" {
					t.Fatalf("the %s is not asked about: %q", kind, reason)
				}
				f.give(roads.Build{})
				f.ticks(2)
				return e
			}
			// corners near the street's pavement lie on its edge, y 145 and 155
			e := lay(site.AsSquare, true, geom.NewVec(200, 105), geom.NewVec(260, 105),
				geom.NewVec(260, 144), geom.NewVec(200, 144))
			if e.Area != 60*40 || len(e.Line) != 4 || e.Line[2] != geom.NewVec(260, 145) {
				t.Errorf("the square planned covers %g m² round %v", e.Area, e.Line)
			}
			lay(site.AsParking, true, geom.NewVec(100, 156), geom.NewVec(160, 156),
				geom.NewVec(160, 195), geom.NewVec(100, 195))
			if e := lay(site.AsFootway, true, geom.NewVec(60, 144),
				geom.NewVec(60, 60)); e.Line[0] != geom.NewVec(60, 145) {
				t.Errorf("the footway planned runs %v, want it off the pavement's edge", e.Line)
			}
			if e := lay(site.AsCrossing, false, geom.NewVec(190, 151)); len(e.Line) != 2 ||
				e.Line[0].X != 190 || e.Line[1].X != 190 {
				t.Errorf("the crossing planned lies along %v, want it across the street",
					e.Line)
			}
			places := []struct {
				what string
				at   geom.Vec
				pace float64
				left float64
			}{
				{"the square", geom.NewVec(230, 125), 0.85, 0},
				{"the car park", geom.NewVec(130, 175), 0.7, 0},
				{"the footway", geom.NewVec(60, 100), 0.9, 0},
				{"the crossing", geom.NewVec(190, 150), 0.8, 1},
			}
			for _, c := range places {
				if got := f.paced(c.at); got != c.pace {
					t.Errorf("%s built is walked at the pace %g at %v, want %g", c.what, got,
						c.at, c.pace)
				}
			}
			f.give(roads.Kind{Name: site.AsSquare})
			for _, at := range []geom.Vec{geom.NewVec(300, 120), geom.NewVec(340, 120),
				geom.NewVec(340, 180), geom.NewVec(300, 180)} {
				f.give(roads.Mark{At: at})
			}
			f.give(roads.Done{})
			if ask, _, reason := f.roads.Says(); ask != "" ||
				reason != "the square lies over the street" {
				t.Errorf("a square over the street is asked about %q, refused %q", ask, reason)
			}
			f.give(roads.Cancel{})
			for _, c := range places {
				f.give(roads.Raze{At: c.at, Pick: true})
				if e, _, ok := f.roads.Read(0).Estimate(1); !ok || !e.Razes {
					t.Fatalf("%s is not asked about to raze", c.what)
				}
				f.give(roads.Build{})
				f.ticks(2)
				if got := f.paced(c.at); got != c.left {
					t.Errorf("%s razed leaves the pace %g at %v, want %g", c.what, got, c.at,
						c.left)
				}
			}
			f.walked(geom.NewVec(300, 150), true)
		})
	}
}
