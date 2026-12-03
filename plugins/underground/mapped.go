package underground

import (
	"fmt"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/underground/site"
)

// how much ground a tube of a map's storeys keeps over its roof at the least where the ground
// drawn lies low over it, metres
const roofCover = 0.3

// how far apart a tube's stations stand at the least as its stretches are laid, metres
const stationApart = 0.5

// how many publishes after the level a complex of a map's tubes is drawn at changes its roofs
// and frames are fitted again to the ground drawn: the finer ground is read meanwhile
const fitAfter = 60

// how far in from its mouth a frame runs at the most where the ground drawn over the tube lies
// lower than the tube's roof, in its room's heights, and how far past the last place it does
const (
	frameReach  = 4
	frameBeyond = 0.1
)

// storeyed is what the tube laid of a map's storeys, where it lies over one: the complexes, by
// sector the complexes whose stretches lie in it (nil in a world of no sectors), the ends where
// a tube meets the ground within its own cell, which nothing closes, and whether the level's
// ground lays the tubes' floors, which they are drawn without then
type storeyed struct {
	mapped    bool
	floored   bool
	complexes []complexDrawn
	sectors   map[int][]int32
	landings  []geom.Vec
}

// a complex of a map's tubes as the tube draws it: its instances in the buffer, from and to, its
// stretches and its mouths in the laid store's, and a place in each sector it lies in
type complexDrawn struct {
	from, to        int
	stretches, end  int
	heads, headsEnd int
	seen            []geom.Vec
}

// how a complex's roofs and frames were last fitted to the ground drawn: at the level it was
// drawn at then (lod.Omitted, never), and the publish they are fitted again at (0, none)
type complexFit struct {
	level lod.Level
	again int
}

// a mouth of a map's tube whose frame is fitted to the ground: its frame's first instance, its
// way from the mouth in, the way's half width, its room and its look
type headFit struct {
	inst  int32
	line  [][3]float32
	half  float32
	clear float32
	look  float32
}

// a stretch of a map's tube whose roof is fitted to the ground: its instance, and whether a mouth
// stands at its beginning (1) and at its end (2), where the roof stands whole
type stretchFit struct {
	inst  int32
	heads uint8
}

// storeysLaid is the stretches of a map's storeys as the game's goroutine keeps them, laid anew
// as the board changes: the instances, what was laid, the stretches whose roofs are fitted, how
// far each roof sinks at its ends, the mouths whose frames are fitted, how each complex was
// fitted and a count of the changes to any of it
type storeysLaid struct {
	at        uint64
	instances []float32
	told      storeyed
	stretches []stretchFit
	sinks     [][2]uint8
	heads     []headFit
	fits      []complexFit
	version   uint64
	frame     int
	// how far the level's meshes drawn at each level lie off its ground at the most
	tolerance [lod.Levels]float32
}

// a sunk piece of a map's storey: its cell and level, the storey, its look and its room
type storeyPiece struct {
	c     cell.ID
	level uint8
	s     *mapfile.Storey
	look  float32
	clear float32
}

// a way of a tube as the stretches lay it: its piece, its half width, its stations at their
// heights, a place a centimetre apart at the least, and the meetings at its ends
type tubeWay struct {
	piece  int
	half   float32
	points [][3]float32
	ends   [2]int
}

// a place the ways of a tube meet at, or one ends at: a node of a storey, a crossing joined to
// the one of the neighbour's storey it leads into; the ways' ends there, a way's index by its end
// (2*way+end), and how far along the tube it lies as the lamps count it
type meeting struct {
	kind  mapfile.NodeKind
	head  bool
	ends  []int
	along float32
	known bool
}

// a node of a map's storey: its cell, its level and its index
type nodeKey struct {
	c     cell.ID
	level uint8
	k     uint16
}

