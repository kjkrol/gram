package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
)

// a square of the ground flatSide a side, counted from the world's corner, whose heights lie
// within the relief's tolerance of one another and which holds nothing of the board is one cell
// of the game's: the largest piece its points of the game's make, but for those reaching past
// flatMost across, the 400 m a cell of empty land may span less a slack for a point a mask
// nearby hides
const (
	flatSide float32 = 256
	flatMost float32 = 384
)

// how far round a square the points of the game's of every rung it is told among lie, metres:
// where two of its points' regions meet, near it, a finer point farther cuts nothing
const flatBand float32 = 64

// the rung the sparser points a square is told among past flatBand begin at: eight times as far
// apart as the finest
const sparseFrom = 3

// flatGroup is the group of the flat square at a column and row, past every group of the
// board's, which its tiles keep in 32 bits
func flatGroup(col, row int) plane.Group {
	return plane.Group(1<<40 | uint64(row)<<20 | uint64(col))
}

// flatten puts the points of the game's among a part's terrain into their flat squares' cells,
// b what of the board the part holds, and gives each such cell's least point, the one it is
// told by. A square is told alike by every part it lies in.
func (g *ground) flatten(i int, terrain []plane.Point, b partBoard) map[plane.Group]geom.Vec {
	box := g.parts[i].box
	c0, r0 := int(box.TopLeft.X/flatSide), int(box.TopLeft.Y/flatSide)
	c1 := int(math.Ceil(float64(box.BottomRight.X/flatSide))) - 1
	r1 := int(math.Ceil(float64(box.BottomRight.Y/flatSide))) - 1
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height))
	square := func(col, row int) geom.AABB {
		return geom.NewAABB(geom.NewVec(float32(col)*flatSide, float32(row)*flatSide),
			geom.NewVec(min(float32(col+1)*flatSide, g.width),
				min(float32(row+1)*flatSide, g.height)))
	}
	// the ground's own points of the game's round the squares: of every rung as far as
	// flatBand, of the sparser rungs alone as far as flatSide, which bound a region the finer
	// would only make smaller
	var near, far []geom.Vec
	asked := false
	around := func() ([]geom.Vec, []geom.Vec) {
		if asked {
			return near, far
		}
		asked = true
		all := geom.NewAABB(square(c0, r0).TopLeft, square(c1, r1).BottomRight)
		areas := []geom.AABB{clip(grown(all, flatBand), world)}
		if holds(box, all) {
			for _, p := range terrain {
				if p.Keep >= g.within {
					near = append(near, p.At)
				}
			}
			areas = band(box, flatBand, world)
		}
		for _, a := range areas {
			for _, p := range plane.Relief(a, g.m.Apart, g.m.Seed, g.m.choosing(), g.m.Rungs) {
				if p.Keep >= g.within {
					near = append(near, p.At)
				}
			}
		}
		for _, p := range plane.Coarse(clip(grown(all, flatSide), world), g.m.Apart, g.m.Seed,
			g.m.choosing(), g.m.Rungs, min(sparseFrom, g.m.Rungs-1)) {
			if p.Keep >= g.within {
				far = append(far, p.At)
			}
		}
		return near, far
	}
	groups := map[geom.Vec]plane.Group{}
	leads := map[plane.Group]geom.Vec{}
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			sq := square(col, row)
			own, held := terrain, []partBoard{b}
			if !holds(box, sq) {
				// a square wider than the part: its own points and what of the board lies in
				// it read whole, as every part it lies in reads them
				own = plane.Relief(sq, g.m.Apart, g.m.Seed, g.m.choosing(), g.m.Rungs)
				held = held[:0]
				for j := range g.parts {
					if j == i {
						held = append(held, b)
					} else if overlaps(g.parts[j].box, sq) {
						held = append(held, g.boardOf(j))
					}
				}
			}
			members, lead := g.flatSquare(sq, own, held, around, world)
			if len(members) == 0 {
				continue
			}
			gr := flatGroup(col, row)
			for _, at := range members {
				groups[at] = gr
			}
			leads[gr] = lead
		}
	}
	for k := range terrain {
		if gr, ok := groups[terrain[k].At]; ok {
			terrain[k].Group = gr
		}
	}
	return leads
}

