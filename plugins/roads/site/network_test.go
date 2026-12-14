package site_test

import (
	"maps"
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// line is a road's line through places, x east and y down, metres
func line(id string, tags map[string]string, xy ...float32) mapfile.Feature {
	f := mapfile.Feature{ID: id, Tags: map[string]string{"highway": "residential"},
		Shape: mapfile.Line}
	for k, v := range tags {
		f.Tags[k] = v
	}
	for i := 0; i+1 < len(xy); i += 2 {
		f.Path = append(f.Path, geom.NewVec(xy[i], xy[i+1]))
	}
	return f
}

func network(t *testing.T, features ...mapfile.Feature) *site.Network {
	t.Helper()
	n, err := site.NewNetwork(features, table)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range n.Junctions {
		if j.Refused != "" {
			t.Fatalf("a junction at %v refused: %s", n.Places[j.Places[0]].At, j.Refused)
		}
		shaped(t, n, j)
	}
	return n
}

// shaped holds a junction to its shape: an outline that turns left and crosses itself
// nowhere, a kerb from each arm to the next, every arm's end line clear of the others'
// carriageways and each stretch set within its length
func shaped(t *testing.T, n *site.Network, j site.Junction) {
	t.Helper()
	if area(j.Outline) <= 0 || crosses(j.Outline) {
		t.Errorf("a junction at %v: its outline of %.0f m2 turns the wrong way or crosses "+
			"itself", n.Places[j.Places[0]].At, area(j.Outline))
	}
	if len(j.Corners) != len(j.Arms) {
		t.Errorf("%d kerbs round %d arms", len(j.Corners), len(j.Arms))
	}
	if k := endsInside(j); k > 0 {
		t.Errorf("a junction at %v: %d end lines lie in another arm's carriageway",
			n.Places[j.Places[0]].At, k)
	}
	if k := kerbsPast(j); k > 0 {
		t.Errorf("a junction at %v: %d kerbs run on along an arm past its end line",
			n.Places[j.Places[0]].At, k)
	}
	for _, s := range n.Stretches {
		if s.Inner < 0 && s.Set[0]+s.Set[1] > s.Length+1e-3 {
			t.Errorf("a stretch of %.1f m set %.1f and %.1f from its places", s.Length,
				s.Set[0], s.Set[1])
		}
	}
}

// endsInside counts the arms' end lines that lie in another arm's carriageway, along its own
// line and not past its ends
func endsInside(j site.Junction) int {
	bad := 0
	for k, a := range j.Arms {
		for i, b := range j.Arms {
			if i == k || b.End.Stretch == a.End.Stretch {
				continue
			}
			for q := float32(0); q <= 1; q += 0.25 {
				at := geom.NewVec(a.Line[0].X+(a.Line[1].X-a.Line[0].X)*q,
					a.Line[0].Y+(a.Line[1].Y-a.Line[0].Y)*q)
				if d, ok := beside(b.Path, at); ok && d < float64(b.Half)-0.05 {
					bad++
					break
				}
			}
		}
	}
	return bad
}

// kerbsPast counts the kerbs that run along their arms past the arms' end lines, on the arm's
// own half of its stretch
func kerbsPast(j site.Junction) int {
	bad := 0
	for _, c := range j.Corners {
		for _, a := range []site.Arm{j.Arms[c.From], j.Arms[c.To]} {
			half, _ := along(a.Path, a.Path[len(a.Path)-1])
			for _, q := range c.Path {
				if s, off := along(a.Path, q); s > float64(a.Reach)+0.3 && s < half/2 &&
					off < float64(a.Half)+0.05 {
					bad++
					break
				}
			}
		}
	}
	return bad
}

// along is how far along a path the place nearest a place lies, and how far off it that is
func along(path []geom.Vec, p geom.Vec) (s, off float64) {
	best, run := math.Inf(1), 0.0
	for k := 1; k < len(path); k++ {
		ax, ay := float64(path[k-1].X), float64(path[k-1].Y)
		dx, dy := float64(path[k].X)-ax, float64(path[k].Y)-ay
		l := math.Hypot(dx, dy)
		t := math.Max(0, math.Min(1, ((float64(p.X)-ax)*dx+(float64(p.Y)-ay)*dy)/(l*l)))
		if d := math.Hypot(float64(p.X)-ax-t*dx, float64(p.Y)-ay-t*dy); d < best {
			best, s, off = d, run+t*l, d
		}
		run += l
	}
	return s, off
}

// beside is how far from a path a place lies where it lies square beside it
func beside(path []geom.Vec, p geom.Vec) (float64, bool) {
	best, ok := math.Inf(1), false
	for k := 1; k < len(path); k++ {
		ax, ay := float64(path[k-1].X), float64(path[k-1].Y)
		dx, dy := float64(path[k].X)-ax, float64(path[k].Y)-ay
		t := ((float64(p.X)-ax)*dx + (float64(p.Y)-ay)*dy) / (dx*dx + dy*dy)
		if k == 1 && t < 0 || k == len(path)-1 && t > 1 {
			continue
		}
		t = math.Max(0, math.Min(1, t))
		best, ok = math.Min(best, math.Hypot(float64(p.X)-ax-t*dx, float64(p.Y)-ay-t*dy)), true
	}
	return best, ok
}

func area(p []geom.Vec) float64 {
	var a float64
	for i := range p {
		q, r := p[i], p[(i+1)%len(p)]
		a += float64(q.X)*float64(r.Y) - float64(q.Y)*float64(r.X)
	}
	return a / 2
}

func crosses(p []geom.Vec) bool {
	n := len(p)
	orient := func(a, b, c geom.Vec) float64 {
		return float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X)
	}
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			c, d := p[j], p[(j+1)%n]
			if orient(a, b, c)*orient(a, b, d) < 0 && orient(c, d, a)*orient(c, d, b) < 0 {
				return true
			}
		}
	}
	return false
}

