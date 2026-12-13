package roads

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// The rules a road is laid by as a line of its own, metres.
const (
	// how near a road's end a point marked is taken to it, and how far past a road's edge onto
	// its line
	snapEnd  = 4
	snapEdge = 2
	// the least a road laid runs
	lineLeast = 10
	// how high over the ground or how deep in it a road's bed stands at the most: a bank's
	// reach, past which a bridge or a tunnel is the way
	bankMost = 16
	// how near a road laid meets a road where another meets it already, or crosses it
	meetLeast = 20
)

// network is the roads laid as lines of their own as a game builds and razes them: the table
// of what lies across each kind, the level's own roads' features and those the edits leave,
// their roads from meeting to meeting, the level's size and its ground's height
type network struct {
	table    site.Table
	own      []mapfile.Feature
	features []mapfile.Feature
	roads    []mapfile.Road
	// what is walked beside them: the footways, steps, crossings, squares and car parks
	walks  []mapfile.Road
	size   geom.Vec
	ground func(geom.Vec) float32
	// the outlines the roads lie in the world by, and how many edits they are of, -1 none yet
	lots     []outline.Lot
	outlined int
}

// Outline is the kind of the outlines a network's roads lie in the world by.
const Outline = "road"

// outline has the roads lie in the world by their outlines as edits edits left them
func (d *network) outline(w *outline.Register, edits int) {
	if d.outlined == edits {
		return
	}
	d.outlined = edits
	for _, l := range d.lots {
		w.Lift(l)
	}
	d.lots = d.lots[:0]
	for _, r := range d.roads {
		level := cell.OnGround
		if levelOf(r.Tags) != 0 {
			level = cell.OnDeck
		}
		d.lots = append(d.lots, w.Lay(outline.Outline{
			Ring:  outline.Band(r.Path, d.wide(r.Highway, r.Tags)),
			Layer: uint8(level),
			Kind:  w.Named(Outline),
		}))
	}
	for _, r := range d.walks {
		ring := r.Path
		switch {
		case r.Highway == site.AsCrossing:
			continue
		case !outlined(r.Highway):
			ring = outline.Band(r.Path, d.wide(r.Highway, r.Tags))
		}
		d.lots = append(d.lots, w.Lay(outline.Outline{
			Ring:  ring,
			Layer: uint8(cell.OnGround),
			Kind:  w.Named(Outline),
		}))
	}
}

// over are the kinds of what a road laid along a line, half either side of it, would come to
// lie over, the roads themselves left out
func (d *network) over(r *outline.Read, line []geom.Vec, half float32) []string {
	return d.overRing(r, outline.Band(line, half))
}

// overRing is over of what an outline would come to lie over
func (d *network) overRing(r *outline.Read, ring []geom.Vec) []string {
	var kinds []string
	band := outline.Outline{Ring: ring}
	r.Meeting(band, func(l outline.Laid) bool {
		if kind := r.Name(l.Kind); kind != Outline && !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
		return true
	})
	return kinds
}

// newNetwork is the network of a level's own roads
func newNetwork(t site.Table, own []mapfile.Feature, size geom.Vec,
	ground func(geom.Vec) float32) network {
	if ground == nil {
		ground = func(geom.Vec) float32 { return 0 }
	}
	n := network{table: t, own: own, size: size, ground: ground, outlined: -1}
	n.follow(nil)
	return n
}

// follow has the features and their roads follow the edits
func (d *network) follow(edits []site.Edit) {
	d.features = site.Edited(d.own, edits)
	d.roads, _ = (&mapfile.File{Features: d.features}).Network()
	d.walks = d.walks[:0]
	for _, f := range d.features {
		if w, ok := d.walkOf(f); ok {
			d.walks = append(d.walks, w)
		}
	}
}

// bed is how a network's roads come to lie on a board: told the edits made, the edit a hand
// would make next, stepped once a tick, and told of a game loaded
type bed interface {
	edited(edits []site.Edit)
	want(e *site.Edit)
	step()
	restored(edits []site.Edit)
}

// wide is how far either side of its line a road is drawn, its verges and what it keeps beside
// it too; a footway and steps alike, a crossing as far as it lies along its road, an outline
// as one in hand
func (d *network) wide(highway string, tags map[string]string) float32 {
	switch {
	case outlined(highway):
		return outlineHalf
	case highway == site.AsCrossing:
		if w, ok := d.table.CrossingWidth(tags); ok {
			return w / 2
		}
		return 2
	case walked(highway):
		if a, ok := d.table.Walk(tags, highway == site.AsSteps); ok {
			return a.Half() + max(a.Beyond(-1), a.Beyond(1))
		}
		return 1
	}
	a, err := d.table.Across(highway, tags)
	if err != nil {
		return 3
	}
	return a.Half() + max(a.Beyond(-1), a.Beyond(1))
}

