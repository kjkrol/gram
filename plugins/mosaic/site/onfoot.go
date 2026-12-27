package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A footway's bed, metres but the climbs, a rise a metre along: how steep a footway climbs at
// the most and a flight of steps, how far apart a flight's sections stand, how deep a tread of
// it is at the least and how high a riser where its slope lets, how far the ground parts from
// a flight before it bends, how near a footway's end what it meets lies and how near a place
// of the end the edge it is put on, how far from such an end its way alone lies, level with
// what it meets, at the least and past the edge it crosses, how far on its other bands have
// spread and sunk to their own, the least a footway is long to be led so, and how far over the
// edge it meets its end stands, lying footPast onto what it meets over the face that edge may
// stand on.
const (
	footGrade   = 0.2
	flightGrade = 0.75
	flightApart = 2.0
	treadDeep   = 0.32
	riserHigh   = 0.16
	flightOff   = 1.0
	footMeets   = 2.5
	footOnto    = 0.5
	footFlat    = 1.0
	footPast    = 0.1
	footSunk    = 1.2
	footLeast   = 6.0
	footOver    = 0.003
)

// rimSquare is the side of the squares rims are found by, metres
const rimSquare = 16.0

// rim is a stretch of an edge something walked ends at, with how high its surface stands at
// either end of it
type rim struct {
	a, b   xy
	za, zb float64
	// the footway whose bed's edge it is and one more, 0 another's
	foot int
}

// rims are the edges laid so far a footway's end may stand on, a footway's bed's own told
// apart by the footway
type rims struct {
	by   map[[2]int32][]rim
	feet map[int][][2]int32
}

func rimAt(p xy) [2]int32 {
	return [2]int32{int32(math.Floor(p.x / rimSquare)), int32(math.Floor(p.y / rimSquare))}
}

func (r *rims) add(a, b geom.Vec, za, zb float32) { r.put(a, b, za, zb, 0) }

func (r *rims) put(a, b geom.Vec, za, zb float32, foot int) {
	if a == b {
		return
	}
	e := rim{xyOf(a), xyOf(b), float64(za), float64(zb), foot}
	lo, hi := rimAt(xy{min(e.a.x, e.b.x), min(e.a.y, e.b.y)}),
		rimAt(xy{max(e.a.x, e.b.x), max(e.a.y, e.b.y)})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			r.by[[2]int32{x, y}] = append(r.by[[2]int32{x, y}], e)
			if foot > 0 {
				if r.feet == nil {
					r.feet = map[int][][2]int32{}
				}
				r.feet[foot] = append(r.feet[foot], [2]int32{x, y})
			}
		}
	}
}

// lift takes away the edges of a footway's bed, which is laid anew
func (r *rims) lift(footway int) {
	for _, at := range r.feet[footway+1] {
		r.by[at] = slices.DeleteFunc(r.by[at], func(e rim) bool { return e.foot == footway+1 })
	}
	delete(r.feet, footway+1)
}

// by is the place of a rim nearest a place, and how high the rim stands there
func (e rim) by(p xy) (xy, float64) {
	ab := e.b.sub(e.a)
	t := math.Max(0, math.Min(1, p.sub(e.a).dot(ab)/ab.dot(ab)))
	return e.a.add(ab.mul(t)), e.za + (e.zb-e.za)*t
}

// near is the rim nearest a place within a reach of it, and how high it stands there
func (r *rims) near(p xy, within float64) (rim, float64, bool) {
	var best rim
	var z float64
	found := false
	lo, hi := rimAt(xy{p.x - within, p.y - within}), rimAt(xy{p.x + within, p.y + within})
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, e := range r.by[[2]int32{x, y}] {
				q, h := e.by(p)
				if d := p.sub(q).len(); d < within {
					best, z, within, found = e, h, d, true
				}
			}
		}
	}
	return best, z, found
}

// lifted is how far over its bed's height a band stands at a section
func lifted(b *Bed, i, j int) float32 {
	if ls := b.Sections[i].Lifts; j < len(ls) {
		return ls[j]
	}
	return b.Bands[j].Lift
}

