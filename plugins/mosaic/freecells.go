package mosaic

import (
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// freeing is the step that cuts the ground buildings stand on, a seam for the tests
var freeing = (*baking).freeCells

// freeLoss is the least of a ground's cell, square metres, the buildings' outlines take for it
// to be cut: a wall standing on its edge takes a sliver of the slack alone
const freeLoss = 0.1

// freeCut is a ground's own cell cut into its pieces free of buildings, the cell's own record
// the largest's, and the neighbours it had
type freeCut struct {
	pieces []freePiece
	cells  []*baked
	was    []mapfile.Neighbour
}

// freeCells cuts every ground's own cell a building stands on into its pieces free of buildings,
// returning those numbered from next on and how many links roadNears left out: the largest
// keeps the cell's record and number. Each piece is a neighbour of the others across the
// stretches they share, and of the cell's old neighbours, or their pieces, beside it.
func (k *baking) freeCells(all []*baked, next uint32) ([]*baked, int, error) {
	on := k.m.on
	if on == nil {
		return nil, 0, nil
	}
	built := map[[2]int32][]int{}
	var outlines [][]geom.Vec
	for i := range on.Plazas {
		if p := &on.Plazas[i]; p.Building >= 0 {
			for _, sq := range roadSquares(boxOf(p.Outline)) {
				built[sq] = append(built[sq], len(outlines))
			}
			outlines = append(outlines, p.Outline)
		}
	}
	if len(outlines) == 0 {
		return nil, 0, nil
	}
	relief, _ := k.m.unheld()
	anchors := map[geom.Vec]bool{}
	byID := map[uint32]*baked{}
	for _, g := range all {
		anchors[g.cell.Anchor], byID[g.cell.ID] = true, g
	}
	cuts := map[uint32]*freeCut{}
	var order []uint32
	var out []*baked
	for _, g := range all {
		c := &g.cell
		if c.Stretch >= 0 || c.Junction >= 0 || c.Walled || len(c.Rings) != 1 {
			continue
		}
		seen := map[int]bool{}
		var near [][]geom.Vec
		for _, sq := range roadSquares(c.Box) {
			for _, b := range built[sq] {
				if !seen[b] {
					seen[b] = true
					near = append(near, outlines[b])
				}
			}
		}
		if len(near) == 0 {
			continue
		}
		ring := make([]geom.Vec, len(c.Rings[0]))
		for i, corner := range c.Rings[0] {
			ring[i] = corner.At
		}
		pieces, _, err := freeOf(ring, near)
		if err != nil {
			return nil, 0, fmt.Errorf("mosaic: the ground's cell at %v: %w", c.Anchor, err)
		}
		whole, free := math.Abs(area2(ring)), 0.0
		for _, p := range pieces {
			free += area2(p.ring)
		}
		// a cell built over whole stays as it was, under the buildings
		if whole-free < freeLoss || len(pieces) == 0 {
			continue
		}
		// the pieces turn as the cell does, their stretches' ends the way their outlines run
		if area2(ring) < 0 {
			for i := range pieces {
				p := &pieces[i]
				slices.Reverse(p.ring)
				for j := range p.portals {
					p.portals[j].ends[0], p.portals[j].ends[1] = p.portals[j].ends[1],
						p.portals[j].ends[0]
				}
				for j := range p.rims {
					p.rims[j][0], p.rims[j][1] = p.rims[j][1], p.rims[j][0]
				}
			}
		}
		largest := 0
		for i, p := range pieces {
			if math.Abs(area2(p.ring)) > math.Abs(area2(pieces[largest].ring)) {
				largest = i
			}
		}
		fc := &freeCut{pieces: pieces, cells: make([]*baked, len(pieces)), was: c.Neighbours}
		parent := *c
		for i, p := range pieces {
			cell := mapfile.Cell{Kind: parent.Kind, Stretch: -1, Strip: -1, Junction: -1,
				Piece: parent.Piece}
			corners := make([]mapfile.Corner, len(p.ring))
			for q, at := range p.ring {
				corners[q] = mapfile.Corner{At: at, Height: freeHeight(parent.Rings[0], at, relief)}
			}
			cell.Rings = [][]mapfile.Corner{corners}
			cell.Box = boxOf(p.ring)
			cell.Middle = freeMiddle(p.ring)
			cell.Height = relief(cell.Middle)
			if i == largest {
				cell.ID, cell.Anchor = parent.ID, parent.Anchor
				g.cell = cell
				fc.cells[i] = g
				continue
			}
			cell.ID, cell.Anchor = next, cell.Middle
			if anchors[cell.Anchor] {
				return nil, 0, fmt.Errorf("mosaic: two cells of the game's anchored at %v",
					cell.Anchor)
			}
			anchors[cell.Anchor] = true
			next++
			b := &baked{cell: cell}
			fc.cells[i], byID[cell.ID] = b, b
			out = append(out, b)
		}
		cuts[parent.ID] = fc
		order = append(order, parent.ID)
	}
	full := 0
	link := func(a, b *baked, ends [2]geom.Vec, kerb float32, width float32) {
		if len(a.cell.Neighbours) >= roadNears || len(b.cell.Neighbours) >= roadNears {
			full++
			return
		}
		a.cell.Neighbours = append(a.cell.Neighbours, mapfile.Neighbour{ID: b.cell.ID,
			Portal: ends, Kerb: kerb, Width: width})
		b.cell.Neighbours = append(b.cell.Neighbours, mapfile.Neighbour{ID: a.cell.ID,
			Portal: [2]geom.Vec{ends[1], ends[0]}, Kerb: -kerb, Width: width})
	}
	for _, id := range order {
		fc := cuts[id]
		for i, p := range fc.pieces {
			for _, w := range p.portals {
				if w.to > i {
					link(fc.cells[i], fc.cells[w.to], w.ends, 0, w.width)
				}
			}
		}
	}
	for _, id := range order {
		fc := cuts[id]
		for _, nb := range fc.was {
			o := byID[nb.ID]
			if o == nil {
				continue
			}
			if oc := cuts[nb.ID]; oc != nil {
				if nb.ID < id {
					continue
				}
				for i, p := range fc.pieces {
					for j, q := range oc.pieces {
						if ends, long := freeBeside(p.rims, q.rims); long > 0 {
							link(fc.cells[i], oc.cells[j], ends, nb.Kerb, float32(long))
						}
					}
				}
				continue
			}
			// the first piece beside an old neighbour takes the cell's place among its neighbours
			back := slices.IndexFunc(o.cell.Neighbours, func(n mapfile.Neighbour) bool {
				return n.ID == id
			})
			if back < 0 {
				continue
			}
			o.cell.Neighbours = slices.Delete(o.cell.Neighbours, back, back+1)
			var edges [][2]geom.Vec
			for _, r := range o.cell.Rings {
				for q, corner := range r {
					edges = append(edges, [2]geom.Vec{corner.At, r[(q+1)%len(r)].At})
				}
			}
			before := len(o.cell.Neighbours)
			for i, p := range fc.pieces {
				if ends, long := freeBeside(p.rims, edges); long > 0 {
					link(fc.cells[i], o, ends, nb.Kerb, float32(long))
				}
			}
			if len(o.cell.Neighbours) > before {
				first := o.cell.Neighbours[before]
				o.cell.Neighbours = slices.Delete(o.cell.Neighbours, before, before+1)
				o.cell.Neighbours = slices.Insert(o.cell.Neighbours, back, first)
			}
		}
	}
	return out, full, nil
}

// freeBeside is the longest stretch along which an edge of one run lies against an edge of the
// other, its ends the way the first runs, and how long it is; 0 where none does
func freeBeside(a, b [][2]geom.Vec) (ends [2]geom.Vec, long float64) {
	for _, e := range a {
		for _, f := range b {
			if u, v, ok := freeAlong(e[0], e[1], f[0], f[1], -1); ok {
				if l := dist64(u, v); l > long {
					ends, long = [2]geom.Vec{u, v}, l
				}
			}
		}
	}
	return ends, long
}

// freeMiddle is where a convex ring's area is centred
func freeMiddle(ring []geom.Vec) geom.Vec {
	o := ring[0]
	var cx, cy, a float64
	for i := 1; i+1 < len(ring); i++ {
		p, q := ring[i].Sub(o), ring[i+1].Sub(o)
		t := float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
		cx += t * float64(p.X+q.X) / 3
		cy += t * float64(p.Y+q.Y) / 3
		a += t
	}
	if a == 0 {
		return o
	}
	return geom.NewVec(o.X+float32(cx/a), o.Y+float32(cy/a))
}

// freeHeight is how high the ground stands at a corner of a piece: as the cell's outline has it
// where the corner lies on it, else as the map's ground
func freeHeight(outline []mapfile.Corner, at geom.Vec, relief func(geom.Vec) float32) float32 {
	for q, a := range outline {
		b := outline[(q+1)%len(outline)]
		d := b.At.Sub(a.At)
		l2 := float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y)
		if l2 == 0 {
			continue
		}
		e := at.Sub(a.At)
		t := (float64(e.X)*float64(d.X) + float64(e.Y)*float64(d.Y)) / l2
		if t < 0 || t > 1 {
			continue
		}
		off := math.Abs(float64(e.X)*float64(d.Y)-float64(e.Y)*float64(d.X)) / math.Sqrt(l2)
		if off < freeMeet {
			return a.Height + (b.Height-a.Height)*float32(t)
		}
	}
	return relief(at)
}
