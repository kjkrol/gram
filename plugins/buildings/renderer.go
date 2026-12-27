package buildings

import (
	"embed"
	"image/color"
	"maps"
	"slices"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

//go:embed shaders
var shaders embed.FS

var solidUniforms = []render.Uniform{
	{Name: "SolidViewProj", Size: 16},
	{Name: "SolidEye", Size: 3},
	{Name: "SolidBend", Size: 1},
	{Name: "SolidHaze", Size: 4},
	{Name: "SolidHazeWay", Size: 3},
	{Name: "SolidSight", Size: 4},
	{Name: "SolidFar", Size: 1},
	{Name: "SolidPainted", Size: 1},
	{Name: "SolidPane", Size: 4},
	{Name: "SolidUncovering", Size: 1},
	{Name: "SolidUncoveredIn", Size: 4},
	{Name: "SolidIndoor", Size: 4},
	{Name: "SolidLamp", Size: 3},
	{Name: "SolidOpen", Size: 4},
	{Name: "SolidBays", Size: 1},
	{Name: "SolidPose", Size: 1},
	{Name: "SolidLamps", Size: 1},
	{Name: "SolidRoomFrom", Size: 4},
	{Name: "SolidRoomTo", Size: 4},
	{Name: "SolidRoomsFrom", Size: 4},
	{Name: "SolidRoomsTo", Size: 4},
}

var (
	solidShader = render.NewMeshShaderWith("buildings solids",
		render.Files(shaders, "shaders/common.wgsl", "shaders/solid.wgsl"),
		solidUniforms).Instanced(8)
	innerShader = render.NewMeshShaderWith("buildings rooms",
		render.Files(shaders, "shaders/common.wgsl", "shaders/interior.wgsl"),
		solidUniforms).Instanced(6)
	leafShader = render.NewMeshShaderWith("buildings leaves",
		render.Files(shaders, "shaders/common.wgsl", "shaders/leaf.wgsl"),
		solidUniforms).Instanced(3)
	baredShader = render.NewMeshShaderWith("buildings rooms bared",
		render.Files(shaders, "shaders/common.wgsl", "shaders/bared.wgsl"),
		solidUniforms).Instanced(6)
	roofShader = render.NewMeshShaderWith("buildings roofs",
		render.Files(shaders, "shaders/common.wgsl", "shaders/roof.wgsl"),
		solidUniforms).Instanced(4)
)

// a part's floats and its vertices: the two walls seen, two slopes and two ends, and far off
// the two walls and a lid; a door's leaf's floats and its vertices; a room's floats; its faces
// before the reveals of its windows: its floor, its four walls, its ceiling, the tops of its
// walls, their ends at its corners, the reveals of its door, its threshold and the top of its
// wall cut low past it; and, bared, the first three
const (
	solidFloats   = 32
	solidVertices = 30
	leafFloats    = 12
	leafVertices  = 6
	farVertices   = 18
	innerFloats   = 24
	innerFaces    = 19
	baredVertices = 18
)

// how high the walls of a house open round its room stand by it, a share of a storey: a low wall
// where they stood
const openWalls = 1.0 / 6

// innerVertices is how many vertices a room is drawn with, its windows' reveals four faces a bay
// of a wall, bays the most bays a wall of a room has
func innerVertices(bays int) int { return 6 * (innerFaces + 16*bays) }

// how much of a bay and of a storey a window's pane takes, from the storey's foot to its head,
// and how many of the windows glow after dusk
const (
	paneWide = 0.44
	paneFrom = 0.32
	paneTo   = 0.8
	litShare = 0.3
)

// how much of the sky's light gets into a room and how much of the sun's it throws round from
// where it falls in, and the light its lamp burns with after dusk (straight colour times
// strength)
const (
	indoorSky    = 1.1
	indoorBounce = 0.5
)

var roomLamp = [3]float32{0.9, 0.74, 0.45}

// solids draws the buildings of the level's file, a part an instance, each sector's as its
// level in the camera's view says: whole at the close and standard scales, their bodies alone,
// their windows painted flat, at the strategic one
type solids struct {
	p *Plugin

	// the buildings laid once the ground is known, and those laid since, drawn from the swap
	shown *stock
	next  *stock
	stale bool

	// whether the ground is hazed, as the ticks left it and as the frame drawn has it
	hazes bool
	hazed bool
	// the game's time the models are posed at, as the last step left it and as the frame has it
	ticked time.Duration
	now    time.Duration
	// the rooms of the frame drawn, frames[frame], and of the one published, the other
	frames [2]rooms
	frame  int

	// the rooms of the stock published whose doors have swung past half open, hung anew in
	// place at the swap
	hung []int
	// the stock last held up against the doors and the rooms, the doors' turns and the
	// interiors' lamps read then, and its rooms by their wholes: a solid's its place among the
	// stock's rooms, a model's -1 less its place among the rooms of models
	held             *stock
	turnsAt, relitAt uint64
	byRoom           map[uid.UID64]int
	// the models' doors of the stock published swung since they were laid, and the rows their
	// leaves hang in now, drawn so in the Swap
	swung []swungLeaf

	// the sectors the camera composed last sees, and the ranges of those in the layer drawn
	sectors []seen
	ranges  []render.InstanceRange
	roofs   []render.InstanceRange
	d       drawer
}

// stock is the parts of every sector's buildings kept on the GPU: where each sector's lie,
// whole and coarse, and how low and how high its buildings reach; and the insides of the rooms,
// kept apart, each sector's, with the rooms in the order kept
type stock struct {
	kept   *render.Instances
	fine   map[int]render.InstanceRange
	coarse map[int]render.InstanceRange
	// the walls the bays of models stand in, painted: drawn plainly in the bays' place
	bayed  map[int]render.InstanceRange
	spans  map[int][2]float32
	inside *render.Instances
	inner  map[int]render.InstanceRange
	rooms  []laidRoom
	// where each sector's rooms lie among them
	roomsIn map[int]render.InstanceRange
	// the most bays a wall of a room has
	bays int
	// the buildings standing as models, a kind's after another's, and their doors; the rooms of
	// those standing them on the board, and those rooms as the shader of the bared takes them
	models []modelStock
	// the sectors a landmark stands in, drawn as its model far off too
	afar     map[int]bool
	leaves   []laidLeaf
	roomed   []stoodRoom
	roomedIn *render.Instances
	// the roofs of the buildings assembled, a triangle an instance, each sector's
	roofs  *render.Instances
	roofAt map[int]render.InstanceRange
}

// a room of a model standing on the board as laid: the sector it stands in, one of its cells and
// the storey of theirs it is on, how strongly its lamp burned, which of the stock's models its
// building is of and where it is kept among them, its box in the model's own frame with how far
// in of its sides a face still lies on them, and its box in the world as an inside's instance,
// kept at in among the rooms
type stoodRoom struct {
	sector   int
	cell     cell.ID
	storey   uint8
	lamp     float32
	stock    int
	at       int
	from, to [4]float32
	inner    [innerFloats]float32
	in       int
	// its building's kind, till its stock is packed
	kind string
}

func (s *stock) release() {
	s.kept.Release()
	if s.inside != nil {
		s.inside.Release()
	}
	if s.roomedIn != nil {
		s.roomedIn.Release()
	}
	if s.roofs != nil {
		s.roofs.Release()
	}
	for i := range s.models {
		s.models[i].kept.Release()
	}
}

type swungLeaf struct {
	leaf int
	row  float32
}

// a building's room as laid: the sector it stands in, the cell its door opens from, the instance
// of its inside, where it is kept among the insides, its lamp's strength as laid, and where its
// house's parts are kept among the parts
type laidRoom struct {
	sector int
	cell   cell.ID
	inner  [innerFloats]float32
	at     int
	lamp   float32
	parts  render.InstanceRange
	// its door's leaf but for how far open it has swung, whether its door was laid shut, and
	// where its body is kept among the parts seen far off
	leaf [leafFloats]float32
	shut bool
	far  int
}

// rooms is a frame's rooms: those an uncovered entity stands in, by their place among the
// stock's, the solids' and the models', and the settings saying before which cameras they open
type rooms struct {
	bared    []int
	roomed   []int
	settings Settings
	// how far open the doors neither shut nor open have swung, by their keys (hinge.Key)
	swinging map[uint64]float32
}

// a sector's parts as a camera sees them and the insides of its rooms, the box they stand in and
// the sector
type seen struct {
	box      geom.AABB
	low, top float32
	parts    render.InstanceRange
	inner    render.InstanceRange
	sector   int
	far      bool
	// the form its buildings are shown in there (wholeForm and its kin)
	form uint8
}

// how far past its sector's edge a building may stand, world units: half the widest
const overhang = 128

var (
	_ render.Direct    = (*solids)(nil)
	_ plugin.Publisher = (*solids)(nil)
)

// Publish lays the parts and the cameras' cage anew where the level's buildings changed or a
// room's lamp burns other than it was laid with, notes the doors swung past half open, and
// finds the rooms an uncovered entity stands in.
func (r *solids) Publish() {
	r.hazes = r.p.ground != nil && r.p.ground.Hazes()
	r.lay()
	r.p.cage.built(r.p)
	st := r.next
	if st == nil {
		st = r.shown
	}
	fr := &r.frames[r.frame^1]
	fr.bared, fr.roomed, fr.settings = fr.bared[:0], fr.roomed[:0], r.p.Res.Settings
	if fr.swinging == nil {
		fr.swinging = map[uint64]float32{}
	}
	clear(fr.swinging)
	maps.Copy(fr.swinging, r.p.swinging)
	if st == nil {
		return
	}
	fresh := st != r.held
	if fresh || r.p.turns != r.turnsAt {
		r.turned(st)
	}
	r.held, r.turnsAt = st, r.p.turns
	if r.p.rooms == nil {
		return
	}
	read := r.p.rooms.Read(0)
	if fresh || read.Relit() != r.relitAt {
		r.relit(st)
	}
	r.relitAt = read.Relit()
	read.Bare(func(id uid.UID64) {
		switch k, ok := r.byRoom[id]; {
		case !ok:
		case k >= 0:
			fr.bared = append(fr.bared, k)
		default:
			fr.roomed = append(fr.roomed, -1-k)
		}
	})
	// in the stock's order, as they were found before
	slices.Sort(fr.bared)
	slices.Sort(fr.roomed)
}

// turned notes the doors of the stock st swung since it was laid, held up against how the doors
// hang now: the models' leaves posed anew, the rooms whose doors passed half open hung anew
func (r *solids) turned(st *stock) {
	for k := range st.leaves {
		l := &st.leaves[k]
		turn, hung := r.p.turn[l.key]
		if !hung {
			continue
		}
		if row := st.models[l.stock].of.leafRow(turn, l.way); row != l.row {
			r.swung = append(r.swung, swungLeaf{leaf: k, row: row})
		}
	}
	for k, room := range st.rooms {
		if turn, hung := r.p.turn[uint64(room.cell)]; hung && (turn < 0.5) != room.shut {
			r.hung = append(r.hung, k)
		}
	}
}

// relit holds the rooms of the stock st up against the interiors' rooms: the stock laid anew
// where a room's lamp burns other than it was laid with, the rooms found by their wholes
func (r *solids) relit(st *stock) {
	read := r.p.rooms.Read(0)
	if r.byRoom == nil {
		r.byRoom = map[uid.UID64]int{}
	}
	clear(r.byRoom)
	for k, room := range st.rooms {
		id, ok := read.At(room.cell, RoomStorey)
		if r.lampOf(id, ok) != room.lamp {
			r.stale = true
		}
		if ok {
			r.byRoom[id] = k
		}
	}
	for k, room := range st.roomed {
		id, ok := read.At(room.cell, room.storey)
		if r.lampOf(id, ok) != room.lamp {
			r.stale = true
		}
		if ok {
			r.byRoom[id] = -1 - k
		}
	}
}

// roomLamp is how strongly the lamp of the room on c's storey storey burns, as lampOf
func (r *solids) roomLamp(c cell.ID, storey uint8) float32 {
	if r.p.rooms == nil {
		return 1
	}
	return r.lampOf(r.p.rooms.Read(0).At(c, storey))
}

// lampOf is how strongly the lamp of the room id burns, its shelter's against the plugin's own,
// 1 where the room is not known (ok)
func (r *solids) lampOf(id uid.UID64, ok bool) float32 {
	if !ok || r.p.rooms == nil {
		return 1
	}
	l := r.p.rooms.Read(0).Lamp(id)
	return (l[0] + l[1] + l[2]) / (roomLamp[0] + roomLamp[1] + roomLamp[2])
}

// lay lays the parts anew where the level's buildings changed, once the ground is known
func (r *solids) lay() {
	if !r.stale {
		return
	}
	heights := r.p.board.Read(0).Heights()
	if heights == nil {
		return
	}
	r.stale = false
	fine, coarse, insides := map[int][]float32{}, map[int][]float32{}, map[int][]float32{}
	bayed := map[int][]float32{}
	spans := map[int][2]float32{}
	var rooms []laidRoom
	roomsIn := map[int]render.InstanceRange{}
	bays := 1
	models := map[string]map[int][]float32{}
	afar := map[int]bool{}
	var leaves []laidLeaf
	var roomed []stoodRoom
	roomInsides := map[int][]float32{}
	roofs, tops := map[int][]float32{}, map[int]float32{}
	for k, all := range r.p.built {
		firstRoom := len(rooms)
		for n, b := range all {
			spec := r.p.types.specs[b.Kind]
			if spec.kitted() {
				at := r.p.stood(spec, spec.of(b.Row))
				seed := float32((k*7919+n*104729)%1000) / 1000
				a := r.p.assemble(spec, at, heights.At)
				coarse[k] = a.slabs(coarse[k], spec, at, seed, true, false)
				fine[k] = a.slabs(fine[k], spec, at, seed, false, false)
				bayed[k] = a.slabs(bayed[k], spec, at, seed, true, true)
				before := len(roofs[k])
				roofs[k] = a.roof(roofs[k], spec, seed)
				for i := before + 2; i < len(roofs[k]); i += 4 {
					if i%roofFloats < 12 {
						tops[k] = max(tops[k], roofs[k][i])
					}
				}
				a.bays(spec, at, seed, func(which string, floats [modelFloats]float32) {
					name := b.Kind + which
					if models[name] == nil {
						models[name] = map[int][]float32{}
					}
					models[name][k] = append(models[name][k], floats[:]...)
				})
				continue
			}
			if spec.meshed() {
				at := r.p.stood(spec, spec.of(b.Row))
				// far off a landmark is drawn itself too, its footing alone a part
				coarse[k] = lay(coarse[k], spec, at, heights.At, 0, spec.Landmark, nil, 0, false)
				fine[k] = lay(fine[k], spec, at, heights.At, 0, true, nil, 0, false)
				if spec.Landmark && r.p.models[b.Kind] != nil {
					afar[k] = true
				}
				foot := solidsOf(spec, at, heights.At, nil)[0].foot
				var laid *layout
				if l, ok := r.p.laidOut(spec, b.Row); ok {
					laid = &l
				}
				if spec.hung.leaf {
					steps := r.p.steps(spec, at, foot, heights.At, laid)
					fine[k] = layStairs(fine[k], spec, steps)
				}
				if r.p.models[b.Kind] == nil {
					continue
				}
				if models[b.Kind] == nil {
					models[b.Kind] = map[int][]float32{}
				}
				wr, wg, wb := float32(1), float32(1), float32(1)
				if i := spec.washAt(at); i >= 0 {
					wr, wg, wb = straight(spec.Washes[i].Colour, color.RGBA{})
				}
				var row float32
				if spec.hung.leaf {
					l := laidLeaf{key: freeDoor(k, n), kind: b.Kind, sector: k,
						at: len(models[b.Kind][k]) / modelFloats, way: spec.hung.way(spec.Inward)}
					if laid != nil {
						l.key = uint64(laid.door)
					}
					turn, hung := r.p.turn[l.key]
					if !hung && !spec.Shut {
						turn = 1
					}
					l.row = r.p.models[b.Kind].leafRow(turn, l.way)
					row = l.row
					leaves = append(leaves, l)
				}
				shares := make([]float32, len(spec.plan.Rooms))
				for i := range shares {
					shares[i] = 1
				}
				if laid != nil {
					for _, room := range laid.rooms {
						storey := laid.boardStorey(room.storey)
						lamp := r.roomLamp(room.cells[0], storey)
						shares[room.index] = lamp
						s := stoodOf(room, foot, k, b.Kind, len(models[b.Kind][k])/modelFloats,
							len(roomInsides[k])/innerFloats)
						s.lamp, s.storey = lamp, storey
						roomed = append(roomed, s)
						roomInsides[k] = append(roomInsides[k], s.inner[:]...)
					}
				}
				lamps := lampsOf(shares)
				models[b.Kind][k] = append(append(models[b.Kind][k],
					at.mid.X, at.mid.Y, foot, at.walls,
					at.dir.X, at.dir.Y, row, 0,
					wr, wg, wb, float32(spec.hung.room)), lamps[:]...)
				continue
			}
			seed := float32((k*7919+n*104729)%1000) / 1000
			var h *house
			if b.Row.Door != [2]float32{} {
				if got, err := r.p.houseOf(spec, b.Row, heights.At); err == nil {
					h = &got
				}
			}
			if h != nil {
				h.lamp = r.roomLamp(h.door, h.storey)
			}
			at := spec.of(b.Row)
			first, far := len(fine[k])/solidFloats, len(coarse[k])/solidFloats
			blind := r.p.blind(at)
			shut := r.p.shutOf(h)
			fine[k] = lay(fine[k], spec, at, heights.At, seed, true, h, blind, shut)
			coarse[k] = lay(coarse[k], spec, at, heights.At, seed, false, h, blind, shut)
			if h != nil {
				room := laidRoom{sector: k, cell: h.door, shut: shut, leaf: h.leaf(spec),
					far:   far,
					inner: inside(spec, at, *h, seed, blind, shut),
					at:    len(insides[k]) / innerFloats,
					parts: render.InstanceRange{First: first, Count: len(spec.Parts)}}
				if bay := room.inner[13]; bay > 0 {
					for _, wide := range [2]float32{at.size.X, at.size.Y} {
						bays = max(bays, int(wide/bay))
					}
				}
				room.lamp = h.lamp
				room.inner[15] = room.lamp
				room.leaf[9] = room.lamp
				rooms = append(rooms, room)
				insides[k] = append(insides[k], room.inner[:]...)
			}
		}
		roomsIn[k] = render.InstanceRange{First: firstRoom, Count: len(rooms) - firstRoom}
		var span [2]float32
		first := true
		for _, parts := range [2][]float32{fine[k], coarse[k]} {
			for i := 0; i < len(parts); i += solidFloats {
				// a rail leans half its length up and down off its middle
				lean := f32.Abs(parts[i+solidLean]) * parts[i+4]
				low, top := parts[i+2]-lean, parts[i+3]+parts[i+8]+lean
				if first {
					span, first = [2]float32{low, top}, false
				}
				span[0], span[1] = min(span[0], low), max(span[1], top)
			}
		}
		if top, ok := tops[k]; ok {
			if first {
				span[0] = top
			}
			span[1] = max(span[1], top)
		}
		spans[k] = span
	}
	if r.next != nil {
		r.next.release()
	}
	kept, at := render.PackInstances(solidFloats, fine, coarse, bayed)
	r.next = &stock{kept: kept, fine: at[0], coarse: at[1], bayed: at[2], spans: spans,
		rooms: rooms, roomsIn: roomsIn, bays: bays, afar: afar}
	if len(roofs) > 0 {
		kept, at := render.PackInstances(roofFloats, roofs)
		r.next.roofs, r.next.roofAt = kept, at[0]
	}
	var names []string
	for _, name := range r.p.types.names {
		names = append(names, name, name+kitWall, name+kitGround, name+kitDoor)
	}
	for _, name := range names {
		if models[name] == nil {
			continue
		}
		stood, in := render.PackInstances(modelFloats, models[name])
		for i := range leaves {
			if l := &leaves[i]; l.kind == name {
				l.stock, l.at = len(r.next.models), l.at+in[0][l.sector].First
			}
		}
		for i := range roomed {
			if s := &roomed[i]; s.kind == name {
				s.stock, s.at = len(r.next.models), s.at+in[0][s.sector].First
			}
		}
		r.next.models = append(r.next.models, modelStock{of: r.p.models[name], kept: stood,
			at: in[0], bays: !slices.Contains(r.p.types.names, name)})
	}
	r.next.leaves = leaves
	if len(roomed) > 0 {
		inside, in := render.PackInstances(innerFloats, roomInsides)
		for i := range roomed {
			roomed[i].in += in[0][roomed[i].sector].First
		}
		r.next.roomed, r.next.roomedIn = roomed, inside
	}
	if len(rooms) > 0 {
		inside, in := render.PackInstances(innerFloats, insides)
		r.next.inside, r.next.inner = inside, in[0]
		for i := range rooms {
			rooms[i].at += in[0][rooms[i].sector].First
			rooms[i].parts.First += at[0][rooms[i].sector].First
			rooms[i].far += at[1][rooms[i].sector].First
		}
	}
}

// Swap has the buildings laid last drawn.
func (r *solids) Swap() {
	r.hazed = r.hazes
	r.now = r.ticked
	r.frame ^= 1
	if r.next != nil {
		if r.shown != nil {
			r.shown.release()
		}
		r.shown, r.next = r.next, nil
	}
	for _, k := range r.hung {
		r.shown.hang(k)
	}
	r.hung = r.hung[:0]
	for _, l := range r.swung {
		r.shown.swing(l.leaf, l.row)
	}
	r.swung = r.swung[:0]
}

// where a part's and a room's floats keep the door's height, which says how it hangs, and where
// a part's keep its lean
const (
	solidDoor = 23
	innerDoor = 11
	solidLean = 28
)

// hang has the door of the room k drawn hanging the other way, shut or open, in place: its
// body's, near and far off, and its inside's
func (s *stock) hang(k int) {
	room := &s.rooms[k]
	room.shut = !room.shut
	tall := room.leaf[3]
	body, in := tall+openStep, tall
	if room.shut {
		body, in = tall, -tall
	}
	room.inner[innerDoor] = in
	s.kept.Patch(room.parts.First*solidFloats+solidDoor, []float32{body})
	s.kept.Patch(room.far*solidFloats+solidDoor, []float32{body})
	s.inside.Patch(room.at*innerFloats+innerDoor, []float32{in})
}

// a door hanging open is given the shaders with its height, openStep over it (solid.wgsl); the
// lamp of a body's room with whether it is dressed in stone, lampStep a share of lampShares
const (
	openStep   = 4096
	lampStep   = 2
	lampShares = 64
)

// stoodOf is the room r of a model's plan standing on the board, its model's foot at foot, the
// building of the kind kind standing in the sector its at-th there, its inside the in-th there
func stoodOf(r planRoom, foot float32, sector int, kind string, at, in int) stoodRoom {
	s := r.span
	by := min(s.Max[0]-s.Min[0], s.Max[1]-s.Min[1], s.Max[2]-s.Min[2]) / 50
	floor, ceiling := foot+s.Min[2], foot+s.Max[2]
	var inner [innerFloats]float32
	copy(inner[:], []float32{
		(r.lo.X + r.hi.X) / 2, (r.lo.Y + r.hi.Y) / 2, floor, ceiling,
		(r.hi.X - r.lo.X) / 2, (r.hi.Y - r.lo.Y) / 2, 1, 0,
	})
	return stoodRoom{
		sector: sector,
		cell:   r.cells[0],
		at:     at,
		from:   [4]float32{s.Min[0], s.Min[1], s.Min[2], 0},
		to:     [4]float32{s.Max[0], s.Max[1], s.Max[2], by},
		inner:  inner,
		in:     in,
		kind:   kind,
	}
}

// leaf is the leaf of the door of h of a building of spec as its shader takes it, shut: the
// jamb it hangs on, its floor and its height, the way it runs shut, its width, how far open it
// has swung, a storey, how strongly its room's lamp burns, told as it is laid, and whether it
// swings into its room
func (h house) leaf(spec Spec) [leafFloats]float32 {
	door := h.opening(spec)
	hung := spec.hinged(h.doorAt, h.out, h.floor, 2*door[2], door[3])
	var inward float32
	if spec.Inward {
		inward = 1
	}
	return [leafFloats]float32{
		hung.Jamb.X, hung.Jamb.Y, hung.Floor, hung.Tall,
		hung.Run.X, hung.Run.Y, hung.Wide, 0,
		spec.Storey, 0, inward, 0,
	}
}

// lay appends to dst the parts of the building b of spec standing on the ground at, as solidsOf
// stands them, its body's door shut or open; whole, with its fine parts
func lay(dst []float32, spec Spec, b standing, at func(geom.Vec) float32, seed float32,
	whole bool, h *house, blind uint8, shut bool) []float32 {
	for k, s := range solidsOf(spec, b, at, h) {
		part := spec.Parts[k]
		if part.Fine && !whole {
			continue
		}
		// near a model is drawn itself, its footing alone a part
		if spec.meshed() && whole && !part.footing {
			continue
		}
		if part.footing && s.eaves-s.foot < footingLeast*spec.Storey {
			continue
		}
		bay := spec.Bay
		if part.Blind {
			bay = 0
		} else if k == 0 {
			bay = bayOf(bay, blind)
		}
		walls := part.Walls
		if i := spec.washAt(b); i >= 0 && spec.meshed() && !part.footing {
			walls = spec.washed[i]
		}
		wr, wg, wb := straight(walls, spec.washOf(b))
		tr, tg, tb := straight(part.Tiles, spec.Tiles)
		var door [4]float32
		if h != nil && k == 0 {
			door = h.opening(spec)
			if !shut {
				door[3] += openStep
			}
		}
		var dressed float32
		if spec.Stone != (color.RGBA{}) && (part.footing || !spec.meshed()) {
			dressed = 1
		}
		if h != nil && k == 0 {
			dressed += lampStep * float32(int(min(max(h.lamp, 0), 1)*lampShares+0.5))
		}
		sr, sg, sb := straight(spec.Stone, spec.Stone)
		dst = append(dst,
			s.mid.X, s.mid.Y, s.foot, s.eaves,
			s.half.X, s.half.Y, b.dir.X, b.dir.Y,
			s.rise, s.ridge, spec.Storey, bay,
			wr, wg, wb, seed,
			tr, tg, tb, s.ground,
			door[0], door[1], door[2], door[3],
			sr, sg, sb, dressed,
			0, 0, 0, 0)
	}
	return dst
}

// how much darker than their stone the rails of a model's steps are
const railShade = 0.3

// layStairs appends to dst the steps f before the door of a building of spec, of its footing's
// stone, and their rails
func layStairs(dst []float32, spec Spec, f flight) []float32 {
	stone := spec.Parts[len(spec.Parts)-1].Walls
	for i, all := range [2][]solid{f.steps, f.rails} {
		c := stone
		if i > 0 {
			c = tinted(stone, railShade, railShade, railShade)
		}
		r, g, b := straight(c, c)
		for _, s := range all {
			dst = append(dst,
				s.mid.X, s.mid.Y, s.foot, s.eaves,
				s.half.X, s.half.Y, s.dir.X, s.dir.Y,
				0, 0, spec.Storey, 0,
				r, g, b, 0,
				r, g, b, s.ground,
				0, 0, 0, 0,
				r, g, b, 0,
				s.lean, s.taper, 0, 0)
		}
	}
	return dst
}

// solid is a part of a building as it stands: its middle, half its length and width, its foot,
// its eaves, its roof's rise and half its ridge, and the ground its storeys are counted from
type solid struct {
	mid, half                        geom.Vec
	foot, eaves, rise, ridge, ground float32
	// of a stair's: the way its length runs, how much higher it stands a unit along it, and how
	// much wider its far end is than its middle, a share
	dir         geom.Vec
	lean, taper float32
}

// how far the ground must fall away under a model for a footing to stand under it, in storeys
const footingLeast = 0.02

// how far past its edges a model's footing stands on the level ground the map maker laid under
// it, world units: proud of the ground's edge there, down to the ground past it
const footingOut = 0.05

// solidsOf are the parts of the building b of spec standing on the ground at, one a part: their
// foot at the lowest of the ground under its body's corners, its storeys counted from the
// highest, or from the floor of its room where it has one (h); a part standing wholly over its
// body stands on the body's roof, where its walls would stand in the room. A model's boxes
// stand from the highest ground, its footing under them from the lowest under its own corners
func solidsOf(spec Spec, b standing, at func(geom.Vec) float32, h *house) []solid {
	side := geom.NewVec(-b.dir.Y, b.dir.X)
	foot, ground := at(b.mid), at(b.mid)
	for _, sx := range [2]float32{-1, 1} {
		for _, sy := range [2]float32{-1, 1} {
			g := at(off(b.mid, b.dir, side, sx*b.size.X/2, sy*b.size.Y/2))
			foot, ground = min(foot, g), max(ground, g)
		}
	}
	if h != nil {
		foot, ground = min(foot, h.floor), h.floor
	}
	low := foot
	if b.based {
		ground = b.base
	}
	if spec.meshed() {
		foot = ground
	}
	out := make([]solid, 0, len(spec.Parts))
	for k, part := range spec.Parts {
		size := part.Size
		if size.X <= 0 || size.Y <= 0 {
			size = b.size
		}
		walls := part.Height
		if walls <= 0 {
			walls = b.walls + part.Above
		}
		s := solid{
			mid:    off(b.mid, b.dir, side, part.Off.X*b.size.X/2, part.Off.Y*b.size.Y/2),
			half:   geom.NewVec(size.X/2, size.Y/2),
			foot:   foot,
			eaves:  ground + walls,
			rise:   part.Pitch * size.Y / 2,
			ground: ground,
		}
		if part.footing {
			s.foot, s.eaves = low, ground
			// round a model the map maker laid level ground under, proud of the ground's edge
			// there, down to the ground as it lies past its edges, along them too
			out, ats := float32(0), [3]float32{-1, 1, 0}
			if b.based {
				out = footingOut
				s.half = s.half.Add(geom.NewVec(out, out))
			}
			for _, sx := range ats {
				for _, sy := range ats {
					if (sx == 0 || sy == 0) && !b.based || sx == 0 && sy == 0 {
						continue
					}
					s.foot = min(s.foot, at(off(s.mid, b.dir, side, sx*s.half.X,
						sy*s.half.Y)))
				}
			}
		}
		switch part.Roof {
		case Flat:
			s.rise = 0
		case Gable:
			s.ridge = size.X / 2
		case Hip:
			s.ridge = max(size.X-size.Y, 0) / 2
		}
		if k > 0 && !part.footing {
			body := out[0]
			q := s.mid.Sub(body.mid)
			along, across := q.X*b.dir.X+q.Y*b.dir.Y, q.X*side.X+q.Y*side.Y
			if f32.Abs(along)+s.half.X <= body.half.X+1e-3 &&
				f32.Abs(across)+s.half.Y <= body.half.Y+1e-3 && s.eaves > body.eaves {
				s.foot = body.eaves
			}
		}
		out = append(out, s)
	}
	return out
}

// inside is the instance of the inside of the room h of the building b of spec, seed apart from
// the others: its floor and ceiling, its body's rectangle, its door and windows, the floor's
// colour and the walls' outside
func inside(spec Spec, b standing, h house, seed float32, blind uint8,
	shut bool) [innerFloats]float32 {
	body := spec.Parts[0]
	walls := body.Height
	if walls <= 0 {
		walls = b.walls + body.Above
	}
	door := h.opening(spec)
	if shut {
		door[3] = -door[3]
	}
	fr, fg, fb := straight(spec.Floor, woodFloor)
	wr, wg, wb := straight(body.Walls, spec.washOf(b))
	bay := bayOf(spec.Bay, blind)
	if body.Blind {
		bay = 0
	}
	return [innerFloats]float32{
		b.mid.X, b.mid.Y, h.floor, h.floor + spec.Storey,
		b.size.X / 2, b.size.Y / 2, b.dir.X, b.dir.Y,
		door[0], door[1], door[2], door[3],
		spec.Storey, bay, walls, 0,
		fr, fg, fb, spec.wall(),
		wr, wg, wb, seed,
	}
}

// the floor of a room whose kind says none: boards
var woodFloor = color.RGBA{R: 140, G: 104, B: 72, A: 255}

// off is the point along units along and across units across off mid
func off(mid, along, across geom.Vec, a, c float32) geom.Vec {
	return geom.NewVec(mid.X+along.X*a+across.X*c, mid.Y+along.Y*a+across.Y*c)
}

// straight is c's colour, or other's where c is none, as a shader takes it
func straight(c, other color.RGBA) (r, g, b float32) {
	if c == (color.RGBA{}) {
		c = other
	}
	return float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255
}

// Compose gathers the sectors cam sees at the strategic scale or coarser with their parts,
// drawn with the ground: their bodies alone, their windows painted flat.
func (r *solids) Compose(f *render.Frame, cam camera.Camera) {
	r.sectors = r.sectors[:0]
	st := r.shown
	if st == nil || len(st.coarse) == 0 {
		return
	}
	view := r.p.worldPlugin.Read(0).ViewFor(cam)
	if view == nil || view.Grid() == nil {
		return
	}
	r.p.shown.Seen(view, func(at world.Showing) {
		i := at.Sector
		if parts := st.coarse[i]; at.Form == bodyForm && parts.Count > 0 {
			r.sectors = append(r.sectors, seen{box: at.Box, low: st.spans[i][0],
				top: st.spans[i][1], parts: parts, far: true, form: bodyForm, sector: i})
		}
	})
	if len(r.sectors) > 0 {
		f.DrawOpaque()
	}
}

// Draw draws the parts gathered into the target through cam under the frame's uniforms u: of a
// picture drawn in layers, the sectors in the layer's window and not wholly in the next one's.
func (r *solids) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	if t.Screen == nil || t.Depth == nil || len(r.sectors) == 0 {
		return
	}
	tr, w, h, ok := transformOf(cam)
	if !ok {
		return
	}
	r.ranges = shownOf(r.ranges[:0], r.sectors, cam, &tr, w, h, false, bodyForm)
	if len(r.ranges) == 0 {
		return
	}
	r.d.begin(u)
	r.p.scene(&r.d, cam, &tr, r.hazed)
	r.d.set("SolidFar", 1)
	r.d.set("SolidPainted", 1)
	r.d.opts.Depth, r.d.opts.WriteDepth = t.Depth, true
	r.d.opts.Kept, r.d.opts.Vertices, r.d.opts.Spans = r.shown.kept, farVertices, r.ranges
	t.Screen.DrawMesh(nil, solidShader, &r.d.opts)
	r.roofs = r.shown.roofed(r.roofs[:0], r.sectors, cam, &tr, w, h)
	r.shown.drawRoofs(t, &r.d, r.roofs)
}

