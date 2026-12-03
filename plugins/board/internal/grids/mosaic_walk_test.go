package grids_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func TestALatticeWalksStraightToWhereItGoesThroughAWayOfNoBound(t *testing.T) {
	for _, g := range []grid.Grid{grids.NewSquare(8, 8, 10), grids.NewHex(8, 8, 10)} {
		c := g.(grid.Lattice).At(3, 3)
		from := geom.NewVec(1, 2)
		for i := -1; i < g.Degree(c); i++ {
			to := geom.NewVec(float32(i), 7)
			if got := g.Through(c, from, i, to, nil); !slices.Equal(got, []geom.Vec{to}) {
				t.Errorf("%T walks %v to its %d-th neighbour", g, got, i)
			}
			if i >= 0 && !f32.IsInf(g.PassageWidth(c, i), 1) {
				t.Errorf("%T bounds its %d-th way at %v", g, i, g.PassageWidth(c, i))
			}
			if n, ok := g.Toward(c, i); i >= 0 && ok {
				if got := g.Into(c, from, i, nil); !slices.Equal(got, []geom.Vec{g.CellCenter(n)}) {
					t.Errorf("%T walks %v on into its %d-th neighbour", g, got, i)
				}
			}
		}
	}
}

// a strip folded back on itself, its two arms' lines 6 m apart: x 10 to 60, round a bend at
// x 65, the gap between them a cell of the ground; at either arm's start a cell of its own
func hairpin(t *testing.T) *grids.Mosaic {
	t.Helper()
	return hairpinPast(t, 0)
}

