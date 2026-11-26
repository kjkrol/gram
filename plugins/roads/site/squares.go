package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// a stretch of pedestrian street lying in a square, with its whole width, for this share of
// its length or more is the square's own way across it, from the mosaic's proof
const squareShare = 0.5

// Square is a pedestrian area of the map, or a car park of Network.Parks, the ground its
// outline closes round, the area on the outline's left.
type Square struct {
	Outline []geom.Vec
	// Deep is how far its innermost place, Inmost, lies from its outline, at least deepMost
	// where it lies farther.
	Deep   float32
	Inmost geom.Vec
	box    bounds
}

// bounds is a box round places
type bounds struct{ lo, hi xy }

func boundsOf(p []xy) bounds {
	b := bounds{p[0], p[0]}
	for _, q := range p {
		b.lo = xy{math.Min(b.lo.x, q.x), math.Min(b.lo.y, q.y)}
		b.hi = xy{math.Max(b.hi.x, q.x), math.Max(b.hi.y, q.y)}
	}
	return b
}

func (b bounds) has(p xy) bool {
	return p.x >= b.lo.x && p.y >= b.lo.y && p.x <= b.hi.x && p.y <= b.hi.y
}

// squaresOf are the areas of a kind among a level's features, one the map draws within a larger
// one left out: it draws the same ground twice; keep says which of them it lays
func squaresOf(features []mapfile.Feature, k mapfile.Kind, keep func(mapfile.Feature) bool,
) []Square {
	var all [][]xy
	for _, f := range features {
		if f.Kind() != k || f.Shape != mapfile.Area || !keep(f) {
			continue
		}
		var p []xy
		for _, v := range f.Path {
			if q := xyOf(v); len(p) == 0 || q.sub(p[len(p)-1]).len() > 0.02 {
				p = append(p, q)
			}
		}
		if len(p) > 1 && p[0].sub(p[len(p)-1]).len() <= 0.02 {
			p = p[:len(p)-1]
		}
		if len(p) < 3 || areaOf(p) == 0 {
			continue
		}
		if areaOf(p) < 0 {
			reverse(p)
		}
		all = append(all, p)
	}
	var out []Square
	for i, a := range all {
		within := false
		for j, b := range all {
			if j == i || areaOf(b) < areaOf(a) || areaOf(b) == areaOf(a) && j > i {
				continue
			}
			in := 0
			for _, p := range a {
				if inside(b, p) || edgeDist(b, p) < 0.5 {
					in++
				}
			}
			within = within || 2*in >= len(a)
		}
		if !within {
			deep, at := deepOf(a)
			out = append(out, Square{Outline: vecs(a), Deep: deep, Inmost: at.placed(),
				box: boundsOf(a)})
		}
	}
	return out
}

// squared reports whether a piece of pedestrian street lies in a square for squareShare of its
// length or more, its whole width within the outline
func squared(pts []xy, half float64, squares []Square) bool {
	if len(squares) == 0 {
		return false
	}
	deep := func(p xy) bool {
		for _, sq := range squares {
			if sq.holds(p) && edgeDist(xys(sq.Outline), p) >= half {
				return true
			}
		}
		return false
	}
	var length, in float64
	for k := 1; k < len(pts); k++ {
		a, b := pts[k-1], pts[k]
		l := b.sub(a).len()
		n := max(1, int(math.Ceil(l/0.5)))
		for s := range n {
			if deep(a.add(b.sub(a).mul((float64(s) + 0.5) / float64(n)))) {
				in += l / float64(n)
			}
		}
		length += l
	}
	return length > 0 && in >= squareShare*length
}

// holds reports whether a place lies within the square
func (sq Square) holds(p xy) bool {
	if len(sq.Outline) == 0 || !sq.box.has(p) {
		return false
	}
	return inside(xys(sq.Outline), p)
}

// inside reports whether a place lies within a closed path, either way round
func inside(poly []xy, p xy) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

// edgeDist is how far a place lies from a closed path
func edgeDist(poly []xy, p xy) float64 {
	best := math.Inf(1)
	for i := range poly {
		best = math.Min(best, dist(p, poly[i], poly[(i+1)%len(poly)]))
	}
	return best
}

// parkedOff is why the network lays no car park of the tags, empty where it lays one: one the map
// says lies under the ground, in a building of storeys, on a roof, along a carriageway's lane or
// beside it, within the land the street's cross-section keeps
func parkedOff(tags map[string]string) string {
	switch {
	case tags["parking"] == "underground" || tags["location"] == "underground":
		return "under the ground"
	case tags["parking"] == "multi-storey":
		return "a building of storeys"
	case tags["parking"] == "rooftop":
		return "on a roof"
	case tags["parking"] == "lane":
		return "a carriageway's lane"
	case tags["parking"] == "street_side":
		return "beside a street's carriageway"
	case tagged(tags, "indoor"):
		return "indoors"
	}
	return ""
}
