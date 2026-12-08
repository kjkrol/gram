package mosaic

import (
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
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
	return flatStreamed(t, [][2]float64{{1400, 620}, {1390, 520}, {1385, 300}, {1370, 140}})
}

// flatStreamed is testdata/flat with a stream running along a line, the level's metres
func flatStreamed(t *testing.T, line [][2]float64) fs.FS {
	t.Helper()
	return streamedOver(t, os.DirFS("testdata/flat"), line)
}

// streamedOver is a level like testdata/flat with a stream running along a line, the level's
// metres
func streamedOver(t *testing.T, dir fs.FS, line [][2]float64) fs.FS {
	t.Helper()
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
	for _, at := range line {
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
					// a wall's face, upright, covers nothing
					if tr.kind != Stream && tr.kind != stone || tr.at[0] == tr.at[1] ||
						tr.at[1] == tr.at[2] || tr.at[0] == tr.at[2] {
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

// TestARunningWatersWayUpTellsTheWayItRuns bakes testdata/flat with a stream winding south over
// its level ground: every corner of the stream's water within its bed, in every mesh, tells in
// its way up the way the line runs nearest it, within 3 degrees once kept in a vertex's bytes;
// one past its corridor, where its last cell reaches, keeps its own.
func TestARunningWatersWayUpTellsTheWayItRuns(t *testing.T) {
	var line [][2]float64
	for y := 700.0; y <= 1700; y += 2 {
		line = append(line, [2]float64{300 + 30*math.Sin((y-700)/300*2*math.Pi), y})
	}
	read := bakedFlatOf(t, flatStreamed(t, line), Baking{Water: Water{Stone: 2}})
	// the way the line runs nearest a place, and how far off it the place lies
	wayAt := func(at geom.Vec) (float64, float64, float64) {
		best, bx, by := math.Inf(1), 0.0, 0.0
		for k := 1; k < len(line); k++ {
			a, b := line[k-1], line[k]
			dx, dy := b[0]-a[0], b[1]-a[1]
			l := dx*dx + dy*dy
			f := min(max(((float64(at.X)-a[0])*dx+(float64(at.Y)-a[1])*dy)/l, 0), 1)
			if d := math.Hypot(a[0]+f*dx-float64(at.X), a[1]+f*dy-float64(at.Y)); d < best {
				best, bx, by = d, dx/math.Sqrt(l), dy/math.Sqrt(l)
			}
		}
		return bx, by, best
	}
	corners, worst := 0, 0.0
	for row := range 4 {
		for col := range 4 {
			g, err := read.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for _, ms := range keptTriangles(t, g) {
				for _, tr := range ms {
					if tr.kind != Stream {
						continue
					}
					for v, up := range tr.up {
						level := math.Hypot(float64(up[0]), float64(up[1]))
						wx, wy, off := wayAt(tr.at[v])
						if level < 0.2 && off > float64(DefaultWater.Bed+bedClear) {
							continue
						}
						if level < 0.2 {
							t.Fatalf("a corner of the stream at %v, %.1f m off its line, tells "+
								"the way up %v, no way", tr.at[v], off, up)
						}
						turn := math.Acos(min((float64(up[0])*wx+float64(up[1])*wy)/level, 1))
						worst = max(worst, turn*180/math.Pi)
						corners++
					}
				}
			}
		}
	}
	if corners == 0 {
		t.Fatal("no corner of the stream's water is kept")
	}
	t.Logf("%d corners of the stream's water, the worst %.2f degrees off its line's way", corners,
		worst)
	if worst > 3 {
		t.Errorf("a corner of the stream's %d tells a way %.1f degrees off its line's", corners,
			worst)
	}
}

// TestAStreamsBedIsAStepOfItsOwn bakes testdata/flat with a stream running across its hill's
// flank, its bed cut into the slope: the crown of its walls lies at the ground's height, or a
// bank's over the bed, between its stations as at them, its walls' faces are stone and its water
// lies level across its way.
func TestAStreamsBedIsAStepOfItsOwn(t *testing.T) {
	line := [][2]float64{{1250, 690}, {1400, 700}, {1560, 690}}
	fsys := flatStreamed(t, line)
	read := bakedFlatOf(t, fsys, Baking{Water: Water{Stone: 2}})
	m, err := Load(fsys, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m = m.filled()
	var all []keptTriangle
	for row := range 4 {
		for col := range 4 {
			g, err := read.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for i, ms := range keptTriangles(t, g) {
				if g.Meshes[i].Finest <= 3 {
					all = append(all, ms...)
				}
			}
		}
	}
	var path []geom.Vec
	for _, p := range line {
		path = append(path, geom.NewVec(float32(p[0]), float32(p[1])))
	}
	l := bedOf(m, stream("way/1", path...), DefaultWater, float32(math.Inf(1)))
	cut, worst := float32(0), float32(0)
	var at geom.Vec
	for k, s := range l.samples {
		cut = max(cut, s.ground-s.bed)
		if k < 5 || k >= len(l.samples)-5 {
			continue
		}
		for _, side := range [...]float32{1, -1} {
			p := geom.NewVec(s.at.X+s.across.X*side*s.reach(), s.at.Y+s.across.Y*side*s.reach())
			want := min(max(m.Ground(p), s.bed), s.bed+DefaultWater.Bank)
			if h, ok := heightIn(all, p); ok && want-h > worst {
				worst, at = want-h, p
			}
		}
	}
	if cut < 3 {
		t.Fatalf("the bed is cut %.1f m into the slope at the most, want a deep one", cut)
	}
	if worst > 0.5 {
		t.Errorf("the walls' crown lies %.2f m under the ground at %v", worst, at)
	}
	stone := surfaceOf(CoverCell + 2 - 1)
	faces, green := 0, 0
	for _, tr := range all {
		if tr.at[0] != tr.at[1] && tr.at[1] != tr.at[2] && tr.at[0] != tr.at[2] {
			continue
		}
		c := geom.NewVec((tr.at[0].X+tr.at[1].X+tr.at[2].X)/3,
			(tr.at[0].Y+tr.at[1].Y+tr.at[2].Y)/3)
		if apart(c, path[0], path[1]) < 5 || apart(c, path[1], path[2]) < 5 {
			faces++
			if tr.kind != stone {
				green++
			}
		}
	}
	if faces == 0 || green > 0 {
		t.Errorf("%d of the bed's %d faces are not stone", green, faces)
	}
	var area, across float64
	for _, tr := range all {
		if tr.kind != Stream || tr.at[0] == tr.at[1] || tr.at[1] == tr.at[2] ||
			tr.at[0] == tr.at[2] {
			continue
		}
		ax, ay := float64(tr.at[1].X-tr.at[0].X), float64(tr.at[1].Y-tr.at[0].Y)
		az := float64(tr.z[1] - tr.z[0])
		bx, by := float64(tr.at[2].X-tr.at[0].X), float64(tr.at[2].Y-tr.at[0].Y)
		bz := float64(tr.z[2] - tr.z[0])
		ny, nz := az*bx-ax*bz, ax*by-ay*bx
		if nz == 0 {
			continue
		}
		// the way across the stream there is the line's, which runs about along x
		a := math.Abs(nz) / 2
		area += a
		if math.Abs(ny/nz) > 0.05 {
			across += a
		}
	}
	if area == 0 || across > 0.05*area {
		t.Errorf("%.0f of the water's %.0f m² falls across its way by more than 5 in 100",
			across, area)
	}
}

// TestAStreamBendingAtItsStationsKeepsItsWaterWhole bakes testdata/flat with a stream bending
// 17° every 20 m across its hill's flank: its water covers its line all along, the rows holding
// its edges on a bend's inner side never reaching it.
func TestAStreamBendingAtItsStationsKeepsItsWaterWhole(t *testing.T) {
	var line [][2]float64
	for i := range 16 {
		line = append(line, [2]float64{1250 + 20*float64(i), 690 + 1.5*float64(1-2*(i%2))})
	}
	read := bakedFlatOf(t, flatStreamed(t, line), Baking{Water: Water{Stone: 2}})
	var near []keptTriangle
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
					if c := tr.at[0]; c.X > 1240 && c.X < 1560 && c.Y > 670 && c.Y < 710 {
						near = append(near, tr)
					}
				}
			}
		}
	}
	dry := 0
	var first geom.Vec
	for i := 1; i < len(line); i++ {
		a := geom.NewVec(float32(line[i-1][0]), float32(line[i-1][1]))
		b := geom.NewVec(float32(line[i][0]), float32(line[i][1]))
		for s := range 20 {
			f := float32(s) / 20
			p := geom.NewVec(a.X+(b.X-a.X)*f, a.Y+(b.Y-a.Y)*f)
			if p.X < 1260 || p.X > 1540 {
				continue
			}
			if k, ok := kindIn(near, p); !ok || k != Stream {
				if dry == 0 {
					first = p
				}
				dry++
			}
		}
	}
	if dry > 0 {
		t.Errorf("%d places of the stream's line a metre apart lie off its water, the first %v",
			dry, first)
	}
}

