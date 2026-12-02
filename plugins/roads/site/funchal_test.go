package site_test

import (
	"math"
	"os"
	"reflect"
	"runtime"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// TestNetwork_FunchalAsItsMapDrawsIt lays the roads of a stretch of Funchal, testdata/funchal
// (© OpenStreetMap contributors, under the ODbL), its pedestrian streets and pavement lines
// among them: every junction shaped, every ring one roundabout closed round its island, no
// arm's end line in another arm's carriageway; the land between the kerbs and the squares
// told; every pavement line laid, stood for by a pavement by the kerb or refused for a reason;
// its crossings, flights of steps and car parks laid or left out for a reason.
func TestNetwork_FunchalAsItsMapDrawsIt(t *testing.T) {
	f, err := mapfile.Load(os.DirFS("testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	n, err := site.NewNetwork(f.Features, site.TableOf(f))
	if err != nil {
		t.Fatal(err)
	}
	var single, several, roundabouts, arms, inner int
	for _, j := range n.Junctions {
		if j.Refused != "" {
			t.Errorf("a junction at %v refused: %s", n.Places[j.Places[0]].At, j.Refused)
			continue
		}
		shaped(t, n, j)
		arms += len(j.Arms)
		switch {
		case j.Ring != nil:
			roundabouts++
			if !j.Ring.Closed || j.Ring.Island == nil {
				t.Errorf("a roundabout at %v: closed %v, an island %v", j.Ring.Centre,
					j.Ring.Closed, j.Ring.Island != nil)
			}
		case len(j.Places) == 1:
			single++
		default:
			several++
		}
	}
	for _, s := range n.Stretches {
		if s.Inner >= 0 {
			inner++
		}
		if s.Ring && (s.Inner < 0 || n.Junctions[s.Inner].Ring == nil) {
			t.Errorf("a ring's stretch from %v no roundabout's", s.Path[0])
		}
	}
	if rings := rings(n); rings != roundabouts {
		t.Errorf("%d rings in the map, %d roundabouts", rings, roundabouts)
	}
	places := kinds(n)
	got := []int{
		len(n.Stretches), inner, places[site.Meeting], places[site.Joint], places[site.DeadEnd],
		places[site.Edge], places[site.Portal], single, several, roundabouts, arms,
	}
	want := []int{126, 16, 68, 5, 37, 2, 0, 44, 8, 1, 171}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("stretches, inner, places meeting, joint, dead end, edge, portal, "+
				"junctions of one place, of several, roundabouts, arms:\n%v\nwant %v", got, want)
			break
		}
	}
	aside := map[mapfile.Kind]int{mapfile.Pedestrian: 0, mapfile.Pavement: 0,
		mapfile.Crossing: 0, mapfile.Steps: 0, mapfile.Square: 0, mapfile.Parking: 10}
	for k, c := range aside {
		if n.Aside.Kinds[k] != c {
			t.Errorf("%d %vs left aside, want %d", n.Aside.Kinds[k], k, c)
		}
	}
	if len(n.Aside.Parks) != 2 || n.Aside.Parks["a carriageway's lane"] != 4 ||
		n.Aside.Parks["beside a street's carriageway"] != 6 || len(n.Parks) != 4 ||
		n.Aside.Aisles != 12 {
		t.Errorf("car parks laid %d, left out %v, service roads within them %d", len(n.Parks),
			n.Aside.Parks, n.Aside.Aisles)
	}
	if n.Aside.Under != 0 || n.Aside.Apart != 35 || n.Aside.Squared != 1 {
		t.Errorf("aside under the ground %d, sides drawn apart %d, pedestrian streets "+
			"across a square %d", n.Aside.Under, n.Aside.Apart, n.Aside.Squared)
	}
	var closed, islets int
	for _, l := range n.Lands {
		if l.Outline != nil {
			closed++
		}
		if l.Islet() {
			islets++
		}
	}
	var beside, tips, lines int
	for _, r := range n.Reaches {
		for _, f := range r.Across {
			switch {
			case f.Line:
				lines++
			case f.Beside:
				beside++
			default:
				tips++
			}
		}
	}
	got = []int{len(n.Squares), len(n.Lands), closed, islets, len(n.Reaches), beside, tips, lines}
	want = []int{6, 34, 23, 1, 76, 1934, 76, 317}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("squares, lands, closed round, islets, reaches, their places with land "+
				"beside, to a tip, as one line:\n%v\nwant %v", got, want)
			break
		}
	}
	pavedOf(t, n)
	crossedOf(t, n)
}

