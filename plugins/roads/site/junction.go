package site

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"github.com/kjkrol/aabbworld/geom"
	mosaic "github.com/kjkrol/mosaic/plane"
)

// Junction is places of one level gathered with the short roads between them, its inner
// roads, and its shape: where each arm ends, the kerbs round its corners from arm to arm, its
// outline and its islands. A junction that cannot be shaped says why and has its arms alone.
type Junction struct {
	Level  int
	Places []int
	// Arms are the stretches leaving it, in the order its outline meets them; Inner the
	// stretches within it.
	Arms  []Arm
	Inner []int
	// Corners are the kerbs from each arm's end to the next's, Corners[k] from Arms[k] to
	// Arms[k+1]; Outline is them all, the arms' end lines between, the junction on its left.
	Corners []Corner
	Outline []geom.Vec
	// Islands are the ground its roads close round within it, each the junction on its left.
	Islands [][]geom.Vec
	// Ring is the roundabout it is, nil for none; Refused why it has no shape, empty where it
	// has one.
	Ring    *Ring
	Refused string
}

// Arm is a stretch leaving a junction: its end at one of the junction's places, its line from
// there outward, the carriageway's half width, how far along the line the junction reaches and
// the end line across it there, from the carriageway's right edge to its left.
type Arm struct {
	End   End
	Place int
	Path  []geom.Vec
	Half  float32
	Reach float32
	Line  [2]geom.Vec
}

// Corner is a kerb of a junction from an arm's end round to the next arm's, the junction on
// its left.
type Corner struct {
	From, To int
	Path     []geom.Vec
}

// Ring is a roundabout: its ring closed round its island, the sectors a ring's carriageway is
// cut into, one an arm's place, each beginning at a cut, an angle round the centre.
type Ring struct {
	Closed bool
	Centre geom.Vec
	Island []geom.Vec
	Cuts   []float32
}

// Sector is the sector of the ring a place lies in.
func (r *Ring) Sector(at geom.Vec) int {
	if len(r.Cuts) == 0 {
		return 0
	}
	a := float32(math.Atan2(float64(at.Y-r.Centre.Y), float64(at.X-r.Centre.X)))
	for a < r.Cuts[0] {
		a += 2 * math.Pi
	}
	for a >= r.Cuts[0]+2*math.Pi {
		a -= 2 * math.Pi
	}
	k := sort.Search(len(r.Cuts), func(i int) bool { return r.Cuts[i] > a })
	return k - 1
}

// corner of a junction's place: the k-th of the place's corners, after its k-th end
type cornerOf struct{ place, k int }

// met is a junction's places met: each corner's path, how far each arm reaches and how long
// each place's arms keep straight before their ends
type met struct {
	corners map[cornerOf][]xy
	reach   map[End]float64
	lead    map[int]float64
}

// shape works a junction's shape out of its places' meetings (meetings), each by the mosaic's
// Meet, its arms ending where their stretches let them: the meetings composed along the inner
// roads; a junction whose outline crosses itself so takes in the stretches between two of its
// places and is composed again, and one crossing itself still is composed with two arms meeting
// amid them where either reaches into the other, its outline its widest loop
func (n *Network) shape(j int, m met) {
	n.compose(j, m, false)
	if n.Junctions[j].Refused != "" && n.swallow(j) {
		n.compose(j, m, false)
	}
	if n.Junctions[j].Refused != "" {
		n.compose(j, m, true)
	}
	if n.Junctions[j].Refused == "" {
		n.ring(j)
	}
}

