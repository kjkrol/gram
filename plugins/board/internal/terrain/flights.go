package terrain

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/uid"
)

// a flight of steps an entity standing on a cell leads onto its floor of a storey by
type flightSite struct {
	cell   cell.ID
	storey uint8
	stair  cell.Stair
	id     uid.UID64
}

func byFlight(a, b flightSite) int {
	return cmp.Or(cmp.Compare(a.cell, b.cell), cmp.Compare(a.storey, b.storey))
}

// flights has the flights of the entities walked this step lead onto their cells' floors, where
// they changed since the last: one a storey of a cell, the first an entity walked, every cell
// that had or has one touched
func (s *builtSystem) flights() {
	if len(s.flown) == 0 && len(s.flownWalked) == 0 {
		return
	}
	if slices.Equal(s.flown, s.flownWalked) {
		return
	}
	s.flownWalked = append(s.flownWalked[:0], s.flown...)
	slices.SortStableFunc(s.flown, byFlight)
	s.flown = slices.CompactFunc(s.flown, func(a, b flightSite) bool { return byFlight(a, b) == 0 })
	if slices.EqualFunc(s.flown, s.flownLast, func(a, b flightSite) bool {
		return a.cell == b.cell && a.storey == b.storey && a.stair == b.stair
	}) {
		return
	}
	for _, f := range s.flown {
		if err := f.stair.Check(); err != nil {
			panic(fmt.Sprintf("board: entity %d's flight of steps onto storey %d: %v", f.id,
				f.storey, err))
		}
	}
	s.cells.layFlights(s.flown, s.flownLast)
	s.flownLast = append(s.flownLast[:0], s.flown...)
}

// layFlights lays the flights now in place of before, touching every cell of either
func (t *Cells) layFlights(now, before []flightSite) {
	if len(now) > 0 && t.flightAt == nil {
		t.flightAt = make([]int32, t.grid.CellCount())
	}
	for _, c := range t.flightCells {
		if i, ok := t.Ordinal(c); ok {
			t.flightAt[i] = 0
		}
	}
	t.flights, t.flightCells = t.flights[:0], t.flightCells[:0]
	for _, f := range now {
		i, ok := t.Ordinal(f.cell)
		if !ok {
			continue
		}
		if t.flightAt[i] == 0 {
			t.flights = append(t.flights, [cell.Storeys]cell.Stair{})
			t.flightCells = append(t.flightCells, f.cell)
			t.flightAt[i] = int32(len(t.flights))
		}
		t.flights[t.flightAt[i]-1][f.storey] = f.stair
	}
	t.stairs = len(now)
	for _, f := range before {
		t.touch(f.cell)
	}
	for _, f := range now {
		t.touch(f.cell)
	}
	t.version++
}

// Flights reports whether a floor of any cell is come onto by a flight of steps.
func (r *Read) Flights() bool { return r.t.stairs > 0 }

// Flight is the flight of steps c's floor of storey s is come onto by; nil where none is.
func (r *Read) Flight(c cell.ID, s uint8) *cell.Stair {
	t := r.t
	if t.stairs == 0 || s >= cell.Storeys {
		return nil
	}
	i, ok := t.Ordinal(c)
	if !ok || t.flightAt[i] == 0 {
		return nil
	}
	if st := &t.flights[t.flightAt[i]-1][s]; st.Runs() {
		return st
	}
	return nil
}

// FlightsOver are how far along each of c's flights p lies, by the storey it leads onto, and
// the storeys of the flights p lies on, a bit a storey.
func (r *Read) FlightsOver(c cell.ID, p geom.Vec) (along [cell.Storeys]float32, on uint8) {
	t := r.t
	if t.stairs == 0 {
		return along, 0
	}
	i, ok := t.Ordinal(c)
	if !ok || t.flightAt[i] == 0 {
		return along, 0
	}
	q := t.local(c, p)
	flights := &t.flights[t.flightAt[i]-1]
	for k := range flights {
		if a, ok := flights[k].Along(q); ok {
			along[k], on = a, on|1<<k
		}
	}
	return along, on
}