// within reports whether a band lies between a road's kerbs
func within(k Kind) bool { return k == Lane || k == Pedestrian || k == Track }

// road adds the edges of a road's bed a footway may end on: either side's pavement's outer
// edge, the bed's own where the side has none
func (r *rims) road(b *Bed) {
	last := len(b.Bands)
	if last == 0 {
		return
	}
	c0, c1 := -1, -1
	for j, band := range b.Bands {
		if within(band.Kind) {
			if c0 < 0 {
				c0 = j
			}
			c1 = j
		}
	}
	if b.Junction >= 0 || c0 < 0 {
		// a corner's bands run from its outer edge in to the kerb
		c0, c1 = last, last
	}
	right, left := 0, last-1
	for j := 0; j < c0; j++ {
		if b.Bands[j].Kind == Pavement {
			right = j
			break
		}
	}
	for j := last - 1; j > c1; j-- {
		if b.Bands[j].Kind == Pavement {
			left = j
			break
		}
	}
	for i := 1; i < len(b.Sections); i++ {
		a, c := &b.Sections[i-1], &b.Sections[i]
		r.add(a.At[right], c.At[right], a.Height+a.Tilt(right)+lifted(b, i-1, right),
			c.Height+c.Tilt(right)+lifted(b, i, right))
		if b.Junction < 0 {
			r.add(a.At[left+1], c.At[left+1], a.Height+a.Tilt(left+1)+lifted(b, i-1, left),
				c.Height+c.Tilt(left+1)+lifted(b, i, left))
		}
	}
}

// walk is the band of a footway's bed one walks, -1 none
func walkOf(bands []Band) int {
	return slices.IndexFunc(bands, func(b Band) bool {
		return b.Kind == Footway || b.Kind == Steps
	})
}

// foot adds the edges of a footway's bed another may end on: its way's two edges and its ends
func (r *rims) foot(b *Bed) {
	w := walkOf(b.Bands)
	if w < 0 {
		return
	}
	n := len(b.Sections)
	for i := 1; i < n; i++ {
		a, c := &b.Sections[i-1], &b.Sections[i]
		za, zc := a.Height+lifted(b, i-1, w), c.Height+lifted(b, i, w)
		r.put(a.At[w], c.At[w], za, zc, b.Footway+1)
		r.put(a.At[w+1], c.At[w+1], za, zc, b.Footway+1)
	}
	for _, i := range [2]int{0, n - 1} {
		s := &b.Sections[i]
		z := s.Height + lifted(b, i, w)
		r.put(s.At[w], s.At[w+1], z+s.Tilt(w), z+s.Tilt(w+1), b.Footway+1)
	}
}

// Flight reports whether the bed is a flight of steps'.
func (b *Bed) Flight() bool {
	return slices.ContainsFunc(b.Bands, func(b Band) bool { return b.Kind == Steps })
}

