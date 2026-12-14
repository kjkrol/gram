package mosaic

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// Retold is what a bake of an area told anew: the windows baked and the cells of the game's
// anchored in them, how many of those lie at other heights than the level kept them at, by
// Most at the most, world units, how many of the ground's own became another kind (the sea's,
// the land's), and how many tiles beside the area were told a kerb anew.
type Retold struct {
	Windows int
	Cells   int
	Moved   int
	Most    float32
	Kinds   int
	Beside  int
}

// areaStage is the folder within a level's a bake of an area keeps its windows' ground in till
// their cells are found to be the level's
const areaStage = ".area"

// BakeArea bakes anew what of a level baked before (Bake) lies in an area, the level in tiles
// in dir, its manifest name: the board of the windows the area reaches is laid again by the
// rules as they stand, with the board round them, and their tiles are told its heights, the
// ground's meshes and the heights of their cells, as a bake of the whole level would tell them.
// The cells stay the level's own, under their numbers: a board that differs from the level's in
// anything but its heights is refused and nothing written, the level then to be baked whole. n
// is the network the board is of, nil the one the level's own features give.
func BakeArea(m Map, n *roads.Network, dir, name string, area geom.AABB, b Baking) (Retold, error) {
	var told Retold
	l := m.level
	if l == nil {
		return told, errors.New("mosaic: an area is baked anew once a level's tiles carry its " +
			"board")
	}
	if n == nil {
		var err error
		if n, err = RoadsOf(m); err != nil {
			return told, err
		}
	}
	width, height := l.Width, l.Height
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height))
	if area = clip(area, world); area.BottomRight.X <= area.TopLeft.X ||
		area.BottomRight.Y <= area.TopLeft.Y {
		return told, fmt.Errorf("mosaic: the area %v lies off the level", area)
	}
	m = m.filled().held(n)
	b = b.filled(m)
	l.Hold(0)
	defer l.Hold(heldTiles)
	// the windows the area reaches, and their cores together
	t := m.Tile
	side := float32(max(1, int(bakeSide/t))) * t
	wx0, wy0 := int(area.TopLeft.X/side), int(area.TopLeft.Y/side)
	wx1 := int(math.Ceil(float64(area.BottomRight.X/side))) - 1
	wy1 := int(math.Ceil(float64(area.BottomRight.Y/side))) - 1
	cores := clip(geom.NewAABB(geom.NewVec(float32(wx0)*side, float32(wy0)*side),
		geom.NewVec(float32(wx1+1)*side, float32(wy1+1)*side)), world)
	laying := m
	laying.Roads = n
	board := layRound(n, laying.laying(width, height), width, height, cores)
	if board == nil {
		return told, errors.New("mosaic: the level's roads lay no board")
	}
	k := bakingOver(m, n, width, height, b, board)
	final := clip(grown(cores, layReach), world)
	var windows [][2]int
	for wy := wy0; wy <= wy1; wy++ {
		for wx := wx0; wx <= wx1; wx++ {
			lo, hi := k.laid(wx, wy)
			laid := geom.NewAABB(geom.NewVec(float32(lo[0])*t, float32(lo[1])*t),
				geom.NewVec(min(float32(hi[0])*t, width), min(float32(hi[1])*t, height)))
			if !holds(final, laid) {
				return told, fmt.Errorf("mosaic: the window %d, %d is laid as far as %v, past "+
					"the board laid round the area, %v", wx, wy, laid, final)
			}
			windows = append(windows, [2]int{wx, wy})
		}
	}
	c0, r0 := int(cores.TopLeft.X/t), int(cores.TopLeft.Y/t)
	c1 := int(math.Ceil(float64(cores.BottomRight.X/t))) - 1
	r1 := int(math.Ceil(float64(cores.BottomRight.Y/t))) - 1
	heights, err := k.boardHeights(c0, r0, c1, r1)
	if err != nil {
		return told, err
	}
	all, err := l.Within(world, 0)
	if err != nil {
		return told, err
	}
	if k.beds = newBeds(m, all, b.Water); len(k.beds.lines) == 0 {
		k.beds = nil
	}
	kept := &keptCells{l: l, k: k, read: map[int][]mapfile.Cell{}, at: map[geom.Vec]keptAt{},
		byID: map[uint32]keptAt{}}
	stage := filepath.Join(dir, areaStage)
	if err := os.RemoveAll(stage); err != nil {
		return told, err
	}
	defer os.RemoveAll(stage)
	if err := k.windowsOf(windows, board, keptInto(stage)); err != nil {
		return told, err
	}
	dirty, err := k.retell(kept, c0, r0, c1, r1, &told)
	if err != nil {
		return told, err
	}
	told.Windows, told.Beside = len(windows), len(dirty)
	// the area's tiles are the level's from here on
	for i, h := range heights {
		col, row := c0+i%(c1-c0+1), r0+i/(c1-c0+1)
		err := mapfile.KeepBoardHeights(dir, col, row, site.Rules, h.points, h.plain)
		if err != nil {
			return told, err
		}
	}
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			at := filepath.Join("0", fmt.Sprintf("%d_%d", col, row), "ground.bin")
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, at)), 0o755); err != nil {
				return told, err
			}
			if err := os.Rename(filepath.Join(stage, at), filepath.Join(dir, at)); err != nil {
				return told, err
			}
			tile := row*k.pcols + col
			out := make([]mapfile.Cell, len(k.cells[tile]))
			for i, c := range k.cells[tile] {
				out[i] = c.cell
			}
			slices.SortFunc(out, func(a, b mapfile.Cell) int { return cmp.Compare(a.ID, b.ID) })
			if err := mapfile.KeepCells(dir, col, row, site.Rules, out); err != nil {
				return told, err
			}
		}
	}
	for _, tile := range dirty {
		err := mapfile.KeepCells(dir, tile%k.pcols, tile/k.pcols, site.Rules,
			keptAgain(kept.read[tile]))
		if err != nil {
			return told, err
		}
	}
	return told, nil
}

