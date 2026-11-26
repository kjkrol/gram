package mosaic

import (
	"image/color"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/mosaic/plane"
)

// everywhere is a world of square sectors side a side over a ground, all seen at one level
type everywhere struct {
	level      lod.Level
	side, edge float32
}

var _ levels = (*everywhere)(nil)

func (e *everywhere) SectorsLen() int {
	n := int(math.Ceil(float64(e.edge / e.side)))
	return n * n
}

func (e *everywhere) SectorSide() float32 { return e.side }

func (e *everywhere) LevelAt(float32, float32) lod.Level { return e.level }

// bakedFunchal is the stretch of Funchal in roads/site's testdata (© OpenStreetMap
// contributors, under the ODbL) cut into tiles of 256 m, its board laid and kept in them, and
// baked a window of one part at a time, a part round it
func bakedFunchal(t *testing.T) (m Map, n *roads.Network, dir string) {
	t.Helper()
	dir = t.TempDir()
	err := Cut(os.DirFS("../roads/site/testdata/funchal"), "level.yaml", dir, Cutting{Tile: 256})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	board := worked.Lay(funchalSide, funchalSide).Kept()
	if err := mapfile.CutBoard(dir, "level.yaml", board); err != nil {
		t.Fatal(err)
	}
	if m, err = Load(os.DirFS(dir), "level.yaml"); err != nil {
		t.Fatal(err)
	}
	side, reach := bakeSide, bakeReach
	bakeSide, bakeReach = 256, 256
	defer func() { bakeSide, bakeReach = side, reach }()
	err = Bake(m, worked.Roads, funchalSide, funchalSide, dir, "level.yaml", Baking{})
	if err != nil {
		t.Fatal(err)
	}
	return m, worked.Roads, dir
}

const funchalSide = 592