// publishStoreys has the back buffer hold the stretches of the map's storeys m keeps: laid anew
// as the board changes, the roofs and the frames of a complex fitted to the ground drawn over it
// as it comes into view at L4 or finer and as the level it is drawn at changes, and once more a
// while after
func (r *tubes) publishStoreys(m grid.Mapped, back int) {
	s := &r.storeys
	if v := r.p.board.Read(0).Board().Changes() + 1; s.at != v {
		s.at = v
		r.layStoreys(m)
	}
	s.frame++
	if heights := r.p.board.Read(0).Heights(); heights != nil {
		read := r.p.worldPlugin.Read(0)
		for k, c := range s.told.complexes {
			f := &s.fits[k]
			level := finest(read.LevelAt, c.seen)
			switch {
			case level > lod.L4:
				f.level, f.again = level, 0
				continue
			case level != f.level:
				f.level, f.again = level, s.frame+fitAfter
			case f.again != 0 && s.frame >= f.again:
				f.again = 0
			default:
				continue
			}
			if r.fit(c, level, heights) {
				s.version++
			}
		}
	}
	if r.ats[back] == s.version {
		return
	}
	r.ats[back] = s.version
	r.laid[back] = s.told
	b := append(r.bufs[back][:0], s.instances...)
	for i, st := range s.stretches {
		faces := &b[int(st.inst)*tubeFloats+8]
		*faces += float32(s.sinks[i][0])*(1<<sinkShift) +
			float32(s.sinks[i][1])*(1<<(sinkShift+sinkWidth))
	}
	r.bufs[back] = b
}

// finest is the finest level the world is ticked at at places, lod.Omitted for none
func finest(levelAt func(x, y float32) lod.Level, places []geom.Vec) lod.Level {
	out := lod.Omitted
	for _, p := range places {
		out = min(out, levelAt(p.X, p.Y))
	}
	return out
}

