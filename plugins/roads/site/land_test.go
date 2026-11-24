package site_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// reachesOf are the reaches along a kerb
func reachesOf(n *site.Network, k site.Kerb) []site.Reach {
	var out []site.Reach
	for _, r := range n.Reaches {
		if r.Kerb == k {
			out = append(out, r)
		}
	}
	return out
}

func side(si int, left bool) site.Kerb {
	return site.Kerb{Stretch: si, Left: left, Junction: -1, Corner: -1}
}

func TestReach_TwoCarriagewaysSideBySideFaceEachOther(t *testing.T) {
	// kerbs 4 m apart: too near for a verge either side, too near for both pavements and the
	// least land between
	n := network(t,
		line("a", nil, 0, 100, 300, 100),
		line("b", nil, 0, 110, 300, 110),
	)
	for _, c := range []struct{ from, to site.Kerb }{
		{side(0, true), side(1, false)}, {side(1, false), side(0, true)},
	} {
		rs := reachesOf(n, c.from)
		if len(rs) != 1 || rs[0].From > 1 || rs[0].To < 299 {
			t.Fatalf("the reaches along %+v: %+v", c.from, rs)
		}
		f := rs[0].At(150)
		if f.Kerb != c.to || math.Abs(float64(f.Width)-4) > 0.01 || !f.Beside || f.Walk ||
			f.Line || f.Gap != f.Width {
			t.Errorf("across %+v: %+v", c.from, f)
		}
	}
	if len(reachesOf(n, side(0, false))) > 0 || len(reachesOf(n, side(1, true))) > 0 {
		t.Errorf("a reach along a kerb nothing lies across")
	}
}

func TestReach_TheyKeepTheirPavementsWhereTheLandHasRoomAndOverlapAsOneLine(t *testing.T) {
	n := network(t,
		line("a", nil, 0, 100, 300, 100),
		line("b", nil, 0, 113.5, 300, 113.5),
		line("c", nil, 0, 200, 300, 200),
		line("d", nil, 0, 205, 300, 205),
	)
	wide := reachesOf(n, side(0, true))[0].At(150)
	if wide.Width != 7.5 || !wide.Walk || !wide.WalkAcross || wide.Gap != 3.5 || wide.Line {
		t.Errorf("7.5 m between: %+v, want both pavements and 3.5 m of land", wide)
	}
	over := reachesOf(n, side(2, true))[0].At(150)
	if over.Width != -1 || over.Kerb != side(3, false) || !over.Line || over.Walk {
		t.Errorf("carriageways overlapping by a metre: %+v", over)
	}
}

// fork is a road from the west parting at a place into two running east side by side
func fork(gap float32) []mapfile.Feature {
	return []mapfile.Feature{
		line("w", nil, 0, 100, 100, 100),
		line("a", nil, 100, 100, 130, 100-gap/2-3, 400, 100-gap/2-3),
		line("b", nil, 100, 100, 130, 100+gap/2+3, 400, 100+gap/2+3),
	}
}

func TestReach_TheNoseOfTwoArmsThatPartIsOfTheLandBetween(t *testing.T) {
	n := network(t, fork(4)...)
	j := n.Junctions[0]
	nose := -1
	for c, cn := range j.Corners {
		a, b := n.Stretches[j.Arms[cn.From].End.Stretch], n.Stretches[j.Arms[cn.To].End.Stretch]
		if a.Path[len(a.Path)-1].X > 300 && b.Path[len(b.Path)-1].X > 300 {
			nose = c
		}
	}
	if nose < 0 {
		t.Fatal("no corner between the two arms")
	}
	k := site.Kerb{Stretch: -1, Junction: 0, Corner: nose}
	if len(reachesOf(n, k)) == 0 {
		t.Errorf("the nose has no reach: %+v", n.Reaches)
	}
	land := n.Land(k)
	for _, r := range n.Reaches {
		if r.Kerb.Stretch >= 0 && n.Stretches[r.Kerb.Stretch].Length > 200 &&
			n.Land(r.Kerb) != land {
			t.Errorf("the reach along %+v lies beside the land %d, the nose beside %d",
				r.Kerb, n.Land(r.Kerb), land)
		}
	}
}

