package mosaic

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// The cells of roads laid as bands, metres but the count and the angle: how long a cell of a
// strip runs along it at the most, the least a strip is wide and a cell covers to be one, how
// near the middles of two cells' ends lie for the two to meet there, how far past a cell's
// side what lies beside it is looked for, how many neighbours a cell is given at the most (a
// grid holds two more), the side of the squares cells are found by, and the widest a
// roundabout's cell reaches round its island.
const (
	roadCellLong           = 48.0
	roadCellWide           = 0.5
	roadCellCovers         = 0.2
	roadEndsNear           = 1.0
	roadBeside     float32 = 0.75
	roadNears              = 30
	roadSquare             = 32.0
	roadSpread             = 75 * math.Pi / 180
	// how long the pieces of a road's free side are that each meets the ground beside it or
	// not, and how high a bank between them may stand for them to meet: a road in a cutting or
	// on an embankment meets the ground where its banks are low alone
	roadPiece float32 = 4
	roadLeave float32 = 1.2
	roadInset float32 = 1.5
	// how finely a free side is told open or built along, how far either side of it and past it
	// a building is looked for, and the least of it a building leaves open that the ground is met
	// by: a walker of a metre, the least an entity is, with half a metre either side, inset
	// leaving that metre
	roadOpenStep  float32 = 0.25
	roadOpenFront float32 = 0.1
	roadOpenLeast         = 2.0
)

// roadCell is a cell of a road laid as bands as the bake links it: its rings, its two ends
// across its strip and its two sides along it, each free where no strip of its own bed lies
// beside it; a junction's cell has its rim instead, the edges of its outline no arm and no
// island lies along
type roadCell struct {
	b     *baked
	rings [][]geom.Vec
	ends  [2][]geom.Vec
	sides [2][]geom.Vec
	free  [2]bool
	rim   [][2]geom.Vec
	hub   int32
	// walled, a building's: no cell meets it but by its door
	walled bool
}

// an end of a cell another cell may meet: the cell and the end across it
type looseEnd struct {
	c   *roadCell
	run []geom.Vec
}

// roading is the cells of a level's roads laid as bands taking shape over the ground's own
type roading struct {
	k *baking
	// the ground as the map gives it, before the roads off the ground hold it
	relief func(geom.Vec) float32
	sign   float64
	next   uint32
	cells  []*roadCell
	index  map[[2]int32][]*roadCell
	ground map[[2]int32][]*baked
	rings  map[*baked][][]geom.Vec
	loose  []looseEnd
	// the ground's own cells found beside the roads' and under their loose ends, in the order
	// found: made neighbours once all are, each of the ground's given as many as it has room for
	beside []grounded
	// full counts the neighbours left out for want of room
	full int
	// the models the buildings stand as by their tags, nil those whose plans have no rooms
	plans map[string]*housed
	// the buildings' outlines, by the squares they reach
	built map[[2]int32][][]geom.Vec
}

// grounded is a road's cell and the ground's own beside a stretch of its edge; cut, a stretch
// a building standing beside the edge left of it
type grounded struct {
	road, ground *baked
	run          []geom.Vec
	cut          bool
}

// roadCells are the cells of the level's roads laid as bands, numbered from next on: a strip
// of a bed cut along it, a junction's ground cut by its arms, each a neighbour of the cells
// along and beside it, of its junction's and of the ground's own beside it, which are told
// them back; none of the ground's is moved
func (k *baking) roadCells(ground []*baked, next uint32) []*baked {
	on := k.m.on
	if on == nil || len(ground) == 0 {
		return nil
	}
	r := &roading{k: k, sign: 1, next: next, index: map[[2]int32][]*roadCell{},
		ground: map[[2]int32][]*baked{}, rings: map[*baked][][]geom.Vec{},
		built: map[[2]int32][][]geom.Vec{}}
	r.relief, _ = k.m.unheld()
	for _, g := range ground {
		rings := make([][]geom.Vec, len(g.cell.Rings))
		for i, ring := range g.cell.Rings {
			for _, c := range ring {
				rings[i] = append(rings[i], c.At)
			}
		}
		r.rings[g] = rings
		for _, sq := range roadSquares(g.cell.Box) {
			r.ground[sq] = append(r.ground[sq], g)
		}
	}
	r.sign = turning(r.rings[ground[0]])
	for i := range on.Hubs {
		r.hub(&on.Hubs[i])
	}
	var built []doorway
	for i := range on.Plazas {
		if p := &on.Plazas[i]; p.Building >= 0 {
			for _, sq := range roadSquares(boxOf(p.Outline)) {
				r.built[sq] = append(r.built[sq], p.Outline)
			}
		}
	}
	for i := range on.Plazas {
		if p := &on.Plazas[i]; p.Building >= 0 {
			built = append(built, r.building(p, i, &on.Buildings[p.Building]))
		} else {
			r.plaza(p, i)
		}
	}
	for i := range on.Beds {
		r.bed(&on.Beds[i])
	}
	r.meet()
	r.past()
	// the doors before the roads' sides: one of the ground's cells full meets fewer of these
	for _, d := range built {
		r.door(d)
	}
	r.grounds()
	out := make([]*baked, len(r.cells))
	for i, c := range r.cells {
		out[i] = c.b
	}
	return out
}