// RoadsOf is the network the board a level's tiles carry is laid of, as the level's own
// features give it: what Load works out for a level carrying none yet, for a map maker that
// bakes more than once a level it only loaded.
func RoadsOf(m Map) (*roads.Network, error) {
	if m.level == nil {
		return m.Roads, nil
	}
	features, err := m.Features()
	if err != nil {
		return nil, err
	}
	told, err := m.Retold(features)
	if err != nil {
		return nil, err
	}
	return told.Roads, nil
}

// Features are the features a level kept in tiles lays its roads by, as it keeps them: what a
// game builds its roads and razes them over, Retold then telling the map of them.
func (m Map) Features() ([]mapfile.Feature, error) {
	l := m.level
	if l == nil {
		return nil, errors.New("mosaic: the features are read of a level kept in tiles")
	}
	tier := 0
	if l.Tier(mapfile.Overview) {
		tier = mapfile.Overview
	}
	return roadFeatures(l, tier)
}

// Retold is the map of a level kept in tiles with its roads laid by features in place of its
// own (Features), Roads their network: what the ground is baked anew over (Regrounding) once a
// game builds a road or razes one.
func (m Map) Retold(features []mapfile.Feature) (Map, error) {
	l := m.level
	if l == nil {
		return m, errors.New("mosaic: the roads are told anew of a level kept in tiles")
	}
	bare, _ := m.unheld()
	opens, features := m.roadsOf(l, features, bare)
	n, err := networkOf(l, features, m.bands)
	if err != nil {
		return m, fmt.Errorf("mosaic: %w", err)
	}
	m.Roads, m.opens, m.opened = n, opens, true
	m.buildings, m.built = mapfile.Footprints(features), true
	return m, nil
}

// laid are the tiles a window is laid with, from lo up to hi: its core, its reach round it and
// as far as the cells anchored in it reach
func (k *baking) laid(wx, wy int) (lo, hi [2]int) {
	lo = [2]int{max(wx*k.side-k.reach, 0), max(wy*k.side-k.reach, 0)}
	hi = [2]int{min((wx+1)*k.side+k.reach, k.pcols), min((wy+1)*k.side+k.reach, k.prows)}
	if f, ok := k.wider[wy*k.cols+wx]; ok {
		lo = [2]int{min(lo[0], f[0]), min(lo[1], f[1])}
		hi = [2]int{max(hi[0], f[2]), max(hi[1], f[3])}
	}
	return lo, hi
}

// tileHeights are the points a tile keeps of the board, as the board laid anew tells them
type tileHeights struct {
	points, plain []mapfile.BoardPoint
}

