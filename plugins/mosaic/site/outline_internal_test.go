package site

import (
	"math"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// tee is a builder planned over a T of two-lane roads, its junction at 100, 100, the arm
// north of it a road of one lane
func tee(t *testing.T) (*builder, *junc) {
	t.Helper()
	line := func(highway string, path ...geom.Vec) mapfile.Feature {
		return mapfile.Feature{Tags: map[string]string{"highway": highway}, Shape: mapfile.Line,
			Path: path}
	}
	n, err := roads.NewNetwork([]mapfile.Feature{
		line("residential", geom.NewVec(0, 100), geom.NewVec(100, 100), geom.NewVec(200, 100)),
		line("service", geom.NewVec(100, 100), geom.NewVec(100, 200)),
	}, roads.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5},
		"service":     {Lanes: 1, Lane: 3, Verge: 1.5},
	}, Corner: 5})
	if err != nil {
		t.Fatal(err)
	}
	b := newBuilder(n, Config{}.filled())
	b.plan()
	for _, j := range b.juncs {
		if j != nil {
			return b, j
		}
	}
	t.Fatal("no junction")
	return nil, nil
}

func TestTheLandAJunctionLaysGivesWayWithinItsMiddle(t *testing.T) {
	b, j := tee(t)
	verge := func(at xy) cand {
		return cand{p: b.point(at, Verge, 0), kind: Verge, thing: -1 - j.ji, test: Verge,
			cell: Cell{Kind: Verge, Stretch: -1, Strip: -1, Junction: -1}}
	}
	if why := b.gives(verge(inmost(j.outline)), inmost(j.outline)); !strings.Contains(why,
		"inside its middle") {
		t.Errorf("a point of the land within the middle: %q", why)
	}
	// beyond the corner between the west arm and the north one
	out := xy{95, 105}
	if inside(j.outline, out) {
		t.Fatalf("%v lies within the junction", out)
	}
	if why := b.gives(verge(out), out); why != "" {
		t.Errorf("a point of the land beyond the kerb gives way: %q", why)
	}
}

func TestAMiddlesPointNearerAnEndLineThanItsRowsGivesWay(t *testing.T) {
	b, j := tee(t)
	j.ends = make([][]xy, len(j.j.Arms))
	for k := range j.j.Arms {
		b.endLine(j, k)
	}
	// the east arm's end line, its rows across it 1.5 m either side of its line
	var l0, l1 xy
	for _, a := range j.j.Arms {
		if a.Line[0].X > 100 {
			l0, l1 = xyOf(a.Line[0]), xyOf(a.Line[1])
		}
	}
	mid := l0.add(l1).mul(0.5)
	in := xy{-1, 0}
	if !inside(j.outline, mid.add(in)) {
		in = xy{1, 0}
	}
	middle := func(at xy) cand {
		c := j.middle(at)
		return cand{p: b.point(at, Middle, 0), kind: c.Kind, cell: c, thing: -1 - j.ji,
			test: Middle}
	}
	// amid the rows, 0.7 m in: the rows' points stand 1.6 m from the line there
	if at := mid.add(in.mul(0.7)); !strings.Contains(b.gives(middle(at), at), "end line") {
		t.Errorf("a point of the middle 0.7 m in from an end line amid its rows stands")
	}
	// across from a row, as far in as the row stands out
	across := mid.add(l1.sub(l0).unit().mul(1.5)).add(in.mul(0.6))
	if why := b.gives(middle(across), across); why != "" {
		t.Errorf("a point of the middle across from a row of the end line gives way: %q", why)
	}
}

func TestAJunctionsKerbIsTheLineAgainstARoadAcross(t *testing.T) {
	b, j := tee(t)
	east := -1
	for si, r := range b.roads {
		if r != nil && r.path.pts[len(r.path.pts)-1].x > 150 {
			east = si
		}
	}
	const gap = 0.8
	f := roads.Facing{Width: gap, Gap: gap, Square: -1, Footway: -1, Beside: true, Line: true,
		Kerb: roads.Kerb{Stretch: east, Left: true, Junction: -1, Corner: -1}}
	at, left := xy{90, 104}, xy{0, 1}
	// a corner of the junction, its land to its right
	corner := side{sign: -1, inner: row{off: 1.5, kind: Middle, turn: turnMiddle}}
	rows := b.rowsBeyond(corner, beyond{narrow: true, across: true, f: f}, at, left)
	if len(rows) != 2 || rows[0].kind != Middle || math.Abs(float64(rows[0].off)-noseHalf) > 1e-6 ||
		math.Abs(float64(rows[1].off)+noseHalf) > 1e-6 {
		t.Errorf("against the road across the corner's rows are %+v, want the middle's and the "+
			"road's either side of the kerb", rows)
	}
	// the road, facing the junction's corner across the same gap: the line on the corner
	r := b.roads[east]
	f.Kerb = roads.Kerb{Stretch: -1, Junction: j.ji, Corner: 0}
	road := r.sideOfRoad(1, 0)
	rows = b.rowsBeyond(road, beyond{narrow: true, across: true, f: f}, at, left)
	line := road.kerb + gap
	if len(rows) != 2 || math.Abs(float64(rows[0].off)-(line-noseHalf)) > 1e-6 ||
		math.Abs(float64(rows[1].off)-(line+noseHalf)) > 1e-6 {
		t.Errorf("against the junction's corner the road's rows are %+v, want either side of "+
			"the corner's kerb %.2f", rows, line)
	}
}
