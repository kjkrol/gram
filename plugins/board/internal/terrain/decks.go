package terrain

import (
	"math/bits"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
)

// Deck is a floor over a point: the cell it is built on, what is built there, and that cell's
// middle seen from the middle of the cell asked about. Where Told, the floor is a storey of a
// map's own cells: Top is its height at the point and Near how far the point lies off its way.
type Deck struct {
	Cell  cell.ID
	Built cell.Built
	Off   geom.Vec
	Told  bool
	Top   float32
	Near  float32
}

// RailHalf is half how thick a railing along a band is on a grid of cells span wide.
func RailHalf(span float32) float32 { return span / 32 }

func levelOf(f cell.Floor) cell.Level { return f.Level() }

// band reports whether f runs as a band
func band(f cell.Floor) bool { return f.Allows != 0 && f.Width > 0 && f.Links != 0 }

// banded reports whether b's first storey runs as a band: a bridge, with its railings
func banded(b *cell.Built) bool { return b != nil && band(b.Floor) }

// anyBand reports whether a storey of b runs as a band
func anyBand(b *cell.Built) bool {
	return b != nil && (band(b.Floor) || band(b.More[0]) || band(b.More[1]))
}

// of is b as its storey k alone builds it: the floor as the first, the wall, and the railing of
// the first storey
func of(b *cell.Built, k uint8) cell.Built {
	if k == 0 {
		return cell.Built{Floor: b.Floor, Wall: b.Wall, Rail: b.Rail}
	}
	return cell.Built{Floor: *b.Storey(k), Wall: b.Wall}
}

// through: the band runs on out the opposite way; else it begins in the cell's middle, a head.
// A band runs along a lattice's directions alone.
func (t *Cells) run(f cell.Floor) (d int, through, ok bool) {
	if t.lattice == nil {
		return 0, false, false
	}
	// a lattice's directions under its doors: a band whose links lead past them is a porch's
	if bits.Len32(uint32(f.Links)) > t.lattice.Directions() {
		return 0, false, false
	}
	d = bits.TrailingZeros32(uint32(f.Links))
	switch bits.OnesCount32(uint32(f.Links)) {
	case 1:
		return d, false, true
	case 2:
		return d, true, f.Links.Has(t.lattice.Opposite(d))
	}
	return 0, false, false
}

// q is seen from the middle of c; over a map's own cells a band runs from as far behind the
// middle as it is half wide towards each neighbour its links name, half way to its middle: its
// head the square of its width
func (t *Cells) inBand(c cell.ID, f cell.Floor, q geom.Vec) bool {
	half := f.Width / 2
	if t.hung(c) {
		// a porch's band before a door hung on a lattice runs out to the edges it shares
		m := t.grid.CellCenter(c)
		for i := range t.grid.Degree(c) {
			if !f.Links.Has(i) {
				continue
			}
			// on past the edge's middle by as far as it is half wide: a line from the middle
			// meets the edge aslant, and the room beyond is its own cell
			a, b := t.grid.Portal(c, i)
			edge := geom.NewVec((a.X+b.X)/2-m.X, (a.Y+b.Y)/2-m.Y)
			l := f32.Hypot(edge.X, edge.Y)
			if l == 0 {
				continue
			}
			k := 2 * (l + half) / l
			if inStrip(geom.NewVec(k*edge.X, k*edge.Y), q, half+bandSlack) {
				return true
			}
		}
		return false
	}
	if t.lattice == nil {
		if t.mapped == nil {
			return false
		}
		for i := range t.grid.Degree(c) {
			if f.Links.Has(i) && inStrip(t.grid.StepOf(c, i), q, half+bandSlack) {
				return true
			}
		}
		return false
	}
	if q.X*q.X+q.Y*q.Y <= half*half {
		return true
	}
	for i := range t.lattice.Directions() {
		if !f.Links.Has(i) {
			continue
		}
		s := t.lattice.Step(i)
		l := f32.Hypot(s.X, s.Y)
		ux, uy := s.X/l, s.Y/l
		along := q.X*ux + q.Y*uy
		if along >= 0 && along <= l/2 && f32.Abs(q.Y*ux-q.X*uy) <= half {
			return true
		}
	}
	return false
}

