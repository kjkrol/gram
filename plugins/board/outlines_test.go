package board_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/ground"
	"github.com/kjkrol/gram/plugins/world"
)

// outlinedBoard is a board 1024 a side in a world of sectors, with the kinds road and house
// named
func outlinedBoard(t *testing.T, sectors bool) *board.Plugin {
	t.Helper()
	cfg := world.Config{
		Space:    world.SpaceCfg{Width: 1024, Height: 1024},
		Entities: world.EntitiesCfg{MaxCount: 64, MinSize: 1, MaxSize: 16},
		Heights:  true,
	}
	if sectors {
		cfg.Sectors = world.SectorsCfg{Buckets: 2}
	}
	w := world.NewPlugin(cfg)
	brd := board.NewPlugin(grid.DefaultGrids{}.Square(32, 32, 32), &cell.MultipleOccupancy{}, w)
	brd.Write().OutlineKind("road")
	brd.Write().OutlineKind("house")
	return brd
}

func box(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
		geom.NewVec(x0, y1)}
}

func lying(brd *board.Plugin, at geom.Vec, level cell.Level) []string {
	var kinds []string
	brd.Read(0).Lying(at, level, func(l ground.Laid) bool {
		kinds = append(kinds, l.Kind)
		return true
	})
	return kinds
}

func TestOutlines_WhatLiesAtAPlaceIsToldByItsRingAndItsLevel(t *testing.T) {
	for _, sectors := range []bool{false, true} {
		brd := outlinedBoard(t, sectors)
		road := ground.Outline{Kind: "road", Ring: ground.Band(
			[]geom.Vec{geom.NewVec(20, 500), geom.NewVec(1000, 500)}, 6)}
		lot := brd.Write().Lay(road)
		brd.Write().Lay(ground.Outline{Kind: "house", Ring: box(300, 300, 340, 330)})
		brd.Write().Lay(ground.Outline{Kind: "road", Level: cell.OnDeck,
			Ring: box(290, 290, 350, 340)})
		if got := lying(brd, geom.NewVec(700, 503), cell.OnGround); len(got) != 1 ||
			got[0] != "road" {
			t.Errorf("sectors %v: on the road's band lies %v, want the road", sectors, got)
		}
		if got := lying(brd, geom.NewVec(700, 520), cell.OnGround); len(got) != 0 {
			t.Errorf("sectors %v: beside the road lies %v, want nothing", sectors, got)
		}
		if got := lying(brd, geom.NewVec(320, 310), cell.OnGround); len(got) != 1 ||
			got[0] != "house" {
			t.Errorf("sectors %v: in the house lies %v, want the house alone", sectors, got)
		}
		before := brd.Read(0).OutlinedAnywhere()
		brd.Write().Lift(lot)
		if got := lying(brd, geom.NewVec(700, 503), cell.OnGround); len(got) != 0 {
			t.Errorf("sectors %v: the road lifted, there lies %v", sectors, got)
		}
		if brd.Read(0).OutlinedAnywhere() == before {
			t.Errorf("sectors %v: a lift left the count of changes as it was", sectors)
		}
		brd.Write().Lift(lot)
	}
}

func TestOutlines_AnOutlineMeetsThoseItSharesGroundWithEachOnce(t *testing.T) {
	brd := outlinedBoard(t, true)
	brd.Write().Lay(ground.Outline{Kind: "house", Ring: box(300, 480, 340, 520)})
	brd.Write().Lay(ground.Outline{Kind: "house", Ring: box(600, 400, 640, 440)})
	// a house the road's band lies wholly within, over several sectors
	brd.Write().Lay(ground.Outline{Kind: "house", Ring: box(10, 450, 1010, 550)})
	road := ground.Outline{Kind: "road", Ring: ground.Band(
		[]geom.Vec{geom.NewVec(20, 500), geom.NewVec(1000, 500)}, 6)}
	met := 0
	brd.Read(0).Meeting(road, func(l ground.Laid) bool {
		met++
		return true
	})
	if met != 2 {
		t.Errorf("the road's band meets %d outlines, want the house across it and the one "+
			"round it, each once", met)
	}
}

func TestOutlines_ASectorsCountMovesWhereAnOutlineIsLaidAlone(t *testing.T) {
	brd := outlinedBoard(t, true)
	w := brd.Read(0).World().Read(0)
	near, far := w.SectorOf(320, 310), w.SectorOf(900, 900)
	if near == far {
		t.Fatal("the two places lie in one sector")
	}
	a, b := brd.Read(0).Outlined(near), brd.Read(0).Outlined(far)
	brd.Write().Lay(ground.Outline{Kind: "house", Ring: box(300, 300, 340, 330)})
	if brd.Read(0).Outlined(near) == a || brd.Read(0).Outlined(far) != b {
		t.Error("a house laid moved the count of a sector far off, or not its own")
	}
	expectPanic(t, "no plugin named", func() {
		brd.Write().Lay(ground.Outline{Kind: "pond", Ring: box(0, 0, 9, 9)})
	})
}
