package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// groupAt is the group of the board's cell a place lies in, 0 for none
func groupAt(b *site.Board, p laid, at geom.Vec) plane.Group {
	if id, ok := p.CellAt(at); ok {
		return p.group[id]
	}
	return 0
}

func vec(x, y float32) geom.Vec { return geom.NewVec(x, y) }

func TestTheLandBetweenTwoCarriagewaysIsOneSeparatorToItsNose(t *testing.T) {
	// a road parting into two that run east side by side, their kerbs 4 m apart
	n, b, p := board(t,
		line{"residential", nil, []geom.Vec{vec(0, 100), vec(100, 100)}},
		line{"residential", nil, []geom.Vec{vec(100, 100), vec(130, 95), vec(400, 95)}},
		line{"residential", nil, []geom.Vec{vec(100, 100), vec(130, 105), vec(400, 105)}},
	)
	sep := groupAt(b, p, vec(250, 100))
	if sep == 0 || b.Cells[sep-1].Kind != site.Separator {
		t.Fatalf("between the carriageways a %v's cell", b.Cells[sep-1].Kind)
	}
	for _, x := range []float32{140, 200, 300, 380} {
		if g := groupAt(b, p, vec(x, 100)); g != sep {
			t.Errorf("at %g between the carriageways the cell %+v, not the separator's", x,
				b.Cells[g-1])
		}
		for _, y := range []float32{97.7, 102.3} {
			if c, _ := cellAt(b, p, vec(x, y)); c.Kind != site.Lane {
				t.Errorf("at %g, %g by the kerb a %v's cell", x, y, c.Kind)
			}
		}
	}
	// the nose: just beyond the corner between the two arms
	j := n.Junctions[0]
	for _, c := range j.Corners {
		a, e := n.Stretches[j.Arms[c.From].End.Stretch], n.Stretches[j.Arms[c.To].End.Stretch]
		if a.Path[len(a.Path)-1].X < 300 || e.Path[len(e.Path)-1].X < 300 {
			continue
		}
		mid := c.Path[len(c.Path)/2]
		at := vec(mid.X+0.6, mid.Y)
		if g := groupAt(b, p, at); g != sep {
			t.Errorf("past the nose at %v the cell %+v, not the separator's", at, b.Cells[g-1])
		}
	}
	for _, c := range b.Cells {
		if c.Kind == site.Verge && c.Stretch >= 0 {
			s := n.Stretches[c.Stretch]
			if s.Path[len(s.Path)-1].X > 300 && c.Strip != 0 && c.Strip != len(s.Across.Strips)-1 {
				t.Errorf("a verge between the carriageways: %+v", c)
			}
		}
	}
}

func TestALandTooNarrowForItsVergesIsAnIslet(t *testing.T) {
	_, b, p := board(t,
		line{"residential", nil, []geom.Vec{vec(-100, 100), vec(0, 100)}},
		line{"residential", nil, []geom.Vec{vec(0, 100), vec(20, 95.5), vec(180, 95.5),
			vec(200, 100)}},
		line{"residential", nil, []geom.Vec{vec(0, 100), vec(20, 104.5), vec(180, 104.5),
			vec(200, 100)}},
		line{"residential", nil, []geom.Vec{vec(200, 100), vec(300, 100)}},
	)
	isle := groupAt(b, p, vec(100, 100))
	if isle == 0 || b.Cells[isle-1].Kind != site.Islet {
		t.Fatalf("within the land between the two roads a %v's cell", b.Cells[isle-1].Kind)
	}
	islets := 0
	for _, c := range b.Cells {
		if c.Kind == site.Islet {
			islets++
		}
	}
	for _, x := range []float32{40, 100, 160} {
		if g := groupAt(b, p, vec(x, 100)); g != isle {
			t.Errorf("at %g the cell %+v, not the islet's", x, b.Cells[g-1])
		}
		for _, y := range []float32{98.3, 101.7} {
			if c, _ := cellAt(b, p, vec(x, y)); c.Kind != site.Lane {
				t.Errorf("at %g, %g by the kerb a %v's cell", x, y, c.Kind)
			}
		}
	}
	if islets != 1 {
		t.Errorf("%d islets' cells, want one", islets)
	}
}

