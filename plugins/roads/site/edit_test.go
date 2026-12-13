package site_test

import (
	"reflect"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
)

func path(xy ...float32) []geom.Vec {
	var out []geom.Vec
	for i := 0; i+1 < len(xy); i += 2 {
		out = append(out, geom.NewVec(xy[i], xy[i+1]))
	}
	return out
}

// meetsAt reports whether the network of features has a junction's place at a point
func meetsAt(t *testing.T, features []mapfile.Feature, at geom.Vec) bool {
	t.Helper()
	for _, p := range network(t, features...).Places {
		if p.Kind == site.Meeting && p.At == at {
			return true
		}
	}
	return false
}

// TestARoadLaidJoinsTheRoadsItsEndsLieOnAndCrossesOnTheGround lays a road from the middle of
// another's line and one across it: each shares its point with the road it meets, the network
// meeting there, and a bridge laid across shares none.
func TestARoadLaidJoinsTheRoadsItsEndsLieOnAndCrossesOnTheGround(t *testing.T) {
	own := []mapfile.Feature{line("a", nil, 0, 0, 200, 0)}
	tee := site.Edited(own, []site.Edit{{Line: path(80, 0, 80, 150), Highway: "residential"}})
	if got, want := tee[0].Path, path(0, 0, 80, 0, 200, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("the road met at its middle runs %v, want %v", got, want)
	}
	if !meetsAt(t, tee, geom.NewVec(80, 0)) {
		t.Error("no junction where the road laid ends on the other")
	}
	across := site.Edited(own, []site.Edit{{Line: path(120, -90, 120, 90),
		Highway: "residential"}})
	if got, want := across[0].Path, path(0, 0, 120, 0, 200, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("the road crossed runs %v, want %v", got, want)
	}
	if got, want := across[1].Path, path(120, -90, 120, 0, 120, 90); !reflect.DeepEqual(got,
		want) {
		t.Errorf("the road laid across runs %v, want %v", got, want)
	}
	if !meetsAt(t, across, geom.NewVec(120, 0)) {
		t.Error("no junction where the road laid crosses the other")
	}
	bridged := site.Edited(own, []site.Edit{{Line: path(120, -90, 120, 90),
		Highway: "residential", Level: 1}})
	if got := bridged[0].Path; !reflect.DeepEqual(got, own[0].Path) {
		t.Errorf("the road under a bridge laid runs %v, want its own", got)
	}
	if tags := bridged[1].Tags; tags["bridge"] != site.Standing || tags["layer"] != "1" {
		t.Errorf("the bridge laid is tagged %v", tags)
	}
}

// TestARoadRazedLeavesTheRoadsItRanAlongCutAndTheLevelsOwnAsTheyWere razes a stretch of a
// level's road between two junctions and the roads laid onto it: the road razed is cut where
// the stretch began and ended, the others untouched; once every road laid is razed the
// features are the level's own to the point.
func TestARoadRazedLeavesTheRoadsItRanAlongCutAndTheLevelsOwnAsTheyWere(t *testing.T) {
	own := []mapfile.Feature{
		line("a", nil, 0, 0, 100, 0, 200, 0, 300, 0),
		line("b", nil, 100, 0, 100, 100),
		line("c", nil, 200, 0, 200, 100),
		{ID: "w", Tags: map[string]string{"waterway": "stream"}, Shape: mapfile.Line,
			Path: path(0, 50, 300, 50)},
	}
	cut := site.Edited(own, []site.Edit{{Line: path(100, 0, 200, 0), Raze: true}})
	if len(cut) != 5 {
		t.Fatalf("%d features once a stretch is razed, want the road cut in two", len(cut))
	}
	if got, want := cut[0].Path, path(0, 0, 100, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("the road razed runs first %v, want %v", got, want)
	}
	if got, want := cut[1].Path, path(200, 0, 300, 0); !reflect.DeepEqual(got, want) ||
		cut[1].ID == cut[0].ID {
		t.Errorf("the road razed runs on %v as %q, want %v under a name of its own", got,
			cut[1].ID, want)
	}
	if !reflect.DeepEqual(cut[2:], own[1:]) {
		t.Error("the roads beside the stretch razed and the stream changed")
	}
	edits := []site.Edit{
		{Line: path(50, 0, 50, -80), Highway: "residential"},
		{Line: path(150, -60, 150, 60), Highway: "residential"},
		{Line: path(250, -40, 250, 0), Highway: "residential"},
	}
	built := site.Edited(own, edits)
	if reflect.DeepEqual(built[0].Path, own[0].Path) {
		t.Fatal("the roads laid gave the level's road no point")
	}
	edits = append(edits,
		site.Edit{Line: path(50, 0, 50, -80), Raze: true},
		site.Edit{Line: path(150, -60, 150, 0, 150, 60), Raze: true},
		site.Edit{Line: path(250, -40, 250, 0), Raze: true},
	)
	if got := site.Edited(own, edits); !reflect.DeepEqual(got, own) {
		t.Errorf("the roads laid razed leave %v, want the level's own %v", got, own)
	}
}

