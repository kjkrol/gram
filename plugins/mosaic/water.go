package mosaic

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// waterStep is how far apart along a water's line the cells it crosses are asked for, metres:
// less than the least cell's side, so none is passed over
const waterStep = 1

// waters lays the water of the features over the level's cells, a tile at a time
// (mapfile.KeepWaters), as flowsOf tells it.
func (k *baking) waters(dir string, all []mapfile.Feature) (waterCount, error) {
	byTile, count := k.flowsOf(all)
	for t := range k.cells {
		if err := mapfile.KeepWaters(dir, t%k.pcols, t/k.pcols, byTile[t]); err != nil {
			return count, err
		}
	}
	return count, nil
}

// flowsOf is the water of the features over the level's cells by tile, each tile's by cell:
// every cell of the ground's own a stream's or a channel's line crosses in the open, in the
// order the water runs, each on into the next; the water breaks where it crosses the board's
// cells, a road's, and ends at the sea. What crosses a cell first keeps it, and no cell runs on
// into one whose water runs down to it.
func (k *baking) flowsOf(all []mapfile.Feature) (map[int][]mapfile.Water, waterCount) {
	count := waterCount{cells: map[mapfile.Kind]int{}, roads: map[mapfile.Kind]int{},
		apart: map[mapfile.Kind]int{}}
	type place struct{ tile, i int }
	const side = 64
	byID := map[uint32]place{}
	index := map[[2]int32][]place{}
	for t, cs := range k.cells {
		for i := range cs {
			c := &cs[i].cell
			byID[c.ID] = place{t, i}
			x0, y0 := int32(c.Box.TopLeft.X/side), int32(c.Box.TopLeft.Y/side)
			x1, y1 := int32(c.Box.BottomRight.X/side), int32(c.Box.BottomRight.Y/side)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					index[[2]int32{x, y}] = append(index[[2]int32{x, y}], place{t, i})
				}
			}
		}
	}
	cellAt := func(at geom.Vec) *mapfile.Cell {
		for _, p := range index[[2]int32{int32(at.X / side), int32(at.Y / side)}] {
			c := &k.cells[p.tile][p.i].cell
			if holds(c.Box, geom.NewAABB(at, at)) && inCell(c, at) {
				return c
			}
		}
		return nil
	}
	waters := map[uint32]*mapfile.Water{}
	// a cell is told on into another unless it already runs on into one, or the other runs
	// down to it
	tell := func(id, down uint32) {
		w := waters[id]
		if w.Down != mapfile.NoCell {
			return
		}
		for at, n := down, 0; at != mapfile.NoCell && n <= len(waters); n++ {
			if at == id {
				return
			}
			at = waters[at].Down
		}
		w.Down = down
	}
	for _, f := range all {
		kind := f.Kind()
		if kind != mapfile.Stream && kind != mapfile.Channel || underground(f.Tags) {
			continue
		}
		width := widthOf(f.Tags["width"])
		var run []uint32
		var last *mapfile.Cell
		// a cell runs on into the one the line crosses after it crosses it the last time: a
		// line coming back into a cell has the cells of its detour run on into it
		final := map[uint32]int{}
		flush := func() {
			for i, id := range run {
				final[id] = i
			}
			for i := 1; i < len(run); i++ {
				if final[run[i-1]] == i-1 {
					tell(run[i-1], run[i])
				}
			}
			run, last = run[:0], nil
			clear(final)
		}
		step := func(c *mapfile.Cell) {
			if waters[c.ID] == nil {
				waters[c.ID] = &mapfile.Water{Cell: c.ID, Kind: kind, Width: width,
					Down: mapfile.NoCell}
				count.cells[kind]++
			}
			run, last = append(run, c.ID), c
		}
		for i := 1; i < len(f.Path); i++ {
			a, b := f.Path[i-1], f.Path[i]
			d := b.Sub(a)
			n := max(int(math.Ceil(math.Hypot(float64(d.X), float64(d.Y))/waterStep)), 1)
			for s := range n {
				t := float32(s) / float32(n)
				c := cellAt(geom.NewVec(a.X+d.X*t, a.Y+d.Y*t))
				switch {
				case c == last:
				case c == nil || c.Kind == SeaCell:
					flush()
				case c.Kind < GroundCell:
					if last != nil {
						count.roads[kind]++
					}
					flush()
				case last != nil && !slices.ContainsFunc(last.Neighbours,
					func(n mapfile.Neighbour) bool { return n.ID == c.ID }):
					count.apart[kind]++
					flush()
					step(c)
				default:
					step(c)
				}
			}
		}
		flush()
	}
	byTile := map[int][]mapfile.Water{}
	for id, w := range waters {
		p := byID[id]
		byTile[p.tile] = append(byTile[p.tile], *w)
	}
	for _, ws := range byTile {
		slices.SortFunc(ws, func(a, b mapfile.Water) int { return int(a.Cell) - int(b.Cell) })
	}
	return byTile, count
}

// waterCount is what waters laid: the cells by the water's kind, the breaks at the board's
// cells and between cells not beside each other
type waterCount struct {
	cells, roads, apart map[mapfile.Kind]int
}

// underground reports whether a line's tags say it runs under the ground
func underground(tags map[string]string) bool {
	return tags["tunnel"] != "" && tags["tunnel"] != "no" || tags["location"] == "underground"
}

// widthOf is a width's tag as metres, its first number; 0 where it tells none
func widthOf(tag string) float32 {
	fields := strings.FieldsFunc(tag, func(r rune) bool { return r == ';' || r == ' ' })
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(fields[0], "m"), 32)
	if err != nil || v < 0 {
		return 0
	}
	return float32(v)
}
