package outline

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/uid"
)

// Outline is what a thing standing for good takes of the world: the ring round it in the world's
// units, its layer, what kind of thing it is, as its plugin named it, and whose it is, the
// zero id the map's own. Outlines of two layers never meet; what a layer is its user says.
type Outline struct {
	Ring  []geom.Vec
	Layer uint8
	Kind  Kind
	Owner uid.UID64
}

// Kind is a kind of outline a plugin named (Register.Kind, Register.Named), the zero none.
type Kind uint8

// Lot names an outline laid in a register, the zero Lot none.
type Lot uint64

// Laid is an outline lying in a register and its name there.
type Laid struct {
	Lot Lot
	Outline
}

// Box is the box round the outline's ring.
func (o Outline) Box() geom.AABB {
	if len(o.Ring) == 0 {
		return geom.AABB{}
	}
	lo, hi := o.Ring[0], o.Ring[0]
	for _, p := range o.Ring[1:] {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	return geom.NewAABB(lo, hi)
}

// Holds reports whether a place lies within the outline's ring.
func (o Outline) Holds(at geom.Vec) bool {
	in := false
	n := len(o.Ring)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := o.Ring[i], o.Ring[j]
		if (a.Y > at.Y) != (b.Y > at.Y) &&
			float64(at.X) < float64(b.X-a.X)*float64(at.Y-a.Y)/float64(b.Y-a.Y)+float64(a.X) {
			in = !in
		}
	}
	return in
}

// Meets reports whether two outlines of one layer share any ground: their rings cross, or one
// lies within the other.
func (o Outline) Meets(other Outline) bool {
	if o.Layer != other.Layer || len(o.Ring) < 3 || len(other.Ring) < 3 {
		return false
	}
	a, b := o.Box(), other.Box()
	if a.BottomRight.X < b.TopLeft.X || b.BottomRight.X < a.TopLeft.X ||
		a.BottomRight.Y < b.TopLeft.Y || b.BottomRight.Y < a.TopLeft.Y {
		return false
	}
	n, m := len(o.Ring), len(other.Ring)
	for i := range n {
		for j := range m {
			if crosses(o.Ring[i], o.Ring[(i+1)%n], other.Ring[j], other.Ring[(j+1)%m]) {
				return true
			}
		}
	}
	return other.Holds(o.Ring[0]) || o.Holds(other.Ring[0])
}

// crosses reports whether the stretches from a to b and from c to d cross
func crosses(a, b, c, d geom.Vec) bool {
	side := func(p, q, r geom.Vec) float64 {
		return float64(q.X-p.X)*float64(r.Y-p.Y) - float64(q.Y-p.Y)*float64(r.X-p.X)
	}
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}

// Band is the ring round a line, half either side of it: the outline of a road, a path or a
// stream along its line.
func Band(line []geom.Vec, half float32) []geom.Vec {
	if len(line) < 2 {
		return nil
	}
	left := make([]geom.Vec, 0, 2*len(line))
	right := make([]geom.Vec, 0, len(line))
	for k, p := range line {
		a, b := line[max(k-1, 0)], line[min(k+1, len(line)-1)]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		l := dx*dx + dy*dy
		if l == 0 {
			continue
		}
		s := float64(half) / math.Sqrt(l)
		nx, ny := float32(-dy*s), float32(dx*s)
		left = append(left, geom.NewVec(p.X+nx, p.Y+ny))
		right = append(right, geom.NewVec(p.X-nx, p.Y-ny))
	}
	for k := len(right) - 1; k >= 0; k-- {
		left = append(left, right[k])
	}
	return left
}
