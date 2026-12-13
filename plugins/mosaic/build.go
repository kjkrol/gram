package mosaic

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

const (
	// the tolerances a road lies in full up to, the game's, with its own fine points up to
	// detailed, and plainly from
	fullUpTo = 1
	detailed = 0.25
	plainly  = 1.5
	// how far the ground between the game's cells may lie from the map's heights: a board
	// needs few cells, and the picture has its own points for the hills
	within = 4
	// the side of the plane's own buckets
	bucket = 10
)

// kindBits are the low bits of an origin the kind of what is laid takes
const kindBits = 5

// originOf is the plane's origin of the n-th thing laid, of a kind: the kind in its low bits
func originOf(n uint64, k Kind) plane.Origin {
	return plane.Origin(n+1)<<kindBits | plane.Origin(k)
}

func kindOf(tag uint64) Kind { return Kind(tag & (1<<kindBits - 1)) }

// shownAs is the kind of surface a point of the board is drawn as
func shownAs(k site.Kind) Kind {
	switch k {
	case site.Lane:
		return Carriageway
	case site.Pavement:
		return Pavement
	case site.Square, site.Pedestrian:
		return Square
	case site.Verge, site.Island:
		return Verge
	case site.Separator, site.Islet:
		return Separator
	case site.Bank, site.Building:
		return Roadside
	case site.Footway:
		return Footway
	case site.Green:
		return Green
	case site.Track:
		return Track
	case site.Crossing:
		return Crossing
	case site.Steps:
		return Steps
	case site.CarPark:
		return CarPark
	}
	return Middle
}

// laying is what a part of the ground is made of, worked out apart from the plane: the
// terrain's points, the masks over it and the board's points by kind
type laying struct {
	terrain []plane.Point
	steps   []step
	posts   []geom.Vec
}

// step is a mask over the terrain, or the points of a kind
type step struct {
	kind    Kind
	outline []geom.Vec
	points  []plane.Point
	mask    bool
}

// the rules run where a level carries no board of its own, which the tests of a level that
// does hold to running none
var (
	networkOf = func(l *mapfile.File, features []mapfile.Feature, banded bool) (*roads.Network,
		error) {
		t := roads.TableOf(l)
		t.Banded = banded
		return roads.NewNetwork(features, t)
	}
	layOf = site.Lay
)

// beside are the lines of the level's open streams and channels, whose beds the bake lays in
// the picture beside the board's roads; none of a map of no tiles
func (m Map) beside(width, height float32) [][]geom.Vec {
	if m.tiles == nil {
		return nil
	}
	all, err := m.tiles.Within(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)), 0)
	if err != nil {
		return nil
	}
	var out [][]geom.Vec
	for _, f := range all {
		if k := f.Kind(); (k == mapfile.Stream || k == mapfile.Channel) && !underground(f.Tags) &&
			len(f.Path) > 1 {
			out = append(out, f.Path)
		}
	}
	return out
}

// Lay is the board the map's roads are laid as over a ground width by height, a block at a
// time where the ground is wider than one (the board laid whole, but telling no Report): what
// a map maker keeps in the level's tiles, and the census lays where they keep none. A map of
// no roads has none.
func (m Map) Lay(width, height float32) *site.Board {
	if m.Roads == nil {
		return nil
	}
	if m.bands {
		return &site.Board{}
	}
	// the blocks ask the heights all over themselves at once: every tile is kept read while they
	// do, the few a level holds read again and again otherwise
	if m.tiles != nil {
		m.tiles.Hold(0)
		defer m.tiles.Hold(heldTiles)
	}
	cfg := m.laying(width, height)
	if width <= layBlock && height <= layBlock {
		return layOf(m.Roads, cfg)
	}
	return layBlocks(m.Roads, cfg, width, height)
}

