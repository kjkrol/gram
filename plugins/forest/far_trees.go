package forest

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/cond"
	"github.com/kjkrol/ceremony/tag"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// floats a tree far off is kept in: where its foot stands, x, y and z, and its kind's row in the
// kinds' table plus its turn in whole turns
const treeFloats = 4

// farPart is a field's part in a sector as the world cuts it, the roles the field plays and its
// middle, which a part it is given is laid off
type farPart struct {
	whole  uid.UID64
	box    geom.AABB
	roles  tag.Tags[cond.Roles]
	centre geom.Vec
}

// how many ranks a tree's place in its sector's list is told in: a share of the trees is those
// ranked under that share of them
const ranks = 1 << 24

// farLaid is the trees of a sector's parts as an Unfold there plants them, each part's ranked by
// the forest's seed, laid as far down the ranks as a share asked of them needed: a smaller share
// of them is a prefix of a larger one. Gen tells it from one laid or footed before, used the
// publish it was last wanted at, level the finest the trees' feet were set at, again the publish
// they are set again at once the ground there is read finer (0, none), least the rank every part
// of it is laid down to.
type farLaid struct {
	parts []farList
	gen   uint64
	used  uint64
	level lod.Level
	again uint64
	least uint32
	// the count of the outlines' changes round its sector it was planted at
	outlines uint64
}

// farList is a part's trees laid, ranked, down to the rank upto
type farList struct {
	whole uid.UID64
	trees []rankedTree
	upto  uint32
}

// a tree as it is laid, by its rank (the high 24 bits), its stand and its plot
type rankedTree struct {
	key  uint64
	tree [treeFloats]float32
}

// rank is the tree's rank among its sector's, 0 to ranks
func (t rankedTree) rank() uint32 { return uint32(t.key >> 40) }

// stand is the tree's stand among those made, and plot its plot
func (t rankedTree) stand() int { return int(t.key >> 32 & 0xFF) }
func (t rankedTree) plot() int  { return int(uint32(t.key)) }

// within is how many of l's trees a share's ranks hold: those ranked under upto
func (l *farList) within(upto uint32) int {
	n, _ := slices.BinarySearchFunc(l.trees, upto, func(t rankedTree, u uint32) int {
		return cmp.Compare(t.rank(), u)
	})
	return n
}

// trees appends to dst the trees the stands the roles of the part pt of sector i plant there,
// ranked from from up to upto, as its Unfold spawns them: their places, kinds and turns; worked
// is how many plots it asked the board of
func (r *far) trees(i int, pt farPart, from, upto uint32, dst []rankedTree) (_ []rankedTree,
	worked int) {
	read, space := r.p.worldPlugin.Read(0), r.p.worldPlugin.Write().Space()
	mid := middle(pt.box)
	for n, pl := range r.p.stands.made {
		if pl.when || !pt.roles.Has(pl.role) {
			continue
		}
		for k := range pl.plots {
			seed := pl.seed(pt.whole, i, k)
			// the rank and the share sown first: neither asks the board
			if rank := uint32(seed >> 40); rank < from || rank >= upto ||
				seed&(1<<16-1) >= pl.share || !within(pt.box, mid.Add(pl.plots[k])) {
				continue
			}
			worked++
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
				key:  seed>>40<<40 | uint64(n)<<32 | uint64(k),
				tree: [treeFloats]float32{c.X, c.Y, read.GroundAt(c), float32(row) + turn},
			})
		}
	}
	return dst, worked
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

// lay lays the trees of every part of sector i down to the rank upto, those laid before kept,
// and reports how many plots it asked the board of
func (r *far) lay(i int, parts []farPart, l *farLaid, upto uint32) int {
	worked := 0
	grew := false
	for n, pt := range parts {
		list := &l.parts[n]
		if list.upto >= upto {
			continue
		}
		was := len(list.trees)
		var w int
		list.trees, w = r.trees(i, pt, list.upto, upto, list.trees)
		worked += w
		list.upto = upto
		if len(list.trees) > was {
			slices.SortFunc(list.trees, byRank)
			grew = true
		}
	}
	if grew {
		r.gens++
		l.gen = r.gens
	}
	l.least = math.MaxUint32
	for n := range l.parts {
		l.least = min(l.least, l.parts[n].upto)
	}
	return worked
}

func byRank(a, b rankedTree) int { return cmp.Compare(a.key, b.key) }

// newLaid is sector i's trees laid of none of its parts yet
func (r *far) newLaid(parts []farPart) *farLaid {
	r.gens++
	l := &farLaid{parts: make([]farList, len(parts)), gen: r.gens, level: lod.Omitted}
	for n, pt := range parts {
		l.parts[n].whole = pt.whole
	}
	return l
}

// foot sets the feet of l's trees on the ground anew, and reports how many it set
func (r *far) foot(l *farLaid) int {
	read := r.p.worldPlugin.Read(0)
	n := 0
	for k := range l.parts {
		for t := range l.parts[k].trees {
			tr := &l.parts[k].trees[t].tree
			tr[2] = read.GroundAt(geom.NewVec(tr[0], tr[1]))
			n++
		}
	}
	r.gens++
	l.gen = r.gens
	return n
}
