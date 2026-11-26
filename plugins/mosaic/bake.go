package mosaic

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/render"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// The kinds of a cell of the game's a level keeps past the board's (mosaic/site's): the
// ground's own, and the sea's, the ground's own lying at zero or under at its anchor and every
// corner.
const (
	GroundCell = uint8(site.Kinds)
	SeaCell    = GroundCell + 1
)

// Baking is how a level's ground is baked into its tiles.
type Baking struct {
	// Tolerances is how far, in world units, the ground drawn at each level may lie from the
	// map's; all zero, DefaultTolerances. The standard scale is drawn alike at both its rungs,
	// at the coarser's: the board's points stand at it whole.
	Tolerances [lod.Levels]float32
	// Sector is the side of the world's sectors the ground is drawn by, world units; zero, half
	// the level's tile.
	Sector float32
	// Takes is the shade each kind of surface takes, as a Look's.
	Takes [Kinds]render.Taking
	// Far is how near the points of the ground told from afar stand at the least, world units:
	// a triangle of it about a pixel where the cameras frame the whole level at their farthest;
	// zero, twice as far apart as the relief's sparsest points.
	Far float32
	// Afar says whether a road of a highway lies over the ground told from afar, a ribbon far
	// narrower than its triangles; nil, none.
	Afar func(highway string) bool
}

// MainRoad reports whether a highway is a main road's: a motorway, a trunk road, a primary,
// secondary or tertiary one, or a link of one.
func MainRoad(highway string) bool {
	switch strings.TrimSuffix(highway, "_link") {
	case "motorway", "trunk", "primary", "secondary", "tertiary":
		return true
	}
	return false
}

func (b Baking) filled(m Map) Baking {
	if b.Tolerances == ([lod.Levels]float32{}) {
		b.Tolerances = DefaultTolerances
	}
	if b.Sector == 0 {
		b.Sector = m.Tile / 2
	}
	if b.Far == 0 {
		b.Far = m.Apart * float32(int(1)<<m.Rungs)
	}
	return b
}

// the meshes a tile of the finest tier keeps for each sector, the levels each is drawn at, the
// coarser first: a plane once shown finer keeps some of its corners' heights and shapes of
// then, and draws a coarser level otherwise than shown it fresh
var bakedLevels = [][2]lod.Level{{lod.L4, lod.L4}, {lod.L2, lod.L3}}

const (
	// how far past its square a mesh's triangles reach: the band two squares drawn at levels
	// apart overlap in, the depth deciding, metres
	meshBand float32 = 16
	// how far round a window's core its ground is shown at a level's tolerance, metres: the
	// view's cells there reach no farther in
	viewMargin float32 = 256
	// how far off an edge or a corner the ground is read on a side of it: a float32 holds a
	// place to 4 mm at an island's 48 km
	nudge = 0.02
)

// a level is baked a window of its parts at a time, the windows of a row on one worker, a few
// rows at once: a core of bakeSide laid with bakeReach round it, as the census lays its own
var (
	bakeSide    float32 = 2048
	bakeReach   float32 = 512
	bakeWorkers         = max(1, runtime.GOMAXPROCS(0)/2)
)

// Bake lays the ground of a level in tiles whose tiles carry its board (Load), width by height
// world units, in full a window at a time on every processor, and keeps in the level's folder
// dir, its manifest name, what a game draws and plays it by, worked out once: in each tile of
// its finest tier the cells of the game's whose anchors lie in it and the ground's meshes a
// sector and level at a time, the standard scale's only where they draw some of the board; in
// each tile of its overview the ground told from afar (board/mapfile's README). n is the
// network the board is of.
func Bake(m Map, n *roads.Network, width, height float32, dir, name string, b Baking) error {
	if m.level == nil {
		return errors.New("mosaic: a level is baked once its tiles carry its board")
	}
	m = m.filled()
	b = b.filled(m)
	// the windows ask the heights all over the level at once
	m.level.Hold(0)
	defer m.level.Hold(heldTiles)
	k, err := newBaking(m, n, width, height, b)
	if err != nil {
		return err
	}
	if err := k.windows(dir); err != nil {
		return err
	}
	if err := k.keepCells(dir); err != nil {
		return err
	}
	k.board = nil
	if err := k.afar(dir); err != nil {
		return err
	}
	tolerances := map[string]float32{}
	for _, lv := range bakedLevels {
		for l := lv[0]; l <= lv[1]; l++ {
			tolerances[fmt.Sprintf("L%d", l)] = b.Tolerances[lv[1]]
		}
	}
	tolerances[fmt.Sprintf("L%d", lod.L5)] = b.Tolerances[lod.L5]
	return mapfile.KeepGrounded(dir, name, tolerances)
}