// end is which of its stretch's ends an end is
func end(e site.End) int {
	if e.First {
		return 0
	}
	return 1
}

func kinds(n *site.Network) map[site.PlaceKind]int {
	out := map[site.PlaceKind]int{}
	for _, p := range n.Places {
		out[p.Kind]++
	}
	return out
}

func TestNetwork_APlainCrossingIsOneJunctionOfFourArmsAlike(t *testing.T) {
	n := network(t,
		line("ew", nil, 0, 200, 200, 200, 400, 200),
		line("ns", nil, 200, 0, 200, 200, 200, 400),
	)
	if len(n.Junctions) != 1 || kinds(n)[site.Meeting] != 1 || kinds(n)[site.DeadEnd] != 4 {
		t.Fatalf("%d junctions, places %v: want one, its place and four ends", len(n.Junctions),
			kinds(n))
	}
	j := n.Junctions[0]
	if len(j.Arms) != 4 || len(j.Places) != 1 || len(j.Inner) != 0 {
		t.Fatalf("%d arms, %d places, %d inner roads", len(j.Arms), len(j.Places), len(j.Inner))
	}
	for _, a := range j.Arms {
		// the edges cross 3 m out, the kerb rounds 5 m on and the arm keeps 3 m straight
		if a.Reach < 10 || a.Reach > 11.5 || math.Abs(float64(a.Reach-j.Arms[0].Reach)) > 1e-3 {
			t.Errorf("an arm reaches %.2f m, the first %.2f", a.Reach, j.Arms[0].Reach)
		}
		s := n.Stretches[a.End.Stretch]
		laid, set := s.Laid(), s.Set[end(a.End)]
		if !a.End.First {
			laid = laid[len(laid)-1:]
		}
		mid := geom.NewVec((a.Line[0].X+a.Line[1].X)/2, (a.Line[0].Y+a.Line[1].Y)/2)
		if set != a.Reach || math.Hypot(float64(laid[0].X-mid.X), float64(laid[0].Y-mid.Y)) > 0.01 {
			t.Errorf("a stretch set %.2f and laid from %v, its arm reaching %.2f to %v", set,
				laid[0], a.Reach, mid)
		}
	}
	if a := area(j.Outline); a < 12*12 || a > 22*22 {
		t.Errorf("the middle and its ends %.0f m2", a)
	}
}

