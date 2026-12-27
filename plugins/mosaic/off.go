package mosaic

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	usite "github.com/kjkrol/gram/plugins/underground/site"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
)

// The roads off the ground as the ground's meshes draw them, in metres.
const (
	// a deck's face down its edges
	deckFace = 1.2
	// a tube's portal: a headwall so much wider than its cross-section either side, reaching so
	// high over the road and as far under it as a deck's face, its mouth the carriageway's width
	// and so high, standing so far into the tube: off the portal's line, where the road's own
	// corners lie, which a mesh's mending would fan its faces to
	wallBeyond = 1.5
	wallHigh   = 6.0
	mouthHigh  = 5.0
	wallBack   = 0.05
	// how far apart a headwall's top is told across it and how far behind it the ground it
	// stands up to is read
	wallStep   = 2.0
	wallBehind = 0.3
	// how far apart a deck's cross-sections stand along it at the most, in full and told plainly
	deckApart  = 8.0
	plainApart = 24.0
	// how far past a core a deck is drawn for its meshes
	deckReach = meshBand + 32
)

// laidOff marks the tag of a surface's triangle of the roads off the ground: no mending fans it,
// nor the ground's to its corners, whose places a mesh's mending reads as the ground's
const laidOff plane.Origin = 1 << 61

// laidUnder marks the tag of a triangle of a tube's floor, beside laidOff: it lies under the
// ground, where neither the sun nor a cloud reaches
const laidUnder plane.Origin = 1 << 58

// laidLine marks the tag of a triangle of a painted line, beside laidOn or laidOff: its
// corners' ways up are their ways out across the line, kept as told
const laidLine plane.Origin = 1 << 57

// offOf is what of a network lies off the ground, which the tests of a level as it lies with
// none hold to nil
var offOf = site.OffGround

// held is the map with its estates' ground levelled and its heights held under and over a
// network's roads off the ground, the points of its ground chosen by its heights as they were:
// neither moves a cell
func (m Map) held(n *roads.Network) Map {
	if n == nil || m.off != nil {
		return m
	}
	told := m.Ground != nil
	ground, far := m.unheld()
	heights := m.choosing()
	if ground == nil {
		ground = func(geom.Vec) float32 { return 0 }
		heights = ground
	}
	if far == nil {
		far = ground
	}
	if m.bands && m.estates == nil {
		// an estate's ground lies on its plane for all that asks it, the land's alone
		m.estates = site.EstatesOf(n, m.standing(), ground)
		if count, _ := m.estates.Count(); count > 0 {
			ground, far = m.levelled(ground), m.levelled(far)
			m.Ground, m.Far, m.heights = ground, far, heights
			// a tunnel's open stretches, found as the level was read, lie in the ground as
			// it is levelled
			if !m.opened && m.opens != nil && (m.level != nil || m.tiles != nil) {
				m.opens = nil
				m.opens, m.opened = m.openings(ground), true
			}
		}
	}
	// a tunnel's open stretches lie at the tube's floor, which its roads read for the ground
	roads := openGround(ground, m.openings(ground))
	off := offOf(n, roads)
	if m.bands {
		m.on = site.OnGround(n, roads, off)
		m.on.Stand(m.standing(), roads)
	}
	// by the roads a ground told lies as their edges do
	m.tied = told && m.on != nil
	if off == nil && !m.tied {
		return m
	}
	on := m.on
	if !m.tied {
		on = nil
	}
	lying := func(g func(geom.Vec) float32) func(geom.Vec) float32 {
		switch {
		case off == nil:
			return func(at geom.Vec) float32 { return on.Ground(at, g(at)) }
		case on == nil:
			return func(at geom.Vec) float32 { return off.Held(at, g(at)) }
		}
		return func(at geom.Vec) float32 { return off.Held(at, on.Ground(at, g(at))) }
	}
	m.off, m.bare, m.bareFar, m.heights = off, ground, far, heights
	m.Ground, m.Far = lying(ground), lying(far)
	return m
}

// levelled is a ground with the map's estates' on their planes: the sea left as it lies, the
// land never under the least its coasts let it stand
func (m Map) levelled(ground func(geom.Vec) float32) func(geom.Vec) float32 {
	e, c := m.estates, m.coast
	return func(at geom.Vec) float32 {
		h := ground(at)
		z := e.Level(at, h)
		if z == h || c == nil {
			return z
		}
		if !c.land(at) {
			return h
		}
		return max(z, c.least)
	}
}

// standing are the map's buildings: those told with its roads, else the level's own
func (m Map) standing() []mapfile.Footprint {
	if m.built || m.level == nil {
		return m.buildings
	}
	tier := 0
	if m.level.Tier(mapfile.Overview) {
		tier = mapfile.Overview
	}
	features, err := roadFeatures(m.level, tier)
	if err != nil {
		return nil
	}
	return mapfile.Footprints(features)
}

