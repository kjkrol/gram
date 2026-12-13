package site_test

import (
	"maps"
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// crossedBed is the bed of a road along y = 100 of a kind of the table's, laid as bands, with
// a crossing drawn across it at x = 300
func crossedBed(t *testing.T, highway string) *site.Bed {
	t.Helper()
	table := walked
	table.Sections = maps.Clone(walked.Sections)
	table.Sections["crossing"] = mapfile.Section{Lane: 4}
	table.Sections["avenue"] = mapfile.Section{Lanes: 2, Lane: 3, Walk: 2, Green: 2, Kerb: 0.12,
		Verge: 0.5}
	table.Banded = true
	n, err := roads.NewNetwork([]mapfile.Feature{
		line{highway, nil, []geom.Vec{geom.NewVec(100, 100), geom.NewVec(500, 100)}}.feature(),
		line{"footway", map[string]string{"footway": "crossing"},
			[]geom.Vec{geom.NewVec(300, 90), geom.NewVec(300, 110)}}.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	on := site.OnGround(n, sloping, nil)
	if len(on.Beds) != 1 || len(on.Beds[0].Zebras) != 1 {
		t.Fatalf("%d beds of a road with a crossing; the network crossed %+v", len(on.Beds),
			n.Crossed)
	}
	return &on.Beds[0]
}

func TestACrossingOnABedLowersWhatStandsPastItsKerbsBetweenItsLines(t *testing.T) {
	b := crossedBed(t, "residential")
	z := b.Zebras[0]
	from, to := b.Sections[z.From].At[0], b.Sections[z.To].At[0]
	if math.Abs(float64(from.X)-298) > 0.01 || math.Abs(float64(to.X)-302) > 0.01 {
		t.Fatalf("a crossing of 4 m at x 300 lies from %v to %v", from, to)
	}
	lift := func(i, j int) float32 {
		if ls := b.Sections[i].Lifts; j < len(ls) {
			return ls[j]
		}
		return b.Bands[j].Lift
	}
	for i := range b.Sections {
		x := float64(b.Sections[i].At[0].X)
		for j, band := range b.Bands {
			if band.Kind != site.Pavement {
				continue
			}
			switch got := lift(i, j); {
			case x >= 298-0.01 && x <= 302+0.01 && got > 0.02:
				t.Fatalf("the pavement stands %g m over the lanes on the crossing, at x %g", got,
					x)
			case (x <= 297+0.01 || x >= 303-0.01) && got != 0.12:
				t.Fatalf("the pavement stands %g m over the lanes a metre off the crossing, "+
					"at x %g", got, x)
			}
		}
	}
	if _, on := b.Zebra(z.From); on {
		t.Fatal("the piece of the bed before the crossing's first line lies on it")
	}
	if got, on := b.Zebra(z.To); !on || got != z {
		t.Fatalf("the piece of the bed up to the crossing's last line lies on %+v, %v", got, on)
	}
}

func TestWhatStandsBetweenAKerbAndItsPavementIsWalkedAcrossOnACrossing(t *testing.T) {
	b := crossedBed(t, "avenue")
	z := b.Zebras[0]
	// from the right: a verge, the pavement, the green, two lanes, and the same back
	want := map[site.Kind][]bool{site.Verge: {false, false}, site.Pavement: {false, false},
		site.Green: {true, true}, site.Lane: {false, false}}
	seen := map[site.Kind]int{}
	for j, band := range b.Bands {
		w, ok := want[band.Kind]
		if !ok {
			t.Fatalf("a band of %v across an avenue", band.Kind)
		}
		if got := b.Walked(z.To, j); got != w[seen[band.Kind]] {
			t.Fatalf("the band %d, of %v, walked across on the crossing: %v", j, band.Kind, got)
		}
		if b.Walked(z.From, j) {
			t.Fatalf("the band %d walked across before the crossing", j)
		}
		seen[band.Kind]++
	}
	if seen[site.Green] != 2 {
		t.Fatalf("%d strips of green across an avenue: %+v", seen[site.Green], b.Bands)
	}
}
