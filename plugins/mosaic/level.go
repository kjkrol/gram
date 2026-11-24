package mosaic

import (
	"fmt"
	"io/fs"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// how many tiles' heights a level in tiles keeps read: a part's and those round it
const heldTiles = 16

// Load is the ground of the level whose manifest is name in fsys, in one piece or in tiles:
// its heights from images, its roads the lines tagged highway as its road table lays them.
func Load(fsys fs.FS, name string) (Map, error) {
	l, err := mapfile.Load(fsys, name)
	if err != nil {
		return Map{}, err
	}
	var own struct {
		Apart float32 `yaml:"apart"`
		Rungs int     `yaml:"rungs"`
	}
	if _, err := l.Part("mosaic", &own); err != nil {
		return Map{}, err
	}
	m := Map{Seed: l.Seed, Apart: own.Apart, Rungs: own.Rungs}
	if l.Grounded() {
		m.Ground = func(at geom.Vec) float32 { return l.HeightAt(at.X, at.Y) }
	}
	// a level in tiles is read as the ground is laid: its roads from the overview, which has
	// them all, its heights a tile at a time
	tier := 0
	if side, ok := l.Tiled(); ok {
		m.Tile = side
		l.Hold(heldTiles)
		if l.Tier(mapfile.Overview) {
			tier = mapfile.Overview
			if l.Grounded() {
				m.Far = func(at geom.Vec) float32 {
					return l.HeightAtTier(at.X, at.Y, mapfile.Overview)
				}
			}
		}
	}
	all := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	features, err := l.Within(all, tier)
	if err != nil {
		return Map{}, err
	}
	if m.Roads, err = roads.NewNetwork(features, roads.TableOf(l)); err != nil {
		return Map{}, fmt.Errorf("mosaic: %w", err)
	}
	return m, nil
}