// Off is what of the map's roads lies off the ground's level and holds its heights, nil where
// none: its decks, tubes and hubs, and what became of each stretch and junction off it.
func (m Map) Off() *site.Off { return m.off }

// heldKeep has the picture's points of a part of the ground the roads hold or tie stand where
// the heights so laid ask for them too, each to the finer of the two tolerances under the
// game's: the game's points stay as the map's own heights choose them
func (m Map) heldKeep(area geom.AABB, terrain []plane.Point, within float32) {
	held := m.off != nil && m.off.Reaches(area)
	if !held && !m.tied {
		return
	}
	heights, off, on := m.choosing(), m.off, m.on
	laid := func(at geom.Vec) float32 {
		h := heights(at)
		if m.tied {
			h = on.Ground(at, h)
		}
		if held {
			h = off.Held(at, h)
		}
		return h
	}
	kept := plane.Relief(area, m.Apart, m.Seed, laid, m.Rungs)
	if len(kept) != len(terrain) {
		return
	}
	finest := math.Nextafter32(within, 0)
	for k := range terrain {
		if p := &terrain[k]; p.Drawn && kept[k].At == p.At && kept[k].Keep > p.Keep {
			p.Keep = min(kept[k].Keep, finest)
		}
	}
}

// unheld is the map's heights before its roads off the ground hold them, which a board's roads
// are graded by before they are held
func (m Map) unheld() (ground, far func(geom.Vec) float32) {
	if m.bare != nil {
		return m.bare, m.bareFar
	}
	return m.Ground, m.Far
}

// offGround is a surface with the decks and the tubes' mouths of the map's roads off the
// ground over a core put in, drawn at the levels lv, and the kinds of its triangles, where
// given, with theirs
func (k *baking) offGround(s lib.Mesh, kinds []Kind, core geom.AABB,
	lv [2]lod.Level) (lib.Mesh, []Kind) {
	o := k.m.off
	if o == nil {
		return s, kinds
	}
	box := grown(core, deckReach)
	s, kinds = clearTubes(o, s, kinds, box)
	// where the roads of the ground are laid as bands a deck is a bridge's: its edges a kerb's
	// stone, its piers under it
	add := offMesh{bridged: k.m.on != nil, lined: lv[0] <= lod.L2, paint: k.paint(), piered: k.pier,
		railed: k.rail, structure: k.structure, railing: k.railing, ends: k.b.PierEnds,
		slab: k.b.Structure}
	var under func(geom.Vec) (float32, bool)
	for i := range o.Decks {
		d := &o.Decks[i]
		if !boxReaches(d.Path, box) {
			continue
		}
		switch {
		case !d.Tube:
			if (lv[0] >= lod.L4 || add.bridged) && under == nil {
				under = surfaceOver(s, box)
			}
			add.deck(d, lv[0] < lod.L4, under)
			if add.bridged && lv[0] < lod.L4 {
				add.piers(d, k.m.on, under, k.span(d))
				add.rails(d)
			}
		case add.bridged:
			// where the roads of the ground are laid as bands a tube's floor is its road's
			add.floor(d, lv[0] < lod.L4)
		}
		for e := range 2 {
			if d.Mouths[e] {
				if under == nil {
					under = surfaceOver(s, box)
				}
				add.mouth(d, e, under)
			}
		}
	}
	for i := range o.Hubs {
		h := &o.Hubs[i]
		if !boxReaches(h.Outline, box) || h.Tube && !add.bridged {
			continue
		}
		add.sunk = h.Tube
		add.hub(h, lv[0] < lod.L4)
		add.sunk = false
	}
	if len(add.kinds) == 0 {
		return s, kinds
	}
	tris := s.Triangles()
	if len(s.Colors) == len(s.Positions) {
		s.Colors = append(slices.Clip(s.Colors), make([]float32, len(add.pos))...)
	}
	s.Positions = append(slices.Clip(s.Positions), add.pos...)
	s.Normals = append(slices.Clip(s.Normals), add.up...)
	s.Tags = slices.Clip(s.Tags)
	for i, kind := range add.kinds {
		tag := uint64(laidOff) | uint64(kind)
		if add.under[i] {
			tag |= uint64(laidUnder)
		}
		if add.lines[i] {
			tag |= uint64(laidLine)
		}
		s.Tags = append(s.Tags, tag)
	}
	if kinds != nil {
		kinds = append(slices.Clip(kinds[:tris]), add.kinds...)
	}
	return s, kinds
}

// how far over the surface under it a deck told plainly stands at the least, metres, and the
// side of the squares that surface's triangles are found by
const (
	plainOver         = 0.4
	underSide float32 = 16
)

