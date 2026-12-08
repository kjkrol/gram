package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// The rules of the land between the kerbs, from the mosaic's proof, lengths in metres.
const (
	// LandLeast is the narrowest land between two kerbs that is a cell of its own: narrower,
	// the two kerbs are one line amid it.
	LandLeast = 1.2
	// a land wider than this everywhere is measured no further: no rule asks of more
	deepMost = 12.0
	// a stretch's kerb is told by a point every so far along its line, and at its bends
	kerbApart = 2.0
)

// Kerb is a carriageway's edge on the ground, the land on its right as it runs: a stretch's
// side, its left as the world lies where Left, or a junction's corner. A kerb is placed along
// its stretch's laid path, or along the corner's own.
type Kerb struct {
	Stretch  int
	Left     bool
	Junction int
	Corner   int
}

func sideKerb(si int, left bool) Kerb {
	return Kerb{Stretch: si, Left: left, Junction: -1, Corner: -1}
}

func cornerKerb(j, c int) Kerb { return Kerb{Stretch: -1, Junction: j, Corner: c} }

// Land is a piece of the level's ground its roads' kerbs close round, or run along to its edge.
type Land struct {
	// Kerbs are its kerbs in the order its outline runs; Outline is them as one loop, the land
	// on its left, nil where the land runs on to the level's edge or off the ground.
	Kerbs   []Kerb
	Outline []geom.Vec
	// Deep is how far its innermost place lies from its kerbs, at least deepMost where it lies
	// so far; Room is the most room a kerb of it needs for its pavement and its verge, and half
	// the least land beyond.
	Deep float32
	Room float32
}

// Islet reports whether the land is an island between roads: closed round and too narrow
// anywhere for a pavement and a verge along either side.
func (l Land) Islet() bool { return l.Outline != nil && l.Deep <= l.Room }

// kerbLine is a kerb as the land's rules read it
type kerbLine struct {
	k Kerb
	// path is the line it is placed along and pts the kerb itself as it runs, at places along
	// path at
	path *line
	pts  []xy
	at   []float64
	// side is where the land lies of path, the left where positive, and half how far from it
	// the kerb runs
	side, half float64
	// room is what the kerb needs of the land beyond it, walk its pavement's width
	room, walk float64
	land       int
}

// base is the kerb's place s along its path and the way out over the land there
func (kl *kerbLine) base(s float64) (at, out xy) {
	p, dir := kl.path.frame(s)
	out = dir.left().mul(kl.side)
	return p.add(out.mul(kl.half)), out
}

// Owner is the arm whose strips go round a junction's corner, the From's unless only the To's
// has a pavement there, and the side of its stretch's line the corner lies on.
func (n *Network) Owner(j, c int) (End, float32) {
	jn := n.Junctions[j]
	from, to := jn.Arms[jn.Corners[c].From].End, jn.Arms[jn.Corners[c].To].End
	// the corner lies on the left of From as it leaves the junction and on To's right
	sf, st := float32(-1), float32(1)
	if from.First {
		sf = 1
	}
	if to.First {
		st = -1
	}
	if n.Stretches[from.Stretch].Across.Walk(sf) == 0 &&
		n.Stretches[to.Stretch].Across.Walk(st) > 0 {
		return to, st
	}
	return from, sf
}

// Land is the land a kerb lies beside, -1 where none.
func (n *Network) Land(k Kerb) int {
	if kl, ok := n.kerbs[k]; ok {
		return kl.land
	}
	return -1
}

// kerbsOf are the ground's kerbs: every laid stretch's two sides and every shaped junction's
// corners
func (n *Network) kerbsOf() []*kerbLine {
	var out []*kerbLine
	for si, s := range n.Stretches {
		if s.Level != 0 || s.Inner >= 0 {
			continue
		}
		laid := xys(s.Laid())
		if len(laid) < 2 {
			continue
		}
		path := lineOf(laid)
		if path.total < 0.1 {
			continue
		}
		var at []float64
		for k := range path.pts {
			at = append(at, path.at[k])
		}
		for x := kerbApart; x < path.total; x += kerbApart {
			at = append(at, x)
		}
		slices.Sort(at)
		at = slices.CompactFunc(at, func(a, b float64) bool { return math.Abs(b-a) < 0.05 })
		for _, left := range []bool{false, true} {
			kl := &kerbLine{k: sideKerb(si, left), path: path, side: -1,
				half: float64(s.Across.Half())}
			if left {
				kl.side = 1
			}
			beyond := float64(s.Across.Beyond(float32(kl.side)))
			kl.room, kl.walk = beyond+LandLeast/2, float64(s.Across.Walk(float32(kl.side)))
			for _, x := range at {
				p, _ := kl.base(x)
				kl.pts, kl.at = append(kl.pts, p), append(kl.at, x)
			}
			if left {
				reverse(kl.pts)
				reverse(kl.at)
			}
			out = append(out, kl)
		}
	}
	for ji, j := range n.Junctions {
		if j.Level != 0 || j.Refused != "" {
			continue
		}
		for c, cn := range j.Corners {
			path := lineOf(xys(cn.Path))
			if len(path.pts) < 2 {
				continue
			}
			e, side := n.Owner(ji, c)
			a := n.Stretches[e.Stretch].Across
			kl := &kerbLine{k: cornerKerb(ji, c), path: path, side: -1, pts: path.pts,
				at:   path.at,
				room: float64(a.Beyond(side)) + LandLeast/2, walk: float64(a.Walk(side))}
			out = append(out, kl)
		}
	}
	return out
}