// meetings meets each of a junction's places, its corners rounded and its arms led as far as
// its stretches have room for
func (n *Network) meetings(j int, t Table, fit map[int]float64) met {
	m := met{corners: map[cornerOf][]xy{}, reach: map[End]float64{}, lead: map[int]float64{}}
	for _, pi := range n.Junctions[j].Places {
		p := n.Places[pi]
		f, ok := fit[pi]
		if !ok {
			f = 1
		}
		radius := bareRound + f*(float64(t.corner())-bareRound)
		m.lead[pi] = bareLead + f*(leadWant-bareLead)
		arms := n.armsAt(p)
		ends := n.through(p)
		mt := mosaic.Meet(geom.Vec{}, n.armsOf(p, ends), float32(radius), float32(m.lead[pi]))
		corners := make([][]xy, len(ends))
		for i := range ends {
			corners[i] = moved(mt.Corners[i], xyOf(p.At))
		}
		// a road going on ends at the place, on the line across it there
		own := func(e End) bool { return slices.Contains(p.Ends, e) }
		half := func(e End) float64 { return float64(n.Stretches[e.Stretch].Across.Half()) }
		for i, e := range ends {
			if !own(e) {
				prev := (i + len(ends) - 1) % len(ends)
				l := n.outward(e).onward()
				corners[i], corners[prev] = capped(l, half(e), 0, corners[i], corners[prev])
				corners[i] = short(corners[i], l, half(e))
				corners[prev] = short(corners[prev], l, half(e))
			}
		}
		for i := range corners {
			for w, e := range ends {
				if own(e) {
					corners[i] = cleared(corners[i], n.outward(e).onward(), half(e),
						float64(mt.Ends[w]))
				}
			}
		}
		for i, e := range ends {
			k := slices.Index(p.Ends, e)
			if k < 0 {
				continue
			}
			c := corners[i]
			for q := (i + 1) % len(ends); !own(ends[q]); q = (q + 1) % len(ends) {
				c = slices.Concat(c, corners[q])
			}
			m.corners[cornerOf{pi, k}] = c
			m.reach[e] = float64(mt.Ends[i])
		}
		if p.Level == 0 {
			continue
		}
		for k, e := range p.Ends {
			if end := n.overCap(arms, k, e, m.reach[e]); end < m.reach[e]-atEnd {
				n.drawIn(m, pi, k, end)
			}
		}
	}
	n.portals(j, m)
	return m
}

// short is a corner without its points on a road going on past the road's place
func short(path []xy, l *line, half float64) []xy {
	if len(l.pts) < 2 {
		return path
	}
	from, way := l.pts[0], l.pts[1].sub(l.pts[0]).unit()
	return slices.DeleteFunc(path, func(q xy) bool {
		_, off := l.foot(q)
		return q.sub(from).dot(way) > onEdge && math.Abs(off) < half+kerbSlack
	})
}

// cleared is a corner kept out of an arm's carriageway, half wide along its line from its place
// to its end: a point of the corner within it stands on the arm's edge beside it, so a narrow
// road leaving a wide one within its width leaves the wide one's edge whole; one that would
// turn the corner back on itself there is left out
func cleared(path []xy, l *line, half, end float64) []xy {
	if len(l.pts) < 2 {
		return path
	}
	from, way := l.pts[0], l.pts[1].sub(l.pts[0]).unit()
	var out []xy
	moved := false
	for i, q := range path {
		s, off := l.foot(q)
		if q.sub(from).dot(way) < 0 || s > end || half-math.Abs(off) < clearSlack {
			out = append(out, q)
			continue
		}
		q, moved = l.edge(math.Copysign(1, off), half, s), true
		if len(out) > 0 && i+1 < len(path) && q.sub(out[len(out)-1]).dot(path[i+1].sub(q)) < 0 {
			continue
		}
		out = append(out, q)
	}
	if !moved {
		return path
	}
	return out
}

// through are the ends meeting at a place of several, round it: its own and, with them, those
// of the roads going on from it on other levels by a side none of its own leaves it by
func (n *Network) through(p Place) []End {
	ends := slices.Clone(p.Ends)
	if len(p.Ends) < 2 {
		return ends
	}
	for _, o := range p.Onward {
		for _, e := range n.Places[o].Ends {
			away := n.outward(e).away()
			if !slices.ContainsFunc(p.Ends, func(own End) bool {
				return n.outward(own).away().dot(away) > onwardApart
			}) {
				ends = append(ends, e)
			}
		}
	}
	if len(ends) > len(p.Ends) {
		sort.SliceStable(ends, func(i, j int) bool {
			a, b := n.outward(ends[i]).away(), n.outward(ends[j]).away()
			return math.Atan2(a.y, a.x) < math.Atan2(b.y, b.x)
		})
	}
	return ends
}

// armsAt are a place's arms for the mosaic's meeting, in the place's own frame: the meeting
// is the same wherever the map lies
func (n *Network) armsAt(p Place) []mosaic.Arm { return n.armsOf(p, p.Ends) }

