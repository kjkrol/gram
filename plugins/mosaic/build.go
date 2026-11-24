package mosaic

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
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

// kindBits are the low bits of an origin the kind of what is laid takes
const kindBits = 4

// originOf is the plane's origin of the n-th thing laid, of a kind: the kind in its low bits
func originOf(n uint64, k Kind) plane.Origin {
	return plane.Origin(n+1)<<kindBits | plane.Origin(k)
}

func kindOf(tag uint64) Kind { return Kind(tag & (1<<kindBits - 1)) }

// shownAs is the kind of surface a point of the board is drawn as
func shownAs(k site.Kind) Kind {
	switch k {
	case site.Lane:
		return Carriageway
	case site.Pavement:
		return Pavement
	case site.Square, site.Pedestrian:
		return Square
	case site.Verge, site.Island:
		return Verge
	case site.Separator, site.Islet:
		return Separator
	case site.Bank:
		return Roadside
	case site.Footway:
		return Footway
	case site.Green:
		return Green
	case site.Track:
		return Track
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

// the rules run where a level carries no board of its own, which the tests of a level that
// does hold to running none
var (
	networkOf = func(l *mapfile.File, features []mapfile.Feature) (*roads.Network, error) {
		return roads.NewNetwork(features, roads.TableOf(l))
	}
	layOf = site.Lay
)

// Lay is the board the map's roads are laid as over a ground width by height, as the ground
// lays it where its level carries none: what a map maker keeps in the level's tiles. A map of
// no roads has none.
func (m Map) Lay(width, height float32) *site.Board {
	if m.Roads == nil {
		return nil
	}
	m = m.filled()
	return layOf(m.Roads, site.Config{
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
		Area:   geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)),
		Keep:   fullUpTo,
		Detail: detailed,
		Plain:  plainly,
	})
}

// layBoard lays the map's roads as the board, once, and gives each part the board's points that
// lie in it and the masks that reach it: a cell may lie in several parts. A board the level's
// tiles carry is read a part at a time instead.
func (g *ground) layBoard() {
	if g.board = g.m.Lay(g.width, g.height); g.board == nil {
		return
	}
	for i, p := range g.board.Points {
		at := &g.parts[g.partAt(p.At)]
		at.points = append(at.points, i)
	}
	for i, p := range g.board.Plain {
		at := &g.parts[g.partAt(p.At)]
		at.plain = append(at.plain, i)
	}
	for i, outline := range g.board.Masks {
		for k := range g.parts {
			if reaches(outline, g.parts[k].box) {
				g.parts[k].masks = append(g.parts[k].masks, i)
			}
		}
	}
}

// reaches reports whether an outline's box and another box overlap, their edges counted
func reaches(outline []geom.Vec, b geom.AABB) bool {
	lo, hi := outline[0], outline[0]
	for _, v := range outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return lo.X <= b.BottomRight.X && hi.X >= b.TopLeft.X && lo.Y <= b.BottomRight.Y &&
		hi.Y >= b.TopLeft.Y
}

// partBoard is what of the board a part holds: its points in full, its roads told plainly and
// the masks reaching it, in the board's order
type partBoard struct {
	points, plain []site.Point
	masks         [][]geom.Vec
}

// boardOf is what of the board a part holds, read from the level's tiles where they carry it
func (g *ground) boardOf(i int) partBoard {
	p := &g.parts[i]
	var out partBoard
	if g.m.level == nil {
		if g.board == nil {
			return out
		}
		for _, k := range p.points {
			out.points = append(out.points, g.board.Points[k])
		}
		for _, k := range p.plain {
			out.plain = append(out.plain, g.board.Plain[k])
		}
		for _, k := range p.masks {
			out.masks = append(out.masks, g.board.Masks[k])
		}
		return out
	}
	kept, err := g.m.level.BoardWithin(p.box, site.Rules)
	if err != nil {
		// a tile failing to read is a level damaged on the disk, as its heights failing are
		panic(fmt.Sprintf("mosaic: %v", err))
	}
	for _, bp := range kept.Points {
		if g.partAt(bp.At) == i {
			out.points = append(out.points, pointOf(bp))
		}
	}
	for _, bp := range kept.Plain {
		if g.partAt(bp.At) == i {
			out.plain = append(out.plain, pointOf(bp))
		}
	}
	for _, outline := range kept.Masks {
		if reaches(outline, p.box) {
			out.masks = append(out.masks, outline)
		}
	}
	return out
}

// pointOf is a point of the board as a level's tiles keep it
func pointOf(p mapfile.BoardPoint) site.Point {
	return site.Point{Point: plane.Point{At: p.At, Height: p.Height, Keep: p.Keep, From: p.From,
		Drawn: p.Drawn, Step: p.Step, Group: plane.Group(p.Group)}, Kind: site.Kind(p.Kind)}
}

// roads are the steps that lay a part's roads at a state: the masks, then in full the
// board's points and the roads told plainly, in outline those alone
func (g *ground) roads(i int, s state) []step {
	b := g.boardOf(i)
	var steps []step
	for _, outline := range b.masks {
		steps = append(steps, step{outline: outline, mask: true})
	}
	var by [Kinds][]plane.Point
	if s == full {
		for _, pt := range b.points {
			by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
		}
	}
	for _, pt := range b.plain {
		by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
	}
	for k, pts := range by {
		if len(pts) > 0 {
			steps = append(steps, step{kind: Kind(k), points: pts})
		}
	}
	return steps
}
