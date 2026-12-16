package main

import (
	"embed"
	"io/fs"

	"github.com/kjkrol/gram/model"
)

//go:embed models/*.glb models/*.gltf models/*.bin models/*.png
var modelFiles embed.FS

// the side of a model's pictures in the atlas, pixels
const modelPx = 96

// model is the model of that name made in Blender (models/make.py), a .glb or a .gltf with
// its parts beside it, stood in the demo's scale
func mesh(name string) model.Mesh {
	file := "models/" + name + ".glb"
	if _, err := fs.Stat(modelFiles, file); err != nil {
		file = "models/" + name + ".gltf"
	}
	return model.MustFS(modelFiles, file).Scaled(scale.Units(1))
}