// footway is the stretch a footway's cells are told as: the network's footways numbered after
// its stretches, so a cell of one is a road's as theirs are
func (r *roading) footway(i int) int32 {
	if r.k.n == nil {
		return int32(i)
	}
	return int32(len(r.k.n.Stretches) + i)
}

// roadSquares are the squares a box reaches
func roadSquares(b geom.AABB) [][2]int32 {
	sq := func(v float32) int32 { return int32(math.Floor(float64(v) / roadSquare)) }
	var out [][2]int32
	for x := sq(b.TopLeft.X); x <= sq(b.BottomRight.X); x++ {
		for y := sq(b.TopLeft.Y); y <= sq(b.BottomRight.Y); y++ {
			out = append(out, [2]int32{x, y})
		}
	}
	return out
}

func squareAt(p geom.Vec) [2]int32 {
	return [2]int32{int32(math.Floor(float64(p.X) / roadSquare)),
		int32(math.Floor(float64(p.Y) / roadSquare))}
}

// under is the ground's own cell a place lies in
func (r *roading) under(p geom.Vec) *baked {
	for _, g := range r.ground[squareAt(p)] {
		if inRings(r.rings[g], p) {
			return g
		}
	}
	return nil
}

// at is the road's cell a place lies in, but one and but a building's
func (r *roading) at(p geom.Vec, but *roadCell) *roadCell {
	for _, c := range r.index[squareAt(p)] {
		if c != but && !c.walled && inRings(c.rings, p) {
			return c
		}
	}
	return nil
}

// add numbers a cell of rings turning the ground's way, corner by corner as high as zs tell,
// and keeps it found by its squares; nil where it covers next to nothing
func (r *roading) add(c mapfile.Cell, rings [][]geom.Vec, zs [][]float32, way []geom.Vec,
	hub int32) *roadCell {
	cover := 0.0
	box := geom.NewAABB(rings[0][0], rings[0][0])
	for i, ring := range rings {
		a := area2(ring)
		// the outline the ground's way round, a hole the other
		if (a*r.sign < 0) == (i == 0) {
			slices.Reverse(ring)
			slices.Reverse(zs[i])
		}
		if i == 0 {
			cover = math.Abs(a)
		}
		var corners []mapfile.Corner
		for q, p := range ring {
			corners = append(corners, mapfile.Corner{At: p, Height: zs[i][q]})
			box = geom.NewAABB(
				geom.NewVec(min(box.TopLeft.X, p.X), min(box.TopLeft.Y, p.Y)),
				geom.NewVec(max(box.BottomRight.X, p.X), max(box.BottomRight.Y, p.Y)))
		}
		c.Rings = append(c.Rings, corners)
	}
	if cover < roadCellCovers {
		return nil
	}
	c.ID, c.Box, c.Way = r.next, box, way
	c.Middle = middleOf(way, rings, box, c.Anchor)
	c.Anchor = c.Middle
	var sum float32
	for _, z := range zs[0] {
		sum += z
	}
	c.Height = sum / float32(len(zs[0]))
	r.next++
	rc := &roadCell{b: &baked{cell: c}, rings: rings, hub: hub}
	r.cells = append(r.cells, rc)
	for _, sq := range roadSquares(box) {
		r.index[sq] = append(r.index[sq], rc)
	}
	return rc
}

// link makes two cells neighbours by a stretch both lie along, unless they are or either has
// no room, each told how much higher the other stands there: a road's cell as high as its
// outline, the ground's own as the map's ground, so a cutting or an embankment between a road
// and the ground is told as high as it stands
func (r *roading) link(a, b *baked, run []geom.Vec) {
	if a == b || len(run) < 2 {
		return
	}
	for _, nb := range a.cell.Neighbours {
		if nb.ID == b.cell.ID {
			return
		}
	}
	if len(a.cell.Neighbours) >= roadNears || len(b.cell.Neighbours) >= roadNears {
		r.full++
		return
	}
	// the way a's outline runs: its middle on the ground's side of the stretch
	run = slices.Clone(run)
	u, v := run[0], run[len(run)-1]
	m := a.cell.Middle
	side := float64(v.X-u.X)*float64(m.Y-u.Y) - float64(v.Y-u.Y)*float64(m.X-u.X)
	if side*r.sign < 0 {
		slices.Reverse(run)
	}
	back := slices.Clone(run)
	slices.Reverse(back)
	width := float32(lengthAlong(run))
	at := placeAlong(run, float64(width)/2)
	kerb := r.heightBy(&b.cell, at) - r.heightBy(&a.cell, at)
	a.cell.Neighbours = append(a.cell.Neighbours, mapfile.Neighbour{ID: b.cell.ID,
		Portal: [2]geom.Vec{run[0], run[len(run)-1]}, Kerb: kerb, Width: width,
		Feet: feetOf(a.cell.Way, run)})
	b.cell.Neighbours = append(b.cell.Neighbours, mapfile.Neighbour{ID: a.cell.ID,
		Portal: [2]geom.Vec{back[0], back[len(back)-1]}, Kerb: -kerb, Width: width,
		Feet: feetOf(b.cell.Way, back)})
}

