package grids

import (
	"math"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// storeyed is what a Mosaic works out of its storeys as they are read: by storey the walk from
// each of its nodes to its middle and the middle's height, its box, and the storeys by the
// squares of the index their boxes meet
type storeyed struct {
	// by storey the first of its nodes in toMiddle and heads; one past the last storey's last
	nodeAt []uint32
	// by node the walk along its storey from it to the storey's middle, metres
	toMiddle []float32
	// by node of a head the walk on its cell's ground from the cell's middle to it, its
	// float's bits, unknown until first asked for
	heads []atomicFloat
	// by storey its middle's height and the box round its ways and hubs
	tops  []float32
	boxes []geom.AABB
	// by square row by row the storeys meeting it, from squares[i] to squares[i+1] in in
	squares []uint32
	in      []uint32
}

// laid works out what the Mosaic tells of its storeys, once they are read and sorted
func (m *Mosaic) laid() {
	s := &m.storey
	s.nodeAt = make([]uint32, len(m.storeys)+1)
	for k := range m.storeys {
		s.nodeAt[k+1] = s.nodeAt[k] + uint32(len(m.storeys[k].Nodes))
	}
	s.toMiddle = make([]float32, s.nodeAt[len(m.storeys)])
	s.heads = make([]atomicFloat, len(s.toMiddle))
	for k := range s.heads {
		s.heads[k].unknown()
	}
	s.tops = make([]float32, len(m.storeys))
	s.boxes = make([]geom.AABB, len(m.storeys))
	for k := range m.storeys {
		st := &m.storeys[k]
		s.tops[k] = middleOf(st, s.toMiddle[s.nodeAt[k]:s.nodeAt[k+1]])
		s.boxes[k] = boxOf(st)
	}
	s.squares = make([]uint32, m.cols*m.rows+1)
	for k := range m.storeys {
		x0, y0, x1, y1 := m.squaresOf(s.boxes[k])
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				s.squares[y*m.cols+x+1]++
			}
		}
	}
	for i := 1; i < len(s.squares); i++ {
		s.squares[i] += s.squares[i-1]
	}
	s.in = make([]uint32, s.squares[len(s.squares)-1])
	fill := append([]uint32(nil), s.squares[:len(s.squares)-1]...)
	for k := range m.storeys {
		x0, y0, x1, y1 := m.squaresOf(s.boxes[k])
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				s.in[fill[y*m.cols+x]] = uint32(k)
				fill[y*m.cols+x]++
			}
		}
	}
}

// middleOf writes into runs the walk from each of st's nodes to its middle and tells the
// middle's height: halfway along the walk between its two ends, else at the node the walks to
// its ends are the shortest from all told, where they part; an end is a node no joint
func middleOf(st *mapfile.Storey, runs []float32) float32 {
	var ends []int
	for k, n := range st.Nodes {
		if n.Kind != mapfile.NodeJoint {
			ends = append(ends, k)
		}
	}
	if len(st.Nodes) == 0 {
		return 0
	}
	if len(ends) == 2 {
		stations, length := st.Walk(ends[0], ends[1], nil)
		runs[ends[0]], runs[ends[1]] = length/2, length/2
		for k := range runs {
			if k != ends[0] && k != ends[1] {
				_, a := st.Walk(k, ends[0], nil)
				runs[k] = f32.Abs(a - length/2)
			}
		}
		return heightAlong(stations, length/2)
	}
	middle, far := 0, f32.Inf(1)
	for k := range st.Nodes {
		sum := float32(0)
		for _, e := range ends {
			_, l := st.Walk(k, e, nil)
			sum += l
		}
		if sum < far {
			middle, far = k, sum
		}
	}
	for k := range runs {
		_, runs[k] = st.Walk(k, middle, nil)
	}
	return st.Nodes[middle].Height
}

// heightAlong is the height of a walk through stations at along metres from its first
func heightAlong(stations []mapfile.Station, along float32) float32 {
	if len(stations) == 0 {
		return 0
	}
	for i := 1; i < len(stations); i++ {
		a, b := stations[i-1], stations[i]
		l := f32.Hypot(b.At.X-a.At.X, b.At.Y-a.At.Y)
		if along <= l && l > 0 {
			return a.Height + (b.Height-a.Height)*along/l
		}
		along -= l
	}
	return stations[len(stations)-1].Height
}

