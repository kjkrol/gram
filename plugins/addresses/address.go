package addresses

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/ui"
	"github.com/kjkrol/uid"
)

// metres: how far off a street still names the place, how far off a door still numbers it, and
// how far the place moves before it is asked for anew
const (
	streetNear = 40
	doorNear   = 10
	askedAnew  = 1
)

// lane is a straight piece of a named street's line
type lane struct {
	a, b geom.Vec
	name string
}

// places finds the address of a point: the named streets' lines and the numbered doors, each
// by the squares streetNear a side it lies in
type places struct {
	lanes   []lane
	doors   []plate
	lanesIn map[[2]int32][]int32
	doorsIn map[[2]int32][]int32
}

func squareOf(p geom.Vec) [2]int32 {
	return [2]int32{int32(f32.Floor(p.X / streetNear)), int32(f32.Floor(p.Y / streetNear))}
}

// placesOf are the places of the map's features, a road in a tunnel left out as its name is
func placesOf(features []mapfile.Feature, doors []plate) *places {
	p := &places{
		doors:   doors,
		lanesIn: map[[2]int32][]int32{},
		doorsIn: map[[2]int32][]int32{},
	}
	for _, f := range features {
		name := f.Tags["name"]
		under := f.Tags["tunnel"] != "" && f.Tags["tunnel"] != "no"
		if f.Shape != mapfile.Line || name == "" || f.Tags["highway"] == "" || under {
			continue
		}
		for i := 1; i < len(f.Path); i++ {
			l := lane{a: f.Path[i-1], b: f.Path[i], name: name}
			lo := squareOf(geom.NewVec(min(l.a.X, l.b.X), min(l.a.Y, l.b.Y)))
			hi := squareOf(geom.NewVec(max(l.a.X, l.b.X), max(l.a.Y, l.b.Y)))
			for x := lo[0]; x <= hi[0]; x++ {
				for y := lo[1]; y <= hi[1]; y++ {
					p.lanesIn[[2]int32{x, y}] = append(p.lanesIn[[2]int32{x, y}],
						int32(len(p.lanes)))
				}
			}
			p.lanes = append(p.lanes, l)
		}
	}
	for i, d := range doors {
		p.doorsIn[squareOf(d.at)] = append(p.doorsIn[squareOf(d.at)], int32(i))
	}
	return p
}

// at is the address of the point: the street of the door nearest within doorNear and its
// number, or the street nearest within streetNear alone; nothing where neither is
func (p *places) at(at geom.Vec) string {
	sq := squareOf(at)
	door, street := -1, ""
	near, far := float32(doorNear), float32(streetNear)
	for x := sq[0] - 1; x <= sq[0]+1; x++ {
		for y := sq[1] - 1; y <= sq[1]+1; y++ {
			for _, i := range p.doorsIn[[2]int32{x, y}] {
				d := p.doors[i].at
				if l := f32.Hypot(d.X-at.X, d.Y-at.Y); l < near {
					door, near = int(i), l
				}
			}
			for _, i := range p.lanesIn[[2]int32{x, y}] {
				if l := p.lanes[i].off(at); l < far {
					street, far = p.lanes[i].name, l
				}
			}
		}
	}
	switch {
	case door >= 0 && p.doors[door].street != "":
		return p.doors[door].street + " " + p.doors[door].number
	case door >= 0 && street != "":
		return street + " " + p.doors[door].number
	}
	return street
}

func (l lane) off(p geom.Vec) float32 {
	dx, dy := l.b.X-l.a.X, l.b.Y-l.a.Y
	t := float32(0)
	if d := dx*dx + dy*dy; d > 0 {
		t = min(max(((p.X-l.a.X)*dx+(p.Y-l.a.Y)*dy)/d, 0), 1)
	}
	return f32.Hypot(l.a.X+t*dx-p.X, l.a.Y+t*dy-p.Y)
}

// Address is a label saying where the unit cam rides stands, "Rua da Carreira 25", for a
// scene to place and dress. It is left out before a camera riding none, where no street is
// near and while the streets' names are hidden.
func (p *Plugin) Address(cam camera.Camera) *ui.Element {
	return ui.LabelOf(&address{p: p, cam: cam}).Passing()
}

// address is the words of Address, asked of the places anew as the unit moves
type address struct {
	p     *Plugin
	cam   camera.Camera
	at    geom.Vec
	text  string
	asked bool
}

func (a *address) Text(uid.UID64, bool) (string, bool) {
	f, ok := a.cam.(camera.Focused)
	riding := camera.HowOf(a.cam)&(camera.Behind|camera.Inside) != 0
	if !ok || !riding || !a.p.Res.Settings.Streets {
		return "", false
	}
	x, y, _ := f.Focus()
	if !a.asked || f32.Hypot(x-a.at.X, y-a.at.Y) > askedAnew {
		a.at, a.asked = geom.NewVec(x, y), true
		a.text = a.p.places.at(a.at)
	}
	return a.text, a.text != ""
}