// boardHeights are the points of the board being baked lying in each tile from a column and row
// to another, row after row, found to be the points the level's tile keeps: each where it
// stood, of the cell it was of
func (k *baking) boardHeights(c0, r0, c1, r1 int) ([]tileHeights, error) {
	cols := c1 - c0 + 1
	out := make([]tileHeights, cols*(r1-r0+1))
	groups := make([][]plane.Group, 2*len(out))
	within := func(at geom.Vec) (int, bool) {
		tile := k.tileOf(at)
		col, row := tile%k.pcols, tile/k.pcols
		return (row-r0)*cols + col - c0, col >= c0 && col <= c1 && row >= r0 && row <= r1
	}
	for which, ps := range [2][]site.Point{k.board.Points, k.board.Plain} {
		for _, p := range ps {
			i, ok := within(p.At)
			if !ok {
				continue
			}
			bp := mapfile.BoardPoint{At: p.At, Height: p.Height, Keep: p.Keep, From: p.From,
				Drawn: p.Drawn, Step: p.Step, Kind: uint8(p.Kind)}
			if which == 0 {
				out[i].points = append(out[i].points, bp)
			} else {
				out[i].plain = append(out[i].plain, bp)
			}
			groups[2*i+which] = append(groups[2*i+which], p.Group)
		}
	}
	// a group of the board laid anew is one of the level's and no other
	theirs, ours := map[plane.Group]uint32{}, map[uint32]plane.Group{}
	t := k.m.Tile
	for i := range out {
		col, row := c0+i%cols, r0+i/cols
		was, err := k.tiles.BoardWithin(geom.NewAABB(
			geom.NewVec(float32(col)*t, float32(row)*t),
			geom.NewVec(min(float32(col+1)*t, k.width), min(float32(row+1)*t, k.height))),
			site.Rules)
		if err != nil {
			return nil, err
		}
		for which, pair := range [2]struct{ was, now []mapfile.BoardPoint }{
			{was.Points, out[i].points}, {was.Plain, out[i].plain}} {
			if len(pair.was) != len(pair.now) {
				return nil, fmt.Errorf("mosaic: the board laid anew has %d points in the tile "+
					"%d, %d, where the level keeps %d: bake the level whole", len(pair.now), col,
					row, len(pair.was))
			}
			for j, w := range pair.was {
				p, g := &pair.now[j], groups[2*i+which][j]
				if w.At != p.At || w.Kind != p.Kind || w.Drawn != p.Drawn || w.Keep != p.Keep ||
					w.From != p.From || (w.Group == 0) != (g == 0) {
					return nil, fmt.Errorf("mosaic: the board laid anew has at %v another point "+
						"than the level keeps at %v: bake the level whole", p.At, w.At)
				}
				p.Group = w.Group
				if g == 0 {
					continue
				}
				their, met := theirs[g]
				our, known := ours[w.Group]
				if !met && !known {
					theirs[g], ours[w.Group] = w.Group, g
					continue
				}
				if !met || !known || their != w.Group || our != g {
					return nil, fmt.Errorf("mosaic: the board laid anew puts the point at %v "+
						"in another cell than the level keeps it in: bake the level whole", p.At)
				}
			}
		}
	}
	return out, nil
}

// windowsOf bakes the windows named over the board they are laid with, held in memory, a few at
// a time, their tiles' ground handed to keep
func (k *baking) windowsOf(windows [][2]int, board *site.Board, keep keeper) error {
	next := make(chan [2]int, len(windows))
	for _, w := range windows {
		next <- w
	}
	close(next)
	var all sync.WaitGroup
	for range min(bakeWorkers, len(windows)) {
		all.Go(func() {
			g := newGround(k.m, k.width, k.height)
			g.over(board)
			g.beds = k.beds
			for w := range next {
				if err := k.window(g, w[0], w[1], keep); err != nil {
					k.mu.Lock()
					k.err = cmp.Or(k.err, err)
					k.mu.Unlock()
					return
				}
			}
		})
	}
	all.Wait()
	return k.err
}

// keptCells are the cells a level keeps, read a tile at a time as they are asked for
type keptCells struct {
	l    *mapfile.File
	k    *baking
	read map[int][]mapfile.Cell
	at   map[geom.Vec]keptAt
	byID map[uint32]keptAt
}

// keptAt is a cell a level keeps and the tile it keeps it in
type keptAt struct {
	cell *mapfile.Cell
	tile int
}

// of are the cells a tile keeps
func (kc *keptCells) of(tile int) ([]mapfile.Cell, error) {
	if cs, ok := kc.read[tile]; ok {
		return cs, nil
	}
	cs, err := kc.l.CellsOf(tile%kc.k.pcols, tile/kc.k.pcols, site.Rules)
	if err != nil {
		return nil, err
	}
	kc.read[tile] = cs
	for i := range cs {
		kc.at[cs[i].Anchor] = keptAt{&cs[i], tile}
		kc.byID[cs[i].ID] = keptAt{&cs[i], tile}
	}
	return cs, nil
}

