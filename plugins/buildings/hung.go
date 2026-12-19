package buildings

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/uid"
)

// Hung is a room of a building's ground floor hung on a lattice (grid.Roomed), or the porch
// before its door, an entity of its own: the cell it hangs at, the lattice's cell its house opens
// onto, its building's entity (Stood) and the room as it was hung, four corners round.
type Hung struct {
	Cell     cell.ID
	Anchor   cell.ID
	Building uid.UID64
	Mid      geom.Vec
	Ring     [4]geom.Vec
	Ways     [8]HungWay
	Open     bool
}

// HungWay is a way out of a room Hung, as grid.RoomWay: across its outline from A to B, Width
// wide, into the Into-th room of its building in the order of their cells, or under 0 out onto the
// lattice; one of no width is none.
type HungWay struct {
	A, B  geom.Vec
	Width float32
	Into  int8
}

// room is h as the lattice hangs it
func (h *Hung) room() grid.Room {
	rm := grid.Room{Ring: h.Ring[:], Mid: h.Mid, Open: h.Open}
	for _, w := range h.Ways {
		if w.Width > 0 {
			rm.Ways = append(rm.Ways, grid.RoomWay{A: w.A, B: w.B, Width: w.Width,
				Into: int(w.Into)})
		}
	}
	return rm
}

// fitsHung is why the rooms of a house do not hang as entities Hung keep them: more rooms than a
// way's Into counts, a room of other than four corners, of more ways than a Hung keeps or a way
// of no width
func fitsHung(rooms []grid.Room) error {
	if len(rooms) > math.MaxInt8 {
		return fmt.Errorf("its ground floor hangs %d rooms, past the %d a way (HungWay) leads "+
			"into", len(rooms), math.MaxInt8)
	}
	for i, rm := range rooms {
		switch {
		case len(rm.Ring) != len(Hung{}.Ring):
			return fmt.Errorf("room %d of its ground floor hung has %d corners, a room hung "+
				"(Hung) has %d", i, len(rm.Ring), len(Hung{}.Ring))
		case len(rm.Ways) > len(Hung{}.Ways):
			return fmt.Errorf("room %d of its ground floor hung has %d ways, past the %d a room "+
				"hung (Hung) keeps", i, len(rm.Ways), len(Hung{}.Ways))
		}
		for _, w := range rm.Ways {
			if w.Width <= 0 {
				return fmt.Errorf("room %d of its ground floor hung has a way of no width", i)
			}
		}
	}
	return nil
}

// hungOfRooms are the rooms of the building of the entity id hung at cells, their house opening
// onto anchor, as entities Hung keep them
func hungOfRooms(id uid.UID64, anchor cell.ID, cells []cell.ID, rooms []grid.Room) []Hung {
	out := make([]Hung, len(rooms))
	for i, rm := range rooms {
		h := Hung{Cell: cells[i], Anchor: anchor, Building: id, Mid: rm.Mid, Open: rm.Open}
		copy(h.Ring[:], rm.Ring)
		for k, w := range rm.Ways {
			h.Ways[k] = HungWay{A: w.A, B: w.B, Width: w.Width, Into: int8(w.Into)}
		}
		out[i] = h
	}
	return out
}

// walledGrid is a grid whose cells may be walled round, a building's room each: a map's own
// cells, or rooms hung on a lattice
type walledGrid interface {
	grid.Grid
	Walled(c cell.ID) bool
	Rings(c cell.ID, fn func(ring []geom.Vec))
}

// roomed is the board's grid as a lattice rooms hang on; false for any other
func (p *Plugin) roomed() (grid.Roomed, bool) {
	return grid.RoomedOf(p.board.Read(0).Board().Grid)
}

// hangs reports whether a building of spec standing as row hangs its rooms on the board's
// lattice: a model of rooms the lattice takes, standing other than square on whole cells
func (p *Plugin) hangs(spec Spec, row Row) bool {
	if _, ok := p.roomed(); !ok || !spec.planned() {
		return false
	}
	_, square := p.squared(spec, row)
	return !square
}

