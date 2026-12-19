package mesh

import (
	"cmp"
	"fmt"
	"log"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/render"
)

// Ground is a level's ground as its tiles keep it drawn ahead (board/mapfile's ground.bin): its
// meshes read on workers of their own as the frames ask for them, the ground from afar's
// coarsest step all read as it is made, and the ground's height anywhere through the finest
// mesh read there. Safe for concurrent use.
type Ground struct {
	level      *mapfile.File
	side       float32
	cols, rows int
	// the tiers keeping the ground from afar, a step each, the finest first, how far each lies
	// off the map at the most and a coarser one off the finest, and the meshes of the coarsest
	steps  []int
	strays []float32
	stray  float32
	far    []*part
	// by finer step, from 1: how many times its tiles read changed, and its tiles read joined
	changes []uint64
	joins   []stepJoin
	// the ground from afar in one mesh, drawn by the ranges of its tiles; nil where its
	// vertices cannot be told from one corner and base
	afar      *joined
	low, high float32
	// the land within the level's coastlines, nil where it tells none: the ground from afar
	// stands on points too sparse to end at a coastline
	land *mapfile.Land
	// the lines of the roads and the open water over the ground from afar; nil none
	lined *afarLines

	mu sync.Mutex
	// the tiles' meshes read, a tile's at the standard scale or the strategic one each, those
	// asked for and not read yet, and those that failed, never asked again
	read   map[unit]*meshes
	asked  map[unit]bool
	broken map[unit]bool
	jobs   chan unit
	// the heights found lately, by a hash of the place, while the meshes read stay as they
	// were (reading counts each change): a unit's place is asked for by several passes a
	// tick, a cell's middle by every unit stepping by it
	found   [foundSlots]found
	reading uint32
	// the tiles told anew while the game runs, read in place of the level's own, and how many
	// times each was, so a reading begun before is not kept; the meshes they stand in for, let
	// go of their GPU's buffers as the next frame begins, and the coarsest step's tiles' meshes
	// waiting for it
	patched map[tileAt]*mapfile.Ground
	patches map[tileAt]uint64
	retired []*part
	farNew  map[tileAt][]*part
	// the lines from afar of the overview's tiles told anew, not drawn yet
	linesNew map[[2]int][]mapfile.LinePiece
	// how many times the coarsest step's tiles were told anew, and the lattice sampled off it
	// as it stood then (Lattice)
	farChanges uint64
	sampled    sampled
}

// a lattice sampled off the ground from afar: its corners a side, how far apart, the heights
// row by row and the count of the far tiles' changes it holds
type sampled struct {
	cols, rows int
	cell       float32
	heights    []float32
	at         uint64
}

// latticeCells is how many cells the longer side of a level's Lattice runs in at the most.
const latticeCells = 512

// Lattice is the ground's heights over a square lattice from the level's origin, its longer
// side latticeCells cells, as its coarsest step from afar tells them: the same wherever the
// cameras look, sampled anew only as its tiles are told anew (FarChanges). Not to be changed.
func (g *Ground) Lattice() (cols, rows int, cell float32, heights []float32) {
	g.mu.Lock()
	if s := g.sampled; s.heights != nil && s.at == g.farChanges {
		g.mu.Unlock()
		return s.cols, s.rows, s.cell, s.heights
	}
	far, at := g.far, g.farChanges
	g.mu.Unlock()
	w, h := g.level.Width, g.level.Height
	cell = max(w, h) / latticeCells
	cols, rows = int(f32.Ceil(w/cell))+1, int(f32.Ceil(h/cell))+1
	// the far tiles' parts by the tile they cover, its side the coarsest tier's
	side := g.side
	if len(g.steps) > 0 {
		side *= float32(int(1) << g.steps[len(g.steps)-1])
	}
	byTile := map[[2]int][]*part{}
	for _, p := range far {
		k := [2]int{p.from.col, p.from.row}
		byTile[k] = append(byTile[k], p)
	}
	heights = make([]float32, 0, cols*rows)
	for j := range rows {
		for i := range cols {
			q := geom.NewVec(min(float32(i)*cell, w-1e-3), min(float32(j)*cell, h-1e-3))
			hq := float32(0)
			if g.land == nil || g.land.Holds(q) {
				for _, p := range byTile[[2]int{int(q.X / side), int(q.Y / side)}] {
					if within(p.square, q) {
						hq, _ = p.heightAt(q)
						break
					}
				}
			}
			heights = append(heights, hq)
		}
	}
	g.mu.Lock()
	if g.farChanges == at {
		g.sampled = sampled{cols: cols, rows: rows, cell: cell, heights: heights, at: at}
	}
	g.mu.Unlock()
	return cols, rows, cell, heights
}

