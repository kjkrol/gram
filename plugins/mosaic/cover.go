package mosaic

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/render"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// covers is how many covers a level keeps at the most: a cell's kind and a surface's are bytes
const covers = math.MaxUint8 - int(CoverCell) + 1

// coverOf is the kind of a cell of the ground's own: the cover Baking.Cover tells it, else the
// ground's own
func (k *baking) coverOf(c mapfile.Cell) (uint8, error) {
	if k.b.Cover == nil {
		return GroundCell, nil
	}
	n := k.b.Cover(c)
	switch {
	case n == 0:
		return GroundCell, nil
	case int(n) > covers:
		return 0, fmt.Errorf("mosaic: the cell at %v lies under the cover %d, past the %d a "+
			"level keeps", c.Anchor, n, covers)
	}
	return CoverCell + n - 1, nil
}

// surfaceOf is the surface a cell's ground is drawn as where its own point lies in a cell of a
// kind: a cover's own, else the ground's
func surfaceOf(kind uint8) Kind {
	if kind < CoverCell {
		return Ground
	}
	return Kinds + Kind(kind-CoverCell)
}

// taking is the shade a surface takes: a cover's and the water's the ground's
func taking(takes [Kinds]render.Taking, k Kind) render.Taking {
	if k >= Kinds || k == Sea || k == Stream || k == Channel {
		k = Ground
	}
	return takes[k]
}

// cliffLeast is how high a face down a step stands to be drawn as a cliff, metres: lower, the
// shore's own step and a field's terrace are the ground they part
const cliffLeast = 1.5

// cliffOf is the surface a triangle of the ground's own is drawn as where it is a cliff's face
// (Baking.Cliff), false where it is none or none is told
func cliffOf(p []float32, cliff uint8) (Kind, bool) {
	if cliff == 0 || !stepFace(p) {
		return 0, false
	}
	if max(p[2], p[5], p[8])-min(p[2], p[5], p[8]) < cliffLeast {
		return 0, false
	}
	return Kinds + Kind(cliff-1), true
}

// atSea reports whether a triangle of a surface lies at the heights' zero or under, each corner
// as a level keeps it in steps of step: the sea's, whatever cell its point lies in
func atSea(s lib.Mesh, t int, step float32) bool {
	p := s.Positions[9*t : 9*t+9]
	return mapfile.StepOf(p[2], step) <= 0 && mapfile.StepOf(p[5], step) <= 0 &&
		mapfile.StepOf(p[8], step) <= 0
}

// outlineOf is a cell's outline as a level keeps it, its rings round its pieces, each corner
// with the ground's height on the cell's side, the box round them and its anchor at, and
// whether every corner lies at zero or under
func outlineOf(p *plane.Plane, rings [][]geom.Vec, at geom.Vec) ([][]mapfile.Corner, geom.AABB,
	bool) {
	sign := turning(rings)
	lo, hi := at, at
	low := true
	var out [][]mapfile.Corner
	for _, r := range rings {
		ring := make([]mapfile.Corner, len(r))
		for j, u := range r {
			prev, next := r[(j+len(r)-1)%len(r)], r[(j+1)%len(r)]
			in := inward(prev, u, sign).add(inward(u, next, sign))
			h, _ := p.HeightAt(in.from(u, nudge))
			ring[j] = mapfile.Corner{At: u, Height: h}
			low = low && h <= 0
			lo = geom.NewVec(min(lo.X, u.X), min(lo.Y, u.Y))
			hi = geom.NewVec(max(hi.X, u.X), max(hi.Y, u.Y))
		}
		out = append(out, ring)
	}
	return out, geom.NewAABB(lo, hi), low
}

// pointsOf is where the cell each triangle of a surface draws has its point: a fan's first
// corner, and a face down a step its cell's, the fan's before it
func pointsOf(s lib.Mesh) []geom.Vec {
	out := make([]geom.Vec, s.Triangles())
	fan := -1
	for t := range out {
		p := s.Positions[9*t : 9*t+3]
		if fan >= 0 {
			if f := s.Positions[9*fan+3 : 9*fan+6]; p[0] == f[0] && p[1] == f[1] && p[2] == f[2] {
				out[t] = out[fan]
				continue
			}
		}
		fan = t
		out[t] = geom.NewVec(p[0], p[1])
	}
	return out
}