// heightBy is how high a cell stands at a place of its edge: a road's as its outline, the
// ground's own as the map's ground
func (r *roading) heightBy(c *mapfile.Cell, p geom.Vec) float32 {
	if c.Stretch >= 0 || c.Junction >= 0 {
		return edgeHeight(c, p)
	}
	return r.relief(p)
}

// edgeHeight is how high a cell's outline stands at the place of it nearest a place
func edgeHeight(c *mapfile.Cell, p geom.Vec) float32 {
	best, near := c.Height, math.Inf(1)
	for _, ring := range c.Rings {
		for k := range ring {
			a, b := ring[k], ring[(k+1)%len(ring)]
			dx, dy := float64(b.At.X-a.At.X), float64(b.At.Y-a.At.Y)
			t := 0.0
			if l := dx*dx + dy*dy; l > 0 {
				t = (float64(p.X-a.At.X)*dx + float64(p.Y-a.At.Y)*dy) / l
				t = math.Max(0, math.Min(1, t))
			}
			d := math.Hypot(float64(p.X-a.At.X)-dx*t, float64(p.Y-a.At.Y)-dy*t)
			if d < near {
				best, near = a.Height+float32(t)*(b.Height-a.Height), d
			}
		}
	}
	return best
}

// roadStrip is a strip of a bed as cells are cut of it: its kind, whose it is, and at each of the
// bed's sections its two edges with their heights and the place its line passes
type roadStrip struct {
	kind              site.Kind
	stretch, junction int32
	band              int32
	lo, hi, way       []geom.Vec
	zlo, zhi          []float32
	free              [2]bool
}

