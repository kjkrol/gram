package mosaic

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// linedFlat is testdata/flat with a stream running across its road, a primary road south of
// them and a tunnel going on from its east end under the hill, the level's metres
func linedFlat(t *testing.T) fs.FS {
	t.Helper()
	over := streamedFlat(t).(fstest.MapFS)
	var c map[string]any
	if err := json.Unmarshal(over["features.geojson"].Data, &c); err != nil {
		t.Fatal(err)
	}
	road := func(id string, tags map[string]any, line ...[2]float64) map[string]any {
		var coords [][2]float64
		for _, at := range line {
			coords = append(coords, [2]float64{at[0], 2048 - at[1]})
		}
		return map[string]any{"type": "Feature", "id": id, "properties": tags,
			"geometry": map[string]any{"type": "LineString", "coordinates": coords}}
	}
	c["features"] = append(c["features"].([]any),
		road("way/8", map[string]any{"highway": "primary"}, [2]float64{100, 1100},
			[2]float64{700, 1150}, [2]float64{1100, 1150}),
		road("way/9", map[string]any{"highway": "primary", "tunnel": "yes", "layer": "-1"},
			[2]float64{1100, 1150}, [2]float64{1700, 1300}))
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over["features.geojson"] = &fstest.MapFile{Data: out}
	level := strings.Replace(string(over["level.yaml"].Data), "roads:\n",
		"roads:\n  primary: {lanes: 2, lane: 3.5, walk: 0, kerb: 0, verge: 0}\n", 1)
	over["level.yaml"] = &fstest.MapFile{Data: []byte(level)}
	return over
}

