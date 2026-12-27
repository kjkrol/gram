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
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/render"
	lib "github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// The kinds of a cell of the game's a level keeps past the board's (mosaic/site's): the
// ground's own, the sea's, the ground's own drawn at zero or under over most of it, and from
// CoverCell on the covers a map maker tells the ground's own by (Baking.Cover), in its order.
const (
	GroundCell = uint8(site.Kinds)
	SeaCell    = GroundCell + 1
	CoverCell  = SeaCell + 1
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
	// Far is how near the points of the ground told from afar stand at the least in its
	// coarsest step, world units: a triangle of it about a pixel where the cameras frame the
	// whole level at their farthest; zero, twice as far apart as the relief's sparsest points.
	Far float32
	// Near is how near the points of its finest step stand at the least, each next step's twice
	// as far apart, the last no nearer than Far; zero, four times the relief's finest points'.
	Near float32
	// Afar says whether a road of a highway lies over the ground told from afar, a ribbon far
	// narrower than its triangles; nil, none.
	Afar func(highway string) bool
	// Ranks is the rank a road of a highway is drawn by over the ground told from afar, a line
	// never thinner than its rank says (KeepLines); nil, LineRank.
	Ranks func(highway string) uint8
	// Cover is the cover a cell of the ground's own lies under, told by its outline, its
	// corners' heights, its middle and the height there: 0 none, the n-th of the map maker's
	// a cell of CoverCell+n-1 whose ground is drawn as the surface Kinds+n-1, the ground at
	// zero or under as Sea; nil, none.
	Cover func(c mapfile.Cell) uint8
	// Islet is the cover an islet is drawn as: the land of a cell of the sea's where no cell of
	// the ground's own lies beside it, and the ground's own standing apart from the land, a
	// rock off a shore; 0, the ground's own.
	Islet uint8
	// Cliff is the cover a face down a step of the ground's own or of a road's bank is drawn
	// as where it stands a man's height: a cliff, a cutting's wall; 0, the ground's own.
	Cliff uint8
	// Water is how the level's open streams and channels are drawn, their water the surfaces
	// Stream and Channel, a stream's in a bed cut into the ground; zero, DefaultWater.
	Water Water
	// Pier is the model a bridge of roads laid as bands stands on, baked into the ground's
	// meshes in the pavement's stone: its x along the deck, as wide across as the deck and
	// drawn out from the ground up to the deck's slab; of no triangles, a plain block.
	Pier model.Mesh
	// Rail is the model of a stretch of the railing such a bridge is edged by, baked the same:
	// its x along the deck's edge, its foot on the deck, repeated end to end; of no triangles,
	// no railing. Piers and railings stand nearer than the strategic scale.
	Rail model.Mesh
	// PierEnds is how much of the Pier's model at its foot and at its top keeps its own height,
	// metres of the model, what lies between drawn out; zero, all of it drawn out.
	PierEnds [2]float32
	// Span is how far apart a bridge's piers stand along a road of a highway, metres, a
	// viaduct's farther than a street bridge's; nil or zero, 24 m.
	Span func(highway string) float32
	// Structure and Railing are the surfaces a bridge's piers, its deck's edges and its railing
	// are drawn as, of the game's past the level's own (a concrete, a steel); zero, Pavement and
	// the deck's edges as its bands'.
	Structure, Railing Kind
	// Models are the models the level's buildings stand as, by what their building tag says
	// they are: one whose plan has rooms is a walled cell a room of its ground floor, turned as
	// it stands (mapfile.Footprint.Facing), the rooms either side of a door neighbours across it.
	// The ground under it is laid level with its foot, and a porch before a door whose threshold
	// stands over the ground is a cell of its own, for the steps a game lays there.
	Models map[string]model.Mesh
	// Terraces is how the ground round the buildings of a level whose roads lie as bands is
	// laid on platforms; zero, none.
	Terraces Terraces
	// Paving is how the open ground of the level's built-up blocks is paved; zero, none.
	Paving Paving
	// BankWall is how high a bank of a road laid as a band stands at the most, metres: a higher
	// one is a wall of the Structure's surface at the road's edge; zero, every bank as it is.
	BankWall float32
}

// paint is how far over a surface a line is painted on it: paintOver, and no less than a step
// of the level's heights, which would round it into the surface
func (k *baking) paint() float32 { return max(paintOver, k.step) }

// clippedTo is a triangle's part within a square, in triangles, its corners' heights and ways
// up worked out along the edges it is cut at
func clippedTo(tri [3]corner, sq geom.AABB) [][3]corner {
	poly := tri[:]
	lerp := func(a, b corner, t float32) corner {
		c := corner{at: a.at.Add(mul(b.at.Sub(a.at), t)), height: a.height + (b.height-a.height)*t}
		for i := range 3 {
			c.up[i] = a.up[i] + (b.up[i]-a.up[i])*t
		}
		return c
	}
	for _, e := range [4]struct {
		axis int
		at   float32
		keep float32
	}{{0, sq.TopLeft.X, 1}, {0, sq.BottomRight.X, -1}, {1, sq.TopLeft.Y, 1},
		{1, sq.BottomRight.Y, -1}} {
		off := func(c corner) float32 {
			v := c.at.X
			if e.axis == 1 {
				v = c.at.Y
			}
			return (v - e.at) * e.keep
		}
		var next []corner
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			fa, fb := off(a), off(b)
			if fa >= 0 {
				next = append(next, a)
			}
			if fa < 0 && fb > 0 || fa > 0 && fb < 0 {
				next = append(next, lerp(a, b, fa/(fa-fb)))
			}
		}
		if poly = next; len(poly) < 3 {
			return nil
		}
	}
	out := make([][3]corner, 0, len(poly)-2)
	for q := 2; q < len(poly); q++ {
		out = append(out, [3]corner{poly[0], poly[q-1], poly[q]})
	}
	return out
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

// DefaultTolerances bakes the standard scale to a quarter of a metre, the strategic to 2 m and
// the ground told from afar to 4 m.
var DefaultTolerances = [lod.Levels]float32{0, 0, 0, 0.25, 2, 4, 4}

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
	if b.Near == 0 {
		b.Near = 4 * m.Apart
	}
	b.Water = b.Water.filled()
	return b
}

// the meshes a tile of the finest tier keeps for each sector, the levels each is drawn at, the
// coarser first: a plane once shown finer keeps some of its corners' heights and shapes of
// then, and draws a coarser level otherwise than shown it fresh
var bakedLevels = [][2]lod.Level{{lod.L4, lod.L4}, {lod.L2, lod.L3}}

