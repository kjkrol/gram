package buildings_test

import (
	"cmp"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/navigation"
	"github.com/kjkrol/uid"
)

// sent reports whether a walker of l still has an order
func (l *lodge) sent() bool {
	for l.walkers.All(); l.walkers.Next(); {
		if l.order.Slice(l.walkers.Cursor()) != nil {
			return true
		}
	}
	return false
}

// a walk up and down stairs: the most it rose or fell a tick between the floors given, where
// it stood last and how high, and whether its order was done
type stairWalk struct {
	jump    float32
	last    geom.Vec
	z       float32
	arrived bool
}

// stairWalk ticks l for as long as d at the most, till its walker's orders are done: how it rose
// and fell a tick off the floors at floors
func (l *lodge) stairWalk(d time.Duration, floors ...float32) stairWalk {
	var w stairWalk
	last := f32.Inf(1)
	onFloor := func(z float32) bool {
		for _, f := range floors {
			if f32.Abs(z-f) < 0.05 {
				return true
			}
		}
		return false
	}
	for range int(d / frame) {
		w.last, w.z, _, _ = l.walk(frame)
		if !f32.IsInf(last, 1) && !(onFloor(w.z) && onFloor(last)) {
			w.jump = max(w.jump, f32.Abs(w.z-last))
		}
		last = w.z
		if !l.sent() {
			w.arrived = true
			break
		}
	}
	return w
}

// standsAt says why a walker of l standing at at, z up, does not stand on the floor of the
// level on of c where the board has one stand: off the flights of steps and on the floor
func (l *lodge) standsAt(c cell.ID, on cell.Level, at geom.Vec, z float32) string {
	brd := l.b.Read(0).Board()
	if _, _, _, _, onStair := brd.OnStair(at, z, 1); onStair {
		return "on a flight of steps"
	}
	if got, _ := brd.CellAt(at); got != c {
		return "in another cell"
	}
	if _, told := brd.Stand(c, on); !told {
		return "on a level the board tells no place to stand on"
	}
	return ""
}

// the small house of a winding flight (testdata/winder.glb), a metre 8 units, on the cell (3, 3):
// its flight half a turn over the middle of its room, from its ground floor at 0.4 to its upper
// one at 24
const winderUpper float32 = 24

func TestStands_AWalkerSentUpAHalfTurnOverItsRoomsMiddleStandsOnTheFloorOffItAndComesDown(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	room, out := g.At(3, 3), g.At(6, 3)
	kind := twoRooms{file: "winder.glb", scale: 8}
	at := []buildings.Row{{Mid: [2]float32{112, 112}}}
	l := newLodge(t, kind, flat, at,
		walkerRow{At: g.CellCenter(out), Target: room, On: upstairs})
	l.run(frame)
	brd := l.b.Read(0).Board()
	st, _, foot, head, ok := brd.Stair(room, buildings.RoomStorey)
	if !ok || st.Points != 4 || f32.Abs(head-winderUpper) > 0.05 {
		t.Fatalf("the house's flight is %+v (%v) from %v to %v up, want half a turn up to %v",
			st, ok, foot, head, winderUpper)
	}
	if q, ok := st.Along(geom.Vec{}); !ok {
		t.Fatalf("the flight lies off its room's middle (%v), want over it", q)
	}
	up := l.stairWalk(60*time.Second, 0, foot, head)
	switch why := l.standsAt(room, cell.OnDeck+buildings.RoomStorey, up.last, up.z); {
	case !up.arrived || f32.Abs(up.z-head) > 0.05 || why != "":
		t.Fatalf("sent upstairs the walker stands at %v, %v up, done %v, %s; want it on the "+
			"upper floor off the flight", up.last, up.z, up.arrived, why)
	case up.jump > stepRise/8:
		t.Errorf("going up the walker rose %v a tick at the most, want it up step by step",
			up.jump)
	}
	l = newLodge(t, kind, flat, at,
		walkerRow{At: g.CellCenter(out), Target: room, On: upstairs, Back: true, Out: out})
	down := l.stairWalk(120*time.Second, 0, foot, head)
	if c, _ := g.CellAt(down.last); c != out || !down.arrived || down.jump > stepRise/8 {
		t.Errorf("sent up and out again the walker stands at %v in %v, done %v, rising or "+
			"falling %v a tick at the most; want it out on %v step by step", down.last, c,
			down.arrived, down.jump, out)
	}
}

// the stair hall of three storeys (testdata/stairhall.glb), a metre 4 units, turned 30 degrees
// round (128, 128), its rooms hung: in its own frame its front at x 11.6, its stairs up from x 4
var stairhallAt = buildings.Row{Mid: [2]float32{128, 128}, Turn: 30}

