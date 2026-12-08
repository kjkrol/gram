package board_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony/act"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/internal/boardtest"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/board/unit"
	"github.com/kjkrol/gram/plugins/motion/steering"
	"github.com/kjkrol/gram/plugins/world"
)

// mappedGrid is the grid of a level of three cells over 512 x 256 m, of the map's kinds 0, 17
// and 18, kept in its tiles of 256 m
func mappedGrid(t *testing.T) grid.Mapped {
	t.Helper()
	ring := func(pts ...float32) [][]mapfile.Corner {
		var r []mapfile.Corner
		for i := 0; i < len(pts); i += 2 {
			r = append(r, mapfile.Corner{At: geom.NewVec(pts[i], pts[i+1])})
		}
		return [][]mapfile.Corner{r}
	}
	box := func(x0, y0, x1, y1 float32) geom.AABB {
		return geom.NewAABB(geom.NewVec(x0, y0), geom.NewVec(x1, y1))
	}
	dir := t.TempDir()
	left := []mapfile.Cell{{ID: 0, Kind: 17, Anchor: geom.NewVec(50, 50),
		Middle: geom.NewVec(50, 50),
		Box:    box(0, 0, 300, 256), Rings: ring(0, 0, 300, 0, 200, 256, 0, 256)}}
	right := []mapfile.Cell{
		{ID: 1, Kind: 0, Anchor: geom.NewVec(400, 50), Box: box(250, 0, 512, 128),
			Middle: geom.NewVec(400, 50),
			Rings:  ring(300, 0, 512, 0, 512, 128, 250, 128)},
		{ID: 2, Kind: 18, Anchor: geom.NewVec(400, 200), Box: box(200, 128, 512, 256),
			Middle: geom.NewVec(400, 200),
			Rings:  ring(250, 128, 512, 128, 512, 256, 200, 256)},
	}
	for col, cells := range [][]mapfile.Cell{left, right} {
		if err := mapfile.KeepCells(dir, col, 0, 7, cells); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "size: [512, 256]\ntiles: {side: 256, tiers: [0], board: {rules: 7}}\n"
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
	return g
}

// layMapped lays level over a board of g, the kinds of cell lane, ground and sea defined, and
// reports what Lay said
func layMapped(t *testing.T, g grid.Grid, level string) (*boardtest.World, error) {
	t.Helper()
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		_, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}}, "board.yaml")
		if laid == nil {
			if err := brd.Populate(); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	return bw, laid
}

func TestLay_ABoardOfAMapsCellsIsOfTheKindsItsGeographyNames(t *testing.T) {
	g := mappedGrid(t)
	bw, err := layMapped(t, g, `
geography:
  board: {0: lane, 17: ground, 18: sea}
  surfaces: {0: ground, 1: lane}
`)
	if err != nil {
		t.Fatal(err)
	}
	bw.Tick()
	brd := bw.Board.Read(0).Board()
	for c, want := range []string{"ground", "lane", "sea"} {
		if got := brd.Kind(cell.ID(c)).Name.String(); got != want {
			t.Errorf("the cell %d laid as %q, want %q", c, got, want)
		}
		if _, ok := brd.CellEntity(cell.ID(c)); !ok {
			t.Errorf("the cell %d is no entity", c)
		}
	}
	for k, want := range map[uint8]string{0: "ground", 1: "lane"} {
		if got, ok := bw.Board.Read(0).Surface(k); !ok || got != want {
			t.Errorf("the map's surface %d drawn as %q (%v), want %q", k, got, ok, want)
		}
	}
	if got, ok := bw.Board.Read(0).Surface(2); ok {
		t.Errorf("a surface the geography names not drawn as %q", got)
	}
}

