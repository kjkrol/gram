package buildings_test

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/uid"
)

// laying is a world whose camera sees a house near, at the close scale, and past it at the
// standard one: the lodge or the mapped one
type laying interface {
	laid() []laidPiece
	parts() int
	walker() (geom.Vec, float32, bool)
	until(time.Duration, func() bool) bool
	seeNear()
	seeStandard()
	laidOut() map[int]bool
}

// laidOf are the cells and storeys of the pieces q holds, sorted
func laidOf(q *goke.Query, on goke.Comp[cell.On], floor goke.Comp[cell.Floor]) []laidPiece {
	var out []laidPiece
	for q.All(); q.Next(); {
		cur := q.Cursor()
		floors := floor.Slice(cur)
		for i, o := range on.Slice(cur) {
			out = append(out, laidPiece{o.Cell, floors[i].Storey})
		}
	}
	slices.SortFunc(out, func(a, b laidPiece) int {
		if a.c != b.c {
			return int(a.c) - int(b.c)
		}
		return int(a.storey) - int(b.storey)
	})
	return out
}

func (l *lodge) laid() []laidPiece       { return laidOf(l.pieces, l.on, l.floor) }
func (l *mappedLodge) laid() []laidPiece { return laidOf(l.pieces, l.on, l.floor) }

// countOf is how many entities q holds
func countOf(q *goke.Query) int {
	n := 0
	for q.All(); q.Next(); {
		n += len(q.Cursor().IDs)
	}
	return n
}

func (l *lodge) parts() int       { return countOf(l.parted) }
func (l *mappedLodge) parts() int { return countOf(l.parted) }

func (l *lodge) laidOut() map[int]bool { return l.p.Res.Laid }

func (l *lodge) seeNear()           { l.zoom(near) }
func (l *lodge) seeStandard()       { l.zoom(standard) }
func (l *mappedLodge) seeNear()     { l.zoom(mappedNear) }
func (l *mappedLodge) seeStandard() { l.zoom(mappedStandard) }

type laidPiece struct {
	c      cell.ID
	storey uint8
}

// walkerOf is where the walker q holds stands, how high, and whether it is in a room
func walkerOf(q *goke.Query, base goke.Comp[world.Base], z goke.Comp[world.Z],
	inside goke.OptComp[interiors.Inside]) (at geom.Vec, high float32, in bool) {
	for q.All(); q.Next(); {
		cur := q.Cursor()
		zs, insides := z.Slice(cur), inside.Slice(cur)
		for i, b := range base.Slice(cur) {
			at, high, in = b.Pos.Center(), zs[i].Altitude, insides != nil
		}
	}
	return at, high, in
}

func (l *lodge) walker() (geom.Vec, float32, bool) {
	return walkerOf(l.walkers, l.base, l.z, l.inside)
}

func (l *mappedLodge) walker() (geom.Vec, float32, bool) {
	return walkerOf(l.walkers, l.base, l.z, l.inside)
}

// tickUntil ticks ecs till done says so or d passes, reporting whether it did
func tickUntil(ecs *goke.ECS, d time.Duration, done func() bool) bool {
	for range int(d / frame) {
		ecs.Tick(frame)
		if done() {
			return true
		}
	}
	return false
}

func (l *lodge) until(d time.Duration, done func() bool) bool {
	return tickUntil(l.ecs, d, done)
}

func (l *mappedLodge) until(d time.Duration, done func() bool) bool {
	return tickUntil(l.ecs, d, done)
}

