package light_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/light"
)

func TestShelter_ShinesOutByAnOpeningThatLetsThroughTheWayOutOfIt(t *testing.T) {
	room := light.Shelter{Lamp: [3]float32{1, 0.8, 0.5}}
	// a window in the wall along y = 20 of a room south of it, written either way round
	for name, o := range map[string]light.Opening{
		"as written": {A: geom.NewVec(10, 20), B: geom.NewVec(14, 20), Bottom: 1, Top: 3},
		"turned":     {A: geom.NewVec(14, 20), B: geom.NewVec(10, 20), Bottom: 1, Top: 3},
	} {
		lamp, ok := light.Spilt(room, o.Facing(geom.NewVec(0, 1)), 5)
		if !ok || lamp.X != 12 || lamp.Y != 20 || lamp.Z != 7 {
			t.Fatalf("%s: the window shines from %+v, %v; want its middle, (12, 20, 7)", name,
				lamp, ok)
		}
		if lamp.Way[1] <= 0 || lamp.Way[2] >= 0 || lamp.Way[0] != 0 || !lamp.AtDusk ||
			lamp.Shelter != 0 {
			t.Errorf("%s: it shines %v, at dusk %v, under %d; want out north and down, at dusk, "+
				"in the open", name, lamp.Way, lamp.AtDusk, lamp.Shelter)
		}
		if before, _ := lamp.Light(12, 23, 5); before[0] <= 0 {
			t.Errorf("%s: the ground before the window is lit %v, want lit", name, before)
		}
		if behind, _ := lamp.Light(12, 17, 5); behind != (light.Lamp{}.Color) {
			t.Errorf("%s: the floor behind the window is lit %v by it, want nothing", name, behind)
		}
	}
	shut := light.Opening{A: geom.NewVec(10, 20), B: geom.NewVec(14, 20)}
	if _, ok := light.Spilt(room, shut, 5); ok {
		t.Error("a door shut, of no height, shines out")
	}
}
