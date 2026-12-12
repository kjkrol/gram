package sector

import "github.com/kjkrol/aabbworld/geom"

// Counts counts the changes of something lying in the world by the sectors they touch: whoever
// keeps something worked out of what lies in a place works it out anew as the count over it
// moves, and nothing as a change falls elsewhere. The counts only grow.
type Counts struct {
	grid *Grid
	at   []uint64
	all  uint64
	any  uint64
}

// NewCounts is the counts over a grid's sectors, all zero; a nil grid is a world of one.
func NewCounts(grid *Grid) *Counts {
	n := 1
	if grid != nil {
		n = grid.Len()
	}
	return &Counts{grid: grid, at: make([]uint64, n)}
}

// Touch counts a change in every sector box covers; the sector a box of no size lies in.
func (c *Counts) Touch(box geom.AABB) {
	c.any++
	if i, one := c.one(box); one {
		c.at[i]++
		return
	}
	var buf [16]Part
	for _, part := range c.grid.Cover(box, buf[:0]) {
		c.at[part.Sector]++
	}
}

// TouchAll counts a change of the whole world, wherever it is asked about.
func (c *Counts) TouchAll() {
	c.all++
	c.any++
}

// At is how many times the sector i changed, the whole world's changes not counted in.
func (c *Counts) At(i int) uint64 {
	if i < 0 || i >= len(c.at) {
		return 0
	}
	return c.at[i]
}

// Any is how many times anything changed anywhere.
func (c *Counts) Any() uint64 { return c.any }

// Over is a count moving as any sector box covers changes, or the whole world.
func (c *Counts) Over(box geom.AABB) uint64 {
	if i, one := c.one(box); one {
		return c.all + c.at[i]
	}
	n := c.all
	var buf [16]Part
	for _, part := range c.grid.Cover(box, buf[:0]) {
		n += c.at[part.Sector]
	}
	return n
}

// Round is a count moving as the sector i changes, or what lies within reach of it, or the whole
// world.
func (c *Counts) Round(i int, reach float32) uint64 {
	if c.grid == nil {
		return c.all + c.at[0]
	}
	b := c.grid.Box(i)
	return c.Over(geom.NewAABB(geom.NewVec(b.TopLeft.X-reach, b.TopLeft.Y-reach),
		geom.NewVec(b.BottomRight.X+reach, b.BottomRight.Y+reach)))
}

// one is the sector box lies in whole, where it does
func (c *Counts) one(box geom.AABB) (int, bool) {
	if c.grid == nil {
		return 0, true
	}
	i := c.grid.Of(box.TopLeft.X, box.TopLeft.Y)
	return i, i == c.grid.Of(box.BottomRight.X, box.BottomRight.Y) && !c.grid.wrapX &&
		!c.grid.wrapY || box.TopLeft == box.BottomRight
}

// Seen is Counts as a reader last took them: it tells which places changed since, for a reader
// keeping no count of its own with each thing it keeps. One never taken saw them as they began.
type Seen struct {
	at  []uint64
	all uint64
	any uint64
}

// Moved reports whether any sector box covers changed since the counts were taken, or the whole
// world.
func (s *Seen) Moved(c *Counts, box geom.AABB) bool {
	if s.all != c.all {
		return true
	}
	if s.any == c.any {
		return false
	}
	if i, one := c.one(box); one {
		return s.was(i) != c.at[i]
	}
	var buf [16]Part
	for _, part := range c.grid.Cover(box, buf[:0]) {
		if s.was(part.Sector) != c.at[part.Sector] {
			return true
		}
	}
	return false
}

func (s *Seen) was(i int) uint64 {
	if i >= len(s.at) {
		return 0
	}
	return s.at[i]
}

// Take has the reader see the counts as they stand now.
func (s *Seen) Take(c *Counts) {
	s.at = append(s.at[:0], c.at...)
	s.all, s.any = c.all, c.any
}
