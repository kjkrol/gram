package mapfile

import (
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
)

// landBucket is the side of the squares a tile's coastlines' edges are filed by, metres
const landBucket float32 = 64

// Land is the land within a level's coastlines (Coast): the sea lies outside every one.
type Land struct {
	side       float32
	cols, rows int
	tiles      []*landTile
}

// landTile is a tile's coastlines: their edges filed by square, and whether each square's
// middle is land
type landTile struct {
	box        geom.AABB
	cols, rows int
	in         []bool
	start      []int32
	filed      []int32
	a, b       []geom.Vec
}

// Land reads the level's coastlines, a tile of its coarsest tier at a time on every processor;
// nil where the level tells none.
func (l *File) Land() (*Land, error) {
	c := &Land{}
	tier := 0
	side, tiled := l.Tiled()
	if tiled {
		if l.Tier(Overview) {
			tier = Overview
		}
		c.side = side * float32(int(1)<<tier)
	} else {
		c.side = max(l.Width, l.Height)
	}
	c.cols = int(math.Ceil(float64(l.Width / c.side)))
	c.rows = int(math.Ceil(float64(l.Height / c.side)))
	c.tiles = make([]*landTile, c.cols*c.rows)
	errs := make([]error, len(c.tiles))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				c.tiles[i], errs[i] = l.landTile(i%c.cols, i/c.cols, c.side, tier, tiled)
			}
		})
	}
	for i := range c.tiles {
		next <- i
	}
	close(next)
	wg.Wait()
	held := false
	for i, t := range c.tiles {
		if errs[i] != nil {
			return nil, errs[i]
		}
		held = held || t != nil
	}
	if !held {
		return nil, nil
	}
	return c, nil
}

// landTile is the coastlines of the tile at col, row of the tier, nil where it holds none
func (l *File) landTile(col, row int, side float32, tier int, tiled bool) (*landTile, error) {
	lo := geom.NewVec(float32(col)*side, float32(row)*side)
	hi := geom.NewVec(min(lo.X+side, l.Width), min(lo.Y+side, l.Height))
	all := l.Features
	if tiled {
		mid := geom.NewVec((lo.X+hi.X)/2, (lo.Y+hi.Y)/2)
		var err error
		if all, err = l.Within(geom.NewAABB(mid, mid), tier); err != nil {
			return nil, err
		}
	}
	t := &landTile{box: geom.NewAABB(lo, hi)}
	for _, f := range all {
		if f.Kind() != Coast {
			continue
		}
		for _, r := range append([][]geom.Vec{f.Path}, f.Holes...) {
			for j, u := range r {
				if v := r[(j+1)%len(r)]; u != v {
					t.a, t.b = append(t.a, u), append(t.b, v)
				}
			}
		}
	}
	if len(t.a) == 0 {
		return nil, nil
	}
	t.file()
	return t, nil
}

// file files the tile's edges by the squares their boxes meet and tells each square's middle
// land or sea, by the crossings of its row's line to the east
func (t *landTile) file() {
	t.cols = max(int(math.Ceil(float64((t.box.BottomRight.X-t.box.TopLeft.X)/landBucket))), 1)
	t.rows = max(int(math.Ceil(float64((t.box.BottomRight.Y-t.box.TopLeft.Y)/landBucket))), 1)
	n := t.cols * t.rows
	count := make([]int32, n+1)
	each := func(e int, fn func(sq int)) {
		u, v := t.a[e], t.b[e]
		c0, r0 := t.square(geom.NewVec(min(u.X, v.X), min(u.Y, v.Y)))
		c1, r1 := t.square(geom.NewVec(max(u.X, v.X), max(u.Y, v.Y)))
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				fn(r*t.cols + c)
			}
		}
	}
	for e := range t.a {
		each(e, func(sq int) { count[sq+1]++ })
	}
	for i := range n {
		count[i+1] += count[i]
	}
	t.start = count
	t.filed = make([]int32, count[n])
	next := slices.Clone(count[:n])
	for e := range t.a {
		each(e, func(sq int) {
			t.filed[next[sq]] = int32(e)
			next[sq]++
		})
	}
	t.in = make([]bool, n)
	var xs []float32
	for r := range t.rows {
		y := t.box.TopLeft.Y + (float32(r)+0.5)*landBucket
		xs = xs[:0]
		for e := range t.a {
			u, v := t.a[e], t.b[e]
			if (u.Y > y) != (v.Y > y) {
				xs = append(xs, u.X+(y-u.Y)*(v.X-u.X)/(v.Y-u.Y))
			}
		}
		slices.Sort(xs)
		for c := range t.cols {
			x := t.box.TopLeft.X + (float32(c)+0.5)*landBucket
			west, _ := slices.BinarySearchFunc(xs, x, func(v, x float32) int {
				if v <= x {
					return -1
				}
				return 1
			})
			t.in[r*t.cols+c] = (len(xs)-west)%2 == 1
		}
	}
}

func (t *landTile) square(at geom.Vec) (int, int) {
	c := int((at.X - t.box.TopLeft.X) / landBucket)
	r := int((at.Y - t.box.TopLeft.Y) / landBucket)
	return min(max(c, 0), t.cols-1), min(max(r, 0), t.rows-1)
}

// Holds reports whether at lies within a coastline: a tile holding none is the sea's.
func (c *Land) Holds(at geom.Vec) bool {
	col, row := int(at.X/c.side), int(at.Y/c.side)
	if at.X < 0 || at.Y < 0 || col >= c.cols || row >= c.rows {
		return false
	}
	t := c.tiles[row*c.cols+col]
	if t == nil {
		return false
	}
	col, row = t.square(at)
	sq := row*t.cols + col
	in := t.in[sq]
	mid := geom.NewVec(t.box.TopLeft.X+(float32(col)+0.5)*landBucket,
		t.box.TopLeft.Y+(float32(row)+0.5)*landBucket)
	for _, e := range t.filed[t.start[sq]:t.start[sq+1]] {
		if landCrossing(at, mid, t.a[e], t.b[e]) {
			in = !in
		}
	}
	return in
}

// landCrossing reports whether the stretch from p to q crosses the edge from a to b, a corner
// on either line counted to one side of it
func landCrossing(p, q, a, b geom.Vec) bool {
	side := func(o, u, v geom.Vec) bool {
		return float64(u.X-o.X)*float64(v.Y-o.Y)-float64(u.Y-o.Y)*float64(v.X-o.X) > 0
	}
	return side(a, b, p) != side(a, b, q) && side(p, q, a) != side(p, q, b)
}
