package mosaic

import (
	"math"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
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
			if s := g.sectors[i]; s.shown && g.parts[s.part].state != full && s.tolerance < plainly {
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
					if !((d1 < -eps || d2 < -eps || d3 < -eps) && (d1 > eps || d2 > eps || d3 > eps)) {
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

func TestARoadIsCutWhereItLeavesAPart(t *testing.T) {
	g := newGround(Map{Tile: 100}, 400, 400, Config{}.filled())
	// east along y 50 through four parts, ending five metres into the last
	path := []geom.Vec{geom.NewVec(20, 50), geom.NewVec(150, 50), geom.NewVec(305, 50)}
	got := g.stretches(path, 2, 0)
	if len(got) != 3 {
		t.Fatalf("%d stretches, want three: the stub in the last part goes with the third", len(got))
	}
	var run float32
	for k, s := range got {
		run += length(s.path)
		head, tail := float32(lead), float32(lead)
		if k == 0 {
			head = 2
		}
		if k == len(got)-1 {
			tail = 0
		}
		if s.head != head || s.tail != tail {
			t.Errorf("the stretch %d has a lead of %g and %g, want %g and %g", k, s.head, s.tail,
				head, tail)
		}
		if k > 0 && s.path[0] != got[k-1].path[len(got[k-1].path)-1] {
			t.Errorf("the stretch %d begins at %v, not where the one before ends", k, s.path[0])
		}
		if k < 2 && s.path[len(s.path)-1].X != float32(100*(k+1)) {
			t.Errorf("the stretch %d ends at %v, not at the part's edge", k, s.path[len(s.path)-1])
		}
	}
	if d := run - length(path); d < -1e-2 || d > 1e-2 {
		t.Errorf("the stretches are %g long together, the road %g", run, length(path))
	}
}

// cellsOf is how many cells of the game's a ground of one road has once its parts stand at a
// state
func cellsOf(t *testing.T, path []geom.Vec, s state) int {
	t.Helper()
	m := Map{
		Tile:    4096,
		Section: Section{Lanes: 2, Lane: 3.5, Walk: 2.5, Kerb: 0.15, Verge: 1.5},
	}
	if path != nil {
		m.Roads = []Road{{Path: path}}
	}
	g := newGround(m, 1200, 1000, Config{}.filled())
	whole(g, s)
	g.plane.Update(math.MaxInt)
	return g.plane.Cells()
}

func TestARoadIsFewCellsOfTheGames(t *testing.T) {
	// level ground has a few cells of its own: what a road adds is the road's
	bare := cellsOf(t, nil, full)
	straight := []geom.Vec{geom.NewVec(100, 500), geom.NewVec(1100, 500)}
	bend := []geom.Vec{geom.NewVec(100, 300)}
	for a := 0.0; a <= math.Pi/2+1e-9; a += math.Pi / 2 / 48 {
		bend = append(bend, geom.NewVec(570+60*float32(math.Sin(a)), 360-60*float32(math.Cos(a))))
	}
	bend = append(bend, geom.NewVec(630, 800))
	for _, c := range []struct {
		name string
		path []geom.Vec
		most int
	}{
		{"a kilometre straight", straight, 70},
		{"a kilometre with a quarter turn of 60 m", bend, 150},
	} {
		got := cellsOf(t, c.path, full) - bare
		if got <= 0 || got > c.most {
			t.Errorf("%s is %d cells of the game's, want %d at the most: two lanes, two "+
				"pavements and the verges closing them, long on a straight", c.name, got, c.most)
		}
		t.Logf("%s: %d cells of the game's", c.name, got)
	}
	if n := cellsOf(t, straight, outlined); n != 0 {
		t.Errorf("a ground in outline has %d cells of the game's, want none", n)
	}
}
