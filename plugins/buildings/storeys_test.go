package buildings_test

import (
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/gram/plugins/world"
)

// the house of two storeys (testdata/storeys.glb), a metre 4 units on cells of 8 m, standing at
// (80, 96) unturned as the house of two rooms does: its west rooms on the cell (2, 3), its east
// ones on (2, 2), its ground floor on the cells' storey 1 at 0, 10.4 high, its upper one on
// their storey 2 from 11.6 to 20.4; its flight a metre wide along x 67 in (2, 2), climbing
// north from y 90 to 72; the doorway between its upper rooms at (84, 96)
const (
	upperFloor  float32 = 11.6
	groundStair         = buildings.RoomStorey - 1
)

var upstairs = navigation.On(cell.OnDeck + buildings.RoomStorey)

// a walk through the house of two storeys: whether it stood halfway up the flight, the most it
// rose or fell a tick there, and the cells it stood in upstairs
type storeyWalk struct {
	halfway bool
	jump    float32
	upper   map[cell.ID]bool
}

// climb ticks l for as long as d, a walker going in by the door, up and down the flight: how it
// went up and down, and where it stood last, how high
func (l *lodge) climb(d time.Duration) (up, down storeyWalk, at geom.Vec, z float32) {
	up.upper, down.upper = map[cell.ID]bool{}, map[cell.ID]bool{}
	walk := &up
	last := f32.Inf(1)
	for range int(d / frame) {
		at, z, _, _ = l.walk(frame)
		onFlight := f32.Abs(at.X-67) < 2.5 && at.Y > 72 && at.Y < 90
		if !f32.IsInf(last, 1) && onFlight {
			walk.jump = max(walk.jump, f32.Abs(z-last))
		}
		last = z
		if onFlight && z > 3 && z < upperFloor-3 {
			walk.halfway = true
		}
		if f32.Abs(z-upperFloor) < 0.05 {
			c, _ := l.g.CellAt(at)
			walk.upper[c] = true
			if c == l.g.At(2, 3) {
				walk = &down
			}
		}
	}
	return up, down, at, z
}

func TestStoreys_AWalkerGoesUpTheFlightIntoTheSecondRoomUpstairsAndDownAndOut(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	west, east, out := g.At(2, 3), g.At(2, 2), g.At(5, 3)
	l := newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: g.CellCenter(out), Target: west, On: upstairs, Back: true, Out: out})
	up, down, at, z := l.climb(90 * time.Second)
	switch c, _ := g.CellAt(at); {
	case !up.upper[east] || !up.upper[west]:
		t.Fatalf("sent into the west room upstairs the walker stood upstairs on %v, want the "+
			"east room's at the flight's head and then the west room's; it stands at %v, %v up",
			up.upper, at, z)
	case !up.halfway || up.jump > stepRise/8:
		t.Errorf("going up the walker stood halfway up the flight %v, rising %v a tick at the "+
			"most; want it up the flight step by step", up.halfway, up.jump)
	case !down.halfway || down.jump > stepRise/8:
		t.Errorf("going down the walker stood halfway down the flight %v, falling %v a tick at "+
			"the most; want it down the flight step by step", down.halfway, down.jump)
	case c != out || f32.Abs(z) > 0.05:
		t.Errorf("sent out again the walker stands at %v, %v up, want on the ground of %v", at,
			z, out)
	}
}

// stood ticks l for as long as d and reports whether a walker ever stood upstairs in the house
// of two storeys, and where the last stood, how high
func (l *lodge) stood(d time.Duration) (up bool, at geom.Vec, z float32) {
	for range int(d / frame) {
		at, z, _, _ = l.walk(frame)
		up = up || z > upperFloor-0.5
	}
	return up, at, z
}

func TestStoreys_NoFlightInThePlanIsNoWayUp(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	l := newLodge(t, twoRooms{file: "storeys-shut.glb"}, flat,
		[]buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: g.CellCenter(g.At(2, 2)), Target: g.At(2, 3), On: upstairs})
	if up, at, z := l.stood(30 * time.Second); up {
		t.Errorf("sent upstairs in a house of no flight the walker stood upstairs; it stands at "+
			"%v, %v up", at, z)
	}
}