// bandSlack is how far past its edges a band of a map's own cells reaches, world units: its middle
// and its neighbours' lie as the map has them, not square to the flight of steps ending on its
// edge, which meets it so
const bandSlack = 0.05

// inStrip reports whether q lies within half either side of the way s from the middle, from half
// behind it out to half of it
func inStrip(s, q geom.Vec, half float32) bool {
	l := f32.Hypot(s.X, s.Y)
	if l == 0 {
		return false
	}
	ux, uy := s.X/l, s.Y/l
	along := q.X*ux + q.Y*uy
	return along >= -half && along <= l/2 && f32.Abs(q.Y*ux-q.X*uy) <= half
}

// BandArea is how much of r the band f runs as covers, the middle of its cell at m. The round of
// its middle is left out: a head's tile takes whoever comes onto the bridge.
func (rd *Read) BandArea(f cell.Floor, m geom.Vec, r geom.AABB) float32 {
	t := rd.t
	var area float32
	if t.lattice == nil {
		return 0
	}
	for i := range t.lattice.Directions() {
		if !f.Links.Has(i) {
			continue
		}
		s := t.lattice.Step(i)
		l := f32.Hypot(s.X, s.Y)
		area += stripArea(r, m, geom.NewVec(s.X/l, s.Y/l), l/2, f.Width/2)
	}
	return area
}

func stripArea(r geom.AABB, o, u geom.Vec, long, half float32) float32 {
	var in, out [8]geom.Vec
	in[0] = geom.NewVec(r.TopLeft.X-o.X, r.TopLeft.Y-o.Y)
	in[1] = geom.NewVec(r.BottomRight.X-o.X, r.TopLeft.Y-o.Y)
	in[2] = geom.NewVec(r.BottomRight.X-o.X, r.BottomRight.Y-o.Y)
	in[3] = geom.NewVec(r.TopLeft.X-o.X, r.BottomRight.Y-o.Y)
	n := 4
	for _, h := range [4]struct{ x, y, d float32 }{
		{-u.X, -u.Y, 0},
		{u.X, u.Y, long},
		{-u.Y, u.X, half},
		{u.Y, -u.X, half},
	} {
		k := 0
		for i := range n {
			p, q := in[i], in[(i+1)%n]
			dp, dq := p.X*h.x+p.Y*h.y-h.d, q.X*h.x+q.Y*h.y-h.d
			if dp <= 0 {
				out[k] = p
				k++
			}
			if dp < 0 && dq > 0 || dp > 0 && dq < 0 {
				t := dp / (dp - dq)
				out[k] = geom.NewVec(p.X+(q.X-p.X)*t, p.Y+(q.Y-p.Y)*t)
				k++
			}
		}
		in, n = out, k
		if n < 3 {
			return 0
		}
	}
	var twice float32
	for i := range n {
		p, q := in[i], in[(i+1)%n]
		twice += p.X*q.Y - q.X*p.Y
	}
	return f32.Abs(twice) / 2
}

// DecksOver calls visit with the floors over p in c, till it returns false: c's own — the whole
// cell, or a band p lies on — then those of the neighbours whose bands reach into c over p.
func (r *Read) DecksOver(c cell.ID, p geom.Vec, visit func(Deck) bool) {
	t := r.t
	if t.built == 0 || r.store == nil {
		return
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return
	}
	q := t.local(c, p)
	if b := r.store.builtOf(i); b != nil {
		for k := range uint8(cell.Storeys) {
			f := *b.Storey(k)
			if f.Allows != 0 && (!band(f) || t.inBand(c, f, q)) && !t.told(c, k) &&
				!visit(Deck{Cell: c, Built: of(b, k)}) {
				return
			}
		}
	}
	if t.mapped != nil && !r.storeysOn(p, visit) {
		return
	}
	if t.bands == 0 || !t.reached[i] {
		return
	}
	for j := range t.grid.Degree(c) {
		m, ok := t.grid.Toward(c, j)
		if !ok {
			continue
		}
		mi, _ := t.Ordinal(m)
		b := r.store.builtOf(mi)
		if !anyBand(b) {
			continue
		}
		off := t.grid.StepOf(c, j)
		for k := range uint8(cell.Storeys) {
			f := *b.Storey(k)
			if band(f) && t.inBand(m, f, geom.NewVec(q.X-off.X, q.Y-off.Y)) &&
				!visit(Deck{Cell: m, Built: of(b, k), Off: off}) {
				return
			}
		}
	}
}

