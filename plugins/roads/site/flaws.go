package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// Flaw is a place where roads as they are drawn break one of their rules: which rule, where
// and by how much, metres, or square metres where the rule counts ground. Open marks a rule
// not yet held by every map, its flaws counted and a level with them baked all the same.
type Flaw struct {
	What string
	At   geom.Vec
	By   float32
	Open bool
}

const (
	flawCrossed = "a junction's outline crosses itself"
	flawWithin  = "a junction's outline runs within an arm's carriageway"
	flawOnward  = "a junction reaches onto a road going on to another level"
)

// flawLeast is how far a rule is broken to be a flaw, metres
const flawLeast = 0.1

// Flaws are the places where the network as it is drawn breaks its rules: a junction's outline
// crossing itself, running within an arm's carriageway short of the arm's end line, or reaching
// onto a road that goes on to another level. None where it holds them all.
func (n *Network) Flaws() []Flaw {
	var out []Flaw
	for ji := range n.Junctions {
		j := &n.Junctions[ji]
		if j.Refused != "" || len(j.Outline) < 3 {
			continue
		}
		at := n.Places[j.Places[0]].At
		if selfCrossed(j.Outline) {
			out = append(out, Flaw{What: flawCrossed, At: at})
		}
		deep, where := 0.0, at
		for _, a := range j.Arms {
			if len(a.Path) < 2 {
				continue
			}
			l := lineOf(xys(a.Path))
			from, way := l.pts[0], l.pts[1].sub(l.pts[0]).unit()
			for _, q := range j.Outline {
				p := xyOf(q)
				s, off := l.foot(p)
				short := s < flawLeast/2 || s > float64(a.Reach)-flawLeast/2
				if short || p.sub(from).dot(way) <= 0 {
					continue
				}
				if d := float64(a.Half) - math.Abs(off); d > deep {
					deep, where = d, q
				}
			}
		}
		if deep > flawLeast {
			out = append(out, Flaw{What: flawWithin, At: where, By: float32(deep), Open: true})
		}
		for _, pi := range j.Places {
			p := n.Places[pi]
			if len(p.Ends) < 2 {
				continue
			}
			for _, o := range p.Onward {
				for _, e := range n.Places[o].Ends {
					// a road going on by a side one of the place's own leaves by is no arm
					away := n.outward(e).away()
					if slices.ContainsFunc(p.Ends, func(own End) bool {
						return n.outward(own).away().dot(away) > onwardApart
					}) {
						continue
					}
					if tip := n.onto(j, e); tip > flawLeast {
						out = append(out, Flaw{What: flawOnward, At: p.At, By: float32(tip),
							Open: len(j.Places) > 1})
					}
				}
			}
		}
	}
	return out
}

// onto is how far a junction's outline reaches past its place along a road going on from it,
// within the road's width
func (n *Network) onto(j *Junction, e End) float64 {
	s := &n.Stretches[e.Stretch]
	if len(s.Path) < 2 {
		return 0
	}
	from, next := xyOf(s.Path[0]), xyOf(s.Path[1])
	if !e.First {
		from, next = xyOf(s.Path[len(s.Path)-1]), xyOf(s.Path[len(s.Path)-2])
	}
	way := next.sub(from).unit()
	half := float64(s.Across.Half())
	tip := 0.0
	for _, q := range j.Outline {
		d := xyOf(q).sub(from)
		if on := d.dot(way); on > tip && math.Abs(d.cross(way)) < half+0.5 {
			tip = on
		}
	}
	return tip
}

// selfCrossed reports whether a ring's sides cross one another
func selfCrossed(p []geom.Vec) bool {
	turn := func(a, b, c geom.Vec) float64 {
		return float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X)
	}
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		for k := i + 2; k < len(p); k++ {
			if i == 0 && k == len(p)-1 {
				continue
			}
			c, d := p[k], p[(k+1)%len(p)]
			if turn(a, b, c)*turn(a, b, d) < 0 && turn(c, d, a)*turn(c, d, b) < 0 {
				return true
			}
		}
	}
	return false
}
