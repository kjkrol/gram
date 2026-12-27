package grids

import (
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// How near two walled cells' sides lie, world units, to be a side they share, and how long a
// stretch of them at the least; and the side of the squares the cells are found by.
const (
	blockNear   = 0.02
	blockLeast  = 0.1
	blockSquare = 32
)

// blocksOf are the walled cells joined by sides they share, each block by its cells' places in
// walled, in the order the cells come
func blocksOf(walled []*mapfile.Cell) [][]int {
	up := make([]int, len(walled))
	for i := range up {
		up[i] = i
	}
	var root func(i int) int
	root = func(i int) int {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	by := map[[2]int32][]int{}
	square := func(v float32) int32 { return int32(f32.Floor(v / blockSquare)) }
	for i, c := range walled {
		b := c.Box
		for x := square(b.TopLeft.X - blockNear); x <= square(b.BottomRight.X+blockNear); x++ {
			for y := square(b.TopLeft.Y - blockNear); y <= square(b.BottomRight.Y+blockNear); y++ {
				for _, j := range by[[2]int32{x, y}] {
					if root(i) != root(j) && near(walled[i].Box, walled[j].Box) &&
						shareSide(walled[i].Rings[0], walled[j].Rings[0]) {
						up[root(i)] = root(j)
					}
				}
				by[[2]int32{x, y}] = append(by[[2]int32{x, y}], i)
			}
		}
	}
	at := map[int]int{}
	var out [][]int
	for i := range walled {
		r := root(i)
		k, ok := at[r]
		if !ok {
			k = len(out)
			at[r] = k
			out = append(out, nil)
		}
		out[k] = append(out[k], i)
	}
	return out
}

// near reports whether two boxes meet, grown by blockNear
func near(a, b geom.AABB) bool {
	return a.TopLeft.X <= b.BottomRight.X+blockNear && b.TopLeft.X <= a.BottomRight.X+blockNear &&
		a.TopLeft.Y <= b.BottomRight.Y+blockNear && b.TopLeft.Y <= a.BottomRight.Y+blockNear
}

// shareSide reports whether a stretch of a side of one ring lies along one of the other's
func shareSide(a, b []mapfile.Corner) bool {
	for i := range a {
		p, q := a[i].At, a[(i+1)%len(a)].At
		for j := range b {
			if _, _, ok := along(p, q, b[j].At, b[(j+1)%len(b)].At); ok {
				return true
			}
		}
	}
	return false
}

// along is the stretch of the side from p to q, as shares of it from p, the side from u to v
// lies along, blockLeast long at the least
func along(p, q, u, v geom.Vec) (from, to float32, ok bool) {
	d := q.Sub(p)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 || offLine(u, p, d, l) > blockNear || offLine(v, p, d, l) > blockNear {
		return 0, 0, false
	}
	su := ((u.X-p.X)*d.X + (u.Y-p.Y)*d.Y) / l
	sv := ((v.X-p.X)*d.X + (v.Y-p.Y)*d.Y) / l
	lo, hi := max(min(su, sv), 0), min(max(su, sv), l)
	if hi-lo < blockLeast {
		return 0, 0, false
	}
	return lo / l, hi / l, true
}

// offLine is how far c lies off the line through p along d, l long
func offLine(c, p, d geom.Vec, l float32) float32 {
	return f32.Abs((c.X-p.X)*d.Y-(c.Y-p.Y)*d.X) / l
}

// outlineOf is the outer ring of a block of walled cells: their sides but where two of them
// share one, joined end to end, the ring of most area; false where they join into no ring
func outlineOf(walled []*mapfile.Cell, block []int) ([]geom.Vec, bool) {
	type piece struct{ a, b geom.Vec }
	var pieces []piece
	for _, i := range block {
		ring := turnedLeft(placesOf(walled[i].Rings[0]))
		for k := range ring {
			p, q := ring[k], ring[(k+1)%len(ring)]
			// what of the side the block's other cells' sides lie along
			var shared [][2]float32
			for _, j := range block {
				if j == i || !near(walled[i].Box, walled[j].Box) {
					continue
				}
				other := walled[j].Rings[0]
				for o := range other {
					if from, to, ok := along(p, q, other[o].At,
						other[(o+1)%len(other)].At); ok {
						shared = append(shared, [2]float32{from, to})
					}
				}
			}
			slices.SortFunc(shared, func(x, y [2]float32) int {
				return cmpf(x[0], y[0])
			})
			t := float32(0)
			at := func(s float32) geom.Vec { return geom.NewVec(p.X+(q.X-p.X)*s, p.Y+(q.Y-p.Y)*s) }
			for _, s := range shared {
				if s[0] > t {
					pieces = append(pieces, piece{at(t), at(s[0])})
				}
				t = max(t, s[1])
			}
			if t < 1 {
				pieces = append(pieces, piece{at(t), q})
			}
		}
	}
	// the pieces joined end to end, each to the one starting nearest where it ends
	used := make([]bool, len(pieces))
	var best []geom.Vec
	area := float32(0)
	for first := range pieces {
		if used[first] {
			continue
		}
		var ring []geom.Vec
		k := first
		for {
			used[k] = true
			ring = append(ring, pieces[k].a)
			next, gap := -1, float32(5*blockNear)
			for j, o := range pieces {
				if d := apart(pieces[k].b, o.a); (!used[j] || j == first) && d <= gap {
					next, gap = j, d
				}
			}
			if next < 0 {
				return nil, false
			}
			if next == first {
				break
			}
			k = next
		}
		if a := twiceArea(ring); a > area {
			best, area = ring, a
		}
	}
	return best, best != nil
}

// turnedLeft is a ring turning left, the way it runs or turned round
func turnedLeft(ring []geom.Vec) []geom.Vec {
	if twiceArea(ring) < 0 {
		slices.Reverse(ring)
	}
	return ring
}

func twiceArea(ring []geom.Vec) float32 {
	var a float32
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		a += p.X*q.Y - q.X*p.Y
	}
	return a
}

func cmpf(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// hullOf is the places in ring of the corners its hull turns at, in the ring's order
func hullOf(ring []geom.Vec) []int {
	idx := make([]int, len(ring))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		if c := cmpf(ring[a].X, ring[b].X); c != 0 {
			return c
		}
		return cmpf(ring[a].Y, ring[b].Y)
	})
	cross := func(o, a, b geom.Vec) float32 {
		return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X)
	}
	var hull []int
	for pass := range 2 {
		start := len(hull)
		for _, i := range idx {
			for len(hull) >= start+2 &&
				cross(ring[hull[len(hull)-2]], ring[hull[len(hull)-1]], ring[i]) <= 0 {
				hull = hull[:len(hull)-1]
			}
			hull = append(hull, i)
		}
		hull = hull[:len(hull)-1]
		if pass == 0 {
			slices.Reverse(idx)
		}
	}
	slices.Sort(hull)
	return slices.Compact(hull)
}