// bed cuts a bed's strips into cells: a stretch's carriageway, with a shoulder beside it, and
// each side's pavement with the green and the verge by it; a corner's pavement in one
func (r *roading) bed(b *site.Bed) {
	n := len(b.Bands)
	if n == 0 || len(b.Sections) < 2 {
		return
	}
	lift := func(sec *site.Section, j int) float32 {
		if len(sec.Lifts) == n {
			return sec.Lifts[j]
		}
		return b.Bands[j].Lift
	}
	// a strip over the bands from j0 to j1, its line along the middle of those from w0 to w1
	over := func(kind site.Kind, j0, j1, w0, w1 int) roadStrip {
		st := roadStrip{kind: kind, stretch: int32(b.Stretch), junction: int32(b.Junction),
			band: int32(w0)}
		switch {
		case b.Junction >= 0:
			st.stretch, st.band = -1, -1
		case b.Footway >= 0:
			st.stretch = r.footway(b.Footway)
		}
		for i := range b.Sections {
			sec := &b.Sections[i]
			st.lo, st.hi = append(st.lo, sec.At[j0]), append(st.hi, sec.At[j1+1])
			st.zlo = append(st.zlo, sec.Height+sec.Tilt(j0)+lift(sec, j0))
			st.zhi = append(st.zhi, sec.Height+sec.Tilt(j1+1)+lift(sec, j1))
			st.way = append(st.way, mul(sec.At[w0].Add(sec.At[w1+1]), 0.5))
		}
		return st
	}
	walked := func(j0, j1 int) int {
		for j := j0; j <= j1; j++ {
			if b.Bands[j].Kind == site.Pavement {
				return j
			}
		}
		return -1
	}
	var strips []roadStrip
	if b.Junction >= 0 {
		// a corner's bands run from its outer edge in to the kerb
		p := walked(0, n-1)
		if p < 0 {
			return
		}
		wide := float32(0)
		for i := range b.Sections {
			d := b.Sections[i].At[p+1].Sub(b.Sections[i].At[p])
			wide += f32.Hypot(d.X, d.Y)
		}
		if wide/float32(len(b.Sections)) < roadCellWide {
			return
		}
		st := over(site.Pavement, 0, n-1, p, p)
		st.free = [2]bool{true, false}
		strips = append(strips, st)
	} else {
		paved := func(k site.Kind) bool {
			return k != site.Pavement && k != site.Green && k != site.Verge
		}
		c0, c1 := -1, -1
		for j, band := range b.Bands {
			if paved(band.Kind) {
				if c0 < 0 {
					c0 = j
				}
				c1 = j
			}
		}
		if c0 < 0 {
			c0, c1 = 0, n-1
		}
		right, left := walked(0, c0-1), walked(c1+1, n-1)
		from, to := c0, c1
		if right < 0 {
			from = 0
		}
		if left < 0 {
			to = n - 1
		}
		if right >= 0 {
			strips = append(strips, over(site.Pavement, 0, c0-1, right, right))
		}
		strips = append(strips, over(b.Bands[c0].Kind, from, to, c0, c1))
		if left >= 0 {
			strips = append(strips, over(site.Pavement, c1+1, n-1, left, left))
		}
		strips[0].free[0], strips[len(strips)-1].free[1] = true, true
	}
	// cut where the bed's line has run a cell's length: every strip at the same sections
	mid := strips[len(strips)/2].way
	total := lengthAlong(mid)
	parts := max(1, int(math.Ceil(total/roadCellLong)))
	cuts := []int{0}
	run := 0.0
	for i := 1; i < len(mid); i++ {
		run += dist64(mid[i-1], mid[i])
		if i == len(mid)-1 || run >= total*float64(len(cuts))/float64(parts) {
			cuts = append(cuts, i)
		}
	}
	// and at a crossing's two lines: its carriageway between them a cell of its own kind
	for _, z := range b.Zebras {
		cuts = append(cuts, z.From, z.To)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	rows := make([][]*roadCell, len(strips))
	for g := range strips {
		rows[g] = r.cut(&strips[g], cuts)
		if strips[g].kind == site.Pavement {
			continue
		}
		for q, c := range rows[g] {
			if _, ok := b.Zebra(cuts[q+1]); ok && c != nil {
				c.b.cell.Kind = uint8(site.Crossing)
			}
		}
	}
	for g, row := range rows {
		var last *roadCell
		for q, c := range row {
			if c == nil {
				last = nil
				continue
			}
			if last != nil {
				r.link(last.b, c.b, c.ends[0])
			}
			last = c
			if g+1 < len(rows) && rows[g+1][q] != nil {
				r.link(c.b, rows[g+1][q].b, c.sides[1])
			}
			if b.Junction >= 0 {
				r.kerbed(c, b.Junction)
			}
		}
		// its first and last cells' outer ends meet what lies on along the road
		first := slices.IndexFunc(row, func(c *roadCell) bool { return c != nil })
		if first < 0 {
			continue
		}
		c := row[first]
		r.loose = append(r.loose, looseEnd{c, c.ends[0]})
		for q := len(row) - 1; q >= 0; q-- {
			if c := row[q]; c != nil {
				r.loose = append(r.loose, looseEnd{c, c.ends[1]})
				break
			}
		}
	}
}

// cut are a strip's cells between the sections cuts tell, nil where one covers next to nothing
func (r *roading) cut(st *roadStrip, cuts []int) []*roadCell {
	out := make([]*roadCell, 0, len(cuts)-1)
	for q := 1; q < len(cuts); q++ {
		k0, k1 := cuts[q-1], cuts[q]
		var ring []geom.Vec
		var zs []float32
		put := func(p geom.Vec, z float32) {
			if len(ring) == 0 || ring[len(ring)-1] != p {
				ring, zs = append(ring, p), append(zs, z)
			}
		}
		for k := k0; k <= k1; k++ {
			put(st.lo[k], st.zlo[k])
		}
		for k := k1; k >= k0; k-- {
			put(st.hi[k], st.zhi[k])
		}
		if len(ring) > 1 && ring[0] == ring[len(ring)-1] {
			ring, zs = ring[:len(ring)-1], zs[:len(zs)-1]
		}
		var way []geom.Vec
		for k := k0; k <= k1; k++ {
			if len(way) == 0 || way[len(way)-1] != st.way[k] {
				way = append(way, st.way[k])
			}
		}
		if len(ring) < 3 || len(way) < 2 {
			out = append(out, nil)
			continue
		}
		c := r.add(mapfile.Cell{Kind: uint8(st.kind), Stretch: st.stretch, Strip: st.band,
			Junction: st.junction, Piece: -1}, [][]geom.Vec{ring}, [][]float32{zs}, way,
			-1)
		if c != nil {
			c.ends = [2][]geom.Vec{{st.lo[k0], st.hi[k0]}, {st.lo[k1], st.hi[k1]}}
			c.sides = [2][]geom.Vec{slices.Clone(st.lo[k0 : k1+1]),
				slices.Clone(st.hi[k0 : k1+1])}
			c.free = st.free
		}
		out = append(out, c)
	}
	return out
}

// kerbed makes a corner's cell a neighbour of its junction's cells along its kerb, each by
// the stretch of the kerb it lies beside
func (r *roading) kerbed(c *roadCell, junction int) {
	kerb := c.sides[1]
	var of *roadCell
	var run []geom.Vec
	flush := func() {
		if of != nil && len(run) >= 2 {
			r.link(c.b, of.b, run)
		}
		of, run = nil, nil
	}
	for k := 1; k < len(kerb); k++ {
		a, b := kerb[k-1], kerb[k]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		m, nx, ny := mul(a.Add(b), 0.5), -d.Y/l*0.3, d.X/l*0.3
		var hub *roadCell
		for _, p := range []geom.Vec{m.Add(geom.NewVec(nx, ny)), m.Sub(geom.NewVec(nx, ny))} {
			if h := r.at(p, c); h != nil && h.hub == int32(junction) {
				hub = h
			}
		}
		if hub != of {
			flush()
			of = hub
			run = []geom.Vec{a}
		}
		run = append(run, b)
	}
	flush()
}

// hub cuts a junction's ground into cells, one by each arm and more round a roundabout's
// island
func (r *roading) hub(h *site.Hub) {
	r.pieced(&groundOf{junction: int32(h.Junction), kind: site.Middle, middle: h.Middle,
		lines: h.Lines, islands: h.Islands, height: h.Height})
}

// groundOf is a ground of a road's own to be cut into cells: a junction's between its arms, a
// square's or a car park's
type groundOf struct {
	junction int32
	kind     site.Kind
	middle   [][3]geom.Vec
	lines    [][2]geom.Vec
	islands  [][]geom.Vec
	seeds    []geom.Vec
	height   func(geom.Vec) float32
}

// plazaSeeds is how far apart the middles of a plaza's cells lie, metres
const plazaSeeds float32 = 32

// plaza makes a square's or a car park's cells, the q-th of them all: told as a junction's,
// numbered past the network's
func (r *roading) plaza(p *site.Plaza, q int) {
	junction := q
	if r.k.n != nil {
		junction += len(r.k.n.Junctions)
	}
	lo, hi := p.Outline[0], p.Outline[0]
	for _, v := range p.Outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	var seeds []geom.Vec
	ring := [][]geom.Vec{p.Outline}
	for x := lo.X + plazaSeeds/2; x < hi.X; x += plazaSeeds {
		for y := lo.Y + plazaSeeds/2; y < hi.Y; y += plazaSeeds {
			if at := geom.NewVec(x, y); inRings(ring, at) {
				seeds = append(seeds, at)
			}
		}
	}
	r.pieced(&groundOf{junction: int32(junction), kind: p.Kind, middle: p.Middle, seeds: seeds,
		height: p.Height})
}

// building is the one cell of the ground under a building: walled, a neighbour of none yet
func (r *roading) building(p *site.Plaza, q int, b *mapfile.Footprint) doorway {
	if h, ok := r.housedOf(b); ok {
		if c, sill, out := r.house(p, h); c != nil {
			d := doorway{c: c, sill: sill, out: out, ok: out != geom.Vec{}}
			if d.ok {
				d.porch = r.porch(p, q, h, sill, out)
			}
			return d
		}
	}
	c := r.add(mapfile.Cell{Kind: uint8(site.Building), Stretch: -1, Strip: -1, Junction: -1,
		Piece: int32(p.Building), Walled: true, Anchor: p.Outline[0]},
		[][]geom.Vec{slices.Clone(p.Outline)}, [][]float32{slices.Clone(p.Heights)}, nil, -1)
	if c != nil {
		c.walled = true
	}
	d := doorway{c: c}
	d.sill, d.out, d.ok = b.Sill()
	return d
}

// doorway is a building's cell its door opens out of, the door's sill from end to end and the
// way out across it, ok, it has one; and the porch laid before it, if any
type doorway struct {
	c     *roadCell
	sill  [2]geom.Vec
	out   geom.Vec
	ok    bool
	porch *roadCell
}

// door makes the cell a building's door opens out of and the cell before it neighbours across
// its sill: a road's, a footway's or a square's lying there, else the ground's own
func (r *roading) door(d doorway) {
	if d.c == nil || !d.ok {
		return
	}
	if d.porch != nil {
		r.link(d.c.b, d.porch.b, d.sill[:])
		r.surround(d.porch)
		return
	}
	before := mul(d.sill[0].Add(d.sill[1]), 0.5).Add(mul(d.out, roadBeside))
	if o := r.at(before, d.c); o != nil {
		r.link(d.c.b, o.b, d.sill[:])
	} else if g := r.under(before); g != nil {
		r.link(d.c.b, g, d.sill[:])
	}
}

// pieced cuts a ground into cells: its triangles by the nearest of its arms' ends and its
// seeds, each run of them sharing edges a cell, a neighbour of those it shares an edge with
func (r *roading) pieced(h *groundOf) {
	if len(h.middle) == 0 {
		return
	}
	type tri struct {
		at    [3]geom.Vec
		mid   geom.Vec
		seed  int
		piece int
	}
	tris := make([]tri, len(h.middle))
	for i, t := range h.middle {
		at := t
		if area2(at[:])*r.sign < 0 {
			at[1], at[2] = at[2], at[1]
		}
		tris[i] = tri{at: at, mid: mul(at[0].Add(at[1]).Add(at[2]), 1.0/3), piece: -1}
	}
	seeds := slices.Clone(h.seeds)
	for _, l := range h.lines {
		seeds = append(seeds, mul(l[0].Add(l[1]), 0.5))
	}
	if len(h.islands) > 0 {
		seeds = append(seeds, roundSpread(seeds, h.islands, func(way float64, o geom.Vec) geom.Vec {
			best, near := geom.Vec{}, math.Inf(1)
			for _, t := range tris {
				a := math.Atan2(float64(t.mid.Y-o.Y), float64(t.mid.X-o.X))
				if d := math.Abs(math.Remainder(a-way, 2*math.Pi)); d < near {
					best, near = t.mid, d
				}
			}
			return best
		})...)
	}
	if len(seeds) == 0 {
		seeds = append(seeds, tris[0].mid)
	}
	for i := range tris {
		near := math.Inf(1)
		for s, p := range seeds {
			if d := dist64(tris[i].mid, p); d < near {
				tris[i].seed, near = s, d
			}
		}
	}
	// the triangles by their edges, each edge told from its lesser end
	type edge [2]geom.Vec
	edgeOf := func(a, b geom.Vec) edge {
		if b.X < a.X || b.X == a.X && b.Y < a.Y {
			return edge{b, a}
		}
		return edge{a, b}
	}
	by := map[edge][]int{}
	for i, t := range tris {
		for q := range 3 {
			e := edgeOf(t.at[q], t.at[(q+1)%3])
			by[e] = append(by[e], i)
		}
	}
	pieces := 0
	for i := range tris {
		if tris[i].piece >= 0 {
			continue
		}
		tris[i].piece = pieces
		for stack := []int{i}; len(stack) > 0; {
			t := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for q := range 3 {
				for _, o := range by[edgeOf(tris[t].at[q], tris[t].at[(q+1)%3])] {
					if tris[o].piece < 0 && tris[o].seed == tris[t].seed {
						tris[o].piece = pieces
						stack = append(stack, o)
					}
				}
			}
		}
		pieces++
	}
	isle := map[geom.Vec]bool{}
	for _, is := range h.islands {
		for _, p := range is {
			isle[p] = true
		}
	}
	cells := make([]*roadCell, pieces)
	for p := range pieces {
		next := map[geom.Vec][]geom.Vec{}
		var rim [][2]geom.Vec
		var best geom.Vec
		var sum [2]float64
		var area float64
		for _, t := range tris {
			if t.piece != p {
				continue
			}
			a := math.Abs(area2(t.at[:]))
			sum[0], sum[1], area = sum[0]+float64(t.mid.X)*a, sum[1]+float64(t.mid.Y)*a, area+a
			for q := range 3 {
				u, v := t.at[q], t.at[(q+1)%3]
				inner, outer := false, true
				for _, o := range by[edgeOf(u, v)] {
					if tris[o].at != t.at {
						outer = false
						inner = inner || tris[o].piece == p
					}
				}
				if inner {
					continue
				}
				next[u] = append(next[u], v)
				if outer && !(isle[u] && isle[v]) {
					rim = append(rim, [2]geom.Vec{u, v})
				}
			}
		}
		if area == 0 {
			continue
		}
		centre := geom.NewVec(float32(sum[0]/area), float32(sum[1]/area))
		near := math.Inf(1)
		for _, t := range tris {
			if d := dist64(t.mid, centre); t.piece == p && d < near {
				best, near = t.mid, d
			}
		}
		var rings [][]geom.Vec
		var zs [][]float32
		for len(next) > 0 {
			// from the least of its corners: the same ring whichever way the map is walked
			var start geom.Vec
			first := true
			for u := range next {
				if first || u.X < start.X || u.X == start.X && u.Y < start.Y {
					start, first = u, false
				}
			}
			ring := []geom.Vec{start}
			for at := start; ; {
				to := next[at]
				if len(to) == 0 {
					delete(next, at)
					break
				}
				v := to[len(to)-1]
				if len(to) == 1 {
					delete(next, at)
				} else {
					next[at] = to[:len(to)-1]
				}
				if v == start {
					break
				}
				ring = append(ring, v)
				at = v
			}
			if len(ring) >= 3 {
				z := make([]float32, len(ring))
				for q, v := range ring {
					z[q] = h.height(v)
				}
				rings, zs = append(rings, ring), append(zs, z)
			}
		}
		if len(rings) == 0 {
			continue
		}
		// the outline first: the ring round the most ground
		big := 0
		for q := range rings {
			if math.Abs(area2(rings[q])) > math.Abs(area2(rings[big])) {
				big = q
			}
		}
		rings[0], rings[big] = rings[big], rings[0]
		zs[0], zs[big] = zs[big], zs[0]
		c := r.add(mapfile.Cell{Kind: uint8(h.kind), Stretch: -1, Strip: -1,
			Junction: h.junction, Piece: int32(p), Anchor: best}, rings, zs, nil,
			h.junction)
		if c == nil {
			continue
		}
		c.b.cell.Middle, c.b.cell.Anchor = best, best
		c.b.cell.Height = h.height(best)
		c.rim = rim
		cells[p] = c
	}
	// the cells sharing an edge, each pair by the two ends of what they share farthest apart
	shared := map[[2]int][]geom.Vec{}
	for e, ts := range by {
		if len(ts) != 2 || tris[ts[0]].piece == tris[ts[1]].piece {
			continue
		}
		a, b := tris[ts[0]].piece, tris[ts[1]].piece
		key := [2]int{min(a, b), max(a, b)}
		shared[key] = append(shared[key], e[0], e[1])
	}
	keys := make([][2]int, 0, len(shared))
	for key := range shared {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b [2]int) int { return slices.Compare(a[:], b[:]) })
	for _, key := range keys {
		a, b := cells[key[0]], cells[key[1]]
		if a == nil || b == nil {
			continue
		}
		pts := shared[key]
		u, v, far := pts[0], pts[1], 0.0
		for _, p := range pts {
			for _, q := range pts {
				if d := dist64(p, q); d > far {
					u, v, far = p, q, d
				}
			}
		}
		r.link(a.b, b.b, []geom.Vec{u, v})
	}
	// each arm's end line an end of the cell it lies along
	for _, l := range h.lines {
		for _, i := range by[edgeOf(l[0], l[1])] {
			if c := cells[tris[i].piece]; c != nil {
				r.loose = append(r.loose, looseEnd{c, []geom.Vec{l[0], l[1]}})
			}
		}
	}
}

