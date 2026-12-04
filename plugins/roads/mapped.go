package roads

import (
	"cmp"
	"fmt"
	"log"
	"math"
	"slices"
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
// the edits leave, their roads as the level meets them, and the ground of the squares a change
// reaches, baked anew on a goroutine of its own and drawn in place of the level's once baked
type mapped struct {
	m       mosaic.Map
	baking  *mosaic.Regrounding
	level   *mapfile.File
	table   site.Table
	own     []mapfile.Feature
	patcher ground.Patcher

	features []mapfile.Feature
	roads    []mapfile.Road
	ownRoads []mapfile.Road
	// how many edits the features hold, -1 none told yet
	edits int
	// the areas the edits not baked yet reach, if any; the bake running, nil none, and the
	// count of bakes, by which one begun before a load is let go
	areas   []geom.AABB
	waiting bool
	bake    chan regrounded
	bakes   uint64
	// the tiles drawn told anew, and the level's own read to tell a tile baked anew from them
	told map[[2]int]*mapfile.Ground
	kept map[[2]int]*mapfile.Ground
	// the edits the features hold; whether the bake running is theirs; what a hand would make
	// now, shown on the ground once baked (a projection), and the projection drawn, nil none
	list       []site.Edit
	committing bool
	wanted     *projection
	shown      *projection
	// lays the cells of the level's roads anew on the board, and how many of the edits the
	// cells it holds are of, laid one edit after another so a load lays them as the game did
	retell func([]mapfile.Cell) error
	celled int
}

// projection is the ground of an edit a hand would make over the edits a game made (base of
// them): the squares baked anew, by tile, and the tiles drawn, merged over those told
type projection struct {
	edit  site.Edit
	base  int
	baked map[[2]int]*mapfile.Ground
	tiles map[[2]int]*mapfile.Ground
	cells []mapfile.Cell
}

// of reports whether p is the ground of an edit over base edits
func (p *projection) of(e site.Edit, base int) bool {
	return p != nil && p.base == base && sameEdit(p.edit, e)
}

func sameEdit(a, b site.Edit) bool {
	return slices.Equal(a.Line, b.Line) && a.Highway == b.Highway && a.Level == b.Level &&
		a.Raze == b.Raze
}

// regrounded is what a bake told: the squares' meshes of the tiles it reached, or why it
// failed; of a projection where it baked one; and the level's cells laid anew over the roads of
// each edit past the first from, in turn, nil where they were not
type regrounded struct {
	bake       uint64
	tiles      map[[2]int]*mapfile.Ground
	err        error
	projection *projection
	from       int
	cells      [][]mapfile.Cell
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
	d := &mapped{m: m, baking: mosaic.NewRegrounding(b), level: l, table: site.TableOf(l),
		own: own, edits: -1, told: map[[2]int]*mapfile.Ground{},
		kept: map[[2]int]*mapfile.Ground{}}
	d.features = site.Edited(own, nil)
	d.roads, _ = (&mapfile.File{Features: d.features}).Network()
	d.ownRoads, d.edits = d.roads, 0
	return d, nil
}

// restored has what the edits a game loaded reach baked anew, and every tile told anew before,
// any bake running let go and any projection taken back, and the level's cells laid anew over
// the roads of each edit in turn
func (d *mapped) restored() {
	d.edits, d.celled = -1, 0
	d.bakes++
	d.unshow()
}

// edited has the features and their roads follow the edits, and what the edits not told yet
// reach waiting to be baked anew: after a load, what every edit loaded reaches and every tile
// told anew before it, whole
func (d *mapped) edited(edits []site.Edit) {
	if d.edits == len(edits) {
		return
	}
	before := d.roads
	adopted := d.adopts(edits)
	d.features = site.Edited(d.own, edits)
	d.roads, _ = (&mapfile.File{Features: d.features}).Network()
	d.list = slices.Clone(edits)
	switch {
	case adopted:
		d.adopt()
	case d.edits < 0 || d.edits > len(edits):
		for _, e := range edits {
			d.reach(touched(e.Line, d.ownRoads, d.roads)...)
		}
		side, _ := d.level.Tiled()
		for at := range d.told {
			d.reach(geom.NewAABB(geom.NewVec(float32(at[0])*side, float32(at[1])*side),
				geom.NewVec(float32(at[0]+1)*side, float32(at[1]+1)*side)))
		}
	default:
		for _, e := range edits[d.edits:] {
			d.reach(touched(e.Line, before, d.roads)...)
		}
	}
	d.edits = len(edits)
}

// adopts reports whether the ground of the one edit added is the projection drawn, baked over
// the edits before it with no bake of theirs waiting
func (d *mapped) adopts(edits []site.Edit) bool {
	return d.edits >= 0 && len(edits) == d.edits+1 && !d.waiting && !d.committing &&
		d.shown.of(edits[d.edits], d.edits)
}

// adopt has the tiles of the projection drawn told anew, no bake of theirs waited for
func (d *mapped) adopt() {
	shown := d.shown
	for _, at := range sortedTiles(shown.tiles) {
		t := shown.tiles[at]
		own, err := d.ownTile(at)
		if err != nil {
			log.Printf("roads: the level's ground at %d_%d: %v", at[0], at[1], err)
			continue
		}
		switch same := sameGround(own, t); {
		case same && d.told[at] != nil:
			d.patch(at, nil)
			delete(d.told, at)
		case !same:
			d.patch(at, t)
			d.told[at] = t
		}
	}
	if shown.cells != nil && d.celled == shown.base {
		d.tell(shown.cells)
		d.celled++
	}
	d.unshow()
}

// want has the ground of an edit a hand would make baked and drawn as soon as no bake of the
// edits made waits, nil taking any projection back
func (d *mapped) want(e *site.Edit) {
	if e == nil {
		d.wanted = nil
		d.unshow()
		return
	}
	if !d.wanted.of(*e, len(d.list)) {
		d.wanted = &projection{edit: *e, base: len(d.list)}
	}
}

// unshow takes the projection drawn back
func (d *mapped) unshow() {
	if d.shown == nil {
		return
	}
	for _, at := range sortedTiles(d.shown.tiles) {
		d.project(at, nil)
	}
	d.shown = nil
}

// projected has the projection a bake told drawn over the tiles told, the tiles a projection
// before drew and this one does not drawn as told again; one of edits since made is let go
func (d *mapped) projected(r regrounded) {
	p := r.projection
	if r.err != nil {
		log.Printf("roads: the ground of the road in hand not baked: %v", r.err)
		return
	}
	if p.base != len(d.list) || d.wanted == nil {
		return
	}
	p.baked, p.tiles = r.tiles, map[[2]int]*mapfile.Ground{}
	if len(r.cells) == 1 {
		p.cells = r.cells[0]
	}
	for _, at := range sortedTiles(r.tiles) {
		was, err := d.ownTile(at)
		if err != nil {
			log.Printf("roads: the level's ground at %d_%d: %v", at[0], at[1], err)
			continue
		}
		if t, ok := d.told[at]; ok {
			was = t
		}
		p.tiles[at] = mergedGround(was, r.tiles[at])
	}
	if d.shown != nil {
		for _, at := range sortedTiles(d.shown.tiles) {
			if p.tiles[at] == nil {
				d.project(at, nil)
			}
		}
	}
	for _, at := range sortedTiles(p.tiles) {
		d.project(at, p.tiles[at])
	}
	d.shown = p
}

// showing reports whether the projection drawn is of the road a hand plans now
func (d *mapped) showing(e site.Estimate) bool {
	return d.shown.of(site.Edit{Line: e.Line, Highway: e.Highway, Level: e.Level, Raze: e.Razes},
		len(d.list))
}

func (d *mapped) project(at [2]int, t *mapfile.Ground) {
	if d.patcher != nil {
		d.patcher.Project(at[0], at[1], t)
	}
}

// sortedTiles are the tiles of a map by row, then column
func sortedTiles[T any](tiles map[[2]int]T) [][2]int {
	ats := make([][2]int, 0, len(tiles))
	for at := range tiles {
		ats = append(ats, at)
	}
	slices.SortFunc(ats, func(a, b [2]int) int {
		return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]))
	})
	return ats
}

