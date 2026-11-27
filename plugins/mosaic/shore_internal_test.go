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
	for k := range 97 {
		a := 2 * math.Pi * float64(k%96) / 96
		at := geom.NewVec(float32(1408+480*math.Cos(a)), float32(640+480*math.Sin(a)))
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
// and covers: no land is drawn outside the line nor the sea within it, the land reaching down
// to zero does so in triangles a few metres long, a cell is the sea's where the sea draws most
// of it, some of them holding land, the ground's own where it does not, and the cells are as
// many as without the coastline.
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
	landOut, seaIn, reaching := 0.0, 0.0, 0.0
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
		case tr.kind == Sea && within(mid):
			seaIn += area3(tr)
		}
		if land(tr.kind) && max(tr.z[0], tr.z[1], tr.z[2]) > 0 &&
			min(tr.z[0], tr.z[1], tr.z[2]) <= 0 {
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
	t.Logf("%.1f m² of the land outside the coastline, %.1f m² of the sea within it; the land "+
		"reaching zero %.0f m², its edges p90 %.1f m; %d cells of the sea's (%d holding land), "+
		"%d of the ground's own", landOut, seaIn, reaching, p90, seas, holding, ground)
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
