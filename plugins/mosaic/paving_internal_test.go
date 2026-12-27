package mosaic

import (
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	lib "github.com/kjkrol/mosaic"
)

func TestABuiltUpBlocksOpenGroundIsPavedAndASparseOnesIsNot(t *testing.T) {
	v := geom.NewVec
	road := func(xy ...float32) mapfile.Feature {
		f := mapfile.Feature{Tags: map[string]string{"highway": "residential"},
			Shape: mapfile.Line}
		for i := 0; i+1 < len(xy); i += 2 {
			f.Path = append(f.Path, v(xy[i], xy[i+1]))
		}
		return f
	}
	// three blocks side by side, 200 m from line to line
	n, err := roads.NewNetwork([]mapfile.Feature{
		road(100, 100, 300, 100), road(300, 100, 500, 100), road(500, 100, 700, 100),
		road(100, 300, 300, 300), road(300, 300, 500, 300), road(500, 300, 700, 300),
		road(100, 100, 100, 300), road(300, 100, 300, 300), road(500, 100, 500, 300),
		road(700, 100, 700, 300),
	}, roads.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3.5, Walk: 2, Kerb: 0.15, Verge: 1},
	}, Corner: 8})
	if err != nil {
		t.Fatal(err)
	}
	// their buildings over three fifths of the first, under half of the second, a hut in the third
	m := Map{buildings: []mapfile.Footprint{
		{Mid: v(200, 200), Size: v(150, 150)},
		{Mid: v(400, 200), Size: v(186, 90)},
		{Mid: v(600, 200), Size: v(20, 20)},
	}}
	const yard, field = 3, 7
	told := Baking{
		Cover:  func(mapfile.Cell) uint8 { return field },
		Paving: Paving{Whole: 0.55, Fronts: 0.4, Cover: yard},
	}
	b, w := told.paved(m, n)
	for _, c := range []struct {
		what string
		at   geom.Vec
		want uint8
	}{
		{"a corner of the built-up block, far from its building", v(110, 110), yard},
		{"between the half-built block's building and its street", v(305, 200), yard},
		{"the half-built block's ground far from its building", v(400, 115), field},
		{"beside the sparse block's hut and far from a road", v(600, 215), field},
		{"under the sparse block's hut", v(600, 200), yard},
		{"beside the sparse block's road", v(505, 200), field},
		{"past every block", v(50, 50), field},
	} {
		if got := b.Cover(mapfile.Cell{Middle: c.at}); got != c.want {
			t.Errorf("%s, at %v: the cover %d, want %d", c.what, c.at, got, c.want)
		}
	}
	// a bank in the built-up block, one beside the sparse block's hut, a verge in the first,
	// in the half-built block a bank by its building's back wall and one far from it, the
	// ground under the sparse block's hut and, told paved by its cell, far from the hut
	tri := func(x, y float32) []float32 { return []float32{x, y, 1, x + 1, y, 0, x, y + 1, 0} }
	const plot = Kinds + field - 1
	bank := uint64(laidOn) | uint64(Roadside)
	s := lib.Mesh{
		Positions: slices.Concat(tri(110, 110), tri(600, 215), tri(112, 112), tri(400, 153.2),
			tri(400, 130), tri(600, 200), tri(600, 250)),
		Tags: []uint64{bank, bank, uint64(laidOn) | uint64(Verge), bank, bank, 0, 0},
	}
	kinds := []Kind{Roadside, Roadside, Verge, Roadside, Roadside, plot, Kinds + yard - 1}
	_, got := w.over(s, kinds, true)
	want := []Kind{Kinds + yard - 1, Roadside, Verge, Kinds + yard - 1, Roadside,
		Kinds + yard - 1, Ground}
	if !slices.Equal(got, want) {
		t.Errorf("the banks and the ground drawn as %v, want %v", got, want)
	}
	// the ground across the edge of the skirt by the half-built block's back wall, which
	// stands at y 155, its skirt 2 m out: cut along the edge, paved within it alone
	across := lib.Mesh{Positions: []float32{400, 149, 0, 404, 149, 0, 402, 155, 0},
		Tags: []uint64{0}}
	cut, drawn := w.over(across, []Kind{plot}, true)
	var paved, left float32
	for i, kind := range drawn {
		p := cut.Positions[9*i : 9*i+9]
		size := f32.Abs((p[3]-p[0])*(p[7]-p[1])-(p[6]-p[0])*(p[4]-p[1])) / 2
		low := min(p[1], p[4], p[7])
		switch {
		case kind == Kinds+yard-1 && low >= 153-0.001:
			paved += size
		case kind == plot && max(p[1], p[4], p[7]) <= 153+0.001:
			left += size
		default:
			t.Errorf("a piece drawn as %d from y %v to %v", kind, low, max(p[1], p[4], p[7]))
		}
	}
	// the triangle's 12 m², a ninth of it within the skirt
	if f32.Abs(paved-12.0/9) > 0.01 || f32.Abs(left-12+12.0/9) > 0.01 {
		t.Errorf("%v m² paved and %v left, want %v and %v", paved, left, 12.0/9, 12-12.0/9)
	}
	if _, far := w.over(across, []Kind{plot}, false); !slices.Equal(far, []Kind{plot}) {
		t.Errorf("from afar the triangle drawn as %v, want it whole and unpaved", far)
	}
	told.Cover = nil
	if b, w := told.paved(m, n); b.Cover != nil || w != nil {
		t.Errorf("a level told no covers is told its paving's")
	}
	told.Cover, told.Paving = func(mapfile.Cell) uint8 { return field }, Paving{}
	b, _ = told.paved(m, n)
	if got := b.Cover(mapfile.Cell{Middle: v(110, 110)}); got != field {
		t.Errorf("no paving told: the cover %d, want the map maker's", got)
	}
}