func TestALandNarrowingToATipIsTheSeparatorsWithNoPavement(t *testing.T) {
	a := 40 * math.Pi / 180
	n, b, p := board(t,
		line{"residential", nil, []geom.Vec{vec(0, 100), vec(100, 100)}},
		line{"residential", nil, []geom.Vec{vec(100, 100), vec(300, 100)}},
		line{"residential", nil, []geom.Vec{vec(100, 100),
			vec(100+200*float32(math.Cos(a)), 100+200*float32(math.Sin(a)))}},
	)
	// along the bisector the kerbs part 9 m from the place and stand the two verges' room
	// apart some 18 m from it: the land between is the separator's, no pavement stands in it
	half := a / 2
	tip := 0
	for d := float32(10); d < 17; d += 0.5 {
		at := vec(100+d*float32(math.Cos(half)), 100+d*float32(math.Sin(half)))
		c, _ := cellAt(b, p, at)
		switch c.Kind {
		case site.Separator:
			tip++
		case site.Pavement, site.Verge:
			t.Errorf("a %v's cell in the tip %g from its place", c.Kind, d)
		}
	}
	if tip == 0 {
		t.Errorf("no separator along the bisector of two arms at 40°")
	}
	if len(n.Junctions) != 1 {
		t.Errorf("%d junctions", len(n.Junctions))
	}
	seps := 0
	for _, c := range b.Cells {
		if c.Kind == site.Separator {
			seps++
		}
	}
	if seps != 1 {
		t.Errorf("%d separators' cells in the tip, want one", seps)
	}
}

func TestAVergeStandingInAnotherRoadsIsThatRoadsAndStillHoldsItsKerb(t *testing.T) {
	// two service roads side by side, their kerbs 4.5 m apart: room for their verges but not
	// for their banks, their stations half a spacing apart
	_, b, p := board(t,
		line{"service", nil, []geom.Vec{vec(0, 100), vec(200, 100)}},
		line{"service", nil, []geom.Vec{vec(2, 107.5), vec(202, 107.5)}},
	)
	wrong := 0
	for x := float32(30); x <= 170; x += 0.25 {
		for _, k := range [][2]float32{{101.5, -0.15}, {106, 0.15}} {
			in, _ := cellAt(b, p, vec(x, k[0]+k[1]))
			out, _ := cellAt(b, p, vec(x, k[0]-k[1]))
			if in.Kind != site.Lane || out.Kind != site.Verge {
				if wrong++; wrong <= 5 {
					t.Errorf("at %g either side of the kerb at %g a %v's and a %v's cell", x, k[0],
						in.Kind, out.Kind)
				}
			}
		}
	}
	if wrong > 5 {
		t.Errorf("and %d more", wrong-5)
	}
	for _, pt := range b.Points {
		if at := pt.At; pt.Kind == site.Bank && at.X > 30 && at.X < 170 && at.Y > 101.5 &&
			at.Y < 106 {
			t.Errorf("a bank between the kerbs at %v", at)
			break
		}
	}
}

// plaza is a square of the map, a pedestrian area, x0, y0 to x1, y1
func plaza(x0, y0, x1, y1 float32) mapfile.Feature {
	return mapfile.Feature{Tags: map[string]string{"highway": "pedestrian", "area": "yes"},
		Shape: mapfile.Area, Path: []geom.Vec{vec(x0, y0), vec(x1, y0), vec(x1, y1),
			vec(x0, y1), vec(x0, y0)}}
}