// roofed appends to dst the roofs of the sectors tr shows, as shownOf their parts
func (s *stock) roofed(dst []render.InstanceRange, sectors []seen, cam camera.Camera,
	tr *camera.Transform, w, h float32) []render.InstanceRange {
	if s.roofs == nil {
		return dst
	}
	hole, holed := camera.Inner(cam)
	for _, at := range sectors {
		roofs := s.roofAt[at.sector]
		if roofs.Count == 0 || at.box.BottomRight != at.box.TopLeft &&
			!tr.Shows(at.box, overhang, at.low, at.top, w, h, hole, holed) {
			continue
		}
		dst = render.JoinSpan(dst, roofs)
	}
	return dst
}

// plainly appends to dst the walls the bays of models stand in, painted, of the sectors tr shows
// whose buildings are plain: there no bay is drawn
func (s *stock) plainly(dst []render.InstanceRange, sectors []seen, cam camera.Camera,
	tr *camera.Transform, w, h float32) []render.InstanceRange {
	hole, holed := camera.Inner(cam)
	for _, at := range sectors {
		walls := s.bayed[at.sector]
		if at.form != plainForm || walls.Count == 0 || at.box.BottomRight != at.box.TopLeft &&
			!tr.Shows(at.box, overhang, at.low, at.top, w, h, hole, holed) {
			continue
		}
		dst = render.JoinSpan(dst, walls)
	}
	return dst
}