// flatSquare is the points of the game's of a square that are its cell, and the least of
// them: none where its heights lie farther apart than the relief's tolerance or the board has
// anything in it
func (g *ground) flatSquare(
	sq geom.AABB, terrain []plane.Point, held []partBoard,
	around func() ([]geom.Vec, []geom.Vec), world geom.AABB,
) ([]geom.Vec, geom.Vec) {
	low, high := float32(math.Inf(1)), float32(math.Inf(-1))
	var own []geom.Vec
	for _, p := range terrain {
		if !inSquare(p.At, sq) {
			continue
		}
		low, high = min(low, p.Height), max(high, p.Height)
		if p.Keep >= g.within {
			own = append(own, p.At)
		}
	}
	if len(own) == 0 || high-low > g.within {
		return nil, geom.Vec{}
	}
	// in one order whatever part lies round them, so every part works them out alike
	slices.SortFunc(own, least)
	for _, b := range held {
		for _, pts := range [][]site.Point{b.points, b.plain} {
			for _, p := range pts {
				if inSquare(p.At, sq) {
					return nil, geom.Vec{}
				}
			}
		}
		for _, mask := range b.masks {
			if reaches(mask, sq) {
				return nil, geom.Vec{}
			}
		}
	}
	// the square is told among the same points whatever part it lies in
	round, wide := grown(sq, flatBand), grown(sq, flatSide)
	near, far := around()
	sites := own[:len(own):len(own)]
	for _, at := range near {
		if !inSquare(at, sq) && inSquare(at, round) {
			sites = append(sites, at)
		}
	}
	for _, at := range far {
		if !inSquare(at, round) && inSquare(at, wide) {
			sites = append(sites, at)
		}
	}
	slices.SortFunc(sites[len(own):], least)
	start := clip(wide, world)
	boxes := make([]geom.AABB, len(own))
	in := make([]bool, len(own))
	links := make([][]int, len(own))
	for k, at := range own {
		var across []int
		boxes[k], in[k], across = regionBox(at, sites, start, world)
		for _, j := range across {
			if j < len(own) {
				links[k] = append(links[k], j)
				links[j] = append(links[j], k)
			}
		}
	}
	// the point reaching farthest past the square across the way the cell is too wide goes
	// first, till the cell is no wider than flatMost
	for {
		cell, any := geom.AABB{}, false
		for k := range own {
			if in[k] {
				cell, any = union(cell, boxes[k], any), true
			}
		}
		wide := cell.BottomRight.X-cell.TopLeft.X > flatMost
		tall := cell.BottomRight.Y-cell.TopLeft.Y > flatMost
		if !any || !wide && !tall {
			break
		}
		worst, most := -1, float32(-1)
		for k, at := range own {
			if !in[k] {
				continue
			}
			past := float32(0)
			if wide {
				past = max(past, sq.TopLeft.X-boxes[k].TopLeft.X,
					boxes[k].BottomRight.X-sq.BottomRight.X)
			}
			if tall {
				past = max(past, sq.TopLeft.Y-boxes[k].TopLeft.Y,
					boxes[k].BottomRight.Y-sq.BottomRight.Y)
			}
			if past > most || past == most && before(at, own[worst]) {
				worst, most = k, past
			}
		}
		in[worst] = false
	}
	// a square's points need not lie in one piece: one by its edge may have only other
	// squares' round it. The largest piece is the cell, the rest stand alone.
	piece := make([]int, len(own))
	size := make([]int, len(own))
	lowest := make([]geom.Vec, len(own))
	best := -1
	for k := range own {
		piece[k] = -1
	}
	for k := range own {
		if !in[k] || piece[k] >= 0 {
			continue
		}
		piece[k], lowest[k] = k, own[k]
		for queue := []int{k}; len(queue) > 0; queue = queue[1:] {
			x := queue[0]
			size[k]++
			if before(own[x], lowest[k]) {
				lowest[k] = own[x]
			}
			for _, y := range links[x] {
				if in[y] && piece[y] < 0 {
					piece[y] = k
					queue = append(queue, y)
				}
			}
		}
		if best < 0 || size[k] > size[best] ||
			size[k] == size[best] && before(lowest[k], lowest[best]) {
			best = k
		}
	}
	var members []geom.Vec
	for k, at := range own {
		if in[k] && piece[k] == best {
			members = append(members, at)
		}
	}
	if best < 0 {
		return nil, geom.Vec{}
	}
	return members, lowest[best]
}