// numbered is the cell the level keeps under a number, looked for in the tile a place lies in
// and those round it; nil where they keep none of it
func (kc *keptCells) numbered(id uint32, near geom.Vec) (*mapfile.Cell, error) {
	if was, ok := kc.byID[id]; ok {
		return was.cell, nil
	}
	k := kc.k
	tile := k.tileOf(near)
	for round := range 2 {
		for row := tile/k.pcols - round; row <= tile/k.pcols+round; row++ {
			for col := tile%k.pcols - round; col <= tile%k.pcols+round; col++ {
				if col < 0 || row < 0 || col >= k.pcols || row >= k.prows {
					continue
				}
				if _, err := kc.of(row*k.pcols + col); err != nil {
					return nil, err
				}
			}
		}
		if was, ok := kc.byID[id]; ok {
			return was.cell, nil
		}
	}
	return nil, nil
}

// retell gives the cells the windows found in the tiles from a column and row to another the
// numbers the level keeps them under and their neighbours those it keeps beside them, each
// found to be the level's cell in all but its heights and, of the ground's own, its kind. What
// a cell shares with one no window found stays as the level tells it; the kerb between them is
// the lesser's, which the other's tile, where it is beside the area, is told anew: those tiles
// are returned, their cells in kept.
func (k *baking) retell(kept *keptCells, c0, r0, c1, r1 int, told *Retold) ([]int, error) {
	whole := func(why string, at geom.Vec) error {
		return fmt.Errorf("mosaic: the cell at %v %s: bake the level whole", at, why)
	}
	found := map[uint32]*baked{}
	twins := map[uint32]*mapfile.Cell{}
	var all []*baked
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			tile := row*k.pcols + col
			was, err := kept.of(tile)
			if err != nil {
				return nil, err
			}
			cs := k.cells[tile]
			if len(cs) != len(was) {
				return nil, fmt.Errorf("mosaic: %d cells found in the tile %d, %d, where the "+
					"level keeps %d: bake the level whole", len(cs), col, row, len(was))
			}
			for i := range cs {
				b := &cs[i]
				twin, ok := kept.at[b.cell.Anchor]
				if !ok || twin.tile != tile || found[twin.cell.ID] != nil {
					return nil, whole("is none the level keeps", b.cell.Anchor)
				}
				b.cell.ID = twin.cell.ID
				// a cell of land no road's is numbered among its kind's on the whole board
				if b.cell.Stretch < 0 && b.cell.Junction < 0 {
					b.cell.Piece = twin.cell.Piece
				}
				found[b.cell.ID], twins[b.cell.ID] = b, twin.cell
				all = append(all, b)
			}
		}
	}
	for _, b := range all {
		twin := twins[b.cell.ID]
		if len(b.near) != len(twin.Neighbours) {
			return nil, whole("has other neighbours than the level keeps", b.cell.Anchor)
		}
		// a neighbour is the one the level keeps in its place beside the cell, found to be the
		// cell this bake tells there: of the ground's own by its anchor, of the board's by the
		// road it is of
		for j, n := range b.near {
			id := twin.Neighbours[j].ID
			at := n.anchor
			if n.group > 0 {
				at = k.least[n.group-1]
			}
			o, err := kept.numbered(id, at)
			if err != nil {
				return nil, err
			}
			same := o != nil
			switch {
			case !same:
			case n.group == 0:
				same = o.Anchor == n.anchor
			default:
				c := k.board.Cells[n.group-1]
				same = o.Kind == uint8(c.Kind) && o.Stretch == int32(c.Stretch) &&
					o.Strip == int32(c.Strip) && o.Junction == int32(c.Junction) &&
					(c.Stretch < 0 && c.Junction < 0 || o.Piece == int32(c.Piece))
			}
			if !same {
				return nil, whole("has other neighbours than the level keeps", b.cell.Anchor)
			}
			b.cell.Neighbours[j].ID = id
		}
	}
	pair(all, func(id uint32) *baked { return found[id] })
	dirty := map[int]bool{}
	for _, b := range all {
		c, twin := &b.cell, twins[b.cell.ID]
		for j := range c.Neighbours {
			nb := &c.Neighbours[j]
			if found[nb.ID] != nil {
				continue
			}
			if nb.ID < c.ID {
				*nb = twin.Neighbours[j]
				nb.Width = again(nb.Width)
				nb.Feet = [2]float32{again(nb.Feet[0]), again(nb.Feet[1])}
				continue
			}
			o := kept.byID[nb.ID]
			back := slices.IndexFunc(o.cell.Neighbours, func(n mapfile.Neighbour) bool {
				return n.ID == c.ID
			})
			if back < 0 {
				return nil, whole("is no neighbour of the cell the level keeps beside it", c.Anchor)
			}
			if o.cell.Neighbours[back].Kerb != -nb.Kerb {
				o.cell.Neighbours[back].Kerb = -nb.Kerb
				dirty[o.tile] = true
			}
		}
		if why := unlike(c, twin, b.group > 0); why != "" {
			return nil, whole(why, c.Anchor)
		}
		if c.Kind != twin.Kind {
			told.Kinds++
		}
		told.Cells++
		if d := movedBy(c, twin); d > 0 {
			told.Moved++
			told.Most = max(told.Most, d)
		}
	}
	return slices.Sorted(func(yield func(int) bool) {
		for tile := range dirty {
			if !yield(tile) {
				return
			}
		}
	}), nil
}

