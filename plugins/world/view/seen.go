package view

import (
	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
)

// Grid is a world's grid of sectors as a View hands it to what draws: how many and how many in a
// row (the sector i lies at column i % Cols, row i / Cols), each one's rectangle, the one a point
// lies in and the world's ladder.
type Grid interface {
	Len() int
	Cols() int
	Box(i int) geom.AABB
	Of(x, y float32) int
	Ladder() lod.Ladder
}

// Sectors is a world's Grid and the level a camera sees each sector at, the level it is ticked at
// or coarser (the level ticked for a camera that is no observer). The levels change as the world
// ticks: a View asks them as it is refreshed, and what draws reads them from the View.
type Sectors interface {
	Grid
	Level(cam camera.Camera, i int) lod.Level
}

// Scaled is Sectors telling for a camera how many shown pixels a world unit spans at each
// sector, the number its level is found from before the frame budget's shift.
type Scaled interface {
	Scale(cam camera.Camera, i int) float32
}

// NewSeen is a View of what cam shows of a world cut into sectors: the sectors its picture
// covers within its sight, each at its level, and the entities in them.
func NewSeen(cam camera.Camera, sectors Sectors) *View {
	v := &View{cam: cam, sectors: sectors, levels: make([]lod.Level, sectors.Len()),
		unshifted: make([]lod.Level, sectors.Len()), scales: make([]float32, sectors.Len())}
	v.add = v.In.Add
	return v
}

// Level is how fully what stands at the world point (x, y) is drawn: the level the camera sees
// its sector at, shifted coarser by its LevelShift (camera.Shifted) to lod.L5 at most but never
// from lod.Standard or finer, lod.Omitted off the picture or past the sight; lod.Standard in a
// View of no sectors.
func (v *View) Level(x, y float32) lod.Level {
	if v.sectors == nil {
		return lod.Standard
	}
	return v.levels[v.sectors.Of(x, y)]
}

// Sectors calls each with every sector seen, its index in the Grid, its rectangle and its level,
// short of lod.Omitted; a View of no sectors has none.
func (v *View) Sectors(each func(i int, box geom.AABB, level lod.Level)) {
	for i, l := range v.levels {
		if l != lod.Omitted {
			each(i, v.sectors.Box(i), l)
		}
	}
}

// Unshifted is the level the camera sees the sector i at before its LevelShift (camera.Shifted),
// lod.Omitted where the View does not see it.
func (v *View) Unshifted(i int) lod.Level { return v.unshifted[i] }

// Seen is how many sectors the View holds the level of: the grid's, none in a world of none.
func (v *View) Seen() int { return len(v.levels) }

// LevelOf is the level of the sector i, Omitted where the View does not see it.
func (v *View) LevelOf(i int) lod.Level { return v.levels[i] }

// Scale is how many shown pixels a world unit spans at the sector i through the camera, the
// number its level was found from before the frame budget's shift; 0 where the View does not
// see it.
func (v *View) Scale(i int) float32 { return v.scales[i] }

// Grid is the world's sectors the View sees, nil in a world of none.
func (v *View) Grid() Grid { return v.sectors }

// Fog is how far into the fog before the camera's sight the world point (x, y) lies, 0 short of
// it to 1 at the sight's end.
func (v *View) Fog(x, y float32) float32 {
	if !v.sighted || v.fog <= 0 {
		return 0
	}
	from := v.sight - v.fog
	dx, dy := x-v.from.X, y-v.from.Y
	d2 := dx*dx + dy*dy
	// the root only within the band: most of a frame lies short of it
	if d2 <= from*from {
		return 0
	}
	if d2 >= v.sight*v.sight {
		return 1
	}
	t := (f32.Sqrt(d2) - from) / v.fog
	return t * t * (3 - 2*t)
}

// Fogging is the fog before the camera's sight ends as a shader takes it: from where (x, y), where
// it begins and where it ends; all zero without a sight.
func (v *View) Fogging() [4]float32 {
	if !v.sighted {
		return [4]float32{}
	}
	return [4]float32{v.from.X, v.from.Y, v.sight - v.fog, v.sight}
}