// regionBox is the box round the region of a site among others, within a box, and the others
// across its edges: false where the region reaches that box's edge inside the world, so is not
// known whole
func regionBox(at geom.Vec, sites []geom.Vec, box, world geom.AABB) (geom.AABB, bool, []int) {
	type vec struct{ x, y float64 }
	// a corner and the site across the edge from it to the next, -1 the box
	type corner struct {
		v    vec
		over int
	}
	px, py := float64(at.X), float64(at.Y)
	poly := []corner{
		{vec{float64(box.TopLeft.X), float64(box.TopLeft.Y)}, -1},
		{vec{float64(box.BottomRight.X), float64(box.TopLeft.Y)}, -1},
		{vec{float64(box.BottomRight.X), float64(box.BottomRight.Y)}, -1},
		{vec{float64(box.TopLeft.X), float64(box.BottomRight.Y)}, -1},
	}
	var cut []corner
	far := func() float64 {
		most := 0.0
		for _, c := range poly {
			most = max(most, (c.v.x-px)*(c.v.x-px)+(c.v.y-py)*(c.v.y-py))
		}
		return most
	}
	reach := far()
	for j, q := range sites {
		nx, ny := float64(q.X)-px, float64(q.Y)-py
		d := nx*nx + ny*ny
		// a site farther than twice the farthest corner cuts nothing off
		if d == 0 || d > 4*reach {
			continue
		}
		// what lies past half way to the site is the site's
		side := func(v vec) float64 { return (v.x-px)*nx + (v.y-py)*ny - d/2 }
		cross := func(a, b corner, sa, sb float64) vec {
			t := sa / (sa - sb)
			return vec{a.v.x + t*(b.v.x-a.v.x), a.v.y + t*(b.v.y-a.v.y)}
		}
		cut = cut[:0]
		for k, a := range poly {
			b := poly[(k+1)%len(poly)]
			// the edge leaving runs on along the half way, the one coming back in as it ran
			switch sa, sb := side(a.v), side(b.v); {
			case sa <= 0 && sb <= 0:
				cut = append(cut, a)
			case sa < 0:
				cut = append(cut, a, corner{cross(a, b, sa, sb), j})
			case sa == 0:
				cut = append(cut, corner{a.v, j})
			case sb < 0:
				cut = append(cut, corner{cross(a, b, sa, sb), a.over})
			}
		}
		poly, cut = cut, poly
		reach = far()
	}
	lo, hi := vec{math.Inf(1), math.Inf(1)}, vec{math.Inf(-1), math.Inf(-1)}
	var across []int
	for k, c := range poly {
		lo, hi = vec{min(lo.x, c.v.x), min(lo.y, c.v.y)}, vec{max(hi.x, c.v.x), max(hi.y, c.v.y)}
		// an edge shorter than the plane keeps its corners to is none
		n := poly[(k+1)%len(poly)].v
		if c.over >= 0 && math.Hypot(n.x-c.v.x, n.y-c.v.y) > 1e-3 &&
			!slices.Contains(across, c.over) {
			across = append(across, c.over)
		}
	}
	out := geom.NewAABB(geom.NewVec(float32(lo.x), float32(lo.y)),
		geom.NewVec(float32(hi.x), float32(hi.y)))
	whole := (out.TopLeft.X > box.TopLeft.X || box.TopLeft.X <= world.TopLeft.X) &&
		(out.TopLeft.Y > box.TopLeft.Y || box.TopLeft.Y <= world.TopLeft.Y) &&
		(out.BottomRight.X < box.BottomRight.X || box.BottomRight.X >= world.BottomRight.X) &&
		(out.BottomRight.Y < box.BottomRight.Y || box.BottomRight.Y >= world.BottomRight.Y)
	return out, whole, across
}

