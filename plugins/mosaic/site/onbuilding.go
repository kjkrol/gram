package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// frontMost is how far from a street's walk a building's door, or a wall's middle of one with
// no door, lies at the most for the building to front the street, metres.
const frontMost = 3.0

// Stand lays the ground under buildings level, each a Plaza of the kind Building as far under
// its floor as mapfile.FloorOver: the floor as high as the square it stands by, else as the
// walk of the street it fronts, else as the highest ground under it, brought within reach of
// the footway leading to its door,
// which is laid anew up to its sill as a path, a flight of steps or both; a footway that
// would climb steeper than a flight to it all the same is not laid.
func (o *On) Stand(buildings []mapfile.Footprint, ground func(geom.Vec) float32) {
	st := o.streetsOf()
	led := o.approaches(buildings)
	var gone []int
	// square is how high a building by a square or a car park, a wall of it within frontMost,
	// has its floor: as the square stands by its door there, else by its walls by the
	// square, their mean
	square := func(b mapfile.Footprint) (float32, bool) {
		if p, _ := o.by(xyOf(b.Door), frontMost); p != nil {
			_, to := p.nearest(xyOf(b.Door))
			return float32(p.plane.at(to)), true
		}
		var sum float64
		n := 0
		ring := xys(b.Outline())
		for i, a := range ring {
			d := ring[(i+1)%len(ring)].sub(a)
			parts := max(int(math.Ceil(d.len()/plazaApart)), 1)
			for k := range parts {
				at := a.add(d.mul(float64(k) / float64(parts)))
				if p, _ := o.by(at, frontMost); p != nil {
					_, to := p.nearest(at)
					sum, n = sum+p.plane.at(to), n+1
				}
			}
		}
		return float32(sum / float64(max(n, 1))), n > 0
	}
	for bi, b := range buildings {
		floor, by := square(b)
		if !by {
			floor = floorOf(st, b, ground)
		}
		a, leads := led[bi]
		if leads {
			if within := o.reached(a, floor); o.climbs(a, within) {
				floor = within
			} else {
				leads = false
				gone = append(gone, a.bed)
			}
		}
		pad := floor - mapfile.FloorOver
		ring := slices.Clone(b.Outline())
		if area(xys(ring)) < 0 {
			slices.Reverse(ring)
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
		if leads {
			o.approach(a, b, floor, st)
		}
	}
	slices.Sort(gone)
	for _, bed := range slices.Backward(gone) {
		o.Beds = slices.Delete(o.Beds, bed, bed+1)
	}
	// a door's way is a bed as any: the ground lies by its edges too
	o.tied = o.tiedOf(ground)
}

// floorOf is how high a building's floor stands: as the street's walk nearest its door within
// frontMost, any wall's middle standing for the door of one with none; fronting no street, as
// the highest ground at its corners, its middle and its door
func floorOf(st *streets, b mapfile.Footprint, ground func(geom.Vec) float32) float32 {
	corners := b.Outline()
	doors := []geom.Vec{b.Door}
	if b.Ring != nil && len(b.Doors) > 0 {
		doors = b.Doors
	} else if b.Wide <= 0 {
		doors = doors[:0]
		for i, c := range corners {
			d := corners[(i+1)%len(corners)]
			doors = append(doors, geom.NewVec((c.X+d.X)/2, (c.Y+d.Y)/2))
		}
	}
	near, floor := frontMost, float32(0)
	fronts := false
	for _, d := range doors {
		if z, far, ok := st.beside(xyOf(d), near); ok {
			near, floor, fronts = far, float32(z), true
		}
	}
	if fronts {
		return floor
	}
	floor = ground(b.Mid)
	for _, at := range append(slices.Clone(doors), corners...) {
		floor = max(floor, ground(at))
	}
	return floor
}
