package mosaic

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
)

const (
	// the tolerances a road lies in full up to, the game's, with its own fine points up to
	// detailed, and plainly from
	fullUpTo = 1
	detailed = 0.25
	plainly  = 1.5
	// how far the ground between the game's cells may lie from the map's heights: a board
	// needs few cells, and the picture has its own points for the hills
	within = 4
	// the side of the plane's own buckets
	bucket = 10
)

// originOf is the plane's origin of the n-th thing laid, of a kind: the kind in its low bits
func originOf(n uint64, k Kind) plane.Origin { return plane.Origin(n+1)<<3 | plane.Origin(k) }

func kindOf(tag uint64) Kind { return Kind(tag & 7) }

// shownAs is the kind of surface a point of the board is drawn as
func shownAs(k site.Kind) Kind {
	switch k {
	case site.Lane:
		return Carriageway
	case site.Pavement:
		return Pavement
	case site.Verge, site.Island:
		return Verge
	case site.Bank:
		return Roadside
	}
	return Crossing
}

// laying is what a part of the ground is made of, worked out apart from the plane and put
// into it step by step: the terrain's points, then the masks and the board's points by kind
type laying struct {
	terrain []plane.Point
	steps   []step
}

// step is a mask over the terrain, or the points of a kind
type step struct {
	kind    Kind
	outline []geom.Vec
	points  []plane.Point
	mask    bool
}

func (l *laying) points() int {
	n := len(l.terrain)
	for _, s := range l.steps {
		n += len(s.points)
	}
	return n
}

// layBoard lays the map's roads as the board, once, and gives each part the board's points that
// lie in it and the masks that reach it: a cell may lie in several parts
func (g *ground) layBoard() {
	if g.m.Roads == nil {
		return
	}
	m := g.m
	g.board = site.Lay(m.Roads, site.Config{
		Ground: m.Ground,
		Far:    m.Far,
		// the ground's own points of the game's on the sparser rungs alone, as the outline
		// has them: the finer are asked of a part as it is laid in full
		Terrain: func(area geom.AABB) []plane.Point {
			var out []plane.Point
			for _, p := range plane.Coarse(area, m.Apart, m.Seed, m.Ground, m.Rungs,
				min(outlineFrom, m.Rungs-1)) {
				if p.Keep >= within {
					out = append(out, p)
				}
			}
			return out
		},
		Area:   geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height)),
		Keep:   fullUpTo,
		Detail: detailed,
		Plain:  plainly,
	})
	for i, p := range g.board.Points {
		at := &g.parts[g.partAt(p.At)]
		at.points = append(at.points, i)
	}
	for i, p := range g.board.Plain {
		at := &g.parts[g.partAt(p.At)]
		at.plain = append(at.plain, i)
	}
	for i, outline := range g.board.Masks {
		lo, hi := outline[0], outline[0]
		for _, v := range outline {
			lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
			hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
		}
		for k := range g.parts {
			b := g.parts[k].box
			if lo.X <= b.BottomRight.X && hi.X >= b.TopLeft.X && lo.Y <= b.BottomRight.Y &&
				hi.Y >= b.TopLeft.Y {
				g.parts[k].masks = append(g.parts[k].masks, i)
			}
		}
	}
}

// roads are the steps that lay a part's roads at a state: the masks, then in full the
// board's points and the roads told plainly, in outline those alone
func (g *ground) roads(p *part, s state) []step {
	if g.board == nil {
		return nil
	}
	var steps []step
	for _, i := range p.masks {
		steps = append(steps, step{outline: g.board.Masks[i], mask: true})
	}
	var by [Kinds][]plane.Point
	if s == full {
		for _, i := range p.points {
			pt := g.board.Points[i]
			by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
		}
	}
	for _, i := range p.plain {
		pt := g.board.Plain[i]
		by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
	}
	for k, pts := range by {
		if len(pts) > 0 {
			steps = append(steps, step{kind: Kind(k), points: pts})
		}
	}
	return steps
}