// touched is the boxes round what an edit along a line changes, each grown by a junction's
// reach: the line's pieces, and every road's before it or after that meets it, laid anew along
// all its length once a junction is put into it or taken out of it
func touched(line []geom.Vec, roads ...[]mapfile.Road) []geom.AABB {
	boxes := piecesOf(line, nil)
	for _, rs := range roads {
		for _, r := range rs {
			if meets(r.Path, line) || meets(line, r.Path) {
				boxes = piecesOf(r.Path, boxes)
			}
		}
	}
	return boxes
}

// piecesOf adds the boxes round a line's pieces grown by a junction's reach, a box every few
// pieces, so a long line bending reaches the squares along it alone
func piecesOf(line []geom.Vec, boxes []geom.AABB) []geom.AABB {
	const each = 4
	for k := 0; k+1 < len(line); k += each {
		boxes = append(boxes, boxOf(line[k:min(k+each+1, len(line))], bakeRound))
	}
	if len(line) == 1 {
		boxes = append(boxes, boxOf(line, bakeRound))
	}
	return boxes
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

func (d *mapped) reach(boxes ...geom.AABB) {
	if !d.waiting {
		d.areas = d.areas[:0]
	}
	d.areas, d.waiting = append(d.areas, boxes...), true
}

// step has the tiles of a bake done drawn, and begins the next where edits wait for one
func (d *mapped) step() {
	if d.bake != nil {
		select {
		case r := <-d.bake:
			d.bake, d.committing = nil, false
			switch {
			case r.bake != d.bakes:
			case r.projection != nil:
				d.projected(r)
			default:
				d.drawn(r)
			}
		default:
		}
	}
	switch {
	case d.bake != nil:
	case d.waiting || d.celled < len(d.list):
		var areas []geom.AABB
		if d.waiting {
			areas = slices.Clone(d.areas)
		}
		d.bakes++
		d.waiting, d.committing = false, true
		d.bake = make(chan regrounded, 1)
		go d.regrounded(d.bake, d.bakes, d.features, areas, nil, nil, slices.Clone(d.list),
			d.celled)
	case d.wanted != nil && !d.shown.of(d.wanted.edit, d.wanted.base):
		d.bakes++
		w := &projection{edit: d.wanted.edit, base: d.wanted.base}
		features := site.Edited(d.own, append(slices.Clone(d.list), w.edit))
		d.bake = make(chan regrounded, 1)
		go d.regrounded(d.bake, d.bakes, features, nil, d.roads, w, nil, 0)
	}
}

// regrounded bakes anew the ground of the squares the areas reach over the roads of features:
// for a projection, those its edit changes against the roads before it, and the level's cells
// over them; else the level's cells over the roads of each of the edits past the first from
func (d *mapped) regrounded(out chan<- regrounded, bake uint64, features []mapfile.Feature,
	areas []geom.AABB, before []mapfile.Road, p *projection, edits []site.Edit, from int) {
	if p != nil {
		after, _ := (&mapfile.File{Features: features}).Network()
		areas = touched(p.edit.Line, before, after)
	}
	told, toldErr := d.m.Retold(features)
	err := toldErr
	var tiles map[[2]int]*mapfile.Ground
	if err == nil && len(areas) > 0 {
		tiles, err = d.baking.Reground(told, told.Roads, areas...)
	}
	r := regrounded{bake: bake, tiles: tiles, err: err, projection: p, from: from}
	if p != nil {
		if err == nil {
			r.cells = [][]mapfile.Cell{d.cellsOf(told, nil)}
		}
		out <- r
		return
	}
	for k := from + 1; k <= len(edits); k++ {
		if k == len(edits) {
			r.cells = append(r.cells, d.cellsOf(told, toldErr))
			continue
		}
		m, err := d.m.Retold(site.Edited(d.own, edits[:k]))
		r.cells = append(r.cells, d.cellsOf(m, err))
	}
	out <- r
}

// cellsOf are the level's cells over m's roads, as m is told, or why not; nil where they are not
func (d *mapped) cellsOf(m mosaic.Map, err error) []mapfile.Cell {
	var cells []mapfile.Cell
	if err == nil {
		cells, err = d.baking.Cells(m, m.Roads)
	}
	if err != nil {
		log.Printf("roads: the cells of the roads not laid anew: %v", err)
		return nil
	}
	return cells
}

// tell has the board lay the level's cells anew as cells gives them
func (d *mapped) tell(cells []mapfile.Cell) {
	if d.retell == nil {
		return
	}
	if err := d.retell(cells); err != nil {
		log.Printf("roads: the cells of the roads not laid anew on the board: %v", err)
	}
}

// drawn has the squares a bake told drawn, each in place of what its tile drew: a tile the
// level's own to the word as the level keeps it, any other in its place
func (d *mapped) drawn(r regrounded) {
	defer d.celledBy(r)
	if r.err != nil {
		log.Printf("roads: the ground not baked anew: %v", r.err)
		return
	}
	for _, at := range sortedTiles(r.tiles) {
		own, err := d.ownTile(at)
		if err != nil {
			log.Printf("roads: the level's ground at %d_%d: %v", at[0], at[1], err)
			continue
		}
		was := own
		if t, ok := d.told[at]; ok {
			was = t
		}
		t := mergedGround(was, r.tiles[at])
		switch same := sameGround(own, t); {
		case same && d.told[at] != nil:
			d.patch(at, nil)
			delete(d.told, at)
		case !same:
			d.patch(at, t)
			d.told[at] = t
		}
	}
}

// celledBy has the board lay the cells a bake told anew, an edit's after another's
func (d *mapped) celledBy(r regrounded) {
	for _, cells := range r.cells {
		if cells != nil {
			d.tell(cells)
		}
	}
	d.celled = max(d.celled, r.from+len(r.cells))
}

// mergedGround is a tile's ground with the meshes of the squares baked anew in place of its own
// there
func mergedGround(was, baked *mapfile.Ground) *mapfile.Ground {
	if was == nil {
		return baked
	}
	squares := map[geom.AABB]bool{}
	for i := range baked.Meshes {
		squares[baked.Meshes[i].Square] = true
	}
	t := &mapfile.Ground{Origin: was.Origin, Step: was.Step}
	for _, ms := range was.Meshes {
		if !squares[ms.Square] {
			t.Meshes = append(t.Meshes, ms)
		}
	}
	t.Meshes = append(t.Meshes, baked.Meshes...)
	slices.SortFunc(t.Meshes, func(a, b mapfile.GroundMesh) int {
		return cmp.Or(cmp.Compare(a.Square.TopLeft.Y, b.Square.TopLeft.Y),
			cmp.Compare(a.Square.TopLeft.X, b.Square.TopLeft.X), cmp.Compare(a.Finest, b.Finest))
	})
	return t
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