// surfaceOver tells the height of a surface's top at a place within a box, false where no
// triangle of it lies there
func surfaceOver(s lib.Mesh, box geom.AABB) func(geom.Vec) (float32, bool) {
	sq := func(x, y float32) [2]int32 {
		return [2]int32{int32(math.Floor(float64(x / underSide))),
			int32(math.Floor(float64(y / underSide)))}
	}
	by := map[[2]int32][]int32{}
	for t := range s.Triangles() {
		p := s.Positions[9*t : 9*t+9]
		lo := geom.NewVec(min(p[0], p[3], p[6]), min(p[1], p[4], p[7]))
		hi := geom.NewVec(max(p[0], p[3], p[6]), max(p[1], p[4], p[7]))
		if hi.X < box.TopLeft.X || lo.X > box.BottomRight.X || hi.Y < box.TopLeft.Y ||
			lo.Y > box.BottomRight.Y {
			continue
		}
		a, b := sq(lo.X, lo.Y), sq(hi.X, hi.Y)
		for x := a[0]; x <= b[0]; x++ {
			for y := a[1]; y <= b[1]; y++ {
				by[[2]int32{x, y}] = append(by[[2]int32{x, y}], int32(t))
			}
		}
	}
	return func(at geom.Vec) (float32, bool) {
		top, found := float32(math.Inf(-1)), false
		for _, t := range by[sq(at.X, at.Y)] {
			p := s.Positions[9*t : 9*t+9]
			d := float64(p[4]-p[7])*float64(p[0]-p[6]) + float64(p[6]-p[3])*float64(p[1]-p[7])
			if d == 0 {
				continue
			}
			u := (float64(p[4]-p[7])*float64(at.X-p[6]) + float64(p[6]-p[3])*float64(at.Y-p[7])) / d
			v := (float64(p[7]-p[1])*float64(at.X-p[6]) + float64(p[0]-p[6])*float64(at.Y-p[7])) / d
			if w := 1 - u - v; u >= 0 && v >= 0 && w >= 0 {
				top = max(top, float32(u)*p[2]+float32(v)*p[5]+float32(w)*p[8])
				found = true
			}
		}
		return top, found
	}
}

// A tube's room cleared of the ground's own, metres: how far past its cross-section either
// side, how far under its floor and over its roof, and how far past a cross-section along it
// two stretches of it overlap, so none of the ground is left in a turn.
const (
	tubeBeside float32 = 0.15
	tubeUnder  float32 = 0.3
	tubeOver   float32 = 0.3
	tubeLap    float32 = 0.6
	// the least of the ground's plane a piece cut covers to count, square metres
	tubeLeast float32 = 0.0005
)

// tubeRoom is a stretch of a tube's room over the ground's plane: its outline, the way round
// that turns left, its floor and its roof over it at its two ends and the line they are told
// along
type tubeRoom struct {
	outline [4]geom.Vec
	from    geom.Vec
	along   geom.Vec
	long    float32
	floor   [2]float32
	high    [2]float32
	lo, hi  geom.Vec
}

// roomHigh is how high over its floor a tube's room is cleared at s along it: whole, and a
// little over its roof, behind a mouth; beyond, where the tube is drawn with its roof under
// the ground over it, as high as that roof stands at the least
func roomHigh(d *site.Deck, s float32) float32 {
	if d.Portal(s) {
		return mouthHigh + tubeOver
	}
	return usite.RoofLeast
}

// tubeRooms are the rooms of the tubes reaching a box, a stretch between two cross-sections
// each, lapping over the next along the tube but never out past a mouth
func tubeRooms(o *site.Off, box geom.AABB) []tubeRoom {
	var out []tubeRoom
	for i := range o.Decks {
		d := &o.Decks[i]
		if !d.Tube || !boxReaches(d.Path, box) {
			continue
		}
		half := walkedHalf(d) + tubeBeside
		ss := deckStations(d, deckApart)
		for j := 1; j < len(ss); j++ {
			a, la := d.Along(ss[j-1])
			b, lb := d.Along(ss[j])
			run := b.Sub(a)
			long := f32.Hypot(run.X, run.Y)
			if long == 0 {
				continue
			}
			dir := mul(run, 1/long)
			back, on := tubeLap, tubeLap
			if j == 1 && d.Mouths[0] {
				back = 0
			}
			if j == len(ss)-1 && d.Mouths[1] {
				on = 0
			}
			r := tubeRoom{from: a, along: dir, long: long,
				floor: [2]float32{d.Height(ss[j-1], 0), d.Height(ss[j], 0)},
				high:  [2]float32{roomHigh(d, ss[j-1]), roomHigh(d, ss[j])}}
			r.outline = [4]geom.Vec{
				a.Sub(mul(la, half)).Sub(mul(dir, back)), b.Sub(mul(lb, half)).Add(mul(dir, on)),
				b.Add(mul(lb, half)).Add(mul(dir, on)), a.Add(mul(la, half)).Sub(mul(dir, back)),
			}
			// the way round that turns left as the plane lies: its area, told from its first
			// corner, positive
			area := float32(0)
			for q := 1; q < 3; q++ {
				u, v := r.outline[q].Sub(r.outline[0]), r.outline[q+1].Sub(r.outline[0])
				area += u.X*v.Y - v.X*u.Y
			}
			if area < 0 {
				r.outline[1], r.outline[3] = r.outline[3], r.outline[1]
			}
			r.lo, r.hi = r.outline[0], r.outline[0]
			for _, c := range r.outline[1:] {
				r.lo = geom.NewVec(min(r.lo.X, c.X), min(r.lo.Y, c.Y))
				r.hi = geom.NewVec(max(r.hi.X, c.X), max(r.hi.Y, c.Y))
			}
			out = append(out, r)
		}
	}
	return out
}