// Treads are a flight of steps' sections as its steps stand, each tread level from its riser to
// the next, the two sections of a riser at one place, every riser as high as every other, and
// how high the bed's ramp stands at each; the bed's own sections are its ramp.
func (b *Bed) Treads() ([]Section, []float32) {
	n := len(b.Sections)
	ramp := func(ss []Section) []float32 {
		hs := make([]float32, len(ss))
		for i := range ss {
			hs[i] = ss[i].Height
		}
		return hs
	}
	if n < 2 {
		return b.Sections, ramp(b.Sections)
	}
	mid := func(s *Section) geom.Vec { return mulVec(s.At[0].Add(s.At[len(s.At)-1]), 0.5) }
	along := make([]float64, n)
	for i := 1; i < n; i++ {
		along[i] = along[i-1] + xyOf(mid(&b.Sections[i])).sub(xyOf(mid(&b.Sections[i-1]))).len()
	}
	total := along[n-1]
	// the way's own surface: a section's height with the lift its steps stand at there
	w := slices.IndexFunc(b.Bands, func(band Band) bool { return band.Kind == Steps })
	lift := func(s *Section) float32 {
		if w < len(s.Lifts) {
			return s.Lifts[w]
		}
		return b.Bands[w].Lift
	}
	top := func(i int) float64 { return float64(b.Sections[i].Height + lift(&b.Sections[i])) }
	foot, head := top(0), top(n-1)
	// as many risers as stand riserHigh each, fewer where the treads would be too shallow
	steps := min(int(math.Round(math.Abs(head-foot)/riserHigh)), int(total/treadDeep))
	if steps < 1 {
		return b.Sections, ramp(b.Sections)
	}
	// the ramp's section a way along it
	at := func(s float64) Section {
		i := 1
		for i+1 < n && along[i] < s {
			i++
		}
		a, c := &b.Sections[i-1], &b.Sections[i]
		t := float32(0)
		if d := along[i] - along[i-1]; d > 0 {
			t = float32(math.Max(0, math.Min(1, (s-along[i-1])/d)))
		}
		out := Section{Height: a.Height + (c.Height-a.Height)*t, Lifts: a.Lifts}
		if t > 0.5 {
			out.Lifts = c.Lifts
		}
		for j := range a.At {
			out.At = append(out.At, a.At[j].Add(mulVec(c.At[j].Sub(a.At[j]), t)))
			if a.Tilts != nil || c.Tilts != nil {
				out.Tilts = append(out.Tilts, a.Tilt(j)+(c.Tilt(j)-a.Tilt(j))*t)
			}
		}
		for e := range 2 {
			out.Out[e] = a.Out[e].Add(mulVec(c.Out[e].Sub(a.Out[e]), t))
		}
		return out
	}
	// a riser wherever the ramp has climbed or fallen half a riser past the tread: every riser
	// as high as every other, a tread as deep as the ramp is gentle, the first and the last its
	// landings, standing as the ramp's ends do
	riser := (head - foot) / float64(steps)
	half := math.Abs(riser)/2 + 1e-6
	out := make([]Section, 0, 2*steps+2)
	var levels []int
	level, from := 0, 0.0
	tread := func(to float64) {
		out = append(out, at(from), at(to))
		levels = append(levels, level)
		from = to
	}
	for i := 1; i < n; i++ {
		ha, hc := top(i-1), top(i)
		for {
			here := foot + float64(level)*riser
			if math.Abs(hc-here) <= half {
				break
			}
			way := 1.0
			if hc < here {
				way = -1
			}
			s := along[i-1] + (here+way*math.Abs(riser)/2-ha)/(hc-ha)*(along[i]-along[i-1])
			tread(min(max(s, from), along[i]))
			if (riser > 0) == (way > 0) {
				level++
			} else {
				level--
			}
		}
	}
	tread(total)
	over := ramp(out)
	for k, level := range levels {
		high := float32(foot + float64(level)*riser)
		for _, s := range []*Section{&out[2*k], &out[2*k+1]} {
			s.Height = high - lift(s)
		}
	}
	out[0].Height, out[len(out)-1].Height = b.Sections[0].Height, b.Sections[n-1].Height
	return out, over
}

func mulVec(v geom.Vec, k float32) geom.Vec { return geom.NewVec(v.X*k, v.Y*k) }

// footways lays the network's footways and flights of steps as beds, each end that meets
// something walked standing on its edge at its height: those meeting a footway after it
func (o *On) footways(n *roads.Network, g func(xy) float32, r *rims, st *streets) {
	var left []int
	for fi := range n.Footways {
		if n.Footways[fi].Laid() {
			left = append(left, fi)
		}
	}
	if len(left) == 0 {
		return
	}
	laid := map[int]bool{}
	for len(left) > 0 {
		var wait []int
		for _, fi := range left {
			f := &n.Footways[fi]
			waits := false
			for _, e := range f.Ends {
				waits = waits || e.Meets == roads.OnFootway && e.Footway >= 0 &&
					e.Footway != fi && !laid[e.Footway]
			}
			if waits {
				wait = append(wait, fi)
				continue
			}
			laid[fi] = true
			if b, ok := footBed(n, fi, g, r, st); ok {
				r.foot(&b)
				o.Beds = append(o.Beds, b)
			}
		}
		if len(wait) == len(left) {
			// each waits for another of them: the first is laid as it stands
			laid[wait[0]] = true
			if b, ok := footBed(n, wait[0], g, r, st); ok {
				r.foot(&b)
				o.Beds = append(o.Beds, b)
			}
			wait = wait[1:]
		}
		left = wait
	}
}