// covering is a window's plane drawn with the covers of the game's cells: those anchored in its
// core as found, the rest told as the core's are, at the standard scale
type covering struct {
	k      *baking
	p      *plane.Plane
	groups map[uid.UID64]plane.Group
	found  map[geom.Vec]uint8
	of     map[uid.UID64]uint8
	land   map[uid.UID64]uint8
	rings  [][]geom.Vec
	near   []uid.UID64
}

func (k *baking) covering(p *plane.Plane, groups map[uid.UID64]plane.Group,
	cells []baked) *covering {
	w := &covering{k: k, p: p, groups: groups, found: map[geom.Vec]uint8{},
		of: map[uid.UID64]uint8{}, land: map[uid.UID64]uint8{}}
	for _, c := range cells {
		w.found[c.cell.Anchor] = c.cell.Kind
	}
	return w
}

// kinds is the surface each triangle of s, cut at view, is drawn as: the ground's own and a
// road's bank as the sea where they lie at zero, else the ground's own as the cover of the
// game's cell its own cell's point lies in, the land beside it in a cell of the sea's (landOf),
// the ground over a board's cell and a road's bank as the cover told their own cell
// (ownCover), the rest as laid; and the ground's own standing apart from the land (islets) as
// the islet's, where one is told
func (w *covering) kinds(s lib.Mesh, view geom.AABB) ([]Kind, error) {
	out := make([]Kind, s.Triangles())
	at := pointsOf(s)
	own := map[geom.Vec]Kind{}
	sea, land := false, false
	for t := range out {
		if out[t] = kindOf(s.Tags[t]); out[t] != Ground && out[t] != Roadside {
			continue
		}
		if atSea(s, t, w.k.step) {
			out[t] = Sea
			sea = true
			continue
		}
		land = true
		if k, ok := cliffOf(s.Positions[9*t:9*t+9], w.k.b.Cliff); ok {
			out[t] = k
			continue
		}
		var id uid.UID64
		if out[t] == Ground {
			var ok bool
			if id, ok = w.p.CellAt(at[t]); !ok {
				continue
			}
		}
		if out[t] == Roadside || w.groups[id] > 0 {
			k, ok := own[at[t]]
			if !ok {
				var err error
				if k, err = w.ownCover(s, at, t); err != nil {
					return nil, err
				}
				own[at[t]] = k
			}
			out[t] = k
			continue
		}
		kind, err := w.kindOf(id)
		if err == nil && kind == SeaCell {
			kind, err = w.landOf(id)
		}
		if err != nil {
			return nil, err
		}
		out[t] = surfaceOf(kind)
	}
	if w.k.b.Islet > 0 && sea && land {
		for _, t := range islets(s, out, view, w.k.b.Cliff) {
			out[t] = surfaceOf(CoverCell + w.k.b.Islet - 1)
		}
	}
	return out, nil
}

// isletSpan is how long a piece of land standing apart from the land is at the most to be an
// islet, metres: under the margin a window's view is laid with, so every window whose core it
// touches sees it whole
const isletSpan = 200

