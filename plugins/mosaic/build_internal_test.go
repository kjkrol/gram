package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/uid"
)

const testSide = 384

// testMap is the level in testdata: a crossing in the middle of hills, a road leaving it askew
func testMap(t *testing.T) Map {
	t.Helper()
	m, err := Load(os.DirFS("../board/mapfile/testdata"), "level/level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// uncovered is how many of the ground's places, one every half a metre, lie under no triangle
// of the sectors' surfaces, and the first of them
func uncovered(g *ground, sector, side float32) (int, geom.Vec) {
	const every = 0.5
	n := int(side / every)
	covered := make([]bool, n*n)
	for sx := float32(0); sx < side; sx += sector {
		for sy := float32(0); sy < side; sy += sector {
			box := geom.NewAABB(geom.NewVec(sx, sy), geom.NewVec(sx+sector, sy+sector))
			tris := g.plane.Surface(box, nil).Positions
			for t := 0; t+9 <= len(tris); t += 9 {
				ax, ay := float64(tris[t]), float64(tris[t+1])
				bx, by := float64(tris[t+3]), float64(tris[t+4])
				cx, cy := float64(tris[t+6]), float64(tris[t+7])
				x0 := int(math.Floor(min(ax, bx, cx) / every))
				x1 := int(math.Ceil(max(ax, bx, cx) / every))
				y0 := int(math.Floor(min(ay, by, cy) / every))
				y1 := int(math.Ceil(max(ay, by, cy) / every))
				for y := max(y0, 0); y <= min(y1, n-1); y++ {
					for x := max(x0, 0); x <= min(x1, n-1); x++ {
						px, py := (float64(x)+0.5)*every, (float64(y)+0.5)*every
						// within a centimetre of the triangle: the cells' corners are kept to a
						// millimetre
						off := func(ux, uy, vx, vy float64) float64 {
							return ((px-vx)*(uy-vy) - (ux-vx)*(py-vy)) / math.Hypot(ux-vx, uy-vy)
						}
						d1, d2, d3 := off(ax, ay, bx, by), off(bx, by, cx, cy), off(cx, cy, ax, ay)
						const eps = 0.01
						neg := d1 < -eps || d2 < -eps || d3 < -eps
						pos := d1 > eps || d2 > eps || d3 > eps
						if !(neg && pos) {
							covered[y*n+x] = true
						}
					}
				}
			}
		}
	}
	holes, first := 0, geom.Vec{}
	for i, c := range covered {
		if !c {
			if holes == 0 {
				first = geom.NewVec((float32(i%n)+0.5)*every, (float32(i/n)+0.5)*every)
			}
			holes++
		}
	}
	return holes, first
}

// testMapCut is the same level cut into tiles 128 m a side and read back
func testMapCut(t *testing.T) Map {
	t.Helper()
	dir := t.TempDir()
	source := os.DirFS("../board/mapfile/testdata")
	if err := Cut(source, "level/level.yaml", dir, Cutting{Tile: 128}); err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheGroundIsWholeAtEveryTolerance(t *testing.T) {
	for name, m := range map[string]Map{"in one piece": testMap(t), "in tiles": testMapCut(t)} {
		g := newGround(m, testSide, testSide)
		if want := map[string]int{"in one piece": 1, "in tiles": 9}[name]; len(g.parts) != want {
			t.Fatalf("%s: the ground is laid in %d parts, want %d", name, len(g.parts), want)
		}
		whole(g)
		edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(testSide, testSide))
		for _, tol := range []float32{4, 2, 0.25, 0} {
			g.plane.Show(edge, tol)
			g.plane.Update(math.MaxInt)
			if holes, at := uncovered(g, 64, testSide); holes > 0 {
				t.Errorf("%s, at tolerance %v the ground has %d holes, the first at %v",
					name, tol, holes, at)
			}
		}
		// and where sectors as fine as can be lie beside sectors as coarse
		g.plane.Show(edge, 4)
		g.plane.Show(geom.NewAABB(geom.NewVec(128, 128), geom.NewVec(256, 256)), 0)
		g.plane.Update(math.MaxInt)
		if holes, at := uncovered(g, 64, testSide); holes > 0 {
			t.Errorf("%s, with a fine middle the ground has %d holes, the first at %v",
				name, holes, at)
		}
		if n := m.Roads; len(n.Stretches) != 4 || len(n.Junctions) != 1 {
			t.Errorf("%s: %d stretches and %d junctions, want 4 and 1", name,
				len(n.Stretches), len(n.Junctions))
		}
	}
}

// cellsOf is how many cells of the game's a ground of one road has laid in full, and how many
// of its board's
func cellsOf(t *testing.T, path []geom.Vec) (all, board int) {
	t.Helper()
	m := Map{Tile: 4096}
	if path != nil {
		m.Roads = network(t, path)
	}
	g := newGround(m, 1200, 1000)
	whole(g)
	g.plane.Update(math.MaxInt)
	seen := map[uid.UID64]bool{}
	if g.board != nil {
		for _, p := range g.board.Points {
			if p.Group == 0 || p.Drawn {
				continue
			}
			if id, ok := g.plane.CellAt(p.At); ok {
				seen[id] = true
			}
		}
	}
	return g.plane.Cells(), len(seen)
}

// network is the network of a road along a path, as a level's residential road of two lanes,
// a pavement and a verge either side
func network(t *testing.T, path []geom.Vec) *roads.Network {
	t.Helper()
	n, err := roads.NewNetwork(
		[]mapfile.Feature{{Tags: map[string]string{"highway": "residential"},
			Shape: mapfile.Line, Path: path}},
		roads.Table{Sections: map[string]mapfile.Section{
			"residential": {Lanes: 2, Lane: 3.5, Walk: 2.5, Kerb: 0.15, Verge: 1.5},
		}, Corner: 8},
	)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestARoadIsFewCellsOfTheGames(t *testing.T) {
	straight := []geom.Vec{geom.NewVec(100, 500), geom.NewVec(1100, 500)}
	bend := []geom.Vec{geom.NewVec(100, 300)}
	for a := 0.0; a <= math.Pi/2+1e-9; a += math.Pi / 2 / 48 {
		bend = append(bend, geom.NewVec(570+60*float32(math.Sin(a)), 360-60*float32(math.Cos(a))))
	}
	bend = append(bend, geom.NewVec(630, 800))
	for _, c := range []struct {
		name string
		path []geom.Vec
	}{
		{"a kilometre straight", straight},
		{"a kilometre with a quarter turn of 60 m", bend},
	} {
		// two lanes, two pavements and the verges closing them, each a cell from end to end
		// and cut every 400 m at the most
		_, got := cellsOf(t, c.path)
		if got != 18 {
			t.Errorf("%s is %d cells of the game's, want 18: its six strips in three pieces",
				c.name, got)
		}
	}
}
