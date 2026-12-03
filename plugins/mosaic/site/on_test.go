package site_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// a ground rising a metre in ten to the east and one in twenty to the south
func sloping(at geom.Vec) float32 { return 0.1*at.X + 0.05*at.Y }

func networkOf(t *testing.T, lines ...line) *roads.Network {
	t.Helper()
	var fs []mapfile.Feature
	for _, l := range lines {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestARoadOnTheGroundIsABedLevelAcrossAtTheGroundsHeightAlongItsLine(t *testing.T) {
	n := networkOf(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Beds) != 1 || len(on.Hubs) != 0 {
		t.Fatalf("%d beds and %d hubs of one road", len(on.Beds), len(on.Hubs))
	}
	b := on.Beds[0]
	if b.Capped != [2]bool{true, true} || b.Banked != [2]bool{true, true} {
		t.Fatalf("a road ending loose at both ends: capped %v, banked %v", b.Capped, b.Banked)
	}
	// the verge, the pavement and the lanes either side of the line: 1.5, 2 and 3 m
	edges := []float32{-6.5, -5, -3, 0, 3, 5, 6.5}
	if len(b.Bands) != len(edges)-1 {
		t.Fatalf("%d bands across", len(b.Bands))
	}
	if len(b.Sections) < 400/8 {
		t.Fatalf("%d sections along 400 m", len(b.Sections))
	}
	for _, s := range b.Sections {
		for j, at := range s.At {
			if math.Abs(float64(at.X-s.At[0].X)) > 0.005 ||
				math.Abs(float64(at.Y-100-edges[j])) > 0.005 {
				t.Fatalf("edge %d of the section at %v stands at %v", j, s.At[0], at)
			}
		}
		if want := sloping(s.At[3]); math.Abs(float64(s.Height-want)) > 0.01 {
			t.Fatalf("the section at %v stands %g high, the ground on its line %g", s.At[3],
				s.Height, want)
		}
	}
}

func TestAJunctionOnTheGroundMeetsItsArmsBedsWithNoStep(t *testing.T) {
	mid := geom.NewVec(300, 300)
	n := networkOf(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(100, 300), mid}},
		line{"residential", nil, []geom.Vec{mid, geom.NewVec(500, 300)}},
		line{"tertiary", nil, []geom.Vec{mid, geom.NewVec(300, 500)}})
	on := site.OnGround(n, sloping, nil)
	if len(on.Hubs) != 1 {
		t.Fatalf("%d hubs of one junction", len(on.Hubs))
	}
	h := &on.Hubs[0]
	near := func(p geom.Vec) float64 {
		best := math.Inf(1)
		for _, q := range h.Outline {
			best = math.Min(best, math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)))
		}
		return best
	}
	arms, corners := 0, 0
	for _, b := range on.Beds {
		last := len(b.Sections[0].At) - 1
		if b.Junction >= 0 {
			corners++
			if b.Banked != [2]bool{true, false} || b.Kerbs[1] <= 0 {
				t.Fatalf("a corner's bed banked %v, its kerb %g", b.Banked, b.Kerbs[1])
			}
			for _, s := range b.Sections {
				if !slices.Contains(h.Outline, s.At[last]) {
					t.Fatalf(
						"a corner's kerb at %v is no corner of the junction's outline",
						s.At[last],
					)
				}
				if got := h.Height(s.At[last]); got != s.Height {
					t.Fatalf("a corner's bed at %v stands %g high, the junction's ground %g",
						s.At[last], s.Height, got)
				}
			}
			continue
		}
		// the end at the junction is the one nearer its middle
		end := b.Sections[0]
		if d := b.Sections[len(b.Sections)-1]; near(d.At[last/2]) < near(end.At[last/2]) {
			end = d
		}
		arms++
		if b.Capped == [2]bool{false, false} {
			t.Fatalf("a bed with one end at a junction capped at neither: %v", b.Capped)
		}
		// its kerbs stand on the outline's corners, and the junction's ground along its end
		// line at its own height
		kerbs := 0
		for _, at := range end.At {
			if near(at) < 0.02 {
				kerbs++
			}
			if got := h.Height(at); near(at) < 0.02 && math.Abs(float64(got-end.Height)) > 1e-3 {
				t.Fatalf("an arm ends %g high at %v, the junction's ground there %g", end.Height,
					at, got)
			}
		}
		if kerbs != 2 {
			t.Fatalf("%d of an arm's edges stand on the junction's outline, its two kerbs wanted",
				kerbs)
		}
	}
	if arms != 3 || corners != 3 {
		t.Fatalf("%d arms' beds and %d corners' of a junction of three arms", arms, corners)
	}
}
