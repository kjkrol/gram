package buildings

import (
	"fmt"
	"time"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

var modelShader = render.NewMeshShaderWith("buildings models",
	render.Files(shaders, "shaders/common.wgsl", "shaders/model.wgsl"),
	solidUniforms).Vertexed(model.VertexWords).Instanced(2)

// a model's floats: its middle, its foot and how tall it is; the way its front looks
const modelFloats = 8

// stoodModel is a kind's model as the plugin draws it: whole, in its coarser mesh where it has
// one, and the clip it goes round in
type stoodModel struct {
	whole, coarse *world.Meshed
	clip          model.Posed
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
		m := &stoodModel{whole: whole, coarse: coarse}
		if spec.Clip != "" {
			clip, ok := whole.Clip(spec.Clip)
			if !ok {
				panic(fmt.Sprintf("buildings: the model of %q has no clip %q", name, spec.Clip))
			}
			m.clip = clip
		}
		p.models[name] = m
	}
	p.solids.stale = true
}

// drawModels draws the models of the sectors composed among the figures under the uniforms
// set: whole where its sector's buildings are, in its coarser mesh where they are plain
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
		for _, form := range [2]uint8{wholeForm, plainForm} {
			n.stood = n.stood[:0]
			for _, s := range n.sectors {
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
			if len(n.stood) == 0 {
				continue
			}
			mesh := m.of.whole
			if form == plainForm && m.of.coarse != nil {
				mesh = m.of.coarse
			}
			n.d.opts.Images[0], n.d.opts.Images[1] = mesh.Image, mesh.Poses
			n.d.opts.Kept, n.d.opts.Instances, n.d.opts.Spans = m.kept, nil, n.stood
			n.d.opts.Mesh = mesh.Vertices
			t.Screen.DrawMesh(mesh.Indices, modelShader, &n.d.opts)
		}
	}
	n.d.opts.Mesh = nil
	n.d.opts.Images[0], n.d.opts.Images[1] = grain, nil
}
