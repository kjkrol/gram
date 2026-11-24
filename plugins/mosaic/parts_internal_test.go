package mosaic

import (
	"math"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/uid"
)

// seen is a world of sectors 64 a side looked at from a place: closely within near of it,
// from afar within far, not at all past that
type seen struct {
	at        geom.Vec
	near, far float32
}

var _ levels = (*seen)(nil)

func (s *seen) SectorsLen() int     { return (testSide / 64) * (testSide / 64) }
func (s *seen) SectorSide() float32 { return 64 }

func (s *seen) LevelAt(x, y float32) lod.Level {
	switch d := float32(math.Hypot(float64(x-s.at.X), float64(y-s.at.Y))); {
	case d < s.near:
		return lod.L2
	case d < s.far:
		return lod.L4
	}
	return lod.Omitted
}

// settle steps the ground till every part stands as wanted and nothing waits, a few steps
// more than a part lingers, and gives how many times the picture was swapped
func settle(t *testing.T, g *ground, r levels, check func()) (swaps int) {
	t.Helper()
	quiet := 0
	for range 20000 {
		g.step(r, func(int, []float32) {}, func() {
			swaps++
			if check != nil {
				check()
			}
		})
		for i := range g.sectors {
			s := g.sectors[i]
			if s.shown && g.parts[s.part].state != full && s.tolerance < plainly {
				t.Fatalf("the sector %d is shown at %g before its part stands in full", i,
					s.tolerance)
			}
		}
		done := g.applying == nil && g.asked == 0 && len(g.ready) == 0 && !g.plane.Pending() &&
			g.stale == 0 && !g.staged
		for i := range g.parts {
			done = done && g.parts[i].state == g.parts[i].want
		}
		for i := range g.sectors {
			done = done && g.sectors[i].tolerance == g.sectors[i].wanted
		}
		if quiet++; !done {
			quiet = 0
		}
		if quiet > min(g.cfg.Linger, 8)+2 {
			return swaps
		}
		time.Sleep(200 * time.Microsecond)
	}
	t.Fatal("the ground never settled")
	return swaps
}

func states(g *ground) (n [3]int) {
	for i := range g.parts {
		n[g.parts[i].state]++
	}
	return n
}

// holes is how many places of the parts that stand lie under no triangle
func holes(g *ground) int {
	n := 0
	for i := range g.parts {
		p := &g.parts[i]
		if p.state == bare {
			continue
		}
		const every = 2.0
		tris := g.surface(geom.NewAABB(p.box.TopLeft.Sub(geom.NewVec(64, 64)),
			p.box.BottomRight.Add(geom.NewVec(64, 64))))
		for x := p.box.TopLeft.X + 1; x < p.box.BottomRight.X; x += every {
		place:
			for y := p.box.TopLeft.Y + 1; y < p.box.BottomRight.Y; y += every {
				px, py := float64(x), float64(y)
				for k := 0; k+triangleFloats <= len(tris); k += triangleFloats {
					ax, ay := float64(tris[k]), float64(tris[k+1])
					bx, by := float64(tris[k+4]), float64(tris[k+5])
					cx, cy := float64(tris[k+8]), float64(tris[k+9])
					if px < min(ax, bx, cx) || px > max(ax, bx, cx) ||
						py < min(ay, by, cy) || py > max(ay, by, cy) {
						continue
					}
					off := func(ux, uy, vx, vy float64) float64 {
						return ((px-vx)*(uy-vy) - (ux-vx)*(py-vy)) / math.Hypot(ux-vx, uy-vy)
					}
					d1, d2, d3 := off(ax, ay, bx, by), off(bx, by, cx, cy), off(cx, cy, ax, ay)
					const eps = 0.01
					neg := d1 < -eps || d2 < -eps || d3 < -eps
					if !(neg && (d1 > eps || d2 > eps || d3 > eps)) {
						continue place
					}
				}
				n++
			}
		}
	}
	return n
}

func TestTheGroundComesAndGoesPartByPartAsItIsLookedAt(t *testing.T) {
	cfg := Config{Linger: 3}.filled()
	g := newGround(testMapCut(t), testSide, testSide, cfg)
	// from the north-west corner: the part there in full, those round it in outline
	r := &seen{at: geom.NewVec(40, 40), near: 80, far: 200}
	if swaps := settle(t, g, r, nil); swaps != 1 {
		t.Errorf("the ground was shown %d times before its first frame, want once", swaps)
	}
	first := states(g)
	if first[full] != 1 || first[outlined] == 0 || first[bare] == 0 {
		t.Fatalf("looked at from a corner %d parts are full, %d outlined, %d bare", first[full],
			first[outlined], first[bare])
	}
	if g.parts[0].state != full || g.parts[8].state != bare {
		t.Fatalf("the part looked at is %d, the farthest %d", g.parts[0].state, g.parts[8].state)
	}
	if n := holes(g); n > 0 {
		t.Errorf("%d places of the parts standing have no ground", n)
	}
	cells, _ := g.plane.Drawn(), 0

	// to the far corner, the picture whole whenever it is shown
	r.at = geom.NewVec(testSide-40, testSide-40)
	checked := 0
	settle(t, g, r, func() {
		if checked++; checked <= 4 {
			if n := holes(g); n > 0 {
				t.Errorf("shown with %d places of the parts standing without ground", n)
			}
		}
	})
	if g.parts[8].state != full || g.parts[0].state != bare {
		t.Fatalf("looked at from the far corner the part there is %d, the first %d",
			g.parts[8].state, g.parts[0].state)
	}
	if g.full != 1 {
		t.Errorf("%d parts stand in full, want the one looked at", g.full)
	}

	// and back: the ground as it first was
	r.at = geom.NewVec(40, 40)
	settle(t, g, r, nil)
	if got := states(g); got != first {
		t.Errorf("back at the corner the parts are %v, were %v", got, first)
	}
	if got := g.plane.Drawn(); got != cells {
		t.Errorf("back at the corner %d cells are drawn, %d at first", got, cells)
	}
}

func TestOfThePartsNoLongerLookedAtFewStayFull(t *testing.T) {
	cfg := Config{Linger: 1 << 30, Full: 2}.filled()
	g := newGround(testMapCut(t), testSide, testSide, cfg)
	r := &seen{near: 80, far: 1000}
	// along the diagonal: a part looked at closely at each stop
	for _, at := range []float32{40, 190, 340} {
		r.at = geom.NewVec(at, at)
		settle(t, g, r, nil)
		if g.parts[g.partAt(r.at)].state != full {
			t.Fatalf("the part looked at from %v is not full", r.at)
		}
	}
	if g.full != 2 {
		t.Errorf("%d parts stand in full, want the two the config holds", g.full)
	}
	if g.parts[0].state != outlined {
		t.Errorf("the part left first is %d, want an outline", g.parts[0].state)
	}
}

// cellsOf is how many cells of the game's a ground of one road has once its parts stand at a
// state, and how many of its board's
func cellsOf(t *testing.T, path []geom.Vec, s state) (all, board int) {
	t.Helper()
	m := Map{Tile: 4096}
	if path != nil {
		m.Roads = network(t, path)
	}
	g := newGround(m, 1200, 1000, Config{}.filled())
	whole(g, s)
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
		_, got := cellsOf(t, c.path, full)
		if got != 18 {
			t.Errorf("%s is %d cells of the game's, want 18: its six strips in three pieces",
				c.name, got)
		}
	}
	if n, _ := cellsOf(t, straight, outlined); n != 0 {
		t.Errorf("a ground in outline has %d cells of the game's, want none", n)
	}
}
