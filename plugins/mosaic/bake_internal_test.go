package mosaic

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/render"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
)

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

// drawnTriangle is a triangle a plane draws: its corners, the ways up off them and its kind
type drawnTriangle struct {
	at, up [3][3]float32
	kind   Kind
}

func trianglesOf(s lib.Mesh) []drawnTriangle {
	out := make([]drawnTriangle, s.Triangles())
	for t := range out {
		for v := range 3 {
			copy(out[t].at[v][:], s.Positions[9*t+3*v:])
			copy(out[t].up[v][:], s.Normals[9*t+3*v:])
		}
		out[t].kind = kindOf(s.Tags[t])
	}
	return out
}

func (tr drawnTriangle) corner(v int) geom.Vec { return geom.NewVec(tr.at[v][0], tr.at[v][1]) }

// TestABakedLevelKeepsTheGroundAsItIsDrawn holds the meshes a level's tiles keep, baked a
// window at a time, to what the ground laid whole draws: each sector's triangles at the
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
	const side = 128
	cols := int(math.Ceil(float64(funchalSide) / side))
	var sectors []geom.AABB
	for row := range cols {
		for col := range cols {
			x, y := float32(col)*side, float32(row)*side
			sectors = append(sectors, geom.NewAABB(geom.NewVec(x, y),
				geom.NewVec(min(x+side, funchalSide), min(y+side, funchalSide))))
		}
	}
	for _, level := range []lod.Level{lod.L3, lod.L4} {
		// the plane shown at the level fresh: one once shown finer keeps some of then
		g := newGround(m, funchalSide, funchalSide)
		settled(g)
		for _, box := range sectors {
			g.plane.Show(box, DefaultTolerances[level])
		}
		updated(g.plane)
		var all []drawnTriangle
		var whole lib.Mesh
		for _, box := range sectors {
			s := g.plane.Surface(box, nil)
			all = append(all, trianglesOf(s)...)
			whole.Positions = append(whole.Positions, s.Positions...)
			whole.Normals = append(whole.Normals, s.Normals...)
			whole.Tags = append(whole.Tags, s.Tags...)
		}
		corners := welded(whole, m.level.HeightStep())
		meshes, kept, strict, flat, astray, coarser := 0, 0, 0, 0, 0, 0
		for _, box := range sectors {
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
				if drawsBoardWithin(all, grownBox) {
					t.Errorf("the sector %v draws the board at %v, its tile keeps its mesh "+
						"of L%d to L%d", box, level, ms.Finest, ms.Coarsest)
				}
				coarser++
				continue
			}
			var drawn []packed
			for ti, tr := range all {
				if !touches(tr.corner(0), tr.corner(1), tr.corner(2), grownBox) {
					continue
				}
				if tr.kind >= Kinds {
					t.Fatalf("a triangle of no kind: %+v", tr)
				}
				var ws packed
				for v := range 3 {
					c := corners[3*ti+v]
					w, ok := mapfile.PackVertex(mapfile.GroundVertex{
						At: c.at, Height: c.height, Up: c.up, Kind: uint8(tr.kind),
					}, tile.Origin, ms.Base, tile.Step)
					if !ok {
						t.Errorf("a vertex at %v, %g high, under the sector %v's mesh",
							c.at, c.height, box)
					}
					ws[v] = w
				}
				if !coversNothing(ws) {
					drawn = append(drawn, ws)
				}
			}
			var want [][9]uint32
			for _, ws := range mended(drawn) {
				var key [9]uint32
				for v := range 3 {
					copy(key[3*v:], ws[v][:])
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
			// laying, the ways up off a sliver of a face turn with them, and a corner strayed
			// a unit welds, or stands on another's edge, in one plane and not the other
			loose := int32(math.Ceil(float64(nearly / tile.Step)))
			miss := unmatched(got, want, loose, 255)
			if level < lod.L4 && (miss > 0 || len(got) != len(want)) {
				t.Errorf("the sector %v at %v keeps %d triangles, %d drawn, %d of them none's "+
					"within %g m", box, level, len(got), len(want), miss, nearly)
			}
			astray += max(miss, len(want)-len(got), len(got)-len(want))
			strict += unmatched(got, want, 1, 2)
			flat += unmatched(got, want, 1, 255)
			meshes++
			kept += len(got)
		}
		if meshes+coarser != cols*cols || meshes == 0 || kept == 0 || strict*500 > kept ||
			astray*500 > kept {
			t.Errorf("%d meshes of %d triangles at %v, %d of them none's within a unit, %d none's "+
				"within %g m, %d sectors served coarser", meshes, kept, level, strict, astray,
				nearly, coarser)
		}
		t.Logf("L%d: %d sectors, %d triangles kept, %d of them none's within a unit, %d none's "+
			"within a unit of place and height, %d none's within %g m; %d sectors served by the "+
			"strategic scale's mesh", level, meshes, kept, strict, flat, astray, nearly, coarser)
	}
}

