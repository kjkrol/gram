package grids_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

const rules = 7

// a map of 512 x 256 m in two tiles: a quad on the left, the right half cut across at y 128
// into two, the upper one a lane with a line along it, the lower one holding a square island,
// the ground at its anchors as they lie; the island's portal is a corner of its ring, the
// whole ring bordering one cell
func cellsOfTheMap() []mapfile.Cell {
	ring := func(pts ...float32) []mapfile.Corner {
		var r []mapfile.Corner
		for i := 0; i < len(pts); i += 2 {
			r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1])})
		}
		return r
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	portals := map[[2]uint32][2]geom.Vec{
		{0, 1}: {geom.NewVec(300, 0), geom.NewVec(250, 128)},
		{0, 2}: {geom.NewVec(250, 128), geom.NewVec(200, 256)},
		{1, 2}: {geom.NewVec(250, 128), geom.NewVec(512, 128)},
		{2, 3}: {geom.NewVec(420, 170), geom.NewVec(420, 170)},
	}
	widths := map[[2]uint32]float32{{0, 1}: 138, {0, 2}: 138, {1, 2}: 262}
	// along the lane's line, from (280, 64) to (510, 64)
	feet := map[[2]uint32][2]float32{{1, 0}: {0, 20}, {1, 2}: {0, 230}}
	var of uint32
	near := func(ids ...uint32) []mapfile.Neighbour {
		var out []mapfile.Neighbour
		for _, id := range ids {
			pair := [2]uint32{min(of, id), max(of, id)}
			out = append(out, mapfile.Neighbour{ID: id, Portal: portals[pair],
				Width: widths[pair], Feet: feet[[2]uint32{of, id}]})
		}
		of++
		return out
	}
	return []mapfile.Cell{
		{ID: 0, Kind: 17, Anchor: geom.NewVec(50, 50), Middle: geom.NewVec(100, 128),
			Box:        box(0, 0, 300, 256),
			Rings:      [][]mapfile.Corner{ring(0, 0, 300, 0, 200, 256, 0, 256)},
			Neighbours: near(1, 2)},
		{ID: 1, Kind: 0, Anchor: geom.NewVec(400, 50), Middle: geom.NewVec(395, 64),
			Box:   box(250, 0, 512, 128),
			Rings: [][]mapfile.Corner{ring(300, 0, 512, 0, 512, 128, 250, 128)},
			Way: []geom.Vec{geom.NewVec(280, 64), geom.NewVec(400, 64),
				geom.NewVec(510, 64)},
			Neighbours: near(0, 2)},
		{ID: 2, Kind: 18, Anchor: geom.NewVec(400, 200), Middle: geom.NewVec(300, 200),
			Box: box(200, 128, 512, 256),
			Rings: [][]mapfile.Corner{
				ring(250, 128, 512, 128, 512, 256, 200, 256),
				ring(420, 170, 420, 210, 460, 210, 460, 170),
			},
			Neighbours: near(0, 1, 3)},
		{ID: 3, Kind: 9, Anchor: geom.NewVec(430, 180), Middle: geom.NewVec(440, 190),
			Box:        box(420, 170, 460, 210),
			Rings:      [][]mapfile.Corner{ring(420, 170, 460, 170, 460, 210, 420, 210)},
			Neighbours: near(2)},
	}
}

