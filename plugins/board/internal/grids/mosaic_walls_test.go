package grids_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// two cells of the ground side by side, 100 m each; over the west one a house 20 m by 10 m,
// its door in the wall at y 50, over the east one a shed of no door
func housed(t *testing.T) (*grids.Mosaic, [2]geom.AABB) {
	t.Helper()
	v := geom.NewVec
	ring := func(pts ...geom.Vec) [][]mapfile.Corner {
		r := make([]mapfile.Corner, len(pts))
		for k, p := range pts {
			r[k] = mapfile.Corner{At: p}
		}
		return [][]mapfile.Corner{r}
	}
	house := geom.NewAABB(v(40, 40), v(60, 50))
	shed := geom.NewAABB(v(140, 45), v(150, 55))
	cells := []mapfile.Cell{
		{ID: 0, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(0, 0), Middle: v(50, 70),
			Box:   geom.NewAABB(v(0, 0), v(100, 100)),
			Rings: ring(v(0, 0), v(100, 0), v(100, 100), v(0, 100)),
			Neighbours: []mapfile.Neighbour{
				{ID: 1, Portal: [2]geom.Vec{v(100, 0), v(100, 100)}, Width: 100},
				{ID: 2, Portal: [2]geom.Vec{v(50.6, 50), v(49.4, 50)}, Width: 1.2},
			}},
		{ID: 1, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(100, 0), Middle: v(150, 70),
			Box:   geom.NewAABB(v(100, 0), v(200, 100)),
			Rings: ring(v(100, 0), v(200, 0), v(200, 100), v(100, 100)),
			Neighbours: []mapfile.Neighbour{
				{ID: 0, Portal: [2]geom.Vec{v(100, 100), v(100, 0)}, Width: 100},
			}},
		// its outline cut every 5 m, as a bake cuts it
		{ID: 2, Kind: 17, Stretch: -1, Junction: -1, Walled: true, Anchor: v(40, 40),
			Middle: v(50, 45), Box: house,
			Rings: ring(v(40, 40), v(45, 40), v(50, 40), v(55, 40), v(60, 40), v(60, 45),
				v(60, 50), v(55, 50), v(50, 50), v(45, 50), v(40, 50), v(40, 45)),
			Neighbours: []mapfile.Neighbour{
				{ID: 0, Portal: [2]geom.Vec{v(49.4, 50), v(50.6, 50)}, Width: 1.2},
			}},
		{ID: 3, Kind: 17, Stretch: -1, Junction: -1, Walled: true, Anchor: v(140, 45),
			Middle: v(145, 50), Box: shed,
			Rings: ring(v(140, 45), v(150, 45), v(150, 55), v(140, 55))},
	}
	m, err := grids.NewMosaic(cells, 200, 100)
	if err != nil {
		t.Fatal(err)
	}
	return m, [2]geom.AABB{house, shed}
}

func TestAWalledCellKeepsItsNumberAndIsWalkedRoundAsTheRoadsAreLaidAnew(t *testing.T) {
	m, boxes := housed(t)
	v := geom.NewVec
	corner := func(pts ...geom.Vec) [][]mapfile.Corner {
		r := make([]mapfile.Corner, len(pts))
		for k, p := range pts {
			r[k] = mapfile.Corner{At: p}
		}
		return [][]mapfile.Corner{r}
	}
	ground := func(id uint32, x float32) mapfile.Cell {
		return mapfile.Cell{ID: id, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(x, 0),
			Middle: v(x+50, 70), Box: geom.NewAABB(v(x, 0), v(x+100, 100)),
			Rings: corner(v(x, 0), v(x+100, 0), v(x+100, 100), v(x, 100))}
	}
	west, east := ground(0, 0), ground(1, 100)
	west.Neighbours = []mapfile.Neighbour{
		{ID: 1, Portal: [2]geom.Vec{v(100, 0), v(100, 100)}, Width: 100},
		{ID: 3, Portal: [2]geom.Vec{v(50.6, 50), v(49.4, 50)}, Width: 1.2},
	}
	east.Neighbours = []mapfile.Neighbour{
		{ID: 0, Portal: [2]geom.Vec{v(100, 100), v(100, 0)}, Width: 100},
	}
	// a road laid where the shed stood, told before the house
	road := mapfile.Cell{ID: 2, Kind: 0, Stretch: 0, Junction: -1, Anchor: v(120, 80),
		Middle: v(150, 85), Box: geom.NewAABB(v(120, 80), v(180, 90)),
		Rings: corner(v(120, 80), v(180, 80), v(180, 90), v(120, 90)),
		Way:   []geom.Vec{v(120, 85), v(180, 85)}}
	house := mapfile.Cell{ID: 3, Kind: 17, Stretch: -1, Junction: -1, Walled: true,
		Anchor: v(40, 40), Middle: v(50, 45), Box: boxes[0],
		Rings: corner(v(40, 40), v(45, 40), v(50, 40), v(55, 40), v(60, 40), v(60, 45),
			v(60, 50), v(55, 50), v(50, 50), v(45, 50), v(40, 50), v(40, 45)),
		Neighbours: []mapfile.Neighbour{
			{ID: 0, Portal: [2]geom.Vec{v(49.4, 50), v(50.6, 50)}, Width: 1.2},
		}}
	if _, err := m.Retell([]mapfile.Cell{west, east, road, house}, nil); err != nil {
		t.Fatal(err)
	}
	if c, ok := m.CellAt(v(50, 45)); !ok || c != 2 {
		t.Errorf("the house's cell is %d (%v) with the roads laid anew, 2 before", c, ok)
	}
	if n, ok := m.Toward(2, 0); !ok || n != 0 {
		t.Errorf("the house's door leads to %d (%v)", n, ok)
	}
	from, to := v(10, 46), v(190, 49)
	walk := m.Through(0, from, 0, to, nil)
	// by the house's two corners its way, and straight on where the shed stood
	if x, in := through(from, walk, [2]geom.AABB{boxes[0], boxes[0]}, 0); in || len(walk) != 3 {
		t.Errorf("the walk %v runs through the house at %v (%v), or round the shed gone", walk,
			x, in)
	}
}