func TestStoreys_AWalkerTallerThanTheRoomUpstairsIsNotRoutedOntoIt(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	east := g.At(2, 2)
	for name, tall := range map[string]bool{"as tall as the room upstairs takes": false,
		"taller": true} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, twoRooms{file: "storeys.glb"}, flat,
				[]buildings.Row{{Mid: twoRoomsAt}},
				walkerRow{At: g.CellCenter(east), Target: g.At(2, 3), On: upstairs, Tall: tall})
			if up, at, z := l.stood(40 * time.Second); up == tall {
				t.Errorf("sent upstairs the walker stood upstairs %v, want %v; it stands at %v, "+
					"%v up", up, !tall, at, z)
			}
		})
	}
}

// drive has the walkers walked by hand walk the way face till until says, for as long as d at
// the most, and reports where the last stood and how high
func (l *lodge) drive(face geom.Vec, d time.Duration,
	until func(at geom.Vec, z float32) bool) (geom.Vec, float32) {
	l.face(face)
	var at geom.Vec
	var z float32
	for range int(d / frame) {
		if at, z, _, _ = l.walk(frame); until != nil && until(at, z) {
			break
		}
	}
	return at, z
}

func TestStoreys_AWalkerIsStoppedByTheFlightsSideAndRoundTheHoleItLeavesUpstairs(t *testing.T) {
	// the flight's free side, x 69, on the ground floor
	l := newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: geom.NewVec(76, 80), Driven: true, Face: geom.NewVec(-1, 0)})
	if at, z := l.drive(geom.NewVec(-1, 0), 3*time.Second, nil); at.X < 70.5 || z > 0.05 {
		t.Errorf("walked west into the flight's side the walker stands at %v, %v up, want "+
			"stopped by it on the floor", at, z)
	}
	// up the flight and north to the wall, east and south beside the hole, west into its side
	l = newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: geom.NewVec(67, 94), Driven: true})
	north, east := geom.NewVec(0, -1), geom.NewVec(1, 0)
	south, west := geom.NewVec(0, 1), geom.NewVec(-1, 0)
	upper := func(at geom.Vec, z float32) bool { return f32.Abs(z-upperFloor) < 0.05 }
	if at, z := l.drive(north, 30*time.Second, func(at geom.Vec, z float32) bool {
		return upper(at, z) && at.Y < 68
	}); !upper(at, z) {
		t.Fatalf("walked north up the flight the walker stands at %v, %v up, never upstairs at "+
			"its head", at, z)
	}
	l.drive(east, time.Second, func(at geom.Vec, _ float32) bool { return at.X > 84 })
	l.drive(south, time.Second, func(at geom.Vec, _ float32) bool { return at.Y > 80 })
	if at, z := l.drive(west, 3*time.Second, nil); at.X < 70.5 || !upper(at, z) {
		t.Errorf("walked west upstairs into the hole's side the walker stands at %v, %v up, "+
			"want stopped by its railing upstairs", at, z)
	}
	// south to the wall between the rooms, west past the hole's foot and north into it
	l.drive(east, time.Second, func(at geom.Vec, _ float32) bool { return at.X > 76 })
	l.drive(south, 2*time.Second, nil)
	l.drive(west, 2*time.Second, nil)
	if at, z := l.drive(north, 3*time.Second, nil); at.Y < 91.5 || !upper(at, z) {
		t.Errorf("walked north upstairs into the hole's foot end the walker stands at %v, %v "+
			"up, want stopped by its railing upstairs", at, z)
	}
}

func TestStoreys_AWalkerTallerThanTheRoomUpstairsWalkedUpTheFlightByHandIsStoppedUnderItsRoof(
	t *testing.T) {
	l := newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: geom.NewVec(67, 94), Driven: true, Tall: true, Face: geom.NewVec(0, -1)})
	roof := upperFloor + 8.8
	var at geom.Vec
	var z, highest float32
	up := false
	for range int(20 * time.Second / frame) {
		at, z, _, _ = l.walk(frame)
		highest = max(highest, z)
		up = up || f32.Abs(z-upperFloor) < 0.05
	}
	if up || highest+9.6 > roof+0.05 {
		t.Errorf("walked by hand up the flight a walker 9.6 tall stood upstairs %v, its feet "+
			"%v up at the most, its head past the room's roof at %v; want it under the roof, "+
			"never upstairs; it stands at %v, %v up", up, highest, roof, at, z)
	}
}