// snapped is where a point marked at lies among the roads: at the end of a road near it, on
// the line of a road of the ground within whose edge it lies, else at itself; and whether it
// met a road
func (d *network) snapped(at geom.Vec) (geom.Vec, bool) {
	best, nearest := at, float32(math.MaxFloat32)
	for _, r := range d.roads {
		for _, e := range [2]geom.Vec{r.Path[0], r.Path[len(r.Path)-1]} {
			if l := dist(at, e); l < snapEnd && l < nearest {
				best, nearest = e, l
			}
		}
	}
	if nearest < snapEnd {
		return best, true
	}
	for _, r := range d.roads {
		if !onGround(r.Tags) {
			continue
		}
		reach := d.wide(r.Highway, r.Tags) + snapEdge
		for k := 0; k+1 < len(r.Path); k++ {
			p := closest(at, r.Path[k], r.Path[k+1])
			if l := dist(at, p); l < reach && l < nearest {
				best, nearest = p, l
			}
		}
	}
	return best, nearest < math.MaxFloat32
}

// least is the least radius a road of a highway on a level bends round, metres: twice how far
// either side of its line it is drawn
func (d *network) least(highway string, level int) float32 {
	return 2 * d.wide(highway, site.Edit{Highway: highway, Level: level}.Tags())
}

// estimate is a road of a highway laid along a line on a level, its bed laid as the ground
// lies: its length, the earth it digs and raises and how high and how deep it stands; or why
// it may not lie there
func (d *network) estimate(line []geom.Vec, highway string, level int) (site.Estimate, error) {
	e := site.Estimate{Line: slices.Clone(line), Highway: highway, Level: level,
		Length: lengthOf(line)}
	for _, p := range line {
		if p.X < 0 || p.Y < 0 || p.X > d.size.X || p.Y > d.size.Y {
			return e, fmt.Errorf("runs off the level")
		}
	}
	if e.Length < lineLeast {
		return e, fmt.Errorf("is shorter than %d m", lineLeast)
	}
	edit := site.Edit{Line: line, Highway: highway, Level: level}
	a, err := d.table.Across(highway, edit.Tags())
	if err != nil {
		return e, fmt.Errorf("is of no kind the level lays: %v", err)
	}
	half := a.Half() + max(a.Beyond(-1), a.Beyond(1))
	if level != 0 {
		return e, d.spans(&e)
	}
	along, grounds, beds := msite.Profile(line, d.ground)
	for i := 1; i < len(along); i++ {
		ds := float32(along[i]-along[i-1]) * 2 * half
		up := float32(beds[i] - grounds[i])
		e.Fill += max(up, 0) * ds
		e.Cut += max(-up, 0) * ds
		e.Lift, e.Drop = max(e.Lift, up), max(e.Drop, -up)
	}
	switch {
	case e.Lift > bankMost:
		return e, fmt.Errorf("would stand %.0f m over the ground: a bridge's way", e.Lift)
	case e.Drop > bankMost:
		return e, fmt.Errorf("would be dug %.0f m into the ground: a tunnel's way", e.Drop)
	}
	return e, d.fits(line, half)
}

// The rules of a road laid off the ground, metres: how far the ground may stand over a
// bridge's deck, how high the deck stands over it somewhere and over a road it crosses at the
// least, how much of the ground stands over a tunnel's floor somewhere and under a road it
// crosses at the least, the least a tunnel runs, and how far apart along it its line is read.
const (
	deckInto  = 1
	deckOver  = 2
	deckClear = 4
	tubeCover = 6
	tubeLeast = 12
	spanStep  = 2
)