// through reports the first place of the walk from from by places, short of its last leg where
// but, that lies within a box deeper than 6 cm
func through(from geom.Vec, places []geom.Vec, boxes [2]geom.AABB, but int) (geom.Vec, bool) {
	p := from
	for k, q := range places {
		if k >= len(places)-but {
			break
		}
		l := f32.Hypot(q.X-p.X, q.Y-p.Y)
		for s := float32(0); s <= l; s += 0.05 {
			x := geom.NewVec(p.X+(q.X-p.X)*s/l, p.Y+(q.Y-p.Y)*s/l)
			for _, b := range boxes {
				if x.X > b.TopLeft.X+0.06 && x.X < b.BottomRight.X-0.06 &&
					x.Y > b.TopLeft.Y+0.06 && x.Y < b.BottomRight.Y-0.06 {
					return x, true
				}
			}
		}
		p = q
	}
	return geom.Vec{}, false
}

func TestAMosaicsWalkGoesRoundTheWalledCellsInItsWayAndIsPricedSo(t *testing.T) {
	m, boxes := housed(t)
	v := geom.NewVec
	for _, at := range []geom.Vec{v(50, 45), v(41, 49), v(145, 50)} {
		want := cell.ID(2)
		if at.X > 100 {
			want = 3
		}
		if c, ok := m.CellAt(at); !ok || c != want {
			t.Errorf("the place %v lies in the cell %d (%v), not the walled %d", at, c, ok, want)
		}
	}
	from, to := v(10, 46), v(190, 49)
	walk := m.Through(0, from, 0, to, nil)
	if x, in := through(from, walk, boxes, 0); in {
		t.Fatalf("the walk %v runs through a walled cell at %v", walk, x)
	}
	straight := f32.Hypot(to.X-from.X, to.Y-from.Y)
	if long := float32(lengthAlong(append([]geom.Vec{from}, walk...))); len(walk) < 5 ||
		long <= straight || long > straight+8 {
		t.Errorf("the walk %v, %.1f m of the %.1f m straight, goes round the house and the shed "+
			"by neither's corners", walk, long, straight)
	}
	// a way within one cell is priced as it is walked
	within := v(90, 47)
	walk = m.Through(0, from, -1, within, nil)
	long := float32(lengthAlong(append([]geom.Vec{from}, walk...)))
	if x, in := through(from, walk, boxes, 0); in || len(walk) < 2 {
		t.Errorf("the walk within the cell %v runs through the house at %v (%v)", walk, x, in)
	}
	if got := m.Across(0, from, -1, within); f32.Abs(got-long) > 0.01 {
		t.Errorf("the way within the cell is priced %.2f m, walked %.2f m", got, long)
	}
	// clear of every wall, a walk is the straight one
	if walk = m.Through(0, v(10, 80), -1, v(90, 70), nil); len(walk) != 1 {
		t.Errorf("a walk past no wall goes by %v", walk)
	}
}