// the tower (testdata/tower.glb), a metre 4 units, standing on the cell (3, 3): its door in the
// middle of its eastern wall, its ground floor at 0, its upper one at 16; its flight a metre
// wide from (100.4, 112.8) north to (100.4, 100.4), turned a quarter by winders there and on east
// to (111.6, 100.4)
const towerFloor float32 = 16

func TestStoreys_AWindingFlightOfAPlanIsItsLineWalkedUpAndDown(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	tower, out := g.At(3, 3), g.At(6, 3)
	l := newLodge(t, twoRooms{file: "tower.glb"}, flat,
		[]buildings.Row{{Mid: [2]float32{112, 112}}},
		walkerRow{At: g.CellCenter(out), Target: tower, On: upstairs, Back: true, Out: out})
	l.run(frame)
	st, under, foot, head, ok := l.b.Read(0).Board().Stair(tower, buildings.RoomStorey)
	m := g.CellCenter(tower)
	line := []geom.Vec{geom.NewVec(100.4, 112.8), geom.NewVec(100.4, 100.4),
		geom.NewVec(111.6, 100.4)}
	if !ok || st.Points != 3 || under != cell.OnDeck+groundStair || foot != 0 ||
		f32.Abs(head-towerFloor) > 1e-3 || f32.Abs(st.Width-4) > 1e-3 {
		t.Fatalf("the tower's flight is %+v from %v, %v to %v up (%v); want three points, 4 "+
			"wide, from its ground floor to the upper at 16", st, under, foot, head, ok)
	}
	for k, want := range line {
		if got := st.Line[k].Add(m); f32.Abs(got.X-want.X) > 1e-2 || f32.Abs(got.Y-want.Y) > 1e-2 {
			t.Errorf("the flight's point %d lies at %v, want %v", k, got, want)
		}
	}
	var up, down stepWalk
	walk := &up
	last, top := f32.Inf(1), false
	var at geom.Vec
	var z float32
	for range 120 * 60 {
		at, z, _, _ = l.walk(frame)
		onFlight := at.X > 98 && at.X < 113 && at.Y > 98 && at.Y < 115
		if !f32.IsInf(last, 1) && onFlight {
			walk.jump = max(walk.jump, f32.Abs(z-last))
		}
		last = z
		// round the winders, past the turn's square
		if onFlight && at.X > 103 && z > 3 && z < towerFloor-3 {
			walk.halfway = true
		}
		if c, _ := g.CellAt(at); c == tower && f32.Abs(z-towerFloor) < 0.05 &&
			f32.Hypot(at.X-m.X, at.Y-m.Y) < 4 {
			top, walk = true, &down
		}
	}
	switch c, _ := g.CellAt(at); {
	case !top:
		t.Fatalf("sent up the tower the walker stands at %v, %v up, never at the top", at, z)
	case !up.halfway || up.jump > stepRise/8:
		t.Errorf("going up the walker stood on the flight past its turn %v, rising %v a tick at "+
			"the most; want it up the winders step by step", up.halfway, up.jump)
	case !down.halfway || down.jump > stepRise/8:
		t.Errorf("going down the walker stood on the flight past its turn %v, falling %v a "+
			"tick at the most; want it down the winders step by step", down.halfway, down.jump)
	case c != out || f32.Abs(z) > 0.05:
		t.Errorf("sent out again the walker stands at %v, %v up, want on the ground of %v", at,
			z, out)
	}
}

// the house of two storeys as the town stands it
const storeysKind = "storeys"

// a room of the board as the lodge holds it, on every storey: its whole's floor, room and
// shelter, and its cells' floors by their storeys
type storeyRoom struct {
	z       world.Z
	shelter light.Shelter
	floors  map[cell.ID]cell.Floor
	storey  uint8
}

