package mesh

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/atmosphere/air"
	"github.com/kjkrol/gram/plugins/light"
	ipainter "github.com/kjkrol/gram/plugins/topography/internal/painter"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
)

//go:embed shaders
var shaders embed.FS

// the ground's shaders by whether a kind takes the far picture (ground.wgsl's FAR: its mottle,
// its steep colour, the photograph) and whether one lays a close tier (CLOSE), so a level whose
// kinds take neither pays for neither; groundShader takes both
var (
	groundShaders = [2][2]*render.Shader{
		{groundVariant(false, false), groundVariant(false, true)},
		{groundVariant(true, false), groundVariant(true, true)},
	}
	groundShader = groundShaders[1][1]
)

func groundVariant(far, close bool) *render.Shader {
	head := fmt.Sprintf("const FAR: bool = %t;\nconst CLOSE: bool = %t;\n", far, close)
	src := append([]byte(head), render.Files(shaders, "shaders/ground.wgsl")...)
	src = append(append(src, ipainter.Grounds()...), ipainter.Sheet()...)
	return render.NewMeshShaderWith(fmt.Sprintf("topography mesh far %t close %t", far, close),
		src, groundUniforms).Vertexed(3)
}

var groundUniforms = []render.Uniform{
	{Name: "MeshViewProj", Size: 16},
	{Name: "MeshEye", Size: 3},
	{Name: "MeshBend", Size: 1},
	{Name: "MeshHazeWay", Size: 3},
	{Name: "MeshHazeUp", Size: 1},
	{Name: "MeshTile", Size: 4},
	{Name: "MeshSectors", Size: 4},
	{Name: "ShadowTint", Size: 3},
	{Name: "Warmth", Size: 1},
	{Name: "Bands", Size: 1},
	{Name: "DetailPx", Size: 1},
	{Name: "MeshPixel", Size: 1},
	{Name: "MeshWater", Size: 1},
	{Name: "MeshPerspective", Size: 1},
	{Name: "MeshShoreReach", Size: 1},
	{Name: "MeshShoal", Size: 1},
	{Name: "MeshShallows", Size: 3},
	{Name: "MeshSea", Size: 2},
	{Name: "MeshUnder", Size: 4},
	{Name: "MeshPhoto", Size: 2},
}

// SideStep is how many steps of a kind's column (Config.Kinds) a world unit of its detail's
// tile's side is told in, RippleStep a world unit of its running water's ripples' width.
const (
	SideStep   = 10
	RippleStep = 100
)

// Config is what the meshes are drawn by: the sectors each camera sees and at which level, the
// air hazing them and whether it does, and how each kind of surface looks.
type Config struct {
	Seen  func(camera.Camera) *view.View
	Air   func() air.Weather
	Hazed func() bool
	// Kinds is how each kind of surface looks, a column a kind from the left, nil till there is
	// one: its colour over its detail's tile in Copies from 1 (0 none) in red, its top bit
	// whether its tier is mottled, the tile's side in SideStep steps of a world unit in green
	// and blue, low byte first, and how much what stands on it sways in alpha, over how much its
	// still water shines in red (0: none, the sea's waves where it does), its running water in
	// green and how fast that runs at a fall of 1 in 1 in blue, a share of water.FlowSpan, and
	// how much of the photograph it takes in 127ths in alpha, its top bit whether it takes a
	// steep colour, over how wide its running water's ripples are in RippleStep steps of a
	// world unit in red and green (0: as the lattice's) and how fast it runs at the least in
	// blue and alpha, a share of water.FlowSpan in 65535ths, low bytes first, over the colour
	// its ground takes where steep in red, green and blue and from how steep in alpha, in halves
	// of a degree past one (0: never). Copies is the kinds' details as the painter bakes them
	// (its Details), read as the lattice reads them (its Sheet), nil none.
	Kinds func() (kinds, copies *render.Image)
	// Photo is a photograph of the place over the whole level, its top-left corner the level's
	// north-west one, nil none.
	Photo func() *render.Image
	// Far tells whether a kind takes a far picture: a mottle, a steep colour or the photograph.
	Far func() bool
	// Close tells whether a kind lays a close tier over its middle one.
	Close func() bool
	// Cells are the cells whose edges are drawn over the sectors seen at the standard scale's
	// exact level or closer while Lines says so: in the line it gives, premultiplied, as many
	// pixels wide. Either nil, none.
	Cells Cells
	Lines func() (line [4]float32, width float32, shown bool)
	// Under is the roof over what of the ground lies under it, a road's floor in a tunnel: the
	// light that gets in by its Sky's share and its Lamp, burning by day too where ByDay.
	Under light.Shelter
}

// forgetAfter is how many frames a tile's meshes stay read undrawn
const forgetAfter = 600