// armsOf are ends at a place as the arms of the mosaic's meeting, in the place's own frame
func (n *Network) armsOf(p Place, ends []End) []mosaic.Arm {
	at := xyOf(p.At)
	arms := make([]mosaic.Arm, len(ends))
	for k, e := range ends {
		l := n.outward(e)
		path := l.onward().pts
		local := make([]geom.Vec, len(path))
		for i, q := range path {
			local[i] = q.sub(at).vec()
		}
		arms[k] = mosaic.Arm{Away: l.away().vec(), Path: local,
			Half: n.Stretches[e.Stretch].Across.Half()}
	}
	return arms
}

// moved is a path of the place's own frame put back where the place lies
func moved(path []geom.Vec, at xy) []xy {
	out := make([]xy, len(path))
	for i, v := range path {
		out[i] = xyOf(v).add(at)
	}
	return out
}

// drawIn draws a place's corners either side of its k-th end in to end along it
func (n *Network) drawIn(m met, pi, k int, end float64) {
	p := n.Places[pi]
	e := p.Ends[k]
	prev := cornerOf{pi, (k + len(p.Ends) - 1) % len(p.Ends)}
	m.corners[cornerOf{pi, k}], m.corners[prev] = capped(n.outward(e).onward(),
		float64(n.Stretches[e.Stretch].Across.Half()), end, m.corners[cornerOf{pi, k}],
		m.corners[prev])
	m.reach[e] = min(m.reach[e], end)
}

// swallow takes into a junction the stretches between two of its own places no longer than a
// corner reaches, reporting whether there were any
func (n *Network) swallow(j int) bool {
	jn := &n.Junctions[j]
	took := false
	for si := range n.Stretches {
		s := &n.Stretches[si]
		if s.Inner < 0 && s.Places[0] != s.Places[1] && s.Length <= cornerReach &&
			n.Places[s.Places[0]].Junction == j && n.Places[s.Places[1]].Junction == j {
			s.Inner, s.Set, s.Lead = j, [2]float32{}, [2]float32{}
			jn.Inner, took = append(jn.Inner, si), true
		}
	}
	return took
}