// band is the ground as far round a box as wide, within the world, as boxes holding none of it
func band(b geom.AABB, wide float32, world geom.AABB) []geom.AABB {
	lo, hi := b.TopLeft, b.BottomRight
	out := lo.Sub(geom.NewVec(wide, wide))
	far := hi.Add(geom.NewVec(wide, wide))
	var areas []geom.AABB
	for _, a := range []geom.AABB{
		geom.NewAABB(out, geom.NewVec(far.X, lo.Y)),
		geom.NewAABB(geom.NewVec(out.X, hi.Y), far),
		geom.NewAABB(geom.NewVec(out.X, lo.Y), geom.NewVec(lo.X, hi.Y)),
		geom.NewAABB(geom.NewVec(hi.X, lo.Y), geom.NewVec(far.X, hi.Y)),
	} {
		if a = clip(a, world); a.TopLeft.X < a.BottomRight.X && a.TopLeft.Y < a.BottomRight.Y {
			areas = append(areas, a)
		}
	}
	return areas
}

func least(a, b geom.Vec) int {
	switch {
	case before(a, b):
		return -1
	case before(b, a):
		return 1
	}
	return 0
}

func union(a, b geom.AABB, any bool) geom.AABB {
	if !any {
		return b
	}
	return geom.NewAABB(
		geom.NewVec(min(a.TopLeft.X, b.TopLeft.X), min(a.TopLeft.Y, b.TopLeft.Y)),
		geom.NewVec(max(a.BottomRight.X, b.BottomRight.X), max(a.BottomRight.Y, b.BottomRight.Y)))
}

// inSquare reports whether a place lies in a square as the relief's points of it do
func inSquare(at geom.Vec, sq geom.AABB) bool {
	return at.X >= sq.TopLeft.X && at.X < sq.BottomRight.X && at.Y >= sq.TopLeft.Y &&
		at.Y < sq.BottomRight.Y
}

func holds(outer, inner geom.AABB) bool {
	return inner.TopLeft.X >= outer.TopLeft.X && inner.TopLeft.Y >= outer.TopLeft.Y &&
		inner.BottomRight.X <= outer.BottomRight.X && inner.BottomRight.Y <= outer.BottomRight.Y
}

func overlaps(a, b geom.AABB) bool {
	return a.TopLeft.X < b.BottomRight.X && b.TopLeft.X < a.BottomRight.X &&
		a.TopLeft.Y < b.BottomRight.Y && b.TopLeft.Y < a.BottomRight.Y
}

func grown(b geom.AABB, by float32) geom.AABB {
	return geom.NewAABB(b.TopLeft.Sub(geom.NewVec(by, by)), b.BottomRight.Add(geom.NewVec(by, by)))
}

func clip(b, to geom.AABB) geom.AABB {
	return geom.NewAABB(
		geom.NewVec(max(b.TopLeft.X, to.TopLeft.X), max(b.TopLeft.Y, to.TopLeft.Y)),
		geom.NewVec(min(b.BottomRight.X, to.BottomRight.X), min(b.BottomRight.Y, to.BottomRight.Y)))
}