func (l *lodge) storeyRooms() []storeyRoom {
	at := map[uint64]int{}
	var out []storeyRoom
	for l.wholes.All(); l.wholes.Next(); {
		cur := l.wholes.Cursor()
		zs, roofs := l.wholeZ.Slice(cur), l.roof.Slice(cur)
		for i, id := range cur.IDs {
			at[uint64(id)] = len(out)
			out = append(out, storeyRoom{z: zs[i], shelter: roofs[i],
				floors: map[cell.ID]cell.Floor{}})
		}
	}
	for l.pieces.All(); l.pieces.Next(); {
		cur := l.pieces.Cursor()
		ons, floors := l.on.Slice(cur), l.floor.Slice(cur)
		for i, p := range l.piece.Slice(cur) {
			if k, ok := at[uint64(p.Whole)]; ok {
				out[k].floors[ons[i].Cell] = floors[i]
				out[k].storey = floors[i].Storey
			}
		}
	}
	return out
}

func TestStoreys_TheUpperRoomsStandOnTheNextStoreyOfTheirCellsLitByTheirOwnPanesAndLamps(
	t *testing.T) {
	l := newLodge(t, twoRooms{file: "storeys.glb"}, flat, []buildings.Row{{Mid: twoRoomsAt}})
	l.run(100 * time.Millisecond)
	west, east := l.g.At(2, 3), l.g.At(2, 2)
	out, _ := grid.Direction(l.g, 1, 0)
	north, _ := grid.Direction(l.g, 0, -1)
	south, _ := grid.Direction(l.g, 0, 1)
	rooms := l.storeyRooms()
	if len(rooms) != 4 {
		t.Fatalf("the house of two storeys stands %d rooms on the board, want its four",
			len(rooms))
	}
	type want struct {
		height, clear float32
		links         cell.Links
		open          int
	}
	wants := map[[2]uint32]want{
		{uint32(west), groundStair}:          {0, 10.4, 1<<out | 1<<north, 2},
		{uint32(east), groundStair}:          {0, 10.4, 1 << south, 1},
		{uint32(west), buildings.RoomStorey}: {upperFloor, 8.8, 1 << north, 1},
		{uint32(east), buildings.RoomStorey}: {upperFloor, 8.8, 1 << south, 1},
	}
	for _, r := range rooms {
		if len(r.floors) != 1 {
			t.Fatalf("a room stands on %d cells, want one: %+v", len(r.floors), r.floors)
		}
		for c, f := range r.floors {
			w, ok := wants[[2]uint32{uint32(c), uint32(f.Storey)}]
			switch {
			case !ok:
				t.Errorf("a room stands on %v's storey %d, off the house", c, f.Storey)
			case !f.Standing || f.Height != w.height || f32.Abs(f.Clear-w.clear) > 1e-2 ||
				f.Links != w.links:
				t.Errorf("the room on %v's storey %d stands %+v, want %v high, %v of room, "+
					"linked %b", c, f.Storey, f, w.height, w.clear, w.links)
			case r.shelter.Open != w.open || r.shelter.Lamp == ([3]float32{}):
				t.Errorf("the room on %v's storey %d is lit by %d openings and a lamp %v, want "+
					"%d and a lamp", c, f.Storey, r.shelter.Open, r.shelter.Lamp, w.open)
			}
			if f.Storey != buildings.RoomStorey {
				continue
			}
			// its pane 0.6 to 1.6 m over its floor, its lamp 1.95 m up
			o := r.shelter.Openings[0]
			if f32.Abs(o.Bottom-2.4) > 1e-2 || f32.Abs(o.Top-6.4) > 1e-2 ||
				f32.Abs(r.shelter.LampOver-7.8) > 1e-2 {
				t.Errorf("the room upstairs on %v is lit by %+v and a lamp %v up, want its own "+
					"pane from 2.4 to 6.4 over its floor and its lamp 7.8 up", c, o,
					r.shelter.LampOver)
			}
		}
	}
	var flights []cell.ID
	for l.landing.All(); l.landing.Next(); {
		cur := l.landing.Cursor()
		for i, st := range l.stair.Slice(cur) {
			if st.Runs() {
				flights = append(flights, l.landOn.Slice(cur)[i].Cell)
			}
		}
	}
	if len(flights) != 1 || flights[0] != east {
		t.Errorf("flights stand on %v, want one on the east room's cell, onto its upper floor",
			flights)
	}
}

