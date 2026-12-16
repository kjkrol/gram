package main

import (
	"embed"

	"github.com/kjkrol/gram/model"
)

//go:embed models/*.glb
var modelFiles embed.FS

// modelOf is the model of that name made in Blender, a unit there a metre
func modelOf(name string) model.Mesh {
	data, err := modelFiles.ReadFile("models/" + name + ".glb")
	if err != nil {
		panic(err)
	}
	return model.Must(data)
}