// hairpinPast is the hairpin, the upper arm's foot at the line's end past it by past
func hairpinPast(t *testing.T, past float32) *grids.Mosaic {
	t.Helper()
	v := geom.NewVec
	ring := func(pts ...geom.Vec) [][]mapfile.Corner {
		r := make([]mapfile.Corner, len(pts))
		for k, p := range pts {
			r[k] = mapfile.Corner{At: p}
		}
		return [][]mapfile.Corner{r}
	}
	way := []geom.Vec{v(12, 10), v(60, 10), v(63, 13), v(60, 16), v(12, 16)}
	length := float32(lengthAlong(way))
	cells := []mapfile.Cell{
		{ID: 0, Kind: 1, Anchor: v(10, 8), Middle: v(63, 13),
			Box: geom.NewAABB(v(10, 8), v(65, 18)),
			Rings: ring(v(10, 8), v(60, 8), v(64, 10), v(65, 13), v(64, 16), v(60, 18),
				v(10, 18), v(10, 14), v(60, 14), v(61, 13), v(60, 12), v(10, 12)),
			Way: way,
			Neighbours: []mapfile.Neighbour{
				{ID: 1, Portal: [2]geom.Vec{v(10, 12), v(10, 8)}, Width: 4},
				{ID: 2, Portal: [2]geom.Vec{v(10, 18), v(10, 14)}, Width: 4,
					Feet: [2]float32{length + past, length + past}},
				{ID: 3, Portal: [2]geom.Vec{v(10, 14), v(10, 12)}, Width: 102,
					Feet: [2]float32{0, length}},
			}},
		{ID: 1, Kind: 17, Anchor: v(0, 8), Middle: v(5, 10), Box: geom.NewAABB(v(0, 8), v(10, 12)),
			Rings: ring(v(0, 8), v(10, 8), v(10, 12), v(0, 12)),
			Neighbours: []mapfile.Neighbour{
				{ID: 0, Portal: [2]geom.Vec{v(10, 8), v(10, 12)}, Width: 4},
				{ID: 3, Portal: [2]geom.Vec{v(10, 12), v(0, 12)}, Width: 10},
			}},
		{ID: 2, Kind: 17, Anchor: v(0, 14), Middle: v(5, 16),
			Box:   geom.NewAABB(v(0, 14), v(10, 18)),
			Rings: ring(v(0, 14), v(10, 14), v(10, 18), v(0, 18)),
			Neighbours: []mapfile.Neighbour{
				{ID: 0, Portal: [2]geom.Vec{v(10, 14), v(10, 18)}, Width: 4},
				{ID: 3, Portal: [2]geom.Vec{v(0, 14), v(10, 14)}, Width: 10},
			}},
		{ID: 3, Kind: 17, Anchor: v(0, 12), Middle: v(5, 13),
			Box: geom.NewAABB(v(0, 12), v(61, 14)),
			Rings: ring(v(0, 12), v(10, 12), v(60, 12), v(61, 13), v(60, 14), v(10, 14),
				v(0, 14)),
			Neighbours: []mapfile.Neighbour{
				{ID: 0, Portal: [2]geom.Vec{v(10, 12), v(10, 14)}, Width: 102},
				{ID: 1, Portal: [2]geom.Vec{v(0, 12), v(10, 12)}, Width: 10},
				{ID: 2, Portal: [2]geom.Vec{v(10, 14), v(0, 14)}, Width: 10},
			}},
	}
	m, err := grids.NewMosaic(cells, 70, 30)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func lengthAlong(places []geom.Vec) float64 {
	length := 0.0
	for k := 1; k < len(places); k++ {
		d := places[k].Sub(places[k-1])
		length += math.Hypot(float64(d.X), float64(d.Y))
	}
	return length
}

// walksWithin reports whether every place of the walk from from, and every tenth of a metre
// between them, lies in one of cells
func walksWithin(g grid.Grid, from geom.Vec, places []geom.Vec, cells ...cell.ID) bool {
	at := from
	for _, p := range places {
		d := p.Sub(at)
		n := max(1, int(math.Ceil(math.Hypot(float64(d.X), float64(d.Y))/0.1)))
		for s := 0; s <= n; s++ {
			q := geom.NewVec(at.X+d.X*float32(s)/float32(n), at.Y+d.Y*float32(s)/float32(n))
			if c, ok := g.CellAt(q); !ok || !slices.Contains(cells, c) {
				return false
			}
		}
		at = p
	}
	return true
}

func TestAWalkWithinAHairpinsCellFollowsItsBend(t *testing.T) {
	m := hairpin(t)
	v := geom.NewVec
	from, to := v(20, 10.5), v(30, 15.5)
	got := m.Through(0, from, -1, to, nil)
	want := []geom.Vec{v(20, 10), v(60, 10), v(63, 13), v(60, 16), v(30, 16), to}
	if !slices.Equal(got, want) {
		t.Fatalf("the walk within the hairpin passes %v, not %v", got, want)
	}
	if !walksWithin(m, from, got, 0) {
		t.Errorf("the walk %v leaves the hairpin", got)
	}
	// from the cell at one arm's start through the hairpin to the other's
	across := m.Through(1, m.CellCenter(1), 0, m.CellCenter(0), nil)
	across = m.Through(0, m.CellCenter(0), 1, m.CellCenter(2), across)
	if !walksWithin(m, m.CellCenter(1), across, 0, 1, 2) {
		t.Errorf("the walk %v across the hairpin leaves its three cells", across)
	}
	if l := lengthAlong(append([]geom.Vec{m.CellCenter(1)}, across...)); l < 100 {
		t.Errorf("the walk across the hairpin is %.1f m long, short of its bend", l)
	}
}

func TestAWalkKeepsToItsStripTillAbreastOfWhereItGoes(t *testing.T) {
	m, err := grids.NewMosaic(cellsOfTheMap(), 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	v := geom.NewVec
	cases := []struct {
		name     string
		c        cell.ID
		i        int
		from, to geom.Vec
		want     []geom.Vec
	}{
		{"off the lane onto the ground", 1, 1, v(395, 64), v(300, 200),
			[]geom.Vec{v(300, 64), v(300, 200)}},
		{"off the ground onto the lane", 2, 1, v(300, 200), v(395, 64),
			[]geom.Vec{v(300, 64), v(395, 64)}},
		{"onto the lane by its start", 0, 0, v(100, 128), v(395, 64),
			[]geom.Vec{v(280, 64), v(395, 64)}},
		{"within the lane", 1, -1, v(500, 70), v(290, 60),
			[]geom.Vec{v(500, 64), v(400, 64), v(290, 64), v(290, 60)}},
		{"by a point it meets the other at", 2, 2, v(300, 200), v(440, 190),
			[]geom.Vec{v(420, 170), v(440, 190)}},
		// a quarter of a metre within the stretch's end, (250, 128) to (200, 256)
		{"round the end of a stretch it would miss", 2, 0, v(480, 140), v(50, 50),
			[]geom.Vec{v(250-50*0.25/137.4155, 128+128*0.25/137.4155), v(50, 50)}},
	}
	for _, c := range cases {
		got := m.Through(c.c, c.from, c.i, c.to, nil)
		if !slices.EqualFunc(got, c.want, func(a, b geom.Vec) bool {
			return f32.Hypot(a.X-b.X, a.Y-b.Y) < 1e-3
		}) {
			t.Errorf("%s: the walk passes %v, not %v", c.name, got, c.want)
		}
	}
}

func TestAWalkOnItsWayCrossesWhereTheWalkerIs(t *testing.T) {
	m := must(grids.NewMosaic(cellsOfTheMap(), 512, 256))
	h := hairpin(t)
	v := geom.NewVec
	cases := []struct {
		name string
		got  []geom.Vec
		want []geom.Vec
	}{
		{"off the lane onto the ground beside it", m.Into(1, v(395, 64), 1, nil),
			[]geom.Vec{v(395, 128)}},
		{"off the ground onto the lane", m.Into(2, v(300, 200), 1, nil), []geom.Vec{v(300, 64)}},
		{"onto the lane by its start", m.Into(0, v(100, 128), 0, nil), []geom.Vec{v(280, 64)}},
		{"across the hairpin's gap", h.Into(0, v(40, 10), 2, nil), []geom.Vec{v(40, 12)}},
		{"straight to the cell at the arm's start, the way within the arm",
			h.Into(0, v(40, 10), 0, nil), []geom.Vec{v(10, 10)}},
		{"round the bend, the way across leaving the hairpin", h.Into(0, v(58, 10), 1, nil),
			[]geom.Vec{v(60, 10), v(63, 13), v(60, 16), v(12, 16), v(10, 16)}},
	}
	for _, c := range cases {
		if !slices.EqualFunc(c.got, c.want, func(a, b geom.Vec) bool {
			return f32.Hypot(a.X-b.X, a.Y-b.Y) < 1e-3
		}) {
			t.Errorf("%s: the walk passes %v, not %v", c.name, c.got, c.want)
		}
	}
}

func TestAFootAHairPastItsLinesEndIsAtTheEnd(t *testing.T) {
	m := hairpinPast(t, 0.001)
	v := geom.NewVec
	from := v(20, 16)
	for _, walk := range [][]geom.Vec{m.Into(0, from, 1, nil), m.Through(0, from, 1, v(5, 16),
		nil)} {
		if l := lengthAlong(append([]geom.Vec{from}, walk...)); l > 20 {
			t.Errorf("the walk from the upper arm to the cell at its end, %v, is %.1f m long", walk,
				l)
		}
	}
}

func TestAStepIsAsLongAsItsWalk(t *testing.T) {
	fixture := must(grids.NewMosaic(cellsOfTheMap(), 512, 256))
	for _, m := range []*grids.Mosaic{hairpin(t), fixture} {
		m.EachCell(func(c cell.ID) {
			for i := range m.Degree(c) {
				n, _ := m.Toward(c, i)
				walk := m.Through(c, m.CellCenter(c), i, m.CellCenter(n), nil)
				if walk[len(walk)-1] != m.CellCenter(n) {
					t.Errorf("the walk from %d to %d ends at %v", c, n, walk[len(walk)-1])
				}
				l := lengthAlong(append([]geom.Vec{m.CellCenter(c)}, walk...))
				if cost := m.NeighborCost(c, n); math.Abs(cost-l) > 1e-3 || cost <
					m.Distance(c, n)-1e-3 {
					t.Errorf("the step from %d to %d costs %.3f, its walk %.3f long, the "+
						"middles %.3f apart", c, n, cost, l, m.Distance(c, n))
				}
			}
		})
	}
}

func must(m *grids.Mosaic, err error) *grids.Mosaic {
	if err != nil {
		panic(err)
	}
	return m
}

// a low lane along the foot, a high one over it and an embankment between them, 6 m up in the
// 3 m from the low lane's edge to its middle, 6 m in 23 between the lanes' middles and its; at
// the left end a ramp from lane to lane, 6 m up in its 8
func embankment() []mapfile.Cell {
	ring := func(pts ...float32) [][]mapfile.Corner {
		var r []mapfile.Corner
		for i := 0; i < len(pts); i += 3 {
			r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1]), Height: pts[i+2]})
		}
		return [][]mapfile.Corner{r}
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	edge := func(id uint32, x0, y0, x1, y1 float32) mapfile.Neighbour {
		return mapfile.Neighbour{ID: id, Portal: [2]geom.Vec{geom.NewVec(x0, y0),
			geom.NewVec(x1, y1)}, Width: max(x1-x0, y1-y0)}
	}
	return []mapfile.Cell{
		{ID: 0, Kind: 0, Anchor: geom.NewVec(50, 44), Middle: geom.NewVec(50, 44), Height: 3,
			Box:   box(0, 40, 100, 48),
			Rings: ring(0, 40, 0, 100, 40, 0, 100, 48, 6, 0, 48, 6),
			Neighbours: []mapfile.Neighbour{edge(1, 0, 40, 100, 40), edge(2, 100, 40, 100, 48),
				edge(3, 0, 48, 100, 48)}},
		{ID: 1, Kind: 0, Anchor: geom.NewVec(256, 20), Middle: geom.NewVec(256, 20),
			Box:        box(0, 0, 512, 40),
			Rings:      ring(0, 0, 0, 512, 0, 0, 512, 40, 0, 100, 40, 0, 0, 40, 0),
			Neighbours: []mapfile.Neighbour{edge(0, 0, 40, 100, 40), edge(2, 100, 40, 512, 40)}},
		{ID: 2, Kind: 2, Anchor: geom.NewVec(256, 43), Middle: geom.NewVec(256, 43), Height: 6,
			Box:   box(100, 40, 512, 48),
			Rings: ring(100, 40, 0, 512, 40, 0, 512, 48, 6, 100, 48, 6),
			Neighbours: []mapfile.Neighbour{edge(0, 100, 40, 100, 48),
				edge(1, 100, 40, 512, 40), edge(3, 100, 48, 512, 48)}},
		{ID: 3, Kind: 0, Anchor: geom.NewVec(256, 88), Middle: geom.NewVec(256, 88), Height: 6,
			Box:        box(0, 48, 512, 128),
			Rings:      ring(0, 48, 6, 100, 48, 6, 512, 48, 6, 512, 128, 6, 0, 128, 6),
			Neighbours: []mapfile.Neighbour{edge(0, 0, 48, 100, 48), edge(2, 100, 48, 512, 48)}},
	}
}

