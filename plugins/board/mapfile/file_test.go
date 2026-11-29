package mapfile_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

const manifest = `
size: [100, 100]
seed: 3
corner: 6
heights: {file: heights.png, pixel: 50, lowest: -10, step: 0.01}
features: features.geojson
roads:
  residential: {lanes: 2, lane: 3.5, walk: 2.5, kerb: 0.15, verge: 1.5}
  track: {lanes: 1, lane: 3}
mosaic: {apart: 3}
`

func feature(tags, kind, coordinates string) string {
	return `{"type":"Feature","properties":{` + tags + `},"geometry":{"type":"` + kind +
		`","coordinates":` + coordinates + `}}`
}

func road(coordinates string) string {
	return feature(`"highway":"residential"`, "LineString", coordinates)
}

func files(t *testing.T, features ...string) fstest.MapFS {
	t.Helper()
	img := image.NewGray16(image.Rect(0, 0, 3, 3))
	// 0 m along the north edge, 20 m in the south-east corner
	img.SetGray16(0, 0, color.Gray16{Y: 1000})
	img.SetGray16(1, 0, color.Gray16{Y: 1000})
	img.SetGray16(2, 0, color.Gray16{Y: 1000})
	img.SetGray16(2, 2, color.Gray16{Y: 3000})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	all := `{"type":"FeatureCollection","features":[` + strings.Join(features, ",") + "]}"
	return fstest.MapFS{
		"lv/level.yaml":       {Data: []byte(manifest)},
		"lv/heights.png":      {Data: buf.Bytes()},
		"lv/features.geojson": {Data: []byte(all)},
	}
}

