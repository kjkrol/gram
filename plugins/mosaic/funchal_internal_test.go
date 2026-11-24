package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// TestTheBoardOfFunchal lays the roads of a stretch of Funchal, roads/site's
// testdata/funchal (© OpenStreetMap contributors, under the ODbL), as the ground's board, in
// full in every part: every junction of the ground laid as its shape says, every roundabout's
// sectors closing round its island, no cell in pieces nor with more than 32 neighbours, and
// every lane's own line in that lane's cell.
func TestTheBoardOfFunchal(t *testing.T) {
	m, err := Load(os.DirFS("../roads/site/testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const side = 592
	g := newGround(m, side, side, Config{}.filled())
	whole(g, full)
	for g.plane.Pending() {
		g.plane.Update(math.MaxInt)
	}
	n, b := m.Roads, g.board
	if len(g.parts) != 4 {
		t.Fatalf("the ground is laid in %d parts, want 4", len(g.parts))
	}
	ground := 0
	for _, j := range n.Junctions {
		if j.Level == 0 {
			ground++
		}
	}
	if r := b.Report; r.Junctions != ground || r.Stopgaps != 0 || r.Off != 0 {
		t.Errorf("of %d junctions of the ground %d laid, %d as stopgaps, %d off the ground",
			ground, r.Junctions, r.Stopgaps, r.Off)
	}
	ids := cellIDs(t, g)
	kinds := map[site.Kind]int{}
	for _, c := range b.Cells {
		kinds[c.Kind]++
	}
	want := map[site.Kind]int{site.Lane: 136, site.Pavement: 28, site.Verge: 223,
		site.Middle: 53, site.Sector: 6, site.Island: 1}
	for k, c := range want {
		if kinds[k] != c {
			t.Errorf("%d cells of %vs, want %d", kinds[k], k, c)
		}
	}
	var rings [][]geom.Vec
	var buf []uid.UID64
	for gr, id := range ids {
		rings = g.plane.Rings(id, rings[:0])
		pieces := 0
		for _, r := range rings {
			if area2(r) > 0 {
				pieces++
			}
		}
		if pieces != 1 {
			t.Errorf("the cell %+v is in %d pieces", b.Cells[gr-1], pieces)
		}
		if buf = g.plane.Neighbours(id, buf[:0]); len(buf) > 32 {
			t.Errorf("the cell %+v has %d neighbours", b.Cells[gr-1], len(buf))
		}
	}
	roundabouts := 0
	for ji, j := range n.Junctions {
		if j.Ring == nil {
			continue
		}
		roundabouts++
		if !closes(g, ids, ji, j) {
			t.Errorf("the roundabout at %v: its sectors close round no island", j.Ring.Centre)
		}
	}
	if roundabouts != 1 {
		t.Errorf("%d roundabouts, want 1", roundabouts)
	}
	if places, astray := lanesAstray(g, ids, n); places < 10000 || astray > 0 {
		t.Errorf("of %d places along the lanes' own lines %d lie in another cell", places,
			astray)
	}
}

// cellIDs is every group's cell of the game's on the plane
func cellIDs(t *testing.T, g *ground) map[plane.Group]uid.UID64 {
	t.Helper()
	ids := map[plane.Group]uid.UID64{}
	for _, p := range g.board.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		if _, ok := ids[p.Group]; ok {
			continue
		}
		id, ok := g.plane.CellAt(p.At)
		if !ok {
			t.Fatalf("no cell where a point of %+v stands", g.board.Cells[p.Group-1])
		}
		ids[p.Group] = id
	}
	if len(ids) != len(g.board.Cells) {
		t.Fatalf("%d of %d cells on the plane", len(ids), len(g.board.Cells))
	}
	return ids
}

func area2(r []geom.Vec) float64 {
	var a float64
	for k := range r {
		p, q := r[k], r[(k+1)%len(r)]
		a += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return a / 2
}

// closes reports whether a roundabout's sectors are each the next's neighbour and its
// island's, all round
func closes(g *ground, ids map[plane.Group]uid.UID64, ji int, j roads.Junction) bool {
	sectors := map[int]uid.UID64{}
	var island uid.UID64
	for k, c := range g.board.Cells {
		switch {
		case c.Junction != ji:
		case c.Kind == site.Sector:
			sectors[c.Piece] = ids[plane.Group(k+1)]
		case c.Kind == site.Island && len(j.Islands[c.Piece]) == len(j.Ring.Island):
			island = ids[plane.Group(k+1)]
		}
	}
	if len(sectors) != len(j.Ring.Cuts) || island == 0 {
		return false
	}
	var buf []uid.UID64
	for k := range len(sectors) {
		buf = g.plane.Neighbours(sectors[k], buf[:0])
		next, round := false, false
		for _, id := range buf {
			next = next || id == sectors[(k+1)%len(sectors)]
			round = round || id == island
		}
		if !next || !round {
			return false
		}
	}
	return true
}

// lanesAstray samples every lane's own line every half a metre where its points stand: how
// many places, and how many lie in a cell of another
func lanesAstray(
	g *ground, ids map[plane.Group]uid.UID64, n *roads.Network,
) (places, astray int) {
	type strip struct{ stretch, strip int }
	mine := map[strip]map[uid.UID64]bool{}
	reach := map[strip][2]float32{}
	for gr, c := range g.board.Cells {
		if c.Kind != site.Lane {
			continue
		}
		k := strip{c.Stretch, c.Strip}
		if mine[k] == nil {
			mine[k] = map[uid.UID64]bool{}
			reach[k] = [2]float32{float32(math.Inf(1)), float32(math.Inf(-1))}
		}
		mine[k][ids[plane.Group(gr+1)]] = true
	}
	for _, p := range g.board.Points {
		if p.Group == 0 || p.Drawn || p.Kind != site.Lane {
			continue
		}
		c := g.board.Cells[p.Group-1]
		k := strip{c.Stretch, c.Strip}
		s := along(n.Stretches[c.Stretch].Laid(), p.At)
		reach[k] = [2]float32{min(reach[k][0], s), max(reach[k][1], s)}
	}
	for k, cells := range mine {
		path := n.Stretches[k.stretch].Laid()
		off := n.Stretches[k.stretch].Across.Strips[k.strip].Offset
		for s := reach[k][0]; s <= reach[k][1]; s += 0.5 {
			at, ok := beside(path, s, off)
			if !ok {
				continue
			}
			places++
			if id, _ := g.plane.CellAt(at); !cells[id] {
				astray++
			}
		}
	}
	return places, astray
}

// along is how far along a path the place nearest at lies
func along(path []geom.Vec, at geom.Vec) float32 {
	best, out := math.Inf(1), float32(0)
	var run float32
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		t := max(0, min(1, ((at.X-a.X)*d.X+(at.Y-a.Y)*d.Y)/(l*l)))
		e := at.Sub(geom.NewVec(a.X+t*d.X, a.Y+t*d.Y))
		if dd := math.Hypot(float64(e.X), float64(e.Y)); dd < best {
			best, out = dd, run+t*l
		}
		run += l
	}
	return out
}

// beside is the place off to a path's left at s along it, none where the path turns sharply
// there: a lane's line is read where the way it runs over a metre and over three agree
func beside(path []geom.Vec, s, off float32) (geom.Vec, bool) {
	point := func(s float32) geom.Vec {
		var run float32
		for k := 1; k < len(path); k++ {
			d := path[k].Sub(path[k-1])
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if run+l >= s || k == len(path)-1 {
				t := max(0, min(1, (s-run)/l))
				return geom.NewVec(path[k-1].X+t*d.X, path[k-1].Y+t*d.Y)
			}
			run += l
		}
		return path[0]
	}
	way := func(span float32) (float32, float32) {
		d := point(s + span).Sub(point(s - span))
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		return d.X / l, d.Y / l
	}
	x1, y1 := way(0.5)
	x3, y3 := way(1.5)
	if x1*x3+y1*y3 < 0.7 {
		return geom.Vec{}, false
	}
	at := point(s)
	return geom.NewVec(at.X-y1*off, at.Y+x1*off), true
}
