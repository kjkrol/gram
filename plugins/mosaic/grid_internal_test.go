package mosaic

import (
	"fmt"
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
			mine, theirs := endsOff(ringsIn(g, c), ringsIn(g, n), a, b)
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
// the tolerance nor turning back within a metre, the feet of its portals along it in order,
// within it as a float32 sums it, each foot's place as near the stretch the two share as the
// line comes but for the tolerance, and no other cell has one.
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
	unlaid, folded, within, aside, ended := 0, 0, 0, 0, 0
	farthest, endedOff := 0.0, 0.0
	var way []geom.Vec
	var asides, seamed []string
	seams, widest := 0, 0.0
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
		var rings [][]geom.Vec
		if len(way) >= 2 {
			off := wayOff(g, c, way)
			farthest = max(farthest, off)
			if off > float64(tolerance) {
				astray++
			}
			g.Rings(c, func(r []geom.Vec) { rings = append(rings, slices.Clone(r)) })
			f, kept := folds(way, rings)
			if f > 0 {
				folded++
			}
			if kept > 0 {
				within++
			}
		}
		var length float32
		for k := 1; k < len(way); k++ {
			d := way[k].Sub(way[k-1])
			length += f32.Hypot(d.X, d.Y)
		}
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
			if len(way) < 2 && (from != 0 || to != 0) || from < 0 || from > to || to > length {
				feet++
			}
			if len(way) >= 2 && a != b {
				run := stretchRead(rings, ringsIn(g, n), c, n, a, b, g.Width(c, i))
				span := feetOf(way, run)
				lo, hi := float64(span[0]), float64(span[1])
				near := lineToStretch(way, run)
				if math.Abs(float64(from)-lo) > float64(tolerance) ||
					math.Abs(float64(to)-hi) > float64(tolerance) {
					aside++
					if len(asides) < 40 {
						asides = append(asides, fmt.Sprintf("%d %s to %d: feet %.2f to %.2f, "+
							"the span %.2f to %.2f, the stretch %v to %v", c, kindNamed(kind),
							n, from, to, lo, hi, a, b))
					}
				}
				if gap, ok := atSeam(way, run); ok {
					seams++
					widest = max(widest, gap)
					if len(seamed) < 40 {
						seamed = append(seamed, fmt.Sprintf("%d %s to %d: feet %.2f to %.2f of "+
							"%.2f, its line's ends %.2f m apart", c, kindNamed(kind), n, from, to,
							length, gap))
					}
				}
				if from == to && (from == 0 || to >= length-0.01) {
					ended++
					endedOff = max(endedOff, near)
				}
			}
		}
	})
	if apart+wide+chord+point+middle+lines+lineless+astray+feet+aside+folded > 0 {
		t.Errorf("of the neighbours %d tell another portal back, %d another width, %d a width "+
			"under the chord, %d a width of none at no point or the other way; %d cells' "+
			"middles lie off them, %d cells have a line they should not and %d none they "+
			"should, %d lines stray past %.3g m off their cells, %d turn back within a metre, "+
			"%d feet lie off their lines and %d off the span of their lines beside their "+
			"stretches",
			apart, wide, chord, point, middle, lines, lineless, astray, tolerance, folded, feet,
			aside)
		for _, a := range asides {
			t.Logf("   %s", a)
		}
	}
	t.Logf("%d stretches lie at the seam of a line come round to its start, its ends %.3g m "+
		"apart at the most", seams, widest)
	for _, s := range seamed {
		t.Logf("   %s", s)
	}
	t.Logf("%d stretches lie by an end of their cell's line alone, the feet there, %.3g m off it "+
		"at the most; %d lines turn back within a metre where going straight on would leave "+
		"their cells", ended, endedOff, within)
	t.Logf("a line %.3g m off its cell at most; %d strips' cells the rules laid through at fewer "+
		"than two stations, of no line", farthest, unlaid)
}

// stretchRead is the stretch of edge a cell c, its rings mine, shares with its neighbour n,
// theirs, as the bake reads it, from a to b: along the lesser's outline, the greater's the
// other way round; one not width long round the ring between its ends, come round, the
// corners of the lesser's ring on the other's outline from the one at its first end
func stretchRead(mine, theirs [][]geom.Vec, c, n cell.ID, a, b geom.Vec,
	width float32) []geom.Vec {
	if n < c {
		return reversedRun(stretchRead(theirs, mine, n, c, b, a, width))
	}
	run, ring := stretchOf(mine, a, b)
	if math.Abs(lengthAlong(run)-float64(width)) <= 0.5 {
		return run
	}
	first := 0
	for k, u := range ring {
		if dist64(u, a) < dist64(ring[first], a) {
			first = k
		}
	}
	run = run[:0:0]
	for k := range ring {
		if u := ring[(first+k)%len(ring)]; offRings(theirs, u) <= 0.02 {
			run = append(run, u)
		}
	}
	return run
}