func TestNetwork_ATIsOneJunctionOfThreeArms(t *testing.T) {
	n := network(t,
		line("main", nil, 0, 200, 200, 200, 400, 200),
		line("side", nil, 200, 200, 200, 400),
	)
	if len(n.Junctions) != 1 || len(n.Junctions[0].Arms) != 3 {
		t.Fatalf("%d junctions: want one of three arms", len(n.Junctions))
	}
	if len(n.Stretches) != 3 {
		t.Errorf("%d stretches, want the main road's two and the side road", len(n.Stretches))
	}
}

func TestNetwork_ASharpForkReachesWhereItsCarriagewaysPart(t *testing.T) {
	// two roads 10 degrees apart: their facing edges, 3 m off each line, cross 34.4 m out
	d := float32(200)
	a, b := 5*math.Pi/180, -5*math.Pi/180
	n := network(t,
		line("stem", nil, 0, 200, 200, 200),
		line("up", nil, 200, 200, 200+d*float32(math.Cos(a)), 200-d*float32(math.Sin(a))),
		line("down", nil, 200, 200, 200+d*float32(math.Cos(b)), 200-d*float32(math.Sin(b))),
	)
	j := n.Junctions[0]
	for _, arm := range j.Arms {
		if s := n.Stretches[arm.End.Stretch]; s.Path[len(s.Path)-1].X > 300 && arm.Reach < 34.4 {
			t.Errorf("a branch of the fork ends %.1f m out, before its carriageway parts",
				arm.Reach)
		}
	}
}

func TestNetwork_ARingWithThreeArmsIsOneRoundaboutClosedRoundItsIsland(t *testing.T) {
	ring := map[string]string{"junction": "roundabout"}
	var xy []float32
	for k := 0; k <= 36; k++ {
		a := -float64(k%36) * math.Pi / 18
		xy = append(xy, 200+20*float32(math.Cos(a)), 200+20*float32(math.Sin(a)))
	}
	arm := func(id string, deg float64) mapfile.Feature {
		a := -deg * math.Pi / 180
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		return line(id, nil, 200+20*c, 200+20*s, 200+150*c, 200+150*s)
	}
	n := network(t, line("ring", ring, xy...), arm("e", 0), arm("n", 120), arm("w", 240))
	if len(n.Junctions) != 1 {
		t.Fatalf("%d junctions, want the roundabout alone", len(n.Junctions))
	}
	j := n.Junctions[0]
	if j.Ring == nil || !j.Ring.Closed || j.Ring.Island == nil {
		t.Fatalf("ring %+v: want one closed round its island", j.Ring)
	}
	if len(j.Places) != 3 || len(j.Arms) != 3 || len(j.Inner) != 3 || len(j.Ring.Cuts) != 3 {
		t.Errorf("%d places, %d arms, %d inner roads, %d cuts: want three of each",
			len(j.Places), len(j.Arms), len(j.Inner), len(j.Ring.Cuts))
	}
	// the island is the ground within the ring's inner kerb, 1.5 m inside its 20 m line
	if a := -area(j.Ring.Island); a < 0.9*math.Pi*18.5*18.5 || a > math.Pi*18.5*18.5 {
		t.Errorf("an island of %.0f m2", a)
	}
	seen := map[int]bool{}
	for _, a := range j.Arms {
		seen[j.Ring.Sector(n.Places[a.Place].At)] = true
	}
	if len(seen) != 3 {
		t.Errorf("the arms' places in %d sectors, want one each", len(seen))
	}
}