const (
	// how many times at the most a mesh's triangles are mended where roads lie on the ground
	mendings = 8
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
// network the board is of; a level whose roads break a rule every map holds is refused, a
// Flawed.
func Bake(m Map, n *roads.Network, width, height float32, dir, name string, b Baking) error {
	if m.level == nil {
		return errors.New("mosaic: a level is baked once its tiles carry its board")
	}
	m = m.filled().held(n)
	if err := m.flawed(n); err != nil {
		return err
	}
	b = b.filled(m)
	// the windows ask the heights all over the level at once
	m.level.Hold(0)
	defer m.level.Hold(heldTiles)
	k, err := newBaking(m, n, width, height, b)
	if err != nil {
		return err
	}
	if err := keepTerraced(k.m, dir); err != nil {
		return err
	}
	all, err := m.level.Within(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(width, height)), 0)
	if err != nil {
		return err
	}
	if k.beds = newBeds(m, all, b.Water); len(k.beds.lines) == 0 {
		k.beds = nil
	}
	if err := k.windows(dir); err != nil {
		return err
	}
	if err := k.keepCells(dir); err != nil {
		return err
	}
	if _, err := k.waters(dir, all); err != nil {
		return err
	}
	k.board = nil
	afar, err := k.afar(dir)
	if err != nil {
		return err
	}
	if err := KeepLines(m, n, dir, name, b); err != nil {
		return err
	}
	if _, err := KeepStoreys(m, n, dir, name, b); err != nil {
		return err
	}
	tolerances := map[string]float32{}
	for _, lv := range bakedLevels {
		for l := lv[0]; l <= lv[1]; l++ {
			tolerances[fmt.Sprintf("L%d", l)] = b.Tolerances[lv[1]]
		}
	}
	tolerances[fmt.Sprintf("L%d", lod.L5)] = b.Tolerances[lod.L5]
	return mapfile.KeepGrounded(dir, name, tolerances, afar)
}

// KeepAfar writes the ground told from afar alone into the level in tiles in dir, its manifest
// name, baked before (Bake): its steps' tiles over the cells and the heights its tiles keep,
// nothing else of it touched. n is the network its board is of, nil the roads its overview
// keeps where Baking.Afar asks for them.
func KeepAfar(m Map, n *roads.Network, dir, name string, b Baking) error {
	l := m.level
	if l == nil {
		return errors.New("mosaic: the ground from afar is written once a level's tiles " +
			"carry its board")
	}
	m = m.filled()
	b = b.filled(m)
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	if n == nil && b.Afar != nil {
		features, err := l.Within(world, mapfile.Overview)
		if err != nil {
			return err
		}
		if n, err = roads.NewNetwork(features, roads.TableOf(l)); err != nil {
			return err
		}
	}
	l.Hold(0)
	defer l.Hold(heldTiles)
	b, paving := b.paved(m, n)
	k := &baking{m: m, n: n, b: b, paving: paving, width: l.Width, height: l.Height, tiles: l,
		cells: map[int][]baked{}}
	k.pier, k.rail = shapeOf(b.Pier), shapeOf(b.Rail)
	k.structure, k.railing = cmp.Or(b.Structure, Pavement), cmp.Or(b.Railing, Pavement)
	if k.step = l.HeightStep(); k.step <= 0 {
		k.step = 0.05
	}
	k.pcols = int(math.Ceil(float64(l.Width / m.Tile)))
	k.prows = int(math.Ceil(float64(l.Height / m.Tile)))
	if b.Cover != nil {
		for t := range k.pcols * k.prows {
			cs, err := l.CellsOf(t%k.pcols, t/k.pcols, site.Rules)
			if err != nil {
				return err
			}
			for _, c := range cs {
				k.cells[t] = append(k.cells[t], baked{cell: c})
			}
		}
	}
	afar, err := k.afar(dir)
	if err != nil {
		return err
	}
	return mapfile.KeepGrounded(dir, name, nil, afar)
}

// baking is a level being baked: its board, its cells of the game's as the windows find them
type baking struct {
	m             Map
	n             *roads.Network
	b             Baking
	paving        *paving
	width, height float32
	board         *site.Board
	tiles         *mapfile.File
	step          float32
	// the models its bridges' piers and railings are laid of, nil a plain block and none
	pier, rail *shape
	// the surfaces a bridge's piers and its railing are laid as
	structure, railing Kind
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
	// the beds of the level's streams and channels, nil none, and what the windows laid of them;
	// the sectors some point of the board lies in, which keep their standard scale's mesh
	beds     *beds
	bedsLaid bedCount
	boarded  map[[2]int32]bool
	// the plazas under the buildings standing as models of rooms, raised to their feet, unbanked
	raised map[int]bool
	// freeFull counts the links between the pieces of the ground free of buildings and their
	// neighbours left out for want of room
	freeFull int
	// the squares and the car parks found by place, once asked
	pavedOnce  sync.Once
	plazaIndex *terraceIndex
}

// baked is a cell of the game's as a window finds it, the board's group it is, 0 none, and its
// neighbours, the board's told by their groups and the ground's own by their anchors, with the
// stretch of edge it shares with each, its corners in the order its outline runs
type baked struct {
	cell  mapfile.Cell
	group plane.Group
	near  []told
	runs  [][]geom.Vec
}

// told is a cell as another window may tell it: the board's group it is, 0 none, or else its
// anchor; and its anchor all the same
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
	return bakingOver(m, n, width, height, b, board), nil
}

