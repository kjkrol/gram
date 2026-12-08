package site

import (
	"maps"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	mosaic "github.com/kjkrol/mosaic/plane"
)

// needs is how far along each of a place's ends its junction's corners would reach: with the
// corners rounded and the arms led as wanted, and at the least
type needs struct {
	want, bare []float64
}

// settle works out on one level where every stretch ends short of the junctions at its places,
// takes into a junction the stretches too short to stand between two of them and a ring's,
// gathers the places into junctions and shapes them
func (n *Network) settle(level int, t Table) {
	var mine []int
	for si, s := range n.Stretches {
		if s.Level == level {
			mine = append(mine, si)
		}
	}
	measured := map[int]needs{}
	inner := make([]bool, len(n.Stretches))
	// how far into the rounding and the lead wanted each stretch's ends may go, 1 all the way
	fit := make([][2]float64, len(n.Stretches))
	parent := map[int]int{}
	var find func(int) int
	find = func(p int) int {
		if parent[p] != p {
			parent[p] = find(parent[p])
		}
		return parent[p]
	}
	for changed := true; changed; {
		var places []int
		asked := map[int]bool{}
		for _, si := range mine {
			for _, pi := range n.Stretches[si].Places {
				if _, ok := measured[pi]; !ok && !asked[pi] && n.Places[pi].Kind == Meeting {
					asked[pi] = true
					places = append(places, pi)
				}
			}
		}
		found := make([]needs, len(places))
		each(len(places), func(k int) { found[k] = n.measure(places[k], t) })
		for k, pi := range places {
			measured[pi] = found[k]
		}
		for _, si := range mine {
			s := &n.Stretches[si]
			parent[s.Places[0]], parent[s.Places[1]] = s.Places[0], s.Places[1]
			if inner[si] {
				continue
			}
			if s.Ring {
				inner[si] = true
				continue
			}
			var want, bare [2]float64
			for e, pi := range s.Places {
				if r, ok := measured[pi]; ok {
					k := n.endAt(pi, End{si, e == 0})
					want[e], bare[e] = r.want[k], r.bare[k]
				}
			}
			room := float64(s.Length) - n.body(si, bare)
			w, b := want[0]+want[1], bare[0]+bare[1]
			switch {
			case w <= room:
				s.Set, fit[si] = [2]float32{float32(want[0]), float32(want[1])}, [2]float64{1, 1}
			case b <= room:
				f := (room - b) / (w - b)
				s.Set = [2]float32{
					float32(bare[0] + f*(want[0]-bare[0])),
					float32(bare[1] + f*(want[1]-bare[1])),
				}
				fit[si] = [2]float64{f, f}
			case b > 0 && level != 0:
				// a stretch on another level is no junction's inner road, however short: it
				// stays an arm, set as far as its length lets
				f := math.Max(0, float64(s.Length)-levelLeast) / b
				s.Set = [2]float32{float32(bare[0] * f), float32(bare[1] * f)}
				fit[si] = [2]float64{}
			case b > 0:
				inner[si] = true
			}
		}
		for _, si := range mine {
			if inner[si] {
				s := n.Stretches[si]
				a, b := find(s.Places[0]), find(s.Places[1])
				parent[max(a, b)] = min(a, b)
			}
		}
		meets := map[int]bool{}
		for p := range parent {
			if n.Places[p].Kind == Meeting {
				meets[find(p)] = true
			}
		}
		changed = false
		for p := range parent {
			if meets[find(p)] && n.Places[p].Kind != Meeting {
				n.Places[p].Kind, changed = Meeting, true
			}
		}
	}
	sets := make([][2]float32, len(n.Stretches))
	for _, si := range mine {
		sets[si] = n.Stretches[si].Set
	}
	// a stretch the shaped junctions at its ends leave less than bodyShaped of take it in
	for base := len(n.Junctions); ; {
		n.gather(level, mine, inner, sets, base)
		// a place goes as far into the rounding and the lead as its tightest arm lets it
		fits := map[int]float64{}
		for _, si := range mine {
			s := n.Stretches[si]
			for e, pi := range s.Places {
				if s.Inner >= 0 || n.Places[pi].Kind != Meeting {
					continue
				}
				if f, ok := fits[pi]; !ok || fit[si][e] < f {
					fits[pi] = fit[si][e]
				}
			}
		}
		// a junction's places meet whatever becomes of the others
		meet := make([]met, len(n.Junctions)-base)
		each(len(meet), func(k int) { meet[k] = n.meetings(base+k, t, fits) })
		for k := range meet {
			n.shape(base+k, meet[k])
		}
		full := false
		for _, si := range mine {
			s := n.Stretches[si]
			if set := s.Set[0] + s.Set[1]; s.Inner < 0 && level == 0 && set > 0 &&
				set > s.Length-bodyShaped {
				inner[si], full = true, true
			}
		}
		if !full {
			break
		}
	}
	n.lead(level, mine)
}

