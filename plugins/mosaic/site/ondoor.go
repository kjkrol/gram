package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A door's approach, metres but the climbs, a rise a metre along: how near a door a footway's
// loose end lies to lead to it, how far the way lies level before the door, how steep a path
// climbs to a door with no landing, how steep the flight of an approach climbs where it has
// the room, how far a building's floor comes towards the street its approach leaves for the
// flight to reach it, how far apart the places a flight's foot is looked for at lie, and the
// least a path beside a flight is long.
const (
	doorNear      = 1.0
	doorLanding   = 1.2
	doorGentle    = 0.08
	flightPitch   = 0.5
	floorGive     = 3.0
	approachStep  = 0.25
	approachLeast = 2.0
)

// laying is what the footways were laid by, kept for the approaches laid anew as buildings
// stand
type laying struct {
	n *roads.Network
	g func(xy) float32
	r *rims
}

// approach is a footway's bed leading to a building's door: the bed, the footway's end at the
// door, and how high its other end stands
type approach struct {
	bed, e int
	street float64
}

// top is how high a footway's bed is walked at a section
func top(b *Bed, i int) float64 {
	return float64(b.Sections[i].Height + lifted(b, i, walkOf(b.Bands)))
}

// doors finds the buildings whose door lies within doorNear of a place, by square
type doors struct {
	of []mapfile.Footprint
	by map[[2]int32][]int
}

// doorSquare is the side of the squares doors are found by, metres
const doorSquare = 16.0

func doorAt(p geom.Vec) [2]int32 {
	return [2]int32{int32(math.Floor(float64(p.X) / doorSquare)),
		int32(math.Floor(float64(p.Y) / doorSquare))}
}

func doorsOf(buildings []mapfile.Footprint) doors {
	d := doors{of: buildings, by: map[[2]int32][]int{}}
	for i, b := range buildings {
		if b.Wide > 0 {
			d.by[doorAt(b.Door)] = append(d.by[doorAt(b.Door)], i)
		}
	}
	return d
}

func (d doors) near(p geom.Vec) []int {
	var out []int
	c := doorAt(p)
	for x := c[0] - 1; x <= c[0]+1; x++ {
		for y := c[1] - 1; y <= c[1]+1; y++ {
			for _, i := range d.by[[2]int32{x, y}] {
				if off := d.of[i].Door.Sub(p); math.Hypot(float64(off.X), float64(off.Y)) <=
					doorNear {
					out = append(out, i)
				}
			}
		}
	}
	return out
}

// approaches are the footways leading to buildings' doors, by building: each with a loose end
// within doorNear of its door
func (o *On) approaches(buildings []mapfile.Footprint) map[int]approach {
	if o.foots == nil {
		return nil
	}
	doors := doorsOf(buildings)
	out := map[int]approach{}
beds:
	for bi := range o.Beds {
		b := &o.Beds[bi]
		if b.Footway < 0 || b.Flight() || len(b.Sections) < 2 {
			continue
		}
		f := &o.foots.n.Footways[b.Footway]
		for e, p := range [2]geom.Vec{f.Path[0], f.Path[len(f.Path)-1]} {
			if f.Ends[e].Meets != roads.Loose {
				continue
			}
			for _, i := range doors.near(p) {
				if _, led := out[i]; led {
					continue
				}
				other := (1 - e) * (len(b.Sections) - 1)
				out[i] = approach{bed: bi, e: e, street: top(b, other)}
				continue beds
			}
		}
	}
	return out
}

// run is how far an approach climbs between its landing at the door and its way level on what
// it meets
func (o *On) run(a approach) float64 {
	f := &o.foots.n.Footways[o.Beds[a.bed].Footway]
	return max(lineOf(xys(f.Path)).total-doorLanding-footFlat, 0)
}

// reached is a building's floor as its approach reaches it: brought towards the height of
// what the approach leaves for, by floorGive at the most, till a flight at flightPitch along
// its run climbs to it
func (o *On) reached(a approach, floor float32) float32 {
	h := float64(floor) - a.street
	over := math.Abs(h) - flightPitch*o.run(a)
	if over <= 0 {
		return floor
	}
	return floor - float32(math.Copysign(min(over, floorGive), h))
}

// climbs reports whether an approach climbs to a floor no steeper than a flight of steps
func (o *On) climbs(a approach, floor float32) bool {
	return math.Abs(float64(floor)-a.street) <= flightGrade*o.run(a)+riserHigh
}

