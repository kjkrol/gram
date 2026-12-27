package buildings

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/ceremony"
	"github.com/kjkrol/ceremony/comp"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/gram/entity/kind"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/light"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// Roof is the shape of the roof over a part's walls.
type Roof uint8

const (
	// Flat is a level roof.
	Flat Roof = iota
	// Gable is two slopes meeting at a ridge along the part, a wall's gable at each end.
	Gable
	// Hip is four slopes, the ridge shorter than the part by its width.
	Hip
	// Pyramid is four slopes meeting at a point.
	Pyramid
)

// Part is a solid of a building: walls on a rectangle and a roof over them. Zero, it is the
// building's own: its rectangle, its walls as high as its storeys, a flat roof.
type Part struct {
	Roof Roof
	// Pitch is how high the roof rises, a share of half the part's width.
	Pitch float32
	// Size is the part's length and width, world units; zero, the building's own.
	Size geom.Vec
	// Off is where the part's middle lies off the building's, along it and across, shares of
	// half its length and half its width.
	Off geom.Vec
	// Height is how high the part's walls stand, world units; zero, the building's storeys and
	// Above over them.
	Height float32
	Above  float32
	// Walls and Tiles colour the part; zero, the Spec's.
	Walls color.RGBA
	Tiles color.RGBA
	// Blind leaves the part's walls without windows.
	Blind bool
	// Fine has the part drawn at the close and standard scales alone.
	Fine bool
	// the footing under a model: from the lowest ground under it up to its floor
	footing bool
}

// Spec is a kind of building: its parts, the first its body, and what a building of it is where
// the map says nothing.
type Spec struct {
	// Storey is how high a storey is, world units.
	Storey float32
	// Floors and Size are a building's storeys and its length and width, world units, where its
	// line of the map gives none.
	Floors int
	Size   geom.Vec
	Walls  color.RGBA
	Tiles  color.RGBA
	// Bay is how wide a window's bay is along a wall, world units; zero, no windows. A wall
	// another building stands against takes none.
	Bay   float32
	Parts []Part
	// Roles are the roles a building of the kind plays beside BuildingRole.
	Roles []string
	// Door is how wide and tall a building's door is where its line of the map gives it one;
	// zero, none does, and a model's is its file's (Mesh).
	Door cell.Gap
	// Reach is how far before its door a house is joined to what lies there (world.Socket);
	// zero, to the middle of the cell the door opens onto.
	Reach float32
	// Step is how far over or under its floor the ground before a house's door may lie without
	// barring it, world units; zero, any.
	Step float32
	// Shut has a house's door hang shut till something opens it (Leaf); Swing is how long it
	// takes to swing open or shut, half a second where zero.
	Shut  bool
	Swing time.Duration
	// Inward has a house's door swing into its room, off the inner face of its wall; out
	// before its wall where not.
	Inward bool
	// Doorway is what the entity of a house's door carries besides: the roles it plays, told
	// of its socket (world.Joined, world.Barred), a collider for whoever comes up to it.
	Doorway kind.Spec
	// Wall is how thick the walls of a house with a room are, world units; zero, a twelfth of a
	// storey.
	Wall float32
	// Floor colours its room's floor; zero, boards.
	Floor color.RGBA
	// Washes are the colours the kind's buildings are washed in, each for its share of them,
	// picked by where a building stands; none, Walls. A model takes its wash where its
	// materials are marked (model.Mesh.Marked).
	Washes []Wash
	// Stone dresses the kind's plinths under their storeys, their corners and the frames of
	// their doors and windows, or a model's footing and its steps; zero, none is, a model's
	// footing in its own colour darkened.
	Stone color.RGBA
	// Mesh stands a building of the kind as that model (model.Read) in place of Parts, as large
	// as it was made, its front the way its line turns it, on the highest ground under it over a
	// footing, or on its own walls where it was made with them carried on under its foot: whole
	// near, in its coarser mesh at L3, its boxes far off. Its door, its rooms,
	// their storeys and their stairs are its file's (model.Plan), its rooms standing on the
	// board's cells where each lies on whole ones.
	Mesh model.Mesh
	// Landmark has a building of the kind stand as its model far off too, in its coarser mesh
	// where it has one, in place of its boxes: a cathedral known by its shape from afar.
	Landmark bool
	// Stairs is how high the steps before a model's door, of its footing's stone, may climb from
	// the ground to the landing before its threshold, world units; zero, none are laid.
	Stairs float32
	// Clip is the clip of its Mesh's file the model goes round in; none, it stands still.
	Clip string
	// Clear is how high over its foot a model stops being in the way, world units: what of it
	// lies higher, a mill's sails, is out of its outline; zero, all of it is in.
	Clear float32
	// Kit has a building of the kind assembled along its outline, whatever corners that has, in
	// place of Parts: its walls bay after bay, its roof worked out over the outline.
	Kit Kit
	// the colour a model washed in each of its Washes is far off
	washed []color.RGBA
	// a model's door, as its plan tells it
	hung modelDoor
	// a model's plan and the boxes round its panes, as its file tells them
	plan  model.Plan
	panes []model.Span
	// why the rooms of its ground floor hang on no lattice as entities keep them (fitsHung)
	unhung error
}