// TestTheGroundFromAfarStandsOnTheReliefsSparsePointsTheHeightsNeed holds each step of the
// ground from afar, a tier's tiles, to the relief's points of its rungs, standing where they
// tell the heights past its tolerance, and of its sparsest: those points and no others are its
// cells, none of a road's but where Baking.Afar asks.
func TestTheGroundFromAfarStandsOnTheReliefsSparsePointsTheHeightsNeed(t *testing.T) {
	m, n, dir := bakedFunchal(t)
	m = m.filled()
	b := Baking{}.filled(m)
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(funchalSide, funchalSide))
	steps := b.steps(m)
	if len(steps) != 5 || steps[0].tier != 1 || steps[0].from != 2 || steps[0].sparsest != 5 ||
		steps[0].tolerance != 2 || steps[3].sparsest != 7 || steps[4].from != 6 ||
		steps[4].sparsest != 7 || steps[4].tolerance != b.Tolerances[lod.L5] {
		t.Fatalf("the steps from afar %+v", steps)
	}
	// sites are a step's cells' points over the level, those of a road's counted apart
	sites := func(dir string, s afarStep) (map[geom.Vec]bool, int) {
		read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if tiers := read.AfarTiers(); len(tiers) != len(steps) {
			t.Fatalf("the manifest tells the ground from afar in the tiers %v", tiers)
		}
		side := m.Tile * float32(int(1)<<s.tier)
		across := int(math.Ceil(funchalSide / float64(side)))
		out, roads := map[geom.Vec]bool{}, 0
		for i := range across * across {
			far, err := read.GroundOf(s.tier, i%across, i/across)
			if err != nil || far == nil || len(far.Meshes) != 1 || far.Read(0) != nil {
				t.Fatalf("the ground from afar of tier %d: %v, %v", s.tier, far, err)
			}
			ms := &far.Meshes[0]
			if lod.Level(ms.Finest) != lod.L5 || lod.Level(ms.Coarsest) != lod.L5 {
				t.Errorf("the ground from afar drawn from L%d to L%d", ms.Finest, ms.Coarsest)
			}
			for k := 0; k < len(ms.Indices); k += 3 {
				// a cell's fan: its point first
				v := far.Vertex(ms, int(ms.Indices[k]))
				if Kind(v.Kind) != Ground {
					roads++
					continue
				}
				if inSquare(v.At, ms.Square) && inSquare(v.At, world) {
					out[v.At] = true
				}
			}
		}
		return out, roads
	}
	near := func(at geom.Vec, in map[geom.Vec]bool) bool {
		for o := range in {
			if d := at.Sub(o); d.X*d.X+d.Y*d.Y < 1.0/64/64 {
				return true
			}
		}
		return false
	}
	// stands holds each step to the points standing over ground and says how many tier 1 has
	stands := func(ground func(geom.Vec) float32) int {
		standing := 0
		for _, s := range steps {
			want := map[geom.Vec]bool{}
			for _, p := range plane.Coarse(world, m.Apart, m.Seed, ground, s.sparsest+1,
				s.from) {
				if p.Keep >= s.tolerance {
					want[p.At] = true
				}
			}
			got, roads := sites(dir, s)
			for at := range want {
				if !near(at, got) {
					t.Errorf("the point at %v stands in tier %d, its ground has no cell round "+
						"it", at, s.tier)
				}
			}
			least := m.Apart * float32(int(1)<<s.from)
			for at := range got {
				if !near(at, want) {
					t.Errorf("tier %d's ground has a cell round %v, no point standing there",
						s.tier, at)
				}
				for o := range got {
					if d := at.Sub(o); o != at && d.X*d.X+d.Y*d.Y < least*least*0.99 {
						t.Errorf("tier %d's points at %v and %v stand nearer than %g", s.tier,
							at, o, least)
					}
				}
			}
			if len(want) == 0 || roads > 0 {
				t.Errorf("tier %d's ground stands on %d points, %d of its triangles a road's",
					s.tier, len(want), roads)
			}
			if s.tier == 1 {
				standing = len(got)
			}
			t.Logf("tier %d: %d points no nearer than %g m", s.tier, len(got), least)
		}
		return standing
	}
	relief := stands(m.Ground)
	// on level ground the sparsest rung stands alone but where too few round a point tell a plane
	level := m
	level.Ground = func(geom.Vec) float32 { return 3 }
	k := &baking{m: level, n: n, b: b, width: funchalSide, height: funchalSide, tiles: m.level,
		step: m.level.HeightStep()}
	if _, err := k.afar(dir); err != nil {
		t.Fatal(err)
	}
	if flat := stands(level.Ground); flat >= relief {
		t.Errorf("tier 1 stands on %d points on level ground, %d over the relief", flat, relief)
	}
	// the roads asked for lie over it
	k.m, k.b = m, Baking{Afar: MainRoad}.filled(m)
	if _, err := k.afar(dir); err != nil {
		t.Fatal(err)
	}
	if _, roads := sites(dir, steps[0]); roads == 0 {
		t.Error("the main roads asked for lie nowhere over the ground from afar")
	}
}