// Renderer draws a Ground: each sector a camera sees at its level, in its own mesh where it is
// read, else in its coarser one, else in the step of the ground from afar its scale asks for,
// a coarser one till that is read, so no frame lacks ground.
type Renderer struct {
	ground *Ground
	// the ground's Lattice for the frame's shaders (render.GroundHeights), as of the far tiles'
	// count of changes heightsAt less one
	heights   *render.Image
	heightsAt uint64
	low, span float32
	encoded   []byte
	cfg       Config
	frame     uint64
	// by camera, the meshes its last Compose drew and its sectors' word to the ground from afar
	seen map[camera.Camera]*sight
	// the sectors' words drawn last, and the image they are written in, a band each
	written []byte
	sectors *render.Image
	counts  [lod.Levels]int
	ranges  []render.IndexRange
	// a finer step's parts taken by the ranges its join holds them in, and the rest
	joinedIn []int
	loose    []*part
	shading  painter.Shading
	sea      painter.Sea
	opts     render.DrawMeshOptions
	own      map[string]any
	proj     []float32
	eye      []float32
	bend     []float32
	seeing   []float32
	hazeUp   []float32
	way      []float32
	tile     []float32
	word     []float32
	tint     []float32
	warmth   []float32
	bands    []float32
	detail   []float32
	pixel    []float32
	water    []float32
	persp    []float32
	reach    []float32
	shoal    []float32
	shallow  []float32
	depths   []float32
	under    []float32
	photo    []float32
	// the ground's shader this frame, of groundShaders
	shader *render.Shader
	// the level's sea's depths, made at the first draw; nil where it tells none
	deep     *render.Image
	deepMade bool
	// the cells' lines of the sectors drawn at the exact standard scale, by sector, those asked
	// to be made, the times the cells were laid anew they are of, and the lines' worker's
	// queues, made as it is first asked for
	lines    map[linesKey]*lines
	asked    map[linesKey]bool
	retold   uint64
	liner    sync.Once
	toLine   chan lining
	lineMade chan lining
	lineOwn  map[string]any
	lineOpts render.DrawMeshOptions
	// how the lines over the ground from afar look, and how they are drawn
	afarLook  painter.Lines
	afarOwn   map[string]any
	afarOpts  render.DrawMeshOptions
	afarSpans []render.InstanceRange
}

// sight is what a camera's Compose found: the meshes to draw and whether the water in each is
// alive, its sectors' word to the ground from afar and its grid of them, and whether any sector
// seen is left to the ground from afar; by sector the step from afar drawing it, from 1, and by
// step the meshes of its finer steps to draw and whether it draws any sector, the threshold
// its first step's scales are told from
type sight struct {
	parts      []*part
	alive      []bool
	lines      []*lines
	word       []byte
	cols, rows int
	side       float32
	afar       bool
	step       []byte
	stepParts  [][]*part
	stepped    []bool
	top        float32
	// the box of the sectors seen this frame and the last, least column and row and most; by
	// sector what the steps' bands were laid from (0 unseen, 255 drawn of its own, else its
	// step), the box they were laid over and whether this frame laid them anew
	box, was, marked [4]int
	marks            []byte
	relaid           bool
	// by finer step, its tiles as the frames look them up, and how many run across
	tiles    [][]tileLook
	tileCols []int
	counts   [lod.Levels]int
	// the tiles whose strategic meshes are read, and whether any is
	strategic [4]int
	coarse    bool
}

// tileLook is a tile of a finer step as a frame looked it up: the frame, its parts, whether they
// are read, it was asked for and its parts were taken
type tileLook struct {
	frame              uint64
	parts              []*part
	read, asked, taken bool
}

// noBox is the box of no sector
var noBox = [4]int{math.MaxInt, math.MaxInt, -1, -1}

// fresh has s find nothing yet over cells sectors and steps steps from afar: the word of them all
// and the steps cleared over the box seen last frame and a sector round, all else zero still
func (s *sight) fresh(cells, steps int) {
	if n := 4 * cells * (1 + steps); len(s.word) != n {
		s.word = make([]byte, n)
		s.step, s.marks = make([]byte, cells), make([]byte, cells)
		s.stepParts, s.stepped = make([][]*part, steps), make([]bool, steps+1)
		s.box, s.marked, s.tiles = noBox, noBox, nil
	}
	s.was = s.box
	s.rows4(s.round(s.was), func(from, to int) {
		clear(s.word[4*from : 4*to])
		clear(s.step[from:to])
	})
	s.box = noBox
	clear(s.stepped)
	for k := range s.stepParts {
		s.stepParts[k] = s.stepParts[k][:0]
	}
	s.parts, s.alive, s.lines = s.parts[:0], s.alive[:0], s.lines[:0]
	s.afar, s.counts = false, [lod.Levels]int{}
}

