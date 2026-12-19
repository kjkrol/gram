package terrain

import (
	"cmp"
	"hash/maphash"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// the doorways an entity standing on a cell tells its room's floor of a storey opens by
type doorwaySite struct {
	cell     cell.ID
	storey   uint8
	doorways cell.Doorways
}

func byDoorways(a, b doorwaySite) int {
	return cmp.Or(cmp.Compare(a.cell, b.cell), cmp.Compare(a.storey, b.storey))
}

// doorways has the doorways the entities walked this step tell their cells' rooms open by, where
// they changed since the last: one set a storey of a cell, every cell that had or has one touched
func (s *builtSystem) doorways() {
	if len(s.doored) == 0 && len(s.dooredWalked) == 0 {
		return
	}
	if slices.Equal(s.doored, s.dooredWalked) {
		return
	}
	s.dooredWalked = append(s.dooredWalked[:0], s.doored...)
	slices.SortStableFunc(s.doored, byDoorways)
	s.doored = slices.CompactFunc(s.doored, func(a, b doorwaySite) bool {
		return byDoorways(a, b) == 0
	})
	if slices.Equal(s.doored, s.dooredLast) {
		return
	}
	s.cells.layDoorways(s.doored, s.dooredLast)
	s.dooredLast = append(s.dooredLast[:0], s.doored...)
}

// layDoorways lays the doorways now in place of before, touching every cell of either
func (t *Cells) layDoorways(now, before []doorwaySite) {
	if len(now) > 0 && t.doorAt == nil {
		t.doorAt = make([]int32, t.grid.CellCount())
	}
	for _, c := range t.doorCells {
		if i, ok := t.Ordinal(c); ok {
			t.doorAt[i] = 0
		}
	}
	t.doors, t.doorCells = t.doors[:0], t.doorCells[:0]
	for _, d := range now {
		i, ok := t.Ordinal(d.cell)
		if !ok {
			continue
		}
		if t.doorAt[i] == 0 {
			t.doors = append(t.doors, [cell.Storeys]cell.Doorways{})
			t.doorCells = append(t.doorCells, d.cell)
			t.doorAt[i] = int32(len(t.doors))
		}
		t.doors[t.doorAt[i]-1][d.storey] = d.doorways
	}
	t.doored = len(now)
	for _, d := range before {
		t.touch(d.cell)
	}
	for _, d := range now {
		t.touch(d.cell)
	}
	t.version++
}

// Doorway is the doorway c's room on its storey s opens by into its way-th neighbour, its ends
// in the world; false where none is told.
func (r *Read) Doorway(c cell.ID, s uint8, way int) (a, b geom.Vec, ok bool) {
	t := r.t
	if t.doored == 0 || s >= cell.Storeys {
		return a, b, false
	}
	i, in := t.Ordinal(c)
	if !in || t.doorAt[i] == 0 {
		return a, b, false
	}
	d, ok := t.doors[t.doorAt[i]-1][s].Of(way)
	if !ok {
		return a, b, false
	}
	m := t.grid.CellCenter(c)
	return d.A.Add(m), d.B.Add(m), true
}

// Doorways reports whether a room of any cell tells the doorways it opens by.
func (r *Read) Doorways() bool { return r.t.doored > 0 }

// doorsOf is a number of the doorways the rooms of the cell of ordinal i tell, 0 for none
func (t *Cells) doorsOf(i int) uint64 {
	if t.doored == 0 || t.doorAt[i] == 0 {
		return 0
	}
	return maphash.Comparable(t.hashing, t.doors[t.doorAt[i]-1])
}
