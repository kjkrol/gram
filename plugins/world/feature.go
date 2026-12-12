package world

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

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
	// how many levels coarser than declared it is shown now, as its Yielding says
	shift atomic.Uint32
	// whether there is anything of it to show, nil always
	live  func() bool
	tries tries
}

// Yielding is how a feature that yields to the frame budget (lod.Feature.Yields) is set: shown
// Short levels coarser than it declares by the player's word and Pulled more by the budget, as
// many as it yields together at the most; Still, it stays as set.
type Yielding struct {
	Short  uint8
	Pulled uint8
	Still  bool
}

// tries is how the frame budget's tries at showing a feature finer have gone: when it was last
// let out, whether it has been drawn back in since, and how long after the letting out none is
// tried again.
type tries struct {
	out  time.Time
	back bool
	wait time.Duration
}

const (
	// a feature drawn in again within triesFailed of its letting out took the frame budget
	triesFailed   = 10 * time.Second
	triesWait     = time.Minute
	triesWaitMost = 16 * time.Minute
)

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
	out.shifted()
	return out
}

// Shift is how many levels coarser than it declares the feature is shown now: by the player's
// word and the frame budget's, as many as it yields at the most.
func (f *Feature) Shift() uint8 { return uint8(f.shift.Load()) }

// shifted takes the feature's shift anew from its Yielding
func (f *Feature) shifted() {
	y := f.p.Res.Settings.Features[f.decl.Name]
	f.shift.Store(uint32(min(int(y.Short)+int(y.Pulled), int(f.decl.Yields))))
}

// yields reports whether the frame budget may turn the feature: it yields and has what to show
func (f *Feature) yields() bool { return f.decl.Yields > 0 && (f.live == nil || f.live()) }

// set sets the feature's Yielding as to says, and its shift by it
func (f *Feature) set(to func(y *Yielding)) {
	s := &f.p.Res.Settings
	if s.Features == nil {
		s.Features = map[string]Yielding{}
	}
	y := s.Features[f.decl.Name]
	to(&y)
	s.Features[f.decl.Name] = y
	f.shifted()
}

// yielding is the feature named name where it yields to the frame budget
func (p *Plugin) yielding(name string) *Feature {
	for _, f := range p.features {
		if f.decl.Name == name && f.decl.Yields > 0 {
			return f
		}
	}
	return nil
}

// DetailLever is the features yielding to the cameras' frame budget as it turns them
// (cameras.Lever, given in cameras.Config.Levers): shown a level coarser one after another in
// the order declared, finer again the other way. One let out and drawn in again at once cost
// the budget: it waits a minute to be let out again, twice as long after each such try, sixteen
// at the most.
type DetailLever struct{ p *Plugin }

// Detail is the lever of the features that yield to the frame budget.
func (p *Plugin) Detail() DetailLever { return DetailLever{p} }

// Following is whether any feature follows the frame budget.
func (l DetailLever) Following() bool {
	for _, f := range l.p.features {
		if f.yields() && !l.p.Res.Settings.Features[f.decl.Name].Still {
			return true
		}
	}
	return false
}

// Coarser shows the first feature that can be a level coarser, true where one could.
func (l DetailLever) Coarser() bool {
	for _, f := range l.p.features {
		y := l.p.Res.Settings.Features[f.decl.Name]
		if !f.yields() || y.Still || int(y.Short)+int(y.Pulled) >= int(f.decl.Yields) {
			continue
		}
		f.set(func(y *Yielding) { y.Pulled++ })
		t := &f.tries
		if !t.back && !t.out.IsZero() && l.p.now().Sub(t.out) < triesFailed {
			t.wait = min(max(2*t.wait, triesWait), triesWaitMost)
		}
		t.back = true
		return true
	}
	return false
}

// Finer shows the last feature drawn in a level finer, as far as its Yielding says, true where
// one could: not while a try that cost the budget is waited out.
func (l DetailLever) Finer() bool {
	now := l.p.now()
	for k := len(l.p.features) - 1; k >= 0; k-- {
		f := l.p.features[k]
		y := l.p.Res.Settings.Features[f.decl.Name]
		if !f.yields() || y.Still || y.Pulled == 0 {
			continue
		}
		t := &f.tries
		if !t.back && now.Sub(t.out) >= triesFailed {
			t.wait = 0
		}
		if now.Before(t.out.Add(t.wait)) {
			continue
		}
		f.set(func(y *Yielding) { y.Pulled-- })
		t.out, t.back = now, false
		return true
	}
	return false
}

// Pace is the pace of the feature's systems, an option of their queries walked with
// goke.Query.Paced (Plugin.Pace).
func (f *Feature) Pace() goke.Opt { return f.p.Pace(f.decl.Goes) }

// Form is the form the feature shows at level, 0 none.
func (f *Feature) Form(level lod.Level) uint8 {
	if shift := lod.Level(f.shift.Load()); shift > 0 && level < lod.Omitted {
		level = min(level+shift, lod.Omitted-1)
	}
	return f.decl.Shows[level]
}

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
		if f.decl.Shows == (lod.Forms{}) || f.live != nil && !f.live() {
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