// roundSpread are places round a roundabout's island between its arms wherever two stand further
// apart round it than a cell reaches, each found the way at tells from the island's middle
func roundSpread(arms []geom.Vec, islands [][]geom.Vec, at func(float64, geom.Vec) geom.Vec,
) []geom.Vec {
	big := 0
	for i := range islands {
		if math.Abs(area2(islands[i])) > math.Abs(area2(islands[big])) {
			big = i
		}
	}
	var o geom.Vec
	for _, p := range islands[big] {
		o = o.Add(mul(p, 1/float32(len(islands[big]))))
	}
	ways := make([]float64, len(arms))
	for i, p := range arms {
		ways[i] = math.Atan2(float64(p.Y-o.Y), float64(p.X-o.X))
	}
	slices.Sort(ways)
	if len(ways) == 0 {
		ways = []float64{0}
	}
	var out []geom.Vec
	for i, a := range ways {
		gap := ways[(i+1)%len(ways)] - a
		if gap <= 0 {
			gap += 2 * math.Pi
		}
		parts := int(math.Ceil(gap / roadSpread))
		for q := 1; q < parts; q++ {
			out = append(out, at(a+gap*float64(q)/float64(parts), o))
		}
	}
	return out
}

// meet makes neighbours of the cells whose ends meet: two ends whose middles lie together;
// an end no other meets opens onto the ground's own cell past it, as a road's end and a
// bridge's head do
func (r *roading) meet() {
	mid := func(e looseEnd) geom.Vec { return mul(e.run[0].Add(e.run[len(e.run)-1]), 0.5) }
	met := make([]bool, len(r.loose))
	for i, a := range r.loose {
		best, near := -1, roadEndsNear
		for j, b := range r.loose {
			if b.c == a.c || j == i {
				continue
			}
			if d := dist64(mid(a), mid(b)); d < near {
				best, near = j, d
			}
		}
		if best < 0 {
			continue
		}
		met[i], met[best] = true, true
		// the narrower end is the stretch the two share
		b := r.loose[best]
		run := a.run
		if lengthAlong(b.run) < lengthAlong(a.run) {
			run = b.run
		}
		r.link(a.c.b, b.c.b, run)
	}
	for i, e := range r.loose {
		if met[i] {
			continue
		}
		m := mid(e)
		on := m.Sub(e.c.b.cell.Middle)
		l := f32.Hypot(on.X, on.Y)
		if l == 0 {
			continue
		}
		p := m.Add(mul(on, roadBeside/l))
		// a footway's end stands on the edge of what it meets, no end of that
		if o := r.at(p, e.c); o != nil {
			r.link(e.c.b, o.b, e.run)
			continue
		}
		if g := r.under(p); g != nil {
			r.beside = append(r.beside, r.openEnd(e.c.b, g, e.run, mul(on, 1/l))...)
		}
	}
}

