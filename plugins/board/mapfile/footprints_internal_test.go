package mapfile

import (
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

// everyPair is Footprints as it was, each entrance tried against every outline
func everyPair(features []Feature) []Footprint {
	var out []Footprint
	for _, f := range features {
		if f.Kind() != Building {
			continue
		}
		if b, ok := footprintOf(f); ok {
			out = append(out, b)
		}
	}
	for _, f := range features {
		if f.Kind() != Entrance || len(f.Path) == 0 {
			continue
		}
		best, near, at := -1, entranceNear, geom.Vec{}
		for i := range out {
			if out[i].Wide > 0 {
				continue
			}
			if p, d := out[i].nearest(f.Path[0]); d <= near {
				best, near, at = i, d, p
			}
		}
		if best < 0 {
			continue
		}
		wide := doorWide
		if v, err := strconv.ParseFloat(f.Tags["width"], 32); err == nil && v > 0 {
			wide = float32(v)
		}
		out[best].door(at, wide)
	}
	return out
}

// a town of turned rectangles, many across the index's squares and some sharing a wall, each
// with entrances on its outline, by it and off it
func town(seed uint64) []Feature {
	r := rand.New(rand.NewPCG(seed, 1))
	var out []Feature
	var last []geom.Vec
	for i := range 3000 {
		mid := geom.NewVec(r.Float32()*1000, r.Float32()*1000)
		if i%7 == 0 && last != nil {
			// at the last one's corner, a wall shared
			mid = last[1]
		}
		l, w := 4+r.Float32()*56, 4+r.Float32()*20
		turn := r.Float64() * math.Pi
		if i%3 == 0 {
			turn = 0
		}
		u := geom.NewVec(float32(math.Cos(turn))*l/2, float32(math.Sin(turn))*l/2)
		v := geom.NewVec(-float32(math.Sin(turn))*w/2, float32(math.Cos(turn))*w/2)
		ring := []geom.Vec{mid.Sub(u).Sub(v), mid.Add(u).Sub(v), mid.Add(u).Add(v),
			mid.Sub(u).Add(v)}
		out = append(out, Feature{ID: "b" + strconv.Itoa(i), Shape: Area, Path: ring,
			Tags: map[string]string{"building": "yes"}})
		last = ring
		for range r.IntN(3) {
			k := r.IntN(4)
			t := r.Float32()
			d := ring[(k+1)%4].Sub(ring[k])
			on := ring[k].Add(geom.NewVec(d.X*t, d.Y*t))
			off := geom.NewVec((r.Float32()-0.5)*1.4, (r.Float32()-0.5)*1.4)
			tags := map[string]string{"entrance": "yes"}
			if r.IntN(4) == 0 {
				tags["width"] = "0.9"
			}
			out = append(out, Feature{ID: "e" + strconv.Itoa(i), Shape: Point,
				Path: []geom.Vec{on.Add(off)}, Tags: tags})
		}
	}
	return out
}

func TestFootprints_TheVeryFootprintsAsEveryEntranceTriedAgainstEveryOutline(t *testing.T) {
	file, err := Load(os.DirFS("../../../examples/board/streets/level"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	streets, err := file.Within(
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(file.Width, file.Height)), 0)
	if err != nil {
		t.Fatal(err)
	}
	for name, features := range map[string][]Feature{
		"streets": streets,
		"town 1":  town(1),
		"town 2":  town(2),
	} {
		want, got := everyPair(features), Footprints(features)
		doors := 0
		for _, b := range want {
			if b.Wide > 0 {
				doors++
			}
		}
		if doors == 0 {
			t.Errorf("%s: no door to compare", name)
		}
		if !slices.EqualFunc(got, want, alike) {
			t.Errorf("%s: %d footprints, %d of them other than every pair's", name, len(got),
				differing(got, want))
		}
	}
}

func differing(a, b []Footprint) int {
	n := max(len(a), len(b)) - min(len(a), len(b))
	for i := range min(len(a), len(b)) {
		if !alike(a[i], b[i]) {
			n++
		}
	}
	return n
}

func alike(a, b Footprint) bool { return reflect.DeepEqual(a, b) }