// TestAStreamsWallsAreBanksWhereNoRoadHoldsThem bakes testdata/flat with a stream running
// across its hill's flank, cut deep into it: a step across its bed stands no taller than a bank's
// height as a rule and never twice that, and past its crown the land rises through its corridor
// to the ground with no pit.
func TestAStreamsWallsAreBanksWhereNoRoadHoldsThem(t *testing.T) {
	line := [][2]float64{{1250, 690}, {1400, 700}, {1560, 690}}
	fsys := flatStreamed(t, line)
	read := bakedFlatOf(t, fsys, Baking{Water: Water{Stone: 2}})
	m, err := Load(fsys, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m = m.filled()
	var all []keptTriangle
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
					if c := tr.at[0]; c.X > 1200 && c.X < 1610 && c.Y > 640 && c.Y < 750 {
						all = append(all, tr)
					}
				}
			}
		}
	}
	var path []geom.Vec
	for _, p := range line {
		path = append(path, geom.NewVec(float32(p[0]), float32(p[1])))
	}
	l := bedOf(m, stream("way/1", path...), DefaultWater, float32(math.Inf(1)))
	var steps []float32
	pit, cut := float32(0), float32(0)
	var pitAt geom.Vec
	for k, s := range l.samples {
		if k < 10 || k >= len(l.samples)-10 || k%3 != 0 {
			continue
		}
		cut = max(cut, s.ground-s.bed)
		crown := s.bed + DefaultWater.Bank
		for _, side := range [...]float32{1, -1} {
			prev, tallest := float32(math.NaN()), float32(0)
			for o := float32(0); o <= s.clear(); o += 0.1 {
				p := geom.NewVec(s.at.X+s.across.X*side*o, s.at.Y+s.across.Y*side*o)
				h, ok := heightIn(all, p)
				if !ok {
					continue
				}
				if d := f32.Abs(h - prev); d > tallest {
					tallest = d
				}
				prev = h
				if o > s.reach()+0.5 && min(crown, m.Ground(p))-h > pit {
					pit, pitAt = min(crown, m.Ground(p))-h, p
				}
			}
			steps = append(steps, tallest)
		}
	}
	if cut < 3 {
		t.Fatalf("the bed is cut %.1f m into the slope at the most, want a deep one", cut)
	}
	slices.Sort(steps)
	if mid, most := steps[len(steps)/2], steps[len(steps)-1]; mid > DefaultWater.Bank+0.1 ||
		most > 2*DefaultWater.Bank {
		t.Errorf("the tallest steps across the bed's sides are %.2f m in the middle and %.2f m "+
			"at the most, want a bank's %.1f m", mid, most, DefaultWater.Bank)
	}
	if pit > 1 {
		t.Errorf("the land past the crown lies %.2f m under it at %v", pit, pitAt)
	}
}

