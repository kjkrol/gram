package mosaic

import (
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// TestABedNeverRisesDownstreamButWhereItWouldPassItsCut lays a stream's bed along a line over a
// ground falling 1 in 200 with a bump of 2 m and one of 10 m on it: over the low bump the bed
// lies level, cut into it; over the high one it follows the ground at the cut's limit, and
// nowhere else does it rise.
func TestABedNeverRisesDownstreamButWhereItWouldPassItsCut(t *testing.T) {
	bump := func(x, at, high float32) float32 {
		d := (x - at) / 20
		return high * float32(math.Exp(-float64(d*d)))
	}
	m := Map{Ground: func(p geom.Vec) float32 {
		return 100 - p.X/200 + bump(p.X, 300, 2) + bump(p.X, 700, 10)
	}}.filled()
	f := mapfile.Feature{ID: "way/1", Tags: map[string]string{"waterway": "stream"},
		Shape: mapfile.Line, Path: []geom.Vec{geom.NewVec(0, 50), geom.NewVec(1000, 50)}}
	l := bedOf(m, f, DefaultWater, float32(math.Inf(1)))
	followed := 0
	for k, s := range l.samples {
		if cut := s.ground - s.bed; cut < -1e-3 || cut > DefaultWater.Cut+1e-3 {
			t.Fatalf("at %v the bed lies %.2f m under the ground, want 0 to %.0f", s.at, cut,
				DefaultWater.Cut)
		}
		if s.follows {
			followed++
			if s.at.X < 600 || s.at.X > 800 {
				t.Errorf("at %v the bed follows the ground, want it only over the high bump", s.at)
			}
		}
		if k > 0 && s.bed > l.samples[k-1].bed+1e-4 && !s.follows {
			t.Fatalf("at %v the bed rises %.3f m, not following the ground", s.at,
				s.bed-l.samples[k-1].bed)
		}
		if math.Abs(float64(s.at.X-300)) < 2 && s.ground-s.bed < 1.5 {
			t.Errorf("over the low bump the bed is cut %.2f m, want it lying level through it",
				s.ground-s.bed)
		}
	}
	if followed == 0 {
		t.Error("the bed nowhere follows the ground over the high bump")
	}
	for k := 1; k < len(l.stations); k++ {
		a, b := l.samples[l.stations[k-1]].at, l.samples[l.stations[k]].at
		most := l.samples[l.stations[k-1]].apartMost()
		if d := b.Sub(a); math.Hypot(float64(d.X), float64(d.Y)) > float64(most)+1e-3 {
			t.Errorf("stations %v and %v stand farther apart than %g m", a, b, most)
		}
	}
}

// streamedFlat is testdata/flat with a stream running north from its hill's flank across its
// road and on beyond it
func streamedFlat(t *testing.T) fs.FS {
	t.Helper()
	dir := os.DirFS("testdata/flat")
	raw, err := fs.ReadFile(dir, "features.geojson")
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	// north is up in the file
	var coords [][2]float64
	for _, at := range [][2]float64{{1400, 620}, {1390, 520}, {1385, 300}, {1370, 140}} {
		coords = append(coords, [2]float64{at[0], 2048 - at[1]})
	}
	c["features"] = append(c["features"].([]any), map[string]any{
		"type": "Feature", "id": "way/7", "properties": map[string]any{"waterway": "stream"},
		"geometry": map[string]any{"type": "LineString", "coordinates": coords},
	})
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over := fstest.MapFS{"features.geojson": {Data: out}}
	for _, name := range []string{"level.yaml", "heights.png"} {
		raw, err := fs.ReadFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		over[name] = &fstest.MapFile{Data: raw}
	}
	return over
}

// TestAStreamIsDrawnInItsBedBrokenWhereARoadCrossesIt bakes testdata/flat with a stream
// running north across its road, its bed's floor of the second cover: the stream's water and
// its floor are drawn on both sides of the road and nowhere the level without it draws the
// road's strips, the water lower than the ground beside it on the hill's flank, and the game's
// cells are those of the level without it.
func TestAStreamIsDrawnInItsBedBrokenWhereARoadCrossesIt(t *testing.T) {
	stone := Kinds + 1
	read := bakedFlatOf(t, streamedFlat(t), Baking{Water: Water{Stone: 2}})
	bare := bakedFlat(t, Baking{})
	for row := range 4 {
		for col := range 4 {
			cs, err := read.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			was, err := bare.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(cs) != len(was) {
				t.Fatalf("tile %d,%d keeps %d cells, %d without the stream", col, row, len(cs),
					len(was))
			}
			for i := range cs {
				if cs[i].Anchor != was[i].Anchor || cs[i].Kind != was[i].Kind {
					t.Fatalf("tile %d,%d's cell %d is at %v of kind %d, without the stream at "+
						"%v of %d", col, row, i, cs[i].Anchor, cs[i].Kind, was[i].Anchor,
						was[i].Kind)
				}
			}
		}
	}
	var ground []keptTriangle
	for row := range 4 {
		for col := range 4 {
			g, err := bare.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for i, ms := range keptTriangles(t, g) {
				if g.Meshes[i].Finest <= 3 {
					ground = append(ground, ms...)
				}
			}
		}
	}
	south, north, sunk, floor := 0, 0, 0, 0
	for row := range 4 {
		for col := range 4 {
			g, err := read.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for i, ms := range keptTriangles(t, g) {
				if g.Meshes[i].Finest > 3 {
					continue
				}
				for _, tr := range ms {
					if tr.kind != Stream && tr.kind != stone {
						continue
					}
					mid := geom.NewVec((tr.at[0].X+tr.at[1].X+tr.at[2].X)/3,
						(tr.at[0].Y+tr.at[1].Y+tr.at[2].Y)/3)
					if k, ok := kindIn(ground, mid); ok && k != Ground && k != Verge &&
						k != Roadside && k != Separator && k != Green {
						t.Fatalf("the stream's bed (surface %d) at %v over a road's %d drawn "+
							"there without it", tr.kind, mid, k)
					}
					if tr.kind == stone {
						floor++
						continue
					}
					if mid.Y > 450 {
						south++
					} else if mid.Y < 380 {
						north++
					}
					if z, ok := heightIn(ground, mid); ok && mid.Y > 500 && mid.Y < 600 &&
						tr.z[0] < z-1 {
						sunk++
					}
				}
			}
		}
	}
	if floor == 0 {
		t.Error("no triangle of the stream's bed's floor is drawn as its stone")
	}
	if south == 0 || north == 0 {
		t.Errorf("the stream's water drawn in %d triangles south of the road and %d north, "+
			"want it on both sides", south, north)
	}
	if sunk == 0 {
		t.Error("the stream's water on the hill's flank lies nowhere a metre under the ground " +
			"drawn there without it")
	}
}

// kindIn is the surface the triangles draw at a place, the first holding it
func kindIn(tris []keptTriangle, at geom.Vec) (Kind, bool) {
	for _, tr := range tris {
		if _, ok := heightIn([]keptTriangle{tr}, at); ok {
			return tr.kind, true
		}
	}
	return 0, false
}

// heightIn is the height of the triangles' surface at a place, the first holding it
func heightIn(tris []keptTriangle, at geom.Vec) (float32, bool) {
	for _, tr := range tris {
		a, b, c := tr.at[0], tr.at[1], tr.at[2]
		d := (b.X-a.X)*(c.Y-a.Y) - (c.X-a.X)*(b.Y-a.Y)
		if d == 0 {
			continue
		}
		u := ((at.X-a.X)*(c.Y-a.Y) - (c.X-a.X)*(at.Y-a.Y)) / d
		v := ((b.X-a.X)*(at.Y-a.Y) - (at.X-a.X)*(b.Y-a.Y)) / d
		if u >= 0 && v >= 0 && u+v <= 1 {
			return tr.z[0] + u*(tr.z[1]-tr.z[0]) + v*(tr.z[2]-tr.z[0]), true
		}
	}
	return 0, false
}
