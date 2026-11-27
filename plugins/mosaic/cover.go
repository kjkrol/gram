package mosaic

import (
	"fmt"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/render"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// covers is how many covers a level keeps at the most: a cell's kind and a surface's are bytes
const covers = math.MaxUint8 - int(CoverCell) + 1

// coverOf is the kind of a cell of the ground's own: the cover Baking.Cover tells it, else the
// ground's own
func (k *baking) coverOf(c mapfile.Cell) (uint8, error) {
	if k.b.Cover == nil {
		return GroundCell, nil
	}
	n := k.b.Cover(c)
	switch {
	case n == 0:
		return GroundCell, nil
	case int(n) > covers:
		return 0, fmt.Errorf("mosaic: the cell at %v lies under the cover %d, past the %d a "+
			"level keeps", c.Anchor, n, covers)
	}
	return CoverCell + n - 1, nil
}

// surfaceOf is the surface a cell's ground is drawn as where its own point lies in a cell of a
// kind: a cover's own, else the ground's
func surfaceOf(kind uint8) Kind {
	if kind < CoverCell {
		return Ground
	}
	return Kinds + Kind(kind-CoverCell)
}

// taking is the shade a surface takes: a cover's the ground's
func taking(takes [Kinds]render.Taking, k Kind) render.Taking {
	if k >= Kinds {
		k = Ground
	}
	return takes[k]
}

// outlineOf is a cell's outline as a level keeps it, its rings round its pieces, each corner
// with the ground's height on the cell's side, the box round them and its anchor at, and
// whether every corner lies at zero or under
func outlineOf(p *plane.Plane, rings [][]geom.Vec, at geom.Vec) ([][]mapfile.Corner, geom.AABB,
	bool) {
	sign := turning(rings)
	lo, hi := at, at
	low := true
	var out [][]mapfile.Corner
	for _, r := range rings {
		ring := make([]mapfile.Corner, len(r))
		for j, u := range r {
			prev, next := r[(j+len(r)-1)%len(r)], r[(j+1)%len(r)]
			in := inward(prev, u, sign).add(inward(u, next, sign))
			h, _ := p.HeightAt(in.from(u, nudge))
			ring[j] = mapfile.Corner{At: u, Height: h}
			low = low && h <= 0
			lo = geom.NewVec(min(lo.X, u.X), min(lo.Y, u.Y))
			hi = geom.NewVec(max(hi.X, u.X), max(hi.Y, u.Y))
		}
		out = append(out, ring)
	}
	return out, geom.NewAABB(lo, hi), low
}

// pointsOf is where the cell each triangle of a surface draws has its point: a fan's first
// corner, and a face down a step its cell's, the fan's before it
func pointsOf(s lib.Mesh) []geom.Vec {
	out := make([]geom.Vec, s.Triangles())
	fan := -1
	for t := range out {
		p := s.Positions[9*t : 9*t+3]
		if fan >= 0 {
			if f := s.Positions[9*fan+3 : 9*fan+6]; p[0] == f[0] && p[1] == f[1] && p[2] == f[2] {
				out[t] = out[fan]
				continue
			}
		}
		fan = t
		out[t] = geom.NewVec(p[0], p[1])
	}
	return out
}

// covering is a window's plane drawn with the covers of the game's cells: those anchored in its
// core as found, the rest told as the core's are, at the standard scale
type covering struct {
	k      *baking
	p      *plane.Plane
	groups map[uid.UID64]plane.Group
	found  map[geom.Vec]uint8
	of     map[uid.UID64]uint8
	rings  [][]geom.Vec
}

func (k *baking) covering(p *plane.Plane, groups map[uid.UID64]plane.Group,
	cells []baked) *covering {
	w := &covering{k: k, p: p, groups: groups, found: map[geom.Vec]uint8{},
		of: map[uid.UID64]uint8{}}
	for _, c := range cells {
		w.found[c.cell.Anchor] = c.cell.Kind
	}
	return w
}

// kinds is the surface each triangle of s is drawn as: the ground's own as the cover of the
// game's cell its own cell's point lies in, the rest as laid
func (w *covering) kinds(s lib.Mesh) ([]Kind, error) {
	out := make([]Kind, s.Triangles())
	at := pointsOf(s)
	for t := range out {
		if out[t] = kindOf(s.Tags[t]); out[t] != Ground {
			continue
		}
		id, ok := w.p.CellAt(at[t])
		if !ok {
			continue
		}
		kind, err := w.kindOf(id)
		if err != nil {
			return nil, err
		}
		out[t] = surfaceOf(kind)
	}
	return out, nil
}

// kindOf is a game's cell's kind as a level keeps it, but a board's: none of the ground's
func (w *covering) kindOf(id uid.UID64) (uint8, error) {
	if kind, ok := w.of[id]; ok {
		return kind, nil
	}
	if w.groups[id] > 0 {
		return 0, nil
	}
	_, at, _ := w.p.Outline(id)
	kind, ok := w.found[at]
	if !ok {
		w.rings = w.p.Rings(id, w.rings[:0])
		c := mapfile.Cell{Stretch: -1, Strip: -1, Junction: -1, Piece: -1, Anchor: at,
			Kind: GroundCell}
		var low bool
		c.Rings, c.Box, low = outlineOf(w.p, w.rings, at)
		kind = SeaCell
		if !low {
			c.Middle = middleOf(nil, w.rings, c.Box, at)
			c.Height, _ = w.p.HeightAt(c.Middle)
			var err error
			if kind, err = w.k.coverOf(c); err != nil {
				return 0, err
			}
		}
	}
	w.of[id] = kind
	return kind, nil
}

// afarSide is the side of the squares the cells under the ground told from afar are found by,
// metres
const afarSide = 64

// coveredAfar is the ground told from afar drawn with the covers of the level's cells: a
// triangle of the ground's own as the cover of the cell its own point lies in; nil without
// Baking.Cover
type coveredAfar struct {
	cells []*mapfile.Cell
	by    map[[2]int32][]int32
}

func (k *baking) coveredAfar() *coveredAfar {
	if k.b.Cover == nil {
		return nil
	}
	a := &coveredAfar{by: map[[2]int32][]int32{}}
	for _, cs := range k.cells {
		for i := range cs {
			c := &cs[i].cell
			if c.Kind < CoverCell {
				continue
			}
			n := int32(len(a.cells))
			a.cells = append(a.cells, c)
			lo, hi := squareOf(c.Box.TopLeft), squareOf(c.Box.BottomRight)
			for y := lo[1]; y <= hi[1]; y++ {
				for x := lo[0]; x <= hi[0]; x++ {
					a.by[[2]int32{x, y}] = append(a.by[[2]int32{x, y}], n)
				}
			}
		}
	}
	return a
}

func squareOf(at geom.Vec) [2]int32 {
	return [2]int32{int32(math.Floor(float64(at.X / afarSide))),
		int32(math.Floor(float64(at.Y / afarSide)))}
}

// kinds is the surface each triangle of s is drawn as; nil, those it was laid as
func (a *coveredAfar) kinds(s lib.Mesh) []Kind {
	if a == nil {
		return nil
	}
	out := make([]Kind, s.Triangles())
	at := pointsOf(s)
	for t := range out {
		if out[t] = kindOf(s.Tags[t]); out[t] != Ground {
			continue
		}
		for _, n := range a.by[squareOf(at[t])] {
			if c := a.cells[n]; holds(c.Box, geom.NewAABB(at[t], at[t])) && inCell(c, at[t]) {
				out[t] = surfaceOf(c.Kind)
				break
			}
		}
	}
	return out
}

// inCell reports whether a place lies in a cell's outline, its rings by the even-odd rule
func inCell(c *mapfile.Cell, at geom.Vec) bool {
	in := false
	for _, r := range c.Rings {
		for j, u := range r {
			v := r[(j+1)%len(r)].At
			if (u.At.Y > at.Y) != (v.Y > at.Y) &&
				at.X < u.At.X+(at.Y-u.At.Y)*(v.X-u.At.X)/(v.Y-u.At.Y) {
				in = !in
			}
		}
	}
	return in
}
