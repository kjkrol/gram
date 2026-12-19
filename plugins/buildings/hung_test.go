package buildings_test

import (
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
)

// the house of two rooms turned 30 degrees round (128, 128), off whole cells: its door's
// threshold, the middle of its outer face, at (16, 16) of its frame, opening out along its x
var turnedAt = buildings.Row{Mid: [2]float32{128, 128}, Turn: 30}

// turned is the place of the turned house's frame at x, y
func turned(x, y float32) geom.Vec {
	sin, cos := f32.Sincos(math.Pi / 6)
	return geom.NewVec(128+x*cos-y*sin, 128+x*sin+y*cos)
}

// the turned house's door, the way out of it, and a place 4 m before it, in the cell before it
var (
	turnedDoor = turned(16, 16)
	turnedOut  = turned(1, 0).Sub(turned(0, 0))
	beforeDoor = turned(32, 16)
)

func roomedOf(t *testing.T, l *lodge) grid.Roomed {
	t.Helper()
	r, ok := grid.RoomedOf(l.g)
	if !ok {
		t.Fatal("the lodge's grid hangs no rooms")
	}
	return r
}

// along is the place p moved by k along v
func along(p, v geom.Vec, k float32) geom.Vec { return geom.NewVec(p.X+v.X*k, p.Y+v.Y*k) }

func TestHung_AModelTurnedOffWholeCellsHangsARoomOfItsGroundFloorACellEnteredByItsDoor(
	t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt})
	l.run(100 * time.Millisecond)
	r := roomedOf(t, l)
	rooms := l.rooms()
	if len(rooms) != 2 {
		t.Fatalf("the house turned stands %d rooms on the board, want its two", len(rooms))
	}
	front, ok := r.CellAt(along(turnedDoor, turnedOut, -2))
	if !ok || !r.Walled(front) {
		t.Fatalf("just in by the door lies %v, want a room hung", front)
	}
	before, _ := r.CellAt(along(turnedDoor, turnedOut, 2))
	if r.Hung(before) {
		t.Fatalf("just out of the door lies %v, want the lattice's cell", before)
	}
	var cells []cell.ID
	for _, rm := range rooms {
		for c, f := range rm.floors {
			cells = append(cells, c)
			if !r.Walled(c) || !f.Standing || f.Storey != buildings.RoomStorey {
				t.Errorf("a room stands on %v (hung %v) as %+v, want a room standing on a cell "+
					"hung", c, r.Walled(c), f)
			}
			if c, _ := r.CellAt(r.CellCenter(c)); !slices.Contains(cells, c) {
				t.Errorf("the middle of a room lies in %v, off its cell", c)
			}
		}
	}
	back := slices.IndexFunc(cells, func(c cell.ID) bool { return c != front })
	if back < 0 {
		t.Fatalf("the rooms stand on %v, want two cells", cells)
	}
	in, other := rooms[0].floors[front], cells[back]
	if _, ok := rooms[0].floors[front]; !ok {
		in = rooms[1].floors[front]
	}
	door, ok := grid.Way(r, front, before)
	switch {
	case !ok || !in.Links.Has(door) || in.Door.Width != 4:
		t.Errorf("the front room on %v leads out to %v by its way %d (%v), links %b, door %+v; "+
			"want out by its door 4 wide", front, before, door, ok, in.Links, in.Door)
	case r.PassageWidth(front, door) != 4:
		t.Errorf("the door is %v wide, want 4", r.PassageWidth(front, door))
	}
	if n, ok := r.Toward(before, r.Back(front, door)); !ok || n != front {
		t.Errorf("into the house from %v by its way %d leads into %v, want the front room",
			before, r.Back(front, door), n)
	}
	if way, ok := grid.Way(r, front, other); !ok || !in.Links.Has(way) {
		t.Errorf("the front room leads into the other by %d (%v), links %b, want the doorway",
			way, ok, in.Links)
	}
	if c, _ := r.CellAt(turned(0, 40)); r.Hung(c) {
		t.Errorf("a place off the house lies in %v, want the lattice's", c)
	}
}

// a walk through a house: the most it rose or fell a tick between its floors, whether it stood
// on its upper floor in want, and where it stood last, how high
type hungWalk struct {
	jump      float32
	upstairs  bool
	last      geom.Vec
	z         float32
	hung, out bool
}

