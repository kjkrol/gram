package mapfile

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// Shape is what a feature's places make.
type Shape uint8

// The shapes: a place, a line through places, an area within an outline.
const (
	Point Shape = iota
	Line
	Area
)

// Feature is a thing lying on the ground: what it is by its tags, named as OpenStreetMap's,
// and where, in the world's places.
type Feature struct {
	// ID is the feature's own name in its file, empty where it has none.
	ID    string
	Tags  map[string]string
	Shape Shape
	// Path is the place, the line's points or the area's outline, Holes the outlines cut out
	// of an area.
	Path  []geom.Vec
	Holes [][]geom.Vec
}

// Kind is what a feature is to a board's rules, told by its tags and its shape as
// OpenStreetMap tells it; the README's table names each.
type Kind uint8

// The kinds: a roadway and a pedestrian street are the roads of the Network; a pavement, a
// crossing and steps are ways to walk, roads of none; a coast is the land within a coastline;
// a stream is water running down its own bed, a channel water led along one dug for it; a
// building is its outline on the ground, an entrance a door on one's outline.
const (
	Other Kind = iota
	Roadway
	Pedestrian
	Pavement
	Crossing
	Steps
	Square
	Parking
	Coast
	Stream
	Channel
	Building
	Entrance
)

var kindNames = [...]string{
	"other",
	"roadway",
	"pedestrian",
	"pavement",
	"crossing",
	"steps",
	"square",
	"parking",
	"coast",
	"stream",
	"channel",
	"building",
	"entrance",
}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return fmt.Sprintf("kind %d", k)
}

// Kind is what the feature is by its tags and its shape: any other line tagged highway is a
// Roadway, anything else Other.
func (f Feature) Kind() Kind {
	highway := f.Tags["highway"]
	switch f.Shape {
	case Point:
		switch {
		case highway == "crossing":
			return Crossing
		case told(f.Tags["entrance"]):
			return Entrance
		}
	case Line:
		switch water := f.Tags["waterway"]; {
		case highway == "" && (water == "stream" || water == "river"):
			return Stream
		case highway == "" && (water == "canal" || water == "drain" || water == "ditch"):
			return Channel
		case highway == "":
		case highway == "steps":
			return Steps
		case highway == "pedestrian":
			return Pedestrian
		case highway == "footway" && f.Tags["footway"] == "sidewalk":
			return Pavement
		case highway == "footway" && f.Tags["footway"] == "crossing":
			return Crossing
		default:
			return Roadway
		}
	case Area:
		switch {
		case highway == "pedestrian":
			return Square
		case f.Tags["amenity"] == "parking":
			return Parking
		case f.Tags["natural"] == "coastline":
			return Coast
		case told(f.Tags["building"]):
			return Building
		}
	}
	return Other
}

// told reports whether a tag says its feature is what it names: any value but no
func told(v string) bool { return v != "" && v != "no" }

// keys are the tags the board's rules read of a road, a way to walk and a car park
var keys = []string{
	"highway",
	"footway",
	"amenity",

	"lanes",
	"width",
	"est_width",
	"oneway",
	"junction",
	"service",
	"tracktype",
	"area",

	"sidewalk",
	"sidewalk:both",
	"sidewalk:left",
	"sidewalk:right",

	"bridge",
	"tunnel",
	"layer",
	"location",
	"indoor",

	"parking",

	"natural",
}

// waterKeys are the tags the rules read of a stream and a channel
var waterKeys = []string{
	"waterway",
	"name",
	"width",
	"intermittent",
	"tunnel",
	"layer",
	"location",
}

// buildingKeys are the tags the rules read of a building and of an entrance
var buildingKeys = []string{
	"building",
	"building:levels",
	"entrance",
	"width",
}

// Keys are the tags a board's rules read of a feature of a kind other than Other: the closed
// list a map of them is written with, the README's.
func Keys() []string {
	out := slices.Clone(keys)
	for _, more := range [][]string{waterKeys, buildingKeys} {
		for _, k := range more {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// Keys are the tags the rules read of a feature of this kind, those a map writes it with; none
// of Other.
func (k Kind) Keys() []string {
	switch k {
	case Other:
		return nil
	case Stream, Channel:
		return slices.Clone(waterKeys)
	case Building, Entrance:
		return slices.Clone(buildingKeys)
	}
	return slices.Clone(keys)
}

func kept(tags map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := tags[k]; ok {
			out[k] = v
		}
	}
	return out
}

type collection struct {
	Features []struct {
		ID         any            `json:"id"`
		Properties map[string]any `json:"properties"`
		Geometry   struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func readFeatures(fsys fs.FS, file string, height float32) ([]Feature, error) {
	raw, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var c collection
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	// north is up in the file, down the world
	turn := func(at []float64) (geom.Vec, error) {
		if len(at) < 2 {
			return geom.Vec{}, fmt.Errorf("a point of one number")
		}
		return geom.NewVec(float32(at[0]), height-float32(at[1])), nil
	}
	path := func(all [][]float64) ([]geom.Vec, error) {
		var out []geom.Vec
		for _, at := range all {
			v, err := turn(at)
			if err != nil {
				return nil, err
			}
			if len(out) == 0 || nodeOf(v) != nodeOf(out[len(out)-1]) {
				out = append(out, v)
			}
		}
		return out, nil
	}
	var out []Feature
	for i, f := range c.Features {
		ft := Feature{Tags: map[string]string{}}
		if f.ID != nil {
			ft.ID = fmt.Sprint(f.ID)
		}
		for k, v := range f.Properties {
			if v != nil {
				ft.Tags[k] = fmt.Sprint(v)
			}
		}
		bad := func(err error) error {
			return fmt.Errorf("board: %s: feature %d: %w", file, i, err)
		}
		switch f.Geometry.Type {
		case "Point":
			var at []float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &at); err != nil {
				return nil, bad(err)
			}
			v, err := turn(at)
			if err != nil {
				return nil, bad(err)
			}
			ft.Shape, ft.Path = Point, []geom.Vec{v}
		case "LineString":
			var all [][]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &all); err != nil {
				return nil, bad(err)
			}
			if ft.Path, err = path(all); err != nil {
				return nil, bad(err)
			}
			if len(ft.Path) < 2 {
				continue
			}
			ft.Shape = Line
		case "Polygon":
			var rings [][][]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &rings); err != nil {
				return nil, bad(err)
			}
			for k, ring := range rings {
				p, err := path(ring)
				if err != nil {
					return nil, bad(err)
				}
				// a ring is written closed: its last point its first
				if n := len(p); n > 1 && nodeOf(p[0]) == nodeOf(p[n-1]) {
					p = p[:n-1]
				}
				if len(p) < 3 {
					if k == 0 {
						break
					}
					continue
				}
				if k == 0 {
					ft.Path = p
				} else {
					ft.Holes = append(ft.Holes, p)
				}
			}
			if len(ft.Path) < 3 {
				continue
			}
			ft.Shape = Area
		default:
			return nil, bad(fmt.Errorf("a geometry of type %q", f.Geometry.Type))
		}
		out = append(out, ft)
	}
	return out, nil
}