// TestABakedLevelKeepsTheGroundAsItIsDrawn holds the meshes a level's tiles keep, baked a
// window at a time, to what the ground draws laid whole: each sector's triangles at the
// standard scale and at L4 those its sector and its neighbours draw touching it within the
// band, to the files' 1/128 m and steps of a height.
func TestABakedLevelKeepsTheGroundAsItIsDrawn(t *testing.T) {
	m, _, dir := bakedFunchal(t)
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	said, ok, err := read.GroundKept()
	if err != nil || !ok || said["L2"] != 0.25 || said["L3"] != 0.25 || said["L4"] != 2 ||
		said["L5"] != 4 {
		t.Fatalf("the manifest keeps the ground at %v (%v, %v)", said, ok, err)
	}
	kinds := map[color.RGBA]Kind{}
	for k, c := range DefaultLook.Colors {
		kinds[c] = Kind(k)
	}
	const side = 128
	cols := int(math.Ceil(float64(funchalSide) / side))
	for _, level := range []lod.Level{lod.L3, lod.L4} {
		// the plane shown at the level fresh: one once shown finer keeps some of then
		g := newGround(m, funchalSide, funchalSide, Config{Linger: math.MaxInt32}.filled())
		r := &everywhere{level: lod.L3, side: side, edge: funchalSide}
		if level == lod.L3 {
			settle(t, g, r, nil)
		} else {
			g.lay(r)
			settled(g)
		}
		drawn := map[int][]float32{}
		for i := range g.sectors {
			if level == lod.L4 {
				g.plane.Show(g.sectors[i].box, g.cfg.Tolerances[level])
			} else if g.parts[g.sectors[i].part].state != full ||
				g.sectors[i].tolerance != g.cfg.Tolerances[level] {
				t.Fatalf("the sector %d stands at %g", i, g.sectors[i].tolerance)
			}
		}
		updated(g.plane)
		for i := range g.sectors {
			drawn[i] = g.surface(g.sectors[i].box)
		}
		var all []float32
		for i := range len(g.sectors) {
			all = append(all, drawn[i]...)
		}
		meshes, kept, strict, flat, coarser := 0, 0, 0, 0, 0
		for i := range g.sectors {
			box := g.sectors[i].box
			col, row := int(box.TopLeft.X/256), int(box.TopLeft.Y/256)
			tile, err := read.GroundOf(0, col, row)
			if err != nil || tile == nil {
				t.Fatalf("the tile %d_%d's ground: %v, %v", col, row, tile, err)
			}
			mi := slices.IndexFunc(tile.Meshes, func(ms mapfile.GroundMesh) bool {
				return ms.Square == box && lod.Level(ms.Finest) <= level &&
					level <= lod.Level(ms.Coarsest)
			})
			if mi < 0 {
				t.Fatalf("the tile %d_%d keeps no mesh of the sector %v at %v", col, row, box,
					level)
			}
			if err := tile.Read(mi); err != nil {
				t.Fatal(err)
			}
			ms := &tile.Meshes[mi]
			grownBox := grown(box, meshBand)
			if level < lod.L4 && lod.Level(ms.Coarsest) >= lod.L4 {
				// the strategic scale's mesh serves where the standard scale draws no board
				if drawsBoardWithin(all, grownBox, kinds) {
					t.Errorf("the sector %v draws the board at %v, its tile keeps its mesh "+
						"of L%d to L%d", box, level, ms.Finest, ms.Coarsest)
				}
				coarser++
				continue
			}
			var want [][9]uint32
			for k := 0; k < len(all); k += triangleFloats {
				tr := all[k : k+triangleFloats]
				a, b, c := geom.NewVec(tr[0], tr[1]), geom.NewVec(tr[4], tr[5]),
					geom.NewVec(tr[8], tr[9])
				if !touches(a, b, c, grownBox) {
					continue
				}
				kind, ok := kinds[color.RGBA{R: uint8(math.Round(float64(tr[3]) * 255)),
					G: uint8(math.Round(float64(tr[7]) * 255)),
					B: uint8(math.Round(float64(tr[11]) * 255)), A: 255}]
				if !ok || takenOf(0) != render.Taking(tr[15]) {
					t.Fatalf("a triangle of no kind: %v", tr)
				}
				var key [9]uint32
				for v := range 3 {
					w, ok := mapfile.PackVertex(mapfile.GroundVertex{
						At: geom.NewVec(tr[4*v], tr[4*v+1]), Height: tr[4*v+2],
						Up:   [3]float32{tr[12+4*v], tr[13+4*v], tr[14+4*v]},
						Kind: uint8(kind),
					}, tile.Origin, ms.Base, tile.Step)
					if !ok {
						t.Errorf("a vertex at %v, %g high, under the sector %v's mesh",
							geom.NewVec(tr[4*v], tr[4*v+1]), tr[4*v+2], box)
					}
					copy(key[3*v:], w[:])
				}
				want = append(want, key)
			}
			var got [][9]uint32
			for k := 0; k < len(ms.Indices); k += 3 {
				var key [9]uint32
				for v := range 3 {
					n := ms.Indices[k+v]
					copy(key[3*v:], ms.Vertices[3*n:3*n+3])
				}
				got = append(got, key)
			}
			// a plane works some corners' heights out afresh as the parts round them are laid,
			// others not: at the strategic scale they stray up to 10 cm with the order of
			// laying, and the ways up off a sliver of a face turn with them
			loose := int32(math.Ceil(float64(nearly / tile.Step)))
			if miss := unmatched(got, want, loose, 255); miss > 0 || len(got) != len(want) {
				t.Errorf("the sector %v at %v keeps %d triangles, %d drawn, %d of them none's "+
					"within %g m", box, level, len(got), len(want), miss, nearly)
			}
			strict += unmatched(got, want, 1, 2)
			flat += unmatched(got, want, 1, 255)
			meshes++
			kept += len(got)
		}
		if meshes+coarser != cols*cols || meshes == 0 || kept == 0 || strict*500 > kept {
			t.Errorf("%d meshes of %d triangles at %v, %d of them none's within a unit, %d "+
				"sectors served coarser", meshes, kept, level, strict, coarser)
		}
		t.Logf("L%d: %d sectors, %d triangles kept, %d of them none's within a unit, %d none's "+
			"within a unit of place and height; %d sectors served by the strategic scale's mesh",
			level, meshes, kept, strict, flat, coarser)
	}
}