// round is box grown by a sector, within the grid; empty stays empty
func (s *sight) round(b [4]int) [4]int {
	if b[0] > b[2] {
		return b
	}
	return [4]int{max(b[0]-1, 0), max(b[1]-1, 0), min(b[2]+1, s.cols-1), min(b[3]+1, s.rows-1)}
}

// rows4 calls each with every row of box, the sectors from and to (past its last)
func (s *sight) rows4(b [4]int, each func(from, to int)) {
	for row := b[1]; row <= b[3] && b[0] <= b[2]; row++ {
		each(row*s.cols+b[0], row*s.cols+b[2]+1)
	}
}

// joined is the least box holding a and b
func joinedBox(a, b [4]int) [4]int {
	return [4]int{min(a[0], b[0]), min(a[1], b[1]), max(a[2], b[2]), max(a[3], b[3])}
}

var _ render.Direct = (*Renderer)(nil)

// NewRenderer draws g as cfg says.
func NewRenderer(g *Ground, cfg Config) *Renderer {
	return &Renderer{ground: g, cfg: cfg, seen: map[camera.Camera]*sight{},
		lines: map[linesKey]*lines{}, asked: map[linesKey]bool{}, afarLook: painter.DefaultLines}
}

// Levels is how many sectors the last frame drew at each level.
func (r *Renderer) Levels() [lod.Levels]int { return r.counts }

// Counts is how many tiles' meshes are read and how many are being read.
func (r *Renderer) Counts() (read, asked int) { return r.ground.count() }

// Compose asks for the opaque pass and for the meshes of every sector cam sees at the level
// it sees it, each drawn where it is read and the coarser in its place till then, one the frame
// budget's shift draws at L5 in its strategic mesh where that is read, and for the cells' lines
// over those it sees at the standard scale's exact level or closer, and for the lines over the
// ground from afar where it draws some.
func (r *Renderer) Compose(f *render.Frame, cam camera.Camera) {
	if r.cfg.Seen == nil {
		return
	}
	v := r.cfg.Seen(cam)
	if v == nil {
		return
	}
	grid := v.Grid()
	if grid == nil || grid.Len() == 0 {
		return
	}
	r.heightsTo(f)
	r.frame++
	key := camera.OriginOf(cam)
	s := r.seen[key]
	if s == nil {
		s = &sight{}
		r.seen[key] = s
	}
	s.cols = grid.Cols()
	s.rows = grid.Len() / s.cols
	b := grid.Box(0)
	s.side = b.BottomRight.X - b.TopLeft.X
	s.fresh(grid.Len(), len(r.ground.steps))
	s.top = grid.Ladder().Scales[lod.L4]
	r.ground.retire()
	r.ground.joinSteps(r.frame)
	_, _, lined := r.lined()
	r.takeLines()
	s.strategic, s.coarse = r.ground.strategic()
	r.see(s, v, lined)
	r.stepWords(s)
	r.neighbours(s)
	r.counts = s.counts
	if r.frame%60 == 0 && r.frame > forgetAfter {
		r.ground.forget(r.frame - forgetAfter)
		r.forgetLines(r.frame - forgetAfter)
	}
	f.DrawOpaque()
	if len(s.lines) > 0 || s.afar && r.ground.lined != nil {
		f.ReadGround()
		f.DrawAt(f.OnGround(lineLift))
	}
}

// see has s draw every sector v sees at its level, each as sector says
func (r *Renderer) see(s *sight, v *view.View, lined bool) {
	v.Sectors(func(i int, box geom.AABB, level lod.Level) {
		// at L5 by the frame budget's shift alone: the world sees it finer
		near := level == lod.L5 && r.strategic(s, box) && v.Unshifted(i) < lod.L5
		r.sector(s, i, box, level, v.Scale(i), near, lined)
	})
}

// sector has s draw the sector i, box, seen at level from scale: in its own mesh where that is
// read, the strategic one in its place till the standard one is, and at L5 where the world sees
// it near (shifted coarser by the frame budget), never asked for there; else in the ground from
// afar. Its cells' lines are laid where lined at L2 and closer; its water is alive short of L5,
// as the lattice's is.
func (r *Renderer) sector(s *sight, i int, box geom.AABB, level lod.Level, scale float32, near,
	lined bool) {
	s.word[4*i+1] = 255
	s.counts[level]++
	col, row := i%s.cols, i/s.cols
	s.box = [4]int{min(s.box[0], col), min(s.box[1], row), max(s.box[2], col),
		max(s.box[3], row)}
	if level >= lod.L5 {
		// the lattice draws a sector at L5 in its own lattice, coarser: the strategic mesh a
		// nearer look had read is its counterpart
		if near && r.take(box, true, false, false, s) {
			s.word[4*i] = 255
			return
		}
		r.fromAfar(s, i, box, scale)
		return
	}
	if r.take(box, level >= lod.L4, true, true, s) {
		s.word[4*i] = 255
		if lined && level <= lod.L2 {
			r.lineUp(s, box, false)
		}
		return
	}
	if level < lod.L4 && r.take(box, true, true, true, s) {
		s.word[4*i] = 255
		if lined && level <= lod.L2 {
			r.lineUp(s, box, true)
		}
		return
	}
	r.fromAfar(s, i, box, scale)
}