// keep writes cells as a level's tiles of 256 m in dir, each in the tile its anchor lies in
func keep(t *testing.T, dir string, cells []mapfile.Cell) {
	t.Helper()
	byTile := map[int][]mapfile.Cell{}
	for _, c := range cells {
		col := int(c.Anchor.X / 256)
		byTile[col] = append(byTile[col], c)
	}
	for col, cs := range byTile {
		if err := mapfile.KeepCells(dir, col, 0, rules, cs); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0], board: {rules: 7}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readMosaic(t *testing.T, cells []mapfile.Cell) *grids.Mosaic {
	t.Helper()
	dir := t.TempDir()
	keep(t, dir, cells)
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := grids.ReadMosaic(level, rules)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAMosaicIsTheCellsItsLevelsTilesKeep(t *testing.T) {
	cells := cellsOfTheMap()
	m := readMosaic(t, cells)
	if m.CellCount() != len(cells) {
		t.Fatalf("%d cells, want %d", m.CellCount(), len(cells))
	}
	for _, c := range cells {
		id := cell.ID(c.ID)
		if o, ok := m.Ordinal(id); !ok || o != int(c.ID) {
			t.Errorf("cell %d's ordinal %d, %v", c.ID, o, ok)
		}
		if got := m.CellCenter(id); got != c.Middle {
			t.Errorf("cell %d's middle %v, want the level's %v", c.ID, got, c.Middle)
		}
		if got := m.Way(id, nil); !slices.Equal(got, c.Way) {
			t.Errorf("cell %d's line %v, want the level's %v", c.ID, got, c.Way)
		}
		if k, ok := m.KindOf(id); !ok || k != c.Kind {
			t.Errorf("cell %d's kind %d, %v, want %d", c.ID, k, ok, c.Kind)
		}
		var want []cell.ID
		for _, n := range c.Neighbours {
			want = append(want, cell.ID(n.ID))
		}
		if got := m.Neighbors(id); !slices.Equal(got, want) {
			t.Errorf("cell %d's neighbours %v, want %v", c.ID, got, want)
		}
		var outline []geom.Vec
		for _, k := range c.Rings[0] {
			outline = append(outline, k.At)
		}
		if got := m.CellOutline(id, nil); !slices.Equal(got, outline) {
			t.Errorf("cell %d's outline %v, want %v", c.ID, got, outline)
		}
		if b := m.CellBoxes(id, nil); len(b) != 1 || b[0] != c.Box {
			t.Errorf("cell %d's boxes %v, want %v", c.ID, b, c.Box)
		}
	}
	if _, ok := m.Ordinal(cell.ID(len(cells))); ok {
		t.Error("a cell past the count has an ordinal")
	}
}

func TestAMosaicsNeighboursAreTheLevelsInItsOrder(t *testing.T) {
	cells := cellsOfTheMap()
	m := readMosaic(t, cells)
	for _, c := range cells {
		id := cell.ID(c.ID)
		if d := m.Degree(id); d != len(c.Neighbours) {
			t.Errorf("cell %d of %d neighbours, the level gives %d", c.ID, d, len(c.Neighbours))
		}
		for i, nb := range c.Neighbours {
			n, ok := m.Toward(id, i)
			if !ok || n != cell.ID(nb.ID) {
				t.Errorf("cell %d's neighbour %d is %d (%v), want %d", c.ID, i, n, ok, nb.ID)
				continue
			}
			if back, ok := m.Toward(n, m.Back(id, i)); !ok || back != id {
				t.Errorf("cell %d's neighbour %d leads back to %d (%v)", c.ID, i, back, ok)
			}
			if s, want := m.StepOf(id, i), cells[nb.ID].Middle.Sub(c.Middle); s != want {
				t.Errorf("cell %d's step to %d is %v, the middles %v apart", c.ID, nb.ID, s, want)
			}
			if w := m.Width(id, i); w != nb.Width {
				t.Errorf("cell %d's passage to %d is %g wide, want %g", c.ID, nb.ID, w, nb.Width)
			}
			if from, to := m.Feet(id, i); from != nb.Feet[0] || to != nb.Feet[1] {
				t.Errorf("cell %d's passage to %d lies %g..%g along its line, want %v", c.ID,
					nb.ID, from, to, nb.Feet)
			}
			if a, b := m.Portal(id, i); a != nb.Portal[0] || b != nb.Portal[1] {
				t.Errorf("cell %d's portal to %d is %v, %v, want %v", c.ID, nb.ID, a, b,
					nb.Portal)
			}
		}
		if _, ok := m.Toward(id, len(c.Neighbours)); ok {
			t.Errorf("cell %d has a neighbour past its degree", c.ID)
		}
		if b := m.Back(id, len(c.Neighbours)); b != -1 {
			t.Errorf("cell %d's way back past its degree is %d", c.ID, b)
		}
	}
	if d := m.Degree(cell.ID(len(cells))); d != 0 {
		t.Errorf("no cell has %d neighbours", d)
	}
	if m.Directions() != grids.MosaicDirections {
		t.Errorf("%d directions, want %d", m.Directions(), grids.MosaicDirections)
	}
}

func TestAMosaicsNeighbourNotTellingItBackHasNoWayBack(t *testing.T) {
	cs := cellsOfTheMap()
	cs[2].Neighbours = cs[2].Neighbours[:2]
	m, err := grids.NewMosaic(cs, 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Back(3, 0); b != -1 {
		t.Errorf("the island's cell is its neighbour's %d-th, which lists it not", b)
	}
	if b := m.Back(2, 0); b != 1 {
		t.Errorf("the cell 2 is its first neighbour's %d-th, want the second", b)
	}
}

func TestAMosaicOfACellOfMoreNeighboursThanItsDirectionsIsRefused(t *testing.T) {
	cs := cellsOfTheMap()
	for range grids.MosaicDirections {
		cs[0].Neighbours = append(cs[0].Neighbours, mapfile.Neighbour{ID: 1})
	}
	if _, err := grids.NewMosaic(cs, 512, 256); err == nil {
		t.Errorf("a cell of %d neighbours taken", len(cs[0].Neighbours))
	}
}

func TestAMosaicFindsTheCellWhoseOutlineHoldsAPlace(t *testing.T) {
	m := readMosaic(t, cellsOfTheMap())
	for _, c := range []struct {
		at   geom.Vec
		want cell.ID
	}{
		{geom.NewVec(10, 10), 0},
		{geom.NewVec(240, 20), 0},
		{geom.NewVec(295, 20), 1},
		{geom.NewVec(280, 120), 1},
		{geom.NewVec(220, 200), 0},
		{geom.NewVec(240, 200), 2},
		{geom.NewVec(500, 250), 2},
		// in the island, and in the ring round it
		{geom.NewVec(440, 190), 3},
		{geom.NewVec(415, 190), 2},
		{geom.NewVec(465, 190), 2},
		// on the edge between the two right cells: the one below it, as a ray across tells
		{geom.NewVec(400, 128), 2},
	} {
		got, ok := m.CellAt(c.at)
		if !ok || got != c.want {
			t.Errorf("at %v the cell %d (%v), want %d", c.at, got, ok, c.want)
		}
	}
	for _, off := range []geom.Vec{geom.NewVec(-1, 10), geom.NewVec(10, 256), geom.NewVec(512, 0)} {
		if c, ok := m.CellAt(off); ok {
			t.Errorf("off the map at %v the cell %d", off, c)
		}
	}
}

// asked again, a place is told the cell asked first; both are the cell the whole of whose rings
// a ray across from the place crosses an odd number of times, the squares of the index cut
// through and their edges walked on
func TestAMosaicTellsAPlaceItsCellAskedAgain(t *testing.T) {
	m := readMosaic(t, cellsOfTheMap())
	holds := func(c cell.ID, p geom.Vec) bool {
		in := false
		m.Rings(c, func(ring []geom.Vec) {
			j := len(ring) - 1
			for i := range ring {
				a, b := ring[i], ring[j]
				if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
					in = !in
				}
				j = i
			}
		})
		return in
	}
	told := 0
	for y := float32(0.25); y < 256; y += 2 {
		for x := float32(0.25); x < 512; x += 2 {
			for _, p := range []geom.Vec{geom.NewVec(x, y), geom.NewVec(x, 32*float32(int(y/32))),
				geom.NewVec(32*float32(int(x/32)), y)} {
				var want []cell.ID
				for c := range cell.ID(4) {
					if holds(c, p) {
						want = append(want, c)
					}
				}
				first, ok := m.CellAt(p)
				again, okAgain := m.CellAt(p)
				if first != again || ok != okAgain {
					t.Fatalf("at %v the cell %d (%v), asked again %d (%v)", p, first, ok, again,
						okAgain)
				}
				if len(want) == 1 && (!ok || first != want[0]) {
					t.Fatalf("at %v the cell %d (%v), its rings hold %d", p, first, ok, want[0])
				}
				told++
			}
		}
	}
	if told == 0 {
		t.Fatal("no place asked")
	}
}

func TestAMosaicTellsEveryCellUnderABoxOnce(t *testing.T) {
	m := readMosaic(t, cellsOfTheMap())
	under := func(b geom.AABB) []cell.ID {
		var got []cell.ID
		m.CellsUnder(b, func(c cell.ID) { got = append(got, c) })
		slices.Sort(got)
		return got
	}
	all := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 256))
	if got := under(all); !slices.Equal(got, []cell.ID{0, 1, 2, 3}) {
		t.Errorf("under the whole map %v", got)
	}
	island := geom.NewAABB(geom.NewVec(430, 180), geom.NewVec(440, 190))
	if got := under(island); !slices.Equal(got, []cell.ID{2, 3}) {
		t.Errorf("under the island %v, want the island and the cell round it", got)
	}
	var each []cell.ID
	m.EachCell(func(c cell.ID) { each = append(each, c) })
	if !slices.Equal(each, []cell.ID{0, 1, 2, 3}) {
		t.Errorf("each cell %v", each)
	}
}

