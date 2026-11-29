package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// The rules of the roads off the ground's level, from the mosaic's proof, lengths in metres.
const (
	// how far under a deck the ground stands at the least, and a road of the ground passing
	// under it, the clearance growing a metre a metre from where the deck leaves the ground
	floorClear = 2.0
	roadClear  = 5.0
	// how far over a tube's floor the ground stands at the least, its room and its cover, held
	// from so far past where it leaves the ground
	tubeHeld   = 7.0
	portalSkip = 0.25
	// how far past a structure's cross-section either side the ground is held
	holdBeyond = 1.0
	// the side of the squares the structures are found by place in
	offCell = 32.0
	// how close the heights of a structure's places within it come to their rest
	restWithin = 0.001
)

// What became of a stretch or a junction off the ground.
const (
	ToldDeck     = "a deck"
	ToldTube     = "a tube"
	ToldInner    = "an inner road of a junction off the ground"
	ToldNothing  = "a stretch with nothing left of it"
	ToldJunction = "a junction drawn within its outline"
	ToldShapes   = "a junction with no shape"
	ToldUntold   = "not told: no roads off the ground given"
)

// Off is a network's roads off the ground's level as its ground draws them, in metres: each
// stretch on a bridge a deck and each in a tunnel a tube, a straight line in height between
// its places, and the ground they hold under and over them.
type Off struct {
	Decks []Deck
	// Told counts the stretches and junctions off the ground by what became of them.
	Told map[string]int
	// what became of each stretch and junction off the ground
	stretches map[int]string
	junctions map[int]string
	// the decks' and the ground's roads' pieces of line by the squares of offCell they reach
	decks map[[2]int][]piece
	under map[[2]int][]piece
	roads map[int]corridorOf
}

// corridorOf is a road of the ground's line and how far either side of it its strips reach
type corridorOf struct {
	line *line
	half float64
}

// Deck is a stretch off the ground's level as it is drawn, a bridge's deck or a tunnel's tube:
// its line between its junctions' end lines, its strips across, the height its carriageway's
// line stands at at each end and how much it rises there across a metre to its left, and at
// which ends a tube opens onto the ground, a bridge or a dead end.
type Deck struct {
	Stretch int
	Tube    bool
	Path    []geom.Vec
	Bands   []Band
	Half    float32
	Ends    [2]float32
	Tilts   [2]float32
	Mouths  [2]bool
	// at which ends it leaves the ground, its clearance growing from nothing there, and the
	// ground's roads it never passes over, those meeting it at its places
	leaves [2]bool
	shared []int
	line   *line
	reach  float64
}

// Band is a strip of a deck as it is drawn: what it is, from where to where across the deck,
// to its line's left where positive, and how far over the carriageway it stands.
type Band struct {
	Kind     Kind
	From, To float32
	Lift     float32
}

// piece is a piece of a line: whose, and which of its pieces
type piece struct{ of, k int }

// Length is how long the deck is along its path.
func (d *Deck) Length() float32 { return float32(d.line.total) }

// Along is the place s along the deck's path and the way to its left there.
func (d *Deck) Along(s float32) (at, left geom.Vec) {
	p, dir := d.line.frame(float64(s))
	return p.vec(), dir.left().vec()
}

// Height is the deck's carriageway's height s along its path, off its line to its left.
func (d *Deck) Height(s, off float32) float32 {
	t := s / max(d.Length(), 1e-3)
	t = min(max(t, 0), 1)
	return (1-t)*(d.Ends[0]+d.Tilts[0]*off) + t*(d.Ends[1]+d.Tilts[1]*off)
}

// OffGround is what of a network lies off the ground's level, over a ground: a place where a
// stretch off it ends or goes on to another level stands at the ground's height there, the
// height a road of the ground meeting it is laid at, the others as far between as the
// stretches along them run.
func OffGround(n *roads.Network, ground func(geom.Vec) float32) *Off {
	o := &Off{Told: map[string]int{}, stretches: map[int]string{}, junctions: map[int]string{},
		decks: map[[2]int][]piece{}, under: map[[2]int][]piece{}, roads: map[int]corridorOf{}}
	g := graded(ground)
	height, fixed := placeHeights(n, g)
	for ji, j := range n.Junctions {
		if j.Level == 0 {
			continue
		}
		o.junctions[ji] = ToldShapes
		o.Told[ToldShapes]++
	}
	for si := range n.Stretches {
		s := &n.Stretches[si]
		if s.Level == 0 {
			continue
		}
		told := o.deck(n, si, g, height, fixed)
		o.stretches[si] = told
		o.Told[told]++
	}
	for si, s := range n.Stretches {
		if s.Level != 0 {
			continue
		}
		half := float64(s.Across.Half() + max(s.Across.Beyond(1), s.Across.Beyond(-1)))
		l := lineOf(xys(s.Path))
		if len(l.pts) < 2 {
			continue
		}
		o.roads[si] = corridorOf{l, half}
		o.index(o.under, si, l, half)
	}
	return o
}