// TestTheGroundFromAfarStandsOnTheReliefsSparsePointsTheHeightsNeed holds the ground from
// afar a level's overview keeps to the relief's points of the rung no nearer than Baking.Far,
// standing where they tell the heights past the overview's tolerance, and of the rung over
// it: those points and no others are its cells, none of a road's but where Baking.Afar asks.
func TestTheGroundFromAfarStandsOnTheReliefsSparsePointsTheHeightsNeed(t *testing.T) {
	m, n, dir := bakedFunchal(t)
	m = m.filled()
	b := Baking{}.filled(m)
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(funchalSide, funchalSide))
	from := 0
	for m.Apart*float32(int(1)<<from) < b.Far {
		from++
	}
	want := map[geom.Vec]bool{}
	for _, p := range plane.Coarse(world, m.Apart, m.Seed, m.Ground, from+2, from) {
		if p.Keep >= b.Tolerances[lod.L5] {
			want[p.At] = true
		}
	}
	sites := func(dir string) (map[geom.Vec]bool, int) {
		read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
		if err != nil {
			t.Fatal(err)
		}
		far, err := read.GroundOf(mapfile.Overview, 0, 0)
		if err != nil || far == nil || len(far.Meshes) != 1 || far.Read(0) != nil {
			t.Fatalf("the ground from afar: %v, %v", far, err)
		}
		ms := &far.Meshes[0]
		if lod.Level(ms.Finest) != lod.L5 || lod.Level(ms.Coarsest) != lod.L5 {
			t.Errorf("the ground from afar drawn from L%d to L%d", ms.Finest, ms.Coarsest)
		}
		out, roads := map[geom.Vec]bool{}, 0
		for k := 0; k < len(ms.Indices); k += 3 {
			// a cell's fan: its point first
			v := far.Vertex(ms, int(ms.Indices[k]))
			if Kind(v.Kind) != Ground {
				roads++
				continue
			}
			if inSquare(v.At, world) {
				out[v.At] = true
			}
		}
		return out, roads
	}
	got, roads := sites(dir)
	near := func(at geom.Vec, in map[geom.Vec]bool) bool {
		for o := range in {
			if d := at.Sub(o); d.X*d.X+d.Y*d.Y < 1.0/64/64 {
				return true
			}
		}
		return false
	}
	for at := range want {
		if !near(at, got) {
			t.Errorf("the point at %v stands from afar, the ground from afar has no cell round it",
				at)
		}
	}
	for at := range got {
		if !near(at, want) {
			t.Errorf("the ground from afar has a cell round %v, no point standing from afar", at)
		}
		for o := range got {
			if d := at.Sub(o); o != at && d.X*d.X+d.Y*d.Y < b.Far*b.Far*0.99 {
				t.Errorf("the ground from afar's points at %v and %v stand nearer than %g", at, o,
					b.Far)
			}
		}
	}
	if len(want) == 0 || roads > 0 {
		t.Errorf("the ground from afar stands on %d points, %d of its triangles a road's",
			len(want), roads)
	}
	// on level ground the sparser rung alone stands
	level := m
	level.Ground = func(geom.Vec) float32 { return 3 }
	k := &baking{m: level, n: n, b: b, width: funchalSide, height: funchalSide, tiles: m.level,
		step: m.level.HeightStep()}
	if err := k.afar(dir); err != nil {
		t.Fatal(err)
	}
	flat, _ := sites(dir)
	for at := range flat {
		for o := range flat {
			if d := at.Sub(o); o != at && d.X*d.X+d.Y*d.Y < 4*b.Far*b.Far*0.99 {
				t.Errorf("on level ground the points at %v and %v stand nearer than %g", at, o,
					2*b.Far)
			}
		}
	}
	// the roads asked for lie over it
	k.m, k.b = m, Baking{Afar: MainRoad}.filled(m)
	if err := k.afar(dir); err != nil {
		t.Fatal(err)
	}
	if _, roads = sites(dir); roads == 0 {
		t.Error("the main roads asked for lie nowhere over the ground from afar")
	}
	t.Logf("the ground from afar: %d points no nearer than %g m, %d on level ground", len(got),
		b.Far, len(flat))
}

// drawsBoardWithin reports whether any of a drawing's triangles touching a box is of the board
func drawsBoardWithin(all []float32, box geom.AABB, kinds map[color.RGBA]Kind) bool {
	for k := 0; k < len(all); k += triangleFloats {
		tr := all[k : k+triangleFloats]
		a, b, c := geom.NewVec(tr[0], tr[1]), geom.NewVec(tr[4], tr[5]), geom.NewVec(tr[8], tr[9])
		kind := kinds[color.RGBA{R: uint8(math.Round(float64(tr[3]) * 255)),
			G: uint8(math.Round(float64(tr[7]) * 255)),
			B: uint8(math.Round(float64(tr[11]) * 255)), A: 255}]
		if kind != Ground && touches(a, b, c, box) {
			return true
		}
	}
	return false
}

