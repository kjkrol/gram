package main

import (
	"embed"

	"github.com/kjkrol/gram/solid"
)

//go:embed models/*.glb
var modelFiles embed.FS

// the side of a model's pictures in the atlas, pixels
const modelPx = 96

// model is the model of that name made in Blender (models/make.py), stood in the demo's scale
func model(name string) solid.Model {
	data, err := modelFiles.ReadFile("models/" + name + ".glb")
	if err != nil {
		panic(err)
	}
	return solid.Must(data).Scaled(scale.Units(1))
}
