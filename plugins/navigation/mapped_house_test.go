package navigation

import (
	"bytes"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/plugin/section"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/bridges"
	"github.com/kjkrol/gram/plugins/buildings"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/interiors"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/world"
)

// housed is the mosaic's level of decks with a house of 12 by 8 m, its door in the middle of its
// north wall, and a shed of 6 m with none, baked: in the world the house lies over x 100 to
// 112 and y 306 to 314, its door at (106, 306), the shed over x 140 to 146 and y 316 to 322
func housed(t testing.TB) grid.Mapped {
	t.Helper()
	const told = `{"type": "Feature", "id": "house", "properties": {"building": "house"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[100, 278], [112, 278], [112, 286], [100, 286], [100, 278]]]}},
	{"type": "Feature", "id": "door", "properties": {"entrance": "yes"},
		"geometry": {"type": "Point", "coordinates": [106, 286]}},
	{"type": "Feature", "id": "shed", "properties": {"building": "shed"},
		"geometry": {"type": "Polygon", "coordinates":
			[[[140, 270], [146, 270], [146, 276], [140, 276], [140, 270]]]}},
	`
	level := sourceOf(t, "../mosaic/testdata/decks")
	data := level["features.geojson"].Data
	at := bytes.Index(data, []byte(`{"type":"Feature"`))
	if at < 0 {
		t.Fatal("the level's features begin with none")
	}
	level["features.geojson"] = &fstest.MapFile{
		Data: slices.Concat(data[:at], []byte(told), data[at:]),
	}
	// a map's buildings are baked where its roads lie as bands
	level["level.yaml"] = &fstest.MapFile{
		Data: append(slices.Clone(level["level.yaml"].Data), "\nmosaic:\n  roads: bands\n"...),
	}
	return readGrid(t, baked(t, level))
}

// homes is a house a walker 0.6 m wide gets into by a door of 1.2 m, and a shed
type homes struct{}

var _ buildings.Figure = homes{}

func (homes) Define(p *buildings.Plugin) {
	p.Types().Define("house", buildings.Spec{
		Storey: 3,
		Floors: 1,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 0.5}},
		Door:   cell.Gap{Width: 1.2, Height: 2.1},
	})
	p.Types().Define("shed", buildings.Spec{
		Storey: 2.4,
		Floors: 1,
		Parts:  []buildings.Part{{Roof: buildings.Gable, Pitch: 0.5}},
	})
}

// houses stands the map's buildings on a mapped world's board, as homes
func houses(w *world.Plugin, c *collision.Plugin, brd *board.Plugin) []stander {
	rooms := interiors.NewPlugin(w, brd)
	b := buildings.NewPlugin(w, brd).WithRooms(rooms).WithCollision(c)
	return []stander{
		{plugin: rooms},
		{
			plugin: b,
			lines: "board:\n  entities:\n" +
				"    - {kind: house, footprints: house}\n" +
				"    - {kind: shed, footprints: shed}\n",
			define: func() {
				b.Figures(homes{})
				for _, part := range []section.Part{section.Effects, section.Rules, section.Kinds} {
					w.FiguresIn(part)
				}
			},
			stand: b.Write().Spawn,
		},
	}
}

// settling is how many steps the world takes to hold its sectors at the close scale and the
// houses there to lay their rooms
const settling = 3