// TestARingRazedInOnePlaceRunsOnThroughItsFirstPoint razes a stretch of a closed road: what is
// left is one road from the stretch's end round to its beginning.
func TestARingRazedInOnePlaceRunsOnThroughItsFirstPoint(t *testing.T) {
	own := []mapfile.Feature{line("ring", map[string]string{"junction": "roundabout"},
		0, 0, 40, 0, 40, 40, 0, 40, 0, 0)}
	got := site.Edited(own, []site.Edit{{Line: path(40, 0, 40, 40), Raze: true}})
	if want := path(40, 40, 0, 40, 0, 0, 40, 0); len(got) != 1 ||
		!reflect.DeepEqual(got[0].Path, want) {
		t.Errorf("the ring razed in one place is %v, want one road %v", got, want)
	}
}

// TestWhatIsWalkedIsLaidAsAFeatureOfItsOwnAndRazedWhole lays a footway off the middle of the
// level's own, a crossing, a square, a car park and a flight of steps, and razes each: a
// feature of its kind each, the footway met given the point they share, and the level's own
// again to the point once all are razed.
func TestWhatIsWalkedIsLaidAsAFeatureOfItsOwnAndRazedWhole(t *testing.T) {
	own := []mapfile.Feature{
		line("street", nil, 0, 100, 300, 100),
		line("walk", map[string]string{"highway": "footway", "footway": "sidewalk"}, 150, 105,
			150, 200),
	}
	edits := []site.Edit{
		{Line: path(150, 150, 220, 150), Highway: site.AsFootway},
		{Line: path(60, 90, 60, 110), Highway: site.AsCrossing},
		{Line: path(200, 105, 260, 105, 260, 140, 200, 140), Highway: site.AsSquare},
		{Line: path(20, 105, 50, 105, 50, 140, 20, 140), Highway: site.AsParking},
		{Line: path(100, 105, 100, 160), Highway: site.AsSteps},
	}
	fs := site.Edited(own, edits)
	if len(fs) != len(own)+len(edits) {
		t.Fatalf("%d features of %d of the level's own and %d laid", len(fs), len(own),
			len(edits))
	}
	if got, want := fs[1].Path, path(150, 105, 150, 150, 150, 200); !reflect.DeepEqual(got,
		want) {
		t.Errorf("the footway another ends on runs %v, want %v", got, want)
	}
	if got := fs[0].Path; !reflect.DeepEqual(got, own[0].Path) {
		t.Errorf("the street a crossing lies across runs %v, want its own", got)
	}
	kinds := []mapfile.Kind{mapfile.Pavement, mapfile.Crossing, mapfile.Square,
		mapfile.Parking, mapfile.Steps}
	for i, want := range kinds {
		f := fs[len(own)+i]
		area := want == mapfile.Square || want == mapfile.Parking
		if f.Kind() != want || (f.Shape == mapfile.Area) != area {
			t.Errorf("the feature laid %d is tagged %v, an area %v", i, f.Tags,
				f.Shape == mapfile.Area)
		}
	}
	for i, e := range edits[:len(edits):len(edits)] {
		edits = append(edits, site.Edit{Line: e.Line, Highway: e.Highway, Raze: true})
		if left := site.Edited(own, edits); len(left) != len(fs)-i-1 {
			t.Errorf("%d features once the %s laid is razed, want %d", len(left), e.Highway,
				len(fs)-i-1)
		}
	}
	if got := site.Edited(own, edits); !reflect.DeepEqual(got, own) {
		t.Errorf("once all laid is razed the features are %v, want the level's own", got)
	}
}