// laying is what the rules lay the map's roads by over a ground width by height: its heights
// before its roads off the ground hold them, those roads, and the ground's own points of the
// game's
func (m Map) laying(width, height float32) site.Config {
	m = m.filled().held(m.Roads)
	ground, far := m.unheld()
	// the ground's own points of the game's, every rung of them as a part laid in full holds
	// them: the cells' pieces judged among the sparser alone were not the game's. Each square
	// is worked out once, the blocks round it asking it too.
	var mu sync.Mutex
	squares := map[geom.AABB]*reliefOf{}
	return site.Config{
		Ground: ground,
		Far:    far,
		Off:    m.off,
		Terrain: func(area geom.AABB) []plane.Point {
			mu.Lock()
			r, ok := squares[area]
			if !ok {
				r = &reliefOf{}
				squares[area] = r
			}
			mu.Unlock()
			r.once.Do(func() {
				for _, p := range plane.Relief(area, m.Apart, m.Seed, m.choosing(), m.Rungs) {
					if p.Keep >= within {
						p.Height = m.Ground(p.At)
						r.points = append(r.points, p)
					}
				}
			})
			return r.points
		},
		Area:   geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)),
		Beside: m.beside(width, height),
		Keep:   fullUpTo,
		Detail: detailed,
		Plain:  plainly,
	}
}

// reliefOf is a square's ground points of the game's, worked out once
type reliefOf struct {
	once   sync.Once
	points []plane.Point
}

// a ground wider than layBlock is laid a block of it at a time, with layReach round it laid
// too, the most a cell reaches past the block its least point lies in and what it meets
// there, metres: the memory of the rules is a block's, a few blocks laid at once
var (
	layBlock float32 = 2048
	layReach float32 = 512
)

// layBlocks lays a network's board over a ground width by height a block at a time, each laid
// with the ground round it and keeping what lies in it: a cell is told by its least point of
// the game's, and a point takes what the block holding its cell's least point made of it, that
// block having laid the cell with the ground round it
func layBlocks(n *roads.Network, cfg site.Config, width, height float32) *site.Board {
	cores, cols, rows := blockCores(width, height)
	// the blocks are laid on a few goroutines and taken a row at a time once the rows either
	// side are laid, each let go once the rows that ask it are taken
	workers := max(1, runtime.GOMAXPROCS(0)/2)
	m := newMerging(cores, layBlock, cols, rows)
	done := make([]chan struct{}, len(cores))
	for i := range done {
		done[i] = make(chan struct{})
	}
	slots := make(chan struct{}, workers+3*cols)
	var next atomic.Int64
	for range workers {
		go func() {
			for i := int(next.Add(1)) - 1; i < len(cores); i = int(next.Add(1)) - 1 {
				slots <- struct{}{}
				m.blocks[i].b = layOne(n, cfg, cores[i], width, height)
				close(done[i])
			}
		}()
	}
	for row := range rows + 1 {
		if row < rows {
			for i := row * cols; i < (row+1)*cols; i++ {
				<-done[i]
			}
		}
		if row == 0 {
			continue
		}
		for i := (row - 1) * cols; i < row*cols; i++ {
			m.take(i)
		}
		if row >= 2 {
			for i := (row - 2) * cols; i < (row-1)*cols; i++ {
				m.blocks[i] = block{}
				<-slots
			}
		}
	}
	return m.out
}

// blockCores are the blocks a ground width by height is laid by, cols by rows of them
func blockCores(width, height float32) (cores []geom.AABB, cols, rows int) {
	cols, rows = int(math.Ceil(float64(width/layBlock))), int(math.Ceil(float64(height/layBlock)))
	cores = make([]geom.AABB, cols*rows)
	for i := range cores {
		x, y := float32(i%cols)*layBlock, float32(i/cols)*layBlock
		cores[i] = geom.NewAABB(geom.NewVec(x, y),
			geom.NewVec(min(x+layBlock, width), min(y+layBlock, height)))
	}
	return cores, cols, rows
}

// layOne lays a block of a ground width by height with layReach round it
func layOne(n *roads.Network, cfg site.Config, core geom.AABB,
	width, height float32) *site.Board {
	cfg.Area = geom.NewAABB(
		geom.NewVec(max(core.TopLeft.X-layReach, 0), max(core.TopLeft.Y-layReach, 0)),
		geom.NewVec(min(core.BottomRight.X+layReach, width),
			min(core.BottomRight.Y+layReach, height)))
	return layOf(n, cfg)
}

