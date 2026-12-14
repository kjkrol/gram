package mosaic

import (
	"fmt"
	"io/fs"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// how many tiles' heights a level in tiles keeps read: a part's and those round it
const heldTiles = 16

// Load is the ground of the level whose manifest is name in fsys, in one piece or in tiles:
// its heights from images, its roads the lines tagged highway and its pavement lines as its
// road table lays them, or the board its tiles carry (board/mapfile), read a tile at a time
// and nothing of it worked out.
func Load(fsys fs.FS, name string) (Map, error) {
	l, err := mapfile.Load(fsys, name)
	if err != nil {
		return Map{}, err
	}
	return loaded(l, name)
}

// Of is the ground of a level already read, as Load tells it: what a game changing the roads of
// a level it plays bakes them over.
func Of(l *mapfile.File) (Map, error) { return loaded(l, "the level") }

// loaded is the ground of a level read from the manifest name
func loaded(l *mapfile.File, name string) (Map, error) {
	var own struct {
		Apart float32 `yaml:"apart"`
		Rungs int     `yaml:"rungs"`
		Roads string  `yaml:"roads"`
		Coast struct {
			Least *float32 `yaml:"least"`
		} `yaml:"coast"`
	}
	if _, err := l.Part("mosaic", &own); err != nil {
		return Map{}, err
	}
	m := Map{Seed: l.Seed, Apart: own.Apart, Rungs: own.Rungs, bands: own.Roads == "bands"}
	if l.Grounded() {
		m.Ground = func(at geom.Vec) float32 { return l.HeightAt(at.X, at.Y) }
	}
	// a level in tiles is read as the ground is laid: its roads from the overview, which has
	// them all, its heights a tile at a time
	tier := 0
	if side, ok := l.Tiled(); ok {
		m.Tile = side
		l.Hold(heldTiles)
		m.tiles = l
		if l.Tier(mapfile.Overview) {
			tier = mapfile.Overview
			if l.Grounded() {
				m.Far = func(at geom.Vec) float32 {
					return l.HeightAtTier(at.X, at.Y, mapfile.Overview)
				}
			}
		}
	}
	c, err := coastOf(l)
	if err != nil {
		return Map{}, fmt.Errorf("mosaic: %s: %w", name, err)
	}
	if c != nil {
		if own.Coast.Least == nil {
			return Map{}, fmt.Errorf("mosaic: %s: the level's coasts name no least height of "+
				"the land within them (mosaic: {coast: {least: …}})", name)
		}
		m = m.coasted(c, *own.Coast.Least)
	}
	boarded, err := l.Boarded(site.Rules)
	if err != nil {
		return Map{}, fmt.Errorf("mosaic: %s: %w", name, err)
	}
	if boarded {
		m.level = l
		return m, nil
	}
	features, err := roadFeatures(l, tier)
	if err != nil {
		return Map{}, err
	}
	m.buildings, m.built = mapfile.Footprints(features), true
	m.opens, features = m.roadsOf(l, features, m.Ground)
	if m.Roads, err = networkOf(l, features, m.bands); err != nil {
		return Map{}, fmt.Errorf("mosaic: %w", err)
	}
	return m.held(m.Roads), nil
}

// roadFeatures are the features a level's roads are laid by: all of them in a tier, and where
// it is coarser than the level as it is alone, the ways to walk, the car parks and the
// buildings that lie in the level alone
func roadFeatures(l *mapfile.File, tier int) ([]mapfile.Feature, error) {
	all := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	features, err := l.Within(all, tier)
	if err != nil {
		return nil, err
	}
	if tier > 0 {
		// the ways to walk lie in the level as it is alone, a car park smaller than the overview
		// keeps there too, and the network lays them
		fine, err := l.Within(all, 0)
		if err != nil {
			return nil, err
		}
		far := map[string]bool{}
		for _, f := range features {
			switch f.Kind() {
			case mapfile.Parking, mapfile.Building, mapfile.Entrance:
				far[f.ID] = true
			}
		}
		for _, f := range fine {
			switch k := f.Kind(); {
			case k == mapfile.Pavement || k == mapfile.Crossing || k == mapfile.Steps,
				(k == mapfile.Parking || k == mapfile.Building || k == mapfile.Entrance) &&
					!far[f.ID]:
				features = append(features, f)
			}
		}
	}
	return features, nil
}
