package mosaic

import (
	"maps"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A tunnel's line where the ground does not cover it, metres: how high over the tube's floor
// the ground stands where its portal may stand (the headwall's height and what the ground told
// from afar may lie lower by), how far apart the ground is read along the line, the least a
// covered or an open stretch of it is long, and how far either side of an open stretch's line
// a road reads the tube's floor for the ground.
const (
	openNeed  = wallHigh + 2
	openEvery = 2.0
	openLeast = 6.0
	openReach = 20.0
	// how far past a road's own ground a tunnel passing under it stays covered either side
	openBeside = 1.5
	// how far either side of its line a road of no section in the level's table reaches
	openWide = 6.0
	// how near a tunnel's end and its own a road meets it to be going on from it
	openEnd = 0.5
)

// opening is a stretch of a tunnel's line the ground does not cover, laid as a road in a
// cutting: its line and the height of the tube's floor at its two ends
type opening struct {
	line  []geom.Vec
	floor [2]float32
}

// opened are a level's features with each road tunnel's line cut where it is covered: by the
// ground standing as high over its floor as its portal stands, or by a road of the ground
// passing over it, as wide as half tells and a little more. The stretch between its two
// portals is the tunnel, what runs before and after a road of the ground, in a cutting down
// to the tube's floor, the line from one of the map's mouths' ground to the other's; a tunnel
// covered nowhere a road of the ground all along. And those open stretches.
func opened(features []mapfile.Feature, ground func(geom.Vec) float32,
	half func(*mapfile.Feature) float32) ([]mapfile.Feature, []opening) {
	var out []mapfile.Feature
	var opens []opening
	tagged := func(f *mapfile.Feature, key string) bool {
		v := f.Tags[key]
		return v != "" && v != "no"
	}
	road := func(f *mapfile.Feature) bool {
		return f.Shape == mapfile.Line && len(f.Path) >= 2 && f.Tags["highway"] != ""
	}
	boxes := make([]geom.AABB, len(features))
	for i := range features {
		if f := &features[i]; road(f) {
			boxes[i] = boxOf(f.Path)
		}
	}
	for i, f := range features {
		if !road(&f) || !tagged(&f, "tunnel") || tagged(&f, "bridge") {
			out = append(out, f)
			continue
		}
		long := lengthAlong(f.Path)
		h0, h1 := ground(f.Path[0]), ground(f.Path[len(f.Path)-1])
		floor := func(s float64) float32 { return h0 + (h1-h0)*float32(s/long) }
		// the first and the last place along it something covers
		from, to := math.Inf(1), math.Inf(-1)
		for k := 0; float64(k)*openEvery <= long; k++ {
			s := float64(k) * openEvery
			if ground(placeAlong(f.Path, s))-floor(s) >= openNeed {
				from, to = math.Min(from, s), math.Max(to, s)
			}
		}
		for j := range features {
			o := &features[j]
			if j == i || !road(o) || tagged(o, "tunnel") || !meets(boxes[i], boxes[j]) {
				continue
			}
			for _, s := range crossingsAlong(f.Path, o.Path) {
				// a road going on from the tunnel's own end passes over nothing of it
				if at := placeAlong(f.Path, s); (s < openEnd || s > long-openEnd) &&
					(dist64(at, o.Path[0]) < openEnd ||
						dist64(at, o.Path[len(o.Path)-1]) < openEnd) {
					continue
				}
				by := float64(half(o) + openBeside)
				from, to = math.Min(from, s-by), math.Max(to, s+by)
			}
		}
		from, to = math.Max(from, 0), math.Min(to, long)
		if from < openLeast {
			from = 0
		}
		if to > long-openLeast {
			to = long
		}
		part := func(s0, s1 float64, id string, open bool) {
			p := f
			p.Path = pathBetween(f.Path, s0, s1)
			if id != "" && f.ID != "" {
				p.ID = f.ID + id
			}
			if open {
				p.Tags = maps.Clone(f.Tags)
				for _, key := range []string{"tunnel", "layer", "covered"} {
					delete(p.Tags, key)
				}
				opens = append(opens, opening{p.Path, [2]float32{floor(s0), floor(s1)}})
			}
			out = append(out, p)
		}
		switch {
		case to-from < openLeast:
			part(0, long, "", true)
		case from == 0 && to == long:
			out = append(out, f)
		default:
			if from > 0 {
				part(0, from, "#before", true)
			}
			part(from, to, "#covered", false)
			if to < long {
				part(to, long, "#after", true)
			}
		}
	}
	return out, opens
}

func meets(a, b geom.AABB) bool {
	return a.TopLeft.X <= b.BottomRight.X && b.TopLeft.X <= a.BottomRight.X &&
		a.TopLeft.Y <= b.BottomRight.Y && b.TopLeft.Y <= a.BottomRight.Y
}

// crossingsAlong are how far along a path each place lies where another path crosses it
func crossingsAlong(path, other []geom.Vec) []float64 {
	var out []float64
	run := 0.0
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		ab := b.Sub(a)
		l := dist64(a, b)
		for q := 1; q < len(other); q++ {
			c, d := other[q-1], other[q]
			cd := d.Sub(c)
			den := float64(ab.X)*float64(cd.Y) - float64(ab.Y)*float64(cd.X)
			if den == 0 {
				continue
			}
			ac := c.Sub(a)
			t := (float64(ac.X)*float64(cd.Y) - float64(ac.Y)*float64(cd.X)) / den
			u := (float64(ac.X)*float64(ab.Y) - float64(ac.Y)*float64(ab.X)) / den
			if t >= 0 && t <= 1 && u >= 0 && u <= 1 {
				out = append(out, run+t*l)
			}
		}
		run += l
	}
	return out
}