// Kit is what a building is assembled of along its outline, wall after wall: the bays of a
// storey's wall, each a model as wide as Bay and as high as the kind's Storey, and the roof over
// the outline. A bay's model lies along its x about its middle, its foot on the storey's floor,
// the outside of the wall the way its y falls.
type Kit struct {
	// Bay is how wide a bay is as modelled, world units: a wall takes as many as lie nearest
	// its length, each stretched to fill it. Zero, the kind is not assembled.
	Bay float32
	// Wall is the bay of a storey over the ground's, Ground the ground storey's and Door the
	// one a door is in; a zero Ground is Wall, a zero Door Ground. With none the walls are
	// painted with their windows, as they are plainly and far off.
	Wall, Ground, Door model.Mesh
	// Roof is the roof over the outline, Flat or Hip: a Hip's slopes rise Pitch a unit in from
	// the eaves, as far in as the outline lets them, level over the rest. Parapet is how high
	// the walls stand over a Flat one.
	Roof    Roof
	Pitch   float32
	Parapet float32
}

// kitted reports whether a building of the kind is assembled of its Kit
func (s Spec) kitted() bool { return s.Kit.Bay > 0 }

// a model's door in the model's own frame: the middle of its threshold on the wall's outer
// face with the way out, the jamb its leaf hangs on with the way the leaf runs shut, its floor
// over the model's foot, and how wide and tall it is; leaf, it has one
type modelDoor struct {
	at, out   [2]float32
	jamb, run [2]float32
	floor     float32
	wide      float32
	tall      float32
	leaf      bool
	// which of the plan's doors it is, and the number of the plan's room it opens from, from 1;
	// 0 of none
	index int
	room  int
}

// doorOf is the door of a model of that plan: the one of its doors its leaf hangs by, opening
// across its thinner side away from the model's middle
func doorOf(plan model.Plan) modelDoor {
	index := plan.Entrance()
	if index < 0 {
		return modelDoor{}
	}
	door := plan.Doors[index]
	// k the axis the door opens along, j the one its leaf runs along
	k, j := 0, 1
	if door.Max[0]-door.Min[0] > door.Max[1]-door.Min[1] {
		k, j = 1, 0
	}
	mid := [2]float32{(door.Min[0] + door.Max[0]) / 2, (door.Min[1] + door.Max[1]) / 2}
	d := modelDoor{
		floor: door.Min[2],
		wide:  door.Max[j] - door.Min[j],
		tall:  door.Max[2] - door.Min[2],
		leaf:  true,
		index: index,
	}
	d.out[k], d.at[k], d.at[j] = 1, door.Max[k], mid[j]
	if mid[k] < 0 {
		d.out[k], d.at[k] = -1, door.Min[k]
	}
	d.jamb = [2]float32{plan.Hinge[0], plan.Hinge[1]}
	d.run[j] = 1
	if mid[j] < plan.Hinge[j] {
		d.run[j] = -1
	}
	// the room just inside its threshold
	var in [3]float32
	in[k], in[j], in[2] = door.Min[k]-1e-3, mid[j], door.Min[2]+d.tall/2
	if d.out[k] < 0 {
		in[k] = door.Max[k] + 1e-3
	}
	for i, r := range plan.Rooms {
		if r.Holds(in, min(r.Max[0]-r.Min[0], r.Max[1]-r.Min[1], r.Max[2]-r.Min[2])/50) {
			d.room = i + 1
			break
		}
	}
	return d
}