// TestAStreamsBedGoesOnToTheSea bakes testdata/flat with a coastline round its hill and a stream
// running north across its road into the sea: past the road its water reaches the coastline, no
// land standing across it there.
func TestAStreamsBedGoesOnToTheSea(t *testing.T) {
	line := [][2]float64{{1400, 620}, {1390, 520}, {1385, 300}, {1370, 140}}
	read := bakedFlatOf(t, streamedOver(t, coastedFlat(t), line), Baking{Water: Water{Stone: 2}})
	var near []keptTriangle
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
					if c := tr.at[0]; c.X > 1340 && c.X < 1420 && c.Y > 120 && c.Y < 340 {
						near = append(near, tr)
					}
				}
			}
		}
	}
	// the stream's last leg, from the road's north to where it meets the circle's coastline
	a, b := geom.NewVec(1385, 300), geom.NewVec(1370, 140)
	along := func(f float32) geom.Vec { return geom.NewVec(a.X+(b.X-a.X)*f, a.Y+(b.Y-a.Y)*f) }
	shore := float32(0)
	for f := float32(0); f <= 1; f += 0.0005 {
		if d := along(f).Sub(geom.NewVec(1408, 640)); d.X*d.X+d.Y*d.Y > 480*480 {
			shore = f
			break
		}
	}
	long := f32.Hypot(b.X-a.X, b.Y-a.Y)
	last, water := float32(-1), float32(0)
	for f := float32(0); f < shore; f += 0.25 / long {
		if k, ok := kindIn(near, along(f)); ok && k == Stream {
			last = f
			water, _ = heightIn(near, along(f))
		}
	}
	if last < 0 || (shore-last)*long > 2.5 {
		t.Fatalf("the stream's water ends %.1f m short of the coastline", (shore-last)*long)
	}
	for f := last; f < shore; f += 0.1 / long {
		if h, ok := heightIn(near, along(f)); ok && h > water+0.3 {
			t.Errorf("land %.2f m over the water stands across it at %v, %.1f m short of the "+
				"coastline", h-water, along(f), (shore-f)*long)
			break
		}
	}
}

