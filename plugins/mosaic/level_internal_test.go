package mosaic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
)

const testManifest = `
size: [100, 100]
corner: 6
features: features.geojson
roads:
  residential: {lanes: 2, lane: 3.5, walk: 2.5, kerb: 0.15, verge: 1.5}
  service: {lanes: 1, lane: 3, walk: 2.5, kerb: 0.15, verge: 1.5}
mosaic: {apart: 3, rungs: 4}
`

func testLoad(lines ...string) (Map, error) {
	var all []string
	for _, l := range lines {
		highway, coordinates, _ := strings.Cut(l, " ")
		all = append(all, `{"type":"Feature","properties":{"highway":"`+highway+
			`"},"geometry":{"type":"LineString","coordinates":`+coordinates+`}}`)
	}
	return Load(fstest.MapFS{
		"lv/level.yaml": {Data: []byte(testManifest)},
		"lv/features.geojson": {Data: []byte(
			`{"type":"FeatureCollection","features":[` + strings.Join(all, ",") + "]}")},
	}, "lv/level.yaml")
}

func TestALevelsRoadsAreTheGroundsNetwork(t *testing.T) {
	m, err := testLoad(
		"residential [[50,0],[50,50],[50,90]]",
		"residential [[100,50],[50,50]]",
		"service [[50,90],[50,100]]",
	)
	if err != nil {
		t.Fatal(err)
	}
	n := m.Roads
	if len(n.Junctions) != 1 || len(n.Junctions[0].Arms) != 3 || n.Junctions[0].Refused != "" {
		t.Fatalf("%d junctions, want one of three arms", len(n.Junctions))
	}
	if got := n.Places[n.Junctions[0].Places[0]].At; got != geom.NewVec(50, 50) {
		t.Errorf("the junction is at %v", got)
	}
	// a residential road running on into a service road of another section, end to end
	sections := map[int]bool{}
	for _, s := range n.Stretches {
		sections[s.Across.Lanes()] = true
	}
	if !sections[1] || !sections[2] || m.Apart != 3 || m.Rungs != 4 {
		t.Errorf("the roads' lanes are %v, apart %g, rungs %d", sections, m.Apart, m.Rungs)
	}
	whole(newGround(m, 100, 100, Config{}.filled()), full)
}

func TestALevelSaysWhatTheGroundCannotLay(t *testing.T) {
	if _, err := testLoad("track [[0,0],[10,10]]"); err == nil {
		t.Errorf("a highway the level names no road for was laid")
	}
}