// islets are the triangles of the ground's own in s, kinds the surfaces they are drawn as so
// far, that stand apart from the land: on a piece of land in the sea, followed by the places
// its triangles share, no longer than isletSpan, with nothing of a board's or a road's bank on
// it and clear of the edge of view, past which more of it may lie. A face drawn as a cliff, the
// cover cliff told, keeps it.
func islets(s lib.Mesh, kinds []Kind, view geom.AABB, cliff uint8) []int {
	ids := map[place]int32{}
	var parent []int32
	of := make([]int32, 3*s.Triangles())
	for v, p := range placesOf(s) {
		i, ok := ids[p]
		if !ok {
			i = int32(len(parent))
			ids[p] = i
			parent = append(parent, i)
		}
		of[v] = i
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for t := range s.Triangles() {
		if kinds[t] == Sea {
			continue
		}
		a := find(of[3*t])
		parent[find(of[3*t+1])] = a
		parent[find(of[3*t+2])] = a
	}
	type piece struct {
		lo, hi geom.Vec
		held   bool
	}
	pieces := map[int32]*piece{}
	inner := grown(view, -1)
	for t := range s.Triangles() {
		if kinds[t] == Sea {
			continue
		}
		r := find(of[3*t])
		pc := pieces[r]
		if pc == nil {
			u := geom.NewVec(s.Positions[9*t], s.Positions[9*t+1])
			pc = &piece{lo: u, hi: u}
			pieces[r] = pc
		}
		pc.held = pc.held || kindOf(s.Tags[t]) != Ground
		for c := range 3 {
			u := geom.NewVec(s.Positions[9*t+3*c], s.Positions[9*t+3*c+1])
			pc.lo = geom.NewVec(min(pc.lo.X, u.X), min(pc.lo.Y, u.Y))
			pc.hi = geom.NewVec(max(pc.hi.X, u.X), max(pc.hi.Y, u.Y))
			pc.held = pc.held || !holds(inner, geom.NewAABB(u, u))
		}
	}
	var out []int
	for t := range s.Triangles() {
		if kinds[t] == Sea || kindOf(s.Tags[t]) != Ground {
			continue
		}
		pc := pieces[find(of[3*t])]
		if pc.held || pc.hi.X-pc.lo.X > isletSpan || pc.hi.Y-pc.lo.Y > isletSpan {
			continue
		}
		if _, face := cliffOf(s.Positions[9*t:9*t+9], cliff); !face {
			out = append(out, t)
		}
	}
	return out
}

// ownCover is the surface a cell of the view a triangle of s lies in is drawn as by the cover
// the map maker tells its own outline, as a cell of the ground's own: the ground over a board's
// cell and a road's bank are the land they lie on, whatever cells of the game's lie round them.
// A bank reaching zero is the bank's own, the ground mostly at zero plain ground.
func (w *covering) ownCover(s lib.Mesh, at []geom.Vec, t int) (Kind, error) {
	for t > 0 && at[t-1] == at[t] {
		t--
	}
	var ring []mapfile.Corner
	lo, hi := at[t], at[t]
	var all, sea float64
	wet := false
	for e := t; e < len(at) && at[e] == at[t]; e++ {
		p := s.Positions[9*e : 9*e+9]
		if stepFace(p) {
			continue
		}
		u := geom.NewVec(p[3], p[4])
		ring = append(ring, mapfile.Corner{At: u, Height: p[5]})
		lo = geom.NewVec(min(lo.X, u.X), min(lo.Y, u.Y))
		hi = geom.NewVec(max(hi.X, u.X), max(hi.Y, u.Y))
		wet = wet || mapfile.StepOf(p[5], w.k.step) <= 0
		a := math.Abs(float64((p[3]-p[0])*(p[7]-p[1]) - (p[6]-p[0])*(p[4]-p[1])))
		all += a
		if atSea(s, e, w.k.step) {
			sea += a
		}
	}
	switch {
	case kindOf(s.Tags[t]) == Roadside && wet:
		return Roadside, nil
	case 2*sea > all:
		return Ground, nil
	}
	kind, err := w.k.coverOf(mapfile.Cell{Stretch: -1, Strip: -1, Junction: -1, Piece: -1,
		Anchor: at[t], Kind: GroundCell, Rings: [][]mapfile.Corner{ring},
		Box: geom.NewAABB(lo, hi), Middle: at[t], Height: s.Positions[9*t+2]})
	return surfaceOf(kind), err
}

// landBeside is landOf told by a level's cells, their neighbours by number
func (k *baking) landBeside(c *mapfile.Cell, byID map[uint32]*mapfile.Cell) uint8 {
	count := map[uint8]int{}
	for _, n := range c.Neighbours {
		if o := byID[n.ID]; o != nil && (o.Kind == GroundCell || o.Kind >= CoverCell) {
			count[o.Kind]++
		}
	}
	return k.mostOf(count)
}

// landAfar is the kind the land of a cell of the sea's is drawn as from afar: as near
// (landBeside), but the ground's own where cells of a board alone lie beside it, a town's
// front and no islet
func (k *baking) landAfar(c *mapfile.Cell, byID map[uint32]*mapfile.Cell) uint8 {
	board := false
	for _, n := range c.Neighbours {
		switch o := byID[n.ID]; {
		case o == nil:
		case o.Kind == GroundCell || o.Kind >= CoverCell:
			return k.landBeside(c, byID)
		case o.Kind < GroundCell:
			board = true
		}
	}
	if board {
		return GroundCell
	}
	return k.landBeside(c, byID)
}

// mostOf is the kind counted most, the least of a tie, the islet's (Baking.Islet) where none is
func (k *baking) mostOf(count map[uint8]int) uint8 {
	kind, most := GroundCell, 0
	if k.b.Islet > 0 {
		kind = CoverCell + k.b.Islet - 1
	}
	for _, c := range slices.Sorted(maps.Keys(count)) {
		if count[c] > most {
			kind, most = c, count[c]
		}
	}
	return kind
}

// landOf is the kind the land of a cell of the sea's is drawn as: the kind most of the ground's
// own cells beside it are, the islet's (Baking.Islet) where none is
func (w *covering) landOf(id uid.UID64) (uint8, error) {
	if k, ok := w.land[id]; ok {
		return k, nil
	}
	count := map[uint8]int{}
	w.near = w.p.Neighbours(id, w.near[:0])
	for _, n := range slices.Clone(w.near) {
		if w.groups[n] > 0 {
			continue
		}
		kind, err := w.kindOf(n)
		if err != nil {
			return 0, err
		}
		if kind != SeaCell {
			count[kind]++
		}
	}
	k := w.k.mostOf(count)
	w.land[id] = k
	return k, nil
}

// banked are the sectors of a core a surface's banks drawn as the land they cut touch, and
// those a terrace's top drawn as the ground's own touches, the band round each counted: the
// board lies there all the same, which the ground told from afar does not draw
func (k *baking) banked(s lib.Mesh, kinds []Kind, core geom.AABB) map[geom.AABB]bool {
	out := map[geom.AABB]bool{}
	squares := k.sectors(core)
	for t := range s.Triangles() {
		laid := plane.Origin(s.Tags[t])&laidOn != 0
		bank := kinds != nil && kindOf(s.Tags[t]) == Roadside && kinds[t] != Roadside
		if !bank && !(laid && kindOf(s.Tags[t]) == Ground) {
			continue
		}
		p := s.Positions[9*t : 9*t+9]
		a, b, c := geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]), geom.NewVec(p[6], p[7])
		for _, sq := range squares {
			if touches(a, b, c, grown(sq, meshBand)) {
				out[sq] = true
			}
		}
	}
	return out
}

