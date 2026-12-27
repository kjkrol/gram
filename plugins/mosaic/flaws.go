package mosaic

import (
	"fmt"
	"log"
	"slices"
	"strings"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// Flawed is the error of a level whose roads break a rule every map holds, which Bake
// refuses: Flaws are all the places its roads break a rule at, the open ones among them.
type Flawed struct {
	Flaws []roads.Flaw
}

func (f Flawed) Error() string {
	return "mosaic: the level's roads break their rules: " + strings.Join(flawsTold(f.Flaws, false),
		"; ")
}

// flawsTold says the flaws of the rules held by every map, or of the open ones, a rule a
// line: how many, the worst and where
func flawsTold(flaws []roads.Flaw, open bool) []string {
	worst := map[string]roads.Flaw{}
	count := map[string]int{}
	var rules []string
	for _, f := range flaws {
		if f.Open != open {
			continue
		}
		if count[f.What] == 0 {
			rules = append(rules, f.What)
		}
		count[f.What]++
		if w, ok := worst[f.What]; !ok || f.By > w.By {
			worst[f.What] = f
		}
	}
	slices.Sort(rules)
	out := make([]string, len(rules))
	for i, r := range rules {
		w := worst[r]
		out[i] = fmt.Sprintf("%d times %s, the worst by %.2f at (%.1f, %.1f)", count[r], r, w.By,
			w.At.X, w.At.Y)
	}
	return out
}

// flawed is the map's roads held to their rules: the open rules' flaws logged, a Flawed for
// those of the rules every map holds
func (m Map) flawed(n *roads.Network) error {
	if n == nil || m.on == nil {
		return nil
	}
	flaws := append(n.Flaws(), m.on.Flaws(n, m.off)...)
	for _, line := range flawsTold(flaws, true) {
		log.Printf("mosaic: a rule not yet held: %s", line)
	}
	if slices.ContainsFunc(flaws, func(f roads.Flaw) bool { return !f.Open }) {
		return Flawed{Flaws: flaws}
	}
	return nil
}