func TestMapped_AWalkerGoesIntoAHouseByItsDoorAndRoundTheWallsInItsWay(t *testing.T) {
	g := housed(t)
	v := geom.NewVec
	// before the house, behind it, and west of the shed
	starts := []geom.Vec{v(106, 296), v(106, 322), v(132, 319)}
	mw := newMappedWorldMade(t, g, starts,
		func(i int) command.Issuer { return command.Issuer(1 + i) }, bodysWalk, Hierarchy{}, houses)
	house, _ := g.CellAt(v(106, 310))
	shed, _ := g.CellAt(v(143, 319))
	if !g.Walled(house) || !g.Walled(shed) || g.Degree(house) != 1 || g.Degree(shed) != 0 {
		t.Fatalf("the house's cell %d meets %d cells, the shed's %d meets %d", house,
			g.Degree(house), shed, g.Degree(shed))
	}
	for range settling {
		mw.ecs.Tick(time.Second / 60)
	}
	brd := mw.brd.Read(0).Board()
	inside := v(106, 311)
	// picked by its roof, the house's room is meant
	room, on, ok := brd.LevelFor(inside, 6, 2)
	if !ok || room != house || on == cell.OnGround {
		t.Fatalf("a pick on the house's roof is the cell %d on the level %d (%v)", room, on, ok)
	}
	past := v(154, 319)
	field, _ := g.CellAt(past)
	mw.nav.moves.Add(command.Issuer(1), MoveTo{Cell: house, At: inside, Level: On(on)})
	mw.nav.moves.Add(command.Issuer(2), MoveTo{Cell: house, At: inside})
	mw.nav.moves.Add(command.Issuer(3), MoveTo{Cell: field, At: past})
	walls := []geom.AABB{
		geom.NewAABB(v(100, 306), v(112, 314)),
		geom.NewAABB(v(140, 316), v(146, 322)),
	}
	crossed := make([]bool, len(starts))
	was := slices.Clone(starts)
	byID := map[uint64]int{}
	for k, id := range mw.ids {
		byID[uint64(id)] = k
	}
	for tick := 0; tick < 60*60; tick++ {
		mw.ecs.Tick(time.Second / 60)
		for mw.q.All(); mw.q.Next(); {
			cur := mw.q.Cursor()
			for i, b := range mw.base.Slice(cur) {
				k := byID[uint64(cur.IDs[i])]
				p := b.Pos.Center()
				// over the north wall's line, either way
				if (was[k].Y < 306) != (p.Y < 306) && p.X > 100 && p.X < 112 {
					crossed[k] = true
					if p.X < 105.4 || p.X > 106.6 {
						t.Fatalf("the walker %d crosses the house's wall at %v, off its door", k, p)
					}
				}
				for w, box := range walls {
					in := p.X > box.TopLeft.X+0.2 && p.X < box.BottomRight.X-0.2 &&
						p.Y > box.TopLeft.Y+0.2 && p.Y < box.BottomRight.Y-0.2
					if in && (w == 1 || !crossed[k]) {
						t.Fatalf("the walker %d stands within a wall's cell at %v, come by no door",
							k, p)
					}
				}
				was[k] = p
			}
		}
	}
	ways := make([]wayWalked, len(starts))
	mw.run(time.Second, ways)
	for k := range 2 {
		if w := ways[k]; w.order || w.cell != house || dist(w.at, inside) > 1.5 {
			t.Errorf("the walker %d sent into the house stands at %v in the cell %d (an order %v)",
				k, w.at, w.cell, w.order)
		}
		if !crossed[k] {
			t.Errorf("the walker %d came into the house by no door", k)
		}
	}
	if w := ways[2]; w.order || dist(w.at, past) > 1.5 {
		t.Errorf("the walker sent past the shed stands at %v (an order %v), sent to %v", w.at,
			w.order, past)
	}
}

// housesByBridges is houses with the map's decks standing as bridges beside them
func housesByBridges(w *world.Plugin, c *collision.Plugin, brd *board.Plugin) []stander {
	brs := bridges.NewPlugin(w, brd, bridges.Config{})
	return append(houses(w, c, brd), stander{
		plugin: brs,
		lines:  "    - {kind: bridge, storeys: true}\n",
		define: func() {
			brs.Types().Define("bridge", bridges.Spec{Allows: cell.Land, Width: 8,
				Thickness: 1.2, Pace: 1})
		},
		stand: brs.Write().Spawn,
	})
}

func TestMapped_AHouseKeepsItsRoomAsTheBoardIsToldAnewWhereBridgesStand(t *testing.T) {
	g := housed(t)
	mw := newMappedWorldMade(t, g, []geom.Vec{geom.NewVec(106, 296)},
		func(i int) command.Issuer { return command.Issuer(1 + i) }, bodysWalk, Hierarchy{},
		housesByBridges)
	for range settling {
		mw.ecs.Tick(time.Second / 60)
	}
	brd := mw.brd.Read(0).Board()
	inside := geom.NewVec(106, 311)
	if _, on, ok := brd.LevelFor(inside, 6, 2); !ok || on == cell.OnGround {
		t.Fatalf("a pick on the house's roof is the level %d (%v), want its room's", on, ok)
	}
	m, err := mosaic.Of(g.File())
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	told, err := m.Retold(features)
	if err != nil {
		t.Fatal(err)
	}
	r := mosaic.NewRegrounding(mosaic.Baking{})
	cells, err := r.Cells(told, told.Roads)
	if err != nil {
		t.Fatal(err)
	}
	storeys, err := r.Storeys(told, told.Roads, cells)
	if err != nil {
		t.Fatal(err)
	}
	if err := mw.brd.Write().Retell(cells, storeys); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		mw.ecs.Tick(time.Second / 60)
	}
	if _, on, ok := brd.LevelFor(inside, 6, 2); !ok || on == cell.OnGround {
		t.Fatalf("the board told anew, a pick on the house's roof is the level %d (%v), want "+
			"its room's still", on, ok)
	}
}
