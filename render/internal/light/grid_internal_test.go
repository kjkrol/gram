package light

import "testing"

func TestGrid_LightsAPlaceByTheLampsReachingItsCellHoweverManyStand(t *testing.T) {
	var lamps []Lamp
	for i := range 500 {
		lamps = append(lamps, Lamp{X: float32(40 * i), Y: 100, Z: 5, Reach: 30,
			Color: Light{1, 1, 1}})
	}
	var g Grid
	if !g.Lay(lamps, [4]float32{9000, 0, 9400, 400}) {
		t.Fatal("a grid laid the first time reports nothing changed")
	}
	if g.Lay(lamps, [4]float32{9001, 1, 9401, 401}) {
		t.Error("a window moved within a cell lays the grid anew")
	}
	for _, x := range []float32{9000, 9200, 9400} {
		want, _ := lamps[int(x)/40].Light(x, 100, 0)
		if got := g.Light(x, 100, 0, 0, true); got != want || got[0] <= 0 {
			t.Errorf("under the lamp at %v the ground is lit %v, want its light %v", x, got, want)
		}
	}
	if got := g.Light(9200, 300, 0, 0, true); got != (Light{}) {
		t.Errorf("far from every lamp the ground is lit %v, want dark", got)
	}
}

func TestGrid_KeepsTheStrongestWhereMoreLampsReachACellThanItHolds(t *testing.T) {
	lamps := []Lamp{{X: 50, Y: 50, Z: 1, Reach: 40, Color: Light{9, 9, 9}}}
	for range 2 * GridSlots {
		lamps = append([]Lamp{{X: 50, Y: 50, Z: 1, Reach: 40, Color: Light{0.1, 0.1, 0.1}}},
			lamps...)
		lamps = append(lamps, Lamp{X: 50, Y: 50, Z: 1, Reach: 40, Color: Light{0.1, 0.1, 0.1}})
	}
	var g Grid
	g.Lay(lamps, [4]float32{0, 0, 100, 100})
	if got := g.Light(50, 50, 1, 0, true); got[0] < 9 {
		t.Errorf("a cell more lamps reach than it holds is lit %v, want the strong one kept", got)
	}
}

func TestLamp_ShinesWithinItsConeAndUnderItsShelterAlone(t *testing.T) {
	down := Lamp{X: 0, Y: 0, Z: 10, Reach: 40, Color: Light{1, 1, 1}, Way: [3]float32{0, 0, -1},
		Spread: 0.5, Shelter: 3}
	if under, _ := down.Light(0, 0, 0); under[0] <= 0 {
		t.Error("a lamp shining down lights nothing under it")
	}
	if over, _ := down.Light(0, 0, 20); over != (Light{}) {
		t.Errorf("a lamp shining down lights %v over it, want nothing", over)
	}
	if side, _ := down.Light(15, 0, 9); side != (Light{}) {
		t.Errorf("a lamp shining down lights %v level with it, want nothing", side)
	}
	var g Grid
	g.Lay([]Lamp{down}, [4]float32{-50, -50, 50, 50})
	if got := g.Light(0, 0, 0, 0, false); got != (Light{}) {
		t.Errorf("a lamp under a shelter lights the open %v, want nothing", got)
	}
	if got := g.Light(0, 0, 0, 3, false); got[0] <= 0 {
		t.Error("a lamp under a shelter lights nothing under it")
	}
}

func TestGrid_LeavesOutALampTooSmallToShowFromSoFar(t *testing.T) {
	lamps := []Lamp{
		{X: 500, Y: 500, Z: 5, Reach: 3, Color: Light{1, 1, 1}},
		{X: 600, Y: 500, Z: 5, Reach: 40, Color: Light{1, 1, 1}},
	}
	var g Grid
	// cells 32 wide: a lamp reaching 3 lights under a tenth of one
	g.Lay(lamps, [4]float32{0, 0, 2000, 2000})
	if len(g.Lamps) != 1 || g.Lamps[0].Reach != 40 {
		t.Errorf("a grid of cells %v wide keeps %d lamps, want the one reaching 40 alone", g.Cell,
			len(g.Lamps))
	}
	g.Lay(lamps, [4]float32{480, 480, 620, 620})
	if len(g.Lamps) != 2 {
		t.Errorf("a grid of cells %v wide keeps %d lamps, want both", g.Cell, len(g.Lamps))
	}
}