// boxOf bounds st's ways, half their widths out, and its hubs
func boxOf(st *mapfile.Storey) geom.AABB {
	lo := geom.NewVec(f32.Inf(1), f32.Inf(1))
	hi := geom.NewVec(f32.Inf(-1), f32.Inf(-1))
	grow := func(p geom.Vec, r float32) {
		lo = geom.NewVec(min(lo.X, p.X-r), min(lo.Y, p.Y-r))
		hi = geom.NewVec(max(hi.X, p.X+r), max(hi.Y, p.Y+r))
	}
	for _, w := range st.Ways {
		for _, s := range w.Stations {
			grow(s.At, w.Half)
		}
	}
	for _, h := range st.Hubs {
		for _, p := range h.Outline {
			grow(p, 0)
		}
	}
	for _, n := range st.Nodes {
		grow(n.At, 0)
	}
	return geom.NewAABB(lo, hi)
}

// StoreysOn calls visit with every storey p lies on, within half a way's width or a hub's
// outline and short of a way's end crossing out of its cell, till it returns false: its cell
// and level, its height at p and how far p lies off its way's line.
func (m *Mosaic) StoreysOn(p geom.Vec, visit func(c cell.ID, level uint8, height,
	off float32) bool) {
	s := &m.storey
	if len(s.in) == 0 {
		return
	}
	x, y := m.squareAt(p)
	i := y*m.cols + x
	for _, k := range s.in[s.squares[i]:s.squares[i+1]] {
		if b := s.boxes[k]; p.X < b.TopLeft.X || p.X > b.BottomRight.X ||
			p.Y < b.TopLeft.Y || p.Y > b.BottomRight.Y {
			continue
		}
		st := &m.storeys[k]
		if h, off, on := storeyAt(st, p); on && !visit(cell.ID(st.Cell), st.Level, h, off) {
			return
		}
	}
}

// StoreyTop is the height of c's storey of level at its middle, where its walks from node to
// node are told from; false where c has none there.
func (m *Mosaic) StoreyTop(c cell.ID, level uint8) (float32, bool) {
	s, ok := m.storeyOf(c, level)
	if !ok {
		return 0, false
	}
	return m.storey.tops[s], true
}

// storeyAt is st at p as its At tells it, how far p lies off its way unsigned, but for a place
// past a way's end crossing into a neighbour's storey or ground, which holds it there: the
// height of a piece's end held on past it lay off the next piece's by the deck's slope
func storeyAt(st *mapfile.Storey, p geom.Vec) (height, off float32, on bool) {
	for k := range st.Hubs {
		if inRing(st.Hubs[k].Outline, p) {
			return st.Hubs[k].Height(p), 0, true
		}
	}
	best := math.Inf(1)
	for _, w := range st.Ways {
		last := len(w.Stations) - 1
		for i := 1; i <= last; i++ {
			a, b := w.Stations[i-1], w.Stations[i]
			dx, dy := float64(b.At.X-a.At.X), float64(b.At.Y-a.At.Y)
			px, py := float64(p.X-a.At.X), float64(p.Y-a.At.Y)
			t := 0.0
			if l2 := dx*dx + dy*dy; l2 > 0 {
				t = (px*dx + py*dy) / l2
			}
			if t < 0 && i == 1 && crosses(st, int(w.From)) ||
				t > 1 && i == last && crosses(st, int(w.To)) {
				continue
			}
			t = min(max(t, 0), 1)
			o := math.Hypot(px-t*dx, py-t*dy)
			if beyond := o - float64(w.Half); beyond < best {
				best = beyond
				side := float32(o)
				if dx*py-dy*px < 0 {
					side = -side
				}
				tilt := a.Tilt + (b.Tilt-a.Tilt)*float32(t)
				height = a.Height + (b.Height-a.Height)*float32(t) + tilt*side
				off = float32(o)
			}
		}
	}
	return height, off, best <= 0
}

// crosses reports whether st's node k crosses out of its cell, onto a storey or a ground
func crosses(st *mapfile.Storey, k int) bool {
	return k < len(st.Nodes) && st.Nodes[k].Kind == mapfile.NodeCrossing
}

// inRing reports whether p lies within a ring, crossed by a ray towards +x
func inRing(ring []geom.Vec, p geom.Vec) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y) {
			in = !in
		}
	}
	return in
}