// FarChanges counts the times the coarsest step from afar was told anew.
func (g *Ground) FarChanges() uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.farChanges
}

// tileAt is a tile of a tier at a column and row
type tileAt struct{ tier, col, row int }

// foundSlots is how many heights a Ground keeps found, by foundBits of a hash of the place
const (
	foundBits  = 13
	foundSlots = 1 << foundBits
)

// found is a place, by its bits, the height found there and the meshes read it was found
// through, by their count of changes
type found struct {
	x, y    uint32
	reading uint32
	height  float32
	filled  bool
}

// unit is a tile's meshes drawn at a level of the standard scale, or at one of the strategic:
// a mesh drawn at both is in both; or a tile's of a step of the ground from afar, from 1
type unit struct {
	col, row int
	coarse   bool
	afar     int
}

// meshes are the meshes of a unit read, and the frame they were last drawn in
type meshes struct {
	parts []*part
	used  uint64
}

// part is a mesh read: what the GPU draws and what a height is read through
type part struct {
	from      tileAt
	square    geom.AABB
	reach     geom.AABB
	low, high float32
	// the tile's origin, a height's step and the mesh's base: the vertices' frame
	tile     [4]float32
	words    []uint32
	indices  []uint32
	vertices *render.Vertices
	drawn    *render.Indices
	// the Compose that last took it to be drawn, so a frame takes it once
	taken uint64
	// the triangles by the squares of their reach, made as a height is first read through it
	once    sync.Once
	buckets buckets
}

// New is the ground the tiles of level keep, the ground from afar's coarsest step read whole on
// every processor; a level whose tiles keep none, or keep it in another format, is refused.
func New(level *mapfile.File) (*Ground, error) {
	if _, ok, err := level.GroundKept(); err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("topography: the level's tiles keep no ground drawn ahead")
		}
		return nil, err
	}
	side, _ := level.Tiled()
	g := &Ground{level: level, side: side, cols: int(f32.Ceil(level.Width / side)),
		rows: int(f32.Ceil(level.Height / side)), read: map[unit]*meshes{},
		asked: map[unit]bool{}, broken: map[unit]bool{}, jobs: make(chan unit, 4096),
		steps: level.AfarTiers(), strays: level.AfarTolerances(),
		patched: map[tileAt]*mapfile.Ground{}, patches: map[tileAt]uint64{},
		farNew: map[tileAt][]*part{}}
	g.changes, g.joins = make([]uint64, len(g.steps)), make([]stepJoin, len(g.steps))
	for _, t := range g.strays[min(1, len(g.strays)):] {
		g.stray = max(g.stray, t+g.strays[0])
	}
	var fc, fr, tier int
	if len(g.steps) > 0 {
		tier = g.steps[len(g.steps)-1]
		fc, fr = g.across(tier)
	}
	tiles := make([][]*part, fc*fr)
	errs := make([]error, len(tiles))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				tiles[i], errs[i] = g.parts(tier, i%fc, i/fc, func(*mapfile.GroundMesh) bool {
					return true
				})
			}
		})
	}
	for i := range tiles {
		next <- i
	}
	close(next)
	wg.Wait()
	g.low, g.high = float32(math.MaxFloat32), -float32(math.MaxFloat32)
	for i, t := range tiles {
		if errs[i] != nil {
			return nil, errs[i]
		}
		for _, p := range t {
			g.far = append(g.far, p)
			g.low, g.high = min(g.low, p.low), max(g.high, p.high)
		}
	}
	if len(g.far) == 0 {
		g.low, g.high = 0, 0
	}
	g.afar = join(g.far, geom.NewVec(f32.Round(level.Width/2), f32.Round(level.Height/2)))
	var err error
	if g.land, err = level.Land(); err != nil {
		return nil, err
	}
	lc, lr := g.across(mapfile.Overview)
	if g.lined, err = linesOf(level, lc, lr); err != nil {
		return nil, err
	}
	for range max(runtime.GOMAXPROCS(0)/2, 1) {
		go g.work()
	}
	return g, nil
}