// walkHung ticks l for as long as d, watching the walker: its rise and fall a tick between the
// ground and upper, upper standing over the house's ground, whether it stood upstairs in want
func (l *lodge) walkHung(d time.Duration, r grid.Roomed, upper float32, want cell.ID) hungWalk {
	var w hungWalk
	last := f32.Inf(1)
	for range int(d / frame) {
		at, z, _, _ := l.walk(frame)
		if !f32.IsInf(last, 1) && (z > 0.05 && z < upper-0.05 || last > 0.05 &&
			last < upper-0.05) {
			w.jump = max(w.jump, f32.Abs(z-last))
		}
		last = z
		c, _ := r.CellAt(at)
		w.upstairs = w.upstairs || c == want && f32.Abs(z-upper) < 0.05
		w.hung = w.hung || r.Hung(c)
		w.last, w.z = at, z
	}
	return w
}

func TestHung_AWalkerGoesUpIntoARoomUpstairsOfAHouseTurnedAndBackOutStepByStep(t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8, file: "storeys.glb"}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	out, _ := r.CellAt(turned(48, -48))
	l = newLodge(t, twoRooms{hung: 8, file: "storeys.glb"}, flat, []buildings.Row{turnedAt},
		walkerRow{At: beforeDoor, Target: front, On: upstairs, Back: true, Out: out, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	w := l.walkHung(60*time.Second, r, upperFloor, front)
	switch c, _ := r.CellAt(w.last); {
	case !w.upstairs:
		t.Fatalf("sent into the front room upstairs the walker never stood there; it stands at "+
			"%v, %v up", w.last, w.z)
	case w.jump > stepRise/8:
		t.Errorf("between the floors the walker rose or fell %v a tick at the most, want it up "+
			"and down the flight step by step", w.jump)
	case c != out || f32.Abs(w.z) > 0.05:
		t.Errorf("sent out again the walker stands at %v, %v up, want on the ground of %v",
			w.last, w.z, out)
	}
}

// two small houses of two storeys (testdata/house.glb), 12.8 across, on one cell, (4, 4): the
// west one turned to open west, the east one east, a gap of 3.2 between them
var (
	westHut = buildings.Row{Mid: [2]float32{136, 144}, Turn: 180}
	eastHut = buildings.Row{Mid: [2]float32{152, 144}}
)

func TestHung_TwoHousesOnOneCellAreEachEnteredByItsOwnDoor(t *testing.T) {
	huts := []buildings.Row{westHut, eastHut}
	l := newLodge(t, twoRooms{hung: 8, file: "house.glb"}, flat, huts)
	l.run(frame)
	r := roomedOf(t, l)
	west, _ := r.CellAt(geom.NewVec(westHut.Mid[0], westHut.Mid[1]))
	east, _ := r.CellAt(geom.NewVec(eastHut.Mid[0], eastHut.Mid[1]))
	cell44 := l.g.At(4, 4)
	if !r.Walled(west) || !r.Walled(east) || west == east {
		t.Fatalf("the huts stand on %v and %v, want a room hung each", west, east)
	}
	if r.Degree(cell44) != 10 {
		t.Fatalf("the cell both stand on has %d ways, want its 8 and their two doors",
			r.Degree(cell44))
	}
	for _, c := range []cell.ID{west, east} {
		if at, _ := r.Anchor(c); at != cell44 {
			t.Errorf("the room %v opens onto %v, want %v", c, at, cell44)
		}
	}
	for name, sent := range map[string]struct {
		from        geom.Vec
		room, other cell.ID
		door        geom.Vec
	}{
		"west": {geom.NewVec(122, 144), west, east, geom.NewVec(129.6, 144)},
		"east": {geom.NewVec(166, 144), east, west, geom.NewVec(158.4, 144)},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLodge(t, twoRooms{hung: 8, file: "house.glb"}, flat, huts,
				walkerRow{At: sent.from, Target: sent.room, Slim: true})
			l.run(frame)
			last, _, first, entered := l.walk(30*time.Second, sent.room, sent.other)
			c, _ := roomedOf(t, l).CellAt(last)
			switch {
			case !entered || c != sent.room:
				t.Fatalf("sent into its hut the walker stands at %v in %v, want in %v", last,
					c, sent.room)
			case f32.Hypot(first.X-sent.door.X, first.Y-sent.door.Y) > 4:
				t.Errorf("the walker came in at %v, want by its hut's door at %v", first,
					sent.door)
			}
		})
	}
}