// baking is a level being baked: its board, its cells of the game's as the windows find them
type baking struct {
	m             Map
	n             *roads.Network
	b             Baking
	width, height float32
	board         *site.Board
	tiles         *mapfile.File
	step          float32
	// the least of each board's group's points of the game's, the box round them, and whether
	// it has any; and in each tile the least of each group's points lying there
	least []geom.Vec
	box   []geom.AABB
	has   []bool
	in    map[int][]plane.Point
	// the windows: side parts a side, laid reach parts round, farther where a cell reaches
	side, reach, cols, rows int
	pcols, prows            int
	wider                   map[int][4]int
	mu                      sync.Mutex
	cells                   map[int][]baked
	err                     error
}

// baked is a cell of the game's as a window finds it, the board's group it is, 0 none, and its
// neighbours, the board's told by their groups and the ground's own by their anchors
type baked struct {
	cell  mapfile.Cell
	group plane.Group
	near  []told
}

// told is a cell as another window may tell it: the board's group it is, 0 none, or else its
// anchor
type told struct {
	group  plane.Group
	anchor geom.Vec
}

func newBaking(m Map, n *roads.Network, width, height float32, b Baking) (*baking, error) {
	kept, err := m.level.BoardWithin(geom.NewAABB(geom.NewVec(0, 0),
		geom.NewVec(width, height)), site.Rules)
	if err != nil {
		return nil, err
	}
	board, err := boardRead(kept)
	if err != nil {
		return nil, err
	}
	k := &baking{m: m, n: n, b: b, width: width, height: height, board: board,
		tiles: m.level, least: make([]geom.Vec, len(board.Cells)),
		box: make([]geom.AABB, len(board.Cells)), has: make([]bool, len(board.Cells)),
		cells: map[int][]baked{}, wider: map[int][4]int{}}
	if k.step = m.level.HeightStep(); k.step <= 0 {
		k.step = 0.05
	}
	t := m.Tile
	k.pcols, k.prows = int(math.Ceil(float64(width/t))), int(math.Ceil(float64(height/t)))
	k.side = max(1, int(bakeSide/t))
	k.reach = int(math.Ceil(float64(bakeReach / t)))
	k.cols, k.rows = (k.pcols+k.side-1)/k.side, (k.prows+k.side-1)/k.side
	least, has := k.least, k.has
	type held struct {
		tile  int
		group plane.Group
	}
	firstIn := map[held]geom.Vec{}
	for _, p := range board.Points {
		if p.Group == 0 || p.Drawn {
			continue
		}
		h := held{k.tileOf(p.At), p.Group}
		if at, ok := firstIn[h]; !ok || before(p.At, at) {
			firstIn[h] = p.At
		}
		gi := int(p.Group) - 1
		if !has[gi] {
			has[gi], least[gi], k.box[gi] = true, p.At, geom.NewAABB(p.At, p.At)
		}
		if before(p.At, least[gi]) {
			least[gi] = p.At
		}
		bx := &k.box[gi]
		bx.TopLeft = geom.NewVec(min(bx.TopLeft.X, p.At.X), min(bx.TopLeft.Y, p.At.Y))
		bx.BottomRight = geom.NewVec(max(bx.BottomRight.X, p.At.X), max(bx.BottomRight.Y, p.At.Y))
	}
	k.in = map[int][]plane.Point{}
	for h, at := range firstIn {
		k.in[h.tile] = append(k.in[h.tile], plane.Point{At: at, Group: h.group})
	}
	for gi := range board.Cells {
		if !has[gi] {
			continue
		}
		wx, wy := k.windowOf(least[gi])
		bx := k.box[gi]
		need := [4]int{
			max(int((bx.TopLeft.X-cellRound)/t), 0), max(int((bx.TopLeft.Y-cellRound)/t), 0),
			min(int(math.Ceil(float64((bx.BottomRight.X+cellRound)/t))), k.pcols),
			min(int(math.Ceil(float64((bx.BottomRight.Y+cellRound)/t))), k.prows),
		}
		if f, ok := k.wider[wy*k.cols+wx]; ok {
			need = [4]int{min(f[0], need[0]), min(f[1], need[1]), max(f[2], need[2]),
				max(f[3], need[3])}
		}
		k.wider[wy*k.cols+wx] = need
	}
	return k, nil
}

