package mosaic

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// shape is a model as the bake lays it: its triangles' corners and the ways out at them, x, y
// and z each, and the box round them
type shape struct {
	at, out []float32
	lo, hi  [3]float32
}

func shapeOf(m model.Mesh) *shape {
	if m.Triangles() == 0 {
		return nil
	}
	s := &shape{at: m.Corners(), out: m.Ways()}
	copy(s.lo[:], s.at)
	copy(s.hi[:], s.at)
	for i, v := range s.at {
		s.lo[i%3] = min(s.lo[i%3], v)
		s.hi[i%3] = max(s.hi[i%3], v)
	}
	for q := range 3 {
		if s.hi[q]-s.lo[q] < f32.Eps(s.hi[q]) {
			return nil
		}
	}
	return s
}

// lay adds the shape's triangles in a kind's look, each corner where at puts it and its way
// out turned as x turns the model's x: its y the way to x's left
func (m *offMesh) lay(k Kind, s *shape, at func(c [3]float32) (corner3, geom.Vec)) {
	for i := 0; i+9 <= len(s.at); i += 9 {
		for c := i; c < i+9; c += 3 {
			p, x := at([3]float32{s.at[c], s.at[c+1], s.at[c+2]})
			m.pos = append(m.pos, p[:]...)
			ox, oy := s.out[c], s.out[c+1]
			m.up = append(m.up, ox*x.X-oy*x.Y, ox*x.Y+oy*x.X, s.out[c+2])
		}
		m.kinds = append(m.kinds, k)
		m.under = append(m.under, m.sunk)
		m.lines = append(m.lines, false)
	}
}

// pier adds the pier's model s along a deck, from from to to across it: as long along the
// deck as it was made, drawn out from low up to top, but for its foot and its top as high as
// ends keeps them where it is that tall
func (m *offMesh) pier(d *site.Deck, s, from, to, low, top float32) {
	p := m.piered
	at, left := d.Along(s)
	run := geom.NewVec(left.Y, -left.X)
	mid := (p.lo[0] + p.hi[0]) / 2
	foot, cap := m.ends[0], m.ends[1]
	kept := foot+cap > 0 && foot+cap < min(p.hi[2]-p.lo[2], top-low)
	m.lay(m.structure, p, func(c [3]float32) (corner3, geom.Vec) {
		across := from + (c[1]-p.lo[1])/(p.hi[1]-p.lo[1])*(to-from)
		h := low + (c[2]-p.lo[2])/(p.hi[2]-p.lo[2])*(top-low)
		if kept {
			switch z := c[2] - p.lo[2]; {
			case z <= foot:
				h = low + z
			case z >= p.hi[2]-p.lo[2]-cap:
				h = top - (p.hi[2] - c[2])
			default:
				h = low + foot + (z-foot)/(p.hi[2]-p.lo[2]-foot-cap)*(top-low-foot-cap)
			}
		}
		return cornerAt(at.Add(mul(left, across)).Add(mul(run, c[0]-mid)), h), run
	})
}

// rails adds the railing's model along a deck's two edges, a stretch after another as long as
// it was made or nearly, its outer face at the edge and its foot on the band there
func (m *offMesh) rails(d *site.Deck) {
	r := m.railed
	if r == nil || len(d.Bands) == 0 {
		return
	}
	long := d.Length()
	count := max(1, int(f32.Round(long/(r.hi[0]-r.lo[0]))))
	first, last := d.Bands[0], d.Bands[len(d.Bands)-1]
	for i := range count {
		s0, s1 := long*float32(i)/float32(count), long*float32(i+1)/float32(count)
		for side := range 2 {
			m.lay(m.railing, r, func(c [3]float32) (corner3, geom.Vec) {
				u := (c[0] - r.lo[0]) / (r.hi[0] - r.lo[0])
				across, lift, turn := last.To-(r.hi[1]-c[1]), last.Lift, float32(1)
				if side == 0 {
					// the same stretch turned about: nothing mirrored
					u, turn = 1-u, -1
					across, lift = first.From+(r.hi[1]-c[1]), first.Lift
				}
				s := s0 + u*(s1-s0)
				at, left := d.Along(s)
				run := geom.NewVec(left.Y*turn, -left.X*turn)
				return cornerAt(at.Add(mul(left, across)),
					d.Height(s, across)+lift+c[2]-r.lo[2]), run
			})
		}
	}
}
