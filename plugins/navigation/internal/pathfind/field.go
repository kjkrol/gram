package pathfind

import (
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/uid"
)

// Field is the cost of the way to a goal from every node a fill reached, a cell on a level, and
// the step each takes toward it: the routes of a group read off one fill.
type Field struct {
	grid grid.Grid
	goal cell.ID
	cost []float32 // by node (slotOf): +Inf unreached
	// a fill reached a storey's node: those are to be cleared before the next
	storeyed bool
	next     []uint8 // by node: the direction of its step and, under it, the level stepped onto
	// a fill under way (StartField, GrowField): its front, the seeds it has yet to settle marked
	// by ordinal, how many it wants and has, and what it fills for
	growing          bool
	front            frontier
	seeds            []uint64
	want, reached    int
	farthest, margin float32
	end              Level
	domain           cell.Domain
	body             Body
}

// the next of the goal's own nodes
const fieldEnd = 0xff

// the most cells a board may have for a fill: a group on a larger one searches its routes
const fieldCells = 1 << 19

// how near its own target, by the grid's distance, a walk leaves the field for a search
const fieldLastLeg = 2

// Goal is the cell f leads to.
func (f *Field) Goal() cell.ID { return f.goal }

// Cost is what the way to the goal costs from c on level l, the cheaper of c's levels for
// Either; false where the fill did not reach it.
func (f *Field) Cost(c cell.ID, l Level) (float32, bool) {
	s, ok := f.at(c, l)
	if !ok {
		return 0, false
	}
	return f.cost[s], true
}

// Next is the step from c on level l toward the goal, the cheaper of c's levels for Either: the
// cell stepped into and its level there; false at the goal and where the fill did not reach.
func (f *Field) Next(c cell.ID, l Level) (cell.ID, Level, bool) {
	s, ok := f.at(c, l)
	if !ok || f.next[s] == fieldEnd {
		return 0, Either, false
	}
	if f.next[s]&flightNext != 0 {
		return c, On(cell.Level(f.next[s] & levelMask)), true
	}
	n, ok := f.grid.Toward(c, int(f.next[s]>>levelBits))
	if !ok {
		return 0, Either, false
	}
	return n, On(cell.Level(f.next[s] & levelMask)), true
}

// Reached reports whether the fill reached c on either level.
func (f *Field) Reached(c cell.ID) bool {
	_, ok := f.at(c, Either)
	return ok
}

// Growing says a fill of f is under way, GrowField settling its nodes.
func (f *Field) Growing() bool { return f.growing }

// Settled reports whether the fill reached c for good: done, or under way with every node of c
// it reached settled, so that the way from c to the goal no longer changes.
func (f *Field) Settled(c cell.ID) bool {
	s, ok := f.at(c, Either)
	if !ok {
		return false
	}
	least, any := f.front.least()
	if !f.growing || !any {
		return true
	}
	count := len(f.cost) / cell.Levels
	o, _ := f.grid.Ordinal(c)
	for level := range uint8(cell.Levels) {
		if v := f.cost[slotOf(count, o, level)]; !f32.IsInf(v, 1) && v > least {
			return false
		}
	}
	return f.cost[s] <= least
}

// Seed has a fill under way settle c too before it ends; one it settled already is reached.
func (f *Field) Seed(c cell.ID) {
	if !f.growing || f.Settled(c) {
		return
	}
	if o, ok := f.grid.Ordinal(c); ok && f.seeds[o/64]&(1<<(o%64)) == 0 {
		f.seeds[o/64] |= 1 << (o % 64)
		f.want++
	}
}

// the bits of a step's next holding the level stepped onto, under its direction
const (
	levelBits = 2
	levelMask = 1<<levelBits - 1
)

// the next of a step up or down a flight of steps within its cell, the level stepped onto under
// it: past every direction's
const flightNext = 0x80

