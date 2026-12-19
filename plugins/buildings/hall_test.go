package buildings_test

import (
	"io/fs"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
)

// the house of a hall and two rooms a storey (testdata/hall.glb), a metre 4 units on cells of
// 8 m, standing at (128, 128) unturned: its hall on the cells (3, 4) and (4, 4), its north room
// on (3, 3), its south one on (4, 3); its door in the middle of (4, 4)'s east edge. In its own
// frame, off its middle: on the ground floor doorways 3.6 wide across y 0 from the hall into
// the north room at x -24 and into the south one at x 24, 8 off their cells' edges' middles;
// upstairs from the hall into the north room at x -12 and between the east rooms across x 0 at
// y -24; its stair in the hall's west cell up +y along x -27.8 from y 17.24, onto a landing
// from y 26.2 to 31 and back -y along x -23 to its head, 12 up
const (
	hallFile    = "hall.glb"
	hallUpper   = float32(12)
	hallLanding = float32(26.2)
)

var hallAt = buildings.Row{Mid: [2]float32{128, 128}}

// the ground floor's doorway from the hall into the north room: its jambs in the house's frame
var northJambs = [2]geom.Vec{geom.NewVec(-25.8, 0), geom.NewVec(-22.2, 0)}

// a walk through the house of a hall: the nearest its box came to a jamb as it crossed the
// doorway, the cells it stood in upstairs, whether it stood on the landing and halfway up, the
// highest it stood on the landing and the most it rose or fell a tick on the stair; where it
// stood last and how high
type hallWalk struct {
	jamb            float32
	upper           []cell.ID
	landed, halfway bool
	jump, landedAt  float32
	last            geom.Vec
	z               float32
	crossed         bool
}

// onHallStair reports whether p of the house of a hall's own frame lies on its stair
func onHallStair(p geom.Vec) bool { return p.X > -31 && p.X < -20 && p.Y > 15 && p.Y < 31.5 }

// hallWalk ticks l for as long as d, its walker going wherever it was sent, frame telling where a
// place of the world lies in the house's own frame, g the cells its rooms lie in
func (l *lodge) hallWalk(d time.Duration, g grid.Grid, frame func(geom.Vec) geom.Vec,
	jambs [2]geom.Vec) hallWalk {
	w := hallWalk{jamb: f32.Inf(1), landedAt: f32.Inf(-1)}
	last := f32.Inf(1)
	for range int(d / lodgeFrame) {
		at, z, _, _ := l.walk(lodgeFrame)
		w.last, w.z = at, z
		q := frame(at)
		if f32.Abs(q.Y) < 2 && q.X > jambs[0].X-4 && q.X < jambs[1].X+4 {
			w.crossed = true
			for _, j := range jambs {
				w.jamb = min(w.jamb, f32.Hypot(q.X-j.X, q.Y-j.Y))
			}
		}
		if onHallStair(q) {
			if !f32.IsInf(last, 1) {
				w.jump = max(w.jump, f32.Abs(z-last))
			}
			if q.Y > hallLanding+1 {
				w.landed, w.landedAt = true, max(w.landedAt, z)
			}
			if z > 2 && z < hallUpper-2 {
				w.halfway = true
			}
		}
		last = z
		if f32.Abs(z-hallUpper) < 0.05 {
			if c, _ := g.CellAt(at); !slices.Contains(w.upper, c) {
				w.upper = append(w.upper, c)
			}
		}
	}
	return w
}

const lodgeFrame = frame

// unturnedHall is where a place of the world lies in the frame of the house of a hall standing
// at hallAt
func unturnedHall(p geom.Vec) geom.Vec { return p.Sub(geom.NewVec(128, 128)) }

func TestHall_AWalkerGoesThroughADoorwayOffTheMiddleOfItsWallSquarelyClearOfItsJambs(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	north, out := g.At(3, 3), g.At(6, 4)
	l := newLodge(t, twoRooms{file: hallFile}, flat, []buildings.Row{hallAt},
		walkerRow{At: g.CellCenter(out), Target: north})
	w := l.hallWalk(40*time.Second, g, unturnedHall, northJambs)
	switch c, _ := g.CellAt(w.last); {
	case c != north:
		t.Fatalf("sent into the north room the walker stands at %v in %v", w.last, c)
	case !w.crossed:
		t.Fatalf("the walker never crossed the doorway from the hall into the north room")
	case w.jamb < 1.5:
		t.Errorf("going through the doorway the walker came %v from a jamb, want no nearer than "+
			"half its body, 1.5", w.jamb)
	}
}

