package mosaic

import (
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// coastedFlat is testdata/flat with a coastline round its hill, a circle 480 m across its
// middle at (1408, 640): the land within it, the sea round
func coastedFlat(t *testing.T) fs.FS {
	t.Helper()
	return coastedFlatBy(t, circleCoast())
}

// circleCoast is a circle's outline 480 m across round (1408, 640), the hill of testdata/flat
func circleCoast() []geom.Vec {
	var ring []geom.Vec
	for k := range 96 {
		a := 2 * math.Pi * float64(k) / 96
		ring = append(ring, geom.NewVec(float32(1408+480*math.Cos(a)),
			float32(640+480*math.Sin(a))))
	}
	return ring
}

// quayCoast is a quay's outline in testdata/flat, past the level's sides: its north side 9 m
// north of the road, the land south of it, the road's strip reaching over the line onto the
// water
func quayCoast() []geom.Vec {
	road := []geom.Vec{geom.NewVec(-16, 490.5), geom.NewVec(40, 488), geom.NewVec(1000, 438),
		geom.NewVec(2008, 348), geom.NewVec(2064, 343)}
	var ring []geom.Vec
	for k, u := range road {
		a, b := road[max(k-1, 0)], road[min(k+1, len(road)-1)]
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		ring = append(ring, geom.NewVec(u.X+9*d.Y/l, u.Y-9*d.X/l))
	}
	return append(ring, geom.NewVec(2064, 1200), geom.NewVec(-16, 1200))
}

// coastedFlatBy is testdata/flat with a coastline round a ring: the land within it, the sea
// round
func coastedFlatBy(t *testing.T, ring []geom.Vec) fs.FS {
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
	var coords [][2]float64
	for k := range len(ring) + 1 {
		at := ring[k%len(ring)]
		// north is up in the file
		coords = append(coords, [2]float64{float64(at.X), 2048 - float64(at.Y)})
	}
	c["features"] = append(c["features"].([]any), map[string]any{
		"type": "Feature", "id": "coast/1", "properties": map[string]any{"natural": "coastline"},
		"geometry": map[string]any{"type": "Polygon", "coordinates": [][][2]float64{coords}},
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
	manifest := strings.Replace(string(over["level.yaml"].Data), "mosaic:\n",
		"mosaic:\n  coast: {least: 0.5}\n", 1)
	if manifest == string(over["level.yaml"].Data) {
		t.Fatal("testdata/flat has no mosaic part")
	}
	over["level.yaml"].Data = []byte(manifest)
	return over
}

// TestTheGroundEndsAtTheSeaOnTheCoastline bakes testdata/flat with a coastline round its hill
// and covers: no land is drawn outside the line nor the sea within it away from where the road
// crosses it, the land reaching down to zero does so in triangles a few metres long, a cell is
// the sea's where the sea draws most of it, some of them holding land, the ground's own where
// it does not, and the cells are as many as without the coastline.
func TestTheGroundEndsAtTheSeaOnTheCoastline(t *testing.T) {
	flat := coastedFlat(t)
	cover := Baking{Cover: func(mapfile.Cell) uint8 { return 0 }}
	read, bare := bakedFlatOf(t, flat, cover), bakedFlat(t, cover)
	within := func(at geom.Vec) bool {
		d := at.Sub(geom.NewVec(1408, 640))
		return math.Hypot(float64(d.X), float64(d.Y)) < 480
	}
	var tris []keptTriangle
	var cells []mapfile.Cell
	moved := 0
	for row := range 4 {
		for col := range 4 {
			cs, err := read.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			cells = append(cells, cs...)
			was, err := bare.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			moved += len(cs) - len(was)
			g, err := read.GroundOf(0, col, row)
			if err != nil {
				t.Fatal(err)
			}
			for i, ms := range keptTriangles(t, g) {
				if lod.Level(g.Meshes[i].Finest) == lod.L2 {
					tris = append(tris, ms...)
				}
			}
		}
	}
	land := func(k Kind) bool { return k == Ground || k >= Kinds }
	// the circle's 96 sides lie up to 0.6 m inside it, so a band of a metre is either's
	near := func(at geom.Vec) bool {
		d := at.Sub(geom.NewVec(1408, 640))
		return math.Abs(math.Hypot(float64(d.X), float64(d.Y))-480) < 1
	}
	landOut, seaIn, reaching, crossed := 0.0, 0.0, 0.0, 0.0
	// where the road crosses the line, the sea of the shore gives way to its strip over the
	// water and lies within a few metres of its verge on land
	var crossings []geom.Vec
	road := []geom.Vec{geom.NewVec(40, 488), geom.NewVec(1000, 438), geom.NewVec(2008, 348)}
	for k := 1; k < len(road); k++ {
		d := road[k].Sub(road[k-1])
		n := int(math.Hypot(float64(d.X), float64(d.Y)))
		for j := range n {
			at := road[k-1].Add(geom.NewVec(d.X*float32(j)/float32(n), d.Y*float32(j)/float32(n)))
			if near(at) {
				crossings = append(crossings, at)
			}
		}
	}
	byCrossing := func(at geom.Vec) bool {
		for _, u := range crossings {
			if d := at.Sub(u); d.X*d.X+d.Y*d.Y < 15*15 {
				return true
			}
		}
		return false
	}
	board := func(at geom.Vec) bool {
		for i := range cells {
			if holds(cells[i].Box, geom.NewAABB(at, at)) && inCell(&cells[i], at) {
				return cells[i].Kind < GroundCell
			}
		}
		return false
	}
	var edges []float64
	const index = 16
	by := map[[2]int][]int{}
	for i, tr := range tris {
		mid := geom.NewVec((tr.at[0].X+tr.at[1].X+tr.at[2].X)/3,
			(tr.at[0].Y+tr.at[1].Y+tr.at[2].Y)/3)
		switch {
		case near(mid):
		// the road along the north lies in the sea, and so do its banks
		case land(tr.kind) && !within(mid) && !board(tr.point):
			landOut += area3(tr)
		case tr.kind == Sea && within(mid) && byCrossing(mid):
			crossed += area3(tr)
		case tr.kind == Sea && within(mid):
			seaIn += area3(tr)
		}
		// the road over the water drops to it from its kerbs, its banks giving way
		if land(tr.kind) && max(tr.z[0], tr.z[1], tr.z[2]) > 0 &&
			min(tr.z[0], tr.z[1], tr.z[2]) <= 0 && near(mid) {
			reaching += area3(tr)
			for e := range 3 {
				d := tr.at[(e+1)%3].Sub(tr.at[e])
				edges = append(edges, math.Hypot(float64(d.X), float64(d.Y)))
			}
		}
		lo := [2]int{int(min(tr.at[0].X, tr.at[1].X, tr.at[2].X) / index),
			int(min(tr.at[0].Y, tr.at[1].Y, tr.at[2].Y) / index)}
		hi := [2]int{int(max(tr.at[0].X, tr.at[1].X, tr.at[2].X) / index),
			int(max(tr.at[0].Y, tr.at[1].Y, tr.at[2].Y) / index)}
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				by[[2]int{x, y}] = append(by[[2]int{x, y}], i)
			}
		}
	}
	slices.Sort(edges)
	p90 := 0.0
	if len(edges) > 0 {
		p90 = edges[len(edges)*9/10]
	}
	// how much of each cell of the ground's own and of the sea the sea draws, every 4 m
	drawnSea := func(at geom.Vec) (bool, bool) {
		for _, i := range by[[2]int{int(at.X / index), int(at.Y / index)}] {
			if tr := tris[i]; holdsPlace(tr, at) {
				return tr.kind == Sea, true
			}
		}
		return false, false
	}
	wrong, ground, seas, holding := 0, 0, 0, 0
	for _, c := range cells {
		if c.Kind < GroundCell {
			continue
		}
		in, wet := 0, 0
		for y := c.Box.TopLeft.Y + 2; y < c.Box.BottomRight.Y; y += 4 {
			for x := c.Box.TopLeft.X + 2; x < c.Box.BottomRight.X; x += 4 {
				at := geom.NewVec(x, y)
				if !inCell(&c, at) {
					continue
				}
				if s, ok := drawnSea(at); ok {
					in++
					if s {
						wet++
					}
				}
			}
		}
		if in == 0 {
			continue
		}
		share := float64(wet) / float64(in)
		if c.Kind == SeaCell {
			seas++
			if wet < in {
				holding++
			}
			if share < 0.4 {
				wrong++
			}
		} else {
			ground++
			if share > 0.6 {
				wrong++
			}
		}
	}
	if landOut > 1 || seaIn > 1 || p90 > 8 || wrong > 0 || holding == 0 || moved != 0 {
		t.Errorf("%.1f m² of the land drawn outside the coastline, %.1f m² of the sea within "+
			"it; the land reaching zero %.0f m², its edges %.1f m at p90; %d cells of the "+
			"sea's (%d holding land) and %d of the ground's own, %d drawn otherwise; %+d "+
			"cells for the coastline", landOut, seaIn, reaching, p90, seas, holding, ground,
			wrong, moved)
	}
	t.Logf("%.1f m² of the land outside the coastline, %.1f m² of the sea within it and %.1f "+
		"m² by the road's crossings; the land reaching zero %.0f m², its edges p90 %.1f m; %d "+
		"cells of the sea's (%d holding land), %d of the ground's own", landOut, seaIn, crossed,
		reaching, p90, seas, holding, ground)
}

func area3(tr keptTriangle) float64 {
	a, b, c := tr.at[0], tr.at[1], tr.at[2]
	return math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(c.X-a.X)*(b.Y-a.Y))) / 2
}

