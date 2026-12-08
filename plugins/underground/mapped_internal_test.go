package underground

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// a storey of a tube from a mouth at (0, 0) east to a joint at (20, 0), on through a turn at
// (30, 10) to a dead end at (30, 30), its floor at 10; and one of a tube from a landing at
// (60, 0) to a dead end at (60, 20)
func turningStoreys() []storeyPiece {
	station := func(x, y float32) mapfile.Station {
		return mapfile.Station{At: geom.NewVec(x, y), Height: 10}
	}
	node := func(x, y float32, k mapfile.NodeKind) mapfile.StoreyNode {
		return mapfile.StoreyNode{At: geom.NewVec(x, y), Height: 10, Kind: k, Neighbour: -1}
	}
	mouth := node(0, 0, mapfile.NodeCrossing)
	mouth.Neighbour = 2
	turning := mapfile.Storey{Level: 1, Complex: 1,
		Nodes: []mapfile.StoreyNode{mouth, node(20, 0, mapfile.NodeJoint),
			node(30, 30, mapfile.NodeDead)},
		Ways: []mapfile.StoreyWay{
			{From: 0, To: 1, Half: 3, Under: true,
				Stations: []mapfile.Station{station(0, 0), station(10, 0), station(20, 0)}},
			{From: 1, To: 2, Half: 3, Under: true,
				Stations: []mapfile.Station{station(20, 0), station(30, 10), station(30, 30)}},
		}}
	landing := mapfile.Storey{Cell: 1, Level: 1, Complex: 1,
		Nodes: []mapfile.StoreyNode{node(60, 0, mapfile.NodeLanding),
			node(60, 20, mapfile.NodeDead)},
		Ways: []mapfile.StoreyWay{{From: 0, To: 1, Half: 3, Under: true,
			Stations: []mapfile.Station{station(60, 0), station(60, 20)}}}}
	return []storeyPiece{{c: 0, level: 1, s: &turning, clear: 5},
		{c: 1, level: 1, s: &landing, clear: 5}}
}

func TestComplex_LaysAStretchAPairOfStationsAFrameAtAMouthAndAWallAtADeadEnd(t *testing.T) {
	r := &tubes{}
	r.complex(nil, turningStoreys(), []int{0, 1}, 0.5)
	s := &r.storeys
	var stretches, frames [][]float32
	for k := 0; k+tubeFloats <= len(s.instances); k += tubeFloats {
		p := s.instances[k : k+tubeFloats]
		if int(p[8])&framed != 0 {
			frames = append(frames, p)
		} else {
			stretches = append(stretches, p)
		}
	}
	if len(stretches) != 5 || len(s.stretches) != 5 {
		t.Fatalf("%d stretches laid, %d of them fitted, want one a pair of neighbouring stations, "+
			"five", len(stretches), len(s.stretches))
	}
	if len(frames) != 3 || len(s.heads) != 1 {
		t.Fatalf("%d pieces of frames, %d mouths, want a frame of three at the one mouth",
			len(frames), len(s.heads))
	}
	for _, f := range frames {
		if f32.Hypot(f[0], f[1]) > 6 || f[0] > 0 {
			t.Errorf("a frame's piece from %v, want it standing out of the mouth at (0, 0)", f[:3])
		}
	}
	walls := 0
	for _, p := range stretches {
		if p[3] != 3 || p[7] != 5 || p[2] != 10 || p[6] != 10 {
			t.Errorf("the stretch %v, want its way's half width, 3, the room, 5, on the floor", p)
		}
		a, b := geom.NewVec(p[0], p[1]), geom.NewVec(p[4], p[5])
		switch faces := int(p[8]) & faceBits; {
		case faces&wallEnd != 0 && b == geom.NewVec(30, 30) || faces&wallEnd != 0 &&
			b == geom.NewVec(60, 20) || faces&wallBegin != 0 && a == geom.NewVec(60, 20):
			walls++
		case faces&(wallBegin|wallEnd) != 0:
			t.Errorf("the stretch from %v to %v walled across, want it open", a, b)
		}
	}
	if walls != 2 {
		t.Errorf("%d dead ends walled across, want both", walls)
	}
	if len(s.told.landings) != 1 || s.told.landings[0] != geom.NewVec(60, 0) {
		t.Errorf("the landings %v, want the one at (60, 0)", s.told.landings)
	}
	// walked from the mouth, each stretch begins where the one before ends: its walls meet the
	// next's, its lamps counted on into it
	type ends struct{ begin, end [2]geom.Vec } // left, right
	wallsOf := func(p []float32) ends {
		pa, pb := geom.NewVec(p[0], p[1]), geom.NewVec(p[4], p[5])
		l := f32.Hypot(pb.X-pa.X, pb.Y-pa.Y)
		d := geom.NewVec((pb.X-pa.X)/l, (pb.Y-pa.Y)/l)
		n := geom.NewVec(-d.Y*p[3], d.X*p[3])
		var e ends
		for i, side := range [2]float32{1, -1} {
			e.begin[i] = geom.NewVec(pa.X+side*(n.X+d.X*p[11]), pa.Y+side*(n.Y+d.Y*p[11]))
			e.end[i] = geom.NewVec(pb.X-side*(-n.X+d.X*p[10]), pb.Y-side*(-n.Y+d.Y*p[10]))
		}
		return e
	}
	for k := 1; k < 4; k++ {
		q, p := stretches[k-1], stretches[k]
		if q[4] != p[0] || q[5] != p[1] {
			t.Fatalf("stretch %d begins at %v, the one before ends at %v", k, p[:2], q[4:6])
		}
		if f32.Abs(q[9]+f32.Hypot(q[4]-q[0], q[5]-q[1])-p[9]) > 1e-3 {
			t.Errorf("the lamps counted %v on into stretch %d, from %v", p[9], k, q[9])
		}
		for i := range 2 {
			w, v := wallsOf(q).end[i], wallsOf(p).begin[i]
			if f32.Hypot(w.X-v.X, w.Y-v.Y) > 1e-3 {
				t.Errorf("a wall of stretch %d ends at %v, the next begins at %v", k-1, w, v)
			}
		}
	}
	if stretches[1][10] == 0 || stretches[2][10] == 0 {
		t.Errorf("the stretches into the turns at (20, 0) and (30, 10) cut %v and %v, want "+
			"mitred", stretches[1][10], stretches[2][10])
	}
}