// footing is how a footway's bed is laid where it leads to a door: along a part of its line
// where path is given, as a flight of steps, an end told standing on what on names, nothing
// where nil and uncapped either way, its way level from it as far as flat where that is more
// than any end's
type footing struct {
	path   []xy
	flight bool
	told   [2]bool
	on     [2]*rim
	flat   [2]float64
}

// footBed is a footway as a bed: along its line at the ground's height evened, an end that
// meets something walked level with it on its edge
func footBed(n *roads.Network, fi int, g func(xy) float32, r *rims, st *streets) (Bed, bool) {
	return footLaid(&n.Footways[fi], fi, footing{}, g, r, st)
}

// footLaid is footBed of a footway laid as ft says
func footLaid(f *roads.Footway, fi int, ft footing, g func(xy) float32, r *rims,
	st *streets) (Bed, bool) {
	path := ft.path
	if path == nil {
		path = xys(f.Path)
	}
	l := lineOf(path)
	bands, edges := bandsOf(f.Across)
	w := walkOf(bands)
	if l.total < bedLeast || len(l.pts) < 2 || w < 0 {
		return Bed{}, false
	}
	if ft.flight {
		bands = slices.Clone(bands)
		bands[w].Kind = Steps
	}
	b := Bed{Stretch: -1, Junction: -1, Footway: fi, Bands: bands, Banked: [2]bool{true, true}}
	grade, apart := footGrade, bedApart
	if b.Flight() {
		grade, apart = flightGrade, flightApart
	}
	var along []float64
	for k := 1; k < len(l.pts); k++ {
		seg := l.at[k] - l.at[k-1]
		parts := max(1, int(math.Ceil(seg/apart)))
		for q := range parts {
			along = append(along, l.at[k-1]+seg*float64(q)/float64(parts))
		}
	}
	along = append(along, l.total)
	// what each end stands on, and how high
	var met [2]bool
	var on [2]rim
	var high [2]float64
	for e, p := range [2]xy{l.pts[0], l.pts[len(l.pts)-1]} {
		switch {
		case ft.told[e]:
			if ft.on[e] != nil {
				on[e], met[e] = *ft.on[e], true
				_, high[e] = on[e].by(p)
			}
		case f.Ends[e].Joins():
			on[e], high[e], met[e] = r.near(p, footMeets)
			b.Capped[e] = !met[e] && f.Ends[e].Meets == roads.Loose
		default:
			b.Capped[e] = f.Ends[e].Meets == roads.Loose
		}
	}
	// how far from each met end the way alone lies: till both its edges are past the rim
	flat := [2]float64{footFlat, footFlat}
	var marks []float64
	for e, from := range [2]float64{0, l.total} {
		if !met[e] {
			continue
		}
		way := 1 - 2*float64(e)
		if l.total < footLeast {
			// a short one's landing is told alone, a third of it at the most
			if ft.told[e] {
				flat[e] = min(max(flat[e], ft.flat[e]), l.total/3)
				marks = append(marks, from+way*flat[e])
			}
			continue
		}
		at, dir := l.frame(from)
		for _, edge := range edges[w : w+2] {
			q := at.add(dir.left().mul(edge))
			if t, ok := toRim(q, dir.mul(way), on[e]); ok {
				flat[e] = max(flat[e], min(math.Abs(t)+footPast, 2*footMeets))
			}
		}
		flat[e] = min(max(flat[e], ft.flat[e]), l.total/2-footSunk)
		marks = append(marks, from+way*flat[e], from+way*(flat[e]+footSunk))
	}
	along = marked(along, append(marks, foldMarks(l, edges[0], edges[len(edges)-1])...))
	heights := make([]float64, len(along))
	for i, a := range along {
		heights[i] = float64(g(l.point(a)))
	}
	// an end that meets something stands as high as it, whatever the ground there
	lift := float64(bands[w].Lift)
	last := len(along) - 1
	for e, k := range [2]int{0, last} {
		if met[e] {
			heights[k] = high[e] - lift
		}
	}
	if b.Flight() {
		// a landing at each end that meets something, as far as its way lies alone there
		lo, hi := 0.0, l.total
		if met[0] {
			lo = flat[0]
		}
		if met[1] {
			hi = l.total - flat[1]
		}
		if ft.flight && hi > lo {
			// a door's flight climbs straight between its landings, whatever the ground
			// under it: its ends stand where the floor and its foot do
			foot, head := heights[0], heights[last]
			for i, a := range along {
				heights[i] = foot + (head-foot)*min(max((a-lo)/(hi-lo), 0), 1)
			}
		} else {
			heights = flown(along, heights, lo, hi, grade)
		}
	} else {
		evened(along, heights)
		heights = sloped(along, heights, grade)
	}
	// beside a street, a part of its cross-section: no verge of its own toward it
	var sides []int
	var gaps []float64
	if !b.Flight() {
		sides, gaps = alongStreet(l, along, heights, edges, w, lift, st, func(i int) bool {
			a := along[i]
			return !(met[0] && a <= flat[0]+footSunk) && !(met[1] && a >= l.total-flat[1]-footSunk)
		})
	}
	half := float64(f.Across.Half())
	for i, a := range along {
		at, dir := l.frame(a)
		side := dir.left()
		sec := Section{Height: float32(heights[i]),
			Out: [2]geom.Vec{side.mul(-1).vec(), side.vec()}}
		alone, by := false, 0
		for e, from := range [2]float64{0, l.total} {
			if met[e] && math.Abs(a-from) <= flat[e]+1e-6 {
				// its way alone, level with what it meets
				sec.Height += float32(lift)
				sec.Lifts = make([]float32, len(bands))
				alone, by = true, e
				break
			}
		}
		for j, edge := range edges {
			if alone {
				edge = edges[min(max(j, w), w+1)]
			}
			if sides != nil && sides[i] >= 0 && (j < w || j > w+1) {
				// a sidewalk: its verges give way to what fronts it, its outer one toward the
				// street reaching the street's edge, no gap left between them
				edge = edges[min(max(j, w), w+1)]
				switch {
				case sides[i] == 0 && j == 0:
					edge -= gaps[i]
				case sides[i] == 1 && j == len(edges)-1:
					edge += gaps[i]
				}
			}
			// a footway stops short of another leg of its own line
			q := at.add(side.mul(l.held(a, at, side, edge)))
			if alone && i != 0 && i != last {
				// past the edge it meets it lies as that edge does, climbing along it: on
				// what stands past the edge, with no step down its side
				z := high[by]
				if ft.told[by] {
					_, z = on[by].by(q)
				} else if _, h, ok := r.near(q, 2*footMeets+footOnto); ok {
					z = h
				}
				sec.Tilts = append(sec.Tilts, float32(z+footOver)-sec.Height)
			}
			if e := i / max(last, 1); (i == 0 || i == last) && met[e] {
				// on the edge it meets, and as high as the edge stands there
				q = ontoRim(q, dir.mul(1-2*float64(e)), on[e], half)
				under, _, ok := r.near(q, footOnto)
				if ft.told[e] {
					under, ok = on[e], true
				}
				if ok {
					var z float64
					q, z = under.by(q)
					sec.Tilts = append(sec.Tilts, float32(z+footOver)-sec.Height)
				} else {
					sec.Tilts = append(sec.Tilts, 0)
				}
			}
			sec.At = append(sec.At, q.placed())
		}
		if e := i / max(last, 1); (i == 0 || i == last) && met[e] {
			pastCorners(&sec, dir.mul(2*float64(e)-1), r)
		}
		b.Sections = append(b.Sections, sec)
	}
	b.alongside = sides
	b.unfolded()
	return b, true
}