// holdsPlace reports whether a triangle's corners hold a place, its edges counted
func holdsPlace(tr keptTriangle, at geom.Vec) bool {
	sign := func(p, q geom.Vec) float32 { return (q.X-p.X)*(at.Y-p.Y) - (q.Y-p.Y)*(at.X-p.X) }
	d0, d1, d2 := sign(tr.at[0], tr.at[1]), sign(tr.at[1], tr.at[2]), sign(tr.at[2], tr.at[0])
	return (d0 >= 0 && d1 >= 0 && d2 >= 0) || (d0 <= 0 && d1 <= 0 && d2 <= 0)
}

// shoreTriangle is a triangle of a mesh kept, its corners' marks of the shore among it
type shoreTriangle struct {
	at    [3]geom.Vec
	z     [3]float32
	shore [3]bool
	kind  Kind
}

// shoreRead is how far off the shore a place in a triangle of the sea lies as the ground's
// shader reads it from the corners' marks, linear over the triangle: none where no corner is
// marked or every one is
func shoreRead(tr shoreTriangle, at geom.Vec) (float64, bool) {
	var m [3]float64
	for v := range 3 {
		if tr.shore[v] {
			m[v] = 1
		}
	}
	e1x, e1y := float64(tr.at[1].X-tr.at[0].X), float64(tr.at[1].Y-tr.at[0].Y)
	e2x, e2y := float64(tr.at[2].X-tr.at[0].X), float64(tr.at[2].Y-tr.at[0].Y)
	det := e1x*e2y - e1y*e2x
	if math.Abs(det) < 1e-12 {
		return 0, false
	}
	d1, d2 := m[1]-m[0], m[2]-m[0]
	gx, gy := (d1*e2y-d2*e1y)/det, (d2*e1x-d1*e2x)/det
	l := math.Hypot(gx, gy)
	if l < 1e-6 {
		return 0, false
	}
	mark := m[0] + gx*float64(at.X-tr.at[0].X) + gy*float64(at.Y-tr.at[0].Y)
	return (1 - mark) / l, true
}

