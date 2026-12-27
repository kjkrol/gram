package site

import (
	"cmp"
	"container/heap"
	"maps"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// An estate, metres but the climb, a rise a metre along: how far apart two buildings' outlines
// lie at the most to be of one, how steep its plane lies at the most and how far off it the
// ground under its buildings and between them stands, how far from its buildings and squares
// the ground lies on its plane and how far it has come back to its own, how far the ground is
// moved at the most, how far apart the ground is asked along an outline, and the side of the
// squares its members are found by.
const (
	estateJoin   = 16.0
	estateGrade  = 0.0875 // 5°
	estateFit    = 0.3
	estateIn     = 12.0
	estateOut    = 28.0
	estateMost   = 1.0
	estateApart  = 8.0
	estateSquare = 16.0
)

// A square's plateau, metres but the climb, a rise a metre along: how far round its squares
// the ground lies on their plane, how far beyond it has come back to its own at the least
// and at the most, and how much steeper than it lay the ground climbs coming back.
const (
	plateauIn   = 14.0
	plateauOut  = 24.0
	plateauMost = 96.0
	plateauEase = 0.03
	// how near two plateaus lie for the ground between them to be asked how steep it is
	plateauNear = 2 * plateauIn
)

// Estates are a level's buildings standing near each other on ground a plane lies along,
// each group an estate, and its squares that are one ground, each a plateau: an estate's
// ground and the roads through it on its plane, a plateau's and all round it on its own.
type Estates struct {
	planes  []estatePlane
	members []estateMember
	by      map[[2]int32][]int32
	built   int
	// the squares' plateaus, their squares and car parks, each of the plateau its estate
	// numbers, and those within a plateau's reach of a square of estateSquare
	plateaus []plateau
	squares  []estateMember
	bySquare map[[2]int32][]int32
}

// plateau is the ground of squares that are one: the plane it lies on and how far off them
// the ground has come back to its own
type plateau struct {
	plane estatePlane
	out   float64
}

// estatePlane is the plane an estate's ground lies on: its height at a place and its climb
type estatePlane struct {
	mid  xy
	z    float64
	a, b float64
}

func (p *estatePlane) at(q xy) float64 { return p.z + p.a*(q.x-p.mid.x) + p.b*(q.y-p.mid.y) }

// estateMember is a building's outline or a square's of an estate, and the box round it
type estateMember struct {
	ring   []xy
	lo, hi xy
	estate int32
}

// spot is a place of the ground and how high it stands
type spot struct{ x, y, z float64 }

// plot is the ground an estate is fitted to as it gathers: its spots and their sums, by which
// the plane nearest them is told without walking them
type plot struct {
	spots     []spot
	sums      [9]float64
	buildings int
}

// summed are sums with a spot's added: of x, y, z and their products two at a time
func summed(sums [9]float64, s spot) [9]float64 {
	for i, v := range [9]float64{s.x, s.y, s.z, s.x * s.x, s.x * s.y, s.y * s.y, s.x * s.z,
		s.y * s.z, s.z * s.z} {
		sums[i] += v
	}
	return sums
}

func (p *plot) put(s spot) {
	p.spots = append(p.spots, s)
	p.sums = summed(p.sums, s)
}

// planeOver is the plane nearest the spots of two plots and some more and how far off it they
// stand, their root mean square; false where it is steeper than estateGrade
func planeOver(a, b *plot, more []spot) (estatePlane, float64, bool) {
	n := float64(len(a.spots) + len(b.spots) + len(more))
	sums := a.sums
	for i, v := range b.sums {
		sums[i] += v
	}
	for _, s := range more {
		sums = summed(sums, s)
	}
	p, off := planeAmid(sums, n)
	return p, off, math.Hypot(p.a, p.b) <= estateGrade
}

// planeAmid is the plane nearest n spots by their sums and how far off it they stand
func planeAmid(sums [9]float64, n float64) (estatePlane, float64) {
	x, y, z := sums[0]/n, sums[1]/n, sums[2]/n
	p := estatePlane{mid: xy{x, y}, z: z}
	cxx, cxy, cyy := sums[3]/n-x*x, sums[4]/n-x*y, sums[5]/n-y*y
	cxz, cyz, czz := sums[6]/n-x*z, sums[7]/n-y*z, sums[8]/n-z*z
	if det := cxx*cyy - cxy*cxy; det > 1e-6 {
		p.a, p.b = (cxz*cyy-cyz*cxy)/det, (cyz*cxx-cxz*cxy)/det
	}
	return p, math.Sqrt(math.Max(0, czz-p.a*cxz-p.b*cyz))
}

// planeBy is the plane nearest some spots, about their middle no steeper than steepest
func planeBy(spots []spot, steepest float64) estatePlane {
	var sums [9]float64
	for _, s := range spots {
		sums = summed(sums, s)
	}
	p, _ := planeAmid(sums, float64(len(spots)))
	if steep := math.Hypot(p.a, p.b); steep > steepest {
		p.a, p.b = p.a*steepest/steep, p.b*steepest/steep
	}
	return p
}

// fits reports whether every spot of some stands within estateFit of a plane
func (p *estatePlane) fits(spots ...[]spot) bool {
	for _, ss := range spots {
		for _, s := range ss {
			if math.Abs(s.z-p.at(xy{s.x, s.y})) > estateFit {
				return false
			}
		}
	}
	return true
}

// gathering is two gatherings of buildings one plane may lie along, as they stood when it was
// found, and how far off the plane their ground stands
type gathering struct {
	off  float64
	a, b int32
	at   [2]int
}

// gatherings are those waiting, the one whose ground lies nearest a plane first
type gatherings []gathering

func (g gatherings) Len() int { return len(g) }
func (g gatherings) Less(i, j int) bool {
	return cmp.Or(cmp.Compare(g[i].off, g[j].off), cmp.Compare(g[i].a, g[j].a),
		cmp.Compare(g[i].b, g[j].b)) < 0
}
func (g gatherings) Swap(i, j int) { g[i], g[j] = g[j], g[i] }
func (g *gatherings) Push(x any)   { *g = append(*g, x.(gathering)) }
func (g *gatherings) Pop() any {
	old := *g
	x := old[len(old)-1]
	*g = old[:len(old)-1]
	return x
}

// spotsOf are the places the ground is asked at under an outline: its corners, its edges
// every estateApart and its middle
func spotsOf(ring []xy, ground func(geom.Vec) float32) []spot {
	var out []spot
	var mid xy
	put := func(p xy) { out = append(out, spot{p.x, p.y, float64(ground(p.vec()))}) }
	for i, a := range ring {
		d := ring[(i+1)%len(ring)].sub(a)
		parts := max(int(math.Ceil(d.len()/estateApart)), 1)
		for q := range parts {
			put(a.add(d.mul(float64(q) / float64(parts))))
		}
		mid = mid.add(a.mul(1 / float64(len(ring))))
	}
	put(mid)
	return out
}

// ringsApart is how far apart two outlines lie, nothing where one reaches into the other, and
// the place midway between them where they lie nearest
func ringsApart(a, b []xy) (float64, xy) {
	best, at := math.Inf(1), xy{}
	for _, pair := range [2][2][]xy{{a, b}, {b, a}} {
		for _, p := range pair[0] {
			if inside(pair[1], p) {
				return 0, p
			}
			for i, q := range pair[1] {
				r := pair[1][(i+1)%len(pair[1])]
				qr := r.sub(q)
				t := 0.0
				if l2 := qr.dot(qr); l2 > 0 {
					t = math.Max(0, math.Min(1, p.sub(q).dot(qr)/l2))
				}
				on := q.add(qr.mul(t))
				if d := on.sub(p).len(); d < best {
					best, at = d, on.add(p).mul(0.5)
				}
			}
		}
	}
	return best, at
}

// EstatesOf are the estates of buildings over a ground and the plateaus of a network's squares
// and car parks: buildings no farther apart than a street is wide gathered, the nearest
// first, while one plane no steeper than a gentle street lies along the ground under them all.
func EstatesOf(n *roads.Network, buildings []mapfile.Footprint,
	ground func(geom.Vec) float32) *Estates {
	e := &Estates{by: map[[2]int32][]int32{}, bySquare: map[[2]int32][]int32{}}
	e.plateausOf(n, ground)
	rings := make([][]xy, len(buildings))
	boxes := make([][2]xy, len(buildings))
	plots := make([]*plot, len(buildings))
	near := map[[2]int32][]int32{}
	square := func(v float64) int32 { return int32(math.Floor(v / (2 * estateJoin))) }
	for i, b := range buildings {
		rings[i] = xys(b.Outline())
		lo, hi := boxOf(rings[i])
		boxes[i] = [2]xy{lo, hi}
		plots[i] = &plot{buildings: 1}
		for _, s := range spotsOf(rings[i], ground) {
			plots[i].put(s)
		}
		for x := square(lo.x - estateJoin/2); x <= square(hi.x+estateJoin/2); x++ {
			for y := square(lo.y - estateJoin/2); y <= square(hi.y+estateJoin/2); y++ {
				near[[2]int32{x, y}] = append(near[[2]int32{x, y}], int32(i))
			}
		}
	}
	// what lies between two gatherings near each other: the ground midway between each two of
	// their buildings no farther apart than estateJoin
	between := make([]map[int32][]spot, len(buildings))
	seen := map[[2]int32]bool{}
	for _, is := range near {
		for k, a := range is {
			for _, b := range is[k+1:] {
				a, b := min(a, b), max(a, b)
				if seen[[2]int32{a, b}] {
					continue
				}
				seen[[2]int32{a, b}] = true
				la, ha, lb, hb := boxes[a][0], boxes[a][1], boxes[b][0], boxes[b][1]
				if la.x-hb.x > estateJoin || lb.x-ha.x > estateJoin ||
					la.y-hb.y > estateJoin || lb.y-ha.y > estateJoin {
					continue
				}
				d, at := ringsApart(rings[a], rings[b])
				if d > estateJoin {
					continue
				}
				amid := spot{at.x, at.y, float64(ground(at.vec()))}
				for _, pair := range [2][2]int32{{a, b}, {b, a}} {
					if between[pair[0]] == nil {
						between[pair[0]] = map[int32][]spot{}
					}
					between[pair[0]][pair[1]] = []spot{amid}
				}
			}
		}
	}
	// the two whose ground lies nearest one plane gathered first, so an estate ends where the
	// ground turns
	var waiting gatherings
	ask := func(a, b int32) {
		a, b = min(a, b), max(a, b)
		if _, off, ok := planeOver(plots[a], plots[b], between[a][b]); ok && off <= estateFit {
			heap.Push(&waiting, gathering{off, a, b,
				[2]int{len(plots[a].spots), len(plots[b].spots)}})
		}
	}
	for a := range buildings {
		for _, b := range slices.Sorted(maps.Keys(between[a])) {
			if int32(a) < b {
				ask(int32(a), b)
			}
		}
	}
	root := make([]int32, len(buildings))
	for i := range root {
		root[i] = int32(i)
	}
	planes := map[int32]estatePlane{}
	for waiting.Len() > 0 {
		g := heap.Pop(&waiting).(gathering)
		a, b := g.a, g.b
		if plots[a] == nil || plots[b] == nil || len(plots[a].spots) != g.at[0] ||
			len(plots[b].spots) != g.at[1] {
			continue
		}
		pl, _, _ := planeOver(plots[a], plots[b], between[a][b])
		if !pl.fits(plots[a].spots, plots[b].spots, between[a][b]) {
			continue
		}
		for _, s := range slices.Concat(plots[b].spots, between[a][b]) {
			plots[a].put(s)
		}
		plots[a].buildings += plots[b].buildings
		plots[b], root[b] = nil, a
		planes[a] = pl
		delete(between[a], b)
		for c, amid := range between[b] {
			if c != a {
				between[a][c] = append(between[a][c], amid...)
				between[c][a] = between[a][c]
				delete(between[c], b)
			}
		}
		between[b] = nil
		for _, c := range slices.Sorted(maps.Keys(between[a])) {
			ask(a, c)
		}
	}
	find := func(i int32) int32 {
		for root[i] != i {
			i = root[i]
		}
		return i
	}
	number := map[int32]int32{}
	for i := range buildings {
		r := find(int32(i))
		if plots[r].buildings < 2 {
			continue
		}
		k, ok := number[r]
		if !ok {
			k = int32(len(e.planes))
			number[r] = k
			e.planes = append(e.planes, planes[r])
		}
		e.put(rings[i], k)
		e.built++
	}
	return e
}

// zonesOf numbers outlines by the ground they are one of: those no farther apart than
// plazaJoins, through others too, the least of them the zone's number; two of the first
// firm alone are of one, no two of the rest
func zonesOf(rings [][]xy, firm int) []int {
	zone := make([]int, len(rings))
	boxes := make([][2]xy, len(rings))
	for i, ring := range rings {
		zone[i] = i
		boxes[i][0], boxes[i][1] = boxOf(ring)
	}
	find := func(i int) int {
		for zone[i] != i {
			zone[i] = zone[zone[i]]
			i = zone[i]
		}
		return i
	}
	for i := range rings {
		for j := range i {
			la, ha, lb, hb := boxes[i][0], boxes[i][1], boxes[j][0], boxes[j][1]
			if la.x-hb.x > plazaJoins || lb.x-ha.x > plazaJoins || la.y-hb.y > plazaJoins ||
				lb.y-ha.y > plazaJoins || j >= firm || find(i) == find(j) {
				continue
			}
			if d, _ := ringsApart(rings[i], rings[j]); d <= plazaJoins {
				a, b := find(i), find(j)
				zone[max(a, b)] = min(a, b)
			}
		}
	}
	for i := range zone {
		zone[i] = find(i)
	}
	return zone
}

// plateausOf gathers a network's squares and car parks into plateaus: those that are one
// ground, the junctions by them, and those near each other the ground would climb between
// steeper than a road does, on one plane no steeper than plazaGrade, the nearest the ground
// under them
func (e *Estates) plateausOf(n *roads.Network, ground func(geom.Vec) float32) {
	if n == nil {
		return
	}
	var rings [][]xy
	for _, outlines := range [2][][]geom.Vec{squareOutlines(n), parkOutlines(n)} {
		for _, o := range outlines {
			if ring := xys(o); len(ring) >= 3 && math.Abs(area(ring))/2 >= plazaLeast {
				rings = append(rings, ring)
			}
		}
	}
	// a junction by a square is of its ground, and so are two squares it lies by
	firm := len(rings)
	for ji := range n.Junctions {
		j := &n.Junctions[ji]
		if j.Level != 0 || j.Refused != "" || len(j.Outline) < 3 {
			continue
		}
		ring := xys(j.Outline)
		lo, hi := boxOf(ring)
		for _, square := range rings[:firm] {
			sl, sh := boxOf(square)
			if lo.x-sh.x > plazaJoins || sl.x-hi.x > plazaJoins || lo.y-sh.y > plazaJoins ||
				sl.y-hi.y > plazaJoins {
				continue
			}
			if d, _ := ringsApart(ring, square); d <= plazaJoins {
				rings = append(rings, ring)
				break
			}
		}
	}
	zones := zonesOf(rings, firm)
	boxes := make([][2]xy, len(rings))
	own := make([][]spot, len(rings))
	for i, ring := range rings {
		boxes[i][0], boxes[i][1] = boxOf(ring)
		own[i] = spotsOf(ring, ground)
	}
	var spots [][]spot
	// two plateaus the ground could not come between as gently as a road climbs are one
	for {
		spots = make([][]spot, len(rings))
		for i := range rings {
			spots[zones[i]] = append(spots[zones[i]], own[i]...)
		}
		planes := make([]estatePlane, len(rings))
		for z, of := range spots {
			if len(of) > 0 {
				planes[z] = planeBy(of, plazaGrade)
			}
		}
		joined := false
		for i := range rings {
			for j := range i {
				la, ha, lb, hb := boxes[i][0], boxes[i][1], boxes[j][0], boxes[j][1]
				if zones[i] == zones[j] || la.x-hb.x > plateauNear || lb.x-ha.x > plateauNear ||
					la.y-hb.y > plateauNear || lb.y-ha.y > plateauNear {
					continue
				}
				d, at := ringsApart(rings[i], rings[j])
				if d > plateauNear ||
					math.Abs(planes[zones[i]].at(at)-planes[zones[j]].at(at)) <= bedGrade*d {
					continue
				}
				from, to := max(zones[i], zones[j]), min(zones[i], zones[j])
				for k := range zones {
					if zones[k] == from {
						zones[k] = to
					}
				}
				planes[from] = planes[to]
				joined = true
			}
		}
		if !joined {
			break
		}
	}
	number := map[int]int32{}
	for i, ring := range rings {
		k, ok := number[zones[i]]
		if !ok {
			t := plateau{plane: planeBy(spots[zones[i]], plazaGrade)}
			for _, s := range spots[zones[i]] {
				t.out = math.Max(t.out, math.Abs(s.z-t.plane.at(xy{s.x, s.y})))
			}
			t.out = plateauIn + math.Max(plateauOut, math.Min(plateauMost, t.out/plateauEase))
			k = int32(len(e.plateaus))
			number[zones[i]] = k
			e.plateaus = append(e.plateaus, t)
		}
		lo, hi := boxOf(ring)
		mi := int32(len(e.squares))
		e.squares = append(e.squares, estateMember{ring: ring, lo: lo, hi: hi, estate: k})
		out := e.plateaus[k].out
		for x := estateSquareOf(lo.x - out); x <= estateSquareOf(hi.x+out); x++ {
			for y := estateSquareOf(lo.y - out); y <= estateSquareOf(hi.y+out); y++ {
				e.bySquare[[2]int32{x, y}] = append(e.bySquare[[2]int32{x, y}], mi)
			}
		}
	}
}

func squareOutlines(n *roads.Network) [][]geom.Vec {
	out := make([][]geom.Vec, len(n.Squares))
	for i := range n.Squares {
		out[i] = n.Squares[i].Outline
	}
	return out
}

func parkOutlines(n *roads.Network) [][]geom.Vec {
	out := make([][]geom.Vec, len(n.Parks))
	for i := range n.Parks {
		out[i] = n.Parks[i].Outline
	}
	return out
}

// off is how far off a member's outline a place lies, nothing within it, where nearer than
// best: best itself where not
func (m *estateMember) off(p xy, best float64) float64 {
	dx := math.Max(0, math.Max(m.lo.x-p.x, p.x-m.hi.x))
	dy := math.Max(0, math.Max(m.lo.y-p.y, p.y-m.hi.y))
	if dx >= best || dy >= best || dx*dx+dy*dy >= best*best {
		return best
	}
	if inside(m.ring, p) {
		return 0
	}
	d := best
	for i, a := range m.ring {
		d = math.Min(d, segDist(p, a, m.ring[(i+1)%len(m.ring)]))
	}
	return d
}

// raised is how high the squares' plateaus in reach of a place standing h high have it
// stand, and how much of that it takes: all of it on a plateau and within plateauIn of one,
// the less the farther, none where it has come back to its own
func (e *Estates) raised(p xy, h float64) (float64, float64) {
	list := e.bySquare[[2]int32{estateSquareOf(p.x), estateSquareOf(p.y)}]
	if len(list) == 0 {
		return h, 0
	}
	var near [4]struct {
		plateau int32
		d       float64
	}
	n := 0
	for _, mi := range list {
		m := &e.squares[mi]
		k := 0
		for k < n && near[k].plateau != m.estate {
			k++
		}
		best := e.plateaus[m.estate].out
		if k < n {
			best = near[k].d
		}
		d := m.off(p, best)
		if d >= best || k == len(near) {
			continue
		}
		if k == n {
			n++
			near[k].plateau = m.estate
		}
		near[k].d = d
	}
	var sum, weights, most float64
	for _, at := range near[:n] {
		t := &e.plateaus[at.plateau]
		if at.d == 0 {
			return t.plane.at(p), 1
		}
		share := 1.0
		if at.d > plateauIn {
			u := (t.out - at.d) / (t.out - plateauIn)
			share = u * u * (3 - 2*u)
		}
		w := share / ((at.d + 0.01) * (at.d + 0.01))
		sum, weights, most = sum+w*(t.plane.at(p)-h), weights+w, math.Max(most, share)
	}
	if weights == 0 {
		return h, 0
	}
	return h + sum/weights, most
}

// put adds an outline to an estate's members, found by the squares within estateOut of it
func (e *Estates) put(ring []xy, estate int32) {
	lo, hi := boxOf(ring)
	mi := int32(len(e.members))
	e.members = append(e.members, estateMember{ring: ring, lo: lo, hi: hi, estate: estate})
	x0, x1 := estateSquareOf(lo.x-estateOut), estateSquareOf(hi.x+estateOut)
	y0, y1 := estateSquareOf(lo.y-estateOut), estateSquareOf(hi.y+estateOut)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			e.by[[2]int32{x, y}] = append(e.by[[2]int32{x, y}], mi)
		}
	}
}

