package mosaic

import (
	"bytes"
	"cmp"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	lib "github.com/kjkrol/mosaic"
)

// bakedBands is the level of testdata/decks with its roads of the ground laid as bands, with
// no roads at all where bare, cut into tiles of 256 m and baked a window of one part at a time
func bakedBands(t *testing.T, bare bool) (Map, string) {
	t.Helper()
	return bakedBandsOf(t, "testdata/decks", bare)
}

// bakedBandsOf is bakedBands of a level 592 m a side in a folder
func bakedBandsOf(t *testing.T, level string, bare bool) (Map, string) {
	t.Helper()
	return bakedBandsWith(t, level, bare, nil)
}

// bakedBandsWith is bakedBandsOf with the level's files as edit makes them, where it is given
func bakedBandsWith(t *testing.T, level string, bare bool,
	edit func(name string, data []byte) []byte) (Map, string) {
	t.Helper()
	return bakedBandsBy(t, level, bare, edit, Baking{})
}

// bakedBandsBy is bakedBandsWith baked as by says
func bakedBandsBy(t *testing.T, level string, bare bool,
	edit func(name string, data []byte) []byte, by Baking) (Map, string) {
	t.Helper()
	src := t.TempDir()
	for _, name := range []string{"level.yaml", "heights.png", "features.geojson"} {
		data, err := os.ReadFile(filepath.Join(level, name))
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case name == "level.yaml" && !bytes.Contains(data, []byte("roads: bands")):
			data = append(data, "\nmosaic:\n  roads: bands\n"...)
		case name == "features.geojson" && bare:
			data = []byte(`{"type": "FeatureCollection", "features": []}`)
		}
		if edit != nil {
			data = edit(name, data)
		}
		if err := os.WriteFile(filepath.Join(src, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := Cut(os.DirFS(src), "level.yaml", dir, Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(decksSide, decksSide)
	if board == nil {
		board = &site.Board{}
	}
	if len(board.Points) != 0 {
		t.Fatalf("a board of %d points of roads laid as bands", len(board.Points))
	}
	if err := mapfile.CutBoard(dir, "level.yaml", board.Kept()); err != nil {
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
		by); err != nil {
		t.Fatal(err)
	}
	return worked, dir
}

// footOn is how far along a path the place nearest at lies and how far off it
func footOn(path []geom.Vec, at geom.Vec) (along, off float64) {
	off = math.Inf(1)
	run := 0.0
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		t := (float64(at.X-a.X)*dx + float64(at.Y-a.Y)*dy) / (l * l)
		t = math.Max(0, math.Min(1, t))
		d := math.Hypot(float64(at.X-a.X)-dx*t, float64(at.Y-a.Y)-dy*t)
		if d < off {
			along, off = run+t*l, d
		}
		run += l
	}
	return along, off
}

func TestRoadsLaidAsBandsLieLevelAcrossInTheGroundBaked(t *testing.T) {
	worked, dir := bakedBands(t, false)
	tris := bakedTriangles(t, dir, lod.L2)
	beds := 0
	for _, s := range worked.Roads.Stretches {
		path := s.Laid()
		if s.Level != 0 || len(path) < 2 {
			continue
		}
		beds++
		half := float64(s.Across.Half())
		// the carriageway's corners by how far along the road they stand, to 2 cm; a tube's
		// floor passing under the road its own
		low, high := map[int]float32{}, map[int]float32{}
		for _, tr := range tris {
			if tr.kind != Carriageway || tr.under || tr.at[0] == tr.at[1] ||
				tr.at[1] == tr.at[2] || tr.at[0] == tr.at[2] {
				continue
			}
			for v := range 3 {
				along, off := footOn(path, tr.at[v])
				if off > half+0.02 || along < 1 || along > float64(s.Length)-1 {
					continue
				}
				k := int(math.Round(along * 50))
				if _, ok := low[k]; !ok {
					low[k], high[k] = tr.z[v], tr.z[v]
				}
				low[k], high[k] = min(low[k], tr.z[v]), max(high[k], tr.z[v])
			}
		}
		if len(low) < 4 {
			t.Fatalf("a road of the ground %g m long drew %d cross-sections of carriageway",
				s.Length, len(low))
		}
		for k, l := range low {
			if high[k]-l > 0.011 {
				t.Fatalf("the carriageway %g m along a %s road stands from %g to %g high across",
					float64(k)/50, s.Highway, l, high[k])
			}
		}
	}
	if beds == 0 {
		t.Fatal("the level has no road on the ground")
	}
}

func TestTheGroundMeetsRoadsLaidAsBandsLeavingNoHole(t *testing.T) {
	worked, dir := bakedBands(t, false)
	var tubes [][]geom.Vec
	for _, d := range worked.Off().Decks {
		if d.Tube {
			tubes = append(tubes, d.Path)
		}
	}
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	roads := 0
	for row := range 3 {
		for col := range 3 {
			g, err := read.GroundOf(0, col, row)
			if err != nil || g == nil {
				t.Fatalf("tile %d,%d: %v", col, row, err)
			}
			for i := range g.Meshes {
				if err := g.Read(i); err != nil {
					t.Fatal(err)
				}
				ms := &g.Meshes[i]
				type corner struct {
					at geom.Vec
					h  float32
				}
				at := func(k int) corner {
					v := g.Vertex(ms, int(ms.Indices[k]))
					if Kind(v.Kind) == Carriageway {
						roads++
					}
					return corner{v.At, v.Height}
				}
				type side [2]corner
				count := map[side]int{}
				type square [2]int32
				cover := map[square][]int{}
				for k := 0; k+2 < len(ms.Indices); k += 3 {
					lo, hi := at(k).at, at(k).at
					for e := range 3 {
						a, b := at(k+e), at(k+(e+1)%3)
						if b.at.X < a.at.X || b.at.X == a.at.X && (b.at.Y < a.at.Y ||
							b.at.Y == a.at.Y && b.h < a.h) {
							a, b = b, a
						}
						if a != b {
							count[side{a, b}]++
						}
						lo = geom.NewVec(min(lo.X, a.at.X, b.at.X), min(lo.Y, a.at.Y, b.at.Y))
						hi = geom.NewVec(max(hi.X, a.at.X, b.at.X), max(hi.Y, a.at.Y, b.at.Y))
					}
					for x := int32(lo.X / 4); x <= int32(hi.X/4); x++ {
						for y := int32(lo.Y / 4); y <= int32(hi.Y/4); y++ {
							cover[square{x, y}] = append(cover[square{x, y}], k)
						}
					}
				}
				covered := func(p geom.Vec) bool {
					for _, k := range cover[square{int32(p.X / 4), int32(p.Y / 4)}] {
						a, b, c := at(k).at, at(k+1).at, at(k+2).at
						d := float64(b.Y-c.Y)*float64(a.X-c.X) + float64(c.X-b.X)*float64(a.Y-c.Y)
						if d == 0 {
							continue
						}
						px, py := float64(p.X-c.X), float64(p.Y-c.Y)
						u := (float64(b.Y-c.Y)*px + float64(c.X-b.X)*py) / d
						v := (float64(c.Y-a.Y)*px + float64(a.X-c.X)*py) / d
						if u >= 0 && v >= 0 && u+v <= 1 {
							return true
						}
					}
					return false
				}
				for s, n := range count {
					a, b := s[0].at, s[1].at
					mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
					l := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
					sq := ms.Square
					if n != 1 || l == 0 || mid.X < sq.TopLeft.X+0.1 ||
						mid.X > sq.BottomRight.X-0.1 || mid.Y < sq.TopLeft.Y+0.1 ||
						mid.Y > sq.BottomRight.Y-0.1 {
						continue
					}
					tubed := false
					for _, path := range tubes {
						_, off := footOn(path, mid)
						tubed = tubed || off < 25
					}
					out := geom.NewVec((b.Y-a.Y)/l*0.03, -(b.X-a.X)/l*0.03)
					if !tubed && !(covered(mid.Add(out)) && covered(mid.Sub(out))) {
						t.Fatalf(
							"the ground drawn at L%d to L%d is open along the edge from %v to %v",
							ms.Finest,
							ms.Coarsest,
							a,
							b,
						)
					}
				}
				ms.Vertices, ms.Indices = nil, nil
			}
		}
	}
	if roads == 0 {
		t.Fatal("no carriageway drawn")
	}
}

// cellsKept are the cells a baked level's tiles keep, by their numbers
func cellsKept(t *testing.T, dir string) []mapfile.Cell {
	t.Helper()
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var out []mapfile.Cell
	for row := range 3 {
		for col := range 3 {
			cells, err := read.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, cells...)
		}
	}
	slices.SortFunc(out, func(a, b mapfile.Cell) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func roadsCell(c *mapfile.Cell) bool { return c.Stretch >= 0 || c.Junction >= 0 }

func TestRoadsLaidAsBandsMoveNoCellOfTheGround(t *testing.T) {
	// the ground's own cells as they lie, their neighbours among themselves: the roads off
	// the ground hold the heights, the roads' cells come after the ground's
	ground := func(dir string) []mapfile.Cell {
		all := cellsKept(t, dir)
		var out []mapfile.Cell
		for _, c := range all {
			if roadsCell(&c) {
				continue
			}
			c.Height = 0
			for r := range c.Rings {
				for k := range c.Rings[r] {
					c.Rings[r][k].Height = 0
				}
			}
			var near []mapfile.Neighbour
			for _, nb := range c.Neighbours {
				if !roadsCell(&all[nb.ID]) {
					nb.Kerb = 0
					near = append(near, nb)
				}
			}
			c.Neighbours = near
			out = append(out, c)
		}
		return out
	}
	_, with := bakedBands(t, false)
	_, bare := bakedBands(t, true)
	a, b := ground(with), ground(bare)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("%d cells of the ground under roads laid as bands, %d with no roads", len(a),
			len(b))
	}
	for k := range a {
		if !reflect.DeepEqual(a[k], b[k]) {
			t.Fatalf(
				"the cell %d at %v is another under roads laid as bands:\n%+v\nwith none:\n%+v",
				a[k].ID,
				a[k].Anchor,
				a[k],
				b[k],
			)
		}
	}
}

// TestRoadsLaidAsBandsHaveCellsOfTheirOwnOverTheGrounds holds the cells of a level's roads
// laid as bands: numbered after the ground's, each stretch of the ground's its own, every
// neighbour told back and within a grid's room, a road walked from end to end through its
// own cells alone, the ground's own beside it its neighbours too.
func TestRoadsLaidAsBandsHaveCellsOfTheirOwnOverTheGrounds(t *testing.T) {
	worked, dir := bakedBands(t, false)
	cells := cellsKept(t, dir)
	first := slices.IndexFunc(cells, func(c mapfile.Cell) bool { return roadsCell(&c) })
	if first <= 0 {
		t.Fatalf("the first of the roads' cells is the %d-th of %d", first, len(cells))
	}
	of := map[int32][]int{}
	for i := range cells {
		c := &cells[i]
		if c.ID != uint32(i) {
			t.Fatalf("the cell numbered %d lies %d-th", c.ID, i)
		}
		if roadsCell(c) != (i >= first) {
			t.Fatalf("the cell %d of a road's: %v, the roads' cells from %d on", i, roadsCell(c),
				first)
		}
		if len(c.Neighbours) > 32 {
			t.Fatalf("the cell %d has %d neighbours", i, len(c.Neighbours))
		}
		grounds := 0
		for _, nb := range c.Neighbours {
			back := slices.IndexFunc(cells[nb.ID].Neighbours, func(o mapfile.Neighbour) bool {
				return o.ID == c.ID
			})
			if back < 0 {
				t.Fatalf("the cell %d tells %d its neighbour, not told back", i, nb.ID)
			}
			if o := cells[nb.ID].Neighbours[back]; o.Portal != [2]geom.Vec{nb.Portal[1],
				nb.Portal[0]} || o.Kerb != -nb.Kerb {
				t.Fatalf("the cells %d and %d tell their stretch %v, %g and %v, %g", i, nb.ID,
					nb.Portal, nb.Kerb, o.Portal, o.Kerb)
			}
			if !roadsCell(&cells[nb.ID]) {
				grounds++
			}
		}
		if c.Stretch >= 0 {
			of[c.Stretch] = append(of[c.Stretch], i)
			if c.Kind == uint8(site.Lane) && grounds == 0 && len(c.Way) < 2 {
				t.Fatalf("the lane's cell %d has no line", i)
			}
		}
	}
	for si, s := range worked.Roads.Stretches {
		if s.Level == 0 && s.Inner < 0 && len(s.Laid()) >= 2 && len(of[int32(si)]) == 0 {
			t.Fatalf("the stretch %d (%s) of the ground has no cell", si, s.Highway)
		}
	}
	// the residential road west to east, under the bridge and over the tunnel: its lanes'
	// cells from its one end to the other through its own cells alone
	nearest := func(at geom.Vec) int {
		best, near := -1, float32(math.Inf(1))
		for i := first; i < len(cells); i++ {
			d := cells[i].Middle.Sub(at)
			if l := f32.Hypot(d.X, d.Y); cells[i].Kind == uint8(site.Lane) && l < near {
				best, near = i, l
			}
		}
		return best
	}
	from, to := nearest(geom.NewVec(30, 296)), nearest(geom.NewVec(560, 296))
	if from < 0 || to < 0 || cells[from].Stretch != cells[to].Stretch {
		t.Fatalf("the road's ends' cells %d and %d", from, to)
	}
	seen := map[int]bool{from: true}
	for queue := []int{from}; len(queue) > 0; queue = queue[1:] {
		for _, nb := range cells[queue[0]].Neighbours {
			if n := int(nb.ID); !seen[n] && cells[n].Stretch == cells[from].Stretch {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	if !seen[to] {
		t.Fatalf("the road's cell %d is not reached from %d through its own cells", to, from)
	}
	ground := false
	for _, nb := range cells[from].Neighbours {
		ground = ground || !roadsCell(&cells[nb.ID])
	}
	if !ground {
		t.Fatalf("the road's first cell %d has none of the ground's own beside it", from)
	}
}

func TestABridgeOverRoadsLaidAsBandsStandsOnPiersAndLeavesTheGroundOnABank(t *testing.T) {
	worked, dir := bakedBandsOf(t, "testdata/valley", false)
	tris := bakedTriangles(t, dir, lod.L2)
	bridges := 0
	for _, d := range worked.Off().Decks {
		if d.Tube {
			continue
		}
		bridges++
		long := float64(d.Length())
		piers := 0
		for _, tr := range tris {
			along, off := footOn(d.Path, tr.mid())
			if off > float64(d.Half) {
				continue
			}
			top := max(tr.z[0], tr.z[1], tr.z[2])
			deck := d.Height(float32(along), 0)
			upright := tr.at[0] == tr.at[1] || tr.at[1] == tr.at[2] || tr.at[0] == tr.at[2]
			low := min(tr.z[0], tr.z[1], tr.z[2])
			nearEnd := along < 12 || along > long-12
			switch {
			case tr.kind == Pavement && upright && along > 8 && along < long-8 &&
				math.Abs(float64(top-(deck-deckFace))) < 0.3 && top-low > 1:
				piers++
			case tr.kind == Ground && !upright && nearEnd && top > deck+0.03:
				t.Fatalf("the ground stands %g high under a deck %g high %g m from its end, at %v",
					top, deck, min(along, long-along), tr.mid())
			}
		}
		if piers < 8 {
			t.Fatalf("a bridge %g m long stands on %d faces of piers", long, piers)
		}
		// a metre in from each end a bank leaves the deck's edge either side: none there, the
		// ground taken under the deck lies open under its edge
		for _, s := range []float32{1, d.Length() - 1} {
			at, left := d.Along(s)
			right, far := d.Bands[0].From, d.Bands[len(d.Bands)-1].To
			for _, off := range []float32{right - 0.15, far + 0.15} {
				beside := at.Add(geom.NewVec(left.X*off, left.Y*off))
				banked := false
				for _, tr := range tris {
					banked = banked || tr.kind == Roadside && tr.holds(beside)
				}
				if !banked {
					t.Fatalf("no bank beside the deck's edge at %v, %g m along it", beside, s)
				}
			}
		}
	}
	if bridges == 0 {
		t.Fatal("the level has no bridge")
	}
}

func TestATubesFloorUnderRoadsLaidAsBandsIsItsRoadsBandsUnderTheGround(t *testing.T) {
	worked, dir := bakedBands(t, false)
	tris := bakedTriangles(t, dir, lod.L2)
	tubes, bridges := 0, 0
	for _, d := range worked.Off().Decks {
		for _, share := range []float32{0.3, 0.5, 0.7} {
			s := d.Length() * share
			at, left := d.Along(s)
			for _, b := range d.Bands {
				// a band's middle, off a line painted down it
				o := b.From + (b.To-b.From)*0.4
				p := at.Add(geom.NewVec(left.X*o, left.Y*o))
				want, kind := d.Height(s, o)+b.Lift, shownAs(b.Kind)
				if b.Kind == site.Verge {
					kind = Pavement
				}
				found := false
				for _, tr := range tris {
					if !tr.holds(p) || tr.kind == Crossing ||
						math.Abs(float64(tr.heightAt(p)-want)) > 0.03 {
						continue
					}
					found = true
					if tr.kind != kind || tr.under != d.Tube {
						t.Fatalf("a %s's band of %v %g m along it, %g m across, drawn as %v, "+
							"under the ground %v", deckName(d), b.Kind, s, o, tr.kind, tr.under)
					}
				}
				if !found {
					t.Fatalf("no surface at %g m in a %s's band of %v %g m along it, %g m across",
						want, deckName(d), b.Kind, s, o)
				}
			}
		}
		if d.Tube {
			tubes++
		} else {
			bridges++
		}
	}
	if tubes == 0 || bridges == 0 {
		t.Fatalf("the level has %d tubes and %d bridges", tubes, bridges)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !level.TubesFloored() {
		t.Error("the level does not say its ground lays its tubes' floors")
	}
}

func deckName(d site.Deck) string {
	if d.Tube {
		return "tube"
	}
	return "bridge"
}

// heightAt is the height of a triangle's plane over a place
func (tr zdTri) heightAt(p geom.Vec) float32 {
	a, b, c := tr.at[0], tr.at[1], tr.at[2]
	d := float64(b.Y-c.Y)*float64(a.X-c.X) + float64(c.X-b.X)*float64(a.Y-c.Y)
	if d == 0 {
		return max(tr.z[0], tr.z[1], tr.z[2])
	}
	u := (float64(b.Y-c.Y)*float64(p.X-c.X) + float64(c.X-b.X)*float64(p.Y-c.Y)) / d
	v := (float64(c.Y-a.Y)*float64(p.X-c.X) + float64(a.X-c.X)*float64(p.Y-c.Y)) / d
	return float32(u)*tr.z[0] + float32(v)*tr.z[1] + float32(1-u-v)*tr.z[2]
}

// holds reports whether a triangle lies over a place
func (tr zdTri) holds(p geom.Vec) bool {
	side := func(a, b geom.Vec) float64 {
		return float64(b.X-a.X)*float64(p.Y-a.Y) - float64(b.Y-a.Y)*float64(p.X-a.X)
	}
	u, v, w := side(tr.at[0], tr.at[1]), side(tr.at[1], tr.at[2]), side(tr.at[2], tr.at[0])
	return u >= 0 && v >= 0 && w >= 0 || u <= 0 && v <= 0 && w <= 0
}

// TestARoadPassingUnderABridgeKeepsItsBanksAndTheGroundUnderTheBridgesSlab holds the ground
// and the banks of a road lowered under a deck to the deck's slab: none of either stands
// through the deck's surface, where the ground lay level with it before the road was lowered.
func TestARoadPassingUnderABridgeKeepsItsBanksAndTheGroundUnderTheBridgesSlab(t *testing.T) {
	worked, dir := bakedBands(t, false)
	if len(worked.Off().Cuts) == 0 {
		t.Fatal("the level has no road lowered under a bridge")
	}
	tris := bakedTriangles(t, dir, lod.L2)
	bridges, under := 0, 0
	for i := range worked.Off().Decks {
		d := &worked.Off().Decks[i]
		if d.Tube {
			continue
		}
		bridges++
		for _, tr := range tris {
			// a sliver left along a cut covers nothing
			covers := math.Abs(float64(tr.at[1].X-tr.at[0].X)*float64(tr.at[2].Y-tr.at[0].Y)-
				float64(tr.at[1].Y-tr.at[0].Y)*float64(tr.at[2].X-tr.at[0].X)) / 2
			if tr.kind != Roadside && tr.kind != Ground || covers < 0.005 {
				continue
			}
			for v := range 3 {
				// under the deck, clear of its edges' own banks and of its ends
				along, off := footOn(d.Path, tr.at[v])
				if off > float64(d.Bands[len(d.Bands)-1].To)-0.5 || along < 2 ||
					along > float64(d.Length())-2 {
					continue
				}
				under++
				if top := d.Height(float32(along), 0); tr.z[v] > top-0.2 {
					t.Fatalf("a corner of kind %d at %v stands %g high under a deck %g high",
						tr.kind, tr.at[v], tr.z[v], top)
				}
			}
		}
	}
	if bridges == 0 || under == 0 {
		t.Fatalf("%d bridges, %d corners of the ground and of banks under them", bridges, under)
	}
}

// TestRoadsLaidAsBandsHaveTheirLinesPaintedAtTheScalesALineIsSeenAt holds the lines of a road
// of two lanes: along its middle and inside either edge, over its carriageway by a finger's
// width, at the standard scale; from afar none.
func TestRoadsLaidAsBandsHaveTheirLinesPaintedAtTheScalesALineIsSeenAt(t *testing.T) {
	_, dir := bakedBands(t, false)
	// the residential road runs west to east along y = 296, its lanes 3 m wide
	lines := map[int]int{}
	for _, tr := range bakedTriangles(t, dir, lod.L2) {
		if mid := tr.mid(); tr.kind == Crossing && mid.X > 40 && mid.X < 160 {
			lines[int(math.Round(float64(mid.Y-296)*10))]++
		}
	}
	for _, off := range []int{-27, 0, 27} {
		if lines[off] < 4 {
			t.Errorf("%d triangles of a line %g m off the road's middle: %v", lines[off],
				float64(off)/10, lines)
		}
	}
	if len(lines) != 3 {
		t.Errorf("lines %v tenths of a metre off the middle of a road of two lanes", lines)
	}
	for _, tr := range bakedTriangles(t, dir, lod.L4) {
		if tr.kind == Crossing {
			t.Fatalf("a line painted on a road told from afar at %v", tr.mid())
		}
	}
}

// a road's cell is stepped off onto the ground's own only where no bank higher than a step
// stands between them: a link told a kerb no higher than a step meets the ground all along its
// stretch, one told a higher kerb, a road's end by a tube's mouth, is crossed by its storey
// alone
func TestARoadsCellMeetsTheGroundWhereItsBankIsLowAlone(t *testing.T) {
	worked, dir := bakedBands(t, false)
	cells := cellsKept(t, dir)
	relief, _ := worked.unheld()
	links, banked := 0, 0
	for i := range cells {
		c := &cells[i]
		if !roadsCell(c) {
			continue
		}
		for _, ring := range c.Rings {
			for _, corner := range ring {
				if f32.Abs(relief(corner.At)-corner.Height) > roadLeave {
					banked++
				}
			}
		}
		for _, nb := range c.Neighbours {
			if roadsCell(&cells[nb.ID]) {
				continue
			}
			if f32.Abs(nb.Kerb) > roadLeave {
				continue
			}
			links++
			a, b := nb.Portal[0], nb.Portal[1]
			for k := range 11 {
				p := a.Add(mul(b.Sub(a), float32(k)/10))
				if d := f32.Abs(relief(p) - edgeHeight(c, p)); d > roadLeave+0.05 {
					t.Fatalf("the road's cell %d meets the ground's %d at %v over a bank of "+
						"%.2f m", i, nb.ID, p, d)
				}
			}
		}
	}
	if links == 0 || banked == 0 {
		t.Fatalf("%d links of the roads' cells to the ground's, %d corners of theirs on a bank",
			links, banked)
	}
}

// A road's side a building stands along is no way onto the ground beside it: a walker sent
// across it walked into the wall (Funchal's houses fronting their pavements).
func TestARoadsSideMeetsTheGroundPastTheBuildingsAlongItAlone(t *testing.T) {
	// a row 60 m long along the residential road's south verge, a few centimetres off it
	const row = `{"type": "Feature", "id": "row", "properties": {"building": "house"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[60, 279.5], [120, 279.5], [120, 289.45], [60, 289.45], [60, 279.5]]]}},
	`
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		at := bytes.Index(data, []byte(`{"type":"Feature"`))
		return slices.Concat(data[:at], []byte(row), data[at:])
	})
	cells := cellsKept(t, dir)
	byID := map[uint32]*mapfile.Cell{}
	for i := range cells {
		byID[cells[i].ID] = &cells[i]
	}
	// the world's y runs south: the row stands from 302.55 to 312.5
	const from, to, south = 60, 120, 296
	past, along := 0, 0
	for i := range cells {
		c := &cells[i]
		if c.Stretch < 0 || c.Middle.Y < south || c.Box.BottomRight.X < from-30 ||
			c.Box.TopLeft.X > to+30 {
			continue
		}
		for _, nb := range c.Neighbours {
			if o := byID[nb.ID]; o == nil || roadsCell(o) || o.Walled {
				continue
			}
			lo := min(nb.Portal[0].X, nb.Portal[1].X)
			hi := max(nb.Portal[0].X, nb.Portal[1].X)
			if hi > from && lo < to {
				t.Errorf("the road's cell %d meets the ground's %d across the row, from %v to %v",
					c.ID, nb.ID, nb.Portal[0], nb.Portal[1])
			}
			if lo >= to && lo < to+30 || hi <= from && hi > from-30 {
				past++
			}
			along++
		}
	}
	if past == 0 {
		t.Errorf("no road's cell by the row meets the ground past its ends, %d links in all",
			along)
	}
}

// A road's end a building stands across is no way onto the ground past it: the walker sent on
// past it walked into the wall (Funchal's house over a pavement's end).
func TestARoadsEndMeetsTheGroundPastTheBuildingsAcrossItAlone(t *testing.T) {
	// two spurs north off the residential road, a house across the whole of the first's end,
	// another across the west half of the second's
	const spurs = `{"type": "Feature", "id": "spur/1", "properties": {"highway": "residential"},
		"geometry": {"type": "LineString", "coordinates": [[300, 296], [300, 400]]}},
	{"type": "Feature", "id": "spur/2", "properties": {"highway": "residential"},
		"geometry": {"type": "LineString", "coordinates": [[520, 296], [520, 400]]}},
	{"type": "Feature", "id": "across", "properties": {"building": "house"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[285, 400.3], [315, 400.3], [315, 412], [285, 412], [285, 400.3]]]}},
	{"type": "Feature", "id": "half", "properties": {"building": "house"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[505, 400.3], [520, 400.3], [520, 412], [505, 412], [505, 400.3]]]}},
	`
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		at := bytes.Index(data, []byte(`{"type":"Feature"`))
		return slices.Concat(data[:at], []byte(spurs), data[at:])
	})
	cells := cellsKept(t, dir)
	byID := map[uint32]*mapfile.Cell{}
	for i := range cells {
		byID[cells[i].ID] = &cells[i]
	}
	// the world's y runs south: the spurs end at 192, the houses from 191.7 north
	const end = 592 - 400
	open := 0
	for i := range cells {
		c := &cells[i]
		if c.Stretch < 0 || c.Box.TopLeft.Y > end+1 {
			continue
		}
		for _, nb := range c.Neighbours {
			if o := byID[nb.ID]; o == nil || roadsCell(o) || o.Walled {
				continue
			}
			a, b := nb.Portal[0], nb.Portal[1]
			if f32.Abs(a.Y-end) > 0.5 || f32.Abs(b.Y-end) > 0.5 {
				continue
			}
			lo, hi := min(a.X, b.X), max(a.X, b.X)
			if hi > 285 && lo < 315 || hi > 505 && lo < 520 {
				t.Errorf("the road's cell %d meets the ground's %d across a house, from %v to %v",
					c.ID, nb.ID, a, b)
			}
			if lo >= 520 {
				open++
			}
		}
	}
	if open == 0 {
		t.Error("the second spur's end meets the ground nowhere past the house across its half")
	}
}

func TestABankGivesWayUnderAnothersSurfaceAndAVergeUnderAFootwaysAlone(t *testing.T) {
	area := func(m *onMesh, k Kind) (sum float32) {
		for t := range m.kinds {
			if p := m.pos[9*t : 9*t+9]; m.kinds[t] == k {
				sum += f32.Abs((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1])) / 2
			}
		}
		return sum
	}
	// a road's bank and verge over the square from 0 to 4, another's surface over its east half
	lay := func(rank int) *onMesh {
		m := &onMesh{}
		for _, k := range [2]Kind{Roadside, Verge} {
			m.band(k, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
		}
		m.take(geom.NewVec(2, -1), geom.NewVec(5, -1), geom.NewVec(5, 5), geom.NewVec(2, 5))
		m.yield([]laidBy{{tris: [2]int{0, 4}}, {tris: [2]int{4, 4}, taken: [2]int{0, 1},
			rank: rank}})
		return m
	}
	road := lay(0)
	if got := area(road, Roadside); f32.Abs(got-8) > 0.01 {
		t.Fatalf("%g m² of a bank of 16 left under a road's surface over half of it", got)
	}
	if got := area(road, Verge); f32.Abs(got-16) > 0.01 {
		t.Fatalf("%g m² of a verge of 16 left under another road's surface", got)
	}
	if got := area(lay(1), Verge); f32.Abs(got-8) > 0.01 {
		t.Fatalf("%g m² of a verge of 16 left under a footway's surface over half of it", got)
	}
	// what is left narrower than a sliver's width is left out
	m := &onMesh{}
	m.band(Roadside, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
	m.take(geom.NewVec(0.01, -1), geom.NewVec(5, -1), geom.NewVec(5, 5), geom.NewVec(0.01, 5))
	m.yield([]laidBy{{tris: [2]int{0, 2}}, {tris: [2]int{2, 2}, taken: [2]int{0, 1}}})
	if got := area(m, Roadside); got != 0 {
		t.Fatalf("%g m² of a bank left as a sliver a centimetre wide", got)
	}
	// a strip a sliver itself is no sliver left of a cut: left out, it was a slit in its surface
	m = &onMesh{}
	m.band(Roadside, corner3{0, 0, 1}, corner3{8, 0, 1}, corner3{8, 0.03, 1},
		corner3{0, 0.03, 1})
	m.take(geom.NewVec(6, -1), geom.NewVec(9, -1), geom.NewVec(9, 1), geom.NewVec(6, 1))
	m.yield([]laidBy{{tris: [2]int{0, 2}}, {tris: [2]int{2, 2}, taken: [2]int{0, 1}}})
	if got := area(m, Roadside); f32.Abs(got-0.18) > 0.005 {
		t.Fatalf("%g m² left of a strip 3 cm wide and 8 m long with another's surface over "+
			"its last 2 m, want 0.18", got)
	}
}

func TestAGroundGivesWayUnderAnotherRoadsFirmerGroundAndItsKerbWithIt(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	area := func(m *onMesh, k Kind, from, to int) (sum float32) {
		for t := from; t < to; t++ {
			if p := m.pos[9*t : 9*t+9]; m.kinds[t] == k {
				sum += f32.Abs((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1])) / 2
			}
		}
		return sum
	}
	faces := func(m *onMesh, x float32) (n int) {
		for t := range m.kinds {
			if p := m.pos[9*t : 9*t+9]; stepFace(p) && p[0] == x && p[3] == x && p[6] == x {
				n++
			}
		}
		return n
	}
	// one road's verge, square and pavement over the square from 0 to 4, a kerb's face along
	// x = 1 and along x = 3, another's carriageway over its east half
	m := &onMesh{}
	for _, k := range [3]Kind{Verge, Square, Pavement} {
		m.band(k, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
	}
	for _, x := range [2]float32{1, 3} {
		m.kerb(at(x, 0), at(x, 4), [2]float32{1, 1}, [2]float32{1.1, 1.1}, true)
	}
	first := len(m.kinds)
	m.band(Carriageway, corner3{2, -1, 1}, corner3{5, -1, 1}, corner3{5, 5, 1}, corner3{2, 5, 1})
	by := []laidBy{{tris: [2]int{0, first}}, {tris: [2]int{first, len(m.kinds)}}}
	m.yield(by)
	for _, k := range [3]Kind{Verge, Square, Pavement} {
		if got := area(m, k, by[0].tris[0], by[0].tris[1]); f32.Abs(got-8) > 0.01 {
			t.Fatalf("%g m² of kind %d of 16 left under another's carriageway over half of it",
				got, k)
		}
	}
	if got := area(m, Carriageway, by[1].tris[0], by[1].tris[1]); f32.Abs(got-18) > 0.01 {
		t.Fatalf("%g m² of a carriageway of 18 left over another road's pavement", got)
	}
	if faces(m, 1) != 2 || faces(m, 3) != 0 {
		t.Fatalf("%d triangles of a kerb's face left clear of the carriageway, %d under it",
			faces(m, 1), faces(m, 3))
	}
	// a verge left by a carriageway 0.4 m under it meets it at its height and is back at its
	// own 1.6 m off, a pavement and a square's ground stand
	for _, k := range [3]Kind{Verge, Pavement, Square} {
		m = &onMesh{}
		m.band(k, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
		m.band(Carriageway, corner3{2, -1, 0.6}, corner3{5, -1, 0.6}, corner3{5, 5, 0.6},
			corner3{2, 5, 0.6})
		by = []laidBy{{tris: [2]int{0, 2}}, {tris: [2]int{2, 4}}}
		m.yield(by)
		back := 0
		for tr := by[0].tris[0]; tr < by[0].tris[1]; tr++ {
			for v := range 3 {
				x, z := m.pos[9*tr+3*v], m.pos[9*tr+3*v+2]
				want := float32(1)
				if k == Verge && x > 0.4 {
					want = 1 - 0.4*(x-0.4)/1.6
				}
				if x > 2.001 || f32.Abs(z-want) > 0.001 {
					t.Fatalf("a corner of kind %d at x %g stands at %g", k, x, z)
				}
				if f32.Abs(x-0.4) < 0.001 {
					back++
				}
			}
		}
		if (back > 0) != (k == Verge) {
			t.Fatalf("kind %d sloping to a carriageway's edge is parted %d times 1.6 m off it",
				k, back)
		}
	}
	// of two roads' carriageways and of their verges the one laid later gives way
	m = &onMesh{}
	for _, k := range [2]Kind{Carriageway, Verge} {
		m.band(k, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
	}
	for _, k := range [2]Kind{Carriageway, Verge} {
		m.band(k, corner3{2, -1, 1}, corner3{5, -1, 1}, corner3{5, 5, 1}, corner3{2, 5, 1})
	}
	by = []laidBy{{tris: [2]int{0, 4}}, {tris: [2]int{4, 8}}}
	m.yield(by)
	for o, want := range [2][2]float32{{16, 8}, {10, 10}} {
		lane := area(m, Carriageway, by[o].tris[0], by[o].tris[1])
		verge := area(m, Verge, by[o].tris[0], by[o].tris[1])
		if f32.Abs(lane-want[0]) > 0.01 || f32.Abs(verge-want[1]) > 0.01 {
			t.Fatalf("road %d: %g m² of its carriageway and %g of its verge left, of %v", o,
				lane, verge, want)
		}
	}
}

func TestAPaintedLineGoesWithTheGroundItIsPaintedOn(t *testing.T) {
	const paint = 0.02
	// a carriageway over the square from 0 to 4 at 1 m, a line across it along y = 2, and
	// another's laid first over its east half, high over it: within a kerb's height the line
	// goes on over the other's, higher it ends with its own
	lay := func(high float32) (*onMesh, []laidBy) {
		m := &onMesh{offMesh: offMesh{paint: paint}}
		m.band(Carriageway, corner3{2, -1, high}, corner3{5, -1, high}, corner3{5, 5, high},
			corner3{2, 5, high})
		m.band(Carriageway, corner3{0, 0, 1}, corner3{4, 0, 1}, corner3{4, 4, 1}, corner3{0, 4, 1})
		x := geom.NewVec(0, 1)
		m.line(corner3{0, 1.9, 1 + paint}, corner3{4, 1.9, 1 + paint}, corner3{4, 2.1, 1 + paint},
			corner3{0, 2.1, 1 + paint}, x, x)
		by := []laidBy{{tris: [2]int{0, 2}}, {tris: [2]int{2, 6}}}
		m.yield(by)
		return m, by
	}
	for _, high := range [2]float32{1.2, 1.5} {
		m, by := lay(high)
		var area float32
		for tr := by[1].tris[0]; tr < by[1].tris[1]; tr++ {
			if !m.lines[tr] {
				if m.kinds[tr] == Crossing {
					t.Fatalf("a piece of a line cut is no line's, the other %g m up", high)
				}
				continue
			}
			p := m.pos[9*tr : 9*tr+9]
			area += f32.Abs((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1])) / 2
			for v := range 3 {
				at := geom.NewVec(p[3*v], p[3*v+1])
				// the carriageway under it meets the other's 0.2 m up within 1 m of its edge
				want := float32(1)
				if high == 1.2 && at.X > 1 {
					want += 0.2 * min(at.X-1, 1)
				}
				if high == 1.5 && at.X > 2.001 || f32.Abs(p[3*v+2]-want-paint) > 0.001 {
					t.Fatalf("a line's corner at %v stands at %g, its ground at %g", at,
						p[3*v+2], want)
				}
				up := m.up[9*tr+3*v : 9*tr+3*v+3]
				out := f32.Abs(up[1])
				if on := f32.Abs(at.Y-2) > 0.099; up[0] != 0 || up[2] != 0 || on != (out > 0.99) {
					t.Fatalf("a line's corner at %v tells the way out %v", at, up)
				}
			}
		}
		want := float32(0.8)
		if high == 1.5 {
			want = 0.4
		}
		if f32.Abs(area-want) > 0.001 {
			t.Fatalf("%g m² of a line of 0.8 left, the other carriageway %g m up", area, high)
		}
	}
}

// Two carriageways of a dual road drawn nearer than their widths (Funchal's VR1) overlap at
// heights apart, the bank of neither standing between them: seen from the lower, the sky showed
// under the higher one's edge.
func TestTwoRoadsSideBySideAtHeightsApartHaveAFaceBetweenThem(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	// along x, 8 m wide, the north one from -4 to 4 1.2 m over the south one from 3 to 11, the
	// ground between them at their mean
	bed := func(y, h float32) site.Bed {
		out := [2]geom.Vec{at(0, -1), at(0, 1)}
		return site.Bed{
			Stretch: -1, Junction: -1, Footway: -1,
			Bands:  []site.Band{{Kind: site.Lane}},
			Banked: [2]bool{true, true},
			Sections: []site.Section{
				{At: []geom.Vec{at(0, y-4), at(0, y+4)}, Height: h, Out: out},
				{At: []geom.Vec{at(20, y-4), at(20, y+4)}, Height: h, Out: out},
			},
		}
	}
	beds := []site.Bed{bed(0, 11.2), bed(7, 10)}
	ground := func(geom.Vec) (float32, bool) { return 10.6, true }
	m := &onMesh{}
	var by []laidBy
	for i := range beds {
		l := laidBy{tris: [2]int{len(m.kinds)}, taken: [2]int{len(m.taken)}}
		m.bed(&beds[i], ground)
		l.tris[1], l.taken[1] = len(m.kinds), len(m.taken)
		by = append(by, l)
	}
	m.yield(by)
	m.steps(by)
	// from an eye over the south one's middle, looking north at the north one as far as it
	// is wide
	eye := [3]float64{10, 7, 11.7}
	type v3 = [3]float64
	sub := func(a, b v3) v3 { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	cross := func(a, b v3) v3 {
		return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	dot := func(a, b v3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	hit := func(d v3) bool {
		for k := range m.kinds {
			var p [3]v3
			for v := range 3 {
				for c := range 3 {
					p[v][c] = float64(m.pos[9*k+3*v+c])
				}
			}
			e1, e2 := sub(p[1], p[0]), sub(p[2], p[0])
			q := cross(d, e2)
			det := dot(e1, q)
			if math.Abs(det) < 1e-12 {
				continue
			}
			s := sub(eye, p[0])
			u, r := dot(s, q)/det, cross(s, e1)
			v := dot(d, r) / det
			if u >= 0 && v >= 0 && u+v <= 1 && dot(e2, r)/det > 0 {
				return true
			}
		}
		return false
	}
	for x := -0.4; x <= 0.4; x += 0.2 {
		for pitch := 6.0; pitch <= 30; pitch += 1 {
			down := math.Tan(pitch * math.Pi / 180)
			if !hit(v3{x, -1, -down}) {
				t.Fatalf("looking north from the lower road, %g degrees down, %g across, the "+
					"eye sees under the higher one's edge", pitch, x)
			}
		}
	}
}

// TestACrossingOnRoadsLaidAsBandsIsACellOfItsKindBetweenItsRoadsAndItsPavements holds a
// crossing a map draws across a road laid as bands: the carriageway between its lines a cell
// of the crossing's kind, the road's own cells its neighbours along and its pavements' either
// side, and its stripes painted across in the lane lines' place.
func TestACrossingOnRoadsLaidAsBandsIsACellOfItsKindBetweenItsRoadsAndItsPavements(
	t *testing.T) {
	worked, dir := bakedBandsWith(t, "testdata/decks", false,
		func(name string, data []byte) []byte {
			switch name {
			case "level.yaml":
				return bytes.Replace(data, []byte("  residential:"),
					[]byte("  crossing: {lane: 4}\n  residential:"), 1)
			case "features.geojson":
				return bytes.Replace(data, []byte(`"features": [`), []byte(`"features": [
{"type":"Feature","id":"way/90","properties":{"highway":"footway","footway":"crossing"},`+
					`"geometry":{"type":"LineString","coordinates":[[100,286],[100,306]]}},`), 1)
			}
			return data
		})
	if n := len(worked.Roads.Crossings); n != 1 {
		t.Fatalf("%d crossings of one drawn across a road: %+v", n, worked.Roads.Crossed)
	}
	cells := cellsKept(t, dir)
	var found []int
	for i := range cells {
		if cells[i].Kind == uint8(site.Crossing) {
			found = append(found, i)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d cells of a crossing's kind", len(found))
	}
	c := &cells[found[0]]
	if d := c.Middle.Sub(geom.NewVec(100, 296)); f32.Hypot(d.X, d.Y) > 1 ||
		c.Box.BottomRight.X-c.Box.TopLeft.X > 4.5 || c.Box.BottomRight.Y-c.Box.TopLeft.Y < 5.5 {
		t.Fatalf("the crossing's cell lies about %v in %v", c.Middle, c.Box)
	}
	lanes, pavements := 0, 0
	for _, nb := range c.Neighbours {
		switch o := &cells[nb.ID]; {
		case o.Kind == uint8(site.Lane) && o.Stretch == c.Stretch:
			lanes++
		case o.Kind == uint8(site.Pavement) && o.Stretch == c.Stretch:
			pavements++
		}
	}
	if lanes != 2 || pavements != 2 {
		t.Fatalf("the crossing's cell has %d of its road's cells and %d of its pavements' "+
			"its neighbours", lanes, pavements)
	}
	on := site.OnGround(worked.Roads, func(geom.Vec) float32 { return 0 }, nil)
	for i := range on.Beds {
		b := &on.Beds[i]
		if len(b.Zebras) == 0 {
			continue
		}
		z := b.Zebras[0]
		stripes := 0
		from, to := b.Sections[z.From].At[0].X, b.Sections[z.To].At[0].X
		within := func(p, q corner3) bool {
			return min(p[0], q[0]) >= min(from, to)-0.01 && max(p[0], q[0]) <= max(from, to)+0.01
		}
		paintLines(b, paintOver, func(p, q, _, s corner3, x, _ geom.Vec) {
			if f32.Abs(f32.Hypot(x.X, x.Y)-1) > 1e-3 {
				t.Fatalf("a line's way across it %v, no unit's", x)
			}
			if !within(p, q) {
				return
			}
			// a stripe of the crossing, painted as a line is
			if wide := f32.Abs(s[1] - p[1]); f32.Abs(wide-0.5) > 0.01 {
				t.Fatalf("a stripe %g m wide", wide)
			}
			stripes++
		})
		if pieces := z.To - z.From; stripes != 6*pieces {
			t.Fatalf("%d stripes across a carriageway of 6 m, in %d pieces along", stripes,
				pieces)
		}
		return
	}
	t.Fatal("no bed with a crossing on it")
}

func TestTheGroundIsDrawnToABankWhereItIsCutShortOfItsFoot(t *testing.T) {
	var m onMesh
	a := bankEnd{rim: corner3{0, 0, 10}, foot: corner3{0, 3, 12}, cut: geom.NewVec(0, 1.5)}
	c := bankEnd{rim: corner3{4, 0, 10}, foot: corner3{4, 3, 13}, cut: geom.NewVec(4, 2)}
	m.footed(a, c)
	if len(m.feet) != 1 {
		t.Fatalf("%d lines the ground is drawn to along a bank's foot, want 1", len(m.feet))
	}
	for q, want := range [2]corner3{{0, 1.5, 11}, {4, 2, 12}} {
		got := m.feet[0][q]
		if got[0] != want[0] || got[1] != want[1] || f32.Abs(got[2]-want[2]) > 1e-4 {
			t.Errorf("the ground cut at %v is drawn to %v, want the bank's own height there, %v",
				want[:2], got, want)
		}
	}
	// a wall stands at the edge itself: the ground cut there is the edge's to draw
	m = onMesh{}
	m.footed(a, bankEnd{rim: corner3{4, 0, 10}, foot: corner3{4, 0.1, 9}, cut: geom.NewVec(4, 0)})
	if len(m.feet) != 0 {
		t.Errorf("%d lines the ground is drawn to along a wall, want none", len(m.feet))
	}
}

func TestAFloorLiesUnderWhatStandsOnTheGroundUnderItsLowestBandDrawnAsIt(t *testing.T) {
	at := func(x, y float32) geom.Vec { return geom.NewVec(x, y) }
	on := &site.On{
		Beds: []site.Bed{{
			Bands: []site.Band{{Kind: site.Pavement, Lift: 0.12}, {Kind: site.Lane}},
			Sections: []site.Section{
				{At: []geom.Vec{at(0, 0), at(2, 0), at(8, 0)}, Height: 10},
				{At: []geom.Vec{at(0, 20), at(2, 20), at(8, 20)}, Height: 12},
			},
		}},
		Plazas: []site.Plaza{{
			Kind:    site.Square,
			Outline: []geom.Vec{at(20, 0), at(30, 0), at(30, 10)},
			Middle:  [][3]geom.Vec{{at(20, 0), at(30, 0), at(30, 10)}},
			Highs:   [][3]float32{{5, 5, 6}},
		}},
	}
	box := geom.NewAABB(at(-10, -10), at(40, 40))
	floor, kinds := floored(on, box)
	if len(floor) != 3*9 {
		t.Fatalf("the floor has %d triangles, want two under the bed and the square's one",
			len(floor)/9)
	}
	if want := []Kind{Carriageway, Carriageway, Square}; !slices.Equal(kinds, want) {
		t.Errorf("the floor is drawn as %v, want %v: a bed's as its middle band, a square's "+
			"as the square", kinds, want)
	}
	for v := range len(floor) / 3 {
		x, y, z := floor[3*v], floor[3*v+1], floor[3*v+2]
		want := 10 + y/10 - onUnder
		if x >= 20 {
			want = 5 + y/10 - onUnder
		}
		if (x != 0 && x != 8 && x < 20) || f32.Abs(z-want) > 1e-4 {
			t.Errorf("a corner of the floor at %g, %g stands %g high, want %g at a side", x, y,
				z, want)
		}
	}
	if far, _ := floored(on, geom.NewAABB(at(100, 100), at(200, 200))); len(far) != 0 {
		t.Errorf("a box nothing stands in is floored with %d triangles", len(far)/9)
	}
}

// A window laid its roads 40 m past its core, while a triangle of its ground touching a square's
// band ran further at a coarse level: over a road of the window beside it, which never cut it.
func TestRoadsAreLaidAsFarAsTheTrianglesASquareKeepsReach(t *testing.T) {
	core := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(256, 256))
	squares := []geom.AABB{core}
	s := lib.Mesh{Positions: []float32{
		// touching the square's band at 270, running 90 m past it
		100, 270, 0, 140, 350, 0, 60, 360, 0,
		// past the band
		300, 300, 0, 400, 300, 0, 350, 380, 0,
		// within
		10, 10, 0, 50, 10, 0, 30, 40, 0,
	}}
	want := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(256, 360))
	if got := reachOf(s, core, squares); got != want {
		t.Errorf("the squares' triangles reach %v, want %v", got, want)
	}
}

func TestNoGroundOfASquaresMeshLiesOverACarriagewayOfTheSquareBesideIt(t *testing.T) {
	// a road 70 m off the windows' border at 512, along it
	more := `,
{"type":"Feature","id":"way/8","properties":{"highway":"residential"},"geometry":` +
		`{"type":"LineString","coordinates":[[230,150],[390,150]]}}
]}`
	_, dir := bakedBandsWith(t, "testdata/decks", false, func(name string, data []byte) []byte {
		if name != "features.geojson" {
			return data
		}
		end := bytes.LastIndex(data, []byte("]}"))
		return append(bytes.TrimRight(data[:end], "\n"), more...)
	})
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	type tri [3][3]float32
	for _, want := range []uint8{uint8(lod.L3), uint8(lod.L4)} {
		var roads, driven []tri
		var ground []tri
		for i := range 9 {
			g, err := level.GroundOf(0, i%3, i/3)
			if err != nil || g == nil {
				t.Fatalf("the tile %d, %d: %v, %v", i%3, i/3, g, err)
			}
			for k := range g.Meshes {
				m := &g.Meshes[k]
				if m.Finest > want || m.Coarsest < want {
					continue
				}
				if err := g.Read(k); err != nil {
					t.Fatal(err)
				}
				for at := 0; at+3 <= len(m.Indices); at += 3 {
					var x tri
					var kind uint8
					var mid [3]float32
					// a triangle of the roads may end at a corner of the ground's own
					own := true
					for c := range 3 {
						v := g.Vertex(m, int(m.Indices[at+c]))
						x[c], kind = [3]float32{v.At.X, v.At.Y, v.Height}, v.Kind
						own = own && Kind(v.Kind) == Ground
						for d := range 3 {
							mid[d] += x[c][d] / 3
						}
					}
					in := mid[0] >= m.Square.TopLeft.X && mid[0] < m.Square.BottomRight.X &&
						mid[1] >= m.Square.TopLeft.Y && mid[1] < m.Square.BottomRight.Y
					switch {
					case Kind(kind) == Carriageway:
						driven = append(driven, x)
						if in {
							roads = append(roads, x)
						}
					case own:
						ground = append(ground, x)
					}
				}
			}
		}
		if len(roads) == 0 {
			t.Fatalf("no carriageway at L%d", want)
		}
		middle := func(x tri) (mid [3]float32) {
			for c := range 3 {
				for d := range 3 {
					mid[d] += x[c][d] / 3
				}
			}
			return mid
		}
		// the floor under a road is drawn as its carriageway and is none: it lies under one
		// somewhere, from side to side of the road
		floor := func(x tri) bool {
			mid := middle(x)
			for c := range 3 {
				at := [2]float32{x[c][0] + (mid[0]-x[c][0])/5, x[c][1] + (mid[1]-x[c][1])/5}
				for _, d := range driven {
					low, _ := heightOver(x, at[0], at[1])
					if h, ok := heightOver(d, at[0], at[1]); ok && h > low+onUnder/2 {
						return true
					}
				}
			}
			return false
		}
		under := 0
		for _, x := range roads {
			if floor(x) {
				continue
			}
			r := middle(x)
			for _, g := range ground {
				if h, ok := heightOver(g, r[0], r[1]); ok && h > r[2]+0.05 {
					under++
					break
				}
			}
		}
		if under > 0 {
			t.Errorf("at L%d the ground lies over %d of the carriageways' %d triangles", want,
				under, len(roads))
		}
	}
}

// heightOver is the height of a triangle over a place within it
func heightOver(p [3][3]float32, x, y float32) (float32, bool) {
	d := (p[1][1]-p[2][1])*(p[0][0]-p[2][0]) + (p[2][0]-p[1][0])*(p[0][1]-p[2][1])
	if d == 0 {
		return 0, false
	}
	a := ((p[1][1]-p[2][1])*(x-p[2][0]) + (p[2][0]-p[1][0])*(y-p[2][1])) / d
	b := ((p[2][1]-p[0][1])*(x-p[2][0]) + (p[0][0]-p[2][0])*(y-p[2][1])) / d
	if a < 0 || b < 0 || a+b > 1 {
		return 0, false
	}
	return a*p[0][2] + b*p[1][2] + (1-a-b)*p[2][2], true
}

func TestAPaintedLinesEdgesTellTheirWaysOutAcrossItOnTheGroundAndOnADeck(t *testing.T) {
	_, dir := bakedBandsWith(t, "testdata/decks", false, nil)
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lines, over := 0, 0
	for i := range 9 {
		g, err := level.GroundOf(0, i%3, i/3)
		if err != nil || g == nil {
			t.Fatalf("the tile %d, %d: %v, %v", i%3, i/3, g, err)
		}
		for k := range g.Meshes {
			m := &g.Meshes[k]
			if err := g.Read(k); err != nil {
				t.Fatal(err)
			}
			var painted, ground [][3]mapfile.GroundVertex
			for at := 0; at+3 <= len(m.Indices); at += 3 {
				var vs [3]mapfile.GroundVertex
				var mid geom.Vec
				for c := range 3 {
					vs[c] = g.Vertex(m, int(m.Indices[at+c]))
					mid = mid.Add(mul(vs[c].At, 1.0/3))
				}
				if !vs[0].Line {
					if vs[1].Line || vs[2].Line {
						t.Fatalf("a triangle at %v a line's in part", mid)
					}
					if k := Kind(vs[0].Kind); k == Carriageway || k == CarPark {
						ground = append(ground, vs)
					}
					continue
				}
				painted = append(painted, vs)
				if m.Finest > uint8(lod.L3) || Kind(vs[0].Kind) != Crossing {
					t.Fatalf("a line of the kind %d in a mesh from L%d", vs[0].Kind, m.Finest)
				}
				lines++
				// 20 m up is the bridge's deck alone
				if vs[0].Height > 20 {
					over++
				}
				for _, v := range vs {
					out := geom.NewVec(v.Up[0], v.Up[1])
					if f32.Abs(v.Up[2]) > 0.02 || f32.Abs(f32.Hypot(out.X, out.Y)-1) > 0.02 {
						t.Fatalf("a line's corner at %v tells the way out %v", v.At, v.Up)
					}
					// a corner stands a third of the line's width off its triangle's middle
					// at the least, the way it tells
					d := v.At.Sub(mid)
					if across := d.X*out.X + d.Y*out.Y; across < paintWide/3-0.01 {
						t.Fatalf("a line's corner at %v, %v off its triangle's middle, tells "+
							"the way out %v", v.At, d, out)
					}
				}
			}
			// no ground it is painted on stands over a line's middle
			for _, l := range painted {
				mid := mul(l[0].At.Add(l[1].At).Add(l[2].At), 1.0/3)
				high := (l[0].Height + l[1].Height + l[2].Height) / 3
				for _, vs := range ground {
					h := holding{ring: [3]geom.Vec{vs[0].At, vs[1].At, vs[2].At},
						high: [3]float32{vs[0].Height, vs[1].Height, vs[2].Height}}
					wound := (h.ring[1].X-h.ring[0].X)*(h.ring[2].Y-h.ring[0].Y) -
						(h.ring[1].Y-h.ring[0].Y)*(h.ring[2].X-h.ring[0].X)
					if wound < 0 {
						h.ring[1], h.ring[2] = h.ring[2], h.ring[1]
						h.high[1], h.high[2] = h.high[2], h.high[1]
					}
					if f32.Abs(wound) < 0.01 || !ringHolds(h.ring[:], mid, 0) {
						continue
					}
					if under := h.height(mid); under > high+0.001 && under < high+0.1 {
						t.Fatalf("a line's middle at %v, %g high, lies under its ground, %g high",
							mid, high, under)
					}
				}
			}
		}
	}
	if lines == 0 || over == 0 {
		t.Fatalf("%d triangles of lines, %d of them on a deck", lines, over)
	}
}

func TestTheGroundIsDrawnToARoadsEdgeItLiesNearAndAWallAndABankStandAtOneFarOff(t *testing.T) {
	ground := func(geom.Vec) (float32, bool) { return 0, true }
	end := func(x float32, z float32) bankEnd {
		e := bankEnd{rim: corner3{x, 0, z}, out: geom.NewVec(0, 1)}
		e.foot, e.cut = footOf(ground, geom.NewVec(x, 0), e.out, z)
		return e
	}
	for _, c := range []struct {
		name string
		// how far over the ground the road's edge stands
		over       float32
		wall, bank bool
		// whether the ground is drawn to the edge
		met bool
		// how high the wall's stone and the bank reach at the most
		wallTop, bankTop float32
	}{
		{"the ground near the edge", 0.1, false, false, true, 0, 0},
		{"the road a step over the ground", 0.4, false, false, true, 0, 0},
		{"the ground a step over the road", -0.4, false, false, true, 0, 0},
		{"the road high over the ground", 1.5, true, true, false, 1.5, 1.5 - edgeWallMost},
		{"the ground high over the road", -1.5, true, true, false, edgeWallMost - 1.5, bankOver},
	} {
		m := onMesh{}
		m.bank(ground, end(0, c.over), end(8, c.over))
		tops := map[Kind]float32{}
		for q, k := range m.kinds {
			top, seen := tops[k]
			for v := range 3 {
				if z := m.pos[9*q+3*v+2]; !seen || z > top {
					top, seen = z, true
				}
			}
			tops[k] = top
		}
		wallTop, wall := tops[Pavement]
		bankTop, bank := tops[Roadside]
		if met := len(m.meets) > 0; met != c.met {
			t.Errorf("%s: the ground drawn to the edge %v, want %v", c.name, met, c.met)
		}
		if wall != c.wall || bank != c.bank {
			t.Errorf("%s: a wall %v, a bank %v, want %v and %v", c.name, wall, bank, c.wall,
				c.bank)
			continue
		}
		if wall && f32.Abs(wallTop-c.wallTop) > 1e-4 {
			t.Errorf("%s: the wall's top %v, want %v", c.name, wallTop, c.wallTop)
		}
		if bank && f32.Abs(bankTop-c.bankTop) > 0.02 {
			t.Errorf("%s: the bank's top %v, want %v", c.name, bankTop, c.bankTop)
		}
		if (len(m.taken) > 0) != c.bank {
			t.Errorf("%s: %d pieces of the ground taken, want some under a bank alone", c.name,
				len(m.taken))
		}
	}
}

func TestALowWallIsToldWhereTheGroundCrossesTheRoadsEdge(t *testing.T) {
	// the ground falls along the edge from over it to under it
	ground := func(at geom.Vec) (float32, bool) { return 1.2 - 0.3*at.X, true }
	end := func(x float32) bankEnd {
		e := bankEnd{rim: corner3{x, 0, 0}, out: geom.NewVec(0, 1)}
		e.foot, e.cut = footOf(ground, geom.NewVec(x, 0), e.out, 0)
		return e
	}
	m := onMesh{}
	m.bank(ground, end(0), end(8))
	if !slices.Contains(m.kinds, Pavement) {
		t.Fatal("no wall stands at an edge the ground lies 1.2 m off")
	}
	for q, k := range m.kinds {
		if k != Pavement {
			continue
		}
		for v := range 3 {
			x, z := m.pos[9*q+3*v], m.pos[9*q+3*v+2]
			g, _ := ground(geom.NewVec(x, 0))
			if z > max(g, 0)+wallOver+1e-3 {
				t.Errorf("the wall stands %v high at %v, over the road and the ground at %v", z,
					x, g)
			}
		}
	}
}

func TestATriangleOfTheGroundTooThinToCutGoesWithTheGroundItLiesIn(t *testing.T) {
	// two pieces taken side by side, a sliver of the ground standing on edge along their seam,
	// one within the first and one as thin out in the open
	ring := func(x0, x1 float32) taken {
		return taken{ring: []geom.Vec{geom.NewVec(x0, 0), geom.NewVec(x1, 0), geom.NewVec(x1, 8),
			geom.NewVec(x0, 8)}, order: []int{0, 1, 2, 3}}
	}
	s := lib.Mesh{
		Positions: []float32{
			4, 1, 0, 4, 1.2, 0, 4.001, 7, 1,
			2, 1, 0, 2, 1.2, 0, 2.001, 7, 1,
			20, 1, 0, 20, 1.2, 0, 20.001, 7, 1,
		},
		Tags: []uint64{0, 0, 0},
	}
	cut, _ := cutAway(s, nil, []taken{ring(0, 4), ring(4, 8)})
	if cut.Triangles() != 1 || cut.Positions[0] != 20 {
		t.Errorf("%d triangles left of a sliver along a seam of what is taken, one within it "+
			"and one in the open, the first at %v, want the open one alone", cut.Triangles(),
			cut.Positions[:3])
	}
}

func TestTheGroundCutAlongAnEdgeItIsDrawnToLiesAsHighAsTheEdge(t *testing.T) {
	// a triangle of the ground with a side on the edge from (0, 0) to (8, 0), and one off it
	s := lib.Mesh{Positions: []float32{
		0, 0, 1, 8, 0, 1.2, 4, 3, 1.1,
		0, 2, 1, 8, 2, 1.2, 4, 5, 1.1,
	}, Tags: []uint64{0, 0}}
	s, _ = met(s, nil, [][2]corner3{{{0, 0, 2}, {8, 0, 4}}}, meetPasses)
	want := []float32{2, 4, 1.1, 1, 1.2, 1.1}
	for v, z := range want {
		if got := s.Positions[3*v+2]; f32.Abs(got-z) > 1e-5 {
			t.Errorf("the corner %d lies %v high, want %v", v, got, z)
		}
	}
}

func TestAGroundDrawnToAnEdgeIsTornAlongNoEdgeOfItsOwn(t *testing.T) {
	// the edge from (0, 0) to (2, 0): two triangles of the ground end on it, one passes it
	// whole with no corner on it, and one's edge from the edge's end holds another's corner
	s := lib.Mesh{Positions: []float32{
		0, 0, 1, 2, 0, 1, 1, 2, 1,
		2, 0, 1, 4, 0, 1, 3, 2, 1,
		2, 0, 1, 2.5, 1, 1, 1, 2, 1,
		2.5, 1, 1, 3, 2, 1, 1, 2, 1,
		-2, 0, 1, 2, -4, 1, 6, 0, 1,
	}, Tags: []uint64{1, 2, 3, 4, 5}}
	kinds := []Kind{Ground, Ground, Ground, Ground, Square}
	s, kinds = met(s, kinds, [][2]corner3{{{0, 0, 1.3}, {2, 0, 1.3}}}, meetPasses)
	if n := s.Triangles(); n != 9 || len(kinds) != 9 || len(s.Tags) != 9 {
		t.Fatalf("%d triangles, %d kinds, %d tags, want 9 of each: the one passing the edge "+
			"in four, the one holding another's corner in two", n, len(kinds), len(s.Tags))
	}
	squares := 0
	for q, k := range kinds {
		if k == Square {
			squares++
			if s.Tags[q] != 5 {
				t.Errorf("a piece of the square's triangle is tagged %d, want 5", s.Tags[q])
			}
		}
	}
	if squares != 4 {
		t.Errorf("%d pieces of the square's triangle, want 4", squares)
	}
	for v := range 3 * s.Triangles() {
		p := s.Positions[3*v : 3*v+3]
		if p[1] == 0 && p[0] >= 0 && p[0] <= 2 && f32.Abs(p[2]-1.3) > 1e-5 {
			t.Errorf("a corner at %v on the edge lies %v high, want 1.3", p[:2], p[2])
		}
		for q := range s.Triangles() {
			for e := range 3 {
				a := s.Positions[9*q+3*e : 9*q+3*e+3]
				b := s.Positions[9*q+3*((e+1)%3) : 9*q+3*((e+1)%3)+3]
				dx, dy := b[0]-a[0], b[1]-a[1]
				l := dx*dx + dy*dy
				along := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / l
				if along <= 0.001 || along >= 0.999 ||
					f32.Abs((p[0]-a[0])*dy-(p[1]-a[1])*dx) > 0.001 {
					continue
				}
				if h := a[2] + (b[2]-a[2])*along; f32.Abs(h-p[2]) > 1e-4 {
					t.Errorf("a corner at %v, %v high, stands on the edge from %v to %v where "+
						"that lies %v high", p[:2], p[2], a[:2], b[:2], h)
				}
			}
		}
	}
}
