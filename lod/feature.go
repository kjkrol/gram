package lod

import "fmt"

// Feature is what a plugin ticks or draws by the level of where it lies: how often its systems
// go there and which of its forms it shows. A plugin declares one for each thing it would hide
// or fade with distance and has the world carry it out, never a threshold of its own.
type Feature struct {
	// Name is what the telemetry panel and the settings screen call it.
	Name string
	// Goes is the pace of its systems, the zero one for a feature not ticked.
	Goes Paces
	// Shows is the form it is drawn in at each level, the zero one for a feature not drawn.
	Shows Forms
	// Yields is how many levels coarser the frame budget may have it shown.
	Yields uint8
}

// Forms are the forms a Feature is drawn in at each level, each a number its plugin gives, the
// zero none: drawn in none at Omitted.
type Forms [Levels]uint8

// Always is a feature drawn in its one form at every level: a mark for the player.
var Always = Forms{1, 1, 1, 1, 1, 1, 0}

// Span is a form and the last level it is drawn at.
type Span struct {
	Last Level
	Form uint8
}

// UpTo is form drawn up to the level last.
func UpTo(last Level, form uint8) Span { return Span{Last: last, Form: form} }

// Shown is the forms of spans laid one after another from L0, none past the last; it panics on
// a span ending no later than the one before or at Omitted.
func Shown(spans ...Span) Forms {
	var f Forms
	from := L0
	for k, s := range spans {
		if s.Last >= Omitted || k > 0 && s.Last < from {
			panic(fmt.Sprintf("lod: forms %v, want each span ending past the one before and "+
				"short of Omitted", spans))
		}
		for l := from; l <= s.Last; l++ {
			f[l] = s.Form
		}
		from = s.Last + 1
	}
	return f
}

// Coarser is f shown by levels coarser: at each level the form of the one by past it, the last
// drawn held at the levels before Omitted.
func (f Forms) Coarser(by uint8) Forms {
	var out Forms
	for l := range Omitted {
		out[l] = f[min(l+Level(by), Omitted-1)]
	}
	return out
}

// Check panics on a feature that cannot be: no name, a form at Omitted, paces set that cannot
// be.
func (f Feature) Check() {
	switch {
	case f.Name == "":
		panic("lod: a feature of no name")
	case f.Shows[Omitted] != 0:
		panic(fmt.Sprintf("lod: the feature %q drawn at Omitted", f.Name))
	}
	if f.Goes != (Paces{}) {
		f.Goes.Check()
	}
}

// Share is where scale lies in the span of scales a ladder draws level at: 1 at its fine end, 0
// at its coarse one, 1 for a level with no finer threshold set.
func (l Ladder) Share(level Level, scale float32) float32 {
	if level == L0 || level >= Omitted {
		return 1
	}
	fine, coarse := l.Scales[level-1], l.Scales[level]
	if fine <= coarse {
		return 1
	}
	return min(max((scale-coarse)/(fine-coarse), 0), 1)
}