// crossedOf holds the crossings of Funchal's stretch to what became of the map's: each laid where
// the map draws it, at an end line or over a stretch whole, none refused but those meeting
// nothing to walk on past a kerb or costing more than two cells; what each side meets; and its
// flights of steps laid
func crossedOf(t *testing.T, n *site.Network) {
	t.Helper()
	c := n.Crossed
	if c.Ways != 28 || c.Nodes != 38 || c.Marks != 38 || c.Merged != 1 || len(c.Refused) != 0 ||
		c.Idle != [2]int{5, 15} || c.Dear != 5 || len(n.Crossings) != 12 {
		t.Errorf("crossing ways %d, nodes %d, marks %d, merged %d, refused %v; idle %d, dear "+
			"%d, crossings %d", c.Ways, c.Nodes, c.Marks, c.Merged, c.Refused, c.Idle, c.Dear,
			len(n.Crossings))
	}
	placed := map[site.Placed]int{site.Midway: 3, site.AtEnd: 14, site.Whole: 1, site.FromInner: 20}
	for p, k := range placed {
		if c.Placed[p] != k {
			t.Errorf("%d marks laid %v, want %d", c.Placed[p], p, k)
		}
	}
	sides := map[site.CrossSide]int{}
	for _, x := range n.Crossings {
		for _, s := range x.Sides {
			sides[s]++
		}
	}
	want := map[site.CrossSide]int{site.ToPavement: 21, site.ToLink: 2, site.ToRefuge: 1,
		site.ToNothing: 0}
	for s, k := range want {
		if sides[s] != k {
			t.Errorf("%d crossings' sides meet %v, want %d", sides[s], s, k)
		}
	}
	flights, length := 0, float32(0)
	for _, f := range n.Footways {
		if f.Flight() {
			flights++
			length += f.Length
		}
	}
	if n.Walked.Flights != 15 || n.Walked.FlightsOff != 1 || flights != 12 ||
		math.Abs(float64(length)-95.5) > 0.5 {
		t.Errorf("flights of steps %d, %d off the ground, %d laid of %.1f m", n.Walked.Flights,
			n.Walked.FlightsOff, flights, length)
	}
}

// pavedOf holds the pavement lines of Funchal's stretch to what became of them: every metre
// laid, stood for by the kerb or refused for a reason, each line laid or gone for its reason
func pavedOf(t *testing.T, n *site.Network) {
	t.Helper()
	w := n.Walked
	sum := w.Laid + w.Kerbside
	for _, l := range w.Refused {
		sum += l
	}
	if len(w.Lines) != 38 || math.Abs(float64(sum-w.Length)) > 0.01*float64(w.Length) {
		t.Errorf("%d lines of %.1f m: laid %.1f, by the kerb %.1f, refused %v", len(w.Lines),
			w.Length, w.Laid, w.Kerbside, w.Refused)
	}
	gone := 0
	for _, c := range w.Gone {
		gone += c
	}
	if gone != 17 || w.Gone["by the kerb, the road's pavement"] != 12 {
		t.Errorf("lines none of which is laid: %v", w.Gone)
	}
	meets := map[site.Meets]int{}
	lines := 0
	for _, f := range n.Footways {
		if f.Flight() {
			continue
		}
		lines++
		for _, e := range f.Ends {
			meets[e.Meets]++
		}
	}
	if lines != 21 || meets[site.OnKerb] != 30 || meets[site.Loose] != 9 ||
		meets[site.OnEdge] != 3 || w.Cuts != 3 {
		t.Errorf("%d footways, their ends %v, roads cut %d", lines, meets, w.Cuts)
	}
}

// rings counts the map's rings: its ring stretches held together by their places
func rings(n *site.Network) int {
	parent := map[int]int{}
	var find func(int) int
	find = func(p int) int {
		if parent[p] != p {
			parent[p] = find(parent[p])
		}
		return parent[p]
	}
	for _, s := range n.Stretches {
		if !s.Ring {
			continue
		}
		for _, p := range s.Places {
			if _, ok := parent[p]; !ok {
				parent[p] = p
			}
		}
		parent[find(s.Places[0])] = find(s.Places[1])
	}
	roots := map[int]bool{}
	for p := range parent {
		roots[find(p)] = true
	}
	return len(roots)
}

// TestNetwork_TheSameOnOneProcessorAsOnAll lays the roads of Funchal's stretch on one
// processor and on four: the meetings, the shapes and what lies across the kerbs, worked out
// side by side, make the same network.
func TestNetwork_TheSameOnOneProcessorAsOnAll(t *testing.T) {
	f, err := mapfile.Load(os.DirFS("testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	one, err := site.NewNetwork(f.Features, site.TableOf(f))
	if err != nil {
		t.Fatal(err)
	}
	runtime.GOMAXPROCS(4)
	all, err := site.NewNetwork(f.Features, site.TableOf(f))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(one, all) {
		t.Error("the network laid on four processors is another than on one")
	}
}