// layRound lays the board of the blocks of a ground width by height that reach a box, each
// with the blocks round it, which hold the least points of the cells reaching into it: what of
// the board lies within the box grown by layReach is as the board laid whole has it, its cells
// numbered as they are met here.
func layRound(n *roads.Network, cfg site.Config, width, height float32,
	box geom.AABB) *site.Board {
	cores, cols, rows := blockCores(width, height)
	span := func(lo, hi float32, most int) (int, int) {
		return min(max(int((lo-2*layReach)/layBlock), 0), most-1),
			min(max(int((hi+2*layReach)/layBlock), 0), most-1)
	}
	c0, c1 := span(box.TopLeft.X, box.BottomRight.X, cols)
	r0, r1 := span(box.TopLeft.Y, box.BottomRight.Y, rows)
	var want []int
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			want = append(want, row*cols+col)
		}
	}
	m := newMerging(cores, layBlock, cols, rows)
	var all sync.WaitGroup
	var next atomic.Int64
	for range max(1, runtime.GOMAXPROCS(0)/2) {
		all.Go(func() {
			for k := int(next.Add(1)) - 1; k < len(want); k = int(next.Add(1)) - 1 {
				m.blocks[want[k]].b = layOne(n, cfg, cores[want[k]], width, height)
			}
		})
	}
	all.Wait()
	for _, i := range want {
		m.take(i)
	}
	return m.out
}

// merging is a board taken a block at a time: the cells by their least points, the cells of
// land no road's numbered by kind, the masks taken by their corners
type merging struct {
	out        *site.Board
	groups     map[geom.Vec]plane.Group
	numbers    map[site.Kind]int
	masks      map[string]bool
	cores      []geom.AABB
	side       float32
	cols, rows int
	blocks     []block
}

// block is a block's board as it is taken: each group's least point, the merged group it is,
// and its points by place
type block struct {
	b      *site.Board
	least  map[plane.Group]geom.Vec
	mapped map[plane.Group]plane.Group
	at     map[geom.Vec]int
}

// newMerging is a board to take blocks of a side into, cols by rows of them
func newMerging(cores []geom.AABB, side float32, cols, rows int) *merging {
	return &merging{out: &site.Board{}, groups: map[geom.Vec]plane.Group{},
		numbers: map[site.Kind]int{}, masks: map[string]bool{}, cores: cores, side: side,
		cols: cols, rows: rows, blocks: make([]block, len(cores))}
}

// blockAt is the block whose core holds a place
func (m *merging) blockAt(at geom.Vec) int {
	x := min(max(int(at.X/m.side), 0), m.cols-1)
	y := min(max(int(at.Y/m.side), 0), m.rows-1)
	return y*m.cols + x
}

// leastOf is a block's groups' least points of the game's, the view's for a group of none,
// worked out once: a cell's view's own points follow none of its pieces
func (m *merging) leastOf(i int) map[plane.Group]geom.Vec {
	bl := &m.blocks[i]
	if bl.least == nil {
		bl.least = map[plane.Group]geom.Vec{}
		bl.mapped = map[plane.Group]plane.Group{}
		drawn := map[plane.Group]geom.Vec{}
		for _, p := range bl.b.Points {
			if p.Group == 0 {
				continue
			}
			to := bl.least
			if p.Drawn {
				to = drawn
			}
			if l, ok := to[p.Group]; !ok || before(p.At, l) {
				to[p.Group] = p.At
			}
		}
		for g, at := range drawn {
			if _, ok := bl.least[g]; !ok {
				bl.least[g] = at
			}
		}
	}
	return bl.least
}