func (k *baking) windowOf(at geom.Vec) (int, int) {
	t := k.m.Tile
	x := min(max(int(at.X/t), 0), k.pcols-1)
	y := min(max(int(at.Y/t), 0), k.prows-1)
	return x / k.side, y / k.side
}

// windows bakes every window, the rows shared among the workers, each window's tiles' ground
// kept as it is done
func (k *baking) windows(dir string) error {
	var all sync.WaitGroup
	rows := make(chan int, k.rows)
	for row := range k.rows {
		rows <- row
	}
	close(rows)
	for range min(bakeWorkers, k.rows) {
		all.Go(func() {
			g := newGround(k.m, k.width, k.height, Config{Tolerances: k.b.Tolerances}.filled())
			for wy := range rows {
				for wx := range k.cols {
					if err := k.window(g, wx, wy, dir); err != nil {
						k.mu.Lock()
						k.err = cmp.Or(k.err, err)
						k.mu.Unlock()
						return
					}
				}
			}
		})
	}
	all.Wait()
	return k.err
}

// window lays a window's core in full with its reach on a plane of its own, finds the cells of
// the game's anchored in its core and draws its sectors at each level baked
func (k *baking) window(g *ground, wx, wy int, dir string) error {
	g.fresh()
	lo := [2]int{max(wx*k.side-k.reach, 0), max(wy*k.side-k.reach, 0)}
	hi := [2]int{min((wx+1)*k.side+k.reach, k.pcols), min((wy+1)*k.side+k.reach, k.prows)}
	if f, ok := k.wider[wy*k.cols+wx]; ok {
		lo = [2]int{min(lo[0], f[0]), min(lo[1], f[1])}
		hi = [2]int{max(hi[0], f[2]), max(hi[1], f[3])}
	}
	for i := range g.parts {
		x, y := i%g.pcols, i/g.pcols
		g.parts[i].want = bare
		if x >= lo[0] && x < hi[0] && y >= lo[1] && y < hi[1] {
			g.parts[i].want = full
		}
	}
	g.order(true)
	g.turn(math.MaxInt)
	updated(g.plane)
	t := k.m.Tile
	core := clip(geom.NewAABB(
		geom.NewVec(float32(wx*k.side)*t, float32(wy*k.side)*t),
		geom.NewVec(float32((wx+1)*k.side)*t, float32((wy+1)*k.side)*t)),
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height)))
	laid := clip(geom.NewAABB(geom.NewVec(float32(lo[0])*t, float32(lo[1])*t),
		geom.NewVec(float32(hi[0])*t, float32(hi[1])*t)),
		geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height)))
	view := clip(grown(core, viewMargin), laid)
	c0, r0 := int(core.TopLeft.X/t), int(core.TopLeft.Y/t)
	c1 := int(math.Ceil(float64(core.BottomRight.X/t))) - 1
	r1 := int(math.Ceil(float64(core.BottomRight.Y/t))) - 1
	grounds := map[[2]int]*mapfile.Ground{}
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			grounds[[2]int{col, row}] = &mapfile.Ground{
				Origin: geom.NewVec(float32(col)*t, float32(row)*t), Step: k.step}
		}
	}
	var cells []baked
	var err error
	for _, lv := range bakedLevels {
		g.plane.Show(view, k.b.Tolerances[lv[1]])
		updated(g.plane)
		if lv[0] == lod.L2 {
			if cells, err = k.cellsOf(g.plane, core, k.anchored(g.plane, lo, hi)); err != nil {
				return err
			}
		}
		meshes, err := k.meshes(g.plane.Surface(view, nil), core, lv)
		if err != nil {
			return err
		}
		for _, ms := range meshes {
			tile := grounds[[2]int{int(ms.Square.TopLeft.X / t), int(ms.Square.TopLeft.Y / t)}]
			tile.Meshes = append(tile.Meshes, ms)
		}
	}
	for at, tile := range grounds {
		lean(tile)
		slices.SortFunc(tile.Meshes, func(a, b mapfile.GroundMesh) int {
			return cmp.Or(cmp.Compare(a.Square.TopLeft.Y, b.Square.TopLeft.Y),
				cmp.Compare(a.Square.TopLeft.X, b.Square.TopLeft.X),
				cmp.Compare(a.Finest, b.Finest))
		})
		if err := mapfile.KeepGround(dir, 0, at[0], at[1], tile); err != nil {
			return err
		}
	}
	k.mu.Lock()
	for _, c := range cells {
		tile := k.tileOf(c.cell.Anchor)
		k.cells[tile] = append(k.cells[tile], c)
	}
	k.mu.Unlock()
	return nil
}