func TestAMosaicOfALevelLaidOtherwiseIsRefused(t *testing.T) {
	cells := cellsOfTheMap()
	dir := t.TempDir()
	keep(t, dir, cells)
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := grids.ReadMosaic(level, rules+1); err == nil {
		t.Error("a level of other rules read")
	}
	twice := cellsOfTheMap()
	twice[3].ID = 2
	if _, err := grids.NewMosaic(twice, 512, 256); err == nil {
		t.Error("a cell numbered twice taken")
	}
	dir = t.TempDir()
	keep(t, dir, twice)
	level, err = mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := grids.ReadMosaic(level, rules); err == nil {
		t.Error("a level numbering a cell twice read")
	}
}

func TestAMosaicWalksEveryRingOfACell(t *testing.T) {
	cells := cellsOfTheMap()
	m := readMosaic(t, cells)
	for _, c := range cells {
		var got [][]geom.Vec
		m.Rings(cell.ID(c.ID), func(r []geom.Vec) { got = append(got, slices.Clone(r)) })
		if len(got) != len(c.Rings) {
			t.Fatalf("cell %d: %d rings, want %d", c.ID, len(got), len(c.Rings))
		}
		for k, r := range c.Rings {
			var want []geom.Vec
			for _, corner := range r {
				want = append(want, corner.At)
			}
			if !slices.Equal(got[k], want) {
				t.Errorf("cell %d's ring %d %v, want %v", c.ID, k, got[k], want)
			}
		}
	}
	m.Rings(cell.ID(len(cells)), func([]geom.Vec) { t.Error("a ring of no cell") })
}

