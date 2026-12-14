package mosaic

import (
	"cmp"
	"errors"
	"hash/fnv"
	"math"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// regroundRound is how far round the squares baked anew their roads are laid, metres: as far as
// a road's bank reaches from a line laid there into their meshes' band
const regroundRound = 32

// Regrounding bakes anew in memory the ground of a level whose roads lie as bands as a game
// builds and razes its roads, square by square: what of each window no road on the ground
// changes is laid once and kept between its bakes.
type Regrounding struct {
	b  Baking
	mu sync.Mutex
	// the roads off the ground the windows kept were laid by, and the windows kept
	held    uint64
	windows map[[2]int]windowGround
	// how many windows were laid, kept or not
	stood int
	// the ground's own cells as the level numbers them, before the roads' cells are their
	// neighbours
	ground []mapfile.Cell
}

// NewRegrounding bakes the ground of a level anew as b baked it.
func NewRegrounding(b Baking) *Regrounding {
	return &Regrounding{b: b, windows: map[[2]int]windowGround{}}
}

// Reground is the ground of the squares of a level's finest tier the areas reach, a sector's
// side each, baked anew in memory over m's roads as a bake of the whole level over them would
// keep it: by tile, each tile's meshes of those squares alone. m is as Retold tells it, n its
// roads' network; only a level whose roads are laid as bands is baked so.
func (r *Regrounding) Reground(m Map, n *roads.Network, areas ...geom.AABB) (
	map[[2]int]*mapfile.Ground, error) {
	l := m.level
	switch {
	case l == nil:
		return nil, errors.New("mosaic: the ground is baked anew once a level's tiles carry " +
			"its board")
	case !m.bands:
		return nil, errors.New("mosaic: the ground of a level whose roads are laid as points " +
			"is baked anew whole")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	m = m.filled().held(n)
	b := r.b.filled(m)
	l.Hold(0)
	defer l.Hold(heldTiles)
	// the board of a level whose roads are bands is the ground's own cells alone, no road's
	board := &site.Board{}
	k := bakingOver(m, n, l.Width, l.Height, b, board)
	byWindow := k.squaresOf(areas)
	if len(byWindow) == 0 {
		return nil, errors.New("mosaic: the areas baked anew lie off the level")
	}
	if held := heldBy(m.off, n); held != r.held {
		clear(r.windows)
		r.held = held
	}
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	all, err := l.Within(world, 0)
	if err != nil {
		return nil, err
	}
	if k.beds = newBeds(m, all, b.Water); len(k.beds.lines) == 0 {
		k.beds = nil
	}
	windows := make([][2]int, 0, len(byWindow))
	for w := range byWindow {
		windows = append(windows, w)
	}
	slices.SortFunc(windows, func(a, b [2]int) int {
		return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]))
	})
	out := map[[2]int]*mapfile.Ground{}
	for _, w := range windows {
		wg, ok := r.windows[w]
		if !ok {
			g := newGround(k.m, k.width, k.height)
			g.over(board)
			g.beds = k.beds
			if wg, _, err = k.stood(g, w[0], w[1]); err != nil {
				return nil, err
			}
			r.windows[w] = wg
			r.stood++
		}
		squares := byWindow[w]
		box := squares[0]
		for _, sq := range squares[1:] {
			box = geom.NewAABB(
				geom.NewVec(min(box.TopLeft.X, sq.TopLeft.X), min(box.TopLeft.Y, sq.TopLeft.Y)),
				geom.NewVec(max(box.BottomRight.X, sq.BottomRight.X),
					max(box.BottomRight.Y, sq.BottomRight.Y)))
		}
		tiles, err := k.over(wg, clip(grown(box, regroundRound), wg.core), squares)
		if err != nil {
			return nil, err
		}
		for at, tile := range tiles {
			out[at] = tile
		}
	}
	return out, nil
}