// across is how many tiles of a tier run across the level and down it
func (g *Ground) across(tier int) (cols, rows int) {
	side := g.side * float32(int(1)<<tier)
	return int(f32.Ceil(g.level.Width / side)), int(f32.Ceil(g.level.Height / side))
}

// Span is the lowest and the highest the ground from afar lies.
func (g *Ground) Span() (low, high float32) { return g.low, g.high }

// HeightAt is the ground's height at p through the finest mesh read there: a tile's mesh of
// the standard scale, of the strategic one, or of the finest step of the ground from afar; 0
// where none lies.
func (g *Ground) HeightAt(p geom.Vec) float32 {
	bx, by := math.Float32bits(p.X), math.Float32bits(p.Y)
	slot := &g.found[(bx*0x9e3779b1^by*0x85ebca77)>>(32-foundBits)]
	g.mu.Lock()
	if f := *slot; f.filled && f.x == bx && f.y == by && f.reading == g.reading {
		g.mu.Unlock()
		return f.height
	}
	reading := g.reading
	g.mu.Unlock()
	h := g.heightAt(p)
	g.mu.Lock()
	if g.reading == reading {
		*slot = found{x: bx, y: by, reading: reading, height: h, filled: true}
	}
	g.mu.Unlock()
	return h
}

func (g *Ground) heightAt(p geom.Vec) float32 {
	col, row := int(p.X/g.side), int(p.Y/g.side)
	g.mu.Lock()
	var best *part
	for _, coarse := range [2]bool{false, true} {
		if m := g.read[unit{col, row, coarse, 0}]; m != nil && best == nil {
			for _, q := range m.parts {
				if within(q.square, p) {
					best = q
					break
				}
			}
		}
	}
	g.mu.Unlock()
	if best != nil {
		if h, ok := best.heightAt(p); ok {
			return h
		}
	}
	// the sea past a coastline lies at zero, where the ground from afar leans on out over it
	if g.land != nil && !g.land.Holds(p) {
		return 0
	}
	best = nil
	g.mu.Lock()
	far := g.far
	for k := 1; k < len(g.steps) && best == nil; k++ {
		side := g.side * float32(int(1)<<g.steps[k-1])
		if m := g.read[unit{int(p.X / side), int(p.Y / side), false, k}]; m != nil {
			for _, q := range m.parts {
				if within(q.square, p) {
					best = q
					break
				}
			}
		}
	}
	g.mu.Unlock()
	if best != nil {
		if h, ok := best.heightAt(p); ok {
			return h
		}
	}
	for _, q := range far {
		if within(q.square, p) {
			h, _ := q.heightAt(p)
			return h
		}
	}
	return 0
}

// heightIn is the ground's height at p in the sector box, as its mesh of the strategic scale
// tells it or not as coarse says, where that is read; the finest read there where it is not.
func (g *Ground) heightIn(box geom.AABB, coarse bool, p geom.Vec) float32 {
	col, row := int((box.TopLeft.X+1e-3)/g.side), int((box.TopLeft.Y+1e-3)/g.side)
	g.mu.Lock()
	var in *part
	if m := g.read[unit{col, row, coarse, 0}]; m != nil {
		for _, q := range m.parts {
			if meets(q.square, box) && within(q.square, p) {
				in = q
				break
			}
		}
	}
	g.mu.Unlock()
	if in != nil {
		if h, ok := in.heightAt(p); ok {
			return h
		}
	}
	return g.HeightAt(p)
}