// flown are a flight's heights at its stations: level as far as lo and from hi on, its
// landings on what its ends meet, and straight between them, bent only where the ground parts
// from the line by more than flightOff and no steeper than grade, so its steps are alike all
// along a stretch whatever the ground does under it
func flown(along, heights []float64, lo, hi, grade float64) []float64 {
	last := len(along) - 1
	if hi-lo < bedLeast {
		lo, hi = along[0], along[last]
	}
	at, high := []float64{lo}, []float64{heights[0]}
	for i, a := range along {
		if a > lo+bedLeast && a < hi-bedLeast {
			at, high = append(at, a), append(high, heights[i])
		}
	}
	at, high = append(at, hi), append(high, heights[last])
	bends := []int{0}
	var split func(a, c int)
	split = func(a, c int) {
		worst, bend := flightOff, -1
		for i := a + 1; i < c; i++ {
			t := (at[i] - at[a]) / (at[c] - at[a])
			if off := math.Abs(high[i] - high[a] - (high[c]-high[a])*t); off > worst {
				worst, bend = off, i
			}
		}
		if bend < 0 {
			bends = append(bends, c)
			return
		}
		split(a, bend)
		split(bend, c)
	}
	split(0, len(at)-1)
	for k, i := range bends {
		at[k], high[k] = at[i], high[i]
	}
	at, high = at[:len(bends)], sloped(at[:len(bends)], high[:len(bends)], grade)
	out := make([]float64, len(along))
	k := 1
	for i, a := range along {
		a = min(max(a, lo), hi)
		for k+1 < len(at) && at[k] < a {
			k++
		}
		out[i] = high[k-1] + (high[k]-high[k-1])*(a-at[k-1])/(at[k]-at[k-1])
	}
	return out
}