// compose walks the corners of a junction's places into its outline and islands: along each
// end's left edge in to its place one turns into the next end's right edge, and is then on that
// road, an arm back from its end or an inner road on to its far place; either has two arms
// meet amid them where either reaches into the other, and keeps the outline's widest loop
func (n *Network) compose(j int, m met, either bool) {
	jn := &n.Junctions[j]
	jn.Arms, jn.Corners, jn.Outline, jn.Islands, jn.Refused = nil, nil, nil, nil, ""
	corners, reach := maps.Clone(m.corners), maps.Clone(m.reach)
	in := func(e End) bool { return n.Stretches[e.Stretch].Inner == j }
	end := func(c cornerOf) End { return n.Places[c.place].Ends[c.k] }
	next := func(c cornerOf) cornerOf {
		return cornerOf{c.place, (c.k + 1) % len(n.Places[c.place].Ends)}
	}
	onward := func(c cornerOf) cornerOf {
		if e := next(c); !in(end(e)) {
			return e
		}
		return n.twin(next(c))
	}
	seen := map[cornerOf]bool{}
	var faces [][]cornerOf
	for _, pi := range jn.Places {
		for k := range n.Places[pi].Ends {
			var face []cornerOf
			for c := (cornerOf{pi, k}); !seen[c]; c = onward(c) {
				seen[c] = true
				face = append(face, c)
			}
			if len(face) > 0 {
				faces = append(faces, face)
			}
		}
	}
	// ends reports whether a corner's path ends at an arm's end line
	ends := func(c cornerOf) bool { return !in(end(next(c))) }
	n.reachOn(faces, corners, reach, m.lead, in, ends)
	for e, r := range reach {
		if !in(e) {
			n.Stretches[e.Stretch].Set[side(e)] = float32(r)
		}
	}
	arm := func(c cornerOf) Arm {
		e := end(c)
		l := n.outward(e)
		s := n.Stretches[e.Stretch]
		half, at := float64(s.Across.Half()), reach[e]
		return Arm{End: e, Place: c.place, Path: vecs(l.pts), Half: s.Across.Half(),
			Reach: float32(at),
			Line:  [2]geom.Vec{l.edge(-1, half, at).placed(), l.edge(1, half, at).placed()}}
	}
	var outer []cornerOf
	var loops [][]xy
	withArms := 0
	for _, face := range faces {
		if !slices.ContainsFunc(face, ends) {
			if loop := n.closed(face, corners); len(loop) >= 3 {
				loops = append(loops, loop)
			}
			continue
		}
		withArms++
		outer = face
	}
	if withArms > 1 {
		jn.Refused = fmt.Sprintf("arms on %d faces: a road ends inside an island", withArms)
		for _, pi := range jn.Places {
			for k, e := range n.Places[pi].Ends {
				if !in(e) {
					jn.Arms = append(jn.Arms, arm(cornerOf{pi, k}))
				}
			}
		}
		return
	}
	var outline []xy
	if outer != nil {
		// begin just past an arm's end line, so every kerb runs from an arm to the next
		start := slices.IndexFunc(outer, ends)
		outer = append(outer[start+1:], outer[:start+1]...)
		for _, c := range outer {
			if ends(c) {
				jn.Arms = append(jn.Arms, arm(next(c)))
			}
		}
		jn.Arms = append(jn.Arms[len(jn.Arms)-1:], jn.Arms[:len(jn.Arms)-1]...)
		var acc []xy
		for i, c := range outer {
			if acc == nil {
				acc = corners[c]
			}
			if ends(c) {
				k := len(jn.Corners)
				kerb, pockets := pocketed(acc)
				if p, ok := amid(jn.Arms[k], jn.Arms[(k+1)%len(jn.Arms)], either); ok {
					kerb, pockets = []xy{p}, nil
				}
				loops = append(loops, pockets...)
				kerb = unfolded(kerb)
				jn.Corners = append(jn.Corners, Corner{From: k, To: (k + 1) % len(jn.Arms),
					Path: vecs(kerb)})
				outline = append(outline, kerb...)
				acc = nil
				continue
			}
			acc = n.splice(acc, next(c), corners[outer[(i+1)%len(outer)]])
		}
	} else {
		// a junction no road leaves: its outline is the widest loop
		best := -1
		for i, l := range loops {
			if a := areaOf(l); a > 0 && (best < 0 || a > areaOf(loops[best])) {
				best = i
			}
		}
		if best >= 0 {
			outline = loops[best]
			loops = append(loops[:best], loops[best+1:]...)
		} else {
			// its loops close round nothing: it is the ground its inner roads cover
			outline, loops = n.covered(jn), nil
		}
	}
	outline = trimmed(outline)
	if either {
		outline = widestLoop(outline)
	}
	at, crossed := tangled(outline)
	switch {
	case len(outline) < 3:
		jn.Refused = "no outline"
	case areaOf(outline) <= 0:
		jn.Refused = fmt.Sprintf("the outline turns the wrong way round (%.0f m2)",
			areaOf(outline))
	case crossed:
		jn.Refused = fmt.Sprintf("the outline crosses itself at %.1f, %.1f", at.x, at.y)
	}
	if jn.Refused != "" {
		return
	}
	jn.Outline = vecs(outline)
	for _, l := range loops {
		if -areaOf(l) >= islandLeast {
			jn.Islands = append(jn.Islands, vecs(l))
		}
	}
}

// amid is where two arms of a junction, the second next round it, meet where each one's
// carriageway reaches into the other's at their end lines, or either into the other's: one
// place amid their lines, the corner between them; none where they part
func amid(a, b Arm, either bool) (xy, bool) {
	la, lb := lineOf(xys(a.Path)), lineOf(xys(b.Path))
	ha, hb := float64(a.Half), float64(b.Half)
	ra, rb := float64(a.Reach), float64(b.Reach)
	da, db := lb.depth(la.edge(1, ha, ra), hb), la.depth(lb.edge(-1, hb, rb), ha)
	if either && max(da, db) <= amidDepth || !either && min(da, db) <= amidDepth {
		return xy{}, false
	}
	return la.point(ra).add(lb.point(rb)).mul(0.5), true
}