func TestASquareIsACellWithinItsOutlineAStreetEnteringIt(t *testing.T) {
	_, b, p := boardOf(t, plaza(200, 200, 240, 240),
		line{"pedestrian", nil, []geom.Vec{vec(100, 220), vec(210, 220)}}.feature())
	sq := groupAt(b, p, vec(230, 230))
	if sq == 0 || b.Cells[sq-1].Kind != site.Square {
		t.Fatalf("within the square a %v's cell", b.Cells[sq-1].Kind)
	}
	// its edge on the map's line, where the street does not hold it
	off := 0
	for s := float32(1); s < 39; s += 0.5 {
		for _, e := range [][2]geom.Vec{
			{vec(200+s, 200.3), vec(200+s, 199.7)}, {vec(239.7, 200+s), vec(240.3, 200+s)},
			{vec(200+s, 239.7), vec(200+s, 240.3)},
		} {
			if groupAt(b, p, e[0]) != sq || groupAt(b, p, e[1]) == sq {
				off++
			}
		}
	}
	if off > 0 {
		t.Errorf("%d places across the square's outline its cell crosses", off)
	}
	street := groupAt(b, p, vec(150, 220))
	if street == 0 || b.Cells[street-1].Kind != site.Pedestrian {
		t.Errorf("along the street a %v's cell", b.Cells[street-1].Kind)
	}
	// the street's kerb within the square is the square's edge
	for _, x := range []float32{202, 205} {
		if g := groupAt(b, p, vec(x, 222.5)); g != sq {
			t.Errorf("past the street's kerb in the square at %g the cell %+v", x, b.Cells[g-1])
		}
	}
}

func TestAPedestrianStreetWithinASquareIsTheSquare(t *testing.T) {
	_, b, p := boardOf(t, plaza(200, 200, 260, 260),
		line{"pedestrian", nil, []geom.Vec{vec(205, 230), vec(255, 230)}}.feature())
	for _, c := range b.Cells {
		if c.Kind == site.Pedestrian {
			t.Errorf("a pedestrian street laid within the square: %+v", c)
		}
	}
	sq := groupAt(b, p, vec(230, 230))
	if sq == 0 || b.Cells[sq-1].Kind != site.Square {
		t.Errorf("on the street's line within the square a %v's cell", b.Cells[sq-1].Kind)
	}
}

func TestNothingOfTheGroundStandsWithinASquare(t *testing.T) {
	_, b, _ := boardOf(t, plaza(200, 200, 240, 240))
	area := geom.NewAABB(vec(100, 100), vec(340, 340))
	p := laid{plane.New(area, 10, 1), map[uid.UID64]plane.Group{}}
	p.Show(area, float32(math.NaN()))
	for _, pt := range b.Points {
		if !pt.Drawn {
			p.group[p.Put(8, pt.Point)[0]] = pt.Group
		}
	}
	for _, m := range b.Masks {
		p.Mask(16, m)
	}
	// the ground's own points every 3 m, as the relief stands them where the ground is not flat
	var ground []plane.Point
	for x := float32(101.5); x < 340; x += 3 {
		for y := float32(101.5); y < 340; y += 3 {
			ground = append(ground, plane.Point{At: vec(x, y), Keep: 4})
		}
	}
	p.Put(plane.Terrain, ground...)
	for p.Pending() {
		p.Update(math.MaxInt)
	}
	holes := 0
	for x := float32(201); x < 240; x++ {
		for y := float32(201); y < 240; y++ {
			if g := groupAt(b, p, vec(x, y)); g == 0 || b.Cells[g-1].Kind != site.Square {
				holes++
			}
		}
	}
	if holes > 0 {
		t.Errorf("%d places within the square the ground's or another's", holes)
	}
}

// Told plainly, a square is pairs across its outline and a sparse filling, as from 2.5 pixels a
// metre down the board's own points stand no more: it vanished there.
func TestASquareLaidIsToldPlainlyWithinItsOutline(t *testing.T) {
	_, b, _ := boardOf(t, plaza(200, 200, 260, 260),
		line{"pedestrian", nil, []geom.Vec{vec(100, 230), vec(210, 230)}}.feature())
	within, banks := 0, 0
	for _, p := range b.Plain {
		in := p.At.X > 200 && p.At.X < 260 && p.At.Y > 200 && p.At.Y < 260
		switch {
		case p.Kind == site.Square && !in && p.At.X > 215:
			t.Errorf("a point of the square told plainly at %v, past its outline", p.At)
		case p.Kind == site.Square && in:
			within++
		case p.Kind == site.Bank && in:
			t.Errorf("a bank told plainly at %v, within the square", p.At)
		case p.Kind == site.Bank && p.At.X > 215:
			banks++
		}
	}
	if within < 20 || banks < 8 {
		t.Errorf("the square told plainly: %d points within, %d banks round it", within, banks)
	}
}
