package board

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// a level of a cell asked where one stands on it, and the answer
type standAt struct {
	c cell.ID
	l cell.Level
}

type stand struct {
	at   geom.Vec
	told bool
}

// Stand is where whoever goes to the room making c's level l stands on its floor: told where
// a flight of steps of c lands on that level or climbs from it over c's middle, the place of the
// floor farthest from both its walls and the flights' bands, the middle of its widest open part;
// false where c's middle is clear of them.
func (r *BoardRead) Stand(c cell.ID, l cell.Level) (geom.Vec, bool) {
	if l < cell.OnDeck || !r.cells.Flights() || r.cells.Flight(c, uint8(l-cell.OnDeck)) == nil &&
		!r.climbsFrom(c, l) {
		return geom.Vec{}, false
	}
	r.fresh()
	k := standAt{c, l}
	if s, ok := r.stands[k]; ok {
		return s.at, s.told
	}
	at, told := r.standOn(c, l)
	r.stands[k] = stand{at, told}
	return at, told
}

// fresh lets go of the places worked out before the cells last changed
func (r *BoardRead) fresh() {
	if v := r.cells.Version(); r.stands == nil || r.standsFor != v {
		r.stands, r.reaches, r.standsFor = map[standAt]stand{}, map[reachAt]reach{}, v
	}
}

// a level of a cell asked what of it whoever reaches by from its middle comes to, and the answer:
// which places sampled step apart from lo, nx a row, the level's ways lead to; none where it
// tells nothing
type reachAt struct {
	c  cell.ID
	l  cell.Level
	by float32
}

type reach struct {
	seen   []bool
	lo     geom.Vec
	step   float32
	nx, ny int
}

// LeadsIn reports whether whoever reaches by from its middle comes to p on c's level l from the
// ways into it, round the bands of the flights of steps on it. It is true where the level tells
// nothing of it: no flight lands on it or climbs from it, or it leads out by no way.
func (r *BoardRead) LeadsIn(c cell.ID, l cell.Level, p geom.Vec, by float32) bool {
	if l < cell.OnDeck || !r.cells.Flights() || r.cells.Flight(c, uint8(l-cell.OnDeck)) == nil &&
		!r.climbsFrom(c, l) {
		return true
	}
	r.fresh()
	k := reachAt{c, l, by}
	m, ok := r.reaches[k]
	if !ok {
		m = r.reachOn(c, l, by)
		r.reaches[k] = m
	}
	if m.seen == nil {
		return true
	}
	i, j := int((p.X-m.lo.X)/m.step), int((p.Y-m.lo.Y)/m.step)
	if p.X < m.lo.X || p.Y < m.lo.Y || i >= m.nx || j >= m.ny {
		return false
	}
	return m.seen[j*m.nx+i]
}

// reachOn is LeadsIn worked out for the whole of c's level l
func (r *BoardRead) reachOn(c cell.ID, l cell.Level, by float32) reach {
	f := r.built(c).On(l)
	clears, nx, ny, lo, step, ok := r.sampled(c, l)
	if !ok || !f.Room() {
		return reach{}
	}
	// a flight landing on it is a way onto it too, by its head
	var heads []geom.Vec
	if st := r.cells.Flight(c, uint8(l-cell.OnDeck)); st != nil {
		heads = append(heads, r.CellCenter(c).Add(st.Line[st.Points-1]))
	}
	return reach{seen: r.reached(c, f, clears, nx, ny, lo, step, by, true, heads...), lo: lo,
		step: step, nx: nx, ny: ny}
}

// OffFlights reports whether p lies by off the bands of the flights of steps of c landing on its
// level l or climbing from it at the least: where whoever is by across may stand on that level.
func (r *BoardRead) OffFlights(c cell.ID, l cell.Level, p geom.Vec, by float32) bool {
	if l < cell.OnDeck || !r.cells.Flights() {
		return true
	}
	b := r.built(c)
	q := p.Sub(r.CellCenter(c))
	for s := range uint8(cell.Storeys) {
		st := r.cells.Flight(c, s)
		if st == nil || cell.OnDeck+cell.Level(s) != l && b.Below(s) != l {
			continue
		}
		if offBand(st, q) < by {
			return false
		}
	}
	return true
}

// Bands calls each with the corners of the band of every flight of steps of c landing on its
// level l or climbing from it, where l is a room's floor: what a walk across the room goes round,
// a flight being stepped onto by its ends alone.
func (r *BoardRead) Bands(c cell.ID, l cell.Level, each func(corners []geom.Vec)) {
	if l < cell.OnDeck || !r.cells.Flights() {
		return
	}
	b := r.built(c)
	if f := b.On(l); !f.Room() || f.Width != 0 {
		return
	}
	m := r.CellCenter(c)
	var corners [4 * (cell.StairPoints - 1)]geom.Vec
	for s := range uint8(cell.Storeys) {
		st := r.cells.Flight(c, s)
		if st == nil || cell.OnDeck+cell.Level(s) != l && b.Below(s) != l {
			continue
		}
		n := 0
		for j := range int(st.Points) - 1 {
			a, z := st.Line[j], st.Line[j+1]
			d := z.Sub(a)
			run := f32.Hypot(d.X, d.Y)
			if run == 0 {
				continue
			}
			across := geom.NewVec(-d.Y/run*st.Width/2, d.X/run*st.Width/2)
			for _, q := range [2]geom.Vec{a, z} {
				corners[n] = m.Add(q).Add(across)
				corners[n+1] = m.Add(q).Sub(across)
				n += 2
			}
		}
		if n > 0 {
			each(corners[:n])
		}
	}
}

