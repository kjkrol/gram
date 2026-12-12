package sector_test

import (
	"testing"

	"github.com/kjkrol/gram/plugins/world/sector"
)

func TestCounts_AChangeIsCountedInTheSectorsItsBoxCoversAlone(t *testing.T) {
	for _, wraps := range []bool{false, true} {
		g := sector.NewGrid(1024, 1024, wraps, wraps, 256)
		c := sector.NewCounts(g)
		near, across, far := box(300, 300, 340, 330), box(200, 300, 300, 330), box(900, 900, 940, 930)
		var seen sector.Seen
		if seen.Moved(c, far) {
			t.Error("counts never taken moved before any change")
		}
		n, a, f := c.Over(near), c.Over(across), c.Over(far)
		c.Touch(box(310, 310, 320, 320))
		if c.Over(near) == n || c.Over(across) == a || c.Over(far) != f {
			t.Errorf("wraps %v: a change in one sector moved the count far off, or not over it",
				wraps)
		}
		if !seen.Moved(c, near) || !seen.Moved(c, across) || seen.Moved(c, far) {
			t.Errorf("wraps %v: since taken the change moved far off, or not over its sector",
				wraps)
		}
		if c.At(g.Of(310, 310)) != 1 || c.At(g.Of(900, 900)) != 0 || c.Any() != 1 {
			t.Errorf("wraps %v: the sector counts %d, one far off %d, any %d", wraps,
				c.At(g.Of(310, 310)), c.At(g.Of(900, 900)), c.Any())
		}
		seen.Take(c)
		if seen.Moved(c, near) {
			t.Error("counts just taken moved")
		}
		c.Touch(box(200, 300, 300, 330))
		if !seen.Moved(c, box(10, 310, 20, 320)) || !seen.Moved(c, near) || seen.Moved(c, far) {
			t.Errorf("wraps %v: a change across two sectors is not seen in both alone", wraps)
		}
		f = c.Over(far)
		c.TouchAll()
		if c.Over(far) == f || !seen.Moved(c, far) {
			t.Errorf("wraps %v: a change of the whole world left a count standing", wraps)
		}
	}
}

func TestCounts_AWorldOfNoSectorsIsOne(t *testing.T) {
	c := sector.NewCounts(nil)
	var seen sector.Seen
	c.Touch(box(5, 5, 9, 9))
	if c.Over(box(900, 900, 901, 901)) != 1 || !seen.Moved(c, box(900, 900, 901, 901)) ||
		c.At(0) != 1 || c.At(7) != 0 {
		t.Error("a change in a world of no sectors is not seen everywhere")
	}
}