// atSeam reports whether a stretch lies beside both ends of a line come round to its start,
// its ends a quarter of its length apart at the most, the stretch shorter than half the line
// and the places of the line nearest its corners within a metre of either end; and how far
// apart the line's ends lie
func atSeam(way, run []geom.Vec) (float64, bool) {
	length, gap := lengthAlong(way), dist64(way[0], way[len(way)-1])
	if gap > length/4 || lengthAlong(run) > length/2 {
		return gap, false
	}
	start, end := false, false
	for _, u := range run {
		s := footAlong(way, u)
		start, end = start || s <= 1, end || s >= length-1
	}
	return gap, start && end
}

// kindNamed is a cell's kind as the rules or the ground name it
func kindNamed(k uint8) string {
	switch {
	case k < uint8(site.Kinds):
		return site.Kind(k).String()
	case k == GroundCell:
		return "ground"
	case k == SeaCell:
		return "sea"
	}
	return fmt.Sprint(k)
}

// folds counts the places where a line turns by more than a right angle within a metre, the way
// it comes over the metre before against the way it goes over the metre after: those where
// going straight on stays within the cell's rings, and those where it would leave them
func folds(way []geom.Vec, rings [][]geom.Vec) (n, kept int) {
	at := 0.0
	length := lengthAlong(way)
	for k := 1; k+1 < len(way); k++ {
		at += dist64(way[k-1], way[k])
		back, ahead := placeAlong(way, max(at-1, 0)), placeAlong(way, min(at+1, length))
		in, out := way[k].Sub(back), ahead.Sub(way[k])
		switch {
		case in.X*out.X+in.Y*out.Y >= 0:
		case crosses(rings, way[k-1], way[k+1]):
			kept++
		default:
			n++
		}
	}
	return n, kept
}

// stretchOf is the stretch of c's outline from a to b the way it runs, its ring's corners
// between the two, and the ring it runs on
func stretchOf(rings [][]geom.Vec, a, b geom.Vec) ([]geom.Vec, []geom.Vec) {
	where := func(p geom.Vec) (int, int, float64) {
		ring, edge, best := 0, 0, math.Inf(1)
		for k, r := range rings {
			for j := range r {
				if d := segOff(p, r[j], r[(j+1)%len(r)]); d < best {
					ring, edge, best = k, j, d
				}
			}
		}
		return ring, edge, best
	}
	ra, ea, _ := where(a)
	rb, eb, _ := where(b)
	out := []geom.Vec{a}
	r := rings[ra]
	if ra == rb {
		for j := (ea + 1) % len(r); j != (eb+1)%len(r) && len(out) <= len(r); j = (j + 1) % len(r) {
			out = append(out, r[j])
		}
	}
	return append(out, b), r
}

// offStretch is how far a place lies from a stretch of corners
func offStretch(p geom.Vec, run []geom.Vec) float64 {
	best := dist64(p, run[0])
	for k := 1; k < len(run); k++ {
		best = min(best, segOff(p, run[k-1], run[k]))
	}
	return best
}

// lineToStretch is how near a line comes to a stretch of corners
func lineToStretch(way, run []geom.Vec) float64 {
	best := math.Inf(1)
	for _, u := range run {
		for k := 1; k < len(way); k++ {
			best = min(best, segOff(u, way[k-1], way[k]))
		}
	}
	for _, u := range way {
		best = min(best, offStretch(u, run))
	}
	return best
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

// endsOff is how far the farther of a portal's ends lies off a cell's outline, its rings mine,
// and off its neighbour's
func endsOff(mine, theirs [][]geom.Vec, a, b geom.Vec) (float32, float32) {
	return max(offRings(mine, a), offRings(mine, b)), max(offRings(theirs, a), offRings(theirs, b))
}

// ringsIn are the rings of c's outline as the grid reads them
func ringsIn(g grid.Mapped, c cell.ID) [][]geom.Vec {
	var rings [][]geom.Vec
	g.Rings(c, func(ring []geom.Vec) { rings = append(rings, slices.Clone(ring)) })
	return rings
}

// offRings is how far p lies from the nearest edge of rings
func offRings(rings [][]geom.Vec, p geom.Vec) float32 {
	best := f32.Inf(1)
	for _, ring := range rings {
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			best = min(best, offSegment(p, a, b))
		}
	}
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