func stairhallPlace(x, y float32) geom.Vec {
	sin, cos := f32.Sincos(math.Pi / 6)
	return geom.NewVec(128+x*cos-y*sin, 128+x*sin+y*cos)
}

func TestStands_InAStairHallThatIsItsStairsAWalkerStandsOnTheFloorOfEachStoreyAndComesDownAndOut(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	out := g.At(7, 5)
	kind := twoRooms{file: "stairhall.glb", hung: 8}
	at := []buildings.Row{stairhallAt}
	l := newLodge(t, kind, flat, at)
	l.run(frame)
	r := roomedOf(t, l)
	hall, _ := r.CellAt(stairhallPlace(0, 0))
	if !r.Walled(hall) {
		t.Fatalf("the stair hall hangs no room at %v", hall)
	}
	brd := l.b.Read(0).Board()
	var floors [4]float32 // the hall's three, the ground's last
	for s := uint8(1); s <= 2; s++ {
		st, _, foot, head, ok := brd.Stair(hall, s)
		if !ok || st.Landings == 0 {
			t.Fatalf("no stair of two flights leads onto the hall's storey %d: %+v", s, st)
		}
		floors[s-1], floors[s] = foot, head
	}
	for k := range uint8(3) {
		on := cell.OnDeck + cell.Level(k)
		l := newLodge(t, kind, flat, at, walkerRow{At: g.CellCenter(out), Target: hall,
			On: navigation.On(on), Slim: true})
		w := l.stairWalk(120*time.Second, floors[:]...)
		switch why := l.standsAt(hall, on, w.last, w.z); {
		case !w.arrived || f32.Abs(w.z-floors[k]) > 0.05 || why != "":
			t.Errorf("sent to the hall's storey %d the walker stands at %v, %v up, done %v, "+
				"%s; want it on the floor at %v off the stairs", k, w.last, w.z, w.arrived, why,
				floors[k])
		case w.jump > stepRise/8:
			t.Errorf("sent to the hall's storey %d the walker rose %v a tick at the most, want "+
				"it up step by step", k, w.jump)
		}
	}
	l = newLodge(t, kind, flat, at, walkerRow{At: g.CellCenter(out), Target: hall,
		On: navigation.On(cell.OnDeck + 2), Back: true, Out: out, Slim: true})
	w := l.stairWalk(240*time.Second, floors[:]...)
	if c, _ := r.CellAt(w.last); c != out || !w.arrived || f32.Abs(w.z) > 0.05 ||
		w.jump > stepRise/8 {
		t.Errorf("sent to the top of the hall and out the walker stands at %v in %v, %v up, "+
			"done %v, rising or falling %v a tick at the most; want it down both stairs and "+
			"out on %v", w.last, c, w.z, w.arrived, w.jump, out)
	}
}

func TestStands_TwoWalkersSentToOneStoreyOfTheStairHallStandApartOnItsFloor(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	kind := twoRooms{file: "stairhall.glb", hung: 8}
	at := []buildings.Row{stairhallAt}
	l := newLodge(t, kind, flat, at)
	l.run(frame)
	r := roomedOf(t, l)
	hall, _ := r.CellAt(stairhallPlace(0, 0))
	on := cell.OnDeck + 1
	l = newLodge(t, kind, flat, at,
		walkerRow{At: g.CellCenter(g.At(7, 5)), Target: hall, On: navigation.On(on), Slim: true},
		walkerRow{At: g.CellCenter(g.At(7, 3)), Target: hall, On: navigation.On(on), Slim: true})
	for range int(120 * time.Second / frame) {
		if l.run(frame); !l.sent() {
			break
		}
	}
	var places []geom.Vec
	var heights []float32
	for l.walkers.All(); l.walkers.Next(); {
		zs := l.z.Slice(l.walkers.Cursor())
		for i, b := range l.base.Slice(l.walkers.Cursor()) {
			places, heights = append(places, b.Pos.Center()), append(heights, zs[i].Altitude)
		}
	}
	if l.sent() || len(places) != 2 {
		t.Fatalf("the two walkers sent to the hall's storey 1 stand at %v, %v up, orders done "+
			"%v; want both there", places, heights, !l.sent())
	}
	for k, p := range places {
		if why := l.standsAt(hall, on, p, heights[k]); why != "" {
			t.Errorf("a walker stands at %v, %v up, %s; want on the storey's floor off the "+
				"stairs", p, heights[k], why)
		}
	}
	// slim walkers' boxes, 2 across, kept apart by their bodies
	if d := places[1].Sub(places[0]); max(f32.Abs(d.X), f32.Abs(d.Y)) < 2 {
		t.Errorf("the two walkers stand at %v and %v, their boxes one in another", places[0],
			places[1])
	}
}