// climbsFrom reports whether a flight of c climbs from its level l
func (r *BoardRead) climbsFrom(c cell.ID, l cell.Level) bool {
	b := r.built(c)
	for s := range uint8(cell.Storeys) {
		if r.cells.Flight(c, s) != nil && b.Below(s) == l {
			return true
		}
	}
	return false
}

// standOn is Stand worked out: the bands lying on l, those over a hole of it and those climbing
// from it, sampled with the floor's outline a quarter of the narrowest band apart
func (r *BoardRead) standOn(c cell.ID, l cell.Level) (geom.Vec, bool) {
	b := r.built(c)
	if !b.On(l).Room() {
		return geom.Vec{}, false
	}
	m := r.CellCenter(c)
	bands, narrowest := r.bandsOn(c, l)
	clearOf := func(q geom.Vec) float32 { return clearOfBands(bands, q.Sub(m)) }
	if len(bands) == 0 || clearOf(m) >= narrowest/2 {
		return geom.Vec{}, false
	}
	clears, nx, ny, lo, step, ok := r.sampled(c, l)
	if !ok {
		return geom.Vec{}, false
	}
	at := func(i, j int) geom.Vec {
		return geom.NewVec(lo.X+step/2+float32(i)*step, lo.Y+step/2+float32(j)*step)
	}
	// under a flight climbing from it, a floor is stood on where its ways lead
	var reached []bool
	if r.climbsFrom(c, l) {
		reached = r.reached(c, b.On(l), clears, nx, ny, lo, step, narrowest/4, false)
	}
	// on a floor a flight lands on, where its head is walked to straight from, across no band:
	// the walk onto a flight's head from its floor goes round none
	var heads []*cell.Stair
	for s := range uint8(cell.Storeys) {
		if st := r.cells.Flight(c, s); st != nil && cell.OnDeck+cell.Level(s) == l {
			heads = append(heads, st)
		}
	}
	seen := func(q geom.Vec) bool {
		for _, st := range heads {
			h := m.Add(st.Line[st.Points-1])
			d := q.Sub(h)
			far := f32.Hypot(d.X, d.Y)
			for t := st.Width / 2; t < far; t += step {
				if clearOf(h.Add(scaled(d, t/far))) < 0 {
					return false
				}
			}
		}
		return true
	}
	best, score, near := m, f32.Inf(-1), f32.Inf(1)
	for _, sees := range [2]bool{true, false} {
		for k, s := range clears {
			if s <= 0 || reached != nil && !reached[k] {
				continue
			}
			q := at(k%nx, k/nx)
			if sees && !seen(q) {
				continue
			}
			d := f32.Hypot(q.X-m.X, q.Y-m.Y)
			if s > score+standSlack*step || s > score-standSlack*step && d < near {
				best, score, near = q, max(s, score), d
			}
		}
		if !f32.IsInf(score, -1) {
			break
		}
	}
	return best, !f32.IsInf(score, -1)
}

// bandsOn is the flights of steps of c landing on its level l or climbing from it, and the
// narrowest of them
func (r *BoardRead) bandsOn(c cell.ID, l cell.Level) ([]*cell.Stair, float32) {
	b := r.built(c)
	var bands []*cell.Stair
	narrowest := f32.Inf(1)
	for s := range uint8(cell.Storeys) {
		st := r.cells.Flight(c, s)
		if st == nil || cell.OnDeck+cell.Level(s) != l && b.Below(s) != l {
			continue
		}
		bands = append(bands, st)
		narrowest = min(narrowest, st.Width)
	}
	return bands, narrowest
}

// clearOfBands is how far q, seen from the cell's middle, lies off the nearest of bands
func clearOfBands(bands []*cell.Stair, q geom.Vec) float32 {
	off := f32.Inf(1)
	for _, st := range bands {
		off = min(off, offBand(st, q))
	}
	return off
}

