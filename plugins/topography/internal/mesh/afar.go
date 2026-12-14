package mesh

import (
	"runtime"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/topography/painter"
	"github.com/kjkrol/gram/render"
)

// a piece of a line an instance: its ends, then their heights, half its width and its rank,
// water, kind, running under the ground and how far along its line it starts
var afarShader = render.NewMeshShaderWith("topography mesh lines afar",
	render.Files(shaders, "shaders/lines_afar.wgsl"),
	[]render.Uniform{
		{Name: "MeshViewProj", Size: 16},
		{Name: "Unproject", Size: 16},
		{Name: "MeshEye", Size: 3},
		{Name: "MeshBend", Size: 1},
		{Name: "MeshHazeWay", Size: 3},
		{Name: "MeshHazeUp", Size: 1},
		{Name: "ShadowTint", Size: 3},
		{Name: "Bands", Size: 1},
		{Name: "MeshSectors", Size: 4},
		{Name: "ViewSize", Size: 2},
		{Name: "ViewAt", Size: 2},
		{Name: "Warmth", Size: 1},
		{Name: "LineRoad", Size: 4},
		{Name: "LineWater", Size: 4},
		{Name: "LineUnder", Size: 4},
		{Name: "LineFloor", Size: 4},
		{Name: "LineHeld", Size: 4},
		{Name: "LineGone", Size: 4},
		{Name: "LinePixel", Size: 1},
		{Name: "LineStrays", Size: 4},
		{Name: "LineStraysPast", Size: 4},
	}).Instanced(2)

// afarLines are the lines of the roads and the open water the overview's tiles keep, as the
// GPU keeps them, and the span of them each tile keeps with what its pieces cover; the pieces
// of each tile, cols of them a row, kept to tell them all anew as a tile's change
type afarLines struct {
	kept  *render.Instances
	tiles []afarTile
	cols  int
	told  [][]float32
	spans []afarTile
}

// afarTile is a tile's pieces, the higher ranks first: from First on, as many of each rank
// from the highest as ranked tells
type afarTile struct {
	first     int
	ranked    [mapfile.LineRanks]int
	box       geom.AABB
	low, high float32
}

// linesOf is the lines the overview's tiles of level keep, fc by fr of them, read on every
// processor; nil where it keeps none
func linesOf(level *mapfile.File, fc, fr int) (*afarLines, error) {
	if ok, err := level.LinesKept(); err != nil || !ok {
		return nil, err
	}
	read := make([][]mapfile.LinePiece, fc*fr)
	errs := make([]error, len(read))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				read[i], errs[i] = level.LinesOf(mapfile.Overview, i%fc, i/fc)
			}
		})
	}
	for i := range read {
		next <- i
	}
	close(next)
	wg.Wait()
	l := &afarLines{cols: fc, told: make([][]float32, len(read)),
		spans: make([]afarTile, len(read))}
	for i, pieces := range read {
		if errs[i] != nil {
			return nil, errs[i]
		}
		l.told[i], l.spans[i] = afarPieces(pieces)
	}
	l.join()
	return l, nil
}

// afarPieces are a tile's pieces as the GPU keeps them, the higher ranks first, and what they
// cover
func afarPieces(pieces []mapfile.LinePiece) ([]float32, afarTile) {
	if len(pieces) == 0 {
		return nil, afarTile{}
	}
	pieces = slices.Clone(pieces)
	slices.SortStableFunc(pieces, func(a, b mapfile.LinePiece) int {
		return int(b.Rank) - int(a.Rank)
	})
	data := make([]float32, 0, 8*len(pieces))
	t := afarTile{low: f32.Inf(1), high: f32.Inf(-1)}
	lo, hi := geom.NewVec(f32.Inf(1), f32.Inf(1)), geom.NewVec(f32.Inf(-1), f32.Inf(-1))
	for _, p := range pieces {
		code := float32(p.Rank) + 8*float32(p.Kind)
		if p.Water {
			code += 4
		}
		if p.Under {
			along := int(f32.Round(p.Along/afarAlongStep)) % afarAlongSteps
			code += afarUnder + 2*afarUnder*float32(along)
		}
		data = append(data, p.From.X, p.From.Y, p.To.X, p.To.Y, p.Heights[0], p.Heights[1],
			p.Half, code)
		t.ranked[mapfile.LineRanks-1-int(p.Rank)]++
		lo = geom.NewVec(min(lo.X, p.From.X-p.Half, p.To.X-p.Half),
			min(lo.Y, p.From.Y-p.Half, p.To.Y-p.Half))
		hi = geom.NewVec(max(hi.X, p.From.X+p.Half, p.To.X+p.Half),
			max(hi.Y, p.From.Y+p.Half, p.To.Y+p.Half))
		t.low = min(t.low, p.Heights[0], p.Heights[1])
		t.high = max(t.high, p.Heights[0], p.Heights[1])
	}
	t.box = geom.NewAABB(lo, hi)
	return data, t
}