// Bands appends to dst the decks running as bands on c and on its neighbours reaching into it.
func (r *Read) Bands(c cell.ID, dst []Deck) []Deck {
	t := r.t
	if t.bands == 0 || r.store == nil {
		return dst
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return dst
	}
	dst = bandsOf(r.store.builtOf(i), c, geom.Vec{}, dst)
	if !t.reached[i] {
		return dst
	}
	for j := range t.grid.Degree(c) {
		if m, ok := t.grid.Toward(c, j); ok {
			mi, _ := t.Ordinal(m)
			dst = bandsOf(r.store.builtOf(mi), m, t.grid.StepOf(c, j), dst)
		}
	}
	return dst
}

func bandsOf(b *cell.Built, c cell.ID, off geom.Vec, dst []Deck) []Deck {
	if b == nil {
		return dst
	}
	for k := range uint8(cell.Storeys) {
		if band(*b.Storey(k)) {
			dst = append(dst, Deck{Cell: c, Built: of(b, k), Off: off})
		}
	}
	return dst
}

// Ends are where a band deck on c, its middle at off, starts and ends along its axis, and whether
// each end stands free, no band running through carrying it on. It is false for a band that turns
// or forks.
func (r *Read) Ends(c cell.ID, f cell.Floor, off geom.Vec) (a, b geom.Vec, freeA, freeB, ok bool) {
	t := r.t
	d, through, ok := t.run(f)
	if !ok {
		return a, b, false, false, false
	}
	sd := t.lattice.Step(d)
	b = geom.NewVec(off.X+sd.X/2, off.Y+sd.Y/2)
	if !through {
		return off, b, true, !r.carried(c, d, f.Storey), true
	}
	o := t.lattice.Opposite(d)
	so := t.lattice.Step(o)
	a = geom.NewVec(off.X+so.X/2, off.Y+so.Y/2)
	return a, b, !r.carried(c, o, f.Storey), !r.carried(c, d, f.Storey), true
}

// Storeyed reports whether a floor gives any cell a level beside its ground.
func (r *Read) Storeyed() bool { return r.t.storeyed > 0 }

// Rooms reports whether a floor has a room over it on any cell.
func (r *Read) Rooms() bool { return r.t.rooms > 0 }

// Dug reports whether a room is dug under the ground of any cell.
func (r *Read) Dug() bool { return r.t.dug > 0 }

// Housed reports whether a room stands on the ground of any cell.
func (r *Read) Housed() bool { return r.t.housed > 0 }

// NearDeck reports whether a Floor lies over any of c: its own, or a neighbour's band reaching into
// it.
func (r *Read) NearDeck(c cell.ID) bool {
	t := r.t
	if t.built == 0 || r.store == nil {
		return false
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return false
	}
	if b := r.store.builtOf(i); b != nil &&
		b.Floor.Allows|b.More[0].Allows|b.More[1].Allows != 0 {
		return true
	}
	return t.bands > 0 && t.reached[i]
}

// fencedBy reports whether a railing keeping d off on level stands across the step from the
// origin to s: one on c's deck or on a neighbour's reaching into c, seen from c's middle at at
func (r *Read) fencedBy(c cell.ID, at, s geom.Vec, d cell.Domain, level cell.Level) bool {
	t := r.t
	i, ok := t.Ordinal(c)
	if !ok {
		return false
	}
	if r.railCrosses(c, r.store.builtOf(i), at, s, d, level) {
		return true
	}
	if !t.reached[i] {
		return false
	}
	for j := range t.grid.Degree(c) {
		if m, ok := t.grid.Toward(c, j); ok {
			mi, _ := t.Ordinal(m)
			off := t.grid.StepOf(c, j)
			if r.railCrosses(m, r.store.builtOf(mi), geom.NewVec(at.X+off.X, at.Y+off.Y), s, d,
				level) {
				return true
			}
		}
	}
	return false
}