// sameLength reports whether a length found is the one a level's cells keep: they keep whole
// centimetres down, and what is read back from them lies within a float32 of its own
func sameLength(found, kept float32) bool {
	return max(math.Floor(float64(found)/0.01+1e-3), 0) == math.Round(float64(kept)/0.01)
}

// again is a length read back from a level's cells as it is told to be kept anew: a hair
// longer, a float32 of some hundred metres lying under the whole centimetres it was kept as by
// more than their slack
func again(kept float32) float32 { return kept + 0.002 }

// keptAgain are a level's cells read back as they are told to be kept anew, their lengths
// kept as they were
func keptAgain(cells []mapfile.Cell) []mapfile.Cell {
	out := slices.Clone(cells)
	for i := range out {
		out[i].Neighbours = slices.Clone(out[i].Neighbours)
		for j := range out[i].Neighbours {
			nb := &out[i].Neighbours[j]
			nb.Width = again(nb.Width)
			nb.Feet = [2]float32{again(nb.Feet[0]), again(nb.Feet[1])}
		}
	}
	return out
}

// unlike says how a cell found anew differs from the one the level keeps in what a change of
// heights leaves alone, "" where in nothing: of the board's its kind too
func unlike(c, was *mapfile.Cell, boards bool) string {
	switch {
	case boards && c.Kind != was.Kind:
		return "is of another kind than the level keeps it of"
	case c.Stretch != was.Stretch || c.Strip != was.Strip || c.Junction != was.Junction:
		return "is of another road than the level keeps it of"
	case c.Piece != was.Piece:
		return "is another piece of its road than the level keeps it as"
	case c.Middle != was.Middle || c.Box != was.Box:
		return "lies other than the level keeps it"
	case !slices.Equal(c.Way, was.Way):
		return "runs along another line than the level keeps"
	case len(c.Rings) != len(was.Rings):
		return "has another outline than the level keeps"
	}
	for r := range c.Rings {
		if len(c.Rings[r]) != len(was.Rings[r]) {
			return "has another outline than the level keeps"
		}
		for i := range c.Rings[r] {
			if c.Rings[r][i].At != was.Rings[r][i].At {
				return "has another outline than the level keeps"
			}
		}
	}
	for j, nb := range c.Neighbours {
		o := was.Neighbours[j]
		if nb.Portal != o.Portal || !sameLength(nb.Width, o.Width) ||
			!sameLength(nb.Feet[0], o.Feet[0]) || !sameLength(nb.Feet[1], o.Feet[1]) {
			return fmt.Sprintf("meets the cell %d other than the level keeps: along %v, %.2f "+
				"wide, by its line from %.2f to %.2f, where the level keeps %v, %.2f, %.2f to "+
				"%.2f", nb.ID, nb.Portal, nb.Width, nb.Feet[0], nb.Feet[1], o.Portal, o.Width,
				o.Feet[0], o.Feet[1])
		}
	}
	return ""
}

// movedBy is how far the heights of a cell found anew lie from those the level keeps, at the
// most, world units
func movedBy(c, was *mapfile.Cell) float32 {
	d := f32.Abs(c.Height - was.Height)
	for r := range c.Rings {
		for i := range c.Rings[r] {
			d = max(d, f32.Abs(c.Rings[r][i].Height-was.Rings[r][i].Height))
		}
	}
	return d
}
