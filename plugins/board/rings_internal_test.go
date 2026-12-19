package board

import (
	"testing"

	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/world"
)

func TestHungRings_OutlineTheRoomsHungAtTheCloseScaleAlone(t *testing.T) {
	w := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 128, Height: 128},
		Entities: world.EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 32},
		Heights:  true,
	})
	p := NewPlugin(grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(4, 4, 32), 4),
		&cell.MultipleOccupancy{}, w)
	for level := range lod.Level(lod.Levels) {
		want := uint8(0)
		if level < lod.Standard {
			want = ringsForm
		}
		if got := p.rings.shown.Form(level); got != want {
			t.Errorf("at L%d the rooms hung are outlined in the form %d, want %d", level, got,
				want)
		}
	}
}
