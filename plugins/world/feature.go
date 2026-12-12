package world

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/view"
)

// Feature is a lod.Feature a plugin declared in the world, which carries it out: the pace of its
// systems and the form each sector a camera sees shows it in.
type Feature struct {
	p    *Plugin
	decl lod.Feature
}

// Showing is a sector a camera sees a Feature in: its place in the grid, its box, its level
// there, the form the feature shows at it and where its scale lies in the level's span, 1 at
// the fine end to 0 at the coarse one.
type Showing struct {
	Sector int
	Box    geom.AABB
	Level  lod.Level
	Form   uint8
	Share  float32
}

// Feature declares f in the world and is its handle; it panics on one that cannot be or on a
// name declared before.
func (p *Plugin) Feature(f lod.Feature) *Feature {
	f.Check()
	for _, other := range p.features {
		if other.decl.Name == f.Name {
			panic(fmt.Sprintf("world: the feature %q declared twice", f.Name))
		}
	}
	out := &Feature{p: p, decl: f}
	p.features = append(p.features, out)
	return out
}

// Pace is the pace of the feature's systems, an option of their queries walked with
// goke.Query.Paced (Plugin.Pace).
func (f *Feature) Pace() goke.Opt { return f.p.Pace(f.decl.Goes) }

// Form is the form the feature shows at level, 0 none.
func (f *Feature) Form(level lod.Level) uint8 { return f.decl.Shows[level] }

// Seen calls each for every sector v sees the feature shown in; none in a world of no sectors.
func (f *Feature) Seen(v *view.View, each func(Showing)) {
	if v == nil || v.Grid() == nil {
		return
	}
	grid := v.Grid()
	ladder := grid.Ladder()
	for i := range v.Seen() {
		level := v.LevelOf(i)
		if form := f.decl.Shows[level]; form != 0 {
			each(Showing{Sector: i, Box: grid.Box(i), Level: level, Form: form,
				Share: ladder.Share(level, v.Scale(i))})
		}
	}
}

// report tells how many sectors v shows each feature drawn in, a number a form
func (p *Plugin) reportFeatures(v *view.View, line func(label, value string)) {
	for _, f := range p.features {
		if f.decl.Shows == (lod.Forms{}) {
			continue
		}
		var n [256]int
		last := 0
		f.Seen(v, func(s Showing) {
			n[s.Form]++
			last = max(last, int(s.Form))
		})
		var b strings.Builder
		for form := 1; form <= last; form++ {
			if form > 1 {
				b.WriteString(" / ")
			}
			b.WriteString(strconv.Itoa(n[form]))
		}
		line(f.decl.Name, b.String())
	}
}
