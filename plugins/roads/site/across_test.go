package site_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// table is a level's numbers for the tests' highways, a game's
var table = site.Table{
	Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5},
		"trunk":       {Lanes: 2, Lane: 3.5, Walk: 2, Verge: 1, Sidewalk: "no"},
		"service":     {Lanes: 1, Lane: 3, Walk: 2, Verge: 1, Sidewalk: "no"},
		"track":       {Lanes: 1, Lane: 2.5, Verge: 1},
		"pedestrian":  {Lanes: 1, Lane: 4, Verge: 1.5},
	},
	Corner: 5,
}

// across tells a cross-section's strips from right to left as the world lies: a lane by the
// way its traffic runs (> along the path, < against it, = both), a pavement, a verge, each
// with its width
func across(a site.Across) string {
	var out []string
	for _, s := range a.Strips {
		switch s.Kind {
		case site.Lane:
			out = append(out, fmt.Sprintf("%c%g", "><="[s.Way], s.Width))
		case site.Pavement:
			out = append(out, fmt.Sprintf("p%g", s.Width))
		case site.Pedestrian:
			out = append(out, fmt.Sprintf("w%g", s.Width))
		case site.Track:
			out = append(out, fmt.Sprintf("t%g", s.Width))
		case site.Walkway:
			out = append(out, fmt.Sprintf("f%g", s.Width))
		default:
			out = append(out, fmt.Sprintf("v%g", s.Width))
		}
	}
	return strings.Join(out, " ")
}

func TestAcross_ReadsTheLanesWidthsWaysAndPavementsOfTheTags(t *testing.T) {
	for _, c := range []struct {
		name, highway string
		tags          map[string]string
		want          string
	}{
		{"the highway's own", "residential", nil, "v1.5 p2 <3 >3 p2 v1.5"},
		{"one way, half the lanes", "residential", map[string]string{"oneway": "yes"},
			"v1.5 p2 >3 p2 v1.5"},
		{"one way against the line", "residential",
			map[string]string{"oneway": "-1", "lanes": "2"}, "v1.5 p2 <3 <3 p2 v1.5"},
		{"a lane shared both ways", "residential", map[string]string{"lanes": "1"},
			"v1.5 p2 =3 p2 v1.5"},
		{"an odd lane in the middle shared", "residential", map[string]string{"lanes": "3"},
			"v1.5 p2 <3 =3 >3 p2 v1.5"},
		{"as wide as its width says", "residential",
			map[string]string{"width": "5 m", "lanes": "2"}, "v1.5 p2 <2.5 >2.5 p2 v1.5"},
		{"a width guessed", "residential", map[string]string{"est_width": "8"},
			"v1.5 p2 <4 >4 p2 v1.5"},
		{"a width past belief ignored", "residential", map[string]string{"width": "90"},
			"v1.5 p2 <3 >3 p2 v1.5"},
		{"no pavements", "residential", map[string]string{"sidewalk": "no"},
			"v1.5 <3 >3 v1.5"},
		{"drawn as lines of their own", "residential", map[string]string{"sidewalk": "separate"},
			"v1.5 <3 >3 v1.5"},
		// the map's left is the world's right, its first strips
		{"the map's left alone", "residential", map[string]string{"sidewalk": "left"},
			"v1.5 p2 <3 >3 v1.5"},
		{"each side's own key", "residential",
			map[string]string{"sidewalk:both": "no", "sidewalk:right": "yes"},
			"v1.5 <3 >3 p2 v1.5"},
		{"a highway without pavements given one", "trunk", map[string]string{"sidewalk": "both"},
			"v1 p2 <3.5 >3.5 p2 v1"},
		{"a ring one way, no pavement of its highway", "residential",
			map[string]string{"junction": "roundabout"}, "v1.5 >3 v1.5"},
		{"a highway with no walk has none", "track", map[string]string{"sidewalk": "both"},
			"v1 t2.5 v1"},
		{"a pedestrian street one strip as wide as its lanes", "pedestrian",
			map[string]string{"sidewalk": "both"}, "v1.5 w4 v1.5"},
		{"a pedestrian street as wide as its width says", "pedestrian",
			map[string]string{"width": "7"}, "v1.5 w7 v1.5"},
	} {
		a, err := table.Across(c.highway, c.tags)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if got := across(a); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAcross_LaysItsStripsSideBySideAboutTheCarriageway(t *testing.T) {
	a, err := table.Across("residential", map[string]string{"lanes": "3", "sidewalk": "right"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Half() != 4.5 || a.Lanes() != 3 || a.Paved(-1) || !a.Paved(1) {
		t.Errorf("half %g, %d lanes, paved right %v left %v: want 4.5, 3, the left alone",
			a.Half(), a.Lanes(), a.Paved(-1), a.Paved(1))
	}
	edge := -a.Half() - 1.5
	for _, s := range a.Strips {
		if lo := s.Offset - s.Width/2; lo < edge-1e-5 || lo > edge+1e-5 {
			t.Errorf("a %v from %g, want it from %g", s.Kind, lo, edge)
		}
		edge = s.Offset + s.Width/2
	}
}

func TestAcross_KeepsTheTrafficToTheHandTheTableSays(t *testing.T) {
	left := table
	left.KeepLeft = true
	a, err := left.Across("residential", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := across(a); got != "v1.5 p2 >3 <3 p2 v1.5" {
		t.Errorf("keeping left: %s", got)
	}
}

func TestAcross_RefusesAHighwayTheTableNames(t *testing.T) {
	if _, err := table.Across("motorway", nil); err == nil ||
		!strings.Contains(err.Error(), "highway=motorway") {
		t.Errorf("a highway with no section: %v", err)
	}
	odd := site.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3, Walk: 2, Sidewalk: "maybe"},
	}}
	if _, err := odd.Across("residential", nil); err == nil {
		t.Error("a table's sidewalk word of no meaning taken")
	}
}