func load(t *testing.T, features ...string) *mapfile.File {
	t.Helper()
	l, err := mapfile.Load(files(t, features...), "lv/level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func near(a, b geom.Vec) bool {
	d := a.Sub(b)
	return d.X*d.X+d.Y*d.Y < 1e-4
}

func TestHeightsAreTheImageEvenBetweenThePixels(t *testing.T) {
	l := load(t)
	for _, c := range []struct {
		x, y, want float32
	}{
		{0, 0, 0},
		{100, 100, 20},
		{75, 100, 5},
		{50, 50, -10},
		{25, 0, 0},
		{-40, 300, -10},
	} {
		if got := l.HeightAt(c.x, c.y); got < c.want-1e-3 || got > c.want+1e-3 {
			t.Errorf("the height at (%g, %g) is %g, want %g", c.x, c.y, got, c.want)
		}
	}
}

func TestAFeaturesPlacesAreTurnedToTheWorlds(t *testing.T) {
	l := load(t,
		feature(`"amenity":"bench","seats":3`, "Point", `[10,90]`),
		feature(`"highway":"residential"`, "LineString", `[[0,0],[0,0],[30,10]]`),
		feature(`"natural":"water"`, "Polygon",
			`[[[20,20],[60,20],[60,50],[20,20]],[[40,25],[50,25],[50,30],[40,25]]]`),
	)
	if len(l.Features) != 3 {
		t.Fatalf("%d features, want 3", len(l.Features))
	}
	bench, line, pond := l.Features[0], l.Features[1], l.Features[2]
	// north is up in the file, down the world
	if bench.Shape != mapfile.Point || !near(bench.Path[0], geom.NewVec(10, 10)) {
		t.Errorf("the bench is %+v", bench)
	}
	if bench.Tags["amenity"] != "bench" || bench.Tags["seats"] != "3" {
		t.Errorf("the bench's tags are %v", bench.Tags)
	}
	if line.Shape != mapfile.Line || len(line.Path) != 2 ||
		!near(line.Path[1], geom.NewVec(30, 90)) {
		t.Errorf("the line is %+v, want its doubled point once", line)
	}
	if pond.Shape != mapfile.Area || len(pond.Path) != 3 || len(pond.Holes) != 1 ||
		len(pond.Holes[0]) != 3 {
		t.Errorf("the pond is %+v, want an outline and a hole of three points each", pond)
	}
}

func TestLinesSharingAPointMeetThere(t *testing.T) {
	// a road through (50, 50) south to north in two lines joined at (50, 30), a side road
	// ending on a point within it
	l := load(t,
		road(`[[50,0],[50,30]]`),
		road(`[[50,30],[50,50],[50,100]]`),
		road(`[[100,50],[50,50]]`),
		feature(`"natural":"water"`, "LineString", `[[50,50],[0,50]]`),
	)
	roads, meetings := l.Network()
	if len(roads) != 3 {
		t.Fatalf("%d roads, want 3: the two lines joined, cut at the side road", len(roads))
	}
	long := 0
	for _, r := range roads {
		if len(r.Path) == 3 {
			long++
		}
	}
	if long != 1 {
		t.Errorf("%d roads of three points, want the one joined at (50, 30)", long)
	}
	if len(meetings) != 1 || !near(meetings[0].At, geom.NewVec(50, 50)) {
		t.Fatalf("the meetings are %+v, want one at (50, 50)", meetings)
	}
	// the road to the file's y of 100 leaves up the world
	want := []geom.Vec{geom.NewVec(0, -1), geom.NewVec(1, 0), geom.NewVec(0, 1)}
	for k, w := range meetings[0].Ways {
		if !near(w, want[k]) {
			t.Errorf("way %d is %v, want %v", k, w, want[k])
		}
	}
}

func TestRoadsOfTwoHighwaysAreNotJoined(t *testing.T) {
	l := load(t,
		road(`[[0,50],[50,50]]`),
		feature(`"highway":"track"`, "LineString", `[[50,50],[100,50]]`),
	)
	roads, meetings := l.Network()
	if len(roads) != 2 || len(meetings) != 0 {
		t.Errorf("%d roads and %d meetings, want 2 and none", len(roads), len(meetings))
	}
}

func TestAPartOfTheManifestIsItsPlugins(t *testing.T) {
	l := load(t)
	var own struct {
		Apart float32 `yaml:"apart"`
	}
	if ok, err := l.Part("mosaic", &own); !ok || err != nil || own.Apart != 3 {
		t.Errorf("the mosaic's part is %+v (%v, %v), want apart 3", own, ok, err)
	}
	if ok, _ := l.Part("forest", &own); ok {
		t.Error("a part the manifest has not was found")
	}
	if l.Sections["track"].Lanes != 1 || l.Corner != 6 || l.Seed != 3 {
		t.Errorf("the level is %+v", l)
	}
}

func TestALevelSaysWhatIsWrongWithIt(t *testing.T) {
	for _, c := range []struct {
		name, was, is, says string
	}{
		{"an image too small", "size: [100, 100]", "size: [101, 100]", "do not cover"},
		{"no pixel", "pixel: 50, ", "", "not set"},
		{"no heights' file", "heights.png", "none.png", "none.png"},
		{"no size", "size: [100, 100]", "", "no size"},
	} {
		fsys := files(t)
		changed := strings.Replace(manifest, c.was, c.is, 1)
		if changed == manifest {
			t.Fatalf("%s: nothing replaced", c.name)
		}
		fsys["lv/level.yaml"].Data = []byte(changed)
		_, err := mapfile.Load(fsys, "lv/level.yaml")
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: the error is %v, want one saying %q", c.name, err, c.says)
		}
	}
	fsys := files(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	fsys["lv/heights.png"].Data = buf.Bytes()
	if _, err := mapfile.Load(fsys, "lv/level.yaml"); err == nil {
		t.Error("an image of 8 bits was taken for heights")
	}
	fsys = files(t, feature("", "MultiPolygon", `[]`))
	if _, err := mapfile.Load(fsys, "lv/level.yaml"); err == nil {
		t.Error("a geometry the level does not read was taken")
	}
}

func TestTheLevelInFilesIsTheGroundItDescribes(t *testing.T) {
	l, err := mapfile.Load(os.DirFS("testdata"), "level/level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// the hills the image was made of, a pixel every 4 m and a step a millimetre
	for _, at := range [][2]float64{{0, 0}, {384, 384}, {40, 300}, {301.5, 77.25}} {
		want := float32(20*math.Sin(at[0]/80)*math.Cos(at[1]/95) + 5*math.Sin((at[0]+at[1])/40))
		got := l.HeightAt(float32(at[0]), float32(at[1]))
		if d := got - want; d < -0.05 || d > 0.05 {
			t.Errorf("the height at %v is %g, the hills' %g", at, got, want)
		}
	}
	if len(l.Features) != 5 {
		t.Errorf("%d features, want the four lines and the pond", len(l.Features))
	}
	// Main Street cut at the crossing, North Road's two lines joined, Mill Lane
	roads, meetings := l.Network()
	if len(roads) != 4 {
		t.Fatalf("%d roads, want 4", len(roads))
	}
	if len(meetings) != 1 || !near(meetings[0].At, geom.NewVec(192, 192)) {
		t.Fatalf("the meetings are %+v, want one at (192, 192)", meetings)
	}
	// north, east, Mill Lane to the south-east, west
	want := []geom.Vec{
		geom.NewVec(0, -1),
		geom.NewVec(1, 0),
		geom.NewVec(0.5, 0.866),
		geom.NewVec(-1, 0),
	}
	if len(meetings[0].Ways) != len(want) {
		t.Fatalf("%d ways, want %d", len(meetings[0].Ways), len(want))
	}
	for k, w := range meetings[0].Ways {
		if !near(w, want[k]) {
			t.Errorf("way %d is %v, want %v", k, w, want[k])
		}
	}
}

func TestAHeightOnAPixelIsThePixelsOwn(t *testing.T) {
	const cols, pixel, lowest, step = 64, 0.3, -100, 0.05
	img := image.NewGray16(image.Rect(0, 0, cols, 2))
	for i := range cols {
		img.SetGray16(i, 0, color.Gray16{Y: uint16(i * 977 % 4001)})
		img.SetGray16(i, 1, color.Gray16{Y: uint16(i * 613 % 4001)})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(fstest.MapFS{
		"level.yaml": {Data: []byte("size: [18.9, 0.3]\n" +
			"heights: {file: heights.png, pixel: 0.3, lowest: -100, step: 0.05}\n")},
		"heights.png": {Data: buf.Bytes()},
	}, "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for i := range cols {
		want := float32(lowest) + float32(i*977%4001)*step
		if got := l.HeightAt(float32(i)*pixel, 0); got != want {
			t.Fatalf("the height on the pixel %d is %v, want its own %v", i, got, want)
		}
	}
}

func TestAFeatureIsOfTheKindItsTagsAndShapeSay(t *testing.T) {
	line, area := `[[10,10],[40,10]]`, `[[[10,10],[40,10],[40,40],[10,10]]]`
	for _, c := range []struct {
		tags, shape, at string
		want            mapfile.Kind
	}{
		{`"highway":"residential","lanes":"2"`, "LineString", line, mapfile.Roadway},
		{`"highway":"track","tracktype":"grade1"`, "LineString", line, mapfile.Roadway},
		{`"highway":"footway"`, "LineString", line, mapfile.Roadway},
		{`"highway":"pedestrian"`, "LineString", line, mapfile.Pedestrian},
		{`"highway":"footway","footway":"sidewalk"`, "LineString", line, mapfile.Pavement},
		{`"highway":"footway","footway":"crossing"`, "LineString", line, mapfile.Crossing},
		{`"highway":"crossing"`, "Point", `[20,10]`, mapfile.Crossing},
		{`"highway":"steps"`, "LineString", line, mapfile.Steps},
		{`"highway":"pedestrian","area":"yes"`, "Polygon", area, mapfile.Square},
		{`"amenity":"parking","parking":"surface"`, "Polygon", area, mapfile.Parking},
		{`"amenity":"parking"`, "LineString", line, mapfile.Other},
		{`"waterway":"river"`, "LineString", line, mapfile.Stream},
		{`"waterway":"stream","intermittent":"yes"`, "LineString", line, mapfile.Stream},
		{`"waterway":"drain","name":"Levada do Norte"`, "LineString", line, mapfile.Channel},
		{`"waterway":"canal","tunnel":"yes"`, "LineString", line, mapfile.Channel},
		{`"waterway":"weir"`, "LineString", line, mapfile.Other},
		{`"waterway":"stream"`, "Polygon", area, mapfile.Other},
		{`"natural":"coastline"`, "Polygon", area, mapfile.Coast},
		{`"landcover":"forest"`, "Polygon", area, mapfile.Other},
		{`"highway":"bus_stop"`, "Point", `[20,10]`, mapfile.Other},
	} {
		l := load(t, feature(c.tags, c.shape, c.at))
		if got := l.Features[0].Kind(); got != c.want {
			t.Errorf("a %s of %s is a %v, want a %v", c.shape, c.tags, got, c.want)
		}
	}
}

func TestARoadCarriesTheTagsTheRulesRead(t *testing.T) {
	l := load(t, feature(`"highway":"secondary","lanes":"3","oneway":"yes",`+
		`"sidewalk:left":"separate","layer":"1","name":"Rua Nova","surface":"asphalt"`,
		"LineString", `[[0,50],[100,50]]`))
	roads, _ := l.Network()
	if len(roads) != 1 {
		t.Fatalf("%d roads, want 1", len(roads))
	}
	want := map[string]string{
		"highway":       "secondary",
		"lanes":         "3",
		"oneway":        "yes",
		"sidewalk:left": "separate",
		"layer":         "1",
	}
	if r := roads[0]; r.Highway != "secondary" || fmt.Sprint(r.Tags) != fmt.Sprint(want) {
		t.Errorf("the road is of %s with %v, want %v", r.Highway, r.Tags, want)
	}
	for k := range roads[0].Tags {
		if !slices.Contains(mapfile.Keys(), k) {
			t.Errorf("the road carries %s, no key of the rules'", k)
		}
	}
}

func TestRoadsOfOtherTagsAreNotJoined(t *testing.T) {
	l := load(t,
		feature(`"highway":"tertiary","lanes":"2","name":"West"`, "LineString",
			`[[0,50],[50,50]]`),
		feature(`"highway":"tertiary","lanes":"2","name":"East"`, "LineString",
			`[[50,50],[70,50]]`),
		feature(`"highway":"tertiary","lanes":"1"`, "LineString", `[[70,50],[100,50]]`),
	)
	roads, meetings := l.Network()
	if len(roads) != 2 || len(meetings) != 0 {
		t.Errorf("%d roads and %d meetings, want the two of two lanes joined, the one apart",
			len(roads), len(meetings))
	}
}

func TestWaysToWalkAreNoRoadsAndPedestrianStreetsAre(t *testing.T) {
	// a road crossed on a point of its own, a pavement and steps ending on it, and a
	// pedestrian street leaving it
	l := load(t,
		road(`[[0,50],[50,50],[100,50]]`),
		feature(`"highway":"footway","footway":"crossing"`, "LineString",
			`[[50,40],[50,50],[50,60]]`),
		feature(`"highway":"footway","footway":"sidewalk"`, "LineString",
			`[[0,40],[50,40]]`),
		feature(`"highway":"steps"`, "LineString", `[[50,60],[50,90]]`),
		feature(`"highway":"crossing"`, "Point", `[20,50]`),
	)
	roads, meetings := l.Network()
	if len(roads) != 1 || len(roads[0].Path) != 3 || len(meetings) != 0 {
		t.Errorf("%d roads and %d meetings, want the road whole", len(roads), len(meetings))
	}
	l = load(t,
		road(`[[0,50],[50,50],[100,50]]`),
		feature(`"highway":"pedestrian"`, "LineString", `[[50,50],[50,100]]`),
	)
	if roads, meetings = l.Network(); len(roads) != 3 || len(meetings) != 1 {
		t.Errorf("%d roads and %d meetings, want the street meeting the road", len(roads),
			len(meetings))
	}
}

func TestKind_KeysAreTheTagsItsRulesReadAndAllAreAmongKeys(t *testing.T) {
	for _, key := range []string{"waterway", "name", "width", "intermittent", "tunnel"} {
		if !slices.Contains(mapfile.Stream.Keys(), key) ||
			!slices.Contains(mapfile.Channel.Keys(), key) {
			t.Errorf("a stream or a channel is written without %s", key)
		}
	}
	if slices.Contains(mapfile.Roadway.Keys(), "name") {
		t.Error("a road is written with its name")
	}
	if mapfile.Other.Keys() != nil {
		t.Error("a feature of no kind is written with tags of the rules'")
	}
	for _, k := range []mapfile.Kind{mapfile.Roadway, mapfile.Coast, mapfile.Stream} {
		for _, key := range k.Keys() {
			if !slices.Contains(mapfile.Keys(), key) {
				t.Errorf("a %v's %s is not among Keys", k, key)
			}
		}
	}
}

func TestTheLandLiesWithinACoastlineAndTheSeaOutsideEveryOne(t *testing.T) {
	l := load(t, feature(`"natural":"coastline"`, "Polygon",
		`[[[20,20],[60,20],[60,50],[20,50],[20,20]],[[30,30],[40,30],[40,40],[30,40],[30,30]]]`))
	land, err := l.Land()
	if err != nil || land == nil {
		t.Fatalf("the land of a level with a coastline: %v, %v", land, err)
	}
	shore, lake := l.Features[0].Path, l.Features[0].Holes[0]
	// a tenth of the way from the outline's first corner to its third, the lake's middle, and
	// as far past the first corner as half the way to the third
	within := geom.NewVec(0.9*shore[0].X+0.1*shore[2].X, 0.9*shore[0].Y+0.1*shore[2].Y)
	water := geom.NewVec((lake[0].X+lake[2].X)/2, (lake[0].Y+lake[2].Y)/2)
	off := geom.NewVec(1.5*shore[0].X-0.5*shore[2].X, 1.5*shore[0].Y-0.5*shore[2].Y)
	if !land.Holds(within) {
		t.Fatalf("%v within the coastline is told the sea's", within)
	}
	if land.Holds(water) {
		t.Fatalf("%v in the coastline's hole is told land", water)
	}
	if land.Holds(off) {
		t.Fatalf("%v outside the coastline is told land", off)
	}
}

func TestALevelTellingNoCoastlineHasNoLandOfItsOwn(t *testing.T) {
	land, err := load(t, road(`[[0,0],[30,10]]`)).Land()
	if err != nil || land != nil {
		t.Fatalf("the land of a level with no coastline: %v, %v", land, err)
	}
}
