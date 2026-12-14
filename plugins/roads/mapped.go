package roads

import (
	"cmp"
	"log"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// how far round a road built or razed the ground is baked anew, metres: a junction's reach
const bakeRound = 64

// mapped is the roads of a level whose roads lie as bands of their own as a game builds and
// razes them: the map they are baked over and how, the level's own roads' features and those
// the edits leave, their roads as the level meets them, and the ground of the squares a change
// reaches, baked anew on a goroutine of its own and drawn in place of the level's once baked
type mapped struct {
	network
	m       mosaic.Map
	baking  *mosaic.Regrounding
	level   *mapfile.File
	patcher ground.Patcher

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
	// the edits the features hold; whether the bake running is theirs; the edit a hand would
	// make now, its ground baked before it is made (a projection), drawn once it is made; the
	// projection whose bake runs and the last baked, nil none; whether the bake running is of
	// the edit made last, drawn as soon as it is done
	list       []site.Edit
	committing bool
	wanted     *projection
	running    *projection
	ready      *projection
	adopting   bool
	// lays the cells of the level's roads anew on the board, and how many of the edits the
	// cells it holds are of, laid one edit after another so a load lays them as the game did
	retell func([]mapfile.Cell, []mapfile.Storey) error
	celled int
	// the areas whose lines drawn from afar the edits change, not told anew yet, and the
	// overview's tiles whose lines were
	lines []geom.AABB
	lined map[[2]int]bool
}

// projection is the ground of an edit a hand would make over the edits a game made (base of
// them), baked before it is made so that it is drawn at once when it is: the squares baked
// anew, by tile; the board's cells are laid for it only once it is made
type projection struct {
	edit  site.Edit
	base  int
	tiles map[[2]int]*mapfile.Ground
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
// each edit past the first from, in turn, nil where they were not, none for a projection, as
// the lines drawn from afar of the overview's tiles the edits reach
type regrounded struct {
	bake       uint64
	tiles      map[[2]int]*mapfile.Ground
	err        error
	projection *projection
	from       int
	cells      []*celled
	lines      map[[2]int][]mapfile.LinePiece
}

// celled is a level's cells laid anew over its roads, with the storeys of those off the ground
type celled struct {
	cells   []mapfile.Cell
	storeys []mapfile.Storey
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
	table := site.TableOf(l)
	table.Banded = true
	d := &mapped{
		network: newNetwork(table, own, geom.NewVec(l.Width, l.Height), m.Ground),
		m:       m,
		baking:  mosaic.NewRegrounding(b),
		level:   l,
		edits:   -1,
		told:    map[[2]int]*mapfile.Ground{},
		kept:    map[[2]int]*mapfile.Ground{},
		lined:   map[[2]int]bool{},
	}
	d.ownRoads, d.edits = d.roads, 0
	return d, nil
}

// restored has what the edits a game loaded reach baked anew, and every tile told anew before,
// any bake running and any projection let go, and the level's cells laid anew over the roads of
// each edit in turn: at once where an edit runs off the ground, so that who stood on its
// storeys stands on them from the first step
func (d *mapped) restored(edits []site.Edit) {
	if d.bake != nil {
		<-d.bake
		d.bake, d.committing, d.running = nil, false, nil
	}
	d.edits, d.celled = -1, 0
	d.bakes++
	d.wanted, d.ready, d.adopting = nil, nil, false
	if !slices.ContainsFunc(edits, func(e site.Edit) bool { return e.Level != 0 }) {
		return
	}
	for k := 1; k <= len(edits); k++ {
		m, err := d.m.Retold(site.Edited(d.own, edits[:k]))
		if c := d.cellsOf(m, err); c != nil {
			d.tell(c)
		}
	}
	d.celled = len(edits)
}

// edited has the features and their roads follow the edits, and what the edits not told yet
// reach waiting to be baked anew: after a load, what every edit loaded reaches and every tile
// told anew before it, whole
func (d *mapped) edited(edits []site.Edit) {
	if d.edits == len(edits) {
		return
	}
	before := d.roads
	adopted, adopting := d.adopts(edits, d.ready), d.adopts(edits, d.running)
	d.follow(edits)
	d.list = slices.Clone(edits)
	switch {
	case adopted, adopting:
		if adopted {
			d.drawn(regrounded{tiles: d.ready.tiles})
		}
		d.adopting = adopting && !adopted
		e := edits[len(edits)-1]
		d.lines = append(d.lines, touched(shown(e.Line, e.Highway), before, d.roads)...)
	case d.edits < 0 || d.edits > len(edits):
		for _, e := range edits {
			d.reach(touched(shown(e.Line, e.Highway), d.ownRoads, d.roads)...)
		}
		side, _ := d.level.Tiled()
		for at := range d.told {
			d.reach(geom.NewAABB(geom.NewVec(float32(at[0])*side, float32(at[1])*side),
				geom.NewVec(float32(at[0]+1)*side, float32(at[1]+1)*side)))
		}
		// within each tile lined, so that no tile beside it is told with it
		side *= 1 << mapfile.Overview
		for at := range d.lined {
			d.lines = append(d.lines, geom.NewAABB(
				geom.NewVec(float32(at[0])*side+1, float32(at[1])*side+1),
				geom.NewVec(float32(at[0]+1)*side-1, float32(at[1]+1)*side-1)))
		}
	default:
		for _, e := range edits[d.edits:] {
			d.reach(touched(shown(e.Line, e.Highway), before, d.roads)...)
		}
	}
	d.edits, d.ready = len(edits), nil
}

// adopts reports whether the ground of the one edit added is the projection p, baked over the
// edits before it with no bake of theirs waiting
func (d *mapped) adopts(edits []site.Edit, p *projection) bool {
	return d.edits >= 0 && len(edits) == d.edits+1 && !d.waiting && !d.committing &&
		!d.adopting && p.of(edits[d.edits], d.edits)
}

// want has the ground of an edit a hand would make baked as soon as no bake of the edits made
// waits, nil none
func (d *mapped) want(e *site.Edit) {
	switch {
	case e == nil:
		d.wanted = nil
	case !d.wanted.of(*e, len(d.list)):
		d.wanted = &projection{edit: *e, base: len(d.list)}
	}
}

// projected keeps the ground a bake told of an edit a hand would make, unless edits were made
// since
func (d *mapped) projected(r regrounded) {
	if r.err != nil {
		log.Printf("roads: the ground of the road in hand not baked: %v", r.err)
		return
	}
	if p := r.projection; p.base == len(d.list) {
		p.tiles, d.ready = r.tiles, p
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
	d.lines = append(d.lines, boxes...)
}

// step has the tiles of a bake done drawn, and begins the next where edits wait for one, else
// the bake of what a hand would make
func (d *mapped) step() {
	if d.bake != nil {
		select {
		case r := <-d.bake:
			adopting := d.adopting
			d.bake, d.committing, d.running, d.adopting = nil, false, nil, false
			switch {
			case r.bake != d.bakes:
			case adopting:
				d.drawn(regrounded{tiles: r.tiles, err: r.err})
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
	case d.waiting || d.celled < len(d.list) || len(d.lines) > 0:
		var areas []geom.AABB
		if d.waiting {
			areas = slices.Clone(d.areas)
		}
		lines := slices.Clone(d.lines)
		d.lines = d.lines[:0]
		d.bakes++
		d.waiting, d.committing = false, true
		d.bake = make(chan regrounded, 1)
		go d.regrounded(d.bake, d.bakes, d.features, areas, lines, nil, nil,
			slices.Clone(d.list), d.celled)
	case d.wanted != nil && !d.ready.of(d.wanted.edit, d.wanted.base):
		d.bakes++
		w := &projection{edit: d.wanted.edit, base: d.wanted.base}
		features := site.Edited(d.own, append(slices.Clone(d.list), w.edit))
		d.bake, d.running = make(chan regrounded, 1), w
		go d.regrounded(d.bake, d.bakes, features, nil, nil, d.roads, w, nil, 0)
	}
}

// regrounded bakes anew the ground of the squares the areas reach over the roads of features:
// for a projection, those its edit changes against the roads before it; else the level's cells
// over the roads of each of the edits past the first from too, and the lines drawn from afar of
// the overview's tiles lines reach
func (d *mapped) regrounded(out chan<- regrounded, bake uint64, features []mapfile.Feature,
	areas, lines []geom.AABB, before []mapfile.Road, p *projection, edits []site.Edit,
	from int) {
	if p != nil {
		after, _ := (&mapfile.File{Features: features}).Network()
		areas = touched(shown(p.edit.Line, p.edit.Highway), before, after)
	}
	told, toldErr := d.m.Retold(features)
	err := toldErr
	var tiles map[[2]int]*mapfile.Ground
	if err == nil && len(areas) > 0 {
		tiles, err = d.baking.Reground(told, told.Roads, areas...)
	}
	r := regrounded{bake: bake, tiles: tiles, err: err, projection: p, from: from}
	if p != nil {
		out <- r
		return
	}
	if toldErr == nil && len(lines) > 0 {
		var err error
		if r.lines, err = d.baking.Lines(told, told.Roads, lines...); err != nil {
			log.Printf("roads: the roads' lines from afar not told anew: %v", err)
		}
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

// cellsOf are the level's cells over m's roads and their storeys, as m is told, or why not; nil
// where they are not
func (d *mapped) cellsOf(m mosaic.Map, err error) *celled {
	var c celled
	if err == nil {
		c.cells, err = d.baking.Cells(m, m.Roads)
	}
	if err == nil {
		c.storeys, err = d.baking.Storeys(m, m.Roads, c.cells)
	}
	if err != nil {
		log.Printf("roads: the cells of the roads not laid anew: %v", err)
		return nil
	}
	return &c
}

// tell has the board lay the level's cells and storeys anew as c gives them
func (d *mapped) tell(c *celled) {
	if d.retell == nil {
		return
	}
	if err := d.retell(c.cells, c.storeys); err != nil {
		log.Printf("roads: the cells of the roads not laid anew on the board: %v", err)
	}
}

// drawn has the squares a bake told drawn, each in place of what its tile drew: a tile the
// level's own to the word as the level keeps it, any other in its place
func (d *mapped) drawn(r regrounded) {
	defer d.celledBy(r)
	d.linedBy(r)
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

// linedBy has the lines from afar a bake told drawn in place of what each of their tiles drew
func (d *mapped) linedBy(r regrounded) {
	for _, at := range sortedTiles(r.lines) {
		d.lined[at] = true
		if d.patcher != nil {
			d.patcher.PatchLines(at[0], at[1], r.lines[at])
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
