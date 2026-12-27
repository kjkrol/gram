package addresses

import (
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// metres: how far apart a street's name is written along it, the shortest street named, how
// far either way a street's way is taken over, how far a street may stray from the straight
// line of its name, and how far out of its wall a house's number stands
const (
	signEvery = 180
	signLeast = 24
	signReach = 8
	signSway  = 2.5
	signStep  = 4
	plateOut  = 0.4
)

// sign is a street's name at a place of its line: the way the street runs there, and how long
// a stretch of it round the place runs straight enough to write along
type sign struct {
	at, way geom.Vec
	z, run  float32
	name    string
	rank    uint8
	// shown pixels, the name's as written, measured as it is first drawn
	wide, tall float32
}

// plate is a house's number by its door, with the street the map says it is of
type plate struct {
	at         geom.Vec
	z          float32
	number     string
	street     string
	wide, tall float32
}

// ranks are the roads' classes from the greatest, a street named the sooner the lower its rank
var ranks = [][]string{
	{"motorway", "trunk", "primary"},
	{"secondary"},
	{"tertiary"},
	{"unclassified", "residential", "living_street", "pedestrian"},
}

func rankOf(highway string) uint8 {
	for r, classes := range ranks {
		if slices.Contains(classes, highway) || slices.Contains(classes, highway+"_link") {
			return uint8(r)
		}
	}
	return uint8(len(ranks))
}

// signsOf are the names of the streets among features, a road's lines of one name met end to
// end taken as one street, a road in a tunnel left out
func signsOf(features []mapfile.Feature) []sign {
	type street struct {
		rank  uint8
		lines [][]geom.Vec
	}
	streets := map[string]*street{}
	var names []string
	for _, f := range features {
		name, highway := f.Tags["name"], f.Tags["highway"]
		under := f.Tags["tunnel"] != "" && f.Tags["tunnel"] != "no"
		if f.Shape != mapfile.Line || name == "" || highway == "" || under || len(f.Path) < 2 {
			continue
		}
		s := streets[name]
		if s == nil {
			s = &street{rank: rankOf(highway)}
			streets[name] = s
			names = append(names, name)
		}
		s.rank = min(s.rank, rankOf(highway))
		s.lines = append(s.lines, f.Path)
	}
	slices.Sort(names)
	var out []sign
	for _, name := range names {
		s := streets[name]
		for _, line := range chained(s.lines) {
			out = along(out, line, name, s.rank)
		}
	}
	return out
}

// chained joins the lines that meet end to end, the straighter way on where more than two meet
func chained(lines [][]geom.Vec) [][]geom.Vec {
	type key [2]int32
	at := func(v geom.Vec) key { return key{int32(f32.Round(v.X * 2)), int32(f32.Round(v.Y * 2))} }
	ends := map[key][]int{}
	for i, l := range lines {
		ends[at(l[0])] = append(ends[at(l[0])], i)
		ends[at(l[len(l)-1])] = append(ends[at(l[len(l)-1])], i)
	}
	used := make([]bool, len(lines))
	grow := func(chain []geom.Vec) []geom.Vec {
		for {
			n := len(chain)
			tail, before := chain[n-1], chain[n-2]
			best, most, turned := -1, float32(-2), false
			for _, j := range ends[at(tail)] {
				if used[j] {
					continue
				}
				l := lines[j]
				back := at(l[0]) != at(tail)
				next := l[1]
				if back {
					next = l[len(l)-2]
				}
				if d := cosine(tail.X-before.X, tail.Y-before.Y, next.X-tail.X,
					next.Y-tail.Y); d > most {
					best, most, turned = j, d, back
				}
			}
			if best < 0 {
				return chain
			}
			used[best] = true
			l := lines[best]
			if turned {
				l = slices.Clone(l)
				slices.Reverse(l)
			}
			chain = append(chain, l[1:]...)
		}
	}
	var out [][]geom.Vec
	for i, l := range lines {
		if used[i] {
			continue
		}
		used[i] = true
		chain := grow(slices.Clone(l))
		slices.Reverse(chain)
		out = append(out, grow(chain))
	}
	return out
}

func cosine(ax, ay, bx, by float32) float32 {
	l := f32.Hypot(ax, ay) * f32.Hypot(bx, by)
	if l == 0 {
		return -1
	}
	return (ax*bx + ay*by) / l
}

// along adds the signs of name along line, one a signEvery of it
func along(out []sign, line []geom.Vec, name string, rank uint8) []sign {
	total := float32(0)
	for i := 1; i < len(line); i++ {
		total += f32.Hypot(line[i].X-line[i-1].X, line[i].Y-line[i-1].Y)
	}
	if total < signLeast {
		return out
	}
	n := max(1, int(f32.Round(total/signEvery)))
	for k := range n {
		s := (float32(k) + 0.5) * total / float32(n)
		at := pointAt(line, s)
		a, b := pointAt(line, s-signReach), pointAt(line, s+signReach)
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		if l == 0 {
			continue
		}
		way := geom.NewVec((b.X-a.X)/l, (b.Y-a.Y)/l)
		half := float32(0)
		for h := float32(signStep); h <= min(s, total-s); h += signStep {
			if strays(pointAt(line, s-h), at, way) || strays(pointAt(line, s+h), at, way) {
				break
			}
			half = h
		}
		out = append(out, sign{at: at, way: way, run: 2 * half, name: name, rank: rank})
	}
	return out
}

func strays(p, at, way geom.Vec) bool {
	return f32.Abs((p.X-at.X)*way.Y-(p.Y-at.Y)*way.X) > signSway
}

// pointAt is the point s metres along line, its nearer end past either
func pointAt(line []geom.Vec, s float32) geom.Vec {
	if s <= 0 {
		return line[0]
	}
	for i := 1; i < len(line); i++ {
		a, b := line[i-1], line[i]
		l := f32.Hypot(b.X-a.X, b.Y-a.Y)
		if s <= l && l > 0 {
			return geom.NewVec(a.X+(b.X-a.X)*s/l, a.Y+(b.Y-a.Y)*s/l)
		}
		s -= l
	}
	return line[len(line)-1]
}

// platesOf are the numbers of the houses among features that have a door, each before it
func platesOf(features []mapfile.Feature) []plate {
	numbers, streets := map[string]string{}, map[string]string{}
	for _, f := range features {
		if n := f.Tags["addr:housenumber"]; n != "" && f.ID != "" {
			numbers[f.ID] = n
			streets[f.ID] = f.Tags["addr:street"]
		}
	}
	var out []plate
	for _, b := range mapfile.Footprints(features) {
		n := numbers[b.ID]
		if n == "" {
			continue
		}
		ends, way, ok := b.Sill()
		if !ok {
			continue
		}
		out = append(out, plate{number: n, street: streets[b.ID], at: geom.NewVec(
			(ends[0].X+ends[1].X)/2+way.X*plateOut,
			(ends[0].Y+ends[1].Y)/2+way.Y*plateOut)})
	}
	return out
}
