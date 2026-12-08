package site

import (
	"math"
	"slices"
	"strconv"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Edit is a change a game makes to the roads of a level, to its features (board/mapfile) as it
// builds and razes them: a road of a highway laid along Line on Level, 0 the ground's, over it
// a bridge's and under it a tunnel's; or, where Raze, what of the level's roads runs along
// Line's points razed.
type Edit struct {
	Line    []geom.Vec
	Highway string
	Level   int
	Raze    bool
}

// OnLine is how near a road's line a point lies on it, metres: as the level's points meet.
const OnLine = 0.01

// Edited are a level's features with edits made to them in turn. A road laid shares a point
// with every road of the ground its ends lie on and, laid on the ground, with every road of the
// ground it crosses, that road given the point; a road razed leaves the roads that ran along
// it cut where it began and ended. A point given to one of the level's own roads that no other
// shares any more is taken back, so once every road laid is razed the features are the level's
// own.
func Edited(own []mapfile.Feature, edits []Edit) []mapfile.Feature {
	fs := make([]edited, len(own))
	for i, f := range own {
		f.Path = slices.Clone(f.Path)
		fs[i] = edited{Feature: f, own: i}
	}
	for _, e := range edits {
		switch {
		case e.Raze:
			fs = razed(fs, e.Line)
		case len(e.Line) >= 2:
			fs = laid(fs, e)
		}
	}
	return takenBack(fs, own)
}

// Tags are the tags of the feature a road laid by e is.
func (e Edit) Tags() map[string]string {
	t := map[string]string{"highway": e.Highway}
	switch {
	case e.Level > 0:
		t["bridge"], t["layer"] = "yes", strconv.Itoa(e.Level)
	case e.Level < 0:
		t["tunnel"], t["layer"] = "yes", strconv.Itoa(e.Level)
	}
	return t
}

// edited is a feature as edits leave it, and the level's own it is or was cut of, -1 a road
// laid
type edited struct {
	mapfile.Feature
	own int
}

// roadLine reports whether a feature is a road's line, which edits join and cut
func roadLine(f *mapfile.Feature) bool {
	k := f.Kind()
	return f.Shape == mapfile.Line && len(f.Path) >= 2 &&
		(k == mapfile.Roadway || k == mapfile.Pedestrian)
}

// grounded reports whether a road's line lies on the ground: neither a bridge nor a tunnel
func grounded(tags map[string]string) bool {
	return !tagged(tags, "bridge") && !tagged(tags, "tunnel")
}

func laid(fs []edited, e Edit) []edited {
	path := slices.Clone(e.Line)
	for k, at := range path {
		if k == 0 || k == len(path)-1 || e.Level == 0 {
			given(fs, at)
		}
	}
	if e.Level == 0 {
		path = crossed(fs, path)
	}
	return append(fs, edited{Feature: mapfile.Feature{Tags: e.Tags(), Shape: mapfile.Line,
		Path: path}, own: -1})
}

// given has every road of the ground whose line runs through at, between two of its points,
// take it among them
func given(fs []edited, at geom.Vec) {
	for i := range fs {
		f := &fs[i]
		if !roadLine(&f.Feature) || !grounded(f.Tags) {
			continue
		}
		for k := 0; k+1 < len(f.Path); k++ {
			a, b := f.Path[k], f.Path[k+1]
			if near(at, a) || near(at, b) {
				break
			}
			if off(at, a, b) < OnLine {
				f.Path = slices.Insert(f.Path, k+1, at)
				break
			}
		}
	}
}

// cut is a point to put into a path after its point seg, t along the stretch to the next
type cut struct {
	seg int
	t   float64
	at  geom.Vec
}

// crossed is a path laid on the ground with a point where it crosses a road of the ground, the
// road given the point too
func crossed(fs []edited, path []geom.Vec) []geom.Vec {
	var mine []cut
	for i := range fs {
		f := &fs[i]
		if !roadLine(&f.Feature) || !grounded(f.Tags) {
			continue
		}
		var theirs []cut
		for j := 0; j+1 < len(path); j++ {
			a, b := path[j], path[j+1]
			for k := 0; k+1 < len(f.Path); k++ {
				c, d := f.Path[k], f.Path[k+1]
				t, u, ok := crossOf(a, b, c, d)
				if !ok {
					continue
				}
				switch at := along(a, b, t); {
				case near(at, a), near(at, b):
					// a point of the path on the road's line: given it already
				case near(at, c):
					mine = append(mine, cut{j, t, c})
				case near(at, d):
					mine = append(mine, cut{j, t, d})
				default:
					mine = append(mine, cut{j, t, at})
					theirs = append(theirs, cut{k, u, at})
				}
			}
		}
		f.Path = cutAt(f.Path, theirs)
	}
	return cutAt(path, mine)
}

// cutAt is a path with points put in, each after its point seg in the order along, one where
// two lie together
func cutAt(path []geom.Vec, cuts []cut) []geom.Vec {
	if len(cuts) == 0 {
		return path
	}
	slices.SortFunc(cuts, func(a, b cut) int {
		if a.seg != b.seg {
			return a.seg - b.seg
		}
		return compare(a.t, b.t)
	})
	out := make([]geom.Vec, 0, len(path)+len(cuts))
	c := 0
	for k, p := range path {
		out = append(out, p)
		for ; c < len(cuts) && cuts[c].seg == k; c++ {
			if at := cuts[c].at; !near(at, out[len(out)-1]) &&
				(k+1 >= len(path) || !near(at, path[k+1])) {
				out = append(out, at)
			}
		}
	}
	return out
}

func compare(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// razed are features with what of their roads' lines runs along line's stretches cut out
func razed(fs []edited, line []geom.Vec) []edited {
	gone := map[[2]point]bool{}
	for k := 0; k+1 < len(line); k++ {
		gone[pairOf(line[k], line[k+1])] = true
	}
	out := fs[:0:0]
	for _, f := range fs {
		if !roadLine(&f.Feature) {
			out = append(out, f)
			continue
		}
		for n, run := range runsOf(f.Path, gone) {
			g := f
			g.Path = run
			if n > 0 {
				g.ID = f.ID + "/" + strconv.Itoa(n)
			}
			out = append(out, g)
		}
	}
	return out
}

// runsOf are the runs of a path between its stretches gone, the path itself where none is: a
// closed path cut runs on through its first point
func runsOf(path []geom.Vec, gone map[[2]point]bool) [][]geom.Vec {
	var spans [][2]int
	from, cut := 0, false
	for k := 0; k+1 < len(path); k++ {
		if gone[pairOf(path[k], path[k+1])] {
			if k > from {
				spans = append(spans, [2]int{from, k})
			}
			from, cut = k+1, true
		}
	}
	if !cut {
		return [][]geom.Vec{path}
	}
	last := len(path) - 1
	if from < last {
		spans = append(spans, [2]int{from, last})
	}
	runs := make([][]geom.Vec, len(spans))
	for i, s := range spans {
		runs[i] = path[s[0] : s[1]+1]
	}
	if n := len(spans); n > 1 && pointAt(path[0]) == pointAt(path[last]) && spans[0][0] == 0 &&
		spans[n-1][1] == last {
		joined := append(slices.Clone(runs[n-1]), runs[0][1:]...)
		runs = append([][]geom.Vec{joined}, runs[1:n-1]...)
	}
	return runs
}

// takenBack are the features with every point given to one of the level's own roads that no
// other road shares any more taken back
func takenBack(fs []edited, own []mapfile.Feature) []mapfile.Feature {
	uses := map[point]int{}
	for i := range fs {
		if roadLine(&fs[i].Feature) {
			for _, v := range fs[i].Path {
				uses[pointAt(v)]++
			}
		}
	}
	out := make([]mapfile.Feature, len(fs))
	for i, f := range fs {
		if f.own >= 0 && roadLine(&f.Feature) && len(f.Path) > 2 {
			was := map[point]bool{}
			for _, v := range own[f.own].Path {
				was[pointAt(v)] = true
			}
			kept := f.Path[:1]
			for k := 1; k < len(f.Path)-1; k++ {
				if p := pointAt(f.Path[k]); was[p] || uses[p] > 1 {
					kept = append(kept, f.Path[k])
				}
			}
			f.Path = append(kept, f.Path[len(f.Path)-1])
		}
		out[i] = f.Feature
	}
	return out
}

func pointAt(v geom.Vec) point { return pointOf(xy{float64(v.X), float64(v.Y)}) }

// pairOf is a stretch between two points whichever way it runs
func pairOf(a, b geom.Vec) [2]point {
	pa, pb := pointAt(a), pointAt(b)
	if pb[0] < pa[0] || pb[0] == pa[0] && pb[1] < pa[1] {
		pa, pb = pb, pa
	}
	return [2]point{pa, pb}
}

func near(a, b geom.Vec) bool {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) < OnLine
}

// off is how far at lies from the stretch from a to b
func off(at, a, b geom.Vec) float64 {
	p, q, r := xy{float64(a.X), float64(a.Y)}, xy{float64(b.X), float64(b.Y)},
		xy{float64(at.X), float64(at.Y)}
	d := q.sub(p)
	l := d.x*d.x + d.y*d.y
	if l == 0 {
		return math.Hypot(r.x-p.x, r.y-p.y)
	}
	t := math.Max(0, math.Min(1, ((r.x-p.x)*d.x+(r.y-p.y)*d.y)/l))
	return math.Hypot(r.x-p.x-d.x*t, r.y-p.y-d.y*t)
}

// crossOf is where the stretches from a to b and from c to d cross, t along the first and u
// along the second, their ends counted
func crossOf(a, b, c, d geom.Vec) (t, u float64, ok bool) {
	p, q := xy{float64(a.X), float64(a.Y)}, xy{float64(b.X), float64(b.Y)}
	r, s := xy{float64(c.X), float64(c.Y)}, xy{float64(d.X), float64(d.Y)}
	ab, cd := q.sub(p), s.sub(r)
	den := ab.cross(cd)
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	t, u = r.sub(p).cross(cd)/den, r.sub(p).cross(ab)/den
	return t, u, t >= 0 && t <= 1 && u >= 0 && u <= 1
}

func along(a, b geom.Vec, t float64) geom.Vec {
	return geom.NewVec(float32(float64(a.X)+float64(b.X-a.X)*t),
		float32(float64(a.Y)+float64(b.Y-a.Y)*t))
}