// widestLoop is a closed path that crosses itself cut at its crossings into loops, the widest
// turning left kept
func widestLoop(p []xy) []xy {
	for range 64 {
		i, j, x, ok := 0, 0, xy{}, false
		n := len(p)
		for a := 0; a < n && !ok; a++ {
			for b := a + 2; b < n; b++ {
				if a == 0 && b == n-1 {
					continue
				}
				if t, _, hit := meet(p[a], p[(a+1)%n], p[b], p[(b+1)%n]); hit {
					i, j, x, ok = a, b, p[a].add(p[(a+1)%n].sub(p[a]).mul(t)), true
					break
				}
			}
		}
		if !ok {
			return p
		}
		inner := append([]xy{x}, p[i+1:j+1]...)
		outer := append(append(append([]xy(nil), p[:i+1]...), x), p[j+1:]...)
		if areaOf(inner) > areaOf(outer) {
			p = inner
		} else {
			p = outer
		}
	}
	return p
}

// covered is the hull of the ground a junction's inner roads cover, their ends rounded off
func (n *Network) covered(jn *Junction) []xy {
	var pts []xy
	for _, si := range jn.Inner {
		st := n.Stretches[si]
		l := lineOf(xys(st.Path))
		half := float64(st.Across.Half())
		for _, s := range append(slices.Clone(l.at), -half, l.total+half) {
			for _, side := range []float64{-1, 1} {
				pts = append(pts, l.edge(side, half, math.Max(0, math.Min(l.total, s))))
			}
			pts = append(pts, l.point(s))
		}
	}
	return hullOf(pts)
}

