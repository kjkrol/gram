package world

import (
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
)

// how many of the sectors' corners a tick the ground is read again at, in turn
const groundPerTick = 64

// reground reads the ground at every corner of the sectors once, every row then held whole, and
// after that groundPerTick corners a tick in turn, noting the sectors round each whose ground
// moved
func (s *sectors) reground() {
	s.regrounded = s.regrounded[:0]
	if s.ground == nil {
		return
	}
	cols := s.grid.Cols() + 1
	if s.floor == nil {
		s.floor = make([]float32, cols*(s.grid.Rows()+1))
		for k := range s.floor {
			s.floor[k] = s.ground(s.corner(k))
		}
		clear(s.held)
		return
	}
	for range min(groundPerTick, len(s.floor)) {
		k := s.floorNext
		s.floorNext = (k + 1) % len(s.floor)
		if h := s.ground(s.corner(k)); h != s.floor[k] {
			s.floor[k] = h
			c, r := k%cols, k/cols
			for _, d := range [4][2]int{{-1, -1}, {0, -1}, {-1, 0}, {0, 0}} {
				if c+d[0] >= 0 && c+d[0] < cols-1 && r+d[1] >= 0 && r+d[1] < s.grid.Rows() {
					s.regrounded = append(s.regrounded, (r+d[1])*(cols-1)+c+d[0])
				}
			}
		}
	}
	slices.Sort(s.regrounded)
	s.regrounded = slices.Compact(s.regrounded)
}

// corner is the k-th corner of the sectors, Cols()+1 a row, held to the world's edges
func (s *sectors) corner(k int) geom.Vec {
	cols, side := s.grid.Cols(), s.grid.Side()
	last := s.grid.Box(s.grid.Len() - 1).BottomRight
	c, r := k%(cols+1), k/(cols+1)
	return geom.NewVec(min(float32(c)*side, last.X), min(float32(r)*side, last.Y))
}

// floorAt is the ground under (x, y), a point of sector i, as it leans between the sector's
// corners; 0 with no ground
func (s *sectors) floorAt(i int, x, y float32) float32 {
	if s.floor == nil {
		return 0
	}
	cols := s.grid.Cols()
	k := i/cols*(cols+1) + i%cols
	box := s.grid.Box(i)
	u := (x - box.TopLeft.X) / (box.BottomRight.X - box.TopLeft.X)
	v := (y - box.TopLeft.Y) / (box.BottomRight.Y - box.TopLeft.Y)
	a, b := s.floor[k], s.floor[k+1]
	c, d := s.floor[k+cols+1], s.floor[k+cols+2]
	top, bottom := a+(b-a)*u, c+(d-c)*u
	return top + (bottom-top)*v
}

// refloor holds again the sectors of row j whose ground moved this tick, its camera still and
// its lines of sight not parallel; true where a level changed
func (s *sectors) refloor(j int, cam camera.Camera) bool {
	hd := s.holdOf(cam, s.dists[:0])
	s.dists = hd.dists
	changed := false
	for _, i := range s.regrounded {
		nx, ny, dist := s.grid.Nearest(i, hd.x, hd.y)
		if !hd.ok {
			box := s.grid.Box(i)
			nx, ny = (box.TopLeft.X+box.BottomRight.X)/2, (box.TopLeft.Y+box.BottomRight.Y)/2
			dist = 0
		}
		from := s.raw[j][i]
		scale := camera.ScaleShown(cam, nx, ny, s.floorAt(i, nx, ny))
		if level := s.at(&hd, j, i, from, scale, dist); level != from {
			s.raw[j][i] = level
			changed = true
		}
	}
	return changed
}
