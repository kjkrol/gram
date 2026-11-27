package mosaic

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// coreHolds holds the grid the board reads of a baked level to its contract: every neighbour
// tells its cell back, no cell has more neighbours than the grid's directions, both ends of
// every portal lie on both cells' outlines, and passageHolds.
func coreHolds(t *testing.T, level *mapfile.File) {
	t.Helper()
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	tolerance := DefaultTolerances[lod.L3]
	unmutual, over, links, astray, points := 0, 0, 0, 0, 0
	own, other := float32(0), float32(0)
	g.EachCell(func(c cell.ID) {
		if g.Degree(c) > g.Directions() {
			over++
		}
		for i := range g.Degree(c) {
			links++
			n, _ := g.Toward(c, i)
			if back, ok := g.Toward(n, g.Back(c, i)); !ok || back != c {
				unmutual++
			}
			a, b := g.Portal(c, i)
			if a == b {
				points++
			}
			mine := max(offRings(g, c, a), offRings(g, c, b))
			theirs := max(offRings(g, n, a), offRings(g, n, b))
			own = max(own, mine)
			other = max(other, theirs)
			if max(mine, theirs) > tolerance {
				astray++
			}
		}
	})
	if unmutual > 0 || over > 0 || astray > 0 {
		t.Errorf("of %d neighbours %d tell no way back and %d portals end past %.3g m off an "+
			"outline; %d cells have more than %d", links, unmutual, astray, tolerance, over,
			g.Directions())
	}
	t.Logf("%d cells, %d neighbours, each told back, %d met at a point; a portal's end %.3g m "+
		"off its cell's outline at most, %.3g m off the neighbour's", g.CellCount(), links,
		points, own, other)
	passageHolds(t, g, level, tolerance)
	walkHolds(t, g, tolerance)
}

// alongKinds are the kinds of the board's cells the rules lay by rows along a path: each has a
// line, the others none
var alongKinds = map[uint8]bool{
	uint8(site.Lane): true, uint8(site.Pavement): true, uint8(site.Verge): true,
	uint8(site.Track): true, uint8(site.Pedestrian): true, uint8(site.Footway): true,
	uint8(site.Green): true, uint8(site.Steps): true, uint8(site.Separator): true,
}

// passageHolds holds what the level tells of the way through each cell: both cells of a pair
// tell one portal, the other way round, and one width, no shorter than its chord less a
// centimetre and zero alone at a point; each cell's middle lies in it; a strip's cell has a
// line of two places or more where the rules laid one through it, never off it farther than
// the tolerance, the feet of its portals along it in order, and no other cell has one.
func passageHolds(t *testing.T, g grid.Mapped, level *mapfile.File, tolerance float32) {
	t.Helper()
	kept, err := level.BoardWithin(geom.NewAABB(geom.NewVec(0, 0),
		geom.NewVec(level.Width, level.Height)), site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	// the board's cells are the level's first, by their groups
	laid := map[cell.ID][]geom.Vec{}
	for _, bc := range kept.Cells {
		laid[cell.ID(bc.Group-1)] = bc.Way
	}
	apart, wide, chord, point, middle, lines, lineless, astray, feet := 0, 0, 0, 0, 0, 0, 0, 0, 0
	unlaid := 0
	farthest := 0.0
	var way []geom.Vec
	g.EachCell(func(c cell.ID) {
		if at, ok := g.CellAt(g.CellCenter(c)); !ok || at != c {
			middle++
		}
		way = g.Way(c, way[:0])
		kind, _ := g.KindOf(c)
		switch {
		case alongKinds[kind] && len(way) < 2 && placesIn(g, c, laid[c]) >= 2:
			lineless++
		case alongKinds[kind] && len(way) < 2:
			unlaid++
		case !alongKinds[kind] && len(way) > 0:
			lines++
		}
		if len(way) >= 2 {
			off := wayOff(g, c, way)
			farthest = max(farthest, off)
			if off > float64(tolerance) {
				astray++
			}
		}
		length := lengthAlong(way)
		for i := range g.Degree(c) {
			n, _ := g.Toward(c, i)
			j := g.Back(c, i)
			a, b := g.Portal(c, i)
			if x, y := g.Portal(n, j); x != b || y != a {
				apart++
			}
			w := g.Width(c, i)
			if w != g.Width(n, j) {
				wide++
			}
			d := b.Sub(a)
			if float64(w) < math.Hypot(float64(d.X), float64(d.Y))-0.01 {
				chord++
			}
			if (w == 0) != (a == b) {
				point++
			}
			from, to := g.Feet(c, i)
			// a foot kept in centimetres down is a float32 again, a hair past the line's end
			if len(way) < 2 && (from != 0 || to != 0) || from < 0 || from > to ||
				float64(to) > length+0.001 {
				feet++
			}
		}
	})
	if apart+wide+chord+point+middle+lines+lineless+astray+feet > 0 {
		t.Errorf("of the neighbours %d tell another portal back, %d another width, %d a width "+
			"under the chord, %d a width of none at no point or the other way; %d cells' "+
			"middles lie off them, %d cells have a line they should not and %d none they "+
			"should, %d lines stray past %.3g m off their cells, %d feet lie off their lines",
			apart, wide, chord, point, middle, lines, lineless, astray, tolerance, feet)
	}
	t.Logf("a line %.3g m off its cell at most; %d strips' cells the rules laid through at fewer "+
		"than two stations, of no line", farthest, unlaid)
}

// placesIn is how many places of a line lie within c's outline
func placesIn(g grid.Mapped, c cell.ID, way []geom.Vec) int {
	var rings [][]geom.Vec
	g.Rings(c, func(r []geom.Vec) { rings = append(rings, slices.Clone(r)) })
	n := 0
	for _, u := range way {
		if inRings(rings, u) {
			n++
		}
	}
	return n
}

// wayOff is how far a cell's line strays off its outline at the most: its places and every
// tenth of a metre between them
func wayOff(g grid.Mapped, c cell.ID, way []geom.Vec) float64 {
	var rings [][]geom.Vec
	g.Rings(c, func(r []geom.Vec) { rings = append(rings, slices.Clone(r)) })
	worst := 0.0
	for k := 1; k < len(way); k++ {
		a, b := way[k-1], way[k]
		n := max(1, int(math.Ceil(dist64(a, b)/0.1)))
		for s := 0; s <= n; s++ {
			t := float32(s) / float32(n)
			p := geom.NewVec(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t)
			worst = max(worst, -depth(rings, p))
		}
	}
	return worst
}

// offRings is how far p lies from the nearest edge of c's rings
func offRings(g grid.Mapped, c cell.ID, p geom.Vec) float32 {
	best := f32.Inf(1)
	g.Rings(c, func(ring []geom.Vec) {
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			best = min(best, offSegment(p, a, b))
		}
	})
	return best
}

func offSegment(p, a, b geom.Vec) float32 {
	ab, ap := b.Sub(a), p.Sub(a)
	l := ab.X*ab.X + ab.Y*ab.Y
	if l == 0 {
		return f32.Hypot(ap.X, ap.Y)
	}
	s := min(max((ap.X*ab.X+ap.Y*ab.Y)/l, 0), 1)
	return f32.Hypot(ap.X-ab.X*s, ap.Y-ab.Y*s)
}
