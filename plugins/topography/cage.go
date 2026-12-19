package topography

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

// Free reports whether nothing solid fills the point (x, y, z): the ground, but for the room
// over a floor sunk under it (over a map's own cells no nearer the ground than sunkCover), the
// water over it to the sea's level, the kind standing on its cell to its Height, a deck's slab.
func (r *Read) Free(x, y, z float32) bool {
	at := geom.NewVec(x, y)
	top := r.topAt(at)
	under := z < top
	free := !under
	brd := r.board()
	_, mapped := brd.Mapped()
	// the rooms standing on the ground, one over another a house's storeys: free in any, solid
	// under the lowest whatever the ground does
	housed, inRoom, lowest := false, false, f32.Inf(1)
	brd.DecksAt(at, func(_ cell.ID, f cell.Floor, deck float32) {
		switch {
		case f.Dug():
			roof := deck + f.Clear
			if mapped {
				roof = min(roof, top-r.sunkCover())
			}
			if under && z >= deck && z < roof {
				free = true
			}
		case f.Room():
			housed, lowest = true, min(lowest, deck)
			inRoom = inRoom || z >= deck && z < deck+f.Clear
		case f.Height > 0 && z < deck && z >= deck-max(f.Thickness, 1e-3):
			free = false
		}
	})
	switch {
	case inRoom:
		return true
	case housed && z < lowest:
		return false
	}
	return free
}

// sunkCover is how much ground stands over the room of a map's tube at the least, as its roof is
// drawn under the ground drawn, metres: a camera riding in a shallow tube stays in it
const sunkCover = 0.6

func (r *Read) sunkCover() float32 { return r.p.worldPlugin.Read(0).Scale().Units(sunkCover) }

// Span is the lowest and the highest the ground reaches.
func (r *Read) Span() (low, high float32) {
	l, h := r.p.relief.Extent()
	return l, h
}

// Grain is how far a line of sight may step near a deck and how thin the thinnest one is, or over
// a map's tube the ground's cover over its room where that is thinner; zero away from them.
func (r *Read) Grain(x, y float32) (step, thin float32) {
	brd := r.board()
	at := geom.NewVec(x, y)
	if brd.NearDeck(at) {
		step, thin = brd.NarrowestDeck()/2, brd.ThinnestDeck()
	}
	if _, mapped := brd.Mapped(); mapped && brd.Dug() {
		brd.DecksAt(at, func(_ cell.ID, f cell.Floor, deck float32) {
			cover := r.sunkCover()
			if f.Dug() && (thin == 0 || cover < thin) && deck+f.Clear > r.topAt(at)-cover {
				thin = cover
			}
		})
	}
	return step, thin
}

func (r *Read) topAt(at geom.Vec) float32 {
	top := r.p.relief.GroundAt(at)
	brd := r.board()
	if c, ok := brd.CellAt(at); ok {
		k := brd.Kind(c)
		top += k.Height
		// the sea lies at its level over the ground lower than it
		if k.Allows&cell.Water != 0 {
			top = max(top, 0)
		}
	}
	return top
}