// the stair hall of three storeys on the level of decks, a metre a unit, its middle at (300,
// 440), its front east, its entrance in the middle of its front
const stairhallTag = "stairhall"

var stairhallFiles fs.FS

var stairhallHouses = []bakedHouse{{stairhallTag, "stairhall.glb", hallMapped,
	[2]float32{2.9, 1.6}, [2]float32{2.9, 0}}}

func TestStands_OnAMapsCellsAWalkerStandsOnTheFloorOfEachStoreyOfAStairHall(t *testing.T) {
	baked := bakedLevel(t, &stairhallFiles, stairhallHouses)
	l := newBakedLodge(t, baked, stairhallHouses)
	hall, _ := l.g.CellAt(hallMapped([2]float32{0, 0}))
	if !l.g.Walled(hall) {
		t.Fatalf("the stair hall stands on %v, want a walled cell", hall)
	}
	l.ecs.Tick(frame)
	brd := l.b.Read(0).Board()
	var floors [3]float32
	for s := uint8(1); s <= 2; s++ {
		_, _, foot, head, ok := brd.Stair(hall, s)
		if !ok {
			t.Fatalf("no stair leads onto the hall's storey %d", s)
		}
		floors[s-1], floors[s] = foot, head
	}
	walk := func(l *mappedLodge, d time.Duration) (w stairWalk, ground float32) {
		last := f32.Inf(1)
		for range int(d / frame) {
			l.ecs.Tick(frame)
			w.last, w.z = l.at()
			// on the stairs, behind the strip before them
			if q := w.last.Sub(geom.NewVec(300, 440)); !f32.IsInf(last, 1) && q.X < 1.05 &&
				f32.Abs(q.Y) < 1.3 {
				w.jump = max(w.jump, f32.Abs(w.z-last))
			}
			last = w.z
			if !l.sent() {
				w.arrived = true
				break
			}
		}
		return w, w.z
	}
	for k := range uint8(3) {
		on := cell.OnDeck + cell.Level(k)
		sent := newBakedLodge(t, baked, stairhallHouses, walkerRow{At: geom.NewVec(330, 440),
			Target: hall, On: navigation.On(on)})
		w, _ := walk(sent, 120*time.Second)
		_, _, _, _, onStair := brd.OnStair(w.last, w.z, 0.2)
		switch {
		case !w.arrived || f32.Abs(w.z-floors[k]) > 0.02 || onStair:
			t.Errorf("sent to the hall's storey %d the walker stands at %v, %v up, done %v, on "+
				"the stairs %v; want it on the floor at %v", k, w.last, w.z, w.arrived, onStair,
				floors[k])
		case w.jump > stepRise/4/8:
			t.Errorf("sent to the hall's storey %d the walker rose %v a tick at the most, want "+
				"it up step by step", k, w.jump)
		}
	}
}

// sent reports whether a walker of l still has an order
func (l *mappedLodge) sent() bool {
	for l.walkers.All(); l.walkers.Next(); {
		if l.order.Slice(l.walkers.Cursor()) != nil {
			return true
		}
	}
	return false
}

// a room of the board a test sends a walker to: its cell and level
type roomAt struct {
	c  cell.ID
	on cell.Level
}

// roomsOn are the rooms the lodge's houses stand on its cells, by storey and cell
func (l *lodge) roomsOn() []roomAt {
	var out []roomAt
	seen := map[roomAt]bool{}
	for l.pieces.All(); l.pieces.Next(); {
		cur := l.pieces.Cursor()
		ons, floors := l.on.Slice(cur), l.floor.Slice(cur)
		for i := range cur.IDs {
			if r := (roomAt{ons[i].Cell, floors[i].Level()}); floors[i].Room() && !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b roomAt) int {
		return cmp.Or(cmp.Compare(a.on, b.on), cmp.Compare(a.c, b.c))
	})
	return out
}

// goTo has the lodge's walker sent to c's level on by a click's order and ticks till it is done
// or d is up: where it stands, how high, and the cell and level it stands on
func (l *lodge) goTo(c cell.ID, on cell.Level, d time.Duration) (geom.Vec, float32, cell.ID,
	cell.Level) {
	walker := l.walkerID()
	level := navigation.OnGround
	if on != cell.OnGround {
		level = navigation.On(on)
	}
	l.w.Write().Carrier().PutFrom(walker, navigation.MoveTo{Cell: c, Level: level})
	l.run(3 * frame)
	for range int(d / frame) {
		if l.run(frame); !l.sent() {
			break
		}
	}
	var at geom.Vec
	var z float32
	for l.walkers.All(); l.walkers.Next(); {
		cur := l.walkers.Cursor()
		at, z = l.base.Slice(cur)[0].Pos.Center(), l.z.Slice(cur)[0].Altitude
	}
	got, lv, _ := l.b.Read(0).Board().LevelFor(at, z, 1)
	return at, z, got, lv
}