func TestHall_AWalkerGoesUpTheTwoFlightsOverTheLandingIntoTheSouthRoomByTheNorthOneAndOut(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	hall, north, south, out := g.At(3, 4), g.At(3, 3), g.At(4, 3), g.At(6, 4)
	l := newLodge(t, twoRooms{file: hallFile}, flat, []buildings.Row{hallAt},
		walkerRow{At: g.CellCenter(out), Target: south, On: upstairs, Back: true, Out: out})
	w := l.hallWalk(120*time.Second, g, unturnedHall, northJambs)
	_, _, foot, head, _ := l.b.Read(0).Board().Stair(hall, buildings.RoomStorey)
	switch c, _ := g.CellAt(w.last); {
	case c != out || f32.Abs(w.z) > 0.05:
		t.Fatalf("sent into the south room upstairs and out the walker stands at %v, %v up, "+
			"having stood upstairs in %v; want out on the ground of %v", w.last, w.z, w.upper,
			out)
	case !slices.Equal(w.upper, []cell.ID{hall, north, south}):
		t.Fatalf("sent into the south room upstairs the walker stood upstairs in %v, want the "+
			"hall, the north room and the south one; it stands at %v, %v up", w.upper, w.last, w.z)
	case !w.halfway || !w.landed:
		t.Errorf("the walker stood halfway up the stair %v, on its landing %v", w.halfway,
			w.landed)
	case f32.Abs(w.landedAt-(foot+head)/2) > 0.05:
		t.Errorf("on the landing the walker stood %v up at the most, want halfway up the "+
			"stair from %v to %v", w.landedAt, foot, head)
	case w.jump > stepRise/8:
		t.Errorf("on the stair the walker rose or fell %v a tick at the most, want no more "+
			"than an eighth of a step's %v", w.jump, stepRise)
	}
}

func TestHall_OnTheGroundFloorAWalkerGoesFromTheNorthRoomToTheSouthOneByTheHall(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	hall, north, south := g.At(3, 4), g.At(3, 3), g.At(4, 3)
	l := newLodge(t, twoRooms{file: hallFile}, flat, []buildings.Row{hallAt},
		walkerRow{At: g.CellCenter(north), Target: south})
	var cells []cell.ID
	var at geom.Vec
	for range int(40 * time.Second / frame) {
		at, _, _, _ = l.walk(frame)
		if c, _ := g.CellAt(at); !slices.Contains(cells, c) {
			cells = append(cells, c)
		}
	}
	if c, _ := g.CellAt(at); c != south || !slices.Contains(cells, hall) {
		t.Errorf("sent from the north room into the south one, the walker stood in %v and "+
			"stands at %v in %v; want it round by the hall, no doorway between the two below",
			cells, at, c)
	}
}

func TestHall_AModelOfThirtyTwoRoomsIsDefinedAndOneOfThirtyThreeRefusedForThem(t *testing.T) {
	refusal := func(file string) (msg any) {
		defer func() { msg = recover() }()
		_, eng := lodgeOf(twoRooms{file: file}, flat, nil)
		if err := eng.Init(); err != nil {
			return err.Error()
		}
		return nil
	}
	if msg := refusal("rooms32.glb"); msg != nil {
		t.Errorf("a model of 32 rooms is refused: %v", msg)
	}
	msg := refusal("rooms33.glb")
	if s, ok := msg.(string); !ok || !strings.Contains(s, "33 rooms, 32 at the most") {
		t.Errorf("a model of 33 rooms is refused with %v, want for its rooms", msg)
	}
}

// the house of a hall standing turned 30 degrees at (128, 128), off whole cells, its rooms hung
var hallTurned = buildings.Row{Mid: [2]float32{128, 128}, Turn: 30}

// turnedHall is where a place of the world lies in the frame of the house of a hall standing as
// hallTurned, and hallPlace where a place of that frame lies in the world
func turnedHall(p geom.Vec) geom.Vec {
	sin, cos := f32.Sincos(math.Pi / 6)
	d := p.Sub(geom.NewVec(128, 128))
	return geom.NewVec(d.X*cos+d.Y*sin, -d.X*sin+d.Y*cos)
}

func hallPlace(x, y float32) geom.Vec {
	sin, cos := f32.Sincos(math.Pi / 6)
	return geom.NewVec(128+x*cos-y*sin, 128+x*sin+y*cos)
}