// TestAStreamsBedEndsAtTheCoastlineBesideAGamesPointAtSea bakes testdata/flat with its hill's
// coastline drawn 0.6 m inside a game's point on its southern flank and a stream running down the
// flank into the sea a metre and a half beside the point, within the bed's reach of its end: none
// of its bed is drawn past the coastline round the mouth, and its water still meets the sea.
func TestAStreamsBedEndsAtTheCoastlineBesideAGamesPointAtSea(t *testing.T) {
	flat, err := Load(os.DirFS("testdata/flat"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	flat = flat.filled()
	centre := geom.NewVec(1408, 640)
	games := func(m Map) []geom.Vec {
		var at []geom.Vec
		g := newGround(m, 2048, 2048)
		for i := range g.parts {
			for _, p := range plane.Relief(g.parts[i].box, m.Apart, m.Seed, m.choosing(),
				m.Rungs) {
				if p.Keep >= within {
					at = append(at, p.At)
				}
			}
		}
		return at
	}
	var post geom.Vec
	for _, at := range games(flat) {
		if d := at.Sub(centre); d.Y > 300 && f32.Hypot(d.X, d.Y) < 420 {
			post = at
			break
		}
	}
	d := post.Sub(centre)
	r, angle := f32.Hypot(d.X, d.Y), math.Atan2(float64(d.Y), float64(d.X))
	var ring []geom.Vec
	for k := range 96 {
		a := angle + 2*math.Pi*float64(k)/96
		ring = append(ring, geom.NewVec(centre.X+(r-0.6)*float32(math.Cos(a)),
			centre.Y+(r-0.6)*float32(math.Sin(a))))
	}
	coasted := coastedFlatBy(t, ring)
	m, err := Load(coasted, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m = m.filled()
	c := m.coast
	if !slices.Contains(games(m), post) || c.land(post) || !c.near(post, 0.9) {
		t.Fatalf("the game's point %v lies no longer just out at sea", post)
	}
	// the line straight down the flank a metre and a half beside the point, a metre past the
	// coastline
	turn := angle + 1.5/float64(r)
	way := geom.NewVec(float32(math.Cos(turn)), float32(math.Sin(turn)))
	along := func(d float32) geom.Vec { return geom.NewVec(centre.X+way.X*d, centre.Y+way.Y*d) }
	shore := r - 10
	for c.land(along(shore)) {
		shore += 0.01
	}
	line := [][2]float64{{float64(along(shore - 80).X), float64(along(shore - 80).Y)},
		{float64(along(shore + 1).X), float64(along(shore + 1).Y)}}
	read := bakedFlatOf(t, streamedOver(t, coasted, line), Baking{Water: Water{Stone: 2}})
	mouth := along(shore)
	var near []keptTriangle
	past := map[Kind]float32{}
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
					if d := tr.at[0].Sub(mouth); d.X*d.X+d.Y*d.Y < 120*120 {
						near = append(near, tr)
					}
					// the standard scale's mesh alone, each triangle in its own square
					a, b, e := tr.at[0], tr.at[1], tr.at[2]
					mid := geom.NewVec((a.X+b.X+e.X)/3, (a.Y+b.Y+e.Y)/3)
					if g.Meshes[i].Finest > 2 || g.Meshes[i].Coarsest < 2 ||
						!inSquare(mid, g.Meshes[i].Square) || c.land(mid) || c.near(mid, 1) {
						continue
					}
					// the bed's water and its floor, the second cover
					if d := mid.Sub(mouth); d.X*d.X+d.Y*d.Y < 40*40 &&
						(tr.kind == Stream || tr.kind >= Kinds) {
						past[tr.kind] += f32.Abs((b.X-a.X)*(e.Y-a.Y)-(e.X-a.X)*(b.Y-a.Y)) / 2
					}
				}
			}
		}
	}
	if len(past) > 0 {
		t.Errorf("past the coastline round the mouth at %v, the game's point at %v, the bed is "+
			"drawn over m² by kind %v", mouth, post, past)
	}
	last := float32(-1)
	for d := shore - 20; d < shore; d += 0.25 {
		if k, ok := kindIn(near, along(d)); ok && k == Stream {
			last = d
		}
	}
	if last < 0 || shore-last > 2.5 {
		t.Errorf("the stream's water ends %.1f m short of the coastline", shore-last)
	}
}

