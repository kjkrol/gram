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
