package buildings

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
)

// twoHung are a room and the porch before its door, as hungOf hangs them
func twoHung() []grid.Room {
	box := func(x0, y0, x1, y1 float32) []geom.Vec {
		return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
			geom.NewVec(x0, y1)}
	}
	return []grid.Room{
		{Ring: box(0, 0, 10, 10), Mid: geom.NewVec(5, 5), Ways: []grid.RoomWay{
			{A: geom.NewVec(10, 4), B: geom.NewVec(10, 6), Width: 2, Into: 1}}},
		{Ring: box(10, 2, 14, 8), Mid: geom.NewVec(12, 5), Open: true, Ways: []grid.RoomWay{
			{A: geom.NewVec(14, 2), B: geom.NewVec(14, 8), Width: 6, Into: -1}}},
	}
}

func TestHung_ARoomComesBackFromItsEntityAsTheLatticeHungIt(t *testing.T) {
	rooms := twoHung()
	cells := []cell.ID{900, 901}
	hung := hungOfRooms(7, 42, cells, rooms)
	for i, h := range hung {
		if h.Cell != cells[i] || h.Anchor != 42 || h.Building != 7 {
			t.Errorf("room %d is %v of %v at %v, want %v of 7 at 42", i, h.Cell, h.Building,
				h.Anchor, cells[i])
		}
		if got := h.room(); !reflect.DeepEqual(got, rooms[i]) {
			t.Errorf("room %d comes back %+v, hung %+v", i, got, rooms[i])
		}
	}
}

func TestHung_AHouseWhoseRoomsAHungCannotKeepIsRefusedSayingWhy(t *testing.T) {
	if err := fitsHung(twoHung()); err != nil {
		t.Fatalf("a room and its porch refused: %v", err)
	}
	many := twoHung()
	for range len(Hung{}.Ways) {
		many[0].Ways = append(many[0].Ways, many[0].Ways[0])
	}
	odd := twoHung()
	odd[1].Ring = odd[1].Ring[:3]
	narrow := twoHung()
	narrow[1].Ways[0].Width = 0
	for name, c := range map[string]struct {
		rooms []grid.Room
		says  string
	}{
		"too many ways": {many, "9 ways, past the 8"},
		"three corners": {odd, "3 corners"},
		"no width":      {narrow, "no width"},
	} {
		if err := fitsHung(c.rooms); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: refused with %v, want it saying %q", name, err, c.says)
		}
	}
}