// join has the GPU keep the pieces of every tile as they are told, a tile after another, in
// place of those it kept
func (l *afarLines) join() {
	if l.kept != nil {
		l.kept.Release()
		l.kept = nil
	}
	l.tiles = l.tiles[:0]
	var data []float32
	for i, told := range l.told {
		if len(told) == 0 {
			continue
		}
		t := l.spans[i]
		t.first = len(data) / 8
		l.tiles = append(l.tiles, t)
		data = append(data, told...)
	}
	if len(data) > 0 {
		l.kept = render.NewInstances(data)
	}
}

// tell has the tiles at the columns and rows of fresh drawn by the pieces given, in place of
// what each drew
func (l *afarLines) tell(fresh map[[2]int][]mapfile.LinePiece) {
	for at, pieces := range fresh {
		if i := at[1]*l.cols + at[0]; at[0] >= 0 && at[0] < l.cols && i >= 0 && i < len(l.told) {
			l.told[i], l.spans[i] = afarPieces(pieces)
		}
	}
	l.join()
}

// SetLines styles the lines drawn over the ground from afar as l says.
func (r *Renderer) SetLines(l painter.Lines) { r.afarLook = l }

const (
	// afarRise is how far the finest step of the ground from afar strays from a piece between
	// its ends at the most, metres, and some: the shader's afarRise
	afarRise = 2
	// what a piece under the ground adds to its instance's rank, water and kind: past the
	// kinds a byte tells
	afarUnder = 4096
	// how far along its line a piece under the ground starts, past afarUnder: so many steps
	// of so many world units, as many as a float32 holds whole there: the longest dash and
	// its gap, the shader's afarAlong
	afarAlongStep  = 0.5
	afarAlongSteps = 2048
)