// fromAfar has s draw the sector i, box, in the ground from afar: in the step its scale asks
// for, the k-th where a world unit spans from s.top/2^k pixels up to twice that, the first over
// it and the coarsest under it, once that step's tiles there are read and asked for till they
// are; in the next coarser step read meanwhile, the coarsest always read
func (r *Renderer) fromAfar(s *sight, i int, box geom.AABB, scale float32) {
	s.afar = true
	n := len(r.ground.steps)
	if n == 0 {
		return
	}
	want := 1
	for limit := s.top / 2; want < n && (s.top <= 0 || scale < limit); limit /= 2 {
		want++
	}
	k := want
	for ; k < n && !r.takeAfar(s, k, box, k == want); k++ {
	}
	s.step[i], s.stepped[k] = byte(k), true
	// the lines over the ground from afar widen by how far the step drawn lies off the finest
	s.word[4*i+3] = byte(k)
}

// takeAfar adds the meshes of the finer step k of the tiles box meets to s's, those whose squares
// meet box, once every one of them is read; where asking, it asks for those not read
func (r *Renderer) takeAfar(s *sight, k int, box geom.AABB, asking bool) bool {
	g := r.ground
	if s.tiles == nil {
		s.tiles, s.tileCols = make([][]tileLook, len(g.steps)), make([]int, len(g.steps))
		for f := 1; f < len(g.steps); f++ {
			cols, rows := g.across(g.steps[f-1])
			s.tiles[f-1], s.tileCols[f-1] = make([]tileLook, cols*rows), cols
		}
	}
	const hair = 1e-3
	side := g.side * float32(int(1)<<g.steps[k-1])
	cols, tiles := s.tileCols[k-1], s.tiles[k-1]
	x0, y0 := int((box.TopLeft.X+hair)/side), int((box.TopLeft.Y+hair)/side)
	x1, y1 := int((box.BottomRight.X-hair)/side), int((box.BottomRight.Y-hair)/side)
	all := true
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if x < 0 || y < 0 || x >= cols || y*cols+x >= len(tiles) {
				all = false
				continue
			}
			e := &tiles[y*cols+x]
			if e.frame != r.frame {
				*e = tileLook{frame: r.frame}
				e.parts, e.read = g.meshesRead(unit{x, y, false, k}, r.frame)
			}
			if !e.read && asking && !e.asked {
				g.ask(unit{x, y, false, k})
				e.asked = true
			}
			all = all && e.read
		}
	}
	if !all {
		return false
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			// a tile's parts are taken once a frame, whatever sectors of it ask
			if e := &tiles[y*cols+x]; !e.taken {
				e.taken = true
				for _, p := range e.parts {
					if p.taken != r.frame {
						p.taken = r.frame
						s.stepParts[k-1] = append(s.stepParts[k-1], p)
					}
				}
			}
		}
	}
	return true
}

