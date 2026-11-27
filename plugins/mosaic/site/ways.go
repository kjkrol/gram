package site

import (
	"cmp"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// frame is a station as its rows are put on: its place on the path they are laid along, the
// way left there, the path and how far along it, and the ends of the stretch of the path its
// rows are laid along between with the way left at each, none where it stands alone
type frame struct {
	at, left    xy
	path        *line
	s           float64
	ends, lefts [2]xy
}

// numbered is the number of the next station laid, from 1
func (b *builder) numbered() int32 {
	b.frames = append(b.frames, frame{})
	return int32(len(b.frames))
}

// laidAlong reports whether a cell of a kind is a strip the rules lay by rows along a path
func laidAlong(k Kind) bool {
	switch k {
	case Lane, Pavement, Verge, Track, Pedestrian, Footway, Green, Steps, Separator:
		return true
	}
	return false
}

// how near the end of a cell's line another piece of it begins to go on from there, how far
// back from the end its first place may lie, and how far back the way the line ends is read
// from, metres: a line's last station may stand aside, on an end line's rows
const (
	wayGap   = 2 * spacing
	wayAback = 1.0
	wayLook  = 5.0
)

// ways works out each strip's cell's line from its points as they were laid: at every station
// its rows stand at, the place amid the cell's outermost rows across; the stations of one path
// in order along it, and of several paths the one of the most, the others' going on past an end
// of it joined there. The points forget their stations.
func (b *builder) ways() {
	type at struct {
		group  plane.Group
		laid   int32
		lo, hi float32
	}
	var ats []at
	for i := range b.board.Points {
		p := &b.board.Points[i]
		if p.laid > 0 && p.Group > 0 && !p.Drawn && laidAlong(b.board.Cells[p.Group-1].Kind) {
			ats = append(ats, at{p.Group, p.laid, p.off, p.off})
		}
		p.laid, p.off = 0, 0
	}
	slices.SortFunc(ats, func(x, y at) int {
		return cmp.Or(cmp.Compare(x.group, y.group), cmp.Compare(x.laid, y.laid))
	})
	b.board.Ways = make([][]geom.Vec, len(b.board.Cells))
	for i := 0; i < len(ats); {
		g := ats[i].group
		var stations []at
		for ; i < len(ats) && ats[i].group == g; i++ {
			if n := len(stations); n > 0 && stations[n-1].laid == ats[i].laid {
				stations[n-1].lo = min(stations[n-1].lo, ats[i].lo)
				stations[n-1].hi = max(stations[n-1].hi, ats[i].hi)
				continue
			}
			stations = append(stations, ats[i])
		}
		byPath := map[*line][]frame{}
		var paths []*line
		for _, st := range stations {
			f := b.frames[st.laid-1]
			if _, ok := byPath[f.path]; !ok {
				paths = append(paths, f.path)
			}
			mid := float64(st.lo+st.hi) / 2
			f.at = f.at.add(f.left.mul(mid))
			f.ends = [2]xy{f.ends[0].add(f.lefts[0].mul(mid)), f.ends[1].add(f.lefts[1].mul(mid))}
			byPath[f.path] = append(byPath[f.path], f)
		}
		pieces := make([][]xy, 0, len(paths))
		for _, p := range paths {
			fs := byPath[p]
			slices.SortStableFunc(fs, func(x, y frame) int { return cmp.Compare(x.s, y.s) })
			var piece []xy
			for _, f := range fs {
				if n := len(piece); n == 0 || f.at.sub(piece[n-1]).len() > 1e-6 {
					piece = append(piece, f.at)
				}
			}
			pieces = append(pieces, piece)
		}
		if b.board.Cells[g-1].Kind == Separator {
			pieces = amid(pieces)
		}
		way := chained(pieces)
		if len(way) < 2 {
			way = alone(byPath[paths[0]][0])
		}
		if b.board.Cells[g-1].Kind == Separator {
			way = halved(way)
		}
		if way = unfolded(way); len(way) >= 2 {
			b.board.Ways[g-1] = vecs(way)
		}
	}
}

// alone is the line of a cell whose rows stand at one station of its path alone: from the end
// of the stretch of the path they are laid along to the other, through the station, at its
// rows' middle across
func alone(f frame) []xy {
	if f.ends[0] == f.ends[1] {
		return nil
	}
	var way []xy
	for _, u := range [3]xy{f.ends[0], f.at, f.ends[1]} {
		if n := len(way); n == 0 || u.sub(way[n-1]).len() > 1e-6 {
			way = append(way, u)
		}
	}
	return way
}

// how far a line is read back and ahead of a place to tell whether it turns back there, and how
// near an end a place it turns back at cuts the line there, metres
const (
	foldReach = 1.0
	foldEnd   = 2.0
)

// unfolded is a line that turns back nowhere by more than a right angle within foldReach: cut at
// such a place within foldEnd of an end, without the place elsewhere
func unfolded(way []xy) []xy {
	for range len(way) {
		l := lineOf(way)
		k := foldAt(l)
		if k < 0 || len(way) < 3 {
			return way
		}
		switch {
		case l.at[k] <= foldEnd:
			way = way[k:]
		case l.total-l.at[k] <= foldEnd:
			way = way[:k+1]
		default:
			way = append(way[:k:k], way[k+1:]...)
		}
	}
	return way
}

// foldAt is the first place of a line where it turns back by more than a right angle, the way
// it comes over foldReach before against the way it goes over foldReach after; -1 none
func foldAt(l *line) int {
	for k := 1; k+1 < len(l.pts); k++ {
		in := l.pts[k].sub(l.point(l.at[k] - foldReach))
		out := l.point(l.at[k] + foldReach).sub(l.pts[k])
		if in.dot(out) < 0 {
			return k
		}
	}
	return -1
}

// chained is one line of a cell's pieces of it, each laid along a path of its own: the piece
// of the most places, of two alike the one beginning at the lesser place, then every other
// going on past one of its ends, from within wayGap of it, joined there
func chained(pieces [][]xy) []xy {
	slices.SortStableFunc(pieces, func(a, c []xy) int {
		return cmp.Or(cmp.Compare(len(c), len(a)), cmp.Compare(a[0].x, c[0].x),
			cmp.Compare(a[0].y, c[0].y))
	})
	way := slices.Clone(pieces[0])
	used := make([]bool, len(pieces))
	used[0] = true
	for joined := true; joined; {
		joined = false
		l := lineOf(way)
		if len(l.pts) < 2 {
			break
		}
		for k, p := range pieces {
			if used[k] || len(p) < 2 {
				continue
			}
			if on, ok := onward(l, p); ok {
				switch on {
				case tail:
					way = append(way, p...)
				case tailBack:
					way = append(way, reversed(p)...)
				case head:
					way = append(reversed(p), way...)
				case headBack:
					way = append(slices.Clone(p), way...)
				}
				used[k], joined = true, true
				break
			}
		}
	}
	return way
}

// amid are a separator's pieces of its line with those laid along its kerb across from the
// longest, half their places or more beside it within sepAcross, made one with it: each of its
// places moved halfway to the nearest place beside it of theirs, or as the nearest of its
// places that has one, so its line runs once amid its two kerbs, not up one and back down the
// other
func amid(pieces [][]xy) [][]xy {
	slices.SortStableFunc(pieces, func(a, c []xy) int {
		return cmp.Or(cmp.Compare(len(c), len(a)), cmp.Compare(a[0].x, c[0].x),
			cmp.Compare(a[0].y, c[0].y))
	})
	if len(pieces[0]) < 2 {
		return pieces
	}
	main := lineOf(pieces[0])
	beside := func(l *line, u xy) (xy, bool) {
		s, off := l.foot(u)
		return l.point(s), s >= 0 && s <= l.total && math.Abs(off) <= sepAcross
	}
	var across []*line
	out := [][]xy{nil}
	for _, p := range pieces[1:] {
		n := 0
		for _, u := range p {
			if _, ok := beside(main, u); ok {
				n++
			}
		}
		if len(p) >= 2 && 2*n >= len(p) {
			across = append(across, lineOf(p))
		} else {
			out = append(out, p)
		}
	}
	if len(across) == 0 {
		return pieces
	}
	way := slices.Clone(pieces[0])
	half := make([]xy, len(way))
	held := make([]bool, len(way))
	for k, u := range way {
		near := math.Inf(1)
		for _, l := range across {
			if q, ok := beside(l, u); ok && q.sub(u).len() < near {
				half[k], held[k], near = q.sub(u).mul(0.5), true, q.sub(u).len()
			}
		}
	}
	// a place with none of theirs beside it is moved as the nearest one with one is
	for k := range way {
		for d := 0; d < len(way); d++ {
			if j := k - d; j >= 0 && held[j] {
				way[k] = way[k].add(half[j])
				break
			}
			if j := k + d; j < len(way) && held[j] {
				way[k] = way[k].add(half[j])
				break
			}
		}
	}
	out[0] = way
	return out
}

// halved is a separator's line run out to its tip, the place farthest from its nearer end, and
// back, along its kerbs one after the other, made one amid the two: the longer way made one
// with the other, half its places or more beside it within halvedAcross short of the tip, as
// amid makes a piece laid along the kerb across; any other line as it is
func halved(way []xy) []xy {
	if len(way) < 3 {
		return way
	}
	// the tip: the place farthest from the nearer of the line's ends
	first, last := way[0], way[len(way)-1]
	k, far := 1, -1.0
	for j := 1; j < len(way)-1; j++ {
		if d := math.Min(way[j].sub(first).len(), way[j].sub(last).len()); d > far {
			k, far = j, d
		}
	}
	out, back := slices.Clone(way[:k+1]), reversed(way[k:])
	if lineOf(out).total < lineOf(back).total {
		out, back = back, out
	}
	l := lineOf(out)
	n := 0
	for _, u := range back {
		if s, off := l.foot(u); s >= 0 && s <= l.total-1 && math.Abs(off) <= halvedAcross {
			n++
		}
	}
	if 2*n < len(back) {
		return way
	}
	if one := amid([][]xy{out, back}); len(one) == 1 {
		return one[0]
	}
	return way
}

// how far apart a separator's line's way out and way back may run and be made one, metres: a
// separator is land too narrow for two verges
const halvedAcross = 5.0

// how far across a separator its kerbs' pieces of its line may lie apart and be made one,
// metres
const sepAcross = 10.0

// how a piece goes on past a line: at its tail or its head, either way round
type goesOn uint8

const (
	tail goesOn = iota
	tailBack
	head
	headBack
)

// onward says whether and how a piece goes on past an end of a line, the way the line ends
// there: its end nearer the line's within wayGap of it, not wayAback short of it, its middle
// place past it
func onward(l *line, p []xy) (goesOn, bool) {
	first, last, mid := p[0], p[len(p)-1], p[len(p)/2]
	look := math.Min(wayLook, l.total/2)
	ends := [2]xy{l.pts[0], l.pts[len(l.pts)-1]}
	out := [2]xy{ends[0].sub(l.point(look)).unit(), ends[1].sub(l.point(l.total - look)).unit()}
	best, found, near := goesOn(0), false, wayGap
	for _, try := range [4]struct {
		near xy
		end  int
		on   goesOn
	}{{first, 1, tail}, {last, 1, tailBack}, {last, 0, headBack}, {first, 0, head}} {
		e := ends[try.end]
		d := try.near.sub(e).len()
		if d > near || try.near.sub(e).dot(out[try.end]) < -wayAback ||
			mid.sub(e).dot(out[try.end]) <= 0 {
			continue
		}
		best, found, near = try.on, true, d
	}
	return best, found
}

// outlined numbers a station a point of a cell laid round an outline stands at, the point's
// own place on the outline's line, so the cell's line runs round it
func (b *builder) outlined(round *line, at xy) int32 {
	n := b.numbered()
	s, _ := round.foot(at)
	b.frames[n-1] = frame{at: at, path: round, s: s}
	return n
}

func reversed(p []xy) []xy {
	out := slices.Clone(p)
	reverse(out)
	return out
}