func TestLay_ABoardOfAMapsCellsRefusesWhatItsGeographyCannotLay(t *testing.T) {
	g := mappedGrid(t)
	for _, level := range []string{
		// a kind of the map's none is laid as
		"geography:\n  board: {0: lane, 17: ground}\n",
		// a kind of cell no tile defines
		"geography:\n  board: {0: lane, 17: ground, 18: lava}\n",
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\n  surfaces: {0: lava}\n",
		// a ground of the level's own over the map's
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\nrelief:\n  cells: [[1]]\n",
		"geography:\n  file: level.yaml\n  board: {0: lane, 17: ground, 18: sea}\n",
		"geography:\n  board: {0: lane, 17: ground, 18: sea}\n  fords: ford\n",
		"board:\n  default: lane\ngeography:\n  board: {0: lane, 17: ground, 18: sea}\n",
		// no table at all
		"board:\n  default: lane\n",
	} {
		if _, err := layMapped(t, g, level); err == nil {
			t.Errorf("laid:\n%s", level)
		}
	}
}

func TestLay_ABoardOfAMapsCellsStandsInAWorldOfAUnitAMetre(t *testing.T) {
	g := mappedGrid(t)
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\n"
		_, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}}, "board.yaml")
		return nil
	}
	boardtest.NewWorldIn(t, g, 512, 256, func(c *world.Config) {
		c.Scale = world.Scale{Metres: 2}
	}, prepare, nil)
	if laid == nil {
		t.Error("a board of a map's cells laid in a world of two metres a unit")
	}
}

func TestLay_ABoardOfAMapsCellsStandsItsUnitsOnTheCellsUnderTheirPlaces(t *testing.T) {
	g := mappedGrid(t)
	var laid error
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		units := board.NewUnits(brd, board.Shape{Size: boardtest.UnitSize},
			func(r unitRow) geom.Vec { return g.CellCenter(r.Start) })
		units.Define("walker", unit.Mover{Domain: cell.Land}, steering.Steering{})
		level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\nunits:\n" +
			"  - {kind: walker, start: [460.5, 220]}\n"
		var l *board.Level
		if l, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}},
			"board.yaml"); laid == nil {
			laid = board.Spawn[unitRow](l, nil)
		}
		if laid == nil {
			laid = brd.Populate()
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	if laid != nil {
		t.Fatal(laid)
	}
	bw.Tick()
	units := bw.Snapshot()
	if len(units) != 1 {
		t.Fatalf("%d units, want the walker", len(units))
	}
	// the sea's cell, 2, holds the place: the walker stands at its middle
	if got, want := middleOf(units[0]), g.CellCenter(2); got != want {
		t.Errorf("the walker stands at %v, want the middle of the cell under its place, %v",
			got, want)
	}
}

func TestLay_ABoardOfAMapsCellsRefusesAUnitsPlaceOnNoCell(t *testing.T) {
	g := mappedGrid(t)
	for _, place := range []string{"[600, 20]", "[-1, 20]", "[20]", "a"} {
		var laid error
		prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
			for _, name := range []string{"lane", "ground", "sea"} {
				brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
			}
			units := board.NewUnits(brd, board.Shape{Size: boardtest.UnitSize},
				func(r unitRow) geom.Vec { return g.CellCenter(r.Start) })
			units.Define("walker", unit.Mover{Domain: cell.Land}, steering.Steering{})
			level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\nunits:\n" +
				"  - {kind: walker, start: " + place + "}\n"
			var l *board.Level
			if l, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}},
				"board.yaml"); laid == nil {
				laid = board.Spawn[unitRow](l, nil)
			}
			return nil
		}
		boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
		if laid == nil {
			t.Errorf("a walker started at %s", place)
		}
	}
}

