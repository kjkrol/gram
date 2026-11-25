package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	mosaic "github.com/kjkrol/mosaic/plane"
)

// The rules of the places where a road of another level passes over or under one of the
// ground, and of the short stretches by a junction, from the mosaic's proof, in metres.
const (
	// a stretch between a junction and a joint where its cross-section changes keeps a body as
	// long as its carriageway is wide, so many times, or the junction takes it whole
	bodyWidths = 1.0
	// an arm of another level ends so far short of where its carriageway begins to lie over
	// (under) a road of the ground it crosses, sought every overStep along it, and no nearer
	// than its corners need and so far more
	overBack = 0.3
	overStep = 0.25
)

// crossings finds, for every stretch on another level, the stretches of the ground its line
// crosses in plan where they share no place: the roads it passes over or under
func (n *Network) crossings() {
	n.over = map[int][]int{}
	type seg struct{ s, i int }
	grid := map[[2]int][]seg{}
	cell := func(v float64) int { return int(math.Floor(v / crossCell)) }
	cells := func(a, b xy, fn func([2]int)) {
		for gx := cell(min(a.x, b.x)); gx <= cell(max(a.x, b.x)); gx++ {
			for gy := cell(min(a.y, b.y)); gy <= cell(max(a.y, b.y)); gy++ {
				fn([2]int{gx, gy})
			}
		}
	}
	for si, s := range n.Stretches {
		if s.Level != 0 {
			continue
		}
		p := xys(s.Path)
		for i := 0; i+1 < len(p); i++ {
			cells(p[i], p[i+1], func(k [2]int) { grid[k] = append(grid[k], seg{si, i}) })
		}
	}
	for si, s := range n.Stretches {
		if s.Level == 0 {
			continue
		}
		shared := map[point]bool{}
		for _, pi := range s.Places {
			shared[pointOf(xyOf(n.Places[pi].At))] = true
		}
		found := map[int]bool{}
		p := xys(s.Path)
		for i := 0; i+1 < len(p); i++ {
			a, b := p[i], p[i+1]
			cells(a, b, func(k [2]int) {
				for _, g := range grid[k] {
					o := n.Stretches[g.s]
					if found[g.s] || shared[pointOf(xyOf(n.Places[o.Places[0]].At))] ||
						shared[pointOf(xyOf(n.Places[o.Places[1]].At))] {
						continue
					}
					q := xys(o.Path)
					if _, _, ok := meet(a, b, q[g.i], q[g.i+1]); ok {
						found[g.s] = true
						n.over[si] = append(n.over[si], g.s)
					}
				}
			})
		}
	}
}

// body is what must be left of a stretch between the end lines of the junctions at its
// places, bare the least each of them needs along it: as much as its carriageway is wide
// between a junction and a joint where its cross-section changes, but where a road of
// another level ends at either place, bodyLeast otherwise
func (n *Network) body(si int, bare [2]float64) float64 {
	s := n.Stretches[si]
	if bare[0] == 0 && bare[1] == 0 {
		return bodyLeast
	}
	joint := false
	for _, pi := range s.Places {
		p := n.Places[pi]
		if len(p.Onward) > 0 {
			return bodyLeast
		}
		joint = joint || p.Kind == Joint
	}
	if !joint {
		return bodyLeast
	}
	return max(bodyLeast, bodyWidths*2*float64(s.Across.Half()))
}

// portals ends a junction's ground at each of its places where its one road goes on onto
// another level, on the line across the road there, the portal's: never rounded on past the
// place, over what the other level passes over or under, by its own corner or by the corners
// of the place at the inner road's far end
func (n *Network) portals(j int, m met) {
	for _, pi := range n.Junctions[j].Places {
		p := n.Places[pi]
		if len(p.Ends) != 1 || len(p.Onward) == 0 {
			continue
		}
		e := p.Ends[0]
		s := n.Stretches[e.Stretch]
		l := n.outward(e).onward()
		half := float64(s.Across.Half())
		reach := m.reach[e]
		m.corners[cornerOf{pi, 0}] = l.side(l.side(nil, 1, half, reach, 0), -1, half, 0, reach)
		far := End{e.Stretch, !e.First}
		if q := s.Places[side(far)]; s.Inner == j && q != pi {
			n.drawIn(m, q, n.endAt(q, far), float64(s.Length))
		}
	}
}

// overCap is how far along an arm of another level, met at a place with others as arms (in the
// place's own frame), its carriageway runs before it begins to lie over (under) a road of the
// ground it crosses, held short by overBack and no nearer than its corners need; reach where
// it does not before
func (n *Network) overCap(arms []mosaic.Arm, k int, e End, reach float64) float64 {
	ground := n.over[e.Stretch]
	if len(ground) == 0 {
		return reach
	}
	l := n.outward(e)
	half := float64(n.Stretches[e.Stretch].Across.Half())
	under := make([]*line, len(ground))
	for i, g := range ground {
		under[i] = lineOf(xys(n.Stretches[g].Path))
	}
	lies := func(s float64) bool {
		for f := -1.0; f <= 1; f += 0.5 {
			p := l.edge(f, half, s)
			for i, g := range ground {
				if under[i].depth(p, float64(n.Stretches[g].Across.Half())) > 0 {
					return true
				}
			}
		}
		return false
	}
	for s := 0.0; s < reach; s += overStep {
		if lies(s) {
			need := float64(mosaic.Meet(geom.Vec{}, arms, 0, 0).Ends[k]) + overBack
			return min(reach, max(need, s-overBack))
		}
	}
	return reach
}

// capped is an arm's corners drawn in to its end set nearer its place: the corner leaving its
// left edge, head, and the one coming to its right edge, tail, each taken from where it runs
// within the arm's carriageway nearer than the end
func capped(l *line, half, end float64, head, tail []xy) ([]xy, []xy) {
	within := func(q xy) bool {
		s, off := l.foot(q)
		return s <= end+onEdge || math.Abs(off) > half+kerbSlack
	}
	for len(head) > 1 && !within(head[0]) {
		head = head[1:]
	}
	t := len(tail)
	for t > 1 && !within(tail[t-1]) {
		t--
	}
	head = append([]xy{l.edge(1, half, end)}, head...)
	tail = append(append([]xy(nil), tail[:t]...), l.edge(-1, half, end))
	return head, tail
}
