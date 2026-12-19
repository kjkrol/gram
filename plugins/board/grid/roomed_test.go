package grid_test

import (
	"math"

	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
)

// house is two rooms of 32 by 24 side by side along a, a turned 30 degrees round mid, the first
// opening by a door 6 wide in the middle of its far side across a onto the lattice, a doorway 6
// wide between them
func house(mid geom.Vec) []grid.Room {
	sin, cos := f32.Sincos(math.Pi / 6)
	at := func(x, y float32) geom.Vec {
		return geom.NewVec(mid.X+x*cos-y*sin, mid.Y+x*sin+y*cos)
	}
	return []grid.Room{
		{
			Ring: []geom.Vec{at(-32, -12), at(0, -12), at(0, 12), at(-32, 12)},
			Mid:  at(-16, 0),
			Ways: []grid.RoomWay{
				{A: at(0, -3), B: at(0, 3), Width: 6, Into: 1},
				{A: at(-16-3, 12), B: at(-16+3, 12), Width: 6, Into: -1},
			},
		},
		{
			Ring: []geom.Vec{at(0, -12), at(32, -12), at(32, 12), at(0, 12)},
			Mid:  at(16, 0),
		},
	}
}

func TestRoomed_ARoomHungIsACellOfItsOwnEnteredByItsDoorFromTheLatticeAndByItsDoorway(
	t *testing.T) {
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(8, 8, 32), 4)
	mid := geom.NewVec(128, 128)
	cells, err := g.Hang(house(mid), nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := cells[0], cells[1]
	if g.CellCount() != 64+4 || !g.Walled(a) || !g.Walled(b) || g.Walled(g.At(3, 3)) {
		t.Fatalf("hung at %v on %d cells: walled %v %v, the lattice's %v", cells, g.CellCount(),
			g.Walled(a), g.Walled(b), g.Walled(g.At(3, 3)))
	}
	sin, cos := f32.Sincos(math.Pi / 6)
	door := geom.NewVec(mid.X-16*cos-12*sin, mid.Y-16*sin+12*cos)
	out := geom.NewVec(-sin, cos)
	under, _ := g.CellAt(door.Add(geom.NewVec(out.X, out.Y)))
	// the room's middle and a place within it are its, one past its wall the lattice's
	if c, _ := g.CellAt(g.CellCenter(a)); c != a {
		t.Errorf("the first room's middle lies in %v, want %v", c, a)
	}
	if c, _ := g.CellAt(door.Sub(out)); c != a {
		t.Errorf("a place just in by the door lies in %v, want the room %v", c, a)
	}
	if under == a || g.Hung(under) {
		t.Fatalf("a place just out of the door lies in %v, want the lattice's", under)
	}
	// the door: a way from the cell before it into the room and back
	if g.Degree(under) != 9 {
		t.Fatalf("the cell before the door has %d ways, want its 8 and the door", g.Degree(under))
	}
	if n, ok := g.Toward(under, 8); !ok || n != a {
		t.Errorf("the cell before the door's ninth way leads into %v, want the room %v", n, a)
	}
	back := g.Back(under, 8)
	if n, ok := g.Toward(a, back); !ok || n != under {
		t.Errorf("back out of the room by its way %d into %v, want %v", back, n, under)
	}
	if w := g.PassageWidth(under, 8); w != 6 {
		t.Errorf("the door is %v wide, want 6", w)
	}
	p, q := g.Portal(under, 8)
	if m := geom.NewVec((p.X+q.X)/2, (p.Y+q.Y)/2); f32.Hypot(m.X-door.X, m.Y-door.Y) > 1e-3 {
		t.Errorf("the door's middle lies at %v, want %v", m, door)
	}
	// the doorway: the rooms each other's neighbours
	way, ok := grid.Way(g, a, b)
	if !ok || g.PassageWidth(a, way) != 6 {
		t.Fatalf("the first room leads into the second by %v (%v), want a doorway 6 wide", way, ok)
	}
	if n, _ := g.Toward(b, g.Back(a, way)); n != a {
		t.Errorf("back by the doorway into %v, want %v", n, a)
	}
	// both open onto the cell before the door, which a route from either leaves them by
	for _, c := range cells {
		if at, ok := g.Anchor(c); !ok || at != under {
			t.Errorf("%v opens onto %v, want %v", c, at, under)
		}
	}
	if d := g.Distance(b, under); d != 0 {
		t.Errorf("the far room lies %v from the cell before the door, want 0", d)
	}
	// a box over the house meets its rooms once each, beside the lattice's cells
	met := map[cell.ID]int{}
	g.CellsUnder(geom.NewAABB(geom.NewVec(90, 90), geom.NewVec(170, 170)),
		func(c cell.ID) { met[c]++ })
	if met[a] != 1 || met[b] != 1 || met[g.At(4, 4)] != 1 {
		t.Errorf("a box over the house met its rooms %d and %d times and a cell %d, want once",
			met[a], met[b], met[g.At(4, 4)])
	}
}