// TestEveryStepFromAfarKeepsTheGroundOfItsTier bakes testdata/flat with covers and a coastline
// round its hill: each step's tier keeps a mesh a tile drawn at L5, its vertices within half as
// much again as the step's tolerance of the map's heights (the last, whose points cannot tell
// L5's everywhere, within a quarter of their spacing), its shore, where its sea's triangles meet
// its land's, within a quarter of the step's spacing of the coastline at the median, a coast
// lower than its tolerance, and no nearer than a finer step's; and
// the ground from afar written alone over the level baked, a window a tile, is what the bake
// wrote.
func TestEveryStepFromAfarKeepsTheGroundOfItsTier(t *testing.T) {
	cover := func(c mapfile.Cell) uint8 {
		if c.Height > 30 {
			return 3
		}
		return uint8(int(c.Middle.X/64) % 3)
	}
	b := Baking{Cover: cover}
	dir := t.TempDir()
	read := bakedFlatIn(t, coastedFlat(t), dir, b)
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m = m.filled()
	steps := b.filled(m).steps(m)
	if tiers := read.AfarTiers(); len(steps) != 4 || !slices.Equal(tiers, []int{1, 2, 3, 4}) {
		t.Fatalf("the ground from afar in the tiers %v, %d steps", tiers, len(steps))
	}
	step := read.HeightStep()
	kept := map[string][]byte{}
	finer := 0.0
	for _, s := range steps {
		side := m.Tile * float32(int(1)<<s.tier)
		across := int(math.Ceil(2048 / float64(side)))
		sea, land := map[geom.Vec]bool{}, map[geom.Vec]bool{}
		worst, triangles := float32(0), 0
		for i := range across * across {
			col, row := i%across, i/across
			g, err := read.GroundOf(s.tier, col, row)
			if err != nil || g == nil || len(g.Meshes) != 1 || g.Read(0) != nil {
				t.Fatalf("tier %d's tile %d_%d keeps %v: %v", s.tier, col, row, g, err)
			}
			ms := &g.Meshes[0]
			if lod.Level(ms.Finest) != lod.L5 || lod.Level(ms.Coarsest) != lod.L5 {
				t.Errorf("tier %d drawn from L%d to L%d", s.tier, ms.Finest, ms.Coarsest)
			}
			triangles += len(ms.Indices) / 3
			for v := range len(ms.Vertices) / mapfile.VertexWords {
				at := g.Vertex(ms, v)
				worst = max(worst, f32.Abs(at.Height-m.Ground(at.At)))
				if Kind(at.Kind) == Sea {
					sea[at.At] = true
				} else {
					land[at.At] = true
				}
			}
			file := filepath.Join(dir, fmt.Sprint(s.tier), fmt.Sprintf("%d_%d", col, row),
				"ground.bin")
			if kept[file], err = os.ReadFile(file); err != nil {
				t.Fatal(err)
			}
		}
		// the shore: where the sea's triangles meet the land's
		var shore []geom.Vec
		for at := range sea {
			if land[at] {
				shore = append(shore, at)
			}
		}
		spacing := m.Apart * float32(int(1)<<s.from)
		// a cell's corner lies between points, which tell the heights to the tolerance
		bound := 1.5 * s.tolerance
		if s == steps[len(steps)-1] {
			bound = max(bound, spacing/4)
		}
		if worst > bound+step {
			t.Errorf("tier %d lies %g m off the map's heights, its bound %g", s.tier, worst,
				bound)
		}
		var off []float64
		for _, at := range shore {
			// the road along the north runs over the sea
			if at.Y > 200 {
				off = append(off, fromRing(circleCoast(), at))
			}
		}
		slices.Sort(off)
		if len(off) == 0 {
			t.Fatalf("tier %d has no shore", s.tier)
		}
		if median := off[len(off)/2]; median > float64(spacing/4) || median < finer {
			t.Errorf("tier %d's shore off the coastline by %.1f m at the median, the finer "+
				"one's by %.1f", s.tier, median, finer)
		}
		t.Logf("tier %d's shore off the coastline: median %.1f m, most %.1f", s.tier,
			off[len(off)/2], off[len(off)-1])
		finer = off[len(off)/2]
		t.Logf("tier %d: %d triangles, %g m off the map at the most", s.tier, triangles, worst)
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "level.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for file := range kept {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	sideWas := bakeSide
	bakeSide = 128
	defer func() { bakeSide = sideWas }()
	if err := KeepAfar(m, nil, dir, "level.yaml", b); err != nil {
		t.Fatal(err)
	}
	for file, want := range kept {
		if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s written alone: %d bytes, %d baked (%v)", file, len(got), len(want), err)
		}
	}
	if again, err := os.ReadFile(filepath.Join(dir, "level.yaml")); err != nil ||
		!bytes.Equal(again, manifest) {
		t.Errorf("the manifest written alone:\n%s\nbaked:\n%s", again, manifest)
	}
}