func TestTheGroundRoundASquareIsPavedAsFarAsAWallAndARoadsEdge(t *testing.T) {
	v := geom.NewVec
	road := func(xy ...float32) mapfile.Feature {
		f := mapfile.Feature{Tags: map[string]string{"highway": "residential"},
			Shape: mapfile.Line}
		for i := 0; i+1 < len(xy); i += 2 {
			f.Path = append(f.Path, v(xy[i], xy[i+1]))
		}
		return f
	}
	// a block 200 m a side, a square in it 3.5 m from its west road's edge
	n, err := roads.NewNetwork([]mapfile.Feature{
		road(100, 100, 300, 100), road(100, 300, 300, 300), road(100, 100, 100, 300),
		road(300, 100, 300, 300),
		{Tags: map[string]string{"highway": "pedestrian"}, Shape: mapfile.Area,
			Path: []geom.Vec{v(110, 150), v(150, 150), v(150, 190), v(110, 190), v(110, 150)}},
	}, roads.Table{Sections: map[string]mapfile.Section{
		"residential": {Lanes: 2, Lane: 3.5, Walk: 2, Kerb: 0.15, Verge: 1},
		"pedestrian":  {Lanes: 1, Lane: 5},
	}, Corner: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Squares) != 1 {
		t.Fatalf("%d squares of one area, aside %+v", len(n.Squares), n.Aside)
	}
	// a hut 5 m east of the square, the block built up nowhere near enough to be paved
	m := Map{buildings: []mapfile.Footprint{{Mid: v(165, 170), Size: v(20, 20)}}}
	const yard, field = 3, 7
	told := Baking{
		Cover:  func(mapfile.Cell) uint8 { return field },
		Paving: Paving{Whole: 0.55, Fronts: 0.4, Cover: yard},
	}
	b, _ := told.paved(m, n)
	for _, c := range []struct {
		what string
		at   geom.Vec
		want uint8
	}{
		{"on the square", v(130, 170), yard},
		{"between the square and the road's edge", v(108, 170), yard},
		{"between the square and the hut's wall", v(152.5, 170), yard},
		{"a metre north of the square", v(130, 149), yard},
		{"ten metres north of the square", v(130, 140), field},
		{"behind the hut", v(180, 170), field},
	} {
		if got := b.Cover(mapfile.Cell{Middle: c.at}); got != c.want {
			t.Errorf("%s, at %v: the cover %d, want %d", c.what, c.at, got, c.want)
		}
	}
}

func TestWhatLiesBetweenTwoRoadsEdgesNearerThanFiveMetresIsPavedTheirVergesWithIt(t *testing.T) {
	v := geom.NewVec
	// a bed along x with a verge either side of its lane, its middle y south
	bed := func(y float32) site.Bed {
		b := site.Bed{Junction: -1, Footway: -1, Bands: []site.Band{{Kind: site.Verge},
			{Kind: site.Lane}, {Kind: site.Verge}}}
		for _, x := range []float32{0, 30} {
			b.Sections = append(b.Sections, site.Section{
				At:  []geom.Vec{v(x, y-4.5), v(x, y-3.5), v(x, y+3.5), v(x, y+4.5)},
				Out: [2]geom.Vec{v(0, -1), v(0, 1)},
			})
		}
		return b
	}
	// two with 4 m between their lanes' edges, a third 13 m off
	on := &site.On{Beds: []site.Bed{bed(0), bed(11), bed(31)}}
	w := &paving{by: map[[2]int32][]int32{}, laid: map[[2]int32][]int32{},
		plazas: map[[2]int32][][]geom.Vec{}}
	w.narrow(on, nil, &roads.Network{})
	for _, c := range []struct {
		what string
		at   geom.Vec
		want bool
	}{
		{"the first's verge towards the second", v(15, 4), true},
		{"the ground between the two's verges", v(15, 5.5), true},
		{"the second's verge towards the first", v(15, 7), true},
		{"the first's verge away from the second", v(15, -4), false},
		{"the ground between the second and the third", v(15, 21), false},
		{"the second's verge towards the third", v(15, 15), false},
	} {
		if got := w.at(c.at); got != c.want {
			t.Errorf("%s: paved %v, want %v", c.what, got, c.want)
		}
	}
}
