package world

import (
	"fmt"
	"math"

	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/render"
)

// Meshed is a model as a Look stands it whole: its Vertices, model.VertexWords words each, the
// Indices of its triangles and the Image they are painted from.
type Meshed struct {
	Vertices *render.Vertices
	Indices  *render.Indices
	Image    *render.Image
}

var modelShotShader = render.NewMeshShaderWith("world's model shot",
	render.Files(shaders, "shaders/shot.wgsl", "shaders/model_shot.wgsl"), []render.Uniform{
		{Name: "ShotBody", Size: 4},
		{Name: "ShotFrom", Size: 4},
	}).Vertexed(model.VertexWords)

// AddMesh takes m on as of's own, as AddBody takes a model.Body: a view in relief stands it
// whole near the camera and as a card of it beyond, a view from above draws it photographed
// from above. Its sprite, size x size, is the model photographed from the side, a cutout.
func (a *Atlas) AddMesh(of render.Sprited, size int, m model.Mesh) Slot {
	id := of.SpriteID()
	wide, tall := m.Size()
	if m.Triangles() == 0 || wide <= 0 || tall <= 0 {
		panic(fmt.Sprintf("world: the model of sprite %d has no triangle over its foot", id))
	}
	mesh, err := m.Buffers()
	if err != nil {
		panic(fmt.Sprintf("world: the model of sprite %d: %v", id, err))
	}
	img := render.NewImage(mesh.Width, mesh.Height)
	img.WritePixels(mesh.Pixels)
	// what tells how the model lies under an eye looking down, as a body's parts tell of it
	stand := m.Boxes()
	b := &Bodied{
		Row:       -1,
		Wide:      wide,
		Tall:      tall,
		Elevation: bodyElevation,
		Margin:    wide / 2 * float32(math.Tan(bodyElevation)),
		TopAt:     stand.TopAt(),
		Shines:    m.Shines(),
		Mesh: &Meshed{
			Vertices: render.NewVertices(mesh.Vertices),
			Indices:  render.NewIndices(mesh.Indices),
			Image:    img,
		},
		steep: steep(stand, bodyElevation),
	}
	a.bodied[id] = b
	a.cutout[id] = true
	a.photographs(of, size, b)
	a.owns = append(a.owns, owned{id: id, size: size, draw: render.Diamond(m.Mean())})
	return Slot{a: a, id: id, size: size}
}