// fit has the roofs of c's stretches sink as far as heights, the ground drawn, asks, so much
// more as the meshes drawn at level lie off it, and its frames run in as far as the ground drawn
// lies under their tubes' roofs; true where any changed
func (r *tubes) fit(c complexDrawn, level lod.Level, heights ground.Heights) bool {
	s := &r.storeys
	scale := r.p.worldPlugin.Read(0).Scale()
	cover, least := scale.Units(roofCover)+s.tolerance[level], scale.Units(site.RoofLeast)
	changed := false
	for i := c.stretches; i < c.end; i++ {
		st := s.stretches[i]
		t := s.instances[int(st.inst)*tubeFloats:]
		a, b := [3]float32{t[0], t[1], t[2]}, [3]float32{t[4], t[5], t[6]}
		n := leftOf(a, b, t[3])
		sink := func(q [3]float32) uint8 {
			roof := lowest(heights, q, n) - cover - q[2]
			roof = min(max(roof, least), t[7])
			return uint8(f32.Round((1 - roof/t[7]) * sinkSteps))
		}
		var now [2]uint8
		if st.heads&1 == 0 {
			now[0] = sink(a)
		}
		if st.heads&2 == 0 {
			now[1] = sink(b)
		}
		if now != s.sinks[i] {
			s.sinks[i], changed = now, true
		}
	}
	step := scale.Units(1)
	for i := c.heads; i < c.headsEnd; i++ {
		h := s.heads[i]
		in := frameIn * h.clear
		var along float32
		for k := 1; k < len(h.line) && along < frameReach*h.clear; k++ {
			a, b := h.line[k-1], h.line[k]
			run := f32.Hypot(b[0]-a[0], b[1]-a[1])
			n := leftOf(a, b, h.half+frameThick*h.clear)
			for d := float32(0); d < run && along+d < frameReach*h.clear; d += step {
				t := d / run
				q := [3]float32{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
				if lowest(heights, q, n) < q[2]+(1+frameThick)*h.clear {
					in = max(in, along+d+frameBeyond*h.clear)
				}
			}
			along += run
		}
		in = min(in, f32.Hypot(h.line[1][0]-h.line[0][0], h.line[1][1]-h.line[0][1]))
		at := s.instances[int(h.inst)*tubeFloats:][:frameFloats]
		laid := r.frameOf(h, in)
		if !slices.Equal(at, laid) {
			copy(at, laid)
			changed = true
		}
	}
	return changed
}

// leftOf is the way from the line from a to b to its left, so long
func leftOf(a, b [3]float32, long float32) geom.Vec {
	run := max(f32.Hypot(b[0]-a[0], b[1]-a[1]), f32.Eps(1))
	return geom.NewVec(-(b[1]-a[1])/run*long, (b[0]-a[0])/run*long)
}

// lowest is the lowest of the ground heights has at q and either side of it as far as n
func lowest(heights ground.Heights, q [3]float32, n geom.Vec) float32 {
	at := geom.NewVec(q[0], q[1])
	return min(heights.At(at), heights.At(at.Add(n)), heights.At(at.Sub(n)))
}

// frameOf is the frame round the mouth h, running in so far along its first stretch
func (r *tubes) frameOf(h headFit, in float32) []float32 {
	a, b := h.line[0], h.line[1]
	run := f32.Hypot(b[0]-a[0], b[1]-a[1])
	u := geom.NewVec((a[0]-b[0])/run, (a[1]-b[1])/run)
	r.framing = sloped(r.framing[:0], geom.NewVec(a[0], a[1]), u, a[2], (b[2]-a[2])/run, in,
		2*h.half, h.clear, h.look)
	return r.framing
}

// sloped appends to dst the frame round the mouth of a map's tube at end, wide and its room
// clear high, the tube running in against u, its floor there at floor rising climb a unit: a
// jamb either side of the tube and a lintel over it, standing out of the ground and running in
// so far, each following the floor's climb, so a lintel running in far stays over the roof;
// look is its kind's
func sloped(dst []float32, end, u geom.Vec, floor, climb, in, wide, clear,
	look float32) []float32 {
	thick := frameThick * clear
	out := frameOut * clear
	// off the tube's own faces, which lie in the same planes
	gap := thick / 16
	a, b := geom.NewVec(end.X+u.X*out, end.Y+u.Y*out), geom.NewVec(end.X-u.X*in, end.Y-u.Y*in)
	za, zb := floor-climb*out, floor+climb*in
	const faces = wallLeft | wallRight | wallBegin | wallEnd | framed
	for _, side := range [2]float32{-1, 1} {
		off := side * ((wide+thick)/2 + gap)
		dst = append(dst, a.X-u.Y*off, a.Y+u.X*off, za-thick, thick/2,
			b.X-u.Y*off, b.Y+u.X*off, zb-thick, clear+2*thick, faces+look, 0, 0, 0)
	}
	return append(dst, a.X, a.Y, za+clear+gap, wide/2+thick+gap, b.X, b.Y, zb+clear+gap,
		thick, faces+look, 0, 0, 0)
}

// layStoreys lays anew the stretches of the tubes of the map's storeys m keeps under every sunk
// floor the board has, their roofs whole
func (r *tubes) layStoreys(m grid.Mapped) {
	s := &r.storeys
	s.version++
	// what a buffer drawn still reads is never written over
	s.instances, s.stretches, s.sinks, s.heads = nil, nil, nil, nil
	s.told = storeyed{mapped: true, floored: m.File().TubesFloored()}
	r.found = r.found[:0]
	for r.query.All(); r.query.Next(); {
		cur := r.query.Cursor()
		floors, ons, bases := r.floor.Slice(cur), r.on.Slice(cur), r.base.Slice(cur)
		for i, f := range floors {
			if !f.Dug() {
				continue
			}
			st, ok := storeyOf(m, ons[i].Cell, f.Storey+1)
			if !ok {
				continue
			}
			var look float32
			if bases != nil {
				look = r.lookOf[bases[i].TypeID]
			}
			r.found = append(r.found, storeyPiece{c: ons[i].Cell, level: f.Storey + 1, s: st,
				look: look, clear: f.Clear})
		}
	}
	r.storeysOf(m, r.found, r.p.worldPlugin.Read(0).Scale().Units(stationApart))
	s.sinks = make([][2]uint8, len(s.stretches))
	s.fits = make([]complexFit, len(s.told.complexes))
	for k := range s.fits {
		s.fits[k].level = lod.Omitted
	}
	s.tolerance = [lod.Levels]float32{}
	if kept, ok, _ := m.File().GroundKept(); ok {
		for l := range lod.Levels {
			s.tolerance[l] = kept[fmt.Sprintf("L%d", l)]
		}
	}
	read := r.p.worldPlugin.Read(0)
	side := read.SectorSide()
	if side <= 0 {
		return
	}
	s.told.sectors = map[int][]int32{}
	for k := range s.told.complexes {
		c := &s.told.complexes[k]
		for i := c.from; i < c.to; i++ {
			t := s.instances[i*tubeFloats:]
			lo := geom.NewVec(min(t[0], t[4]), min(t[1], t[5]))
			hi := geom.NewVec(max(t[0], t[4]), max(t[1], t[5]))
			for y := lo.Y; ; y = min(y+side, hi.Y) {
				for x := lo.X; ; x = min(x+side, hi.X) {
					at := read.SectorOf(x, y)
					if in := s.told.sectors[at]; len(in) == 0 || in[len(in)-1] != int32(k) {
						s.told.sectors[at] = append(in, int32(k))
						c.seen = append(c.seen, geom.NewVec(x, y))
					}
					if x == hi.X {
						break
					}
				}
				if y == hi.Y {
					break
				}
			}
		}
	}
}

// gathered is what of the stretches of a map's storeys a camera's view draws: the instances,
// and by complex whether they are taken
type gathered struct {
	instances []float32
	taken     []bool
	from      []float32
	laid      *storeyed
	take      func(i int, box geom.AABB, level lod.Level)
}

// gather has the stretches of every complex with one in a sector cam's view draws at L4 or
// finer gathered for cam, all of them in a world of no sectors; false where none are
func (r *tubes) gather(cam camera.Camera) bool {
	if r.gathers == nil {
		r.gathers = map[camera.Camera]*gathered{}
	}
	key := camera.OriginOf(cam)
	g := r.gathers[key]
	if g == nil {
		g = &gathered{}
		g.take = g.sector
		r.gathers[key] = g
	}
	laid := &r.laid[r.front]
	g.instances, g.from, g.laid = g.instances[:0], r.bufs[r.front], laid
	v := r.p.worldPlugin.Read(0).ViewFor(cam)
	if laid.sectors == nil || v == nil || v.Grid() == nil {
		g.instances = append(g.instances, g.from...)
		return len(g.instances) > 0
	}
	g.taken = slices.Grow(g.taken[:0], len(laid.complexes))[:len(laid.complexes)]
	clear(g.taken)
	v.Sectors(g.take)
	return len(g.instances) > 0
}

// sector takes the complexes with a stretch in the sector i, seen at level, where that is L4 or
// finer
func (g *gathered) sector(i int, _ geom.AABB, level lod.Level) {
	if level > lod.L4 {
		return
	}
	for _, k := range g.laid.sectors[i] {
		if g.taken[k] {
			continue
		}
		g.taken[k] = true
		c := g.laid.complexes[k]
		g.instances = append(g.instances, g.from[c.from*tubeFloats:c.to*tubeFloats]...)
	}
}

// storeysOf lays the stretches of the tubes of the map's storeys m keeps under pieces, complex by
// complex, a stretch a pair of a way's neighbouring stations
func (r *tubes) storeysOf(m grid.Mapped, pieces []storeyPiece, least float32) {
	s := &r.storeys
	byComplex := map[uint32][]int{}
	var order []uint32
	for i, p := range pieces {
		if _, ok := byComplex[p.s.Complex]; !ok {
			order = append(order, p.s.Complex)
		}
		byComplex[p.s.Complex] = append(byComplex[p.s.Complex], i)
	}
	for _, k := range order {
		c := complexDrawn{from: len(s.instances) / tubeFloats, stretches: len(s.stretches),
			heads: len(s.heads)}
		r.complex(m, pieces, byComplex[k], least)
		c.to, c.end, c.headsEnd = len(s.instances)/tubeFloats, len(s.stretches), len(s.heads)
		s.told.complexes = append(s.told.complexes, c)
	}
}

// complex lays the stretches of one complex of tubes, its pieces those of pieces at of: each way
// walked once from a mouth on, a frame at each mouth, a wall across a dead end
func (r *tubes) complex(m grid.Mapped, pieces []storeyPiece, of []int, least float32) {
	s := &r.storeys
	var ways []tubeWay
	var meetings []meeting
	ids := map[nodeKey]int{}
	meet := func(key nodeKey, n mapfile.StoreyNode) int {
		if id, ok := ids[key]; ok {
			return id
		}
		ids[key] = len(meetings)
		meetings = append(meetings, meeting{kind: n.Kind,
			head: n.Kind == mapfile.NodeCrossing && n.Level == 0})
		return len(meetings) - 1
	}
	for _, i := range of {
		p := pieces[i]
		for wi := range p.s.Ways {
			w := &p.s.Ways[wi]
			if !w.Under {
				continue
			}
			tw := tubeWay{piece: i, half: w.Half, points: pointsOf(w.Stations, least)}
			if len(tw.points) < 2 {
				continue
			}
			for e, k := range [2]uint16{w.From, w.To} {
				id := meet(partnerOf(m, nodeKey{p.c, p.level, k}, p.s.Nodes[k]), p.s.Nodes[k])
				tw.ends[e] = id
				meetings[id].ends = append(meetings[id].ends, 2*len(ways)+e)
			}
			ways = append(ways, tw)
		}
	}
	emitted := make([]bool, len(ways))
	var queue []int
	walk := func(start int) {
		if meetings[start].known {
			return
		}
		meetings[start].known = true
		for queue = append(queue[:0], start); len(queue) > 0; {
			at := queue[0]
			queue = queue[1:]
			for _, we := range meetings[at].ends {
				w, e := we/2, we%2
				if emitted[w] {
					continue
				}
				emitted[w] = true
				r.way(ways, meetings, pieces, w, e)
				next := ways[w].ends[1-e]
				if !meetings[next].known {
					meetings[next].known = true
					meetings[next].along = meetings[at].along + lengthOf(ways[w].points)
					queue = append(queue, next)
				}
			}
		}
	}
	for id := range meetings {
		if meetings[id].head {
			walk(id)
		}
	}
	for id := range meetings {
		walk(id)
	}
	for _, mt := range meetings {
		if len(mt.ends) != 1 {
			continue
		}
		w, e := mt.ends[0]/2, mt.ends[0]%2
		tw := ways[w]
		switch {
		case mt.head:
			p := pieces[tw.piece]
			h := headFit{inst: int32(len(s.instances) / tubeFloats), line: tw.points,
				half: tw.half, clear: p.clear, look: p.look}
			if e == 1 {
				h.line = slices.Clone(tw.points)
				slices.Reverse(h.line)
			}
			s.heads = append(s.heads, h)
			s.instances = append(s.instances, r.frameOf(h, frameIn*h.clear)...)
		case mt.kind == mapfile.NodeLanding:
			a, _ := endOf(tw.points, e)
			s.told.landings = append(s.told.landings, geom.NewVec(a[0], a[1]))
		}
	}
}

// way lays the stretches of ways[w] walked from its end e, its lamps counted on from the meeting
// there, each a stretch whose roof is fitted
func (r *tubes) way(ways []tubeWay, meetings []meeting, pieces []storeyPiece, w, e int) {
	s := &r.storeys
	tw := ways[w]
	p := pieces[tw.piece]
	pts := tw.points
	if e == 1 {
		pts = make([][3]float32, len(tw.points))
		for i, q := range tw.points {
			pts[len(pts)-1-i] = q
		}
	}
	start, end := meetings[tw.ends[e]], meetings[tw.ends[1-e]]
	along := start.along
	last := len(pts) - 2
	for k := 0; k <= last; k++ {
		a, b := pts[k], pts[k+1]
		run := f32.Hypot(b[0]-a[0], b[1]-a[1])
		d := geom.NewVec((b[0]-a[0])/run, (b[1]-a[1])/run)
		var atA, atB float32
		if k > 0 {
			prev := pts[k-1]
			l := f32.Hypot(a[0]-prev[0], a[1]-prev[1])
			atA = -limit(joint(d, geom.NewVec((prev[0]-a[0])/l, (prev[1]-a[1])/l), tw.half),
				min(run, l))
		} else if o, l, ok := other(ways, start, 2*w+e); ok {
			atA = -limit(joint(d, o, tw.half), min(run, l))
		}
		if k < last {
			next := pts[k+2]
			l := f32.Hypot(next[0]-b[0], next[1]-b[1])
			atB = limit(joint(geom.NewVec(-d.X, -d.Y),
				geom.NewVec((next[0]-b[0])/l, (next[1]-b[1])/l), tw.half), min(run, l))
		} else if o, l, ok := other(ways, end, 2*w+1-e); ok {
			atB = limit(joint(geom.NewVec(-d.X, -d.Y), o, tw.half), min(run, l))
		}
		faces := float32(wallLeft|wallRight|outer) + p.look
		if k == 0 && len(start.ends) == 1 && start.kind == mapfile.NodeDead {
			faces += wallBegin
		}
		if k == last && len(end.ends) == 1 && end.kind == mapfile.NodeDead {
			faces += wallEnd
		}
		var heads uint8
		if k == 0 && start.head {
			heads |= 1
		}
		if k == last && end.head {
			heads |= 2
		}
		s.stretches = append(s.stretches, stretchFit{inst: int32(len(s.instances) / tubeFloats),
			heads: heads})
		s.instances = append(s.instances, a[0], a[1], a[2], tw.half, b[0], b[1], b[2], p.clear,
			faces, along, atB, atA)
		along += run
	}
}

// other is the way out of the meeting mt along the way's end there other than end, and how long
// its first stretch is; false where no other way, or more than one, meets it there
func other(ways []tubeWay, mt meeting, end int) (geom.Vec, float32, bool) {
	if len(mt.ends) != 2 {
		return geom.Vec{}, 0, false
	}
	o := mt.ends[0]
	if o == end {
		o = mt.ends[1]
	}
	a, b := endOf(ways[o/2].points, o%2)
	l := f32.Hypot(b[0]-a[0], b[1]-a[1])
	return geom.NewVec((b[0]-a[0])/l, (b[1]-a[1])/l), l, true
}

// endOf is the end e of a line of points and the point next to it
func endOf(points [][3]float32, e int) (end, next [3]float32) {
	if e == 0 {
		return points[0], points[1]
	}
	return points[len(points)-1], points[len(points)-2]
}

// limit is a mitre no longer than half the shorter of the two stretches meeting there, so neither
// wall of either turns back on itself
func limit(mitre, shorter float32) float32 {
	return min(max(mitre, -shorter/2), shorter/2)
}

// pointsOf are the places of stations at their heights, one closer than least to the one
// before it left out but for the last, which takes the place of the one before it: a turn over
// a stretch shorter than its mitres would leave its walls apart
func pointsOf(stations []mapfile.Station, least float32) [][3]float32 {
	out := make([][3]float32, 0, len(stations))
	for i, s := range stations {
		q := [3]float32{s.At.X, s.At.Y, s.Height}
		if n := len(out); n > 0 && f32.Hypot(q[0]-out[n-1][0], q[1]-out[n-1][1]) < least {
			if i < len(stations)-1 {
				continue
			}
			if n > 1 {
				out = out[:n-1]
			} else if f32.Hypot(q[0]-out[0][0], q[1]-out[0][1]) < f32.Eps(1) {
				continue
			}
		}
		out = append(out, q)
	}
	return out
}

func lengthOf(points [][3]float32) float32 {
	var l float32
	for i := 1; i < len(points); i++ {
		l += f32.Hypot(points[i][0]-points[i-1][0], points[i][1]-points[i-1][1])
	}
	return l
}

// partnerOf is the node a crossing into a neighbour's storey is one place with, the one of the
// pair that sorts first; any other node is itself
func partnerOf(m grid.Mapped, key nodeKey, n mapfile.StoreyNode) nodeKey {
	if n.Kind != mapfile.NodeCrossing || n.Level == 0 {
		return key
	}
	nb, ok := m.Toward(key.c, int(n.Neighbour))
	back := m.Back(key.c, int(n.Neighbour))
	if !ok || back < 0 {
		return key
	}
	ns, ok := storeyOf(m, nb, n.Level)
	if !ok {
		return key
	}
	for j, o := range ns.Nodes {
		if o.Kind == mapfile.NodeCrossing && int(o.Neighbour) == back && o.Level == key.level {
			p := nodeKey{nb, n.Level, uint16(j)}
			if p.c < key.c || p.c == key.c && (p.level < key.level ||
				p.level == key.level && p.k < key.k) {
				return p
			}
			return key
		}
	}
	return key
}

// storeyOf is c's storey of level as m keeps it; false where it keeps none
func storeyOf(m grid.Mapped, c cell.ID, level uint8) (*mapfile.Storey, bool) {
	ss := m.Storeys(c)
	for i := range ss {
		if ss[i].Level == level {
			return &ss[i], true
		}
	}
	return nil, false
}
