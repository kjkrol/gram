package bench_test

import (
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// bakedFunchal is the stretch of Funchal in roads/site's testdata (© OpenStreetMap
// contributors, under the ODbL) cut into tiles of 256 m, its board kept and baked
func bakedFunchal(b *testing.B) *mapfile.File {
	b.Helper()
	const side = 592
	dir := b.TempDir()
	err := mosaic.Cut(os.DirFS("../plugins/roads/site/testdata/funchal"), "level.yaml", dir,
		mosaic.Cutting{Tile: 256})
	if err != nil {
		b.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", m.Lay(side, side).Kept()); err != nil {
		b.Fatal(err)
	}
	baked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	err = mosaic.Bake(baked, m.Roads, side, side, dir, "level.yaml", mosaic.Baking{})
	if err != nil {
		b.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	return l
}

// a walk the grid tells: from a place in c to one in its i-th neighbour, or within c
type walked struct {
	c        cell.ID
	i        int
	from, to geom.Vec
}

// Benchmark_Walk reads the grid of a baked Funchal, then tells the walks through its cells:
// steps from a strip's middle to a strip's beside it, steps over the ground's own cells, walks
// within a strip from one end of its line to the other, and every step's length.
func Benchmark_Walk(b *testing.B) {
	level := bakedFunchal(b)
	b.Run("read", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := (grid.DefaultGrids{}).Mosaic(level, site.Rules); err != nil {
				b.Fatal(err)
			}
		}
	})
	g, err := grid.DefaultGrids{}.Mosaic(level, site.Rules)
	if err != nil {
		b.Fatal(err)
	}
	var strips, ground, within []walked
	var steps [][2]cell.ID
	g.EachCell(func(c cell.ID) {
		way := g.Way(c, nil)
		if len(way) >= 2 {
			within = append(within, walked{c, -1, way[0], way[len(way)-1]})
		}
		for i := range g.Degree(c) {
			n, _ := g.Toward(c, i)
			steps = append(steps, [2]cell.ID{c, n})
			w := walked{c, i, g.CellCenter(c), g.CellCenter(n)}
			switch {
			case len(way) >= 2 && len(g.Way(n, nil)) >= 2:
				strips = append(strips, w)
			case len(way) == 0 && len(g.Way(n, nil)) == 0:
				ground = append(ground, w)
			}
		}
	})
	var buf []geom.Vec
	for _, c := range []struct {
		name  string
		walks []walked
	}{{"strips", strips}, {"ground", ground}, {"within", within}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, w := range c.walks {
					buf = g.Through(w.c, w.from, w.i, w.to, buf[:0])
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(c.walks)),
				"ns/walk")
		})
	}
	b.Run("cost", func(b *testing.B) {
		sum := 0.0
		for b.Loop() {
			for _, s := range steps {
				sum += g.NeighborCost(s[0], s[1])
			}
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(steps)), "ns/step")
	})
}