func TestAMosaicsWalkComesToAWalledCellsDoorSquarelyFromBehindItToo(t *testing.T) {
	m, boxes := housed(t)
	v := geom.NewVec
	for _, from := range []geom.Vec{v(50, 90), v(50, 10), v(20, 45), v(80, 30), v(20, 55),
		v(49.5, 50.2)} {
		walk := m.Through(0, from, 1, v(50, 45), nil)
		// the sill, the place past it and the goal lie within the house
		if x, in := through(from, walk, boxes, 3); in {
			t.Errorf("from %v the walk %v runs through a wall at %v", from, walk, x)
			continue
		}
		if len(walk) < 4 {
			t.Errorf("from %v the walk %v comes to the door by no place before it", from, walk)
			continue
		}
		past, sill, before := walk[len(walk)-2], walk[len(walk)-3], walk[len(walk)-4]
		if sill != v(50, 50) || past != v(50, 49) || f32.Abs(before.X-sill.X) > 0.01 ||
			f32.Abs(before.Y-51) > 0.01 {
			t.Errorf("from %v the walk %v crosses the sill at %v from %v", from, walk, sill,
				before)
		}
	}
	// out by the door and round to behind the house
	from := v(50, 45)
	walk := m.Into(2, from, 0, nil)
	if len(walk) == 0 || walk[len(walk)-1].Y <= 50 {
		t.Fatalf("the walk out of the house ends at %v", walk)
	}
	out := walk[len(walk)-1]
	round := m.Through(0, out, -1, v(50, 20), nil)
	if x, in := through(out, round, boxes, 0); in || len(round) < 3 {
		t.Errorf("from before the door %v the walk %v to behind the house runs through it at %v",
			out, round, x)
	}
}

// a ground cell 300 m by 100 m with houses of 20 m by 10 m standing in it as walled cells,
// their outlines cut every 5 m as a bake cuts them, and their boxes
func rowed(t *testing.T, at ...geom.Vec) (*grids.Mosaic, []geom.AABB) {
	t.Helper()
	v := geom.NewVec
	cells := []mapfile.Cell{{ID: 0, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(0, 0),
		Middle: v(150, 90), Box: geom.NewAABB(v(0, 0), v(300, 100)),
		Rings: [][]mapfile.Corner{{{At: v(0, 0)}, {At: v(300, 0)}, {At: v(300, 100)},
			{At: v(0, 100)}}}}}
	var boxes []geom.AABB
	for k, p := range at {
		box := geom.NewAABB(p, p.Add(v(20, 10)))
		var ring []mapfile.Corner
		for _, side := range [][2]geom.Vec{{p, v(p.X+20, p.Y)}, {v(p.X+20, p.Y), v(p.X+20, p.Y+10)},
			{v(p.X+20, p.Y+10), v(p.X, p.Y+10)}, {v(p.X, p.Y+10), p}} {
			d := side[1].Sub(side[0])
			n := int(f32.Hypot(d.X, d.Y) / 5)
			for s := range n {
				ring = append(ring, mapfile.Corner{At: side[0].Add(geom.NewVec(d.X*float32(s)/
					float32(n), d.Y*float32(s)/float32(n)))})
			}
		}
		cells = append(cells, mapfile.Cell{ID: uint32(1 + k), Kind: 17, Stretch: -1,
			Junction: -1, Walled: true, Anchor: p, Middle: p.Add(v(10, 5)), Box: box,
			Rings: [][]mapfile.Corner{ring}})
		boxes = append(boxes, box)
	}
	m, err := grids.NewMosaic(cells, 300, 100)
	if err != nil {
		t.Fatal(err)
	}
	return m, boxes
}

// throughAny is where the walk from from runs through one of boxes, and whether it does
func throughAny(from geom.Vec, places []geom.Vec, boxes []geom.AABB) (geom.Vec, bool) {
	for k := 0; k < len(boxes); k += 2 {
		pair := [2]geom.AABB{boxes[k], boxes[min(k+1, len(boxes)-1)]}
		if x, in := through(from, places, pair, 0); in {
			return x, true
		}
	}
	return geom.Vec{}, false
}