// drawsBoardWithin reports whether any of a drawing's triangles touching a box is of the board
func drawsBoardWithin(all []drawnTriangle, box geom.AABB) bool {
	for _, tr := range all {
		if tr.kind != Ground && touches(tr.corner(0), tr.corner(1), tr.corner(2), box) {
			return true
		}
	}
	return false
}

// TestASectorKeepsItsStandardMeshWhereItDrawsTheBoard leans a tile of four sectors, each with
// a mesh of the standard scale and one of the strategic: the sector whose standard mesh draws
// a road keeps both, the others, the ground's own, its covers and its sea, their strategic mesh
// alone, drawn from L2 to L4.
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
		mesh(256, coarse, Ground, Kinds, Kinds+1), mesh(256, fine, Kinds, Kinds+2, Ground),
		mesh(384, coarse, Ground, Sea, Sea), mesh(384, fine, Sea, Sea, Ground),
	}
	bare := g.Meshes[1]
	lean(g, nil)
	levels := map[float32][][2]uint8{}
	for _, ms := range g.Meshes {
		x := ms.Square.TopLeft.X
		levels[x] = append(levels[x], [2]uint8{ms.Finest, ms.Coarsest})
		if x == 128 && !slices.Equal(ms.Vertices, bare.Vertices) {
			t.Errorf("the sector without the board keeps a mesh of no strategic scale's vertices")
		}
	}
	slices.SortFunc(levels[0], func(a, b [2]uint8) int { return int(a[0]) - int(b[0]) })
	want := map[float32][][2]uint8{0: {{2, 3}, {4, 4}}, 128: {{2, 4}}, 256: {{2, 4}},
		384: {{2, 4}}}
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
// units), the first of the kind of the triangle: two planes laid in another order work a corner
// out a float's last bits apart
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
				if d < -1 || d > 1 || v == 0 && a[3*v+w]>>24 != b[3*v+w]>>24 {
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
// where its cell lies, its neighbours that cell's neighbours, every one told both ways, as the
// board's grid reads them too (coreHolds).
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
	g := newGround(m, funchalSide, funchalSide)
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
	coreHolds(t, read)
}

// TestABakedFlatGroundHoldsTheGridsContract bakes testdata/flat, its road's strips among its
// flat squares and its hill's single points, in tiles of 512 m, and holds what the board's grid
// reads of it (coreHolds).
func TestABakedFlatGroundHoldsTheGridsContract(t *testing.T) {
	const side = 2048
	dir := t.TempDir()
	if err := Cut(os.DirFS("testdata/flat"), "level.yaml", dir, Cutting{Tile: 512}); err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := Bake(m, worked.Roads, side, side, dir, "level.yaml", Baking{}); err != nil {
		t.Fatal(err)
	}
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	coreHolds(t, read)
}

