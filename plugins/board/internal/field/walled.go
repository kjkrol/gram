package field

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/collision"
)

// wallHalf is half how thick the walls of a map's walled cell stand where no room on it says
// how thick its own are, world units
const wallHalf = 0.15

// walledCells visits the walls of the walled cells box may meet, a map's or rooms hung on a
// lattice, for a body spanning band: along each one's outline, within it, but where it meets a
// neighbour, its door; as high as the room standing on it, or the wall built on it, else at
// every height. False where visit said to stop.
func (f *Field) walledCells(band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) bool {
	on := true
	f.grid.CellsUnder(box, func(c cell.ID) {
		if on && f.walled.Walled(c) {
			on = f.walledCell(c, band, visit)
		}
	})
	return on
}

func (f *Field) walledCell(c cell.ID, band collision.Band,
	visit func(collide.FieldWall) bool) bool {
	half, reach := float32(wallHalf), collision.Everywhere
	if b := f.cells.BuiltOf(c); b != nil {
		if b.Wall.Height > 0 {
			reach = f.solidBand(c, b.Wall.Height)
		}
		for k := range uint8(cell.Storeys) {
			fl := b.Storey(k)
			if !fl.Room() || !fl.Standing || fl.Width > 0 {
				continue
			}
			reach = collision.Band{Bottom: f32.Inf(-1), Top: f.roomOf(c, *fl).Top}
			if fl.Walls > 0 {
				half = fl.Walls / 2
			}
		}
	}
	if !reach.Meets(band) {
		return true
	}
	f.ring = f.grid.CellOutline(c, f.ring[:0])
	n := len(f.ring)
	twice := float32(0)
	for i, p := range f.ring {
		q := f.ring[(i+1)%n]
		twice += p.X*q.Y - q.X*p.Y
	}
	for i := 0; i < n; i++ {
		// an edge from a corner on to the next the outline turns at
		a := f.ring[i]
		j := i + 1
		for ; j < n && straight(a, f.ring[j], f.ring[(j+1)%n]); j++ {
		}
		b := f.ring[j%n]
		i = j - 1
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		if l == 0 {
			continue
		}
		u := geom.NewVec((b.X-a.X)/l, (b.Y-a.Y)/l)
		in := geom.NewVec(-u.Y*half, u.X*half)
		if twice < 0 {
			in = geom.NewVec(-in.X, -in.Y)
		}
		// the doors in the edge, one after another along it; an edge another walled cell is met
		// across is its building's wall between two of its rooms, which the building stands
		f.gaps = f.gaps[:0]
		for k := range f.grid.Degree(c) {
			p, q := f.grid.Portal(c, k)
			s, t := along(a, u, p), along(a, u, q)
			if f32.Abs(off(a, u, p)) > doorOff || f32.Abs(off(a, u, q)) > doorOff ||
				max(s, t) <= 0 || min(s, t) >= l {
				continue
			}
			if n, ok := f.grid.Toward(c, k); ok && f.walled.Walled(n) {
				s, t = 0, l
			}
			f.gaps = append(f.gaps, [2]float32{max(min(s, t), 0), min(max(s, t), l)})
		}
		from := float32(0)
		for range len(f.gaps) + 1 {
			to, next, open := l, l, collide.Ends(0)
			for _, g := range f.gaps {
				if g[0] >= from && g[0] < to {
					to, next = g[0], g[1]
				}
			}
			// a body clipping a jamb slides on past its end into the door
			if from > 0 {
				open |= collide.EndA
			}
			if to < l {
				open |= collide.EndB
			}
			if to-from > f32.Eps(l) {
				w := collide.FieldWall{
					A:    geom.NewVec(a.X+u.X*from+in.X, a.Y+u.Y*from+in.Y),
					B:    geom.NewVec(a.X+u.X*to+in.X, a.Y+u.Y*to+in.Y),
					Half: half,
					Cell: uint64(c),
					Open: open,
				}
				if !visit(w) {
					return false
				}
			}
			if from = next; from >= l {
				break
			}
		}
	}
	return true
}

// doorOff is how far off an edge of its cell's outline a door's end may lie and be in it
const doorOff = 0.05

// straight reports whether the outline runs straight on through b from a to c
func straight(a, b, c geom.Vec) bool {
	in, out := b.Sub(a), c.Sub(b)
	return f32.Abs(in.X*out.Y-in.Y*out.X) <= 1e-3*f32.Hypot(in.X, in.Y)*f32.Hypot(out.X, out.Y)
}

// along is how far p lies from a the way u, off how far to its side
func along(a, u, p geom.Vec) float32 { return (p.X-a.X)*u.X + (p.Y-a.Y)*u.Y }

func off(a, u, p geom.Vec) float32 { return (p.X-a.X)*u.Y - (p.Y-a.Y)*u.X }
