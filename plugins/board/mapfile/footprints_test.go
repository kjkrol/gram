package mapfile_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func TestFootprints_ARectangleIsABuildingItsEntranceItsDoor(t *testing.T) {
	v := geom.NewVec
	area := func(id string, tags map[string]string, path ...geom.Vec) mapfile.Feature {
		return mapfile.Feature{ID: id, Tags: tags, Shape: mapfile.Area, Path: path}
	}
	got := mapfile.Footprints([]mapfile.Feature{
		area("house", map[string]string{"building": "house", "building:levels": "2"},
			v(10, 10), v(22, 10), v(22, 18), v(10, 18), v(10, 10)),
		// turned 30 degrees, 10 m by 6 m round (50, 50)
		area("shed", map[string]string{"building": "shed"},
			v(42.67, 44.90), v(51.33, 49.90), v(48.33, 55.10), v(39.67, 50.10)),
		area("ell", map[string]string{"building": "yes"},
			v(70, 10), v(80, 10), v(80, 15), v(75, 15), v(75, 20), v(70, 20)),
		area("lawn", map[string]string{"building": "no"}, v(0, 0), v(4, 0), v(4, 4), v(0, 4)),
		{ID: "door", Tags: map[string]string{"entrance": "main", "width": "1.5"},
			Shape: mapfile.Point, Path: []geom.Vec{v(16, 18.2)}},
		{ID: "far", Tags: map[string]string{"entrance": "yes"}, Shape: mapfile.Point,
			Path: []geom.Vec{v(30, 30)}},
		{ID: "gate", Tags: map[string]string{"entrance": "yes"}, Shape: mapfile.Point,
			Path: []geom.Vec{v(72, 9.8)}},
	})
	if len(got) != 3 {
		t.Fatalf("%d buildings, want the house, the shed and the L: %+v", len(got), got)
	}
	house, shed, ell := got[0], got[1], got[2]
	if len(ell.Ring) != 6 || ell.Mid != v(75, 15) || ell.Size != v(10, 10) || ell.Turn != 0 ||
		len(ell.Outline()) != 6 || ell.Wide != 0 || len(ell.Doors) != 1 ||
		ell.Doors[0] != v(72, 10) {
		t.Errorf("the L is %+v, want its six corners in a box 10 by 10 round (75, 15) and "+
			"the entrance on its north wall among its doors", ell)
	}
	if house.Ring != nil || len(house.Outline()) != 4 {
		t.Errorf("the house keeps the outline %v, want its rectangle's corners alone",
			house.Ring)
	}
	if house.ID != "house" || house.Tag != "house" || house.Levels != 2 ||
		house.Mid != v(16, 14) || house.Size != v(12, 8) || house.Turn != 0 {
		t.Errorf("the house is %+v", house)
	}
	ends, out, ok := house.Sill()
	if !ok || house.Wide != 1.5 || house.Door != v(16, 18) || out != v(0, 1) ||
		f32.Abs(ends[0].X-ends[1].X) != 1.5 || ends[0].Y != 18 {
		t.Errorf("the house's door is at %v, %v wide, its sill %v, out %v (%v)", house.Door,
			house.Wide, ends, out, ok)
	}
	if f32.Abs(shed.Turn-30) > 0.1 || f32.Abs(shed.Size.X-10) > 0.02 ||
		f32.Abs(shed.Size.Y-6) > 0.02 || shed.Levels != 1 || shed.Wide != 0 {
		t.Errorf("the shed is %+v", shed)
	}
	if _, _, ok := shed.Sill(); ok {
		t.Error("the shed, of no entrance, has a sill")
	}
	for i, c := range shed.Outline() {
		want := []geom.Vec{v(42.67, 44.90), v(51.33, 49.90), v(48.33, 55.10), v(39.67, 50.10)}
		near := false
		for _, w := range want {
			near = near || f32.Hypot(c.X-w.X, c.Y-w.Y) < 0.02
		}
		if !near {
			t.Errorf("the shed's corner %d at %v is none of its outline's", i, c)
		}
	}
}

func TestFootprint_AThingStandsInItTurnedByQuartersToOpenItsDoorAtItsEntrance(t *testing.T) {
	v := geom.NewVec
	// 16 m by 8 turned 30 degrees round (50, 50), its entrance amid its wall on the y side
	sin, cos := f32.Sincos(30 * math.Pi / 180)
	along, across := v(cos, sin), v(-sin, cos)
	b := mapfile.Footprint{Mid: v(50, 50), Size: v(16, 8), Turn: 30, Wide: 1.2,
		Door: v(50+across.X*4-along.X*4, 50+across.Y*4-along.Y*4)}
	// a thing's door 4 m west of its middle on its wall 4 m to its -y, as it was made
	for _, c := range []struct {
		door [2]float32
		want float32
	}{
		{[2]float32{-4, 4}, 30},
		{[2]float32{4, 4}, 120},
		{[2]float32{4, -4}, -150},
		{[2]float32{-4, -4}, -60},
	} {
		if got := b.Facing(c.door); f32.Abs(got-c.want) > 1e-3 {
			t.Errorf("a door at %v faces the entrance turned %v, want %v", c.door, got, c.want)
		}
	}
	b.Wide = 0
	if got := b.Facing([2]float32{-4, -4}); got != 30 {
		t.Errorf("a building of no entrance turns a thing %v, want its own 30", got)
	}
}