// TestASectorKeepsItsStandardMeshWhereItDrawsTheBoard leans a tile of two sectors, each with
// a mesh of the standard scale and one of the strategic: the sector whose standard mesh draws
// a road keeps both, the other its strategic mesh alone, drawn from L2 to L4.
func TestASectorKeepsItsStandardMeshWhereItDrawsTheBoard(t *testing.T) {
	g := &mapfile.Ground{Step: 0.05}
	mesh := func(x float32, lv [2]lod.Level, kinds ...Kind) mapfile.GroundMesh {
		ms := mapfile.GroundMesh{Square: geom.NewAABB(geom.NewVec(x, 0), geom.NewVec(x+128, 128)),
			Finest: uint8(lv[0]), Coarsest: uint8(lv[1])}
		for i, k := range kinds {
			w, ok := mapfile.PackVertex(mapfile.GroundVertex{At: geom.NewVec(x+float32(i), 1),
				Up: [3]float32{0, 0, 1}, Kind: uint8(k)}, g.Origin, 0, g.Step)
			if !ok {
				t.Fatal("a vertex the mesh cannot tell")
			}
			ms.Vertices = append(ms.Vertices, w[:]...)
		}
		ms.Indices = []uint32{0, 1, 2}
		return ms
	}
	coarse, fine := [2]lod.Level{lod.L4, lod.L4}, [2]lod.Level{lod.L2, lod.L3}
	g.Meshes = []mapfile.GroundMesh{
		mesh(0, coarse, Ground, Ground, Carriageway), mesh(128, coarse, Ground, Ground, Ground),
		mesh(0, fine, Ground, Carriageway, Pavement), mesh(128, fine, Ground, Ground, Ground),
	}
	bare := g.Meshes[1]
	lean(g)
	levels := map[float32][][2]uint8{}
	for _, ms := range g.Meshes {
		x := ms.Square.TopLeft.X
		levels[x] = append(levels[x], [2]uint8{ms.Finest, ms.Coarsest})
		if x == 128 && !slices.Equal(ms.Vertices, bare.Vertices) {
			t.Errorf("the sector without the board keeps a mesh of no strategic scale's vertices")
		}
	}
	slices.SortFunc(levels[0], func(a, b [2]uint8) int { return int(a[0]) - int(b[0]) })
	want := map[float32][][2]uint8{0: {{2, 3}, {4, 4}}, 128: {{2, 4}}}
	for x, lv := range want {
		if !slices.Equal(levels[x], lv) {
			t.Errorf("the sector at %g keeps meshes of the levels %v, not %v", x, levels[x], lv)
		}
	}
}

// how far apart in height two planes laid in another order draw a corner at the most, metres
const nearly = 0.1

// unmatched is how many of the triangles drawn none of those kept matches, a match taken once:
// every vertex within a unit of place, within steps of height and ups of the way up (a byte's
// units): two planes laid in another order work a corner out a float's last bits apart
func unmatched(kept, drawn [][9]uint32, steps, ups int32) int {
	type cell [2]int32
	at := func(key [9]uint32) cell {
		return cell{int32(key[0]<<8) >> 8 >> 7, int32(key[1]<<8) >> 8 >> 7}
	}
	by := map[cell][]int{}
	for i, key := range kept {
		by[at(faceless(key))] = append(by[at(faceless(key))], i)
	}
	used := make([]bool, len(kept))
	close := func(a, b [9]uint32) bool {
		for v := range 3 {
			for w := range 2 {
				d := int32(a[3*v+w]<<8)>>8 - int32(b[3*v+w]<<8)>>8
				if d < -1 || d > 1 || a[3*v+w]>>24 != b[3*v+w]>>24 {
					return false
				}
			}
			ha, hb := int32(a[3*v+2]&0xffff), int32(b[3*v+2]&0xffff)
			ua, ub := int32(a[3*v+2]>>16&0xff), int32(b[3*v+2]>>16&0xff)
			va, vb := int32(a[3*v+2]>>24), int32(b[3*v+2]>>24)
			if ha-hb < -steps || ha-hb > steps || ua-ub < -ups || ua-ub > ups || va-vb < -ups ||
				va-vb > ups {
				return false
			}
		}
		return true
	}
	miss := 0
	for _, key := range drawn {
		f := faceless(key)
		c := at(f)
		found := false
		for dx := int32(-1); dx <= 1 && !found; dx++ {
			for dy := int32(-1); dy <= 1 && !found; dy++ {
				for _, i := range by[cell{c[0] + dx, c[1] + dy}] {
					if !used[i] && close(faceless(kept[i]), f) {
						used[i], found = true, true
						break
					}
				}
			}
		}
		if !found {
			miss++
		}
	}
	return miss
}

