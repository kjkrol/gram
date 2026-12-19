package board

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
)

func TestOffBand_AFlightsBandEndsSquareAtItsFootAndHeadAndIsRoundWhereItTurns(t *testing.T) {
	v := geom.NewVec
	// 4 wide, north from its foot at y 10 to a turn at y 0, then east to its head at x 10
	st := cell.Stair{Width: 4, Points: 3}
	copy(st.Line[:], []geom.Vec{v(0, 10), v(0, 0), v(10, 0)})
	for name, c := range map[string]struct {
		at   geom.Vec
		want float32
	}{
		"on its line":                     {v(0, 5), -2},
		"a unit past its foot":            {v(0, 11), 1},
		"a unit past its foot, by a side": {v(1.9, 11), 1},
		"a unit past its head, by a side": {v(11, 1.9), 1},
		"a unit off its side":             {v(3, 5), 1},
		"a unit off the turn's corner":    {v(-1.5, -1.5), f32.Hypot(1.5, 1.5) - 2},
	} {
		if got := offBand(&st, c.at); f32.Abs(got-c.want) > 1e-5 {
			t.Errorf("%s at %v: %v off the band, want %v", name, c.at, got, c.want)
		}
	}
}
