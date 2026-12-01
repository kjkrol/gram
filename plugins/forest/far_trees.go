package forest

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// floats a tree far off is kept in: where its foot stands, x, y and z, and its kind's row in the
// kinds' table plus its turn in whole turns
const treeFloats = 4

// farPart is a field's part in a sector as the world cuts it, and the roles the field plays
type farPart struct {
	whole uid.UID64
	box   geom.AABB
	roles tag.Tags[cond.Roles]
}

// farLaid is the trees of a sector's parts as an Unfold there plants them, each part's ranked:
// a smaller share of them is a prefix of a larger one. Gen tells it from one laid before, used
// the publish it was last wanted at.
type farLaid struct {
	parts []farList
	gen   uint64
	used  uint64
}

type farList struct {
	whole uid.UID64
	trees []float32
}

// a tree as it is laid, by its rank
type rankedTree struct {
	key  uint64
	tree [treeFloats]float32
}

// trees appends to dst the trees the stands the roles of the part pt of sector i plant there, as
// its Unfold spawns them: their places, kinds and turns, ranked by the forest's seed
func (r *far) trees(i int, pt farPart, dst []rankedTree) []rankedTree {
	read, space := r.p.worldPlugin.Read(0), r.p.worldPlugin.Write().Space()
	mid := middle(pt.box)
	for n, pl := range r.p.stands.made {
		if pl.when || !pt.roles.Has(pl.role) {
			continue
		}
		for k := range pl.plots {
			if !pl.sown(pt.whole, i, pt.box, k) {
				continue
			}
			d := pl.drawn(pt.whole, i, pt.box, k)
			if d < 0 {
				continue
			}
			row, ok := r.rowsOf()[pl.mix[d].Tree]
			if !ok {
				continue
			}
			spec := r.p.types.specs[pl.mix[d].Tree]
			if !r.fits(spec) {
				continue
			}
			// the tree's middle as the world lays a part's box off the stretch's middle and
			// places it in its space
			at := mid.Add(pl.shaken[k])
			half := spec.Crown / 2
			box := plane.NewAABB(geom.NewVec(-half+at.X, -half+at.Y), spec.Crown, spec.Crown)
			if !space.Place(&box) {
				continue
			}
			c := world.Position{AABB: box}.Center()
			turn := world.TurnOf(geom.Vec{}, c) / (2 * math.Pi)
			dst = append(dst, rankedTree{
				key:  pl.seed(pt.whole, i, k)>>40<<40 | uint64(n)<<32 | uint64(k),
				tree: [treeFloats]float32{c.X, c.Y, read.GroundAt(c), float32(row) + turn},
			})
		}
	}
	return dst
}

// rowsOf is each kind's row in the kinds' table, by name
func (r *far) rowsOf() map[string]int {
	if r.rows == nil {
		r.rows = map[string]int{}
		for row, name := range r.p.types.names {
			r.rows[name] = row
		}
	}
	return r.rows
}

// fits reports whether the world takes a tree of spec as a part: its crown within the sizes it
// holds
func (r *far) fits(spec Spec) bool {
	e := r.p.worldPlugin.Res.Config.Entities
	return (e.MaxSize == 0 || spec.Crown <= float32(e.MaxSize)) && spec.Crown >= float32(e.MinSize)
}

// lay lays the trees of every part of sector i, ranked
func (r *far) lay(i int, parts []farPart) *farLaid {
	r.gens++
	l := &farLaid{parts: make([]farList, len(parts)), gen: r.gens}
	for n, pt := range parts {
		r.ranks = r.trees(i, pt, r.ranks[:0])
		slices.SortFunc(r.ranks, func(a, b rankedTree) int { return cmp.Compare(a.key, b.key) })
		trees := make([]float32, 0, treeFloats*len(r.ranks))
		for _, t := range r.ranks {
			trees = append(trees, t.tree[:]...)
		}
		l.parts[n] = farList{whole: pt.whole, trees: trees}
	}
	return l
}
