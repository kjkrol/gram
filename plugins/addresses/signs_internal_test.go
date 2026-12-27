package addresses

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func road(name, highway string, path ...geom.Vec) mapfile.Feature {
	return mapfile.Feature{
		Shape: mapfile.Line,
		Tags:  map[string]string{"name": name, "highway": highway},
		Path:  path,
	}
}

func TestSignsOf_AStreetOfLinesMetEndToEndIsNamedAsOne(t *testing.T) {
	v := geom.NewVec
	signs := signsOf([]mapfile.Feature{
		road("Rua Direita", "residential", v(40, 0), v(80, 0)),
		road("Rua Direita", "secondary", v(40, 0), v(0, 0)),
		road("Rua Direita", "residential", v(80, 0), v(100, 0)),
		road("", "residential", v(0, 10), v(100, 10)),
	})
	if len(signs) != 1 {
		t.Fatalf("%d signs, want one of the street's three lines", len(signs))
	}
	s := signs[0]
	if s.name != "Rua Direita" || s.rank != rankOf("secondary") {
		t.Errorf("the sign %q of rank %d, want Rua Direita of the secondary's", s.name, s.rank)
	}
	if f32.Abs(s.at.X-50) > 0.01 || s.at.Y != 0 || f32.Abs(f32.Abs(s.way.X)-1) > 0.01 {
		t.Errorf("the sign at %v along %v, want the street's middle along it", s.at, s.way)
	}
	if s.run < 90 {
		t.Errorf("the sign's run %v, want the straight street's length", s.run)
	}
}

func TestSignsOf_ARunEndsWhereTheStreetBendsAway(t *testing.T) {
	v := geom.NewVec
	signs := signsOf([]mapfile.Feature{
		road("Beco", "residential", v(0, 40), v(0, 0), v(60, 0), v(60, 40)),
	})
	if len(signs) != 1 {
		t.Fatalf("%d signs, want one", len(signs))
	}
	if s := signs[0]; s.run < 40 || s.run > 64 {
		t.Errorf("the sign's run %v, want the middle stretch's, 60 between its bends", s.run)
	}
}

func TestSignsOf_ATunnelAndAShortStreetAreNotNamed(t *testing.T) {
	v := geom.NewVec
	under := road("Túnel", "secondary", v(0, 0), v(200, 0))
	under.Tags["tunnel"] = "yes"
	signs := signsOf([]mapfile.Feature{under, road("Beco", "residential", v(0, 5), v(10, 5))})
	if len(signs) != 0 {
		t.Errorf("%d signs, want none", len(signs))
	}
}

func TestSignsOf_ALongStreetIsNamedAgainAlongIt(t *testing.T) {
	v := geom.NewVec
	signs := signsOf([]mapfile.Feature{road("Avenida", "primary", v(0, 0), v(2*signEvery, 0))})
	if len(signs) != 2 {
		t.Fatalf("%d signs, want two", len(signs))
	}
	if d := f32.Abs(signs[1].at.X - signs[0].at.X); f32.Abs(d-signEvery) > 0.01 {
		t.Errorf("the signs %v apart, want %v", d, signEvery)
	}
}

func TestPlatesOf_AHouseWithANumberAndADoorHasItsPlateBeforeTheDoor(t *testing.T) {
	v := geom.NewVec
	house := func(id, number string, x float32) mapfile.Feature {
		tags := map[string]string{"building": "house"}
		if number != "" {
			tags["addr:housenumber"] = number
		}
		return mapfile.Feature{ID: id, Shape: mapfile.Area, Tags: tags,
			Path: []geom.Vec{v(x, 0), v(x+10, 0), v(x+10, 8), v(x, 8)}}
	}
	door := func(x, y float32) mapfile.Feature {
		return mapfile.Feature{Shape: mapfile.Point, Tags: map[string]string{"entrance": "yes"},
			Path: []geom.Vec{v(x, y)}}
	}
	plates := platesOf([]mapfile.Feature{
		house("a", "12A", 0), door(5, 8),
		house("b", "", 20), door(25, 8),
		house("c", "7", 40),
	})
	if len(plates) != 1 {
		t.Fatalf("%d plates, want the one of the house numbered with a door", len(plates))
	}
	p := plates[0]
	if p.number != "12A" || f32.Abs(p.at.X-5) > 0.01 || f32.Abs(p.at.Y-(8+plateOut)) > 0.01 {
		t.Errorf("the plate %q at %v, want 12A before the door at (5, %v)", p.number, p.at,
			8+plateOut)
	}
}
