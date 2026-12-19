package cell

import "github.com/kjkrol/aabbworld/geom"

// Doorways are where a room's Floor, on the entity beside it, opens through the Links leading on
// into the rooms of its storey: the first Count of Ways, each its own way. The zero Doorways
// tells none, each such link opening across the middle of its edge.
type Doorways struct {
	Ways  [MaxDoorways]Doorway
	Count uint8
}

// Doorway is an opening of a room's floor into the neighbour of its cell its Way leads to,
// across their edge from A to B, seen from the cell's middle.
type Doorway struct {
	A, B geom.Vec
	Way  uint8
}

// MaxDoorways is how many doorways a room's floor tells at the most.
const MaxDoorways = 16

// Of is the doorway of d its link way leads by; false where d tells none.
func (d *Doorways) Of(way int) (Doorway, bool) {
	for _, w := range d.Ways[:min(int(d.Count), MaxDoorways)] {
		if int(w.Way) == way {
			return w, true
		}
	}
	return Doorway{}, false
}

// Add tells the doorway w, its way's last told kept; false where d tells MaxDoorways already.
func (d *Doorways) Add(w Doorway) bool {
	for k := range d.Ways[:d.Count] {
		if d.Ways[k].Way == w.Way {
			d.Ways[k] = w
			return true
		}
	}
	if d.Count >= MaxDoorways {
		return false
	}
	d.Ways[d.Count] = w
	d.Count++
	return true
}