// spans tells how far a road laid off the ground stands off it, its deck or its floor straight
// in height between its ends on the ground, Lift the most over it and Drop the most under it;
// and why it may not lie: an end of it on a road off the ground or its line across one's, a
// bridge the ground stands over or one standing over nothing, a tunnel the ground covers
// nowhere, either too near the road of the ground it crosses
func (d *network) spans(e *site.Estimate) error {
	line, last := e.Line, len(e.Line)-1
	for _, r := range d.roads {
		if onGround(r.Tags) {
			continue
		}
		what := "bridge"
		if levelOf(r.Tags) < 0 {
			what = "tunnel"
		}
		for k := 0; k+1 < len(r.Path); k++ {
			for _, end := range [2]geom.Vec{line[0], line[last]} {
				if dist(end, closest(end, r.Path[k], r.Path[k+1])) < site.OnLine {
					return fmt.Errorf("ends on a %s", what)
				}
			}
			for j := 0; j < last; j++ {
				if _, ok := crossAt(line[j], line[j+1], r.Path[k], r.Path[k+1]); ok {
					return fmt.Errorf("crosses a %s", what)
				}
			}
		}
	}
	if e.Level < 0 && e.Length < tubeLeast {
		return fmt.Errorf("is shorter than %d m", tubeLeast)
	}
	from, to := d.ground(line[0]), d.ground(line[last])
	// how high its deck or its floor stands over the ground a way along it
	over := func(s float32) float32 {
		return from + (to-from)*s/e.Length - d.ground(pointAlong(line, s))
	}
	for s := float32(0); s <= e.Length; s += spanStep {
		up := over(s)
		e.Lift, e.Drop = max(e.Lift, up), max(e.Drop, -up)
	}
	switch {
	case e.Level > 0 && e.Drop > deckInto:
		return fmt.Errorf("would run %.0f m into the ground: a tunnel's way", e.Drop)
	case e.Level > 0 && e.Lift < deckOver:
		return fmt.Errorf("would stand %.0f m over the ground at the most, a bridge %d m: "+
			"a road's way", e.Lift, deckOver)
	case e.Level < 0 && e.Drop < tubeCover:
		return fmt.Errorf("would lie %.0f m under the ground at the most, a tunnel %d m: "+
			"a road's way", e.Drop, tubeCover)
	}
	var along float32
	for j := 0; j < last; j++ {
		for _, r := range d.roads {
			if !onGround(r.Tags) {
				continue
			}
			for k := 0; k+1 < len(r.Path); k++ {
				at, ok := crossAt(line[j], line[j+1], r.Path[k], r.Path[k+1])
				if !ok || min(dist(at, line[0]), dist(at, line[last])) < site.OnLine {
					continue
				}
				switch up := over(along + dist(line[j], at)); {
				case e.Level > 0 && up < deckClear:
					return fmt.Errorf("would stand %.0f m over the %s it crosses, a bridge "+
						"%d m at the least", up, r.Highway, deckClear)
				case e.Level < 0 && -up < tubeCover:
					return fmt.Errorf("would lie %.0f m under the %s it crosses, a tunnel "+
						"%d m at the least", -up, r.Highway, tubeCover)
				}
			}
		}
		along += dist(line[j], line[j+1])
	}
	return nil
}

// fits says why a road of the ground laid along a line, drawn half either side of it, may not
// lie: where it runs into a road beside it, or meets or crosses one too near where another
// meets it; nil where it may
func (d *network) fits(line []geom.Vec, half float32) error {
	var meets []geom.Vec
	for _, end := range [2]geom.Vec{line[0], line[len(line)-1]} {
		if d.endOfRoad(end) {
			continue
		}
		if _, ok := d.onRoad(end); ok {
			meets = append(meets, end)
		}
	}
	last := len(line) - 1
	for _, r := range d.roads {
		if !onGround(r.Tags) {
			continue
		}
		for j := 0; j+1 < len(line); j++ {
			for k := 0; k+1 < len(r.Path); k++ {
				at, ok := crossAt(line[j], line[j+1], r.Path[k], r.Path[k+1])
				if !ok {
					continue
				}
				switch end := min(dist(at, line[0]), dist(at, line[last])); {
				case end < site.OnLine:
					// an end on the road, met above
				case end < meetLeast:
					return fmt.Errorf("ends %.0f m past the %s it crosses", end, r.Highway)
				case !near(at, meets, site.OnLine):
					meets = append(meets, at)
				}
			}
		}
	}
	places := d.places()
	for i, m := range meets {
		for _, o := range places {
			if dist(m, o) < meetLeast {
				return fmt.Errorf("meets a road %.0f m from where another meets it", dist(m, o))
			}
		}
		for _, o := range meets[:i] {
			if dist(m, o) < meetLeast {
				return fmt.Errorf("meets roads %.0f m apart", dist(m, o))
			}
		}
	}
	// what of it lies off where it meets a road, along the roads of the ground
	clear := append(slices.Clone(meets), line[0], line[last])
	total := lengthOf(line)
	for s := float32(0); s <= total; s += 2 {
		at := pointAlong(line, s)
		if near(at, clear, half+meetLeast) {
			continue
		}
		for _, r := range d.roads {
			if !onGround(r.Tags) {
				continue
			}
			reach := half + d.wide(r.Highway, r.Tags)
			for k := 0; k+1 < len(r.Path); k++ {
				if dist(at, closest(at, r.Path[k], r.Path[k+1])) < reach {
					return fmt.Errorf("runs into the %s beside it", r.Highway)
				}
			}
		}
	}
	return nil
}

