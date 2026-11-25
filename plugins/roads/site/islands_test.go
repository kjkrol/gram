package site_test

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// TestNetwork_TheIslandsJunctionsAreShapedWhereverTheyLie lays the roads of small cuts of
// Madeira's level round junctions its census found unshaped, testdata/cases (© OpenStreetMap
// contributors, under the ODbL), at their own corner and where they lie on the island: every
// junction shaped and every roundabout closed round an island within its outline, either way,
// and no road ending loose shorter than it is wide.
func TestNetwork_TheIslandsJunctionsAreShapedWhereverTheyLie(t *testing.T) {
	for _, c := range []struct {
		name string
		// at is the cut's corner on the island
		at geom.Vec
	}{
		// loose pieces of service road shorter than they are wide, each taken into a junction
		// whose end's cap stood past the far kerb of the road it leaves
		{"stubs", geom.NewVec(24970, 27572)},
		// an arm of one place reaching into the carriageway of the next arm round, another's
		{"beside-1", geom.NewVec(46320, 23841)},
		{"beside-2", geom.NewVec(37544, 31645)},
		{"beside-3", geom.NewVec(44324, 30365)},
		// a junction of seven places whose outline crossed itself where it lies on the island
		{"links", geom.NewVec(48768, 28885)},
		// a roundabout whose kerbs closed round no island where it lies on the island
		{"faial", geom.NewVec(44210, 15162)},
		// a turning loop, its ring coming back to its one place
		{"loop", geom.NewVec(13370, 21437)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("testdata/cases/"+c.name), "level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			for _, at := range []geom.Vec{{}, c.at} {
				// no size: a road the cut's border cuts ends alike wherever the cut lies
				n, err := site.NewNetwork(moved(f.Features, at), site.Table{
					Sections: f.Sections, Corner: f.Corner})
				if err != nil {
					t.Fatal(err)
				}
				for _, j := range n.Junctions {
					where := n.Places[j.Places[0]].At.Sub(at)
					if j.Refused != "" {
						t.Errorf("at %v a junction at %v refused: %s", at, where, j.Refused)
						continue
					}
					if r := j.Ring; r != nil && (!r.Closed || r.Island == nil ||
						!inOutline(j.Outline, r.Island)) {
						t.Errorf("at %v the roundabout at %v: closed %v, an island %v within "+
							"its outline", at, where, r.Closed, r.Island != nil)
					}
				}
				for _, s := range n.Stretches {
					if l := pathLength(s.Path); l < 2*float64(s.Across.Half()) &&
						(loose(n, s.Places[0]) || loose(n, s.Places[1])) {
						t.Errorf("at %v a road %.1f m long ending loose at %v", at, l,
							n.Places[s.Places[0]].At.Sub(at))
					}
				}
			}
		})
	}
}

func moved(features []mapfile.Feature, by geom.Vec) []mapfile.Feature {
	out := make([]mapfile.Feature, len(features))
	for i, f := range features {
		out[i] = f
		out[i].Path = make([]geom.Vec, len(f.Path))
		for k, v := range f.Path {
			out[i].Path[k] = v.Add(by)
		}
	}
	return out
}

func loose(n *site.Network, pi int) bool {
	return n.Places[pi].Kind == site.DeadEnd
}

func pathLength(p []geom.Vec) float64 {
	l := 0.0
	for k := 1; k < len(p); k++ {
		d := p[k].Sub(p[k-1])
		l += math.Hypot(float64(d.X), float64(d.Y))
	}
	return l
}

// inOutline reports whether every corner of an island lies within an outline, by the even-odd
// rule
func inOutline(outline, island []geom.Vec) bool {
	for _, p := range island {
		in := false
		for i, k := 0, len(outline)-1; i < len(outline); k, i = i, i+1 {
			a, b := outline[i], outline[k]
			if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
				in = !in
			}
		}
		if !in {
			return false
		}
	}
	return true
}
