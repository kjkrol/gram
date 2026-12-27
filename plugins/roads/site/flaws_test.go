package site_test

import (
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// The roads of a stretch of Funchal, testdata/funchal, and of testdata/cases (© OpenStreetMap
// contributors, under the ODbL).
func TestNetwork_AMapsRoadsBreakNoRule(t *testing.T) {
	dirs := []string{"funchal"}
	cases, err := os.ReadDir("testdata/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		dirs = append(dirs, "cases/"+c.Name())
	}
	for _, dir := range dirs {
		t.Run(dir, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("testdata/"+dir), "level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			n, err := site.NewNetwork(f.Features, site.TableOf(f))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range n.Flaws() {
				if !f.Open {
					t.Errorf("%s at %v by %.2f", f.What, f.At, f.By)
				}
			}
		})
	}
}

func TestNetwork_AJunctionsOutlineCrossingItselfIsAFlaw(t *testing.T) {
	n := network(t,
		line("a", nil, 0, 100, 100, 100, 200, 100),
		line("b", nil, 100, 0, 100, 100, 100, 200))
	if flaws := n.Flaws(); len(flaws) != 0 {
		t.Fatalf("a crossing of two streets: %v", flaws)
	}
	o := n.Junctions[0].Outline
	turned := append([]geom.Vec(nil), o...)
	third := len(turned) / 3
	turned[0], turned[third] = turned[third], turned[0]
	n.Junctions[0].Outline = turned
	if flaws := n.Flaws(); len(flaws) == 0 {
		t.Fatal("an outline with two of its points changed over breaks no rule")
	}
}