func TestLand_AFaceTooNarrowForItsVergesIsAnIslet(t *testing.T) {
	// two roads parting and meeting again 9 m apart: 3 m of land between their kerbs
	n := network(t,
		line("w", nil, -100, 100, 0, 100),
		line("a", nil, 0, 100, 20, 95.5, 180, 95.5, 200, 100),
		line("b", nil, 0, 100, 20, 104.5, 180, 104.5, 200, 100),
		line("e", nil, 200, 100, 300, 100),
	)
	islets := 0
	for _, l := range n.Lands {
		if !l.Islet() {
			continue
		}
		islets++
		if l.Deep > 1.6 || l.Deep < 1.4 || len(l.Kerbs) != 4 {
			t.Errorf("the islet: %d kerbs, %.2f m deep, room %.2f", len(l.Kerbs), l.Deep, l.Room)
		}
		if a := area(l.Outline); a < 400 || a > 600 {
			t.Errorf("the islet's outline holds %.0f m2", a)
		}
	}
	if islets != 1 {
		t.Errorf("%d islets, want one", islets)
	}
}

func TestReach_ALandNarrowingToATipEndsThePavement(t *testing.T) {
	a := 40 * math.Pi / 180
	n := network(t,
		line("w", nil, 0, 100, 100, 100),
		line("e", nil, 100, 100, 300, 100),
		line("ne", nil, 100, 100, 100+200*float32(math.Cos(a)), 100+200*float32(math.Sin(a))),
	)
	tips := 0
	for _, r := range n.Reaches {
		for _, f := range r.Across {
			if !f.Beside && !f.Walk {
				tips++
				break
			}
		}
	}
	if tips == 0 {
		t.Errorf("no tip between two arms at 40°: %+v", n.Reaches)
	}
	for _, r := range n.Reaches {
		if r.Kerb.Stretch >= 0 && r.To > 30 {
			t.Errorf("a reach along %+v runs on to %.1f, past the tip", r.Kerb, r.To)
		}
	}
}

// plaza is a square of the map, a pedestrian area, x0, y0 to x1, y1
func plaza(id string, x0, y0, x1, y1 float32) mapfile.Feature {
	return mapfile.Feature{ID: id, Tags: map[string]string{"highway": "pedestrian", "area": "yes"},
		Shape: mapfile.Area, Path: []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0),
			geom.NewVec(x1, y1), geom.NewVec(x0, y1), geom.NewVec(x0, y0)}}
}

func TestSquares_APedestrianStreetAcrossASquareIsTheSquaresAndEntersAJunction(t *testing.T) {
	walk := map[string]string{"highway": "pedestrian"}
	n := network(t,
		plaza("p", 200, 200, 240, 240),
		plaza("inner", 210, 210, 220, 220),
		line("entering", walk, 100, 220, 210, 220),
		line("across", walk, 205, 205, 235, 235),
		line("road", nil, 0, 300, 150, 300, 300, 300),
		line("t", walk, 150, 300, 150, 400),
	)
	if len(n.Squares) != 1 || n.Aside.Squared != 1 {
		t.Errorf("%d squares, %d pieces of pedestrian street laid as the square: want 1, 1",
			len(n.Squares), n.Aside.Squared)
	}
	streets := 0
	for _, s := range n.Stretches {
		if s.Highway == "pedestrian" {
			streets++
			if len(s.Across.Strips) != 3 || s.Across.Half() != 2 {
				t.Errorf("a pedestrian street across: %+v", s.Across)
			}
		}
	}
	if streets != 2 {
		t.Errorf("%d pedestrian streets laid, want the one entering the square and the T's",
			streets)
	}
	if len(n.Junctions) != 1 || len(n.Junctions[0].Arms) != 3 {
		t.Fatalf("the T: %d junctions", len(n.Junctions))
	}
	walked := 0
	for _, a := range n.Junctions[0].Arms {
		if n.Stretches[a.End.Stretch].Highway == "pedestrian" {
			walked++
		}
	}
	if walked != 1 {
		t.Errorf("the T has %d arms of the pedestrian street, want its one", walked)
	}
	for k, sq := range n.Squares {
		if len(sq.Outline) != 4 || area(sq.Outline) != 1600 || sq.Deep != 20 {
			t.Errorf("the square %d: %v, %.0f m2, %.1f m deep", k, sq.Outline, area(sq.Outline),
				sq.Deep)
		}
	}
	// the street entering the square has it beyond its kerbs, the kerb its edge
	for si, s := range n.Stretches {
		if s.Highway != "pedestrian" || s.Path[0].Y != 220 {
			continue
		}
		for _, left := range []bool{false, true} {
			rs := reachesOf(n, side(si, left))
			if len(rs) == 0 || rs[len(rs)-1].At(rs[len(rs)-1].To).Square != 0 {
				t.Errorf("no square beyond the kerb of the street entering it: %+v", rs)
			}
		}
	}
}