// Houses sharing a side are one wall: a walk led between them along the side they share walked
// into it (Funchal's rows of houses wall to wall).
func TestAMosaicsWalkGoesRoundHousesSharingSidesAsOne(t *testing.T) {
	v := geom.NewVec
	for _, c := range []struct {
		name string
		at   []geom.Vec
	}{
		{"two", []geom.Vec{v(130, 40), v(150, 40)}},
		// more than a leg is led round cell by cell
		{"a row of ten", []geom.Vec{v(50, 40), v(70, 40), v(90, 40), v(110, 40), v(130, 40),
			v(150, 40), v(170, 40), v(190, 40), v(210, 40), v(230, 40)}},
	} {
		m, boxes := rowed(t, c.at...)
		from, to := v(10, 45), v(290, 45)
		walk := m.Through(0, from, -1, to, nil)
		if x, in := throughAny(from, walk, boxes); in {
			t.Errorf("%s: the walk %v runs through the houses at %v", c.name, walk, x)
			continue
		}
		// round the row's end, never between two of its houses
		for _, p := range walk[:len(walk)-1] {
			if p.X > c.at[0].X+1 && p.X < c.at[len(c.at)-1].X+19 && p.Y > 38 && p.Y < 52 {
				t.Errorf("%s: the walk %v goes by %v, between the houses", c.name, walk, p)
			}
		}
		if m.Through(0, v(10, 90), -1, v(290, 90), nil)[0] != v(290, 90) {
			t.Errorf("%s: a walk past the houses is led round them", c.name)
		}
	}
}

// slitted is a ground's cell 100 m a side with two houses 20 m by 10 m a slit of 0.2 m apart,
// and a pavement's cell over it 6 m wide that two more houses as close reach 3.5 m onto
func slitted(t *testing.T) (*grids.Mosaic, []geom.AABB) {
	t.Helper()
	v := geom.NewVec
	ring := func(b geom.AABB) [][]mapfile.Corner {
		return [][]mapfile.Corner{{{At: b.TopLeft}, {At: v(b.BottomRight.X, b.TopLeft.Y)},
			{At: b.BottomRight}, {At: v(b.TopLeft.X, b.BottomRight.Y)}}}
	}
	houses := []geom.AABB{geom.NewAABB(v(40, 40), v(60, 50)), geom.NewAABB(v(40, 50.2), v(60, 60)),
		geom.NewAABB(v(70, 18), v(83.5, 22)), geom.NewAABB(v(70, 22.2), v(83.5, 26))}
	ground := geom.NewAABB(v(0, 0), v(100, 100))
	pavement := geom.NewAABB(v(80, 2), v(86, 38))
	cells := []mapfile.Cell{
		{ID: 0, Kind: 18, Stretch: -1, Junction: -1, Anchor: v(0, 0), Middle: v(20, 80),
			Box: ground, Rings: ring(ground)},
		{ID: 1, Kind: 1, Stretch: 0, Junction: -1, Anchor: v(80, 2), Middle: v(84.5, 30),
			Box: pavement, Rings: ring(pavement)},
	}
	for i, h := range houses {
		cells = append(cells, mapfile.Cell{ID: uint32(2 + i), Kind: 17, Stretch: -1,
			Junction: -1, Walled: true, Anchor: h.TopLeft,
			Middle: v((h.TopLeft.X+h.BottomRight.X)/2, (h.TopLeft.Y+h.BottomRight.Y)/2), Box: h,
			Rings: ring(h)})
	}
	m, err := grids.NewMosaic(cells, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	return m, houses
}

func inAny(walk []geom.Vec, from geom.Vec, boxes []geom.AABB) (geom.Vec, bool) {
	return throughAny(from, walk, boxes)
}

func TestAWalkStartingByAWallGoesRoundTheBlockNotThroughASlitNoWalkerFits(t *testing.T) {
	m, houses := slitted(t)
	v := geom.NewVec
	from, to := v(60.05, 50.1), v(30, 50.1)
	walk := m.Through(0, from, -1, to, nil)
	if x, in := inAny(walk, from, houses); in {
		t.Fatalf("the walk %v from by the slit runs through a house at %v", walk, x)
	}
	slit := []geom.AABB{geom.NewAABB(v(41, 49.5), v(59, 50.7))}
	if x, in := inAny(walk, from, slit); in {
		t.Errorf("the walk %v goes through the slit between the houses at %v", walk, x)
	}
}

func TestARoadsCellAHouseReachesOntoIsWalkedThroughTheWayLeftBesideIt(t *testing.T) {
	m, houses := slitted(t)
	v := geom.NewVec
	from, to := v(82, 4), v(82, 36)
	walk := m.Through(1, from, -1, to, nil)
	if x, in := inAny(walk, from, houses); in {
		t.Fatalf("the walk %v along the pavement runs into the house on it at %v", walk, x)
	}
	for _, p := range walk {
		if p.X > 86+0.01 || p.X < 80-0.01 {
			t.Errorf("the walk %v leaves the pavement at %v, the way beside the house wide "+
				"enough", walk, p)
		}
	}
}