func TestHung_AHouseTakenDownTakesItsRoomsAndAWalkerSentInIsRoutedAnew(t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	l = newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt},
		walkerRow{At: turned(64, 16), Target: front, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	l.run(time.Second)
	if route := l.route(); !slices.Contains(route, front) {
		t.Fatalf("sent into the front room the walker's route is %v, want through %v", route,
			front)
	}
	if stood, hung := l.p.Entities(); stood != 1 || hung < 2 {
		t.Fatalf("standing, the house is %d entities and its rooms hung %d, want one and its "+
			"rooms", stood, hung)
	}
	if !l.p.TakeDown(twoRoomsKind, turnedAt) {
		t.Fatal("the house stood was not taken down")
	}
	w := l.walkHung(20*time.Second, r, upperFloor, 0)
	if r.Walled(front) || len(l.rooms()) != 0 {
		t.Fatalf("taken down, the house's room hangs still (%v), %d rooms stand", r.Walled(front),
			len(l.rooms()))
	}
	if stood, hung := l.p.Entities(); stood+hung != 0 {
		t.Errorf("taken down, the house is %d entities and its rooms hung %d, want none", stood,
			hung)
	}
	if c, _ := r.CellAt(along(turnedDoor, turnedOut, -2)); r.Hung(c) {
		t.Errorf("where the front room stood lies %v, want the lattice's", c)
	}
	if route := l.route(); slices.ContainsFunc(route, r.Hung) || w.hung {
		t.Errorf("the walker's route is %v and it stood in a room %v, want neither once the "+
			"house is down", route, w.hung)
	}
}

func TestHung_AWalkerInARoomComesBackInItWithALoadAndWalksOut(t *testing.T) {
	t.Chdir(t.TempDir())
	l := newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	out, _ := r.CellAt(turned(48, -48))
	rows := []buildings.Row{turnedAt}
	sent := walkerRow{At: beforeDoor, Target: front, Back: true, Out: out, Slim: true}
	l, eng := lodgeOf(twoRooms{hung: 8}, flat, rows, sent)
	if err := l.init(eng); err != nil {
		t.Fatal(err)
	}
	r = roomedOf(t, l)
	var in bool
	for range 600 {
		at, _, _, _ := l.walk(frame)
		if c, _ := r.CellAt(at); c == front {
			in = true
			break
		}
	}
	if !in {
		t.Fatal("the walker never came into the front room")
	}
	hung := l.p.HungAt()
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, eng := lodgeOf(twoRooms{hung: 8}, flat, rows, sent)
	if err := eng.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := eng.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	loaded := roomedOf(t, again)
	if !loaded.Walled(front) || len(again.rooms()) != 2 {
		t.Fatalf("loaded, the front room hangs %v and %d rooms stand, want both as saved",
			loaded.Walled(front), len(again.rooms()))
	}
	if got := again.p.HungAt(); !slices.EqualFunc(got, hung, slices.Equal) || len(hung) != 1 {
		t.Fatalf("loaded, the house's rooms hang at %v, saved at %v", got, hung)
	}
	at, _, _, _ := again.walk(frame)
	if c, _ := loaded.CellAt(at); c != front {
		t.Fatalf("loaded, the walker stands at %v in %v, want in the front room %v", at, c, front)
	}
	last, z, _, _ := again.walk(30 * time.Second)
	if c, _ := loaded.CellAt(last); c != out || f32.Abs(z) > 0.05 {
		t.Errorf("loaded, sent out the walker stands at %v in %v, %v up, want on the ground of %v",
			last, c, z, out)
	}
}

func TestHung_TheBoardTellsTheDoorOfAHouseOpeningInwardSoAndKeepsItThroughASave(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, inward := range []bool{false, true} {
		kind := twoRooms{hung: 8, inward: inward}
		rows := []buildings.Row{turnedAt}
		l, eng := lodgeOf(kind, flat, rows)
		if err := l.init(eng); err != nil {
			t.Fatal(err)
		}
		if doors, in := l.doorsIn(); doors != 1 || in != doors && inward || in != 0 && !inward {
			t.Fatalf("its door opening inward %v, %d of the %d rooms with a door are told so",
				inward, in, doors)
		}
		if err := eng.Save(""); err != nil {
			t.Fatalf("Save: %v", err)
		}
		again, eng := lodgeOf(kind, flat, rows)
		if err := eng.Load("", ""); err != nil {
			t.Fatalf("Load: %v", err)
		}
		if err := eng.Init(); err != nil {
			t.Fatalf("Init from the save: %v", err)
		}
		again.run(frame)
		if doors, in := again.doorsIn(); doors != 1 || in != doors && inward || in != 0 && !inward {
			t.Errorf("loaded, its door opening inward %v, %d of the %d rooms with a door are told "+
				"so", inward, in, doors)
		}
	}
}

// doorsIn is how many rooms the board tells of the lodge's houses have a door, and how many of
// all its rooms it tells their door's leaf swings into them
func (l *lodge) doorsIn() (doors, inward int) {
	for _, r := range l.roomsOn() {
		b := l.b.Read(0).Board().Built(r.c)
		f := b.On(r.on)
		if f.Door.Width > 0 {
			doors++
		}
		if f.Inward {
			inward++
		}
	}
	return doors, inward
}

