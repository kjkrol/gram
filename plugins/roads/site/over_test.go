package site_test

import (
	"slices"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// tee is a road from west to east with a road leaving it northward at x 100, its first
// metres of lanes and from there on of more
func tee(first float32, lanes, more string) []mapfile.Feature {
	return []mapfile.Feature{
		line("main", nil, 0, 300, 100, 300, 200, 300),
		line("near", map[string]string{"lanes": lanes}, 100, 300, 100, 300-first),
		line("far", map[string]string{"lanes": more}, 100, 300-first, 100, 100),
	}
}

func TestNetwork_AStretchToAJointShorterThanItsWidthIsTheJunctions(t *testing.T) {
	// three lanes, 9 m, for 10 m to where the road widens to four: no body left to stand
	n := network(t, tee(10, "3", "4")...)
	if len(n.Junctions) != 1 {
		t.Fatalf("%d junctions, want one", len(n.Junctions))
	}
	j := n.Junctions[0]
	near := n.Stretches[slices.IndexFunc(n.Stretches, func(s site.Stretch) bool {
		return s.Across.Lanes() == 3
	})]
	if near.Inner != 0 || len(j.Places) != 2 {
		t.Fatalf("the stretch to the joint inner %d, the junction of %d places: want it the "+
			"junction's own, the joint its place", near.Inner, len(j.Places))
	}
	for _, a := range j.Arms {
		if s := n.Stretches[a.End.Stretch]; s.Highway == "residential" && s.Across.Lanes() == 3 {
			t.Errorf("the stretch to the joint is still an arm")
		}
	}
	// 30 m: room for its body, as long as its carriageway is wide
	n = network(t, tee(30, "3", "4")...)
	for _, s := range n.Stretches {
		if s.Across.Lanes() == 3 {
			body := s.Length - s.Set[0] - s.Set[1]
			if s.Inner >= 0 || body < 2*s.Across.Half()-1e-3 {
				t.Errorf("30 m to the joint: inner %d, a body of %.1f m, want at least %.1f",
					s.Inner, body, 2*s.Across.Half())
			}
		}
	}
}

func TestNetwork_AJunctionEndsAtTheFootOfABridgeOnTheLineAcrossItsRoad(t *testing.T) {
	// a road from a T to a bridge's foot shorter than the T's corners, the bridge passing
	// over a road 3 m on
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := network(t,
		line("main", nil, 0, 80, 100, 80, 200, 80),
		line("under", nil, 0, 68, 200, 68),
		line("foot", nil, 100, 80, 100, 74),
		line("over", bridge, 100, 74, 100, 40),
		line("on", nil, 100, 40, 100, 0),
	)
	var j *site.Junction
	for i := range n.Junctions {
		for _, pi := range n.Junctions[i].Places {
			if p := n.Places[pi]; p.Level == 0 && len(p.Onward) > 0 {
				j = &n.Junctions[i]
			}
		}
	}
	if j == nil {
		t.Fatalf("no junction gathers the bridge's foot: %v", kinds(n))
	}
	for _, v := range j.Outline {
		if v.Y < 74-0.05 {
			t.Fatalf("the junction's outline reaches %.2f m past the bridge's foot, over the "+
				"road it passes over", 74-v.Y)
		}
	}
}

func TestNetwork_AnArmOnADeckEndsWhereItBeginsToLieOverTheRoadBelow(t *testing.T) {
	// a T on a deck, its arm southward passing over a road 8 m from its place
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := network(t,
		line("west", bridge, 0, 100, 100, 100),
		line("east", bridge, 100, 100, 200, 100),
		line("south", bridge, 100, 100, 100, 200),
		line("under", nil, 0, 108, 200, 108),
	)
	if len(n.Junctions) != 1 || n.Junctions[0].Level != 1 {
		t.Fatalf("%d junctions, want one on the deck", len(n.Junctions))
	}
	for _, a := range n.Junctions[0].Arms {
		s := n.Stretches[a.End.Stretch]
		if s.Path[len(s.Path)-1].Y < 199 && s.Path[0].Y < 199 {
			continue
		}
		// its carriageway, 3 m either side of its line, lies over the road's from 5 m on
		if a.Reach > 5 || a.Reach < 3 {
			t.Errorf("the arm over the road ends %.2f m from its place, want short of 5", a.Reach)
		}
	}
	// the road below farther on: the arm ends as its corners and lead want
	n = network(t,
		line("west", bridge, 0, 100, 100, 100),
		line("east", bridge, 100, 100, 200, 100),
		line("south", bridge, 100, 100, 100, 200),
		line("under", nil, 0, 160, 200, 160),
	)
	for _, a := range n.Junctions[0].Arms {
		if a.Reach < 8 {
			t.Errorf("an arm ends %.2f m from its place with nothing under it nearer", a.Reach)
		}
	}
}

func TestNetwork_AForkAtABridgesFootEndsOnTheLineAcrossTheBridge(t *testing.T) {
	// a bridge from the west over a road to its foot at x 100, a road going on eastward and
	// a link leaving it there a little southward
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := network(t,
		line("under", nil, 50, 0, 50, 200),
		line("over", bridge, 0, 100, 100, 100),
		line("on", nil, 100, 100, 200, 100),
		line("link", map[string]string{"lanes": "1", "oneway": "yes"}, 100, 100, 200, 115),
	)
	var j *site.Junction
	for i := range n.Junctions {
		for _, pi := range n.Junctions[i].Places {
			if p := n.Places[pi]; p.Level == 0 && len(p.Onward) > 0 {
				j = &n.Junctions[i]
			}
		}
	}
	if j == nil || j.Refused != "" {
		t.Fatalf("no junction shaped at the bridge's foot: %v", kinds(n))
	}
	// never past the foot, and on its line from the one edge of the bridge's carriageway to
	// the other, 3 m either side
	lo, hi := float32(1e9), float32(-1e9)
	for _, v := range j.Outline {
		if v.X < 100-0.05 {
			t.Fatalf("the junction's outline reaches %.2f m past the bridge's foot at %v",
				100-v.X, v)
		}
		if v.X < 100+0.05 {
			lo, hi = min(lo, v.Y), max(hi, v.Y)
		}
	}
	if lo > 97.05 || hi < 102.95 {
		t.Errorf("the junction meets the bridge's foot from y %.2f to %.2f, want 97 to 103",
			lo, hi)
	}
}

func TestNetwork_ABridgeCarriesItsRoadsLanesAndPavementsAndAKerbForItsVerge(t *testing.T) {
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	tunnel := map[string]string{"tunnel": "yes", "layer": "-1"}
	n := network(t,
		line("under", nil, 0, 300, 800, 300),
		line("before", nil, 200, 0, 200, 240),
		line("bridge", bridge, 200, 240, 200, 360),
		line("after", nil, 200, 360, 200, 600),
		line("down", nil, 600, 0, 600, 240),
		line("tube", tunnel, 600, 240, 600, 360),
		line("up", nil, 600, 360, 600, 600),
	)
	ground, err := table.Across("residential", nil)
	if err != nil {
		t.Fatal(err)
	}
	verge := ground.Beyond(1) - ground.Walk(1)
	if verge <= 0.5 {
		t.Fatalf("the table's verge %g m, the test wants one wider than a bridge's kerb", verge)
	}
	decks := 0
	for _, s := range n.Stretches {
		want := verge
		if s.Level > 0 {
			want = 0.5
			decks++
		}
		for _, side := range []float32{-1, 1} {
			if got := s.Across.Beyond(side) - s.Across.Walk(side); got != want {
				t.Errorf("a road on level %d keeps a verge of %g m, want %g", s.Level, got, want)
			}
			if s.Across.Walk(side) != ground.Walk(side) || s.Across.Half() != ground.Half() {
				t.Errorf("a road on level %d: a walk of %g m by a carriageway of %g, want %g by %g",
					s.Level, s.Across.Walk(side), 2*s.Across.Half(), ground.Walk(side),
					2*ground.Half())
			}
		}
		// the strips still lie side by side
		for i := 1; i < len(s.Across.Strips); i++ {
			a, b := s.Across.Strips[i-1], s.Across.Strips[i]
			if gap := (b.Offset - b.Width/2) - (a.Offset + a.Width/2); gap > 1e-4 || gap < -1e-4 {
				t.Errorf("a road on level %d: its strips %d and %d lie %g m apart", s.Level, i-1,
					i, gap)
			}
		}
	}
	if decks != 1 {
		t.Fatalf("%d stretches on a bridge, want one", decks)
	}
}