func TestNetwork_TwoPlacesCloserThanTheirCornersAreOneJunctionWithAnInnerRoad(t *testing.T) {
	n := network(t,
		line("main", nil, 0, 200, 200, 200, 206, 200, 400, 200),
		line("north", nil, 200, 200, 200, 0),
		line("south", nil, 206, 200, 206, 400),
	)
	if len(n.Junctions) != 1 {
		t.Fatalf("%d junctions, want one of both places", len(n.Junctions))
	}
	j := n.Junctions[0]
	if len(j.Places) != 2 || len(j.Arms) != 4 || len(j.Inner) != 1 {
		t.Fatalf("%d places, %d arms, %d inner roads: want 2, 4, 1", len(j.Places),
			len(j.Arms), len(j.Inner))
	}
	if s := n.Stretches[j.Inner[0]]; s.Length > 6.01 || s.Laid() != nil {
		t.Errorf("the inner road %.1f m long, laid %v", s.Length, s.Laid())
	}
}

func TestNetwork_ARoadEndsLooseAndAStubShorterThanItsCornersIsTheJunctions(t *testing.T) {
	n := network(t,
		line("main", nil, 0, 200, 100, 200, 400, 200),
		line("stub", nil, 100, 200, 100, 194),
	)
	if got := kinds(n); got[site.DeadEnd] != 2 || got[site.Meeting] != 2 {
		t.Errorf("places %v: want the main road's two ends, its junction and the stub's end in it",
			got)
	}
	if len(n.Junctions) != 1 || len(n.Junctions[0].Inner) != 1 || len(n.Junctions[0].Arms) != 2 {
		t.Fatalf("%d junctions: want one, the stub within it", len(n.Junctions))
	}
	for _, s := range n.Stretches {
		for e, p := range s.Places {
			if n.Places[p].Kind == site.DeadEnd && (s.Set[e] != 0 || s.Lead[e] != 3) {
				t.Errorf("a road set %.1f and led %.1f from its loose end", s.Set[e], s.Lead[e])
			}
		}
	}
}

func TestNetwork_ARoadChangingItsLanesIsTwoStretchesAtAJoint(t *testing.T) {
	n := network(t,
		line("two", map[string]string{"lanes": "2"}, 0, 300, 100, 300),
		line("three", map[string]string{"lanes": "3"}, 100, 300, 200, 300),
		line("again", map[string]string{"lanes": "3", "surface": "asphalt"}, 200, 300, 300, 300),
	)
	if got := kinds(n); got[site.Joint] != 1 || len(n.Stretches) != 2 || len(n.Junctions) != 0 {
		t.Fatalf("places %v, %d stretches, %d junctions: want one joint between two stretches",
			got, len(n.Stretches), len(n.Junctions))
	}
	lanes := []int{n.Stretches[0].Across.Lanes(), n.Stretches[1].Across.Lanes()}
	if lanes[0]+lanes[1] != 5 {
		t.Errorf("lanes %v, want 2 and 3", lanes)
	}
	var leads []float32
	for _, e := range n.Places[n.Stretches[0].Places[1]].Ends {
		leads = append(leads, n.Stretches[e.Stretch].Lead[end(e)])
	}
	if len(leads) != 2 || leads[0] != leads[1] {
		t.Errorf("leads at the joint %v, want them alike", leads)
	}
}

func TestNetwork_ABridgeOverARoadRunsOnALevelOfItsOwnAndOverNothingWithTheGround(t *testing.T) {
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	n := network(t,
		line("under", nil, 0, 50, 400, 50),
		line("up", nil, 100, -100, 100, 0),
		line("over", bridge, 100, 0, 100, 100),
		line("down", nil, 100, 100, 100, 200),
		line("brook", map[string]string{"bridge": "yes"}, 300, 100, 300, 110),
		line("to", nil, 300, 0, 300, 100),
		line("from", nil, 300, 110, 300, 200),
	)
	levels := map[int]int{}
	for _, s := range n.Stretches {
		levels[s.Level]++
	}
	if levels[1] != 1 || levels[0] != 4 {
		t.Errorf("stretches by level %v: want the bridge over the road alone above, the one "+
			"over the brook joined with its road", levels)
	}
	if got := kinds(n); got[site.Portal] != 4 || len(n.Junctions) != 0 {
		t.Errorf("places %v, %d junctions: want the bridge's ends portals both ways, no junction",
			got, len(n.Junctions))
	}
	for _, p := range n.Places {
		if p.Kind == site.Portal && len(p.Onward) != 1 {
			t.Errorf("a portal at %v leads to %d places", p.At, len(p.Onward))
		}
	}
}

