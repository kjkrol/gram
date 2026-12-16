package navigation

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/uid"
)

func (rw *roadWorld) middle(id uid.UID64) geom.Vec {
	for rw.q.All(); rw.q.Next(); {
		cur := rw.q.Cursor()
		for i, got := range cur.IDs {
			if got == id {
				return rw.base.Slice(cur)[i].Pos.Center()
			}
		}
	}
	rw.t.Fatalf("no unit %d", id)
	return geom.Vec{}
}

// walked sends the first unit and reports how near the crate's middle its own came on either
// axis at its nearest, and where it ended
func (rw *roadWorld) walked(units []roadUnit, crate geom.Vec) (nearest float32, end geom.Vec) {
	nearest = f32.Inf(1)
	id := rw.byRow[0]
	for range 60 * 20 {
		rw.ecs.Tick(time.Second / 60)
		at := rw.middle(id)
		nearest = min(nearest, max(f32.Abs(at.X-crate.X), f32.Abs(at.Y-crate.Y)))
		if _, o := rw.state(id); o == nil {
			return nearest, at
		}
	}
	rw.t.Fatalf("the unit never arrived: it stands at %v", rw.middle(id))
	return
}

const (
	roundSide  = 6
	standsHalf = 5
)

func TestStanding_AUnitSentThroughWhatStandsByAnOutlineWalksRoundIt(t *testing.T) {
	units := []roadUnit{
		{ordered: true, size: roundSide},
		{loose: true, size: roundSide, stands: standsHalf},
	}
	at := grid.DefaultGrids{}.Square(7, 3, roadCell).At
	units[0].start, units[0].target = at(0, 1), at(6, 1)
	units[1].start = at(3, 1)
	rw := newRoadWorld(t, 7, units)
	crate := rw.grid.CellCenter(rw.at(3, 1))

	nearest, end := rw.walked(units, crate)

	if touching := float32(standsHalf) + roundSide/2; nearest <= touching {
		t.Errorf("the unit came within %v of the crate's middle: it touches it at %v",
			nearest, touching)
	}
	if want := rw.grid.CellCenter(rw.at(6, 1)); f32.Hypot(end.X-want.X, end.Y-want.Y) > 2 {
		t.Errorf("the unit ended at %v: its goal lies at %v", end, want)
	}
}

func TestStanding_AUnitSentOntoWhatStandsByAnOutlineArrivesBesideIt(t *testing.T) {
	units := []roadUnit{
		{ordered: true, size: roundSide},
		{loose: true, size: roundSide, stands: standsHalf},
	}
	at := grid.DefaultGrids{}.Square(7, 3, roadCell).At
	units[0].start, units[0].target = at(0, 1), at(3, 1)
	units[1].start = at(3, 1)
	rw := newRoadWorld(t, 7, units)
	crate := rw.grid.CellCenter(rw.at(3, 1))

	nearest, end := rw.walked(units, crate)

	touching := float32(standsHalf) + roundSide/2
	if nearest <= touching {
		t.Errorf("the unit came within %v of the crate's middle: it touches it at %v",
			nearest, touching)
	}
	if off := max(f32.Abs(end.X-crate.X), f32.Abs(end.Y-crate.Y)); off > 2*touching {
		t.Errorf("the unit ended %v off the crate's middle: beside it is within %v",
			off, 2*touching)
	}
}