// sampled is c's level l sampled a quarter of the narrowest band of its flights apart from lo,
// nx places a row: how clear each is of the walls, as thick as the floor says within its
// outline, and of the bands, under zero off the floor; false with no band or no outline
func (r *BoardRead) sampled(c cell.ID, l cell.Level) (clears []float32, nx, ny int, lo geom.Vec,
	step float32, ok bool) {
	bands, narrowest := r.bandsOn(c, l)
	ring := r.Grid.CellOutline(c, nil)
	if len(bands) == 0 || len(ring) < 3 {
		return nil, 0, 0, lo, 0, false
	}
	m := r.CellCenter(c)
	lo, hi := ring[0], ring[0]
	for _, q := range ring {
		lo = geom.NewVec(min(lo.X, q.X), min(lo.Y, q.Y))
		hi = geom.NewVec(max(hi.X, q.X), max(hi.Y, q.Y))
	}
	step = max(narrowest/4, max(hi.X-lo.X, hi.Y-lo.Y)/64)
	nx, ny = int((hi.X-lo.X)/step)+1, int((hi.Y-lo.Y)/step)+1
	thick := r.built(c).On(l).Walls
	clears = make([]float32, nx*ny)
	for j := range ny {
		for i := range nx {
			q := geom.NewVec(lo.X+step/2+float32(i)*step, lo.Y+step/2+float32(j)*step)
			clears[j*nx+i] = -1
			if walls := inRing(ring, q) - thick; walls > 0 {
				clears[j*nx+i] = min(walls, clearOfBands(bands, q.Sub(m)))
			}
		}
	}
	return clears, nx, ny, lo, step, true
}

// scaled is v times k
func scaled(v geom.Vec, k float32) geom.Vec { return geom.NewVec(v.X*k, v.Y*k) }

// reached is which of the places sampled step apart from lo, clears their clearance, the ways
// out of the floor f of c, and the places from, lead to over places at least pass clear, from
// the clear place nearest each, a passing one where deep: a passage beside a flight narrower
// than that leads nowhere; nil where f leads out by no way nor place
func (r *BoardRead) reached(c cell.ID, f cell.Floor, clears []float32, nx, ny int, lo geom.Vec,
	step, pass float32, deep bool, from ...geom.Vec) []bool {
	var queue []int
	seen := make([]bool, len(clears))
	ways := make([]geom.Vec, 0, len(from)+r.Grid.Degree(c))
	for i := range r.Grid.Degree(c) {
		if f.Links.Has(i) {
			a, z := r.Grid.Portal(c, i)
			ways = append(ways, geom.NewVec((a.X+z.X)/2, (a.Y+z.Y)/2))
		}
	}
	for _, q := range append(ways, from...) {
		// the clear place of the floor nearest the doorway's middle, or the place
		k, near := -1, f32.Inf(1)
		for n, s := range clears {
			p := geom.NewVec(lo.X+step/2+float32(n%nx)*step, lo.Y+step/2+float32(n/nx)*step)
			if d := f32.Hypot(p.X-q.X, p.Y-q.Y); s > 0 && (!deep || s >= pass) && d < near {
				k, near = n, d
			}
		}
		if k >= 0 && !seen[k] {
			seen[k] = true
			queue = append(queue, k)
		}
	}
	if len(queue) == 0 {
		return nil
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		i, j := k%nx, k/nx
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			ii, jj := i+d[0], j+d[1]
			if ii < 0 || jj < 0 || ii >= nx || jj >= ny {
				continue
			}
			if n := jj*nx + ii; !seen[n] && clears[n] >= pass {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return seen
}

// how much more clear one place must be than another to be chosen over one nearer the middle,
// a share of the sampling's step
const standSlack = 1e-3

// offBand is how far q, seen from the cell's middle, lies off st's band, under zero within it:
// the band ends square at the flight's foot and head, round only where a winding flight turns
func offBand(st *cell.Stair, q geom.Vec) float32 {
	half := st.Width / 2
	off := f32.Inf(1)
	for j := range int(st.Points) - 1 {
		a, b := st.Line[j], st.Line[j+1]
		ab := b.Sub(a)
		run := f32.Hypot(ab.X, ab.Y)
		if run == 0 {
			continue
		}
		u := ((q.X-a.X)*ab.X + (q.Y-a.Y)*ab.Y) / run
		v := f32.Abs((q.X-a.X)*ab.Y-(q.Y-a.Y)*ab.X) / run
		along, across := max(-u, u-run, 0), max(v-half, 0)
		if along == 0 {
			off = min(off, v-half)
		} else {
			off = min(off, f32.Hypot(along, across))
		}
	}
	for j := 1; j < int(st.Points)-1; j++ {
		off = min(off, f32.Hypot(q.X-st.Line[j].X, q.Y-st.Line[j].Y)-half)
	}
	return off
}

// inRing is how far within ring p lies from its nearest edge; 0 or less outside it
func inRing(ring []geom.Vec, p geom.Vec) float32 {
	in := false
	near := f32.Inf(1)
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y) {
			in = !in
		}
		ab := b.Sub(a)
		l := ab.X*ab.X + ab.Y*ab.Y
		t := float32(0)
		if l > 0 {
			t = min(max(((p.X-a.X)*ab.X+(p.Y-a.Y)*ab.Y)/l, 0), 1)
		}
		near = min(near, f32.Hypot(p.X-a.X-ab.X*t, p.Y-a.Y-ab.Y*t))
	}
	if !in {
		return 0
	}
	return near
}
