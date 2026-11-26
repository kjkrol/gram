package bridges

import (
	"math/bits"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/bridges/site"
)

type boardGround struct {
	brd     *board.BoardRead
	heights func(p geom.Vec) float32 // nil: flat at 0
	allows  cell.Domain
	laid    []site.Bridge // a level's, before its entities are
	outline []geom.Vec
}

var _ site.Ground = (*boardGround)(nil)

func newGround(brd *board.BoardRead, heights func(p geom.Vec) float32,
	allows cell.Domain) *boardGround {
	return &boardGround{brd: brd, heights: heights, allows: allows}
}

func (g *boardGround) Grid() grid.Grid { return g.brd.Grid }

func (g *boardGround) Heights(c cell.ID, dst []float32) []float32 {
	g.outline = g.brd.CellOutline(c, g.outline[:0])
	for _, p := range g.outline {
		dst = append(dst, g.at(p))
	}
	return dst
}

func (g *boardGround) at(p geom.Vec) float32 {
	if g.heights == nil {
		return 0
	}
	return g.heights(p)
}

func (g *boardGround) level(c cell.ID) float32 {
	var buf [6]float32
	hs := g.Heights(c, buf[:0])
	sum := float32(0)
	for _, h := range hs {
		sum += h
	}
	return sum / float32(len(hs))
}

func (g *boardGround) Takes(c cell.ID) bool {
	k := g.brd.Kind(c)
	return k.Allows&g.allows != 0 && !k.Solid
}

func (g *boardGround) Wet(c cell.ID) bool { return g.brd.Kind(c).Allows&cell.Water != 0 }

func (g *boardGround) Road(c cell.ID) cell.Links {
	if w := g.brd.Way(c); w.Runs() && w.Kind.Graded {
		return w.Links
	}
	return 0
}

func (g *boardGround) Bridged(c cell.ID) (site.Part, bool) {
	for _, b := range g.laid {
		switch {
		case c == b.From:
			return site.Part{Way: b.Way, Head: true}, true
		case c == b.To:
			// a bridge is laid on a lattice alone (site.Plan)
			l, _ := g.brd.Lattice()
			return site.Part{Way: l.Opposite(b.Way), Head: true}, true
		case slices.Contains(b.Spans, c):
			return site.Part{Way: b.Way}, true
		}
	}
	f := g.brd.Built(c).Floor
	if !f.Graded || f.Width <= 0 || f.Links == 0 {
		return site.Part{}, false
	}
	links := uint32(f.Links)
	return site.Part{Way: bits.TrailingZeros32(links), Head: bits.OnesCount32(links) == 1}, true
}
