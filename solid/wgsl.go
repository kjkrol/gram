package solid

import _ "embed"

//go:embed shaders/body.wgsl
var bodyWGSL []byte

//go:embed shaders/model.wgsl
var modelWGSL []byte

// WGSL is the shader library that reads a Body's Row and a Mesh's vertices, for whatever draws
// them to register with its shaders: a Body's parts met by a line of sight, painted and lit in
// tones (names from shape), a vertex's place, way out, paint and what it shines (from model).
func WGSL() []byte {
	out := make([]byte, 0, len(bodyWGSL)+len(modelWGSL)+1)
	out = append(out, bodyWGSL...)
	out = append(out, '\n')
	return append(out, modelWGSL...)
}