// lean lets a tile keep a sector's mesh of the standard scale only where it draws some of the
// board: elsewhere the sector's mesh of the strategic scale serves every level
func lean(g *mapfile.Ground) {
	coarse := map[geom.AABB]bool{}
	kept := g.Meshes[:0]
	for i := range g.Meshes {
		ms := &g.Meshes[i]
		if lod.Level(ms.Finest) < lod.L4 && !drawsBoard(g, ms) {
			coarse[ms.Square] = true
			continue
		}
		kept = append(kept, *ms)
	}
	for i := range kept {
		if coarse[kept[i].Square] && lod.Level(kept[i].Finest) == lod.L4 {
			kept[i].Finest = uint8(lod.L2)
		}
	}
	g.Meshes = kept
}

// drawsBoard reports whether a mesh draws any of the board: a surface of a kind but the
// ground's own
func drawsBoard(g *mapfile.Ground, ms *mapfile.GroundMesh) bool {
	for v := range len(ms.Vertices) / mapfile.VertexWords {
		if Kind(g.Vertex(ms, v).Kind) != Ground {
			return true
		}
	}
	return false
}

// fresh has the ground laid anew on an empty plane, every part bare
func (g *ground) fresh() {
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(g.width, g.height))
	g.plane = plane.New(edge, bucket, fullUpTo)
	g.plane.Show(edge, float32(math.Inf(1)))
	for i := range g.parts {
		p := &g.parts[i]
		p.state, p.want, p.building, p.origins = bare, bare, bare, nil
	}
	g.full, g.ready, g.applying = 0, nil, nil
}

func updated(p *plane.Plane) {
	for p.Pending() {
		p.Update(math.MaxInt)
	}
}

func (k *baking) tileOf(at geom.Vec) int {
	t := k.m.Tile
	x := min(max(int(at.X/t), 0), k.pcols-1)
	y := min(max(int(at.Y/t), 0), k.prows-1)
	return y*k.pcols + x
}

// sectors are the world's sectors of a core: their squares, cut where the world ends
func (k *baking) sectors(core geom.AABB) []geom.AABB {
	s := k.b.Sector
	var out []geom.AABB
	for y := core.TopLeft.Y; y < core.BottomRight.Y; y += s {
		for x := core.TopLeft.X; x < core.BottomRight.X; x += s {
			out = append(out, geom.NewAABB(geom.NewVec(x, y),
				geom.NewVec(min(x+s, k.width), min(y+s, k.height))))
		}
	}
	return out
}

// meshes are a surface's triangles touching each sector of a core grown by the band, as the
// level's tiles keep them, drawn at the levels lv
func (k *baking) meshes(s lib.Mesh, core geom.AABB, lv [2]lod.Level) ([]mapfile.GroundMesh,
	error) {
	squares := k.sectors(core)
	return meshesOver(s, squares, func(sq geom.AABB) geom.Vec {
		t := k.m.Tile
		return geom.NewVec(float32(int(sq.TopLeft.X/t))*t, float32(int(sq.TopLeft.Y/t))*t)
	}, k.step, k.b.Takes, lv)
}

// meshesOver lays a surface's triangles out a square at a time, each square's those touching
// it grown by the band, told from its tile's origin in steps of step: none where a vertex is
// too far off to tell
func meshesOver(s lib.Mesh, squares []geom.AABB, origin func(geom.AABB) geom.Vec, step float32,
	takes [Kinds]render.Taking, lv [2]lod.Level) ([]mapfile.GroundMesh, error) {
	grownSq := make([]geom.AABB, len(squares))
	for i, sq := range squares {
		grownSq[i] = grown(sq, meshBand)
	}
	by := make([][]int, len(squares))
	for t := range s.Triangles() {
		p := s.Positions[9*t : 9*t+9]
		a, b, c := geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]), geom.NewVec(p[6], p[7])
		for i, sq := range grownSq {
			if touches(a, b, c, sq) {
				by[i] = append(by[i], t)
			}
		}
	}
	out := make([]mapfile.GroundMesh, 0, len(squares))
	for i, sq := range squares {
		ms := mapfile.GroundMesh{Square: sq, Finest: uint8(lv[0]), Coarsest: uint8(lv[1])}
		if len(by[i]) == 0 {
			out = append(out, ms)
			continue
		}
		low := float32(math.Inf(1))
		for _, t := range by[i] {
			low = min(low, s.Positions[9*t+2], s.Positions[9*t+5], s.Positions[9*t+8])
		}
		ms.Base = mapfile.StepOf(low, step)
		at := origin(sq)
		index := map[[mapfile.VertexWords]uint32]uint32{}
		for _, t := range by[i] {
			k := kindOf(s.Tags[t])
			for v := range 3 {
				p, nv := s.Positions[9*t+3*v:], s.Normals[9*t+3*v:]
				w, ok := mapfile.PackVertex(mapfile.GroundVertex{
					At: geom.NewVec(p[0], p[1]), Height: p[2],
					Up: [3]float32{nv[0], nv[1], nv[2]}, Kind: uint8(k), Takes: uint8(takes[k]),
				}, at, ms.Base, step)
				if !ok {
					return nil, fmt.Errorf("mosaic: a vertex at %v, %g high, too far off the "+
						"square %v to keep", geom.NewVec(p[0], p[1]), p[2], sq)
				}
				n, ok := index[w]
				if !ok {
					n = uint32(len(ms.Vertices) / mapfile.VertexWords)
					index[w] = n
					ms.Vertices = append(ms.Vertices, w[:]...)
				}
				ms.Indices = append(ms.Indices, n)
			}
		}
		out = append(out, ms)
	}
	return out, nil
}