// faceless is a triangle as its vertices' words, a step's face of either cell beside it alike:
// the plane gives the face to the cell it numbers first, which the order of laying decides,
// with that cell's kind and facing away from it
func faceless(key [9]uint32) [9]uint32 {
	place := func(v int) [2]uint32 { return [2]uint32{key[3*v] & 0xffffff, key[3*v+1] & 0xffffff} }
	if place(0) != place(1) && place(1) != place(2) && place(0) != place(2) {
		return key
	}
	var vs [3][3]uint32
	for v := range 3 {
		vs[v] = [3]uint32{key[3*v] & 0xffffff, key[3*v+1] & 0xffffff, key[3*v+2] & 0xffff}
	}
	slices.SortFunc(vs[:], func(a, b [3]uint32) int { return slices.Compare(a[:], b[:]) })
	var out [9]uint32
	for v := range 3 {
		copy(out[3*v:], vs[v][:])
	}
	return out
}

// TestABakedLevelKeepsTheCellsOfTheGame holds the cells a level's tiles keep, baked a window
// at a time, to the census's and to the ground laid whole: as many of each kind, each anchored
// where its cell lies, its neighbours that cell's neighbours, every one told both ways.
func TestABakedLevelKeepsTheCellsOfTheGame(t *testing.T) {
	m, n, dir := bakedFunchal(t)
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cells []mapfile.Cell
	for row := range 3 {
		for col := range 3 {
			cs, err := read.CellsOf(col, row, site.Rules)
			if err != nil {
				t.Fatal(err)
			}
			cells = append(cells, cs...)
		}
	}
	c, err := CensusOf(m, n, funchalSide, funchalSide)
	if err != nil {
		t.Fatal(err)
	}
	var kinds [site.Kinds + 2]int
	byID := map[uint32]*mapfile.Cell{}
	for i := range cells {
		kinds[cells[i].Kind]++
		byID[cells[i].ID] = &cells[i]
	}
	for k := range site.Kinds {
		if kinds[k] != c.Kinds[k] {
			t.Errorf("%d cells of %vs kept, the census counts %d", kinds[k], site.Kind(k),
				c.Kinds[k])
		}
	}
	if g := kinds[GroundCell] + kinds[SeaCell]; g != c.Ground || len(byID) != len(cells) {
		t.Errorf("%d cells of the ground's own kept, the census counts %d; %d numbers of %d",
			g, c.Ground, len(byID), len(cells))
	}
	g := newGround(m, funchalSide, funchalSide, Config{}.filled())
	settled(g)
	most := 0
	for _, cell := range cells {
		if int(cell.ID) >= len(cells) {
			t.Fatalf("a cell numbered %d of %d", cell.ID, len(cells))
		}
		id, ok := g.plane.CellAt(cell.Anchor)
		if _, at, _ := g.plane.Outline(id); !ok || at != cell.Anchor {
			t.Fatalf("the cell %d anchored at %v, where the ground's cell is anchored at %v",
				cell.ID, cell.Anchor, at)
		}
		var want []geom.Vec
		for _, nid := range g.plane.Neighbours(id, nil) {
			_, at, _ := g.plane.Outline(nid)
			want = append(want, at)
		}
		var got []geom.Vec
		for _, nb := range cell.Neighbours {
			other := byID[nb.ID]
			if other == nil {
				t.Fatalf("the cell %d's neighbour %d is kept nowhere", cell.ID, nb.ID)
			}
			got = append(got, other.Anchor)
			if !slices.ContainsFunc(other.Neighbours, func(b mapfile.Neighbour) bool {
				return b.ID == cell.ID
			}) {
				t.Errorf("the cell %d is %d's neighbour, not the other way", nb.ID, cell.ID)
			}
		}
		slices.SortFunc(want, least)
		slices.SortFunc(got, least)
		if !slices.Equal(got, want) {
			t.Errorf("the cell %d kept with %d neighbours, the ground's with %d", cell.ID,
				len(got), len(want))
		}
		most = max(most, len(cell.Neighbours))
	}
	if most != c.Most {
		t.Errorf("a cell kept with %d neighbours at the most, the census's with %d", most, c.Most)
	}
	t.Logf("%d cells, %d of the ground's own, %d neighbours at the most", len(cells),
		kinds[GroundCell]+kinds[SeaCell], most)
}