// kindOf is a game's cell's kind as a level keeps it, but a board's: none of the ground's
func (w *covering) kindOf(id uid.UID64) (uint8, error) {
	if kind, ok := w.of[id]; ok {
		return kind, nil
	}
	if w.groups[id] > 0 {
		return 0, nil
	}
	_, at, _ := w.p.Outline(id)
	kind, ok := w.found[at]
	if !ok {
		w.rings = w.p.Rings(id, w.rings[:0])
		c := mapfile.Cell{Stretch: -1, Strip: -1, Junction: -1, Piece: -1, Anchor: at,
			Kind: GroundCell}
		var low bool
		c.Rings, c.Box, low = outlineOf(w.p, w.rings, at)
		kind = SeaCell
		if !mostlySea(w.p, w.rings, c.Rings, c.Box, low, w.k.step) {
			c.Middle = middleOf(nil, w.rings, c.Box, at)
			c.Height, _ = w.p.HeightAt(c.Middle)
			var err error
			if kind, err = w.k.coverOf(c); err != nil {
				return 0, err
			}
		}
	}
	w.of[id] = kind
	return kind, nil
}

// afarSide is the side of the squares the cells under the ground told from afar are found by,
// metres
const afarSide = 64

// coveredAfar is the ground told from afar drawn with the covers of the level's cells: a
// triangle of the ground's own as the cover of the cell its own point lies in, one whose point
// lies in a cell of the sea's as the land it reaches (shore), and the land of a cell of the
// sea's as landAfar tells; nil without Baking.Cover
type coveredAfar struct {
	cells []*mapfile.Cell
	drawn []uint8
	by    map[[2]int32][]int32
	cliff uint8
}

