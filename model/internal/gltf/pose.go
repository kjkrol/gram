package gltf

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// MaxJoints is the most joints a file's vertices may hang on.
const MaxJoints = 255

// Clip is an animation of the file: its name there and how many seconds it lasts, from its
// first key to its last.
type Clip struct {
	Name  string
	Lasts float64
}

// Placed takes a point where a vertex lies in the file as it is made to where a pose puts it:
// three rows of four numbers, the last of each what it is moved by.
type Placed [12]float32

// rig is what moves a file's vertices: its nodes as they hang on each other, the joints the
// vertices are bound to and the tracks of its clips
type rig struct {
	nodes   []node
	parents []int
	joints  []joint
	clips   []clip
	// the node hung on a hinge, none at -1, where the hinge lies and what it turns about
	hinge int
	pivot [3]float64
	axis  [3]float64
}

// joint is a node vertices hang on; bound takes a vertex from where it lies at rest into the
// node's own frame
type joint struct {
	node  int
	bound mat4
}

type clip struct {
	Clip
	starts float64 // the time of its first key
	tracks []track
}

// the parts of a node's place a track moves
const (
	moved = iota
	turned
	stretched
)

// the ways a track runs between its keys
const (
	linear = iota
	stepped
	cubic
)

// track is one part of a node's place over a clip: a value of wide numbers at each time, or,
// cubic, the slope in, the value and the slope out
type track struct {
	node   int
	part   int
	runs   int
	wide   int
	times  []float64
	values []float64
}

type skin struct {
	InverseBindMatrices *int `json:"inverseBindMatrices"`
	Joints              []int
}

type animation struct {
	Name     string
	Channels []struct {
		Sampler int
		Target  struct {
			Node *int
			Path string
		}
	}
	Samplers []struct {
		Input         int
		Output        int
		Interpolation string
	}
}

// Clips are the file's animations, in its order.
func (m *Mesh) Clips() []Clip {
	if m.rig == nil {
		return nil
	}
	out := make([]Clip, len(m.rig.clips))
	for i, c := range m.rig.clips {
		out[i] = c.Clip
	}
	return out
}

// Joints is how many joints the file's vertices hang on (Vertex.Joints), none in a file that
// moves nothing.
func (m *Mesh) Joints() int {
	if m.rig == nil {
		return 0
	}
	return len(m.rig.joints)
}

// Pose is where each joint puts what hangs on it at seconds into the clip of that number,
// held at its ends; a clip of no number is the file as it is made.
func (m *Mesh) Pose(clip int, at float64) []Placed { return m.pose(clip, at, 0) }

// Bent is where each joint puts what hangs on it with the file's hung part (Hung) turned about
// its hinge by radians, its tip raised by them and let down under none.
func (m *Mesh) Bent(by float64) []Placed { return m.pose(-1, 0, by) }

func (m *Mesh) pose(clip int, at, bent float64) []Placed {
	g := m.rig
	if g == nil {
		return nil
	}
	local := make([]mat4, len(g.nodes))
	for i, n := range g.nodes {
		local[i], _ = n.matrix()
	}
	if clip >= 0 && clip < len(g.clips) {
		c := g.clips[clip]
		at = c.starts + min(max(at, 0), c.Lasts)
		parts := map[int]*[3][]float64{}
		for _, t := range c.tracks {
			p := parts[t.node]
			if p == nil {
				p = &[3][]float64{}
				parts[t.node] = p
			}
			p[t.part] = t.at(at)
		}
		for n, p := range parts {
			move, turn, stretch := g.nodes[n].parts()
			if p[moved] != nil {
				move = [3]float64(p[moved])
			}
			if p[turned] != nil {
				turn = [4]float64(p[turned])
			}
			if p[stretched] != nil {
				stretch = [3]float64(p[stretched])
			}
			local[n] = placed(move, turn, stretch)
		}
	}
	whole := make([]mat4, len(g.nodes))
	done := make([]bool, len(g.nodes))
	var place func(n int) mat4
	place = func(n int) mat4 {
		if done[n] {
			return whole[n]
		}
		done[n] = true
		whole[n] = local[n]
		if p := g.parents[n]; p >= 0 {
			whole[n] = place(p).mul(local[n])
		}
		if n == g.hinge && bent != 0 {
			whole[n] = about(g.pivot, g.axis, bent).mul(whole[n])
		}
		return whole[n]
	}
	out := make([]Placed, len(g.joints))
	for i, j := range g.joints {
		m := place(j.node).mul(j.bound)
		for r := range 3 {
			for c := range 4 {
				out[i][4*r+c] = float32(m[4*c+r])
			}
		}
	}
	return out
}