// pastCorners draws a footway's end, its places on the edge it meets, on along its way out
// footPast past that edge's corners, where they lie past the line between its places: the end
// lies over what it meets all across, wherever the edge bends
func pastCorners(sec *Section, way xy, r *rims) {
	a, b := xyOf(sec.At[0]), xyOf(sec.At[len(sec.At)-1])
	ab := b.sub(a)
	turn := ab.cross(way)
	if ab.len() < footPast || math.Abs(turn) < 0.3*ab.len() {
		return
	}
	deep := 0.0
	parts := int(math.Ceil(ab.len() / footOnto))
	for k := 1; k < parts; k++ {
		under, _, ok := r.near(a.add(ab.mul(float64(k)/float64(parts))), footOnto)
		if !ok {
			continue
		}
		for _, c := range [2]xy{under.a, under.b} {
			// the corner at a + s·ab + t·way
			d := c.sub(a)
			s, t := d.cross(way)/turn, ab.cross(d)/turn
			if s > 0 && s < 1 && t <= footOnto {
				deep = math.Max(deep, t)
			}
		}
	}
	for j := range sec.At {
		sec.At[j] = xyOf(sec.At[j]).add(way.mul(deep + footPast)).placed()
	}
}

// ontoRim is a place of a footway's end led along its way, in from the end, onto the line of
// the rim the end stands on: no farther than the footway is wide, and where it is led at all
func ontoRim(q, in xy, on rim, half float64) xy {
	t, ok := toRim(q, in, on)
	if !ok || t > footFlat*0.8 || t < -(2*half+1) {
		return q
	}
	return q.add(in.mul(t))
}

// toRim is how far along a way from a place the line of a rim lies, none where the way runs
// nearly along it
func toRim(q, in xy, on rim) (float64, bool) {
	ab := on.b.sub(on.a).unit()
	turn := in.cross(ab)
	if math.Abs(turn) < 0.3 {
		return 0, false
	}
	return on.a.sub(q).cross(ab) / turn, true
}
