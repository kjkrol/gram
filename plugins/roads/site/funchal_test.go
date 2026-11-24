package site_test

import (
	"os"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// TestNetwork_FunchalAsItsMapDrawsIt lays the roads of a stretch of Funchal, testdata/funchal
// (© OpenStreetMap contributors, under the ODbL): every junction shaped, every ring one
// roundabout closed round its island, no arm's end line in another arm's carriageway.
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
	want := []int{122, 15, 68, 3, 37, 1, 0, 46, 7, 1, 170}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("stretches, inner, places meeting, joint, dead end, edge, portal, "+
				"junctions of one place, of several, roundabouts, arms:\n%v\nwant %v", got, want)
			break
		}
	}
	aside := map[mapfile.Kind]int{mapfile.Pedestrian: 12, mapfile.Pavement: 38,
		mapfile.Crossing: 66, mapfile.Steps: 15, mapfile.Square: 6, mapfile.Parking: 14}
	for k, c := range aside {
		if n.Aside.Kinds[k] != c {
			t.Errorf("%d %vs left aside, want %d", n.Aside.Kinds[k], k, c)
		}
	}
	if n.Aside.Under != 0 || n.Aside.Apart != 35 {
		t.Errorf("aside under the ground %d, sides drawn apart %d", n.Aside.Under, n.Aside.Apart)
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