// storeyed says why the plan of a model of the kind may not stand its rooms on the board: on
// more storeys than a cell has, or more rooms than its instance tells the lamps of (lampsOf)
func (s Spec) storeyed() error {
	if !s.planned() {
		return nil
	}
	if _, n := storeysOf(s.plan.Rooms); n > cell.Storeys {
		return fmt.Errorf("its plan's rooms stand on %d storeys, a cell's %d at the most", n,
			cell.Storeys)
	}
	if n := len(s.plan.Rooms); n > lampRooms {
		return fmt.Errorf("its plan has %d rooms, %d at the most", n, lampRooms)
	}
	return nil
}

// footprint is the outline a building of the kind standing as a model takes of the ground
func (s Spec) footprint() [][2]float32 {
	if s.Clear > 0 {
		if under := s.Mesh.FootprintUnder(s.Clear); len(under) >= 3 {
			return under
		}
	}
	return s.Mesh.Footprint()
}

// walled is the ring of the walls of a model standing its rooms: the box round its ground
// floor's rooms grown by the wall its door is in. What else of it stands beside them, a porch on
// posts or eaves, is in no outline of the ground; nil of a model of no rooms.
func (s Spec) walled() [][2]float32 {
	d := s.hung
	if !s.planned() || d.room == 0 {
		return nil
	}
	storeys, _ := storeysOf(s.plan.Rooms)
	lo := [2]float32{f32.Inf(1), f32.Inf(1)}
	hi := [2]float32{f32.Inf(-1), f32.Inf(-1)}
	for i, r := range s.plan.Rooms {
		if storeys[i] == 0 {
			lo = [2]float32{min(lo[0], r.Min[0]), min(lo[1], r.Min[1])}
			hi = [2]float32{max(hi[0], r.Max[0]), max(hi[1], r.Max[1])}
		}
	}
	k := 0
	if d.out[1] != 0 {
		k = 1
	}
	in := s.plan.Rooms[d.room-1]
	thick := max(d.at[k]-in.Max[k], 0)
	if d.out[k] < 0 {
		thick = max(in.Min[k]-d.at[k], 0)
	}
	lo = [2]float32{lo[0] - thick, lo[1] - thick}
	hi = [2]float32{hi[0] + thick, hi[1] + thick}
	return [][2]float32{{lo[0], lo[1]}, {hi[0], lo[1]}, {hi[0], hi[1]}, {lo[0], hi[1]}}
}

// ground is the outline a building of the kind takes of the ground for the others: a model's
// standing its rooms its walls', else its footprint
func (s Spec) ground() [][2]float32 {
	if w := s.walled(); w != nil {
		return w
	}
	return s.footprint()
}

// meshed reports whether a building of the kind stands as a model
func (s Spec) meshed() bool { return s.Mesh.Triangles() > 0 }

// modelled is spec as its Mesh says: its size the box round the model's outline about its
// middle, one storey as tall as the model, its parts the model's boxes in its mean colour
func modelled(name string, spec Spec) Spec {
	if spec.Door.Width > 0 {
		panic(fmt.Sprintf("buildings: %q stands as a model, whose door is its file's: no Door",
			name))
	}
	spec.plan, spec.panes = spec.Mesh.Plan(), spec.Mesh.Panes()
	spec.hung = doorOf(spec.plan)
	_, tall := spec.Mesh.Size()
	var hx, hy float32
	for _, c := range spec.Mesh.Footprint() {
		hx, hy = max(hx, f32.Abs(c[0])), max(hy, f32.Abs(c[1]))
	}
	if tall <= 0 || hx <= 0 || hy <= 0 {
		panic(fmt.Sprintf("buildings: the model of %q has no triangle over its foot", name))
	}
	spec.Size, spec.Storey, spec.Floors, spec.Bay = geom.NewVec(2*hx, 2*hy), tall, 1, 0
	mean := spec.Mesh.Mean()
	mean.A = 255
	spec.washed = make([]color.RGBA, len(spec.Washes))
	for i, w := range spec.Washes {
		spec.washed[i] = spec.Mesh.MeanIn(w.Colour)
		spec.washed[i].A = 255
	}
	spec.Parts = spec.Parts[:0:0]
	for _, box := range spec.Mesh.Boxes().Parts {
		spec.Parts = append(spec.Parts, Part{
			Size:   geom.NewVec(box.Wide, box.Tip),
			Off:    geom.NewVec(box.From[0]/hx, box.From[1]/hy),
			Height: box.To[2],
			Walls:  mean,
			Tiles:  mean,
			Blind:  true,
		})
	}
	if !spec.sunk() {
		spec.Parts = append(spec.Parts, footingOf(spec, hx, hy, mean))
	}
	return spec
}

