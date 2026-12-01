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

// footTable is the tests' table with a section for footways and for tracks
var footTable = func() roads.Table {
	t := table
	t.Sections = maps.Clone(table.Sections)
	t.Sections["footway"] = mapfile.Section{Lane: 2, Kerb: 0.12, Verge: 0.5}
	t.Sections["track"] = mapfile.Section{Lanes: 1, Lane: 2.5, Verge: 0.5}
	return t
}()

// footBoard lays a network of features under footTable and puts the board's points into a
// plane of their own
func footBoard(t *testing.T, fs ...mapfile.Feature) (*roads.Network, *site.Board, laid) {
	t.Helper()
	n, err := roads.NewNetwork(fs, footTable)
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

func walkLine(xy ...float32) mapfile.Feature {
	return line{"footway", map[string]string{"footway": "sidewalk"}, vecs(xy...)}.feature()
}

func vecs(xy ...float32) []geom.Vec {
	var out []geom.Vec
	for i := 0; i+1 < len(xy); i += 2 {
		out = append(out, geom.NewVec(xy[i], xy[i+1]))
	}
	return out
}

func TestAFootwayBesideItsStreetIsACellAlongItsLineAndTheLandBetweenOneGreenStrip(t *testing.T) {
	// the street's kerb 3 m north of its line, the footway's inner edge 4 m past it
	_, b, p := footBoard(t, line{"residential", map[string]string{"sidewalk": "separate"},
		vecs(0, 100, 300, 100)}.feature(), walkLine(0, 92, 300, 92))
	greens := map[site.Cell]bool{}
	for x := float32(40); x <= 260; x += 20 {
		for _, s := range []struct {
			y    float32
			kind site.Kind
		}{{97.2, site.Lane}, {96.8, site.Green}, {94, site.Green}, {93.2, site.Green},
			{92.8, site.Footway}, {91.2, site.Footway}, {90.8, site.Verge}} {
			c, ok := cellAt(b, p, geom.NewVec(x, s.y))
			if !ok || c.Kind != s.kind {
				t.Errorf("at %g,%g a %v's cell, want a %v's", x, s.y, c.Kind, s.kind)
			}
			if c.Kind == site.Green {
				greens[c] = true
			}
		}
	}
	if len(greens) != 1 || b.Report.Pieces[site.Green] != 0 {
		t.Errorf("the land between is %d green strips, %d of them in pieces", len(greens),
			b.Report.Pieces[site.Green])
	}
}

func TestAFootwaysEndOnAKerbMeetsTheCarriagewayAcrossItsWidth(t *testing.T) {
	n, b, p := footBoard(t, line{"residential", map[string]string{"sidewalk": "no"},
		vecs(0, 100, 300, 100)}.feature(), walkLine(150, 60, 150, 100))
	if len(n.Footways) != 1 || n.Footways[0].Ends[1].Meets != roads.OnKerb {
		t.Fatalf("footways %+v", n.Footways)
	}
	// the footway's end on the kerb at y 97: its cell till the kerb, the lane's past it
	for x := float32(149.2); x <= 150.81; x += 0.4 {
		before, _ := cellAt(b, p, geom.NewVec(x, 96.9))
		after, _ := cellAt(b, p, geom.NewVec(x, 97.1))
		if before.Kind != site.Footway || after.Kind != site.Lane {
			t.Errorf("across the end at %g: a %v's cell then a %v's", x, before.Kind,
				after.Kind)
		}
	}
}

func TestOfFootwaysMeetingTheBranchEndsOnTheEdgeOfTheOneThroughCutThere(t *testing.T) {
	_, b, p := footBoard(t, walkLine(0, 50, 100, 50), walkLine(100, 50, 200, 50),
		walkLine(100, 50, 100, 0))
	west, _ := cellAt(b, p, geom.NewVec(99.5, 50))
	east, _ := cellAt(b, p, geom.NewVec(100.5, 50))
	if west.Kind != site.Footway || east.Kind != site.Footway || west == east {
		t.Fatalf("the one through either side of the branch: %+v and %+v", west, east)
	}
	for x := float32(99.2); x <= 100.81; x += 0.4 {
		branch, _ := cellAt(b, p, geom.NewVec(x, 48.9))
		edge, _ := cellAt(b, p, geom.NewVec(x, 49.1))
		if branch.Kind != site.Footway || edge != west && edge != east || branch == edge {
			t.Errorf("across the branch's end at %g: %+v then %+v", x, branch, edge)
		}
	}
}

func TestATracksWayIsACellOfItsOwnKind(t *testing.T) {
	_, b, p := footBoard(t, line{"track", nil, vecs(0, 100, 300, 100)}.feature())
	c, ok := cellAt(b, p, geom.NewVec(150, 100))
	if !ok || c.Kind != site.Track {
		t.Errorf("a track's middle is a %v's cell", c.Kind)
	}
}

func TestAGreenStripGoesOnAlongTheFootwayItFacesWhereItsStreetChanges(t *testing.T) {
	// a street of two lanes goes on as one of three, a footway beside it all along
	_, b, p := footBoard(t,
		line{"residential", map[string]string{"sidewalk": "separate"},
			vecs(0, 100, 150, 100)}.feature(),
		line{"residential", map[string]string{"sidewalk": "separate", "lanes": "3"},
			vecs(150, 100, 300, 100)}.feature(),
		walkLine(10, 92, 290, 92))
	before, _ := cellAt(b, p, geom.NewVec(100, 95))
	after, _ := cellAt(b, p, geom.NewVec(200, 94))
	if before.Kind != site.Green || before != after {
		t.Errorf("the land between the footway and the kerb: %+v, past the change %+v",
			before, after)
	}
}

func TestAGreenStripGoesOnWhereTheFootwayItFacesChanges(t *testing.T) {
	// beside a street a footway goes on as one of another width
	wide := line{"footway", map[string]string{"footway": "sidewalk", "width": "3"},
		vecs(150, 91.5, 290, 91.5)}.feature()
	_, b, p := footBoard(t,
		line{"residential", map[string]string{"sidewalk": "separate"},
			vecs(0, 100, 300, 100)}.feature(),
		walkLine(10, 92, 150, 92), wide)
	before, _ := cellAt(b, p, geom.NewVec(100, 95))
	after, _ := cellAt(b, p, geom.NewVec(200, 95))
	if before.Kind != site.Green || before != after {
		t.Errorf("the land between the footways and the kerb: %+v, past the change %+v",
			before, after)
	}
}

func TestAStreetsLanesHoldWhereAFootwaysEndMeetsItsPavement(t *testing.T) {
	// a footway comes square to a street and ends on its pavement, the street's own points
	// standing far apart
	n, b, p := footBoard(t, line{"residential", nil, vecs(0, 100, 300, 100)}.feature(),
		walkLine(150, 140, 150, 104))
	if len(n.Footways) != 1 || n.Footways[0].Ends[1].Meets != roads.OnKerb {
		t.Fatalf("footways %+v", n.Footways)
	}
	strips := map[float32]int{}
	for x := float32(140); x <= 160; x += 0.25 {
		for _, y := range []float32{98.5, 101.5} {
			c, _ := cellAt(b, p, geom.NewVec(x, y))
			if c.Kind != site.Lane {
				t.Errorf("on the lane's line at %g, %g a %v's cell", x, y, c.Kind)
				continue
			}
			if s, ok := strips[y]; ok && s != c.Strip {
				t.Errorf("on the lane's line at %g, %g the lane %d's cell, not %d's", x, y,
					c.Strip, s)
			}
			strips[y] = c.Strip
		}
	}
}

func TestAGreenStripGoesOnAlongTheFootwayItFacesOnTheStreetsLeft(t *testing.T) {
	// as before, the footway on the street's other side
	_, b, p := footBoard(t,
		line{"residential", map[string]string{"sidewalk": "separate"},
			vecs(0, 100, 150, 100)}.feature(),
		line{"residential", map[string]string{"sidewalk": "separate", "lanes": "3"},
			vecs(150, 100, 300, 100)}.feature(),
		walkLine(10, 108, 290, 108))
	before, _ := cellAt(b, p, geom.NewVec(100, 105))
	after, _ := cellAt(b, p, geom.NewVec(200, 106))
	if before.Kind != site.Green || before != after {
		t.Errorf("the land between the footway and the kerb: %+v, past the change %+v",
			before, after)
	}
}

func TestATrackToldPlainlyIsOfItsOwnKind(t *testing.T) {
	_, b, _ := footBoard(t, line{"track", nil, vecs(0, 100, 300, 100)}.feature())
	tracks := 0
	for _, p := range b.Plain {
		switch p.Kind {
		case site.Track:
			tracks++
		case site.Lane:
			t.Fatalf("a track told plainly as a lane at %v", p.At)
		}
	}
	if tracks == 0 {
		t.Error("no point of a track told plainly")
	}
}