// drawAfar draws the lines of the roads and the open water over the ground from afar cam's
// Compose left some sector seen to, lit and hazed under the frame's uniforms u
func (r *Renderer) drawAfar(t render.Target, cam camera.Camera, u render.Uniforms) {
	l := r.ground.lined
	s := r.seen[camera.OriginOf(cam)]
	if l == nil || l.kept == nil || t.Screen == nil || t.Ground == nil || s == nil || !s.afar ||
		r.sectors == nil || r.cfg.Kinds == nil {
		return
	}
	kinds, _ := r.cfg.Kinds()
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
	unproject, ok := tr.Unproject()
	if !ok {
		return
	}
	hole, holed := camera.Inner(cam)
	look := r.afarLook
	r.afarSpans = r.afarSpans[:0]
	for _, tile := range l.tiles {
		if !tr.Shows(tile.box, 0, tile.low-afarRise-r.ground.stray, tile.high+afarRise+
			r.ground.stray, w, h, hole, holed) {
			continue
		}
		// the ranks drawn there, the highest first: none thinned away where the tile is seen
		// finest
		finest, n := finestOn(tr, tile, w, h), 0
		for k, count := range tile.ranked[:mapfile.LineRanks-1] {
			if gone := look.Ranks[mapfile.LineRanks-1-k].Gone; gone > 0 && finest < gone {
				break
			}
			n += count
		}
		if n > 0 {
			r.afarSpans = render.JoinSpan(r.afarSpans,
				render.InstanceRange{First: tile.first, Count: n})
		}
	}
	if len(r.afarSpans) == 0 {
		return
	}
	if r.afarOwn == nil {
		r.afarOwn = map[string]any{}
		r.afarOpts = render.DrawMeshOptions{Vertices: 6, Uniforms: map[string]any{}}
	}
	u.Into(r.afarOpts.Uniforms)
	at := t.Screen.Bounds().Min
	r.setAfar("MeshViewProj", tr.M[:]...)
	r.setAfar("Unproject", unproject[:]...)
	r.setAfar("MeshEye", tr.Eye[:]...)
	r.setAfar("MeshBend", tr.Bend)
	r.setAfar("ViewSize", w, h)
	r.setAfar("ViewAt", float32(at.X), float32(at.Y))
	r.setAfar("LinePixel", pixelOf(field, w, h))
	r.setAfar("MeshSectors", float32(s.cols), float32(s.rows), s.side, 1)
	var seeing, up float32
	var way [3]float32
	if r.cfg.Air != nil {
		hazed := r.cfg.Hazed != nil && r.cfg.Hazed()
		seeing, up, way = r.cfg.Air().Seen(cam, hazed)
	}
	r.setAfar("Visibility", seeing)
	r.setAfar("MeshHazeUp", up)
	r.setAfar("MeshHazeWay", way[:]...)
	tint := [3]float32{1, 1, 1}
	if c := r.shading.ShadowTint; c.A > 0 || c.R > 0 || c.G > 0 || c.B > 0 {
		tint = [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	}
	r.setAfar("ShadowTint", tint[:]...)
	r.setAfar("Bands", float32(r.shading.Bands))
	r.setAfar("Warmth", r.shading.Warmth)
	r.setAfar("LineRoad", straight(look.Road)...)
	r.setAfar("LineWater", straight(look.Water)...)
	r.setAfar("LineUnder", straight(look.Under)...)
	var floor, held, gone [4]float32
	for k, rank := range look.Ranks {
		floor[k], held[k], gone[k] = rank.Floor, rank.Held, rank.Gone
	}
	r.setAfar("LineFloor", floor[:]...)
	r.setAfar("LineHeld", held[:]...)
	r.setAfar("LineGone", gone[:]...)
	var strays [8]float32
	copy(strays[:], r.ground.strays)
	r.setAfar("LineStrays", strays[:4]...)
	r.setAfar("LineStraysPast", strays[4:]...)
	r.afarOpts.Images = [4]*render.Image{kinds, r.band(s, 0)}
	r.afarOpts.Depth, r.afarOpts.ReadDepth = t.Depth, t.Ground
	r.afarOpts.Kept, r.afarOpts.Spans = l.kept, r.afarSpans
	t.Screen.DrawMesh(nil, afarShader, &r.afarOpts)
	r.afarOpts.Kept, r.afarOpts.Spans = nil, nil
}

// finestOn is the most pixels a world unit spans anywhere over tile through tr, a viewport w by
// h: where it lies nearest the eye; unbounded where some of it lies at or behind the eye
func finestOn(tr camera.Transform, tile afarTile, w, h float32) float32 {
	b := tile.box
	near, at := f32.Inf(1), [3]float32{}
	for _, x := range [2]float32{b.TopLeft.X, b.BottomRight.X} {
		for _, y := range [2]float32{b.TopLeft.Y, b.BottomRight.Y} {
			for _, z := range [2]float32{tile.low, tile.high} {
				m := tr.M
				if cw := m[3]*x + m[7]*y + m[11]*z + m[15]; cw < near {
					near, at = cw, [3]float32{x, y, z}
				}
			}
		}
	}
	sx, sy, _, ok := tr.Apply(at[0], at[1], at[2], w, h)
	if !ok || near <= 0 {
		return f32.Inf(1)
	}
	most := float32(0)
	for _, d := range [2][2]float32{{1, 0}, {0, 1}} {
		ex, ey, _, ok := tr.Apply(at[0]+d[0], at[1]+d[1], at[2], w, h)
		if !ok {
			return f32.Inf(1)
		}
		most = max(most, f32.Hypot(ex-sx, ey-sy))
	}
	return most
}

// straight is a colour as the shader takes it, not premultiplied
func straight(c interface{ RGBA() (r, g, b, a uint32) }) []float32 {
	cr, cg, cb, ca := c.RGBA()
	if ca == 0 {
		return []float32{0, 0, 0, 0}
	}
	return []float32{float32(cr) / float32(ca), float32(cg) / float32(ca),
		float32(cb) / float32(ca), float32(ca) / 0xffff}
}

// the uniform's slice is kept between frames, boxed once
func (r *Renderer) setAfar(name string, v ...float32) {
	s, _ := r.afarOwn[name].([]float32)
	if len(s) != len(v) {
		s = make([]float32, len(v))
		r.afarOwn[name] = s
	}
	copy(s, v)
	r.afarOpts.Uniforms[name] = s
}
