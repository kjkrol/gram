package mosaic

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

func TestAnEstatesGroundIsLevelledForAllThatAsksItAndChoosesNoPointOfIt(t *testing.T) {
	// three in a hundred to the east and two to the south, in folds a fifth of a metre high
	rolling := func(at geom.Vec) float32 {
		fold := math.Sin(float64(at.X)/7) * math.Sin(float64(at.Y)/7)
		return 20 + 0.03*at.X + 0.02*at.Y + 0.2*float32(fold)
	}
	var built []mapfile.Footprint
	for _, x := range []float32{100, 118, 136} {
		built = append(built, mapfile.Footprint{
			Mid:  geom.NewVec(x, 100),
			Size: geom.NewVec(10, 10),
		})
	}
	m := Map{Ground: rolling, bands: true, buildings: built, built: true}
	m = m.filled().held(&roads.Network{})
	if estates, in := m.estates.Count(); estates != 1 || in != len(built) {
		t.Fatalf("%d estates of %d buildings, want one of all %d", estates, in, len(built))
	}
	at, step := geom.NewVec(109, 104), geom.NewVec(3, 0)
	bare, _ := m.unheld()
	for name, ground := range map[string]func(geom.Vec) float32{"the ground": m.Ground,
		"the ground from afar": m.Far, "the ground its roads are graded by": bare} {
		bent := math.Abs(float64(ground(at.Sub(step)) + ground(at.Add(step)) - 2*ground(at)))
		if bent > 1e-3 {
			t.Errorf("%s bends %g m between two of the estate's buildings, want a plane",
				name, bent)
		}
	}
	if got := m.choosing()(at); got != rolling(at) {
		t.Errorf("the ground's points are chosen by %g at %v, the heights as they were %g", got,
			at, rolling(at))
	}
	// a building's floor stands on the plane's highest place under it, mapfile.FloorOver its
	// ground
	if len(m.on.Plazas) != len(built) {
		t.Fatalf("%d grounds under %d buildings", len(m.on.Plazas), len(built))
	}
	for i, p := range m.on.Plazas {
		var high float32
		for _, c := range built[i].Outline() {
			high = max(high, m.Ground(c))
		}
		if d := math.Abs(float64(p.Heights[0] + mapfile.FloorOver - high)); d > 0.01 {
			t.Errorf("the ground under the building at %v stands %g, its floor %g off the "+
				"plane's highest place under it", built[i].Mid, p.Heights[0], d)
		}
	}
}