// sunk reports whether the kind's model was made with its walls carried on under its foot: it
// stands on those where the ground falls away, no footing laid under it
func (s Spec) sunk() bool {
	_, tall := s.Mesh.Size()
	corners := s.Mesh.Corners()
	for i := 2; i < len(corners); i += 3 {
		if corners[i] < -footingLeast*tall {
			return true
		}
	}
	return false
}

// how high over a model's foot its walls are read for its footing, a share of its height: its
// eaves overhang them higher up
const footingUnder = 0.125

// footingOf is the part a model of spec, its box hx and hy either side of its middle, stands on
// where the ground falls away under it: the box round its walls' foot, in the kind's Stone or
// its own mean colour darkened
func footingOf(spec Spec, hx, hy float32, mean color.RGBA) Part {
	_, tall := spec.Mesh.Size()
	ring := spec.Mesh.FootprintUnder(footingUnder * tall)
	if len(ring) < 3 {
		ring = spec.Mesh.Footprint()
	}
	lo, hi := ring[0], ring[0]
	for _, c := range ring {
		lo = [2]float32{min(lo[0], c[0]), min(lo[1], c[1])}
		hi = [2]float32{max(hi[0], c[0]), max(hi[1], c[1])}
	}
	stone := spec.Stone
	if stone == (color.RGBA{}) {
		stone = tinted(mean, 0.55, 0.55, 0.55)
	}
	return Part{
		Size:    geom.NewVec(hi[0]-lo[0], hi[1]-lo[1]),
		Off:     geom.NewVec((lo[0]+hi[0])/2/hx, (lo[1]+hi[1])/2/hy),
		Walls:   stone,
		Tiles:   stone,
		Blind:   true,
		footing: true,
	}
}

// Row is a building of a level's file: where its middle stands and its length and width, world
// units, how it is turned, degrees from the east towards the south, and its storeys.
type Row struct {
	Mid    [2]float32 `yaml:"mid"`
	Size   [2]float32 `yaml:"size"`
	Turn   float32    `yaml:"turn"`
	Floors int        `yaml:"floors"`
	// Door is where on its wall the building's door opens, world units: it stands square on whole
	// cells, a room over them, entered there; zero, it has none.
	Door [2]float32 `yaml:"door"`
	// Footprints, on a board of a map's own cells, stands every building of the map tagged
	// building=<it> as the row's kind, each as the map tells it; the row tells nothing else.
	Footprints string `yaml:"footprints"`
	// Ring is the outline a building of a kind with a Kit is assembled along, corner after
	// corner, world units, Mid, Size and Turn the box round it; none, its rectangle. Doors are
	// the places on it a door's bay stands at.
	Ring  [][2]float32 `yaml:"ring"`
	Doors [][2]float32 `yaml:"doors"`
}

// same reports whether r and o are one line
func (r Row) same(o Row) bool {
	return r.Mid == o.Mid && r.Size == o.Size && r.Turn == o.Turn && r.Floors == o.Floors &&
		r.Door == o.Door && r.Footprints == o.Footprints && slices.Equal(r.Ring, o.Ring) &&
		slices.Equal(r.Doors, o.Doors)
}

// Types is the register of the kinds of buildings, defined on the Stage's kinds.
type Types struct {
	p     *Plugin
	specs map[string]Spec
	// the kinds in the order defined, a kind's place its number (Stood.Kind)
	names   []string
	numbers map[string]uint8
	// whether a kind has a room
	rooms bool
}