func TestStoreys_AreLaidWithTheirHouseAtTheCloseScaleAloneAndTakenDownPastIt(t *testing.T) {
	g := newTownOf(t, built{kind: storeysKind, row: buildings.Row{Mid: twoRoomsAt}})
	for _, s := range nearAndPast(4) {
		g.zoom(s.zoom)
		g.run(s.d)
		if n, stood := countOf(g.rooms), len(g.standing()); n != s.rooms || stood != s.stood {
			t.Fatalf("seen at %v, the house stands as %d buildings and %d rooms, want %d and %d",
				s.zoom, stood, n, s.stood, s.rooms)
		}
	}
}

// ground 25 high under the house of two rooms' west wall, falling 5 a cell east of it: 20 under
// its door
func stepDown(p geom.Vec) float32 { return 25 - max(p.X-64, 0)*5/32 }

func TestRooms_TheStepsWindingBeforeADoorAreAFlightAWalkerClimbsInAndComesDown(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	west, before, out := g.At(2, 3), g.At(3, 3), g.At(3, 0)
	// straight out of the door and along its wall either way something stands; a path lies to
	// the north past the turn, away from the hinge of the door's leaf, swinging out: the steps
	// go out and round a turn of winders to their left
	block := func(x0, y0, x1, y1 float32) []geom.Vec {
		return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
			geom.NewVec(x0, y1)}
	}
	blocks := [][]geom.Vec{
		block(96.1, 104, 101.5, 108.5),
		block(96.1, 115.5, 101.5, 120),
		block(108.5, 110, 111, 114),
	}
	path := block(103.4, 20, 109.6, 103)
	l := newLodge(t, twoRooms{stairs: 8, path: path, blocks: blocks}, stepDown,
		[]buildings.Row{{Mid: twoRoomsAt}},
		walkerRow{At: g.CellCenter(out), Target: west, Back: true, Out: out})
	l.run(frame)
	st, under, foot, head, ok := l.b.Read(0).Board().Stair(before, buildings.RoomStorey)
	if !ok || under != cell.OnGround || st.Points != 3 || st.Check() != nil ||
		f32.Abs(head-25) > 1e-2 || foot > 21 {
		t.Fatalf("the board's flight before the door is %+v from %v, %v to %v up (%v); want "+
			"one round a turn of winders from the ground to the threshold at 25", st, under,
			foot, head, ok)
	}
	var up, down stepWalk
	walk := &up
	last, inside := f32.Inf(1), false
	var at geom.Vec
	var z float32
	for range 60 * 60 {
		at, z, _, _ = l.walk(frame)
		// off its foot too, where the ground falls across its width
		if !f32.IsInf(last, 1) && max(z, last) > stepDown(at)+0.05 {
			walk.jump = max(walk.jump, f32.Abs(z-last))
		}
		last = z
		if c, _ := g.CellAt(at); c == before && z > 21 && z < 24 {
			walk.halfway = true
		}
		if c, _ := g.CellAt(at); c == west && f32.Abs(z-25) < 0.05 {
			inside, walk = true, &down
		}
	}
	switch c, _ := g.CellAt(at); {
	case !inside:
		t.Fatalf("sent into the room up the steps the walker stands at %v, %v up, never in it",
			at, z)
	case !up.halfway || up.jump > stepRise/8:
		t.Errorf("going in the walker stood halfway up the steps %v, rising %v a tick at the "+
			"most; want it up them step by step", up.halfway, up.jump)
	case c != out || f32.Abs(z-stepDown(at)) > 0.05:
		t.Errorf("sent out again the walker stands at %v, %v up, want on the ground of %v", at,
			z, out)
	case !down.halfway || down.jump > stepRise/8:
		t.Errorf("going out the walker stood halfway down the steps %v, falling %v a tick at "+
			"the most; want it down them step by step", down.halfway, down.jump)
	}
}
