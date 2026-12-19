package board_test

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

// the ground's level over a board no relief is laid under
const (
	walledRoom   = cell.Storeys - 1
	walledGround = 0
)

// a cell of the ground 256 m a side, and over it a walled one 20 m by 10 m lying 10 cm under
// it, its door 1.2 m wide in the wall at y 110; with a room standing on it where roomed, its
// floor at the ground's level, 3 m clear, its walls 0.4 m thick
func walledBoard(t *testing.T, roomed bool) *boardtest.World {
	t.Helper()
	v := geom.NewVec
	ring := func(h float32, pts ...geom.Vec) [][]mapfile.Corner {
		r := make([]mapfile.Corner, len(pts))
		for k, p := range pts {
			r[k] = mapfile.Corner{At: p, Height: h}
		}
		return [][]mapfile.Corner{r}
	}
	sill := [2]geom.Vec{v(109.4, 110), v(110.6, 110)}
	cells := []mapfile.Cell{
		{ID: 0, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(0, 0), Middle: v(128, 200),
			Height: walledGround, Box: geom.NewAABB(v(0, 0), v(256, 256)),
			Rings: ring(walledGround, v(0, 0), v(256, 0), v(256, 256), v(0, 256)),
			Neighbours: []mapfile.Neighbour{
				{ID: 1, Portal: [2]geom.Vec{sill[1], sill[0]}, Width: 1.2, Kerb: -0.1},
			}},
		{ID: 1, Kind: 17, Stretch: -1, Junction: -1, Walled: true, Anchor: v(100, 100),
			Middle: v(110, 105), Height: walledGround - 0.1,
			Box: geom.NewAABB(v(100, 100), v(120, 110)),
			Rings: ring(walledGround-0.1, v(100, 100), v(110, 100), v(120, 100), v(120, 110),
				v(110, 110), v(100, 110)),
			Neighbours: []mapfile.Neighbour{{ID: 0, Portal: sill, Width: 1.2, Kerb: 0.1}}},
	}
	dir := t.TempDir()
	if err := mapfile.KeepCells(dir, 0, 0, 7, cells); err != nil {
		t.Fatal(err)
	}
	manifest := "size: [256, 256]\ntiles: {side: 256, tiers: [0], board: {rules: 7}}\n"
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(level, 7)
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(wd *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"building", "ground"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		yaml := "geography:\n  board: {17: building, 18: ground}\n"
		if _, err := brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(yaml)}},
			"board.yaml"); err != nil {
			t.Fatal(err)
		}
		if err := brd.Populate(); err != nil {
			t.Fatal(err)
		}
		if roomed {
			rooms := board.NewEntities(brd, board.Shape{Size: boardtest.UnitSize},
				func(c cell.ID) cell.ID { return c })
			rooms.Define("room", comp.Const(cell.Floor{
				Allows:   cell.Land,
				Height:   0.1,
				Pace:     1,
				Links:    1,
				Storey:   walledRoom,
				Clear:    3,
				Walls:    0.4,
				Standing: true,
				Door:     cell.Gap{Width: 1.2},
			}))
			wd.Write().Seed(rooms.Named("room").Entry(cell.ID(1)))
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 256, 256, prepare, nil)
	bw.Tick()
	bw.Tick()
	return bw
}

func wallsRound(bw *boardtest.World, band collision.Band, box geom.AABB) []collide.FieldWall {
	var got []collide.FieldWall
	bw.Board.Read(0).Cover().(collision.Field).Walls(world.Layers(cell.Land), band, box,
		func(w collide.FieldWall) bool {
			got = append(got, w)
			return true
		})
	return got
}

func TestMapped_AWalledCellIsWalledRoundButAtItsDoor(t *testing.T) {
	v := geom.NewVec
	house := geom.NewAABB(v(95, 95), v(125, 115))
	for _, roomed := range []bool{false, true} {
		bw := walledBoard(t, roomed)
		half := float32(0.15)
		if roomed {
			half = 0.2
		}
		walls := wallsRound(bw, collision.Band{Bottom: walledGround, Top: walledGround + 2}, house)
		if len(walls) != 5 {
			t.Fatalf("roomed %v: %d walls round the house, want its four with the door's in "+
				"two: %+v", roomed, len(walls), walls)
		}
		var jambs []float32
		for _, w := range walls {
			if w.Half != half || w.Cell != 1 {
				t.Errorf("roomed %v: the wall %+v is %v thick of the cell %d", roomed, w,
					2*w.Half, w.Cell)
			}
			for _, p := range [2]geom.Vec{w.A, w.B} {
				if p.X < 100 || p.X > 120 || p.Y < 100 || p.Y > 110 {
					t.Errorf("roomed %v: the wall %+v stands outside its cell", roomed, w)
				}
			}
			if f32.Abs(w.A.Y-(110-half)) < 1e-3 && f32.Abs(w.B.Y-(110-half)) < 1e-3 {
				for _, p := range [2]geom.Vec{w.A, w.B} {
					if p.X > 100.5 && p.X < 119.5 {
						jambs = append(jambs, p.X)
					}
				}
				if w.Open == 0 {
					t.Errorf("roomed %v: the door's wall %+v has no end open at its jamb",
						roomed, w)
				}
			}
		}
		if len(jambs) != 2 || f32.Abs(min(jambs[0], jambs[1])-109.4) > 1e-3 ||
			f32.Abs(max(jambs[0], jambs[1])-110.6) > 1e-3 {
			t.Errorf("roomed %v: the door's jambs stand at %v, want 109.4 and 110.6", roomed,
				jambs)
		}
		if far := wallsRound(bw, collision.Everywhere,
			geom.NewAABB(v(10, 10), v(40, 40))); len(far) != 0 {
			t.Errorf("roomed %v: %d walls far from the house", roomed, len(far))
		}
		over := wallsRound(bw, collision.Band{Bottom: walledGround + 10, Top: walledGround + 12},
			house)
		if roomed != (len(over) == 0) {
			t.Errorf("roomed %v: %d walls 10 m over the ground", roomed, len(over))
		}
	}
}

func TestMapped_ARoomOnAWalledCellIsStoodInAndReachedByItsDoor(t *testing.T) {
	bw := walledBoard(t, true)
	brd := bw.Board.Read(0).Board()
	inside := geom.NewVec(112, 104)
	c, level, ok := brd.LevelFor(inside, walledGround, 0.5)
	if !ok || c != 1 || level != cell.OnDeck+walledRoom {
		t.Errorf("whoever stands in the house is on the cell %d's level %d (%v), want its "+
			"room's", c, level, ok)
	}
	if c, level, ok := brd.LevelFor(geom.NewVec(112, 130), walledGround, 0.5); !ok || c != 0 ||
		level != cell.OnGround {
		t.Errorf("whoever stands before the house is on the cell %d's level %d (%v)", c, level,
			ok)
	}
	if !brd.LeadsOutOn(1, 0, cell.OnDeck+walledRoom) {
		t.Error("the room reaches out by its door nowhere")
	}
	if k := brd.KindAt(1, cell.OnGround); k.Allows != 0 {
		t.Errorf("the ground under the room admits %v", k.Allows)
	}
}