// stepWords lays a word of the sectors for each step from afar after the word of them all,
// where what they are laid from changed since they were last: a sector seen and drawn in that
// step as drawn of no mesh of its own, every other one seen as drawn of its own, those beside
// one of the step's telling so, so each step's ground stands in its sectors and a band into
// their neighbours
func (r *Renderer) stepWords(s *sight) {
	ways := [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	cells := s.cols * s.rows
	changed := s.box != s.marked
	s.rows4(joinedBox(s.box, s.marked), func(from, to int) {
		for i := from; i < to; i++ {
			mark := s.step[i]
			switch {
			case s.word[4*i+1] == 0:
				mark = 0
			case mark == 0:
				mark = 255
			}
			if s.marks[i] != mark {
				s.marks[i], changed = mark, true
			}
		}
	})
	if s.relaid = changed; !changed {
		return
	}
	for k := 1; k < len(s.stepped); k++ {
		band := s.word[4*cells*k : 4*cells*(k+1)]
		s.rows4(s.round(s.marked), func(from, to int) { clear(band[4*from : 4*to]) })
	}
	s.marked = s.box
	for k := 1; k < len(s.stepped); k++ {
		if !s.stepped[k] {
			continue
		}
		band := s.word[4*cells*k : 4*cells*(k+1)]
		s.rows4(s.box, func(from, to int) {
			for i := from; i < to; i++ {
				if s.word[4*i+1] == 0 {
					continue
				}
				band[4*i+1] = 255
				if s.step[i] != byte(k) {
					band[4*i], band[4*i+2] = 255, 255
				}
			}
		})
		s.rows4(s.box, func(from, to int) {
			for i := from; i < to; i++ {
				if s.step[i] != byte(k) {
					continue
				}
				x, y := i%s.cols, i/s.cols
				for b, d := range ways {
					// the neighbour j has i the other way round from it: its bit cleared
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || ny < 0 || nx >= s.cols || ny >= s.rows {
						continue
					}
					j := ny*s.cols + nx
					band[4*j+2] &^= 1 << opposite[b]
				}
			}
		})
	}
}

// opposite is, for each of the eight ways a neighbour lies (W E N S NW NE SW SE), the way back
var opposite = [8]int{1, 0, 3, 2, 7, 6, 5, 4}

// strategic says whether the tiles box meets lie within those whose strategic meshes are read
func (r *Renderer) strategic(s *sight, box geom.AABB) bool {
	side, b := r.ground.side, s.strategic
	return s.coarse && int(box.BottomRight.X/side) >= b[0] && int(box.TopLeft.X/side) <= b[2] &&
		int(box.BottomRight.Y/side) >= b[1] && int(box.TopLeft.Y/side) <= b[3]
}

// take adds the meshes of the scale coarse or not of the tiles box meets to s's, those whose
// squares meet box, their water alive or not, once every one of them is read; where asking, it
// asks for those not read, and is false till they are
func (r *Renderer) take(box geom.AABB, coarse, asking, alive bool, s *sight) bool {
	g := r.ground
	const hair = 1e-3
	x0, y0 := int((box.TopLeft.X+hair)/g.side), int((box.TopLeft.Y+hair)/g.side)
	x1, y1 := int((box.BottomRight.X-hair)/g.side), int((box.BottomRight.Y-hair)/g.side)
	all := true
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if u := (unit{x, y, coarse, 0}); g.meshesOf(u, r.frame) == nil {
				if !asking {
					return false
				}
				g.ask(u)
				all = false
			}
		}
	}
	if !all {
		return false
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for _, p := range g.meshesOf(unit{x, y, coarse, 0}, r.frame) {
				if meets(p.square, box) && p.taken != r.frame {
					p.taken = r.frame
					s.parts = append(s.parts, p)
					s.alive = append(s.alive, alive)
				}
			}
		}
	}
	return true
}

func meets(a, b geom.AABB) bool {
	return a.TopLeft.X < b.BottomRight.X && a.BottomRight.X > b.TopLeft.X &&
		a.TopLeft.Y < b.BottomRight.Y && a.BottomRight.Y > b.TopLeft.Y
}