// hungOf are the rooms of the ground floor of a building of spec standing as b, a model whose
// plan has rooms, as a lattice hangs them: each its room's box out to its house's face, or to
// the middle of what parts it from a room beside it, its door the plan's onto the lattice and a
// way into each room its box meets; with steps before its door, a porch round them, open, its
// door onto that and the porch onto the lattice where the steps lead off it; false where the
// plan has no ground floor's room its door opens from
func hungOf(spec Spec, b standing, steps flight) ([]grid.Room, bool) {
	storeys, _ := storeysOf(spec.plan.Rooms)
	var ground []int // the plan's rooms of the ground floor
	for i, s := range storeys {
		if s == 0 {
			ground = append(ground, i)
		}
	}
	front := slices.Index(ground, spec.hung.room-1)
	if front < 0 {
		return nil, false
	}
	// the house's face, the box round its walls in its own frame, on the door's side its door's
	// outer face
	d := spec.hung
	k, j := 0, 1
	if d.out[1] != 0 {
		k, j = 1, 0
	}
	face := [2][2]float32{{f32.Inf(1), f32.Inf(1)}, {f32.Inf(-1), f32.Inf(-1)}}
	for _, q := range spec.ground() {
		face[0] = [2]float32{min(face[0][0], q[0]), min(face[0][1], q[1])}
		face[1] = [2]float32{max(face[1][0], q[0]), max(face[1][1], q[1])}
	}
	if d.out[k] > 0 {
		face[1][k] = d.at[k]
	} else {
		face[0][k] = d.at[k]
	}
	spans := make([][2][2]float32, len(ground))
	for k, i := range ground {
		r := spec.plan.Rooms[i]
		spans[k] = [2][2]float32{{r.Min[0], r.Min[1]}, {r.Max[0], r.Max[1]}}
	}
	boxes := make([][2][2]float32, len(ground))
	for k, s := range spans {
		box := s
		for axis := range 2 {
			other := 1 - axis
			lo, hi := face[0][axis], face[1][axis]
			for j, t := range spans {
				if j == k || min(s[1][other], t[1][other])-max(s[0][other], t[0][other]) <= 0 {
					continue
				}
				if t[0][axis] >= s[1][axis] {
					hi = min(hi, (s[1][axis]+t[0][axis])/2)
				}
				if t[1][axis] <= s[0][axis] {
					lo = max(lo, (t[1][axis]+s[0][axis])/2)
				}
			}
			box[0][axis], box[1][axis] = min(lo, s[0][axis]), max(hi, s[1][axis])
		}
		boxes[k] = box
	}
	rooms := make([]grid.Room, len(ground))
	for k, box := range boxes {
		rm := grid.Room{Mid: b.placed([2]float32{(box[0][0] + box[1][0]) / 2,
			(box[0][1] + box[1][1]) / 2})}
		for _, q := range [4][2]float32{{box[0][0], box[0][1]}, {box[1][0], box[0][1]},
			{box[1][0], box[1][1]}, {box[0][0], box[1][1]}} {
			rm.Ring = append(rm.Ring, b.placed(q))
		}
		// a way into each room after it whose box meets its own along an edge: across the
		// plan's doorway there, else the whole edge, its wall the building's to stand
		for j := k + 1; j < len(boxes); j++ {
			if a, z, ok := shared(box, boxes[j]); ok {
				a, z = doorwayOn(spec, a, z)
				rm.Ways = append(rm.Ways, grid.RoomWay{A: b.placed(a), B: b.placed(z),
					Width: f32.Hypot(z[0]-a[0], z[1]-a[1]), Into: j})
			}
		}
		rooms[k] = rm
	}
	// the door across the face of the room it opens from, where the plan's lies
	box := boxes[front]
	var a, z [2]float32
	a[k], z[k] = box[0][k], box[0][k]
	if d.out[k] > 0 {
		a[k], z[k] = box[1][k], box[1][k]
	}
	a[j], z[j] = d.at[j]-d.wide/2, d.at[j]+d.wide/2
	door := grid.RoomWay{A: b.placed(a), B: b.placed(z), Width: d.wide, Into: -1}
	if steps.treads > 0 {
		door.Into = len(rooms)
		rooms = append(rooms, porchOf(b, steps, a[k], k, d))
	}
	rooms[front].Ways = append(rooms[front].Ways, door)
	return rooms, true
}