// hullOf is the convex hull of places, turning left
func hullOf(pts []xy) []xy {
	if len(pts) < 3 {
		return nil
	}
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b xy) int {
		switch {
		case a.x != b.x:
			return cmp.Compare(a.x, b.x)
		}
		return cmp.Compare(a.y, b.y)
	})
	var lower, upper []xy
	for _, p := range ps {
		for len(lower) >= 2 && lower[len(lower)-1].sub(lower[len(lower)-2]).cross(
			p.sub(lower[len(lower)-2])) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	for i := len(ps) - 1; i >= 0; i-- {
		p := ps[i]
		for len(upper) >= 2 && upper[len(upper)-1].sub(upper[len(upper)-2]).cross(
			p.sub(upper[len(upper)-2])) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

// reachOn sees every arm of a junction end its lead past the farthest its corners reach along
// its carriageway, and past where a corner of the place beyond an inner road reaches into it,
// the corners along it cut at their farthest and led out to its new end
func (n *Network) reachOn(faces [][]cornerOf, corners map[cornerOf][]xy, reach map[End]float64,
	lead map[int]float64, in func(End) bool, ends func(cornerOf) bool,
) {
	// lengthen leads the end of the arm the corner c begins at out past its corners and a
	// place p, where they lie on its carriageway past it
	lengthen := func(c cornerOf, p []xy) bool {
		e := n.Places[c.place].Ends[c.k]
		if in(e) {
			return false
		}
		// the arm's own half of its stretch alone: a stretch coming back near its place, or a
		// short one to another, holds the other end's corners by its far half
		st := n.Stretches[e.Stretch]
		l := n.outward(e)
		l = lineOf(l.between(0, l.total/2))
		half := float64(st.Across.Half())
		count := len(n.Places[c.place].Ends)
		prev := cornerOf{c.place, (c.k + count - 1) % count}
		head, tail := corners[c], corners[prev]
		// how far along the arm a place lies, where it lies on its carriageway, or within the
		// slack of it
		on := func(q xy, slack float64) float64 {
			s, off := l.foot(q)
			if math.Abs(off) > half+slack {
				return math.Inf(-1)
			}
			return s
		}
		// the farthest each corner reaches along the arm, where it runs past its end
		hi, hs := 0, on(head[0], 2*onEdge)
		for i, q := range head {
			if s := on(q, 2*onEdge); s > hs {
				hi, hs = i, s
			}
		}
		ti, ts := len(tail)-1, on(tail[len(tail)-1], 2*onEdge)
		for i, q := range tail {
			if s := on(q, 2*onEdge); s > ts {
				ti, ts = i, s
			}
		}
		old := reach[e]
		far := max(hs, ts)
		for _, q := range p {
			far = max(far, on(q, kerbSlack))
		}
		if far <= old+atEnd {
			return false
		}
		want := far + lead[c.place]
		reach[e] = want
		from, to := old, old
		if !math.IsInf(hs, -1) {
			from, head = hs, head[hi:]
		}
		if !math.IsInf(ts, -1) {
			to, tail = ts, tail[:ti+1]
		}
		left := l.side(nil, 1, half, want, from)
		corners[c] = append(left[:len(left)-1], head...)
		right := l.side(nil, -1, half, to, want)
		corners[prev] = append(append([]xy(nil), tail...), right[1:]...)
		return true
	}
	for _, face := range faces {
		for _, c := range face {
			lengthen(c, nil)
		}
	}
	for range 4 {
		changed := false
		for _, face := range faces {
			for i, c := range face {
				if ends(c) {
					continue
				}
				d := face[(i+1)%len(face)]
				after := cornerOf{d.place, (d.k + 1) % len(n.Places[d.place].Ends)}
				a, b := corners[c], corners[d]
				changed = lengthen(c, b) || changed
				changed = lengthen(after, a) || changed
			}
		}
		if !changed {
			return
		}
	}
}

// twin is the corner after an inner road's far end, at the place it leads to
func (n *Network) twin(c cornerOf) cornerOf {
	e := n.Places[c.place].Ends[c.k]
	s := n.Stretches[e.Stretch]
	far := End{e.Stretch, !e.First}
	pi := s.Places[side(far)]
	return cornerOf{pi, n.endAt(pi, far)}
}

// closed is a face no arm leaves as one loop: its corners spliced along the inner roads
func (n *Network) closed(face []cornerOf, corners map[cornerOf][]xy) []xy {
	acc := corners[face[0]]
	for i := 1; i < len(face); i++ {
		acc = n.splice(acc, cornerOf{face[i-1].place,
			(face[i-1].k + 1) % len(n.Places[face[i-1].place].Ends)}, corners[face[i]])
	}
	last := face[len(face)-1]
	road := cornerOf{last.place, (last.k + 1) % len(n.Places[last.place].Ends)}
	keep, mid, from := n.joint(acc, road, acc)
	if from >= keep {
		return nil
	}
	return untangled(trimmed(append(append([]xy(nil), acc[from:keep]...), mid...)))
}

// splice is one corner's path run on along an inner road into the next corner's, at the road's
// far place: along the road's edge where they stand apart, through where they cross where both
// reach past each other
func (n *Network) splice(a []xy, road cornerOf, b []xy) []xy {
	keep, mid, from := n.joint(a, road, b)
	out := append(append([]xy(nil), a[:keep]...), mid...)
	return append(out, b[from:]...)
}

// joint is where a corner ending along an inner road and the next corner beginning along it
// join: a's points before keep, the points mid, b's from from on
func (n *Network) joint(a []xy, road cornerOf, b []xy) (keep int, mid []xy, from int) {
	e := n.Places[road.place].Ends[road.k]
	v := n.outward(e).both()
	half := float64(n.Stretches[e.Stretch].Across.Half())
	// a road that comes back to its place passes it twice: a's tail is read along its first
	// half, b's head along its second
	va, vb, shift := v, v, 0.0
	if st := n.Stretches[e.Stretch]; st.Places[0] == st.Places[1] {
		shift = v.total / 2
		va, vb = lineOf(v.between(0, shift)), lineOf(v.between(shift, v.total))
	}
	onA := func(p xy) (float64, bool) {
		s, off := va.foot(p)
		return s, math.Abs(off+half) < 2*onEdge+1e-3
	}
	onB := func(p xy) (float64, bool) {
		s, off := vb.foot(p)
		return s + shift, math.Abs(off+half) < 2*onEdge+1e-3
	}
	// the run of a's tail and of b's head along the road's right edge, unbroken along it: a
	// road that comes back to its place has its edge there twice
	runs := func(on func(xy) (float64, bool), p, q xy) bool {
		sp, ok := on(p)
		sq, _ := on(q)
		return ok && math.Abs(sp-sq) <= p.sub(q).len()+onEdge
	}
	ta := len(a) - 1
	for ta > 0 && runs(onA, a[ta-1], a[ta]) {
		ta--
	}
	hb := 0
	for hb < len(b)-1 && runs(onB, b[hb+1], b[hb]) {
		hb++
	}
	ga, _ := onA(a[ta])
	gb, _ := onB(b[hb])
	if ga <= gb {
		return ta, v.side(nil, -1, half, ga, gb), hb + 1
	}
	best, bi, bj, at := math.Inf(1), -1, -1, xy{}
	for i := 0; i < ta; i++ {
		for k := hb; k+1 < len(b); k++ {
			t, _, ok := meet(a[i], a[i+1], b[k], b[k+1])
			if !ok {
				continue
			}
			x := a[i].add(a[i+1].sub(a[i]).mul(t))
			d := lengthOf(append([]xy{x}, a[i+1:ta+1]...)) +
				lengthOf(append(append([]xy(nil), b[hb:k+1]...), x))
			if d < best {
				best, bi, bj, at = d, i, k, x
			}
		}
	}
	if bi < 0 {
		// no crossing: b taken up past where a reaches along the road, never back
		for from = hb; from < len(b)-1; from++ {
			if s, _ := onB(b[from]); s >= ga {
				break
			}
		}
		return ta + 1, nil, from
	}
	return bi + 1, []xy{at}, bj + 1
}

// pocketed is a junction's kerb with every loop it closes round land cut off where it crosses
// itself, the land the middle's where it is smaller than an island and an island where not
func pocketed(p []xy) ([]xy, [][]xy) {
	p = untangled(p)
	var pockets [][]xy
	for range 64 {
		i, j, x, ok := 0, 0, xy{}, false
		for a := 0; a+3 < len(p) && !ok; a++ {
			for b := len(p) - 2; b >= a+2; b-- {
				if t, _, hit := meet(p[a], p[a+1], p[b], p[b+1]); hit {
					i, j, x, ok = a, b, p[a].add(p[a+1].sub(p[a]).mul(t)), true
					break
				}
			}
		}
		if !ok {
			break
		}
		if loop := append([]xy{x}, p[i+1:j+1]...); -areaOf(loop) >= islandLeast {
			pockets = append(pockets, loop)
		}
		p = append(append(append([]xy(nil), p[:i+1]...), x), p[j+1:]...)
	}
	return p, pockets
}

// foldMost is how far a kerb steps back on itself at the most to be a fold of its points,
// metres
const foldMost = 0.25

// unfolded is a kerb without the points it steps back on itself by, a fold of centimetres
// where two of its pieces were joined
func unfolded(p []xy) []xy {
	out := p[:0:0]
	for _, q := range p {
		for len(out) > 1 {
			was, back := out[len(out)-1].sub(out[len(out)-2]), q.sub(out[len(out)-1])
			if was.dot(back) >= 0 || math.Min(was.len(), back.len()) > foldMost {
				break
			}
			out = out[:len(out)-1]
		}
		out = append(out, q)
	}
	return out
}

// trimmed is a path without its points as near as a centimetre to the one before
func trimmed(p []xy) []xy {
	out := p[:0:0]
	for _, q := range p {
		if len(out) == 0 || q.sub(out[len(out)-1]).len() > 0.01 {
			out = append(out, q)
		}
	}
	if len(out) > 1 && out[0].sub(out[len(out)-1]).len() <= 0.01 {
		out = out[:len(out)-1]
	}
	return out
}

// ring makes a junction whose inner roads are a roundabout's ring its Ring: closed where every
// place of the ring has two of its ends and they hold together, its centre its widest island's,
// its island where its kerbs close round none the ground its carriageway's inner edge does
func (n *Network) ring(j int) {
	jn := &n.Junctions[j]
	count := map[int]int{}
	var rings []int
	for _, si := range jn.Inner {
		if s := n.Stretches[si]; s.Ring {
			rings = append(rings, si)
			count[s.Places[0]]++
			count[s.Places[1]]++
		}
	}
	if len(rings) == 0 {
		return
	}
	r := &Ring{Closed: true}
	for _, c := range count {
		r.Closed = r.Closed && c == 2
	}
	// the ring holds together: every one of its stretches reached from the first over places
	reached := map[int]bool{n.Stretches[rings[0]].Places[0]: true}
	for grew := true; grew; {
		grew = false
		for _, si := range rings {
			s := n.Stretches[si]
			if reached[s.Places[0]] != reached[s.Places[1]] {
				reached[s.Places[0]], reached[s.Places[1]], grew = true, true, true
			}
		}
	}
	for p := range count {
		r.Closed = r.Closed && reached[p]
	}
	centre := centroid(xys(jn.Outline))
	widest := 0.0
	for _, is := range jn.Islands {
		if a := -areaOf(xys(is)); a > widest {
			widest, r.Island, centre = a, is, centroid(xys(is))
		}
	}
	if r.Island == nil && r.Closed {
		if is := n.within(rings); is != nil {
			jn.Islands = append(jn.Islands, vecs(is))
			r.Island, centre = jn.Islands[len(jn.Islands)-1], centroid(is)
		}
	}
	r.Centre = centre.placed()
	angle := func(p xy) float64 {
		at := p.sub(centre)
		return math.Atan2(at.y, at.x)
	}
	outer := 0.0
	for _, si := range rings {
		s := n.Stretches[si]
		for _, p := range xys(s.Path) {
			outer = math.Max(outer, p.sub(centre).len()+float64(s.Across.Half()))
		}
	}
	// a cut between two arms of two places where the kerb between them comes nearest the
	// centre, the nose of the land between, so no land parts a sector; midway between the
	// places where the nose lies past either. A kerb whose nose lies off the ring, between two
	// places of the junction farther on, cuts none: its sector would never reach the island
	for _, c := range jn.Corners {
		from, to := jn.Arms[c.From].Place, jn.Arms[c.To].Place
		if from == to {
			continue
		}
		at := nose(xys(c.Path), centre)
		if at.sub(centre).len() > outer+noseOff {
			continue
		}
		a := angle(xyOf(n.Places[from].At))
		span := math.Mod(angle(xyOf(n.Places[to].At))-a+4*math.Pi, 2*math.Pi)
		cut := a + span/2
		if d := math.Mod(angle(at)-a+4*math.Pi, 2*math.Pi); d < span {
			cut = a + d
		}
		r.Cuts = append(r.Cuts, float32(math.Remainder(cut, 2*math.Pi)))
	}
	if len(r.Cuts) < 2 {
		r.Cuts = nil
	}
	slices.Sort(r.Cuts)
	jn.Ring = r
}

// within is the ground a closed ring's carriageway closes round, its inner edge from stretch to
// stretch, the junction on its left; nil where that is no island
func (n *Network) within(rings []int) []xy {
	var mid xy
	count := 0
	for _, si := range rings {
		for _, p := range xys(n.Stretches[si].Path) {
			mid, count = mid.add(p), count+1
		}
	}
	mid = mid.mul(1 / float64(count))
	var edge []xy
	first := 0
	used := map[int]bool{}
	si, at := rings[0], n.Stretches[rings[0]].Places[0]
	for len(used) < len(rings) {
		used[si] = true
		s := n.Stretches[si]
		l := n.outward(End{si, s.Places[0] == at})
		half, side := float64(s.Across.Half()), 1.0
		if l.edge(-1, half, l.total/2).sub(mid).len() < l.edge(1, half, l.total/2).sub(mid).len() {
			side = -1
		}
		edge = l.side(edge, side, half, 0, l.total)
		if first == 0 {
			first = len(edge) / 2
		}
		if s.Places[0] == at {
			at = s.Places[1]
		} else {
			at = s.Places[0]
		}
		next := -1
		for _, o := range rings {
			if !used[o] && (n.Stretches[o].Places[0] == at || n.Stretches[o].Places[1] == at) {
				next = o
				break
			}
		}
		if next < 0 {
			break
		}
		si = next
	}
	if len(used) < len(rings) {
		return nil
	}
	// begun amid a stretch, so where two meet the edges' crossing is within the path
	edge = untangled(trimmed(append(edge[first:], edge[:first]...)))
	if areaOf(edge) > 0 {
		reverse(edge)
	}
	if _, crossed := tangled(edge); crossed || -areaOf(edge) < islandLeast {
		return nil
	}
	return edge
}

// nose is where a kerb comes nearest a place, the middle along it of its run within noseSlack
// of the nearest; the kerb's own middle where that run reaches either of its ends
func nose(kerb []xy, from xy) xy {
	near := math.Inf(1)
	for _, p := range kerb {
		near = math.Min(near, p.sub(from).len())
	}
	l := lineOf(kerb)
	first, last := -1.0, 0.0
	for k, p := range l.pts {
		if p.sub(from).len() <= near+noseSlack {
			if first < 0 {
				first = l.at[k]
			}
			last = l.at[k]
		}
	}
	if first <= noseSlack || last >= l.total-noseSlack {
		return l.point(l.total / 2)
	}
	return l.point((first + last) / 2)
}