// placeHeights is the height of each place off the ground: the graded ground's where a stretch
// ends there or goes on to another level, the others' at rest between their neighbours along
// the stretches, each the nearer weighing more
func placeHeights(n *roads.Network, g func(xy) float32) (map[int]float32, map[int]bool) {
	height, fixed := map[int]float32{}, map[int]bool{}
	var inner []int
	for pi, p := range n.Places {
		if p.Level == 0 {
			continue
		}
		height[pi] = g(xyOf(p.At))
		if len(p.Ends) <= 1 || len(p.Onward) > 0 {
			fixed[pi] = true
		} else {
			inner = append(inner, pi)
		}
	}
	for range 20000 {
		moved := 0.0
		for _, pi := range inner {
			var sum, w float64
			for _, e := range n.Places[pi].Ends {
				s := n.Stretches[e.Stretch]
				q := s.Places[1]
				if !e.First {
					q = s.Places[0]
				}
				if q == pi {
					continue
				}
				l := math.Max(float64(s.Length), 1)
				sum += float64(height[q]) / l
				w += 1 / l
			}
			if w == 0 {
				continue
			}
			h := float32(sum / w)
			moved = math.Max(moved, math.Abs(float64(h-height[pi])))
			height[pi] = h
		}
		if moved < restWithin {
			break
		}
	}
	return height, fixed
}

// deck makes a stretch off the ground a deck, telling what became of it
func (o *Off) deck(n *roads.Network, si int, g func(xy) float32, height map[int]float32,
	fixed map[int]bool) string {
	s := &n.Stretches[si]
	if s.Inner >= 0 {
		return ToldInner
	}
	laid := s.Laid()
	if len(laid) < 2 {
		return ToldNothing
	}
	l := lineOf(xys(laid))
	if l.total < 1 || len(l.pts) < 2 {
		return ToldNothing
	}
	d := Deck{Stretch: si, Tube: s.Level < 0, Path: vecs(l.pts), Half: s.Across.Half(),
		line: l}
	strips := slices.Clone(s.Across.Strips)
	slices.SortFunc(strips, func(a, b roads.Strip) int {
		return cmpFloat(a.Offset, b.Offset)
	})
	for _, st := range strips {
		k := kindOf(st.Kind)
		d.Bands = append(d.Bands, Band{Kind: k, From: st.Offset - st.Width/2,
			To: st.Offset + st.Width/2, Lift: lift(k, s.Across.Kerb)})
		d.reach = math.Max(d.reach, math.Abs(float64(st.Offset))+float64(st.Width)/2)
	}
	d.reach += holdBeyond
	total := math.Max(float64(s.Length), 1e-3)
	h0, h1 := height[s.Places[0]], height[s.Places[1]]
	at := func(along float64) float32 { return h0 + (h1-h0)*float32(along/total) }
	d.Ends = [2]float32{at(float64(s.Set[0])), at(total - float64(s.Set[1]))}
	for e := range 2 {
		pi := s.Places[e]
		p := n.Places[pi]
		d.leaves[e] = fixed[pi]
		for _, q := range p.Onward {
			op := n.Places[q]
			if op.Level == 0 {
				for _, oe := range op.Ends {
					d.shared = append(d.shared, oe.Stretch)
				}
				if op.Junction >= 0 && n.Junctions[op.Junction].Level == 0 && s.Set[e] == 0 {
					d.Tilts[e] = tiltAt(l, e, float64(d.Half), g)
				}
			}
			if d.Tube && op.Level > s.Level {
				d.Mouths[e] = len(p.Ends) == 1
			}
		}
		if d.Tube && p.Kind == roads.DeadEnd {
			d.Mouths[e] = true
		}
	}
	o.index(o.decks, len(o.Decks), l, d.reach)
	o.Decks = append(o.Decks, d)
	if d.Tube {
		return ToldTube
	}
	return ToldDeck
}

// tiltAt is how much the graded ground rises across a metre to a line's left at one of its
// ends, read half either side of it
func tiltAt(l *line, e int, half float64, g func(xy) float32) float32 {
	s := 0.0
	if e == 1 {
		s = l.total
	}
	at, dir := l.frame(s)
	half = math.Max(half, 1)
	left := dir.left()
	return (g(at.add(left.mul(half))) - g(at.sub(left.mul(half)))) / float32(2*half)
}