// neighbours tells each sector in the word of them all which of its eight neighbours are drawn
// of their own, those off the world as though they were
func (r *Renderer) neighbours(s *sight) {
	ways := [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	for y := max(s.box[1], 0); y <= s.box[3]; y++ {
		for x := max(s.box[0], 0); x <= s.box[2]; x++ {
			i := y*s.cols + x
			if s.word[4*i] == 0 || s.word[4*i+1] == 0 {
				continue
			}
			var bits byte
			for k, d := range ways {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= s.cols || ny >= s.rows ||
					s.word[4*(ny*s.cols+nx)] != 0 {
					bits |= 1 << k
				}
			}
			s.word[4*i+2] = bits
		}
	}
}

// Draw draws the meshes cam's Compose took into the target, their water alive where they were
// taken so, and the ground from afar, its water still, where any sector seen is left to it,
// under the frame's uniforms u; among what is seen through, the cells' lines over them and the
// lines of the roads and the open water over the ground from afar.
func (r *Renderer) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	if t.Pass == render.SeeThrough {
		r.drawLines(t, cam)
		r.drawAfar(t, cam, u)
		return
	}
	s := r.seen[camera.OriginOf(cam)]
	if t.Screen == nil || t.Depth == nil || s == nil || r.cfg.Kinds == nil {
		return
	}
	kinds, copies := r.cfg.Kinds()
	if kinds == nil {
		return
	}
	rays, ok := cam.(camera.Rays)
	if !ok {
		return
	}
	field, ok := rays.Rays()
	if !ok {
		return
	}
	w, h := cam.Viewport()
	tr, ok := camera.SceneTransform(field, w, h)
	if !ok {
		return
	}
	r.uniforms(cam, tr, u, copies != nil)
	// in shown pixels: a layer or a frame drawn at a lower resolution moves no detail
	r.pixel[0] = pixelOf(field, w, h) * camera.ResolutionOf(cam)
	r.persp[0] = 0
	if field.DDX != ([3]float32{}) || field.DDY != ([3]float32{}) {
		r.persp[0] = 1
	}
	var photo *render.Image
	r.photo[0], r.photo[1] = 0, 0
	if r.cfg.Photo != nil {
		if photo = r.cfg.Photo(); photo != nil {
			b := photo.Bounds()
			r.photo[0] = float32(b.Dx()) / r.ground.level.Width
			r.photo[1] = float32(b.Dy()) / r.ground.level.Height
		}
	}
	r.opts.Images = [4]*render.Image{kinds, nil, photo, r.depthsImage()}
	far, close := 0, 0
	if r.cfg.Far != nil && r.cfg.Far() {
		far = 1
	}
	if r.cfg.Close != nil && r.cfg.Close() {
		close = 1
	}
	r.shader = groundShaders[far][close]
	// the kinds' details as the lattice reads them (painter's Sheet)
	if copies != nil {
		r.opts.Uniforms["GroundDetail"] = copies
	} else {
		delete(r.opts.Uniforms, "GroundDetail")
	}
	r.depths[0], r.depths[1] = 0, 0
	if sea := r.ground.level.Sea; sea != nil {
		r.depths[0], r.depths[1] = sea.Pixel, sea.Step*255
	}
	hole, holed := camera.Inner(cam)
	r.opts.Depth, r.opts.WriteDepth = t.Depth, true
	r.word[3] = 0
	for i, p := range s.parts {
		r.water[0] = 0
		if s.alive[i] {
			r.water[0] = 1
		}
		r.draw(t, tr, p, w, h, hole, holed)
	}
	if !s.afar {
		return
	}
	r.water[0] = 0
	r.write(s)
	r.word[0], r.word[1], r.word[2], r.word[3] = float32(s.cols), float32(s.rows), s.side, 1
	n := len(r.ground.steps)
	for k := 1; k <= n; k++ {
		if !s.stepped[k] {
			continue
		}
		r.opts.Images[1] = r.band(s, k)
		if k < n {
			r.drawStep(t, tr, s, k, w, h, hole, holed)
		} else if j := r.ground.afar; j != nil {
			r.drawJoined(t, tr, j, w, h, hole, holed)
		} else {
			for _, p := range r.ground.far {
				r.draw(t, tr, p, w, h, hole, holed)
			}
		}
	}
	r.opts.Images[1] = nil
}

// band is the image of s's sectors' word b: 0 that of them all, k that of the k-th step from afar
func (r *Renderer) band(s *sight, b int) *render.Image {
	return r.sectors.SubImage(image.Rect(0, b*s.rows, s.cols, (b+1)*s.rows))
}

// drawStep draws the finer step k's parts s took: those its join holds in one draw of the ranges
// cam shows, the rest each of its own
func (r *Renderer) drawStep(t render.Target, tr camera.Transform, s *sight, k int, w, h float32,
	hole camera.Window, holed bool) {
	j := &r.ground.joins[k]
	var loose []*part
	r.joinedIn, loose = j.pieces(s.stepParts[k-1], r.joinedIn[:0], r.loose[:0])
	r.loose = loose
	for _, p := range loose {
		r.draw(t, tr, p, w, h, hole, holed)
	}
	if len(r.joinedIn) == 0 {
		return
	}
	slices.Sort(r.joinedIn)
	r.ranges = r.ranges[:0]
	for _, i := range r.joinedIn {
		g := j.joined.ranges[i]
		if g.count == 0 || !tr.Shows(g.reach, 0, g.low-1, g.high+1, w, h, hole, holed) {
			continue
		}
		if n := len(r.ranges); n > 0 && r.ranges[n-1].First+r.ranges[n-1].Count == g.first {
			r.ranges[n-1].Count += g.count
			continue
		}
		r.ranges = append(r.ranges, render.IndexRange{First: g.first, Count: g.count})
	}
	if len(r.ranges) == 0 {
		return
	}
	copy(r.tile, j.joined.tile[:])
	r.opts.Mesh, r.opts.Ranges = j.joined.vertices, r.ranges
	t.Screen.DrawMesh(j.joined.drawn, r.shader, &r.opts)
	r.opts.Ranges = nil
}