func TestNetwork_ABridgeToldStandingRunsOnALevelOfItsOwnOverNothing(t *testing.T) {
	n := network(t,
		line("to", nil, 300, 0, 300, 100),
		line("span", map[string]string{"bridge": site.Standing}, 300, 100, 300, 160),
		line("from", nil, 300, 160, 300, 260),
	)
	for _, s := range n.Stretches {
		if want := map[bool]int{true: 1}[len(s.Path) > 0 && s.Path[0].Y >= 100 &&
			s.Path[len(s.Path)-1].Y <= 160]; s.Level != want {
			t.Errorf("the stretch from %v to %v runs on the level %d, want %d", s.Path[0],
				s.Path[len(s.Path)-1], s.Level, want)
		}
	}
}

func TestNetwork_LeavesAsideWhatItLaysNoRoadOf(t *testing.T) {
	walk := mapfile.Feature{ID: "walk", Shape: mapfile.Line,
		Tags: map[string]string{"highway": "footway", "footway": "sidewalk"},
		Path: []geom.Vec{geom.NewVec(0, 203), geom.NewVec(400, 203)}}
	street := line("street", map[string]string{"highway": "pedestrian"}, 200, 200, 200, 300)
	cellar := line("cellar", map[string]string{"location": "underground"}, 50, 0, 50, 100)
	// a level whose table names no pedestrian street lays none
	streetless := table
	streetless.Sections = maps.Clone(table.Sections)
	delete(streetless.Sections, "pedestrian")
	n, err := site.NewNetwork([]mapfile.Feature{
		line("main", map[string]string{"sidewalk": "separate"}, 0, 200, 400, 200),
		walk, street, cellar,
	}, streetless)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Stretches) != 1 || len(n.Junctions) != 0 {
		t.Errorf("%d stretches, %d junctions: want the main road alone, unbroken",
			len(n.Stretches), len(n.Junctions))
	}
	a := n.Aside
	if a.Kinds[mapfile.Pavement] != 1 || a.Kinds[mapfile.Pedestrian] != 1 || a.Under != 1 ||
		a.Apart != 2 {
		t.Errorf("aside %+v", a)
	}
}

func TestNetwork_AnArmEndsPastWhereACornerBeyondAShortInnerRoadReaches(t *testing.T) {
	// the side road's kerb meets the short piece's 8 m out, past its far place, where the
	// road runs on narrower
	n := network(t,
		line("main", nil, 100, 100, 200, 200, 300, 300),
		line("piece", nil, 200, 200, 204.5, 201),
		line("on", map[string]string{"lanes": "1"}, 204.5, 201, 400, 210),
	)
	if len(n.Junctions) != 1 || len(n.Junctions[0].Places) != 2 {
		t.Fatalf("%d junctions: want one of both places", len(n.Junctions))
	}
	for _, a := range n.Junctions[0].Arms {
		if s := n.Stretches[a.End.Stretch]; s.Path[len(s.Path)-1].X == 400 && a.Reach < 8 {
			t.Errorf("the road running on ends %.1f m out, within the side road's kerb", a.Reach)
		}
	}
}