// openEnd is what of a road's end along run, out the way past it, meets the ground beside it
// with no building standing across: the end whole where none does
func (r *roading) openEnd(road, ground *baked, run []geom.Vec, out geom.Vec) []grounded {
	var open []grounded
	cut := false
	for k := 1; k < len(run); k++ {
		a, b := run[k-1], run[k]
		d := b.Sub(a)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			continue
		}
		// square to the piece, past the end
		across := geom.NewVec(d.Y/l, -d.X/l)
		if across.X*out.X+across.Y*out.Y < 0 {
			across = mul(across, -1)
		}
		runs, built := r.open(a, b, across)
		cut = cut || built
		for _, o := range runs {
			open = append(open, grounded{road, ground, o, true})
		}
	}
	if !cut {
		return []grounded{{road, ground, run, false}}
	}
	return open
}

// grounds makes the roads' cells neighbours of the ground's own found beside them: a road's
// cell of each of the ground's once, by the stretch of its side first found beside it; where
// one of the ground's has room for fewer than were found, of those spread evenly among them,
// so a road is left and come onto all along it
func (r *roading) grounds() {
	type pair struct{ road, ground *baked }
	at := map[pair]int{}
	var all []grounded
	by := map[*baked][]int{}
	var order []*baked
	for _, g := range r.beside {
		if i, ok := at[pair{g.road, g.ground}]; ok {
			// the stretch on along the same side: the other side's is another way round
			if last := all[i].run[len(all[i].run)-1]; dist64(last, g.run[0]) < 0.01 {
				all[i].run = append(all[i].run, g.run...)
				all[i].cut = all[i].cut || g.cut
			} else if narrow(all[i]) {
				// past a building, the next open stretch where the one before lets nobody by
				all[i].run, all[i].cut = slices.Clone(g.run), g.cut
			}
			continue
		}
		at[pair{g.road, g.ground}] = len(all)
		if len(by[g.ground]) == 0 {
			order = append(order, g.ground)
		}
		by[g.ground] = append(by[g.ground], len(all))
		all = append(all, grounded{g.road, g.ground, slices.Clone(g.run), g.cut})
	}
	for _, ground := range order {
		found := by[ground]
		room := roadNears - len(ground.cell.Neighbours)
		for q := range min(room, len(found)) {
			g := all[found[q]]
			if len(found) > room {
				g = all[found[q*len(found)/room]]
			}
			if !narrow(g) {
				r.link(g.road, g.ground, inset(g.run))
			}
		}
		r.full += max(len(found)-room, 0)
	}
}

