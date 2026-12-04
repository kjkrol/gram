package roads

import (
	"fmt"
	"log"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// The rules a road is laid by over a level whose roads lie as bands of their own, metres.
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
	// how far round a road built or razed the ground is baked anew: a junction's reach
	bakeRound = 64
)

// mapped is the roads of a level whose roads lie as bands of their own as a game builds and
// razes them: the map they are baked over and how, the level's own roads' features and those
// the edits leave, their roads as the level meets them, and the ground of what a change
// reaches, baked anew on a goroutine of its own and drawn in place of the level's once baked
type mapped struct {
	m       mosaic.Map
	baking  mosaic.Baking
	level   *mapfile.File
	table   site.Table
	own     []mapfile.Feature
	patcher ground.Patcher

	features []mapfile.Feature
	roads    []mapfile.Road
	// how many edits the features hold, -1 none told yet
	edits int
	// the area the edits not baked yet reach, if any; the bake running, nil none, and the
	// count of bakes, by which one begun before a load is let go
	area    geom.AABB
	waiting bool
	bake    chan regrounded
	bakes   uint64
	// the tiles drawn told anew, and the level's own read to tell a tile baked anew from them
	told map[[2]int]bool
	kept map[[2]int]*mapfile.Ground
}

// regrounded is what a bake told: the tiles of the windows it reached, or why it failed
type regrounded struct {
	bake  uint64
	tiles map[[2]int]*mapfile.Ground
	err   error
}

// newMapped is the roads of a level whose roads lie as bands of their own, nil those of any
// other
func newMapped(l *mapfile.File, b mosaic.Baking) (*mapped, error) {
	m, err := mosaic.Of(l)
	if err != nil || !m.Banded() {
		return nil, err
	}
	own, err := m.Features()
	if err != nil {
		return nil, err
	}
	d := &mapped{m: m, baking: b, level: l, table: site.TableOf(l), own: own, edits: -1,
		told: map[[2]int]bool{}, kept: map[[2]int]*mapfile.Ground{}}
	d.features = site.Edited(own, nil)
	d.roads, _ = (&mapfile.File{Features: d.features}).Network()
	d.edits = 0
	return d, nil
}

// restored has every tile baked anew over the edits a game loaded, any bake running let go
func (d *mapped) restored() {
	d.edits = -1
	d.bakes++
}

// edited has the features and their roads follow the edits, and what the edits not told yet
// reach waiting to be baked anew: the whole level after a load
func (d *mapped) edited(edits []site.Edit) {
	if d.edits == len(edits) {
		return
	}
	before := d.roads
	d.features = site.Edited(d.own, edits)
	d.roads, _ = (&mapfile.File{Features: d.features}).Network()
	if d.edits < 0 || d.edits > len(edits) {
		d.reach(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(d.level.Width, d.level.Height)))
	} else {
		for _, e := range edits[d.edits:] {
			d.reach(touched(e.Line, before, d.roads))
		}
	}
	d.edits = len(edits)
}

// touched is the box round what an edit along a line changes, grown by a junction's reach:
// the line, and every road before it or after that meets it, laid anew along all its length
// once a junction is put into it or taken out of it
func touched(line []geom.Vec, roads ...[]mapfile.Road) geom.AABB {
	box := boxOf(line, 0)
	for _, rs := range roads {
		for _, r := range rs {
			if meets(r.Path, line) || meets(line, r.Path) {
				box = union(box, boxOf(r.Path, 0))
			}
		}
	}
	return geom.NewAABB(geom.NewVec(box.TopLeft.X-bakeRound, box.TopLeft.Y-bakeRound),
		geom.NewVec(box.BottomRight.X+bakeRound, box.BottomRight.Y+bakeRound))
}

// meets reports whether a point of one line lies on the other
func meets(a, b []geom.Vec) bool {
	for _, p := range a {
		for k := 0; k+1 < len(b); k++ {
			if dist(p, closest(p, b[k], b[k+1])) < site.OnLine {
				return true
			}
		}
	}
	return false
}

func union(a, b geom.AABB) geom.AABB {
	return geom.NewAABB(
		geom.NewVec(min(a.TopLeft.X, b.TopLeft.X), min(a.TopLeft.Y, b.TopLeft.Y)),
		geom.NewVec(max(a.BottomRight.X, b.BottomRight.X), max(a.BottomRight.Y, b.BottomRight.Y)))
}

func (d *mapped) reach(box geom.AABB) {
	if d.waiting {
		box = union(box, d.area)
	}
	d.area, d.waiting = box, true
}

// step has the tiles of a bake done drawn, and begins the next where edits wait for one
func (d *mapped) step() {
	if d.bake != nil {
		select {
		case r := <-d.bake:
			d.bake = nil
			if r.bake == d.bakes {
				d.drawn(r)
			}
		default:
		}
	}
	if d.bake != nil || !d.waiting {
		return
	}
	d.bakes++
	d.waiting = false
	d.bake = make(chan regrounded, 1)
	go d.regrounded(d.bake, d.bakes, d.features, d.area)
}

// regrounded bakes anew the ground of the windows an area reaches over the roads of features
func (d *mapped) regrounded(out chan<- regrounded, bake uint64, features []mapfile.Feature,
	area geom.AABB) {
	told, err := d.m.Retold(features)
	var tiles map[[2]int]*mapfile.Ground
	if err == nil {
		tiles, err = mosaic.Reground(told, told.Roads, area, d.baking)
	}
	out <- regrounded{bake: bake, tiles: tiles, err: err}
}

