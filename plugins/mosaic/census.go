package mosaic

import (
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// Census is a board counted on the ground's own diagram, every part of it laid in full: what
// a map maker holds a board to before keeping it.
type Census struct {
	// Kinds counts the board's cells by their kind, Bare those of them with no point of the
	// game's, the view's alone: no cell of the game's stands for them.
	Kinds [site.Kinds]int
	Bare  int
	// Unlaid counts the junctions of the ground the board lays no shape of, Rings the
	// roundabouts of the ground and Open those whose sectors close round no island.
	Unlaid int
	Rings  int
	Open   int
	// Pieces counts the cells in more than one piece, Over32 those with more than 32
	// neighbours; Most is the most neighbours a cell has.
	Pieces int
	Over32 int
	Most   int
	// Places counts the places sampled along the lanes' own lines, every half a metre where
	// their points stand, and Astray those lying in a cell of another.
	Places int
	Astray int
}

// CensusOf lays the ground of a map in full over width by height and counts its board, the
// network n saying what the board's cells are of: its stretches, junctions and roundabouts.
func CensusOf(m Map, n *roads.Network, width, height float32) (Census, error) {
	var c Census
	g := newGround(m, width, height, Config{}.filled())
	whole(g, full)
	for g.plane.Pending() {
		g.plane.Update(math.MaxInt)
	}
	b := g.board
	if m.level != nil {
		kept, err := m.level.BoardWithin(geom.NewAABB(geom.NewVec(0, 0),
			geom.NewVec(width, height)), site.Rules)
		if err != nil {
			return c, err
		}
		if b, err = boardRead(kept); err != nil {
			return c, err
		}
	}
	if b == nil {
		return c, nil
	}
	for _, cell := range b.Cells {
		c.Kinds[cell.Kind]++
	}
	ids, err := cellIDs(g, b)
	if err != nil {
		return c, err
	}
	c.Bare = len(b.Cells) - len(ids)
	var rings [][]geom.Vec
	var buf []uid.UID64
	for _, id := range ids {
		rings = g.plane.Rings(id, rings[:0])
		pieces := 0
		for _, r := range rings {
			if area2(r) > 0 {
				pieces++
			}
		}
		if pieces != 1 {
			c.Pieces++
		}
		buf = g.plane.Neighbours(id, buf[:0])
		c.Most = max(c.Most, len(buf))
		if len(buf) > 32 {
			c.Over32++
		}
	}
	laid := map[int]bool{}
	for _, cell := range b.Cells {
		if cell.Kind == site.Middle || cell.Kind == site.Sector {
			laid[cell.Junction] = true
		}
	}
	for ji, j := range n.Junctions {
		if j.Level != 0 {
			continue
		}
		if j.Refused != "" || len(j.Outline) < 3 || !laid[ji] {
			c.Unlaid++
		}
		if j.Ring != nil {
			c.Rings++
			if !closes(g, b, ids, ji, j) {
				c.Open++
			}
		}
	}
	c.Places, c.Astray = lanesAstray(g, b, ids, n)
	return c, nil
}

// whole has every part of the ground stand at a state, here and now
func whole(g *ground, s state) {
	for i := range g.parts {
		g.parts[i].want = s
	}
	g.order(true)
	g.turn(math.MaxInt)
}

// boardRead is a board read whole from a level's tiles, a group g's cell its Cells[g-1]
func boardRead(kept *mapfile.Board) (*site.Board, error) {
	b := &site.Board{}
	for _, p := range kept.Points {
		b.Points = append(b.Points, pointOf(p))
	}
	cells := slices.Clone(kept.Cells)
	slices.SortFunc(cells, func(a, b mapfile.BoardCell) int { return int(a.Group) - int(b.Group) })
	for k, c := range cells {
		if c.Group != uint32(k+1) {
			return nil, fmt.Errorf("mosaic: the board has no cell of the group %d", k+1)
		}
		b.Cells = append(b.Cells, site.Cell{Kind: site.Kind(c.Kind), Stretch: int(c.Stretch),
			Strip: int(c.Strip), Junction: int(c.Junction), Piece: int(c.Piece)})
	}
	return b, nil
}

// cellIDs is the cell of the game's on the plane of every group with a point of the game's
func cellIDs(g *ground, b *site.Board) (map[plane.Group]uid.UID64, error) {
	ids := map[plane.Group]uid.UID64{}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		if _, ok := ids[p.Group]; ok {
			continue
		}
		id, ok := g.plane.CellAt(p.At)
		if !ok {
			return nil, fmt.Errorf("mosaic: no cell where a point of %+v stands",
				b.Cells[p.Group-1])
		}
		ids[p.Group] = id
	}
	return ids, nil
}