func TestAStepIsAsSteepAsItsSteeperLeg(t *testing.T) {
	m := must(grids.NewMosaic(embankment(), 512, 128))
	const ramp, low, bank, high = 0, 1, 2, 3
	for _, step := range []struct {
		from, to cell.ID
		rise     float32
	}{
		{low, bank, 2}, {bank, low, -2}, {bank, high, 0}, {high, bank, 0}, {low, high, 0},
	} {
		if got := m.Rise(step.from, step.to); f32.Abs(got-step.rise) > 1e-3 {
			t.Errorf("the step %d->%d rises %.3f in 1, want %.3f", step.from, step.to, got,
				step.rise)
		}
	}
	for _, step := range [][2]cell.ID{{low, ramp}, {ramp, high}, {high, ramp}, {ramp, low}} {
		if got := m.Rise(step[0], step[1]); got == 0 || f32.Abs(got) >= 1 {
			t.Errorf("the ramp's step %d->%d rises %.3f in 1, want some under 1", step[0],
				step[1], got)
		}
	}
}

func TestACellIsCrossedFromAPlaceStraightOrByItsMiddleWhereTheWayLeavesIt(t *testing.T) {
	m := hairpin(t)
	at := geom.NewVec(30, 10)
	// to the lower arm's start, its 0-th neighbour's stretch, within the arm
	if got := m.Across(0, at, 0, geom.Vec{}); got != 20 {
		t.Errorf("across to the lower arm's start: %g, want 20", got)
	}
	if got := m.Leaves(0, at, 0); got != geom.NewVec(10, 10) {
		t.Errorf("leaves to the lower arm's start at %v, want (10,10)", got)
	}
	// to the upper arm's start the straight way crosses the gap: round by the bend's middle
	want := math.Hypot(33, 3) + math.Hypot(53, 1)
	if got := m.Across(0, at, 1, geom.Vec{}); math.Abs(float64(got)-want) > 0.01 {
		t.Errorf("across to the upper arm's start: %g, want %g", got, want)
	}
	if got := m.Leaves(0, at, 1); got != geom.NewVec(10, 14) {
		t.Errorf("leaves to the upper arm's start at %v, want (10,14)", got)
	}
	if got := m.Across(0, at, -1, geom.NewVec(30, 16)); math.Abs(float64(got)-2*math.Hypot(33,
		3)) > 0.01 {
		t.Errorf("across to a place over the gap: %g, want %g", got, 2*math.Hypot(33, 3))
	}
	if got := m.Across(0, at, -1, geom.NewVec(50, 10)); got != 20 {
		t.Errorf("across to a place along the arm: %g, want 20", got)
	}
}
