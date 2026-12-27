package mapfile

import (
	"math"
	"slices"
	"strconv"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// A building of a map, metres: how wide a door is where its entrance tells no width, how near
// an outline an entrance lies to be a door in it, how far from a wall's end a door's edge
// keeps, and how far off square a corner may be, the cosine of its angle.
const (
	doorWide     float32 = 1.2
	entranceNear float32 = 0.5
	doorInset    float32 = 0.3
	squareWithin float32 = 0.03
)

// FloorOver is how far over the ground of its walled cell a building's floor lies, metres: the
// ground under it is laid level that far under the ground before its door.
const FloorOver = 0.1

// Footprint is a building of a map standing on the ground: a rectangle turned as it lies, or
// an outline of any corners in the box of one, with what its tags tell of it and its door.
type Footprint struct {
	// ID is its feature's own name; Tag what its building tag says it is, Levels its storeys,
	// one where the map tells none.
	ID     string
	Tag    string
	Levels int
	// Mid is its middle, Size how long and how wide it is, Turn how many degrees its length
	// is turned from the x axis towards the y.
	Mid  geom.Vec
	Size geom.Vec
	Turn float32
	// Door is the middle of its door on its outline and Wide how wide the door is; Wide zero,
	// it has none.
	Door geom.Vec
	Wide float32
	// Ring is its outline corner after corner where that is no rectangle, Mid, Size and Turn
	// then the box round it along its longest wall; such a one has no Door, and Doors are the
	// entrances lying on its outline, every one.
	Ring  []geom.Vec
	Doors []geom.Vec
}

// Footprints are the buildings among features, an area of the kind Building each: one whose
// outline is a rectangle with its door the entrance lying on its outline, another by its Ring.
func Footprints(features []Feature) []Footprint {
	var out []Footprint
	for _, f := range features {
		if f.Kind() != Building {
			continue
		}
		if b, ok := footprintOf(f); ok {
			out = append(out, b)
		}
	}
	idx := nearIndex(out)
	for _, f := range features {
		if f.Kind() != Entrance || len(f.Path) == 0 {
			continue
		}
		best, near, at := -1, entranceNear, geom.Vec{}
		for _, i := range idx.at(f.Path[0]) {
			if out[i].Wide > 0 && out[i].Ring == nil {
				continue
			}
			if p, d := out[i].nearest(f.Path[0]); d <= near {
				best, near, at = i, d, p
			}
		}
		if best < 0 {
			continue
		}
		if out[best].Ring != nil {
			out[best].Doors = append(out[best].Doors, at)
			continue
		}
		wide := doorWide
		if v, err := strconv.ParseFloat(f.Tags["width"], 32); err == nil && v > 0 {
			wide = float32(v)
		}
		out[best].door(at, wide)
	}
	return out
}

func footprintOf(f Feature) (Footprint, bool) {
	ring := f.Path
	if n := len(ring); n > 1 && ring[0] == ring[n-1] {
		ring = ring[:n-1]
	}
	if len(ring) < 3 {
		return Footprint{}, false
	}
	if !squared(ring) {
		return ringed(f, ring), true
	}
	var mid geom.Vec
	for _, p := range ring {
		mid = mid.Add(geom.NewVec(p.X/4, p.Y/4))
	}
	long, short := ring[1].Sub(ring[0]), ring[2].Sub(ring[1])
	if f32.Hypot(short.X, short.Y) > f32.Hypot(long.X, long.Y) {
		long, short = short, long
	}
	turn := float32(math.Atan2(float64(long.Y), float64(long.X)) * 180 / math.Pi)
	switch {
	case turn > 90:
		turn -= 180
	case turn <= -90:
		turn += 180
	}
	b := Footprint{
		ID:     f.ID,
		Tag:    f.Tags["building"],
		Levels: levelsOf(f),
		Mid:    mid,
		Size:   geom.NewVec(f32.Hypot(long.X, long.Y), f32.Hypot(short.X, short.Y)),
		Turn:   turn,
	}
	return b, true
}

func levelsOf(f Feature) int {
	if v, err := strconv.ParseFloat(f.Tags["building:levels"], 32); err == nil && v >= 1 {
		return int(v)
	}
	return 1
}

// squared reports whether ring is a rectangle's four corners
func squared(ring []geom.Vec) bool {
	if len(ring) != 4 {
		return false
	}
	for i, p := range ring {
		a, b := ring[(i+1)%4].Sub(p), ring[(i+3)%4].Sub(p)
		la, lb := f32.Hypot(a.X, a.Y), f32.Hypot(b.X, b.Y)
		if la == 0 || lb == 0 || f32.Abs(a.X*b.X+a.Y*b.Y) > squareWithin*la*lb {
			return false
		}
	}
	return true
}

// ringed is the building of f standing on the outline ring, no rectangle: in the box round it
// along its longest wall
func ringed(f Feature, ring []geom.Vec) Footprint {
	var long geom.Vec
	for i, p := range ring {
		if d := ring[(i+1)%len(ring)].Sub(p); d.X*d.X+d.Y*d.Y > long.X*long.X+long.Y*long.Y {
			long = d
		}
	}
	turn := float32(math.Atan2(float64(long.Y), float64(long.X)) * 180 / math.Pi)
	switch {
	case turn > 90:
		turn -= 180
	case turn <= -90:
		turn += 180
	}
	sin, cos := f32.Sincos(turn * math.Pi / 180)
	lo, hi := geom.NewVec(f32.Inf(1), f32.Inf(1)), geom.NewVec(f32.Inf(-1), f32.Inf(-1))
	for _, p := range ring {
		u, v := p.X*cos+p.Y*sin, -p.X*sin+p.Y*cos
		lo, hi = geom.NewVec(min(lo.X, u), min(lo.Y, v)), geom.NewVec(max(hi.X, u), max(hi.Y, v))
	}
	u, v := (lo.X+hi.X)/2, (lo.Y+hi.Y)/2
	return Footprint{
		ID:     f.ID,
		Tag:    f.Tags["building"],
		Levels: levelsOf(f),
		Mid:    geom.NewVec(u*cos-v*sin, u*sin+v*cos),
		Size:   geom.NewVec(hi.X-lo.X, hi.Y-lo.Y),
		Turn:   turn,
		Ring:   slices.Clone(ring),
	}
}

// Outline is the building's outline, corner after corner: its Ring, else its rectangle.
func (b Footprint) Outline() []geom.Vec {
	if b.Ring != nil {
		return b.Ring
	}
	sin, cos := f32.Sincos(b.Turn * math.Pi / 180)
	u := geom.NewVec(cos*b.Size.X/2, sin*b.Size.X/2)
	v := geom.NewVec(-sin*b.Size.Y/2, cos*b.Size.Y/2)
	return []geom.Vec{
		b.Mid.Sub(u).Sub(v),
		b.Mid.Add(u).Sub(v),
		b.Mid.Add(u).Add(v),
		b.Mid.Sub(u).Add(v),
	}
}

// Facing is how a thing standing in the building is turned, degrees as Turn, its door at door in
// its own frame off its middle: the quarter turn of Turn bringing that door nearest the
// building's own, Turn itself where the building has none.
func (b Footprint) Facing(door [2]float32) float32 {
	if b.Wide <= 0 {
		return b.Turn
	}
	best, near := b.Turn, f32.Inf(1)
	for k := range 4 {
		turn := b.Turn + float32(k)*90
		sin, cos := f32.Sincos(turn * math.Pi / 180)
		at := geom.NewVec(b.Mid.X+cos*door[0]-sin*door[1], b.Mid.Y+sin*door[0]+cos*door[1])
		if d := f32.Hypot(at.X-b.Door.X, at.Y-b.Door.Y); d < near-facingSlack {
			best, near = turn, d
		}
	}
	if best > 180 {
		best -= 360
	}
	return best
}

// how much nearer the building's door one turn of a thing's must bring its own than another,
// metres, to be told the nearer
const facingSlack = 1e-3

// Sill is the door's threshold on the outline from end to end, and the way out across it;
// false where the building has no door.
func (b Footprint) Sill() (ends [2]geom.Vec, out geom.Vec, ok bool) {
	if b.Wide <= 0 {
		return ends, out, false
	}
	ring := b.Outline()
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		d := q.Sub(p)
		l := f32.Hypot(d.X, d.Y)
		u := geom.NewVec(d.X/l, d.Y/l)
		rel := b.Door.Sub(p)
		if along := rel.X*u.X + rel.Y*u.Y; f32.Abs(rel.X*u.Y-rel.Y*u.X) < 0.01 &&
			along > 0 && along < l {
			half := geom.NewVec(u.X*b.Wide/2, u.Y*b.Wide/2)
			out = geom.NewVec(u.Y, -u.X)
			if m := b.Mid.Sub(b.Door); out.X*m.X+out.Y*m.Y > 0 {
				out = geom.NewVec(-out.X, -out.Y)
			}
			return [2]geom.Vec{b.Door.Sub(half), b.Door.Add(half)}, out, true
		}
	}
	return ends, out, false
}

