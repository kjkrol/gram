package mosaic

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// hubbedDecks is testdata/decks with its bridge split where a second bridge leaves it east,
// three arms of a junction off the ground, the second coming down onto a road of its own
func hubbedDecks(t *testing.T) fs.FS {
	t.Helper()
	over := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("testdata/decks", f))
		if err != nil {
			t.Fatal(err)
		}
		over[f] = &fstest.MapFile{Data: raw}
	}
	var c map[string]any
	if err := json.Unmarshal(over["features.geojson"].Data, &c); err != nil {
		t.Fatal(err)
	}
	road := func(id string, tags map[string]any, line ...[2]float64) map[string]any {
		return map[string]any{"type": "Feature", "id": id, "properties": tags,
			"geometry": map[string]any{"type": "LineString", "coordinates": line}}
	}
	bridge := map[string]any{"highway": "secondary", "bridge": "yes", "layer": "1"}
	var kept []any
	for _, f := range c["features"].([]any) {
		if f.(map[string]any)["id"] != "way/3" {
			kept = append(kept, f)
		}
	}
	c["features"] = append(kept,
		road("way/3", bridge, [2]float64{200, 240}, [2]float64{200, 320}),
		road("way/30", bridge, [2]float64{200, 320}, [2]float64{200, 352}),
		road("way/31", bridge, [2]float64{200, 320}, [2]float64{260, 340},
			[2]float64{320, 380}),
		road("way/32", map[string]any{"highway": "residential"}, [2]float64{320, 380},
			[2]float64{320, 552}))
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over["features.geojson"] = &fstest.MapFile{Data: out}
	return over
}

