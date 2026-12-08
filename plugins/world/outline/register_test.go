package outline_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/gram/plugins/world/sector"
)

const deck = 1

// register is one over a world 1024 a side, of sectors 256 a side or of none, with the kinds
// road and house named
func register(sectors bool) (*outline.Register, *sector.Grid) {
	var g *sector.Grid
	if sectors {
		g = sector.NewGrid(1024, 1024, false, false, 256)
	}
	r := outline.NewRegister(g)
	r.Kind("road")
	r.Kind("house")
	return r, g
}

func box(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
		geom.NewVec(x0, y1)}
}

func lying(r *outline.Read, at geom.Vec, layer uint8) []string {
	var kinds []string
	r.At(at, layer, func(l outline.Laid) bool {
		kinds = append(kinds, l.Kind)
		return true
	})
	return kinds
}

func street() outline.Outline {
	return outline.Outline{Kind: "road", Ring: outline.Band(
		[]geom.Vec{geom.NewVec(20, 500), geom.NewVec(1000, 500)}, 6)}
}

func TestRegister_WhatLiesAtAPlaceIsToldByItsRingAndItsLayer(t *testing.T) {
	for _, sectors := range []bool{false, true} {
		r, _ := register(sectors)
		read := r.Read()
		lot := r.Lay(street())
		r.Lay(outline.Outline{Kind: "house", Ring: box(300, 300, 340, 330)})
		r.Lay(outline.Outline{Kind: "road", Layer: deck, Ring: box(290, 290, 350, 340)})
		if got := lying(read, geom.NewVec(700, 503), 0); len(got) != 1 || got[0] != "road" {
			t.Errorf("sectors %v: on the road's band lies %v, want the road", sectors, got)
		}
		if got := lying(read, geom.NewVec(700, 520), 0); len(got) != 0 {
			t.Errorf("sectors %v: beside the road lies %v, want nothing", sectors, got)
		}
		if got := lying(read, geom.NewVec(320, 310), 0); len(got) != 1 || got[0] != "house" {
			t.Errorf("sectors %v: in the house lies %v, want the house alone", sectors, got)
		}
		if got := lying(read, geom.NewVec(320, 310), deck); len(got) != 1 || got[0] != "road" {
			t.Errorf("sectors %v: over the house lies %v, want the road alone", sectors, got)
		}
		before := read.ChangedAnywhere()
		r.Lift(lot)
		if got := lying(read, geom.NewVec(700, 503), 0); len(got) != 0 {
			t.Errorf("sectors %v: the road lifted, there lies %v", sectors, got)
		}
		if read.ChangedAnywhere() == before {
			t.Errorf("sectors %v: a lift left the count of changes as it was", sectors)
		}
		r.Lift(lot)
		if again := r.Lay(street()); again == lot {
			t.Errorf("sectors %v: a road laid anew took the name of the one lifted", sectors)
		}
	}
}

func TestRegister_AnOutlineMeetsThoseItSharesGroundWithEachOnce(t *testing.T) {
	r, _ := register(true)
	r.Lay(outline.Outline{Kind: "house", Ring: box(300, 480, 340, 520)})
	r.Lay(outline.Outline{Kind: "house", Ring: box(600, 400, 640, 440)})
	// a house the road's band lies wholly within, over several sectors
	r.Lay(outline.Outline{Kind: "house", Ring: box(10, 450, 1010, 550)})
	met := 0
	r.Read().Meeting(street(), func(outline.Laid) bool {
		met++
		return true
	})
	if met != 2 {
		t.Errorf("the road's band meets %d outlines, want the house across it and the one "+
			"round it, each once", met)
	}
}

func TestRegister_ASectorsCountMovesWhereAnOutlineIsLaidAlone(t *testing.T) {
	r, g := register(true)
	read := r.Read()
	near, far := g.Of(320, 310), g.Of(900, 900)
	a, b := read.Changed(near), read.Changed(far)
	r.Lay(outline.Outline{Kind: "house", Ring: box(300, 300, 340, 330)})
	if read.Changed(near) == a || read.Changed(far) != b {
		t.Error("a house laid moved the count of a sector far off, or not its own")
	}
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, "no plugin named") {
			t.Errorf("an outline of a kind not named panicked with %q", msg)
		}
	}()
	r.Lay(outline.Outline{Kind: "pond", Ring: box(0, 0, 9, 9)})
}

func TestRead_ReadersOfTheirOwnAskAtOnce(t *testing.T) {
	r, _ := register(true)
	r.Lay(outline.Outline{Kind: "house", Ring: box(10, 450, 1010, 550)})
	first := r.Read()
	var wg sync.WaitGroup
	for _, read := range []*outline.Read{first, first.Fork()} {
		wg.Go(func() {
			for range 200 {
				met := 0
				read.Meeting(street(), func(outline.Laid) bool {
					met++
					return true
				})
				if met != 1 {
					t.Errorf("the road's band meets %d outlines, want the house once", met)
					return
				}
			}
		})
	}
	wg.Wait()
}
