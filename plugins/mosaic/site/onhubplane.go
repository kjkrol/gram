package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// hubBlend is how far along a road its end comes to its junction's plane, metres, and
// hubHolds how far off the plane an arm's end may stand for the junction to lie on it
const (
	hubBlend = 20.0
	hubHolds = 0.005
)

// hubPlane is the plane a junction lies on: its height at a place and its climb along x and y
type hubPlane struct {
	mid          xy
	high, dx, dy float64
}

func (p *hubPlane) at(q xy) float64 {
	return p.high + p.dx*(q.x-p.mid.x) + p.dy*(q.y-p.mid.y)
}

// holds reports whether every arm of a hub ends on the plane
func (p *hubPlane) holds(h *Hub) bool {
	for k, l := range h.Lines {
		mid := xyOf(l[0]).add(xyOf(l[1])).mul(0.5)
		if math.Abs(p.at(mid)-float64(h.Heights[k])) > hubHolds {
			return false
		}
	}
	return true
}

// hubPlaneOf is the plane nearest some places at their heights, level where they lie on a line
func hubPlaneOf(at []xy, high []float64) hubPlane {
	var p hubPlane
	k := float64(len(at))
	for i, q := range at {
		p.mid, p.high = p.mid.add(q.mul(1/k)), p.high+high[i]/k
	}
	var xx, xy, yy, xz, yz float64
	for i, q := range at {
		d, z := q.sub(p.mid), high[i]-p.high
		xx, xy, yy, xz, yz = xx+d.x*d.x, xy+d.x*d.y, yy+d.y*d.y, xz+d.x*z, yz+d.y*z
	}
	if det := xx*yy - xy*xy; math.Abs(det) > 1e-6 {
		p.dx, p.dy = (xz*yy-yz*xy)/det, (yz*xx-xz*xy)/det
	}
	return p
}

// planed lays every junction of the ground's on one plane, the nearest its arms' ends, and
// draws each arm's bed onto it over hubBlend, tilted across as the plane is: the planes by
// junction; one an arm comes to on a plaza lies on the plaza's plane. A junction a road leaves
// for another level and one with an arm that has no bed keep their arms' own heights.
func (o *On) planed(n *roads.Network, off *Off) map[int]hubPlane {
	type end struct{ bed, sec int }
	ends := map[roads.End]end{}
	for i := range o.Beds {
		b := &o.Beds[i]
		ends[roads.End{Stretch: b.Stretch, First: true}] = end{i, 0}
		ends[roads.End{Stretch: b.Stretch}] = end{i, len(b.Sections) - 1}
	}
	type arm struct {
		end
		line [2]geom.Vec
		of   int
	}
	out := map[int]hubPlane{}
	var arms []arm
	for ji := range n.Junctions {
		j := &n.Junctions[ji]
		if j.Level != 0 || j.Refused != "" || len(j.Outline) < 3 || len(j.Arms) == 0 {
			continue
		}
		whole := true
		for _, pi := range j.Places {
			whole = whole && len(deckEndsOf(n, off, pi)) == 0
		}
		var at []xy
		var high []float64
		var own []arm
		// the plaza an arm ends on: the junction lies on its plane with it
		var seat *Plaza
		for _, a := range j.Arms {
			e, ok := ends[a.End]
			if !ok || !whole {
				whole = false
				break
			}
			if p := o.seat(&o.Beds[e.bed], e.sec); p != nil {
				if seat == nil {
					seat = p
				}
				continue
			}
			for _, p := range a.Line {
				at = append(at, xyOf(p))
				high = append(high, float64(o.Beds[e.bed].Sections[e.sec].Height))
			}
			own = append(own, arm{e, a.Line, ji})
		}
		switch {
		case !whole || seat == nil && len(own) < len(j.Arms):
		case seat != nil:
			pl := seat.plane
			out[ji] = hubPlane{mid: pl.mid, high: pl.z, dx: pl.a, dy: pl.b}
			arms = append(arms, own...)
		default:
			out[ji] = hubPlaneOf(at, high)
			arms = append(arms, own...)
		}
	}
	for _, a := range arms {
		p := out[a.of]
		o.Beds[a.bed].onto(&p, a.sec, a.line)
	}
	return out
}

// onto draws a bed's end section onto a plane along the line it ends on, and the sections
// within hubBlend of it, or half the bed, towards it, the less the farther, each tilted
// across the less as it was and the more as the plane is
func (b *Bed) onto(p *hubPlane, end int, line [2]geom.Vec) {
	last := len(b.Bands)
	mid := func(i int) xy {
		s := &b.Sections[i]
		return xyOf(s.At[0]).add(xyOf(s.At[last])).mul(0.5)
	}
	n := len(b.Sections)
	along := make([]float64, n)
	for i := 1; i < n; i++ {
		along[i] = along[i-1] + mid(i).sub(mid(i-1)).len()
	}
	reach := math.Min(hubBlend, along[n-1]/2)
	on := xyOf(line[0]).add(xyOf(line[1])).mul(0.5)
	off := p.at(on) - float64(b.Sections[end].Height)
	for i := range b.Sections {
		w, ref := 1.0, on
		if i != end {
			if reach <= 0 {
				continue
			}
			w, ref = 1-math.Abs(along[i]-along[end])/reach, mid(i)
		}
		if w <= 0 {
			continue
		}
		s := &b.Sections[i]
		tilts := make([]float32, len(s.At))
		for j, v := range s.At {
			d := xyOf(v).sub(ref)
			tilts[j] = float32((1-w)*float64(s.Tilt(j)) + w*(p.dx*d.x+p.dy*d.y))
		}
		s.Height += float32(w * off)
		s.Tilts = tilts
	}
}
