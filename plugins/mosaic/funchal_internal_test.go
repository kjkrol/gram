package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// TestTheBoardOfFunchal lays the roads of a stretch of Funchal, roads/site's
// testdata/funchal (© OpenStreetMap contributors, under the ODbL), as the ground's board, in
// full in every part: every junction of the ground laid as its shape says and near its
// outline, every roundabout's sectors closing round its island, no cell in pieces nor with more
// than 32 neighbours, every lane's own line in that lane's cell, the squares' edges on the
// map's lines, the footways' ends on what they meet and the pavement lines walkable.
func TestTheBoardOfFunchal(t *testing.T) {
	m, err := Load(os.DirFS("../roads/site/testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const side = 592
	if tile := m.filled().Tile; math.Ceil(side/float64(tile)) != 2 {
		t.Fatalf("the ground is laid in parts of %g, want four of it", tile)
	}
	n := m.Roads
	for _, j := range n.Junctions {
		if j.Level != 0 {
			t.Errorf("a junction at %v off the ground", n.Places[j.Places[0]].At)
		}
	}
	c, err := CensusOf(m, n, side, side)
	if err != nil {
		t.Fatal(err)
	}
	if c.Unlaid != 0 {
		t.Errorf("%d junctions of the ground not laid", c.Unlaid)
	}
	want := map[site.Kind]int{site.Lane: 144, site.Pavement: 48, site.Verge: 283,
		site.Middle: 60, site.Sector: 6, site.Island: 1, site.Separator: 7, site.Islet: 1,
		site.Square: 6, site.Pedestrian: 9, site.Footway: 22, site.Green: 23}
	for k, n := range want {
		if c.Kinds[k] != n {
			t.Errorf("%d cells of %vs, want %d", c.Kinds[k], k, n)
		}
	}
	if c.Pieces != 0 || c.Over32 != 0 || c.Bare != 0 {
		t.Errorf("%d cells in pieces, %d with more than 32 neighbours, %d of the view's alone",
			c.Pieces, c.Over32, c.Bare)
	}
	if c.Rings != 1 || c.Open != 0 {
		t.Errorf("of %d roundabouts %d close round no island, want one closing", c.Rings, c.Open)
	}
	if c.Strays > 0 {
		t.Errorf("%d junctions' cells stray farther than %d m from their outlines", c.Strays,
			StrayMost)
	}
	if c.Places < 10000 || c.Astray > 0 {
		t.Errorf("of %d places along the lanes' own lines %d lie in another cell", c.Places,
			c.Astray)
	}
	// six places, at two corners of a square and where one meets a junction's corner
	if c.Edges < 1300 || c.Off > 6 {
		t.Errorf("of %d places along the squares' outlines the edge lies past half a metre "+
			"of the line at %d", c.Edges, c.Off)
	}
	// one end short, where a piece of footway laid in narrow land meets the pavement beyond
	// it, one at a point; the pavement lines unwalked where they cross a junction's corners or
	// where crossings meet them
	if c.Ends != 30 || c.Short > 1 || c.Pointed > 1 || c.Unwalked > 40 {
		t.Errorf("of %d footways' ends meeting something %d short of it, %d at a point; %.1f m "+
			"of pavement lines with no walkable cell by them", c.Ends, c.Short, c.Pointed,
			c.Unwalked)
	}
	if b := m.Lay(side, side); b.Report.Pieces[site.Green] != 0 ||
		b.Report.Pieces[site.Footway] > 1 {
		t.Errorf("before the rule of the pieces %d green strips and %d footways in pieces",
			b.Report.Pieces[site.Green], b.Report.Pieces[site.Footway])
	}
}

// TestABoardReadFromTheTilesIsTheBoardWorkedOut keeps the board of Funchal's stretch worked
// out over its tiles in them, then lays the ground of the tiles with no rule of the roads' or
// the board's run: every cell of the game's as the ground worked out has it, to a millimetre.
func TestABoardReadFromTheTilesIsTheBoardWorkedOut(t *testing.T) {
	const side = 592
	dir := t.TempDir()
	err := Cut(os.DirFS("../roads/site/testdata/funchal"), "level.yaml", dir, Cutting{Tile: 256})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	b := worked.Lay(side, side)
	if err := mapfile.CutBoard(dir, "level.yaml", b.Kept()); err != nil {
		t.Fatal(err)
	}
	network, lay := networkOf, layOf
	networkOf = func(*mapfile.File, []mapfile.Feature) (*roads.Network, error) {
		panic("the roads' network worked out of a level whose tiles carry its board")
	}
	layOf = func(*roads.Network, site.Config) *site.Board {
		panic("a board laid of a level whose tiles carry one")
	}
	read, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if read.Roads != nil || read.level == nil {
		t.Fatalf("a level whose tiles carry its board: roads %v, the level %v", read.Roads,
			read.level)
	}
	cfg := Config{}.filled()
	fromTiles := newGround(read, side, side, cfg)
	if len(fromTiles.parts) != 9 {
		t.Fatalf("the ground is laid in %d parts, want 9", len(fromTiles.parts))
	}
	settled(fromTiles)
	networkOf, layOf = network, lay
	workedOut := newGround(worked, side, side, cfg)
	settled(workedOut)
	if a, w := fromTiles.plane.Cells(), workedOut.plane.Cells(); a != w || a == 0 {
		t.Errorf("%d cells of the game's laid from the tiles, %d worked out", a, w)
	}
	if a, w := fromTiles.plane.Drawn(), workedOut.plane.Drawn(); a != w {
		t.Errorf("%d cells drawn laid from the tiles, %d worked out", a, w)
	}
	idsRead, err := cellIDs(fromTiles, workedOut.board)
	if err != nil {
		t.Fatal(err)
	}
	idsWorked, err := cellIDs(workedOut, workedOut.board)
	if err != nil {
		t.Fatal(err)
	}
	if len(idsRead) != len(idsWorked) || len(idsWorked) != len(workedOut.board.Cells) {
		t.Fatalf("%d and %d of %d cells on the planes", len(idsRead), len(idsWorked),
			len(workedOut.board.Cells))
	}
	var kinds [site.Kinds]int
	var a, w [][]geom.Vec
	for gr, id := range idsWorked {
		a = fromTiles.plane.Rings(idsRead[gr], a[:0])
		w = workedOut.plane.Rings(id, w[:0])
		kind := workedOut.board.Cells[gr-1].Kind
		kinds[kind]++
		if !sameRings(a, w, 0.001) {
			t.Errorf("the %v of the group %d laid from the tiles is not as worked out", kind, gr)
		}
	}
	t.Logf("cells compared by kind: %v", kinds)
	c, err := CensusOf(read, worked.Roads, side, side)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := CensusOf(worked, worked.Roads, side, side); c != want {
		t.Errorf("the census of the tiles' board %+v, of the board worked out %+v", c, want)
	}
}

// settled is a ground laid in full and its plane worked out
func settled(g *ground) {
	whole(g, full)
	for g.plane.Pending() {
		g.plane.Update(math.MaxInt)
	}
}

// sameRings reports whether every corner of one cell's rings has one of the other's within
// a distance, and the two have as many
func sameRings(a, b [][]geom.Vec, within float32) bool {
	var as, bs []geom.Vec
	for _, r := range a {
		as = append(as, r...)
	}
	for _, r := range b {
		bs = append(bs, r...)
	}
	if len(a) != len(b) || len(as) != len(bs) {
		return false
	}
	near := func(v geom.Vec, in []geom.Vec) bool {
		for _, u := range in {
			if d := v.Sub(u); d.X*d.X+d.Y*d.Y <= within*within {
				return true
			}
		}
		return false
	}
	for _, v := range as {
		if !near(v, bs) {
			return false
		}
	}
	for _, v := range bs {
		if !near(v, as) {
			return false
		}
	}
	return true
}