func cmpFloat(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// index notes a line's pieces in the squares of offCell they reach, grown by a reach
func (o *Off) index(into map[[2]int][]piece, of int, l *line, reach float64) {
	cell := func(v float64) int { return int(math.Floor(v / offCell)) }
	for k := 1; k < len(l.pts); k++ {
		a, b := l.pts[k-1], l.pts[k]
		for gx := cell(math.Min(a.x, b.x) - reach); gx <= cell(math.Max(a.x, b.x)+reach); gx++ {
			for gy := cell(math.Min(a.y, b.y) - reach); gy <= cell(math.Max(a.y, b.y)+reach); gy++ {
				key := [2]int{gx, gy}
				into[key] = append(into[key], piece{of, k})
			}
		}
	}
}

// pieceFoot is how far along a line the place nearest p on its k-th piece lies, unbounded past
// the line's ends where open, and how far off p lies, to its left where positive
func pieceFoot(l *line, k int, p xy, open bool) (s, off, dist float64) {
	a, b := l.pts[k-1], l.pts[k]
	ab := b.sub(a)
	seg := ab.len()
	t := p.sub(a).dot(ab) / (seg * seg)
	lo, hi := 0.0, 1.0
	if open && k == 1 {
		lo = math.Inf(-1)
	}
	if open && k == len(l.pts)-1 {
		hi = math.Inf(1)
	}
	t = math.Max(lo, math.Min(hi, t))
	q := a.add(ab.mul(t))
	dist = p.sub(q).len()
	off = dist
	if ab.cross(p.sub(a)) < 0 {
		off = -dist
	}
	return l.at[k-1] + t*seg, off, dist
}

// Held is a height at a place as the roads off the ground hold the ground there: no higher
// than a deck over it less its clearance, no lower than a tube's floor under it and its room
// and cover, each within the structure's cross-section and a metre.
func (o *Off) Held(at geom.Vec, h float32) float32 {
	if o == nil {
		return h
	}
	p := xyOf(at)
	pieces := o.decks[[2]int{int(math.Floor(p.x / offCell)), int(math.Floor(p.y / offCell))}]
	if len(pieces) == 0 {
		return h
	}
	type near struct{ s, off, dist float64 }
	best := map[int]near{}
	for _, pc := range pieces {
		d := &o.Decks[pc.of]
		s, off, dist := pieceFoot(d.line, pc.k, p, true)
		if b, ok := best[pc.of]; !ok || dist < b.dist {
			best[pc.of] = near{s, off, dist}
		}
	}
	lowest, highest := float32(math.Inf(1)), float32(math.Inf(-1))
	for di, b := range best {
		d := &o.Decks[di]
		if math.Abs(b.off) > d.reach {
			continue
		}
		lo, hi := 0.0, d.line.total
		if d.Tube {
			if d.leaves[0] {
				lo = portalSkip
			}
			if d.leaves[1] {
				hi -= portalSkip
			}
			if b.s > lo && b.s < hi {
				highest = max(highest, d.Height(float32(b.s), float32(b.off))+tubeHeld)
			}
			continue
		}
		if b.s < lo || b.s > hi {
			continue
		}
		clear := floorClear
		if o.overRoad(d, p) {
			clear = roadClear
		}
		if d.leaves[0] {
			clear = math.Min(clear, b.s)
		}
		if d.leaves[1] {
			clear = math.Min(clear, d.line.total-b.s)
		}
		lowest = min(lowest, d.Height(float32(b.s), float32(b.off))-float32(clear))
	}
	return min(max(h, highest), lowest)
}

// overRoad reports whether a place under a deck lies within a road of the ground's corridor,
// one the deck does not meet at its places
func (o *Off) overRoad(d *Deck, p xy) bool {
	for _, pc := range o.under[[2]int{int(math.Floor(p.x / offCell)),
		int(math.Floor(p.y / offCell))}] {
		if slices.Contains(d.shared, pc.of) {
			continue
		}
		r := o.roads[pc.of]
		if _, _, dist := pieceFoot(r.line, pc.k, p, false); dist <= r.half {
			return true
		}
	}
	return false
}

// holding is a height of the ground read as the roads off the ground hold it
func (o *Off) holding(ground func(xy) float32) func(xy) float32 {
	if o == nil {
		return ground
	}
	return func(at xy) float32 { return o.Held(at.vec(), ground(at)) }
}

// tellOff counts what became of a stretch or a junction off the ground the board lays none of
func (b *builder) tellOff(stretch, junction int) {
	if b.board.Report.Told == nil {
		b.board.Report.Told = map[string]int{}
	}
	told := ToldUntold
	if o := b.cfg.Off; o != nil {
		if junction >= 0 {
			told = o.junctions[junction]
		} else {
			told = o.stretches[stretch]
		}
	}
	b.board.Report.Told[told]++
}
