package mesh

import (
	"fmt"
	"testing"

	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
)

func TestMeshShaders_AreWrittenForMetal(t *testing.T) {
	shaders := map[string]*render.Shader{"lines": lineShader, "afar": afarShader}
	for far := range 2 {
		for close := range 2 {
			shaders[fmt.Sprintf("ground far %d close %d", far, close)] = groundShaders[far][close]
		}
	}
	for name, s := range shaders {
		t.Run(name, func(t *testing.T) { gputest.Metal(t, s.Source()) })
	}
}