// fromRing is how far a place lies from a ring's outline
func fromRing(ring []geom.Vec, at geom.Vec) float64 {
	best := math.Inf(1)
	for k, u := range ring {
		best = min(best, float64(apart(at, u, ring[(k+1)%len(ring)])))
	}
	return best
}

// TestTheShoreReadsTrueAcrossItsBand bakes testdata/flat with a coastline round its hill and
// with a quay beside and across its road, the road's masks over the water there, and reads
// the shore as the ground's shader does: no land is drawn outside the line, the distance read
// across the sea's triangles marked is the true one within the band, as far as the road over
// the water lets it be told, no farther than it is read near, and no vertex is marked in the
// open sea, off the line and every land and road.
func TestTheShoreReadsTrueAcrossItsBand(t *testing.T) {
	cover := Baking{Cover: func(mapfile.Cell) uint8 { return 0 }}
	road := []geom.Vec{geom.NewVec(40, 488), geom.NewVec(1000, 438), geom.NewVec(2008, 348)}
	for _, c := range []struct {
		name string
		ring []geom.Vec
	}{{"a circle", circleCoast()}, {"a quay", quayCoast()}} {
		read := bakedFlatOf(t, coastedFlatBy(t, c.ring), cover)
		within := func(at geom.Vec) bool { return inRings([][]geom.Vec{c.ring}, at) }
		// the road over the water is a shore of its own
		var wet []geom.Vec
		for k := 1; k < len(road); k++ {
			d := road[k].Sub(road[k-1])
			n := int(math.Hypot(float64(d.X), float64(d.Y)) / 2)
			for j := range n {
				at := road[k-1].Add(geom.NewVec(d.X*float32(j)/float32(n),
					d.Y*float32(j)/float32(n)))
				if !within(at) {
					wet = append(wet, at)
				}
			}
		}
		byRoad := func(at geom.Vec) bool {
			for _, u := range wet {
				if d := at.Sub(u); d.X*d.X+d.Y*d.Y < 3*shoreBand*3*shoreBand {
					return true
				}
			}
			return false
		}
		crossing := func(at geom.Vec) bool {
			for _, u := range wet {
				if d := at.Sub(u); d.X*d.X+d.Y*d.Y < 12*12 {
					return true
				}
			}
			return false
		}
		var meshes [][]shoreTriangle
		var squares []geom.AABB
		step := float32(0)
		for row := range 4 {
			for col := range 4 {
				g, err := read.GroundOf(0, col, row)
				if err != nil {
					t.Fatal(err)
				}
				step = g.Step
				for i := range g.Meshes {
					ms := &g.Meshes[i]
					if lod.Level(ms.Finest) > lod.L2 || lod.Level(ms.Coarsest) < lod.L2 {
						continue
					}
					if err := g.Read(i); err != nil {
						t.Fatal(err)
					}
					var ts []shoreTriangle
					for k := 0; k+3 <= len(ms.Indices); k += 3 {
						var tr shoreTriangle
						for v := range 3 {
							gv := g.Vertex(ms, int(ms.Indices[k+v]))
							tr.at[v], tr.z[v], tr.shore[v] = gv.At, gv.Height, gv.Shore
							if v == 0 {
								tr.kind = Kind(gv.Kind)
							}
						}
						ts = append(ts, tr)
					}
					meshes, squares = append(meshes, ts), append(squares, ms.Square)
				}
			}
		}
		raised := map[geom.Vec]bool{}
		for _, ts := range meshes {
			for _, tr := range ts {
				if max(mapfile.StepOf(tr.z[0], step), mapfile.StepOf(tr.z[1], step),
					mapfile.StepOf(tr.z[2], step)) > 0 {
					raised[tr.at[0]], raised[tr.at[1]], raised[tr.at[2]] = true, true, true
				}
			}
		}
		landOut, marked, open := 0.0, 0, 0.0
		var errs []float64
		spikes := 0
		for i, ts := range meshes {
			for _, tr := range ts {
				mid := geom.NewVec((tr.at[0].X+tr.at[1].X+tr.at[2].X)/3,
					(tr.at[0].Y+tr.at[1].Y+tr.at[2].Y)/3)
				if !inSquare(mid, squares[i]) {
					continue
				}
				// where the road crosses the line the board draws its own strip over both
				land := tr.kind == Ground || tr.kind >= Kinds
				if land && !within(mid) && fromRing(c.ring, mid) > 1 && !crossing(mid) {
					landOut += area3(keptTriangle{at: tr.at})
				}
				for v := range 3 {
					if tr.shore[v] && inSquare(tr.at[v], squares[i]) {
						marked++
						if !raised[tr.at[v]] {
							open = max(open, fromRing(c.ring, tr.at[v]))
						}
					}
				}
				// the sea's triangles marked on the coastline alone: the road over the water
				// is marked by its own edges
				coastal, onRoad := false, false
				for v := range 3 {
					if tr.shore[v] {
						coastal = true
						onRoad = onRoad || raised[tr.at[v]] && fromRing(c.ring, tr.at[v]) > 1
					}
				}
				if tr.kind != Sea || !coastal || onRoad {
					continue
				}
				lo := geom.NewVec(min(tr.at[0].X, tr.at[1].X, tr.at[2].X),
					min(tr.at[0].Y, tr.at[1].Y, tr.at[2].Y))
				hi := geom.NewVec(max(tr.at[0].X, tr.at[1].X, tr.at[2].X),
					max(tr.at[0].Y, tr.at[1].Y, tr.at[2].Y))
				for y := float32(math.Floor(float64(lo.Y))) + 0.5; y <= hi.Y; y++ {
					for x := float32(math.Floor(float64(lo.X))) + 0.5; x <= hi.X; x++ {
						at := geom.NewVec(x, y)
						if !inSquare(at, squares[i]) ||
							!holdsPlace(keptTriangle{at: tr.at}, at) || byRoad(at) {
							continue
						}
						far, ok := shoreRead(tr, at)
						if !ok {
							continue
						}
						d := fromRing(c.ring, at)
						if d <= shoreBand {
							errs = append(errs, math.Abs(far-d))
						}
						if far < shoreBand && d > 1.5*shoreBand {
							spikes++
						}
					}
				}
			}
		}
		slices.Sort(errs)
		mean, worst := 0.0, 0.0
		for _, e := range errs {
			mean += e / float64(len(errs))
		}
		if len(errs) > 0 {
			worst = errs[len(errs)-1]
		}
		p99 := 0.0
		if len(errs) > 0 {
			p99 = errs[len(errs)*99/100]
		}
		// a game's point of the sea within the band, which stands, bends the reading round it
		if landOut > 1 || len(errs) == 0 || mean > 1 || p99 > 6 || spikes > 0 || marked == 0 ||
			open > shoreApart/2+0.1 {
			t.Errorf("%s: %.1f m² of the land drawn outside the coastline; the shore read over "+
				"%d m² of its band, off by %.2f m on the mean, %.1f at p99, %.1f at the worst; "+
				"%d m² read within the band farther than half as far again; %d vertices marked, "+
				"those off the land and roads %.2f m off the line at the most", c.name, landOut,
				len(errs), mean, p99, worst, spikes, marked, open)
		}
		t.Logf("%s: %.1f m² of the land outside the coastline; the shore read over %d m² of its "+
			"band, off by %.2f m on the mean, %.1f at p99, %.1f at the worst; %d vertices marked",
			c.name, landOut, len(errs), mean, p99, worst, marked)
	}
}

// A level cut out of the land meets its edge on the land: read past it as the sea, a road
// ending there was graded a share of the way down to zero (Funchal's window's northern roads,
// 120 m under the ground at its edge).
func TestTheGroundPastALevelsEdgeIsTheGroundAtTheEdge(t *testing.T) {
	m, err := Load(coastedFlatBy(t, quayCoast()), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		past, edge geom.Vec
		land       bool
	}{
		{geom.NewVec(-12, 1000), geom.NewVec(0, 1000), true},
		{geom.NewVec(2060, 1000), geom.NewVec(2048, 1000), true},
		{geom.NewVec(1000, -12), geom.NewVec(1000, 0), false},
		{geom.NewVec(1000, 2060), geom.NewVec(1000, 2048), false},
	} {
		past, edge := m.Ground(c.past), m.Ground(c.edge)
		if past != edge || (edge >= 0.5) != c.land {
			t.Errorf("the ground %v past the edge at %v, %v there", past, c.past, edge)
		}
	}
}
