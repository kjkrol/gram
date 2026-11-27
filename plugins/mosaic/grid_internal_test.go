package mosaic

import (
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
// tells its cell back, no cell has more neighbours than the grid's directions, and both ends of
// every portal lie on both cells' outlines.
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