func estateSquareOf(v float64) int32 { return int32(math.Floor(v / estateSquare)) }

// each calls do with every member whose box lies within a reach of a box, once each; the reach
// is estateOut at the most
func (e *Estates) each(lo, hi xy, reach float64, do func(mi int32)) {
	done := map[int32]bool{}
	for x := estateSquareOf(lo.x); x <= estateSquareOf(hi.x); x++ {
		for y := estateSquareOf(lo.y); y <= estateSquareOf(hi.y); y++ {
			for _, mi := range e.by[[2]int32{x, y}] {
				m := &e.members[mi]
				if done[mi] || m.lo.x-hi.x > reach || lo.x-m.hi.x > reach ||
					m.lo.y-hi.y > reach || lo.y-m.hi.y > reach {
					continue
				}
				done[mi] = true
				do(mi)
			}
		}
	}
}

// Count is how many estates and plateaus there are and how many buildings stand in the
// estates.
func (e *Estates) Count() (estates, buildings int) {
	if e == nil {
		return 0, 0
	}
	return len(e.planes) + len(e.plateaus), e.built
}

// Level is the height of the ground at a place standing h high, levelled: on a plateau's
// plane on its squares and round them, on its estate's by the estate's buildings, its own
// again some way off them.
func (e *Estates) Level(at geom.Vec, h float32) float32 {
	if e == nil {
		return h
	}
	p := xyOf(at)
	to, share := e.raised(p, float64(h))
	if share >= 1 {
		return float32(to)
	}
	z := e.settled(p, h)
	if share <= 0 {
		return z
	}
	return float32(share*to + (1-share)*float64(z))
}