func TestHall_HungTurnedItsOffMiddleDoorwayIsWalkedSquarelyAndItsStairUpAndDownByTheLanding(
	t *testing.T) {
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	out := g.At(7, 4)
	l := newLodge(t, twoRooms{file: hallFile, hung: 16}, flat, []buildings.Row{hallTurned},
		walkerRow{At: g.CellCenter(out), Target: 0})
	l.run(frame)
	r := roomedOf(t, l)
	hall, _ := r.CellAt(hallPlace(-12, 16))
	north, _ := r.CellAt(hallPlace(-16, -16))
	south, _ := r.CellAt(hallPlace(16, -16))
	if !r.Walled(hall) || !r.Walled(north) || !r.Walled(south) {
		t.Fatalf("the hall turned hangs its rooms at %v, %v, %v, want three rooms hung", hall,
			north, south)
	}
	// a slim walker's box, 2 across, turned 30 degrees off the doorway's run, reaches as far
	// along it either side of its middle
	half := float32(1) * (f32.Cos(math.Pi/6) + f32.Sin(math.Pi/6))
	sent := newLodge(t, twoRooms{file: hallFile, hung: 16}, flat, []buildings.Row{hallTurned},
		walkerRow{At: g.CellCenter(out), Target: north, Slim: true})
	w := sent.hallWalk(40*time.Second, r, turnedHall, northJambs)
	switch c, _ := r.CellAt(w.last); {
	case c != north:
		t.Fatalf("sent into the north room the walker stands at %v in %v", w.last, c)
	case !w.crossed || w.jamb < half:
		t.Errorf("going through the doorway (%v) the walker came %v from a jamb, want no "+
			"nearer than its box reaches along it, %v", w.crossed, w.jamb, half)
	}
	up := newLodge(t, twoRooms{file: hallFile, hung: 16}, flat, []buildings.Row{hallTurned},
		walkerRow{At: g.CellCenter(out), Target: south, On: upstairs, Back: true, Out: out,
			Slim: true})
	w = up.hallWalk(120*time.Second, r, turnedHall, northJambs)
	switch c, _ := r.CellAt(w.last); {
	case c != out || f32.Abs(w.z) > 0.05:
		t.Fatalf("sent into the south room upstairs and out the walker stands at %v, %v up, "+
			"having stood upstairs in %v; want out on the ground of %v", w.last, w.z, w.upper,
			out)
	case !slices.Equal(w.upper, []cell.ID{hall, north, south}):
		t.Errorf("upstairs the walker stood in %v, want the hall %v, the north room %v and "+
			"the south one %v", w.upper, hall, north, south)
	case !w.halfway || !w.landed || w.jump > stepRise/8:
		t.Errorf("the walker stood halfway up the stair %v, on its landing %v, rising or "+
			"falling %v a tick at the most; want it up and down step by step", w.halfway,
			w.landed, w.jump)
	}
}

// the house of a hall on the level of decks, a metre a unit, its middle at (300, 440), its front
// east, its entrance in the middle of its hall's front cell's front
const hallTag = "hall"

var hallFiles fs.FS

func hallMapped(p [2]float32) geom.Vec { return geom.NewVec(300+p[0], 440+p[1]) }

var hallHouses = []bakedHouse{{hallTag, hallFile, hallMapped, [2]float32{8, 8},
	[2]float32{8, 4}}}