// the sectors the camera's picture covers within its sight, at their levels, and who is in them
// and in the picture's bounds; a camera bounding what it shows is asked of those within its reach
// alone, along a row of a world that does not wrap of the first and the last it shows
func (v *View) see(space *aabbworld.Space) {
	ladder := v.sectors.Ladder()
	v.sight, v.fog = ladder.Sight*camera.SightOf(v.cam), ladder.Fog
	x, y, ok := camera.Viewpoint(v.cam)
	v.from, v.sighted = geom.NewVec(x, y), ok && v.sight > 0
	v.Bounds, v.Culled = v.cam.Bounds(), true
	v.In.Clear()
	for i := range v.levels {
		v.levels[i] = lod.Omitted
		v.unshifted[i] = lod.Omitted
		v.scales[i] = 0
	}
	// the frame budget's shift is the picture's alone, the tick's marks unshifted; it hides
	// nothing, hiding being the ladder's, and leaves what is seen at Standard or finer full
	shift := camera.LevelShiftOf(v.cam)
	// a grid's sectors, none larger than its first
	first := v.sectors.Box(0)
	reach, ok := camera.ReachOf(v.cam, first.BottomRight.X-first.TopLeft.X,
		first.BottomRight.Y-first.TopLeft.Y)
	if !ok || !(reach.TopLeft.X <= reach.BottomRight.X && reach.TopLeft.Y <= reach.BottomRight.Y) {
		for i := range v.levels {
			v.take(space, i, shift, true)
		}
		return
	}
	cfg := space.Config
	cols := v.sectors.Cols()
	var across, down [3][2]int
	xs := spans(&across, reach.TopLeft.X, reach.BottomRight.X, float32(cfg.Width),
		cfg.Edges.WrapsX(), cols, func(at float32) int { return v.sectors.Of(at, 0) })
	ys := spans(&down, reach.TopLeft.Y, reach.BottomRight.Y, float32(cfg.Height),
		cfg.Edges.WrapsY(), v.sectors.Len()/cols,
		func(at float32) int { return v.sectors.Of(0, at) / cols })
	runs := !cfg.Edges.WrapsX() && !cfg.Edges.WrapsY()
	for _, rows := range ys {
		for r := rows[0]; r <= rows[1]; r++ {
			for _, span := range xs {
				i, j := r*cols+span[0], r*cols+span[1]
				if !runs {
					for ; i <= j; i++ {
						v.take(space, i, shift, true)
					}
					continue
				}
				for i <= j && !v.cam.Visible(v.sectors.Box(i)) {
					i++
				}
				for j > i && !v.cam.Visible(v.sectors.Box(j)) {
					j--
				}
				for ; i <= j; i++ {
					v.take(space, i, shift, false)
				}
			}
		}
	}
}

// the spans of the n sectors along an axis of a world size long, wrapping where wraps says, that
// meet [lo, hi] or its copies a world away, apart and in order; index is the sector of a point
// along it
func spans(
	dst *[3][2]int,
	lo, hi, size float32,
	wraps bool,
	n int,
	index func(at float32) int,
) [][2]int {
	out := dst[:0]
	if wraps && hi-lo >= size {
		return append(out, [2]int{0, n - 1})
	}
	for _, by := range [3]float32{-size, 0, size} {
		if by != 0 && !wraps {
			continue
		}
		a, b := max(lo+by, 0), min(hi+by, size)
		if a > b {
			continue
		}
		// a sector touching the reach and one a rounding off it are asked too
		from, to := min(max(index(a)-1, 0), n-1), min(max(index(b)+1, 0), n-1)
		if k := len(out); k > 0 && from <= out[k-1][1]+1 {
			out[k-1][1] = max(out[k-1][1], to)
			continue
		}
		out = append(out, [2]int{from, to})
	}
	return out
}

// has sector i seen at its level and who is in it and in the picture's bounds found, unless its
// level hides it or, where asked, the camera does not show it
func (v *View) take(space *aabbworld.Space, i int, shift lod.Level, ask bool) {
	seen := v.sectors.Level(v.cam, i)
	level := seen
	if level > lod.Standard && level < lod.Omitted {
		level += min(shift, lod.Omitted-1-level)
	}
	if level == lod.Omitted {
		return
	}
	box := v.sectors.Box(i)
	if ask && !v.cam.Visible(box) {
		return
	}
	v.levels[i] = level
	v.unshifted[i] = seen
	if scaled, ok := v.sectors.(Scaled); ok {
		v.scales[i] = scaled.Scale(v.cam, i)
	} else {
		v.scales[i] = camera.ScaleShown(v.cam, (box.TopLeft.X+box.BottomRight.X)/2,
			(box.TopLeft.Y+box.BottomRight.Y)/2, 0)
	}
	// on a torus the bounds may run past the world's edge: their copies a world away meet the
	// sectors across the seam
	cfg := space.Config
	wx, wy := float32(cfg.Width), float32(cfg.Height)
	for kx := -1; kx <= 1; kx++ {
		for ky := -1; ky <= 1; ky++ {
			if kx != 0 && !cfg.Edges.WrapsX() || ky != 0 && !cfg.Edges.WrapsY() {
				continue
			}
			by := geom.NewVec(float32(kx)*wx, float32(ky)*wy)
			seen := geom.NewAABB(v.Bounds.TopLeft.Add(by), v.Bounds.BottomRight.Add(by))
			if in, ok := overlap(box, seen); ok {
				space.Query(in, aabbworld.AnyCapability, v.add)
			}
		}
	}
}

// the part of a within b, false where they do not meet
func overlap(a, b geom.AABB) (geom.AABB, bool) {
	tl := geom.NewVec(max(a.TopLeft.X, b.TopLeft.X), max(a.TopLeft.Y, b.TopLeft.Y))
	br := geom.NewVec(min(a.BottomRight.X, b.BottomRight.X), min(a.BottomRight.Y, b.BottomRight.Y))
	return geom.NewAABB(tl, br), tl.X < br.X && tl.Y < br.Y
}
