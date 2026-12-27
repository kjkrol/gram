package mosaic

import (
	"errors"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

func TestALevelWhoseRoadsBreakARuleEveryMapHoldsIsRefused(t *testing.T) {
	n, err := roads.NewNetwork([]mapfile.Feature{
		{Tags: map[string]string{"highway": "residential", "lanes": "1"}, Shape: mapfile.Line,
			Path: []geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
		{Tags: map[string]string{"highway": "residential"}, Shape: mapfile.Line,
			Path: []geom.Vec{geom.NewVec(200, 100), geom.NewVec(300, 108)}},
	}, roads.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3.5, Walk: 2.5, Kerb: 0.15, Verge: 1.5},
	}, Corner: 8})
	if err != nil {
		t.Fatal(err)
	}
	m := Map{on: site.OnGround(n, func(at geom.Vec) float32 { return 0.1 * at.X }, nil)}
	if err := m.flawed(n); err != nil {
		t.Fatalf("two roads laid end to end: %v", err)
	}
	b := &m.on.Beds[0]
	b.Sections[0].Height++
	b.Sections[len(b.Sections)-1].Height++
	var refused Flawed
	if err := m.flawed(n); !errors.As(err, &refused) || len(refused.Flaws) != 1 {
		t.Fatalf("a bed lifted a metre at its ends: %v", err)
	}
}