// group is the merged group a block's group is: the cell of the same least point
func (m *merging) group(i int, g plane.Group) plane.Group {
	if g == 0 {
		return 0
	}
	bl := &m.blocks[i]
	least := m.leastOf(i)
	if to, ok := bl.mapped[g]; ok {
		return to
	}
	to, ok := m.groups[least[g]]
	if !ok {
		c := bl.b.Cells[g-1]
		// a cell of land no road's is numbered among its kind's on the board
		if c.Stretch < 0 && c.Junction < 0 {
			c.Piece = m.numbers[c.Kind]
			m.numbers[c.Kind]++
		}
		m.out.Cells = append(m.out.Cells, c)
		m.out.Ways = append(m.out.Ways, nil)
		to = plane.Group(len(m.out.Cells))
		m.groups[least[g]] = to
	}
	// the line of the block holding the cell's least point, which laid it whole
	if m.blockAt(least[g]) == i && int(g) <= len(bl.b.Ways) {
		m.out.Ways[to-1] = bl.b.Ways[g-1]
	}
	bl.mapped[g] = to
	return to
}

// owned is a point as the block holding its cell's least point made it, where that block is
// another and laid it: the block laying the point saw its cell's ground near its own edge
func (m *merging) owned(i int, p site.Point) (site.Point, int) {
	if p.Group == 0 {
		return p, i
	}
	o := m.blockAt(m.leastOf(i)[p.Group])
	if o == i || m.blocks[o].b == nil {
		return p, i
	}
	bo := &m.blocks[o]
	if bo.at == nil {
		bo.at = make(map[geom.Vec]int, len(bo.b.Points))
		for k, q := range bo.b.Points {
			bo.at[q.At] = k
		}
	}
	k, ok := bo.at[p.At]
	if !ok || bo.b.Points[k].Group == 0 || bo.b.Points[k].Drawn != p.Drawn {
		return p, i
	}
	return bo.b.Points[k], o
}

// take takes what of a block's board lies in its core, the ground's far edges the last
// blocks' own
func (m *merging) take(i int) {
	b, core := m.blocks[i].b, m.cores[i]
	lastCol, lastRow := i%m.cols == m.cols-1, i/m.cols == m.rows-1
	own := func(at geom.Vec) bool {
		return at.X >= core.TopLeft.X && at.Y >= core.TopLeft.Y &&
			(at.X < core.BottomRight.X || lastCol) && (at.Y < core.BottomRight.Y || lastRow)
	}
	for _, p := range b.Points {
		if own(p.At) {
			q, o := m.owned(i, p)
			q.Group = m.group(o, q.Group)
			m.out.Points = append(m.out.Points, q)
		}
	}
	for _, p := range b.Plain {
		if own(p.At) {
			p.Group = m.group(i, p.Group)
			m.out.Plain = append(m.out.Plain, p)
		}
	}
	for _, mask := range b.Masks {
		if key := maskKey(mask); !m.masks[key] && reaches(mask, core) {
			m.masks[key] = true
			m.out.Masks = append(m.out.Masks, mask)
		}
	}
}

// before reports whether a place comes before another, by x and then y
func before(a, b geom.Vec) bool { return a.X < b.X || a.X == b.X && a.Y < b.Y }

// maskKey is an outline's corners as they are, a mask's name among the blocks laying it
func maskKey(outline []geom.Vec) string {
	key := make([]byte, 0, 8*len(outline))
	for _, v := range outline {
		key = binary.LittleEndian.AppendUint32(key, math.Float32bits(v.X))
		key = binary.LittleEndian.AppendUint32(key, math.Float32bits(v.Y))
	}
	return string(key)
}

// layBoard lays the map's roads as the board, once, and gives each part the board's points that
// lie in it and the masks that reach it: a cell may lie in several parts. A board the level's
// tiles carry is read a part at a time instead.
func (g *ground) layBoard() {
	if b := g.m.Lay(g.width, g.height); b != nil {
		g.over(b)
	}
}

