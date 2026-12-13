package site

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// PadUnder is how far under a building's floor the ground lies level under it, metres: the
// floor is the building's own to draw.
const PadUnder = 0.1

// Stand lays the ground under buildings level, each a Plaza of the kind Building as far under
// its floor as PadUnder: the floor as high as the ground at its door, or at its middle where it
// has none.
func (o *On) Stand(buildings []mapfile.Footprint, ground func(geom.Vec) float32) {
	for _, b := range buildings {
		at := b.Mid
		if b.Wide > 0 {
			at = b.Door
		}
		pad := ground(at) - PadUnder
		corners := b.Outline()
		ring := corners[:]
		if area(xys(ring)) < 0 {
			ring = []geom.Vec{corners[3], corners[2], corners[1], corners[0]}
		}
		p := Plaza{Kind: Building, Square: -1, Park: -1, Building: len(o.Buildings)}
		for i, a := range ring {
			c := ring[(i+1)%len(ring)]
			d := c.Sub(a)
			parts := max(int(xyOf(d).len()/plazaApart+0.999), 1)
			for q := range parts {
				t := float32(q) / float32(parts)
				p.Outline = append(p.Outline, xyOf(geom.NewVec(a.X+d.X*t, a.Y+d.Y*t)).placed())
				p.Heights = append(p.Heights, pad)
			}
		}
		if p.Middle = fanOf(p.Outline, nil); len(p.Middle) == 0 {
			continue
		}
		p.Highs = make([][3]float32, len(p.Middle))
		for q := range p.Highs {
			p.Highs[q] = [3]float32{pad, pad, pad}
		}
		o.Plazas = append(o.Plazas, p)
		o.Buildings = append(o.Buildings, b)
	}
}