func TestWithCollision_ABoardOfAMapsCellsHoldsNothingSolid(t *testing.T) {
	g := mappedGrid(t)
	prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
		brd.Read(0).CellKinds().Define("lane", cell.Kind{Pace: 1, Allows: cell.Land})
		brd.Read(0).CellKinds().Define("ground", cell.Kind{Pace: 1, Allows: cell.Land})
		brd.Read(0).CellKinds().Define("sea", cell.Kind{Pace: 1, Allows: cell.Water,
			Solid: true})
		units := board.NewUnits(brd, board.Shape{Size: boardtest.UnitSize},
			func(r unitRow) geom.Vec { return g.CellCenter(r.Start) })
		units.Define("walker", unit.Mover{Domain: cell.Land}, steering.Steering{})
		level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\nunits:\n" +
			"  - {kind: walker, start: [400, 200]}\n"
		l, err := brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}}, "board.yaml")
		if err == nil {
			err = board.Spawn[unitRow](l, nil)
		}
		if err == nil {
			err = brd.Populate()
		}
		if err != nil {
			t.Fatal(err)
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	if solid := bw.Solid(world.Layers(cell.Land)); len(solid) == 0 {
		t.Fatal("the board holds the sea solid to no one: the test tells nothing")
	}
	for range 30 {
		bw.Tick()
	}
	// on a lattice collision would push the walker out of the solid sea
	if got, want := middleOf(bw.Snapshot()[0]), g.CellCenter(2); got != want {
		t.Errorf("the walker in the sea moved to %v from %v: collision stands on the map's "+
			"cells", got, want)
	}
}

type fieldRow struct {
	From  geom.Vec `yaml:"from"`
	To    geom.Vec `yaml:"to"`
	Cells int      `yaml:"cells"`
}

func TestLay_ABoardOfAMapsCellsSeedsAFieldOverTheBoxItsRowTells(t *testing.T) {
	g := mappedGrid(t)
	var laid error
	prepare := func(w *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		kind.Define[fieldRow](w.Kinds(), "growth", kind.Spec{
			comp.Load(func(r fieldRow) world.Position {
				mid := geom.NewVec((r.From.X+r.To.X)/2, (r.From.Y+r.To.Y)/2)
				return world.Position{AABB: plane.NewAABB(mid.Sub(geom.NewVec(11, 11)), 22, 22)}
			}),
			comp.Load(func(r fieldRow) world.Field { return world.Field{Size: r.To.Sub(r.From)} }),
			comp.Const(world.Velocity{}),
		})
		level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\nboard:\n  entities:\n" +
			"    - {kind: growth, from: [12.5, 20], to: {x: 300, y: 250.25}, cells: 2}\n"
		var l *board.Level
		if l, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}},
			"board.yaml"); laid == nil {
			laid = board.Spawn[fieldRow](l, nil)
		}
		if laid == nil {
			laid = brd.Populate()
		}
		return nil
	}
	bw := boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	if laid != nil {
		t.Fatal(laid)
	}
	var base goke.Comp[world.Base]
	var field goke.Comp[world.Field]
	var q *goke.Query
	bw.ECS.RegSys(goke.SystemFn{OnInit: func(si *goke.SysInit) {
		q = si.NewQueryBuilder(&base, &field).Build()
	}})
	bw.Tick()
	var sizes []geom.Vec
	var middles []geom.Vec
	for q.All(); q.Next(); {
		cur := q.Cursor()
		for i, b := range base.Slice(cur) {
			sizes = append(sizes, field.Slice(cur)[i].Size)
			box := b.Pos.AABB.AABB
			middles = append(middles, geom.NewVec((box.TopLeft.X+box.BottomRight.X)/2,
				(box.TopLeft.Y+box.BottomRight.Y)/2))
		}
	}
	if len(sizes) != 1 {
		t.Fatalf("%d fields, want the one row's", len(sizes))
	}
	if want := geom.NewVec(287.5, 230.25); sizes[0] != want {
		t.Errorf("the field spans %v, want the box its row tells in metres, %v", sizes[0], want)
	}
	if want := geom.NewVec(156.25, 135.125); middles[0] != want {
		t.Errorf("the field stands at %v, want the middle of its box, %v", middles[0], want)
	}
}

