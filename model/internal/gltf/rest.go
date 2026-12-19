package gltf

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Hung is a part of the file hung on a hinge: where the Hinge lies and the Tip the part comes
// down on the ground by, as the file is made. Upright, it is a door's leaf, turning about the
// upright line through its hinge, with no tip.
type Hung struct {
	Hinge   [3]float32
	Tip     [3]float32
	Upright bool
}

// what the name of a node the file rests by begins with, in any case
const resting = "rest"

// rests finds the nodes the file rests by, drawn in nothing and named from "rest": one hanging
// on nothing, or on what hangs on nothing, is a point of the file whole; one hanging on a part
// of it, which hangs on something itself, is the tip that part comes down by on its own origin
func (r *reader) rests() error {
	r.hinge = -1
	for i, n := range r.doc.Nodes {
		if n.Mesh != nil || !strings.HasPrefix(strings.ToLower(n.Name), resting) {
			continue
		}
		at := origin(r.rest[i])
		p := r.hangs[i]
		if p < 0 || r.hangs[p] < 0 {
			r.out.Rests = append(r.out.Rests, at)
			continue
		}
		if r.hinge >= 0 {
			return fmt.Errorf("gltf: the nodes %q and %q each rest a part of the file, which "+
				"hangs one part by one point", r.doc.Nodes[r.hinge].Name, r.doc.Nodes[p].Name)
		}
		hung := &Hung{Hinge: origin(r.rest[p]), Tip: at}
		if math.Hypot(float64(at[0]-hung.Hinge[0]), float64(at[2]-hung.Hinge[2])) < 1e-6 {
			return errors.New("gltf: a part rests by a point straight under its origin, which " +
				"it turns about")
		}
		r.hinge, r.out.Hung = p, hung
	}
	return nil
}

func origin(m mat4) [3]float32 {
	return [3]float32{float32(m[12]), float32(m[13]), float32(m[14])}
}

// under reports whether the node at is the node top or hangs on it
func (r *reader) under(at, top int) bool {
	for hops := 0; at >= 0 && hops <= len(r.hangs); at, hops = r.hangs[at], hops+1 {
		if at == top {
			return true
		}
	}
	return false
}

// pivot is where the part turns and the level line it turns about, its tip rising as it turns
// by more, or the upright line a leaf turns about: the file's y is up
func (h Hung) pivot() (at, axis [3]float64) {
	if h.Upright {
		return [3]float64{float64(h.Hinge[0]), float64(h.Hinge[1]), float64(h.Hinge[2])},
			[3]float64{0, 1, 0}
	}
	dx, dz := float64(h.Tip[0]-h.Hinge[0]), float64(h.Tip[2]-h.Hinge[2])
	long := math.Hypot(dx, dz)
	return [3]float64{float64(h.Hinge[0]), float64(h.Hinge[1]), float64(h.Hinge[2])},
		[3]float64{-dz / long, 0, dx / long}
}

// about is a turn by angle about the line through at along axis, a unit
func about(at, axis [3]float64, angle float64) mat4 {
	s, c := math.Sincos(angle)
	x, y, z := axis[0], axis[1], axis[2]
	m := mat4{
		c + (1-c)*x*x, (1-c)*x*y + s*z, (1-c)*x*z - s*y, 0,
		(1-c)*x*y - s*z, c + (1-c)*y*y, (1-c)*y*z + s*x, 0,
		(1-c)*x*z + s*y, (1-c)*y*z - s*x, c + (1-c)*z*z, 0,
		0, 0, 0, 1,
	}
	for r := range 3 {
		m[12+r] = at[r] - (m[r]*at[0] + m[4+r]*at[1] + m[8+r]*at[2])
	}
	return m
}