// clearVertex is a corner of a surface's triangle as it is cut: its place and height, the way
// up and the colour there
type clearVertex [9]float32

// parted parts a convex piece where a measure of its corners, a plane's over it, turns from
// positive to negative: what of it measures no less than nothing, and what no more
func parted(piece []clearVertex, measure func(clearVertex) float32) (over, under []clearVertex) {
	for i, v := range piece {
		w := piece[(i+1)%len(piece)]
		mv, mw := measure(v), measure(w)
		if mv >= 0 {
			over = append(over, v)
		}
		if mv <= 0 {
			under = append(under, v)
		}
		if mv > 0 && mw < 0 || mv < 0 && mw > 0 {
			t := mv / (mv - mw)
			var c clearVertex
			for q := range c {
				c[q] = v[q] + (w[q]-v[q])*t
			}
			over, under = append(over, c), append(under, c)
		}
	}
	return over, under
}

// partedBy parts a convex piece by the line from a to b: what lies on its left and what on its
// right
func partedBy(piece []clearVertex, a, b geom.Vec) (left, right []clearVertex) {
	return parted(piece, func(v clearVertex) float32 {
		return (b.X-a.X)*(v[1]-a.Y) - (b.Y-a.Y)*(v[0]-a.X)
	})
}

// spread is how much of the ground's plane a piece covers, told from its first corner: a map's
// places are too large for their products to hold a small piece's area
func spread(piece []clearVertex) float32 {
	var a float32
	o := piece[0]
	for i := 1; i+1 < len(piece); i++ {
		v, w := piece[i], piece[i+1]
		a += (v[0]-o[0])*(w[1]-o[1]) - (w[0]-o[0])*(v[1]-o[1])
	}
	return f32.Abs(a) / 2
}

// tubesRooms are the rooms of the tubes reaching a box, found by place
type tubesRooms struct {
	rooms []tubeRoom
	by    map[[2]int32][]int32
	seen  []int32
}

func underSquare(x, y float32) [2]int32 {
	return [2]int32{int32(math.Floor(float64(x / underSide))),
		int32(math.Floor(float64(y / underSide)))}
}

// roomsOf are the rooms of the tubes reaching a box, nil where none does
func roomsOf(o *site.Off, box geom.AABB) *tubesRooms {
	rooms := tubeRooms(o, box)
	if len(rooms) == 0 {
		return nil
	}
	rs := &tubesRooms{rooms: rooms, by: map[[2]int32][]int32{}}
	for i, r := range rooms {
		a, b := underSquare(r.lo.X, r.lo.Y), underSquare(r.hi.X, r.hi.Y)
		for x := a[0]; x <= b[0]; x++ {
			for y := a[1]; y <= b[1]; y++ {
				rs.by[[2]int32{x, y}] = append(rs.by[[2]int32{x, y}], int32(i))
			}
		}
	}
	return rs
}

// cleared is what is left of a triangle of the ground's own once the rooms are cut out of
// it, convex pieces, and whether any of it lay in one
func (rs *tubesRooms) cleared(tri [3]clearVertex) ([][]clearVertex, bool) {
	lo := geom.NewVec(min(tri[0][0], tri[1][0], tri[2][0]), min(tri[0][1], tri[1][1], tri[2][1]))
	hi := geom.NewVec(max(tri[0][0], tri[1][0], tri[2][0]), max(tri[0][1], tri[1][1], tri[2][1]))
	rs.seen = rs.seen[:0]
	a, b := underSquare(lo.X, lo.Y), underSquare(hi.X, hi.Y)
	for x := a[0]; x <= b[0]; x++ {
		for y := a[1]; y <= b[1]; y++ {
			for _, i := range rs.by[[2]int32{x, y}] {
				r := &rs.rooms[i]
				if r.hi.X >= lo.X && r.lo.X <= hi.X && r.hi.Y >= lo.Y && r.lo.Y <= hi.Y &&
					!slices.Contains(rs.seen, i) {
					rs.seen = append(rs.seen, i)
				}
			}
		}
	}
	pieces := [][]clearVertex{tri[:]}
	cut := false
	for _, i := range rs.seen {
		r := &rs.rooms[i]
		var next [][]clearVertex
		for _, piece := range pieces {
			within := piece
			var outside [][]clearVertex
			for q := range r.outline {
				var past []clearVertex
				within, past = partedBy(within, r.outline[q], r.outline[(q+1)%4])
				if len(past) >= 3 {
					outside = append(outside, past)
				}
				if len(within) < 3 {
					break
				}
			}
			// what of it lies over the roof and under the floor stays, the rest is the room's
			over, under := parted(within, func(v clearVertex) float32 {
				return v[2] - r.floorAt(v) - r.highAt(v)
			})
			below, in := parted(under, func(v clearVertex) float32 {
				return r.floorAt(v) - tubeUnder - v[2]
			})
			if len(in) < 3 || spread(in) < tubeLeast {
				// nothing of it in the room: the piece stays whole
				next = append(next, piece)
				continue
			}
			cut = true
			for _, left := range append(outside, over, below) {
				if len(left) >= 3 && spread(left) >= tubeLeast {
					next = append(next, left)
				}
			}
		}
		pieces = next
	}
	return pieces, cut
}