// a head carries no railing, so whoever comes onto it comes from any side
func (r *Read) railCrosses(c cell.ID, b *cell.Built, off, s geom.Vec, d cell.Domain,
	level cell.Level) bool {
	if !banded(b) || b.Rail.Keeps&d == 0 || levelOf(b.Floor) != level {
		return false
	}
	a, e, _, _, ok := r.Ends(c, b.Floor, off)
	if _, through, _ := r.t.run(b.Floor); !ok || !through {
		return false
	}
	l := f32.Hypot(e.X-a.X, e.Y-a.Y)
	half := b.Floor.Width / 2
	nx, ny := -(e.Y-a.Y)/l*half, (e.X-a.X)/l*half
	for _, side := range [2]float32{-1, 1} {
		ra := geom.NewVec(a.X+side*nx, a.Y+side*ny)
		rb := geom.NewVec(e.X+side*nx, e.Y+side*ny)
		if crosses(geom.Vec{}, s, ra, rb) {
			return true
		}
	}
	return false
}

func (r *Read) carried(c cell.ID, i int, storey uint8) bool {
	t := r.t
	n, ok := t.grid.Toward(c, i)
	if !ok {
		return false
	}
	ni, _ := t.Ordinal(n)
	b := r.store.builtOf(ni)
	if b == nil {
		return false
	}
	f := *b.Storey(storey)
	if !band(f) || !f.Links.Has(t.grid.Back(c, i)) {
		return false
	}
	_, through, _ := t.run(f)
	return through
}

// Fenced reports whether a railing keeping d off stands across the step from from to its neighbour
// to on level: one on a raised deck for a step on its level, one lying on the ground for the
// ground's.
func (r *Read) Fenced(from, to cell.ID, d cell.Domain, level cell.Level) bool {
	t := r.t
	if t.railed == 0 || r.store == nil {
		return false
	}
	way, ok := grid.Way(t.grid, from, to)
	if !ok {
		return false
	}
	s := t.grid.StepOf(from, way)
	return r.fencedBy(from, geom.Vec{}, s, d, level) || r.fencedBy(to, s, s, d, level)
}

// Railed reports whether a railing keeping d off runs along c's own band on level; a head
// carries none.
func (r *Read) Railed(c cell.ID, d cell.Domain, level cell.Level) bool {
	t := r.t
	if t.railed == 0 || r.store == nil {
		return false
	}
	i, ok := t.Ordinal(c)
	if !ok {
		return false
	}
	b := r.store.builtOf(i)
	if !banded(b) || b.Rail.Keeps&d == 0 || levelOf(b.Floor) != level {
		return false
	}
	_, through, ok := t.run(b.Floor)
	return ok && through
}

// an end of the railing counts: where two railings join, each ends on the step
func crosses(p, q, a, b geom.Vec) bool {
	side := func(o, e, x geom.Vec) float32 { return (e.X-o.X)*(x.Y-o.Y) - (e.Y-o.Y)*(x.X-o.X) }
	return side(p, q, a)*side(p, q, b) <= 0 && side(a, b, p)*side(a, b, q) < 0
}

// p may lie in c anywhere round a wrapping square grid
func (t *Cells) local(c cell.ID, p geom.Vec) geom.Vec {
	if sq, ok := grids.SquareOf(t.grid); ok {
		size := float32(sq.CellSize)
		x, y := f32.Floor(p.X/size), f32.Floor(p.Y/size)
		if in, ok := sq.Fold(int64(x), int64(y)); ok && in == c {
			return geom.NewVec(p.X-(x+0.5)*size, p.Y-(y+0.5)*size)
		}
	}
	m := t.grid.CellCenter(c)
	return geom.NewVec(p.X-m.X, p.Y-m.Y)
}

// Lane is how wide a body may be across the step from from to its neighbour to in d where a band
// runs along it: the narrower of the two less its railings keeping d off, +Inf where no band
// narrows the step. A raised band counts on its level, one lying on the ground on the ground's.
func (r *Read) Lane(from, to cell.ID, d cell.Domain, level cell.Level) float32 {
	t := r.t
	lane := f32.Inf(1)
	if t.bands == 0 || r.store == nil {
		return lane
	}
	for _, step := range [2][2]cell.ID{{from, to}, {to, from}} {
		b := r.builtIn(step[0])
		f := b.On(level)
		if !band(f) || f.Allows&d == 0 || !r.LeadsOutOn(step[0], step[1], level) {
			continue
		}
		w := f.Width
		if f.Storey == 0 && b.Rail.Keeps&d != 0 {
			w -= 2 * RailHalf(t.grid.CellSpan())
		}
		lane = min(lane, w)
	}
	return lane
}

