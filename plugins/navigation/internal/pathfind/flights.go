package pathfind

import (
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/hpastar/graph"
)

// Stairs are the flights of steps a board's floors are come onto by from the level of their
// cell under them: Levels telling them has a search step up and down them within a cell.
type Stairs interface {
	// Stairs reports whether a floor of any cell is come onto by a flight.
	Stairs() bool
	// Flights are the storeys of c come onto by a flight, a bit a storey.
	Flights(c cell.ID) uint8
	// Flight is the flight onto c's storey s: how long its line runs and how much of that
	// climbs, its landings' level, how much it rises from its foot to its head, how wide it is
	// and the level of c it climbs from.
	Flight(c cell.ID, s uint8) (length, climb, rise, width float32, under cell.Level)
	// Climb is the share of its top speed a unit moving in d keeps on a flight of c onto its
	// kind k on level, rising slope (falling where negative).
	Climb(c cell.ID, k cell.Kind, level cell.Level, d cell.Domain, slope float64) float64
}

// a flight of steps of a cell, as a search reads it: the storey it leads onto, its other end
// and what the walk along it is
type flight struct {
	storey, under              uint8
	length, climb, rise, width float32
}

// flightOf is the flight onto r's cell's storey s, of r's flights
func (p *Finder) flightOf(r *read, s uint8) flight {
	length, climb, rise, width, under := p.stairs.Flight(r.c, s)
	return flight{storey: s, under: uint8(under), length: length, climb: climb, rise: rise,
		width: width}
}

// other is the level at the flight's other end from level on; false where it ends on none
func (f flight) other(on uint8) (uint8, bool) {
	switch on {
	case f.storey + 1:
		return f.under, true
	case f.under:
		return f.storey + 1, true
	}
	return 0, false
}

// flightsOf reads r's cell's flights, a bit a storey, those of a search's domain and none where
// the board has none
func (p *Finder) flightsOf(r *read) uint8 {
	if !p.flighted {
		return 0
	}
	p.storeysOf(r)
	return r.flights
}

// flightsFrom appends to buf the steps out of from up and down the flights of its cell, rf, to
// the other levels they join it to; none back to prev
func (p *Finder) flightsFrom(from, prev node, rf *read,
	buf []graph.Transition[node]) []graph.Transition[node] {
	flights := p.flightsOf(rf)
	if flights == 0 || from.level == goal {
		return buf
	}
	for s := range uint8(cell.Storeys) {
		if flights&(1<<s) == 0 {
			continue
		}
		f := p.flightOf(rf, s)
		to, ok := f.other(from.level)
		if !ok || prev == (node{from.c, to}) {
			continue
		}
		if cost, ok := p.climb(from, rf, f, to, &p.body); ok {
			buf = append(buf, graph.Transition[node]{To: node{from.c, to}, Cost: cost})
		}
	}
	return buf
}

// flightsInto appends to buf the steps into to, rt its cell, down and up the flights of its
// cell from the other levels they join it to, each priced as flightsFrom prices it there; none
// from next
func (p *Finder) flightsInto(to, next node, rt *read,
	buf []graph.Transition[node]) []graph.Transition[node] {
	flights := p.flightsOf(rt)
	if flights == 0 || to.level == goal {
		return buf
	}
	for s := range uint8(cell.Storeys) {
		if flights&(1<<s) == 0 {
			continue
		}
		f := p.flightOf(rt, s)
		from, ok := f.other(to.level)
		if !ok || next == (node{to.c, from}) {
			continue
		}
		if cost, ok := p.climb(node{to.c, from}, rt, f, to.level, &p.body); ok {
			buf = append(buf, graph.Transition[node]{To: node{to.c, from}, Cost: cost})
		}
	}
	return buf
}

// climb is what the walk along f from from, on its cell rf, to its other end on level to costs
// body: its length over the share a slope as steep leaves, up or down; false where the level
// stepped onto refuses it, is held, or body is wider than the flight, taller than the room it
// comes into or bigger than a cell, which keeps to one level
func (p *Finder) climb(from node, rf *read, f flight, to uint8, body *Body) (float64, bool) {
	if p.print != nil || !p.has(rf, to) ||
		!p.occupancy.CanEnter(rf.c, cell.Level(to), p.entity, p.domain) {
		return 0, false
	}
	k := p.stepAt(rf, to)
	if !k.admits || !p.fitsFlight(from, rf, f, to, body) {
		return 0, false
	}
	return p.flightPrice(rf, f, to, k)
}