// touches reports whether a triangle and a box overlap, edges and corners counted: no axis of
// the box's nor any of the triangle's edges' sets them apart
func touches(a, b, c geom.Vec, box geom.AABB) bool {
	if max(a.X, b.X, c.X) < box.TopLeft.X || min(a.X, b.X, c.X) > box.BottomRight.X ||
		max(a.Y, b.Y, c.Y) < box.TopLeft.Y || min(a.Y, b.Y, c.Y) > box.BottomRight.Y {
		return false
	}
	corners := [4][2]float64{
		{float64(box.TopLeft.X), float64(box.TopLeft.Y)},
		{float64(box.BottomRight.X), float64(box.TopLeft.Y)},
		{float64(box.BottomRight.X), float64(box.BottomRight.Y)},
		{float64(box.TopLeft.X), float64(box.BottomRight.Y)},
	}
	tri := [3][2]float64{
		{float64(a.X), float64(a.Y)}, {float64(b.X), float64(b.Y)}, {float64(c.X), float64(c.Y)},
	}
	for e := range 3 {
		p, q := tri[e], tri[(e+1)%3]
		nx, ny := q[1]-p[1], p[0]-q[0]
		if nx == 0 && ny == 0 {
			continue
		}
		tlo, thi := math.Inf(1), math.Inf(-1)
		for _, v := range tri {
			d := nx*v[0] + ny*v[1]
			tlo, thi = min(tlo, d), max(thi, d)
		}
		blo, bhi := math.Inf(1), math.Inf(-1)
		for _, v := range corners {
			d := nx*v[0] + ny*v[1]
			blo, bhi = min(blo, d), max(bhi, d)
		}
		if thi < blo || bhi < tlo {
			return false
		}
	}
	return true
}

// anchored are the board's groups by their cells on a plane, of every group with a point of
// the game's in the tiles laid, lo to hi: a cell reaching past them is told by what of it lies
// within, its least point maybe not
func (k *baking) anchored(p *plane.Plane, lo, hi [2]int) map[uid.UID64]plane.Group {
	out := map[uid.UID64]plane.Group{}
	for row := lo[1]; row < hi[1]; row++ {
		for col := lo[0]; col < hi[0]; col++ {
			for _, pt := range k.in[row*k.pcols+col] {
				if id, ok := p.CellAt(pt.At); ok {
					out[id] = pt.Group
				}
			}
		}
	}
	return out
}