// approach lays a building's approach anew, its end at the door level with the floor on the
// sill: a path where it climbs no steeper than a footway, with a landing before the door past
// doorGentle; else a flight of steps down from the landing as far as the path laid from its
// other end, the whole of it a flight where no path as long as approachLeast is left
func (o *On) approach(a approach, b mapfile.Footprint, floor float32, st *streets) {
	ends, _, ok := b.Sill()
	if !ok {
		return
	}
	lay := o.foots
	fi := o.Beds[a.bed].Footway
	f := &lay.n.Footways[fi]
	sill := rim{a: xyOf(ends[0]), b: xyOf(ends[1]), za: float64(floor), zb: float64(floor)}
	lay.r.lift(fi)
	lay.r.add(ends[0], ends[1], floor, floor)
	l := lineOf(xys(f.Path))
	run := o.run(a)
	h := math.Abs(float64(floor) - a.street)
	whole := footing{}
	whole.told[a.e], whole.on[a.e] = true, &sill
	gentle := h <= doorGentle*l.total
	if gentle || h <= footGrade*run {
		if !gentle {
			whole.flat[a.e] = doorLanding
		}
		o.relaid(a.bed, f, fi, whole, st)
		return
	}
	whole.flight, whole.flat[a.e] = true, doorLanding
	// the path as it lies from its other end, its end at the door free
	free := footing{}
	free.told[a.e] = true
	trial, ok := footLaid(f, fi, free, lay.g, lay.r, st)
	if !ok {
		o.relaid(a.bed, f, fi, whole, st)
		return
	}
	// from the door: how far along and how high the path lies
	n := len(trial.Sections)
	w := walkOf(trial.Bands)
	mid := func(i int) xy {
		s := &trial.Sections[i]
		return xyOf(s.At[w]).add(xyOf(s.At[w+1])).mul(0.5)
	}
	var along, high []float64
	for k := range n {
		i := k
		if a.e == 1 {
			i = n - 1 - k
		}
		far := 0.0
		if k > 0 {
			prev := i - 1 + 2*a.e
			far = along[k-1] + mid(i).sub(mid(prev)).len()
		}
		along, high = append(along, far), append(high, top(&trial, i))
	}
	total := along[n-1]
	// the flight's foot: the nearest place a flight from the landing reaches the path laid from
	// there on, which lies as that path does, not as the whole one did
	for s := doorLanding + footFlat + 2*treadDeep; s <= total-footFlat-approachLeast; s +=
		approachStep {
		k := 1
		for k+1 < n && along[k] < s {
			k++
		}
		z := high[k-1] + (high[k]-high[k-1])*(s-along[k-1])/(along[k]-along[k-1])
		reach := flightPitch * (s - doorLanding - footFlat)
		if math.Abs(float64(floor)-z) > reach {
			continue
		}
		foot := s * l.total / total
		from, to := foot, l.total
		if a.e == 1 {
			from, to = 0, l.total-foot
		}
		rest := footing{path: l.between(from, to)}
		rest.told[a.e] = true
		path, ok := footLaid(f, fi, rest, lay.g, lay.r, st)
		if !ok {
			break
		}
		at := a.e * (len(path.Sections) - 1)
		end := &path.Sections[at]
		z = top(&path, at)
		if math.Abs(float64(floor)-z) > reach+riserHigh {
			continue
		}
		joint := rim{a: xyOf(end.At[w]), b: xyOf(end.At[w+1]), za: z, zb: z}
		from, to = 0, foot
		if a.e == 1 {
			from, to = l.total-foot, l.total
		}
		steps := footing{path: l.between(from, to), flight: true}
		steps.told = [2]bool{true, true}
		steps.on[a.e], steps.on[1-a.e] = &sill, &joint
		steps.flat[a.e] = doorLanding
		flight, ok := footLaid(f, fi, steps, lay.g, lay.r, st)
		if !ok {
			break
		}
		lay.r.foot(&path)
		lay.r.foot(&flight)
		o.Beds[a.bed] = path
		o.Beds = append(o.Beds, flight)
		return
	}
	o.relaid(a.bed, f, fi, whole, st)
}

// relaid lays a footway's bed anew as ft says in place of the bed it lay as
func (o *On) relaid(bed int, f *roads.Footway, fi int, ft footing, st *streets) {
	if b, ok := footLaid(f, fi, ft, o.foots.g, o.foots.r, st); ok {
		o.foots.r.foot(&b)
		o.Beds[bed] = b
	}
}