// at is the track's value at a time within it
func (t track) at(at float64) []float64 {
	n := len(t.times)
	per := t.wide
	if t.runs == cubic {
		per = 3 * t.wide
	}
	value := func(k int) []float64 {
		if t.runs == cubic {
			return t.values[k*per+t.wide : k*per+2*t.wide]
		}
		return t.values[k*per : k*per+t.wide]
	}
	k := sort.SearchFloat64s(t.times, at)
	var out []float64
	switch {
	case k == 0:
		out = append(out, value(0)...)
	case k >= n:
		out = append(out, value(n-1)...)
	case t.runs == stepped:
		if t.times[k] == at {
			out = append(out, value(k)...)
		} else {
			out = append(out, value(k-1)...)
		}
	default:
		a, b := value(k-1), value(k)
		span := t.times[k] - t.times[k-1]
		s := (at - t.times[k-1]) / span
		out = make([]float64, t.wide)
		switch {
		case t.runs == cubic:
			leaves := t.values[(k-1)*per+2*t.wide : k*per]
			comes := t.values[k*per : k*per+t.wide]
			s2, s3 := s*s, s*s*s
			for i := range out {
				out[i] = (2*s3-3*s2+1)*a[i] + (s3-2*s2+s)*span*leaves[i] +
					(3*s2-2*s3)*b[i] + (s3-s2)*span*comes[i]
			}
		case t.part == turned:
			out = slerp(a, b, s)
		default:
			for i := range out {
				out[i] = a[i] + (b[i]-a[i])*s
			}
		}
	}
	if t.part == turned {
		long := math.Sqrt(out[0]*out[0] + out[1]*out[1] + out[2]*out[2] + out[3]*out[3])
		if long == 0 {
			return []float64{0, 0, 0, 1}
		}
		for i := range out {
			out[i] /= long
		}
	}
	return out
}

// slerp is the turn a share s of the way from the turn a to the turn b, the short way round
func slerp(a, b []float64, s float64) []float64 {
	dot := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
	sign := 1.0
	if dot < 0 {
		dot, sign = -dot, -1
	}
	wa, wb := 1-s, s
	if dot < 0.9995 {
		angle := math.Acos(dot)
		wa, wb = math.Sin((1-s)*angle)/math.Sin(angle), math.Sin(s*angle)/math.Sin(angle)
	}
	out := make([]float64, 4)
	for i := range out {
		out[i] = wa*a[i] + sign*wb*b[i]
	}
	return out
}

// moves reports which nodes a clip moves, themselves or by what they hang on
func (r *reader) moves(parents []int) []bool {
	own := make([]bool, len(r.doc.Nodes))
	if r.hinge >= 0 {
		own[r.hinge] = true
	}
	for _, a := range r.doc.Animations {
		for _, c := range a.Channels {
			if n := c.Target.Node; n != nil && *n >= 0 && *n < len(own) {
				own[*n] = true
			}
		}
	}
	out := make([]bool, len(own))
	for i := range out {
		for n, hops := i, 0; n >= 0 && hops <= len(own); n, hops = parents[n], hops+1 {
			if own[n] {
				out[i] = true
				break
			}
		}
	}
	return out
}

// jointOf is the joint the node at is to what hangs on it, bound as bound says, made the
// first time it is asked for
func (r *reader) jointOf(key [2]int, at int, bound mat4) (uint8, error) {
	if j, ok := r.jointed[key]; ok {
		return j, nil
	}
	if len(r.rig.joints) >= MaxJoints {
		return 0, fmt.Errorf("more than %d joints", MaxJoints)
	}
	j := uint8(len(r.rig.joints))
	r.rig.joints = append(r.rig.joints, joint{node: at, bound: bound})
	r.jointed[key] = j
	return j, nil
}

// skinned is the joints of the skin of that number and, of each, what takes a vertex from the
// mesh's own frame into the joint's
func (r *reader) skinned(at int) ([]int, []mat4, error) {
	if at < 0 || at >= len(r.doc.Skins) {
		return nil, nil, fmt.Errorf("the skin %d of %d", at, len(r.doc.Skins))
	}
	s := r.doc.Skins[at]
	inverse := make([]mat4, len(s.Joints))
	for i := range inverse {
		inverse[i] = identity()
	}
	if s.InverseBindMatrices != nil {
		f, _, err := r.numbers(*s.InverseBindMatrices, 16, false)
		if err != nil {
			return nil, nil, fmt.Errorf("the skin %d: %w", at, err)
		}
		if len(f) != 16*len(s.Joints) {
			return nil, nil, fmt.Errorf("the skin %d binds %d joints of %d", at, len(f)/16,
				len(s.Joints))
		}
		for i := range inverse {
			inverse[i] = mat4(f[16*i : 16*i+16])
		}
	}
	for _, n := range s.Joints {
		if n < 0 || n >= len(r.doc.Nodes) {
			return nil, nil, fmt.Errorf("the skin %d: the node %d of %d", at, n,
				len(r.doc.Nodes))
		}
	}
	return s.Joints, inverse, nil
}