// pathBetween is a path from s0 along it to s1
func pathBetween(path []geom.Vec, s0, s1 float64) []geom.Vec {
	out := []geom.Vec{placeAlong(path, s0)}
	run := 0.0
	for k := 1; k < len(path); k++ {
		run += dist64(path[k-1], path[k])
		if run > s0 && run < s1 && path[k] != out[len(out)-1] {
			out = append(out, path[k])
		}
	}
	if end := placeAlong(path, s1); end != out[len(out)-1] {
		out = append(out, end)
	}
	return out
}

// openGround is the ground as a level's roads read it: the tube's floor within reach of an
// open stretch of a tunnel's line, which is laid there, in a cutting; the ground elsewhere
func openGround(ground func(geom.Vec) float32, opens []opening) func(geom.Vec) float32 {
	if len(opens) == 0 {
		return ground
	}
	type run struct {
		o    *opening
		long float64
		box  geom.AABB
	}
	runs := make([]run, len(opens))
	for i := range opens {
		o := &opens[i]
		lo, hi := o.line[0], o.line[0]
		for _, p := range o.line {
			lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
			hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
		}
		runs[i] = run{o, lengthAlong(o.line), geom.NewAABB(
			lo.Sub(geom.NewVec(openReach, openReach)), hi.Add(geom.NewVec(openReach, openReach)))}
	}
	return func(at geom.Vec) float32 {
		for _, r := range runs {
			if at.X < r.box.TopLeft.X || at.X > r.box.BottomRight.X || at.Y < r.box.TopLeft.Y ||
				at.Y > r.box.BottomRight.Y {
				continue
			}
			// the place of the line nearest, how far along it and how far off
			best, along, s := float32(math.Inf(1)), 0.0, 0.0
			for k := 1; k < len(r.o.line); k++ {
				a, b := r.o.line[k-1], r.o.line[k]
				d := b.Sub(a)
				l := f32.Hypot(d.X, d.Y)
				if l == 0 {
					continue
				}
				t := min(max(((at.X-a.X)*d.X+(at.Y-a.Y)*d.Y)/(l*l), 0), 1)
				off := f32.Hypot(at.X-a.X-d.X*t, at.Y-a.Y-d.Y*t)
				if off < best {
					best, along = off, s+float64(t*l)
				}
				s += float64(l)
			}
			if best <= openReach {
				t := float32(along / r.long)
				return r.o.floor[0] + (r.o.floor[1]-r.o.floor[0])*t
			}
		}
		return ground(at)
	}
}

// openings are the open stretches of the level's tunnels: those found as its features were
// read, or read anew of a level whose tiles carry its board
func (m Map) openings(ground func(geom.Vec) float32) []opening {
	if m.opened || m.opens != nil || !m.bands || ground == nil {
		return m.opens
	}
	l := m.level
	if l == nil {
		l = m.tiles
	}
	if l == nil {
		return nil
	}
	tier := 0
	if l.Tier(mapfile.Overview) {
		tier = mapfile.Overview
	}
	features, err := roadFeatures(l, tier)
	if err != nil {
		return nil
	}
	_, opens := opened(features, ground, halfOf(l))
	return opens
}

// halfOf tells how far either side of its line a road's ground reaches, by a level's table
func halfOf(l *mapfile.File) func(*mapfile.Feature) float32 {
	table := roads.TableOf(l)
	return func(f *mapfile.Feature) float32 {
		a, err := table.Across(f.Tags["highway"], f.Tags)
		if err != nil {
			return openWide
		}
		return a.Half() + max(a.Beyond(-1), a.Beyond(1))
	}
}

// roadsOf are a level's features as its network is built of them, and the open stretches of
// its tunnels: of a level whose roads lie as bands, its tunnels cut where the ground covers
// them
func (m Map) roadsOf(l *mapfile.File, features []mapfile.Feature,
	ground func(geom.Vec) float32) ([]opening, []mapfile.Feature) {
	if !m.bands || ground == nil {
		return nil, features
	}
	features, opens := opened(features, ground, halfOf(l))
	return opens, features
}
