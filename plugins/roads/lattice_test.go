package roads_test

import (
	"testing"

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
	f.roads = roads.NewPlugin(f.w, f.board, roads.Config{
		Kind:  "street",
		Table: site.Table{Sections: map[string]mapfile.Section{"street": {Lanes: 2, Lane: 3}}},
		Cells: map[string]string{"street": laneCell},
		Roads: []mapfile.Feature{{
			Shape: mapfile.Line,
			Tags:  map[string]string{"highway": "street"},
			Path:  []geom.Vec{geom.NewVec(20, 150), geom.NewVec(380, 150)},
		}},
	})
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
