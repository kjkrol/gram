package roads

import (
	"fmt"
	"io/fs"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/roads/site"
	"go.yaml.in/yaml/v3"
)

// Lines reads a network of roads from a YAML file, for Config.Table and Config.Roads: its
// sections, what lies across each kind of road by its name, its roads, each a highway, the tags
// it carries beside and its path in metres, and its squares and car parks, each an outline.
func Lines(fsys fs.FS, name string) (site.Table, []mapfile.Feature, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return site.Table{}, nil, err
	}
	var file struct {
		Sections map[string]mapfile.Section `yaml:"sections"`
		Corner   float32                    `yaml:"corner"`
		Roads    []struct {
			Highway string            `yaml:"highway"`
			Tags    map[string]string `yaml:"tags"`
			Path    [][2]float32      `yaml:"path"`
		} `yaml:"roads"`
		Squares [][][2]float32 `yaml:"squares"`
		Parks   [][][2]float32 `yaml:"parks"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return site.Table{}, nil, fmt.Errorf("roads: %s: %w", name, err)
	}
	features := make([]mapfile.Feature, 0, len(file.Roads))
	for i, r := range file.Roads {
		if _, ok := file.Sections[r.Highway]; !ok || len(r.Path) < 2 {
			return site.Table{}, nil, fmt.Errorf(
				"roads: %s: road %d is of no section or of fewer than two points", name, i)
		}
		f := mapfile.Feature{Shape: mapfile.Line, Tags: map[string]string{"highway": r.Highway}}
		for k, v := range r.Tags {
			f.Tags[k] = v
		}
		for _, p := range r.Path {
			f.Path = append(f.Path, geom.NewVec(p[0], p[1]))
		}
		features = append(features, f)
	}
	areas := []struct {
		section string
		tags    map[string]string
		rings   [][][2]float32
	}{
		{"pedestrian", map[string]string{"highway": "pedestrian"}, file.Squares},
		{"parking", map[string]string{"amenity": "parking"}, file.Parks},
	}
	for _, a := range areas {
		for i, ring := range a.rings {
			if _, ok := file.Sections[a.section]; !ok || len(ring) < 3 {
				return site.Table{}, nil, fmt.Errorf("roads: %s: the %s area %d is of no "+
					"section or of fewer than three points", name, a.section, i)
			}
			f := mapfile.Feature{Shape: mapfile.Area, Tags: a.tags}
			for _, p := range ring {
				f.Path = append(f.Path, geom.NewVec(p[0], p[1]))
			}
			features = append(features, f)
		}
	}
	return site.Table{Sections: file.Sections, Corner: file.Corner}, features, nil
}
