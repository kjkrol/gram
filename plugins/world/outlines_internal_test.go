package world

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/world/outline"
)

func TestOutlines_LieInTheWorldAtTheLevelOfWhatStandsOverTheirBox(t *testing.T) {
	p := NewPlugin(Config{
		Space:    SpaceCfg{Width: 1024, Height: 1024},
		Entities: EntitiesCfg{MaxCount: 8, MinSize: 1, MaxSize: 32},
		Sectors:  SectorsCfg{Buckets: 1},
		LOD:      lod.Ladder{Scales: [lod.Omitted]float32{0, 0, 2, 1, 0.5, 0}},
	})
	s := p.module.sectors
	if s.grid.Cols() != 4 {
		t.Fatalf("%d sectors across, want 4", s.grid.Cols())
	}
	for i := range s.level {
		s.level[i] = lod.L5
	}
	near := s.grid.Of(900, 100)
	s.level[near] = lod.L2

	p.Write().Outlines().Kind("house")
	p.Write().Outlines().Kind("road")
	outlines := p.Write().Outlines()
	house := outline.Outline{Kind: outlines.Named("house"), Ring: []geom.Vec{geom.NewVec(100, 100),
		geom.NewVec(140, 100), geom.NewVec(140, 130), geom.NewVec(100, 130)}}
	road := outline.Outline{Kind: outlines.Named("road"), Ring: outline.Band(
		[]geom.Vec{geom.NewVec(20, 100), geom.NewVec(1000, 100)}, 6)}
	p.Write().Outlines().Lay(house)
	street := outline.Outline{Kind: outlines.Named("road"), Ring: outline.Band(
		[]geom.Vec{geom.NewVec(120, 20), geom.NewVec(120, 400)}, 6)}

	for _, read := range []*Read{p.Read(0), p.Read(0).Fork()} {
		var met []string
		read.Outlines().Meeting(street, func(l outline.Laid) bool {
			met = append(met, read.Outlines().Name(l.Kind))
			return true
		})
		if len(met) != 1 || met[0] != "house" {
			t.Errorf("a street through the house meets %v, want the house", met)
		}
	}
	if got := p.Read(0).LevelOver(house.Box()); got != lod.L5 {
		t.Errorf("a house in a sector at L5 is at %v", got)
	}
	if got := p.Read(0).LevelOver(road.Box()); got != lod.L2 {
		t.Errorf("a road across the world, a sector of it at L2, is at %v", got)
	}
}