// cellsOf are the cells of the game's whose anchors lie in a core, the board's told by their
// groups (anchored), the ground read where the plane is drawn at the standard scale
func (k *baking) cellsOf(p *plane.Plane, core geom.AABB,
	groups map[uid.UID64]plane.Group) ([]baked, error) {
	var out []baked
	var rings [][]geom.Vec
	var near []uid.UID64
	var err error
	p.Each(func(id uid.UID64) {
		_, at, _ := p.Outline(id)
		if err != nil || !inSquare(at, core) && !k.lastEdge(at, core) {
			return
		}
		c := mapfile.Cell{Stretch: -1, Strip: -1, Junction: -1, Piece: -1, Anchor: at,
			Kind: GroundCell}
		gr := groups[id]
		if gr > 0 {
			bc := k.board.Cells[gr-1]
			c.Kind, c.Stretch, c.Strip = uint8(bc.Kind), int32(bc.Stretch), int32(bc.Strip)
			c.Junction, c.Piece = int32(bc.Junction), int32(bc.Piece)
		}
		c.Height, _ = p.HeightAt(at)
		rings = p.Rings(id, rings[:0])
		sign := 1.0
		largest := 0.0
		for _, r := range rings {
			if a := area2(r); math.Abs(a) > math.Abs(largest) {
				largest = a
			}
		}
		if largest < 0 {
			sign = -1
		}
		lo, hi := at, at
		sea := c.Kind == GroundCell && c.Height <= 0
		for _, r := range rings {
			ring := make([]mapfile.Corner, len(r))
			for j, u := range r {
				prev, next := r[(j+len(r)-1)%len(r)], r[(j+1)%len(r)]
				in := inward(prev, u, sign).add(inward(u, next, sign))
				h, _ := p.HeightAt(in.from(u, nudge))
				ring[j] = mapfile.Corner{At: u, Height: h}
				sea = sea && h <= 0
				lo = geom.NewVec(min(lo.X, u.X), min(lo.Y, u.Y))
				hi = geom.NewVec(max(hi.X, u.X), max(hi.Y, u.Y))
			}
			c.Rings = append(c.Rings, ring)
		}
		if sea {
			c.Kind = SeaCell
		}
		c.Box = geom.NewAABB(lo, hi)
		near = p.Neighbours(id, near[:0])
		var anchors []told
		portals := k.portals(p, id, rings, sign)
		for _, nid := range near {
			_, nat, no := p.Outline(nid)
			ng := groups[nid]
			if ng == 0 && kindOf(uint64(no)) != Ground {
				err = fmt.Errorf("mosaic: a cell beside the cell at %v reaches past the ground "+
					"laid round it", at)
				return
			}
			nb := mapfile.Neighbour{}
			if run, ok := portals[nid]; ok {
				nb.Portal, nb.Kerb = run.ends, run.kerb
			} else {
				// sharing a corner alone: the portal is the corner nearest the neighbour
				nb.Portal[0] = nearestCorner(rings, nat)
				nb.Portal[1] = nb.Portal[0]
			}
			c.Neighbours = append(c.Neighbours, nb)
			anchors = append(anchors, told{group: ng, anchor: nat})
		}
		out = append(out, baked{cell: c, group: gr, near: anchors})
	})
	return out, err
}

// lastEdge reports whether a place lies on the world's far edge and the core reaches it: the
// last tiles hold what lies on their outer edges
func (k *baking) lastEdge(at geom.Vec, core geom.AABB) bool {
	return (at.X == k.width && core.BottomRight.X == k.width || at.X >= core.TopLeft.X &&
		at.X < core.BottomRight.X) && (at.Y == k.height && core.BottomRight.Y == k.height ||
		at.Y >= core.TopLeft.Y && at.Y < core.BottomRight.Y)
}

// way is a direction in the plane, worked out in float64
type way struct{ x, y float64 }

func (w way) add(o way) way { return way{w.x + o.x, w.y + o.y} }

// from is the place a distance from u along the way
func (w way) from(u geom.Vec, d float64) geom.Vec {
	l := math.Hypot(w.x, w.y)
	if l == 0 {
		return u
	}
	return geom.NewVec(float32(float64(u.X)+w.x/l*d), float32(float64(u.Y)+w.y/l*d))
}

// inward is the way into a cell off its edge from u to v, sign the side its pieces lie on
func inward(u, v geom.Vec, sign float64) way {
	dx, dy := float64(v.X-u.X), float64(v.Y-u.Y)
	l := math.Hypot(dx, dy)
	if l == 0 {
		return way{}
	}
	return way{-dy / l * sign, dx / l * sign}
}

// portal is the longest run of a cell's edge with a neighbour across, and how much higher the
// ground lies on the neighbour's side amid it
type portal struct {
	ends   [2]geom.Vec
	length float64
	kerb   float32
}