// StoreysIn calls visit with every storey whose ways, half their widths out, or hubs may meet
// box, each once, till it returns false: its cell and level.
func (m *Mosaic) StoreysIn(box geom.AABB, visit func(c cell.ID, level uint8) bool) {
	s := &m.storey
	if len(s.in) == 0 {
		return
	}
	x0, y0, x1, y1 := m.squaresOf(box)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			i := y*m.cols + x
			for _, k := range s.in[s.squares[i]:s.squares[i+1]] {
				b := s.boxes[k]
				if b.BottomRight.X < box.TopLeft.X || b.TopLeft.X > box.BottomRight.X ||
					b.BottomRight.Y < box.TopLeft.Y || b.TopLeft.Y > box.BottomRight.Y {
					continue
				}
				// told in the first square both boxes meet in alone
				bx0, by0, _, _ := m.squaresOf(b)
				if x != max(x0, bx0) || y != max(y0, by0) {
					continue
				}
				st := &m.storeys[k]
				if !visit(cell.ID(st.Cell), st.Level) {
					return
				}
			}
		}
	}
}

// storeyOf is c's storey of level as storeys numbers it; false where c has none there
func (m *Mosaic) storeyOf(c cell.ID, level uint8) (int, bool) {
	if m.storeyAt == nil || c >= cell.ID(len(m.kinds)) || level == 0 {
		return 0, false
	}
	for k := m.storeyAt[c]; k < m.storeyAt[c+1]; k++ {
		if m.storeys[k].Level == level {
			return int(k), true
		}
	}
	return 0, false
}

// storeyCrossing is st's node crossing into its cell's i-th neighbour onto level, -1 for none
func storeyCrossing(st *mapfile.Storey, i int, level uint8) int {
	for k, n := range st.Nodes {
		if n.Kind == mapfile.NodeCrossing && int(n.Neighbour) == i && n.Level == level {
			return k
		}
	}
	return -1
}

// wideAt is how wide the narrowest of st's ways ending at its node k is
func wideAt(st *mapfile.Storey, k int) float32 {
	wide := f32.Inf(1)
	for _, w := range st.Ways {
		if int(w.From) == k || int(w.To) == k {
			wide = min(wide, 2*w.Half)
		}
	}
	return wide
}

// StoreyLeg is the step from c on level, 0 its ground, into its i-th neighbour on onto, where
// the map leads one: how long its walk is from the middle of one storey, or of a ground's
// cell, to the other's, how much it rises over that and how wide its narrowest way is.
func (m *Mosaic) StoreyLeg(c cell.ID, level uint8, i int, onto uint8) (length, rise,
	width float32, ok bool) {
	n, ok := m.Toward(c, i)
	if !ok || level == 0 && onto == 0 {
		return 0, 0, 0, false
	}
	back := m.Back(c, i)
	if back < 0 {
		return 0, 0, 0, false
	}
	width = f32.Inf(1)
	var from, to float32
	if level == 0 {
		t, ok := m.storeyOf(n, onto)
		k := -1
		if ok {
			k = storeyCrossing(&m.storeys[t], back, 0)
		}
		if k < 0 {
			return 0, 0, 0, false
		}
		length = m.headRun(c, t, k) + m.storey.toMiddle[int(m.storey.nodeAt[t])+k]
		from, to = m.HeightOf(c), m.storey.tops[t]
		width = wideAt(&m.storeys[t], k)
		return length, (to - from) / max(length, 1e-3), width, true
	}
	s, ok := m.storeyOf(c, level)
	k := -1
	if ok {
		k = storeyCrossing(&m.storeys[s], i, onto)
	}
	if k < 0 {
		return 0, 0, 0, false
	}
	length = m.storey.toMiddle[int(m.storey.nodeAt[s])+k]
	from = m.storey.tops[s]
	width = wideAt(&m.storeys[s], k)
	if onto == 0 {
		length += m.headRun(n, s, k)
		to = m.HeightOf(n)
	} else {
		t, ok := m.storeyOf(n, onto)
		j := -1
		if ok {
			j = storeyCrossing(&m.storeys[t], back, level)
		}
		if j < 0 {
			return 0, 0, 0, false
		}
		length += m.storey.toMiddle[int(m.storey.nodeAt[t])+j]
		to = m.storey.tops[t]
		width = min(width, wideAt(&m.storeys[t], j))
	}
	return length, (to - from) / max(length, 1e-3), width, true
}

// headRun is the walk on c's ground from its middle to the head of storey s at its node k
func (m *Mosaic) headRun(c cell.ID, s, k int) float32 {
	slot := &m.storey.heads[int(m.storey.nodeAt[s])+k]
	if l, ok := slot.load(); ok {
		return l
	}
	head := m.storeys[s].Nodes[k].At
	walked := m.Through(c, m.middles[c], -1, head, nil)
	l, last := float32(0), m.middles[c]
	for _, p := range walked {
		l += f32.Hypot(p.X-last.X, p.Y-last.Y)
		last = p
	}
	slot.store(l)
	return l
}