func TestLay_AFieldsCornerIsAPlace(t *testing.T) {
	g := mappedGrid(t)
	for _, corner := range []string{"[12.5]", "[1, 2, 3]", "a", "[a, 2]"} {
		var laid error
		prepare := func(w *world.Plugin, brd *board.Plugin) []act.Rule {
			for _, name := range []string{"lane", "ground", "sea"} {
				brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
			}
			kind.Define[fieldRow](w.Kinds(), "growth", kind.Spec{comp.Const(world.Position{}),
				comp.Const(world.Velocity{}), comp.Const(world.Field{})})
			level := "geography:\n  board: {0: lane, 17: ground, 18: sea}\nboard:\n" +
				"  entities:\n    - {kind: growth, from: " + corner + ", to: [300, 250]}\n"
			var l *board.Level
			if l, laid = brd.Lay(fstest.MapFS{"board.yaml": {Data: []byte(level)}},
				"board.yaml"); laid == nil {
				laid = board.Spawn[fieldRow](l, nil)
			}
			return nil
		}
		boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
		if laid == nil || !strings.Contains(laid.Error(), "want a place, [x, y]") {
			t.Errorf("a field's corner %s: %v, want it refused as no place", corner, laid)
		}
	}
}

func TestJoin_AMapMakersRowsWaitWithTheGamesLevel(t *testing.T) {
	g := mappedGrid(t)
	files := fstest.MapFS{
		"board.yaml": {Data: []byte("geography:\n  board: {0: lane, 17: ground, 18: sea}\n")},
		"geography.yaml": {Data: []byte("# a map maker's\nboard:\n  entities:\n" +
			"    - {kind: growth, from: [0, 0], to: [256, 128], cells: 1}\n" +
			"    - {kind: growth, from: [256, 0], to: [512, 256], cells: 2}\n")},
	}
	var laid error
	var fields int
	prepare := func(w *world.Plugin, brd *board.Plugin) []act.Rule {
		for _, name := range []string{"lane", "ground", "sea"} {
			brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
		}
		kind.Define[fieldRow](w.Kinds(), "growth", kind.Spec{comp.Const(world.Position{}),
			comp.Const(world.Velocity{}), comp.Const(world.Field{})})
		var l *board.Level
		if l, laid = brd.Lay(files, "board.yaml"); laid == nil {
			laid = l.Join(files, "geography.yaml")
		}
		if laid == nil {
			laid = board.Each(l, func(_ string, r fieldRow, at string) error {
				if r.To.X <= r.From.X || !strings.HasPrefix(at, "geography.yaml:") {
					t.Errorf("a joined row %+v at %s", r, at)
				}
				fields++
				return nil
			})
		}
		if laid == nil {
			laid = brd.Populate()
		}
		return nil
	}
	boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
	if laid != nil {
		t.Fatal(laid)
	}
	if fields != 2 {
		t.Errorf("%d rows of the joined file taken, want 2", fields)
	}
}

func TestJoin_RefusesAFileOfMoreThanEntitiesAndUnits(t *testing.T) {
	g := mappedGrid(t)
	for _, joined := range []string{
		"board:\n  default: water\n",
		"geography:\n  file: geography/level.yaml\n",
		"geography:\n  areas: {landcover=heath: heath}\n",
	} {
		var laid error
		prepare := func(_ *world.Plugin, brd *board.Plugin) []act.Rule {
			for _, name := range []string{"lane", "ground", "sea"} {
				brd.Read(0).CellKinds().Define(name, cell.Kind{Pace: 1, Allows: cell.Land})
			}
			files := fstest.MapFS{
				"board.yaml": {Data: []byte("geography:\n  board: {0: lane, 17: ground, " +
					"18: sea}\n")},
				"geography.yaml": {Data: []byte(joined)},
			}
			var l *board.Level
			if l, laid = brd.Lay(files, "board.yaml"); laid == nil {
				laid = l.Join(files, "geography.yaml")
			}
			return nil
		}
		boardtest.NewWorldWith(t, g, 512, 256, prepare, nil)
		if laid == nil || !strings.Contains(laid.Error(), "entities and units alone") {
			t.Errorf("joined %q: %v, want it refused", joined, laid)
		}
	}
}