// portals are a cell's longest runs of edge by the neighbour across each, found a little past
// the middle of each edge
func (k *baking) portals(p *plane.Plane, id uid.UID64, rings [][]geom.Vec,
	sign float64) map[uid.UID64]portal {
	out := map[uid.UID64]portal{}
	for _, r := range rings {
		n := len(r)
		across := make([]uid.UID64, n)
		for j := range n {
			u, v := r[j], r[(j+1)%n]
			mid := geom.NewVec((u.X+v.X)/2, (u.Y+v.Y)/2)
			in := inward(u, v, sign)
			if l := math.Hypot(float64(v.X-u.X), float64(v.Y-u.Y)); l < 2*nudge {
				continue
			}
			if c, ok := p.CellAt(way{-in.x, -in.y}.from(mid, nudge)); ok && c != id {
				across[j] = c
			}
		}
		// runs from an edge whose one before has another across, round the ring
		start := -1
		for j := range n {
			if across[j] != across[(j+n-1)%n] {
				start = j
				break
			}
		}
		if start < 0 {
			start = 0
		}
		for j := 0; j < n; {
			first := (start + j) % n
			c := across[first]
			length := 0.0
			e := j
			for e < n && across[(start+e)%n] == c {
				u, v := r[(start+e)%n], r[(start+e+1)%n]
				length += math.Hypot(float64(v.X-u.X), float64(v.Y-u.Y))
				e++
			}
			if c != 0 && length > out[c].length {
				// the middle of the run, along it
				half, at := length/2, 0.0
				var mid geom.Vec
				var in way
				for q := j; q < e; q++ {
					u, v := r[(start+q)%n], r[(start+q+1)%n]
					l := math.Hypot(float64(v.X-u.X), float64(v.Y-u.Y))
					if at+l >= half || q == e-1 {
						f := float32(0.5)
						if l > 0 {
							f = float32(min(max((half-at)/l, 0), 1))
						}
						mid = geom.NewVec(u.X+(v.X-u.X)*f, u.Y+(v.Y-u.Y)*f)
						in = inward(u, v, sign)
						break
					}
					at += l
				}
				hIn, _ := p.HeightAt(in.from(mid, nudge))
				hOut, _ := p.HeightAt(way{-in.x, -in.y}.from(mid, nudge))
				out[c] = portal{ends: [2]geom.Vec{r[first], r[(start+e)%n]}, length: length,
					kerb: hOut - hIn}
			}
			j = e
		}
	}
	return out
}

func nearestCorner(rings [][]geom.Vec, to geom.Vec) geom.Vec {
	best, d := rings[0][0], float32(math.Inf(1))
	for _, r := range rings {
		for _, u := range r {
			if e := u.Sub(to); e.X*e.X+e.Y*e.Y < d {
				best, d = u, e.X*e.X+e.Y*e.Y
			}
		}
	}
	return best
}

// keepCells numbers the cells found, the board's by their groups and the ground's own after
// them tile by tile, each tile's by its anchors, and keeps each tile's in it
func (k *baking) keepCells(dir string) error {
	ids := map[geom.Vec]uint32{}
	numbers := make([]uint32, len(k.has))
	groups := 0
	for gi, has := range k.has {
		if has {
			numbers[gi] = uint32(groups)
			groups++
		}
	}
	next := uint32(groups)
	found := 0
	tiles := make([]int, 0, len(k.cells))
	for t := range k.cells {
		tiles = append(tiles, t)
	}
	slices.Sort(tiles)
	for _, t := range tiles {
		cs := k.cells[t]
		slices.SortFunc(cs, func(a, b baked) int { return least(a.cell.Anchor, b.cell.Anchor) })
		for i := range cs {
			c := &cs[i].cell
			if gr := cs[i].group; gr > 0 {
				c.ID = numbers[gr-1]
				found++
			} else {
				c.ID = next
				next++
			}
			if _, ok := ids[c.Anchor]; ok {
				return fmt.Errorf("mosaic: two cells of the game's anchored at %v", c.Anchor)
			}
			ids[c.Anchor] = c.ID
		}
	}
	if found != groups {
		return fmt.Errorf("mosaic: %d of the board's %d cells of the game's found", found,
			groups)
	}
	for _, t := range tiles {
		cs := k.cells[t]
		out := make([]mapfile.Cell, len(cs))
		for i, b := range cs {
			out[i] = b.cell
			out[i].Neighbours = slices.Clone(b.cell.Neighbours)
			for j, n := range b.near {
				id, ok := ids[n.anchor]
				if n.group > 0 {
					id, ok = numbers[n.group-1], k.has[n.group-1]
				}
				if !ok {
					return fmt.Errorf("mosaic: a neighbour of the cell at %v anchored at %v, "+
						"which no window found", b.cell.Anchor, n.anchor)
				}
				out[i].Neighbours[j].ID = id
			}
		}
		slices.SortFunc(out, func(a, b mapfile.Cell) int { return cmp.Compare(a.ID, b.ID) })
		if err := mapfile.KeepCells(dir, t%k.pcols, t/k.pcols, site.Rules, out); err != nil {
			return err
		}
	}
	return nil
}