// settled is the height of the ground at a place standing h high by the estates of buildings
// in reach of it
func (e *Estates) settled(p xy, h float32) float32 {
	if len(e.planes) == 0 {
		return h
	}
	list := e.by[[2]int32{estateSquareOf(p.x), estateSquareOf(p.y)}]
	if len(list) == 0 {
		return h
	}
	// the nearest member of each estate in reach; more than a few in reach of one place, the
	// farthest give way
	var near [4]struct {
		estate int32
		d      float64
	}
	n := 0
	for _, mi := range list {
		m := &e.members[mi]
		k := 0
		for k < n && near[k].estate != m.estate {
			k++
		}
		best := estateOut
		if k < n {
			best = near[k].d
		}
		d := m.off(p, best)
		if d >= best {
			continue
		}
		if k == n {
			if n == len(near) {
				k = 0
				for q := range near {
					if near[q].d > near[k].d {
						k = q
					}
				}
				if near[k].d <= d {
					continue
				}
			} else {
				n++
			}
			near[k].estate = m.estate
		}
		near[k].d = d
	}
	if n == 0 {
		return h
	}
	var sum, weights, most float64
	for _, at := range near[:n] {
		share := 1.0
		if at.d > estateIn {
			t := (estateOut - at.d) / (estateOut - estateIn)
			share = t * t * (3 - 2*t)
		}
		w := share / (at.d + 0.5)
		sum, weights = sum+w*(e.planes[at.estate].at(p)-float64(h)), weights+w
		most = math.Max(most, share)
	}
	if weights == 0 {
		return h
	}
	off := math.Max(-estateMost, math.Min(estateMost, sum/weights*most))
	return h + float32(off)
}
