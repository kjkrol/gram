package site_test

import (
	"maps"
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// footTable is the tests' table with a section for footways, and the kinds of a service road and a
// track a game tells apart
var footTable = func() site.Table {
	t := table
	t.Sections = maps.Clone(table.Sections)
	t.Sections["footway"] = mapfile.Section{Lane: 2, Kerb: 0.12, Verge: 0.5}
	t.Sections["service/driveway"] = mapfile.Section{Lanes: 1, Lane: 2.5, Verge: 0.5}
	t.Sections["track/grade1"] = mapfile.Section{Lanes: 1, Lane: 3, Verge: 1}
	return t
}()

// pavement is a pavement the map draws as a line of its own through places
func pavement(id string, xy ...float32) mapfile.Feature {
	return line(id, map[string]string{"highway": "footway", "footway": "sidewalk"}, xy...)
}

func walked(t *testing.T, features ...mapfile.Feature) *site.Network {
	t.Helper()
	n, err := site.NewNetwork(features, footTable)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// footOff is how far a place lies from a path
func footOff(path []geom.Vec, p geom.Vec) float64 {
	_, off := along(path, p)
	return math.Abs(off)
}

func TestFootways_APavementBesideItsStreetIsLaidAlongItsLineTheLandBetweenGreen(t *testing.T) {
	// the street's kerb 3 m north of its line, the pavement's inner edge 4 m past it
	n := walked(t, line("street", map[string]string{"sidewalk": "separate"}, 0, 100, 300, 100),
		pavement("walk", 0, 92, 300, 92))
	if len(n.Footways) != 1 {
		t.Fatalf("%d footways, want the pavement's one", len(n.Footways))
	}
	f := n.Footways[0]
	if f.Length < 290 || f.Across.Half() != 1 {
		t.Errorf("a footway of %.1f m, %g wide", f.Length, 2*f.Across.Half())
	}
	for _, p := range f.Path {
		if math.Abs(float64(p.Y)-92) > 0.05 {
			t.Errorf("the footway strays off the map's line at %v", p)
		}
	}
	// the street's side facing it keeps no pavement and sees the footway across green land
	green := 0
	for _, r := range n.Reaches {
		for _, fc := range r.Across {
			if fc.Footway == 0 && math.Abs(float64(fc.Width)-4) < 0.1 {
				green++
			}
		}
	}
	if green < 400 {
		t.Errorf("the street's kerb faces the footway across 4 m at %d places", green)
	}
	for _, s := range n.Stretches {
		if s.Across.Walk(-1) != 0 || s.Across.Walk(1) != 0 {
			t.Errorf("a street drawn apart keeps a pavement by its kerb: %+v", s.Across.Strips)
		}
	}
}

func TestFootways_APavementOnTheKerbIsTheStreetsOwnAndNoneIsLaidTwice(t *testing.T) {
	// the pavement's inner edge half a metre past the kerb: nearer than the least land
	n := walked(t, line("street", map[string]string{"sidewalk": "separate"}, 0, 100, 300, 100),
		pavement("walk", 0, 95.5, 300, 95.5))
	if len(n.Footways) != 0 {
		t.Errorf("%d footways laid of a pavement lying on the kerb", len(n.Footways))
	}
	if n.Walked.Kerbside < 290 || len(n.Stretches) != 1 {
		t.Errorf("of %.1f m %.1f stood for by the kerb, %d stretches", n.Walked.Length,
			n.Walked.Kerbside, len(n.Stretches))
	}
	// the map's north is the world's south: the pavement lies on the street's right as the
	// world lies, its left as the map is read
	if a := n.Stretches[0].Across; a.Walk(-1) != 2 || a.Walk(1) != 0 {
		t.Errorf("the street's pavements by the kerb: %+v", a.Strips)
	}
}

func TestFootways_ASideDrawnApartWithNoLineKeepsNoPavement(t *testing.T) {
	n := walked(t, line("street", map[string]string{"sidewalk:left": "separate"}, 0, 100,
		300, 100))
	a := n.Stretches[0].Across
	if a.Walk(-1) != 0 || a.Walk(1) != 2 {
		t.Errorf("a side tagged separate with no line: pavements %+v", a.Strips)
	}
}

func TestFootways_ALineEndsOnTheKerbOfTheStreetItMeets(t *testing.T) {
	// a pavement coming down to the street square to it, shares its point
	n := walked(t, line("street", map[string]string{"sidewalk": "no"}, 0, 100, 300, 100),
		pavement("walk", 150, 60, 150, 100))
	if len(n.Footways) != 1 {
		t.Fatalf("%d footways", len(n.Footways))
	}
	f := n.Footways[0]
	end := f.Ends[1]
	at := f.Path[len(f.Path)-1]
	if end.Meets != site.OnKerb || end.Stretch != 0 || math.Abs(float64(at.Y)-97) > 0.02 {
		t.Errorf("the footway's end %+v at %v, want on the kerb at y 97", end, at)
	}
	if f.Ends[0].Meets != site.Loose {
		t.Errorf("its other end meets %v", f.Ends[0].Meets)
	}
}

func TestFootways_TwoLinesAlikeMeetingAreOneTwoOfAnotherWidthEndOnEachOther(t *testing.T) {
	n := walked(t, pavement("a", 0, 50, 100, 50), pavement("b", 100, 50, 100, 150))
	if len(n.Footways) != 1 || n.Footways[0].Length < 195 {
		t.Fatalf("%d footways of two alike meeting at a corner", len(n.Footways))
	}
	wide := pavement("b", 100, 50, 100, 150)
	wide.Tags["width"] = "3"
	n = walked(t, pavement("a", 0, 50, 100, 50), wide)
	if len(n.Footways) != 2 {
		t.Fatalf("%d footways of two widths", len(n.Footways))
	}
	for k, f := range n.Footways {
		met := 0
		for _, e := range f.Ends {
			if e.Meets == site.OnFootway && e.Footway == 1-k {
				met++
			}
		}
		if met != 1 {
			t.Errorf("footway %d's ends %+v, want one on the other", k, f.Ends)
		}
	}
}

func TestFootways_OfThreeMeetingOneRunsThroughAndTheThirdEndsOnItsEdge(t *testing.T) {
	n := walked(t, pavement("west", 0, 50, 100, 50), pavement("east", 100, 50, 200, 50),
		pavement("north", 100, 50, 100, 0))
	if len(n.Footways) != 2 {
		t.Fatalf("%d footways, want the line through and the branch", len(n.Footways))
	}
	var through, branch site.Footway
	for _, f := range n.Footways {
		if f.Length > 190 {
			through = f
		} else {
			branch = f
		}
	}
	if through.Length == 0 || branch.Length == 0 {
		t.Fatalf("footways of %.1f and %.1f m", n.Footways[0].Length, n.Footways[1].Length)
	}
	e := 0
	if footOff(through.Path, branch.Path[0]) > footOff(through.Path, branch.Path[1]) {
		e = len(branch.Path) - 1
	}
	if d := footOff(through.Path, branch.Path[e]); math.Abs(d-1) > 0.02 {
		t.Errorf("the branch ends %.3f m from the line through, want on its edge, 1 m", d)
	}
	ends := branch.Ends[0]
	if e > 0 {
		ends = branch.Ends[1]
	}
	if ends.Meets != site.OnFootway {
		t.Errorf("the branch's end meets %v", ends.Meets)
	}
}

func TestFootways_ADrivewayEntersAStreetAtAPlainJunctionNarrowAndBare(t *testing.T) {
	n := walked(t, line("street", nil, 0, 100, 150, 100, 300, 100),
		line("drive", map[string]string{"highway": "service", "service": "driveway"}, 150,
			100, 150, 160))
	if len(n.Junctions) != 1 || len(n.Junctions[0].Arms) != 3 ||
		n.Junctions[0].Refused != "" {
		t.Fatalf("%d junctions", len(n.Junctions))
	}
	for _, s := range n.Stretches {
		if s.Highway != "service" {
			continue
		}
		if got := across(s.Across); got != "v0.5 =2.5 v0.5" {
			t.Errorf("a driveway across: %s", got)
		}
	}
}

func TestFootways_ATrackIsItsOwnWayAsWideAsItsGradeSays(t *testing.T) {
	for _, c := range []struct {
		grade, want string
	}{{"grade1", "v1 t3 v1"}, {"grade3", "v1 t2.5 v1"}} {
		a, err := footTable.Across("track", map[string]string{"tracktype": c.grade})
		if err != nil {
			t.Fatal(err)
		}
		if got := across(a); got != c.want {
			t.Errorf("a track of %s: %s, want %s", c.grade, got, c.want)
		}
	}
}

func TestFootways_ALineEndingAtAnothersBendEndsOnIt(t *testing.T) {
	// the bend a third line ends at stays a corner: smoothed, it would leave that end loose
	n := walked(t, pavement("through", 0, 50, 100, 50, 20, 90),
		pavement("branch", 100, 50, 170, 50))
	if len(n.Footways) != 2 {
		t.Fatalf("%d footways of a line and one ending at its bend", len(n.Footways))
	}
	met := 0
	for _, f := range n.Footways {
		for e, end := range f.Ends {
			at := f.Path[(len(f.Path)-1)*e]
			near := math.Hypot(float64(at.X-100), float64(at.Y-50)) < 3
			if near && end.Meets == site.OnFootway {
				met++
			}
			if near && end.Meets != site.OnFootway {
				t.Errorf("an end by the bend, at %v, meets %v", at, end.Meets)
			}
		}
	}
	if met != 1 {
		t.Errorf("%d ends on a footway at the bend, want the branch's one", met)
	}
}

func TestCrossings_OneAcrossTwoLanesIsTooDearForCellsALaneAndLaidWhereRoadsAreBands(
	t *testing.T) {
	table := footTable
	table.Sections = maps.Clone(footTable.Sections)
	table.Sections["crossing"] = mapfile.Section{Lane: 4}
	features := []mapfile.Feature{line("street", nil, 0, 100, 300, 100),
		line("across", map[string]string{"highway": "footway", "footway": "crossing"}, 150, 90,
			150, 110)}
	n, err := site.NewNetwork(features, table)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Crossings) != 0 || n.Crossed.Dear != 1 {
		t.Fatalf("a crossing cutting two lanes' cells: laid %d, too dear %d", len(n.Crossings),
			n.Crossed.Dear)
	}
	table.Banded = true
	if n, err = site.NewNetwork(features, table); err != nil {
		t.Fatal(err)
	}
	if len(n.Crossings) != 1 || n.Crossed.Dear != 0 {
		t.Fatalf("where roads are bands: laid %d, too dear %d", len(n.Crossings),
			n.Crossed.Dear)
	}
	if c := n.Crossings[0]; c.From != 148 || c.To != 152 ||
		c.Sides != [2]site.CrossSide{site.ToPavement, site.ToPavement} {
		t.Fatalf("the crossing %+v, want 4 m at x 150 between two pavements", c)
	}
}

func TestCrossings_OneLedToAnotherRoadsKerbWithNoCrossingThereIsNone(t *testing.T) {
	table := footTable
	table.Sections = maps.Clone(footTable.Sections)
	table.Sections["crossing"] = mapfile.Section{Lane: 4}
	table.Banded = true
	cross := map[string]string{"highway": "footway", "footway": "crossing"}
	// two streets a strip of land apart, each with a pavement on its outer side alone
	features := []mapfile.Feature{
		line("north", map[string]string{"sidewalk": "left"}, 0, 100, 300, 100),
		line("south", map[string]string{"sidewalk": "right"}, 0, 110, 300, 110),
		line("west", map[string]string{"sidewalk": "no"}, 0, 100, 0, 110),
		line("east", map[string]string{"sidewalk": "no"}, 300, 100, 300, 110),
		line("over north", cross, 150, 95, 150, 105)}
	n, err := site.NewNetwork(features, table)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Crossings) != 0 || n.Crossed.Idle != [2]int{1, 0} {
		t.Fatalf("a crossing onto the strip alone: laid %d, idle %v", len(n.Crossings),
			n.Crossed.Idle)
	}
	features = append(features, line("over south", cross, 150, 105, 150, 115))
	if n, err = site.NewNetwork(features, table); err != nil {
		t.Fatal(err)
	}
	if len(n.Crossings) != 2 {
		t.Fatalf("a crossing over either street: laid %d, idle %v", len(n.Crossings),
			n.Crossed.Idle)
	}
	for ci, c := range n.Crossings {
		refuges := 0
		for k, s := range c.Sides {
			if s == site.ToRefuge && c.Across[k] == 1-ci {
				refuges++
			}
		}
		if refuges != 1 {
			t.Errorf("the crossing %+v, want a refuge to the other's on one side", c)
		}
	}
}
