package mosaic

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// walkHolds holds the walks the grid tells to the cells they go through: from each cell's
// middle to each neighbour's, and in a strip's cell from where a walk through each stretch it
// shares keeps to its line to the middle of each other neighbour, each ends where it goes and
// keeps within its two cells, those past the tolerance counted by kind and none past
// strayAtMost; a step is as long as its walk.
func walkHolds(t *testing.T, g grid.Mapped, tolerance float32) {
	t.Helper()
	steps, between := walks{}, walks{}
	ends, long := 0, 0
	var buf []geom.Vec
	g.EachCell(func(c cell.ID) {
		kind, _ := g.KindOf(c)
		for i := range g.Degree(c) {
			n, _ := g.Toward(c, i)
			from, to := g.CellCenter(c), g.CellCenter(n)
			buf = g.Through(c, from, i, to, buf[:0])
			if buf[len(buf)-1] != to {
				ends++
			}
			if l := lengthAlong(append([]geom.Vec{from}, buf...)); math.Abs(l-g.NeighborCost(c,
				n)) > 1e-3 {
				long++
			}
			steps.count(kind, offWalk(g, from, buf, c, n), c, n)
		}
		if len(g.Way(c, nil)) < 2 {
			return
		}
		for p := range g.Degree(c) {
			a, b := g.Portal(c, p)
			from := onFeet(g, c, p, halfway(g, c, a, b))
			for q := range g.Degree(c) {
				if q == p {
					continue
				}
				n, _ := g.Toward(c, q)
				buf = g.Through(c, from, q, g.CellCenter(n), buf[:0])
				between.count(kind, offWalk(g, from, buf, c, n), c, n)
			}
		}
	})
	if ends > 0 || long > 0 || steps.worst() > strayAtMost || between.worst() > strayAtMost {
		t.Errorf("of %d walks %d end elsewhere than they go, %d are another length than their "+
			"step; the farthest off their cells %.2f m and, through a strip's cell, %.2f m",
			steps.all, ends, long, steps.worst(), between.worst())
	}
	t.Logf("walks from middle to middle off their two cells past %.3g m:%s", tolerance,
		steps.table(tolerance))
	t.Logf("walks through a strip's cell from a stretch to a neighbour's middle off their two "+
		"cells past %.3g m:%s", tolerance, between.table(tolerance))
}

// strayAtMost is how far off its two cells a walk may stray, where a leg between a stretch and
// a line crosses a bay of a ragged outline or a cell of no line is not convex
const strayAtMost = 5

// walks are counts of walks by the kind of the cell they start in: how many, how many stray
// past a tolerance, and the worst
type walks struct {
	all   int
	kinds map[uint8]*strayed
}

func (w *walks) worst() float64 {
	most := 0.0
	for _, s := range w.kinds {
		most = max(most, s.worst)
	}
	return most
}

type strayed struct {
	all   int
	over  [3]int
	worst float64
	c, n  cell.ID
}

// the bounds the walks straying past are counted by
var strayBounds = [...]float64{0.25, 1, 5}

func (w *walks) count(kind uint8, off float64, c, n cell.ID) {
	if w.kinds == nil {
		w.kinds = map[uint8]*strayed{}
	}
	s := w.kinds[kind]
	if s == nil {
		s = &strayed{}
		w.kinds[kind] = s
	}
	w.all++
	s.all++
	for k, b := range strayBounds {
		if off > b {
			s.over[k]++
		}
	}
	if off > s.worst {
		s.worst, s.c, s.n = off, c, n
	}
}

func (w *walks) table(tolerance float32) string {
	var sb strings.Builder
	kinds := make([]int, 0, len(w.kinds))
	for k := range w.kinds {
		kinds = append(kinds, int(k))
	}
	sort.Ints(kinds)
	over := 0
	for _, k := range kinds {
		s := w.kinds[uint8(k)]
		name := "ground"
		switch {
		case k < int(site.Kinds):
			name = site.Kind(k).String()
		case uint8(k) == SeaCell:
			name = "sea"
		}
		fmt.Fprintf(&sb, "\n  %-17s %7d walks, %5d over, %5d over 1 m, %4d over 5 m; worst "+
			"%.2f m (%d to %d)", name, s.all, s.over[0], s.over[1], s.over[2], s.worst,
			s.c, s.n)
		over += s.over[0]
	}
	fmt.Fprintf(&sb, "\n  all %d walks, %d over %.3g m", w.all, over, tolerance)
	return sb.String()
}

// offWalk is how far the walk from from through places strays off the cells c and n at the
// most: its places and every tenth of a metre between them
func offWalk(g grid.Mapped, from geom.Vec, places []geom.Vec, c, n cell.ID) float64 {
	var mine, theirs [][]geom.Vec
	g.Rings(c, func(r []geom.Vec) { mine = append(mine, slices.Clone(r)) })
	g.Rings(n, func(r []geom.Vec) { theirs = append(theirs, slices.Clone(r)) })
	worst, at := 0.0, from
	for _, p := range places {
		steps := max(1, int(math.Ceil(dist64(at, p)/0.1)))
		for s := 0; s <= steps; s++ {
			q := between(at, p, float64(s)/float64(steps))
			if inRings(mine, q) || inRings(theirs, q) {
				continue
			}
			worst = max(worst, min(-depth(mine, q), -depth(theirs, q)))
		}
		at = p
	}
	return worst
}

// halfway is the place halfway along the stretch of c's outline from a to b, the way the
// outline runs, on the ring whose corners lie nearest them
func halfway(g grid.Mapped, c cell.ID, a, b geom.Vec) geom.Vec {
	best, near := a, math.Inf(1)
	g.Rings(c, func(r []geom.Vec) {
		ia, ib := nearestCorner(r, a), nearestCorner(r, b)
		if d := dist64(r[ia], a) + dist64(r[ib], b); d >= near || a == b {
			return
		}
		near = dist64(r[ia], a) + dist64(r[ib], b)
		total := 0.0
		for k := ia; k != ib; k = (k + 1) % len(r) {
			total += dist64(r[k], r[(k+1)%len(r)])
		}
		s := 0.0
		for k := ia; k != ib; k = (k + 1) % len(r) {
			l := dist64(r[k], r[(k+1)%len(r)])
			if s+l >= total/2 {
				best = between(r[k], r[(k+1)%len(r)], (total/2-s)/max(l, 1e-9))
				return
			}
			s += l
		}
	})
	return best
}

func nearestCorner(r []geom.Vec, p geom.Vec) int {
	best, far := 0, math.Inf(1)
	for k, q := range r {
		if d := dist64(p, q); d < far {
			best, far = k, d
		}
	}
	return best
}

// onFeet is the place of c's line within its p-th neighbour's feet nearest at, to a sixty-fourth
// of each of its pieces: where a walk through that stretch keeps to the line from
func onFeet(g grid.Mapped, c cell.ID, p int, at geom.Vec) geom.Vec {
	way := g.Way(c, nil)
	lo, hi := g.Feet(c, p)
	best, far := at, math.Inf(1)
	s := 0.0
	for k := 1; k < len(way); k++ {
		a, b := way[k-1], way[k]
		l := dist64(a, b)
		for n := 0; n <= 64; n++ {
			t := float64(n) / 64
			if u := s + t*l; u < float64(lo) || u > float64(hi) {
				continue
			}
			q := between(a, b, t)
			if d := dist64(q, at); d < far {
				best, far = q, d
			}
		}
		s += l
	}
	return best
}