// footIndex finds the footprints whose outline may lie within entranceNear of a place, by
// square of footSquare metres, each footprint in every square its box so widened reaches
type footIndex map[[2]int32][]int

// the side of a footIndex's square, metres, and how much more than entranceNear a box is
// widened by, against the rounding of an outline's corners
const (
	footSquare float32 = 32
	footSlack  float32 = 0.01
)

func nearIndex(fps []Footprint) footIndex {
	idx := footIndex{}
	reach := entranceNear + footSlack
	for i, b := range fps {
		ring := b.Outline()
		lo, hi := ring[0], ring[0]
		for _, c := range ring[1:] {
			lo = geom.NewVec(min(lo.X, c.X), min(lo.Y, c.Y))
			hi = geom.NewVec(max(hi.X, c.X), max(hi.Y, c.Y))
		}
		x0, y0 := footSquareOf(lo.X-reach), footSquareOf(lo.Y-reach)
		x1, y1 := footSquareOf(hi.X+reach), footSquareOf(hi.Y+reach)
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				idx[[2]int32{x, y}] = append(idx[[2]int32{x, y}], i)
			}
		}
	}
	return idx
}

func footSquareOf(v float32) int32 { return int32(math.Floor(float64(v / footSquare))) }

// at is the footprints that may have p within entranceNear of their outline, in the order of
// the list the index was made of
func (idx footIndex) at(p geom.Vec) []int {
	return idx[[2]int32{footSquareOf(p.X), footSquareOf(p.Y)}]
}