// Lines are the lines drawn from afar of the overview's tiles the areas reach, by column and
// row, over m's roads as a bake of the whole level over them would keep them: the roads' told
// anew at the heights of the ground told from afar as the level keeps it, the open water's the
// level's own. m is as Retold tells it, n its roads' network; none of a level keeping no lines.
func (r *Regrounding) Lines(m Map, n *roads.Network, areas ...geom.AABB) (
	map[[2]int][]mapfile.LinePiece, error) {
	l := m.level
	if l == nil {
		return nil, errors.New("mosaic: lines are told anew once a level's tiles carry its " +
			"board")
	}
	if kept, err := l.LinesKept(); !kept || err != nil || !l.Tier(mapfile.Overview) {
		return nil, err
	}
	m = m.filled()
	b := r.b.filled(m)
	wanted := map[[2]int]bool{}
	t := tracingOver(l, func(col, row int) bool { return wanted[[2]int{col, row}] })
	for _, a := range areas {
		lo := [2]int{int(f32.Floor(a.TopLeft.X / t.side)), int(f32.Floor(a.TopLeft.Y / t.side))}
		hi := [2]int{int(f32.Floor(a.BottomRight.X / t.side)),
			int(f32.Floor(a.BottomRight.Y / t.side))}
		for row := max(lo[1], 0); row <= min(hi[1], t.rows-1); row++ {
			for col := max(lo[0], 0); col <= min(hi[0], t.cols-1); col++ {
				wanted[[2]int{col, row}] = true
			}
		}
	}
	t.roads(m, n, b)
	finest := b.steps(m)[0].tier
	out := make(map[[2]int][]mapfile.LinePiece, len(wanted))
	for at := range wanted {
		lines, err := tileLines(l, m, finest, t.lines[at[1]*t.cols+at[0]])
		if err != nil {
			return nil, err
		}
		own, err := l.LinesOf(mapfile.Overview, at[0], at[1])
		if err != nil {
			return nil, err
		}
		for _, p := range own {
			if p.Water {
				lines = append(lines, p)
			}
		}
		out[at] = lines
	}
	return out, nil
}

// Cells are the cells of a level whose roads lie as bands laid anew over m's roads as a bake of
// the whole level over them would keep them: the ground's own as the level numbers them, beside
// the roads' cells told anew, and those after them. m is as Retold tells it, n its roads.
func (r *Regrounding) Cells(m Map, n *roads.Network) ([]mapfile.Cell, error) {
	l := m.level
	switch {
	case l == nil:
		return nil, errors.New("mosaic: the cells are laid anew once a level's tiles carry " +
			"its board")
	case !m.bands:
		return nil, errors.New("mosaic: the cells of a level whose roads are laid as points " +
			"are its own")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ground == nil {
		ground, err := groundCells(l)
		if err != nil {
			return nil, err
		}
		r.ground = ground
	}
	m = m.filled().held(n)
	l.Hold(0)
	defer l.Hold(heldTiles)
	k := bakingOver(m, n, l.Width, l.Height, r.b.filled(m), &site.Board{})
	ground := make([]*baked, len(r.ground))
	for i, c := range r.ground {
		c.Neighbours = slices.Clone(c.Neighbours)
		ground[i] = &baked{cell: c}
	}
	laid := k.roadCells(ground, uint32(len(ground)))
	out := make([]mapfile.Cell, 0, len(ground)+len(laid))
	for _, g := range ground {
		out = append(out, g.cell.Kept())
	}
	for _, c := range laid {
		out = append(out, c.cell.Kept())
	}
	return out, nil
}

// Storeys are the storeys of cells, a level's laid anew over m's roads ([Regrounding.Cells]),
// as KeepStoreys would write them: each connected piece of the roads off the ground within a
// cell. m is as Retold tells it, n its roads.
func (r *Regrounding) Storeys(m Map, n *roads.Network, cells []mapfile.Cell) (
	[]mapfile.Storey, error) {
	m = m.filled().held(n)
	rank := r.b.Ranks
	if rank == nil {
		rank = LineRank
	}
	all := make([]*mapfile.Cell, len(cells))
	for i := range cells {
		all[i] = &cells[i]
	}
	st := storeying{m: m, n: n, cells: all, rank: rank,
		told:     &Storeyed{Told: map[string]int{}, Worst: map[string][]Worst{}},
		measured: map[string][]float32{}}
	return mapfile.StoreysAsKept(st.lay())
}

// groundCells are the ground's own cells a level's tiles keep, by their numbers, which come
// before the roads': each with its neighbours of the ground's own alone
func groundCells(l *mapfile.File) ([]mapfile.Cell, error) {
	side, ok := l.Tiled()
	if !ok {
		return nil, errors.New("mosaic: a level in one piece keeps no cells")
	}
	all, err := cellsRead(l, side)
	if err != nil {
		return nil, err
	}
	// a building's cell is laid with the roads', among them
	road := func(c *mapfile.Cell) bool { return c.Stretch >= 0 || c.Junction >= 0 || c.Walled }
	n := slices.IndexFunc(all, road)
	if n < 0 {
		n = len(all)
	}
	if slices.ContainsFunc(all[n:], func(c *mapfile.Cell) bool { return !road(c) }) {
		return nil, errors.New("mosaic: the level numbers a cell of the ground's past its " +
			"roads'")
	}
	out := make([]mapfile.Cell, n)
	for i, c := range all[:n] {
		out[i] = *c
		out[i].Neighbours = slices.DeleteFunc(slices.Clone(c.Neighbours),
			func(nb mapfile.Neighbour) bool { return int(nb.ID) >= n })
	}
	return out, nil
}

// squaresOf are the sectors' squares the areas reach, by the window holding each, in order
func (k *baking) squaresOf(areas []geom.AABB) map[[2]int][]geom.AABB {
	s := k.b.Sector
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height))
	seen := map[geom.AABB]bool{}
	out := map[[2]int][]geom.AABB{}
	for _, area := range areas {
		area = clip(area, world)
		if area.BottomRight.X <= area.TopLeft.X || area.BottomRight.Y <= area.TopLeft.Y {
			continue
		}
		x0 := float32(math.Floor(float64(area.TopLeft.X/s))) * s
		y0 := float32(math.Floor(float64(area.TopLeft.Y/s))) * s
		for y := y0; y < area.BottomRight.Y; y += s {
			for x := x0; x < area.BottomRight.X; x += s {
				sq := geom.NewAABB(geom.NewVec(x, y),
					geom.NewVec(min(x+s, k.width), min(y+s, k.height)))
				if seen[sq] {
					continue
				}
				seen[sq] = true
				wx, wy := k.windowOf(sq.TopLeft)
				out[[2]int{wx, wy}] = append(out[[2]int{wx, wy}], sq)
			}
		}
	}
	for _, squares := range out {
		slices.SortFunc(squares, func(a, b geom.AABB) int {
			return cmp.Or(cmp.Compare(a.TopLeft.Y, b.TopLeft.Y),
				cmp.Compare(a.TopLeft.X, b.TopLeft.X))
		})
	}
	return out
}