// the node of c on l, the cheapest of its levels for Either, where the fill reached it
func (f *Field) at(c cell.ID, l Level) (int, bool) {
	if len(f.cost) == 0 {
		return 0, false
	}
	o, ok := f.grid.Ordinal(c)
	count := len(f.cost) / cell.Levels
	if !ok || o >= count {
		return 0, false
	}
	s := o
	if on, named := l.Of(); named {
		s = slotOf(count, o, uint8(on))
	} else {
		for level := uint8(1); level < cell.Levels; level++ {
			if k := slotOf(count, o, level); f.cost[k] < f.cost[s] {
				s = k
			}
		}
	}
	return s, !f32.IsInf(f.cost[s], 1)
}

func (f *Field) node(n node) (int, bool) {
	o, ok := f.grid.Ordinal(n.c)
	s := slotOf(len(f.cost)/cell.Levels, o, n.level)
	if !ok || s >= len(f.cost) || f32.IsInf(f.cost[s], 1) {
		return 0, false
	}
	return s, true
}

// the nodes a fill has yet to settle, the cheapest first, with their cells: one gone cheaper is
// pushed again and its dearer entry skipped as it comes up; a sift compares as hpastar's heap
// does, so ties break as there
type frontier struct {
	keys  []float32
	ids   []int32
	cells []cell.ID
}

func (h *frontier) push(id int32, key float32, c cell.ID) {
	h.keys, h.ids, h.cells = append(h.keys, key), append(h.ids, id), append(h.cells, c)
	j := len(h.keys) - 1
	for j > 0 {
		i := (j - 1) / 2
		if !(key < h.keys[i]) {
			break
		}
		h.keys[j], h.ids[j], h.cells[j] = h.keys[i], h.ids[i], h.cells[i]
		j = i
	}
	h.keys[j], h.ids[j], h.cells[j] = key, id, c
}

// least is the cheapest key on the front; false where none is left
func (h *frontier) least() (float32, bool) {
	if len(h.keys) == 0 {
		return 0, false
	}
	return h.keys[0], true
}

func (h *frontier) pop() (int32, float32, cell.ID, bool) {
	last := len(h.keys) - 1
	if last < 0 {
		return 0, 0, 0, false
	}
	id, top, at := h.ids[0], h.keys[0], h.cells[0]
	key, node, c := h.keys[last], h.ids[last], h.cells[last]
	h.keys, h.ids, h.cells = h.keys[:last], h.ids[:last], h.cells[:last]
	if last == 0 {
		return id, top, at, true
	}
	i := 0
	for {
		j := 2*i + 1
		if j >= last {
			break
		}
		if j2 := j + 1; j2 < last && h.keys[j2] < h.keys[j] {
			j = j2
		}
		if !(h.keys[j] < key) {
			break
		}
		h.keys[i], h.ids[i], h.cells[i] = h.keys[j], h.ids[j], h.cells[j]
		i = j
	}
	h.keys[i], h.ids[i], h.cells[i] = key, node, c
	return id, top, at, true
}

// FillField fills f with the way to goal, ending on its level end, for a body of body's class
// moving in domain: nodes settle from the goal till each seed's cell is reached and the front
// costs more than margin times the farthest, every step priced as Find prices it. It reports how
// many seeds it reached; a Finder without levels or a board past fieldCells cells fills none.
func (p *Finder) FillField(f *Field, goal cell.ID, end Level, domain cell.Domain, body Body,
	seeds []cell.ID, margin float32) int {
	if !p.StartField(f, goal, end, domain, body, seeds, margin) {
		return 0
	}
	p.GrowField(f, -1)
	return f.reached
}