// storeyedIn is a level cut into tiles of 256 m, its board laid and kept in them and baked a
// window of one part at a time, its storeys among what the bake writes
func storeyedIn(t *testing.T, level fs.FS) (Map, string) {
	t.Helper()
	dir := t.TempDir()
	if err := Cut(level, "level.yaml", dir, Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml",
		worked.Lay(decksSide, decksSide).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	side, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 256, 256
	defer func() { bakeSide, bakeReach = side, reach }()
	if err := Bake(m, worked.Roads, decksSide, decksSide, dir, "level.yaml",
		Baking{}); err != nil {
		t.Fatal(err)
	}
	return m.held(worked.Roads), dir
}

func mosaicOf(t *testing.T, dir string) (grid.Mapped, *mapfile.File) {
	t.Helper()
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return g, level
}

// onRing is how far a place lies from a cell's outline
func onRing(g grid.Mapped, c cell.ID, at geom.Vec) float32 {
	var rings [][]geom.Vec
	g.Rings(c, func(r []geom.Vec) { rings = append(rings, append([]geom.Vec(nil), r...)) })
	return dist(rings, at)
}

// TestTheStoreysOfABakedLevelPairAcrossTheGridsNeighbours bakes testdata/decks with a junction
// on its bridge: every crossing of a storey leads, by the grid's own neighbour of its number,
// to a storey of that neighbour crossing back at the same place and height, or onto the
// ground at the edge the two cells share; every station stands at its deck's or its hub's
// height.
func TestTheStoreysOfABakedLevelPairAcrossTheGridsNeighbours(t *testing.T) {
	m, dir := storeyedIn(t, hubbedDecks(t))
	if len(m.off.Hubs) != 1 || len(m.off.Decks) != 4 {
		t.Fatalf("the roads off the ground are %d decks and %d hubs", len(m.off.Decks),
			len(m.off.Hubs))
	}
	g, level := mosaicOf(t, dir)
	kept, told, err := level.StoreysKept()
	if !kept || err != nil {
		t.Fatalf("the level says no storeys: %v", err)
	}
	for _, bad := range []string{toldCut, toldOffCells, toldGap, toldAstray, toldMixed, toldOver,
		toldShapeless, toldNoCross} {
		if told[bad] != 0 {
			t.Errorf("%s: %d", bad, told[bad])
		}
	}
	if heads := told[toldHeadIn] + told[toldHeadBy]; heads != 5 {
		t.Errorf("%d heads lie on their roads' cells, want the bridge's, the ramp's, the "+
			"branch's and the tube's two", heads)
	}
	near := func(a, b geom.Vec) bool { return f32.Hypot(a.X-b.X, a.Y-b.Y) <= 0.01 }
	storeys, crossings, heads, landings, onHub := 0, 0, 0, 0, 0
	for c := range cell.ID(g.CellCount()) {
		for _, s := range g.Storeys(c) {
			storeys++
			if s.Cell != uint32(c) || s.Level < 1 || s.Level > 3 {
				t.Fatalf("the cell %d's storey of the cell %d at the level %d", c, s.Cell,
					s.Level)
			}
			for k, n := range s.Nodes {
				if n.Kind == mapfile.NodeLanding {
					landings++
				}
				if n.Kind != mapfile.NodeCrossing {
					continue
				}
				crossings++
				nb, ok := g.Toward(c, int(n.Neighbour))
				if !ok {
					t.Fatalf("the cell %d's storey crosses into its neighbour %d of %d", c,
						n.Neighbour, g.Degree(c))
				}
				if n.Level == 0 {
					heads++
					walked(t, s, k)
					if at, _ := g.CellAt(n.At); at != nb {
						t.Errorf("the cell %d's storey leaves at its head %v for the ground of "+
							"%d, the head lying in %d", c, n.At, nb, at)
					}
					continue
				}
				if d := onRing(g, c, n.At); d > 0.01 {
					t.Errorf("the cell %d's crossing at %v lies %g m off its outline", c,
						n.At, d)
				}
				back := false
				for _, o := range g.Storeys(nb) {
					if o.Level != n.Level {
						continue
					}
					for _, on := range o.Nodes {
						to, _ := g.Toward(nb, int(on.Neighbour))
						if on.Kind == mapfile.NodeCrossing && to == c && on.Level == s.Level &&
							near(on.At, n.At) && f32.Abs(on.Height-n.Height) <= 0.01 {
							back = true
						}
					}
				}
				if !back {
					t.Errorf("the cell %d's storey %d crosses at %v into %d's storey %d, "+
						"which crosses not back", c, s.Level, n.At, nb, n.Level)
				}
			}
			for _, w := range s.Ways {
				for _, st := range w.Stations {
					want, ok := float32(0), false
					for _, d := range m.off.Decks {
						if sAt, off := footAlongDeck(&d, st.At); f32.Abs(off) <= 0.01 {
							want, ok = d.Height(sAt, 0), true
						}
					}
					for k := range m.off.Hubs {
						if !ok && inRings([][]geom.Vec{m.off.Hubs[k].Outline}, st.At) {
							want, ok = m.off.Hubs[k].Height(st.At), true
							onHub++
						}
					}
					if !ok || f32.Abs(want-st.Height) > 0.01 {
						t.Errorf("the station at %v stands at %g, its road's at %g (%v)",
							st.At, st.Height, want, ok)
					}
					if h, _, on := s.At(st.At); !on || f32.Abs(h-st.Height) > 0.01 {
						t.Errorf("the storey at its station %v is %g high, on %v", st.At, h, on)
					}
				}
			}
		}
	}
	if storeys == 0 || crossings == 0 || heads != 5 || landings != 0 || onHub == 0 {
		t.Errorf("%d storeys, %d crossings, %d heads, %d landings, %d stations on the hub",
			storeys, crossings, heads, landings, onHub)
	}
}

// walked checks a storey's walks from a node: to every other node it reaches it runs along
// the storey's ways, as long as its stations are apart, and it reaches a crossing or a joint
func walked(t *testing.T, s mapfile.Storey, from int) {
	t.Helper()
	reached := false
	for k, n := range s.Nodes {
		if k == from {
			continue
		}
		walk, length := s.Walk(from, k, nil)
		if len(walk) == 0 {
			continue
		}
		if n.Kind == mapfile.NodeCrossing || n.Kind == mapfile.NodeJoint {
			reached = true
		}
		sum := float32(0)
		for i := 1; i < len(walk); i++ {
			sum += f32.Hypot(walk[i].At.X-walk[i-1].At.X, walk[i].At.Y-walk[i-1].At.Y)
		}
		if walk[0].At != s.Nodes[from].At || walk[len(walk)-1].At != n.At ||
			f32.Abs(sum-length) > 0.01 || length <= 0 {
			t.Errorf("the cell %d's walk from %v to %v: %d stations from %v to "+
				"%v, %g long, its stations %g apart", s.Cell, s.Nodes[from].At, n.At, len(walk),
				walk[0].At, walk[len(walk)-1].At, length, sum)
		}
	}
	if !reached {
		t.Errorf("the cell %d's node at %v reaches no crossing or joint", s.Cell,
			s.Nodes[from].At)
	}
}

// footAlongDeck is how far along a deck's path the place of it nearest p lies and how far off
func footAlongDeck(d *site.Deck, p geom.Vec) (float32, float32) {
	best, along, s := float32(-1), float32(0), float32(0)
	for k := 1; k < len(d.Path); k++ {
		a, b := d.Path[k-1], d.Path[k]
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		t := min(max(((p.X-a.X)*(b.X-a.X)+(p.Y-a.Y)*(b.Y-a.Y))/(l*l), 0), 1)
		off := f32.Hypot(a.X+t*(b.X-a.X)-p.X, a.Y+t*(b.Y-a.Y)-p.Y)
		if best < 0 || off < best {
			best, along = off, s+t*l
		}
		s += l
	}
	return along * d.Length() / s, best
}

// TestStoreysWrittenAloneAreTheBakes writes a baked level's storeys alone, its network and its
// heights read anew: the same files, the same counts, the cells' geometry untouched.
func TestStoreysWrittenAloneAreTheBakes(t *testing.T) {
	_, dir := storeyedIn(t, hubbedDecks(t))
	read := func() map[string][]byte {
		files, err := filepath.Glob(filepath.Join(dir, "3", "*", "storeys.bin"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no storeys written: %v", err)
		}
		out := map[string][]byte{}
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[f] = raw
		}
		return out
	}
	baked := read()
	g, level := mosaicOf(t, dir)
	_, bakedTold, _ := level.StoreysKept()
	geometry := g.Geometry()
	for f := range baked {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	told, err := KeepStoreys(m, nil, dir, "level.yaml", Baking{})
	if err != nil {
		t.Fatal(err)
	}
	alone := read()
	if len(alone) != len(baked) {
		t.Fatalf("%d tiles written alone, %d baked", len(alone), len(baked))
	}
	for f, raw := range baked {
		if !bytes.Equal(alone[f], raw) {
			t.Errorf("%s written alone differs from the bake's", f)
		}
	}
	g, level = mosaicOf(t, dir)
	_, aloneTold, _ := level.StoreysKept()
	if len(aloneTold) != len(bakedTold) || g.Geometry() != geometry {
		t.Errorf("told %v alone, %v baked; geometry %x, %x", aloneTold, bakedTold,
			g.Geometry(), geometry)
	}
	for k, v := range bakedTold {
		if aloneTold[k] != v || told.Told[k] != v {
			t.Errorf("%s: %d alone, %d baked", k, aloneTold[k], v)
		}
	}
	if len(told.Worst[toldLongest]) == 0 {
		t.Error("no longest way told")
	}
}

// TestALevelWithoutStoreysReadsAsBefore reads a baked level whose manifest says no storeys: its
// cells have none.
func TestALevelWithoutStoreysReadsAsBefore(t *testing.T) {
	_, dir := storeyedIn(t, hubbedDecks(t))
	manifest := filepath.Join(dir, "level.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	from := strings.Index(text, ", storeys: {")
	if from < 0 {
		t.Fatalf("the manifest says no storeys: %s", text)
	}
	depth, to := 0, from+len(", storeys: ")
	for ; to < len(text); to++ {
		if text[to] == '{' {
			depth++
		}
		if text[to] == '}' {
			if depth--; depth == 0 {
				break
			}
		}
	}
	if err := os.WriteFile(manifest, []byte(text[:from]+text[to+1:]), 0o644); err != nil {
		t.Fatal(err)
	}
	g, level := mosaicOf(t, dir)
	if kept, _, err := level.StoreysKept(); kept || err != nil {
		t.Fatalf("the level says it keeps storeys: %v", err)
	}
	for c := range cell.ID(g.CellCount()) {
		if s := g.Storeys(c); s != nil {
			t.Fatalf("the cell %d has storeys %v", c, s)
		}
	}
}

// squaresOf is a storeying over cols by rows square cells 100 m a side, numbered row by row,
// each a neighbour of the four beside it, and one edge along a line, half wide, its ends
func squaresOf(cols, rows int, half float32, ends [2]sEnd, line ...geom.Vec) *storeying {
	v := geom.NewVec
	cells := make([]*mapfile.Cell, cols*rows)
	for r := range rows {
		for c := range cols {
			x, y := float32(100*c), float32(100*r)
			cl := &mapfile.Cell{ID: uint32(r*cols + c), Stretch: -1, Junction: -1,
				Middle: v(x+50, y+50), Box: geom.NewAABB(v(x, y), v(x+100, y+100)),
				Rings: [][]mapfile.Corner{{{At: v(x, y)}, {At: v(x+100, y)},
					{At: v(x+100, y+100)}, {At: v(x, y+100)}}}}
			for _, d := range [][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
				if nc, nr := c+d[0], r+d[1]; nc >= 0 && nc < cols && nr >= 0 && nr < rows {
					cl.Neighbours = append(cl.Neighbours,
						mapfile.Neighbour{ID: uint32(nr*cols + nc), Width: 100})
				}
			}
			cells[r*cols+c] = cl
		}
	}
	e := sEdge{pts: line, at: make([]float64, len(line)), hub: -1, half: half, ends: ends}
	for k := 1; k < len(line); k++ {
		e.at[k] = e.at[k-1] + dist64(line[k-1], line[k])
	}
	st := &storeying{cells: cells, edges: []sEdge{e},
		told: &Storeyed{Told: map[string]int{}, Worst: map[string][]Worst{}}}
	st.indexCells()
	return st
}

// pieceCells are the cells of an edge's pieces, in order
func pieceCells(ps []sPiece) []int32 {
	var out []int32
	for _, p := range ps {
		out = append(out, p.cell)
	}
	return out
}

func TestAWayWeavingAlongAnEdgeStaysItsCells(t *testing.T) {
	v := geom.NewVec
	dead := [2]sEnd{{kind: endDead}, {kind: endDead}}
	st := squaresOf(2, 1, 2, dead, v(50, 10), v(102, 30), v(98, 50), v(102.5, 70), v(50, 90))
	if ps := st.cut(0, nil); !slices.Equal(pieceCells(ps), []int32{0}) || ps[0].s1 !=
		st.edges[0].total() {
		t.Errorf("a way 3 m into its neighbour at the most and back is the pieces %v",
			pieceCells(ps))
	}
	st = squaresOf(2, 1, 2, dead, v(50, 10), v(110, 30), v(50, 90))
	if ps := st.cut(0, nil); !slices.Equal(pieceCells(ps), []int32{0, 1, 0}) {
		t.Errorf("a way 10 m into its neighbour and back is the pieces %v", pieceCells(ps))
	}
	st = squaresOf(2, 2, 2, dead, v(50, 30), v(150, 150))
	ps := st.cut(0, nil)
	if !slices.Equal(pieceCells(ps), []int32{0, 1, 3}) || ps[1].s1-ps[1].s0 > 14 {
		t.Errorf("a way through a corner of a cell is the pieces %v", pieceCells(ps))
	}
	for k := 1; k < len(ps); k++ {
		if ps[k-1].ends[1].kind != endCross || ps[k-1].ends[1].other != k ||
			ps[k-1].s1 != ps[k].s0 {
			t.Errorf("the pieces %d and %d do not cross into each other", k-1, k)
		}
	}
}

func TestAWayLeavesItsHeadsCellsForTheCellsBeyond(t *testing.T) {
	v := geom.NewVec
	ground := sEnd{kind: endGround, junction: -1}
	st := squaresOf(3, 1, 2, [2]sEnd{ground, ground}, v(20, 50), v(280, 50))
	ps := st.cut(0, nil)
	if !slices.Equal(pieceCells(ps), []int32{1}) || ps[0].s0 != 0 || ps[0].s1 != 260 ||
		ps[0].ends[0] != (pEnd{kind: endGround, cell: 0}) ||
		ps[0].ends[1] != (pEnd{kind: endGround, cell: 2}) {
		t.Errorf("a bridge over three cells is %v, its ends %v", pieceCells(ps), ps[0].ends)
	}
	st = squaresOf(2, 1, 2, [2]sEnd{ground, ground}, v(50, 50), v(150, 50))
	ps = st.cut(0, nil)
	if !slices.Equal(pieceCells(ps), []int32{1, 0}) || ps[0].s0 != 0 || ps[0].s1 != 50 ||
		ps[1].s0 != 50 || ps[1].s1 != 100 ||
		ps[0].ends[0] != (pEnd{kind: endGround, cell: 0}) ||
		ps[0].ends[1] != (pEnd{kind: endCross, other: 1}) ||
		ps[1].ends[0] != (pEnd{kind: endCross, other: 0}) ||
		ps[1].ends[1] != (pEnd{kind: endGround, cell: 1}) {
		t.Errorf("a short bridge between two cells is %v, its ends %v and %v", pieceCells(ps),
			ps[0].ends, ps[len(ps)-1].ends)
	}
	st = squaresOf(2, 1, 2, [2]sEnd{ground, {kind: endDead}}, v(20, 50), v(80, 50))
	ps = st.cut(0, nil)
	if !slices.Equal(pieceCells(ps), []int32{0}) || ps[0].ends[0].kind != endLanding ||
		ps[0].ends[1].kind != endDead || st.told.Told[toldLandWithin] != 1 {
		t.Errorf("a way within its head's cell is %v, its ends %v", pieceCells(ps), ps[0].ends)
	}
	st = squaresOf(2, 1, 2, [2]sEnd{{kind: endLanding}, ground}, v(20, 50), v(180, 50))
	ps = st.cut(0, nil)
	if !slices.Equal(pieceCells(ps), []int32{0}) || ps[0].ends[0].kind != endLanding ||
		ps[0].ends[1] != (pEnd{kind: endGround, cell: 1}) || st.told.Told[toldLandMouth] != 1 {
		t.Errorf("a tube from a dead-end mouth to a head is %v, its ends %v", pieceCells(ps),
			ps[0].ends)
	}
}

func TestAWayWithinItsHeadsCellGoesOnThroughANodeOfTwo(t *testing.T) {
	v := geom.NewVec
	joint := sEnd{kind: endJoint}
	st := squaresOf(2, 1, 2, [2]sEnd{{kind: endGround, junction: -1}, joint}, v(20, 50),
		v(60, 50))
	on := squaresOf(2, 1, 2, [2]sEnd{joint, {kind: endDead}}, v(60, 50), v(160, 50))
	st.edges = append(st.edges, on.edges[0])
	st.indexCells()
	st.nodes, st.held = []geom.Vec{v(60, 50)}, []int32{0}
	st.degree, st.pending = map[int]int{0: 2}, map[int]pendingHead{}
	ps := st.cut(0, nil)
	ps = st.cut(1, ps)
	if !slices.Equal(pieceCells(ps), []int32{1, 1}) || len(st.pending) != 0 ||
		ps[0].ends[0] != (pEnd{kind: endGround, cell: 0}) || ps[0].ends[1].kind != endJoint ||
		ps[1].ends[0].kind != endJoint || ps[1].s0 != 0 || ps[1].s1 != 100 {
		t.Errorf("a ramp within its head's cell going on into a leg is %v, its ends %v and %v",
			pieceCells(ps), ps[0].ends, ps[1].ends)
	}
}