func TestNetwork_TwoStubsCloserThanTheirWidthsLeaveNoLandBetweenTheirEnds(t *testing.T) {
	stub := map[string]string{"highway": "service"}
	n := network(t,
		line("main", nil, 0, 200, 100, 200, 105, 200, 300, 200),
		line("a", stub, 100, 200, 101.8, 190),
		line("b", stub, 105, 200, 103.2, 190),
	)
	if len(n.Junctions) != 1 || len(n.Junctions[0].Inner) != 3 || len(n.Junctions[0].Islands) != 0 {
		t.Errorf("%d junctions: want one, both stubs and the main road between them within it, "+
			"the land between the stubs its middle", len(n.Junctions))
	}
}

func TestNetwork_AStretchItsJunctionsShapesLeaveNoBodyOfIsTheirs(t *testing.T) {
	tb := table
	tb.Sections = maps.Clone(table.Sections)
	tb.Sections["secondary"] = mapfile.Section{Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5}
	tags := func(kv ...string) map[string]string {
		out := map[string]string{"oneway": "yes"}
		for i := 0; i+1 < len(kv); i += 2 {
			out[kv[i]] = kv[i+1]
		}
		return out
	}
	main := tags("highway", "secondary", "lanes", "2")
	apart := tags("highway", "secondary", "lanes", "2", "sidewalk:left", "no",
		"sidewalk:right", "separate")
	side := tags("lanes", "2", "sidewalk:both", "separate")
	n, err := site.NewNetwork([]mapfile.Feature{
		line("in", apart, 138.2, 6.5, 136, 11, 134.1, 15.4, 124.3, 27.1, 86.8, 71.6, 84.3, 74.5,
			80.7, 78.9, 78.4, 81.8),
		line("out", apart, 78.4, 81.8, 73.9, 86.6, 40.3, 132, 38.1, 134.8, -2.7, 188.5),
		line("side", tags("lanes", "1", "sidewalk:both", "separate"), -61.9, 92.3, 7.5, 93.8,
			49.8, 84, 56.8, 82.6, 62.3, 81.4, 65, 81.2, 65.8, 81.2, 78.4, 81.8),
		line("link", side, 78.4, 81.8, 81.1, 83.9),
		line("over", tags("lanes", "2", "bridge", "yes", "layer", "1"), 81.1, 83.9, 86.1, 87.9,
			88.8, 90.1, 89.6, 90.8),
		line("on", tags("lanes", "2"), 89.6, 90.8, 92.4, 92.9),
		line("in2", main, 62.3, 131.3, 86.7, 99.9, 89.1, 97.1, 92.4, 92.9),
		line("out2", tags("highway", "secondary", "lanes", "2", "sidewalk", "no"), 92.4, 92.9,
			97.4, 87.5),
		line("on2", tags("highway", "secondary", "lanes", "2", "sidewalk", "right"), 97.4, 87.5,
			99.6, 85.3, 109.8, 73.6, 119.1, 62.6, 139.7, 37.5),
		line("side2", side, 117.8, 113.9, 114.1, 108, 113.8, 107.8, 102.2, 95.8, 99.9, 93.6,
			98.4, 91.4, 97.7, 89.5, 97.4, 87.5),
		line("drive", tags("highway", "service"), 92.4, 92.9, 93.2, 98.2, 94.5, 99.4, 97.3,
			101.9, 103.3, 108.1, 106.4, 110.8, 109.7, 113.6, 112.6, 114.7, 115, 114.6, 117.8,
			113.9),
		line("aisle", tags("highway", "service"), 120.9, 24.8, 113.2, 18.6, 106.8, 14.9, 104.6,
			14.7, 100, 16.4, 91.6, 25.9, 73.5, 46.2, 72.2, 49.4, 74.6, 60, 76.2, 66.5, 78.8, 73.2,
			80.7, 78.9),
		line("lot in", tags("highway", "service"), 56.8, 82.6, 56.2, 79.9),
		line("lot", tags("highway", "service"), 56.2, 79.9, 55.9, 78.7, 55, 74.2, 54.3, 70.7,
			66.3, 68.3, 60.8, 41.3, 41.8, 42.1, 47.6, 71.8, 48.6, 77.7, 49.3, 81.6),
		line("lot out", tags("highway", "service"), 49.3, 81.6, 49.8, 84),
	}, tb)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range n.Stretches {
		if s.Inner < 0 && s.Level == 0 && s.Length-s.Set[0]-s.Set[1] < 1 {
			t.Errorf("a stretch of %.1f m set %.2f and %.2f from its places", s.Length, s.Set[0],
				s.Set[1])
		}
	}
	a, b := -1, -1
	for _, p := range n.Places {
		// a place is kept on a grid of 1/256 m
		switch {
		case near(p.At, geom.NewVec(78.4, 81.8)):
			a = p.Junction
		case near(p.At, geom.NewVec(92.4, 92.9)):
			b = p.Junction
		}
	}
	if a < 0 || a != b {
		t.Errorf("the link's places are of the junctions %d and %d, want one", a, b)
	}
}