// drawJoined draws the ranges of j cam shows, in one draw
func (r *Renderer) drawJoined(t render.Target, tr camera.Transform, j *joined, w, h float32,
	hole camera.Window, holed bool) {
	r.ranges = r.ranges[:0]
	for _, g := range j.ranges {
		if g.count == 0 || !tr.Shows(g.reach, 0, g.low-1, g.high+1, w, h, hole, holed) {
			continue
		}
		if n := len(r.ranges); n > 0 && r.ranges[n-1].First+r.ranges[n-1].Count == g.first {
			r.ranges[n-1].Count += g.count
			continue
		}
		r.ranges = append(r.ranges, render.IndexRange{First: g.first, Count: g.count})
	}
	if len(r.ranges) == 0 {
		return
	}
	copy(r.tile, j.tile[:])
	r.opts.Mesh, r.opts.Ranges = j.vertices, r.ranges
	t.Screen.DrawMesh(j.drawn, r.shader, &r.opts)
	r.opts.Ranges = nil
}

func (r *Renderer) draw(t render.Target, tr camera.Transform, p *part, w, h float32,
	hole camera.Window, holed bool) {
	if len(p.indices) == 0 || !tr.Shows(p.reach, 0, p.low-1, p.high+1, w, h, hole, holed) {
		return
	}
	copy(r.tile, p.tile[:])
	vertices, indices := p.gpu()
	r.opts.Mesh = vertices
	t.Screen.DrawMesh(indices, r.shader, &r.opts)
}

// write lays s's sectors' words in the image the ground from afar reads, each below the one
// before: the rows of the boxes seen this frame and the last where they changed, the steps'
// where they were laid anew
func (r *Renderer) write(s *sight) {
	bands := len(s.stepped)
	whole := false
	if r.sectors != nil {
		b := r.sectors.Bounds()
		if b.Dx() != s.cols || b.Dy() != s.rows*bands {
			r.sectors, r.written = nil, nil
		}
	}
	if r.sectors == nil {
		r.sectors = render.NewImage(s.cols, s.rows*bands)
		r.written, whole = make([]byte, len(s.word)), true
	}
	size, row := 4*s.cols*s.rows, 4*s.cols
	rows := s.round(joinedBox(s.box, s.was))
	if whole {
		rows = [4]int{0, 0, s.cols - 1, s.rows - 1}
	}
	if rows[0] > rows[2] {
		return
	}
	for b := range bands {
		if b > 0 && !s.relaid && !whole {
			continue
		}
		from, to := size*b+row*rows[1], size*b+row*(rows[3]+1)
		if now, was := s.word[from:to], r.written[from:to]; whole || string(now) != string(was) {
			r.sectors.SubImage(image.Rect(0, b*s.rows+rows[1], s.cols, b*s.rows+rows[3]+1)).
				WritePixels(now)
			copy(was, now)
		}
	}
}

// SetShading styles the light on the ground as s says.
func (r *Renderer) SetShading(s painter.Shading) { r.shading = s }

// SetSea styles the sea as s says: how far off the shore its swell turns to it and the
// shallows it turns to as deep as the level tells it lies.
func (r *Renderer) SetSea(s painter.Sea) { r.sea = s }

func (r *Renderer) uniforms(cam camera.Camera, tr camera.Transform, u render.Uniforms,
	detailed bool) {
	if r.own == nil {
		r.proj, r.eye, r.bend = make([]float32, 16), make([]float32, 3), make([]float32, 1)
		r.seeing, r.hazeUp, r.way = make([]float32, 1), make([]float32, 1), make([]float32, 3)
		r.tile, r.word = make([]float32, 4), make([]float32, 4)
		r.tint, r.warmth = make([]float32, 3), make([]float32, 1)
		r.bands, r.detail = make([]float32, 1), make([]float32, 1)
		r.pixel, r.water, r.persp = make([]float32, 1), make([]float32, 1), make([]float32, 1)
		r.reach, r.shoal, r.shallow = make([]float32, 1), make([]float32, 1), make([]float32, 3)
		r.depths, r.under = make([]float32, 2), make([]float32, 4)
		r.photo = make([]float32, 2)
		r.own = map[string]any{
			"MeshViewProj":    r.proj,
			"MeshEye":         r.eye,
			"MeshBend":        r.bend,
			"Visibility":      r.seeing,
			"MeshHazeUp":      r.hazeUp,
			"MeshHazeWay":     r.way,
			"MeshTile":        r.tile,
			"MeshSectors":     r.word,
			"ShadowTint":      r.tint,
			"Warmth":          r.warmth,
			"Bands":           r.bands,
			"DetailPx":        r.detail,
			"MeshPixel":       r.pixel,
			"MeshWater":       r.water,
			"MeshPerspective": r.persp,
			"MeshShoreReach":  r.reach,
			"MeshShoal":       r.shoal,
			"MeshShallows":    r.shallow,
			"MeshSea":         r.depths,
			"MeshUnder":       r.under,
			"MeshPhoto":       r.photo,
		}
		r.opts.Uniforms = map[string]any{}
	}
	u.Into(r.opts.Uniforms)
	r.detail[0] = 0
	if detailed {
		r.detail[0] = painter.DetailPx
	}
	var ambience render.Light
	copy(ambience[:], u.Get("Ambience"))
	under := r.cfg.Under
	burns := render.Shelter{ByDay: under.ByDay}.Burns(ambience)
	for i, c := range under.Lamp {
		r.under[i] = c * burns
	}
	r.under[3] = under.Sky
	r.bands[0], r.warmth[0] = float32(r.shading.Bands), r.shading.Warmth
	r.reach[0], r.shoal[0] = r.sea.Reach, r.sea.Shoal
	s := r.sea.Shallows
	r.shallow[0], r.shallow[1], r.shallow[2] = float32(s.R)/255, float32(s.G)/255, float32(s.B)/255
	r.tint[0], r.tint[1], r.tint[2] = 1, 1, 1
	if c := r.shading.ShadowTint; c != (color.RGBA{}) {
		r.tint[0], r.tint[1], r.tint[2] = float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
	}
	copy(r.proj, tr.M[:])
	copy(r.eye, tr.Eye[:])
	r.bend[0] = tr.Bend
	var way [3]float32
	r.seeing[0], r.hazeUp[0] = 0, 0
	if r.cfg.Air != nil {
		hazed := r.cfg.Hazed != nil && r.cfg.Hazed()
		r.seeing[0], r.hazeUp[0], way = r.cfg.Air().Seen(cam, hazed)
	}
	copy(r.way, way[:])
	for name, v := range r.own {
		r.opts.Uniforms[name] = v
	}
}