// endOfRoad reports whether a point is where a road ends
func (d *network) endOfRoad(at geom.Vec) bool {
	for _, r := range d.roads {
		if dist(at, r.Path[0]) < site.OnLine || dist(at, r.Path[len(r.Path)-1]) < site.OnLine {
			return true
		}
	}
	return false
}

// onRoad is the road of the ground whose line runs through a point
func (d *network) onRoad(at geom.Vec) (mapfile.Road, bool) {
	for _, r := range d.roads {
		if !onGround(r.Tags) {
			continue
		}
		for k := 0; k+1 < len(r.Path); k++ {
			if dist(at, closest(at, r.Path[k], r.Path[k+1])) < site.OnLine {
				return r, true
			}
		}
	}
	return mapfile.Road{}, false
}

// places are where the level's roads meet or end
func (d *network) places() []geom.Vec {
	var out []geom.Vec
	seen := map[[2]int32]bool{}
	for _, r := range d.roads {
		for _, e := range [2]geom.Vec{r.Path[0], r.Path[len(r.Path)-1]} {
			k := [2]int32{int32(math.Round(float64(e.X) * 100)),
				int32(math.Round(float64(e.Y) * 100))}
			if !seen[k] {
				seen[k] = true
				out = append(out, e)
			}
		}
	}
	return out
}

// onGround reports whether a road lies on the ground: neither a bridge nor a tunnel
func onGround(tags map[string]string) bool { return levelOf(tags) == 0 }

// levelOf is the level a road's tags put it on: over the ground a bridge, under it a tunnel
func levelOf(tags map[string]string) int {
	yes := func(k string) bool { return tags[k] != "" && tags[k] != "no" }
	layer, err := strconv.Atoi(tags["layer"])
	switch {
	case yes("bridge"):
		if err != nil || layer < 1 {
			layer = 1
		}
		return layer
	case yes("tunnel"):
		if err != nil || layer > -1 {
			layer = -1
		}
		return layer
	}
	return 0
}

func dist(a, b geom.Vec) float32 {
	return float32(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)))
}

// closest is the point of the stretch from a to b nearest at
func closest(at, a, b geom.Vec) geom.Vec {
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	l := dx*dx + dy*dy
	if l == 0 {
		return a
	}
	t := math.Max(0, math.Min(1, (float64(at.X-a.X)*dx+float64(at.Y-a.Y)*dy)/l))
	return geom.NewVec(float32(float64(a.X)+dx*t), float32(float64(a.Y)+dy*t))
}

// crossAt is where the stretches from a to b and from c to d cross within both
func crossAt(a, b, c, d geom.Vec) (geom.Vec, bool) {
	abx, aby := float64(b.X-a.X), float64(b.Y-a.Y)
	cdx, cdy := float64(d.X-c.X), float64(d.Y-c.Y)
	den := abx*cdy - aby*cdx
	if math.Abs(den) < 1e-12 {
		return geom.Vec{}, false
	}
	acx, acy := float64(c.X-a.X), float64(c.Y-a.Y)
	t, u := (acx*cdy-acy*cdx)/den, (acx*aby-acy*abx)/den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return geom.Vec{}, false
	}
	return geom.NewVec(float32(float64(a.X)+abx*t), float32(float64(a.Y)+aby*t)), true
}

func lengthOf(line []geom.Vec) float32 {
	var l float32
	for k := 1; k < len(line); k++ {
		l += dist(line[k-1], line[k])
	}
	return l
}

// pointAlong is the point a distance along a line from its first
func pointAlong(line []geom.Vec, s float32) geom.Vec {
	for k := 1; k < len(line); k++ {
		l := dist(line[k-1], line[k])
		if s <= l && l > 0 {
			t := s / l
			a, b := line[k-1], line[k]
			return geom.NewVec(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t)
		}
		s -= l
	}
	return line[len(line)-1]
}

// near reports whether a point lies within reach of any of points
func near(at geom.Vec, points []geom.Vec, reach float32) bool {
	for _, p := range points {
		if dist(at, p) < reach {
			return true
		}
	}
	return false
}

// boxOf is the box round a line grown by round
func boxOf(line []geom.Vec, round float32) geom.AABB {
	lo, hi := line[0], line[0]
	for _, p := range line {
		lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	return geom.NewAABB(geom.NewVec(lo.X-round, lo.Y-round),
		geom.NewVec(hi.X+round, hi.Y+round))
}