// StartField begins the fill FillField makes, its nodes settled by GrowField: f grows over as
// many calls as its budgets take, the same field to the bit as one filled at once. False where
// it fills none.
func (p *Finder) StartField(f *Field, goal cell.ID, end Level, domain cell.Domain, body Body,
	seeds []cell.ID, margin float32) bool {
	f.grid, f.goal, f.growing = p.grid, goal, false
	count := p.grid.CellCount()
	o, on := p.grid.Ordinal(goal)
	if p.levels == nil || count > fieldCells || !on {
		f.cost, f.next = f.cost[:0], f.next[:0]
		return false
	}
	p.fills++
	p.entity, p.blocked = 0, nil
	p.begin(domain)
	p.as(body)
	if cap(f.cost) < cell.Levels*count || len(f.cost) != cell.Levels*count {
		if cap(f.cost) < cell.Levels*count {
			f.cost = make([]float32, cell.Levels*count)
			f.next = make([]uint8, cell.Levels*count)
		}
		f.cost, f.next = f.cost[:cell.Levels*count], f.next[:cell.Levels*count]
		f.storeyed = true
	}
	// the storeys' nodes are cleared only after a fill reached one: on a board of few storeys
	// clearing them every fill cost it 5%
	clearing := f.cost[:count]
	if f.storeyed {
		clearing, f.storeyed = f.cost, false
	}
	for i := range clearing {
		clearing[i] = f32.Inf(1)
	}
	if words := (count + 63) / 64; len(f.seeds) != words {
		f.seeds = make([]uint64, words)
	} else {
		clear(f.seeds)
	}
	f.want, f.reached, f.farthest = 0, 0, 0
	for _, c := range seeds {
		if o, ok := p.grid.Ordinal(c); ok && f.seeds[o/64]&(1<<(o%64)) == 0 {
			f.seeds[o/64] |= 1 << (o % 64)
			f.want++
		}
	}
	h := &f.front
	h.keys, h.ids, h.cells = h.keys[:0], h.ids[:0], h.cells[:0]
	levels := p.levelsOf(p.at(goal))
	if len(levels) == 1 {
		end = Either
	}
	for _, l := range levels {
		if end.takes(l) {
			s := slotOf(count, o, l)
			f.storeyed = f.storeyed || l != ground
			f.cost[s], f.next[s] = 0, fieldEnd
			h.push(int32(s), 0, goal)
		}
	}
	f.end, f.domain, f.body, f.margin, f.growing = end, domain, body, margin, true
	return true
}

// GrowField settles at most budget more nodes of the fill f StartField began, all it takes
// where budget is negative, and reports how many; the fill is done once f no longer Grows.
// Each node settled reads its cell anew, so other searches may run between two calls.
func (p *Finder) GrowField(f *Field, budget int) int {
	if !f.growing {
		return 0
	}
	p.entity, p.blocked = 0, nil
	p.begin(f.domain)
	p.as(f.body)
	count, h, settled := len(f.cost)/cell.Levels, &f.front, 0
	for budget < 0 || settled < budget {
		s, key, c, ok := h.pop()
		if !ok {
			f.growing = false
			break
		}
		if key > f.cost[s] {
			continue
		}
		if f.reached == f.want && key > f.farthest*f.margin {
			f.cost[s] = f32.Inf(1)
			f.growing = false
			break
		}
		at, level := nodeAt(count, int(s))
		if f.seeds[at/64]&(1<<(at%64)) != 0 {
			f.seeds[at/64] &^= 1 << (at % 64)
			f.reached, f.farthest = f.reached+1, key
		}
		p.into(f, node{c, level}, key)
		settled++
	}
	if !f.growing {
		// what was left on the front is a cost not yet the least: unreached
		for i, s := range h.ids {
			if h.keys[i] == f.cost[s] {
				f.cost[s] = f32.Inf(1)
			}
		}
		h.keys, h.ids, h.cells = h.keys[:0], h.ids[:0], h.cells[:0]
	}
	return settled
}