// clearable reports whether a surface of a kind is the ground's own, which a tube's room is
// cut out of: the land, a road's bank and a cover, never a board's cell
func clearable(k Kind) bool { return k == Ground || k == Roadside || k >= Kinds }

// clearTubes cuts away what of the ground's own lies in a tube's room as it is drawn, over its
// cross-section: behind a mouth between its floor and its roof, and beyond wherever the map's
// ground stands lower over its floor than its roof may sink. A board's road passing over it is
// left.
func clearTubes(o *site.Off, s lib.Mesh, kinds []Kind, box geom.AABB) (lib.Mesh, []Kind) {
	rooms := roomsOf(o, box)
	if rooms == nil {
		return s, kinds
	}
	normals, colours := len(s.Normals) == len(s.Positions), len(s.Colors) == len(s.Positions)
	out := lib.Mesh{}
	var kept []Kind
	for t := range s.Triangles() {
		kind := kindOf(s.Tags[t])
		if kinds != nil {
			kind = kinds[t]
		}
		var tri [3]clearVertex
		for v := range 3 {
			copy(tri[v][:3], s.Positions[9*t+3*v:9*t+3*v+3])
			if normals {
				copy(tri[v][3:6], s.Normals[9*t+3*v:9*t+3*v+3])
			}
			if colours {
				copy(tri[v][6:9], s.Colors[9*t+3*v:9*t+3*v+3])
			}
		}
		pieces := [][]clearVertex{tri[:]}
		if clearable(kind) && plane.Origin(s.Tags[t])&laidOff == 0 {
			pieces, _ = rooms.cleared(tri)
		}
		for _, piece := range pieces {
			for q := 2; q < len(piece); q++ {
				for _, v := range [3]clearVertex{piece[0], piece[q-1], piece[q]} {
					out.Positions = append(out.Positions, v[0], v[1], v[2])
					if normals {
						out.Normals = append(out.Normals, v[3], v[4], v[5])
					}
					if colours {
						out.Colors = append(out.Colors, v[6], v[7], v[8])
					}
				}
				out.Tags = append(out.Tags, s.Tags[t])
				if kinds != nil {
					kept = append(kept, kinds[t])
				}
			}
		}
	}
	if kinds == nil {
		kept = nil
	}
	return out, kept
}

// floorAt is the room's floor under a corner, told along its stretch and on past its ends
func (r *tubeRoom) floorAt(v clearVertex) float32 {
	t := ((v[0]-r.from.X)*r.along.X + (v[1]-r.from.Y)*r.along.Y) / r.long
	return r.floor[0] + (r.floor[1]-r.floor[0])*t
}

// highAt is how high over its floor the room is cleared at a corner, told along its stretch
func (r *tubeRoom) highAt(v clearVertex) float32 {
	t := ((v[0]-r.from.X)*r.along.X + (v[1]-r.from.Y)*r.along.Y) / r.long
	return r.high[0] + (r.high[1]-r.high[0])*min(max(t, 0), 1)
}

