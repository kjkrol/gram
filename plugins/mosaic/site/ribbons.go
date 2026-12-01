package site

import (
	"math"
	"slices"

	"github.com/kjkrol/mosaic/plane"
)

// how many rounds of stations the ribbons take: those laid in one round stand near another
// ribbon's lanes in the next
const ribbonRounds = 3

// ribbon is a road told plainly as it was laid: its line, the offsets of its lanes and of its
// banks, how far its carriageway's edges stand off its path, and its points among the
// candidates
type ribbon struct {
	line         plane.Line
	path         *line
	lanes, banks []float32
	edge         float64
	points       []int
	road         int
	kind         Kind
}

// tellPlainly lays a road told plainly, its lanes and its banks along a line, and keeps it as
// a ribbon whose lanes other ribbons' points may yet take
func (b *builder) tellPlainly(r *road, l plane.Line, lanes, banks []float32) {
	rb := ribbon{line: l, path: r.path, lanes: lanes, banks: banks, edge: float64(r.rows.half),
		road: r.si}
	// its carriageway's own kind: a track and a pedestrian street are no asphalt from afar
	rb.kind = Lane
	for _, strip := range r.s.Across.Strips {
		if strip.Kind.Within() {
			rb.kind = kindOf(strip.Kind)
			break
		}
	}
	from := len(b.cands)
	l.Offsets = lanes
	b.plain(l, rb.kind)
	l.Offsets = banks
	b.plain(l, Bank)
	for i := from; i < len(b.cands); i++ {
		rb.points = append(rb.points, i)
	}
	b.ribbons = append(b.ribbons, rb)
}

// how far a ribbon's banks stand off its path, in its carriageway's half widths
const bankOff = 1.5

// clearRibbons lets go of the banks told plainly, a road's and a junction's, that stand
// within another road's own rows, nearer its path than its banks along it, or on a junction's
// ground: a bank there is drawn as the land on the other's carriageway
func (b *builder) clearRibbons() {
	owner := map[int]int{}
	widest := 0.0
	for _, rb := range b.ribbons {
		widest = math.Max(widest, rb.edge)
		for _, i := range rb.points {
			owner[i] = rb.road
		}
	}
	for i := range b.cands {
		c := &b.cands[i]
		if !c.plain || c.kind != Bank || c.gone {
			continue
		}
		self, own := owner[i]
		if !own {
			self = -1
		}
		at := xyOf(c.p.At)
		c.gone = b.onRows(at, self, widest)
		for _, j := range b.juncs {
			if c.gone || j == nil || at.x < j.lo.x || at.y < j.lo.y || at.x > j.hi.x ||
				at.y > j.hi.y {
				continue
			}
			c.gone = own && inside(j.outline, at)
		}
	}
}

// onRows reports whether a place lies within the rows of a road told plainly, not self's:
// nearer its path than its banks stand, along it; widest the widest such road's half
func (b *builder) onRows(at xy, self int, widest float64) bool {
	on := false
	b.others(at, self, bankOff*widest, func(o *road, off, along float64) {
		on = on || along > 0 && along < o.path.total &&
			math.Abs(off) < bankOff*float64(o.rows.half)-0.05
	})
	return on
}

// holdRibbons lays a ribbon's stations closer wherever another ribbon's point stands near
// enough an edge of its lanes to take it between two stations: an edge amid stations s apart
// holds against a point no nearer it than the lanes' own, sqrt((s/2)² + (edge/2)²)
func (b *builder) holdRibbons() {
	for range ribbonRounds {
		owner := map[int]int{}
		near := map[[2]int][]int{}
		for ri, rb := range b.ribbons {
			for _, i := range rb.points {
				if b.cands[i].gone {
					continue
				}
				owner[i] = ri
				near[ribbonSquare(xyOf(b.cands[i].p.At))] = append(
					near[ribbonSquare(xyOf(b.cands[i].p.At))], i)
			}
		}
		laid := false
		for ri := range b.ribbons {
			laid = b.holdRibbon(ri, owner, near) || laid
		}
		if !laid {
			return
		}
	}
}

// the side of the squares the ribbons' points are found by place in, metres
const ribbonSide = 16

func ribbonSquare(p xy) [2]int {
	return [2]int{int(math.Floor(p.x / ribbonSide)), int(math.Floor(p.y / ribbonSide))}
}

// holdRibbon lays a ribbon's stations closer between each two of its stations another
// ribbon's point would take its lanes' edge between; whether it laid any
func (b *builder) holdRibbon(ri int, owner map[int]int, near map[[2]int][]int) bool {
	rb := &b.ribbons[ri]
	var at []float64
	for _, i := range rb.points {
		if b.cands[i].kind != Bank {
			s, _ := rb.path.foot(xyOf(b.cands[i].p.At))
			at = append(at, math.Round(s*100)/100)
		}
	}
	slices.Sort(at)
	at = slices.Compact(at)
	half := rb.edge / 2
	laid := false
	for k := 1; k < len(at); k++ {
		s0, s1 := at[k-1], at[k]
		apart := s1 - s0
		// the farthest an edge's place lies from the lanes' own points, and the most apart the
		// stations may stand where another's point lies nearer
		own := math.Hypot(apart/2, half)
		most := apart
		gap := lineOf(rb.path.between(s0, s1))
		lo, hi := rb.path.point(s0), rb.path.point(s1)
		reach := own + rb.edge
		x0, y0 := math.Min(lo.x, hi.x)-reach, math.Min(lo.y, hi.y)-reach
		x1, y1 := math.Max(lo.x, hi.x)+reach, math.Max(lo.y, hi.y)+reach
		for sx := int(math.Floor(x0 / ribbonSide)); sx <= int(math.Floor(x1/ribbonSide)); sx++ {
			for sy := int(math.Floor(y0 / ribbonSide)); sy <= int(math.Floor(y1/ribbonSide)); sy++ {
				for _, i := range near[[2]int{sx, sy}] {
					if owner[i] == ri {
						continue
					}
					s, off := gap.foot(xyOf(b.cands[i].p.At))
					d := math.Abs(off) - rb.edge
					if s <= 0 || s >= gap.total || d <= half {
						continue
					}
					if mine := math.Hypot(math.Min(s, gap.total-s), half); d < mine {
						most = math.Min(most, 2*math.Sqrt(d*d-half*half))
					}
				}
			}
		}
		if most >= apart {
			continue
		}
		b.layBetween(ri, s0, s1, most)
		laid = true
	}
	return laid
}

// layBetween lays a ribbon's lanes and banks again between two of its stations, no farther
// apart than most, the stations at the ends left as they stand
func (b *builder) layBetween(ri int, s0, s1, most float64) {
	rb := &b.ribbons[ri]
	l := rb.line
	l.Path = vecs(rb.path.between(s0, s1))
	l.Spacing = float32(math.Max(most, 1))
	l.Head, l.Tail = 0, 0
	for k, offsets := range [2][]float32{rb.lanes, rb.banks} {
		l.Offsets = offsets
		for _, p := range pointsOf(l) {
			if s, _ := rb.path.foot(xyOf(p.At)); s < s0+0.05 || s > s1-0.05 {
				continue
			}
			p.Drawn = true
			kind := rb.kind
			if k == 1 {
				kind = Bank
			}
			rb.points = append(rb.points, len(b.cands))
			b.add(cand{p: p, kind: kind, plain: true})
		}
	}
}