var parts = map[string]int{"translation": moved, "rotation": turned, "scale": stretched}

var runs = map[string]int{"": linear, "LINEAR": linear, "STEP": stepped, "CUBICSPLINE": cubic}

// clips reads the file's animations into the rig: the tracks moving, turning and stretching
// its nodes, a clip lasting to its last key
func (r *reader) clips() error {
	for i, a := range r.doc.Animations {
		c := clip{Clip: Clip{Name: a.Name}, starts: math.Inf(1)}
		ends := math.Inf(-1)
		for _, ch := range a.Channels {
			part, ok := parts[ch.Target.Path]
			if !ok || ch.Target.Node == nil {
				continue
			}
			n := *ch.Target.Node
			if n < 0 || n >= len(r.doc.Nodes) || ch.Sampler < 0 || ch.Sampler >= len(a.Samplers) {
				return fmt.Errorf("gltf: the animation %d moves a node or reads a sampler it "+
					"has not", i)
			}
			if len(r.doc.Nodes[n].Matrix) != 0 {
				return fmt.Errorf("gltf: the animation %d moves the node %d, which is kept "+
					"as a matrix", i, n)
			}
			s := a.Samplers[ch.Sampler]
			t := track{node: n, part: part, wide: 3}
			if part == turned {
				t.wide = 4
			}
			if t.runs, ok = runs[s.Interpolation]; !ok {
				return fmt.Errorf("gltf: the animation %d runs %s between its keys", i,
					s.Interpolation)
			}
			var err error
			if t.times, _, err = r.numbers(s.Input, 1, false); err != nil {
				return fmt.Errorf("gltf: the animation %d, its times: %w", i, err)
			}
			if t.values, _, err = r.numbers(s.Output, t.wide, true); err != nil {
				return fmt.Errorf("gltf: the animation %d, its values: %w", i, err)
			}
			per := t.wide
			if t.runs == cubic {
				per *= 3
			}
			if len(t.times) == 0 || len(t.values) != per*len(t.times) ||
				!sort.Float64sAreSorted(t.times) {
				return fmt.Errorf("gltf: the animation %d has a track of %d times and %d "+
					"numbers", i, len(t.times), len(t.values))
			}
			c.starts, ends = min(c.starts, t.times[0]), max(ends, t.times[len(t.times)-1])
			c.tracks = append(c.tracks, t)
		}
		if len(c.tracks) == 0 {
			c.starts, ends = 0, 0
		}
		c.Lasts = ends - c.starts
		r.rig.clips = append(r.rig.clips, c)
	}
	return nil
}

// parents is what each node hangs on, none at -1
func (r *reader) parents() ([]int, error) {
	out := make([]int, len(r.doc.Nodes))
	for i := range out {
		out[i] = -1
	}
	for i, n := range r.doc.Nodes {
		for _, c := range n.Children {
			if c < 0 || c >= len(out) {
				return nil, fmt.Errorf("gltf: the node %d of %d", c, len(out))
			}
			if out[c] >= 0 {
				return nil, fmt.Errorf("gltf: the node %d hangs on two", c)
			}
			out[c] = i
		}
	}
	return out, nil
}

// inverse is what undoes m, a node's place
func (m mat4) inverse() (mat4, error) {
	a := func(r, c int) float64 { return m[4*c+r] }
	var co [3][3]float64
	for r := range 3 {
		for c := range 3 {
			r1, r2, c1, c2 := (r+1)%3, (r+2)%3, (c+1)%3, (c+2)%3
			co[r][c] = a(r1, c1)*a(r2, c2) - a(r1, c2)*a(r2, c1)
		}
	}
	det := a(0, 0)*co[0][0] + a(0, 1)*co[0][1] + a(0, 2)*co[0][2]
	if math.Abs(det) < 1e-12 {
		return mat4{}, errors.New("a node is squashed flat")
	}
	out := identity()
	for r := range 3 {
		for c := range 3 {
			out[4*c+r] = co[c][r] / det
		}
	}
	for r := range 3 {
		out[12+r] = -(out[r]*m[12] + out[4+r]*m[13] + out[8+r]*m[14])
	}
	return out, nil
}
