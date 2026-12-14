package grids_test

import (
	"bytes"
	"container/heap"
	"encoding/json"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// decked is the mosaic's level of decks baked, its bridge split where a second leaves it east
// onto a road of its own: a junction off the ground over a lane in a valley, and a tube under a
// ridge; north up, so its places' y run the other way
func decked(t *testing.T) grid.Mapped {
	t.Helper()
	over := fstest.MapFS{}
	for _, f := range []string{"level.yaml", "heights.png", "features.geojson"} {
		raw, err := os.ReadFile(filepath.Join("../../../mosaic/testdata/decks", f))
		if err != nil {
			t.Fatal(err)
		}
		over[f] = &fstest.MapFile{Data: raw}
	}
	var c map[string]any
	if err := json.Unmarshal(over["features.geojson"].Data, &c); err != nil {
		t.Fatal(err)
	}
	road := func(id string, tags map[string]any, line ...[2]float64) map[string]any {
		return map[string]any{"type": "Feature", "id": id, "properties": tags,
			"geometry": map[string]any{"type": "LineString", "coordinates": line}}
	}
	bridge := map[string]any{"highway": "secondary", "bridge": "yes", "layer": "1"}
	var kept []any
	for _, f := range c["features"].([]any) {
		if f.(map[string]any)["id"] != "way/3" {
			kept = append(kept, f)
		}
	}
	c["features"] = append(kept,
		road("way/3", bridge, [2]float64{200, 240}, [2]float64{200, 320}),
		road("way/30", bridge, [2]float64{200, 320}, [2]float64{200, 352}),
		road("way/31", bridge, [2]float64{200, 320}, [2]float64{260, 340},
			[2]float64{320, 380}),
		road("way/32", map[string]any{"highway": "residential"}, [2]float64{320, 380},
			[2]float64{320, 552}))
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	over["features.geojson"] = &fstest.MapFile{Data: out}
	over["heights.png"] = &fstest.MapFile{Data: reshaped(t, over["heights.png"].Data)}
	return bakeDecked(t, over)
}

// reshaped is the level's heights, pixels of 16 m, with a valley 8 m deep along the lane under
// the bridge, its sides walked down, and a ridge 12 m high over the tube, the heads and the
// portals on the plane
func reshaped(t *testing.T, raw []byte) []byte {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := img.(*image.Gray16)
	if !ok {
		t.Fatalf("heights of %T", img)
	}
	for row := 17; row <= 20; row++ {
		for col := 3; col <= 21; col++ {
			px := g.Gray16At(col, row)
			px.Y -= uint16(200 * min(col-2, 22-col, 4))
			g.SetGray16(col, row, px)
		}
		for col := 23; col <= 29; col++ {
			px := g.Gray16At(col, row)
			px.Y += 1200
			g.SetGray16(col, row, px)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, g); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func bakeDecked(t *testing.T, level fs.FS) grid.Mapped {
	t.Helper()
	const side = 592
	dir := t.TempDir()
	if err := mosaic.Cut(level, "level.yaml", dir, mosaic.Cutting{Tile: 256}); err != nil {
		t.Fatal(err)
	}
	worked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", worked.Lay(side, side).Kept()); err != nil {
		t.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := mosaic.Bake(m, worked.Roads, side, side, dir, "level.yaml",
		mosaic.Baking{}); err != nil {
		t.Fatal(err)
	}
	read, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.DefaultGrids{}.Mosaic(read, site.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// a head of a storey: the ground's cell it crosses into, the place
type head struct {
	ground cell.ID
	at     geom.Vec
}

// headNear is the head of a storey of g lying within 3 m of at
func headNear(t *testing.T, g grid.Mapped, at geom.Vec) head {
	t.Helper()
	var found []head
	g.EachCell(func(c cell.ID) {
		for _, s := range g.Storeys(c) {
			for _, n := range s.Nodes {
				if n.Kind != mapfile.NodeCrossing || n.Level != 0 ||
					f32.Hypot(n.At.X-at.X, n.At.Y-at.Y) > 3 {
					continue
				}
				gc, _ := g.Toward(c, int(n.Neighbour))
				found = append(found, head{gc, n.At})
			}
		}
	})
	if len(found) != 1 {
		t.Fatalf("heads near %v: %v", at, found)
	}
	return found[0]
}

type legNode struct {
	c     cell.ID
	level uint8
}

type legItem struct {
	n    legNode
	cost float32
}

type legQueue []legItem

func (q legQueue) Len() int           { return len(q) }
func (q legQueue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q legQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *legQueue) Push(x any)        { *q = append(*q, x.(legItem)) }
func (q *legQueue) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}

// overStoreys is the cheapest walk by StoreyLeg alone from a's ground to b's, onto the storeys
// and off them onto no other ground, and how many storeys it steps on
func overStoreys(g grid.Mapped, a, b cell.ID) (float32, int, bool) {
	start := legNode{a, 0}
	dist := map[legNode]float32{start: 0}
	steps := map[legNode]int{start: 0}
	q := &legQueue{{start, 0}}
	for q.Len() > 0 {
		it := heap.Pop(q).(legItem)
		if it.cost > dist[it.n] {
			continue
		}
		if it.n == (legNode{b, 0}) {
			return it.cost, steps[it.n] - 1, true
		}
		if it.n.level == 0 && it.n != start {
			continue
		}
		for i := range g.Degree(it.n.c) {
			n, _ := g.Toward(it.n.c, i)
			for onto := range uint8(cell.Levels) {
				l, _, _, ok := g.StoreyLeg(it.n.c, it.n.level, i, onto)
				if !ok {
					continue
				}
				next := legNode{n, onto}
				if d, seen := dist[next]; !seen || it.cost+l < d {
					dist[next], steps[next] = it.cost+l, steps[it.n]+1
					heap.Push(q, legItem{next, it.cost + l})
				}
			}
		}
	}
	return 0, 0, false
}

func walked(from geom.Vec, places []geom.Vec) float32 {
	l, last := float32(0), from
	for _, p := range places {
		l += f32.Hypot(p.X-last.X, p.Y-last.Y)
		last = p
	}
	return l
}

func TestAMapsStoreysAreSteppedOntoAlongAndOffAsTheirNodesLead(t *testing.T) {
	g := decked(t)
	south := headNear(t, g, geom.NewVec(200, 352))
	north := headNear(t, g, geom.NewVec(200, 240))
	east := headNear(t, g, geom.NewVec(320, 212))
	toHead := func(h head) float32 {
		m := g.CellCenter(h.ground)
		return walked(m, g.Through(h.ground, m, -1, h.at, nil))
	}
	for _, c := range []struct {
		a, b  head
		along float32
	}{
		{south, north, 112},
		{south, east, 80 + f32.Hypot(60, 20) + f32.Hypot(60, 40)},
	} {
		cost, on, ok := overStoreys(g, c.a.ground, c.b.ground)
		if !ok {
			t.Fatalf("no walk over the storeys from %v to %v", c.a.at, c.b.at)
		}
		want := toHead(c.a) + c.along + toHead(c.b)
		if f32.Abs(cost-want) > 0.05*want || on < 1 {
			t.Errorf("from %v to %v over %d storeys: %.1f m, want %.1f", c.a.at, c.b.at, on,
				cost, want)
		}
	}
	// a leg between a head's ground and its storey tells the head and the ground walked to it,
	// either way; a leg between two storeys tells none
	for _, h := range []head{south, north, east} {
		for i := range g.Degree(h.ground) {
			for onto := uint8(1); onto < cell.Levels; onto++ {
				if _, _, _, ok := g.StoreyLeg(h.ground, 0, i, onto); !ok {
					continue
				}
				n, _ := g.Toward(h.ground, i)
				at, run, ok := g.StoreyHead(h.ground, 0, i, onto)
				back, ran, okBack := g.StoreyHead(n, onto, g.Back(h.ground, i), 0)
				if !ok || !okBack || at != h.at || back != h.at ||
					f32.Abs(run-toHead(h)) > 0.01 || ran != run {
					t.Errorf("the head of the leg from %v onto storey %d is %v, %.2f m of "+
						"ground to it (%v), back %v, %.2f m (%v), want %v and %.2f m", h.at,
						onto, at, run, ok, back, ran, okBack, h.at, toHead(h))
				}
				for j := range g.Degree(n) {
					if _, _, _, leg := g.StoreyLeg(n, onto, j, onto); !leg {
						continue
					}
					if _, _, ok := g.StoreyHead(n, onto, j, onto); ok {
						t.Errorf("a leg from storey to storey by %v tells a head", h.at)
					}
				}
			}
		}
	}
	// the lane under the deck is no head: none of its cells steps onto a storey
	under, _ := g.CellAt(geom.NewVec(200, 296))
	for i := range g.Degree(under) {
		for onto := uint8(1); onto < cell.Levels; onto++ {
			if _, _, _, ok := g.StoreyLeg(under, 0, i, onto); ok {
				t.Errorf("the lane's cell under the deck steps onto storey %d by %d", onto, i)
			}
		}
	}
}

func TestAMapsStoreysAreFoundOverAPlaceAtTheirWaysHeight(t *testing.T) {
	g := decked(t)
	ground := func(p geom.Vec) float32 {
		c, _ := g.CellAt(p)
		return g.HeightOf(c)
	}
	// the lane's cells are strips 3 m wide: the deck's pieces over them meet within its width
	over, low := 0, f32.Inf(1)
	g.StoreysOn(geom.NewVec(203, 297), func(c cell.ID, level uint8, height, off float32) bool {
		over++
		low = min(low, height-ground(geom.NewVec(203, 297)))
		return true
	})
	if over == 0 || low < 5 {
		t.Errorf("over the lane under the bridge: %d storeys, the lowest %v m up", over, low)
	}
	tube, high := 0, f32.Inf(-1)
	g.StoreysOn(geom.NewVec(418, 297), func(c cell.ID, level uint8, height, off float32) bool {
		tube++
		high = max(high, height-ground(geom.NewVec(418, 297)))
		return true
	})
	if tube == 0 || high > -5 {
		t.Errorf("under the lane over the tube: %d storeys, the highest %v m up", tube, high)
	}
	g.StoreysOn(geom.NewVec(40, 100), func(c cell.ID, level uint8, height, off float32) bool {
		t.Errorf("far from every storey, storey %d of %d", level, c)
		return true
	})
}

func TestAWalkOntoAStoreyGoesOnAlongItsWayAndCrossesWhereItsNodeLies(t *testing.T) {
	g := decked(t)
	south := headNear(t, g, geom.NewVec(200, 352))
	var on legNode
	way := -1
	for i := range g.Degree(south.ground) {
		n, _ := g.Toward(south.ground, i)
		for onto := uint8(1); onto < cell.Levels; onto++ {
			if _, _, _, ok := g.StoreyLeg(south.ground, 0, i, onto); ok {
				on, way = legNode{n, onto}, i
			}
		}
	}
	if way < 0 {
		t.Fatal("the south head's ground steps onto no storey")
	}
	from := g.CellCenter(south.ground)
	places := g.StoreyInto(south.ground, 0, from, way, on.level, nil)
	if len(places) < 2 {
		t.Fatalf("onto the bridge: %v", places)
	}
	last := places[len(places)-1]
	if !storeyOn(g, last, on) {
		t.Errorf("the walk onto the bridge ends at %v, on no storey %v", last, on)
	}
	// and on along the storeys, each walk ending on the next
	for range 8 {
		next, i, ok := onward(g, on, last)
		if !ok {
			break
		}
		places = g.StoreyInto(on.c, on.level, last, i, next.level, places[:0])
		if len(places) == 0 {
			t.Fatalf("no walk from %v into %v", on, next)
		}
		last = places[len(places)-1]
		if next.level != 0 && !storeyOn(g, last, next) {
			t.Errorf("the walk from %v ends at %v, on no storey %v", on, last, next)
		}
		if next.level == 0 {
			break
		}
		on = next
	}
}

// storeyOn says whether p lies on n's storey
func storeyOn(g grid.Mapped, p geom.Vec, n legNode) bool {
	found := false
	g.StoreysOn(p, func(c cell.ID, level uint8, _, _ float32) bool {
		found = found || c == n.c && level == n.level
		return true
	})
	return found
}

// onward is a step on from n further north than from, as the storeys' nodes lead
func onward(g grid.Mapped, n legNode, from geom.Vec) (legNode, int, bool) {
	for _, s := range g.Storeys(n.c) {
		if s.Level != n.level {
			continue
		}
		for _, node := range s.Nodes {
			if node.Kind == mapfile.NodeCrossing && node.At.Y < from.Y-1 && node.At.X < 250 {
				m, _ := g.Toward(n.c, int(node.Neighbour))
				return legNode{m, node.Level}, int(node.Neighbour), true
			}
		}
	}
	return legNode{}, 0, false
}
