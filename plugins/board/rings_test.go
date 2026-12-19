package board

import (
	"image/color"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/world"
)

func TestHungRings_WhileTheGridIsShownARoomHungIsOutlinedInItsLineOnItsGround(t *testing.T) {
	worldPlugin := world.NewPlugin(world.Config{
		Space:    world.SpaceCfg{Width: 50, Height: 50},
		Entities: world.EntitiesCfg{MaxCount: 1, MinSize: 1, MaxSize: 10},
		Heights:  true,
	})
	g := grid.DefaultGrids{}.Roomed(grid.DefaultGrids{}.Square(5, 5, 10), 4)
	p := NewPlugin(g, &cell.SingleOccupancy{}, worldPlugin)
	p.Res.Render = p.renderer.State()
	line := color.RGBA{R: 200, A: 255}
	p.Res.Render.GridLine, p.Res.Render.GridWidth = line, 2
	r, _ := grid.RoomedOf(g)
	v := geom.NewVec
	ring := []geom.Vec{v(21, 21), v(29, 21), v(29, 29), v(21, 29)}
	if _, err := r.Hang([]grid.Room{{Ring: ring, Mid: v(25, 25),
		Ways: []grid.RoomWay{{A: v(29, 24), B: v(29, 26), Width: 2, Into: -1}}}}, nil); err != nil {
		t.Fatalf("Hang: %v", err)
	}
	drawn := func() *ringLines {
		p.rings.Publish()
		p.rings.Swap()
		return p.rings.drawn.Front()
	}
	p.Res.Render.ShowGridLines = false
	if d := drawn(); len(d.all) != 0 {
		t.Errorf("with the grid hidden %d rings are drawn, want none", len(d.all))
	}
	p.Res.Render.ShowGridLines = true
	d := drawn()
	if len(d.all) != 1 || d.line != line || d.width != 2 {
		t.Fatalf("with the grid shown %d rings are drawn in %v %v wide, want the room's in the "+
			"grid's line", len(d.all), d.line, d.width)
	}
	pts := d.points[d.all[0].from : d.all[0].from+d.all[0].n]
	if len(pts) != len(ring) {
		t.Fatalf("the room's ring is drawn by %d points, want its %d corners", len(pts),
			len(ring))
	}
	for i, q := range pts {
		if q[0] != ring[i].X || q[1] != ring[i].Y || f32.Abs(q[2]) > 1e-3 {
			t.Errorf("the ring's corner %d is drawn at %v, want %v on the ground", i, q, ring[i])
		}
	}
}