func area2(r []geom.Vec) float64 {
	var a float64
	for k := range r {
		p, q := r[k], r[(k+1)%len(r)]
		a += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return a / 2
}

// closes reports whether a roundabout's sectors are each the next's neighbour and its
// island's, all round
func closes(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, ji int, j roads.Junction,
) bool {
	sectors := map[int]uid.UID64{}
	var island uid.UID64
	for k, c := range b.Cells {
		switch {
		case c.Junction != ji:
		case c.Kind == site.Sector:
			sectors[c.Piece] = ids[plane.Group(k+1)]
		case c.Kind == site.Island && len(j.Islands[c.Piece]) == len(j.Ring.Island):
			island = ids[plane.Group(k+1)]
		}
	}
	if len(sectors) != len(j.Ring.Cuts) || island == 0 {
		return false
	}
	var buf []uid.UID64
	for k := range len(sectors) {
		buf = g.plane.Neighbours(sectors[k], buf[:0])
		next, round := false, false
		for _, id := range buf {
			next = next || id == sectors[(k+1)%len(sectors)]
			round = round || id == island
		}
		if !next || !round {
			return false
		}
	}
	return true
}

// lanesAstray samples every lane's own line every half a metre where its points stand: how
// many places, and how many lie in a cell of another
func lanesAstray(
	g *ground, b *site.Board, ids map[plane.Group]uid.UID64, n *roads.Network,
) (places, astray int) {
	type strip struct{ stretch, strip int }
	mine := map[strip]map[uid.UID64]bool{}
	reach := map[strip][2]float32{}
	for gr, c := range b.Cells {
		if c.Kind != site.Lane {
			continue
		}
		k := strip{c.Stretch, c.Strip}
		if mine[k] == nil {
			mine[k] = map[uid.UID64]bool{}
			reach[k] = [2]float32{float32(math.Inf(1)), float32(math.Inf(-1))}
		}
		mine[k][ids[plane.Group(gr+1)]] = true
	}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn || p.Kind != site.Lane {
			continue
		}
		c := b.Cells[p.Group-1]
		k := strip{c.Stretch, c.Strip}
		s := along(n.Stretches[c.Stretch].Laid(), p.At)
		reach[k] = [2]float32{min(reach[k][0], s), max(reach[k][1], s)}
	}
	for k, cells := range mine {
		path := n.Stretches[k.stretch].Laid()
		off := n.Stretches[k.stretch].Across.Strips[k.strip].Offset
		for s := reach[k][0]; s <= reach[k][1]; s += 0.5 {
			at, ok := beside(path, s, off)
			if !ok {
				continue
			}
			places++
			if id, _ := g.plane.CellAt(at); !cells[id] {
				astray++
			}
		}
	}
	return places, astray
}

// along is how far along a path the place nearest at lies
func along(path []geom.Vec, at geom.Vec) float32 {
	best, out := math.Inf(1), float32(0)
	var run float32
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		t := max(0, min(1, ((at.X-a.X)*d.X+(at.Y-a.Y)*d.Y)/(l*l)))
		e := at.Sub(geom.NewVec(a.X+t*d.X, a.Y+t*d.Y))
		if dd := math.Hypot(float64(e.X), float64(e.Y)); dd < best {
			best, out = dd, run+t*l
		}
		run += l
	}
	return out
}

// beside is the place off to a path's left at s along it, none where the path turns sharply
// there: a lane's line is read where the way it runs over a metre and over three agree
func beside(path []geom.Vec, s, off float32) (geom.Vec, bool) {
	point := func(s float32) geom.Vec {
		var run float32
		for k := 1; k < len(path); k++ {
			d := path[k].Sub(path[k-1])
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if run+l >= s || k == len(path)-1 {
				t := max(0, min(1, (s-run)/l))
				return geom.NewVec(path[k-1].X+t*d.X, path[k-1].Y+t*d.Y)
			}
			run += l
		}
		return path[0]
	}
	way := func(span float32) (float32, float32) {
		d := point(s + span).Sub(point(s - span))
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		return d.X / l, d.Y / l
	}
	x1, y1 := way(0.5)
	x3, y3 := way(1.5)
	if x1*x3+y1*y3 < 0.7 {
		return geom.Vec{}, false
	}
	at := point(s)
	return geom.NewVec(at.X-y1*off, at.Y+x1*off), true
}