// gather makes a level's junctions anew from its places taken together by its inner stretches,
// the stretches set as settling left them
func (n *Network) gather(level int, mine []int, inner []bool, sets [][2]float32, base int) {
	n.Junctions = n.Junctions[:base]
	parent := map[int]int{}
	var find func(int) int
	find = func(p int) int {
		if parent[p] != p {
			parent[p] = find(parent[p])
		}
		return parent[p]
	}
	for _, si := range mine {
		s := &n.Stretches[si]
		s.Inner, s.Set, s.Lead = -1, sets[si], [2]float32{}
		for _, p := range s.Places {
			parent[p] = p
			n.Places[p].Junction = -1
		}
	}
	for _, si := range mine {
		if inner[si] {
			s := n.Stretches[si]
			a, b := find(s.Places[0]), find(s.Places[1])
			parent[max(a, b)] = min(a, b)
		}
	}
	meets := map[int]bool{}
	for p := range parent {
		meets[find(p)] = meets[find(p)] || n.Places[p].Kind == Meeting
	}
	// a place taken into a junction is its place, whatever it was
	by := map[int][]int{}
	for p := range parent {
		if r := find(p); meets[r] {
			n.Places[p].Kind = Meeting
			by[r] = append(by[r], p)
		}
	}
	roots := slices.Sorted(maps.Keys(by))
	for _, r := range roots {
		places := by[r]
		slices.Sort(places)
		j := len(n.Junctions)
		n.Junctions = append(n.Junctions, Junction{Level: level, Places: places})
		for _, p := range places {
			n.Places[p].Junction = j
		}
	}
	for _, si := range mine {
		if s := &n.Stretches[si]; inner[si] {
			j := n.Places[s.Places[0]].Junction
			s.Inner, s.Set = j, [2]float32{}
			n.Junctions[j].Inner = append(n.Junctions[j].Inner, si)
		}
	}
}

// each runs fn for every i under count on every processor: what it works out fn keeps by i
// alone, and reads nothing another i's writes
func each(count int, fn func(i int)) {
	var next atomic.Int64
	var all sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), count) {
		all.Go(func() {
			for i := int(next.Add(1)) - 1; i < count; i = int(next.Add(1)) - 1 {
				fn(i)
			}
		})
	}
	all.Wait()
}

// measure is how far a place's corners reach along its ends
func (n *Network) measure(pi int, t Table) needs {
	arms := n.armsAt(n.Places[pi])
	want := mosaic.Meet(geom.Vec{}, arms, t.corner(), leadWant).Ends
	bare := mosaic.Meet(geom.Vec{}, arms, 0, 0).Ends
	r := needs{want: make([]float64, len(arms)), bare: make([]float64, len(arms))}
	for k := range arms {
		r.want[k], r.bare[k] = float64(want[k]), float64(bare[k])+bareRound+bareLead
	}
	return r
}

func (t Table) corner() float32 {
	if t.Corner > 0 {
		return t.Corner
	}
	return mapfile.DefaultCorner
}

// endAt is which of a place's ends an end is
func (n *Network) endAt(pi int, e End) int {
	return slices.Index(n.Places[pi].Ends, e)
}

// lead is how far each stretch runs straight past its end lines: as far as wanted where it has
// room, alike either side of a joint
func (n *Network) lead(level int, mine []int) {
	for _, si := range mine {
		s := &n.Stretches[si]
		if s.Inner >= 0 {
			continue
		}
		l := min(leadWant, (s.Length-s.Set[0]-s.Set[1])/leadShare)
		s.Lead = [2]float32{max(l, 0), max(l, 0)}
	}
	for pi := range n.Places {
		p := n.Places[pi]
		if p.Kind != Joint || p.Level != level {
			continue
		}
		least := float32(math.Inf(1))
		for _, e := range p.Ends {
			least = min(least, n.Stretches[e.Stretch].Lead[side(e)])
		}
		for _, e := range p.Ends {
			n.Stretches[e.Stretch].Lead[side(e)] = least
		}
	}
}

// side is which of its stretch's two ends an end is
func side(e End) int {
	if e.First {
		return 0
	}
	return 1
}