func TestStands_EveryRoomOfEveryStoreyOfAHouseIsGoneToByAClicksOrderAndStoodIn(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	out := g.At(7, 5)
	for _, c := range []struct {
		file  string
		at    buildings.Row
		rooms int
	}{{"flats.glb", stairhallAt, 10}, {"stairhall.glb", stairhallAt, 3}} {
		t.Run(c.file, func(t *testing.T) {
			l := newLodge(t, twoRooms{file: c.file, hung: 16}, flat, []buildings.Row{c.at},
				walkerRow{At: g.CellCenter(out), Target: out, Slim: true})
			l.run(frame)
			rooms := l.roomsOn()
			if len(rooms) != c.rooms {
				t.Fatalf("the house stands %d rooms on the board, want %d", len(rooms), c.rooms)
			}
			for _, r := range rooms {
				at, z, got, on := l.goTo(r.c, r.on, 120*time.Second)
				if got != r.c || on != r.on {
					t.Errorf("sent to %v on %v the walker stands at %v, %v up, in %v on %v",
						r.c, r.on, at, z, got, on)
				}
			}
			at, z, got, on := l.goTo(out, cell.OnGround, 120*time.Second)
			if got != out || on != cell.OnGround {
				t.Errorf("sent out again the walker stands at %v, %v up, in %v on %v", at, z,
					got, on)
			}
		})
	}
}

func TestStands_AWalkerCrossingAHallGoesRoundTheFlightAlongItsSideAndStepsOnItByItsFoot(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	out := g.At(7, 5)
	row := buildings.Row{Mid: [2]float32{133.3, 131.7}, Turn: 20}
	l := newLodge(t, twoRooms{file: "sidestair.glb", hung: 16}, flat, []buildings.Row{row},
		walkerRow{At: g.CellCenter(out), Target: out, Slim: true})
	l.run(frame)
	rooms := l.roomsOn()
	if len(rooms) != 6 {
		t.Fatalf("the house stands %d rooms on the board, want its six", len(rooms))
	}
	// the hall: the room of the ground floor whose cell carries the flight
	brd := l.b.Read(0).Board()
	var hall cell.ID
	var st cell.Stair
	var top float32
	var rooms0 []roomAt
	for _, r := range rooms {
		if s, _, _, head, ok := brd.Stair(r.c, buildings.RoomStorey); ok &&
			r.on == rooms[0].on {
			hall, st, top = r.c, s, head
		}
		if r.on == rooms[0].on {
			rooms0 = append(rooms0, r)
		}
	}
	if hall == 0 || len(rooms0) != 3 {
		t.Fatalf("no ground room carries the flight (%v) or the ground floor stands %d rooms",
			hall, len(rooms0))
	}
	r, _ := grid.RoomedOf(l.g)
	mid := r.CellCenter(hall)
	foot, head := mid.Add(st.Line[0]), mid.Add(st.Line[st.Points-1])
	run := head.Sub(foot)
	long := f32.Hypot(run.X, run.Y)
	run = geom.NewVec(run.X/long, run.Y/long)
	// where along the flight and how far off its middle line p lies
	along := func(p geom.Vec) (float32, float32) {
		d := p.Sub(foot)
		return d.X*run.X + d.Y*run.Y, f32.Abs(d.X*run.Y - d.Y*run.X)
	}
	var sides []roomAt
	for _, rm := range rooms0 {
		if rm.c != hall {
			sides = append(sides, rm)
		}
	}
	walker := l.walkerID()
	send := func(to roomAt) {
		level := navigation.On(to.on)
		l.w.Write().Carrier().PutFrom(walker, navigation.MoveTo{Cell: to.c, Level: level})
		l.run(3 * frame)
	}
	l.goTo(sides[0].c, sides[0].on, 60*time.Second)
	for k, to := range []roomAt{sides[1], sides[0]} {
		send(to)
		var high float32
		var at geom.Vec
		for range int(60 * time.Second / frame) {
			var z float32
			at, z, _, _ = l.walk(frame)
			high = max(high, z)
			if !l.sent() {
				break
			}
		}
		if got, _ := r.CellAt(at); got != to.c || high > 0.3 {
			t.Errorf("crossing the hall %d the walker rose %v and stands at %v in %v, want on "+
				"the ground floor in %v", k, high, at, got, to.c)
		}
	}
	// up to the upper floor over the room it stands in: onto the flight by its foot
	var up roomAt
	for _, rm := range rooms {
		if rm.c == sides[0].c && rm.on != sides[0].on {
			up = rm
		}
	}
	send(up)
	var climbing, climbed bool
	for range int(60 * time.Second / frame) {
		at, z, _, _ := l.walk(frame)
		// off the floor under the flight, under the one it leads onto: on its steps, come onto
		// them from the floor under by the foot
		if on := z > 0.1 && z < top-0.1; on && !climbing {
			if a, off := along(at); off > st.Width/2 || a > st.Width {
				t.Errorf("the walker came onto the flight %v along it and %v off its line, %v "+
					"up, off its foot", a, off, z)
			}
		}
		climbing = z > 0.1 && z < top-0.1
		climbed = climbed || climbing
		if !l.sent() {
			break
		}
	}
	if !climbed {
		t.Errorf("sent upstairs the walker never climbed the flight")
	}
	if at, z, got, lv := l.goTo(up.c, up.on, time.Second); got != up.c || lv != up.on {
		t.Errorf("sent upstairs the walker stands at %v, %v up, in %v on %v, want in %v on %v",
			at, z, got, lv, up.c, up.on)
	}
}