// standardAndBack has l seen at the standard scale till its house's insides are taken down, its
// settlement's parts standing on, a walker standing upstairs upper high in the cell in left on
// the ground there as ground gives it, out of every room, and walking on out to out; then near
// again, its rooms laid on the cells they stood on
func standardAndBack(t *testing.T, l laying, cellAt func(geom.Vec) (cell.ID, bool), in,
	out cell.ID, ground func(geom.Vec) float32, upper float32) {
	t.Helper()
	before, parts := l.laid(), l.parts()
	if len(before) == 0 {
		t.Fatal("seen near, the house stands no rooms")
	}
	if !l.until(60*time.Second, func() bool {
		at, z, inside := l.walker()
		c, _ := cellAt(at)
		return c == in && f32.Abs(z-upper) < 0.1 && inside
	}) {
		at, z, _ := l.walker()
		t.Fatalf("sent upstairs the walker never stood there in a room; it stands at %v, %v up",
			at, z)
	}
	l.seeStandard()
	if !l.until(2*time.Second, func() bool { return len(l.laidOut()) == 0 }) {
		t.Fatalf("seen at the standard scale, the house's sectors stay laid: %v", l.laidOut())
	}
	l.until(frame, func() bool { return false })
	at, z, inside := l.walker()
	if c, _ := cellAt(at); c != in || f32.Abs(z-ground(at)) > 0.05 || inside ||
		len(l.laid()) != 0 || l.parts() != parts {
		t.Fatalf("taken down, the walker stands at %v in %v, %v up, in a room %v, the rooms' "+
			"pieces %v, %d parts of the settlement; want it on the ground of %v, in none, none "+
			"standing, the settlement's %d parts on", at, c, z, inside, l.laid(), l.parts(), in,
			parts)
	}
	if !l.until(60*time.Second, func() bool {
		at, _, _ := l.walker()
		c, _ := cellAt(at)
		return c == out
	}) {
		at, z, _ := l.walker()
		t.Fatalf("taken down, the walker sent on out stands at %v, %v up, want on %v", at, z,
			out)
	}
	l.seeNear()
	if !l.until(time.Second, func() bool { return len(l.laid()) == len(before) }) ||
		!slices.Equal(l.laid(), before) {
		t.Fatalf("seen near again, the rooms stand on %v, want on %v as before", l.laid(),
			before)
	}
}

func TestLaid_AHouseHungStandsItsInsideAtTheCloseScaleAloneItsWalkerUpstairsLeftOnTheGround(
	t *testing.T) {
	kind := twoRooms{hung: 8, file: "storeys.glb"}
	l := newLodge(t, kind, flat, []buildings.Row{turnedAt})
	r := roomedOf(t, l)
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	out, _ := r.CellAt(turned(48, -48))
	l = newLodge(t, kind, flat, []buildings.Row{turnedAt},
		walkerRow{At: beforeDoor, Target: front, On: upstairs, Back: true, Out: out, Slim: true})
	r = roomedOf(t, l)
	standardAndBack(t, l, r.CellAt, front, out, flat, upperFloor)
}

func TestLaid_AHouseOnWholeCellsStandsItsInsideAtTheCloseScaleAloneItsWalkerLeftOnTheGround(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	west, out := g.At(2, 3), g.At(5, 3)
	l := newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: g.CellCenter(out), Target: west, On: upstairs, Back: true, Out: out})
	if l.parts() == 0 {
		t.Fatal("seen near, the house stands as no part of its settlement")
	}
	standardAndBack(t, l, g.CellAt, west, out, flat, upperFloor)
}

func TestLaid_AHouseOnAMapsCellsStandsItsInsideAtTheCloseScaleAloneItsWalkerLeftOnTheGround(
	t *testing.T) {
	g := mappedGrid(t)
	west, _ := g.CellAt(mappedAt([2]float32{0, 4}))
	start := mappedAt([2]float32{9, 4})
	out, _ := g.CellAt(start)
	l := newBakedLodge(t, mappedLevel(t), storeysHouses, walkerRow{At: start,
		Target: west, On: navigation.On(cell.OnDeck + buildings.RoomStorey), Back: true,
		Out: out})
	if l.parts() == 0 {
		t.Fatal("seen near, the house stands as no part of its settlement")
	}
	standardAndBack(t, l, g.CellAt, west, out, l.b.Read(0).Heights().At,
		g.HeightOf(west)+upperMapped)
}

func TestLaid_AHouseInNoSettlementStandsItsInsideNearAndNoneAtTheStandardScale(t *testing.T) {
	for name, c := range map[string]struct {
		kind twoRooms
		row  buildings.Row
	}{
		"hung":        {twoRooms{hung: 8, file: "storeys.glb", alone: true}, turnedAt},
		"whole cells": {twoRooms{file: "storeys.glb", alone: true}, buildings.Row{Mid: twoRoomsAt}},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, c.kind, flat, []buildings.Row{c.row})
			near := l.laid()
			if len(near) == 0 || l.parts() != 0 {
				t.Fatalf("seen near, the house in no settlement stands %d pieces of rooms and "+
					"%d parts, want some pieces and no part", len(near), l.parts())
			}
			l.seeStandard()
			if !l.until(time.Second, func() bool { return len(l.laid()) == 0 }) {
				t.Fatalf("seen at the standard scale, the house stands its rooms on %v", l.laid())
			}
			l.seeNear()
			if !l.until(time.Second, func() bool { return len(l.laid()) == len(near) }) ||
				!slices.Equal(l.laid(), near) {
				t.Errorf("seen near again, the rooms stand on %v, want on %v", l.laid(), near)
			}
		})
	}
}