// fitsFlight says whether body takes the flight f from from to its other end on to, rf their
// cell: as wide as the flight at the most across its narrower side, no taller than the room it
// comes into, borne by the floor it steps onto
func (p *Finder) fitsFlight(from node, rf *read, f flight, to uint8, body *Body) bool {
	return (body.Size.X == 0 && body.Size.Y == 0 || min(body.Size.X, body.Size.Y) <= f.width) &&
		p.roomy(rf, to, body) && (!p.limited || p.within(from, rf, rf, to, *body))
}

// flightPrice is the price of the walk along f onto to, k the kind it steps onto there: the
// stretches that climb at the share their slope leaves, its landings at the level's
func (p *Finder) flightPrice(rf *read, f flight, to uint8, k step) (float64, bool) {
	length := float64(f.length)
	if !p.sloped {
		return length * k.rate, true
	}
	slope := float64(f.rise / f.climb)
	if to != f.storey+1 {
		slope = -slope
	}
	kind := p.kindOn(rf, to, false)
	share := p.stairs.Climb(rf.c, kind, cell.Level(to), p.domain, slope)
	if share <= 0 {
		return 0, false
	}
	if f.climb >= f.length {
		return length / share, true
	}
	level := p.stairs.Climb(rf.c, kind, cell.Level(to), p.domain, 0)
	if level <= 0 {
		return 0, false
	}
	return float64(f.climb)/share + float64(f.length-f.climb)/level, true
}

// classedFlights is flightsFrom for every class of h at once, stood the classes standing on
// from: each flight's step with the classes refusing it, those bigger than a cell among them
func (p *Finder) classedFlights(h *Hierarchy, from, prev node, rf *read, stood uint8,
	buf []graph.Transition[node]) []graph.Transition[node] {
	flights := p.flightsOf(rf)
	if flights == 0 || from.level == goal {
		return buf
	}
	for s := range uint8(cell.Storeys) {
		if flights&(1<<s) == 0 {
			continue
		}
		f := p.flightOf(rf, s)
		to, ok := f.other(from.level)
		if !ok || prev == (node{from.c, to}) {
			continue
		}
		if cost, refuses, ok := p.classedClimb(h, from, rf, f, to, stood); ok {
			buf = append(buf, graph.Transition[node]{To: node{from.c, to}, Cost: cost,
				Refuses: refuses})
		}
	}
	return buf
}

// classedFlightsInto is flightsInto for every class of h at once, as classedFlights has each
// step where it is taken
func (p *Finder) classedFlightsInto(h *Hierarchy, to, next node, rt *read,
	buf []graph.Transition[node]) []graph.Transition[node] {
	flights := p.flightsOf(rt)
	if flights == 0 || to.level == goal {
		return buf
	}
	for s := range uint8(cell.Storeys) {
		if flights&(1<<s) == 0 {
			continue
		}
		f := p.flightOf(rt, s)
		on, ok := f.other(to.level)
		from := node{to.c, on}
		if !ok || next == from {
			continue
		}
		stood := h.classesOn(from)
		if stood == 0 {
			continue
		}
		if cost, refuses, ok := p.classedClimb(h, from, rt, f, to.level, stood); ok {
			buf = append(buf, graph.Transition[node]{To: from, Cost: cost, Refuses: refuses})
		}
	}
	return buf
}

// classedClimb is climb for every class of h: what the walk costs and the classes refusing it;
// false where every class does
func (p *Finder) classedClimb(h *Hierarchy, from node, rf *read, f flight, to uint8,
	stood uint8) (float64, uint8, bool) {
	if !p.has(rf, to) || !p.occupancy.CanEnter(rf.c, cell.Level(to), p.entity, p.domain) {
		return 0, 0, false
	}
	k := p.stepAt(rf, to)
	if !k.admits {
		return 0, 0, false
	}
	refuses := h.all&^stood | h.footed
	for i := range h.classes {
		if refuses&(1<<i) == 0 && !p.fitsFlight(from, rf, f, to, &h.classes[i]) {
			refuses |= 1 << i
		}
	}
	if refuses == h.all {
		return 0, 0, false
	}
	cost, ok := p.flightPrice(rf, f, to, k)
	return cost, refuses, ok
}