// boxReaches reports whether a path's box grown by a structure's widest reaches a box
func boxReaches(path []geom.Vec, box geom.AABB) bool {
	lo := geom.NewVec(float32(math.Inf(1)), float32(math.Inf(1)))
	hi := geom.NewVec(float32(math.Inf(-1)), float32(math.Inf(-1)))
	for _, p := range path {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	return hi.X >= box.TopLeft.X && lo.X <= box.BottomRight.X &&
		hi.Y >= box.TopLeft.Y && lo.Y <= box.BottomRight.Y
}

// offMesh is the triangles of the roads off the ground: their corners, the way up at each, the
// kind of each triangle and whether it lies under the ground, as those added while sunk do
type offMesh struct {
	pos, up []float32
	kinds   []Kind
	under   []bool
	// whether a triangle is a painted line's, its corners' ways up their ways out across it
	lines []bool
	sunk  bool
	// whether a deck's verges are drawn as its edges of stone, and whether the roads' lines
	// are painted on their lanes: at the scales a line is seen at
	bridged bool
	lined   bool
	// how far over its surface a line is painted: a step of the level's heights at the least,
	// which a lower one would be rounded into
	paint float32
	// the models a bridge's piers and its railing are laid of, nil a plain block and none, the
	// surfaces they are laid as, and how much of a pier's model keeps its height at its foot
	// and its top
	piered, railed     *shape
	structure, railing Kind
	ends               [2]float32
	// the surface a deck's edges are drawn as, its verges and its faces down them, the game's
	// structure's; zero, the kerb's stone and its edge band's
	slab Kind
}

type corner3 [3]float32

func mul(v geom.Vec, k float32) geom.Vec { return geom.NewVec(v.X*k, v.Y*k) }

func cornerAt(at geom.Vec, h float32) corner3 { return corner3{at.X, at.Y, h} }

// tri adds a triangle, n its way up where it stands upright, nil its own facing up
func (m *offMesh) tri(k Kind, n *[3]float32, cs ...corner3) {
	var up [3]float32
	if n == nil {
		up = upOf(cs[0], cs[1], cs[2])
	} else {
		up = *n
	}
	for _, c := range cs {
		m.pos = append(m.pos, c[:]...)
		m.up = append(m.up, up[:]...)
	}
	m.kinds = append(m.kinds, k)
	m.under = append(m.under, m.sunk)
	m.lines = append(m.lines, false)
}

// line adds a painted line's piece, a and b along its left edge, c and d back along its right,
// x the way across it at a and d, y at b and c: each corner's way up its way out across
func (m *offMesh) line(a, b, c, d corner3, x, y geom.Vec) {
	cs := [4]corner3{a, b, c, d}
	out := [4]geom.Vec{mul(x, -1), mul(y, -1), y, x}
	for _, tri := range [2][3]int{{0, 1, 2}, {0, 2, 3}} {
		for _, i := range tri {
			m.pos = append(m.pos, cs[i][:]...)
			m.up = append(m.up, out[i].X, out[i].Y, 0)
		}
		m.kinds = append(m.kinds, Crossing)
		m.under = append(m.under, m.sunk)
		m.lines = append(m.lines, true)
	}
}

// quad adds the four corners' two triangles, a b c d round it
func (m *offMesh) quad(k Kind, n *[3]float32, a, b, c, d corner3) {
	m.tri(k, n, a, b, c)
	m.tri(k, n, a, c, d)
}

func upOf(a, b, c corner3) [3]float32 {
	ux, uy, uz := float64(b[0]-a[0]), float64(b[1]-a[1]), float64(b[2]-a[2])
	vx, vy, vz := float64(c[0]-a[0]), float64(c[1]-a[1]), float64(c[2]-a[2])
	n := [3]float64{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx}
	if n[2] < 0 {
		n = [3]float64{-n[0], -n[1], -n[2]}
	}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if l == 0 {
		return [3]float32{0, 0, 1}
	}
	return [3]float32{float32(n[0] / l), float32(n[1] / l), float32(n[2] / l)}
}

// deckStations are the places along a deck its cross-sections stand at: its path's corners and
// as many between as keep them apart at the most
func deckStations(d *site.Deck, apart float32) []float32 {
	var out []float32
	along := float32(0)
	for k := 1; k < len(d.Path); k++ {
		dv := d.Path[k].Sub(d.Path[k-1])
		seg := f32.Hypot(dv.X, dv.Y)
		n := max(1, int(math.Ceil(float64(seg/apart))))
		for j := range n {
			out = append(out, along+seg*float32(j)/float32(n))
		}
		along += seg
	}
	return append(out, d.Length())
}

// edges are where a deck's bands meet across it, from its right edge to its left
func edges(d *site.Deck) []float32 {
	bs := d.Bands
	out := []float32{bs[0].From}
	for j := 1; j < len(bs); j++ {
		out = append(out, (bs[j-1].To+bs[j].From)/2)
	}
	return append(out, bs[len(bs)-1].To)
}

// deck adds a deck's surfaces, each band of its kind, and its faces: up where a band stands
// over the next, down its two edges; told plainly, its carriageway's surface alone
func (m *offMesh) deck(d *site.Deck, full bool, under func(geom.Vec) (float32, bool)) {
	if !full {
		// told plainly it stands clear of the surface under it, which a coarse tolerance
		// draws over a deck near its ends: each cross-section as much higher as the stretches
		// either side of it need
		ss := deckStations(d, plainApart)
		ends := make([][2]corner3, len(ss))
		for i, s := range ss {
			p, left := d.Along(s)
			ends[i] = [2]corner3{cornerAt(p.Add(mul(left, -d.Half)), d.Height(s, -d.Half)),
				cornerAt(p.Add(mul(left, d.Half)), d.Height(s, d.Half))}
		}
		lift := make([]float32, len(ss))
		for i := 1; i < len(ss) && under != nil; i++ {
			need := float32(0)
			for _, u := range [...]float32{0, 0.5, 1} {
				for _, v := range [...]float32{0, 0.5, 1} {
					var c corner3
					for q := range 3 {
						a := ends[i-1][0][q] + (ends[i-1][1][q]-ends[i-1][0][q])*v
						b := ends[i][0][q] + (ends[i][1][q]-ends[i][0][q])*v
						c[q] = a + (b-a)*u
					}
					if g, ok := under(geom.NewVec(c[0], c[1])); ok {
						need = max(need, g+plainOver-c[2])
					}
				}
			}
			lift[i-1], lift[i] = max(lift[i-1], need), max(lift[i], need)
		}
		for i := 1; i < len(ss); i++ {
			a, b := ends[i-1], ends[i]
			a[0][2], a[1][2] = a[0][2]+lift[i-1], a[1][2]+lift[i-1]
			b[0][2], b[1][2] = b[0][2]+lift[i], b[1][2]+lift[i]
			m.quad(Carriageway, nil, a[0], b[0], b[1], a[1])
		}
		return
	}
	m.bands(d, true)
}

// floor adds a tube's floor under the ground: its road's bands, each of its kind, a face up
// where a band stands over the next and the road's lines where they are painted; told plainly,
// a carriageway's surface across the tube
func (m *offMesh) floor(d *site.Deck, full bool) {
	m.sunk = true
	defer func() { m.sunk = false }()
	if full && len(d.Bands) > 0 {
		m.bands(d, false)
		return
	}
	half := walkedHalf(d)
	ss := deckStations(d, plainApart)
	for i := 1; i < len(ss); i++ {
		a, la := d.Along(ss[i-1])
		b, lb := d.Along(ss[i])
		m.quad(Carriageway, nil,
			cornerAt(a.Add(mul(la, -half)), d.Height(ss[i-1], -half)),
			cornerAt(b.Add(mul(lb, -half)), d.Height(ss[i], -half)),
			cornerAt(b.Add(mul(lb, half)), d.Height(ss[i], half)),
			cornerAt(a.Add(mul(la, half)), d.Height(ss[i-1], half)))
	}
}

// bands adds a deck's bands, each of its kind, a face up where a band stands over the next,
// faces down its two edges where edged, and its road's lines where they are painted
func (m *offMesh) bands(d *site.Deck, edged bool) {
	if len(d.Bands) == 0 {
		return
	}
	es := edges(d)
	ss := deckStations(d, deckApart)
	places := make([][]geom.Vec, len(ss))
	lefts := make([]geom.Vec, len(ss))
	for i, s := range ss {
		at, left := d.Along(s)
		lefts[i] = left
		for _, o := range es {
			places[i] = append(places[i], at.Add(mul(left, o)))
		}
	}
	h := func(i, j int, lift float32) corner3 {
		return cornerAt(places[i][j], d.Height(ss[i], es[j])+lift)
	}
	shown := func(k site.Kind) Kind {
		if m.bridged && k == site.Verge {
			return cmp.Or(m.slab, Pavement)
		}
		return shownAs(k)
	}
	for i := 1; i < len(ss); i++ {
		for j, b := range d.Bands {
			kind := shown(b.Kind)
			m.quad(kind, nil, h(i-1, j, b.Lift), h(i, j, b.Lift), h(i, j+1, b.Lift),
				h(i-1, j+1, b.Lift))
			if j+1 < len(d.Bands) && d.Bands[j+1].Lift != b.Lift {
				n, lo, hi, high := lefts[i], b.Lift, d.Bands[j+1].Lift, d.Bands[j+1].Kind
				if hi < lo {
					n, lo, hi, high = mul(n, -1), hi, lo, b.Kind
				}
				up := [3]float32{-n.X, -n.Y, 0}
				m.quad(shown(high), &up, h(i-1, j+1, lo), h(i, j+1, lo), h(i, j+1, hi),
					h(i-1, j+1, hi))
			}
		}
		for side, j := range []int{0, len(es) - 1} {
			if !edged {
				continue
			}
			b := d.Bands[min(j, len(d.Bands)-1)]
			n := lefts[i]
			if side == 0 {
				n = mul(n, -1)
			}
			up := [3]float32{n.X, n.Y, 0}
			face := shown(b.Kind)
			if m.slab != 0 {
				face = m.slab
			}
			m.quad(face, &up, h(i-1, j, b.Lift), h(i, j, b.Lift),
				h(i, j, b.Lift-deckFace), h(i-1, j, b.Lift-deckFace))
		}
	}
	if m.bridged && m.lined {
		// a bridge's lanes and a tube's are lined as its road's on the ground are
		bed := site.Bed{Bands: d.Bands, Junction: -1, Footway: -1}
		for i, s := range ss {
			bed.Sections = append(bed.Sections, site.Section{At: places[i],
				Height: d.Height(s, 0)})
		}
		paintLines(&bed, m.paint, m.line)
	}
}

// mouth adds a tube's portal at an end: its headwall across the road, facing out of it, the
// mouth in it open onto the tube, the wall as high as the ground standing behind it where
// that stands higher than a headwall does
func (m *offMesh) mouth(d *site.Deck, e int, under func(geom.Vec) (float32, bool)) {
	s := float32(0)
	if e == 1 {
		s = d.Length()
	}
	at, left := d.Along(s)
	// the way out of the tube: against its path at its start, along it at its end
	out := geom.NewVec(-left.Y, left.X)
	if e == 1 {
		out = mul(out, -1)
	}
	at = at.Sub(mul(out, wallBack))
	up := [3]float32{out.X, out.Y, 0}
	// the mouth as wide as the tube, its road's bands whole
	open := walkedHalf(d)
	right, far := -open-wallBeyond, open+wallBeyond
	// the wall's top a way across it: a headwall's height, or the ground's just behind it
	top := func(o float32) float32 {
		h := d.Height(s, o) + wallHigh
		if under != nil {
			if g, ok := under(at.Add(mul(left, o)).Sub(mul(out, wallBehind))); ok {
				h = max(h, g+wallOver)
			}
		}
		return h
	}
	wall := func(o0, o1, h0 float32) {
		parts := max(1, int(f32.Ceil((o1-o0)/wallStep)))
		for q := range parts {
			p0 := o0 + (o1-o0)*float32(q)/float32(parts)
			p1 := o0 + (o1-o0)*float32(q+1)/float32(parts)
			a, b := at.Add(mul(left, p0)), at.Add(mul(left, p1))
			m.quad(Pavement, &up, cornerAt(a, d.Height(s, p0)+h0),
				cornerAt(b, d.Height(s, p1)+h0), cornerAt(b, top(p1)), cornerAt(a, top(p0)))
		}
	}
	wall(right, -open, -deckFace)
	wall(open, far, -deckFace)
	wall(-open, open, mouthHigh)
}

// hub adds a junction off the ground: its middle within its outline, its islands over it by
// their kerb, a face up each island's kerb and down its outline but where its arms go on;
// told plainly, the same but its faces
func (m *offMesh) hub(h *site.Hub, full bool) {
	at := func(v geom.Vec, lift float32) corner3 { return cornerAt(v, h.Height(v)+lift) }
	for _, tr := range h.Middle {
		m.tri(Middle, nil, at(tr[0], 0), at(tr[1], 0), at(tr[2], 0))
	}
	for _, tr := range h.Isles {
		m.tri(Verge, nil, at(tr[0], h.Kerb), at(tr[1], h.Kerb), at(tr[2], h.Kerb))
	}
	if !full {
		return
	}
	// the ring's own way round: a face's way up is to the right of its edge, off the middle
	face := func(ring []geom.Vec, lift, drop float32, kind Kind, skip func(a, b geom.Vec) bool) {
		ring = site.TurnedLeft(ring)
		for i := range ring {
			a, b := ring[i], ring[(i+1)%len(ring)]
			if a == b || skip(a, b) {
				continue
			}
			d := b.Sub(a)
			l := f32.Hypot(d.X, d.Y)
			up := [3]float32{d.Y / l, -d.X / l, 0}
			m.quad(kind, &up, at(a, lift), at(b, lift), at(b, lift-drop), at(a, lift-drop))
		}
	}
	onLine := func(a, b geom.Vec) bool {
		for _, l := range h.Lines {
			if lineDist(a, l) < 0.05 && lineDist(b, l) < 0.05 {
				return true
			}
		}
		return false
	}
	face(h.Outline, 0, deckFace, Middle, onLine)
	for _, is := range h.Islands {
		// an island's kerb faces off it, into the middle: its ring turned the other way round
		rev := site.TurnedLeft(is)
		slices.Reverse(rev)
		for i := range rev {
			a, b := rev[i], rev[(i+1)%len(rev)]
			if a == b {
				continue
			}
			d := b.Sub(a)
			l := f32.Hypot(d.X, d.Y)
			up := [3]float32{d.Y / l, -d.X / l, 0}
			m.quad(Verge, &up, at(a, 0), at(b, 0), at(b, h.Kerb), at(a, h.Kerb))
		}
	}
}

// lineDist is how far a place lies from a line across, its two ends
func lineDist(p geom.Vec, l [2]geom.Vec) float32 {
	d := l[1].Sub(l[0])
	n := d.X*d.X + d.Y*d.Y
	t := float32(0)
	if n > 0 {
		t = min(max(((p.X-l[0].X)*d.X+(p.Y-l[0].Y)*d.Y)/n, 0), 1)
	}
	q := l[0].Add(mul(d, t))
	return f32.Hypot(p.X-q.X, p.Y-q.Y)
}