// drawn has the tiles a bake told drawn: a tile the level's own to the word as the level keeps
// it, any other in its place
func (d *mapped) drawn(r regrounded) {
	if r.err != nil {
		log.Printf("roads: the ground not baked anew: %v", r.err)
		return
	}
	ats := make([][2]int, 0, len(r.tiles))
	for at := range r.tiles {
		ats = append(ats, at)
	}
	sort.Slice(ats, func(i, j int) bool {
		return ats[i][1] < ats[j][1] || ats[i][1] == ats[j][1] && ats[i][0] < ats[j][0]
	})
	for _, at := range ats {
		t := r.tiles[at]
		own, err := d.ownTile(at)
		if err != nil {
			log.Printf("roads: the level's ground at %d_%d: %v", at[0], at[1], err)
			continue
		}
		switch same := sameGround(own, t); {
		case same && d.told[at]:
			d.patch(at, nil)
			delete(d.told, at)
		case !same:
			d.patch(at, t)
			d.told[at] = true
		}
	}
}

func (d *mapped) patch(at [2]int, t *mapfile.Ground) {
	if d.patcher == nil {
		return
	}
	if err := d.patcher.Patch(0, at[0], at[1], t); err != nil {
		log.Printf("roads: the ground at %d_%d not drawn anew: %v", at[0], at[1], err)
	}
}

// ownTile is the ground the level keeps in a tile of its finest tier, every mesh read
func (d *mapped) ownTile(at [2]int) (*mapfile.Ground, error) {
	if t, ok := d.kept[at]; ok {
		return t, nil
	}
	t, err := d.level.GroundOf(0, at[0], at[1])
	if err != nil {
		return nil, err
	}
	if t != nil {
		for i := range t.Meshes {
			if err := t.Read(i); err != nil {
				return nil, err
			}
		}
	}
	d.kept[at] = t
	return t, nil
}

// sameGround reports whether two tiles keep the same ground to the word
func sameGround(a, b *mapfile.Ground) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Origin != b.Origin || a.Step != b.Step || len(a.Meshes) != len(b.Meshes) {
		return false
	}
	for i := range a.Meshes {
		x, y := &a.Meshes[i], &b.Meshes[i]
		if x.Square != y.Square || x.Finest != y.Finest || x.Coarsest != y.Coarsest ||
			x.Base != y.Base || !slices.Equal(x.Vertices, y.Vertices) ||
			!slices.Equal(x.Indices, y.Indices) {
			return false
		}
	}
	return true
}

// wide is how far either side of its line a road is drawn, its verges and what it keeps beside
// it too
func (d *mapped) wide(highway string, tags map[string]string) float32 {
	a, err := d.table.Across(highway, tags)
	if err != nil {
		return 3
	}
	return a.Half() + max(a.Beyond(-1), a.Beyond(1))
}

// snapped is where a point marked at lies among the roads: at the end of a road near it, on
// the line of a road of the ground within whose edge it lies, else at itself; and whether it
// met a road
func (d *mapped) snapped(at geom.Vec) (geom.Vec, bool) {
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

// roadAt is the road whose line runs nearest a point within its edge
func (d *mapped) roadAt(at geom.Vec) (mapfile.Road, bool) {
	best, nearest := -1, float32(math.MaxFloat32)
	for i, r := range d.roads {
		reach := d.wide(r.Highway, r.Tags) + snapEdge
		for k := 0; k+1 < len(r.Path); k++ {
			if l := dist(at, closest(at, r.Path[k], r.Path[k+1])); l < reach && l < nearest {
				best, nearest = i, l
			}
		}
	}
	if best < 0 {
		return mapfile.Road{}, false
	}
	return d.roads[best], true
}

// bends says why a road of a highway on a level may not run in the curves of the points
// marked, every second point a corner: a curve tighter than twice the road's half; nil where
// it may
func (d *mapped) bends(marks []geom.Vec, highway string, level int) error {
	least := 2 * d.wide(highway, site.Edit{Highway: highway, Level: level}.Tags())
	for k := 1; k+1 < len(marks); k += 2 {
		if r := tightest(marks[k-1], marks[k], marks[k+1]); r < least {
			return fmt.Errorf("bends %.0f m round, where a %s bends %.0f m round at the least",
				r, highway, least)
		}
	}
	return nil
}

// estimate is a road of a highway laid along a line on a level, its bed laid as the ground
// lies: its length, the earth it digs and raises and how high and how deep it stands; or why
// it may not lie there
func (d *mapped) estimate(line []geom.Vec, highway string, level int) (site.Estimate, error) {
	e := site.Estimate{Line: slices.Clone(line), Highway: highway, Level: level,
		Length: lengthOf(line)}
	for _, p := range line {
		if p.X < 0 || p.Y < 0 || p.X > d.level.Width || p.Y > d.level.Height {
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
		return e, nil
	}
	along, grounds, beds := msite.Profile(line, d.m.Ground)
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

// fits says why a road of the ground laid along a line, drawn half either side of it, may not
// lie: where it runs into a road beside it, or meets or crosses one too near where another
// meets it; nil where it may
func (d *mapped) fits(line []geom.Vec, half float32) error {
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
func (d *mapped) endOfRoad(at geom.Vec) bool {
	for _, r := range d.roads {
		if dist(at, r.Path[0]) < site.OnLine || dist(at, r.Path[len(r.Path)-1]) < site.OnLine {
			return true
		}
	}
	return false
}

// onRoad is the road of the ground whose line runs through a point
func (d *mapped) onRoad(at geom.Vec) (mapfile.Road, bool) {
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
func (d *mapped) places() []geom.Vec {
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