// drawRoofs draws the roofs spans of the buildings assembled under the uniforms d has set
func (s *stock) drawRoofs(t render.Target, d *drawer, spans []render.InstanceRange) {
	if len(spans) == 0 {
		return
	}
	d.opts.Kept, d.opts.Instances = s.roofs, nil
	d.opts.Vertices, d.opts.Spans = roofVertices, spans
	t.Screen.DrawMesh(nil, roofShader, &d.opts)
}

// transformOf is how cam lays the world on its viewport w by h
func transformOf(cam camera.Camera) (tr camera.Transform, w, h float32, ok bool) {
	rays, ok := cam.(camera.Rays)
	if !ok {
		return tr, 0, 0, false
	}
	field, ok := rays.Rays()
	if !ok {
		return tr, 0, 0, false
	}
	w, h = cam.Viewport()
	tr, ok = camera.SceneTransform(field, w, h)
	return tr, w, h, ok
}

// shownOf appends to dst the parts of the sectors tr shows of a picture drawn in layers, or the
// insides of their rooms: in the layer's window and not wholly in the next one's
func shownOf(dst []render.InstanceRange, sectors []seen, cam camera.Camera,
	tr *camera.Transform, w, h float32, insides bool, form uint8) []render.InstanceRange {
	hole, holed := camera.Inner(cam)
	for _, s := range sectors {
		if form != 0 && s.form != form {
			continue
		}
		if s.box.BottomRight != s.box.TopLeft &&
			!tr.Shows(s.box, overhang, s.low, s.top, w, h, hole, holed) {
			continue
		}
		if !insides {
			if s.parts.Count > 0 {
				dst = render.JoinSpan(dst, s.parts)
			}
		} else if s.inner.Count > 0 {
			dst = render.JoinSpan(dst, s.inner)
		}
	}
	return dst
}