// Define registers the kind of building named name, as spec says: a part of its settlement
// standing for good, drawn by the plugin, playing BuildingRole and spec's Roles.
func (t *Types) Define(name string, spec Spec) {
	if spec.meshed() {
		spec = modelled(name, spec)
		if err := spec.storeyed(); err != nil {
			panic(fmt.Sprintf("buildings: the model of %q: %v", name, err))
		}
	}
	if spec.Storey <= 0 {
		panic(fmt.Sprintf("buildings: %q needs a Storey", name))
	}
	if spec.kitted() && (spec.meshed() || spec.Door.Width > 0) {
		panic(fmt.Sprintf("buildings: %q is assembled of a Kit: no Mesh and no Door", name))
	}
	if _, ok := t.specs[name]; ok {
		panic(fmt.Sprintf("buildings: %q is defined twice", name))
	}
	if len(t.names) > math.MaxUint8 {
		panic(fmt.Sprintf("buildings: %q is past the %d kinds a Stood tells apart", name,
			math.MaxUint8+1))
	}
	if len(spec.Parts) == 0 {
		spec.Parts = []Part{{}}
	}
	w := t.p.worldPlugin
	roles := w.Roles()
	plays := []*ceremony.Part{roles.Named(BuildingRole)}
	for _, r := range spec.Roles {
		plays = append(plays, roles.Named(r))
	}
	own := []comp.Comp{
		// a part: SpawnPart lays its box off the middle of its settlement's sector
		comp.Load(func(r Row) world.Position {
			b := spec.of(r)
			hx, hy := b.reach()
			return world.Position{AABB: plane.NewAABB(geom.NewVec(-hx, -hy), 2*hx, 2*hy)}
		}),
		comp.Load(func(r Row) world.Velocity { return world.Velocity{Dir: spec.of(r).dir} }),
		comp.Load(func(r Row) world.Z { return world.Z{Height: spec.of(r).shade(spec)} }),
		comp.Load(func(r Row) world.Stand {
			b := spec.of(r)
			return world.Stand{Length: b.size.X, Width: b.size.Y}
		}),
		comp.Const(world.Unseen{}),
		ceremony.Plays(plays...),
	}
	if spec.meshed() && t.p.collides {
		outline := collision.OutlineOf(spec.footprint())
		own = append(own, comp.Load(func(r Row) collision.Outline {
			// a model standing its rooms on the board is walled by their floors, entered
			if _, ok := t.p.laidOut(spec, r); ok {
				return collision.Outline{}
			}
			return outline
		}))
	}
	if l := t.p.light; spec.meshed() && l != nil {
		l.Shapes().Define(name, spec.Mesh.Corners())
		own = append(own,
			comp.Const(light.Shadow{Cast: light.Baked, Shape: l.Shapes().Named(name)}))
	}
	kind.Define[Row](w.Kinds(), name, w.Roster().Spec(board.StandingTemplate, own...))
	if spec.Door.Width > 0 || spec.planned() {
		t.roomsOf(name, spec)
		t.rooms = true
	}
	if spec.hung.leaf {
		t.hungOf(name, spec)
	}
	if spec.planned() {
		if rooms, ok := hungOf(spec, spec.of(Row{}), flight{}); ok {
			spec.unhung = fitsHung(rooms)
		}
	}
	if t.specs == nil {
		t.specs, t.numbers = map[string]Spec{}, map[string]uint8{}
	}
	t.specs[name] = spec
	t.numbers[name] = uint8(len(t.names))
	t.names = append(t.names, name)
}

// renumbered is the number of the kind the names a game saved numbered kind, as the kinds are
// numbered now; a name no kind is defined as panics
func (t *Types) renumbered(saved []string, kind uint8) uint8 {
	if int(kind) >= len(saved) {
		return kind
	}
	n, ok := t.numbers[saved[kind]]
	if !ok {
		panic(fmt.Sprintf("buildings: the save stands a building of the kind %q, which this "+
			"build no longer defines", saved[kind]))
	}
	return n
}

// Name is the name of the kind of building a Stood numbers kind; an unknown number panics.
func (t *Types) Name(kind uint8) string {
	if int(kind) >= len(t.names) {
		panic(fmt.Sprintf("buildings: no kind of building is numbered %d", kind))
	}
	return t.names[kind]
}