func near(a, b geom.Vec) bool {
	d := a.Sub(b)
	return math.Hypot(float64(d.X), float64(d.Y)) < 0.01
}

func TestNetwork_ARingOfOnePlaceClosesRoundItsIsland(t *testing.T) {
	// a turning loop at a road's end, drawn as a ring from its place round back to it
	ring := map[string]string{"highway": "service", "junction": "roundabout"}
	xy := []float32{207, 200}
	for k := 1; k < 36; k++ {
		a := math.Pi - float64(k)*math.Pi/18
		xy = append(xy, 214+7*float32(math.Cos(a)), 200+7*float32(math.Sin(a)))
	}
	xy = append(xy, 207, 200)
	n, err := site.NewNetwork([]mapfile.Feature{
		line("loop", ring, xy...),
		line("stem", map[string]string{"highway": "service"}, 207, 200, 100, 200),
	}, table)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Junctions) != 1 {
		t.Fatalf("%d junctions, want the loop alone", len(n.Junctions))
	}
	j := n.Junctions[0]
	if j.Refused != "" || j.Ring == nil || j.Ring.Island == nil {
		t.Fatalf("refused %q, ring %+v: want one closed round its island", j.Refused, j.Ring)
	}
	// the island is the ground within the loop's inner kerb, 1.5 m inside its 7 m line, but
	// where its corner rounds
	if a := -area(j.Ring.Island); a < 0.5*math.Pi*5.5*5.5 || a > math.Pi*5.5*5.5 {
		t.Errorf("an island of %.0f m2", a)
	}
}

func TestNetwork_TwoArmsInEachOthersCarriagewaysMeetAmidTheirLines(t *testing.T) {
	// two service roads leave a street from places 2 m apart and run on side by side, each
	// 3 m wide
	service := map[string]string{"highway": "service"}
	n, err := site.NewNetwork([]mapfile.Feature{
		line("street", nil, 0, 200, 200, 200, 202, 200, 400, 200),
		line("a", service, 200, 200, 200, 300),
		line("b", service, 202, 200, 202, 300),
	}, table)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Junctions) != 1 {
		t.Fatalf("%d junctions, want one", len(n.Junctions))
	}
	j := n.Junctions[0]
	if j.Refused != "" || crosses(j.Outline) || area(j.Outline) <= 0 {
		t.Fatalf("refused %q, an outline of %.0f m2", j.Refused, area(j.Outline))
	}
	amid := 0
	for _, c := range j.Corners {
		a, b := n.Stretches[j.Arms[c.From].End.Stretch], n.Stretches[j.Arms[c.To].End.Stretch]
		if a.Highway == "service" && b.Highway == "service" {
			if len(c.Path) != 1 || math.Abs(float64(c.Path[0].X-201)) > 0.01 {
				t.Errorf("between the side roads a kerb of %d points from %v", len(c.Path),
					c.Path[0])
			}
			amid++
		}
	}
	if amid != 1 {
		t.Errorf("%d kerbs between the side roads, want one", amid)
	}
}