func (k *baking) coveredAfar() *coveredAfar {
	if k.b.Cover == nil {
		return nil
	}
	a := &coveredAfar{by: map[[2]int32][]int32{}, cliff: k.b.Cliff}
	byID := map[uint32]*mapfile.Cell{}
	for _, cs := range k.cells {
		for i := range cs {
			byID[cs[i].cell.ID] = &cs[i].cell
		}
	}
	for _, cs := range k.cells {
		for i := range cs {
			c := &cs[i].cell
			kind := c.Kind
			if kind == SeaCell {
				kind = k.landAfar(c, byID)
			}
			if kind < CoverCell {
				continue
			}
			n := int32(len(a.cells))
			a.cells = append(a.cells, c)
			a.drawn = append(a.drawn, kind)
			lo, hi := squareOf(c.Box.TopLeft), squareOf(c.Box.BottomRight)
			for y := lo[1]; y <= hi[1]; y++ {
				for x := lo[0]; x <= hi[0]; x++ {
					a.by[[2]int32{x, y}] = append(a.by[[2]int32{x, y}], n)
				}
			}
		}
	}
	return a
}

func squareOf(at geom.Vec) [2]int32 {
	return [2]int32{int32(math.Floor(float64(at.X / afarSide))),
		int32(math.Floor(float64(at.Y / afarSide)))}
}

// kinds is the surface each triangle of s is drawn as, its corners in steps of step; nil, those
// it was laid as
func (a *coveredAfar) kinds(s lib.Mesh, step float32) []Kind {
	if a == nil {
		return nil
	}
	out := make([]Kind, s.Triangles())
	at := pointsOf(s)
	for t := range out {
		if out[t] = kindOf(s.Tags[t]); out[t] != Ground {
			continue
		}
		if atSea(s, t, step) {
			out[t] = Sea
			continue
		}
		if k, ok := cliffOf(s.Positions[9*t:9*t+9], a.cliff); ok {
			out[t] = k
			continue
		}
		n, ok := a.under(at[t])
		if ok && a.cells[n].Kind == SeaCell {
			n, ok = a.shore(at[t], s.Positions[9*t:9*t+9])
		}
		if ok {
			out[t] = surfaceOf(a.drawn[n])
		}
	}
	return out
}

// under is the cell of those drawn from afar a place lies in
func (a *coveredAfar) under(at geom.Vec) (int32, bool) {
	for _, n := range a.by[squareOf(at)] {
		if c := a.cells[n]; holds(c.Box, geom.NewAABB(at, at)) && inCell(c, at) {
			return n, true
		}
	}
	return 0, false
}

// how far past its highest corner, and by what steps, a triangle of the ground told from afar
// whose point lies out at sea is looked for the land it reaches, metres
const (
	shoreStep  = 32
	shoreSteps = 4
)

// shore is the cell of those drawn from afar the land of a triangle p reaches, its cell's point
// from out at sea: the one by its highest corner, a tenth of the way to its middle, or where
// that is the sea's too, the first not the sea's on from that corner away from the point,
// shoreSteps steps of shoreStep at the most; the one by the corner where the sea goes on
func (a *coveredAfar) shore(from geom.Vec, p []float32) (int32, bool) {
	h := 0
	for c := 1; c < 3; c++ {
		if p[3*c+2] > p[3*h+2] {
			h = c
		}
	}
	x, y := p[3*h], p[3*h+1]
	mx, my := (p[0]+p[3]+p[6])/3, (p[1]+p[4]+p[7])/3
	n, ok := a.under(geom.NewVec(x+(mx-x)/10, y+(my-y)/10))
	dx, dy := x-from.X, y-from.Y
	d := float32(math.Hypot(float64(dx), float64(dy)))
	if !ok || a.cells[n].Kind != SeaCell || d == 0 {
		return n, ok
	}
	for k := 1; k <= shoreSteps; k++ {
		by := float32(k) * shoreStep / d
		m, found := a.under(geom.NewVec(x+dx*by, y+dy*by))
		if !found || a.cells[m].Kind != SeaCell {
			return m, found
		}
	}
	return n, ok
}

// inCell reports whether a place lies in a cell's outline, its rings by the even-odd rule
func inCell(c *mapfile.Cell, at geom.Vec) bool {
	in := false
	for _, r := range c.Rings {
		for j, u := range r {
			v := r[(j+1)%len(r)].At
			if (u.At.Y > at.Y) != (v.Y > at.Y) &&
				at.X < u.At.X+(at.Y-u.At.Y)*(v.X-u.At.X)/(v.Y-u.At.Y) {
				in = !in
			}
		}
	}
	return in
}