// TestAStreamsBankIsDrawnAsItsGroundBesideARoadsVerge bakes testdata/flat with a stream running
// 44 m beside its road, its corridor reaching into the road's verge but not to its strips: no
// cell of a point past the stream's walls draws the board's kind over the ground's own in its
// corridor.
func TestAStreamsBankIsDrawnAsItsGroundBesideARoadsVerge(t *testing.T) {
	road := func(x float64) float64 { return 438 - (x-1000)*90/1008 }
	line := [][2]float64{{1250, road(1250) + 44}, {1560, road(1560) + 44}}
	read := bakedFlatOf(t, flatStreamed(t, line), Baking{Water: Water{Stone: 2}})
	a := geom.NewVec(float32(line[0][0]), float32(line[0][1]))
	b := geom.NewVec(float32(line[1][0]), float32(line[1][1]))
	s := bedSample{water: DefaultWater.Stream / 2, wall: DefaultWater.Bed / 2}
	var own [][]geom.Vec
	for row := range 4 {
		for col := range 4 {
			cs, err := read.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cs {
				if c.Kind != GroundCell && c.Kind < CoverCell {
					continue
				}
				for _, r := range c.Rings {
					var ring []geom.Vec
					for _, corner := range r {
						ring = append(ring, corner.At)
					}
					own = append(own, ring)
				}
			}
		}
	}
	wrong := float32(0)
	for row := range 4 {
		for col := range 4 {
			g, err := read.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for i, ms := range keptTriangles(t, g) {
				mesh := &g.Meshes[i]
				if mesh.Finest > 2 || mesh.Coarsest < 2 {
					continue
				}
				for _, tr := range ms {
					u, v, w := tr.at[0], tr.at[1], tr.at[2]
					mid := geom.NewVec((u.X+v.X+w.X)/3, (u.Y+v.Y+w.Y)/3)
					off := apart(mid, a, b)
					if tr.kind == Ground || tr.kind >= Sea || !inSquare(mid, mesh.Square) ||
						mid.X < a.X+20 || mid.X > b.X-20 || off < s.reach()+0.5 ||
						off > s.clear() || apart(tr.point, a, b) < s.reach()+0.5 ||
						!inRings(own, mid) {
						continue
					}
					wrong += f32.Abs((v.X-u.X)*(w.Y-u.Y)-(w.X-u.X)*(v.Y-u.Y)) / 2
				}
			}
		}
	}
	if wrong > 1 {
		t.Errorf("%.1f m² of the ground's own in the stream's corridor is drawn as the board's",
			wrong)
	}
}

