package mesh

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render"
)

// Cells are the cells whose edges the lines are: those whose boxes meet a box, and the rings
// of each one's outline.
type Cells interface {
	CellsUnder(box geom.AABB, fn func(c cell.ID))
	Rings(c cell.ID, fn func(ring []geom.Vec))
}

// an edge's piece an instance: its ends, then their heights
var lineShader = render.NewMeshShaderWith("topography mesh lines",
	render.Files(shaders, "shaders/lines.wgsl"),
	[]render.Uniform{
		{Name: "MeshViewProj", Size: 16},
		{Name: "Unproject", Size: 16},
		{Name: "MeshEye", Size: 3},
		{Name: "MeshBend", Size: 1},
		{Name: "MeshLine", Size: 4},
		{Name: "ViewSize", Size: 2},
		{Name: "ViewAt", Size: 2},
		{Name: "MeshLineWidth", Size: 1},
	}).Instanced(2)

const (
	// the longest piece an edge is drawn in, metres: a piece is told the ground's height at
	// its ends alone, the line lying on the ground between them as its depth says
	pieceLength = 4
	// how far over the ground the lines lie among what lies there, as the board's grid
	lineLift = 0.1
	// how many sectors' lines wait to be made at the most; a sector asked for past it is asked
	// again by a later frame
	linesWaiting = 64
)

// lines are the edges of the cells over a sector, as the GPU keeps them, and how low and high
// they lie
type lines struct {
	coarse    bool // told the heights of the sector's mesh of the strategic scale
	kept      *render.Instances
	count     int
	used      uint64
	box       geom.AABB
	low, high float32
}

// linesKey is a sector, by its north-west corner
type linesKey struct{ x, y float32 }

// lining is a sector's lines to be made on the lines' worker, of its mesh of the scale coarse,
// of the cells as they lay after the times retold they were laid anew, and once made their
// instances
type lining struct {
	key    linesKey
	box    geom.AABB
	coarse bool
	retold uint64
	data   []float32
}

// lined is whether the cells' lines are drawn, and in what line
func (r *Renderer) lined() (line [4]float32, width float32, shown bool) {
	if r.cfg.Cells == nil || r.cfg.Lines == nil {
		return line, 0, false
	}
	return r.cfg.Lines()
}

// lineUp takes the lines of the sector box, drawn in its mesh of the scale coarse, into s's: as
// they were last made, asked to be made on the lines' worker where there are none or they were
// made of the other mesh
func (r *Renderer) lineUp(s *sight, box geom.AABB, coarse bool) {
	key := linesKey{box.TopLeft.X, box.TopLeft.Y}
	l := r.lines[key]
	if (l == nil || l.coarse != coarse) && !r.asked[key] {
		r.liner.Do(func() {
			r.toLine, r.lineMade = make(chan lining, linesWaiting), make(chan lining, linesWaiting)
			go r.lineWork()
		})
		select {
		case r.toLine <- lining{key: key, box: box, coarse: coarse, retold: r.retold}:
			r.asked[key] = true
		default: // full: asked again by a later frame
		}
	}
	if l == nil {
		return
	}
	l.used = r.frame
	if l.count > 0 {
		s.lines = append(s.lines, l)
	}
}

// lineWork makes the sectors' lines asked for, one after another, for good
func (r *Renderer) lineWork() {
	for job := range r.toLine {
		job.data = edgesOf(r.cfg.Cells, job.box, func(p geom.Vec) float32 {
			return r.ground.heightIn(job.box, job.coarse, p)
		})
		r.lineMade <- job
	}
}

// takeLines keeps the sectors' lines made since the last frame, in place of those they were
// made anew of
func (r *Renderer) takeLines() {
	if cells, ok := r.cfg.Cells.(interface{ Retold() uint64 }); ok {
		if retold := cells.Retold(); retold != r.retold {
			r.retold = retold
			for k, l := range r.lines {
				l.kept.Release()
				delete(r.lines, k)
			}
		}
	}
	for {
		select {
		case job := <-r.lineMade:
			delete(r.asked, job.key)
			if job.retold != r.retold {
				continue
			}
			if old := r.lines[job.key]; old != nil {
				old.kept.Release()
			}
			l := &lines{coarse: job.coarse, kept: render.NewInstances(job.data),
				count: len(job.data) / 8, box: job.box, low: f32.Inf(1), high: f32.Inf(-1),
				used: r.frame}
			for i := 4; i < len(job.data); i += 8 {
				l.low = min(l.low, job.data[i], job.data[i+1])
				l.high = max(l.high, job.data[i], job.data[i+1])
			}
			r.lines[job.key] = l
		default:
			return
		}
	}
}

// forgetLines lets go of the lines not drawn since frame
func (r *Renderer) forgetLines(frame uint64) {
	for k, l := range r.lines {
		if l.used < frame {
			l.kept.Release()
			delete(r.lines, k)
		}
	}
}