// into has each node a step from which reaches t, settled at cost, go there if that is its
// cheaper way: the step checked and priced as leveledFrom checks it from that node. It prices
// the steps as stepsInto does, inline: calling stepsInto a neighbour made the fill 5 to 17%
// slower.
func (p *Finder) into(f *Field, t node, cost float32) {
	rt := p.at(t.c)
	for i := range p.grid.Degree(t.c) {
		n, ok := p.grid.Toward(t.c, i)
		if !ok {
			continue
		}
		o, ok := p.grid.Ordinal(n)
		if !ok {
			continue
		}
		rn := p.at(n)
		back := p.grid.Back(t.c, i)
		c := p.cornerOf(n, t.c, back)
		cut := c.diagonal && p.cutOff(c)
		for _, level := range p.levelsOf(rn) {
			price, ok := p.step(node{n, level}, rn, rt, t.level, c, cut)
			if !ok {
				continue
			}
			s := slotOf(len(f.cost)/cell.Levels, o, level)
			if v := float32(float64(cost) + price); v < f.cost[s] {
				f.storeyed = f.storeyed || level != ground
				f.cost[s], f.next[s] = v, uint8(back)<<levelBits|t.level
				f.front.push(int32(s), v, n)
			}
		}
	}
	if p.flightsOf(rt) != 0 {
		p.flightsUp(f, t, rt, cost)
	}
}

// flightsUp has each node of t's cell a flight of steps leads from to t go there if that is its
// cheaper way, priced as flightsFrom prices it
func (p *Finder) flightsUp(f *Field, t node, rt *read, cost float32) {
	o, ok := p.grid.Ordinal(t.c)
	if !ok {
		return
	}
	p.flown = p.flightsInto(t, node{t.c, goal}, rt, p.flown[:0])
	for _, step := range p.flown {
		s := slotOf(len(f.cost)/cell.Levels, o, step.To.level)
		if v := float32(float64(cost) + step.Cost); v < f.cost[s] {
			f.storeyed = f.storeyed || step.To.level != ground
			f.cost[s], f.next[s] = v, flightNext|t.level
			f.front.push(int32(s), v, t.c)
		}
	}
}

// Walk writes the route from from to target, ending on its level end, for entity moving in
// domain into dst as Find writes it, read off f, filled for body's class: down the field's
// steps, and to a target other than f's goal the last leg searched once the walk comes within
// fieldLastLeg of it or to the goal. False where f did not reach from or that leg found nothing.
func (p *Finder) Walk(f *Field, entity uid.UID64, domain cell.Domain, body Body,
	from, target cell.ID, end Level, dst []cell.ID) (int, bool) {
	p.walks++
	if p.levels == nil || len(f.cost) == 0 {
		return 0, false
	}
	p.decks, p.storeys, p.entity = 0, 0, entity
	p.begin(domain)
	p.as(body)
	at := node{from, p.levelOf(p.at(from), body)}
	s, ok := f.node(at)
	if !ok {
		return 0, false
	}
	var decks, storeys uint64
	n := 0
	for n < len(dst) {
		if target != f.goal && (at.c == f.goal || p.grid.Distance(at.c, target) <= fieldLastLeg) {
			p.searches++
			k, ok := p.findFrom(at, target, end, dst[n:])
			if !ok {
				return 0, false
			}
			p.decks, p.storeys = decks|p.decks<<n, storeys|p.storeys<<n
			return n + k, true
		}
		w := f.next[s]
		if w == fieldEnd {
			break
		}
		c := at.c
		if w&flightNext == 0 {
			c, _ = p.grid.Toward(at.c, int(w>>levelBits))
		}
		at = node{c, w & levelMask}
		s, _ = f.node(at)
		dst[n] = c
		if n < 64 {
			decks |= uint64(at.level&1) << n
			storeys |= uint64(at.level>>1) << n
		}
		n++
	}
	p.decks, p.storeys, p.ended = decks, storeys, at.level
	return n, n > 0
}

// Fills counts the fields filled since the Finder was made.
func (p *Finder) Fills() uint64 { return p.fills }

// Walks counts the routes walked off fields since the Finder was made, those that found none too.
func (p *Finder) Walks() uint64 { return p.walks }