func within(b geom.AABB, p geom.Vec) bool {
	return p.X >= b.TopLeft.X && p.X < b.BottomRight.X && p.Y >= b.TopLeft.Y &&
		p.Y < b.BottomRight.Y
}

// ask has the meshes of u read, unless they are, are being read or failed to be
func (g *Ground) ask(u unit) {
	cols, rows := g.cols, g.rows
	if u.afar > 0 {
		cols, rows = g.across(g.steps[u.afar-1])
	}
	if u.col < 0 || u.row < 0 || u.col >= cols || u.row >= rows {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.read[u] != nil || g.asked[u] || g.broken[u] {
		return
	}
	select {
	case g.jobs <- u:
		g.asked[u] = true
	default: // full: asked again by a later frame
	}
}

// meshesOf is the meshes of u read, nil where they are not yet, marked drawn in frame
func (g *Ground) meshesOf(u unit, frame uint64) []*part {
	g.mu.Lock()
	defer g.mu.Unlock()
	m := g.read[u]
	if m == nil {
		return nil
	}
	m.used = frame
	return m.parts
}

// meshesRead is the meshes of u read and whether they are, marked drawn in frame
func (g *Ground) meshesRead(u unit, frame uint64) ([]*part, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	m := g.read[u]
	if m == nil {
		return nil, false
	}
	m.used = frame
	return m.parts, true
}

// strategic is the box of tiles whose meshes at the strategic scale are read, the least column
// and row and the most, whole; false none is
func (g *Ground) strategic() (box [4]int, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for u := range g.read {
		if !u.coarse || u.afar > 0 {
			continue
		}
		if !ok {
			box, ok = [4]int{u.col, u.row, u.col, u.row}, true
			continue
		}
		box = [4]int{min(box[0], u.col), min(box[1], u.row), max(box[2], u.col),
			max(box[3], u.row)}
	}
	return box, ok
}

// forget lets go of the meshes not drawn since frame, their GPU's buffers released
func (g *Ground) forget(frame uint64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for u, m := range g.read {
		if m.used < frame {
			for _, p := range m.parts {
				p.release()
			}
			delete(g.read, u)
			g.reading++
			if u.afar > 0 && u.afar < len(g.steps) {
				g.changes[u.afar]++
			}
		}
	}
}

// joinEvery is how many frames a finer step's join stands at the least before it is made anew
const joinEvery = 30

// stepJoin is a finer step's tiles read as one mesh: the step's changes it was made of, the frame
// it was made in, each part's range in it and the bytes it keeps on the GPU; none where its
// vertices cannot be told from one corner and base
type stepJoin struct {
	joined  *joined
	ranges  map[*part]int
	changes uint64
	made    uint64
	bytes   int
}

// joinSteps makes anew the join of each finer step whose tiles read changed since it was made,
// once it has stood joinEvery frames, its parts' own GPU buffers and the old join's let go
func (g *Ground) joinSteps(frame uint64) {
	corner := geom.NewVec(f32.Round(g.level.Width/2), f32.Round(g.level.Height/2))
	for k := 1; k < len(g.steps); k++ {
		j := &g.joins[k]
		g.mu.Lock()
		changes := g.changes[k]
		if changes == j.changes || frame < j.made+joinEvery {
			g.mu.Unlock()
			continue
		}
		var parts []*part
		for u, m := range g.read {
			if u.afar == k {
				parts = append(parts, m.parts...)
			}
		}
		g.mu.Unlock()
		slices.SortFunc(parts, func(a, b *part) int {
			return cmp.Or(cmp.Compare(a.square.TopLeft.Y, b.square.TopLeft.Y),
				cmp.Compare(a.square.TopLeft.X, b.square.TopLeft.X))
		})
		j.release()
		*j = stepJoin{changes: changes, made: frame}
		if j.joined = join(parts, corner); j.joined == nil {
			continue
		}
		j.ranges = make(map[*part]int, len(parts))
		for i, p := range parts {
			j.ranges[p] = i
			p.release()
		}
		j.bytes = 4 * (j.joined.words + j.joined.indices)
	}
}

// release lets go of j's GPU buffers
func (j *stepJoin) release() {
	if j.joined != nil {
		j.joined.vertices.Release()
		j.joined.drawn.Release()
		j.joined = nil
	}
}

// pieces are, of the parts taken, the ranges of j's mesh of those it joins and those it does not
func (j *stepJoin) pieces(taken []*part, in []int, loose []*part) ([]int, []*part) {
	for _, p := range taken {
		if i, ok := j.ranges[p]; ok && j.joined != nil {
			in = append(in, i)
		} else {
			loose = append(loose, p)
		}
	}
	return in, loose
}

// count is how many units of meshes are read and asked for
func (g *Ground) count() (read, asked int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.read), len(g.asked)
}