// Named is the kind of building defined as name; an unknown name panics.
func (t *Types) Named(name string) Spec {
	spec, ok := t.specs[name]
	if !ok {
		panic(fmt.Sprintf("buildings: no building is defined as %q", name))
	}
	return spec
}

// a building as it stands: its middle, its length and width, the way its length runs and how
// high its walls are; a model's outline off its middle, in its own frame
type standing struct {
	mid   geom.Vec
	size  geom.Vec
	dir   geom.Vec
	walls float32
	foot  [][2]float32
	// based: its foot lies at base, the level the map maker baked under it
	based bool
	base  float32
	// where the doors of one assembled stand on its outline
	doors []geom.Vec
}

func (s Spec) of(r Row) standing {
	b := standing{
		mid:  geom.NewVec(r.Mid[0], r.Mid[1]),
		size: geom.NewVec(r.Size[0], r.Size[1]),
	}
	if b.size.X <= 0 || b.size.Y <= 0 {
		b.size = s.Size
	}
	sin, cos := f32.Sincos(r.Turn * math.Pi / 180)
	b.dir = geom.NewVec(cos, sin)
	floors := r.Floors
	if floors <= 0 {
		floors = max(s.Floors, 1)
	}
	if s.meshed() {
		b.size, floors, b.foot = s.Size, 1, s.ground()
	}
	b.walls = float32(floors) * s.Storey
	if s.kitted() {
		for _, c := range r.Ring {
			q := b.local(geom.NewVec(c[0], c[1]))
			b.foot = append(b.foot, [2]float32{q.X, q.Y})
		}
		for _, d := range r.Doors {
			b.doors = append(b.doors, geom.NewVec(d[0], d[1]))
		}
	}
	return b
}

// ring is the outline the building stands on in the world, corner after corner, the inside to
// its right as the world's y runs
func (b standing) ring() []geom.Vec {
	ring := b.outline(0).Ring
	var twice float32
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		twice += p.X*q.Y - q.X*p.Y
	}
	if twice < 0 {
		slices.Reverse(ring)
	}
	return ring
}

// placed is where the point p of the building's own frame, off its middle, lies in the world
func (b standing) placed(p [2]float32) geom.Vec { return b.mid.Add(b.turned(p)) }

// turned is the way p of the building's own frame as the building is turned
func (b standing) turned(p [2]float32) geom.Vec {
	return geom.NewVec(b.dir.X*p[0]-b.dir.Y*p[1], b.dir.Y*p[0]+b.dir.X*p[1])
}

// local is where p of the world lies in the building's own frame, off its middle
func (b standing) local(p geom.Vec) geom.Vec { return b.unturned(p.Sub(b.mid)) }

// unturned is the way v of the world in the building's own frame
func (b standing) unturned(v geom.Vec) geom.Vec {
	return geom.NewVec(b.dir.X*v.X+b.dir.Y*v.Y, b.dir.X*v.Y-b.dir.Y*v.X)
}

// Outline is the kind of the outlines buildings lie in the world by (world.Read.Outlines).
const Outline = "building"

// Door is the kind of the socket a building's door is (world.Socket): a game says what it is
// joined to, a street's outline (outline.Register.Fits); another building on its threshold bars
// it.
const Door = "door"

// Leaf is how a house's door is to hang, on the door's entity: it swings open and back
// to shut, and shut nobody passes it and no light gets in by it. A door whose socket is barred
// (world.Barred) swings shut whatever it says.
type Leaf struct{ Shut bool }

// Knob: an effect may turn it (effect.Knob).
func (Leaf) Knob() {}

var _ effect.Knob = Leaf{}

// outline is the building's walls' ring on the ground, a model's own outline
func (b standing) outline(kind outline.Kind) outline.Outline {
	hx, hy := b.size.X/2, b.size.Y/2
	corners := b.foot
	if len(corners) < 3 {
		corners = [][2]float32{{-hx, -hy}, {hx, -hy}, {hx, hy}, {-hx, hy}}
	}
	ring := make([]geom.Vec, 0, len(corners))
	for _, c := range corners {
		ring = append(ring, geom.NewVec(b.mid.X+c[0]*b.dir.X-c[1]*b.dir.Y,
			b.mid.Y+c[0]*b.dir.Y+c[1]*b.dir.X))
	}
	return outline.Outline{Ring: ring, Kind: kind}
}