func TestRoomed_TwoHousesOnOneCellEachOpenOntoItByTheirOwnDoor(t *testing.T) {
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(8, 8, 32), 8)
	room := func(x0, y0 float32) []grid.Room {
		return []grid.Room{{
			Ring: []geom.Vec{{X: x0, Y: y0}, {X: x0 + 12, Y: y0}, {X: x0 + 12, Y: y0 + 10},
				{X: x0, Y: y0 + 10}},
			Mid: geom.NewVec(x0+6, y0+5),
			Ways: []grid.RoomWay{{A: geom.NewVec(x0+4, y0+10), B: geom.NewVec(x0+8, y0+10),
				Width: 4, Into: -1}},
		}}
	}
	west, err := g.Hang(room(97, 98), nil)
	if err != nil {
		t.Fatal(err)
	}
	east, err := g.Hang(room(111, 98), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := g.At(3, 3)
	if g.Degree(c) != 10 {
		t.Fatalf("the cell both stand on has %d ways, want its 8 and two doors", g.Degree(c))
	}
	for i, want := range []cell.ID{west[0], east[0]} {
		if n, ok := g.Toward(c, 8+i); !ok || n != want {
			t.Errorf("its way %d leads into %v, want %v", 8+i, n, want)
		}
		if n, _ := g.CellAt(g.CellCenter(want)); n != want {
			t.Errorf("the middle of %v lies in %v", want, n)
		}
	}
	g.Unhang(west)
	if g.Degree(c) != 9 || g.Walled(west[0]) {
		t.Fatalf("the west house taken down, the cell has %d ways and the room walled %v",
			g.Degree(c), g.Walled(west[0]))
	}
	if n, ok := g.Toward(c, 8); !ok || n != east[0] || g.Back(c, 8) != 0 {
		t.Errorf("its way 8 leads into %v back by %d, want the east room's door", n, g.Back(c, 8))
	}
	if n, _ := g.CellAt(geom.NewVec(103, 103)); n != c {
		t.Errorf("where the west house stood lies in %v, want the lattice's %v", n, c)
	}
	again, err := g.Hang(room(97, 98), west)
	if err != nil || again[0] != west[0] {
		t.Errorf("hung again at %v: %v, %v", west, again, err)
	}
	if _, err := g.Hang(room(40, 40), east); err == nil {
		t.Errorf("a room hung where one hangs already, want refused")
	}
}

// doored is a room 64 by 16 round mid with n doors 1 wide along its far side onto the lattice
func doored(mid geom.Vec, n int) []grid.Room {
	ways := make([]grid.RoomWay, n)
	for k := range ways {
		x := mid.X - 31.5 + 63*float32(k)/float32(n)
		ways[k] = grid.RoomWay{A: geom.NewVec(x, mid.Y+8), B: geom.NewVec(x+1, mid.Y+8), Width: 1,
			Into: -1}
	}
	return []grid.Room{{
		Ring: []geom.Vec{
			geom.NewVec(mid.X-32, mid.Y-8),
			geom.NewVec(mid.X+32, mid.Y-8),
			geom.NewVec(mid.X+32, mid.Y+8),
			geom.NewVec(mid.X-32, mid.Y+8),
		},
		Mid:  mid,
		Ways: ways,
	}}
}

func TestRoomed_ARoomOfMoreWaysThanTheLatticesDirectionsLeadsByEachAndNoneIsALatticeDirection(
	t *testing.T) {
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(16, 16, 32), 4)
	cells, err := g.Hang(doored(geom.NewVec(256, 200), 10), nil)
	if err != nil {
		t.Fatal(err)
	}
	room := cells[0]
	if d := g.Degree(room); d != 10 || d <= g.Directions() {
		t.Fatalf("the room has %d ways and the grid %d directions, want 10 past them", d,
			g.Directions())
	}
	var links cell.Links
	for i := range g.Degree(room) {
		n, ok := g.Toward(room, i)
		if !ok || g.Hung(n) {
			t.Fatalf("the room's way %d leads into %v (%v), want the lattice", i, n, ok)
		}
		if back, ok := g.Toward(n, g.Back(room, i)); !ok || back != room {
			t.Errorf("back by its way %d into %v, want the room", i, back)
		}
		links |= 1 << i
	}
	if !links.Has(9) {
		t.Errorf("the links of the room's 10 ways name no tenth")
	}
	// a way past the lattice's directions is no direction of it, whoever asks
	for _, i := range []int{8, 9, 31} {
		if s := g.Step(i); s != (geom.Vec{}) || g.Corner(i) || g.Opposite(i) != -1 {
			t.Errorf("the way %d steps %v, a corner %v, opposite %d; want no direction", i, s,
				g.Corner(i), g.Opposite(i))
		}
		if a, b := g.Offset(i); a != 0 || b != 0 {
			t.Errorf("the way %d is offset %d, %d, want none", i, a, b)
		}
		if _, _, ok := g.Flanks(i); ok {
			t.Errorf("the way %d has flanks, want none", i)
		}
	}
	if _, err := g.Hang(doored(geom.NewVec(256, 320), 33), nil); err == nil {
		t.Errorf("a room of 33 ways hung, past the 32 a cell's links name")
	}
}

func TestRoomed_HousesHungAtOnceHangEachButOneRefusedInOneChange(t *testing.T) {
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(16, 16, 32), 8)
	before := g.Hangs()
	cells, errs := g.HangAll([][]grid.Room{
		house(geom.NewVec(128, 128)),
		doored(geom.NewVec(256, 320), 33),
		house(geom.NewVec(384, 384)),
	}, nil)
	if errs[0] != nil || errs[2] != nil || errs[1] == nil {
		t.Fatalf("hung with errors %v, want the second house alone refused", errs)
	}
	if len(cells[1]) != 0 || len(cells[0]) != 2 || len(cells[2]) != 2 {
		t.Fatalf("hung at %v, want two rooms each of the first and the last", cells)
	}
	for _, house := range [][]cell.ID{cells[0], cells[2]} {
		for _, c := range house {
			if !g.Walled(c) {
				t.Errorf("no room hangs at %v", c)
			}
		}
	}
	if cells[2][0] == cells[0][0] || cells[2][0] == cells[0][1] {
		t.Errorf("the last house hangs at %v, a number of the first's %v", cells[2], cells[0])
	}
	if n := g.Hangs() - before; n != 1 {
		t.Errorf("hanging three houses at once changed the lattice %d times, want once", n)
	}
}