// StoreyInto appends to dst the places a walk from from, on c's level, passes on its way into
// c's i-th neighbour on onto, the last where it is in: along the storey's ways to the node the
// map crosses by, on a ground to the head the neighbour's storey begins at; none where no node
// leads there.
func (m *Mosaic) StoreyInto(c cell.ID, level uint8, from geom.Vec, i int, onto uint8,
	dst []geom.Vec) []geom.Vec {
	n, ok := m.Toward(c, i)
	back := m.Back(c, i)
	if !ok || back < 0 {
		return dst
	}
	if level == 0 {
		t, ok := m.storeyOf(n, onto)
		if !ok {
			return dst
		}
		st := &m.storeys[t]
		k := storeyCrossing(st, back, 0)
		if k < 0 {
			return dst
		}
		dst = m.Through(c, from, -1, st.Nodes[k].At, dst)
		return onWay(st, k, dst)
	}
	s, ok := m.storeyOf(c, level)
	if !ok {
		return dst
	}
	st := &m.storeys[s]
	k := storeyCrossing(st, i, onto)
	if k < 0 {
		return dst
	}
	dst = walkOn(st, from, k, dst)
	if onto == 0 {
		return dst
	}
	t, ok := m.storeyOf(n, onto)
	if !ok {
		return dst
	}
	if j := storeyCrossing(&m.storeys[t], back, level); j >= 0 {
		dst = onWay(&m.storeys[t], j, dst)
	}
	return dst
}

// StoreyThrough appends to dst the places a walk from from to to passes along c's storey of
// level, to the last.
func (m *Mosaic) StoreyThrough(c cell.ID, level uint8, from, to geom.Vec,
	dst []geom.Vec) []geom.Vec {
	s, ok := m.storeyOf(c, level)
	if !ok {
		return append(dst, to)
	}
	st := &m.storeys[s]
	a, okA := storeyFoot(st, from)
	b, okB := storeyFoot(st, to)
	if !okA || !okB {
		return append(dst, to)
	}
	if a.way == b.way {
		dst = append(dst, a.at)
		w := st.Ways[a.way].Stations
		if a.seg < b.seg || a.seg == b.seg && a.t <= b.t {
			for j := a.seg + 1; j <= b.seg; j++ {
				dst = append(dst, w[j].At)
			}
		} else {
			for j := a.seg; j > b.seg; j-- {
				dst = append(dst, w[j].At)
			}
		}
		return append(dst, b.at, to)
	}
	// the end of b's way the walk comes in by: the one nearer a's walk
	wb := st.Ways[b.way]
	inFrom := float32(0)
	for j := 1; j <= b.seg; j++ {
		inFrom += f32.Hypot(wb.Stations[j].At.X-wb.Stations[j-1].At.X,
			wb.Stations[j].At.Y-wb.Stations[j-1].At.Y)
	}
	inFrom += b.t * segLength(wb.Stations, b.seg)
	inTo := lineLength(wb.Stations) - inFrom
	_, viaFrom := walkLength(st, a, int(wb.From))
	_, viaTo := walkLength(st, a, int(wb.To))
	if viaFrom+inFrom <= viaTo+inTo {
		dst = walkOn(st, from, int(wb.From), dst)
		for j := 1; j <= b.seg; j++ {
			dst = append(dst, wb.Stations[j].At)
		}
	} else {
		dst = walkOn(st, from, int(wb.To), dst)
		for j := len(wb.Stations) - 2; j > b.seg; j-- {
			dst = append(dst, wb.Stations[j].At)
		}
	}
	return append(dst, b.at, to)
}

// foot is the place of a storey's way nearest a place: the way, its stretch from station seg,
// how far along that it lies, 0 to 1, and the place
type foot struct {
	way, seg int
	t        float32
	at       geom.Vec
}

// storeyFoot is the foot of p on st's ways; false for a storey of no way
func storeyFoot(st *mapfile.Storey, p geom.Vec) (foot, bool) {
	best, out, found := f32.Inf(1), foot{}, false
	for w, way := range st.Ways {
		for j := 1; j < len(way.Stations); j++ {
			a, b := way.Stations[j-1].At, way.Stations[j].At
			ab := b.Sub(a)
			l2 := ab.X*ab.X + ab.Y*ab.Y
			t := float32(0)
			if l2 > 0 {
				t = min(max(((p.X-a.X)*ab.X+(p.Y-a.Y)*ab.Y)/l2, 0), 1)
			}
			q := geom.NewVec(a.X+ab.X*t, a.Y+ab.Y*t)
			if d := f32.Hypot(p.X-q.X, p.Y-q.Y); d < best {
				best, out, found = d, foot{way: w, seg: j - 1, t: t, at: q}, true
			}
		}
	}
	return out, found
}