func (g *Ground) work() {
	for u := range g.jobs {
		at := g.tileOf(u)
		g.mu.Lock()
		patches := g.patches[at]
		g.mu.Unlock()
		parts, err := g.parts(at.tier, at.col, at.row, u.takes)
		g.mu.Lock()
		delete(g.asked, u)
		if g.patches[at] != patches {
			// told anew while it was read: asked again by a later frame
			g.mu.Unlock()
			continue
		}
		if err != nil {
			g.broken[u] = true
			log.Printf("topography: the ground from afar stands for a tile's: %v", err)
		} else {
			g.read[u] = &meshes{parts: parts}
			g.reading++
			if u.afar > 0 && u.afar < len(g.steps) {
				g.changes[u.afar]++
			}
		}
		g.mu.Unlock()
	}
}

// TileBox is the ground the tile of a tier at a column and row lies over.
func (g *Ground) TileBox(tier, col, row int) geom.AABB {
	side := g.side * float32(int(1)<<tier)
	return geom.NewAABB(geom.NewVec(float32(col)*side, float32(row)*side),
		geom.NewVec(float32(col+1)*side, float32(row+1)*side))
}

// tileOf is the tile whose meshes u is
func (g *Ground) tileOf(u unit) tileAt {
	if u.afar > 0 {
		return tileAt{g.steps[u.afar-1], u.col, u.row}
	}
	return tileAt{0, u.col, u.row}
}

// takes says whether u is drawn by a mesh of its tile
func (u unit) takes(m *mapfile.GroundMesh) bool {
	switch {
	case u.afar > 0:
		return true
	case u.coarse:
		return lod.Level(m.Coarsest) >= lod.L4
	}
	return lod.Level(m.Finest) < lod.L4
}

// parts are the meshes of a tile which takes, read: from what it was told anew, where it was
func (g *Ground) parts(tier, col, row int, takes func(*mapfile.GroundMesh) bool) ([]*part,
	error) {
	at := tileAt{tier, col, row}
	g.mu.Lock()
	t, patched := g.patched[at]
	g.mu.Unlock()
	if !patched {
		var err error
		if t, err = g.level.GroundOf(tier, col, row); err != nil || t == nil {
			return nil, err
		}
	}
	var out []*part
	for i := range t.Meshes {
		m := &t.Meshes[i]
		if !takes(m) {
			continue
		}
		if !patched {
			if err := t.Read(i); err != nil {
				return nil, fmt.Errorf("topography: the ground of tile %d %d_%d: %w", tier,
					col, row, err)
			}
		}
		p := &part{from: at, square: m.Square, words: m.Vertices, indices: m.Indices,
			tile: [4]float32{t.Origin.X, t.Origin.Y, t.Step, float32(m.Base)}}
		p.measure(t, m)
		if !patched {
			m.Vertices, m.Indices = nil, nil
		}
		out = append(out, p)
	}
	return out, nil
}

