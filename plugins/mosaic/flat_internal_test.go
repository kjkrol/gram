package mosaic

import (
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// TestTheFlatGroundIsACellASquare lays testdata/flat, a flat ground 2 km a side with a hill and
// a road, in full: every square of 256 m whose heights lie within the relief's tolerance and in
// which nothing of the board lies is one cell of the game's, in one piece and no wider than
// flatMost; every other point of the game's, the hill's among them, a cell of its own. Laid in
// tiles of 128 m, of 512 m or in one piece and counted a window at a time, the census is the
// same; laid a block at a time, so is the board.
func TestTheFlatGroundIsACellASquare(t *testing.T) {
	const side = 2048
	m, err := Load(os.DirFS("testdata/flat"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g := newGround(m, side, side, Config{}.filled())
	settled(g)
	if g.board == nil {
		t.Fatal("the flat ground has no board")
	}
	// the squares the rule makes cells of, told apart from it
	f := g.m
	cells := map[uid.UID64][]geom.Vec{}
	var flat, hill []geom.AABB
	for row := range int(side / flatSide) {
		for col := range int(side / flatSide) {
			sq := square(col, row)
			low, high := float32(math.Inf(1)), float32(math.Inf(-1))
			for _, p := range plane.Relief(sq, f.Apart, f.Seed, f.Ground, f.Rungs) {
				low, high = min(low, p.Height), max(high, p.Height)
				if p.Keep < within {
					continue
				}
				// a point under the road's mask is hidden: its place is the road's
				id, ok := g.plane.CellAt(p.At)
				if _, _, o := g.plane.Outline(id); ok && kindOf(uint64(o)) == Ground {
					cells[id] = append(cells[id], p.At)
				}
			}
			free := true
			for _, p := range g.board.Points {
				free = free && !inSquare(p.At, sq)
			}
			for _, mask := range g.board.Masks {
				free = free && !reaches(mask, sq)
			}
			switch {
			case high-low <= within && free:
				flat = append(flat, sq)
			case high-low > within:
				hill = append(hill, sq)
			}
		}
	}
	if len(flat) < 32 || len(hill) < 4 {
		t.Fatalf("%d squares flat and %d of the hill, want most flat and some of the hill",
			len(flat), len(hill))
	}
	groups := 0
	var rings [][]geom.Vec
	for id, at := range cells {
		if len(at) == 1 {
			continue
		}
		groups++
		in := flat[0]
		for _, sq := range flat {
			if inSquare(at[0], sq) {
				in = sq
			}
		}
		for _, p := range at {
			if !inSquare(p, in) {
				t.Fatalf("a cell of the game's of points of more than one flat square: %v", at)
			}
		}
		rings = g.plane.Rings(id, rings[:0])
		lo, hi := rings[0][0], rings[0][0]
		pieces := 0
		for _, r := range rings {
			if area2(r) > 0 {
				pieces++
			}
			for _, v := range r {
				lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
				hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
			}
		}
		if pieces != 1 || hi.X-lo.X > flatMost || hi.Y-lo.Y > flatMost {
			t.Errorf("the cell of the flat square %v in %d pieces, %.0f by %.0f m", in, pieces,
				hi.X-lo.X, hi.Y-lo.Y)
		}
	}
	if groups != len(flat) {
		t.Errorf("%d cells of several points, want one a flat square: %d", groups, len(flat))
	}
	for _, sq := range hill {
		for id, at := range cells {
			if inSquare(at[0], sq) && len(at) > 1 {
				t.Errorf("the hill's points %v are one cell %v", at, id)
			}
		}
	}

	whole, err := CensusOf(m, m.Roads, side, side)
	if err != nil {
		t.Fatal(err)
	}
	if whole.Ground != len(cells) || whole.Pieces != 0 || whole.Over32 != 0 {
		t.Errorf("the census counts %d cells of the ground's own, %d on the plane; %d in "+
			"pieces, %d over 32 neighbours", whole.Ground, len(cells), whole.Pieces,
			whole.Over32)
	}
	for _, tile := range []float32{128, 512} {
		dir := t.TempDir()
		if err := Cut(os.DirFS("testdata/flat"), "level.yaml", dir,
			Cutting{Tile: tile}); err != nil {
			t.Fatal(err)
		}
		cut, err := Load(os.DirFS(dir), "level.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if c, err := CensusOf(cut, cut.Roads, side, side); err != nil || c != whole {
			t.Errorf("laid in tiles of %g m %+v (%v), in one piece %+v", tile, c, err, whole)
		}
		func() {
			defer func(s, r float32) { censusSide, censusReach = s, r }(censusSide, censusReach)
			censusSide, censusReach = 512, 512
			if c, err := CensusOf(cut, cut.Roads, side, side); err != nil || c != whole {
				t.Errorf("in tiles of %g m counted a window at a time %+v (%v), whole %+v", tile,
					c, err, whole)
			}
		}()
	}
	defer func(block, reach float32) { layBlock, layReach = block, reach }(layBlock, layReach)
	layBlock, layReach = 512, 512
	sameBoards(t, m.Lay(side, side), g.board)
}

// TestAPointOfAFlatSquareOthersSurroundStandsAlone lays a flat square's points, one at its
// corner with only other squares' points round it, among those points on a plane: the point is
// a cell of its own, the rest one cell in one piece.
func TestAPointOfAFlatSquareOthersSurroundStandsAlone(t *testing.T) {
	g := &ground{within: within}
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(1024, 1024))
	sq := geom.NewAABB(geom.NewVec(256, 256), geom.NewVec(512, 512))
	corner := geom.NewVec(506, 506)
	var own []plane.Point
	for x := float32(288); x < 512; x += 64 {
		for y := float32(288); y < 512; y += 64 {
			if x+y < 832 {
				own = append(own, plane.Point{At: geom.NewVec(x, y), Keep: float32(math.Inf(1))})
			}
		}
	}
	own = append(own, plane.Point{At: corner, Keep: float32(math.Inf(1))})
	// the next squares' points: two by the corner closing it off, a ring round the rest
	others := []geom.Vec{geom.NewVec(518, 406), geom.NewVec(406, 518), geom.NewVec(544, 544)}
	for v := float32(288); v < 512; v += 64 {
		others = append(others, geom.NewVec(224, v), geom.NewVec(544, v),
			geom.NewVec(v, 224), geom.NewVec(v, 544))
	}
	members, lead := g.flatSquare(sq, own, nil,
		func() ([]geom.Vec, []geom.Vec) { return others, nil }, world)
	if len(members) != len(own)-1 || slices.Contains(members, corner) {
		t.Fatalf("the cell of %d of the square's %d points: %v", len(members), len(own), members)
	}
	p := plane.New(world, 10, 1)
	for _, o := range others {
		p.Put(plane.Terrain, plane.Point{At: o, Keep: float32(math.Inf(1))})
	}
	for _, o := range own {
		if slices.Contains(members, o.At) {
			o.Group = flatGroup(1, 1)
		}
		p.Put(plane.Terrain, o)
	}
	p.Update(math.MaxInt)
	cell, _ := p.CellAt(lead)
	alone, _ := p.CellAt(corner)
	pieces := 0
	for _, r := range p.Rings(cell, nil) {
		if area2(r) > 0 {
			pieces++
		}
	}
	if pieces != 1 || alone == cell {
		t.Errorf("the square's cell in %d pieces, the corner's point of it %v", pieces,
			alone == cell)
	}
}

func square(col, row int) geom.AABB {
	return geom.NewAABB(geom.NewVec(float32(col)*flatSide, float32(row)*flatSide),
		geom.NewVec(float32(col+1)*flatSide, float32(row+1)*flatSide))
}