// LeadsOut reports whether c's deck, the floor of its first storey, runs out towards its
// neighbour n: a band along its link to n, a whole floor across any edge, and through a corner
// only along a link.
func (r *Read) LeadsOut(c, n cell.ID) bool {
	return r.reaches(r.builtIn(c).Floor, c, n)
}

// LeadsOutOn is LeadsOut of the floor making c's level.
func (r *Read) LeadsOutOn(c, n cell.ID, level cell.Level) bool {
	return r.reaches(r.builtIn(c).On(level), c, n)
}

// a room of whole cells reaches on along its links into its storey, out of it by its door alone
func (r *Read) reaches(f cell.Floor, c, n cell.ID) bool {
	t := r.t
	if f.Allows == 0 {
		return false
	}
	for i := range t.grid.Degree(c) {
		if m, ok := t.grid.Toward(c, i); ok && m == n {
			switch {
			case f.Room() && f.Width == 0:
				return f.Links.Has(i) &&
					(f.Door.Width > 0 || r.builtIn(n).Storey(f.Storey).Allows != 0)
			case band(f) || t.lattice != nil && !t.hung(c) && t.lattice.Corner(i):
				return f.Links.Has(i)
			}
			return true
		}
	}
	return false
}

func (t *Cells) decked(sites []site) {
	t.bands, t.narrowest, t.thinnest, t.storeyed = 0, 0, 0, 0
	t.rooms, t.dug, t.housed = 0, 0, 0
	for _, s := range sites {
		for k := range uint8(cell.Storeys) {
			f := *s.built.Storey(k)
			if f.Room() {
				t.rooms++
			}
			if f.Dug() {
				t.dug++
			}
			if f.Room() && f.Standing {
				t.housed++
			}
			if f.Level() != cell.OnGround {
				t.storeyed++
			}
			t.deck(s.cell, f)
		}
	}
}

// deck counts the band f on c, marking the cells its slantwise links reach into
func (t *Cells) deck(c cell.ID, f cell.Floor) {
	if !band(f) {
		return
	}
	if t.bands == 0 {
		if len(t.reached) != t.grid.CellCount() {
			t.reached = make([]bool, t.grid.CellCount())
		}
		clear(t.reached)
	}
	t.bands++
	if t.narrowest == 0 || f.Width < t.narrowest {
		t.narrowest = f.Width
	}
	if f.Height > 0 && f.Thickness > 0 && (t.thinnest == 0 || f.Thickness < t.thinnest) {
		t.thinnest = f.Thickness
	}
	if t.lattice == nil || t.hung(c) {
		return
	}
	for i := range t.lattice.Directions() {
		fa, fb, corner := t.lattice.Flanks(i)
		if !corner || !f.Links.Has(i) {
			continue
		}
		for _, flank := range [2]int{fa, fb} {
			if n, ok := t.grid.Toward(c, flank); ok {
				if ni, ok := t.Ordinal(n); ok {
					t.reached[ni] = true
				}
			}
		}
	}
}

// told reports whether c's storey k is a storey of a map's own cells, whose place its ways tell
func (t *Cells) told(c cell.ID, k uint8) bool {
	if t.mapped == nil {
		return false
	}
	_, ok := t.mapped.StoreyTop(c, k+1)
	return ok
}

// storeysOn calls visit with the floors of the map's storeys p lies on, built on their cells,
// till it returns false; false where it did
func (r *Read) storeysOn(p geom.Vec, visit func(Deck) bool) bool {
	if r.finding == nil {
		r.finding = r.find
	}
	r.found = r.found[:0]
	r.t.mapped.StoreysOn(p, r.finding)
	for _, s := range r.found {
		i, ok := r.t.Ordinal(s.c)
		if !ok {
			continue
		}
		b := r.store.builtOf(i)
		if b == nil || b.Storey(s.level-1).Allows == 0 {
			continue
		}
		d := Deck{Cell: s.c, Built: of(b, s.level-1), Told: true, Top: s.height, Near: s.off}
		if !visit(d) {
			return false
		}
	}
	return true
}

func (r *Read) find(c cell.ID, level uint8, height, off float32) bool {
	r.found = append(r.found, toldStorey{c, level, height, off})
	return true
}