// afar bakes the ground told from afar into the overview's tiles: the relief's points of the
// rung no nearer than Baking.Far, standing only where the heights need them at L5's tolerance,
// and of the rung over it, with the map's heights at the points and the roads Baking.Afar keeps
// over them, a mesh a tile
func (k *baking) afar(dir string) error {
	if !k.tiles.Tier(mapfile.Overview) {
		return nil
	}
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height))
	from := 0
	for k.m.Apart*float32(int(1)<<from) < k.b.Far {
		from++
	}
	// the plane's buckets as wide as its points stand apart: a cell is looked for so many
	// buckets round its point at the most, and one of the sea's cut short there
	fp := plane.New(world, k.m.Apart*float32(int(1)<<from), fullUpTo)
	tol := k.b.Tolerances[lod.L5]
	fp.Show(world, tol)
	if k.b.Afar != nil {
		if err := k.roadsAfar(fp); err != nil {
			return err
		}
	}
	terrain := plane.Coarse(world, k.m.Apart, k.m.Seed, k.m.Ground, from+2, from)
	for i := range terrain {
		terrain[i].Drawn = true
	}
	fp.Put(plane.TerrainPart(1<<kindBits), terrain...)
	updated(fp)
	// a cell's point lies no farther from any place of it than the sparsest rung stands apart
	margin := max(viewMargin, k.m.Apart*float32(int(2)<<from)+meshBand)
	side := k.m.Tile * 8
	cols, rows := int(math.Ceil(float64(k.width/side))), int(math.Ceil(float64(k.height/side)))
	for row := range rows {
		for col := range cols {
			sq := clip(geom.NewAABB(geom.NewVec(float32(col)*side, float32(row)*side),
				geom.NewVec(float32(col+1)*side, float32(row+1)*side)), world)
			surface := fp.Surface(clip(grown(sq, margin), world), nil)
			ms, err := meshesOver(surface, []geom.AABB{sq},
				func(geom.AABB) geom.Vec { return sq.TopLeft }, k.step, k.b.Takes,
				[2]lod.Level{lod.L5, lod.L5})
			if err != nil {
				return err
			}
			g := &mapfile.Ground{Origin: sq.TopLeft, Step: k.step, Meshes: ms}
			if err := mapfile.KeepGround(dir, mapfile.Overview, col, row, g); err != nil {
				return err
			}
		}
	}
	return nil
}

// roadsAfar lays the roads Baking.Afar keeps on the ground told from afar, told plainly, every
// road's outline hiding the ground's points under it
func (k *baking) roadsAfar(fp *plane.Plane) error {
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height))
	kept, err := k.tiles.BoardWithin(world, site.Rules)
	if err != nil {
		return err
	}
	for _, mask := range kept.Masks {
		fp.Mask(originOf(0, Ground), mask)
	}
	main := k.mainRoads()
	var by [Kinds][]plane.Point
	for _, bp := range kept.Plain {
		if main(bp.At) {
			p := pointOf(bp)
			by[shownAs(p.Kind)] = append(by[shownAs(p.Kind)], p.Point)
		}
	}
	for kind, pts := range by {
		if len(pts) > 0 {
			fp.Put(originOf(uint64(kind+1), Kind(kind)), pts...)
		}
	}
	return nil
}

// mainRoads reports whether a place lies on a road Baking.Afar keeps: its nearest stretch's
// line, within the stretch's reach either side, is such a road's
func (k *baking) mainRoads() func(geom.Vec) bool {
	const cell = 64
	type seg struct {
		a, b    geom.Vec
		stretch int
	}
	index := map[[2]int][]seg{}
	for si, s := range k.n.Stretches {
		for i := 1; i < len(s.Path); i++ {
			a, b := s.Path[i-1], s.Path[i]
			reach := 1.5*s.Across.Half() + 2
			lo, hi := bounds([]geom.Vec{a, b})
			for x := int((lo.X - reach) / cell); x <= int((hi.X+reach)/cell); x++ {
				for y := int((lo.Y - reach) / cell); y <= int((hi.Y+reach)/cell); y++ {
					index[[2]int{x, y}] = append(index[[2]int{x, y}], seg{a, b, si})
				}
			}
		}
	}
	return func(at geom.Vec) bool {
		best, near := -1, float32(math.Inf(1))
		for _, s := range index[[2]int{int(at.X / cell), int(at.Y / cell)}] {
			if d := segDist(at, s.a, s.b); d < near {
				best, near = s.stretch, d
			}
		}
		if best < 0 {
			return false
		}
		s := k.n.Stretches[best]
		return near <= 1.5*s.Across.Half()+2 && k.b.Afar(s.Highway)
	}
}