// TestABakedOverviewKeepsTheRoadsAndStreamsLines bakes testdata/flat with a stream, a primary
// road and its tunnel: its overview's tile keeps the lines of the roads at their ranks and of
// the stream as water, at the heights of the finest step from afar, the tunnel's alone as
// running under the ground, and writing them alone into the level baked keeps them as the bake
// did.
func TestABakedOverviewKeepsTheRoadsAndStreamsLines(t *testing.T) {
	dir := t.TempDir()
	read := bakedFlatIn(t, linedFlat(t), dir, Baking{})
	if ok, err := read.LinesKept(); !ok || err != nil {
		t.Fatalf("the level says it keeps no lines: %v", err)
	}
	lines, err := read.LinesOf(mapfile.Overview, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var tris []keptTriangle
	finest := read.AfarTiers()[0]
	for i := range 4 {
		far, err := read.GroundOf(finest, i%2, i/2)
		if err != nil || far == nil {
			t.Fatalf("the finest step from afar: %v, %v", far, err)
		}
		for _, ts := range keptTriangles(t, far) {
			tris = append(tris, ts...)
		}
	}
	near := func(at geom.Vec, line ...geom.Vec) bool {
		for i := 1; i < len(line); i++ {
			if segDist(at, line[i-1], line[i]) < lineStray+0.5 {
				return true
			}
		}
		return false
	}
	by := map[string]int{}
	for _, l := range lines {
		mid := geom.NewVec((l.From.X+l.To.X)/2, (l.From.Y+l.To.Y)/2)
		under := false
		switch {
		case l.Water:
			by["stream"]++
			if l.Rank != 1 || l.Kind != uint8(Stream) {
				t.Errorf("the stream's piece at %v of the rank %d, the kind %d", mid, l.Rank,
					l.Kind)
			}
		case near(mid, geom.NewVec(100, 1100), geom.NewVec(700, 1150), geom.NewVec(1100, 1150)):
			by["primary"]++
			if l.Rank != 3 || l.Kind != uint8(Carriageway) || l.Half != 3.5 {
				t.Errorf("the primary's piece at %v of the rank %d, the kind %d, %g wide", mid,
					l.Rank, l.Kind, 2*l.Half)
			}
		case near(mid, geom.NewVec(1100, 1150), geom.NewVec(1700, 1300)):
			by["tunnel"]++
			under = true
			if l.Rank != 3 {
				t.Errorf("the tunnel's piece at %v of the rank %d", mid, l.Rank)
			}
			from := f32.Hypot(l.From.X-1100, l.From.Y-1150)
			if f32.Abs(l.Along-from) > lineStray+0.5 {
				t.Errorf("the tunnel's piece %g m along it told %g m along", from, l.Along)
			}
		default:
			by["other"]++
			if l.Rank != 1 {
				t.Errorf("the residential road's piece at %v of the rank %d", mid, l.Rank)
			}
		}
		if l.Under != under || !under && l.Along != 0 {
			t.Errorf("the piece at %v under the ground: %v, %g m along", mid, l.Under, l.Along)
		}
		if f32.Hypot(l.To.X-l.From.X, l.To.Y-l.From.Y) > lineLongest+0.01 {
			t.Errorf("a piece from %v to %v", l.From, l.To)
		}
		for e, at := range [2]geom.Vec{l.From, l.To} {
			if h, ok := heightIn(tris, at); !ok || f32.Abs(h-l.Heights[e]) > 0.01 {
				t.Errorf("a piece's end at %v at %g m, the ground from afar at %g", at,
					l.Heights[e], h)
			}
		}
	}
	if by["stream"] == 0 || by["primary"] == 0 || by["other"] == 0 || by["tunnel"] == 0 {
		t.Errorf("the overview keeps %v pieces", by)
	}
	if err := mapfile.KeepLines(dir, mapfile.Overview, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := KeepLines(m, nil, dir, "level.yaml", Baking{}); err != nil {
		t.Fatal(err)
	}
	again, err := read.LinesOf(mapfile.Overview, 0, 0)
	if err != nil || len(again) != len(lines) {
		t.Fatalf("the lines written alone: %d, the bake's %d: %v", len(again), len(lines), err)
	}
	t.Logf("the overview keeps %v pieces", by)
}

// TestAStreamsUpstreamIsTheWatercourseRunningDownIntoIt holds a stream's upstream at each of its
// points to its own line up to there and every line ending on it before, one going on from
// another's end among them, a loop the map's lines run round counted once.
func TestAStreamsUpstreamIsTheWatercourseRunningDownIntoIt(t *testing.T) {
	v := geom.NewVec
	line := func(id string, at ...geom.Vec) mapfile.Feature {
		return mapfile.Feature{ID: id, Path: at}
	}
	streams := []mapfile.Feature{
		line("main", v(0, 0), v(600, 0), v(1000, 0)),
		line("side", v(600, 1500), v(600, 0)),
		line("head", v(0, -800), v(0, 0)),
		line("on", v(1000, 0), v(1000, 300)),
		line("loop a", v(5000, 0), v(5100, 0)),
		line("loop b", v(5100, 0), v(5000, 0)),
	}
	up := upstreamOf(streams)
	want := [][]float32{{800, 2900, 3300}, {0, 1500}, {0, 800}, {3300, 3600}}
	for i, w := range want {
		for k := range w {
			if f32.Abs(up[i][k]-w[k]) > 0.01 {
				t.Errorf("%s's point %d has %g m upstream, want %g", streams[i].ID, k, up[i][k],
					w[k])
			}
		}
	}
	if a, b := up[4][1], up[5][1]; a > 200.01 || b > 200.01 {
		t.Errorf("the loop's lines have %g and %g m upstream", a, b)
	}
}

// Told at the ground's height, a viaduct's line from afar dipped into the valley under it.
func TestALineFromAfarRunsAtItsBridgesHeight(t *testing.T) {
	m, dir := bakedDecks(t, true)
	held := m.filled().held(m.Roads)
	var deck *site.Deck
	for i := range held.off.Decks {
		if d := &held.off.Decks[i]; !d.Tube {
			deck = d
		}
	}
	if deck == nil {
		t.Fatal("the level has no deck")
	}
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lines, err := read.LinesOf(mapfile.Overview, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// the middle of the bridge, over the road it crosses
	mid := geom.NewVec(200, 296)
	want, under := deckHeight(deck, mid), held.Far(mid)
	if want < under+1 {
		t.Fatalf("the deck stands %.2f over the ground under it", want-under)
	}
	found := false
	for _, p := range lines {
		d := p.To.Sub(p.From)
		long := f32.Hypot(d.X, d.Y)
		// the bridge runs north, the road under it east
		if p.Under || long == 0 || f32.Abs(d.X) > 1 || segDist(mid, p.From, p.To) > 0.5 {
			continue
		}
		k := ((mid.X-p.From.X)*d.X + (mid.Y-p.From.Y)*d.Y) / (long * long)
		found = true
		if h := p.Heights[0] + (p.Heights[1]-p.Heights[0])*k; h < want-0.3 {
			t.Errorf("the line over the bridge's middle at %.2f, the deck at %.2f, the ground "+
				"under it at %.2f", h, want, under)
		}
	}
	if !found {
		t.Error("no line's piece over the bridge's middle")
	}
}
