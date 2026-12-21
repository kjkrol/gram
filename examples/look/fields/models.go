package main

import (
	"embed"

	"github.com/kjkrol/gram/model"
)

//go:embed models/*.glb
var modelFiles embed.FS

// the side of a model's pictures in the atlas, pixels
const modelPx = 96

// mesh is the model of that name made in Blender, stood in the demo's scale
func mesh(name string) model.Mesh {
	return model.MustFS(modelFiles, "models/"+name+".glb").Scaled(scale.Units(1))
}