// A bed's points stand 3 m from the strip, the road's stations 12 m apart elsewhere: without
// the road's own stations standing beside the stream, each took a tooth of the pavement.
func TestARoadsStripsKeepTheirEdgesBesideAStreamsBed(t *testing.T) {
	road := func(x float64) float64 { return 438 - (x-1000)*90/1008 }
	for _, d := range []float64{11, 13} {
		line := [][2]float64{{1250, road(1250) + d}, {1560, road(1560) + d}}
		read := bakedFlatOf(t, flatStreamed(t, line), Baking{Water: Water{Stone: 2}})
		var pavements [][]geom.Vec
		for row := range 4 {
			for col := range 4 {
				cs, err := read.CellsOf(col, row, site.Rules)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range cs {
					if c.Kind != uint8(site.Pavement) {
						continue
					}
					for _, r := range c.Rings {
						var ring []geom.Vec
						for _, corner := range r {
							ring = append(ring, corner.At)
						}
						pavements = append(pavements, ring)
					}
				}
			}
		}
		var wrong, whole float32
		for row := range 4 {
			for col := range 4 {
				g, err := read.GroundOf(0, col, row)
				if err != nil {
					t.Fatal(err)
				}
				for i, ms := range keptTriangles(t, g) {
					mesh := &g.Meshes[i]
					if mesh.Finest > 2 || mesh.Coarsest < 2 {
						continue
					}
					for _, tr := range ms {
						u, v, w := tr.at[0], tr.at[1], tr.at[2]
						mid := geom.NewVec((u.X+v.X+w.X)/3, (u.Y+v.Y+w.Y)/3)
						if !inSquare(mid, mesh.Square) || mid.X < 1270 || mid.X > 1540 ||
							!inRings(pavements, mid) {
							continue
						}
						area := f32.Abs((v.X-u.X)*(w.Y-u.Y)-(w.X-u.X)*(v.Y-u.Y)) / 2
						whole += area
						if tr.kind != Pavement {
							wrong += area
						}
					}
				}
			}
		}
		t.Logf("a stream %g m off the road: %.1f of %.1f m² of the pavements drawn as another's",
			d, wrong, whole)
		if whole < 1000 || wrong > 0.01*whole {
			t.Errorf("a stream %g m off the road: %.1f of %.1f m² of the pavements drawn as "+
				"another's", d, wrong, whole)
		}
	}
}