// pixelOf is the world units a pixel of f, a viewport w by h, spans square to its lines of
// sight where they are drawn at a clip w of 1: everywhere in a parallel camera, at a unit of
// depth in a perspective, square to its middle line of sight.
func pixelOf(f camera.RayField, w, h float32) float32 {
	if f.DDX == ([3]float32{}) && f.DDY == ([3]float32{}) {
		return max(across(f.DX, f.Dir), across(f.DY, f.Dir))
	}
	var ahead [3]float32
	for i := range 3 {
		ahead[i] = f.Dir[i] + w/2*f.DDX[i] + h/2*f.DDY[i]
	}
	return max(across(f.DDX, ahead), across(f.DDY, ahead))
}

// across is the length of a's part square to the way d
func across(a, d [3]float32) float32 {
	k := float32(0)
	if dd := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]; dd > 0 {
		k = (a[0]*d[0] + a[1]*d[1] + a[2]*d[2]) / dd
	}
	var s float32
	for i := range 3 {
		v := a[i] - k*d[i]
		s += v * v
	}
	return f32.Sqrt(s)
}

// depthsImage is the level's sea's depths as an image, a value in red, made once; nil where
// the level tells none
func (r *Renderer) depthsImage() *render.Image {
	if r.deepMade {
		return r.deep
	}
	r.deepMade = true
	sea := r.ground.level.Sea
	if sea == nil {
		return nil
	}
	pix := make([]byte, 4*len(sea.Values))
	for i, v := range sea.Values {
		pix[4*i], pix[4*i+3] = v, 255
	}
	r.deep = render.NewImage(sea.Columns, sea.Rows)
	r.deep.SubImage(image.Rect(0, 0, sea.Columns, sea.Rows)).WritePixels(pix)
	return r.deep
}

// heightsTo hands the frame the ground's heights off its Lattice, the image written anew only
// as the far tiles change: what reads the ground's heights reads them over a map's own cells too
func (r *Renderer) heightsTo(f *render.Frame) {
	cols, rows, cell, heights := r.ground.Lattice()
	if cols < 2 || rows < 2 {
		return
	}
	if v := r.ground.FarChanges() + 1; r.heights == nil || r.heightsAt != v {
		if r.heights == nil || r.heights.Bounds().Dx() != cols || r.heights.Bounds().Dy() != rows {
			if r.heights != nil {
				r.heights.Deallocate()
			}
			r.heights = render.NewImage(cols, rows)
		}
		r.heightsAt = v
		low, high := float32(math.Inf(1)), float32(math.Inf(-1))
		for _, h := range heights {
			low, high = min(low, h), max(high, h)
		}
		r.low, r.span = low, max(high-low, 1)
		r.encoded = r.encoded[:0]
		for _, h := range heights {
			e := uint32(min(max((h-r.low)/r.span, 0), 1)*65535 + 0.5)
			r.encoded = append(r.encoded, byte(e>>8), byte(e&255), 0, 255)
		}
		r.heights.WritePixels(r.encoded)
	}
	f.GroundHeights(render.GroundHeights{Image: r.heights, Corners: [2]int{cols, rows}, Cell: cell,
		Low: r.low, Span: r.span})
}