func TestAMosaicsGeometryIsItsCellsAlone(t *testing.T) {
	read := readMosaic(t, cellsOfTheMap()).Geometry()
	if again := readMosaic(t, cellsOfTheMap()).Geometry(); again != read {
		t.Errorf("the same cells read twice: geometry %x, then %x", read, again)
	}
	given, err := grids.NewMosaic(cellsOfTheMap(), 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	if g := given.Geometry(); g != read {
		t.Errorf("the cells given %x, read from the tiles %x", g, read)
	}
	for name, change := range map[string]func(cs []mapfile.Cell){
		"a corner moved":      func(cs []mapfile.Cell) { cs[1].Rings[0][2].At.X = 511 },
		"a kind changed":      func(cs []mapfile.Cell) { cs[3].Kind = 10 },
		"an anchor moved":     func(cs []mapfile.Cell) { cs[0].Anchor.Y = 51 },
		"a box grown":         func(cs []mapfile.Cell) { cs[2].Box.BottomRight.Y = 257 },
		"a hole filled":       func(cs []mapfile.Cell) { cs[2].Rings = cs[2].Rings[:1] },
		"a neighbour gone":    func(cs []mapfile.Cell) { cs[0].Neighbours = cs[0].Neighbours[:1] },
		"a neighbour other":   func(cs []mapfile.Cell) { cs[3].Neighbours[0].ID = 1 },
		"a corner's ring cut": func(cs []mapfile.Cell) { cs[0].Rings[0] = cs[0].Rings[0][:3] },
		"a middle moved":      func(cs []mapfile.Cell) { cs[2].Middle.X = 301 },
		"a line bent":         func(cs []mapfile.Cell) { cs[1].Way[1].Y = 65 },
		"a portal moved":      func(cs []mapfile.Cell) { cs[1].Neighbours[1].Portal[1].X = 511 },
		"a passage narrowed":  func(cs []mapfile.Cell) { cs[1].Neighbours[1].Width = 261 },
		"a foot moved":        func(cs []mapfile.Cell) { cs[1].Neighbours[0].Feet[1] = 21 },
	} {
		cs := cellsOfTheMap()
		change(cs)
		if g := readMosaic(t, cs).Geometry(); g == read {
			t.Errorf("%s: the geometry the same, %x", name, g)
		}
	}
}

// a grid warmed, cells asked of as it warms, tells every step what one asked cell by cell does
func TestAMosaicWarmedTellsTheWalksAsAskedCellByCell(t *testing.T) {
	for name, read := range map[string]func() *grids.Mosaic{
		"the map":     func() *grids.Mosaic { return readMosaic(t, cellsOfTheMap()) },
		"the hairpin": func() *grids.Mosaic { return hairpin(t) },
	} {
		warmed, asked := read(), read()
		done := make(chan struct{})
		go func() {
			warmed.Warm(4)
			close(done)
		}()
		steps := func(g *grids.Mosaic, fn func(c, n cell.ID, cost float64, rise float32)) {
			g.EachCell(func(c cell.ID) {
				for i := range g.Degree(c) {
					n, _ := g.Toward(c, i)
					fn(c, n, g.NeighborCost(c, n), g.Rise(c, n))
				}
			})
		}
		steps(warmed, func(cell.ID, cell.ID, float64, float32) {})
		<-done
		steps(warmed, func(c, n cell.ID, cost float64, rise float32) {
			if want := asked.NeighborCost(c, n); cost != want {
				t.Errorf("%s: the step %d->%d warmed costs %v, asked %v", name, c, n, cost, want)
			}
			if want := asked.Rise(c, n); rise != want {
				t.Errorf("%s: the step %d->%d warmed rises %v, asked %v", name, c, n, rise, want)
			}
		})
	}
}

// walks read from what another grid wrote are the walks worked out, every step's cost, rise and
// walk in alike; walks of other cells or other heights are refused
func TestAMosaicReadsTheWalksAnotherWroteAsItWorksThemOut(t *testing.T) {
	for name, read := range map[string]func() *grids.Mosaic{
		"the map":     func() *grids.Mosaic { return readMosaic(t, cellsOfTheMap()) },
		"the hairpin": func() *grids.Mosaic { return hairpin(t) },
	} {
		var b bytes.Buffer
		if err := read().WriteWalks(&b); err != nil {
			t.Fatal(err)
		}
		kept, worked := read(), read()
		if err := kept.ReadWalks(bytes.NewReader(b.Bytes())); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got, want []geom.Vec
		kept.EachCell(func(c cell.ID) {
			for i := range kept.Degree(c) {
				n, _ := kept.Toward(c, i)
				if g, w := kept.NeighborCost(c, n), worked.NeighborCost(c, n); g != w {
					t.Errorf("%s: the step %d->%d read costs %v, worked out %v", name, c, n, g, w)
				}
				if g, w := kept.Rise(c, n), worked.Rise(c, n); g != w {
					t.Errorf("%s: the step %d->%d read rises %v, worked out %v", name, c, n, g, w)
				}
				from := kept.CellCenter(c)
				got, want = kept.Into(c, from, i, got[:0]), worked.Into(c, from, i, want[:0])
				if !slices.Equal(got, want) {
					t.Errorf("%s: the walk %d->%d read %v, worked out %v", name, c, n, got, want)
				}
			}
		})
	}
	var b bytes.Buffer
	if err := readMosaic(t, cellsOfTheMap()).WriteWalks(&b); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(cs []mapfile.Cell){
		"a corner moved":          func(cs []mapfile.Cell) { cs[1].Rings[0][2].At.X = 511 },
		"a corner's height other": func(cs []mapfile.Cell) { cs[1].Rings[0][2].Height = 7 },
	} {
		cs := cellsOfTheMap()
		change(cs)
		if err := readMosaic(t, cs).ReadWalks(bytes.NewReader(b.Bytes())); err == nil {
			t.Errorf("%s: the walks of the cells before read", name)
		}
	}
}

// TestAMosaicFindsARoadsCellLyingOverTheGrounds holds a place two outlines hold to the road's:
// a level whose roads lie as bands keeps the ground's cells whole under them.
func TestAMosaicFindsARoadsCellLyingOverTheGrounds(t *testing.T) {
	ring := func(x0, y0, x1, y1 float32) [][]mapfile.Corner {
		return [][]mapfile.Corner{{{At: geom.NewVec(x0, y0)}, {At: geom.NewVec(x1, y0)},
			{At: geom.NewVec(x1, y1)}, {At: geom.NewVec(x0, y1)}}}
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	cells := []mapfile.Cell{
		{ID: 0, Kind: 17, Stretch: -1, Junction: -1, Anchor: geom.NewVec(128, 128),
			Middle: geom.NewVec(128, 128), Box: box(0, 0, 256, 256), Rings: ring(0, 0, 256, 256)},
		{ID: 1, Kind: 0, Stretch: 3, Junction: -1, Anchor: geom.NewVec(128, 100),
			Middle: geom.NewVec(128, 100), Box: box(0, 96, 256, 104), Rings: ring(0, 96, 256, 104)},
	}
	m, err := grids.NewMosaic(cells, 256, 256)
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[geom.Vec]cell.ID{
		geom.NewVec(40, 100): 1, geom.NewVec(40, 50): 0, geom.NewVec(200, 103.5): 1,
		geom.NewVec(200, 105): 0,
	} {
		if got, ok := m.CellAt(at); !ok || got != want {
			t.Errorf("the cell at %v is %d (%v), not %d", at, got, ok, want)
		}
	}
}