// narrow reports whether what buildings leave of a stretch of a road's edge is too short for a
// walker to cross it
func narrow(g grounded) bool { return g.cut && lengthAlong(g.run) < roadOpenLeast }

// inset is the stretch of a run of a road's edge meeting the ground its link crosses: within
// its ends by roadInset, or its middle half on a short one, so a walker grazing the edge on its
// way to the crossing grazes it where the bank is low
func inset(run []geom.Vec) []geom.Vec {
	long := lengthAlong(run)
	in := math.Min(float64(roadInset), long/4)
	return []geom.Vec{placeAlong(run, in), placeAlong(run, long-in)}
}

// past makes each cell a neighbour of what lies past its free sides: another road's cell or
// the ground's own, by the third of the side a place past it lies beside
func (r *roading) past() {
	for _, c := range r.cells {
		if c.hub >= 0 {
			r.rimmed(c)
			continue
		}
		for s, free := range c.free {
			if !free || len(c.sides[s]) < 2 {
				continue
			}
			side := c.sides[s]
			long := lengthAlong(side)
			if long == 0 {
				continue
			}
			pieces := max(1, int(math.Ceil(long/float64(roadPiece))))
			for q := range pieces {
				a := placeAlong(side, long*float64(q)/float64(pieces))
				b := placeAlong(side, long*float64(q+1)/float64(pieces))
				r.pastEdge(c, a, b)
			}
		}
	}
}

