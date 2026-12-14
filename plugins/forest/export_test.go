package forest

import (
	"math"
	"math/bits"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

// FarTree is a tree drawn far off: its kind, where its foot stands and how it is turned.
type FarTree struct {
	Kind string
	At   geom.Vec
	Z    float32
	Turn float32
}

// FarTrees are the trees laid far off in sector, by field, ranked.
func (p *Plugin) FarTrees(sector int) map[uid.UID64][]FarTree {
	r := p.farTrees
	r.refield()
	got := map[uid.UID64][]FarTree{}
	var parts []farPart
	if sector < len(r.parts) {
		parts = r.parts[sector]
	}
	l := r.newLaid(parts)
	r.lay(sector, parts, l, ranks)
	for _, l := range l.parts {
		for _, tr := range l.trees {
			v := tr.tree[:]
			row := math.Floor(float64(v[3]))
			got[l.whole] = append(got[l.whole], FarTree{
				Kind: p.types.names[int(row)],
				At:   geom.NewVec(v[0], v[1]),
				Z:    v[2],
				Turn: float32((float64(v[3]) - row) * 2 * math.Pi),
			})
		}
	}
	return got
}

// FarSectors are the sectors some field's part lies in.
func (p *Plugin) FarSectors() []int {
	p.farTrees.refield()
	var got []int
	for i, parts := range p.farTrees.parts {
		if len(parts) > 0 {
			got = append(got, i)
		}
	}
	return got
}

// FarWant is a sector a view draws far trees of, its share of them, how many times their size
// they are drawn and of how many fields' parts there.
type FarWant struct {
	Sector      int
	Share, Grow float32
	Parts       int
}

// FarWants are the sectors v draws far trees of.
func (p *Plugin) FarWants(v *view.View) []FarWant {
	r := p.farTrees
	r.refield()
	var got []FarWant
	for _, w := range r.want(v, nil) {
		n := bits.OnesCount64(w.parts)
		if w.parts == 0 {
			n = len(r.parts[w.sector])
		}
		got = append(got, FarWant{Sector: w.sector, Share: w.share, Grow: w.grow, Parts: n})
	}
	return got
}

// FarLaid is how many sectors' trees are kept laid.
func (p *Plugin) FarLaid() int { return p.farTrees.kept }

// FarSource is what draws the trees far off.
func (p *Plugin) FarSource() render.Source { return p.farTrees }

// FarPublish publishes the trees far off and has them drawn, reporting how many cameras draw
// some.
func (p *Plugin) FarPublish() int {
	p.farTrees.Publish()
	p.farTrees.Swap()
	return len(p.farTrees.shown)
}

// FarShow has cam draw trees far off, grow times their size, whatever sheets the world has:
// false before its looks are closed.
func (p *Plugin) FarShow(cam camera.Camera, trees []FarTree, grow float32) bool {
	r := p.farTrees
	if !r.looked() {
		return false
	}
	var data []float32
	for _, tr := range trees {
		data = append(data, tr.At.X, tr.At.Y, tr.Z,
			float32(r.rowsOf()[tr.Kind])+tr.Turn/(2*math.Pi), grow, 0, 0, 0)
	}
	r.shown[camera.OriginOf(cam)] = &farDrawn{inst: render.NewInstances(data), n: len(trees)}
	return true
}

// FarUnfolded reports whether every field's part in sector stands unfolded.
func (p *Plugin) FarUnfolded(sector int) bool {
	r := p.farTrees
	r.refield()
	for _, pt := range r.parts[sector] {
		if !p.worldPlugin.Read(0).Unfolded(pt.whole, sector) {
			return false
		}
	}
	return len(r.parts[sector]) > 0
}

// FarLaidTo lays the trees of sector down to share of them alone, reporting how many plots it
// asked the board of and how many trees it laid.
func (p *Plugin) FarLaidTo(sector int, share float32) (worked, trees int) {
	r := p.farTrees
	r.refield()
	l := r.newLaid(r.parts[sector])
	worked = r.lay(sector, r.parts[sector], l, farWant{share: share}.upto())
	for _, part := range l.parts {
		trees += len(part.trees)
	}
	return worked, trees
}

// TreesAsked is how many trees were asked whether something came to lie on them, ever.
func (p *Plugin) TreesAsked() uint64 { return p.module.fell.asked }
