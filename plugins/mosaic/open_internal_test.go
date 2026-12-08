package mosaic

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func tunnelLine(tags map[string]string, path ...geom.Vec) mapfile.Feature {
	return mapfile.Feature{ID: "t", Shape: mapfile.Line, Tags: tags, Path: path}
}

// TestATunnelsLineIsCutWhereTheGroundCoversIt holds a tunnel under a hill to the stretch the
// hill covers as high as its portal stands: what runs before and after is a road of the
// ground, read at the tube's floor, the line between the map's two mouths' ground.
func TestATunnelsLineIsCutWhereTheGroundCoversIt(t *testing.T) {
	// a ridge 21 m high across x = 300, its foot 100 m either side, on ground rising 2 m
	// from the tunnel's one mouth to the other
	ground := func(at geom.Vec) float32 {
		return at.X/100 + 21*max(1-float32(math.Abs(float64(at.X-300)))/100, 0)
	}
	half := func(*mapfile.Feature) float32 { return 4 }
	tags := map[string]string{"highway": "primary", "tunnel": "yes", "layer": "-1"}
	// a road going on from its mouth, a little off its line, covers nothing of it
	onward := mapfile.Feature{ID: "a", Shape: mapfile.Line,
		Tags: map[string]string{"highway": "primary"},
		Path: []geom.Vec{geom.NewVec(100, 40), geom.NewVec(200, 50)}}
	got, opens := opened([]mapfile.Feature{tunnelLine(tags, geom.NewVec(200, 50),
		geom.NewVec(400, 50)), onward}, ground, half)
	got = got[:len(got)-1]
	if len(got) != 3 || len(opens) != 2 {
		t.Fatalf("%d features and %d open stretches of a tunnel open at both ends", len(got),
			len(opens))
	}
	// the hill stands 8 m over the floor 40 m from its foot
	for i, want := range [][2]float32{{200, 240}, {240, 360}, {360, 400}} {
		f := got[i]
		if f.Path[0].X != want[0] || f.Path[len(f.Path)-1].X != want[1] {
			t.Errorf("the tunnel's %d-th stretch runs from %v to %v, not %v", i, f.Path[0],
				f.Path[len(f.Path)-1], want)
		}
		if _, tunnel := f.Tags["tunnel"]; tunnel != (i == 1) {
			t.Errorf("the tunnel's %d-th stretch a tunnel: %v", i, tunnel)
		}
	}
	if opens[0].floor != [2]float32{2, 2.4} || opens[1].floor != [2]float32{3.6, 4} {
		t.Errorf("the open stretches' floors %v and %v", opens[0].floor, opens[1].floor)
	}
	roads := openGround(ground, opens)
	for at, want := range map[geom.Vec]float32{
		geom.NewVec(215, 50): 2.15, geom.NewVec(215, 62): 2.15, geom.NewVec(215, 80): 5.3,
		geom.NewVec(300, 50): 24, geom.NewVec(385, 45): 3.85,
	} {
		if h := roads(at); math.Abs(float64(h-want)) > 0.01 {
			t.Errorf("a road reads the ground at %v as %g, not %g", at, h, want)
		}
	}
}

// TestATunnelUnderARoadStaysOneUnderItAndOneCoveredNowhereIsARoad holds a tunnel on level
// ground: under a road crossing it it stays a tunnel as wide as the road and a little more,
// with none over it it is a road of the ground all along.
func TestATunnelUnderARoadStaysOneUnderItAndOneCoveredNowhereIsARoad(t *testing.T) {
	level := func(geom.Vec) float32 { return 5 }
	half := func(*mapfile.Feature) float32 { return 6 }
	tags := map[string]string{"highway": "primary", "tunnel": "yes", "layer": "-1"}
	tunnel := tunnelLine(tags, geom.NewVec(100, 0), geom.NewVec(100, 200))
	over := mapfile.Feature{ID: "o", Shape: mapfile.Line,
		Tags: map[string]string{"highway": "secondary"},
		Path: []geom.Vec{geom.NewVec(0, 80), geom.NewVec(200, 80)}}
	got, opens := opened([]mapfile.Feature{tunnel, over}, level, half)
	if len(got) != 4 || len(opens) != 2 {
		t.Fatalf("%d features and %d open stretches of a tunnel under a road", len(got),
			len(opens))
	}
	if a, b := got[1].Path[0].Y, got[1].Path[len(got[1].Path)-1].Y; a != 72.5 || b != 87.5 {
		t.Errorf("the tunnel under a road 12 m wide runs from %g to %g along it", a, b)
	}
	got, opens = opened([]mapfile.Feature{tunnel}, level, half)
	if len(got) != 1 || len(opens) != 1 || got[0].Tags["tunnel"] != "" ||
		got[0].Tags["highway"] != "primary" {
		t.Fatalf("a tunnel covered nowhere: %d features, %d open, tags %v", len(got), len(opens),
			got[0].Tags)
	}
	if tunnel.Tags["tunnel"] != "yes" {
		t.Fatal("the level's own feature lost its tag")
	}
}