// sentIn has a walker of l, sent into the cell in on level, stand there on the ground as ground
// gives it, its order done, no room laid; through stands on whether it came in by the door; then
// seen near, it stands in the room laid round it
func sentIn(t *testing.T, l laying, cellAt func(geom.Vec) (cell.ID, bool), in cell.ID,
	ground func(geom.Vec) float32, through func(geom.Vec) bool) {
	t.Helper()
	done := func() bool {
		at, z, inside := l.walker()
		c, _ := cellAt(at)
		return c == in && f32.Abs(z-ground(at)) < 0.05 && !inside && len(l.laid()) == 0
	}
	byDoor := true
	if !l.until(30*time.Second, func() bool {
		at, _, _ := l.walker()
		byDoor = byDoor && through(at)
		return done()
	}) {
		at, z, inside := l.walker()
		t.Fatalf("sent into the house at the standard scale, the walker stands at %v, %v up, in a "+
			"room %v, its rooms' pieces %v; want it in %v on the ground", at, z, inside, l.laid(),
			in)
	}
	l.until(2*time.Second, func() bool {
		at, _, _ := l.walker()
		byDoor = byDoor && through(at)
		return false
	})
	if !done() || !byDoor {
		at, _, _ := l.walker()
		t.Fatalf("sent in, the walker stands at %v, in %v still %v, come in by the door %v", at,
			in, done(), byDoor)
	}
	l.seeNear()
	if !l.until(time.Second, func() bool { _, _, inside := l.walker(); return inside }) {
		at, z, _ := l.walker()
		t.Errorf("seen near, the walker stands at %v, %v up in no room", at, z)
	}
}

func TestLaid_AWalkerSentIntoAHouseAtTheStandardScaleGoesInByItsDoorOntoItsGroundFloor(
	t *testing.T) {
	everywhere := func(geom.Vec) bool { return true }
	for _, on := range []navigation.Level{navigation.EitherLevel, upstairs} {
		t.Run(fmt.Sprintf("hung, sent to the level %d", on), func(t *testing.T) {
			kind := twoRooms{hung: 8, file: "storeys.glb"}
			r := roomedOf(t, newLodge(t, kind, flat, []buildings.Row{turnedAt}))
			front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
			l, eng := lodgeOf(kind, flat, []buildings.Row{turnedAt},
				walkerRow{At: beforeDoor, Target: front, On: on, Slim: true})
			l.seeStandard()
			if err := l.init(eng); err != nil {
				t.Fatal(err)
			}
			// over the house's face, its door from 14 to 18 along it
			sin, cos := f32.Sincos(math.Pi / 6)
			was := beforeDoor
			byDoor := func(at geom.Vec) bool {
				face := func(p geom.Vec) float32 { return (p.X-128)*cos + (p.Y-128)*sin - 16 }
				along := (at.Y-128)*cos - (at.X-128)*sin
				crossed := (face(was) > 0) != (face(at) > 0)
				was = at
				return !crossed || f32.Abs(along-16) < 2
			}
			sentIn(t, l, r.CellAt, front, flat, byDoor)
		})
	}
	t.Run("whole cells", func(t *testing.T) {
		g := grid.DefaultGrids{}.Square(8, 8, 32)
		west, out := g.At(2, 3), g.At(5, 3)
		l, eng := lodgeOf(twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
			walkerRow{At: g.CellCenter(out), Target: west})
		l.seeStandard()
		if err := l.init(eng); err != nil {
			t.Fatal(err)
		}
		sentIn(t, l, g.CellAt, west, flat, everywhere)
	})
	t.Run("a map's cells", func(t *testing.T) {
		g := mappedGrid(t)
		west, _ := g.CellAt(mappedAt([2]float32{0, 4}))
		l := newBakedLodgeAt(t, mappedLevel(t), storeysHouses, mappedStandard,
			walkerRow{At: mappedAt([2]float32{9, 4}), Target: west})
		sentIn(t, l, g.CellAt, west, l.b.Read(0).Heights().At, everywhere)
	})
}