// bakingOver is a level being baked over a board: the whole of it, or what of it the windows
// to be baked are laid with
func bakingOver(m Map, n *roads.Network, width, height float32, b Baking,
	board *site.Board) *baking {
	m, raised := m.terraced(b.Terraces).raised(b)
	b, paving := b.paved(m, n)
	k := &baking{m: m, n: n, b: b, paving: paving, width: width, height: height, board: board,
		raised: raised, tiles: m.level, least: make([]geom.Vec, len(board.Cells)),
		box: make([]geom.AABB, len(board.Cells)), has: make([]bool, len(board.Cells)),
		cells: map[int][]baked{}, wider: map[int][4]int{}}
	k.pier, k.rail = shapeOf(b.Pier), shapeOf(b.Rail)
	k.structure, k.railing = cmp.Or(b.Structure, Pavement), cmp.Or(b.Railing, Pavement)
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
	k.boarded = map[[2]int32]bool{}
	for _, p := range board.Points {
		k.boarded[[2]int32{int32(p.At.X / b.Sector), int32(p.At.Y / b.Sector)}] = true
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
	return k
}

func (k *baking) windowOf(at geom.Vec) (int, int) {
	t := k.m.Tile
	x := min(max(int(at.X/t), 0), k.pcols-1)
	y := min(max(int(at.Y/t), 0), k.prows-1)
	return x / k.side, y / k.side
}

// windows bakes every window, the rows shared among the workers, each window's tiles' ground
// kept in dir as it is done
func (k *baking) windows(dir string) error {
	var all sync.WaitGroup
	rows := make(chan int, k.rows)
	for row := range k.rows {
		rows <- row
	}
	close(rows)
	for range min(bakeWorkers, k.rows) {
		all.Go(func() {
			g := newGround(k.m, k.width, k.height)
			g.beds = k.beds
			for wy := range rows {
				for wx := range k.cols {
					if err := k.window(g, wx, wy, keptInto(dir)); err != nil {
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
// the game's anchored in its core and draws its sectors at each level baked, each tile's ground
// of its core handed to keep
func (k *baking) window(g *ground, wx, wy int, keep keeper) error {
	w, cells, err := k.stood(g, wx, wy)
	if err != nil {
		return err
	}
	grounds, err := k.over(w, w.core, k.sectors(w.core))
	if err != nil {
		return err
	}
	for at, tile := range grounds {
		if err := keep(at[0], at[1], tile); err != nil {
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

// windowGround is what of a window's ground no road on the ground near it changes: its core,
// the surfaces shown at each level baked, the kinds their triangles are drawn as, nil those
// they were laid as, the squares a bank is drawn in as the land it cuts, and what tells apart
// the roads' edges its ground lies by
type windowGround struct {
	core   geom.AABB
	shown  []lib.Mesh
	kinds  [][]Kind
	banked map[geom.AABB]bool
	tied   uint64
}

// stood lays a window's core in full with its reach on a plane of its own and shows it at each
// level baked, the cells of the game's anchored in its core found
func (k *baking) stood(g *ground, wx, wy int) (windowGround, []baked, error) {
	g.fresh()
	lo := [2]int{max(wx*k.side-k.reach, 0), max(wy*k.side-k.reach, 0)}
	hi := [2]int{min((wx+1)*k.side+k.reach, k.pcols), min((wy+1)*k.side+k.reach, k.prows)}
	if f, ok := k.wider[wy*k.cols+wx]; ok {
		lo = [2]int{min(lo[0], f[0]), min(lo[1], f[1])}
		hi = [2]int{max(hi[0], f[2]), max(hi[1], f[3])}
	}
	g.stand(func(i int) bool {
		x, y := i%g.pcols, i/g.pcols
		return x >= lo[0] && x < hi[0] && y >= lo[1] && y < hi[1]
	})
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
	if k.beds != nil {
		count := k.lay(g, k.anchored(g.plane, lo, hi), laid, core)
		updated(g.plane)
		k.mu.Lock()
		k.bedsLaid = k.bedsLaid.add(count)
		k.mu.Unlock()
	}
	var cells []baked
	var groups map[uid.UID64]plane.Group
	var err error
	shown := make([]lib.Mesh, len(bakedLevels))
	for i, lv := range bakedLevels {
		g.plane.Show(view, k.b.Tolerances[lv[1]])
		updated(g.plane)
		if lv[0] == lod.L2 {
			groups = k.anchored(g.plane, lo, hi)
			if cells, err = k.cellsOf(g.plane, core, groups); err != nil {
				return windowGround{}, nil, err
			}
		}
		shown[i] = g.plane.Surface(view, nil)
	}
	kinds := make([][]Kind, len(shown))
	var banked map[geom.AABB]bool
	if k.b.Cover != nil {
		w := k.covering(g.plane, groups, cells)
		for i, s := range shown {
			if kinds[i], err = w.kinds(s, view); err != nil {
				return windowGround{}, nil, err
			}
			if bakedLevels[i][0] == lod.L2 {
				banked = k.banked(s, kinds[i], core)
			}
		}
	} else {
		for i, s := range shown {
			if bakedLevels[i][0] == lod.L2 {
				banked = k.banked(s, nil, core)
			}
		}
	}
	for i, s := range shown {
		kinds[i] = k.stoned(s, kinds[i])
	}
	return windowGround{core: core, shown: shown, kinds: kinds, banked: banked}, cells, nil
}

// overRound is how far round a core within a window's own the window's surfaces are kept as the
// roads are laid over them, metres: past what a road reaching the core lays and cuts, its bank
// and a deck's abutment with it
const overRound = 128

// over lays the roads over what of a window stands, as far as they reach a core within its
// own, and draws the squares given at each level baked: the tiles' ground of those squares
func (k *baking) over(w windowGround, core geom.AABB, squares []geom.AABB) (
	map[[2]int]*mapfile.Ground, error) {
	t := k.m.Tile
	tileOf := func(sq geom.AABB) [2]int {
		return [2]int{int(sq.TopLeft.X / t), int(sq.TopLeft.Y / t)}
	}
	grounds := map[[2]int]*mapfile.Ground{}
	for _, sq := range squares {
		if at := tileOf(sq); grounds[at] == nil {
			grounds[at] = &mapfile.Ground{
				Origin: geom.NewVec(float32(at[0])*t, float32(at[1])*t), Step: k.step}
		}
	}
	meshes := make([][]mapfile.GroundMesh, len(bakedLevels))
	err := inTurn(len(bakedLevels), func(i int) error {
		lv := bakedLevels[i]
		s, ks := w.shown[i], w.kinds[i]
		if core != w.core {
			s, ks = trianglesIn(s, ks, grown(core, overRound))
		}
		// roads laid as bands are laid as far as the triangles the squares keep reach: a
		// triangle of the ground touching a square's band may run far past it at a coarse level
		over := core
		if k.m.on != nil {
			over = reachOf(s, core, squares)
		}
		s, ks = k.onGround(s, ks, over, lv)
		s, ks = k.offGround(s, ks, over, lv)
		if k.paving != nil && ks != nil {
			// a front's pieces, a few metres each, show as far as the standard scale
			s, ks = k.paving.over(s, ks, lv[0] < lod.L4)
		}
		var err error
		meshes[i], err = k.meshes(s, squares, lv, ks)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, level := range meshes {
		for _, ms := range level {
			tile := grounds[tileOf(ms.Square)]
			tile.Meshes = append(tile.Meshes, ms)
		}
	}
	for _, tile := range grounds {
		lean(tile, w.banked)
		slices.SortFunc(tile.Meshes, func(a, b mapfile.GroundMesh) int {
			return cmp.Or(cmp.Compare(a.Square.TopLeft.Y, b.Square.TopLeft.Y),
				cmp.Compare(a.Square.TopLeft.X, b.Square.TopLeft.X),
				cmp.Compare(a.Finest, b.Finest))
		})
	}
	return grounds, nil
}

// keeper keeps a tile's ground of the finest tier a window baked
type keeper func(col, row int, tile *mapfile.Ground) error

// keptInto keeps a tile's ground of the finest tier in the level in tiles in dir
func keptInto(dir string) keeper {
	return func(col, row int, tile *mapfile.Ground) error {
		return mapfile.KeepGround(dir, 0, col, row, tile)
	}
}

// lean lets a tile keep a sector's mesh of the standard scale only where it draws some of the
// board, a bank drawn as the land it cuts among it (banked's squares): elsewhere the sector's
// mesh of the strategic scale serves every level
func lean(g *mapfile.Ground, banked map[geom.AABB]bool) {
	coarse := map[geom.AABB]bool{}
	kept := g.Meshes[:0]
	for i := range g.Meshes {
		ms := &g.Meshes[i]
		if lod.Level(ms.Finest) < lod.L4 && !drawsBoard(g, ms) && !banked[ms.Square] {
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

// drawsBoard reports whether a mesh draws any of the board: a surface of the board's kinds,
// neither the ground's own nor its sea, its water or a cover of it
func drawsBoard(g *mapfile.Ground, ms *mapfile.GroundMesh) bool {
	for v := range len(ms.Vertices) / mapfile.VertexWords {
		if k := Kind(g.Vertex(ms, v).Kind); k != Ground && k < Sea {
			return true
		}
	}
	return false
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

// meshes are a surface's triangles touching each of the squares grown by the band, as the
// level's tiles keep them, drawn at the levels lv, of the kinds given a triangle, nil those
// they were laid as
func (k *baking) meshes(s lib.Mesh, squares []geom.AABB, lv [2]lod.Level,
	kinds []Kind) ([]mapfile.GroundMesh, error) {
	ms, err := meshesOver(s, squares, func(sq geom.AABB) geom.Vec {
		t := k.m.Tile
		return geom.NewVec(float32(int(sq.TopLeft.X/t))*t, float32(int(sq.TopLeft.Y/t))*t)
	}, k.step, k.b.Takes, lv, kinds, k.beds, k.clipped(s))
	return ms, err
}

// clipped reports of a surface's triangles those a square keeps its own part of alone, cut at
// its edges: the level tops of the roads' squares and car parks, the terraces and the aprons,
// which two windows lay over one place each its own way
func (k *baking) clipped(s lib.Mesh) func(t int) bool {
	t := k.b.Terraces
	return func(i int) bool {
		tag := plane.Origin(s.Tags[i])
		if tag&laidOn == 0 || tag&laidLine != 0 || stepFace(s.Positions[9*i:9*i+9]) {
			return false
		}
		switch kind := kindOf(s.Tags[i]); {
		case kind == Square || kind == CarPark:
			return true
		case t == (Terraces{}):
			return false
		default:
			return kind == t.Top || kind == cmp.Or(t.Apron, Pavement)
		}
	}
}

// meshesOver lays a surface's triangles out a square at a time, each square's those touching
// it grown by the band, told from its tile's origin in steps of step, its corners welded and
// those covering nothing once welded left out, of the kinds given a triangle, nil those they
// were laid as, the shore's marked, a running water's corners telling the way the beds' water
// runs there, nil none: none where a vertex is too far off to tell
func meshesOver(s lib.Mesh, squares []geom.AABB, origin func(geom.AABB) geom.Vec, step float32,
	takes [Kinds]render.Taking, lv [2]lod.Level, kinds []Kind,
	ways *beds, clip func(t int) bool) ([]mapfile.GroundMesh, error) {
	corners := welded(s, step)
	shore := shoreOf(s, corners, step)
	roadsOn := false
	for _, tag := range s.Tags {
		roadsOn = roadsOn || plane.Origin(tag)&laidOn != 0
	}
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
	out := make([]mapfile.GroundMesh, len(squares))
	square := func(i int) error {
		sq := squares[i]
		ms := mapfile.GroundMesh{Square: sq, Finest: uint8(lv[0]), Coarsest: uint8(lv[1])}
		if len(by[i]) == 0 {
			out[i] = ms
			return nil
		}
		// the lowest of the corners as welded, which may lie a step under their triangles' own
		low := float32(math.Inf(1))
		for _, t := range by[i] {
			low = min(low, corners[3*t].height, corners[3*t+1].height, corners[3*t+2].height)
		}
		ms.Base = mapfile.StepOf(low, step)
		at := origin(sq)
		var tris, laid []packed
		for _, t := range by[i] {
			k := kindOf(s.Tags[t])
			if kinds != nil {
				k = kinds[t]
			}
			pieces := [][3]corner{{corners[3*t], corners[3*t+1], corners[3*t+2]}}
			if clip != nil && clip(t) {
				pieces = clippedTo(pieces[0], sq)
			}
			for _, piece := range pieces {
				var ws [3][mapfile.VertexWords]uint32
				for v, c := range piece {
					w, ok := mapfile.PackVertex(mapfile.GroundVertex{
						At: c.at, Height: c.height, Up: c.up, Kind: uint8(k),
						Takes: uint8(taking(takes, k)), Shore: shore[c.at],
						Under: plane.Origin(s.Tags[t])&laidUnder != 0,
						Line:  plane.Origin(s.Tags[t])&laidLine != 0,
					}, at, ms.Base, step)
					if !ok {
						return fmt.Errorf("mosaic: a vertex at %v, %g high, too far off the "+
							"square %v to keep", c.at, c.height, sq)
					}
					ws[v] = w
				}
				// what lies off the ground and a line painted over it are mended into no
				// edge of the ground's, nor it into theirs
				if !coversNothing(ws) && plane.Origin(s.Tags[t])&(laidOff|laidLine) != 0 {
					laid = append(laid, ws)
				} else if !coversNothing(ws) {
					tris = append(tris, ws)
				}
			}
		}
		// the ground cut away under a road meets its bank along more than one edge of a
		// triangle, each mending putting one in
		for range mendings {
			before := len(tris)
			if !roadsOn {
				tris = mended(tris)
				break
			}
			if tris = mendedBy(tris, mendChainRoad, apartIn(step)); len(tris) == before {
				break
			}
		}
		vs := vertices{ms: &ms}
		for _, tr := range append(tris, laid...) {
			ways.lean(&tr, at, ms.Base, step)
			vs.add(tr)
		}
		out[i] = ms
		return nil
	}
	if err := inTurn(len(squares), square); err != nil {
		return nil, err
	}
	return out, nil
}

// inTurn runs do for every index below n on as many goroutines as the processors, the first
// error by index told
func inTurn(n int, do func(i int) error) error {
	errs := make([]error, n)
	next := make(chan int, n)
	for i := range n {
		next <- i
	}
	close(next)
	var all sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), n) {
		all.Go(func() {
			for i := range next {
				errs[i] = do(i)
			}
		})
	}
	all.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// shoreOf is the places on the shore among a surface's welded corners, three a triangle, their
// heights in steps of step: at zero or below, a corner of a triangle with a corner above zero,
// and the point a shore's pair holds in the sea (shoreWet), its fans' first corner
func shoreOf(s lib.Mesh, corners []corner, step float32) map[geom.Vec]bool {
	out := map[geom.Vec]bool{}
	for t := 0; t+3 <= len(corners); t += 3 {
		cs := corners[t : t+3]
		if plane.Origin(s.Tags[t/3])&shoreWet != 0 && !stepFace(s.Positions[3*t:3*t+9]) {
			out[cs[0].at] = true
		}
		if max(mapfile.StepOf(cs[0].height, step), mapfile.StepOf(cs[1].height, step),
			mapfile.StepOf(cs[2].height, step)) <= 0 {
			continue
		}
		for _, c := range cs {
			if mapfile.StepOf(c.height, step) <= 0 {
				out[c.at] = true
			}
		}
	}
	return out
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
	var rings, theirs [][]geom.Vec
	var sides []side
	var near []uid.UID64
	var mids, places []geom.Vec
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
		rings = p.Rings(id, rings[:0])
		sign := turning(rings)
		var low bool
		c.Rings, c.Box, low = outlineOf(p, rings, at)
		if c.Kind == GroundCell && mostlySea(p, rings, c.Rings, c.Box, low, k.step) {
			c.Kind = SeaCell
		}
		if gr > 0 {
			c.Way = wayIn(k.board.Ways[gr-1], rings, k.b.Tolerances[lod.L3])
		}
		c.Middle = middleOf(c.Way, rings, c.Box, at)
		c.Height, _ = p.HeightAt(c.Middle)
		if c.Kind == GroundCell {
			if c.Kind, err = k.coverOf(c); err != nil {
				return
			}
		}
		near = p.Neighbours(id, near[:0])
		var anchors []told
		var runs [][]geom.Vec
		mids = mids[:0]
		sides = sidesOf(rings, sides[:0])
		for _, nid := range near {
			_, nat, no := p.Outline(nid)
			ng := groups[nid]
			if ng == 0 && kindOf(uint64(no)) != Ground {
				err = fmt.Errorf("mosaic: a cell beside the cell at %v reaches past the ground "+
					"laid round it", at)
				return
			}
			theirs = p.Rings(nid, theirs[:0])
			run := portalOf(rings, sides, c.Box, theirs, sign)
			nb := mapfile.Neighbour{Portal: run.ends, Width: float32(run.length)}
			if run.ends[0] != run.ends[1] {
				hIn, _ := p.HeightAt(run.in.from(run.mid, nudge))
				hOut, _ := p.HeightAt(way{-run.in.x, -run.in.y}.from(run.mid, nudge))
				nb.Kerb = hOut - hIn
				mids = append(mids, run.mid)
			}
			c.Neighbours = append(c.Neighbours, nb)
			anchors = append(anchors, told{group: ng, anchor: nat})
			runs = append(runs, run.run)
		}
		if c.Kind == uint8(site.Middle) && len(c.Way) < 2 && c.Junction >= 0 && k.n != nil {
			places = places[:0]
			for _, pi := range k.n.Junctions[c.Junction].Places {
				places = append(places, k.n.Places[pi].At)
			}
			c.Middle = junctionMiddle(places, mids, rings, c.Box, c.Middle,
				k.b.Tolerances[lod.L3])
			c.Height, _ = p.HeightAt(c.Middle)
		}
		out = append(out, baked{cell: c, group: gr, near: anchors, runs: runs})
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

// turning is the side of its rings' edges a cell's pieces lie on: its largest ring's
func turning(rings [][]geom.Vec) float64 {
	largest := 0.0
	for _, r := range rings {
		if a := area2(r); math.Abs(a) > math.Abs(largest) {
			largest = a
		}
	}
	if largest < 0 {
		return -1
	}
	return 1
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

// shared is how far apart two cells' outlines may lie along an edge they share, metres: each
// keeps its corners a millimetre off the edge, and a float32 holds a place to 4 mm at an
// island's 48 km
const shared = 0.01

// portal is the longest stretch of edge a cell shares with a neighbour, its length, its
// corners of either outline from end to end, whether it runs all round a ring, and the place
// amid it with the way into the cell off it there
type portal struct {
	ends   [2]geom.Vec
	length float64
	run    []geom.Vec
	round  bool
	mid    geom.Vec
	in     way
}

// side is an edge of a cell's outline, from u to v, and how far round its ring it starts
type side struct {
	u, v          geom.Vec
	start, length float64
	box           geom.AABB
}

// sidesOf are the sides of rings, ring after ring
func sidesOf(rings [][]geom.Vec, buf []side) []side {
	for _, r := range rings {
		start := 0.0
		for j, u := range r {
			v := r[(j+1)%len(r)]
			l := math.Hypot(float64(v.X-u.X), float64(v.Y-u.Y))
			buf = append(buf, side{u: u, v: v, start: start, length: l, box: spanOf(u, v)})
			start += l
		}
	}
	return buf
}

// spanOf is the box round the edge from u to v, grown by shared
func spanOf(u, v geom.Vec) geom.AABB {
	return geom.NewAABB(geom.NewVec(min(u.X, v.X)-shared, min(u.Y, v.Y)-shared),
		geom.NewVec(max(u.X, v.X)+shared, max(u.Y, v.Y)+shared))
}

// piece is a stretch of a ring of a cell's outline that another outline runs along: how far
// round the ring it starts and ends, and the corners, of either outline, it runs between
type piece struct {
	at, to   float64
	from, by geom.Vec
}

// portalOf is the longest stretch of a cell's outline, its rings and their sides, that a
// neighbour's runs along, each end a corner of one lying on the other: of a ring the two share
// all round, or of a stretch nearly so, its ends meeting, from its least corner to the one of
// it farthest from that; where the two meet at points alone, or along two centimetres at the
// most, the least of them.
func portalOf(rings [][]geom.Vec, sides []side, box geom.AABB, theirs [][]geom.Vec,
	sign float64) portal {
	their := geom.NewAABB(theirs[0][0], theirs[0][0])
	for _, r := range theirs {
		their = union(their, boxOf(r), true)
	}
	their = grown(their, shared)
	near := grown(box, shared)
	var edges []side
	for _, r := range theirs {
		for j, a := range r {
			b := r[(j+1)%len(r)]
			if e := spanOf(a, b); overlaps(e, near) {
				edges = append(edges, side{u: a, v: b, box: e})
			}
		}
	}
	best := portal{length: -1}
	first := 0
	var pieces []piece
	for _, r := range rings {
		own := sides[first : first+len(r)]
		first += len(r)
		pieces = pieces[:0]
		for _, s := range own {
			if s.length == 0 || !overlaps(s.box, their) {
				continue
			}
			from := len(pieces)
			for _, e := range edges {
				if pc, ok := runsAlong(s, e); ok {
					pieces = append(pieces, pc)
				}
			}
			slices.SortFunc(pieces[from:], func(a, b piece) int { return cmp.Compare(a.at, b.at) })
		}
		if run, ok := longestRound(r, own, pieces, sign); ok && run.length > best.length {
			best = run
		}
	}
	if best.length <= shared {
		at := touching(rings, theirs, edges, their, near)
		return portal{ends: [2]geom.Vec{at, at}, run: []geom.Vec{at}}
	}
	if !best.round {
		best.ends = [2]geom.Vec{meeting(sides, edges, best.ends[0]), meeting(sides, edges,
			best.ends[1])}
		best.run[0], best.run[len(best.run)-1] = best.ends[0], best.ends[1]
	}
	// a stretch whose ends meet where they are pulled to a corner: of two centimetres at the
	// most a point, longer one coming round its ring
	if !best.round && best.ends[0] == best.ends[1] {
		if best.length <= 2*shared {
			at := best.ends[0]
			return portal{ends: [2]geom.Vec{at, at}, run: []geom.Vec{at}}
		}
		return cameRound(best, sign)
	}
	d := best.ends[1].Sub(best.ends[0])
	best.length = max(best.length, math.Hypot(float64(d.X), float64(d.Y)))
	return best
}

// meeting is the least of the corners of either outline, of a cell's sides or a neighbour's
// edges near it, within shared of a corner where the two part and of both outlines: an edge of
// one may leave the other within shared of it, and either side tells the same corner
func meeting(sides, edges []side, at geom.Vec) geom.Vec {
	off := func(u geom.Vec) float32 { return max(offSides(sides, u), offSides(edges, u)) }
	best, found := at, off(at) < shared
	for _, all := range [2][]side{sides, edges} {
		for _, s := range all {
			if e := s.u.Sub(at); e.X*e.X+e.Y*e.Y > shared*shared {
				continue
			}
			if (!found || before(s.u, best)) && off(s.u) < shared {
				best, found = s.u, true
			}
		}
	}
	return best
}

// offSides is how far a place lies off the nearest of sides, shared where none lies nearer
func offSides(sides []side, at geom.Vec) float32 {
	best := float32(shared)
	for _, s := range sides {
		if holds(s.box, geom.NewAABB(at, at)) {
			best = min(best, segDist(at, s.u, s.v))
		}
	}
	return best
}

// runsAlong is the stretch of a side another outline's edge runs along within shared of it:
// none where the edge leaves it farther off or meets it at a point alone
func runsAlong(s, e side) (piece, bool) {
	if !overlaps(s.box, e.box) {
		return piece{}, false
	}
	a, b := e.u, e.v
	dx, dy := float64(s.v.X-s.u.X)/s.length, float64(s.v.Y-s.u.Y)/s.length
	along := func(q geom.Vec) (float64, float64) {
		x, y := float64(q.X-s.u.X), float64(q.Y-s.u.Y)
		return x*dx + y*dy, y*dx - x*dy
	}
	ta, oa := along(a)
	tb, ob := along(b)
	if ta > tb {
		a, b = b, a
		ta, tb = tb, ta
		oa, ob = ob, oa
	}
	lo, hi := max(ta, 0), min(tb, s.length)
	if hi <= lo {
		return piece{}, false
	}
	off := func(t float64) float64 { return math.Abs(oa + (ob-oa)*(t-ta)/(tb-ta)) }
	if off(lo) > shared || off(hi) > shared {
		return piece{}, false
	}
	pc := piece{at: s.start + lo, to: s.start + hi, from: s.u, by: s.v}
	if ta >= 0 {
		pc.from = a
	}
	if tb <= s.length {
		pc.by = b
	}
	return pc, true
}

// longestRound is the longest stretch a ring's pieces, in order round it, make joined end to
// end
func longestRound(ring []geom.Vec, sides []side, pieces []piece, sign float64) (portal, bool) {
	if len(pieces) == 0 {
		return portal{}, false
	}
	round := sides[len(sides)-1].start + sides[len(sides)-1].length
	type stretch struct {
		first, last int
		length      float64
	}
	var runs []stretch
	for i, pc := range pieces {
		if n := len(runs); n > 0 && pc.at <= pieces[runs[n-1].last].to+shared {
			r := &runs[n-1]
			if reach := pieces[r.last].to; pc.to > reach {
				r.length += pc.to - max(pc.at, reach)
				r.last = i
			}
			continue
		}
		runs = append(runs, stretch{i, i, pc.to - pc.at})
	}
	n := len(runs)
	if round-pieces[runs[n-1].last].to+pieces[runs[0].first].at <= shared {
		if n == 1 {
			return allRound(ring, sides, round, sign), true
		}
		runs[0].first, runs[0].length = runs[n-1].first, runs[0].length+runs[n-1].length
		runs = runs[:n-1]
	}
	best := runs[0]
	for _, r := range runs[1:] {
		if r.length > best.length {
			best = r
		}
	}
	run := portal{ends: [2]geom.Vec{pieces[best.first].from, pieces[best.last].by},
		length: best.length}
	// the stretch's corners are the ring's own between its ends, as the other cell reads them
	// along this one's outline
	from := pieces[best.first].at
	span := math.Mod(pieces[best.last].to-from+round, round)
	run.run = append(run.run, run.ends[0])
	for j := range sides {
		s := sides[(lowSide(sides, from)+j)%len(sides)]
		if d := math.Mod(s.start-from+round, round); d > 0 && d < span && s.u != run.ends[0] &&
			s.u != run.ends[1] {
			run.run = append(run.run, s.u)
		}
	}
	run.run = append(run.run, run.ends[1])
	return amid(sides, run, math.Mod(pieces[best.first].at+best.length/2, round), sign), true
}

// lowSide is the first of a ring's sides starting past a distance round it
func lowSide(sides []side, at float64) int {
	for j, s := range sides {
		if s.start > at {
			return j
		}
	}
	return 0
}

// allRound is the portal of a ring two cells share all round: from its least corner to the
// corner farthest from it, the whole ring long, its place halfway between the two
func allRound(ring []geom.Vec, sides []side, round, sign float64) portal {
	lo := 0
	for j, u := range ring {
		if before(u, ring[lo]) {
			lo = j
		}
	}
	far, d := lo, float32(-1)
	for j, u := range ring {
		if e := u.Sub(ring[lo]); e.X*e.X+e.Y*e.Y > d {
			far, d = j, e.X*e.X+e.Y*e.Y
		}
	}
	run := portal{ends: [2]geom.Vec{ring[lo], ring[far]}, length: round, round: true}
	for j := range ring {
		run.run = append(run.run, ring[(lo+j)%len(ring)])
	}
	to := sides[far].start - sides[lo].start
	if to < 0 {
		to += round
	}
	return amid(sides, run, math.Mod(sides[lo].start+to/2, round), sign)
}

// cameRound is the portal of a stretch come round to where it started: from its least corner
// to the corner of it farthest from that, both on both outlines, its place halfway between the
// two along it
func cameRound(stretch portal, sign float64) portal {
	loop := stretch.run[:len(stretch.run)-1]
	lo := 0
	for j, u := range loop {
		if before(u, loop[lo]) {
			lo = j
		}
	}
	far, d := lo, float32(-1)
	for j, u := range loop {
		if e := u.Sub(loop[lo]); e.X*e.X+e.Y*e.Y > d {
			far, d = j, e.X*e.X+e.Y*e.Y
		}
	}
	run := portal{ends: [2]geom.Vec{loop[lo], loop[far]}, length: stretch.length, round: true,
		mid: stretch.mid, in: stretch.in}
	for j := range loop {
		run.run = append(run.run, loop[(lo+j)%len(loop)])
	}
	to := run.run[:(far-lo+len(loop))%len(loop)+1]
	half := lengthAlong(to) / 2
	for k := 1; k < len(to); k++ {
		l := dist64(to[k-1], to[k])
		if l > 0 && (half <= l || k == len(to)-1) {
			run.mid, run.in = placeAlong(to[k-1:k+1], half), inward(to[k-1], to[k], sign)
			break
		}
		half -= l
	}
	return run
}

// amid is a portal with its place a distance round its ring and the way in there
func amid(sides []side, run portal, at float64, sign float64) portal {
	s := sides[len(sides)-1]
	for _, c := range sides {
		if at < c.start+c.length {
			s = c
			break
		}
	}
	f := float32(0.5)
	if s.length > 0 {
		f = float32(min(max((at-s.start)/s.length, 0), 1))
	}
	run.mid = geom.NewVec(s.u.X+(s.v.X-s.u.X)*f, s.u.Y+(s.v.Y-s.u.Y)*f)
	run.in = inward(s.u, s.v, sign)
	return run
}

// touching is where two outlines meet at a point alone, a corner of either lying on the other:
// the least of those within shared of the other, else the one nearest it, edges the other's
// sides near the first and box each one's
func touching(rings, theirs [][]geom.Vec, edges []side, their, box geom.AABB) geom.Vec {
	best, at := math.Inf(1), rings[0][0]
	on := false
	meet := func(u geom.Vec, d float64) {
		switch {
		case d <= shared:
			if !on || before(u, at) {
				best, at, on = d, u, true
			}
		case !on && d < best:
			best, at = d, u
		}
	}
	for _, r := range rings {
		for _, u := range r {
			if !holds(their, geom.NewAABB(u, u)) {
				continue
			}
			d := math.Inf(1)
			for _, e := range edges {
				d = min(d, float64(segDist(u, e.u, e.v)))
			}
			meet(u, d)
		}
	}
	for _, r := range theirs {
		for _, u := range r {
			if holds(box, geom.NewAABB(u, u)) {
				meet(u, float64(dist(rings, u)))
			}
		}
	}
	return at
}

// dist is how far a place lies off rings
func dist(rings [][]geom.Vec, at geom.Vec) float32 {
	best := float32(math.Inf(1))
	for _, r := range rings {
		best = min(best, polyDist(r, at))
	}
	return best
}

// keepCells numbers the cells found, the board's by their groups and the ground's own after
// them tile by tile, each tile's by its anchors, has each pair of neighbours share one portal
// (pair) and keeps each tile's in it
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
	byID := make([]*baked, len(ids))
	var all []*baked
	for _, t := range tiles {
		cs := k.cells[t]
		for i := range cs {
			b := &cs[i]
			for j, n := range b.near {
				id, ok := ids[n.anchor]
				if n.group > 0 {
					id, ok = numbers[n.group-1], k.has[n.group-1]
				}
				if !ok {
					return fmt.Errorf("mosaic: a neighbour of the cell at %v anchored at %v, "+
						"which no window found", b.cell.Anchor, n.anchor)
				}
				b.cell.Neighbours[j].ID = id
			}
			byID[b.cell.ID] = b
			all = append(all, b)
		}
	}
	pair(all, func(id uint32) *baked { return byID[id] })
	// roads laid as bands have cells of their own over the ground's, kept in the tiles their
	// middles lie in
	roads := map[int][]mapfile.Cell{}
	if k.m.bands {
		// the ground a building stands on in pieces free of it, numbered before the roads'
		pieces, full, err := freeing(k, all, next)
		if err != nil {
			return err
		}
		k.freeFull = full
		all = append(all, pieces...)
		next += uint32(len(pieces))
		for _, b := range k.roadCells(all, next) {
			t := k.tileOf(b.cell.Anchor)
			if _, ok := k.cells[t]; !ok && len(roads[t]) == 0 {
				tiles = append(tiles, t)
			}
			roads[t] = append(roads[t], b.cell)
		}
		for _, b := range pieces {
			t := k.tileOf(b.cell.Anchor)
			if _, ok := k.cells[t]; !ok && len(roads[t]) == 0 {
				tiles = append(tiles, t)
			}
			k.cells[t] = append(k.cells[t], *b)
		}
		slices.Sort(tiles)
	}
	for _, t := range tiles {
		cs := k.cells[t]
		out := make([]mapfile.Cell, len(cs), len(cs)+len(roads[t]))
		for i, b := range cs {
			out[i] = b.cell
		}
		out = append(out, roads[t]...)
		slices.SortFunc(out, func(a, b mapfile.Cell) int { return cmp.Compare(a.ID, b.ID) })
		if err := mapfile.KeepCells(dir, t%k.pcols, t/k.pcols, site.Rules, out); err != nil {
			return err
		}
	}
	return nil
}

// afarStep is a step of the ground told from afar: the tier whose tiles keep it, the relief's
// rungs its points stand on, from the finest to the sparsest, which stands whole, and how far
// from the map's heights it may lie
type afarStep struct {
	tier, from, sparsest int
	tolerance            float32
}

// steps are the ground told from afar's, the finest first in tier 1: from the relief's rung no
// nearer than Baking.Near a rung coarser each, to the one no nearer than Baking.Far; each to a
// quarter of its points' spacing, the last to L5's tolerance
func (b Baking) steps(m Map) []afarStep {
	rung := func(apart float32) int {
		from := 0
		for m.Apart*float32(int(1)<<from) < apart {
			from++
		}
		return from
	}
	last := rung(b.Far)
	var out []afarStep
	for from := min(rung(b.Near), last); from <= last; from++ {
		tolerance := m.Apart * float32(int(1)<<from) / 4
		if from == last {
			tolerance = b.Tolerances[lod.L5]
		}
		out = append(out, afarStep{tier: len(out) + 1, from: from,
			sparsest: min(from+3, last+1), tolerance: tolerance})
	}
	return out
}

// afar bakes the ground told from afar into its steps' tiles and says each one's tolerance by
// its tier, none where the level has no overview: each step the relief's points of its rungs,
// standing only where the heights need them at its tolerance, and of its sparsest, the shore's
// pairs holding its coastlines no farther apart along them than its points, with the map's
// heights at the points and the roads Baking.Afar keeps over them, a mesh a tile; laid a window
// of tiles at a time on the workers, a window as many points as one of the sectors' bake
func (k *baking) afar(dir string) (map[int]float32, error) {
	if !k.tiles.Tier(mapfile.Overview) {
		return nil, nil
	}
	steps := k.b.steps(k.m)
	type window struct {
		s          afarStep
		col, row   int
		cols, rows int
	}
	var windows []window
	tiers := map[int]float32{}
	for _, s := range steps {
		tiers[s.tier] = s.tolerance
		side := k.m.Tile * float32(int(1)<<s.tier)
		n := max(1, int(bakeSide*float32(int(1)<<s.from)/side))
		cols := int(math.Ceil(float64(k.width / side)))
		rows := int(math.Ceil(float64(k.height / side)))
		for row := 0; row < rows; row += n {
			for col := 0; col < cols; col += n {
				windows = append(windows, window{s, col, row, min(n, cols-col),
					min(n, rows-row)})
			}
		}
	}
	under := k.coveredAfar()
	var main func(geom.Vec) bool
	if k.b.Afar != nil {
		main = k.mainRoads()
	}
	next := make(chan window, len(windows))
	for _, w := range windows {
		next <- w
	}
	close(next)
	var all sync.WaitGroup
	var mu sync.Mutex
	var failed error
	for range min(bakeWorkers, len(windows)) {
		all.Go(func() {
			for w := range next {
				err := k.afarWindow(dir, w.s, w.col, w.row, w.cols, w.rows, under, main)
				if err != nil {
					mu.Lock()
					failed = cmp.Or(failed, err)
					mu.Unlock()
					return
				}
			}
		})
	}
	all.Wait()
	return tiers, failed
}

// afarWindow bakes the tiles of a step's tier from col and row, cols by rows of them, on a
// plane of their own laid round them as far as their cells reach
func (k *baking) afarWindow(dir string, s afarStep, col, row, cols, rows int, under *coveredAfar,
	main func(geom.Vec) bool) error {
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(k.width, k.height))
	side := k.m.Tile * float32(int(1)<<s.tier)
	apart := k.m.Apart * float32(int(1)<<s.from)
	// a cell's point lies no farther from any place of it than the sparsest rung stands apart,
	// and a cell reaching a tile's is told by points as far again round it
	margin := max(viewMargin, k.m.Apart*float32(int(1)<<s.sparsest)+meshBand)
	core := clip(geom.NewAABB(geom.NewVec(float32(col)*side, float32(row)*side),
		geom.NewVec(float32(col+cols)*side, float32(row+rows)*side)), world)
	area := clip(grown(core, 2*margin), world)
	// the plane's buckets as wide as its points stand apart: a cell is looked for so many
	// buckets round its point at the most, and one of the sea's cut short there
	fp := plane.New(area, apart, fullUpTo)
	fp.Show(area, s.tolerance)
	if main != nil {
		if err := k.roadsAfar(fp, area, main); err != nil {
			return err
		}
	}
	terrain := plane.Coarse(area, k.m.Apart, k.m.Seed, k.m.Ground, s.sparsest+1, s.from)
	var wet []plane.Point
	if c := k.m.coast; c != nil {
		// the shore's pairs hold the coastline as the finest tier's do, the ground's own
		// points standing back from it, those in the sea a step under the land
		var dry []plane.Point
		dry, wet = c.pairs(area, world, apart, k.m.Ground)
		kept := terrain[:0]
		for _, p := range terrain {
			if c.near(p.At, apart/2) {
				continue
			}
			if !c.land(p.At) {
				p.Step = seaStep
			}
			kept = append(kept, p)
		}
		terrain = append(kept, dry...)
	}
	for i := range terrain {
		terrain[i].Drawn = true
	}
	fp.Put(plane.TerrainPart(1<<kindBits), terrain...)
	if len(wet) > 0 {
		fp.Put(originOf(uint64(Kinds)+1, Ground)|shoreWet, wet...)
	}
	updated(fp)
	for r := row; r < row+rows; r++ {
		for c := col; c < col+cols; c++ {
			sq := clip(geom.NewAABB(geom.NewVec(float32(c)*side, float32(r)*side),
				geom.NewVec(float32(c+1)*side, float32(r+1)*side)), world)
			surface := fp.Surface(clip(grown(sq, margin), world), nil)
			ms, err := meshesOver(surface, []geom.AABB{sq},
				func(geom.AABB) geom.Vec { return sq.TopLeft }, k.step, k.b.Takes,
				[2]lod.Level{lod.L5, lod.L5}, under.kinds(surface, k.step), nil, nil)
			if err != nil {
				return err
			}
			g := &mapfile.Ground{Origin: sq.TopLeft, Step: k.step, Meshes: ms}
			if err := mapfile.KeepGround(dir, s.tier, c, r, g); err != nil {
				return err
			}
		}
	}
	return nil
}

// roadsAfar lays the roads Baking.Afar keeps, main says where, on the ground told from afar
// over an area, told plainly, every road's outline hiding the ground's points under it
func (k *baking) roadsAfar(fp *plane.Plane, area geom.AABB, main func(geom.Vec) bool) error {
	kept, err := k.tiles.BoardWithin(area, site.Rules)
	if err != nil {
		return err
	}
	for _, mask := range kept.Masks {
		fp.Mask(originOf(0, Ground), mask)
	}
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

// reachOf is the box round a core and every triangle of a surface the meshes of squares keep:
// those touching a square grown by the meshes' band
func reachOf(s lib.Mesh, core geom.AABB, squares []geom.AABB) geom.AABB {
	out := core
	for t := range s.Triangles() {
		p := s.Positions[9*t : 9*t+9]
		lo := geom.NewVec(min(p[0], p[3], p[6]), min(p[1], p[4], p[7]))
		hi := geom.NewVec(max(p[0], p[3], p[6]), max(p[1], p[4], p[7]))
		if lo.X >= out.TopLeft.X && lo.Y >= out.TopLeft.Y && hi.X <= out.BottomRight.X &&
			hi.Y <= out.BottomRight.Y {
			continue
		}
		a, b, c := geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]), geom.NewVec(p[6], p[7])
		for _, sq := range squares {
			if touches(a, b, c, grown(sq, meshBand)) {
				out = geom.NewAABB(geom.NewVec(min(out.TopLeft.X, lo.X), min(out.TopLeft.Y, lo.Y)),
					geom.NewVec(max(out.BottomRight.X, hi.X), max(out.BottomRight.Y, hi.Y)))
				break
			}
		}
	}
	return out
}

// trianglesIn is the triangles of a surface touching a box, in order, and their kinds where
// given
func trianglesIn(s lib.Mesh, kinds []Kind, box geom.AABB) (lib.Mesh, []Kind) {
	normals, colours := len(s.Normals) == len(s.Positions), len(s.Colors) == len(s.Positions)
	var out lib.Mesh
	var kept []Kind
	for t := range s.Triangles() {
		p := s.Positions[9*t : 9*t+9]
		if !touches(geom.NewVec(p[0], p[1]), geom.NewVec(p[3], p[4]), geom.NewVec(p[6], p[7]),
			box) {
			continue
		}
		out.Positions = append(out.Positions, p...)
		if normals {
			out.Normals = append(out.Normals, s.Normals[9*t:9*t+9]...)
		}
		if colours {
			out.Colors = append(out.Colors, s.Colors[9*t:9*t+9]...)
		}
		out.Tags = append(out.Tags, s.Tags[t])
		if kinds != nil {
			kept = append(kept, kinds[t])
		}
	}
	return out, kept
}