func segLength(st []mapfile.Station, j int) float32 {
	if j+1 >= len(st) {
		return 0
	}
	return f32.Hypot(st[j+1].At.X-st[j].At.X, st[j+1].At.Y-st[j].At.Y)
}

func lineLength(st []mapfile.Station) float32 {
	l := float32(0)
	for j := 1; j < len(st); j++ {
		l += segLength(st, j-1)
	}
	return l
}

// walkLength is how long the walk from the foot f to st's node k is, by the end of f's way it
// leaves by: true for its From
func walkLength(st *mapfile.Storey, f foot, k int) (byFrom bool, length float32) {
	w := st.Ways[f.way]
	back := f.t * segLength(w.Stations, f.seg)
	for j := 1; j <= f.seg; j++ {
		back += segLength(w.Stations, j-1)
	}
	on := lineLength(w.Stations) - back
	_, viaFrom := st.Walk(int(w.From), k, nil)
	_, viaTo := st.Walk(int(w.To), k, nil)
	if !reached(st, int(w.From), k, viaFrom) {
		viaFrom = f32.Inf(1)
	}
	if !reached(st, int(w.To), k, viaTo) {
		viaTo = f32.Inf(1)
	}
	if back+viaFrom <= on+viaTo {
		return true, back + viaFrom
	}
	return false, on + viaTo
}

// reached says whether a walk of length from a to b was found: Walk tells 0 for none
func reached(st *mapfile.Storey, a, b int, length float32) bool {
	return a == b || length > 0
}

// walkOn appends to dst the places of the walk from p's foot on st along its ways to its node
// k, the node's place the last
func walkOn(st *mapfile.Storey, p geom.Vec, k int, dst []geom.Vec) []geom.Vec {
	f, ok := storeyFoot(st, p)
	if !ok {
		return append(dst, st.Nodes[k].At)
	}
	dst = append(dst, f.at)
	w := st.Ways[f.way]
	byFrom, _ := walkLength(st, f, k)
	end := int(w.To)
	if byFrom {
		for j := f.seg; j >= 0; j-- {
			dst = append(dst, w.Stations[j].At)
		}
		end = int(w.From)
	} else {
		for j := f.seg + 1; j < len(w.Stations); j++ {
			dst = append(dst, w.Stations[j].At)
		}
	}
	stations, _ := st.Walk(end, k, nil)
	for _, s := range stations {
		if s.At != dst[len(dst)-1] {
			dst = append(dst, s.At)
		}
	}
	if at := st.Nodes[k].At; at != dst[len(dst)-1] {
		dst = append(dst, at)
	}
	return dst
}

// onWay appends to dst the place a metre on along st's way from its node k, its node's place
// first, or halfway along a shorter way
func onWay(st *mapfile.Storey, k int, dst []geom.Vec) []geom.Vec {
	at := st.Nodes[k].At
	if len(dst) == 0 || dst[len(dst)-1] != at {
		dst = append(dst, at)
	}
	for _, w := range st.Ways {
		var line []mapfile.Station
		switch k {
		case int(w.From):
			line = w.Stations
		case int(w.To):
			line = make([]mapfile.Station, len(w.Stations))
			for j, s := range w.Stations {
				line[len(line)-1-j] = s
			}
		default:
			continue
		}
		on := min(float32(stepOn), lineLength(line)/2)
		for j := 1; j < len(line); j++ {
			l := segLength(line, j-1)
			if on <= l && l > 0 {
				a, b := line[j-1].At, line[j].At
				return append(dst, geom.NewVec(a.X+(b.X-a.X)*on/l, a.Y+(b.Y-a.Y)*on/l))
			}
			on -= l
		}
		return dst
	}
	return dst
}

// stepOn is how far past a crossing a walk onto a storey's way leads, metres: within it
const stepOn = 1

// atomicFloat is a float32 kept by its bits, unknown till first stored
type atomicFloat struct{ bits atomic.Uint32 }

func (a *atomicFloat) unknown() { a.bits.Store(math.Float32bits(float32(math.NaN()))) }

func (a *atomicFloat) load() (float32, bool) {
	v := math.Float32frombits(a.bits.Load())
	return v, v == v
}

func (a *atomicFloat) store(v float32) { a.bits.Store(math.Float32bits(v)) }