// nearest is the place of the outline nearest p and how far off it lies
func (b Footprint) nearest(p geom.Vec) (geom.Vec, float32) {
	ring := b.Outline()
	best, at := f32.Inf(1), geom.Vec{}
	for i, a := range ring {
		d := ring[(i+1)%len(ring)].Sub(a)
		t := ((p.X-a.X)*d.X + (p.Y-a.Y)*d.Y) / (d.X*d.X + d.Y*d.Y)
		q := geom.NewVec(a.X+d.X*min(max(t, 0), 1), a.Y+d.Y*min(max(t, 0), 1))
		if e := f32.Hypot(p.X-q.X, p.Y-q.Y); e < best {
			best, at = e, q
		}
	}
	return at, best
}

// door puts the building's door at a place of its outline, as wide as wide where its wall
// has the room, within the wall's ends
func (b *Footprint) door(at geom.Vec, wide float32) {
	ring := b.Outline()
	for i, p := range ring {
		d := ring[(i+1)%len(ring)].Sub(p)
		l := f32.Hypot(d.X, d.Y)
		u := geom.NewVec(d.X/l, d.Y/l)
		rel := at.Sub(p)
		if f32.Abs(rel.X*u.Y-rel.Y*u.X) > 0.01 {
			continue
		}
		wide = min(wide, l-2*doorInset)
		if wide <= 0 {
			return
		}
		along := min(max(rel.X*u.X+rel.Y*u.Y, wide/2+doorInset), l-wide/2-doorInset)
		b.Door, b.Wide = geom.NewVec(p.X+u.X*along, p.Y+u.Y*along), wide
		return
	}
}
