package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// TestTheExceptionsOfMapsAreLaidWithinTheirOutlines lays the small levels round the cases of
// the mosaic's proof's catalogue of exceptions, roads/site's testdata/cases (© OpenStreetMap
// contributors, under the ODbL): the junction at each level's middle laid, its cells straying
// no farther than StrayMost from its outline, as the proof's recipes left them.
func TestTheExceptionsOfMapsAreLaidWithinTheirOutlines(t *testing.T) {
	for _, c := range []struct {
		name string
		// joint: the junction takes in the stretch to a joint where its cross-section changes
		joint bool
	}{
		// a bridge's foot and the road it passes over by one junction (the catalogue's C)
		{"nb4", false},
		{"nb5", false},
		// a junction at the foot of a bridge over a road (E)
		{"zle2", false},
		{"zle3", false},
		{"zle4", false},
		{"zle6", false},
		{"s11", false},
		{"s16", false},
		{"s18", false},
		// a short stretch between a junction and a joint (F)
		{"warszawa-3", true},
		{"warszawa-5", true},
		// a link parting from a carriageway as it narrows (A), the kerbs between them one line
		{"warszawa-2", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, err := Load(os.DirFS("../roads/site/testdata/cases/"+c.name), "level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			const side = 320
			n := m.Roads
			middle := geom.NewVec(side/2, side/2)
			ji, nearest := -1, math.Inf(1)
			for k, j := range n.Junctions {
				for _, pi := range j.Places {
					d := n.Places[pi].At.Sub(middle)
					if l := math.Hypot(float64(d.X), float64(d.Y)); j.Level == 0 && l < nearest {
						ji, nearest = k, l
					}
				}
			}
			j := n.Junctions[ji]
			if j.Refused != "" {
				t.Fatalf("the junction refused: %s", j.Refused)
			}
			g := newGround(m, side, side, Config{}.filled())
			settled(g)
			laid := false
			for _, cell := range g.board.Cells {
				laid = laid || cell.Junction == ji && (cell.Kind == site.Middle ||
					cell.Kind == site.Sector)
			}
			if !laid {
				t.Fatalf("the junction not laid")
			}
			ids, err := cellIDs(g, g.board)
			if err != nil {
				t.Fatal(err)
			}
			if d := newCounting(g, g.board, n, side, side).stray(ids, ji, j); d > StrayMost {
				t.Errorf("the junction's cells stray %.2f m from its outline", d)
			}
			joint := false
			for _, pi := range j.Places {
				joint = joint || len(n.Places[pi].Ends) == 2 && len(n.Places[pi].Onward) == 0
			}
			if joint != c.joint {
				t.Errorf("a joint among the junction's places: %v, want %v", joint, c.joint)
			}
		})
	}
}

func TestARingOfOneArmIsWholeWhereItsOneSectorClosesRoundItsIsland(t *testing.T) {
	// a turning loop at a road's end, drawn as a ring from its place round back to it
	loop := mapfile.Feature{Tags: map[string]string{"highway": "service",
		"junction": "roundabout"}, Shape: mapfile.Line, Path: []geom.Vec{geom.NewVec(107, 100)}}
	for k := 1; k < 36; k++ {
		a := math.Pi - float64(k)*math.Pi/18
		loop.Path = append(loop.Path, geom.NewVec(114+7*float32(math.Cos(a)),
			100+7*float32(math.Sin(a))))
	}
	loop.Path = append(loop.Path, geom.NewVec(107, 100))
	stem := mapfile.Feature{Tags: map[string]string{"highway": "service"}, Shape: mapfile.Line,
		Path: []geom.Vec{geom.NewVec(107, 100), geom.NewVec(20, 100)}}
	n, err := roads.NewNetwork([]mapfile.Feature{loop, stem}, roads.Table{
		Sections: map[string]mapfile.Section{"service": {Lanes: 1, Lane: 3, Verge: 1}},
		Corner:   5})
	if err != nil {
		t.Fatal(err)
	}
	c, err := CensusOf(Map{Roads: n}, n, 200, 200)
	if err != nil {
		t.Fatal(err)
	}
	if c.Rings != 1 || c.Open != 0 {
		t.Errorf("%d roundabouts, %d open: want one whole", c.Rings, c.Open)
	}
}