// TestAPortalIsTheLongestStretchBothOutlinesShare holds a cell's portal to the outlines it lies
// between, and its length along them: a stretch ending where a third cell meets the side, the
// longer of two, a point, the least of two points, a ring all round both ways, outlines
// millimetres apart, an edge leaving the side within reach of it, a stretch round a corner
// whose ends are both pulled to it, a ring all round but for a gap at a corner its ends are
// both pulled to, and a cell in a bay of another whose mouth its ends are both pulled to, from
// either side; each end on both outlines as coreHolds holds a baked level's.
func TestAPortalIsTheLongestStretchBothOutlinesShare(t *testing.T) {
	v := geom.NewVec
	box := [][]geom.Vec{{v(0, 0), v(4, 0), v(4, 2), v(0, 2)}}
	holed := [][]geom.Vec{
		{v(0, 0), v(10, 0), v(10, 10), v(0, 10)},
		{v(4, 4), v(4, 6), v(6, 6), v(6, 4)},
	}
	island := [][]geom.Vec{{v(4, 4), v(6, 4), v(6, 6), v(4, 6)}}
	leaving := v(1+(0.0098-0.0014)/math.Sqrt2, 2+(0.0098+0.0014)/math.Sqrt2)
	// a square 4.25 m a side and the cell round it, the corner's gap 1.5 cm across
	square := [][]geom.Vec{{v(4, 4), v(8.25, 4), v(8.25, 8.25), v(4, 8.25)}}
	gapped := [][]geom.Vec{
		{v(0, 0), v(12, 0), v(12, 12), v(0, 12)},
		{v(4, 4.0075), v(4, 8.25), v(8.25, 8.25), v(8.25, 4), v(4.0075, 4), v(4.0075, 3.5),
			v(3.5, 3.5), v(3.5, 4.0075)},
	}
	// a cell in a bay of another, the bay's mouth 7.5 mm across on a third cell's side
	bay := [][]geom.Vec{{v(0, 0), v(4, 0), v(2.5, 2.5), v(4, 4), v(5.5, 2.5), v(4.0075, 0),
		v(10, 0), v(10, 10), v(0, 10)}}
	inBay := [][]geom.Vec{{v(4, 0), v(4.0075, 0), v(5.5, 2.5), v(4, 4), v(2.5, 2.5)}}
	cases := []struct {
		name          string
		rings, theirs [][]geom.Vec
		want          [2]geom.Vec
		length        float64
	}{
		{"to a third cell", box, [][]geom.Vec{{v(0, 2), v(2, 2), v(2, 3), v(0, 3)}},
			[2]geom.Vec{v(2, 2), v(0, 2)}, 2},
		{"the longer of two", [][]geom.Vec{{v(0, 0), v(10, 0), v(10, 2), v(0, 2)}},
			[][]geom.Vec{{v(0, 2), v(3, 2), v(3, 3), v(6, 3), v(6, 2), v(10, 2), v(10, 5),
				v(0, 5)}},
			[2]geom.Vec{v(10, 2), v(6, 2)}, 4},
		{"a point", [][]geom.Vec{{v(0, 0), v(1, 0), v(1, 1), v(0, 1)}},
			[][]geom.Vec{{v(1, 1), v(2, 1), v(2, 2), v(1, 2)}}, [2]geom.Vec{v(1, 1), v(1, 1)}, 0},
		{"the least of two points", box,
			[][]geom.Vec{{v(0, 2), v(2, 3), v(4, 2), v(4, 5), v(0, 5)}},
			[2]geom.Vec{v(0, 2), v(0, 2)}, 0},
		{"a hole all round", holed, island, [2]geom.Vec{v(4, 4), v(6, 6)}, 8},
		{"an island all round", island, holed, [2]geom.Vec{v(4, 4), v(6, 6)}, 8},
		{"millimetres apart", box, [][]geom.Vec{{v(0, 2.003), v(2, 2.002), v(2, 3), v(0, 3)}},
			[2]geom.Vec{v(2, 2.002), v(0, 2)}, 2},
		{"leaving within reach",
			[][]geom.Vec{{v(0, 0), v(4, 0), v(4, 2), v(1, 2), v(0, 3)}},
			[][]geom.Vec{{v(4, 2), v(4, 4), v(0.5, 4), leaving, v(1, 2)}},
			[2]geom.Vec{v(4, 2), v(1, 2)}, 3},
		{"round a corner, its ends pulled to it", box,
			[][]geom.Vec{{v(-1, 0.007), v(0, 0.007), v(0, 0), v(0.007, 0), v(0.007, -1),
				v(-1, -1)}},
			[2]geom.Vec{v(0, 0), v(0, 0)}, 0},
		{"nearly all round, its ends pulled to a corner", square, gapped,
			[2]geom.Vec{v(4, 4), v(8.25, 8.25)}, 16.985},
		{"round a cell in its bay", bay, inBay, [2]geom.Vec{v(2.5, 2.5), v(5.5, 2.5)}, 10.07},
		{"in a bay all round", inBay, bay, [2]geom.Vec{v(2.5, 2.5), v(5.5, 2.5)}, 10.077},
	}
	for _, c := range cases {
		run := portalOf(c.rings, sidesOf(c.rings, nil), boxOf(slices.Concat(c.rings...)),
			c.theirs, turning(c.rings))
		if run.ends != c.want && run.ends != [2]geom.Vec{c.want[1], c.want[0]} {
			t.Errorf("%s: the portal runs %v, want %v", c.name, run.ends, c.want)
		}
		if math.Abs(run.length-c.length) > 0.005 {
			t.Errorf("%s: the portal %g long, want %g", c.name, run.length, c.length)
		}
		if first, last := run.run[0], run.run[len(run.run)-1]; first != run.ends[0] ||
			!run.round && last != run.ends[1] {
			t.Errorf("%s: the portal's corners %v from %v to %v", c.name, run.run, run.ends[0],
				run.ends[1])
		}
		mine, theirs := endsOff(c.rings, c.theirs, run.ends[0], run.ends[1])
		if max(mine, theirs) > DefaultTolerances[lod.L3] {
			t.Errorf("%s: the portal's ends %.3g m off the cell's outline, %.3g m off the "+
				"neighbour's", c.name, mine, theirs)
		}
	}
}