// porchOf is the porch round the steps before the door of a model standing as b, its face at
// edge along its frame's axis k: the box from the face out round the steps and the place a walk
// comes onto them from, open, onto the lattice across the side of it they lead off by
func porchOf(b standing, steps flight, edge float32, k int, d modelDoor) grid.Room {
	out := d.out[k]
	lo := [2]float32{f32.Inf(1), f32.Inf(1)}
	hi := [2]float32{f32.Inf(-1), f32.Inf(-1)}
	take := func(q geom.Vec) {
		l := b.local(q)
		lo = [2]float32{min(lo[0], l.X), min(lo[1], l.Y)}
		hi = [2]float32{max(hi[0], l.X), max(hi[1], l.Y)}
	}
	var ring []geom.Vec
	for _, st := range steps.steps {
		for _, q := range st.ring(ring[:0], 0) {
			take(q)
		}
	}
	take(steps.foot.Add(scaled(steps.way, (stairTread+stairWide)*d.wide)))
	margin := porchMargin * d.wide
	lo = [2]float32{lo[0] - margin, lo[1] - margin}
	hi = [2]float32{hi[0] + margin, hi[1] + margin}
	if out > 0 {
		lo[k] = edge
	} else {
		hi[k] = edge
	}
	corners := [4][2]float32{{lo[0], lo[1]}, {hi[0], lo[1]}, {hi[0], hi[1]}, {lo[0], hi[1]}}
	// its middle as far out of the door as its landing's band, which runs on behind the middle
	// by half its width, reaches the steps' head: a band over the steps holds who comes down
	// them on the landing
	deep := float32(stairLanding)
	if steps.shape == rightStairs || steps.shape == leftStairs {
		deep = stairWide
	}
	var mid [2]float32
	mid[k], mid[1-k] = edge+(deep-stairWide/2)*d.wide, d.at[1-k]
	if out < 0 {
		mid[k] = edge - (deep-stairWide/2)*d.wide
	}
	porch := grid.Room{Mid: b.placed(mid), Open: true}
	for _, q := range corners {
		porch.Ring = append(porch.Ring, b.placed(q))
	}
	// off it by the side the steps lead off towards: its far side, or either of its ends
	way := b.unturned(steps.way)
	best, most := 0, f32.Inf(-1)
	for i := range 4 {
		p, q := corners[i], corners[(i+1)%4]
		n := [2]float32{q[1] - p[1], p[0] - q[0]}
		l := f32.Hypot(n[0], n[1])
		mid := [2]float32{(p[0]+q[0])/2 - (lo[0]+hi[0])/2, (p[1]+q[1])/2 - (lo[1]+hi[1])/2}
		if n[0]*mid[0]+n[1]*mid[1] < 0 {
			n = [2]float32{-n[0], -n[1]}
		}
		// never back across the face
		if f32.Abs(p[k]-edge) <= edgeSlack && f32.Abs(q[k]-edge) <= edgeSlack {
			continue
		}
		if dot := (n[0]*way.X + n[1]*way.Y) / l; dot > most {
			best, most = i, dot
		}
	}
	p, q := corners[best], corners[(best+1)%4]
	porch.Ways = []grid.RoomWay{{A: b.placed(p), B: b.placed(q),
		Width: f32.Hypot(q[0]-p[0], q[1]-p[1]), Into: -1}}
	return porch
}

// how far past its steps a porch reaches, in its door's widths
const porchMargin = 0.1

// doorwayOn is the stretch of the edge from a to z of a model's frame of spec a doorway of its
// plan between two rooms of its ground floor crosses; the edge whole where none does
func doorwayOn(spec Spec, a, z [2]float32) (from, to [2]float32) {
	// k the axis the edge lies across, j the one it runs along
	k, j := 0, 1
	if a[0] != z[0] {
		k, j = 1, 0
	}
	lo, hi := min(a[j], z[j]), max(a[j], z[j])
	storeys, _ := storeysOf(spec.plan.Rooms)
	for i, door := range spec.plan.Doors {
		if i == spec.hung.index || door.Min[k]-cellSlack > a[k] || door.Max[k]+cellSlack < a[k] {
			continue
		}
		mid := (door.Min[2] + door.Max[2]) / 2
		ground := false
		for r, room := range spec.plan.Rooms {
			ground = ground || storeys[r] == 0 && mid >= room.Min[2] && mid <= room.Max[2]
		}
		d0, d1 := max(door.Min[j], lo), min(door.Max[j], hi)
		if !ground || d1-d0 <= 0 {
			continue
		}
		from, to = a, z
		from[j], to[j] = d0, d1
		if a[j] > z[j] {
			from[j], to[j] = d1, d0
		}
		return from, to
	}
	return a, z
}

// shared is the stretch of edge the boxes a and b of a model's frame meet along; false where
// they meet along none
func shared(a, b [2][2]float32) (from, to [2]float32, ok bool) {
	const slack = 1e-3
	for axis := range 2 {
		other := 1 - axis
		lo, hi := max(a[0][other], b[0][other]), min(a[1][other], b[1][other])
		if hi-lo <= slack {
			continue
		}
		var at float32
		switch {
		case f32.Abs(a[1][axis]-b[0][axis]) <= slack:
			at = a[1][axis]
		case f32.Abs(b[1][axis]-a[0][axis]) <= slack:
			at = a[0][axis]
		default:
			continue
		}
		from[axis], to[axis] = at, at
		from[other], to[other] = lo, hi
		return from, to, true
	}
	return from, to, false
}