// rimmed makes a junction's cell a neighbour of what lies past its rim, a place every few
// metres of it
func (r *roading) rimmed(c *roadCell) {
	run := float32(roadCellLong)
	for _, e := range c.rim {
		d := e[1].Sub(e[0])
		run += f32.Hypot(d.X, d.Y)
		if run < 4 {
			continue
		}
		run = 0
		r.pastEdge(c, e[0], e[1])
	}
}

// pastEdge makes a cell a neighbour of the road's cell past the stretch of its edge from a to
// b, or keeps the ground's own found there
func (r *roading) pastEdge(c *roadCell, a, b geom.Vec) {
	d := b.Sub(a)
	l := f32.Hypot(d.X, d.Y)
	if l == 0 {
		return
	}
	m := mul(a.Add(b), 0.5)
	out := geom.NewVec(-d.Y/l, d.X/l)
	if inRings(c.rings, m.Add(mul(out, 0.2))) {
		out = mul(out, -1)
	}
	p := m.Add(mul(out, roadBeside))
	if o := r.at(p, c); o != nil {
		r.link(c.b, o.b, []geom.Vec{a, b})
		return
	}
	if g := r.under(p); g != nil && r.meets(c, a, b) {
		runs, cut := r.open(a, b, out)
		for _, run := range runs {
			r.beside = append(r.beside, grounded{c.b, g, run, cut})
		}
	}
}

// open are the stretches of the edge from a to b, out the way off it, no building stands
// across, and whether one does anywhere along it
func (r *roading) open(a, b, out geom.Vec) (runs [][]geom.Vec, cut bool) {
	d := b.Sub(a)
	steps := max(1, int(f32.Ceil(f32.Hypot(d.X, d.Y)/roadOpenStep)))
	at := func(k int) geom.Vec { return a.Add(mul(d, float32(k)/float32(steps))) }
	end := func(from, to int) {
		if to > from {
			runs = append(runs, []geom.Vec{at(from), at(to)})
		}
	}
	from := 0
	for k := 0; k <= steps; k++ {
		p := at(k)
		if r.builtAt(p.Add(mul(out, -roadOpenFront))) ||
			r.builtAt(p.Add(mul(out, roadOpenFront))) || r.builtAt(p.Add(mul(out, roadBeside))) {
			cut = true
			end(from, k-1)
			from = k + 1
		}
	}
	if !cut {
		return [][]geom.Vec{{a, b}}, false
	}
	end(from, steps)
	return runs, true
}

// builtAt reports whether a place lies within a building's outline
func (r *roading) builtAt(p geom.Vec) bool {
	for _, outline := range r.built[squareAt(p)] {
		if inRings([][]geom.Vec{outline}, p) {
			return true
		}
	}
	return false
}

// meets reports whether a road's cell meets the ground along the stretch of its edge from a to
// b: no bank higher than roadLeave stands between them anywhere along it
func (r *roading) meets(c *roadCell, a, b geom.Vec) bool {
	d := b.Sub(a)
	steps := max(1, int(f32.Ceil(f32.Hypot(d.X, d.Y))))
	for k := range steps + 1 {
		p := a.Add(mul(d, float32(k)/float32(steps)))
		if f32.Abs(r.relief(p)-edgeHeight(&c.b.cell, p)) > roadLeave {
			return false
		}
	}
	return true
}