// TestAPairOfNeighboursSharesThePortalTheLesserWorkedOut pairs two cells told a portal each,
// a centimetre apart: the greater tells the lesser's, its ends the other way round, as wide,
// its kerb the other way up and its feet along its own line.
func TestAPairOfNeighboursSharesThePortalTheLesserWorkedOut(t *testing.T) {
	v := geom.NewVec
	a := &baked{cell: mapfile.Cell{ID: 0, Neighbours: []mapfile.Neighbour{{ID: 1,
		Portal: [2]geom.Vec{v(10, 0), v(0, 0)}, Width: 10, Kerb: 0.1}}},
		runs: [][]geom.Vec{{v(10, 0), v(5, 0), v(0, 0)}}}
	b := &baked{cell: mapfile.Cell{ID: 1, Way: []geom.Vec{v(-5, -2), v(20, -2)},
		Neighbours: []mapfile.Neighbour{{ID: 0, Portal: [2]geom.Vec{v(0, 0.01), v(10, 0)},
			Width: 9.99, Kerb: -0.12}}},
		runs: [][]geom.Vec{{v(0, 0.01), v(10, 0)}}}
	byID := []*baked{a, b}
	pair([]*baked{b, a}, func(id uint32) *baked { return byID[id] })
	want := mapfile.Neighbour{ID: 0, Portal: [2]geom.Vec{v(0, 0), v(10, 0)}, Width: 10,
		Kerb: -0.1, Feet: [2]float32{5, 15}}
	if got := b.cell.Neighbours[0]; got != want {
		t.Errorf("the greater tells %+v, want %+v", got, want)
	}
	if got := a.cell.Neighbours[0]; got.Portal != [2]geom.Vec{v(10, 0), v(0, 0)} ||
		got.Feet != [2]float32{} {
		t.Errorf("the lesser tells %+v", got)
	}
}

