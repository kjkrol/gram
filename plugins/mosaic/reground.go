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
// builds and razes its roads, square by square, what of each window no road on the ground
// near it changes laid once and kept between its bakes. Its terraces are laid anew from those the
// level's bake kept, only near the roads changed, so they may differ from a whole bake's.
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
	// the terraces the level's bake worked out, read when first asked, and whether they were
	kept *site.Terraced
	read bool
	// the boxes round the terraces and aprons ever laid otherwise than the bake laid them
	moved map[geom.AABB]bool
}

// widened are the areas with every square reached by a terrace or an apron the roads moved,
// now or before, that reaches one of theirs, and so on: no seam opens between a square baked
// anew and one kept
func (r *Regrounding) widened(k *baking, areas []geom.AABB) []geom.AABB {
	if r.kept == nil {
		return areas
	}
	if r.moved == nil {
		r.moved = map[geom.AABB]bool{}
	}
	for _, b := range r.kept.Changed() {
		r.moved[b] = true
	}
	in := map[geom.AABB]bool{}
	for _, squares := range k.squaresOf(areas) {
		for _, sq := range squares {
			in[sq] = true
		}
	}
	out := slices.Clone(areas)
	used := map[geom.AABB]bool{}
	for grew := true; grew; {
		grew = false
		for b := range r.moved {
			if used[b] {
				continue
			}
			var reached []geom.AABB
			meets := false
			for _, squares := range k.squaresOf([]geom.AABB{b}) {
				for _, sq := range squares {
					reached = append(reached, sq)
					meets = meets || in[sq]
				}
			}
			if !meets {
				continue
			}
			used[b], grew = true, true
			out = append(out, b)
			for _, sq := range reached {
				in[sq] = true
			}
		}
	}
	return out
}

// terraced is m with the terraces its level's bake kept, read once, to lay anew where its
// roads changed
func (r *Regrounding) terraced(m Map) Map {
	if !r.read && m.level != nil {
		r.kept, r.read = readTerraced(m.level), true
	}
	m.kept = r.kept
	return m
}

// NewRegrounding bakes the ground of a level anew as b baked it.
func NewRegrounding(b Baking) *Regrounding {
	return &Regrounding{b: b, windows: map[[2]int]windowGround{}}
}

// Reground is the ground of the squares of a level's finest tier the areas reach, a sector's
// side each, baked anew in memory over m's roads as a bake of the whole level over them would
// keep it, but for its terraces: by tile, each tile's meshes of those squares and of those near
// them whose terraces the roads moved. m is as Retold tells it, n its roads' network; only a
// level whose roads are laid as bands is baked so.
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
	m = r.terraced(m.filled().held(n))
	b := r.b.filled(m)
	l.Hold(0)
	defer l.Hold(heldTiles)
	// the board of a level whose roads are bands is the ground's own cells alone, no road's
	board := &site.Board{}
	k := bakingOver(m, n, l.Width, l.Height, b, board)
	areas = r.widened(k, areas)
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
		// a window's ground lies by the edges of the roads near it: laid anew as they change
		var tied uint64
		if m.tied {
			lo, hi := k.laid(w[0], w[1])
			tied = tiedBy(m.on, grown(geom.NewAABB(
				geom.NewVec(float32(lo[0])*m.Tile, float32(lo[1])*m.Tile),
				geom.NewVec(float32(hi[0])*m.Tile, float32(hi[1])*m.Tile)), tiedReach))
		}
		wg, ok := r.windows[w]
		was := wg
		if !ok || wg.tied != tied {
			g := newGround(k.m, k.width, k.height)
			g.over(board)
			g.beds = k.beds
			if wg, _, err = k.stood(g, w[0], w[1]); err != nil {
				return nil, err
			}
			wg.tied = tied
			r.windows[w] = wg
			r.stood++
		}
		squares := k.drawing(wg, areas, byWindow[w])
		if ok && wg.tied != was.tied {
			squares = k.drawing(was, areas, squares)
		}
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
	m = r.terraced(m.filled().held(n))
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

// drawing are squares with those of a window's core whose meshes draw a triangle of its ground
// reaching an area, at any level baked: a triangle is drawn by every square it touches, a coarse
// one's far from where its corners stand, so no seam opens between a square baked anew and one
// kept
func (k *baking) drawing(w windowGround, areas, squares []geom.AABB) []geom.AABB {
	in := map[geom.AABB]bool{}
	for _, sq := range squares {
		in[sq] = true
	}
	all := k.sectors(w.core)
	for _, s := range w.shown {
		for t := range s.Triangles() {
			p := s.Positions[9*t : 9*t+9]
			a, b, c := geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]), geom.NewVec(p[6], p[7])
			if !slices.ContainsFunc(areas, func(area geom.AABB) bool {
				return touches(a, b, c, area)
			}) {
				continue
			}
			for _, sq := range all {
				if !in[sq] && touches(a, b, c, grown(sq, meshBand)) {
					in[sq] = true
					squares = append(squares, sq)
				}
			}
		}
	}
	slices.SortFunc(squares, func(a, b geom.AABB) int {
		return cmp.Or(cmp.Compare(a.TopLeft.Y, b.TopLeft.Y), cmp.Compare(a.TopLeft.X, b.TopLeft.X))
	})
	return squares
}

// tiedReach is how far past a window's ground the roads whose edges it lies by are looked
// for, metres
const tiedReach = 16

// tiedBy tells apart the roads' and the squares' edges the ground of a box lies by: those of
// every bed and square reaching it
func tiedBy(on *site.On, box geom.AABB) uint64 {
	h := fnv.New64a()
	var buf []byte
	word := func(f float32) {
		bits := math.Float32bits(f)
		buf = append(buf, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
	}
	for i := range on.Beds {
		b := &on.Beds[i]
		in := false
		for q := range b.Sections {
			in = in || reaching(box, b.Sections[q].At...)
		}
		if !in || len(b.Bands) == 0 {
			continue
		}
		for q := range b.Sections {
			s := &b.Sections[q]
			last := len(s.At) - 1
			for _, j := range [2]int{0, last} {
				word(s.At[j].X)
				word(s.At[j].Y)
				word(s.Tilt(j))
			}
			word(s.Height)
			for _, lift := range s.Lifts {
				word(lift)
			}
		}
	}
	for i := range on.Plazas {
		p := &on.Plazas[i]
		if p.Kind == site.Building || !reaching(box, p.Outline...) {
			continue
		}
		for j, at := range p.Outline {
			word(at.X)
			word(at.Y)
			if j < len(p.Heights) {
				word(p.Heights[j])
			}
		}
	}
	h.Write(buf)
	return h.Sum64()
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