// Patch has the tile of a tier at a column and row drawn from t in place of what the level
// keeps there, nil what it keeps again: its meshes read are read anew at once, a height read
// through them from then on, the coarsest step's drawn from the next frame on. t is not
// changed after.
func (g *Ground) Patch(tier, col, row int, t *mapfile.Ground) error {
	at := tileAt{tier, col, row}
	g.mu.Lock()
	if t == nil {
		delete(g.patched, at)
	} else {
		g.patched[at] = t
	}
	g.patches[at]++
	patches := g.patches[at]
	var units []unit
	for u := range g.read {
		if g.tileOf(u) == at {
			units = append(units, u)
		}
	}
	for u := range g.broken {
		if g.tileOf(u) == at {
			delete(g.broken, u)
		}
	}
	g.mu.Unlock()
	fresh := make([][]*part, len(units))
	for i, u := range units {
		var err error
		if fresh[i], err = g.parts(tier, col, row, u.takes); err != nil {
			return err
		}
	}
	var far []*part
	coarsest := len(g.steps) > 0 && tier == g.steps[len(g.steps)-1]
	if coarsest {
		var err error
		far, err = g.parts(tier, col, row, func(*mapfile.GroundMesh) bool { return true })
		if err != nil {
			return err
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.patches[at] != patches {
		// told anew again meanwhile, which reads them itself
		return nil
	}
	for i, u := range units {
		if m := g.read[u]; m != nil {
			g.retired = append(g.retired, m.parts...)
			m.parts = fresh[i]
			if u.afar > 0 && u.afar < len(g.steps) {
				g.changes[u.afar]++
			}
		}
	}
	if coarsest {
		g.farNew[at] = far
	}
	g.reading++
	return nil
}

// PatchLines has the lines from afar of the overview's tile at a column and row drawn from
// lines in place of those the level keeps there, from the next frame on. Nothing is drawn of a
// level keeping no lines.
func (g *Ground) PatchLines(col, row int, lines []mapfile.LinePiece) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.linesNew == nil {
		g.linesNew = map[[2]int][]mapfile.LinePiece{}
	}
	g.linesNew[[2]int{col, row}] = slices.Clone(lines)
}

// retire lets go of the GPU's buffers of the meshes a tile told anew stands in for and has the
// coarsest step's tiles told anew drawn: called as a frame begins, before it takes any
func (g *Ground) retire() {
	g.mu.Lock()
	retired := g.retired
	g.retired = nil
	fresh := g.farNew
	if len(fresh) > 0 {
		g.farNew = map[tileAt][]*part{}
		far := make([]*part, 0, len(g.far))
		for _, p := range g.far {
			if _, ok := fresh[p.from]; ok {
				retired = append(retired, p)
				continue
			}
			far = append(far, p)
		}
		for _, parts := range fresh {
			far = append(far, parts...)
		}
		slices.SortFunc(far, func(a, b *part) int {
			return cmp.Or(cmp.Compare(a.from.row, b.from.row),
				cmp.Compare(a.from.col, b.from.col),
				cmp.Compare(a.square.TopLeft.Y, b.square.TopLeft.Y),
				cmp.Compare(a.square.TopLeft.X, b.square.TopLeft.X))
		})
		g.far = far
		g.reading++
		g.farChanges++
	}
	lines := g.linesNew
	g.linesNew = nil
	g.mu.Unlock()
	if len(lines) > 0 && g.lined != nil {
		g.lined.tell(lines)
	}
	if len(fresh) > 0 {
		if g.afar != nil {
			g.afar.vertices.Release()
			g.afar.drawn.Release()
		}
		g.afar = join(g.far, geom.NewVec(f32.Round(g.level.Width/2),
			f32.Round(g.level.Height/2)))
	}
	for _, p := range retired {
		p.release()
	}
}

// measure finds what p's triangles cover and how low and high they lie
func (p *part) measure(t *mapfile.Ground, m *mapfile.GroundMesh) {
	n := len(m.Vertices) / mapfile.VertexWords
	if n == 0 {
		p.reach = m.Square
		return
	}
	lo, hi := geom.NewVec(math.MaxFloat32, math.MaxFloat32), geom.NewVec(-math.MaxFloat32,
		-math.MaxFloat32)
	p.low, p.high = math.MaxFloat32, -math.MaxFloat32
	for i := range n {
		v := t.Vertex(m, i)
		lo = geom.NewVec(min(lo.X, v.At.X), min(lo.Y, v.At.Y))
		hi = geom.NewVec(max(hi.X, v.At.X), max(hi.Y, v.At.Y))
		p.low, p.high = min(p.low, v.Height), max(p.high, v.Height)
	}
	p.reach = geom.NewAABB(lo, hi)
}

// at is the place and height of p's i-th vertex
func (p *part) at(i uint32) (x, y, h float32) {
	w := p.words[mapfile.VertexWords*i:]
	ix, iy := int32(w[0]<<8)>>8, int32(w[1]<<8)>>8
	return p.tile[0] + float32(ix)*placeUnit, p.tile[1] + float32(iy)*placeUnit,
		(p.tile[3] + float32(w[2]&0xffff)) * p.tile[2]
}

// release lets go of p's GPU buffers
func (p *part) release() {
	if p.vertices != nil {
		p.vertices.Release()
		p.drawn.Release()
		p.vertices, p.drawn = nil, nil
	}
}

// gpu is p's buffers, made as it is first drawn
func (p *part) gpu() (*render.Vertices, *render.Indices) {
	if p.vertices == nil {
		p.vertices, p.drawn = render.NewVertices(p.words), render.NewIndices(p.indices)
	}
	return p.vertices, p.drawn
}

// buckets are a mesh's triangles by squares of side from the corner of its reach, the
// triangles of square i from first[i] to first[i+1] in tris
type buckets struct {
	corner     geom.Vec
	side       float32
	cols, rows int
	first      []uint32
	tris       []uint32
	// by square, the places and heights of its triangles' corners, three a triangle in its
	// order, made as a height in it is first read: read through the mesh, they lay apart
	near []atomic.Pointer[[]float32]
}

// heightAt is the ground at p on the triangle of p's mesh holding it; false where none does
func (p *part) heightAt(at geom.Vec) (float32, bool) {
	p.once.Do(p.bucket)
	b := &p.buckets
	if b.cols == 0 {
		return 0, false
	}
	x := int((at.X - b.corner.X) / b.side)
	y := int((at.Y - b.corner.Y) / b.side)
	if x < 0 || y < 0 || x >= b.cols || y >= b.rows {
		return 0, false
	}
	i := y*b.cols + x
	near := b.near[i].Load()
	if near == nil {
		near = p.nearIn(i)
		b.near[i].Store(near)
	}
	v := *near
	for k := 0; k+9 <= len(v); k += 9 {
		ax, ay, ah := v[k], v[k+1], v[k+2]
		bx, by, bh := v[k+3], v[k+4], v[k+5]
		cx, cy, ch := v[k+6], v[k+7], v[k+8]
		d := (by-cy)*(ax-cx) + (cx-bx)*(ay-cy)
		if d == 0 {
			continue
		}
		u := ((by-cy)*(at.X-cx) + (cx-bx)*(at.Y-cy)) / d
		v := ((cy-ay)*(at.X-cx) + (ax-cx)*(at.Y-cy)) / d
		const eps = 1e-4
		if u < -eps || v < -eps || u+v > 1+eps {
			continue
		}
		return u*ah + v*bh + (1-u-v)*ch, true
	}
	return 0, false
}

// nearIn is the corners of the triangles of square i of p's buckets, three a triangle
func (p *part) nearIn(i int) *[]float32 {
	b := &p.buckets
	tris := b.tris[b.first[i]:b.first[i+1]]
	v := make([]float32, 0, 9*len(tris))
	for _, t := range tris {
		for _, at := range p.indices[3*t : 3*t+3] {
			x, y, h := p.at(at)
			v = append(v, x, y, h)
		}
	}
	return &v
}

// bucket lays p's triangles out by the squares of their boxes, some four a square
func (p *part) bucket() {
	n := len(p.indices) / 3
	if n == 0 {
		return
	}
	b := &p.buckets
	w, h := p.reach.BottomRight.X-p.reach.TopLeft.X, p.reach.BottomRight.Y-p.reach.TopLeft.Y
	b.corner = p.reach.TopLeft
	b.side = max(f32.Sqrt(w*h*4/float32(n)), 0.5)
	b.cols, b.rows = int(w/b.side)+1, int(h/b.side)+1
	b.first = make([]uint32, b.cols*b.rows+1)
	each := func(t int, fn func(i int)) {
		ax, ay, _ := p.at(p.indices[3*t])
		bx, by, _ := p.at(p.indices[3*t+1])
		cx, cy, _ := p.at(p.indices[3*t+2])
		x0 := int((min(ax, bx, cx) - b.corner.X) / b.side)
		x1 := int((max(ax, bx, cx) - b.corner.X) / b.side)
		y0 := int((min(ay, by, cy) - b.corner.Y) / b.side)
		y1 := int((max(ay, by, cy) - b.corner.Y) / b.side)
		for y := max(y0, 0); y <= min(y1, b.rows-1); y++ {
			for x := max(x0, 0); x <= min(x1, b.cols-1); x++ {
				fn(y*b.cols + x)
			}
		}
	}
	for t := range n {
		each(t, func(i int) { b.first[i+1]++ })
	}
	for i := 1; i < len(b.first); i++ {
		b.first[i] += b.first[i-1]
	}
	b.tris = make([]uint32, b.first[len(b.first)-1])
	b.near = make([]atomic.Pointer[[]float32], b.cols*b.rows)
	fill := append([]uint32(nil), b.first[:len(b.first)-1]...)
	for t := range n {
		each(t, func(i int) {
			b.tris[fill[i]] = uint32(t)
			fill[i]++
		})
	}
}

// joined is meshes told from one corner and base in one mesh, drawn by the ranges of their
// indices
type joined struct {
	tile     [4]float32
	vertices *render.Vertices
	drawn    *render.Indices
	ranges   []joinedRange
	// how many words and indices it keeps
	words, indices int
}

// joinedRange is a mesh's indices in a joined one, and what its triangles cover
type joinedRange struct {
	first, count int
	reach        geom.AABB
	low, high    float32
}

// join is parts told from corner, an integer metre, and the least of their bases, the GPU's
// buffers made of them at once: one draw for every one; nil where a vertex lies too far from
// the corner or its base to be told so
func join(parts []*part, corner geom.Vec) *joined {
	j, words, indices := joinWords(parts, corner)
	if j != nil {
		j.vertices, j.drawn = render.NewVertices(words), render.NewIndices(indices)
		j.words, j.indices = len(words), len(indices)
	}
	return j
}

// joinWords is join's mesh and its words and indices, before they go to the GPU
func joinWords(parts []*part, corner geom.Vec) (*joined, []uint32, []uint32) {
	if len(parts) == 0 {
		return nil, nil, nil
	}
	base := parts[0].tile[3]
	for _, p := range parts {
		base = min(base, p.tile[3])
	}
	var words, indices []uint32
	j := &joined{tile: [4]float32{corner.X, corner.Y, parts[0].tile[2], base}}
	for _, p := range parts {
		if p.tile[2] != j.tile[2] {
			return nil, nil, nil
		}
		dx := int32(math.Round(float64(p.tile[0]-corner.X) / placeUnit))
		dy := int32(math.Round(float64(p.tile[1]-corner.Y) / placeUnit))
		dh := int32(p.tile[3] - base)
		first := uint32(len(words) / mapfile.VertexWords)
		for v := 0; v < len(p.words); v += mapfile.VertexWords {
			w := p.words[v : v+mapfile.VertexWords]
			x, y := int32(w[0]<<8)>>8+dx, int32(w[1]<<8)>>8+dy
			h := int32(w[2]&0xffff) + dh
			if x < -placeMost || x > placeMost || y < -placeMost || y > placeMost ||
				h > math.MaxUint16 {
				return nil, nil, nil
			}
			words = append(words, uint32(x)&0xffffff|w[0]&0xff000000,
				uint32(y)&0xffffff|w[1]&0xff000000, uint32(h)|w[2]&0xffff0000)
		}
		j.ranges = append(j.ranges, joinedRange{first: len(indices), count: len(p.indices),
			reach: p.reach, low: p.low, high: p.high})
		for _, i := range p.indices {
			indices = append(indices, first+i)
		}
	}
	return j, words, indices
}

const (
	// a place's unit in a vertex, metres, and the most of them a vertex tells (ground.bin's)
	placeUnit = 1.0 / 128
	placeMost = 1<<23 - 1
)