// TestAStripsLineIsKeptWithinItsCell holds a line laid along a bent strip to its cell: its
// places past the cell at either end left out, those lying straight thinned away, its middle
// halfway along it.
func TestAStripsLineIsKeptWithinItsCell(t *testing.T) {
	v := geom.NewVec
	// a strip 2 m wide, bent at a right angle round (10, 0)
	rings := [][]geom.Vec{{v(0, -1), v(11, -1), v(11, 10), v(9, 10), v(9, 1), v(0, 1)}}
	way := []geom.Vec{v(-1, 0), v(0.5, 0), v(3, 0), v(6, 0.05), v(10, 0), v(10, 4), v(10, 9.5),
		v(10, 11)}
	got := wayIn(way, rings, 0.25)
	want := []geom.Vec{v(0.5, 0), v(10, 0), v(10, 9.5)}
	if !slices.Equal(got, want) {
		t.Errorf("the line kept %v, want %v", got, want)
	}
	if m := middleOf(got, rings, boxOf(rings[0]), v(0, -1)); m != v(10, 0) {
		t.Errorf("the middle %v, want halfway along the line", m)
	}
	if wayIn([]geom.Vec{v(-2, 0), v(-1, 0), v(0.5, 0)}, rings, 0.25) != nil {
		t.Error("a line of one place within its cell kept")
	}
}

// TestACellsMiddleWithoutALineIsDeepWithinIt holds the middle of a cell of no line to the
// deepest place of its outline: a triangle's, round its inscribed circle's middle.
func TestACellsMiddleWithoutALineIsDeepWithinIt(t *testing.T) {
	v := geom.NewVec
	rings := [][]geom.Vec{{v(100, 100), v(106, 100), v(100, 108)}}
	m := middleOf(nil, rings, boxOf(rings[0]), v(100, 100))
	if d := depth(rings, m); d < 2-deepPrecision || dist64(m, v(102, 102)) > 0.2 {
		t.Errorf("the middle %v lies %g m deep, want about (102, 102), 2 m deep", m, d)
	}
}

// TestAJunctionsMiddleSeesItsArms holds the middle of a junction's middle cell bent as an L,
// its deepest place in its widening arm, out of sight of the other's end: the junction's place
// where it lies within the cell and sees both arms' ends, else a place of the cell seeing both,
// as deep as one is.
func TestAJunctionsMiddleSeesItsArms(t *testing.T) {
	v := geom.NewVec
	rings := [][]geom.Vec{{v(0, 0), v(14, -3), v(14, 6), v(2, 3), v(2, 10), v(0, 10)}}
	box := boxOf(rings[0])
	ends := []geom.Vec{v(14, 1.5), v(1, 10)}
	sees := func(at geom.Vec) bool {
		for _, m := range ends {
			if -depth(rings, farthestOut(rings, at, m)) > 0.25 {
				return false
			}
		}
		return true
	}
	deep := deepest(rings, box, v(0, 0))
	if sees(deep) {
		t.Fatalf("the deepest place %v sees both arms' ends", deep)
	}
	if m := junctionMiddle([]geom.Vec{v(1, 1.5)}, ends, rings, box, deep, 0.25); m != v(1, 1.5) {
		t.Errorf("the middle %v, want the junction's place", m)
	}
	m := junctionMiddle([]geom.Vec{v(6, 6)}, ends, rings, box, deep, 0.25)
	if d := depth(rings, m); !sees(m) || d < 1 {
		t.Errorf("the middle %v, %g m deep, sees both arms' ends: %v", m, d, sees(m))
	}
}

// TestAStretchsFeetLieOnItsMiddlesSideOfItsLine holds the feet of a stretch to the side of its
// line its middle is nearest: of a line up and back down a narrow cell, the stretch between the
// two, the way down; of a line come round to within a metre of its start, the stretch round
// its start, the line's first metres.
func TestAStretchsFeetLieOnItsMiddlesSideOfItsLine(t *testing.T) {
	v := geom.NewVec
	cases := []struct {
		name     string
		way, run []geom.Vec
		want     [2]float32
	}{
		{"up and back down", []geom.Vec{v(0, 0), v(0, 10), v(2, 10), v(2, 0)},
			[]geom.Vec{v(0.9, 2), v(1.2, 6)}, [2]float32{16, 20}},
		{"come round", []geom.Vec{v(0, 0), v(10, 0), v(10, 10), v(0, 10), v(0, 1)},
			[]geom.Vec{v(3, -1), v(-1, -1), v(-1, 3)}, [2]float32{0, 3}},
	}
	for _, c := range cases {
		got := feetOf(c.way, c.run)
		if f32.Abs(got[0]-c.want[0]) > 0.01 || f32.Abs(got[1]-c.want[1]) > 0.01 {
			t.Errorf("%s: the feet %v, want %v", c.name, got, c.want)
		}
	}
}

