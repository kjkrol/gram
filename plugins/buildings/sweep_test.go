package buildings_test

import (
	"cmp"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/buildings"
)

var sweepFull = flag.Bool("sweep-full", false,
	"walk into the houses hung on a lattice turned every 15 degrees from eight places round them")

// a house of rooms swept round: its file under testdata, how many units a metre of it stands,
// none 4, the storeys its rooms are gone to on, none all, and whether its door is swept opening
// outward alone
type swept struct {
	file    string
	scale   float32
	storeys int
	outward bool
}

// the houses swept: the small one's flight runs along the inner face of its wall, half of it in
// the wall, so its upper storey is gone to by none; the winding flight is walked at the scale
// its house was made for; the stair hall's leaf hangs on the jamb by the foot of its flight, so
// swung in it stands across the way onto it
var sweptHouses = []swept{
	{file: "rooms.glb"}, {file: "house.glb", storeys: 1}, {file: "storeys.glb"},
	{file: "porched.glb"}, {file: "tower.glb"}, {file: "winder.glb", scale: 8},
	{file: "stairhall.glb", outward: true}, {file: "straighthall.glb"},
	{file: "sidestair.glb"}, {file: "hall.glb"}, {file: "flats.glb"},
}

// the grounds a house is swept on: level, and falling eastward 2 a cell, steps before its door
// where it turns that way
var sweptGrounds = map[string]func(geom.Vec) float32{"flat": flat, "bank": falling}

// the lattice under the lodge's rooms
var grid8 = grid.DefaultGrids{}.Square(8, 8, 32)

// a sweep's middle of the house, off the lattice's lines at any turn
var sweptMid = geom.NewVec(133.3, 131.7)

// sweep has a walker sent from start into each room of rooms of the house of kind standing at
// sweptMid turned turn, and out to the cell it started in after each: what it missed
func sweep(t *testing.T, kind twoRooms, ground func(geom.Vec) float32, turn float32,
	start geom.Vec, rooms []roomAt) (missed []string) {
	t.Helper()
	row := buildings.Row{Mid: [2]float32{sweptMid.X, sweptMid.Y}, Turn: turn}
	out, _ := grid8.CellAt(start)
	l := newLodge(t, kind, ground, []buildings.Row{row},
		walkerRow{At: start, Target: out, Slim: true})
	l.run(frame)
	for _, r := range rooms {
		at, z, got, on := l.goTo(r.c, r.on, 60*time.Second)
		if got != r.c || on != r.on {
			missed = append(missed, fmt.Sprintf("into %v/%d stood (%.1f, %.1f) %.2f up in %v/%d",
				r.c, r.on, at.X, at.Y, z, got, on))
		}
		at, z, got, on = l.goTo(out, cell.OnGround, 60*time.Second)
		if got != out || on != cell.OnGround {
			missed = append(missed, fmt.Sprintf("out of %v/%d to %v stood (%.1f, %.1f) %.2f up "+
				"in %v/%d", r.c, r.on, out, at.X, at.Y, z, got, on))
		}
	}
	return missed
}

func TestHung_AWalkerGoesDownTheStepsBeforeADoorToAGoalPastTheirSide(t *testing.T) {
	// the stair hall on the bank turned 60: the place of the cell the walker leaves for lies a
	// few centimetres past the side of the steps before its door
	glb, err := os.ReadFile(filepath.Join(testdata, "stairhall.glb"))
	if err != nil {
		t.Fatal(err)
	}
	kind := twoRooms{file: "stairhall.glb", scale: 4, hung: 16, stairs: 8, lone: true,
		reach: 128}
	wide, _ := model.Must(glb).Scaled(kind.scale).Size()
	sin, cos := f32.Sincos(math.Pi / 4)
	start := geom.NewVec(sweptMid.X+(wide/2+24)*cos, sweptMid.Y+(wide/2+24)*sin)
	row := buildings.Row{Mid: [2]float32{sweptMid.X, sweptMid.Y}, Turn: 60}
	out, _ := grid8.CellAt(start)
	l := newLodge(t, kind, falling, []buildings.Row{row},
		walkerRow{At: start, Target: out, Slim: true})
	l.run(frame)
	room := l.roomsOn()[0]
	if at, _, got, on := l.goTo(room.c, room.on, 60*time.Second); got != room.c ||
		on != room.on {
		t.Fatalf("the walker sent into %v/%d stood at %v in %v/%d", room.c, room.on, at, got, on)
	}
	// down the steps and round them takes two seconds
	if at, _, got, on := l.goTo(out, cell.OnGround, 4*time.Second); got != out ||
		on != cell.OnGround {
		t.Errorf("the walker sent out of %v/%d to %v stood at %v in %v/%d", room.c, room.on, out,
			at, got, on)
	}
}

func TestHung_EveryRoomOfAHouseIsGoneToFromAllRoundItAndLeftWhateverItsTurn(t *testing.T) {
	// its door opening outward turned twice off the lattice's lines, once its sides aslant, and
	// inward the second time, from four places round it; either every 15 degrees from eight with
	// -sweep-full
	turns, inward, starts := []int{45, 195}, []int{195}, 4
	switch {
	case *sweepFull:
		turns, starts = nil, 8
		for turn := 0; turn < 360; turn += 15 {
			turns = append(turns, turn)
		}
		inward = turns
	case testing.Short() || raced:
		t.Skip("a sweep of houses walked into")
	}
	failed := 0
	for _, house := range sweptHouses {
		glb, err := os.ReadFile(filepath.Join(testdata, house.file))
		if err != nil {
			t.Fatal(err)
		}
		scale := cmp.Or(house.scale, 4)
		wide, _ := model.Must(glb).Scaled(scale).Size()
		reach := wide/2 + 24
		for _, ground := range []string{"flat", "bank"} {
			for _, door := range []string{"out", "in"} {
				if door == "in" && house.outward {
					continue
				}
				kind := twoRooms{file: house.file, scale: scale, hung: 16, stairs: 8,
					inward: door == "in", lone: true, reach: 128}
				line := fmt.Sprintf("%-16s %-5s %-3s", house.file, ground, door)
				turns := turns
				if door == "in" {
					turns = inward
				}
				for _, turn := range turns {
					row := buildings.Row{Mid: [2]float32{sweptMid.X, sweptMid.Y},
						Turn: float32(turn)}
					l := newLodge(t, kind, sweptGrounds[ground], []buildings.Row{row})
					l.run(frame)
					rooms := l.roomsOn()
					if house.storeys > 0 {
						rooms = slices.DeleteFunc(rooms, func(r roomAt) bool {
							return r.on >= rooms[0].on+cell.Level(house.storeys)
						})
					}
					fails := 0
					for k := range starts {
						sin, cos := f32.Sincos(float32(k) * 2 * math.Pi / float32(starts))
						start := geom.NewVec(sweptMid.X+reach*cos, sweptMid.Y+reach*sin)
						missed := sweep(t, kind, sweptGrounds[ground], float32(turn), start,
							rooms)
						for _, m := range missed {
							t.Errorf("%s on the %s ground, its door opening %sward, turned %d, "+
								"from (%.0f, %.0f): %s", house.file, ground, door, turn, start.X,
								start.Y, m)
						}
						if len(missed) > 0 {
							fails++
						}
					}
					failed += fails
					line += fmt.Sprintf(" %d", fails)
				}
				t.Log(line)
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d walkers missed a room or did not come out of it", failed)
	}
}
