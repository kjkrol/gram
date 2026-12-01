package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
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
	// how far apart a deck's cross-sections stand along it at the most, in full and told plainly
	deckApart  = 8.0
	plainApart = 24.0
	// how far past a core a deck is drawn for its meshes
	deckReach = meshBand + 32
)

// laidOff marks the tag of a surface's triangle of the roads off the ground: no mending fans it,
// nor the ground's to its corners, whose places a mesh's mending reads as the ground's
const laidOff plane.Origin = 1 << 61

// offOf is what of a network lies off the ground, which the tests of a level as it lies with
// none hold to nil
var offOf = site.OffGround

// held is the map with its heights held under and over a network's roads off the ground, the
// points of its ground chosen by its heights as they were: a structure moves no cell
func (m Map) held(n *roads.Network) Map {
	if n == nil || m.off != nil {
		return m
	}
	ground, far, heights := m.Ground, m.Far, m.choosing()
	if ground == nil {
		ground = func(geom.Vec) float32 { return 0 }
		heights = ground
	}
	if far == nil {
		far = ground
	}
	off := offOf(n, ground)
	if off == nil {
		return m
	}
	m.off, m.bare, m.bareFar, m.heights = off, ground, far, heights
	m.Ground = func(at geom.Vec) float32 { return off.Held(at, ground(at)) }
	m.Far = func(at geom.Vec) float32 { return off.Held(at, far(at)) }
	return m
}

// Off is what of the map's roads lies off the ground's level and holds its heights, nil where
// none: its decks, tubes and hubs, and what became of each stretch and junction off it.
func (m Map) Off() *site.Off { return m.off }

// heldKeep has the picture's points of a part of the ground the roads off the ground hold
// stand where the held heights ask for them too, each to the finer of the two tolerances under
// the game's: the game's points stay as the map's own heights choose them
func (m Map) heldKeep(area geom.AABB, terrain []plane.Point, within float32) {
	if m.off == nil || !m.off.Reaches(area) {
		return
	}
	heights := m.choosing()
	held := plane.Relief(area, m.Apart, m.Seed,
		func(at geom.Vec) float32 { return m.off.Held(at, heights(at)) }, m.Rungs)
	if len(held) != len(terrain) {
		return
	}
	finest := math.Nextafter32(within, 0)
	for k := range terrain {
		if p := &terrain[k]; p.Drawn && held[k].At == p.At && held[k].Keep > p.Keep {
			p.Keep = min(held[k].Keep, finest)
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
	var add offMesh
	var under func(geom.Vec) (float32, bool)
	for i := range o.Decks {
		d := &o.Decks[i]
		if !boxReaches(d.Path, box) {
			continue
		}
		if !d.Tube {
			if lv[0] >= lod.L4 && under == nil {
				under = surfaceOver(s, box)
			}
			add.deck(d, lv[0] < lod.L4, under)
		}
		for e := range 2 {
			if d.Mouths[e] {
				add.mouth(d, e)
			}
		}
	}
	for i := range o.Hubs {
		if h := &o.Hubs[i]; !h.Tube && boxReaches(h.Outline, box) {
			add.hub(h, lv[0] < lod.L4)
		}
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
	for _, kind := range add.kinds {
		s.Tags = append(s.Tags, uint64(laidOff)|uint64(kind))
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

// offMesh is the triangles of the roads off the ground: their corners, the way up at each, and
// the kind of each triangle
type offMesh struct {
	pos, up []float32
	kinds   []Kind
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
	for i := 1; i < len(ss); i++ {
		for j, b := range d.Bands {
			kind := shownAs(b.Kind)
			m.quad(kind, nil, h(i-1, j, b.Lift), h(i, j, b.Lift), h(i, j+1, b.Lift),
				h(i-1, j+1, b.Lift))
			if j+1 < len(d.Bands) && d.Bands[j+1].Lift != b.Lift {
				n, lo, hi, high := lefts[i], b.Lift, d.Bands[j+1].Lift, d.Bands[j+1].Kind
				if hi < lo {
					n, lo, hi, high = mul(n, -1), hi, lo, b.Kind
				}
				up := [3]float32{-n.X, -n.Y, 0}
				m.quad(shownAs(high), &up, h(i-1, j+1, lo), h(i, j+1, lo), h(i, j+1, hi),
					h(i-1, j+1, hi))
			}
		}
		for side, j := range []int{0, len(es) - 1} {
			b := d.Bands[min(j, len(d.Bands)-1)]
			n := lefts[i]
			if side == 0 {
				n = mul(n, -1)
			}
			up := [3]float32{n.X, n.Y, 0}
			m.quad(shownAs(b.Kind), &up, h(i-1, j, b.Lift), h(i, j, b.Lift),
				h(i, j, b.Lift-deckFace), h(i-1, j, b.Lift-deckFace))
		}
	}
}

// mouth adds a tube's portal at an end: its headwall across the road, facing out of it, and
// the mouth on it over the carriageway
func (m *offMesh) mouth(d *site.Deck, e int) {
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
	right, far := float32(-d.Half), float32(d.Half)
	if len(d.Bands) > 0 {
		es := edges(d)
		right, far = min(right, es[0]), max(far, es[len(es)-1])
	}
	right, far = right-wallBeyond, far+wallBeyond
	wall := func(o0, o1, h0, h1 float32, k Kind) {
		a, b := at.Add(mul(left, o0)), at.Add(mul(left, o1))
		ha, hb := d.Height(s, o0), d.Height(s, o1)
		m.quad(k, &up, cornerAt(a, ha+h0), cornerAt(b, hb+h0), cornerAt(b, hb+h1),
			cornerAt(a, ha+h1))
	}
	wall(right, -d.Half, -deckFace, wallHigh, Pavement)
	wall(d.Half, far, -deckFace, wallHigh, Pavement)
	wall(-d.Half, d.Half, mouthHigh, wallHigh, Pavement)
	wall(-d.Half, d.Half, 0, mouthHigh, Mouth)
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
