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
