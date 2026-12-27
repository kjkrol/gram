package buildings

import (
	"fmt"
	"math"
	"time"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

var modelShader = render.NewMeshShaderWith("buildings models",
	render.Files(shaders, "shaders/common.wgsl", "shaders/model.wgsl"),
	solidUniforms).Vertexed(model.VertexWords).Instanced(5)

// a model's floats: its middle, its foot and how tall it is; the way its front looks and the row
// its door's leaf is posed in (modelLeaf); its wash and the room its door opens from; how
// strongly its rooms' lamps burn (modelLamps, lampsOf)
const (
	modelFloats = 20
	modelLeaf   = 6
	modelLamps  = 12
)

// stoodModel is a kind's model as the plugin draws it: whole, in its coarser mesh where it has
// one, and the clip it goes round in
type stoodModel struct {
	whole, coarse *world.Meshed
	clip          model.Posed
	// far: it stands as itself at the strategic scale too
	far bool
	// the box of its plan's rooms in the model's frame, an eye in which stands in the house
	from, to [4]float32
}

// among sets m the box of rooms, none leaving it with no eye in it
func (m *stoodModel) among(rooms []model.Span) {
	for i, r := range rooms {
		for k := range 3 {
			if i == 0 || r.Min[k] < m.from[k] {
				m.from[k] = r.Min[k]
			}
			if i == 0 || r.Max[k] > m.to[k] {
				m.to[k] = r.Max[k]
			}
		}
	}
}

// row is the row of the model's poses it stands in at the game's time now
func (m *stoodModel) row(now time.Duration) float32 {
	if m.clip.Lasts <= 0 {
		return 0
	}
	share := float32(now%m.clip.Lasts) / float32(m.clip.Lasts)
	return float32(m.clip.First) + float32(m.clip.Steps)*share
}

// modelStock is a kind's buildings standing as its model, kept on the GPU, each sector's
type modelStock struct {
	of   *stoodModel
	kept *render.Instances
	at   map[int]render.InstanceRange
	// bays: the bays of the walls of buildings assembled, drawn whole alone, their panes
	// painted
	bays bool
}

// a model's door as laid: its key among the doors (hinge.Key), which of the stock's models its
// building is of and where it is kept among them, which way the model's poses swing its leaf
// open, and the row the leaf was laid in
type laidLeaf struct {
	key   uint64
	stock int
	at    int
	way   float32
	row   float32
	// its kind and its sector, till its stock is packed
	kind   string
	sector int
}

// leafRow is the row of the model's poses its leaf hangs in swung turn open, 0 shut to 1, the
// way way
func (m *stoodModel) leafRow(turn, way float32) float32 {
	return m.whole.Bent(way * turn * math.Pi / 2)
}

// way is which way a model's poses swing the leaf of the door open, out of its wall or inward
func (d modelDoor) way(inward bool) float32 {
	way := d.run[1]*d.out[0] - d.run[0]*d.out[1]
	if inward {
		return -way
	}
	return way
}

// swing has the leaf k of the models' doors drawn in the row row of its model's poses, in place
func (s *stock) swing(k int, row float32) {
	l := &s.leaves[k]
	l.row = row
	s.models[l.stock].kept.Patch(l.at*modelFloats+modelLeaf, []float32{row})
}

// stands reports whether a building of the sector stands as a model
func (s *stock) stands(sector int) bool {
	for i := range s.models {
		if s.models[i].at[sector].Count > 0 {
			return true
		}
	}
	return false
}

// ready readies the models of the kinds standing as one, as the looks are declared
func (p *Plugin) ready(a *world.Atlas) {
	p.models = map[string]*stoodModel{}
	for _, name := range p.types.names {
		spec := p.types.specs[name]
		if !spec.meshed() {
			continue
		}
		whole, coarse, err := a.Mesh(spec.Mesh)
		if err != nil {
			panic(fmt.Sprintf("buildings: the model of %q: %v", name, err))
		}
		m := &stoodModel{whole: whole, coarse: coarse, far: spec.Landmark}
		m.among(spec.plan.Rooms)
		if spec.Clip != "" {
			clip, ok := whole.Clip(spec.Clip)
			if !ok {
				panic(fmt.Sprintf("buildings: the model of %q has no clip %q", name, spec.Clip))
			}
			m.clip = clip
		}
		p.models[name] = m
	}
	for _, name := range p.types.names {
		for which, mesh := range kitMeshes(p.types.specs[name].Kit) {
			whole, coarse, err := a.Mesh(mesh)
			if err != nil {
				panic(fmt.Sprintf("buildings: a bay of the kit of %q: %v", name, err))
			}
			p.models[name+which] = &stoodModel{whole: whole, coarse: coarse}
		}
	}
	p.solids.stale = true
}

// drawModels draws the models of the sectors composed among the figures under the uniforms
// set: whole where its sector's buildings are, in its coarser mesh where they are plain, and
// a landmark's so where they are bodies alone
func (n *near) drawModels(t render.Target, cam camera.Camera, tr *camera.Transform,
	w, h float32) {
	st := n.s.shown
	if len(st.models) == 0 {
		return
	}
	hole, holed := camera.Inner(cam)
	grain := n.d.opts.Images[0]
	for i := range st.models {
		m := &st.models[i]
		n.d.set("SolidPose", m.of.row(n.s.now))
		n.d.set("SolidLamps", float32(m.of.whole.Lamps))
		n.d.set("SolidRoomsFrom", m.of.from[:]...)
		n.d.set("SolidRoomsTo", m.of.to[:]...)
		n.parted = n.parted[:0]
		for _, a := range n.apart {
			if a.stock == i {
				n.parted = append(n.parted, render.InstanceRange{First: a.at, Count: 1})
			}
		}
		for _, form := range [3]uint8{wholeForm, plainForm, bodyForm} {
			// plainly a model's panes are painted, whole it is seen into by them
			painted := float32(0)
			if form != wholeForm || m.bays {
				painted = 1
			}
			if form != wholeForm && m.bays {
				continue
			}
			sectors := n.sectors
			if form == bodyForm {
				if !m.of.far {
					continue
				}
				sectors = n.afar
			}
			n.d.set("SolidPainted", painted)
			n.stood = n.stood[:0]
			for _, s := range sectors {
				at := m.at[s.sector]
				if s.form != form || at.Count == 0 {
					continue
				}
				if s.box.BottomRight != s.box.TopLeft &&
					!tr.Shows(s.box, overhang, s.low, s.top, w, h, hole, holed) {
					continue
				}
				n.stood = render.JoinSpan(n.stood, at)
			}
			n.cutStood = cut(n.cutStood, n.stood, n.parted)
			if len(n.cutStood) == 0 {
				continue
			}
			mesh := m.of.whole
			if form != wholeForm && m.of.coarse != nil {
				mesh = m.of.coarse
			}
			n.d.opts.Images = mesh.Images()
			n.d.opts.Kept, n.d.opts.Instances, n.d.opts.Spans = m.kept, nil, n.cutStood
			n.d.opts.Mesh = mesh.Vertices
			t.Screen.DrawMesh(mesh.Indices, modelShader, &n.d.opts)
		}
	}
	n.d.opts.Mesh = nil
	n.d.opts.Images = [4]*render.Image{grain}
	n.d.set("SolidPainted", 0)
}

// part gathers the models drawn apart in the layer tr lays on a viewport w by h: each round a
// room of it an uncovered entity stands in, once, open round it where the camera lets it
func (n *near) part(cam camera.Camera, tr *camera.Transform, w, h float32) {
	n.apart = n.apart[:0]
	st := n.s.shown
	hole, holed := camera.Inner(cam)
	for i, rooms := range [2][]int{n.roomed, n.roomedShut} {
		for _, k := range rooms {
			r := &st.roomed[k]
			drawn := false
			for _, a := range n.apart {
				drawn = drawn || a.stock == r.stock && a.at == r.at
			}
			if drawn {
				continue
			}
			for _, s := range n.sectors {
				if s.sector == r.sector && (s.box.BottomRight == s.box.TopLeft ||
					tr.Shows(s.box, overhang, s.low, s.top, w, h, hole, holed)) {
					n.apart = append(n.apart,
						apart{stock: r.stock, at: r.at, room: k, open: i == 0})
					break
				}
			}
		}
	}
}

// drawApart draws the models gathered apart whole, giving way to none: those open cut round
// their rooms as a house open round its room is
func (n *near) drawApart(t render.Target) {
	if len(n.apart) == 0 {
		return
	}
	st := n.s.shown
	grain := n.d.opts.Images[0]
	n.d.set("SolidPainted", 0)
	for _, a := range n.apart {
		m := &st.models[a.stock]
		n.d.set("SolidPose", m.of.row(n.s.now))
		n.d.set("SolidLamps", float32(m.of.whole.Lamps))
		n.d.set("SolidRoomsFrom", m.of.from[:]...)
		n.d.set("SolidRoomsTo", m.of.to[:]...)
		if a.open {
			r := &st.roomed[a.room]
			n.d.set("SolidOpen", 1, openWalls, 0, 0)
			n.d.set("SolidRoomFrom", r.from[:]...)
			n.d.set("SolidRoomTo", r.to[:]...)
		}
		n.one[0] = render.InstanceRange{First: a.at, Count: 1}
		n.d.opts.Images = m.of.whole.Images()
		n.d.opts.Kept, n.d.opts.Instances, n.d.opts.Spans = m.kept, nil, n.one[:]
		n.d.opts.Mesh = m.of.whole.Vertices
		t.Screen.DrawMesh(m.of.whole.Indices, modelShader, &n.d.opts)
		n.d.set("SolidOpen", 0, openWalls, 0, 0)
	}
	n.d.opts.Mesh, n.d.opts.Spans = nil, nil
	n.d.opts.Images = [4]*render.Image{grain}
}