// TestAFootAtItsLinesEndLiesOnItAsAFloat32Sums holds the feet of a stretch past a long line's
// end, far from the world's corner, to the line's length as a reader sums it in float32: a foot
// past it lay on no piece of the line, and a walk took the line's start for it.
func TestAFootAtItsLinesEndLiesOnItAsAFloat32Sums(t *testing.T) {
	var way []geom.Vec
	for k := range 100 {
		way = append(way, geom.NewVec(39490.76+3.9352*float32(k), 11973.738-1.2991*float32(k)))
	}
	end := way[len(way)-1]
	feet := feetOf(way, []geom.Vec{end.Add(geom.NewVec(1, 0)), end.Add(geom.NewVec(30, 10))})
	var length float32
	for k := 1; k < len(way); k++ {
		d := way[k].Sub(way[k-1])
		length += f32.Hypot(d.X, d.Y)
	}
	if feet[0] != feet[1] || feet[1] > length || feet[1] < length-0.01 {
		t.Errorf("the feet %v by a line %v long", feet, length)
	}
}

// TestALineInItsCellTurnsBackNowhereGoingStraightKeepsWithin holds a line folding twice amid a
// box, the second fold showing only once the first is gone, and once round a wall going
// straight would cross: thinned of both folds, it keeps the one round the wall.
func TestALineInItsCellTurnsBackNowhereGoingStraightKeepsWithin(t *testing.T) {
	v := geom.NewVec
	box := [][]geom.Vec{{v(-1, -2), v(30, -2), v(30, 2), v(-1, 2)}}
	way := []geom.Vec{v(0, 0), v(5, 0), v(4.5, 0.3), v(5.2, 0.1), v(4.8, 0.2), v(10, 0),
		v(20, 0)}
	got := unfoldedIn(way, box)
	if n, _ := folds(got, box); n > 0 || got[0] != way[0] || got[len(got)-1] != way[len(way)-1] {
		t.Errorf("the line %v from %v", got, way)
	}
	// a wall up from the box's floor to a metre short of its ceiling, the line round its end
	walled := [][]geom.Vec{{v(-1, -2), v(10, -2), v(10, 1), v(10.2, 1), v(10.2, -2), v(30, -2),
		v(30, 2), v(-1, 2)}}
	round := []geom.Vec{v(0, 0), v(9.9, 1.5), v(10.1, 1.5), v(10.3, 0), v(20, 0)}
	if got := unfoldedIn(round, walled); len(got) != len(round) {
		t.Errorf("the line round the wall %v from %v", got, round)
	}
}

// TestABakedMeshMarksTheCornersWhereTheGroundRisesOutOfTheSea bakes a strip of the sea at zero
// and a slope rising from it: the corners on the line between them stand on the shore, those
// out in the sea and up the slope do not.
func TestABakedMeshMarksTheCornersWhereTheGroundRisesOutOfTheSea(t *testing.T) {
	var s lib.Mesh
	for _, tr := range [4][3][3]float32{
		{{0, 0, 0}, {10, 0, 0}, {0, 5, 0}},
		{{10, 0, 0}, {10, 5, 0}, {0, 5, 0}},
		{{0, 5, 0}, {10, 5, 0}, {0, 10, 4}},
		{{10, 5, 0}, {10, 10, 4}, {0, 10, 4}},
	} {
		for _, c := range tr {
			s.Positions = append(s.Positions, c[:]...)
			s.Normals = append(s.Normals, 0, 0, 1)
		}
		s.Tags = append(s.Tags, uint64(Ground))
	}
	const step = 0.05
	box := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(16, 16))
	ms, err := meshesOver(s, []geom.AABB{box}, func(geom.AABB) geom.Vec { return geom.Vec{} },
		step, [Kinds]render.Taking{}, [2]lod.Level{lod.L2, lod.L3}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := &mapfile.Ground{Step: step}
	m := &ms[0]
	if len(m.Indices) != 12 {
		t.Fatalf("%d indices, want the four triangles'", len(m.Indices))
	}
	for _, i := range m.Indices {
		v := g.Vertex(m, int(i))
		if want := v.At.Y == 5; v.Shore != want {
			t.Errorf("the corner at %v %g high on the shore %v, want %v", v.At, v.Height,
				v.Shore, want)
		}
	}
}
