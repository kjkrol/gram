package buildings

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

// half a leaf's thickness as it stops a body, and how far off its wall it hangs, in its widths
const (
	leafHalf = 0.04
	leafOff  = 0.02
)

// a door's leaf as it stands swung off its wall: the wall it is to a body, how high it reaches
// and the lowest of the buckets it lies in; the jamb it hangs on and how wide it is
type leafWall struct {
	wall        collide.FieldWall
	bottom, top float32
	first       [2]int32
	jamb        geom.Vec
	wide        float32
}

// leaves are the leaves swung off their walls, by their door's key and by the buckets of the
// plane they may reach, span a side: what the collision pushes bodies out of
type leaves struct {
	span  float32
	walls map[uint64]leafWall
	at    map[[2]int32][]uint64
}

var _ collision.Walled = (*leaves)(nil)

func (l *leaves) clear() {
	clear(l.walls)
	clear(l.at)
}

func (l *leaves) bucket(v float32) int32 { return int32(f32.Floor(v / l.span)) }

// hang stands the leaf of h as far open as it has swung, or takes it down where it is shut
func (l *leaves) hang(h *hinge) {
	_, hung := l.walls[h.Key]
	if h.Turn <= 0 {
		if hung {
			l.each(h, func(k [2]int32) { l.at[k] = without(l.at[k], h.Key) })
			delete(l.walls, h.Key)
		}
		return
	}
	if !hung {
		l.each(h, func(k [2]int32) { l.at[k] = append(l.at[k], h.Key) })
	}
	l.walls[h.Key] = leafWall{
		wall: collide.FieldWall{
			A:    h.Jamb,
			B:    h.Jamb.Add(scaled(h.swung(), h.Wide)),
			Half: leafHalf * h.Wide,
			Cell: h.Key,
			Open: collide.EndB,
		},
		bottom: h.Floor,
		top:    h.Floor + h.Tall,
		first:  [2]int32{l.bucket(h.Jamb.X - h.Wide), l.bucket(h.Jamb.Y - h.Wide)},
		jamb:   h.Jamb,
		wide:   h.Wide,
	}
}

// drop takes down the leaf of the door of that key, where one stands
func (l *leaves) drop(key uint64) {
	w, hung := l.walls[key]
	if !hung {
		return
	}
	h := hinge{Key: key, Jamb: w.jamb, Wide: w.wide}
	l.each(&h, func(k [2]int32) { l.at[k] = without(l.at[k], key) })
	delete(l.walls, key)
}

// each visits the buckets the leaf of h may reach as it swings
func (l *leaves) each(h *hinge, visit func([2]int32)) {
	for x := l.bucket(h.Jamb.X - h.Wide); x <= l.bucket(h.Jamb.X+h.Wide); x++ {
		for y := l.bucket(h.Jamb.Y - h.Wide); y <= l.bucket(h.Jamb.Y+h.Wide); y++ {
			visit([2]int32{x, y})
		}
	}
}

func without(ids []uint64, id uint64) []uint64 {
	for i, v := range ids {
		if v == id {
			ids[i] = ids[len(ids)-1]
			return ids[:len(ids)-1]
		}
	}
	return ids
}

// Walls visits the leaves a body spanning band may overlap within box, each once.
func (l *leaves) Walls(_ world.Layers, band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	if len(l.walls) == 0 {
		return
	}
	x0, y0 := l.bucket(box.TopLeft.X), l.bucket(box.TopLeft.Y)
	x1, y1 := l.bucket(box.BottomRight.X), l.bucket(box.BottomRight.Y)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, id := range l.at[[2]int32{x, y}] {
				w := l.walls[id]
				// in the first bucket the two share alone
				if x != max(x0, w.first[0]) || y != max(y0, w.first[1]) {
					continue
				}
				if !band.Meets(collision.Band{Bottom: w.bottom, Top: w.top}) {
					continue
				}
				if !visit(w.wall) {
					return
				}
			}
		}
	}
}