// scene sets the uniforms every program of the plugin draws through cam by: its transform tr,
// the air and the sight, the panes and the rooms' light; nothing gives way
func (p *Plugin) scene(d *drawer, cam camera.Camera, tr *camera.Transform, hazed bool) {
	d.opts.Images[0] = p.wallGrain()
	d.set("SolidViewProj", tr.M[:]...)
	d.set("SolidEye", tr.Eye[:]...)
	d.set("SolidBend", tr.Bend)
	var seeing, up float32
	var way [3]float32
	if p.sky != nil {
		seeing, up, way = p.sky.Air().Seen(cam, hazed)
	}
	d.set("SolidHaze", seeing, up, 0, 0)
	d.set("SolidHazeWay", way[:]...)
	var fog [4]float32
	if view := p.worldPlugin.Read(0).ViewFor(cam); view != nil {
		fog = view.Fogging()
	}
	d.set("SolidSight", fog[:]...)
	d.set("SolidPane", paneWide, paneFrom, paneTo, litShare)
	d.set("SolidIndoor", indoorSky, indoorBounce, 0, 0)
	d.set("SolidLamp", roomLamp[:]...)
	d.set("SolidOpen", 0, openWalls, 0, 0)
	bays := 1
	if p.solids.shown != nil {
		bays = p.solids.shown.bays
	}
	d.set("SolidBays", float32(bays))
	d.set("SolidUncovering", 0)
	d.set("SolidUncoveredIn", 0, 0, 0, 0)
	d.opts.ReadDepth = nil
}

// drawer is a Direct's options and uniforms, each boxed once
type drawer struct {
	opts  render.DrawMeshOptions
	own   map[string][]float32
	boxed map[string]any
}

// begin readies d for a draw under the frame's uniforms u
func (d *drawer) begin(u render.Uniforms) {
	if d.own == nil {
		d.own, d.boxed, d.opts.Uniforms = map[string][]float32{}, map[string]any{},
			map[string]any{}
	}
	u.Into(d.opts.Uniforms)
}

func (d *drawer) set(name string, v ...float32) {
	u, ok := d.own[name]
	if !ok || len(u) != len(v) {
		u = make([]float32, len(v))
		d.own[name] = u
		d.boxed[name] = u
	}
	copy(u, v)
	d.opts.Uniforms[name] = d.boxed[name]
}

// the forms a building is drawn in by its sector's level: whole, among the figures; plain, the
// same solid with its door and its room's windows painted, no room behind them; and its body
// alone under a level lid, with the ground
const (
	wholeForm = 1 + iota
	plainForm
	bodyForm
)
