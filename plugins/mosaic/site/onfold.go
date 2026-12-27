package site

import "math"

// How much nearer another part of its line than its own a band's edge may lie, how far
// either way along the line from a station its own part reaches, how far apart along a line a
// band held is looked for and how finely its start is found, metres.
const (
	foldNear  = 0.05
	foldOwn   = 1.0
	foldApart = 1.0
	foldFine  = 0.1
)

// off is how far a place lies from the line between two stations of it
func (l *line) off(p xy, from, to float64) float64 {
	best := math.Inf(1)
	for k := 1; k < len(l.pts); k++ {
		if l.at[k] <= from || l.at[k-1] >= to {
			continue
		}
		a, b := l.pts[k-1], l.pts[k]
		if l.at[k-1] < from {
			a = l.point(from)
		}
		if l.at[k] > to {
			b = l.point(to)
		}
		best = min(best, segDist(p, a, b))
	}
	return best
}

// held is how far out of the line at its station s a band's edge may stand, of x the way
// across from at, to the left where positive: as far as no part of the line lies nearer it
// than the line within foldOwn of the station. A band so ends on the line halfway to another
// leg of its own line and on the bisector of a corner of it.
func (l *line) held(s float64, at, across xy, x float64) float64 {
	slack := func(x float64) float64 { return foldNear + 0.01*math.Abs(x) }
	free := func(x float64) bool {
		p := at.add(across.mul(x))
		return l.off(p, 0, l.total) >= l.off(p, s-foldOwn, s+foldOwn)-slack(x)
	}
	if x == 0 || free(x) {
		return x
	}
	lo, hi := 0.0, x
	for range 12 {
		if mid := (lo + hi) / 2; free(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	// the slack is taken back, or two legs side by side would each lie that far over the
	// other
	if back := slack(lo); math.Abs(lo) > back {
		return lo - math.Copysign(back, lo)
	}
	return 0
}

// foldMarks are the stations along a line where a band reaching right and left of it is
// held in by another leg of the line: where it begins and ends to be, and every foldApart
// between
func foldMarks(l *line, right, left float64) []float64 {
	var marks []float64
	bent := func(s float64) bool {
		at, dir := l.frame(s)
		across := dir.left()
		return l.held(s, at, across, right) != right || l.held(s, at, across, left) != left
	}
	was, last := false, 0.0
	for s := 0.0; s <= l.total; s += foldApart {
		is := bent(s)
		if is != was && s > 0 {
			lo, hi := last, s
			for hi-lo > foldFine {
				if mid := (lo + hi) / 2; bent(mid) == was {
					lo = mid
				} else {
					hi = mid
				}
			}
			marks = append(marks, (lo+hi)/2)
		}
		if is {
			marks = append(marks, s)
		}
		was, last = is, s
	}
	return marks
}

// unfolded holds a bed's bands from turning over: where an edge of one runs back between two
// sections, behind the line across either as they were laid, it stays at the place it would
// run back from and as high as it stands there, the bands fanning round it. The bed's two
// ends stay where they are laid.
func (b *Bed) unfolded() {
	last := len(b.Sections) - 1
	if last < 1 {
		return
	}
	// the middle of each section and the way across it, before any of it is held
	mids, across := make([]xy, last+1), make([]xy, last+1)
	for i := range b.Sections {
		s := &b.Sections[i]
		from, to := xyOf(s.At[0]), xyOf(s.At[len(s.At)-1])
		mids[i], across[i] = from.add(to).mul(0.5), to.sub(from)
	}
	// behind is whether a place lies behind the line across section i at its edge j, the bed
	// running way there
	behind := func(i, j int, p, way xy) bool {
		ahead := across[i].left()
		if ahead.dot(way) < 0 {
			ahead = ahead.mul(-1)
		}
		return p.sub(xyOf(b.Sections[i].At[j])).dot(ahead) < 0
	}
	back := func(from, to, j int) bool {
		way := mids[to].sub(mids[from])
		if len(b.Sections[from].At) != len(b.Sections[to].At) || way.len() < 1e-6 {
			return false
		}
		return behind(from, j, xyOf(b.Sections[to].At[j]), way) ||
			behind(to, j, xyOf(b.Sections[from].At[j]), way.mul(-1))
	}
	// held puts an edge of section i at the place and the height it has in section k
	held := func(i, k, j int) {
		s, to := &b.Sections[i], &b.Sections[k]
		if len(s.Tilts) < len(s.At) {
			tilts := make([]float32, len(s.At))
			copy(tilts, s.Tilts)
			s.Tilts = tilts
		}
		s.At[j], s.Tilts[j] = to.At[j], to.Height+to.Tilt(j)-s.Height
	}
	for i := 1; i < last; i++ {
		for j := range b.Sections[i].At {
			if back(i-1, i, j) {
				held(i, i-1, j)
			}
		}
	}
	for i := last - 1; i >= 1; i-- {
		for j := range b.Sections[i].At {
			if back(i, i+1, j) {
				held(i, i+1, j)
			}
		}
	}
}
