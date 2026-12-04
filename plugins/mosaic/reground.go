package mosaic

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// Reground is the ground of the tiles of a level's finest tier the windows reaching an area
// hold, baked anew in memory over its roads as a bake of the whole level over them would keep
// it, by each tile's column and row: what a game draws in their place once a road is built or
// razed, m as Retold tells it with those roads, n their network. Only a level whose roads are
// laid as bands is baked so, its tiles left as they are.
func Reground(m Map, n *roads.Network, area geom.AABB, b Baking) (map[[2]int]*mapfile.Ground,
	error) {
	l := m.level
	switch {
	case l == nil:
		return nil, errors.New("mosaic: the ground is baked anew once a level's tiles carry " +
			"its board")
	case !m.bands:
		return nil, errors.New("mosaic: the ground of a level whose roads are laid as points " +
			"is baked anew whole")
	}
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	if area = clip(area, world); area.BottomRight.X <= area.TopLeft.X ||
		area.BottomRight.Y <= area.TopLeft.Y {
		return nil, fmt.Errorf("mosaic: the area %v lies off the level", area)
	}
	m = m.filled().held(n)
	b = b.filled(m)
	l.Hold(0)
	defer l.Hold(heldTiles)
	// the board of a level whose roads are bands is the ground's own cells alone, no road's
	board := &site.Board{}
	k := bakingOver(m, n, l.Width, l.Height, b, board)
	side := float32(k.side) * m.Tile
	wx0, wy0 := int(area.TopLeft.X/side), int(area.TopLeft.Y/side)
	wx1 := min(int(math.Ceil(float64(area.BottomRight.X/side)))-1, k.cols-1)
	wy1 := min(int(math.Ceil(float64(area.BottomRight.Y/side)))-1, k.rows-1)
	var windows [][2]int
	for wy := wy0; wy <= wy1; wy++ {
		for wx := wx0; wx <= wx1; wx++ {
			windows = append(windows, [2]int{wx, wy})
		}
	}
	all, err := l.Within(world, 0)
	if err != nil {
		return nil, err
	}
	if k.beds = newBeds(m, all, b.Water); len(k.beds.lines) == 0 {
		k.beds = nil
	}
	out := map[[2]int]*mapfile.Ground{}
	var mu sync.Mutex
	err = k.windowsOf(windows, board, func(col, row int, tile *mapfile.Ground) error {
		mu.Lock()
		defer mu.Unlock()
		out[[2]int{col, row}] = tile
		return nil
	})
	return out, err
}
