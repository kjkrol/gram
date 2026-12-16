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
		paintLines(b, func(p, q, _, _ corner3, x, _ geom.Vec) {
			if within(p, q) {
				t.Fatalf("a line from %v to %v between the crossing's lines", p, q)
			}
			if f32.Abs(f32.Hypot(x.X, x.Y)-1) > 1e-3 {
				t.Fatalf("a line's way across it %v, no unit's", x)
			}
		}, func(_ Kind, p, q, _, s corner3) {
			if !within(p, q) {
				t.Fatalf("a stripe from %v to %v past the crossing's lines", p, q)
			}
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

func TestAFloorLiesUnderWhatStandsOnTheGroundUnderItsLowestBand(t *testing.T) {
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
			Outline: []geom.Vec{at(20, 0), at(30, 0), at(30, 10)},
			Middle:  [][3]geom.Vec{{at(20, 0), at(30, 0), at(30, 10)}},
			Highs:   [][3]float32{{5, 5, 6}},
		}},
	}
	box := geom.NewAABB(at(-10, -10), at(40, 40))
	floor := floored(on, box)
	if len(floor) != 3*9 {
		t.Fatalf("the floor has %d triangles, want two under the bed and the square's one",
			len(floor)/9)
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
	if far := floored(on, geom.NewAABB(at(100, 100), at(200, 200))); len(far) != 0 {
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
		var roads [][3]float32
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
					for c := range 3 {
						v := g.Vertex(m, int(m.Indices[at+c]))
						x[c], kind = [3]float32{v.At.X, v.At.Y, v.Height}, v.Kind
						for d := range 3 {
							mid[d] += x[c][d] / 3
						}
					}
					in := mid[0] >= m.Square.TopLeft.X && mid[0] < m.Square.BottomRight.X &&
						mid[1] >= m.Square.TopLeft.Y && mid[1] < m.Square.BottomRight.Y
					switch {
					case Kind(kind) == Carriageway && in:
						roads = append(roads, mid)
					case Kind(kind) == Ground:
						ground = append(ground, x)
					}
				}
			}
		}
		if len(roads) == 0 {
			t.Fatalf("no carriageway at L%d", want)
		}
		under := 0
		for _, r := range roads {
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
					continue
				}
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
		}
	}
	if lines == 0 || over == 0 {
		t.Fatalf("%d triangles of lines, %d of them on a deck", lines, over)
	}
}