// edgesOf are the edges of the cells over box, each once, cut to box but those lying along
// its east or south side, which are the next sector's, in pieces of pieceLength at the most: an
// instance a piece, its ends and the ground's height at them as height tells it
func edgesOf(cells Cells, box geom.AABB, height func(geom.Vec) float32) []float32 {
	seen := map[[4]float32]bool{}
	var out []float32
	cells.CellsUnder(box, func(c cell.ID) {
		cells.Rings(c, func(ring []geom.Vec) {
			for i := range ring {
				a, b := ring[i], ring[(i+1)%len(ring)]
				key := [4]float32{a.X, a.Y, b.X, b.Y}
				if b.X < a.X || b.X == a.X && b.Y < a.Y {
					key = [4]float32{b.X, b.Y, a.X, a.Y}
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				a, b, ok := cut(a, b, box)
				if !ok {
					continue
				}
				out = pieces(out, a, b, height)
			}
		})
	})
	return out
}

// pieces appends the pieces from a to b, no longer than pieceLength, to out
func pieces(out []float32, a, b geom.Vec, height func(geom.Vec) float32) []float32 {
	n := max(int(f32.Ceil(f32.Hypot(b.X-a.X, b.Y-a.Y)/pieceLength)), 1)
	from, low := a, height(a)
	for k := 1; k <= n; k++ {
		to := b
		if k < n {
			t := float32(k) / float32(n)
			to = geom.NewVec(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t)
		}
		high := height(to)
		out = append(out, from.X, from.Y, to.X, to.Y, low, high, 0, 0)
		from, low = to, high
	}
	return out
}

// cut is the part of the edge from a to b inside box, false where none is or where it lies
// along the box's east or south side
func cut(a, b geom.Vec, box geom.AABB) (geom.Vec, geom.Vec, bool) {
	lo, hi := box.TopLeft, box.BottomRight
	d := b.Sub(a)
	t0, t1 := float32(0), float32(1)
	for _, s := range [4]struct{ p, q float32 }{
		{-d.X, a.X - lo.X}, {d.X, hi.X - a.X}, {-d.Y, a.Y - lo.Y}, {d.Y, hi.Y - a.Y},
	} {
		if s.p == 0 {
			if s.q < 0 {
				return a, b, false
			}
			continue
		}
		t := s.q / s.p
		if s.p < 0 {
			t0 = max(t0, t)
		} else {
			t1 = min(t1, t)
		}
	}
	if t0 >= t1 {
		return a, b, false
	}
	from := geom.NewVec(a.X+d.X*t0, a.Y+d.Y*t0)
	to := geom.NewVec(a.X+d.X*t1, a.Y+d.Y*t1)
	if from.X == hi.X && to.X == hi.X || from.Y == hi.Y && to.Y == hi.Y {
		return a, b, false
	}
	return from, to, true
}

// drawLines draws the lines cam's Compose took over the ground the frame drew
func (r *Renderer) drawLines(t render.Target, cam camera.Camera) {
	s := r.seen[camera.OriginOf(cam)]
	if t.Screen == nil || t.Ground == nil || s == nil || len(s.lines) == 0 {
		return
	}
	line, width, shown := r.lined()
	if !shown {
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
	if r.lineOwn == nil {
		r.lineOwn = map[string]any{}
		r.lineOpts = render.DrawMeshOptions{Vertices: 6, Uniforms: map[string]any{}}
	}
	at := t.Screen.Bounds().Min
	r.setLine("MeshViewProj", tr.M[:]...)
	r.setLine("Unproject", unproject[:]...)
	r.setLine("MeshEye", tr.Eye[:]...)
	r.setLine("MeshBend", tr.Bend)
	r.setLine("MeshLine", line[:]...)
	r.setLine("ViewSize", w, h)
	r.setLine("ViewAt", float32(at.X), float32(at.Y))
	r.setLine("MeshLineWidth", width)
	r.lineOpts.Depth, r.lineOpts.ReadDepth = t.Depth, t.Ground
	hole, holed := camera.Inner(cam)
	for _, l := range s.lines {
		if !tr.Shows(l.box, 0, l.low-1, l.high+1, w, h, hole, holed) {
			continue
		}
		r.lineOpts.Kept = l.kept
		t.Screen.DrawMesh(nil, lineShader, &r.lineOpts)
	}
	r.lineOpts.Kept = nil
}

// the uniform's slice is kept between frames, boxed once
func (r *Renderer) setLine(name string, v ...float32) {
	s, _ := r.lineOwn[name].([]float32)
	if len(s) != len(v) {
		s = make([]float32, len(v))
		r.lineOwn[name] = s
		r.lineOpts.Uniforms[name] = r.lineOwn[name]
	}
	copy(s, v)
}