func TestHall_OnAMapsCellsItsOffMiddleDoorwayIsWalkedSquarelyAndItsStairUpAndDownByTheLanding(
	t *testing.T) {
	baked := bakedLevel(t, &hallFiles, hallHouses)
	l := newBakedLodge(t, baked, hallHouses)
	hall, _ := l.g.CellAt(hallMapped([2]float32{-3, 4}))
	north, _ := l.g.CellAt(hallMapped([2]float32{-4, -4}))
	south, _ := l.g.CellAt(hallMapped([2]float32{4, -4}))
	out, _ := l.g.CellAt(geom.NewVec(330, 444))
	if !l.g.Walled(hall) || !l.g.Walled(north) || !l.g.Walled(south) || hall == north ||
		north == south {
		t.Fatalf("the hall's rooms lie on the cells %v, %v, %v, want three walled cells", hall,
			north, south)
	}
	// in metres: the ground floor's doorway into the north room, the landing, the upper floor
	jambs := [2]geom.Vec{hallMapped([2]float32{-6.45, 0}), hallMapped([2]float32{-5.55, 0})}
	l.ecs.Tick(frame)
	_, _, foot, head, ok := l.b.Read(0).Board().Stair(hall, buildings.RoomStorey)
	if !ok {
		t.Fatalf("no flight leads onto the hall's upper floor")
	}
	walk := func(l *mappedLodge, d time.Duration) (w hallWalk) {
		w.jamb, w.landedAt = f32.Inf(1), f32.Inf(-1)
		last := f32.Inf(1)
		for range int(d / frame) {
			l.ecs.Tick(frame)
			at, z := l.at()
			w.last, w.z = at, z
			q := at.Sub(geom.NewVec(300, 440))
			if f32.Abs(q.Y) < 0.5 && q.X > -7.5 && q.X < -4.5 {
				w.crossed = true
				for _, j := range jambs {
					w.jamb = min(w.jamb, f32.Hypot(at.X-j.X, at.Y-j.Y))
				}
			}
			if q.X > -7.75 && q.X < -5 && q.Y > 3.75 && q.Y < 7.9 {
				if !f32.IsInf(last, 1) {
					w.jump = max(w.jump, f32.Abs(z-last))
				}
				if q.Y > 6.8 {
					w.landed, w.landedAt = true, max(w.landedAt, z)
				}
				w.halfway = w.halfway || z > foot+0.5 && z < head-0.5
			}
			last = z
			if c, _ := l.g.CellAt(at); l.g.Walled(c) && f32.Abs(z-head) < 0.05 &&
				!slices.Contains(w.upper, c) {
				w.upper = append(w.upper, c)
			}
		}
		return w
	}
	sent := newBakedLodge(t, baked, hallHouses, walkerRow{At: geom.NewVec(330, 444),
		Target: north})
	w := walk(sent, 40*time.Second)
	switch c, _ := l.g.CellAt(w.last); {
	case c != north:
		t.Fatalf("sent into the north room the walker stands at %v in %v", w.last, c)
	case !w.crossed || w.jamb < 0.3:
		t.Errorf("going through the doorway (%v) the walker came %v from a jamb, want no "+
			"nearer than half its body, 0.3", w.crossed, w.jamb)
	}
	up := newBakedLodge(t, baked, hallHouses, walkerRow{At: geom.NewVec(330, 444),
		Target: south, On: upstairs, Back: true, Out: out})
	w = walk(up, 120*time.Second)
	switch c, _ := l.g.CellAt(w.last); {
	case c != out:
		t.Fatalf("sent into the south room upstairs and out the walker stands at %v, %v up, "+
			"having stood upstairs in %v; want out on %v", w.last, w.z, w.upper, out)
	case !slices.Equal(w.upper, []cell.ID{hall, north, south}):
		t.Errorf("upstairs the walker stood in %v, want the hall %v, the north room %v and "+
			"the south one %v", w.upper, hall, north, south)
	case !w.halfway || !w.landed || w.jump > stepRise/4/8:
		t.Errorf("the walker stood halfway up the stair %v, on its landing %v, rising or "+
			"falling %v a tick at the most; want it up and down step by step", w.halfway,
			w.landed, w.jump)
	case f32.Abs(w.landedAt-(foot+head)/2) > 0.02:
		t.Errorf("on the landing the walker stood %v up at the most, want halfway up the "+
			"stair from %v to %v", w.landedAt, foot, head)
	}
}

func TestHall_AWalkerOnTheLandingComesBackOnItWithALoadAndGoesOnUpAndOut(t *testing.T) {
	t.Chdir(t.TempDir())
	g := grid.DefaultGrids{}.Square(8, 8, 32)
	south, out := g.At(4, 3), g.At(6, 4)
	rows := []buildings.Row{hallAt}
	sent := walkerRow{At: g.CellCenter(out), Target: south, On: upstairs, Back: true, Out: out}
	l, eng := lodgeOf(twoRooms{file: hallFile}, flat, rows, sent)
	if err := l.init(eng); err != nil {
		t.Fatal(err)
	}
	var at geom.Vec
	var z float32
	landed := false
	for range int(60 * time.Second / frame) {
		at, z, _, _ = l.walk(frame)
		if q := unturnedHall(at); onHallStair(q) && q.Y > hallLanding+1 {
			landed = true
			break
		}
	}
	if !landed {
		t.Fatalf("the walker never stood on the landing; it stands at %v, %v up", at, z)
	}
	if err := eng.Save(""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, eng := lodgeOf(twoRooms{file: hallFile}, flat, rows, sent)
	if err := eng.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := eng.Init(); err != nil {
		t.Fatalf("Init from the save: %v", err)
	}
	got, gz, _, _ := again.walk(frame)
	st, _, _, _, ok := again.b.Read(0).Board().Stair(g.At(3, 4), buildings.RoomStorey)
	if !ok || st.Landings == 0 {
		t.Fatalf("loaded, the hall's flight is %+v (%v), want it turning on its landing", st, ok)
	}
	if q := unturnedHall(got); !onHallStair(q) || f32.Abs(gz-z) > 0.1 {
		t.Fatalf("loaded, the walker stands at %v, %v up, want on the landing as saved at %v, "+
			"%v up", got, gz, at, z)
	}
	w := again.hallWalk(90*time.Second, g, unturnedHall, northJambs)
	if c, _ := g.CellAt(w.last); c != out || f32.Abs(w.z) > 0.05 ||
		!slices.Contains(w.upper, south) {
		t.Errorf("loaded, the walker stood upstairs in %v and stands at %v in %v, %v up; want "+
			"it up in the south room and out on the ground of %v", w.upper, w.last, c, w.z, out)
	}
}
