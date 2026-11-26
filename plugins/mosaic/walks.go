package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// The census's measures of the crossings, metres: a lane is cut in two where a cell of it lies
// so far either side of a crossing, and a crossing reaches what lies so far past its kerbs.
const (
	cutBy       = 0.75
	crossReach  = 14.0
	crossSample = 0.25
)

// walksOn reports whether a cell of a kind is made for a pedestrian: a pavement, a footway, a
// square, a pedestrian street, steps, and a crossing where crossings are
func walksOn(k site.Kind, crossings bool) bool {
	switch k {
	case site.Pavement, site.Footway, site.Square, site.Pedestrian, site.Steps:
		return true
	case site.Crossing:
		return crossings
	}
	return false
}

// parts are the walkable cells joined by their neighbours, over every window: each cell's part
// and its area
type parts struct {
	up   map[plane.Group]plane.Group
	area map[plane.Group]float64
}

func (p *parts) root(g plane.Group) plane.Group {
	if p.up == nil {
		p.up, p.area = map[plane.Group]plane.Group{}, map[plane.Group]float64{}
	}
	r, ok := p.up[g]
	if !ok {
		p.up[g] = g
		return g
	}
	for r != g {
		p.up[g] = p.up[r]
		g, r = r, p.up[p.up[r]]
	}
	return g
}

func (p *parts) join(a, b plane.Group) {
	if ra, rb := p.root(a), p.root(b); ra != rb {
		p.up[max(ra, rb)] = min(ra, rb)
	}
}

// count is how many parts there are and the largest's share of their area
func (p *parts) count() (int, float32) {
	sum := map[plane.Group]float64{}
	var all float64
	for g := range p.up {
		r := p.root(g)
		sum[r] += p.area[g]
		all += p.area[g]
	}
	var most float64
	for _, a := range sum {
		most = math.Max(most, a)
	}
	if all == 0 {
		return len(sum), 0
	}
	return len(sum), float32(most / all)
}

// walks joins the walkable cells whose first points lie in the window's core to their
// walkable neighbours, with the crossings and with none, and sums the car parks' areas
func (k *counting) walks(ids map[plane.Group]uid.UID64, c *Census) {
	g, b := k.g, k.b
	group := make(map[uid.UID64]plane.Group, len(ids))
	for gr, id := range ids {
		group[id] = gr
	}
	for gi, a := range k.anchor {
		gr := plane.Group(gi + 1)
		kind := b.Cells[gi].Kind
		if a < 0 || !walksOn(kind, true) && kind != site.CarPark || !k.own(b.Points[a].At) {
			continue
		}
		id, ok := ids[gr]
		if !ok {
			continue
		}
		k.rings = g.plane.Rings(id, k.rings[:0])
		var area float64
		for _, r := range k.rings {
			area += area2(r)
		}
		// a float32's sum in a float64 is exact, the same whatever the windows' order
		area = float64(float32(area))
		if kind == site.CarPark {
			k.parked += area
			continue
		}
		k.near = g.plane.Neighbours(id, k.near[:0])
		for v, with := range [2]bool{true, false} {
			if !walksOn(kind, with) {
				continue
			}
			p := &k.parts[v]
			p.root(gr)
			p.area[gr] += area
			for _, o := range k.near {
				if og, ok := group[o]; ok && walksOn(b.Cells[og-1].Kind, with) {
					p.join(gr, og)
				}
			}
		}
	}
}

// crossings counts the crossings whose cells' first points lie in the window's core: by the
// sides of their road a walkable cell is reached on straight out from their middle, and what
// each costs, its cell and one more of every strip it cuts in two: a lane with a cell of it
// either side, the green strip a link of its footway's goes through, the land between roads
// its own cell goes on through
func (k *counting) crossings(ids map[plane.Group]uid.UID64, c *Census) {
	g, b, n := k.g, k.b, k.n
	group := make(map[uid.UID64]plane.Group, len(ids))
	for gr, id := range ids {
		group[id] = gr
	}
	at := func(p geom.Vec) plane.Group {
		if id, ok := g.plane.CellAt(p); ok {
			return group[id]
		}
		return 0
	}
	for _, gr := range k.crossed {
		a := k.anchor[gr-1]
		if a < 0 || !k.own(b.Points[a].At) {
			continue
		}
		cr := n.Crossings[b.Cells[gr-1].Piece]
		st := n.Stretches[cr.Stretch]
		path := k.path(cr.Stretch)
		total := pathLength(path)
		cost := 1
		for i, sp := range st.Across.Strips {
			if sp.Kind != roads.Lane && sp.Kind != roads.Track {
				continue
			}
			var either [2]plane.Group
			for e, s := range [2]float32{cr.From - cutBy, cr.To + cutBy} {
				p, ok := beside(path, s, sp.Offset)
				if s < 0 || s > total || !ok {
					continue
				}
				if o := at(p); o != 0 {
					if oc := b.Cells[o-1]; oc.Stretch == cr.Stretch && oc.Strip == i &&
						(oc.Kind == site.Lane || oc.Kind == site.Track) {
						either[e] = o
					}
				}
			}
			if either[0] != 0 && either[1] != 0 && either[0] != either[1] {
				cost++
			}
		}
		mid, way := pathFrame(path, (cr.From+cr.To)/2)
		left := geom.NewVec(-way.Y, way.X)
		reached := 0
		for side, sign := range [2]float32{-1, 1} {
			kerb := kerbOf(st.Across, sign)
			refuge := false
			for d := float32(crossSample); d <= kerb+crossReach; d += crossSample {
				o := at(geom.NewVec(mid.X+left.X*sign*d, mid.Y+left.Y*sign*d))
				if o == 0 {
					break
				}
				if o == gr {
					refuge = refuge || d > kerb+crossSample
					continue
				}
				kind := b.Cells[o-1].Kind
				if kind == site.Crossing {
					continue
				}
				if walksOn(kind, false) {
					reached++
					// a link: its footway's cell straight past the kerb, through the green strip
					if kind == site.Footway && cr.Sides[side] == roads.ToLink && d < kerb+1 {
						cost++
					}
				}
				break
			}
			if refuge {
				cost++
			}
		}
		c.Crossings[min(reached, 2)]++
		c.Cost += cost
		c.Costliest = max(c.Costliest, cost)
		if cost > 2 {
			c.Dearer++
		}
	}
}

// kerbOf is how far from its road's line a cross-section's kerb lies on a side, the left as the
// world lies where side > 0
func kerbOf(a roads.Across, side float32) float32 {
	var most float32
	for _, s := range a.Strips {
		if s.Kind.Within() {
			most = max(most, s.Offset*side+s.Width/2)
		}
	}
	return most
}

// pathFrame is the place s along a path and the way it runs there
func pathFrame(path []geom.Vec, s float32) (geom.Vec, geom.Vec) {
	var run float32
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if l == 0 {
			continue
		}
		if run+l >= s || k == len(path)-1 {
			t := max(0, min(1, (s-run)/l))
			return geom.NewVec(path[k-1].X+t*d.X, path[k-1].Y+t*d.Y), geom.NewVec(d.X/l, d.Y/l)
		}
		run += l
	}
	return path[0], geom.NewVec(1, 0)
}

func pathLength(path []geom.Vec) float32 {
	var l float32
	for k := 1; k < len(path); k++ {
		d := path[k].Sub(path[k-1])
		l += float32(math.Hypot(float64(d.X), float64(d.Y)))
	}
	return l
}