// roomIDs are the rooms' wholes standing in l, sorted
func (l *lodge) roomIDs() []uid.UID64 {
	var ids []uid.UID64
	for l.wholes.All(); l.wholes.Next(); {
		ids = append(ids, l.wholes.Cursor().IDs...)
	}
	slices.Sort(ids)
	return ids
}

// how near the lodge's camera sees at the close scale's coarse rung, L1: the standard scale a
// step away
const coarseNear = 5

func TestLaid_AHouseOnTheEdgeOfTheCloseScaleKeepsItsInsideTillItHasLainPastItTheLaddersFold(
	t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8, file: "storeys.glb"}, flat, []buildings.Row{turnedAt})
	l.zoom(coarseNear)
	l.run(4 * frame)
	rooms := l.roomIDs()
	if len(rooms) == 0 {
		t.Fatal("seen at L1, the house stands no rooms")
	}
	// at the standard scale for two steps, shorter than the Fold, near for two, and over again
	for k := range 40 {
		if k%4 < 2 {
			l.zoom(standard)
		} else {
			l.zoom(coarseNear)
		}
		l.run(frame)
		if got := l.roomIDs(); !slices.Equal(got, rooms) {
			t.Fatalf("step %d on the edge of the close scale, the rooms standing are %v, want "+
				"those laid first, %v, never taken down and laid anew", k, got, rooms)
		}
	}
	l.zoom(standard)
	if !l.until(time.Second, func() bool { return len(l.roomIDs()) == 0 }) {
		t.Fatalf("at the standard scale for good, the rooms %v stand on", l.roomIDs())
	}
}

func TestLaid_AGameLoadedComesBackLaidWhereItWasSavedNearAndNotPastTheCloseScale(t *testing.T) {
	for name, c := range map[string]struct {
		kind twoRooms
		row  buildings.Row
	}{
		"hung":        {twoRooms{hung: 8, file: "storeys.glb"}, turnedAt},
		"whole cells": {twoRooms{file: "storeys.glb"}, buildings.Row{Mid: twoRoomsAt}},
	} {
		t.Run(name, func(t *testing.T) { loadedLaid(t, c.kind, c.row) })
	}
}

func loadedLaid(t *testing.T, kind twoRooms, row buildings.Row) {
	t.Chdir(t.TempDir())
	rows := []buildings.Row{row}
	l, eng := lodgeOf(kind, flat, rows)
	if err := l.init(eng); err != nil {
		t.Fatal(err)
	}
	near := l.laid()
	if len(near) == 0 {
		t.Fatal("seen near, the house stands no rooms")
	}
	for _, past := range []bool{false, true} {
		if past {
			l.seeStandard()
			if !l.until(2*time.Second, func() bool { return len(l.laid()) == 0 }) {
				t.Fatalf("seen at the standard scale, the house's rooms stand on %v", l.laid())
			}
		}
		if err := eng.Save(""); err != nil {
			t.Fatalf("Save: %v", err)
		}
		again, loaded := lodgeOf(kind, flat, rows)
		if past {
			again.seeStandard()
		}
		if err := loaded.Load("", ""); err != nil {
			t.Fatalf("Load: %v", err)
		}
		if err := loaded.Init(); err != nil {
			t.Fatalf("Init from the save: %v", err)
		}
		again.run(time.Second)
		want := near
		if past {
			want = nil
		}
		if got := again.laid(); !slices.Equal(got, want) || len(again.p.Res.Laid) == 0 == !past {
			t.Fatalf("saved at the standard scale %v, loaded the rooms stand on %v and %d "+
				"sectors are laid; want on %v", past, got, len(again.p.Res.Laid), want)
		}
		again.seeNear()
		again.run(time.Second)
		if got := again.laid(); !slices.Equal(got, near) {
			t.Errorf("saved at the standard scale %v, loaded and seen near the rooms stand on %v, "+
				"want on %v, laid once", past, got, near)
		}
	}
}