// after is the kerb the land's outline runs on into past a kerb's end: round a junction's
// corner from an arm, on along the next arm from a corner, on into the next stretch at a joint
// and round a dead end to the road's other side; none where the land runs on off the ground
func (n *Network) after(k Kerb) (Kerb, bool) {
	if k.Stretch < 0 {
		jn := n.Junctions[k.Junction]
		e := jn.Arms[jn.Corners[k.Corner].To].End
		return sideKerb(e.Stretch, !e.First), true
	}
	s := n.Stretches[k.Stretch]
	// the left runs against the path, to its first place
	e := End{k.Stretch, k.Left}
	p := n.Places[s.Places[side(e)]]
	switch {
	case p.Junction >= 0:
		jn := n.Junctions[p.Junction]
		if jn.Level != 0 || jn.Refused != "" {
			return Kerb{}, false
		}
		arm := slices.IndexFunc(jn.Arms, func(a Arm) bool { return a.End == e })
		c := slices.IndexFunc(jn.Corners, func(c Corner) bool { return c.From == arm })
		if arm < 0 || c < 0 {
			return Kerb{}, false
		}
		return cornerKerb(p.Junction, c), true
	case p.Kind == Joint:
		for _, x := range p.Ends {
			if x != e && n.Stretches[x.Stretch].Level == 0 && n.Stretches[x.Stretch].Inner < 0 {
				return sideKerb(x.Stretch, !x.First), true
			}
		}
	case p.Kind == DeadEnd:
		return sideKerb(k.Stretch, !k.Left), true
	}
	return Kerb{}, false
}

// land works out the ground's land between its kerbs and the reaches along them
func (n *Network) land() {
	all := n.kerbsOf()
	n.order = all
	n.kerbs = map[Kerb]*kerbLine{}
	for _, kl := range all {
		n.kerbs[kl.k] = kl
	}
	next := map[Kerb]Kerb{}
	prev := map[Kerb]bool{}
	for _, kl := range all {
		if to, ok := n.after(kl.k); ok && n.kerbs[to] != nil {
			next[kl.k], prev[to] = to, true
		}
	}
	for _, kl := range all {
		kl.land = -1
	}
	// a land's kerbs from its first, or round from any where it closes
	walk := func(from Kerb) {
		l := len(n.Lands)
		var land Land
		k := from
		for {
			kl := n.kerbs[k]
			if kl.land >= 0 {
				break
			}
			kl.land = l
			land.Kerbs = append(land.Kerbs, k)
			to, ok := next[k]
			if !ok {
				break
			}
			if to == from {
				land.Outline = n.outline(land.Kerbs)
				break
			}
			k = to
		}
		n.Lands = append(n.Lands, land)
	}
	for _, kl := range all {
		if !prev[kl.k] && kl.land < 0 {
			walk(kl.k)
		}
	}
	for _, kl := range all {
		if kl.land < 0 {
			walk(kl.k)
		}
	}
	for li := range n.Lands {
		l := &n.Lands[li]
		for _, k := range l.Kerbs {
			l.Room = max(l.Room, float32(n.kerbs[k].room))
		}
		if l.Outline != nil {
			l.Deep, _ = deepOf(xys(l.Outline))
		}
	}
	n.reach(all)
}

// outline is a land's kerbs as one loop, the land on its left: nil where the loop holds the
// land outside it, round a piece of the network standing alone
func (n *Network) outline(kerbs []Kerb) []geom.Vec {
	var loop []xy
	for _, k := range kerbs {
		for _, p := range n.kerbs[k].pts {
			if len(loop) == 0 || p.sub(loop[len(loop)-1]).len() > 0.05 {
				loop = append(loop, p)
			}
		}
	}
	loop = trimmed(loop)
	if len(loop) < 3 || areaOf(loop) >= 0 {
		return nil
	}
	reverse(loop)
	return vecs(loop)
}

// deepOf is how far a closed loop's innermost place lies from it, at least deepMost where it
// lies farther, and that place
func deepOf(loop []xy) (float32, xy) {
	area := math.Abs(areaOf(loop))
	around := 0.0
	for i := range loop {
		around += loop[(i+1)%len(loop)].sub(loop[i]).len()
	}
	// no place of it lies farther from the loop than its area over its length round
	if area >= deepMost*around {
		return float32(area / around), centroid(loop)
	}
	lo, hi := loop[0], loop[0]
	for _, p := range loop {
		lo = xy{math.Min(lo.x, p.x), math.Min(lo.y, p.y)}
		hi = xy{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
	}
	step := math.Max(0.2, math.Min(1.5, math.Sqrt(area)/30))
	deep, at := 0.0, xy{}
	for x := lo.x; x <= hi.x; x += step {
		for y := lo.y; y <= hi.y; y += step {
			if p := (xy{x, y}); inside(loop, p) {
				if d := edgeDist(loop, p); d > deep {
					deep, at = d, p
				}
			}
		}
	}
	for fine := step / 2; fine > 0.02; fine /= 2 {
		for _, dx := range []float64{-fine, 0, fine} {
			for _, dy := range []float64{-fine, 0, fine} {
				if p := (xy{at.x + dx, at.y + dy}); inside(loop, p) {
					if d := edgeDist(loop, p); d > deep {
						deep, at = d, p
					}
				}
			}
		}
	}
	return float32(deep), at
}