// heldBy tells apart the roads off the ground that hold the ground's heights, what a window's
// plane stands by: their decks, hubs and the roads of the ground lowered under them
func heldBy(o *site.Off, n *roads.Network) uint64 {
	h := fnv.New64a()
	if o == nil {
		return h.Sum64()
	}
	var buf []byte
	word := func(f float32) {
		bits := math.Float32bits(f)
		buf = append(buf, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
	}
	path := func(ps []geom.Vec) {
		word(float32(len(ps)))
		for _, p := range ps {
			word(p.X)
			word(p.Y)
		}
	}
	flag := func(b bool) {
		if b {
			word(1)
		} else {
			word(0)
		}
	}
	for i := range o.Decks {
		d := &o.Decks[i]
		path(d.Path)
		flag(d.Tube)
		word(d.Half)
		for e := range 2 {
			word(d.Ends[e])
			word(d.Tilts[e])
			word(d.Sunk[e])
			flag(d.Mouths[e])
		}
		word(d.Short)
	}
	for i := range o.Hubs {
		hb := &o.Hubs[i]
		path(hb.Outline)
		flag(hb.Tube)
		word(hb.Kerb)
		for _, z := range hb.Heights {
			word(z)
		}
	}
	for i := range o.Cuts {
		c := &o.Cuts[i]
		word(c.At.X)
		word(c.At.Y)
		word(c.Under)
		word(c.Depth)
		word(c.Room)
		word(c.Ramp)
		flag(c.Junction)
		flag(c.Mouth)
		if n != nil && c.Stretch >= 0 && c.Stretch < len(n.Stretches) {
			path(n.Stretches[c.Stretch].Path)
		}
	}
	h.Write(buf)
	return h.Sum64()
}
