package model

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"testing/fstest"
)

func TestReadFS_AFileInPartsIsReadWithItsDataFromItsFolder(t *testing.T) {
	var bin []byte
	for _, f := range []float32{0, 0, 0, 1, 0, 0, 0, 2, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
	}
	doc, err := json.Marshal(map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": len(bin), "uri": "post.bin"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(bin)}},
		"accessors": []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3,
			"type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes": []any{map[string]any{"mesh": 0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		"models/post.gltf": {Data: doc},
		"models/post.bin":  {Data: bin},
	}
	m, err := ReadFS(files, "models/post.gltf")
	if err != nil {
		t.Fatal(err)
	}
	if _, tall := m.Size(); m.Triangles() != 1 || tall != 2 {
		t.Fatalf("%d triangles %v tall: the one of its data, 2 tall", m.Triangles(), tall)
	}
	if _, err := Read(doc); err == nil || !strings.Contains(err.Error(), "beside the file") {
		t.Fatalf("read without its folder it was read with %v: its data lies beside it", err)
	}
}
