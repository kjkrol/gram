package site

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// TestAStationOfTheViewsOwnStandsAsFarAsTheDrawingNeedsIt lays lines' stations as a road's
// are: of the view's own between two of the game's, those of a straight road on level ground
// stand at no tolerance but the finest, those on a bend the game's stations cut short and
// those over a bump of the ground at Detail; a line's ends and the game's stand as laid.
func TestAStationOfTheViewsOwnStandsAsFarAsTheDrawingNeedsIt(t *testing.T) {
	const detail = 0.25
	line := func(path []geom.Vec, within float32, height func(geom.Vec) float32) plane.Line {
		return plane.Line{Path: path, Spacing: spacing, Fine: fineApart, Within: within,
			Smooth: smooth, Reach: 7, Height: height, Keep: 1, Detail: detail}
	}
	straight := []geom.Vec{geom.NewVec(100, 100), geom.NewVec(300, 100)}
	var arc []geom.Vec
	for k := range 33 {
		a := math.Pi * float64(k) / 32
		arc = append(arc, geom.NewVec(float32(200+20*math.Cos(a)), float32(200+20*math.Sin(a))))
	}
	level := func(geom.Vec) float32 { return 3 }
	bump := func(at geom.Vec) float32 {
		d := float64(at.X - 200)
		return float32(3 + 2*math.Exp(-d*d/8))
	}
	for _, c := range []struct {
		name string
		l    plane.Line
		// whether a station of the view's own between two of the game's at a place must
		// stand at Detail, and whether it must not; nil, either
		must, mustNot func(at geom.Vec) bool
	}{
		{"straight and level", line(straight, strays, level), nil,
			func(geom.Vec) bool { return true }},
		{"a bend", line(arc, 0, level), nil, nil},
		{"a bump", line(straight, strays, bump),
			func(at geom.Vec) bool { return math.Abs(float64(at.X-200)) < 12 },
			func(at geom.Vec) bool { return math.Abs(float64(at.X-200)) > 24 }},
	} {
		sts := (&builder{}).stationsOf(c.l)
		standing := 0
		for i, st := range sts {
			p := st.p
			if !p.Drawn {
				if p.Keep != 1 {
					t.Errorf("%s: a station of the game's at %v stands to %g", c.name, p.At, p.Keep)
				}
				continue
			}
			if p.Keep > detail {
				t.Errorf("%s: a station of the view's own at %v stands to %g", c.name, p.At,
					p.Keep)
			}
			between := slices.ContainsFunc(sts[:i], func(s station) bool { return !s.p.Drawn }) &&
				slices.ContainsFunc(sts[i+1:], func(s station) bool { return !s.p.Drawn })
			switch {
			case !between && p.Keep != detail:
				t.Errorf("%s: the line's end's station at %v stands to %g", c.name, p.At, p.Keep)
			case !between:
			case p.Keep == detail:
				standing++
				if c.mustNot != nil && c.mustNot(p.At) {
					t.Errorf("%s: the station of the view's own at %v stands at %g", c.name, p.At,
						detail)
				}
			case c.must != nil && c.must(p.At):
				t.Errorf("%s: the station of the view's own at %v stands to %g", c.name, p.At,
					p.Keep)
			}
		}
		if c.mustNot == nil && standing == 0 {
			t.Errorf("%s: no station of the view's own stands at %g", c.name, detail)
		}
		t.Logf("%s: %d stations, %d of the view's own between the game's standing at %g", c.name,
			len(sts), standing, detail)
	}
}

// TestAStationOfTheViewsOwnHoldsAnEdgeTheGamesDoNot keeps a station of the view's own the
// drawing could leave out where a place of its rows would fall to another cell's point: a
// junction's middle beside a road's end, nothing near at all; elsewhere it is left out still.
func TestAStationOfTheViewsOwnHoldsAnEdgeTheGamesDoNot(t *testing.T) {
	const detail = 0.25
	point := func(x, y float32, group plane.Group, k Kind, station int32) Point {
		p := Point{Point: plane.Point{At: geom.NewVec(x, y), Keep: 1, Group: group}, Kind: k,
			station: station}
		if station > 0 {
			p.Drawn, p.Keep = true, 0.01
		}
		return p
	}
	b := &builder{cfg: Config{Keep: 1, Detail: detail}, board: &Board{Points: []Point{
		point(0, 0, 1, Lane, 0), point(12, 0, 1, Lane, 0), point(24, 0, 1, Lane, 0),
		// a junction's middle nearer the first station than the road's own points
		point(6, 1.5, 2, Middle, 0),
		point(6, 0, 1, Lane, 1), point(6, 3, 1, Lane, 1),
		point(18, 0, 1, Lane, 2), point(18, 3, 1, Lane, 2),
		point(90, 90, 1, Lane, 3),
	}}}
	b.holdEdges()
	for _, p := range b.board.Points {
		if p.station != 0 {
			t.Errorf("the point at %v keeps its station %d", p.At, p.station)
		}
		if !p.Drawn {
			continue
		}
		want := float32(detail)
		if p.At.X == 18 {
			want = 0.01
		}
		if p.Keep != want {
			t.Errorf("the station's point at %v stands to %g, not %g", p.At, p.Keep, want)
		}
	}
}