// blind are the walls of b another building stands against at their middles, which take no
// windows, a bit a wall: the two along it, the one its width runs to first, then its two ends,
// the one its length runs to first (blindStep in the shaders)
func (p *Plugin) blind(b standing) uint8 {
	side := geom.NewVec(-b.dir.Y, b.dir.X)
	read := p.worldPlugin.Read(0).Outlines()
	var mask uint8
	for k, out := range [4]geom.Vec{
		scaled(side, b.size.Y/2+partyGap),
		scaled(side, -b.size.Y/2-partyGap),
		scaled(b.dir, b.size.X/2+partyGap),
		scaled(b.dir, -b.size.X/2-partyGap),
	} {
		read.At(b.mid.Add(out), 0, func(l outline.Laid) bool {
			if l.Kind == p.outlineKind {
				mask |= 1 << k
			}
			return l.Kind != p.outlineKind
		})
	}
	return mask
}

// how far out of a wall another building's wall may stand and still be built against it
const partyGap = 0.5

// bayOf is a bay as the shaders take it with the walls blind says take no windows
func bayOf(bay float32, blind uint8) float32 {
	if bay <= 0 {
		return 0
	}
	return bay + blindStep*float32(blind)
}

// what a wall's bit of the blind walls counts for in a bay the shaders take (common.wgsl)
const blindStep = 1024

// Wash is a colour a kind's buildings are washed in and the share of them washed in it.
type Wash struct {
	Colour color.RGBA
	Share  float32
}

// washOf is the colour the walls of the building b of the kind are washed in: one of its Washes
// by their shares, picked by where b stands, or its Walls, a building in three warmer than its
// kind and one in six rosier
func (s Spec) washOf(b standing) color.RGBA {
	if i := s.washAt(b); i >= 0 {
		return s.Washes[i].Colour
	}
	switch t := chance(geom.NewVec(b.mid.Y, b.mid.X)); {
	case t < 0.33:
		return tinted(s.Walls, 1, 0.95, 0.84)
	case t < 0.5:
		return tinted(s.Walls, 1, 0.9, 0.88)
	}
	return s.Walls
}

// washAt is which of the kind's Washes the building b is washed in, by their shares, picked by
// where b stands; -1 of a kind with none
func (s Spec) washAt(b standing) int {
	var all float32
	for _, w := range s.Washes {
		all += max(w.Share, 0)
	}
	if all <= 0 {
		return -1
	}
	pick := chance(b.mid) * all
	for i, w := range s.Washes {
		if pick < max(w.Share, 0) {
			return i
		}
		pick -= max(w.Share, 0)
	}
	return len(s.Washes) - 1
}

// tinted is the opaque colour c, its channels scaled by r, g and b
func tinted(c color.RGBA, r, g, b float32) color.RGBA {
	return color.RGBA{R: uint8(float32(c.R) * r), G: uint8(float32(c.G) * g),
		B: uint8(float32(c.B) * b), A: c.A}
}

// chance is a number in [0, 1) of the place p, the same each time p is asked
func chance(p geom.Vec) float32 {
	h := uint64(int64(math.Round(float64(p.X)*8)))*0x9e3779b97f4a7c15 ^
		uint64(int64(math.Round(float64(p.Y)*8)))*0xc2b2ae3d27d4eb4f
	h ^= h >> 29
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 32
	return float32(h>>40) / (1 << 24)
}

// wall is how thick the walls of a house of the kind with a room are
func (s Spec) wall() float32 {
	if s.Wall > 0 {
		return s.Wall
	}
	return s.Storey / 12
}

// reach is half the sides of the box round the building as it is turned
func (b standing) reach() (hx, hy float32) {
	ux, uy := f32.Abs(b.dir.X), f32.Abs(b.dir.Y)
	return (ux*b.size.X + uy*b.size.Y) / 2, (uy*b.size.X + ux*b.size.Y) / 2
}

// shade is how high the building's shadow is cast from: its body's walls and half its roof
func (b standing) shade(s Spec) float32 {
	body := s.Parts[0]
	return b.walls + body.Pitch*b.size.Y/4
}
