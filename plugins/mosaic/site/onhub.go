package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// walkedOf is the kind of ground a junction's arms without lanes bring to it, a pedestrian
// street's before a track's, and which of its arms have lanes; false where none brings any
func walkedOf(n *roads.Network, j *roads.Junction) (Kind, []bool, bool) {
	lanes := make([]bool, len(j.Arms))
	var pedestrian, track bool
	for k, a := range j.Arms {
		for _, s := range n.Stretches[a.End.Stretch].Across.Strips {
			lanes[k] = lanes[k] || s.Kind == roads.Lane
			pedestrian = pedestrian || s.Kind == roads.Pedestrian
			track = track || s.Kind == roads.Track
		}
	}
	switch {
	case pedestrian:
		return Pedestrian, lanes, true
	case track:
		return Track, lanes, true
	}
	return 0, nil, false
}

// part cuts the hub's middle in two for the drawing where a pedestrian street or a track ends
// in it: the carriageway from each arm with lanes to the next round the outline, and the
// mouths of the others, the whole where fewer than two arms have lanes
func (h *Hub) part(n *roads.Network, j *roads.Junction, corners [][]xy) {
	as, lanes, ok := walkedOf(n, j)
	if !ok || len(corners) != len(j.Corners) {
		return
	}
	driven, mouths := partOf(j.Corners, corners, lanes, xys(h.Outline))
	if len(driven) < 3 {
		h.As, h.Walked, h.walks = as, h.Middle, [][]xy{xys(h.Outline)}
		return
	}
	var holes [][]geom.Vec
	for _, is := range h.Islands {
		if inside(driven, centroidOf(xys(is))) {
			holes = append(holes, is)
		}
	}
	cut := fanOf(vecs(driven), holes)
	covered := covering(cut)
	var walked [][3]geom.Vec
	for _, m := range mouths {
		of, ok := cutWhole(vecs(m))
		if !ok {
			return
		}
		walked = append(walked, of...)
	}
	covered += covering(walked)
	whole := math.Abs(ringArea(h.Outline)) / 2
	if len(cut) == 0 || len(walked) == 0 || math.Abs(covered-whole) > 0.02*whole {
		return
	}
	h.As, h.Driven, h.Walked, h.walks = as, cut, walked, mouths
}

// covering is the ground triangles cover, were none to lie on another
func covering(of [][3]geom.Vec) float64 {
	var sum float64
	for _, tr := range of {
		sum += math.Abs(ringArea(tr[:])) / 2
	}
	return sum
}

// cutWhole is a ring as triangles covering it all, as a fan or cut into ears either way round;
// false where neither does
func cutWhole(ring []geom.Vec) ([][3]geom.Vec, bool) {
	whole := math.Abs(ringArea(ring)) / 2
	back := slices.Clone(ring)
	slices.Reverse(back)
	for _, of := range [][][3]geom.Vec{fanOf(ring, nil), cutOf(ring, nil), cutOf(back, nil)} {
		if len(of) > 0 && math.Abs(covering(of)-whole) <= 0.01*whole {
			return of, true
		}
	}
	return nil, false
}

// The rules of a mouth: how far from the carriageway's edge a kerb lies to be a mouth's, how
// far into the junction two edges meet at the least and how they turn there (a sine) to be led
// to their meeting, and the ground a mouth takes at the least, metres.
const (
	mouthOff   = 0.05
	mouthAhead = 0.3
	mouthTurn  = 0.26
	mouthLeast = 0.5
)

// partOf is the ring the carriageway takes of a junction's outline and the rings of the mouths
// left beside it: a corner between two arms with lanes kept whole, the others cut across from
// the one arm with lanes to the next, along their edges to where those meet within the junction
func partOf(of []roads.Corner, corners [][]xy, lanes []bool, outline []xy) (driven []xy,
	mouths [][]xy) {
	n := len(corners)
	start := -1
	for ci := range n {
		if len(corners[ci]) == 0 {
			return nil, nil
		}
		if start < 0 && lanes[of[ci].From] {
			start = ci
		}
	}
	if start < 0 {
		return nil, nil
	}
	add := func(p xy) {
		if k := len(driven); k == 0 || driven[k-1] != p {
			driven = append(driven, p)
		}
	}
	var mouth []xy
	first := 0
	for q := range n {
		ci := (start + q) % n
		c := corners[ci]
		if lanes[of[ci].From] && lanes[of[ci].To] {
			for _, p := range c {
				add(p)
			}
			continue
		}
		if lanes[of[ci].From] {
			mouth, first = nil, ci
		}
		for _, p := range c {
			if k := len(mouth); k == 0 || mouth[k-1] != p {
				mouth = append(mouth, p)
			}
		}
		if !lanes[of[ci].To] {
			continue
		}
		before := corners[(first+n-1)%n]
		after := corners[(ci+1)%n]
		across := acrossOf(mouth, before[len(before)-1], after[0], outline)
		for _, p := range across {
			add(p)
		}
		if m := mouthOf(mouth, across); m != nil {
			mouths = append(mouths, m)
		}
	}
	if k := len(driven); k > 1 && driven[0] == driven[k-1] {
		driven = driven[:k-1]
	}
	return driven, mouths
}

// acrossOf is the carriageway's edge across a mouth, from the kerb's first place to its last:
// along the edges of the arms either side, their end lines from before and to after, to where
// they meet within the outline, else straight; the kerb's places on it kept
func acrossOf(kerb []xy, before, after xy, outline []xy) []xy {
	a, b := kerb[0], kerb[len(kerb)-1]
	via := []xy{a, b}
	da, db := a.sub(before).left().unit(), after.sub(b).left().unit()
	if den := da.cross(db); math.Abs(den) > mouthTurn {
		t := b.sub(a).cross(db) / den
		u := b.sub(a).cross(da) / den
		if x := a.add(da.mul(t)); t > mouthAhead && u > mouthAhead && inside(outline, x) {
			via = []xy{a, x, b}
		}
	}
	lead, trail := 0, len(kerb)-1
	for lead+1 < trail && segDist(kerb[lead+1], a, via[1]) < mouthOff {
		lead++
	}
	for trail-1 > lead && segDist(kerb[trail-1], via[len(via)-2], b) < mouthOff {
		trail--
	}
	out := []xy{a}
	if lead > 0 {
		out = append(out, kerb[lead])
	}
	out = append(out, via[1:len(via)-1]...)
	if trail < len(kerb)-1 {
		out = append(out, kerb[trail])
	}
	return append(out, b)
}

// mouthOf is the ring between a kerb and the carriageway's edge across it, nil where it takes
// next to no ground
func mouthOf(kerb, across []xy) []xy {
	from, to := 0, len(kerb)-1
	for from < to && kerb[from] != across[1] && segDist(kerb[from+1], across[0], across[1]) <
		mouthOff {
		from++
	}
	k := len(across)
	for to > from && kerb[to] != across[k-2] && segDist(kerb[to-1], across[k-2], across[k-1]) <
		mouthOff {
		to--
	}
	ring := append([]xy{}, kerb[from:to+1]...)
	for i := k - 2; i >= 1; i-- {
		if p := across[i]; p != ring[len(ring)-1] && p != ring[0] {
			ring = append(ring, p)
		}
	}
	if len(ring) < 3 || math.Abs(ringArea(vecs(ring)))/2 < mouthLeast {
		return nil
	}
	return ring
}

// Walks reports whether a place of the hub lies in a part of it no carriageway crosses.
func (h *Hub) Walks(at geom.Vec) bool {
	for _, m := range h.walks {
		if inside(m, xyOf(at)) {
			return true
		}
	}
	return false
}
