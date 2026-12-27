package addresses

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

type ridden struct {
	camera.Camera
	how  camera.How
	x, y float32
}

func (r *ridden) Fasten(camera.Fastening)            {}
func (r *ridden) Fastening() camera.Fastening        { return camera.Fastening{How: r.how} }
func (r *ridden) Focus() (float32, float32, float32) { return r.x, r.y, 0 }

func town() *Plugin {
	v := geom.NewVec
	under := road("Túnel", "secondary", v(0, 20), v(200, 20))
	under.Tags["tunnel"] = "yes"
	p := &Plugin{}
	p.Res.Settings.Streets = true
	p.places = placesOf([]mapfile.Feature{
		road("Rua Direita", "residential", v(0, 0), v(200, 0)),
		road("Travessa", "residential", v(100, 0), v(100, 200)),
		under,
	}, []plate{
		{at: v(40, 6), number: "25", street: "Rua Direita"},
		{at: v(106, 150), number: "3"},
	})
	return p
}

func TestAddress_TheStreetNearestAndTheNumberOfTheDoorStoodBefore(t *testing.T) {
	p := town()
	for _, c := range []struct {
		x, y float32
		want string
	}{
		{42, 3, "Rua Direita 25"},
		{70, 3, "Rua Direita"},
		{103, 148, "Travessa 3"},
		{150, 24, "Rua Direita"},
		{160, 120, ""},
	} {
		if got := p.places.at(geom.NewVec(c.x, c.y)); got != c.want {
			t.Errorf("at (%v, %v) the address %q, want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestAddress_IsWrittenBeforeACameraRidingAUnitAloneAndWhileTheNamesAreShown(t *testing.T) {
	p := town()
	cam := &ridden{how: camera.Behind, x: 42, y: 3}
	words := &address{p: p, cam: cam}
	if text, ok := words.Text(0, false); !ok || text != "Rua Direita 25" {
		t.Errorf("behind a unit %q, %v, want its address", text, ok)
	}
	cam.x = 70
	if text, _ := words.Text(0, false); text != "Rua Direita" {
		t.Errorf("the unit gone on, %q, want the street alone", text)
	}
	cam.how = camera.Loose
	if _, ok := words.Text(0, false); ok {
		t.Error("an address written before a loose camera")
	}
	cam.how = camera.Inside
	p.Res.Settings.Streets = false
	if _, ok := words.Text(0, false); ok {
		t.Error("an address written while the streets' names are hidden")
	}
}