// over has the ground lay a board held in memory, whatever the level's tiles carry: each part
// is given the board's points that lie in it and the masks that reach it
func (g *ground) over(b *site.Board) {
	g.board = b
	for i := range g.parts {
		g.parts[i].points, g.parts[i].plain, g.parts[i].masks = nil, nil, nil
	}
	for i, p := range b.Points {
		at := &g.parts[g.partAt(p.At)]
		at.points = append(at.points, i)
	}
	for i, p := range b.Plain {
		at := &g.parts[g.partAt(p.At)]
		at.plain = append(at.plain, i)
	}
	for i, outline := range b.Masks {
		lo, hi := outline[0], outline[0]
		for _, v := range outline {
			lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
			hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
		}
		// the parts the outline's box overlaps, and those it may touch along an edge
		c0, c1 := max(int(lo.X/g.tile)-1, 0), min(int(hi.X/g.tile)+1, g.pcols-1)
		r0, r1 := max(int(lo.Y/g.tile)-1, 0), min(int(hi.Y/g.tile)+1, g.prows-1)
		for row := r0; row <= r1; row++ {
			for col := c0; col <= c1; col++ {
				if k := row*g.pcols + col; reaches(outline, g.parts[k].box) {
					g.parts[k].masks = append(g.parts[k].masks, i)
				}
			}
		}
	}
}

// reaches reports whether an outline's box and another box overlap, their edges counted
func reaches(outline []geom.Vec, b geom.AABB) bool {
	lo, hi := outline[0], outline[0]
	for _, v := range outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return lo.X <= b.BottomRight.X && hi.X >= b.TopLeft.X && lo.Y <= b.BottomRight.Y &&
		hi.Y >= b.TopLeft.Y
}

// partBoard is what of the board a part holds: its points in full, its roads told plainly and
// the masks reaching it, in the board's order
type partBoard struct {
	points, plain []site.Point
	masks         [][]geom.Vec
}

// boardOf is what of the board a part holds, read from the level's tiles where they carry it
func (g *ground) boardOf(i int) partBoard {
	p := &g.parts[i]
	var out partBoard
	if g.board != nil || g.m.level == nil {
		if g.board == nil {
			return out
		}
		for _, k := range p.points {
			out.points = append(out.points, g.board.Points[k])
		}
		for _, k := range p.plain {
			out.plain = append(out.plain, g.board.Plain[k])
		}
		for _, k := range p.masks {
			out.masks = append(out.masks, g.board.Masks[k])
		}
		return out
	}
	kept, err := g.m.level.BoardWithin(p.box, site.Rules)
	if err != nil {
		// a tile failing to read is a level damaged on the disk, as its heights failing are
		panic(fmt.Sprintf("mosaic: %v", err))
	}
	for _, bp := range kept.Points {
		if g.partAt(bp.At) == i {
			out.points = append(out.points, pointOf(bp))
		}
	}
	for _, bp := range kept.Plain {
		if g.partAt(bp.At) == i {
			out.plain = append(out.plain, pointOf(bp))
		}
	}
	for _, outline := range kept.Masks {
		if reaches(outline, p.box) {
			out.masks = append(out.masks, outline)
		}
	}
	return out
}

// pointOf is a point of the board as a level's tiles keep it
func pointOf(p mapfile.BoardPoint) site.Point {
	return site.Point{Point: plane.Point{At: p.At, Height: p.Height, Keep: p.Keep, From: p.From,
		Drawn: p.Drawn, Step: p.Step, Group: plane.Group(p.Group)}, Kind: site.Kind(p.Kind)}
}

// stepsOf are the steps that lay what of the board a part holds: the masks, then the board's
// points and the roads told plainly
func stepsOf(b partBoard) []step {
	var steps []step
	for _, outline := range b.masks {
		steps = append(steps, step{outline: outline, mask: true})
	}
	var by [Kinds][]plane.Point
	for _, pt := range b.points {
		by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
	}
	for _, pt := range b.plain {
		by[shownAs(pt.Kind)] = append(by[shownAs(pt.Kind)], pt.Point)
	}
	for k, pts := range by {
		if len(pts) > 0 {
			steps = append(steps, step{kind: Kind(k), points: pts})
		}
	}
	return steps
}