// walkerID is the lodge's walker
func (l *lodge) walkerID() (id uid.UID64) {
	for l.walkers.All(); l.walkers.Next(); {
		id = l.walkers.Cursor().IDs[0]
	}
	return id
}

func TestStands_EveryRoomOfAHouseWhoseStairHallIsItsFlightIsStoodInOnItsFloor(t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	for _, turn := range []float32{45, 300} {
		t.Run(fmt.Sprintf("turned %v", turn), func(t *testing.T) {
			sin, cos := f32.Sincos(turn * math.Pi / 180)
			// before its door, at (13.5, 4) of its frame
			start := geom.NewVec(133.3+28*cos-4*sin, 131.7+28*sin+4*cos)
			out, _ := g.CellAt(start)
			row := buildings.Row{Mid: [2]float32{133.3, 131.7}, Turn: turn}
			l := newLodge(t, twoRooms{file: "straighthall.glb", hung: 16}, flat,
				[]buildings.Row{row}, walkerRow{At: start, Target: out, Slim: true})
			l.run(frame)
			rooms := l.roomsOn()
			if len(rooms) != 8 {
				t.Fatalf("the house stands %d rooms on the board, want its eight", len(rooms))
			}
			brd := l.b.Read(0).Board()
			for _, r := range rooms {
				at, z, got, on := l.goTo(r.c, r.on, 60*time.Second)
				b := brd.Built(r.c)
				floor := b.On(r.on).Height
				if got != r.c || on != r.on || f32.Abs(z-floor) > 0.1 {
					t.Errorf("sent to %v on %v the walker stands at %v, %v up, in %v on %v; "+
						"want on its floor at %v", r.c, r.on, at, z, got, on, floor)
				}
			}
			if at, z, got, on := l.goTo(out, cell.OnGround, 60*time.Second); got != out ||
				on != cell.OnGround {
				t.Errorf("sent out the walker stands at %v, %v up, in %v on %v", at, z, got, on)
			}
		})
	}
}

func TestStands_AStairHallsFloorIsReachedFromItsDoorButWithinTheTurnOfItsFlight(t *testing.T) {
	// turned 180 at the sweep's middle, the flight off its ground floor turns half round about
	// x 129.3 to 141.3 on y 129.1 and 134.3, 4.8 wide: a slit 0.4 wide between its legs
	kind := twoRooms{file: "stairhall.glb", scale: 4, hung: 16, stairs: 8, lone: true, reach: 128}
	l := newLodge(t, kind, flat, []buildings.Row{{Mid: [2]float32{sweptMid.X, sweptMid.Y},
		Turn: 180}})
	l.run(frame)
	room := l.roomsOn()[0]
	brd := l.b.Read(0).Board()
	stand, told := brd.Stand(room.c, room.on)
	if !told || !brd.LeadsIn(room.c, room.on, stand, 1) {
		t.Errorf("the place told on %v/%d, %v (%v), is not reached", room.c, room.on, stand, told)
	}
	if within := geom.NewVec(135, 131.7); brd.LeadsIn(room.c, room.on, within, 1) {
		t.Errorf("%v between the flight's legs is reached", within)
	}
}