// route is the steps the walker's route has left
func (l *lodge) route() []cell.ID {
	var out []cell.ID
	for l.walkers.All(); l.walkers.Next(); {
		orders := l.order.Slice(l.walkers.Cursor())
		if orders == nil {
			continue
		}
		p := orders[0].Path
		out = append(out, p.Steps[p.Index:p.Length]...)
	}
	return out
}

func TestHung_AWalkerPassingAHouseHungIsLedRoundIt(t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	far, _ := r.CellAt(turned(-40, 0))
	l = newLodge(t, twoRooms{hung: 8}, flat, []buildings.Row{turnedAt},
		walkerRow{At: turned(40, 0), Target: far, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	last, _, _, _ := l.walk(20 * time.Second)
	if c, _ := r.CellAt(last); c != far {
		t.Errorf("sent past the house the walker stands at %v in %v, want in %v beyond it", last,
			c, far)
	}
}

// porchOf is the porch hung before the turned house's door and its landing's flight: the open
// cell the door of the front room leads into; false where none hangs
func (l *lodge) porchOf(t *testing.T, r grid.Roomed) (cell.ID, cell.Stair, bool) {
	t.Helper()
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	for i := range r.Degree(front) {
		c, _ := r.Toward(front, i)
		if !r.Hung(c) || r.Walled(c) {
			continue
		}
		st, under, foot, head, ok := l.b.Read(0).Board().Stair(c, buildings.RoomStorey)
		if !ok || under != cell.OnGround || foot >= head || st.Check() != nil {
			t.Fatalf("the porch %v's flight is %+v from %v, %v to %v up (%v), want one from "+
				"the ground up to its landing", c, st, under, foot, head, ok)
		}
		return c, st, true
	}
	return 0, cell.Stair{}, false
}

// climbHung ticks l for as long as d, a walker sent up the porch's steps into a room of the
// turned house and down again: how it went up and down between the ground and the threshold at
// sill, whether it stood in the front room at the threshold, and where it stood last, how high
func (l *lodge) climbHung(d time.Duration, r grid.Roomed, sill float32) (up, down stepWalk,
	inside bool, at geom.Vec, z float32) {
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	walk := &up
	last := f32.Inf(1)
	for range int(d / frame) {
		at, z, _, _ = l.walk(frame)
		if !f32.IsInf(last, 1) {
			walk.jump = max(walk.jump, f32.Abs(z-last))
		}
		last = z
		if z > falling(at)+0.5 && z < sill-0.5 {
			walk.halfway = true
		}
		if c, _ := r.CellAt(at); c == front && f32.Abs(z-sill) < 0.05 {
			inside, walk = true, &down
		}
	}
	return up, down, inside, at, z
}

func TestHung_AHouseOnABankIsEnteredUpTheStepsOfItsPorchAndLeftDownThemStepByStep(
	t *testing.T) {
	kind := twoRooms{hung: 8, stairs: 8}
	l := newLodge(t, kind, falling, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	porch, st, ok := l.porchOf(t, r)
	if !ok {
		t.Fatal("no porch hangs before the door of the house on the bank")
	}
	// straight out of the door, its foot on the lattice's cell its porch opens onto
	m := r.CellCenter(porch)
	run := st.Line[st.Points-1].Sub(st.Line[0])
	foot, _ := r.CellAt(m.Add(st.Line[0]))
	at, _ := r.Anchor(porch)
	if dot := (run.X*turnedOut.X + run.Y*turnedOut.Y) / f32.Hypot(run.X, run.Y); dot > -0.99 {
		t.Errorf("the flight climbs %v, want straight in against the way out %v", run, turnedOut)
	}
	if foot != porch || r.Hung(at) {
		t.Errorf("the flight's foot lies in %v and the porch opens onto %v, want on the porch "+
			"and onto the lattice", foot, at)
	}
	_, _, _, sill, _ := l.b.Read(0).Board().Stair(porch, buildings.RoomStorey)
	far, _ := r.CellAt(turned(-16, -16))
	out, _ := r.CellAt(turned(60, 16))
	l = newLodge(t, kind, falling, []buildings.Row{turnedAt},
		walkerRow{At: turned(60, 16), Target: far, Back: true, Out: out, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	up, down, inside, last, z := l.climbHung(40*time.Second, r, sill)
	switch c, _ := r.CellAt(last); {
	case !inside:
		t.Fatalf("sent into the house up its steps the walker stands at %v, %v up, never in it",
			last, z)
	case !up.halfway || up.jump > stepRise/8:
		t.Errorf("going in the walker stood halfway up the steps %v, rising %v a tick at the "+
			"most; want it up them step by step", up.halfway, up.jump)
	case !down.halfway || down.jump > stepRise/8:
		t.Errorf("going out the walker stood halfway down the steps %v, falling %v a tick at "+
			"the most; want it down them step by step", down.halfway, down.jump)
	case c != out || f32.Abs(z-falling(last)) > 0.05:
		t.Errorf("sent out again the walker stands at %v in %v, %v up, want on the ground of %v",
			last, c, z, out)
	}
}

func TestHung_TheStepsAlongTheWallOfAHouseHungTowardAPathAreWalked(t *testing.T) {
	// a path off the side of the door away from the hinge of its leaf, which swings out
	path := []geom.Vec{turned(17, -56), turned(48, -56), turned(48, 7), turned(17, 7)}
	kind := twoRooms{hung: 8, stairs: 8, path: path}
	l := newLodge(t, kind, falling, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	porch, st, ok := l.porchOf(t, r)
	if !ok {
		t.Fatal("no porch hangs before the door of the house on the bank")
	}
	run := st.Line[st.Points-1].Sub(st.Line[0])
	if dot := (run.X*turnedOut.X + run.Y*turnedOut.Y) / f32.Hypot(run.X, run.Y); f32.Abs(dot) >
		0.05 {
		t.Fatalf("the porch %v's flight climbs %v, want along the house's wall", porch, run)
	}
	_, _, _, sill, _ := l.b.Read(0).Board().Stair(porch, buildings.RoomStorey)
	far, _ := r.CellAt(turned(-16, -16))
	out, _ := r.CellAt(turned(32, -40))
	l = newLodge(t, kind, falling, []buildings.Row{turnedAt},
		walkerRow{At: r.CellCenter(out), Target: far, Back: true, Out: out, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	up, down, inside, last, z := l.climbHung(40*time.Second, r, sill)
	switch c, _ := r.CellAt(last); {
	case !inside:
		t.Fatalf("sent into the house up its steps the walker stands at %v, %v up, never in it",
			last, z)
	case !up.halfway || up.jump > stepRise/8 || !down.halfway || down.jump > stepRise/8:
		t.Errorf("the walker went up the steps %v, %v a tick at the most, and down %v, %v at "+
			"the most; want it up and down them step by step", up.halfway, up.jump,
			down.halfway, down.jump)
	case c != out || f32.Abs(z-falling(last)) > 0.05:
		t.Errorf("sent out again the walker stands at %v in %v, %v up, want on the ground of %v",
			last, c, z, out)
	}
}

func TestHung_AWalkerUpThePorchOfAHouseIsNotLetInByItsShutDoor(t *testing.T) {
	kind := twoRooms{hung: 8, stairs: 8, shut: true}
	l := newLodge(t, kind, falling, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	if _, _, ok := l.porchOf(t, r); !ok {
		t.Fatal("no porch hangs before the door of the house on the bank")
	}
	far, _ := r.CellAt(turned(-16, -16))
	l = newLodge(t, kind, falling, []buildings.Row{turnedAt},
		walkerRow{At: turned(60, 16), Target: far, Slim: true})
	l.run(frame)
	r = roomedOf(t, l)
	for range int(20 * time.Second / frame) {
		at, z, _, _ := l.walk(frame)
		if c, _ := r.CellAt(at); r.Walled(c) {
			t.Fatalf("the walker stands at %v in the room %v, %v up, its door shut", at, c, z)
		}
	}
}

func TestHung_AThresholdWithinARiserOfTheGroundHangsNoPorch(t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8, stairs: 8}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	if porch, _, ok := l.porchOf(t, r); ok {
		t.Errorf("a porch %v hangs before a door on level ground", porch)
	}
	if n := l.landed(); n != 0 {
		t.Errorf("%d landings stand before a door on level ground, want none", n)
	}
}

// landed is how many landings stand before doors
func (l *lodge) landed() int {
	n := 0
	for l.landing.All(); l.landing.Next(); {
		n += len(l.landing.Cursor().IDs)
	}
	return n
}

func TestHung_ABodyWalkedAtAPorchFromALatticeCellBesideItIsStoppedOnTheGroundByTheStepsRail(
	t *testing.T) {
	kind := twoRooms{hung: 8, stairs: 8}
	l := newLodge(t, kind, falling, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	porch, _, ok := l.porchOf(t, r)
	if !ok {
		t.Fatal("no porch hangs before the door of the house on the bank")
	}
	anchor, _ := r.Anchor(porch)
	// along the house's face, from beside the porch's side away from the lattice's cell it
	// opens onto, a place on another of the lattice's cells
	side := geom.NewVec(-turnedOut.Y, turnedOut.X)
	var start geom.Vec
	found := false
	for _, way := range [2]float32{1, -1} {
		for k := float32(8); k < 40 && !found; k++ {
			p := along(along(turnedDoor, turnedOut, 6), side, way*k)
			if c, _ := r.CellAt(p); !r.Hung(c) && c != anchor {
				start, side, found = along(p, side, way*3), geom.NewVec(-way*side.X,
					-way*side.Y), true
			}
		}
	}
	if !found {
		t.Fatal("no lattice's cell but the one the porch opens onto lies beside it")
	}
	l = newLodge(t, kind, falling, []buildings.Row{turnedAt},
		walkerRow{At: start, Driven: true, Face: side})
	var in bool
	var at geom.Vec
	var z, jump, off float32
	last := f32.Inf(1)
	for range int(4 * time.Second / frame) {
		at, z, _, _ = l.walk(frame)
		if !f32.IsInf(last, 1) {
			jump = max(jump, f32.Abs(z-last))
		}
		last = z
		off = max(off, f32.Abs(z-falling(at)))
		if c, _ := r.CellAt(at); c == porch {
			in = true
		}
	}
	if in || jump > stepRise/8 || off > 0.05 {
		t.Errorf("walked by hand at the porch's side the walker stood in it %v, rising or "+
			"falling %v a tick and off the ground %v at the most, want it stopped on the "+
			"ground by the steps' rail; it stands at %v, %v up", in, jump, off, at, z)
	}
}

// ground falling 0.06 a unit east, the way the stair hall looks out, 0 at the board's middle
func sloped(p geom.Vec) float32 { return 0.06 * (128 - p.X) }

func TestHung_AThreeStoreyHouseHungOnASlopeWithStepsBeforeItsDoorStandsAndIsEntered(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	out := g.At(7, 5)
	kind := twoRooms{file: "stairhall.glb", hung: 8, stairs: 8}
	l := newLodge(t, kind, sloped, []buildings.Row{stairhallAt})
	l.run(frame)
	r := roomedOf(t, l)
	hall, _ := r.CellAt(stairhallPlace(0, 0))
	porch, _, ok := l.porchOfHung(t, r, hall)
	if !ok {
		t.Fatalf("no porch hangs before the door of the house on the slope")
	}
	l = newLodge(t, kind, sloped, []buildings.Row{stairhallAt},
		walkerRow{At: g.CellCenter(out), Target: hall, Back: true, Out: out, Slim: true})
	var in bool
	var at geom.Vec
	var z float32
	for range int(120 * time.Second / frame) {
		at, z, _, _ = l.walk(frame)
		if c, _ := r.CellAt(at); c == hall {
			in = true
		}
		if !l.sent() {
			break
		}
	}
	if c, _ := r.CellAt(at); !in || c != out || f32.Abs(z-sloped(at)) > 0.05 {
		t.Errorf("sent into the hall up its porch %v and out the walker stood in it %v and "+
			"stands at %v in %v, %v up; want it out on %v", porch, in, at, c, z, out)
	}
}

// porchOfHung is the porch hung before the door of the room front and its flight, as porchOf
func (l *lodge) porchOfHung(t *testing.T, r grid.Roomed, front cell.ID) (cell.ID, cell.Stair,
	bool) {
	t.Helper()
	for i := range r.Degree(front) {
		c, _ := r.Toward(front, i)
		if !r.Hung(c) || r.Walled(c) {
			continue
		}
		for s := range uint8(cell.Storeys) {
			if st, under, _, _, ok := l.b.Read(0).Board().Stair(c, s); ok &&
				under == cell.OnGround {
				return c, st, true
			}
		}
	}
	return 0, cell.Stair{}, false
}

// unturned is the place of the turned house's frame (turned) at the point p of the world
func unturned(p geom.Vec) geom.Vec {
	sin, cos := f32.Sincos(math.Pi / 6)
	d := p.Sub(geom.NewVec(128, 128))
	return geom.NewVec(d.X*cos+d.Y*sin, -d.X*sin+d.Y*cos)
}

func TestHung_AModelsRoomsAreWalledAtItsWallsAndItsPorchOnPostsIsWalkedUnderToItsDoor(
	t *testing.T) {
	kind := twoRooms{hung: 8, file: "porched.glb"}
	l := newLodge(t, kind, flat, []buildings.Row{turnedAt})
	l.run(frame)
	r := roomedOf(t, l)
	rooms := l.rooms()
	if len(rooms) != 2 {
		t.Fatalf("the house under its eaves stands %d rooms on the board, want its two",
			len(rooms))
	}
	// its walls 16 by 8 m, its frame's x out by its door: the eaves, the porch and the tower
	// stand past them
	const eps = 0.05
	for _, rm := range rooms {
		for c := range rm.floors {
			r.Rings(c, func(ring []geom.Vec) {
				for _, p := range ring {
					if q := unturned(p); f32.Abs(q.X) > 16+eps || f32.Abs(q.Y) > 32+eps {
						t.Errorf("the ring of the room on %v reaches %v of the house's frame, "+
							"past its walls", c, q)
					}
				}
			})
		}
	}
	front, _ := r.CellAt(along(turnedDoor, turnedOut, -2))
	out, _ := r.CellAt(turned(48, -48))
	// from past the porch's posts, under its roof and in by the door
	l = newLodge(t, kind, flat, []buildings.Row{turnedAt}, walkerRow{
		At: along(turnedDoor, turnedOut, 40), Target: front, Back: true, Out: out, Slim: true})
	var in bool
	var at geom.Vec
	var z float32
	for range int(60 * time.Second / frame) {
		at, z, _, _ = l.walk(frame)
		if c, _ := r.CellAt(at); c == front {
			in = true
		}
		if !l.sent() {
			break
		}
	}
	if c, _ := r.CellAt(at); !in || c != out || f32.Abs(z) > 0.05 {
		t.Errorf("sent in under the porch and out the walker stood in the room %v and stands "+
			"at %v in %v, %v up; want it out on %v", in, at, c, z, out)
	}
}

func TestHung_AHouseIsEnteredAndLeftByItsDoorWhateverItsTurnAndPlaceItsLeafOpeningOutOrIn(
	t *testing.T) {
	for _, inward := range []bool{false, true} {
		for _, c := range []struct {
			name string
			mid  geom.Vec
			turn float32
			// its rooms on the lattice's own cells, none hung
			squared bool
		}{
			{"turned 0", geom.NewVec(133.3, 131.7), 0, false},
			{"turned 20", geom.NewVec(133.3, 131.7), 20, false},
			{"turned 45", geom.NewVec(133.3, 131.7), 45, false},
			{"turned 160", geom.NewVec(133.3, 131.7), 160, false},
			{"turned 270", geom.NewVec(133.3, 131.7), 270, false},
			{"turned 300", geom.NewVec(133.3, 131.7), 300, false},
			// its door's face along the line between two columns of cells, its middle on the
			// line between two rows of them
			{"its face on a lattice's line", geom.NewVec(144, 131.7), 0, false},
			{"its middle on a lattice's line", geom.NewVec(133.3, 144), 0, false},
			{"on whole cells turned 0", geom.NewVec(80, 96), 0, true},
			{"on whole cells turned 90", geom.NewVec(96, 80), 90, true},
			{"on whole cells turned 180", geom.NewVec(80, 96), 180, true},
			{"on whole cells turned 270", geom.NewVec(96, 80), 270, true},
		} {
			leaf := "its leaf opening out"
			if inward {
				leaf = "its leaf opening in"
			}
			// its door at (16, 16) of its frame, a metre wide, opening out along its x: the
			// walker starts 4 m before it, or by the wall either side of it within a leaf's
			// reach, and is sent out to the cell 4 m before it
			for _, from := range []struct {
				name string
				at   [2]float32
			}{
				{"from before it", [2]float32{32, 16}},
				{"from beside it", [2]float32{18.5, 11.5}},
				{"from its other side", [2]float32{18.5, 20.5}},
			} {
				t.Run(c.name+", "+leaf+", "+from.name, func(t *testing.T) {
					sin, cos := f32.Sincos(c.turn * math.Pi / 180)
					placed := func(x, y float32) geom.Vec {
						return geom.NewVec(c.mid.X+x*cos-y*sin, c.mid.Y+x*sin+y*cos)
					}
					start := placed(from.at[0], from.at[1])
					g := grid.DefaultGrids{}.Square(8, 8, 32)
					out, _ := g.CellAt(placed(32, 16))
					row := buildings.Row{Mid: [2]float32{c.mid.X, c.mid.Y}, Turn: c.turn}
					kind := twoRooms{hung: 8, inward: inward}
					if c.squared {
						kind.hung = 0
					}
					l := newLodge(t, kind, flat, []buildings.Row{row},
						walkerRow{At: start, Target: out, Slim: true})
					l.run(frame)
					rooms := l.roomsOn()
					if len(rooms) != 2 {
						t.Fatalf("the house stands %d rooms on the board, want its two",
							len(rooms))
					}
					for _, r := range append(rooms, rooms[0]) {
						at, z, got, on := l.goTo(r.c, r.on, 60*time.Second)
						if got != r.c || on != r.on {
							t.Errorf("sent to the room on %v the walker stands at %v, %v up, "+
								"in %v on %v", r.c, at, z, got, on)
						}
					}
					at, z, got, on := l.goTo(out, cell.OnGround, 60*time.Second)
					if got != out || on != cell.OnGround {
						t.Errorf("sent out to %v the walker stands at %v, %v up, in %v on %v",
							out, at, z, got, on)
					}
				})
			}
		}
	}
}

func TestHung_AWalkerThroughARoomLeftNearItsFrontTurnsAsItsWayDoesNotRoundAgain(t *testing.T) {
	// the side-door house turned 135, its leaf opening in: come in by its front door at (15.5, 6)
	// of its frame, the walker leaves the west room by the door between at (11.8, 0), 3.2 off the
	// front wall's face, nearer than its leaf, its body and its wall carry it in
	mid, turn := geom.NewVec(133.3, 131.7), float32(135)
	sin, cos := f32.Sincos(turn * math.Pi / 180)
	placed := func(x, y float32) geom.Vec {
		return geom.NewVec(mid.X+x*cos-y*sin, mid.Y+x*sin+y*cos)
	}
	start := placed(32, 6)
	out, _ := grid.DefaultGrids{}.Square(8, 8, 32).CellAt(start)
	l := newLodge(t, twoRooms{file: "sidedoor.glb", hung: 8, inward: true}, flat,
		[]buildings.Row{{Mid: [2]float32{mid.X, mid.Y}, Turn: turn}},
		walkerRow{At: start, Target: out, Slim: true})
	l.run(frame)
	east := -1
	for k, r := range l.roomsOn() {
		if d := l.b.Read(0).Board().CellCenter(r.c).Sub(placed(0, -16)); f32.Hypot(d.X, d.Y) < 12 {
			east = k
		}
	}
	if east < 0 {
		t.Fatal("the house stands no east room")
	}
	// its way: to the front door, round to cross the door between squarely, then to the east
	// room's middle
	way := []geom.Vec{placed(32, 6), placed(15.5, 6), placed(11.8, 6), placed(11.8, -6),
		placed(0, -16)}
	along := 0.0
	for k := 2; k < len(way); k++ {
		a, b := way[k-1].Sub(way[k-2]), way[k].Sub(way[k-1])
		along += math.Abs(float64(f32.Atan2(a.X*b.Y-a.Y*b.X, a.X*b.X+a.Y*b.Y)))
	}
	r := l.roomsOn()[east]
	turned, ok := l.goTurning(r.c, r.on)
	if !ok {
		t.Fatalf("the walker sent into the east room %v/%d stands elsewhere", r.c, r.on)
	}
	if turned > along/(2*math.Pi)+0.5 {
		t.Errorf("the walker turned %.2f times round on its way into the east room, which turns "+
			"%.2f", turned, along/(2*math.Pi))
	}
}

// goTurning sends l's walker to c's level on and tells how many times round it turned on the
// way, and whether it stands there
func (l *lodge) goTurning(c cell.ID, on cell.Level) (float64, bool) {
	l.w.Write().Carrier().PutFrom(l.walkerID(), navigation.MoveTo{Cell: c,
		Level: navigation.On(on)})
	turned, was, had := 0.0, 0.0, false
	for k := range int(60*time.Second/frame) + 3 {
		l.run(frame)
		for l.walkers.All(); l.walkers.Next(); {
			if v := l.base.Slice(l.walkers.Cursor())[0].Vel.Dir; v != (geom.Vec{}) {
				a := math.Atan2(float64(v.Y), float64(v.X))
				if had {
					turned += math.Abs(math.Mod(a-was+3*math.Pi, 2*math.Pi) - math.Pi)
				}
				was, had = a, true
			}
		}
		if k > 3 && !l.sent() {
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
	return turned / (2 * math.Pi), got == c && lv == on
}

func TestHung_AWalkerSentToALevelNoCellHasIsRefusedAndStandsWhereItIs(t *testing.T) {
	l := newLodge(t, twoRooms{hung: 8, file: "storeys.glb"}, flat, []buildings.Row{turnedAt})
	l.run(frame)
	front, _ := roomedOf(t, l).CellAt(along(turnedDoor, turnedOut, -2))
	l = newLodge(t, twoRooms{hung: 8, file: "storeys.glb"}, flat, []buildings.Row{turnedAt},
		walkerRow{At: beforeDoor, Target: front, Slim: true})
	if !l.until(30*time.Second, func() bool { return !l.sent() }) {
		t.Fatal("sent into the front room the walker never got there")
	}
	at, _, _, _ := l.walk(frame)
	l.w.Write().Carrier().PutFrom(l.walkerID(), navigation.MoveTo{Cell: front,
		Level: navigation.On(cell.Levels)})
	last, _, _, _ := l.walk(time.Second)
	if d := last.Sub(at); l.sent() || f32.Hypot(d.X, d.Y) > 0.5 {
		t.Errorf("sent to the level %d of a cell, which none has, the walker went from %v to %v "+
			"with an order %v, want it standing with none", cell.Levels, at, last, l.sent())
	}
}
