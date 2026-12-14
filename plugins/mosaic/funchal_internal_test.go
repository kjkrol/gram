package mosaic

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// TestTheBoardOfFunchal lays the roads of a stretch of Funchal, roads/site's
// testdata/funchal (© OpenStreetMap contributors, under the ODbL), as the ground's board, in
// full in every part: every junction of the ground laid as its shape says and near its
// outline, every roundabout's sectors closing round its island, no cell in pieces nor with more
// than 32 neighbours, every lane's own line in that lane's cell, the squares' edges on the
// map's lines, the footways' ends on what they meet and the pavement lines walkable; its
// crossings, flights of steps and car parks laid, a crossing costing two cells at the most.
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
	want := map[site.Kind]int{site.Lane: 129, site.Pavement: 46, site.Verge: 262,
		site.Middle: 52, site.Sector: 6, site.Island: 1, site.Separator: 4, site.Islet: 2,
		site.Square: 6, site.Pedestrian: 9, site.Footway: 22, site.Green: 22, site.Crossing: 12,
		site.Steps: 2, site.CarPark: 5}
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
	if c.Ends != 30 || c.Short > 1 || c.Pointed > 1 || c.Unwalked > 34 {
		t.Errorf("of %d footways' ends meeting something %d short of it, %d at a point; %.1f m "+
			"of pavement lines with no walkable cell by them", c.Ends, c.Short, c.Pointed,
			c.Unwalked)
	}
	if c.Flights != 2 || c.FlightsShort+c.FlightsPointed > 0 {
		t.Errorf("of %d flights' ends meeting something %d short, %d at a point", c.Flights,
			c.FlightsShort, c.FlightsPointed)
	}
	// a crossing reaching a walkable cell on one side alone crosses a street with a pavement on
	// one side
	if c.Crossings != [3]int{0, 1, 11} || c.Cost > 15 || c.Costliest > 2 {
		t.Errorf("crossings by the sides they reach a walkable cell on %v, costing %d cells, "+
			"the most %d", c.Crossings, c.Cost, c.Costliest)
	}
	if c.Walks != 42 || c.WalksApart != 51 || c.Parked < 12000 {
		t.Errorf("the walkable cells in %d parts, %d with no crossing; car parks of %.0f m²",
			c.Walks, c.WalksApart, c.Parked)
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
	networkOf = func(*mapfile.File, []mapfile.Feature, bool) (*roads.Network, error) {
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
	fromTiles := newGround(read, side, side)
	if len(fromTiles.parts) != 9 {
		t.Fatalf("the ground is laid in %d parts, want 9", len(fromTiles.parts))
	}
	settled(fromTiles)
	networkOf, layOf = network, lay
	workedOut := newGround(worked, side, side)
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

// TestABoardLaidABlockAtATimeIsTheBoardLaidWhole lays the board of Funchal's stretch a block of
// the ground at a time, each block laid with the ground round it, and holds it to the board laid
// whole.
func TestABoardLaidABlockAtATimeIsTheBoardLaidWhole(t *testing.T) {
	const side = 592
	m, err := Load(os.DirFS("../roads/site/testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	whole := m.Lay(side, side)
	defer func(block, reach float32) { layBlock, layReach = block, reach }(layBlock, layReach)
	// the stretch's cells span 164 m at the most: what a block lays round it holds them whole
	layBlock, layReach = 128, 256
	sameBoards(t, m.Lay(side, side), whole)
}

// TestABlockTakesWhatTheBlockHoldingACellsLeastPointMadeOfIt merges two blocks that mend a
// cell apart, the one above it laid whole and the one below it seeing a piece of it where it
// stands: the piece in the block above is what the block below made of it, a cell of its own,
// and a point of the picture's alone names no cell.
func TestABlockTakesWhatTheBlockHoldingACellsLeastPointMadeOfIt(t *testing.T) {
	cores := []geom.AABB{
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(100, 100)),
		geom.NewAABB(geom.NewVec(0, 100), geom.NewVec(100, 200)),
	}
	sep := site.Cell{Kind: site.Separator, Stretch: -1, Strip: -1, Junction: -1}
	point := func(x, y float32, g plane.Group, drawn bool) site.Point {
		return site.Point{Point: plane.Point{At: geom.NewVec(x, y), Group: g, Drawn: drawn,
			Keep: 1}, Kind: site.Separator}
	}
	// the piece above at (60, 90), the rest of the cell below at (50, 150), its least point;
	// the picture's own point at (5, 5) less than both
	above := &site.Board{Cells: []site.Cell{sep}, Points: []site.Point{
		point(60, 90, 1, false), point(50, 150, 1, false), point(5, 5, 1, true)}}
	below := &site.Board{Cells: []site.Cell{sep, sep}, Points: []site.Point{
		point(60, 90, 2, false), point(50, 150, 1, false), point(5, 5, 1, true)}}
	m := newMerging(cores, 100, 1, 2)
	m.blocks[0].b, m.blocks[1].b = above, below
	m.take(0)
	m.take(1)
	of := map[geom.Vec]plane.Group{}
	for _, p := range m.out.Points {
		of[p.At] = p.Group
	}
	if len(m.out.Cells) != 2 || of[geom.NewVec(60, 90)] == of[geom.NewVec(50, 150)] {
		t.Errorf("%d cells, the piece above of %d, the rest of %d: want two cells",
			len(m.out.Cells), of[geom.NewVec(60, 90)], of[geom.NewVec(50, 150)])
	}
}

// sameBoards holds a board laid a block at a time to one laid whole: every point as it is, of
// a cell of the same points, the same kind and place on the roads and the same line, every
// mask once
func sameBoards(t *testing.T, parted, whole *site.Board) {
	t.Helper()
	if len(parted.Cells) != len(whole.Cells) || len(parted.Points) != len(whole.Points) ||
		len(parted.Plain) != len(whole.Plain) || len(parted.Masks) != len(whole.Masks) {
		t.Fatalf("laid a block at a time %d cells, %d points, %d plain, %d masks; whole %d, %d, "+
			"%d, %d", len(parted.Cells), len(parted.Points), len(parted.Plain),
			len(parted.Masks), len(whole.Cells), len(whole.Points), len(whole.Plain),
			len(whole.Masks))
	}
	at := map[site.Point]plane.Group{}
	for _, p := range whole.Points {
		g := p.Group
		p.Group = 0
		at[p] = g
	}
	to := map[plane.Group]plane.Group{}
	from := map[plane.Group]plane.Group{}
	for _, p := range parted.Points {
		g := p.Group
		p.Group = 0
		w, ok := at[p]
		switch {
		case !ok:
			t.Fatalf("a point laid a block at a time, none so laid whole: %+v", p)
		case (w == 0) != (g == 0) || to[w] != 0 && to[w] != g || from[g] != 0 && from[g] != w:
			t.Fatalf("a point of the cell %d laid a block at a time is of %d laid whole", g, w)
		case g != 0:
			to[w], from[g] = g, w
			wc, pc := whole.Cells[w-1], parted.Cells[g-1]
			// a cell of land no road's is numbered among its kind's as each laying meets it
			if wc.Stretch < 0 && wc.Junction < 0 {
				wc.Piece, pc.Piece = 0, 0
			}
			if wc != pc {
				t.Fatalf("a cell laid a block at a time %+v, laid whole %+v", pc, wc)
			}
			if !slices.Equal(parted.Ways[g-1], whole.Ways[w-1]) {
				t.Fatalf("the cell %+v laid a block at a time along %v, laid whole along %v", pc,
					parted.Ways[g-1], whole.Ways[w-1])
			}
		}
	}
	plain := map[site.Point]int{}
	for _, p := range whole.Plain {
		plain[p]++
	}
	for _, p := range parted.Plain {
		if plain[p]--; plain[p] < 0 {
			t.Fatalf("a plain point laid a block at a time, none so laid whole: %+v", p)
		}
	}
	masks := map[string]int{}
	for _, mask := range whole.Masks {
		masks[maskKey(mask)]++
	}
	for _, mask := range parted.Masks {
		if masks[maskKey(mask)]--; masks[maskKey(mask)] < 0 {
			t.Fatalf("a mask laid a block at a time, none so laid whole")
		}
	}
}

// TestACensusCountedAWindowAtATimeIsTheCensusOfTheWhole counts the board of Funchal's
// stretch a part of the ground at a time, laid with the parts round it alone, and holds it
// to the census of the ground laid whole; with less round a window than its cells reach, its
// cells as the whole's, the window laid as far as they do.
func TestACensusCountedAWindowAtATimeIsTheCensusOfTheWhole(t *testing.T) {
	const side = 592
	dir := t.TempDir()
	err := Cut(os.DirFS("../roads/site/testdata/funchal"), "level.yaml", dir, Cutting{Tile: 128})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	whole, err := CensusOf(m, m.Roads, side, side)
	if err != nil {
		t.Fatal(err)
	}
	defer func(side, reach float32) { censusSide, censusReach = side, reach }(censusSide,
		censusReach)
	censusSide, censusReach = 128, 256
	g := newGround(m, side, side)
	if k := newCounting(g, g.board, m.Roads, side, side); k.cols*k.rows != 25 ||
		k.reach != 2 {
		t.Fatalf("%d windows laid %d parts round their own, want 25 laid 2 round", k.cols*k.rows,
			k.reach)
	}
	parted, err := CensusOf(m, m.Roads, side, side)
	if err != nil {
		t.Fatal(err)
	}
	if parted != whole || whole.Ground == 0 {
		t.Errorf("counted a window at a time %+v, whole %+v", parted, whole)
	}
	// the cells are judged whole; what is sampled near the core's edge wants the reach
	censusReach = 128
	short, err := CensusOf(m, m.Roads, side, side)
	if err != nil || short.Kinds != whole.Kinds || short.Ground != whole.Ground ||
		short.Pieces != whole.Pieces || short.Over32 != whole.Over32 || short.Most != whole.Most {
		t.Errorf("counted a window at a time with 128 m round %+v (%v), whole %+v", short, err,
			whole)
	}
}

// whole has every part of the ground stand, here and now
func whole(g *ground) { g.stand(func(int) bool { return true }) }

// settled is a ground laid in full and its plane worked out
func settled(g *ground) {
	whole(g)
	updated(g.plane)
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

// cellIDs is the cell of the game's on the plane of every group with a point of the game's
func cellIDs(g *ground, b *site.Board) (map[plane.Group]uid.UID64, error) {
	ids := map[plane.Group]uid.UID64{}
	for _, p := range b.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		if _, ok := ids[p.Group]; ok {
			continue
		}
		id, ok := g.plane.CellAt(p.At)
		if !ok {
			return nil, fmt.Errorf("mosaic: no cell where a point of %+v stands",
				b.Cells[p.Group-1])
		}
		ids[p.Group] = id
	}
	return ids, nil
}