// hang hangs the rooms of the ground floor of a building of spec standing as row on the board's
// lattice, at the cells kept free, a porch before its door where the ground gives it steps, and
// has the board count the change to them and to the cells their doors open onto: what it hung,
// the cells and the rooms, none where it does not hang its rooms
func (p *Plugin) hang(spec Spec, row Row, ground func(geom.Vec) float32) ([]cell.ID,
	[]grid.Room, error) {
	r, ok := p.roomed()
	if !ok {
		return nil, nil, nil
	}
	rooms, ok := p.hungRooms(spec, row, ground)
	if !ok {
		return nil, nil, nil
	}
	if err := fitsHung(rooms); err != nil {
		return nil, nil, err
	}
	cells, err := r.Hang(rooms, nil)
	if err != nil {
		return nil, nil, err
	}
	p.touchHung(r, cells)
	p.porched(r, cells)
	return cells, rooms, nil
}

// hungRooms are the rooms a building of spec standing as row hangs on the board's lattice, a
// porch before its door where the ground ground gives lays steps there; false where it hangs
// none
func (p *Plugin) hungRooms(spec Spec, row Row, ground func(geom.Vec) float32) ([]grid.Room,
	bool) {
	if !p.hangs(spec, row) {
		return nil, false
	}
	b := spec.of(row)
	var steps flight
	if ground != nil {
		steps = p.walked(spec, b, ground)
	}
	return hungOf(spec, b, steps)
}

// walked are the steps before the door of a building of spec standing as b, on the ground ground
// gives, as a porch round them walks them: of the shapes clear of its leaf, the free model's
// choice
func (p *Plugin) walked(spec Spec, b standing, ground func(geom.Vec) float32) flight {
	foot := p.footOf(spec, b, ground)
	if g := p.mapGround(); g != nil {
		ground = g
	}
	return spec.stairs(b, foot, ground, p.round(spec, b),
		func(f flight) bool { return spec.clearOfLeaf(f, b) })
}

// unporched has the ground of the rooms and porches hung at cells no ground anyone stands on
// again
func (p *Plugin) unporched(r grid.Roomed, cells []cell.ID) {
	for _, c := range cells {
		if r.Hung(c) {
			p.board.Write().Board().Set(c, cell.Kind{})
		}
	}
}

// porched has the ground of the rooms and porches hung at cells walked: a porch's taken as the
// lattice's it opens onto, a room's as its floor is, walked within its walls while its house's
// rooms are not laid
func (p *Plugin) porched(r grid.Roomed, cells []cell.ID) {
	brd := p.board.Read(0).Board()
	for _, c := range cells {
		switch at, ok := r.Anchor(c); {
		case r.Walled(c):
			p.board.Write().Board().Set(c, hungGround)
		case ok:
			p.board.Write().Board().Set(c, brd.Bare(at))
		}
	}
}

// hungGround is the ground of a room hung on a lattice, walked as its floor is (roomFloor)
var hungGround = cell.Kind{Allows: cell.Land, Pace: 1, Graded: true}

// touchHung has the board count a change to the rooms hung at cells and to the cells they open
// onto: what a step over them reads
func (p *Plugin) touchHung(r grid.Roomed, cells []cell.ID) {
	w := p.board.Write().Board()
	for _, c := range cells {
		w.Touch(c)
		for i := range r.Degree(c) {
			if n, ok := r.Toward(c, i); ok && !r.Hung(n) {
				w.Touch(n)
			}
		}
	}
}

// rehang hangs the rooms each building standing hung, of a game loaded, at the cells they hung
// at, the buildings in the order of their sectors and of theirs: rooms, its rooms' entities by
// its own
func (p *Plugin) rehang(rooms map[uid.UID64][]Hung) {
	r, ok := p.roomed()
	if !ok {
		return
	}
	var houses [][]grid.Room
	var at [][]cell.ID
	for _, sector := range sortedKeys(p.built) {
		for n := range p.built[sector] {
			b := &p.built[sector][n]
			hung := rooms[b.id]
			if len(hung) == 0 {
				continue
			}
			slices.SortFunc(hung, func(a, b Hung) int { return cmp.Compare(a.Cell, b.Cell) })
			house := make([]grid.Room, len(hung))
			b.hung = make([]cell.ID, len(hung))
			for i := range hung {
				house[i], b.hung[i] = hung[i].room(), hung[i].Cell
			}
			houses, at = append(houses, house), append(at, b.hung)
		}
	}
	_, errs := r.HangAll(houses, at)
	for i, err := range errs {
		if err != nil {
			panic("buildings: the rooms of a game loaded: " + err.Error())
		}
		p.touchHung(r, at[i])
	}
}

func sortedKeys[V any](m map[int]V) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
